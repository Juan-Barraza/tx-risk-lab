package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Barraza/tx-risk-lab/internal/observability"
)

func TestObservabilityMiddleware_RequestIDAndMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	metrics := observability.NewMetrics()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	r := gin.New()
	r.Use(RequestID(), StructuredLogger(logger), Prometheus(metrics))

	var ctxReqID string
	r.GET("/ping/:id", func(c *gin.Context) {
		ctxReqID = observability.RequestIDFromContext(c.Request.Context())
		c.Status(http.StatusOK)
	})

	t.Run("generates request id when missing", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping/123", nil))

		hdr := rec.Header().Get(RequestIDHeader)
		if hdr == "" || hdr != ctxReqID {
			t.Fatalf("expected matching generated request id, header=%q ctx=%q", hdr, ctxReqID)
		}
	})

	t.Run("preserves incoming request id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/ping/456", nil)
		req.Header.Set(RequestIDHeader, "trace-abc-999")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if got := rec.Header().Get(RequestIDHeader); got != "trace-abc-999" {
			t.Fatalf("expected preserved request id, got %q", got)
		}
	})
}
