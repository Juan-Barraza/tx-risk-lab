package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/observability"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Juan-Barraza/tx-risk-lab/internal/config"
	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
	"github.com/Juan-Barraza/tx-risk-lab/internal/resilience"
)

func startOutboxWorker(
	ctx context.Context,
	dbPool *pgxpool.Pool,
	cfg config.Config,
	logger *slog.Logger,
	metrics *observability.Metrics,
) (func(), error) {
	repo := outbox.NewRepository(dbPool)

	publisher, err := buildOutboxPublisher(ctx, cfg, logger)
	if err != nil {
		return nil, err
	}

	cb, err := resilience.NewCircuitBreaker(cfg.OutboxCBFailureThreshold, cfg.OutboxCBResetTimeout)
	if err != nil {
		return nil, fmt.Errorf("circuit breaker init: %w", err)
	}

	worker, err := outbox.NewWorker(repo, publisher, cb, outbox.WorkerConfig{
		PollInterval:      cfg.OutboxPollInterval,
		BatchSize:         cfg.OutboxBatchSize,
		BaseBackoff:       cfg.OutboxBaseBackoff,
		MaxBackoff:        cfg.OutboxMaxBackoff,
		CircuitOpenDelay:  cfg.OutboxCircuitOpenDelay,
		PublishTimeout:    cfg.OutboxPublishTimeout,
		StaleEventTimeout: 5 * time.Minute,
	}, logger)
	if err != nil {
		return nil, fmt.Errorf("outbox worker init: %w", err)
	}
	worker.WithMetrics(metrics)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		worker.Run(ctx)
	}()

	return wg.Wait, nil
}

func buildOutboxPublisher(ctx context.Context, cfg config.Config, logger *slog.Logger) (outbox.Publisher, error) {
	mode := cfg.OutboxPublisher
	if mode == "" {
		switch {
		case cfg.OutboxSQSQueueURL != "":
			mode = "sqs"
		case cfg.OutboxWebhookURL != "":
			mode = "webhook"
		default:
			mode = "log"
		}
	}

	switch mode {
	case "sqs":
		sqsClient, err := outbox.NewSQSClient(ctx, cfg.AWSRegion, cfg.OutboxSQSEndpoint)
		if err != nil {
			return nil, fmt.Errorf("sqs client init: %w", err)
		}
		pub, err := outbox.NewSQSPublisher(cfg.OutboxSQSQueueURL, sqsClient)
		if err != nil {
			return nil, fmt.Errorf("sqs publisher init: %w", err)
		}
		logger.Info("outbox publisher configured", "mode", "sqs", "queue_url", cfg.OutboxSQSQueueURL)
		return pub, nil

	case "webhook":
		pub, err := outbox.NewHTTPWebhookPublisher(cfg.OutboxWebhookURL, &http.Client{})
		if err != nil {
			return nil, fmt.Errorf("webhook publisher init: %w", err)
		}
		logger.Info("outbox publisher configured", "mode", "webhook", "url", cfg.OutboxWebhookURL)
		return pub, nil

	case "log":
		logger.Info("outbox publisher configured", "mode", "log")
		return outbox.NewLogPublisher(logger), nil

	default:
		return nil, fmt.Errorf("unsupported outbox publisher mode: %q", mode)
	}
}
