// Command ovr runs Open Vagrant Registry.
//
//	ovr [--config FILE] serve
//	ovr [--config FILE] config
//	ovr [--config FILE] admin create-service-principal -name ci [-org default-org] [-project default-project] [-role contributor]
//	ovr [--config FILE] admin grant -email someone@example.com -role owner [-org default-org]
//
// Settings come from a config file (--config, or OVR_CONFIG), a Consul or
// etcd document the file names, and OVR_* environment variables; see
// README.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/darkn3rd/open-vagrant-registry/internal/config"
	"github.com/darkn3rd/open-vagrant-registry/internal/obs"
	"github.com/darkn3rd/open-vagrant-registry/internal/server"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ovr:", err)
		os.Exit(1)
	}
}

func usage() error {
	return errors.New("usage: ovr [--config FILE] serve | config | admin create-service-principal ... | admin grant ...")
}

// configPath takes --config FILE, --config=FILE or -c FILE out of args,
// wherever they are; OVR_CONFIG is the default.
func configPath(args []string) (string, []string, error) {
	path := os.Getenv("OVR_CONFIG")
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--config" || a == "-config" || a == "-c":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("%s needs a file", a)
			}
			path = args[i+1]
			i++
		case strings.HasPrefix(a, "--config=") || strings.HasPrefix(a, "-config="):
			path = a[strings.Index(a, "=")+1:]
		default:
			rest = append(rest, a)
		}
	}
	return path, rest, nil
}

func run(args []string) error {
	path, args, err := configPath(args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usage()
	}
	if args[0] == "config" {
		return showConfig(path)
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if err := obs.SetupLogging(cfg.LogFormat, cfg.LogLevel); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "serve":
		return serve(ctx, cfg)
	case "admin":
		if len(args) < 2 {
			return usage()
		}
		switch args[1] {
		case "create-service-principal":
			return createSP(ctx, cfg, args[2:])
		case "grant":
			return grant(ctx, cfg, args[2:])
		}
	}
	return usage()
}

// showConfig prints the merged settings and where they came from, with
// secrets hidden.
func showConfig(path string) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	fmt.Println("# sources, lowest first:", strings.Join(cfg.Sources, ", "))
	for _, l := range cfg.Shown {
		fmt.Println(l)
	}
	return nil
}

func serve(ctx context.Context, cfg config.Config) error {
	cfg.ApplyOTEL()
	tracing, stopTracing, err := obs.SetupTracing(ctx)
	if err != nil {
		return err
	}
	defer func() {
		flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := stopTracing(flush); err != nil {
			slog.Warn("flushing traces", "err", err)
		}
	}()
	slog.Info("settings loaded", "sources", strings.Join(cfg.Sources, ", "))
	if tracing.Enabled {
		slog.Info("tracing on", "exporter", tracing.Exporter, "protocol", tracing.Protocol)
	}

	s, err := server.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	if s.OIDC == nil {
		slog.Warn("OIDC is not configured (oidc.issuer and oidc.client_id, or OVR_OIDC_ISSUER and OVR_OIDC_CLIENT_ID): UI login is disabled; only service principal tokens work")
	}
	go s.Purge(ctx)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
	}
	servers := []*http.Server{srv}
	errc := make(chan error, 2)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("open-vagrant-registry listening", "addr", cfg.Listen, "public_url", cfg.PublicURL)

	if s.Metrics != nil && cfg.MetricsListen != "" {
		mux := http.NewServeMux()
		mux.Handle("/metrics", s.Metrics.Handler())
		msrv := &http.Server{Addr: cfg.MetricsListen, Handler: mux, ReadHeaderTimeout: 30 * time.Second}
		servers = append(servers, msrv)
		go func() { errc <- msrv.ListenAndServe() }()
		slog.Info("metrics listening", "addr", cfg.MetricsListen, "path", "/metrics")
	}

	var serveErr error
	select {
	case serveErr = <-errc:
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, hs := range servers {
		if err := hs.Shutdown(shutdown); err != nil && serveErr == nil {
			serveErr = err
		}
	}
	return serveErr
}

// resolveOrgProject finds the organization (default: the bootstrap one)
// and, when projectName is set, its project.
func resolveOrgProject(ctx context.Context, s *server.Server, orgName, projectName string) (*store.Organization, *store.Project, error) {
	org := s.BootstrapOrg
	if orgName != "" {
		var err error
		if org, err = s.Store.GetOrganizationByName(ctx, orgName); err != nil {
			return nil, nil, fmt.Errorf("organization %q: %w", orgName, err)
		}
	}
	if projectName == "" {
		return org, nil, nil
	}
	p, err := s.Store.GetProjectByName(ctx, org.ID, projectName)
	if err != nil {
		return nil, nil, fmt.Errorf("project %q: %w", projectName, err)
	}
	return org, p, nil
}

func createSP(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("create-service-principal", flag.ContinueOnError)
	name := fs.String("name", "", "service principal name (required)")
	orgName := fs.String("org", "", "organization name (default: the bootstrap organization)")
	projName := fs.String("project", "", "limit the principal to this project")
	role := fs.String("role", store.RoleContributor, "admin, contributor or viewer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("-name is required")
	}
	if !store.ValidRole(*role) || *role == store.RoleOwner {
		return errors.New("-role must be admin, contributor or viewer")
	}
	cfg.OIDC = config.OIDC{} // no network calls for an admin command
	s, err := server.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	org, proj, err := resolveOrgProject(ctx, s, *orgName, *projName)
	if err != nil {
		return err
	}
	sp := &store.ServicePrincipal{OrganizationID: org.ID, Name: *name, Role: *role}
	if proj != nil {
		sp.ProjectID = proj.ID
	}
	if err := s.Store.CreateServicePrincipal(ctx, sp); err != nil {
		return err
	}
	k, secret, err := s.Store.CreateServicePrincipalKey(ctx, sp.ID)
	if err != nil {
		return err
	}
	fmt.Printf("organization_id=%s\n", org.ID)
	if proj != nil {
		fmt.Printf("project_id=%s\n", proj.ID)
	}
	fmt.Printf("HCP_CLIENT_ID=%s\nHCP_CLIENT_SECRET=%s\n", k.ClientID, secret)
	fmt.Fprintln(os.Stderr, "The secret is shown only once.")
	return nil
}

func grant(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("grant", flag.ContinueOnError)
	email := fs.String("email", "", "email of a user who has logged in (required)")
	orgName := fs.String("org", "", "organization name (default: the bootstrap organization)")
	role := fs.String("role", store.RoleOwner, "owner, admin, contributor or viewer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *email == "" || !store.ValidRole(*role) {
		return errors.New("-email and a valid -role are required")
	}
	cfg.OIDC = config.OIDC{}
	s, err := server.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	org, _, err := resolveOrgProject(ctx, s, *orgName, "")
	if err != nil {
		return err
	}
	u, err := s.Store.GetUserByEmail(ctx, *email)
	if err != nil {
		return fmt.Errorf("user %q has not logged in yet", *email)
	}
	if err := s.Store.SetMembership(ctx, org.ID, u.ID, *role); err != nil {
		return err
	}
	fmt.Printf("%s is now %s of %s\n", u.Email, *role, org.Name)
	return nil
}
