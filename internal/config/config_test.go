package config

import (
	"log/slog"
	"testing"
)

func TestLogAndMetricsSettings(t *testing.T) {
	for _, k := range []string{"OVR_LOG_FORMAT", "OVR_LOG_LEVEL", "OVR_METRICS", "OVR_METRICS_LISTEN"} {
		t.Setenv(k, "") // empty counts as unset
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.LogFormat != "text" || c.LogLevel != slog.LevelInfo || !c.Metrics || c.MetricsListen != "" {
		t.Errorf("defaults: format %q level %v metrics %v listen %q", c.LogFormat, c.LogLevel, c.Metrics, c.MetricsListen)
	}

	t.Setenv("OVR_LOG_FORMAT", "JSON")
	t.Setenv("OVR_LOG_LEVEL", "debug")
	t.Setenv("OVR_METRICS", "false")
	t.Setenv("OVR_METRICS_LISTEN", ":9090")
	if c, err = Load(); err != nil {
		t.Fatal(err)
	}
	if c.LogFormat != "json" || c.LogLevel != slog.LevelDebug || c.Metrics || c.MetricsListen != ":9090" {
		t.Errorf("set: format %q level %v metrics %v listen %q", c.LogFormat, c.LogLevel, c.Metrics, c.MetricsListen)
	}

	for k, v := range map[string]string{"OVR_LOG_FORMAT": "xml", "OVR_LOG_LEVEL": "loud", "OVR_METRICS": "maybe"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if _, err := Load(); err == nil {
				t.Errorf("%s=%s accepted", k, v)
			}
		})
	}
}

func TestRUMSettings(t *testing.T) {
	vars := []string{"OVR_RUM_PROVIDER", "OVR_RUM_URL", "OVR_RUM_CLIENT_TOKEN", "OVR_RUM_SESSION_SAMPLE_RATE",
		"OVR_RUM_REPLAY_SAMPLE_RATE", "OVR_RUM_PRIVACY"}
	cases := []struct {
		name string
		env  map[string]string
		ok   bool
	}{
		{"off by default", nil, true},
		{"none is off", map[string]string{"OVR_RUM_PROVIDER": "none"}, true},
		{"openobserve", map[string]string{"OVR_RUM_PROVIDER": "openobserve", "OVR_RUM_URL": "https://o2.example.com", "OVR_RUM_CLIENT_TOKEN": "rum"}, true},
		{"openobserve needs a token", map[string]string{"OVR_RUM_PROVIDER": "openobserve", "OVR_RUM_URL": "https://o2.example.com"}, false},
		{"faro needs no token", map[string]string{"OVR_RUM_PROVIDER": "faro", "OVR_RUM_URL": "https://alloy.example.com/collect"}, true},
		{"otel", map[string]string{"OVR_RUM_PROVIDER": "OTEL", "OVR_RUM_URL": "http://collector:4318/v1/traces"}, true},
		{"a provider needs a URL", map[string]string{"OVR_RUM_PROVIDER": "faro"}, false},
		{"unknown provider", map[string]string{"OVR_RUM_PROVIDER": "datadog", "OVR_RUM_URL": "https://x"}, false},
		{"not http", map[string]string{"OVR_RUM_PROVIDER": "otel", "OVR_RUM_URL": "collector:4318"}, false},
		{"credentials in the URL", map[string]string{"OVR_RUM_PROVIDER": "otel", "OVR_RUM_URL": "https://u:p@collector/v1/traces"}, false},
		{"rate over 100", map[string]string{"OVR_RUM_SESSION_SAMPLE_RATE": "150"}, false},
		{"rate not a number", map[string]string{"OVR_RUM_REPLAY_SAMPLE_RATE": "half"}, false},
		{"unknown privacy", map[string]string{"OVR_RUM_PRIVACY": "blur"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, k := range vars {
				t.Setenv(k, c.env[k])
			}
			r, err := loadRUM()
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok %v", err, c.ok)
			}
			if err == nil && r.Enabled() != (c.env["OVR_RUM_PROVIDER"] != "" && c.env["OVR_RUM_PROVIDER"] != "none") {
				t.Errorf("Enabled() = %v", r.Enabled())
			}
		})
	}
}
