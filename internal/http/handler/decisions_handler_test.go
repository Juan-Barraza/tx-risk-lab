package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Barraza/tx-risk-lab/internal/decisions"
	"github.com/Juan-Barraza/tx-risk-lab/internal/idempotency"
)

type stubDecisionService struct {
	fn func(ctx context.Context, idemKey string, rawBody []byte, req decisions.EvaluateRequest) (decisions.Result, error)
}

func (s *stubDecisionService) Evaluate(
	ctx context.Context,
	idemKey string,
	rawBody []byte,
	req decisions.EvaluateRequest,
) (decisions.Result, error) {
	return s.fn(ctx, idemKey, rawBody, req)
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read boom") }

func newTestRouter(svc DecisionService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewDecisionsHandler(svc)
	r.POST("/evaluate", h.Evaluate)
	return r
}

func TestDecisionsHandler_Evaluate_ValidationErrors(t *testing.T) {
	called := false
	r := newTestRouter(&stubDecisionService{
		fn: func(context.Context, string, []byte, decisions.EvaluateRequest) (decisions.Result, error) {
			called = true
			return decisions.Result{}, nil
		},
	})

	cases := []struct {
		name    string
		idemKey string
		body    string
	}{
		{
			name:    "missing idempotency key",
			idemKey: "",
			body:    `{"event_id":"e1","tenant_id":"t1","account_id":"a1","amount":10,"device_id":"d1"}`,
		},
		{
			name:    "empty body",
			idemKey: "key-1",
			body:    "",
		},
		{
			name:    "invalid json",
			idemKey: "key-1",
			body:    `{invalid`,
		},
		{
			name:    "missing event_id",
			idemKey: "key-1",
			body:    `{"tenant_id":"t1","account_id":"a1","amount":10,"device_id":"d1"}`,
		},
		{
			name:    "non-positive amount",
			idemKey: "key-1",
			body:    `{"event_id":"e1","tenant_id":"t1","account_id":"a1","amount":0,"device_id":"d1"}`,
		},
		{
			name:    "missing device_id",
			idemKey: "key-1",
			body:    `{"event_id":"e1","tenant_id":"t1","account_id":"a1","amount":10}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/evaluate", strings.NewReader(tc.body))
			if tc.idemKey != "" {
				req.Header.Set("Idempotency-Key", tc.idemKey)
			}
			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if called {
				t.Fatal("service.Evaluate should not be called on validation errors")
			}
		})
	}

	t.Run("body read error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/evaluate", errReader{})
		req.Header.Set("Idempotency-Key", "key-read-err")
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on body read error, got %d", rec.Code)
		}
	})
}

func TestDecisionsHandler_Evaluate_ErrorMapping(t *testing.T) {
	validBody := `{"event_id":"e1","tenant_id":"t1","account_id":"a1","amount":100,"device_id":"d1"}`

	cases := []struct {
		name       string
		svcErr     error
		wantStatus int
	}{
		{"hash mismatch -> 422", idempotency.ErrHashMismatch, http.StatusUnprocessableEntity},
		{"in progress -> 409", idempotency.ErrInProgress, http.StatusConflict},
		{"velocity unavailable -> 503", decisions.ErrVelocityUnavailable, http.StatusServiceUnavailable},
		{"unexpected error -> 500", errors.New("db exploded"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRouter(&stubDecisionService{
				fn: func(context.Context, string, []byte, decisions.EvaluateRequest) (decisions.Result, error) {
					return decisions.Result{}, tc.svcErr
				},
			})

			req := httptest.NewRequest(http.MethodPost, "/evaluate", bytes.NewBufferString(validBody))
			req.Header.Set("Idempotency-Key", "key-err")
			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestDecisionsHandler_Evaluate_Success(t *testing.T) {
	validBody := `{"event_id":"e1","tenant_id":"t1","account_id":"a1","amount":100,"device_id":"d1"}`
	wantResp := `{"decision":"ALLOW","velocity_10m":1}`

	r := newTestRouter(&stubDecisionService{
		fn: func(_ context.Context, idemKey string, rawBody []byte, req decisions.EvaluateRequest) (decisions.Result, error) {
			if idemKey != "key-ok" || req.EventID != "e1" || len(rawBody) == 0 {
				t.Errorf("unexpected args: key=%q req=%+v", idemKey, req)
			}
			return decisions.Result{
				StatusCode: http.StatusOK,
				Body:       []byte(wantResp),
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/evaluate", bytes.NewBufferString(validBody))
	req.Header.Set("Idempotency-Key", "key-ok")
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", ct)
	}
	if rec.Body.String() != wantResp {
		t.Fatalf("expected body %s, got %s", wantResp, rec.Body.String())
	}
}
