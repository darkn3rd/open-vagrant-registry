// Package apiutil has JSON helpers shared by the API packages.
package apiutil

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/darkn3rd/open-vagrant-registry/internal/obs"
	"github.com/darkn3rd/open-vagrant-registry/internal/registry"
)

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		json.NewEncoder(w).Encode(v)
	}
}

// DecodeJSON decodes an optional JSON body into v; an empty body is fine.
func DecodeJSON(r *http.Request, v any) error {
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return &registry.Error{Code: registry.CodeInvalid, Msg: "invalid JSON body: " + err.Error()}
	}
	return nil
}

// HTTPStatus maps a registry error to an HTTP status and message. Internal
// errors are logged and given a generic message.
func HTTPStatus(r *http.Request, err error) (int, string) {
	code := registry.CodeOf(err)
	status := map[registry.Code]int{
		registry.CodeInvalid:         http.StatusBadRequest,
		registry.CodeNotFound:        http.StatusNotFound,
		registry.CodeConflict:        http.StatusConflict,
		registry.CodeUnauthenticated: http.StatusUnauthorized,
		registry.CodeDenied:          http.StatusForbidden,
		registry.CodePrecondition:    http.StatusPreconditionFailed,
	}[code]
	if status == 0 {
		slog.Error("request failed", append(obs.RequestAttrs(r), "method", r.Method, "path", r.URL.Path, "err", err)...)
		return http.StatusInternalServerError, "internal error"
	}
	return status, err.Error()
}

// PageFromQuery reads pagination.page_size and pagination.next_page_token.
// Tokens are opaque base64 offsets.
func PageFromQuery(r *http.Request, prefix string, def int) (offset, limit int) {
	q := r.URL.Query()
	limit, _ = strconv.Atoi(q.Get(prefix + "page_size"))
	if limit <= 0 {
		limit = def
	}
	tok := q.Get(prefix + "next_page_token")
	if tok == "" {
		tok = q.Get(prefix + "previous_page_token")
	}
	if tok != "" {
		if b, err := base64.RawURLEncoding.DecodeString(tok); err == nil {
			offset, _ = strconv.Atoi(strings.TrimPrefix(string(b), "o:"))
		}
	}
	return offset, limit
}

func PageToken(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(offset)))
}

// QueryList reads a repeated query parameter, also splitting on commas.
func QueryList(r *http.Request, name string) []string {
	var out []string
	for _, v := range r.URL.Query()[name] {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}
