package observability

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

type Metrics struct {
	Registry            *prometheus.Registry
	httpRequestDuration *prometheus.HistogramVec
	httpRequestsTotal   *prometheus.CounterVec
	decisionsTotal      *prometheus.CounterVec
	outboxEventsTotal   *prometheus.CounterVec
	circuitBreakerState prometheus.Gauge
	rateLimitTotal      *prometheus.CounterVec
}

func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := &Metrics{
		Registry: reg,
		httpRequestDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "txrisk",
				Name:      "http_request_duration_seconds",
				Help:      "HTTP request latency in seconds.",
				Buckets:   []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
			},
			[]string{"method", "path", "status"},
		),
		httpRequestsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "txrisk",
				Name:      "http_requests_total",
				Help:      "Total HTTP requests handled.",
			},
			[]string{"method", "path", "status"},
		),
		decisionsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "txrisk",
				Name:      "decisions_total",
				Help:      "Total transaction decisions evaluated.",
			},
			[]string{"tenant_id", "decision", "replayed"},
		),
		outboxEventsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "txrisk",
				Name:      "outbox_events_total",
				Help:      "Total outbox event processing outcomes.",
			},
			[]string{"result"},
		),
		circuitBreakerState: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: "txrisk",
				Name:      "circuit_breaker_state",
				Help:      "Current circuit breaker state (0=CLOSED, 1=HALF_OPEN, 2=OPEN).",
			},
		),
		rateLimitTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "txrisk",
				Name:      "rate_limit_requests_total",
				Help:      "Total rate limiting request",
			},
			[]string{"result"},
		),
	}

	reg.MustRegister(
		m.httpRequestDuration,
		m.httpRequestsTotal,
		m.decisionsTotal,
		m.outboxEventsTotal,
		m.circuitBreakerState,
		m.rateLimitTotal,
	)

	return m
}

func (m *Metrics) ObserveHTTPRequest(method, path string, status int, duration time.Duration) {
	if m == nil {
		return
	}
	code := strconv.Itoa(status)
	m.httpRequestDuration.WithLabelValues(method, path, code).Observe(duration.Seconds())
	m.httpRequestsTotal.WithLabelValues(method, path, code).Inc()
}

func (m *Metrics) IncDecision(tenantID, decision string, replayed bool) {
	if m == nil {
		return
	}
	m.decisionsTotal.WithLabelValues(tenantID, decision, strconv.FormatBool(replayed)).Inc()
}

func (m *Metrics) IncOutboxEvent(result string) {
	if m == nil {
		return
	}
	m.outboxEventsTotal.WithLabelValues(result).Inc()
}

func (m *Metrics) IncRateLimit(result string) {
	if m == nil {
		return
	}
	m.rateLimitTotal.WithLabelValues(result).Inc()
}

func (m *Metrics) SetCircuitBreakerState(state float64) {
	if m == nil {
		return
	}
	m.circuitBreakerState.Set(state)
}
