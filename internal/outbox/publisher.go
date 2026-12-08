package outbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

// LogPublisher simula la publicación registrando el evento en logs.
type LogPublisher struct {
	logger *slog.Logger
}

func NewLogPublisher(logger *slog.Logger) *LogPublisher {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogPublisher{logger: logger}
}

func (p *LogPublisher) Publish(_ context.Context, evt Event) error {
	p.logger.Info("outbox event published (log mode)",
		"event_id", evt.EventID,
		"tenant_id", evt.TenantID,
		"event_type", evt.EventType,
	)
	return nil
}

// HTTPWebhookPublisher envía eventos por HTTP POST hacia un endpoint externo.
type HTTPWebhookPublisher struct {
	url    string
	client *http.Client
}

func NewHTTPWebhookPublisher(url string, client *http.Client) (*HTTPWebhookPublisher, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil, errors.New("webhook url is required")
	}
	if client == nil {
		client = &http.Client{}
	}
	return &HTTPWebhookPublisher{
		url:    url,
		client: client,
	}, nil
}

func (p *HTTPWebhookPublisher) Publish(ctx context.Context, evt Event) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(evt.Payload))
	if err != nil {
		return fmt.Errorf("create webhook request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Event-ID", evt.EventID)
	req.Header.Set("X-Event-Type", evt.EventType)
	req.Header.Set("X-Tenant-ID", evt.TenantID)

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}

	return nil
}
