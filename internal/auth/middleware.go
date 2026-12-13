package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

const (
	SessionCookie = "ovr_session"
	// CSRFHeader must accompany state-changing requests made with the
	// session cookie. The UI sends it on every request.
	CSRFHeader = "X-OVR-Request"
)

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// Authenticator resolves the caller of each request.
type Authenticator struct {
	Store *store.Store
	// OIDC, when set, also accepts ID tokens from the identity provider as
	// bearer tokens (useful for CI with workload identity).
	OIDC *OIDC
}

var errBadToken = errors.New("invalid or expired token")

// Middleware attaches the Principal to the request context. A bad bearer
// token is rejected with 401; a stale session cookie is cleared and the
// request continues anonymously.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if tok := bearer(r); tok != "" {
			p, err := a.fromToken(ctx, tok)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				http.Error(w, `{"code":16,"message":"invalid or expired token","details":[]}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(ctx, p)))
			return
		}
		if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
			p, err := a.fromToken(ctx, c.Value)
			if err == nil && p.User != nil {
				// Cookie-authenticated writes must carry a header that a
				// cross-site form cannot set.
				if !safeMethod(r.Method) && r.Header.Get(CSRFHeader) == "" {
					http.Error(w, `{"code":7,"message":"missing `+CSRFHeader+` header","details":[]}`, http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r.WithContext(WithPrincipal(ctx, p)))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
		}
		next.ServeHTTP(w, r)
	})
}

// bearer reads the Authorization header, falling back to the access_token
// query parameter that `vagrant box add` appends to box URLs.
func bearer(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
			return strings.TrimSpace(h[7:])
		}
	}
	return r.URL.Query().Get("access_token")
}

func (a *Authenticator) fromToken(ctx context.Context, raw string) (*Principal, error) {
	t, err := a.Store.LookupToken(ctx, raw)
	if err == nil {
		return a.principal(ctx, t.UserID, t.ServicePrincipalID)
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if a.OIDC != nil && strings.Count(raw, ".") == 2 {
		u, err := a.OIDC.UserFromIDToken(ctx, raw)
		if err != nil {
			return nil, errBadToken
		}
		return &Principal{User: u}, nil
	}
	return nil, errBadToken
}

func (a *Authenticator) principal(ctx context.Context, userID, spID string) (*Principal, error) {
	if userID != "" {
		u, err := a.Store.GetUser(ctx, userID)
		if err != nil {
			return nil, errBadToken
		}
		return &Principal{User: u}, nil
	}
	sp, err := a.Store.GetServicePrincipal(ctx, spID)
	if err != nil {
		return nil, errBadToken
	}
	return &Principal{ServicePrincipal: sp}, nil
}
