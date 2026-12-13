package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/darkn3rd/open-vagrant-registry/internal/config"
	"github.com/darkn3rd/open-vagrant-registry/internal/obs"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

const stateCookie = "ovr_oidc"

// OIDC runs the browser login against an OpenID Connect provider and turns
// verified identities into users.
type OIDC struct {
	store    *store.Store
	client   *http.Client
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    oauth2.Config
	secret   []byte
	issuer   string
	ttl      time.Duration
	secure   bool
	// BootstrapOrgID receives the very first user to log in, as owner.
	BootstrapOrgID string
}

func NewOIDC(ctx context.Context, st *store.Store, c config.Config, secret []byte) (*OIDC, error) {
	// Discovery, key fetches and the code exchange go through a client that
	// traces its requests.
	client := &http.Client{Transport: obs.TraceTransport(nil), Timeout: 30 * time.Second}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, client), c.OIDC.Issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery for %s: %w", c.OIDC.Issuer, err)
	}
	scopes := c.OIDC.Scopes
	if !contains(scopes, oidc.ScopeOpenID) {
		scopes = append([]string{oidc.ScopeOpenID}, scopes...)
	}
	return &OIDC{
		store:    st,
		client:   client,
		provider: p,
		verifier: p.Verifier(&oidc.Config{ClientID: c.OIDC.ClientID}),
		oauth: oauth2.Config{
			ClientID:     c.OIDC.ClientID,
			ClientSecret: c.OIDC.ClientSecret,
			Endpoint:     p.Endpoint(),
			RedirectURL:  c.OIDC.RedirectURL,
			Scopes:       scopes,
		},
		secret: secret,
		issuer: c.OIDC.Issuer,
		ttl:    c.SessionTTL,
		secure: strings.HasPrefix(c.PublicURL, "https://"),
	}, nil
}

type loginState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Redirect string `json:"r"`
	Exp      int64  `json:"e"`
}

// Login redirects to the identity provider. ?redirect= names a local path
// to return to afterwards.
func (o *OIDC) Login(w http.ResponseWriter, r *http.Request) {
	st := loginState{
		State:    randString(),
		Nonce:    randString(),
		Verifier: oauth2.GenerateVerifier(),
		Redirect: localPath(r.URL.Query().Get("redirect")),
		Exp:      time.Now().Add(10 * time.Minute).Unix(),
	}
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Value: o.seal(st), Path: "/auth/", MaxAge: 600,
		HttpOnly: true, Secure: o.secure, SameSite: http.SameSiteLaxMode,
	})
	u := o.oauth.AuthCodeURL(st.State, oidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier))
	http.Redirect(w, r, u, http.StatusFound)
}

// Callback finishes the login and starts a session.
func (o *OIDC) Callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := r.Cookie(stateCookie)
	if err != nil {
		http.Error(w, "login session expired, please try again", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Value: "", Path: "/auth/", MaxAge: -1})
	st, ok := o.open(c.Value)
	if !ok || st.State != r.URL.Query().Get("state") || time.Now().Unix() > st.Exp {
		http.Error(w, "invalid login state, please try again", http.StatusBadRequest)
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		http.Error(w, "login failed: "+e+" "+r.URL.Query().Get("error_description"), http.StatusUnauthorized)
		return
	}
	tok, err := o.oauth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, o.client), r.URL.Query().Get("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		slog.Warn("oidc code exchange failed", "err", err)
		http.Error(w, "login failed", http.StatusUnauthorized)
		return
	}
	rawID, _ := tok.Extra("id_token").(string)
	idt, err := o.verifier.Verify(ctx, rawID)
	if err != nil || idt.Nonce != st.Nonce {
		slog.Warn("oidc id token rejected", "err", err)
		http.Error(w, "login failed", http.StatusUnauthorized)
		return
	}
	u, err := o.userFromToken(ctx, idt)
	if err != nil {
		slog.Error("oidc user upsert failed", "err", err)
		http.Error(w, "login failed", http.StatusInternalServerError)
		return
	}
	raw, _, err := o.store.CreateToken(ctx, store.TokenSession, u.ID, "", o.ttl)
	if err != nil {
		http.Error(w, "login failed", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: raw, Path: "/", MaxAge: int(o.ttl.Seconds()),
		HttpOnly: true, Secure: o.secure, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, st.Redirect, http.StatusFound)
}

// Logout ends the session.
func Logout(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(SessionCookie); err == nil {
			st.DeleteToken(r.Context(), c.Value)
		}
		http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
		http.Redirect(w, r, "/", http.StatusFound)
	}
}

// UserFromIDToken verifies a raw ID token issued to this client.
func (o *OIDC) UserFromIDToken(ctx context.Context, raw string) (*store.User, error) {
	idt, err := o.verifier.Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	return o.userFromToken(ctx, idt)
}

func (o *OIDC) userFromToken(ctx context.Context, idt *oidc.IDToken) (*store.User, error) {
	var claims struct {
		Email             string `json:"email"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idt.Claims(&claims); err != nil {
		return nil, err
	}
	name := claims.Name
	if name == "" {
		name = claims.PreferredUsername
	}
	u, _, err := o.store.UpsertUser(ctx, idt.Issuer, idt.Subject, claims.Email, name)
	if err != nil {
		return nil, err
	}
	return u, o.bootstrap(ctx, u)
}

// bootstrap makes the first user to ever log in the owner of the bootstrap
// organization, so a fresh install can be administered.
func (o *OIDC) bootstrap(ctx context.Context, u *store.User) error {
	if o.BootstrapOrgID == "" {
		return nil
	}
	n, err := o.store.CountMemberships(ctx)
	if err != nil || n > 0 {
		return err
	}
	slog.Info("first login: granting owner of bootstrap organization", "user", u.Email)
	return o.store.SetMembership(ctx, o.BootstrapOrgID, u.ID, store.RoleOwner)
}

func (o *OIDC) seal(st loginState) string {
	b, _ := json.Marshal(st)
	m := hmac.New(sha256.New, o.secret)
	m.Write(b)
	return base64.RawURLEncoding.EncodeToString(b) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (o *OIDC) open(v string) (loginState, bool) {
	var st loginState
	body, sig, ok := strings.Cut(v, ".")
	if !ok {
		return st, false
	}
	b, err1 := base64.RawURLEncoding.DecodeString(body)
	s, err2 := base64.RawURLEncoding.DecodeString(sig)
	if err1 != nil || err2 != nil {
		return st, false
	}
	m := hmac.New(sha256.New, o.secret)
	m.Write(b)
	if !hmac.Equal(m.Sum(nil), s) {
		return st, false
	}
	return st, json.Unmarshal(b, &st) == nil
}

// localPath keeps post-login redirects on this site.
func localPath(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/"
	}
	return p
}

func randString() string {
	b := make([]byte, 24)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
