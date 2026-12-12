package auth

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

// TokenEndpoint implements the OAuth2 client_credentials grant for service
// principal keys. Vagrant reaches it with HCP_CLIENT_ID, HCP_CLIENT_SECRET
// and HCP_AUTH_URL pointing at this server.
func TokenEndpoint(st *store.Store, ttl time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			tokenError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if gt := r.PostForm.Get("grant_type"); gt != "client_credentials" {
			tokenError(w, http.StatusBadRequest, "unsupported_grant_type")
			return
		}
		id, secret, ok := r.BasicAuth()
		if !ok {
			id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
		}
		if id == "" || secret == "" {
			w.Header().Set("WWW-Authenticate", `Basic realm="ovr"`)
			tokenError(w, http.StatusUnauthorized, "invalid_client")
			return
		}
		sp, err := st.VerifyClientCredentials(r.Context(), id, secret)
		if err != nil {
			tokenError(w, http.StatusUnauthorized, "invalid_client")
			return
		}
		raw, _, err := st.CreateToken(r.Context(), store.TokenAccess, "", sp.ID, ttl)
		if err != nil {
			tokenError(w, http.StatusInternalServerError, "server_error")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]any{
			"access_token": raw,
			"token_type":   "Bearer",
			"expires_in":   int(ttl.Seconds()),
		})
	}
}

func tokenError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": code})
}
