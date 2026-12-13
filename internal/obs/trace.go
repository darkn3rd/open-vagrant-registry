package obs

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
)

// ServiceName is the default OTEL_SERVICE_NAME.
const ServiceName = "open-vagrant-registry"

// TracingSettings is what the standard OTEL_* variables ask for.
type TracingSettings struct {
	Enabled  bool
	Exporter string // otlp or console
	Protocol string // grpc or http/protobuf, for otlp
}

// TracingFromEnv reads OTEL_SDK_DISABLED, OTEL_TRACES_EXPORTER and the OTLP
// endpoint and protocol variables. Tracing is on when OTEL_TRACES_EXPORTER
// names an exporter or an OTLP endpoint is set, and the SDK is not disabled.
func TracingFromEnv() (TracingSettings, error) {
	var s TracingSettings
	if v := os.Getenv("OTEL_SDK_DISABLED"); v != "" {
		off, err := strconv.ParseBool(v)
		if err != nil {
			return s, fmt.Errorf("OTEL_SDK_DISABLED: %w", err)
		}
		if off {
			return s, nil
		}
	}
	s.Exporter = strings.ToLower(strings.TrimSpace(os.Getenv("OTEL_TRACES_EXPORTER")))
	switch s.Exporter {
	case "none":
		return TracingSettings{}, nil
	case "":
		if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
			return s, nil
		}
		s.Exporter = "otlp"
	case "otlp", "console":
	default:
		return s, fmt.Errorf("OTEL_TRACES_EXPORTER: %q is not otlp, console or none", s.Exporter)
	}
	s.Enabled = true
	if s.Exporter == "otlp" {
		s.Protocol = os.Getenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL")
		if s.Protocol == "" {
			s.Protocol = os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL")
		}
		switch s.Protocol {
		case "":
			s.Protocol = "http/protobuf"
		case "grpc", "http/protobuf":
		default:
			return s, fmt.Errorf("OTEL_EXPORTER_OTLP_PROTOCOL: %q is not grpc or http/protobuf", s.Protocol)
		}
	}
	return s, nil
}

// SetupTracing installs the W3C trace context propagator and, when the OTEL_*
// variables turn tracing on, a tracer provider that exports spans. Even with
// tracing off, a caller's traceparent is passed on, so logs carry its trace
// ID. The returned function flushes and stops the exporter.
func SetupTracing(ctx context.Context) (TracingSettings, func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	noop := func(context.Context) error { return nil }

	s, err := TracingFromEnv()
	if err != nil || !s.Enabled {
		return s, noop, err
	}
	var exp sdktrace.SpanExporter
	switch {
	case s.Exporter == "console":
		exp, err = stdouttrace.New(stdouttrace.WithWriter(os.Stderr))
	case s.Protocol == "grpc":
		exp, err = otlptracegrpc.New(ctx)
	default:
		exp, err = otlptracehttp.New(ctx)
	}
	if err != nil {
		return s, noop, fmt.Errorf("trace exporter: %w", err)
	}
	// OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES override these.
	res, err := resource.Merge(resource.Default(), resource.NewSchemaless(semconv.ServiceName(ServiceName)))
	if err == nil {
		var env *resource.Resource
		if env, err = resource.New(ctx, resource.WithFromEnv()); err == nil {
			res, err = resource.Merge(res, env)
		}
	}
	if err != nil {
		return s, noop, fmt.Errorf("trace resource: %w", err)
	}
	// The sampler comes from OTEL_TRACES_SAMPLER and OTEL_TRACES_SAMPLER_ARG;
	// the default samples every trace unless the caller said not to.
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp), sdktrace.WithResource(res))
	otel.SetTracerProvider(tp)
	return s, tp.Shutdown, nil
}

// TraceHandler starts a server span for each request, continuing the caller's
// trace. Probe and metrics requests get none. Middleware renames the span
// once the route is known.
func TraceHandler(h http.Handler) http.Handler {
	return otelhttp.NewHandler(h, "http.server",
		otelhttp.WithFilter(func(r *http.Request) bool { return !quiet[r.URL.Path] }),
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method }),
	)
}

// TraceTransport wraps an HTTP client transport so outgoing requests get
// client spans and carry the trace context.
func TraceTransport(rt http.RoundTripper) http.RoundTripper {
	if rt == nil {
		rt = http.DefaultTransport
	}
	return otelhttp.NewTransport(rt)
}

// nameSpan names the request's span after its route, as OpenTelemetry's
// HTTP conventions ask: "GET /api/v2/box/{registry}/{box}".
func nameSpan(r *http.Request, route string) {
	span := trace.SpanFromContext(r.Context())
	if !span.IsRecording() {
		return
	}
	span.SetName(r.Method + " " + route)
	span.SetAttributes(semconv.HTTPRoute(route))
}

// logIDs are the request and trace IDs for log lines about a request.
func logIDs(ctx context.Context, reqID string) []any {
	out := []any{"request_id", reqID}
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		out = append(out, "trace_id", sc.TraceID().String(), "span_id", sc.SpanID().String())
	}
	return out
}
