package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/decisions"
	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
	"github.com/Juan-Barraza/tx-risk-lab/internal/resilience"
)

type stubPublisher struct {
	fail  atomic.Bool
	calls atomic.Int32
}

func (s *stubPublisher) Publish(_ context.Context, _ outbox.Event) error {
	s.calls.Add(1)
	if s.fail.Load() {
		return errors.New("downstream webhook 503 unavailable")
	}
	return nil
}

func TestBlock2_EvaluateCreatesAuditAndOutboxAtomically(t *testing.T) {
	env := setupTestEnv(t, 5)
	ctx := context.Background()

	eventID := fmt.Sprintf("evt-b2-e2e-%d", time.Now().UnixNano())
	idemKey := fmt.Sprintf("key-b2-e2e-%d", time.Now().UnixNano())

	req := decisions.EvaluateRequest{
		EventID:   eventID,
		TenantID:  env.tenantID,
		AccountID: "acc-b2-e2e",
		Amount:    320.00,
		DeviceID:  "dev-b2-1",
	}

	rec := env.postEvaluate(t, idemKey, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Replay idempotente no debe duplicar ni auditoría ni outbox.
	recReplay := env.postEvaluate(t, idemKey, req)
	if recReplay.Code != http.StatusOK {
		t.Fatalf("replay expected 200, got %d: %s", recReplay.Code, recReplay.Body.String())
	}

	var auditCount, outboxCount int
	if err := env.db.QueryRow(ctx, "SELECT COUNT(*) FROM decision_audit WHERE event_id = $1", eventID).Scan(&auditCount); err != nil {
		t.Fatalf("count decision_audit failed: %v", err)
	}
	if err := env.db.QueryRow(ctx, "SELECT COUNT(*) FROM outbox_events WHERE event_id = $1", eventID).Scan(&outboxCount); err != nil {
		t.Fatalf("count outbox_events failed: %v", err)
	}

	if auditCount != 1 || outboxCount != 1 {
		t.Fatalf("expected 1 audit and 1 outbox row, got audit=%d outbox=%d", auditCount, outboxCount)
	}
}

func TestBlock2_OutboxWorker_PublishSuccessMarksSent(t *testing.T) {
	env := setupTestEnv(t, 5)
	ctx := context.Background()

	outboxRepo := outbox.NewRepository(env.db)
	decisionRepo := decisions.NewPostgresRepository(env.db, outboxRepo)

	eventID := fmt.Sprintf("evt-b2-sent-%d", time.Now().UnixNano())
	err := decisionRepo.SaveAuditWithOutbox(ctx, decisions.AuditRecord{
		EventID:     eventID,
		TenantID:    env.tenantID,
		AccountID:   "acc-b2-2",
		Amount:      99.90,
		DeviceID:    "dev-b2-2",
		Velocity10m: 1,
		Decision:    "ALLOW",
		Reason:      "within velocity limits",
		CreatedAt:   time.Now().UTC(),
	}, outbox.Event{
		EventID:       eventID,
		TenantID:      env.tenantID,
		AggregateType: decisions.AggregateTypeDecision,
		AggregateID:   eventID,
		EventType:     decisions.EventTypeDecisionEvaluated,
		Payload:       json.RawMessage(`{"decision":"ALLOW"}`),
	})
	if err != nil {
		t.Fatalf("SaveAuditWithOutbox failed: %v", err)
	}

	pub := &stubPublisher{}
	cb, err := resilience.NewCircuitBreaker(3, time.Second)
	if err != nil {
		t.Fatalf("NewCircuitBreaker failed: %v", err)
	}

	worker, err := outbox.NewWorker(outboxRepo, pub, cb, outbox.WorkerConfig{
		PollInterval:     time.Second,
		BatchSize:        20,
		BaseBackoff:      10 * time.Millisecond,
		MaxBackoff:       50 * time.Millisecond,
		CircuitOpenDelay: 20 * time.Millisecond,
		PublishTimeout:   time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("NewWorker failed: %v", err)
	}

	worker.ProcessOnce(ctx)

	var status string
	var sentAt *time.Time
	var lastErr *string
	if err := env.db.QueryRow(
		ctx,
		"SELECT status, sent_at, last_error FROM outbox_events WHERE event_id = $1",
		eventID,
	).Scan(&status, &sentAt, &lastErr); err != nil {
		t.Fatalf("query outbox event failed: %v", err)
	}

	if status != "SENT" {
		t.Fatalf("expected status SENT, got %s", status)
	}
	if sentAt == nil {
		t.Fatal("expected sent_at to be populated")
	}
	if lastErr != nil {
		t.Fatalf("expected last_error to be NULL, got %q", *lastErr)
	}
}

func TestBlock2_OutboxWorker_RetryBackoffAndDeadLetter(t *testing.T) {
	env := setupTestEnv(t, 5)
	ctx := context.Background()

	outboxRepo := outbox.NewRepository(env.db)

	eventID := fmt.Sprintf("evt-b2-dlq-%d", time.Now().UnixNano())
	_, err := env.db.Exec(ctx, `
		INSERT INTO outbox_events (
			event_id, tenant_id, aggregate_type, aggregate_id, event_type, payload, max_attempts
		) VALUES ($1, $2, 'decision', $1, 'decision.evaluated', '{"decision":"REVIEW"}', 2)
	`, eventID, env.tenantID)
	if err != nil {
		t.Fatalf("seed outbox event failed: %v", err)
	}

	pub := &stubPublisher{}
	pub.fail.Store(true)

	// Threshold alto (5) para probar únicamente reintentos + DEAD_LETTER sin abrir el circuito.
	cb, err := resilience.NewCircuitBreaker(5, time.Second)
	if err != nil {
		t.Fatalf("NewCircuitBreaker failed: %v", err)
	}

	worker, err := outbox.NewWorker(outboxRepo, pub, cb, outbox.WorkerConfig{
		PollInterval:     time.Second,
		BatchSize:        20,
		BaseBackoff:      10 * time.Millisecond,
		MaxBackoff:       20 * time.Millisecond,
		CircuitOpenDelay: 20 * time.Millisecond,
		PublishTimeout:   time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("NewWorker failed: %v", err)
	}

	// Intento 1: falla -> PENDING con attempts=1 y last_error poblado.
	worker.ProcessOnce(ctx)

	var status string
	var attempts int
	var lastErr *string
	if err := env.db.QueryRow(
		ctx,
		"SELECT status, attempts, last_error FROM outbox_events WHERE event_id = $1",
		eventID,
	).Scan(&status, &attempts, &lastErr); err != nil {
		t.Fatalf("query after attempt 1 failed: %v", err)
	}
	if status != "PENDING" || attempts != 1 || lastErr == nil {
		t.Fatalf("after attempt 1 expected PENDING/attempts=1/last_error!=nil, got status=%s attempts=%d last_error=%v", status, attempts, lastErr)
	}

	// Esperar a que venza next_attempt_at (máximo 20ms).
	time.Sleep(30 * time.Millisecond)

	// Intento 2: falla y alcanza max_attempts=2 -> DEAD_LETTER.
	worker.ProcessOnce(ctx)

	if err := env.db.QueryRow(
		ctx,
		"SELECT status, attempts FROM outbox_events WHERE event_id = $1",
		eventID,
	).Scan(&status, &attempts); err != nil {
		t.Fatalf("query after attempt 2 failed: %v", err)
	}
	if status != "DEAD_LETTER" || attempts != 2 {
		t.Fatalf("after attempt 2 expected DEAD_LETTER/attempts=2, got status=%s attempts=%d", status, attempts)
	}
}

func TestBlock2_OutboxWorker_CircuitOpenReschedulesAndRecovers(t *testing.T) {
	env := setupTestEnv(t, 5)
	ctx := context.Background()

	outboxRepo := outbox.NewRepository(env.db)

	eventID := fmt.Sprintf("evt-b2-cb-%d", time.Now().UnixNano())
	_, err := env.db.Exec(ctx, `
		INSERT INTO outbox_events (
			event_id, tenant_id, aggregate_type, aggregate_id, event_type, payload, max_attempts
		) VALUES ($1, $2, 'decision', $1, 'decision.evaluated', '{"decision":"ALLOW"}', 3)
	`, eventID, env.tenantID)
	if err != nil {
		t.Fatalf("seed outbox event failed: %v", err)
	}

	pub := &stubPublisher{}
	pub.fail.Store(true)

	// Threshold=1: al primer fallo real se abre el circuito por 70ms.
	cb, err := resilience.NewCircuitBreaker(1, 70*time.Millisecond)
	if err != nil {
		t.Fatalf("NewCircuitBreaker failed: %v", err)
	}

	worker, err := outbox.NewWorker(outboxRepo, pub, cb, outbox.WorkerConfig{
		PollInterval:     time.Second,
		BatchSize:        20,
		BaseBackoff:      10 * time.Millisecond,
		MaxBackoff:       20 * time.Millisecond,
		CircuitOpenDelay: 20 * time.Millisecond,
		PublishTimeout:   time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("NewWorker failed: %v", err)
	}

	// Ciclo 1: falla publicación -> attempts=1 y CB pasa a OPEN.
	worker.ProcessOnce(ctx)
	if cb.State() != resilience.StateOpen {
		t.Fatalf("expected circuit OPEN, got %s", cb.State())
	}

	// Esperamos a que pase el backoff (20ms), pero NO el resetTimeout del CB (70ms).
	time.Sleep(25 * time.Millisecond)

	// Ciclo 2: CB sigue OPEN -> Reschedule vuelve a PENDING sin incrementar attempts.
	callsBefore := pub.calls.Load()
	worker.ProcessOnce(ctx)

	if pub.calls.Load() != callsBefore {
		t.Fatal("publisher should not be called while circuit breaker is OPEN")
	}

	var status string
	var attempts int
	if err := env.db.QueryRow(
		ctx,
		"SELECT status, attempts FROM outbox_events WHERE event_id = $1",
		eventID,
	).Scan(&status, &attempts); err != nil {
		t.Fatalf("query while circuit OPEN failed: %v", err)
	}
	if status != "PENDING" || attempts != 1 {
		t.Fatalf("expected PENDING with attempts=1 while circuit OPEN, got status=%s attempts=%d", status, attempts)
	}

	// Simulamos recuperación del servicio destino y esperamos el resetTimeout del CB.
	pub.fail.Store(false)
	time.Sleep(60 * time.Millisecond)

	// Ciclo 3: CB pasa a HALF_OPEN -> éxito -> CLOSED y evento SENT.
	worker.ProcessOnce(ctx)

	if cb.State() != resilience.StateClosed {
		t.Fatalf("expected circuit CLOSED after recovery, got %s", cb.State())
	}
	if err := env.db.QueryRow(
		ctx,
		"SELECT status FROM outbox_events WHERE event_id = $1",
		eventID,
	).Scan(&status); err != nil {
		t.Fatalf("query after recovery failed: %v", err)
	}
	if status != "SENT" {
		t.Fatalf("expected SENT after recovery, got %s", status)
	}
}

func TestBlock2_OutboxRepository_SkipLockedConcurrency(t *testing.T) {
	env := setupTestEnv(t, 5)
	ctx := context.Background()

	outboxRepo := outbox.NewRepository(env.db)

	const totalEvents = 10
	seeded := make(map[string]struct{}, totalEvents)
	for i := range totalEvents {
		eventID := fmt.Sprintf("evt-b2-conc-%d-%d", time.Now().UnixNano(), i)
		seeded[eventID] = struct{}{}
		_, err := env.db.Exec(ctx, `
			INSERT INTO outbox_events (
				event_id, tenant_id, aggregate_type, aggregate_id, event_type, payload
			) VALUES ($1, $2, 'decision', $1, 'decision.evaluated', '{}')
		`, eventID, env.tenantID)
		if err != nil {
			t.Fatalf("seed event %d failed: %v", i, err)
		}
	}

	var (
		mu      sync.Mutex
		claimed = make(map[string]int)
		wg      sync.WaitGroup
	)

	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			batch, err := outboxRepo.ClaimPendingBatch(ctx, totalEvents)
			if err != nil {
				t.Errorf("ClaimPendingBatch failed: %v", err)
				return
			}
			mu.Lock()
			for _, evt := range batch {
				if _, ok := seeded[evt.EventID]; ok {
					claimed[evt.EventID]++
				}
			}
			mu.Unlock()
		}()
	}

	wg.Wait()

	if len(claimed) != totalEvents {
		t.Fatalf("expected %d unique events claimed, got %d", totalEvents, len(claimed))
	}
	for eventID, count := range claimed {
		if count != 1 {
			t.Fatalf("event %s was claimed %d times (expected 1)", eventID, count)
		}
	}
}
