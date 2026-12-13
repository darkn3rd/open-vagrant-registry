package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/darkn3rd/open-vagrant-registry/internal/config"
)

func TestRUMOptionsInUI(t *testing.T) {
	e := newEnv(t, false)
	page := func() string {
		rec := httptest.NewRecorder()
		e.s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/registries", nil))
		return rec.Body.String()
	}
	if strings.Contains(page(), "ovr-options") {
		t.Error("UI carries RUM options with RUM off")
	}

	e.s.Config.RUM = config.RUM{Provider: "openobserve", URL: "http://o2:5080", ClientToken: "rum-token", ApplicationID: "ovr",
		Env: "test", Org: "default", SessionSampleRate: 50, ReplaySampleRate: 10, Privacy: "mask"}
	got := page()
	for _, want := range []string{`"provider":"openobserve"`, `"url":"http://o2:5080"`, `"clientToken":"rum-token"`,
		`"sessionSampleRate":50`, `"sessionReplaySampleRate":10`, `"defaultPrivacyLevel":"mask"`, `"service":"open-vagrant-registry-ui"`} {
		if !strings.Contains(got, want) {
			t.Errorf("UI lacks %s", want)
		}
	}

	// Replay settings are OpenObserve's alone.
	e.s.Config.RUM.Provider = "faro"
	if got := page(); strings.Contains(got, "sessionReplaySampleRate") || !strings.Contains(got, `"provider":"faro"`) {
		t.Errorf("faro options wrong: %s", got[strings.Index(got, "ovr-options"):])
	}
}
