package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestHealthHandler_LiveAndReady(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("live always 200", func(t *testing.T) {
		r := gin.New()
		h := NewHealthHandler(nil, 0)
		r.GET("/health/live", h.Live)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/live", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("ready 200 when all dependencies ok", func(t *testing.T) {
		r := gin.New()
		h := NewHealthHandler(map[string]CheckFunc{
			"postgres": func(context.Context) error { return nil },
			"redis":    func(context.Context) error { return nil },
		}, time.Second)
		r.GET("/health/ready", h.Ready)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("ready 503 when a dependency fails", func(t *testing.T) {
		r := gin.New()
		h := NewHealthHandler(map[string]CheckFunc{
			"postgres": func(context.Context) error { return nil },
			"redis":    func(context.Context) error { return errors.New("connection refused") },
		}, time.Second)
		r.GET("/health/ready", h.Ready)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})
}
