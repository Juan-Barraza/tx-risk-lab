package observability

import (
	"context"
	"testing"
	"time"
)

func TestMetricsAndRequestID(t *testing.T) {
	var nilMetrics *Metrics
	nilMetrics.ObserveHTTPRequest("GET", "/health", 200, time.Millisecond)
	nilMetrics.IncDecision("t1", "ALLOW", false)
	nilMetrics.IncOutboxEvent("sent")
	nilMetrics.SetCircuitBreakerState(1)

	m := NewMetrics()
	m.IncDecision("t1", "ALLOW", false)
	m.IncOutboxEvent("sent")
	m.SetCircuitBreakerState(2)

	if RequestIDFromContext(nil) != "" {
		t.Fatal("expected empty request id for nil context")
	}
	if LoggerWithRequestID(context.Background(), nil) == nil {
		t.Fatal("expected fallback logger")
	}
}
