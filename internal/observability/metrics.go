package observability

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds a dedicated Prometheus registry and low-cardinality service
// metrics. Labels never contain coordinates, device IDs, MSISDNs, or raw paths.
type Metrics struct {
	Service             string
	Registry            *prometheus.Registry
	HTTPRequestsTotal   *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec
	IngestPointsTotal   *prometheus.CounterVec
	WebhookEventsTotal  *prometheus.CounterVec
	AlertsEmittedTotal  *prometheus.CounterVec
	ActiveWSConnections *prometheus.GaugeVec
}

// NewMetrics constructs a dedicated Prometheus registry with Go/process
// collectors and GEO Sentinel service metrics.
func NewMetrics(serviceName string) *Metrics {
	svc := strings.TrimSpace(serviceName)
	if svc == "" {
		svc = "geo-service"
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := &Metrics{
		Service:  svc,
		Registry: reg,
		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "geo_http_requests_total",
			Help: "Total HTTP requests served with bounded low-cardinality labels.",
		}, []string{"service", "method", "status"}),
		HTTPRequestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "geo_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"service", "method"}),
		IngestPointsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "geo_ingest_points_total",
			Help: "Total telemetry points processed by kind and result.",
		}, []string{"service", "kind", "result"}),
		WebhookEventsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "geo_webhook_events_total",
			Help: "Total CAMARA webhook events processed by provider and status.",
		}, []string{"service", "provider", "status"}),
		AlertsEmittedTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "geo_alerts_emitted_total",
			Help: "Total alerts emitted by alert kind.",
		}, []string{"service", "kind"}),
		ActiveWSConnections: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "geo_active_ws_connections",
			Help: "Current number of active WebSocket connections by channel.",
		}, []string{"service", "channel"}),
	}

	reg.MustRegister(
		m.HTTPRequestsTotal,
		m.HTTPRequestDuration,
		m.IngestPointsTotal,
		m.WebhookEventsTotal,
		m.AlertsEmittedTotal,
		m.ActiveWSConnections,
	)

	return m
}

// Handler exposes the dedicated Prometheus registry over HTTP.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}

// Middleware records HTTP request counts and durations using only bounded
// low-cardinality labels (service, method, status).
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	if m == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		method := normalizeMethod(r.Method)
		status := strconv.Itoa(rec.status)
		m.HTTPRequestsTotal.WithLabelValues(m.Service, method, status).Inc()
		m.HTTPRequestDuration.WithLabelValues(m.Service, method).Observe(time.Since(start).Seconds())
	})
}

func normalizeMethod(method string) string {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet,
		http.MethodHead,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodOptions:
		return strings.ToUpper(strings.TrimSpace(method))
	default:
		return "OTHER"
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wroteHeader {
		r.status = code
		r.wroteHeader = true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.wroteHeader = true
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijacker not supported")
	}
	return h.Hijack()
}
