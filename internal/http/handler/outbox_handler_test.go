package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
)

type stubOutboxAdminStore struct {
	listFn   func(ctx context.Context, limit int) ([]outbox.Event, error)
	replayFn func(ctx context.Context, eventID string) error
}

func (s *stubOutboxAdminStore) ListDeadLetters(ctx context.Context, limit int) ([]outbox.Event, error) {
	return s.listFn(ctx, limit)
}

func (s *stubOutboxAdminStore) ReplayDeadLetter(ctx context.Context, eventID string) error {
	return s.replayFn(ctx, eventID)
}

func TestOutboxHandler_ListDeadLetters(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("invalid limit returns 400", func(t *testing.T) {
		r := gin.New()
		h := NewOutboxHandler(&stubOutboxAdminStore{})
		r.GET("/dlq", h.ListDeadLetters)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dlq?limit=abc", nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("store error returns 500", func(t *testing.T) {
		r := gin.New()
		h := NewOutboxHandler(&stubOutboxAdminStore{
			listFn: func(context.Context, int) ([]outbox.Event, error) {
				return nil, errors.New("db error")
			},
		})
		r.GET("/dlq", h.ListDeadLetters)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dlq", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %d", rec.Code)
		}
	})

	t.Run("returns 200 with events", func(t *testing.T) {
		r := gin.New()
		h := NewOutboxHandler(&stubOutboxAdminStore{
			listFn: func(_ context.Context, limit int) ([]outbox.Event, error) {
				if limit != 10 {
					t.Fatalf("expected limit 10, got %d", limit)
				}
				return []outbox.Event{{ID: 1, EventID: "evt-dead-1"}}, nil
			},
		})
		r.GET("/dlq", h.ListDeadLetters)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dlq?limit=10", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})
}

func TestOutboxHandler_ReplayDeadLetter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"success", nil, http.StatusOK},
		{"not found", outbox.ErrDeadLetterNotFound, http.StatusNotFound},
		{"internal error", errors.New("db error"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			h := NewOutboxHandler(&stubOutboxAdminStore{
				replayFn: func(context.Context, string) error { return tc.err },
			})
			r.POST("/dlq/:event_id/replay", h.ReplayDeadLetter)

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/dlq/evt-1/replay", nil))
			if rec.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d", tc.wantStatus, rec.Code)
			}
		})
	}
}
