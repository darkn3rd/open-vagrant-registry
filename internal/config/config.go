// Package config loads server settings. They come from, lowest first:
// built-in defaults, a config file (YAML, JSON or TOML), a document in
// Consul KV or etcd named by the file, and OVR_* environment variables.
package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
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
	// SecretsKeeper is a gocloud.dev/secrets URL, such as
	// hashivault://ovr or awskms://alias/ovr, that encrypts the generated
	// key in the database. Empty keeps it unencrypted.
	SecretsKeeper string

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

	// OTEL holds OTEL_* variables from the otel section, for the
	// OpenTelemetry SDK: see ApplyOTEL.
	OTEL map[string]string

	// Sources names where settings came from, lowest first.
	Sources []string
	// Shown is every setting as "key = value", secrets hidden.
	Shown []string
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

func Load(path string) (Config, error) {
	k, sources, err := load(path)
	if err != nil {
		return Config{}, err
	}
	s := settings{k}
	c := Config{
		Listen:           s.str("listen"),
		PublicURL:        strings.TrimRight(s.str("public_url"), "/"),
		DatabaseURL:      s.str("database.url"),
		StorageURL:       s.str("storage.url"),
		SecretKey:        s.str("secret_key"),
		SecretsKeeper:    s.str("secrets.keeper_url"),
		BootstrapOrg:     s.str("bootstrap.org"),
		BootstrapProject: s.str("bootstrap.project"),
		LogFormat:        strings.ToLower(s.str("log.format")),
		MetricsListen:    s.str("metrics.listen"),
		OIDC: OIDC{
			Issuer:       s.str("oidc.issuer"),
			ClientID:     s.str("oidc.client_id"),
			ClientSecret: s.str("oidc.client_secret"),
			Scopes:       s.list("oidc.scopes"),
			RedirectURL:  s.str("oidc.redirect_url"),
		},
		OTEL:    s.otel(),
		Sources: sources,
		Shown:   dump(k),
	}
	if c.StorageProxy, err = s.boolean("storage.proxy"); err != nil {
		return c, err
	}
	if c.SignedURLTTL, err = s.duration("storage.signed_url_ttl"); err != nil {
		return c, err
	}
	if c.AccessTokenTTL, err = s.duration("auth.access_token_ttl"); err != nil {
		return c, err
	}
	if c.SessionTTL, err = s.duration("auth.session_ttl"); err != nil {
		return c, err
	}
	if c.LogFormat != "text" && c.LogFormat != "json" {
		return c, fmt.Errorf("%s: %q is not text or json", label("log.format"), c.LogFormat)
	}
	if err := c.LogLevel.UnmarshalText([]byte(s.str("log.level"))); err != nil {
		return c, fmt.Errorf("%s: %q is not debug, info, warn or error", label("log.level"), s.str("log.level"))
	}
	if c.Metrics, err = s.boolean("metrics.enabled"); err != nil {
		return c, err
	}
	if c.SecretsKeeper != "" {
		u, err := url.Parse(c.SecretsKeeper)
		if err != nil || !keeperSchemes[u.Scheme] {
			return c, fmt.Errorf("%s: not a base64key://, hashivault://, awskms://, gcpkms:// or azurekeyvault:// URL", label("secrets.keeper_url"))
		}
	}
	if c.RUM, err = loadRUM(s); err != nil {
		return c, err
	}
	if c.OIDC.RedirectURL == "" {
		c.OIDC.RedirectURL = c.PublicURL + "/auth/callback"
	}
	return c, nil
}

// keeperSchemes are the gocloud.dev/secrets drivers the server includes.
var keeperSchemes = map[string]bool{"base64key": true, "hashivault": true, "awskms": true, "gcpkms": true, "azurekeyvault": true}

// ApplyOTEL sets the OTEL_* variables from the otel section that the
// environment does not already set, for the OpenTelemetry SDK to read.
func (c Config) ApplyOTEL() {
	for k, v := range c.OTEL {
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}

func loadRUM(s settings) (RUM, error) {
	r := RUM{
		Provider:      strings.ToLower(s.str("rum.provider")),
		URL:           strings.TrimRight(s.str("rum.url"), "/"),
		ClientToken:   s.str("rum.client_token"),
		ApplicationID: s.str("rum.application_id"),
		Env:           s.str("rum.env"),
		Org:           s.str("rum.org"),
		Privacy:       strings.ToLower(s.str("rum.privacy")),
	}
	var err error
	if r.SessionSampleRate, err = s.percent("rum.session_sample_rate"); err != nil {
		return r, err
	}
	if r.ReplaySampleRate, err = s.percent("rum.replay_sample_rate"); err != nil {
		return r, err
	}
	switch r.Privacy {
	case "allow", "mask-user-input", "mask":
	default:
		return r, fmt.Errorf("%s: %q is not allow, mask-user-input or mask", label("rum.privacy"), r.Privacy)
	}
	switch r.Provider {
	case "", "none":
		r.Provider = ""
		return r, nil
	case "openobserve", "faro", "otel":
	default:
		return r, fmt.Errorf("%s: %q is not openobserve, faro, otel or none", label("rum.provider"), r.Provider)
	}
	if r.URL == "" {
		return r, fmt.Errorf("%s: required with rum.provider %s", label("rum.url"), r.Provider)
	}
	u, err := url.Parse(r.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Fragment != "" || u.User != nil ||
		(r.Provider == "openobserve" && u.RawQuery != "") {
		return r, fmt.Errorf("%s: %q is not an http or https URL", label("rum.url"), r.URL)
	}
	if r.Provider == "openobserve" && r.ClientToken == "" {
		return r, fmt.Errorf("%s: required with rum.provider openobserve; it is the RUM token from OpenObserve, not the ingestion passcode", label("rum.client_token"))
	}
	return r, nil
}
