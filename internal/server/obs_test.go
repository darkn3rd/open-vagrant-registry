package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func TestHealthAndReady(t *testing.T) {
	e := newEnv(t, false)

	resp, err := http.Get(e.srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || strings.TrimSpace(string(body)) != "ok" {
		t.Fatalf("/healthz: %d %q", resp.StatusCode, body)
	}

	resp, err = http.Get(e.srv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	var ready struct {
		Status string
		Checks map[string]string
	}
	json.NewDecoder(resp.Body).Decode(&ready)
	resp.Body.Close()
	if resp.StatusCode != 200 || ready.Status != "ok" || ready.Checks["database"] != "ok" || ready.Checks["storage"] != "ok" {
		t.Fatalf("/readyz: %d %+v", resp.StatusCode, ready)
	}

	// With the database gone, /readyz fails without saying why.
	e.s.DB.Close()
	resp, err = http.Get(e.srv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), `"database":"unavailable"`) {
		t.Fatalf("/readyz with closed database: %d %s", resp.StatusCode, body)
	}
}

func TestRequestID(t *testing.T) {
	e := newEnv(t, false)
	idOf := func(sent string) string {
		req, _ := http.NewRequest("GET", e.srv.URL+"/healthz", nil)
		if sent != "" {
			req.Header.Set("X-Request-Id", sent)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.Header.Get("X-Request-Id")
	}
	if got := idOf(""); !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(got) {
		t.Errorf("generated request ID %q", got)
	}
	if got := idOf("trace-abc-123"); got != "trace-abc-123" {
		t.Errorf("caller's request ID not kept: %q", got)
	}
	long := strings.Repeat("x", 200)
	if got := idOf(long); got == long {
		t.Errorf("over-long request ID was kept")
	}
}

func TestMetrics(t *testing.T) {
	e := newEnv(t, true)
	e.do("GET", "/api/v2/search?q=", nil, false)
	e.do("GET", "/api/v2/box/nobody/nothing", nil, false)
	e.do("GET", "/registries", nil, false)

	// A proxied upload and download count their bytes under /_storage/*.
	data := bytes.Repeat([]byte("v"), 4096)
	put(t, e.s.Storage.UploadURL("test/metrics.box", ""), data)
	u, err := e.s.Storage.DownloadURL(context.Background(), "test/metrics.box")
	if err != nil {
		t.Fatal(err)
	}
	if got := get(t, u); !bytes.Equal(got, data) {
		t.Fatal("download differs from upload")
	}
	t.Cleanup(func() { e.s.Storage.Delete(context.Background(), "test/metrics.box") })

	m := string(get(t, e.srv.URL+"/metrics"))
	for _, want := range []string{
		`ovr_http_requests_total{code="200",method="GET",route="/api/v2/search"} 1`,
		`ovr_http_requests_total{code="404",method="GET",route="/api/v2/box/{registry}/{box}"} 1`,
		`ovr_http_requests_total{code="200",method="GET",route="ui"} 1`,
		`ovr_http_request_bytes_total{route="/_storage/*"} 4096`,
		`ovr_http_response_bytes_total{route="/_storage/*"} 4096`,
		`ovr_http_request_duration_seconds_bucket{method="PUT",route="/_storage/*",le="+Inf"} 1`,
		`go_sql_open_connections{db_name="ovr"}`,
		`go_goroutines `,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("/metrics lacks %s", want)
		}
	}
	if t.Failed() {
		for _, line := range strings.Split(m, "\n") {
			if strings.HasPrefix(line, "ovr_http_requests_total") {
				t.Log(line)
			}
		}
	}
}
