package obs

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// captureLog sends slog output to a buffer as JSON for the test's duration.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestRecoverLogsPanicWithRequestID(t *testing.T) {
	logs := captureLog(t)
	r := chi.NewRouter()
	var m *Metrics // metrics off: the middleware still logs
	r.Use(RequestID, m.Middleware, Recover)
	r.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("kaboom") })

	req := httptest.NewRequest("GET", "/boom?sig=secret", nil)
	req.Header.Set(RequestIDHeader, "req-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", w.Code)
	}
	var panicLine, httpLine map[string]any
	for _, l := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var rec map[string]any
		if err := json.Unmarshal([]byte(l), &rec); err != nil {
			t.Fatalf("log line is not JSON: %s", l)
		}
		switch rec["msg"] {
		case "panic":
			panicLine = rec
		case "http":
			httpLine = rec
		}
	}
	if panicLine["err"] != "kaboom" || panicLine["request_id"] != "req-1" || !strings.Contains(panicLine["stack"].(string), "obs_test.go") {
		t.Errorf("panic log: %v", panicLine)
	}
	if httpLine["status"] != float64(500) || httpLine["request_id"] != "req-1" || httpLine["path"] != "/boom" {
		t.Errorf("request log: %v", httpLine)
	}
	if strings.Contains(logs.String(), "secret") {
		t.Error("query string reached the log")
	}
}

func TestProbesLogAtDebug(t *testing.T) {
	logs := captureLog(t)
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil))) // info and above
	r := chi.NewRouter()
	var m *Metrics
	r.Use(m.Middleware)
	r.Get("/healthz", func(http.ResponseWriter, *http.Request) {})
	r.Get("/x", func(http.ResponseWriter, *http.Request) {})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x", nil))
	if strings.Contains(logs.String(), "/healthz") || !strings.Contains(logs.String(), `"path":"/x"`) {
		t.Errorf("logs: %s", logs)
	}
}

func TestSetupLogging(t *testing.T) {
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	if err := SetupLogging("xml", slog.LevelInfo); err == nil {
		t.Error("xml format accepted")
	}
	if err := SetupLogging("json", slog.LevelWarn); err != nil {
		t.Fatal(err)
	}
	if slog.Default().Enabled(t.Context(), slog.LevelInfo) {
		t.Error("info enabled at warn level")
	}
}
