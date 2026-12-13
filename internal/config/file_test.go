package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/v2"
)

func write(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConfigFileFormats(t *testing.T) {
	files := map[string]string{
		"ovr.yaml": `
public_url: https://registry.example.com/
storage:
  proxy: true
  signed_url_ttl: 30m
oidc:
  scopes: [openid, email]
metrics:
  enabled: false
rum:
  session_sample_rate: 25
`,
		"ovr.json": `{"public_url": "https://registry.example.com/", "storage": {"proxy": true, "signed_url_ttl": "30m"},
 "oidc": {"scopes": ["openid", "email"]}, "metrics": {"enabled": false}, "rum": {"session_sample_rate": 25}}`,
		"ovr.toml": `
public_url = "https://registry.example.com/"
[storage]
proxy = true
signed_url_ttl = "30m"
[oidc]
scopes = ["openid", "email"]
[metrics]
enabled = false
[rum]
session_sample_rate = 25
`,
	}
	for name, body := range files {
		t.Run(name, func(t *testing.T) {
			clearEnv(t)
			c, err := Load(write(t, name, body))
			if err != nil {
				t.Fatal(err)
			}
			if c.PublicURL != "https://registry.example.com" || !c.StorageProxy || c.SignedURLTTL != 30*time.Minute ||
				strings.Join(c.OIDC.Scopes, " ") != "openid email" || c.Metrics || c.RUM.SessionSampleRate != 25 {
				t.Errorf("got %+v", c)
			}
			// Settings the file leaves out keep their defaults.
			if c.DatabaseURL != "sqlite://ovr.db" || c.Listen != ":8080" {
				t.Errorf("defaults lost: %q %q", c.DatabaseURL, c.Listen)
			}
			if got := strings.Join(c.Sources, ", "); !strings.HasPrefix(got, "defaults, file ") {
				t.Errorf("sources %q", got)
			}
		})
	}
}

func TestEnvironmentWinsOverFile(t *testing.T) {
	clearEnv(t)
	p := write(t, "ovr.yaml", "listen: \":9000\"\nlog:\n  level: debug\n")
	t.Setenv("OVR_LISTEN", ":9100")
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":9100" || c.LogLevel.String() != "DEBUG" {
		t.Errorf("listen %q level %v", c.Listen, c.LogLevel)
	}
}

func TestConfigFileErrors(t *testing.T) {
	cases := map[string][2]string{
		"unknown key":        {"ovr.yaml", "listn: \":9000\"\n"},
		"unknown section":    {"ovr.yaml", "database:\n  uri: x\n"},
		"bad value names it": {"ovr.yaml", "storage:\n  signed_url_ttl: soon\n"},
		"unknown extension":  {"ovr.ini", "listen=:9000\n"},
		"broken yaml":        {"ovr.yaml", "listen: [\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			clearEnv(t)
			_, err := Load(write(t, c[0], c[1]))
			if err == nil {
				t.Fatal("accepted")
			}
			if name == "bad value names it" && !strings.Contains(err.Error(), "storage.signed_url_ttl (OVR_SIGNED_URL_TTL)") {
				t.Errorf("error does not name the setting: %v", err)
			}
		})
	}
	clearEnv(t)
	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Error("missing file accepted")
	}
}

func TestOTELSection(t *testing.T) {
	clearEnv(t)
	p := write(t, "ovr.yaml", `
otel:
  exporter_otlp_endpoint: http://collector:4318
  exporter_otlp_headers: Authorization=Basic%20abc
  service_name: from-file
`)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.OTEL["OTEL_EXPORTER_OTLP_ENDPOINT"] != "http://collector:4318" || c.OTEL["OTEL_SERVICE_NAME"] != "from-file" {
		t.Fatalf("otel %v", c.OTEL)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SERVICE_NAME", "from-env")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "")
	c.ApplyOTEL()
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "http://collector:4318" || os.Getenv("OTEL_SERVICE_NAME") != "from-env" {
		t.Errorf("endpoint %q service %q", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), os.Getenv("OTEL_SERVICE_NAME"))
	}
	shown := strings.Join(c.Shown, "\n")
	if strings.Contains(shown, "Basic") {
		t.Errorf("OTLP headers shown: %s", shown)
	}
}

func TestShownHidesSecrets(t *testing.T) {
	clearEnv(t)
	t.Setenv("OVR_DATABASE_URL", "postgres://ovr:hunter2@db:5432/ovr")
	t.Setenv("OVR_OIDC_CLIENT_SECRET", "oidc-secret")
	t.Setenv("OVR_SECRET_KEY", "signing-key")
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	shown := strings.Join(c.Shown, "\n")
	for _, secret := range []string{"hunter2", "oidc-secret", "signing-key"} {
		if strings.Contains(shown, secret) {
			t.Errorf("%s shown", secret)
		}
	}
	if !strings.Contains(shown, "database.url = postgres://ovr:xxxxx@db:5432/ovr") {
		t.Errorf("database URL not shown with its password hidden:\n%s", shown)
	}
}

func TestRemoteSection(t *testing.T) {
	cases := map[string]struct {
		file string
		ok   bool
	}{
		"none":                  {"remote:\n  provider: none\n", true},
		"consul without a key":  {"remote:\n  provider: consul\n", false},
		"unknown provider":      {"remote:\n  provider: zookeeper\n  key: k\n", false},
		"etcd with a token":     {"remote:\n  provider: etcd\n  key: k\n  token: t\n", false},
		"consul with endpoints": {"remote:\n  provider: consul\n  key: k\n  endpoints: [a:2379]\n", false},
		"bad format":            {"remote:\n  provider: consul\n  key: k\n  format: ini\n", false},
		"cert without key":      {"remote:\n  provider: etcd\n  key: k\n  tls:\n    cert_file: c.pem\n", false},
		"unknown remote key":    {"remote:\n  provider: etcd\n  key: k\n  watch: true\n", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			clearEnv(t)
			_, err := Load(write(t, "ovr.yaml", c.file))
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok %v", err, c.ok)
			}
		})
	}
}

func TestRemoteFormatFromKey(t *testing.T) {
	for key, want := range map[string]string{"ovr/config.json": "json", "ovr/config.toml": "toml", "ovr/config": "yaml", "ovr/config.yml": "yml"} {
		k := koanf.New(".")
		k.Load(confmap.Provider(map[string]any{"provider": "consul", "key": key}, "."), nil)
		r, err := remoteFrom(settings{k})
		if err != nil {
			t.Fatal(err)
		}
		if r.format != want {
			t.Errorf("%s: format %q, want %q", key, r.format, want)
		}
	}
}

// The example file documents every setting at its default.
func TestExampleFile(t *testing.T) {
	clearEnv(t)
	got, err := Load("../../deploy/ovr.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Shown, "\n") != strings.Join(want.Shown, "\n") {
		t.Errorf("example differs from the defaults:\n%s\n---\n%s", strings.Join(got.Shown, "\n"), strings.Join(want.Shown, "\n"))
	}
	for key := range defaults {
		if !strings.Contains(strings.Join(got.Shown, "\n"), key+" = ") {
			t.Errorf("example lacks %s", key)
		}
	}
}

func TestSecretsKeeperSetting(t *testing.T) {
	clearEnv(t)
	t.Setenv("OVR_SECRETS_KEEPER", "base64key://c2VjcmV0LWtleS1tYXRlcmlhbA==")
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	shown := strings.Join(c.Shown, "\n")
	if strings.Contains(shown, "c2VjcmV0") || !strings.Contains(shown, "secrets.keeper_url = base64key://(hidden)") {
		t.Errorf("keeper key shown:\n%s", shown)
	}
	for _, bad := range []string{"vault://ovr", "ovr-key", "file:///etc/key"} {
		t.Setenv("OVR_SECRETS_KEEPER", bad)
		if _, err := Load(""); err == nil {
			t.Errorf("%s accepted", bad)
		} else if strings.Contains(err.Error(), bad) {
			t.Errorf("error repeats the URL, which may hold a key: %v", err)
		}
	}
	t.Setenv("OVR_SECRETS_KEEPER", "hashivault://ovr")
	if c, err = Load(""); err != nil || c.SecretsKeeper != "hashivault://ovr" {
		t.Errorf("hashivault: %q %v", c.SecretsKeeper, err)
	}
}
