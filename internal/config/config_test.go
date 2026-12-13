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
