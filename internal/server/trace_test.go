package server

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// spans records every span the server tests make. The tracer provider is
// global and libraries bind to the first one set, so it is set once here.
var spans = tracetest.NewSpanRecorder()

func TestMain(m *testing.M) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	os.Exit(m.Run())
}

// inTrace returns the ended spans that belong to the trace with this ID.
func inTrace(traceID string) []sdktrace.ReadOnlySpan {
	var out []sdktrace.ReadOnlySpan
	for _, s := range spans.Ended() {
		if s.SpanContext().TraceID().String() == traceID {
			out = append(out, s)
		}
	}
	return out
}

func TestTracing(t *testing.T) {
	e := newEnv(t, true)
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	send := func(method, u, traceID, parentID string, body []byte) int {
		t.Helper()
		req, _ := http.NewRequest(method, u, bytes.NewReader(body))
		req.Header.Set("traceparent", "00-"+traceID+"-"+parentID+"-01")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	// An API request continues the caller's trace and its queries are
	// child spans.
	const apiTrace, caller = "0af7651916cd43dd8448eb211c80319c", "b7ad6b7169203331"
	send("GET", e.srv.URL+"/api/v2/box/default-org/nothing?x=1", apiTrace, caller, nil)
	got := inTrace(apiTrace)
	var server sdktrace.ReadOnlySpan
	sqlSpans := 0
	for _, s := range got {
		if s.Name() == "GET /api/v2/box/{registry}/{box}" {
			server = s
		}
		if strings.Contains(s.InstrumentationScope().Name, "otelsql") {
			sqlSpans++
		}
	}
	if server == nil {
		t.Fatalf("no server span named after the route; spans: %v", names(got))
	}
	if server.Parent().SpanID().String() != caller {
		t.Errorf("server span parent %s, want the caller's %s", server.Parent().SpanID(), caller)
	}
	if sqlSpans == 0 {
		t.Errorf("no database spans in the trace; spans: %v", names(got))
	}
	if !strings.Contains(logs.String(), `"trace_id":"`+apiTrace+`"`) {
		t.Errorf("request log lacks the trace ID: %s", logs.String())
	}

	// A proxied upload shows the storage calls.
	const uploadTrace = "4bf92f3577b34da6a3ce929d0e0e4736"
	if code := send("PUT", e.s.Storage.UploadURL("test/trace.box", ""), uploadTrace, caller, []byte("box")); code != 200 {
		t.Fatalf("upload: %d", code)
	}
	t.Cleanup(func() { e.s.Storage.Delete(context.Background(), "test/trace.box") })
	got = inTrace(uploadTrace)
	blobSpans := 0
	for _, s := range got {
		if strings.HasPrefix(s.InstrumentationScope().Name, "gocloud.dev/blob") {
			blobSpans++
		}
	}
	if blobSpans == 0 {
		t.Errorf("no storage spans in the upload trace; spans: %v", names(got))
	}

	// Probes make no spans.
	const probeTrace = "11111111111111111111111111111111"
	send("GET", e.srv.URL+"/healthz", probeTrace, caller, nil)
	if got := inTrace(probeTrace); len(got) != 0 {
		t.Errorf("/healthz made spans: %v", names(got))
	}
}

func names(spans []sdktrace.ReadOnlySpan) []string {
	var out []string
	for _, s := range spans {
		out = append(out, s.InstrumentationScope().Name+": "+s.Name())
	}
	return out
}
