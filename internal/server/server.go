// Package server assembles the HTTP server from config.
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/darkn3rd/open-vagrant-registry/internal/api/hcp"
	"github.com/darkn3rd/open-vagrant-registry/internal/api/mgmt"
	"github.com/darkn3rd/open-vagrant-registry/internal/api/vagrantcloud"
	"github.com/darkn3rd/open-vagrant-registry/internal/auth"
	"github.com/darkn3rd/open-vagrant-registry/internal/config"
	"github.com/darkn3rd/open-vagrant-registry/internal/db"
	"github.com/darkn3rd/open-vagrant-registry/internal/registry"
	"github.com/darkn3rd/open-vagrant-registry/internal/storage"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
	"github.com/darkn3rd/open-vagrant-registry/internal/web"
)

type Server struct {
	Config  config.Config
	DB      *db.DB
	Store   *store.Store
	Storage *storage.Storage
	Service *registry.Service
	OIDC    *auth.OIDC
	// BootstrapOrg and BootstrapProject exist from first start.
	BootstrapOrg     *store.Organization
	BootstrapProject *store.Project
}

// Open connects to the database, migrates it, and opens storage.
func Open(ctx context.Context, c config.Config) (*Server, error) {
	d, err := db.Open(c.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := d.Migrate(ctx); err != nil {
		d.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	st := store.New(d)
	s := &Server{Config: c, DB: d, Store: st}

	secret := c.SecretKey
	if secret == "" {
		b := make([]byte, 32)
		rand.Read(b)
		if secret, err = st.SetSettingIfAbsent(ctx, "secret_key", hex.EncodeToString(b)); err != nil {
			return nil, err
		}
	}

	s.Storage, err = storage.Open(ctx, storage.Options{
		URL: c.StorageURL, PublicURL: c.PublicURL, Secret: []byte(secret), Proxy: c.StorageProxy, TTL: c.SignedURLTTL,
	})
	if err != nil {
		d.Close()
		return nil, err
	}
	s.Service = registry.New(st, s.Storage, c.PublicURL)

	if err := s.bootstrap(ctx); err != nil {
		s.Close()
		return nil, fmt.Errorf("bootstrap: %w", err)
	}

	if c.OIDC.Enabled() {
		s.OIDC, err = auth.NewOIDC(ctx, st, c, []byte(secret))
		if err != nil {
			s.Close()
			return nil, err
		}
		s.OIDC.BootstrapOrgID = s.BootstrapOrg.ID
	}
	return s, nil
}

func (s *Server) bootstrap(ctx context.Context) error {
	org, err := s.Store.GetOrganizationByName(ctx, s.Config.BootstrapOrg)
	if errors.Is(err, store.ErrNotFound) {
		org, err = s.Store.CreateOrganization(ctx, s.Config.BootstrapOrg)
	}
	if err != nil {
		return err
	}
	proj, err := s.Store.GetProjectByName(ctx, org.ID, s.Config.BootstrapProject)
	if errors.Is(err, store.ErrNotFound) {
		proj, err = s.Store.CreateProject(ctx, org.ID, s.Config.BootstrapProject, "")
	}
	if err != nil {
		return err
	}
	s.BootstrapOrg, s.BootstrapProject = org, proj
	return nil
}

func (s *Server) Close() {
	if s.Storage != nil {
		s.Storage.Close()
	}
	s.DB.Close()
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	// Vagrant sends HEAD before fetching metadata and box files.
	r.Use(middleware.RealIP, middleware.RequestID, middleware.Recoverer, middleware.GetHead)
	r.Use(requestLog)

	// Storage URLs are self-authorizing; keep them outside auth.
	r.Handle(storage.ProxyPrefix+"*", s.Storage)
	r.Post("/oauth2/token", auth.TokenEndpoint(s.Store, s.Config.AccessTokenTTL))

	authn := &auth.Authenticator{Store: s.Store, OIDC: s.OIDC}
	r.Group(func(r chi.Router) {
		r.Use(authn.Middleware)

		if s.OIDC != nil {
			r.Get("/auth/login", s.OIDC.Login)
			r.Get("/auth/callback", s.OIDC.Callback)
		}
		r.Post("/auth/logout", auth.Logout(s.Store))
		r.Get("/auth/logout", auth.Logout(s.Store))

		r.Mount(hcp.Prefix, hcp.New(s.Service).Routes())
		r.Mount(mgmt.Prefix, mgmt.New(s.Store, s.OIDC != nil).Routes())

		vc := vagrantcloud.New(s.Service)
		r.Mount("/api/v1", vc.Routes(1))
		r.Mount("/api/v2", vc.Routes(2))
		vc.DownloadRoutes(r)
		// `vagrant box add org/box` also tries {server}/{org}/{box}; the UI
		// owns every other path.
		ui := web.Handler()
		r.Get("/{registry}/{box}", vc.MetadataOrUI(ui))
		r.NotFound(ui.ServeHTTP)
	})
	return r
}

func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", ww.Status(), "bytes", ww.BytesWritten(), "dur", time.Since(start).Round(time.Millisecond))
	})
}

// Purge removes expired tokens periodically until ctx ends.
func (s *Server) Purge(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Store.PurgeExpiredTokens(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("purge expired tokens", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
