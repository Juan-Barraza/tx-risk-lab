package decisions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/idempotency"
	"github.com/Juan-Barraza/tx-risk-lab/internal/velocity"
)

var (
	ErrVelocityUnavailable = errors.New("velocity check unavailable")
	ErrAuditPersistFailed  = errors.New("failed to persist audit decision")
)

type EvaluateRequest struct {
	EventID   string  `json:"event_id"`
	TenantID  string  `json:"tenant_id"`
	AccountID string  `json:"account_id"`
	Amount    float64 `json:"amount"`
	DeviceID  string  `json:"device_id"`
}

type EvaluateResponse struct {
	EventID     string `json:"event_id"`
	Decision    string `json:"decision"`
	Reason      string `json:"reason"`
	Velocity10m int64  `json:"velocity_10m"`
}

type Result struct {
	StatusCode int
	Body       json.RawMessage
}

type Service struct {
	repo       Repository
	idemStore  *idempotency.Store
	velLimiter *velocity.Limiter
}

func NewService(repo Repository, idemStore *idempotency.Store, velLimiter *velocity.Limiter) *Service {
	return &Service{
		repo:       repo,
		idemStore:  idemStore,
		velLimiter: velLimiter,
	}
}

func (s *Service) Evaluate(ctx context.Context, idemKey string, rawBody []byte, req EvaluateRequest) (Result, error) {
	reqHash := idempotency.HashPayload(rawBody)

	stored, err := s.idemStore.Acquire(ctx, idemKey, req.TenantID, reqHash)
	if err != nil {
		return Result{}, err
	}

	if stored.Found {
		return Result{
			StatusCode: stored.ResponseCode,
			Body:       stored.ResponseBody,
		}, nil
	}

	now := time.Now().UTC()
	velRes, err := s.velLimiter.RecordAndCheck(ctx, req.TenantID, req.AccountID, req.EventID, now)
	if err != nil {
		_ = s.idemStore.Complete(ctx, idemKey, "FAILED", http.StatusServiceUnavailable, json.RawMessage(`{"error":"velocity check unavailable"}`))
		return Result{}, ErrVelocityUnavailable
	}

	decision := "ALLOW"
	reason := "within velocity limits"
	if !velRes.Allowed {
		decision = "REVIEW"
		reason = "velocity threshold exceeded in window"
	}

	audit := AuditRecord{
		EventID:     req.EventID,
		TenantID:    req.TenantID,
		AccountID:   req.AccountID,
		Amount:      req.Amount,
		DeviceID:    req.DeviceID,
		Velocity10m: velRes.Count,
		Decision:    decision,
		Reason:      reason,
		CreatedAt:   now,
	}

	if err := s.repo.SaveAudit(ctx, audit); err != nil {
		_ = s.idemStore.Complete(ctx, idemKey, "FAILED", http.StatusInternalServerError, json.RawMessage(`{"error":"failed to persist audit decision"}`))
		return Result{}, ErrAuditPersistFailed
	}

	resp := EvaluateResponse{
		EventID:     req.EventID,
		Decision:    decision,
		Reason:      reason,
		Velocity10m: velRes.Count,
	}
	respBytes, _ := json.Marshal(resp)

	_ = s.idemStore.Complete(ctx, idemKey, "COMPLETED", http.StatusOK, json.RawMessage(respBytes))

	return Result{
		StatusCode: http.StatusOK,
		Body:       json.RawMessage(respBytes),
	}, nil
}
