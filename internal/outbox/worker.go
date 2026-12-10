package outbox

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/resilience"
)

type Publisher interface {
	Publish(ctx context.Context, evt Event) error
}
type Store interface {
	ClaimPendingBatch(ctx context.Context, limit int) ([]Event, error)
	MarkSent(ctx context.Context, id int64) error
	Reschedule(ctx context.Context, id int64, nextAttemptAt time.Time, lastErr string) error
	MarkFailed(ctx context.Context, id int64, nextAttemptAt time.Time, lastErr string) error
	ReclaimStuckEvents(ctx context.Context, staleAfter time.Duration) (int64, error)
}

type MetricsRecorder interface {
	IncOutboxEvent(result string)
	SetCircuitBreakerState(state float64)
}

type WorkerConfig struct {
	PollInterval      time.Duration
	BatchSize         int
	BaseBackoff       time.Duration
	MaxBackoff        time.Duration
	CircuitOpenDelay  time.Duration
	PublishTimeout    time.Duration
	StaleEventTimeout time.Duration
}

type Worker struct {
	repo      Store
	publisher Publisher
	cb        *resilience.CircuitBreaker
	cfg       WorkerConfig
	logger    *slog.Logger
	metrics   MetricsRecorder
}

func NewWorker(
	repo Store,
	publisher Publisher,
	cb *resilience.CircuitBreaker,
	cfg WorkerConfig,
	logger *slog.Logger,
) (*Worker, error) {
	if repo == nil || publisher == nil || cb == nil {
		return nil, errors.New("invalid worker dependencies")
	}

	if cfg.PollInterval <= 0 ||
		cfg.BatchSize <= 0 ||
		cfg.BaseBackoff <= 0 ||
		cfg.MaxBackoff < cfg.BaseBackoff ||
		cfg.CircuitOpenDelay <= 0 ||
		cfg.PublishTimeout <= 0 {

		return nil, errors.New("invalid worker configuration")
	}

	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		repo:      repo,
		publisher: publisher,
		cb:        cb,
		cfg:       cfg,
		logger:    logger,
	}, nil
}

func (w *Worker) WithMetrics(m MetricsRecorder) *Worker {
	w.metrics = m
	return w
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.cfg.PollInterval)
	defer ticker.Stop()

	w.logger.Info("outbox worker started", "poll_interval", w.cfg.PollInterval)

	w.ProcessOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("outbox worker stopped")
			return
		case <-ticker.C:
			w.ProcessOnce(ctx)
		}
	}
}

// ProcessOnce se exporta para poder probar ciclos deterministas en los tests.
func (w *Worker) ProcessOnce(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	if w.cfg.StaleEventTimeout > 0 {
		reclaimed, err := w.repo.ReclaimStuckEvents(ctx, w.cfg.StaleEventTimeout)
		if err != nil {
			w.logger.Error("outbox reclaim failed", "err", err)
		} else if reclaimed > 0 {
			w.logger.Warn("reclaimed stuck outbox events", "count", reclaimed)
			if w.metrics != nil {
				for range reclaimed {
					w.metrics.IncOutboxEvent("reclaimed")
				}
			}
		}
	}

	events, err := w.repo.ClaimPendingBatch(ctx, w.cfg.BatchSize)
	if err != nil {
		w.logger.Error("outbox claim failed", "err", err)
		return
	}

	for _, evt := range events {
		if ctx.Err() != nil {
			return
		}
		w.processEvent(ctx, evt)
	}

}

func (w *Worker) processEvent(
	ctx context.Context,
	evt Event,
) {
	publishErr := w.cb.Execute(func() error {
		publishCtx, cancel := context.WithTimeout(ctx, w.cfg.PublishTimeout)
		defer cancel()
		return w.publisher.Publish(publishCtx, evt)
	})

	if w.metrics != nil {
		w.metrics.SetCircuitBreakerState(w.cb.StateCode())
	}

	if publishErr == nil {
		if err := w.repo.MarkSent(ctx, evt.ID); err != nil {
			w.logger.Error("outbox mark sent failed", "id", evt.ID, "err", err)
			return
		}
		w.logger.Info("outbox event sent", "event_id", evt.EventID)
		if w.metrics != nil {
			w.metrics.IncOutboxEvent("sent")
		}
		return
	}

	if errors.Is(publishErr, resilience.ErrCircuitOpen) {
		nextAttempt := time.Now().Add(w.cfg.CircuitOpenDelay)
		if err := w.repo.Reschedule(
			ctx,
			evt.ID,
			nextAttempt,
			publishErr.Error(),
		); err != nil {
			w.logger.Error(
				"outbox reschedule failed",
				"id", evt.ID,
				"err", err,
			)
			return
		}
		w.logger.Warn("circuit open, rescheduling event", "event_id", evt.EventID, "retry_in", w.cfg.CircuitOpenDelay)
		if w.metrics != nil {
			w.metrics.IncOutboxEvent("circuit_open")
		}
		return
	}

	// publicación realmente fallida.
	delay, backoffErr := resilience.BackoffWithJitter(
		evt.Attempts+1,
		w.cfg.BaseBackoff,
		w.cfg.MaxBackoff,
	)
	if backoffErr != nil {
		w.logger.Error(
			"outbox backoff failed",
			"err", backoffErr,
		)
		delay = w.cfg.MaxBackoff
	}

	nextAttempt := time.Now().Add(delay)
	nextAttempts := evt.Attempts + 1

	w.logger.Warn(
		"publish failed, scheduling retry",
		"event_id", evt.EventID,
		"attempt", evt.Attempts+1,
		"next_attempt_in", delay,
		"err", publishErr,
	)

	if err := w.repo.MarkFailed(
		ctx,
		evt.ID,
		nextAttempt,
		publishErr.Error(),
	); err != nil {
		w.logger.Error(
			"outbox mark failed error",
			"id", evt.ID,
			"err", err,
		)
		return
	}

	if w.metrics != nil {
		if evt.MaxAttempts > 0 && nextAttempts >= evt.MaxAttempts {
			w.metrics.IncOutboxEvent("dead_letter")
		} else {
			w.metrics.IncOutboxEvent("retry")
		}
	}
}
