package outbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewHTTPWebhookPublisher_Validation(t *testing.T) {
	if _, err := NewHTTPWebhookPublisher("   ", nil); err == nil {
		t.Fatal("expected error for empty webhook url")
	}
}

func TestHTTPWebhookPublisher_SuccessAndHeaders(t *testing.T) {
	var gotEventID, gotEventType, gotTenantID, gotContentType string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEventID = r.Header.Get("X-Event-ID")
		gotEventType = r.Header.Get("X-Event-Type")
		gotTenantID = r.Header.Get("X-Tenant-ID")
		gotContentType = r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	pub, err := NewHTTPWebhookPublisher(srv.URL, srv.Client())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = pub.Publish(context.Background(), Event{
		EventID:   "evt-1",
		TenantID:  "tenant-1",
		EventType: "decision.evaluated",
		Payload:   json.RawMessage(`{"decision":"ALLOW"}`),
	})
	if err != nil {
		t.Fatalf("Publish failed: %v", err)
	}

	if gotEventID != "evt-1" || gotEventType != "decision.evaluated" || gotTenantID != "tenant-1" || gotContentType != "application/json" {
		t.Fatalf("unexpected headers: id=%q type=%q tenant=%q ct=%q", gotEventID, gotEventType, gotTenantID, gotContentType)
	}
}

func TestHTTPWebhookPublisher_Non2xxReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	pub, _ := NewHTTPWebhookPublisher(srv.URL, srv.Client())
	err := pub.Publish(context.Background(), Event{
		EventID: "evt-fail",
		Payload: json.RawMessage(`{}`),
	})
	if err == nil {
		t.Fatal("expected error on 503 response")
	}
}

func TestLogPublisher_Publish(t *testing.T) {
	pub := NewLogPublisher(discardLogger())
	if err := pub.Publish(context.Background(), Event{EventID: "evt-log"}); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}
