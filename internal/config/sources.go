package config

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/parsers/toml/v2"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/rawbytes"
	"github.com/knadh/koanf/v2"
)

// defaults are the settings with no source. Every key a source may set is
// here, so a key missing from this map is a typo.
var defaults = map[string]any{
	"listen":                  ":8080",
	"public_url":              "http://localhost:8080",
	"secret_key":              "",
	"secrets.keeper_url":      "",
	"database.url":            "sqlite://ovr.db",
	"storage.url":             "./data/boxes", // a path is a local directory; otherwise a gocloud.dev/blob URL
	"storage.proxy":           false,
	"storage.signed_url_ttl":  "1h",
	"bootstrap.org":           "default-org",
	"bootstrap.project":       "default-project",
	"auth.access_token_ttl":   "1h",
	"auth.session_ttl":        "12h",
	"oidc.issuer":             "",
	"oidc.client_id":          "",
	"oidc.client_secret":      "",
	"oidc.scopes":             []any{"openid", "profile", "email"},
	"oidc.redirect_url":       "",
	"log.format":              "text",
	"log.level":               "info",
	"metrics.enabled":         true,
	"metrics.listen":          "",
	"rum.provider":            "",
	"rum.url":                 "",
	"rum.client_token":        "",
	"rum.application_id":      "open-vagrant-registry",
	"rum.env":                 "production",
	"rum.session_sample_rate": 100,
	"rum.replay_sample_rate":  0,
	"rum.org":                 "default",
	"rum.privacy":             "mask-user-input",
}

// remoteKeys may appear only in the config file or the environment: they
// say where the remote document is.
var remoteKeys = map[string]bool{
	"remote.provider": true, "remote.key": true, "remote.format": true, "remote.timeout": true,
	"remote.address": true, "remote.token": true, "remote.endpoints": true,
	"remote.username": true, "remote.password": true,
	"remote.tls.ca_file": true, "remote.tls.cert_file": true, "remote.tls.key_file": true,
}

// envNames maps each setting to its environment variable.
var envNames = map[string]string{
	"listen":                  "OVR_LISTEN",
	"public_url":              "OVR_PUBLIC_URL",
	"secret_key":              "OVR_SECRET_KEY",
	"secrets.keeper_url":      "OVR_SECRETS_KEEPER",
	"database.url":            "OVR_DATABASE_URL",
	"storage.url":             "OVR_STORAGE_URL",
	"storage.proxy":           "OVR_STORAGE_PROXY",
	"storage.signed_url_ttl":  "OVR_SIGNED_URL_TTL",
	"bootstrap.org":           "OVR_BOOTSTRAP_ORG",
	"bootstrap.project":       "OVR_BOOTSTRAP_PROJECT",
	"auth.access_token_ttl":   "OVR_ACCESS_TOKEN_TTL",
	"auth.session_ttl":        "OVR_SESSION_TTL",
	"oidc.issuer":             "OVR_OIDC_ISSUER",
	"oidc.client_id":          "OVR_OIDC_CLIENT_ID",
	"oidc.client_secret":      "OVR_OIDC_CLIENT_SECRET",
	"oidc.scopes":             "OVR_OIDC_SCOPES",
	"oidc.redirect_url":       "OVR_OIDC_REDIRECT_URL",
	"log.format":              "OVR_LOG_FORMAT",
	"log.level":               "OVR_LOG_LEVEL",
	"metrics.enabled":         "OVR_METRICS",
	"metrics.listen":          "OVR_METRICS_LISTEN",
	"rum.provider":            "OVR_RUM_PROVIDER",
	"rum.url":                 "OVR_RUM_URL",
	"rum.client_token":        "OVR_RUM_CLIENT_TOKEN",
	"rum.application_id":      "OVR_RUM_APPLICATION_ID",
	"rum.env":                 "OVR_RUM_ENV",
	"rum.session_sample_rate": "OVR_RUM_SESSION_SAMPLE_RATE",
	"rum.replay_sample_rate":  "OVR_RUM_REPLAY_SAMPLE_RATE",
	"rum.org":                 "OVR_RUM_ORG",
	"rum.privacy":             "OVR_RUM_PRIVACY",
	"remote.provider":         "OVR_REMOTE_PROVIDER",
	"remote.key":              "OVR_REMOTE_KEY",
	"remote.format":           "OVR_REMOTE_FORMAT",
	"remote.timeout":          "OVR_REMOTE_TIMEOUT",
	"remote.address":          "OVR_REMOTE_ADDRESS",
	"remote.token":            "OVR_REMOTE_TOKEN",
	"remote.endpoints":        "OVR_REMOTE_ENDPOINTS",
	"remote.username":         "OVR_REMOTE_USERNAME",
	"remote.password":         "OVR_REMOTE_PASSWORD",
	"remote.tls.ca_file":      "OVR_REMOTE_TLS_CA_FILE",
	"remote.tls.cert_file":    "OVR_REMOTE_TLS_CERT_FILE",
	"remote.tls.key_file":     "OVR_REMOTE_TLS_KEY_FILE",
}

// secretKeys are redacted by Dump.
var secretKeys = map[string]bool{
	"secret_key": true, "oidc.client_secret": true, "rum.client_token": true,
	"remote.token": true, "remote.password": true,
}

// label names a setting the way people set it: the key and its variable.
func label(key string) string {
	if e, ok := envNames[key]; ok {
		return key + " (" + e + ")"
	}
	return key
}

// parserFor picks the parser for a file name or format.
func parserFor(name string) (koanf.Parser, error) {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "yaml", "yml":
		return yaml.Parser(), nil
	case "json":
		return json.Parser(), nil
	case "toml":
		return toml.Parser(), nil
	}
	return nil, fmt.Errorf("%s: unknown format; use .yaml, .yml, .json or .toml", name)
}

// envLayer holds the OVR_* variables that are set and not empty.
func envLayer() map[string]any {
	m := map[string]any{}
	for key, name := range envNames {
		if v := os.Getenv(name); v != "" {
			m[key] = v
		}
	}
	return m
}

// load merges the sources into one koanf instance.
func load(path string) (*koanf.Koanf, []string, error) {
	k := koanf.New(".")
	if err := k.Load(confmap.Provider(defaults, "."), nil); err != nil {
		return nil, nil, err
	}
	sources := []string{"defaults"}

	if path != "" {
		p, err := parserFor(path)
		if err != nil {
			return nil, nil, err
		}
		if err := k.Load(file.Provider(path), p); err != nil {
			return nil, nil, fmt.Errorf("config file %s: %w", path, err)
		}
		if err := checkKeys(k, path, true); err != nil {
			return nil, nil, err
		}
		sources = append(sources, "file "+path)
	}

	env := envLayer()
	// Where the remote document is comes from the file and the environment.
	where := koanf.New(".")
	where.Load(confmap.Provider(k.Cut("remote").All(), "."), nil)
	where.Load(confmap.Provider(prefixed(env, "remote."), "."), nil)
	if r, err := remoteFrom(settings{where}); err != nil {
		return nil, nil, err
	} else if r != nil {
		ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
		defer cancel()
		doc, err := r.fetch(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", r, err)
		}
		p, err := parserFor("x." + r.format)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", r, err)
		}
		layer := koanf.New(".")
		if err := layer.Load(rawbytes.Provider(doc), p); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", r, err)
		}
		if err := checkKeys(layer, r.String(), false); err != nil {
			return nil, nil, err
		}
		k.Merge(layer)
		sources = append(sources, r.String())
	}

	if len(env) > 0 {
		k.Load(confmap.Provider(env, "."), nil)
		sources = append(sources, "environment")
	}
	return k, sources, nil
}

func prefixed(m map[string]any, prefix string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if strings.HasPrefix(k, prefix) {
			out[strings.TrimPrefix(k, prefix)] = v
		}
	}
	return out
}

// checkKeys rejects keys no setting has, so a typo is not silently
// ignored. The otel section takes any OTEL_* name.
func checkKeys(k *koanf.Koanf, source string, remoteOK bool) error {
	for _, key := range k.Keys() {
		switch {
		case key == "otel" || strings.HasPrefix(key, "otel."):
		case remoteKeys[key]:
			if !remoteOK {
				return fmt.Errorf("%s: %q belongs in the config file; a remote document cannot name another", source, key)
			}
		default:
			if _, ok := defaults[key]; !ok {
				return fmt.Errorf("%s: unknown setting %q", source, key)
			}
		}
	}
	return nil
}

// settings reads typed values, naming the setting in each error.
type settings struct{ k *koanf.Koanf }

func (s settings) str(key string) string {
	v := s.k.Get(key)
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func (s settings) list(key string) []string {
	if l, ok := s.k.Get(key).([]any); ok {
		out := make([]string, 0, len(l))
		for _, v := range l {
			out = append(out, fmt.Sprint(v))
		}
		return out
	}
	return strings.Fields(strings.ReplaceAll(s.str(key), ",", " "))
}

func (s settings) boolean(key string) (bool, error) {
	if b, ok := s.k.Get(key).(bool); ok {
		return b, nil
	}
	b, err := strconv.ParseBool(s.str(key))
	if err != nil {
		return false, fmt.Errorf("%s: %q is not true or false", label(key), s.str(key))
	}
	return b, nil
}

func (s settings) duration(key string) (time.Duration, error) {
	d, err := time.ParseDuration(s.str(key))
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a duration such as 90s, 30m or 12h", label(key), s.str(key))
	}
	return d, nil
}

func (s settings) percent(key string) (float64, error) {
	f, err := strconv.ParseFloat(s.str(key), 64)
	if err != nil || f < 0 || f > 100 {
		return 0, fmt.Errorf("%s: %q is not a percentage from 0 to 100", label(key), s.str(key))
	}
	return f, nil
}

// otel turns the otel section into OTEL_* names: exporter_otlp_endpoint
// becomes OTEL_EXPORTER_OTLP_ENDPOINT.
func (s settings) otel() map[string]string {
	out := map[string]string{}
	for k, v := range s.k.Cut("otel").All() {
		out["OTEL_"+strings.ToUpper(strings.ReplaceAll(k, ".", "_"))] = fmt.Sprint(v)
	}
	return out
}

// dump lists the merged settings with secrets and URL passwords hidden,
// one "key = value" line each, sorted. The remote section is left out.
func dump(k *koanf.Koanf) []string {
	var lines []string
	for key, v := range k.All() {
		if m, ok := v.(map[string]any); strings.HasPrefix(key, "remote.") || ok && len(m) == 0 {
			continue
		}
		val := fmt.Sprint(v)
		switch {
		case secretKeys[key] && val != "":
			val = "(hidden)"
		case key == "secrets.keeper_url" && strings.HasPrefix(val, "base64key://") && val != "base64key://":
			val = "base64key://(hidden)"
		case strings.HasPrefix(key, "otel.") && strings.Contains(key, "header") && val != "":
			val = "(hidden)"
		default:
			val = hidePassword(val)
		}
		lines = append(lines, key+" = "+val)
	}
	sort.Strings(lines)
	return lines
}

// hidePassword replaces the password in a URL such as a database URL.
func hidePassword(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	if _, ok := u.User.Password(); ok {
		u.User = url.UserPassword(u.User.Username(), "xxxxx")
		return u.String()
	}
	return s
}
