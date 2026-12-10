package middleware

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Barraza/tx-risk-lab/internal/ratelimit"
)

type stubRateLimiter struct {
	res     ratelimit.Result
	err     error
	lastKey string
}

func (s *stubRateLimiter) Allow(_ context.Context, key string) (ratelimit.Result, error) {
	s.lastKey = key
	return s.res, s.err
}

func TestRateLimitMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("allows request and uses X-Tenant-ID", func(t *testing.T) {
		lim := &stubRateLimiter{res: ratelimit.Result{Allowed: true, Limit: 10, Remaining: 9}}
		r := gin.New()
		r.Use(RateLimit(lim, true, logger, nil))
		r.POST("/eval", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodPost, "/eval", nil)
		req.Header.Set(TenantIDHeader, "tenant-a")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || lim.lastKey != "tenant-a" {
			t.Fatalf("expected 200 with key tenant-a, got code=%d key=%q", rec.Code, lim.lastKey)
		}
		if rec.Header().Get("X-RateLimit-Remaining") != "9" {
			t.Fatalf("unexpected remaining header: %q", rec.Header().Get("X-RateLimit-Remaining"))
		}
	})

	t.Run("rejects with 429 and Retry-After when exceeded", func(t *testing.T) {
		lim := &stubRateLimiter{res: ratelimit.Result{Allowed: false, Limit: 10, Remaining: 0, RetryAfter: 12 * time.Second}}
		r := gin.New()
		r.Use(RateLimit(lim, true, logger, nil))
		r.POST("/eval", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/eval", nil))

		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429, got %d", rec.Code)
		}
		if rec.Header().Get("Retry-After") != "12" {
			t.Fatalf("expected Retry-After=12, got %q", rec.Header().Get("Retry-After"))
		}
	})

	t.Run("fail-open allows request on redis error", func(t *testing.T) {
		lim := &stubRateLimiter{err: errors.New("redis down")}
		r := gin.New()
		r.Use(RateLimit(lim, true, logger, nil))
		r.POST("/eval", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/eval", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on fail-open, got %d", rec.Code)
		}
	})

	t.Run("fail-closed returns 503 on redis error", func(t *testing.T) {
		lim := &stubRateLimiter{err: errors.New("redis down")}
		r := gin.New()
		r.Use(RateLimit(lim, false, logger, nil))
		r.POST("/eval", func(c *gin.Context) { c.Status(http.StatusOK) })

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/eval", nil))

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 on fail-closed, got %d", rec.Code)
		}
	})
}
