// Package config loads server settings from OVR_* environment variables.
package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Listen    string
	PublicURL string

	DatabaseURL string

	StorageURL string
	// StorageProxy forces uploads and downloads through this server even when
	// the storage backend can issue signed URLs of its own.
	StorageProxy bool
	// SignedURLTTL is how long upload and download URLs stay valid.
	SignedURLTTL time.Duration

	// SecretKey signs proxied storage URLs and the OIDC login state cookie.
	// When empty, a key is generated once and kept in the database.
	SecretKey string

	OIDC OIDC

	BootstrapOrg     string
	BootstrapProject string

	AccessTokenTTL time.Duration
	SessionTTL     time.Duration

	// LogFormat is text or json.
	LogFormat string
	LogLevel  slog.Level

	// Metrics serves Prometheus metrics on /metrics: on MetricsListen when
	// set, else on Listen.
	Metrics       bool
	MetricsListen string

	// RUM turns on real user monitoring in the web UI.
	RUM RUM
}

// RUM settings for real user monitoring in the web UI. Every value here
// goes to each browser that loads the UI.
type RUM struct {
	// Provider picks the browser SDK: openobserve, faro or otel. Empty is
	// off.
	Provider string
	// URL is where browsers send data:
	//   openobserve: the OpenObserve address, https://openobserve.example.com
	//   faro:        the Faro collector, https://alloy.example.com/collect
	//   otel:        an OTLP/HTTP traces endpoint, https://collector.example.com/v1/traces
	URL string
	// ClientToken is the OpenObserve RUM token (not the ingestion
	// passcode), or the Faro collector API key. It can only send data.
	ClientToken   string
	ApplicationID string
	Env           string
	// Percent of sessions tracked.
	SessionSampleRate float64

	// OpenObserve only: the organization, the percent of tracked sessions
	// recorded for session replay, and what replays show: allow,
	// mask-user-input or mask.
	Org              string
	ReplaySampleRate float64
	Privacy          string
}

func (r RUM) Enabled() bool { return r.Provider != "" }

type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	Scopes       []string
	// RedirectURL defaults to PublicURL + /auth/callback.
	RedirectURL string
}

func (o OIDC) Enabled() bool { return o.Issuer != "" && o.ClientID != "" }

func Load() (Config, error) {
	c := Config{
		Listen:      env("OVR_LISTEN", ":8080"),
		PublicURL:   strings.TrimRight(env("OVR_PUBLIC_URL", "http://localhost:8080"), "/"),
		DatabaseURL: env("OVR_DATABASE_URL", "sqlite://ovr.db"),
		// A plain path is a local directory; otherwise a gocloud.dev/blob URL
		// such as s3://, azblob:// or gs://.
		StorageURL:       env("OVR_STORAGE_URL", "./data/boxes"),
		SecretKey:        os.Getenv("OVR_SECRET_KEY"),
		BootstrapOrg:     env("OVR_BOOTSTRAP_ORG", "default-org"),
		BootstrapProject: env("OVR_BOOTSTRAP_PROJECT", "default-project"),
		LogFormat:        strings.ToLower(env("OVR_LOG_FORMAT", "text")),
		MetricsListen:    os.Getenv("OVR_METRICS_LISTEN"),
		OIDC: OIDC{
			Issuer:       os.Getenv("OVR_OIDC_ISSUER"),
			ClientID:     os.Getenv("OVR_OIDC_CLIENT_ID"),
			ClientSecret: os.Getenv("OVR_OIDC_CLIENT_SECRET"),
			Scopes:       strings.Fields(strings.ReplaceAll(env("OVR_OIDC_SCOPES", "openid profile email"), ",", " ")),
			RedirectURL:  os.Getenv("OVR_OIDC_REDIRECT_URL"),
		},
	}
	var err error
	if c.StorageProxy, err = envBool("OVR_STORAGE_PROXY", false); err != nil {
		return c, err
	}
	if c.SignedURLTTL, err = envDuration("OVR_SIGNED_URL_TTL", time.Hour); err != nil {
		return c, err
	}
	if c.AccessTokenTTL, err = envDuration("OVR_ACCESS_TOKEN_TTL", time.Hour); err != nil {
		return c, err
	}
	if c.SessionTTL, err = envDuration("OVR_SESSION_TTL", 12*time.Hour); err != nil {
		return c, err
	}
	if c.LogFormat != "text" && c.LogFormat != "json" {
		return c, fmt.Errorf("OVR_LOG_FORMAT: %q is not text or json", c.LogFormat)
	}
	if err := c.LogLevel.UnmarshalText([]byte(env("OVR_LOG_LEVEL", "info"))); err != nil {
		return c, fmt.Errorf("OVR_LOG_LEVEL: %q is not debug, info, warn or error", os.Getenv("OVR_LOG_LEVEL"))
	}
	if c.Metrics, err = envBool("OVR_METRICS", true); err != nil {
		return c, err
	}
	if c.RUM, err = loadRUM(); err != nil {
		return c, err
	}
	if c.OIDC.RedirectURL == "" {
		c.OIDC.RedirectURL = c.PublicURL + "/auth/callback"
	}
	return c, nil
}

func loadRUM() (RUM, error) {
	r := RUM{
		Provider:      strings.ToLower(os.Getenv("OVR_RUM_PROVIDER")),
		URL:           strings.TrimRight(os.Getenv("OVR_RUM_URL"), "/"),
		ClientToken:   os.Getenv("OVR_RUM_CLIENT_TOKEN"),
		ApplicationID: env("OVR_RUM_APPLICATION_ID", "open-vagrant-registry"),
		Env:           env("OVR_RUM_ENV", "production"),
		Org:           env("OVR_RUM_ORG", "default"),
		Privacy:       strings.ToLower(env("OVR_RUM_PRIVACY", "mask-user-input")),
	}
	var err error
	if r.SessionSampleRate, err = envPercent("OVR_RUM_SESSION_SAMPLE_RATE", 100); err != nil {
		return r, err
	}
	if r.ReplaySampleRate, err = envPercent("OVR_RUM_REPLAY_SAMPLE_RATE", 0); err != nil {
		return r, err
	}
	switch r.Privacy {
	case "allow", "mask-user-input", "mask":
	default:
		return r, fmt.Errorf("OVR_RUM_PRIVACY: %q is not allow, mask-user-input or mask", r.Privacy)
	}
	switch r.Provider {
	case "", "none":
		r.Provider = ""
		return r, nil
	case "openobserve", "faro", "otel":
	default:
		return r, fmt.Errorf("OVR_RUM_PROVIDER: %q is not openobserve, faro, otel or none", r.Provider)
	}
	u, err := url.Parse(r.URL)
	if r.URL == "" {
		return r, fmt.Errorf("OVR_RUM_URL: required with OVR_RUM_PROVIDER=%s", r.Provider)
	}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Fragment != "" || u.User != nil ||
		(r.Provider == "openobserve" && u.RawQuery != "") {
		return r, fmt.Errorf("OVR_RUM_URL: %q is not an http or https URL", r.URL)
	}
	if r.Provider == "openobserve" && r.ClientToken == "" {
		return r, fmt.Errorf("OVR_RUM_CLIENT_TOKEN: required with OVR_RUM_PROVIDER=openobserve; it is the RUM token from OpenObserve, not the ingestion passcode")
	}
	return r, nil
}

func envPercent(k string, def float64) (float64, error) {
	v := os.Getenv(k)
	if v == "" {
		return def, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 100 {
		return 0, fmt.Errorf("%s: %q is not a percentage from 0 to 100", k, v)
	}
	return f, nil
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) (bool, error) {
	v := os.Getenv(k)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: %w", k, err)
	}
	return b, nil
}

func envDuration(k string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(k)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", k, err)
	}
	return d, nil
}
