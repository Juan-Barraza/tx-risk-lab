package outbox

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

type fakeSQSSender struct {
	lastInput *sqs.SendMessageInput
	err       error
}

func (f *fakeSQSSender) SendMessage(_ context.Context, params *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	f.lastInput = params
	if f.err != nil {
		return nil, f.err
	}
	return &sqs.SendMessageOutput{MessageId: aws.String("msg-123")}, nil
}

func TestNewSQSPublisher_Validation(t *testing.T) {
	sender := &fakeSQSSender{}

	if _, err := NewSQSPublisher("", sender); err == nil {
		t.Fatal("expected error for empty queue url")
	}
	if _, err := NewSQSPublisher("not-a-url", sender); err == nil {
		t.Fatal("expected error for invalid queue url")
	}
	if _, err := NewSQSPublisher("https://sqs.us-east-1.amazonaws.com/123456789012/tx-risk", nil); err == nil {
		t.Fatal("expected error for nil client")
	}
}

func TestSQSPublisher_PublishStandardQueue(t *testing.T) {
	sender := &fakeSQSSender{}
	queueURL := "https://sqs.us-east-1.amazonaws.com/123456789012/tx-risk-events"

	pub, err := NewSQSPublisher(queueURL, sender)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	evt := Event{
		EventID:   "evt-001",
		TenantID:  "tenant-a",
		EventType: "transaction.evaluated",
		Payload:   []byte(`{"decision":"review"}`),
	}

	if err := pub.Publish(context.Background(), evt); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	got := sender.lastInput
	if got == nil {
		t.Fatal("expected SendMessage to be called")
	}
	if aws.ToString(got.QueueUrl) != queueURL {
		t.Fatalf("queue url = %q, want %q", aws.ToString(got.QueueUrl), queueURL)
	}
	if aws.ToString(got.MessageBody) != string(evt.Payload) {
		t.Fatalf("body = %q, want %q", aws.ToString(got.MessageBody), string(evt.Payload))
	}
	if got.MessageGroupId != nil || got.MessageDeduplicationId != nil {
		t.Fatal("did not expect FIFO fields on standard queue")
	}
	if aws.ToString(got.MessageAttributes["EventID"].StringValue) != "evt-001" {
		t.Fatalf("EventID attr mismatch: %+v", got.MessageAttributes["EventID"])
	}
	if aws.ToString(got.MessageAttributes["EventType"].StringValue) != "transaction.evaluated" {
		t.Fatalf("EventType attr mismatch: %+v", got.MessageAttributes["EventType"])
	}
	if aws.ToString(got.MessageAttributes["TenantID"].StringValue) != "tenant-a" {
		t.Fatalf("TenantID attr mismatch: %+v", got.MessageAttributes["TenantID"])
	}
}

func TestSQSPublisher_PublishFIFOQueue(t *testing.T) {
	sender := &fakeSQSSender{}
	queueURL := "https://sqs.us-east-1.amazonaws.com/123456789012/tx-risk-events.fifo"

	pub, err := NewSQSPublisher(queueURL, sender)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	evt := Event{
		EventID:   "evt-002",
		TenantID:  "tenant-b",
		EventType: "transaction.evaluated",
		Payload:   []byte(`{"decision":"block"}`),
	}

	if err := pub.Publish(context.Background(), evt); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}

	if aws.ToString(sender.lastInput.MessageGroupId) != "tenant-b" {
		t.Fatalf("MessageGroupId = %q, want %q", aws.ToString(sender.lastInput.MessageGroupId), "tenant-b")
	}
	if aws.ToString(sender.lastInput.MessageDeduplicationId) != "evt-002" {
		t.Fatalf("MessageDeduplicationId = %q, want %q", aws.ToString(sender.lastInput.MessageDeduplicationId), "evt-002")
	}
}

func TestSQSPublisher_FIFOMissingRequiredFields(t *testing.T) {
	sender := &fakeSQSSender{}
	pub, _ := NewSQSPublisher("https://sqs.us-east-1.amazonaws.com/123456789012/tx-risk-events.fifo", sender)

	err := pub.Publish(context.Background(), Event{
		EventID: "evt-003",
		Payload: []byte(`{"ok":true}`),
	})
	if err == nil {
		t.Fatal("expected error when tenant_id is empty on FIFO queue")
	}
	if sender.lastInput != nil {
		t.Fatal("should not call SendMessage when validation fails")
	}
}

func TestSQSPublisher_SkipsEmptyAttributesAndPropagatesError(t *testing.T) {
	wantErr := errors.New("throttled")
	sender := &fakeSQSSender{err: wantErr}
	pub, _ := NewSQSPublisher("https://sqs.us-east-1.amazonaws.com/123456789012/tx-risk-events", sender)

	err := pub.Publish(context.Background(), Event{
		EventID: "evt-004",
		Payload: []byte(`{"ok":true}`),
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want wrapped %v", err, wantErr)
	}
	if _, exists := sender.lastInput.MessageAttributes["TenantID"]; exists {
		t.Fatal("expected empty TenantID attribute to be omitted")
	}
}
