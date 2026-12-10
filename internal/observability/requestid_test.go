package observability

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestNewRequestID(t *testing.T) {
	id1 := NewRequestID()
	id2 := NewRequestID()

	if len(id1) != 32 {
		t.Fatalf("expected 32 hex chars, got %d (%q)", len(id1), id1)
	}
	if id1 == id2 {
		t.Fatalf("expected unique request ids, got duplicate %q", id1)
	}
}

func TestRequestIDContext(t *testing.T) {
	if got := RequestIDFromContext(nil); got != "" {
		t.Fatalf("expected empty string for nil context, got %q", got)
	}

	if got := RequestIDFromContext(context.Background()); got != "" {
		t.Fatalf("expected empty string for context without id, got %q", got)
	}

	ctx := WithRequestID(context.Background(), "req-abc-123")
	if got := RequestIDFromContext(ctx); got != "req-abc-123" {
		t.Fatalf("expected req-abc-123, got %q", got)
	}
}

func TestLoggerWithRequestID(t *testing.T) {
	t.Run("attaches request_id when present in context", func(t *testing.T) {
		var buf bytes.Buffer
		base := slog.New(slog.NewTextHandler(&buf, nil))

		ctx := WithRequestID(context.Background(), "trace-789")
		LoggerWithRequestID(ctx, base).Info("test event")

		if !strings.Contains(buf.String(), "request_id=trace-789") {
			t.Fatalf("expected request_id in log output, got %q", buf.String())
		}
	})

	t.Run("omits request_id when missing in context", func(t *testing.T) {
		var buf bytes.Buffer
		base := slog.New(slog.NewTextHandler(&buf, nil))

		LoggerWithRequestID(context.Background(), base).Info("test event")

		if strings.Contains(buf.String(), "request_id=") {
			t.Fatalf("did not expect request_id in log output, got %q", buf.String())
		}
	})

	t.Run("falls back to default logger when base is nil", func(t *testing.T) {
		if LoggerWithRequestID(context.Background(), nil) == nil {
			t.Fatal("expected non-nil fallback logger")
		}
	})
}
