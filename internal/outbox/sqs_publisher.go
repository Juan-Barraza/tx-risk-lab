package outbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type SQSSender interface {
	SendMessage(ctx context.Context, params *sqs.SendMessageInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type SQSPublisher struct {
	queueURL string
	isFIFO   bool
	client   SQSSender
}

func NewSQSPublisher(queueURL string, client SQSSender) (*SQSPublisher, error) {
	queueURL = strings.TrimSpace(queueURL)
	if queueURL == "" {
		return nil, errors.New("sqs queue url is required")
	}

	parsed, err := url.ParseRequestURI(queueURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid sqs queue url: %q", queueURL)
	}

	if client == nil {
		return nil, errors.New("sqs client is required")
	}

	return &SQSPublisher{
		queueURL: queueURL,
		isFIFO:   strings.HasSuffix(parsed.Path, ".fifo"),
		client:   client,
	}, nil
}

func NewSQSClient(ctx context.Context, region, endpoint string) (*sqs.Client, error) {
	var loadOpts []func(*awsconfig.LoadOptions) error
	if region = strings.TrimSpace(region); region != "" {
		loadOpts = append(loadOpts, awsconfig.WithRegion(region))
	}

	cfg, err := awsconfig.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	var clientOpts []func(*sqs.Options)
	if endpoint = strings.TrimSpace(endpoint); endpoint != "" {
		clientOpts = append(clientOpts, func(o *sqs.Options) {
			o.BaseEndpoint = aws.String(endpoint)
		})
	}

	return sqs.NewFromConfig(cfg, clientOpts...), nil
}

func (p *SQSPublisher) Publish(ctx context.Context, evt Event) error {
	if len(bytes.TrimSpace(evt.Payload)) == 0 {
		return errors.New("event payload is required")
	}

	attrs := make(map[string]sqstypes.MessageAttributeValue, 3)
	addStringAttr(attrs, "EventID", evt.EventID)
	addStringAttr(attrs, "EventType", evt.EventType)
	addStringAttr(attrs, "TenantID", evt.TenantID)

	input := &sqs.SendMessageInput{
		QueueUrl:          aws.String(p.queueURL),
		MessageBody:       aws.String(string(evt.Payload)),
		MessageAttributes: attrs,
	}

	if p.isFIFO {
		if strings.TrimSpace(evt.TenantID) == "" {
			return errors.New("tenant_id is required for fifo queues")
		}
		if strings.TrimSpace(evt.EventID) == "" {
			return errors.New("event_id is required for fifo queues")
		}
		input.MessageGroupId = aws.String(evt.TenantID)
		input.MessageDeduplicationId = aws.String(evt.EventID)
	}

	if _, err := p.client.SendMessage(ctx, input); err != nil {
		return fmt.Errorf("sqs send message failed: %w", err)
	}

	return nil
}

func addStringAttr(attrs map[string]sqstypes.MessageAttributeValue, key, value string) {
	if value == "" {
		return
	}
	attrs[key] = sqstypes.MessageAttributeValue{
		DataType:    aws.String("String"),
		StringValue: aws.String(value),
	}
}
