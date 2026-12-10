package decisions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/idempotency"
	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
	"github.com/Juan-Barraza/tx-risk-lab/internal/velocity"
)

const (
	AggregateTypeDecision      = "decision"
	EventTypeDecisionEvaluated = "decision.evaluated"
)

const (
	PolicyFailClosed    = "fail_closed"
	PolicyFailOpen      = "fail_open"
	PolicyDegradeReview = "degrade_review"
)

var (
	ErrVelocityUnavailable = errors.New("velocity check unavailable")
	ErrAuditPersistFailed  = errors.New("failed to persist audit decision")
)

type MetricsRecorder interface {
	IncDecision(tenantID, decision string, replayed bool)
}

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

type DecisionEvaluatedPayload struct {
	EventID     string    `json:"event_id"`
	TenantID    string    `json:"tenant_id"`
	AccountID   string    `json:"account_id"`
	Amount      float64   `json:"amount"`
	Velocity10m int64     `json:"velocity_10m"`
	Decision    string    `json:"decision"`
	Reason      string    `json:"reason"`
	CreatedAt   time.Time `json:"created_at"`
}

type Result struct {
	StatusCode int
	Body       json.RawMessage
}

type Service struct {
	repo          Repository
	idemStore     *idempotency.Store
	velLimiter    *velocity.Limiter
	metrics       MetricsRecorder
	failurePolicy string
}

func NewService(repo Repository, idemStore *idempotency.Store, velLimiter *velocity.Limiter) *Service {
	return &Service{
		repo:       repo,
		idemStore:  idemStore,
		velLimiter: velLimiter,
	}
}

func (s *Service) WithMetrics(m MetricsRecorder) *Service {
	s.metrics = m
	return s
}

func (s *Service) WithFailurePolicy(policy string) *Service {
	if policy != "" {
		s.failurePolicy = policy
	}
	return s
}

func (s *Service) Evaluate(ctx context.Context, idemKey string, rawBody []byte, req EvaluateRequest) (Result, error) {
	reqHash := idempotency.HashPayload(rawBody)

	stored, err := s.idemStore.Acquire(ctx, idemKey, req.TenantID, reqHash)
	if err != nil {
		return Result{}, err
	}

	if stored.Found {
		if s.metrics != nil {
			var cached EvaluateResponse
			if err := json.Unmarshal(stored.ResponseBody, &cached); err == nil && cached.Decision != "" {
				s.metrics.IncDecision(req.TenantID, cached.Decision, true)
			}
		}
		return Result{
			StatusCode: stored.ResponseCode,
			Body:       stored.ResponseBody,
		}, nil
	}

	now := time.Now().UTC()
	decision := "ALLOW"
	reason := "within velocity limits"
	var velocityCount int64

	velRes, err := s.velLimiter.RecordAndCheck(ctx, req.TenantID, req.AccountID, req.EventID, now)
	if err != nil {
		switch s.failurePolicy {
		case PolicyFailOpen:
			decision = "ALLOW"
			reason = "velocity unavailable (fail-open)"
		case PolicyDegradeReview:
			decision = "REVIEW"
			reason = "velocity unavailable (degraded to review)"
		default:
			_ = s.idemStore.Complete(ctx, idemKey, "FAILED", http.StatusServiceUnavailable, json.RawMessage(`{"error":"velocity check unavailable"}`))
			return Result{}, ErrVelocityUnavailable
		}
	} else {
		velocityCount = velRes.Count
		if !velRes.Allowed {
			decision = "REVIEW"
			reason = "velocity threshold exceeded in window"
		}
	}

	audit := AuditRecord{
		EventID:     req.EventID,
		TenantID:    req.TenantID,
		AccountID:   req.AccountID,
		Amount:      req.Amount,
		DeviceID:    req.DeviceID,
		Velocity10m: velocityCount,
		Decision:    decision,
		Reason:      reason,
		CreatedAt:   now,
	}

	outboxEvt, err := buildOutboxEvent(audit)
	if err != nil {
		_ = s.idemStore.Complete(ctx, idemKey, "FAILED", http.StatusInternalServerError, json.RawMessage(`{"error":"failed to persist audit decision"}`))
		return Result{}, ErrAuditPersistFailed
	}

	if err := s.repo.SaveAuditWithOutbox(ctx, audit, outboxEvt); err != nil {
		_ = s.idemStore.Complete(ctx, idemKey, "FAILED", http.StatusInternalServerError, json.RawMessage(`{"error":"failed to persist audit decision"}`))
		return Result{}, ErrAuditPersistFailed
	}

	if s.metrics != nil {
		s.metrics.IncDecision(req.TenantID, decision, false)
	}

	resp := EvaluateResponse{
		EventID:     req.EventID,
		Decision:    decision,
		Reason:      reason,
		Velocity10m: velocityCount,
	}
	respBytes, _ := json.Marshal(resp)

	_ = s.idemStore.Complete(ctx, idemKey, "COMPLETED", http.StatusOK, json.RawMessage(respBytes))

	return Result{
		StatusCode: http.StatusOK,
		Body:       json.RawMessage(respBytes),
	}, nil
}

func buildOutboxEvent(audit AuditRecord) (outbox.Event, error) {
	payload, err := json.Marshal(DecisionEvaluatedPayload{
		EventID:     audit.EventID,
		TenantID:    audit.TenantID,
		AccountID:   audit.AccountID,
		Amount:      audit.Amount,
		Velocity10m: audit.Velocity10m,
		Decision:    audit.Decision,
		Reason:      audit.Reason,
		CreatedAt:   audit.CreatedAt,
	})
	if err != nil {
		return outbox.Event{}, fmt.Errorf("failed to marshal decision event: %w", err)
	}

	return outbox.Event{
		EventID:       audit.EventID,
		TenantID:      audit.TenantID,
		AggregateType: AggregateTypeDecision,
		AggregateID:   audit.EventID,
		EventType:     EventTypeDecisionEvaluated,
		Payload:       payload,
	}, nil
}
