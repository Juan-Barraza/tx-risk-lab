package outbox

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/resilience"
)

type fakeMetrics struct {
	events  map[string]int
	cbState float64
}

func (m *fakeMetrics) IncOutboxEvent(result string) {
	m.events[result]++
}

func (m *fakeMetrics) SetCircuitBreakerState(state float64) {
	m.cbState = state
}

type fakeStore struct {
	mu sync.Mutex

	claimFn     func(ctx context.Context, limit int) ([]Event, error)
	reclaimFn   func(ctx context.Context, staleAfter time.Duration) (int64, error)
	markSentErr error
	reschedErr  error
	markFailErr error

	claimCalls atomic.Int32
	sentIDs    []int64
	reschedIDs []int64
	failedIDs  []int64
}

func (f *fakeStore) ReclaimStuckEvents(ctx context.Context, staleAfter time.Duration) (int64, error) {
	if f.reclaimFn != nil {
		return f.reclaimFn(ctx, staleAfter)
	}
	return 0, nil
}

func (f *fakeStore) ClaimPendingBatch(ctx context.Context, limit int) ([]Event, error) {
	f.claimCalls.Add(1)
	if f.claimFn != nil {
		return f.claimFn(ctx, limit)
	}
	return nil, nil
}

func (f *fakeStore) MarkSent(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sentIDs = append(f.sentIDs, id)
	return f.markSentErr
}

func (f *fakeStore) Reschedule(_ context.Context, id int64, _ time.Time, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reschedIDs = append(f.reschedIDs, id)
	return f.reschedErr
}

func (f *fakeStore) MarkFailed(_ context.Context, id int64, _ time.Time, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failedIDs = append(f.failedIDs, id)
	return f.markFailErr
}

type fakePublisher struct {
	fn func(ctx context.Context, evt Event) error
}

func (p *fakePublisher) Publish(ctx context.Context, evt Event) error {
	if p.fn != nil {
		return p.fn(ctx, evt)
	}
	return nil
}

func validWorkerConfig() WorkerConfig {
	return WorkerConfig{
		PollInterval:     10 * time.Millisecond,
		BatchSize:        10,
		BaseBackoff:      10 * time.Millisecond,
		MaxBackoff:       50 * time.Millisecond,
		CircuitOpenDelay: 20 * time.Millisecond,
		PublishTimeout:   100 * time.Millisecond,
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestNewWorker_Validation(t *testing.T) {
	store := &fakeStore{}
	pub := &fakePublisher{}
	cb, _ := resilience.NewCircuitBreaker(2, time.Second)
	cfg := validWorkerConfig()

	if _, err := NewWorker(nil, pub, cb, cfg, nil); err == nil {
		t.Fatal("expected error for nil repo")
	}
	if _, err := NewWorker(store, nil, cb, cfg, nil); err == nil {
		t.Fatal("expected error for nil publisher")
	}
	if _, err := NewWorker(store, pub, nil, cfg, nil); err == nil {
		t.Fatal("expected error for nil circuit breaker")
	}

	badConfigs := []WorkerConfig{
		{PollInterval: 0, BatchSize: 1, BaseBackoff: time.Millisecond, MaxBackoff: time.Millisecond, CircuitOpenDelay: time.Millisecond, PublishTimeout: time.Millisecond},
		{PollInterval: time.Millisecond, BatchSize: 0, BaseBackoff: time.Millisecond, MaxBackoff: time.Millisecond, CircuitOpenDelay: time.Millisecond, PublishTimeout: time.Millisecond},
		{PollInterval: time.Millisecond, BatchSize: 1, BaseBackoff: 0, MaxBackoff: time.Millisecond, CircuitOpenDelay: time.Millisecond, PublishTimeout: time.Millisecond},
		{PollInterval: time.Millisecond, BatchSize: 1, BaseBackoff: 10 * time.Millisecond, MaxBackoff: 5 * time.Millisecond, CircuitOpenDelay: time.Millisecond, PublishTimeout: time.Millisecond},
		{PollInterval: time.Millisecond, BatchSize: 1, BaseBackoff: time.Millisecond, MaxBackoff: time.Millisecond, CircuitOpenDelay: 0, PublishTimeout: time.Millisecond},
		{PollInterval: time.Millisecond, BatchSize: 1, BaseBackoff: time.Millisecond, MaxBackoff: time.Millisecond, CircuitOpenDelay: time.Millisecond, PublishTimeout: 0},
	}

	for i, bc := range badConfigs {
		if _, err := NewWorker(store, pub, cb, bc, nil); err == nil {
			t.Fatalf("case %d: expected config validation error", i)
		}
	}

	// logger == nil debe usar slog.Default() sin fallar.
	w, err := NewWorker(store, pub, cb, cfg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.logger == nil {
		t.Fatal("expected default logger when nil is passed")
	}
}

func TestWorker_ProcessOnce_CanceledContext(t *testing.T) {
	store := &fakeStore{}
	pub := &fakePublisher{}
	cb, _ := resilience.NewCircuitBreaker(2, time.Second)

	w, err := NewWorker(store, pub, cb, validWorkerConfig(), discardLogger())
	if err != nil {
		t.Fatalf("NewWorker failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	w.ProcessOnce(ctx)
	if store.claimCalls.Load() != 0 {
		t.Fatal("ClaimPendingBatch should not be called when ctx is already canceled")
	}
}

func TestWorker_ProcessOnce_CancelsMidBatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	store := &fakeStore{
		claimFn: func(context.Context, int) ([]Event, error) {
			return []Event{
				{ID: 1, EventID: "evt-1"},
				{ID: 2, EventID: "evt-2"},
			}, nil
		},
	}
	pub := &fakePublisher{
		fn: func(context.Context, Event) error {
			cancel() // cancela después del primer evento
			return nil
		},
	}
	cb, _ := resilience.NewCircuitBreaker(2, time.Second)

	w, _ := NewWorker(store, pub, cb, validWorkerConfig(), discardLogger())
	w.ProcessOnce(ctx)

	if len(store.sentIDs) != 1 || store.sentIDs[0] != 1 {
		t.Fatalf("expected only event 1 processed before cancel, got %v", store.sentIDs)
	}
}

func TestWorker_ProcessOnce_RepoErrorBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("claim error", func(t *testing.T) {
		store := &fakeStore{
			claimFn: func(context.Context, int) ([]Event, error) {
				return nil, errors.New("db down")
			},
		}
		cb, _ := resilience.NewCircuitBreaker(2, time.Second)
		w, _ := NewWorker(store, &fakePublisher{}, cb, validWorkerConfig(), discardLogger())
		w.ProcessOnce(ctx)
	})

	t.Run("mark sent error", func(t *testing.T) {
		store := &fakeStore{
			claimFn: func(context.Context, int) ([]Event, error) {
				return []Event{{ID: 10, EventID: "evt-10"}}, nil
			},
			markSentErr: errors.New("update failed"),
		}
		cb, _ := resilience.NewCircuitBreaker(2, time.Second)
		w, _ := NewWorker(store, &fakePublisher{}, cb, validWorkerConfig(), discardLogger())
		w.ProcessOnce(ctx)

		if len(store.sentIDs) != 1 {
			t.Fatalf("expected MarkSent to be called once, got %d", len(store.sentIDs))
		}
	})

	t.Run("mark failed error", func(t *testing.T) {
		store := &fakeStore{
			claimFn: func(context.Context, int) ([]Event, error) {
				return []Event{{ID: 11, EventID: "evt-11", Attempts: 0}}, nil
			},
			markFailErr: errors.New("update failed"),
		}
		pub := &fakePublisher{
			fn: func(context.Context, Event) error { return errors.New("503") },
		}
		cb, _ := resilience.NewCircuitBreaker(5, time.Second)
		w, _ := NewWorker(store, pub, cb, validWorkerConfig(), discardLogger())
		w.ProcessOnce(ctx)

		if len(store.failedIDs) != 1 {
			t.Fatalf("expected MarkFailed to be called once, got %d", len(store.failedIDs))
		}
	})

	t.Run("reschedule error when circuit open", func(t *testing.T) {
		store := &fakeStore{
			claimFn: func(context.Context, int) ([]Event, error) {
				return []Event{{ID: 12, EventID: "evt-12"}}, nil
			},
			reschedErr: errors.New("reschedule failed"),
		}
		cb, _ := resilience.NewCircuitBreaker(1, time.Minute)
		// Abrimos el circuito antes de procesar.
		_ = cb.Execute(func() error { return errors.New("trip") })

		w, _ := NewWorker(store, &fakePublisher{}, cb, validWorkerConfig(), discardLogger())
		w.ProcessOnce(ctx)

		if len(store.reschedIDs) != 1 {
			t.Fatalf("expected Reschedule to be called once, got %d", len(store.reschedIDs))
		}
	})
}

func TestWorker_Run_TicksAndStopsOnCancel(t *testing.T) {
	ticked := make(chan struct{})
	var once sync.Once

	store := &fakeStore{
		claimFn: func(context.Context, int) ([]Event, error) {
			// 1ra llamada es el ProcessOnce inicial; la 2da confirma que el ticker corrió.
			if storeCalls := 1; storeCalls > 0 {
				return nil, nil
			}
			return nil, nil
		},
	}
	store.claimFn = func(context.Context, int) ([]Event, error) {
		if store.claimCalls.Load() >= 2 {
			once.Do(func() { close(ticked) })
		}
		return nil, nil
	}

	cb, _ := resilience.NewCircuitBreaker(2, time.Second)
	w, err := NewWorker(store, &fakePublisher{}, cb, validWorkerConfig(), discardLogger())
	if err != nil {
		t.Fatalf("NewWorker failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()

	select {
	case <-ticked:
	case <-time.After(500 * time.Millisecond):
		cancel()
		t.Fatal("timed out waiting for worker ticker to run")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("worker did not stop after context cancel")
	}
}

func TestWorker_ProcessOnce_ReclaimAndMetrics(t *testing.T) {
	cfg := validWorkerConfig()
	cfg.StaleEventTimeout = time.Minute

	t.Run("reclaims stuck events and records metrics", func(t *testing.T) {
		store := &fakeStore{
			reclaimFn: func(context.Context, time.Duration) (int64, error) {
				return 2, nil
			},
			claimFn: func(context.Context, int) ([]Event, error) {
				return []Event{{ID: 1, EventID: "evt-1", MaxAttempts: 3}}, nil
			},
		}
		metrics := &fakeMetrics{events: make(map[string]int)}
		cb, _ := resilience.NewCircuitBreaker(2, time.Second)

		w, _ := NewWorker(store, &fakePublisher{}, cb, cfg, discardLogger())
		w.WithMetrics(metrics)
		w.ProcessOnce(context.Background())

		if metrics.events["reclaimed"] != 2 || metrics.events["sent"] != 1 {
			t.Fatalf("unexpected metrics: %+v", metrics.events)
		}
		if metrics.cbState != 0 {
			t.Fatalf("expected cbState 0, got %v", metrics.cbState)
		}
	})

	t.Run("reclaim error does not block batch processing", func(t *testing.T) {
		store := &fakeStore{
			reclaimFn: func(context.Context, time.Duration) (int64, error) {
				return 0, errors.New("reclaim db error")
			},
			claimFn: func(context.Context, int) ([]Event, error) {
				return []Event{{ID: 2, EventID: "evt-2", Attempts: 2, MaxAttempts: 3}}, nil
			},
		}
		pub := &fakePublisher{
			fn: func(context.Context, Event) error { return errors.New("502") },
		}
		metrics := &fakeMetrics{events: make(map[string]int)}
		cb, _ := resilience.NewCircuitBreaker(1, time.Minute)

		w, _ := NewWorker(store, pub, cb, cfg, discardLogger())
		w.WithMetrics(metrics)
		w.ProcessOnce(context.Background())

		if metrics.events["dead_letter"] != 1 {
			t.Fatalf("expected dead_letter=1, got %+v", metrics.events)
		}
		if metrics.cbState != 2 {
			t.Fatalf("expected cbState 2 (OPEN), got %v", metrics.cbState)
		}
	})
}
