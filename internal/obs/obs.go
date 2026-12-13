// Package obs sets up logging and Prometheus metrics, and holds the HTTP
// middleware that adds request IDs, recovers panics, logs requests and
// records metrics.
package obs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// SetupLogging makes slog's default logger write format ("text" or "json")
// at level and above to stderr.
func SetupLogging(format string, level slog.Level) error {
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	switch format {
	case "", "text":
		h = slog.NewTextHandler(os.Stderr, opts)
	case "json":
		h = slog.NewJSONHandler(os.Stderr, opts)
	default:
		return fmt.Errorf("unknown log format %q (want text or json)", format)
	}
	slog.SetDefault(slog.New(h))
	return nil
}

// RequestIDHeader carries the request ID in both directions.
const RequestIDHeader = "X-Request-Id"

// RequestID takes the caller's X-Request-Id when it is short and printable,
// else makes one, and returns it in the response. middleware.GetReqID reads
// it back.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !validID(id) {
			b := make([]byte, 16)
			rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set(RequestIDHeader, id)
		ctx := context.WithValue(r.Context(), middleware.RequestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func validID(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return true
}

// Recover turns a panic into a 500 and logs it with its stack.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rv := recover()
			if rv == nil {
				return
			}
			if rv == http.ErrAbortHandler {
				panic(rv)
			}
			slog.Error("panic", append(RequestAttrs(r), "method", r.Method, "path", r.URL.Path,
				"err", fmt.Sprint(rv), "stack", string(debug.Stack()))...)
			if r.Header.Get("Connection") != "Upgrade" {
				w.WriteHeader(http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// RequestAttrs are the request ID and, when the request is part of a trace,
// the trace and span IDs, as slog key-value pairs.
func RequestAttrs(r *http.Request) []any {
	return logIDs(r.Context(), middleware.GetReqID(r.Context()))
}

// quiet paths are probed often; their requests are logged at debug level.
var quiet = map[string]bool{"/healthz": true, "/readyz": true, "/metrics": true}

// Metrics holds the server's Prometheus registry and HTTP metrics.
type Metrics struct {
	Registry *prometheus.Registry

	requests  *prometheus.CounterVec
	duration  *prometheus.HistogramVec
	reqBytes  *prometheus.CounterVec
	respBytes *prometheus.CounterVec
}

// NewMetrics registers the HTTP metrics plus Go runtime, process and, when
// db is set, connection pool metrics.
func NewMetrics(db *sql.DB) *Metrics {
	m := &Metrics{
		Registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ovr_http_requests_total",
			Help: "HTTP requests by method, route and status code.",
		}, []string{"method", "route", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "ovr_http_request_duration_seconds",
			Help: "Time to serve HTTP requests, by method and route.",
			// Box transfers through the proxy can take minutes.
			Buckets: append(prometheus.DefBuckets, 30, 60, 300, 900),
		}, []string{"method", "route"}),
		reqBytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ovr_http_request_bytes_total",
			Help: "Bytes read from HTTP request bodies, by route. Box uploads through the proxy are under /_storage/*.",
		}, []string{"route"}),
		respBytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ovr_http_response_bytes_total",
			Help: "Bytes written in HTTP response bodies, by route. Box downloads through the proxy are under /_storage/*.",
		}, []string{"route"}),
	}
	m.Registry.MustRegister(m.requests, m.duration, m.reqBytes, m.respBytes,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	if db != nil {
		m.Registry.MustRegister(collectors.NewDBStatsCollector(db, "ovr"))
	}
	return m
}

// Handler serves the metrics in the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{Registry: m.Registry})
}

// Middleware logs each request and, when m is not nil, records its metrics.
// It must wrap a chi router so the matched route pattern is known.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		body := &countingReader{r: r.Body}
		if r.Body != nil {
			r.Body = body
		}
		next.ServeHTTP(ww, r)
		dur := time.Since(start)

		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		level := slog.LevelInfo
		if quiet[r.URL.Path] {
			level = slog.LevelDebug
		}
		// The query string is left out: signed storage URLs carry their
		// signature there.
		slog.Log(r.Context(), level, "http", append(RequestAttrs(r), "method", r.Method, "path", r.URL.Path,
			"status", status, "bytes", ww.BytesWritten(), "duration_ms", float64(dur.Microseconds())/1000, "remote", r.RemoteAddr)...)

		route, method := routeOf(r), methodLabel(r.Method)
		nameSpan(r, route)
		if m == nil {
			return
		}
		m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
		m.duration.WithLabelValues(method, route).Observe(dur.Seconds())
		if body.n > 0 {
			m.reqBytes.WithLabelValues(route).Add(float64(body.n))
		}
		if n := ww.BytesWritten(); n > 0 {
			m.respBytes.WithLabelValues(route).Add(float64(n))
		}
	})
}

// routeOf is the chi pattern the request matched, such as
// /api/v2/box/{username}/{name}, so labels don't grow with every box name.
// Paths only the UI serves are "ui".
func routeOf(r *http.Request) string {
	rc := chi.RouteContext(r.Context())
	if rc == nil {
		return "other"
	}
	p := rc.RoutePattern()
	if p == "" || p == "/*" {
		return "ui"
	}
	return p
}

func methodLabel(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	}
	return "other"
}

type countingReader struct {
	r io.ReadCloser
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *countingReader) Close() error { return c.r.Close() }
