package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv                   string
	AppPort                  string
	DBHost                   string
	DBPort                   string
	DBUser                   string
	DBPassword               string
	DBName                   string
	DBSSLMode                string
	RedisHost                string
	RedisPort                string
	RedisPassword            string
	RedisDB                  int
	VelocityWindow           time.Duration
	VelocityMaxTx            int64
	AWSRegion                string
	OutboxPublisher          string
	OutboxSQSQueueURL        string
	OutboxSQSEndpoint        string
	OutboxWebhookURL         string
	OutboxPollInterval       time.Duration
	OutboxBatchSize          int
	OutboxBaseBackoff        time.Duration
	OutboxMaxBackoff         time.Duration
	OutboxCircuitOpenDelay   time.Duration
	OutboxPublishTimeout     time.Duration
	OutboxCBFailureThreshold int
	OutboxCBResetTimeout     time.Duration
	RateLimitRequests        int
	RateLimitWindow          time.Duration
	RateLimitFailOpen        bool
	VelocityFailurePolicy    string
}

func Load() (Config, error) {
	redisDB, err := getEnvInt("REDIS_DB", 0)
	if err != nil {
		return Config{}, err
	}

	windowMin, err := getEnvInt("VELOCITY_WINDOW_MINUTES", 10)
	if err != nil {
		return Config{}, err
	}

	maxTx, err := getEnvInt64("VELOCITY_MAX_TX", 5)
	if err != nil {
		return Config{}, err
	}
	pollInterval, err := getEnvDuration("OUTBOX_POLL_INTERVAL", 1*time.Second)
	if err != nil {
		return Config{}, err
	}

	batchSize, err := getEnvInt("OUTBOX_BATCH_SIZE", 20)
	if err != nil {
		return Config{}, err
	}

	baseBackoff, err := getEnvDuration("OUTBOX_BASE_BACKOFF", 2*time.Second)
	if err != nil {
		return Config{}, err
	}

	maxBackoff, err := getEnvDuration("OUTBOX_MAX_BACKOFF", 30*time.Second)
	if err != nil {
		return Config{}, err
	}

	circuitOpenDelay, err := getEnvDuration("OUTBOX_CIRCUIT_OPEN_DELAY", 5*time.Second)
	if err != nil {
		return Config{}, err
	}

	publishTimeout, err := getEnvDuration("OUTBOX_PUBLISH_TIMEOUT", 3*time.Second)
	if err != nil {
		return Config{}, err
	}

	cbThreshold, err := getEnvInt("OUTBOX_CB_FAILURE_THRESHOLD", 3)
	if err != nil {
		return Config{}, err
	}

	cbResetTimeout, err := getEnvDuration("OUTBOX_CB_RESET_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}

	rateLimitReqs, err := getEnvInt("RATE_LIMIT_REQUESTS", 60)
	if err != nil {
		return Config{}, err
	}

	rateLimitWindow, err := getEnvDuration("RATE_LIMIT_WINDOW", time.Minute)
	if err != nil {
		return Config{}, err
	}

	rateLimitFailOpen, err := getEnvBool("RATE_LIMIT_FAIL_OPEN", true)
	if err != nil {
		return Config{}, err
	}

	velPolicy := getEnv("VELOCITY_FAILURE_POLICY", "fail_closed")
	switch velPolicy {
	case "fail_closed", "fail_open", "degrade_review":
	default:
		return Config{}, fmt.Errorf("invalid VELOCITY_FAILURE_POLICY: %q", velPolicy)
	}

	outboxPublisher := strings.ToLower(strings.TrimSpace(os.Getenv("OUTBOX_PUBLISHER")))
	switch outboxPublisher {
	case "", "sqs", "webhook", "log":
	default:
		return Config{}, fmt.Errorf("invalid OUTBOX_PUBLISHER: %q (allowed: sqs, webhook, log)", outboxPublisher)
	}

	cfg := Config{
		AppEnv:                   getEnv("APP_ENV", "local"),
		AppPort:                  getEnv("APP_PORT", "8080"),
		DBHost:                   getEnv("DB_HOST", "postgres"),
		DBPort:                   getEnv("DB_PORT", "5432"),
		DBUser:                   os.Getenv("DB_USER"),
		DBPassword:               os.Getenv("DB_PASSWORD"),
		DBName:                   os.Getenv("DB_NAME"),
		DBSSLMode:                getEnv("DB_SSLMODE", "disable"),
		RedisHost:                getEnv("REDIS_HOST", "redis"),
		RedisPort:                getEnv("REDIS_PORT", "6379"),
		RedisPassword:            os.Getenv("REDIS_PASSWORD"),
		RedisDB:                  redisDB,
		VelocityWindow:           time.Duration(windowMin) * time.Minute,
		VelocityMaxTx:            maxTx,
		AWSRegion:                strings.TrimSpace(os.Getenv("AWS_REGION")),
		OutboxPublisher:          outboxPublisher,
		OutboxSQSQueueURL:        strings.TrimSpace(os.Getenv("OUTBOX_SQS_QUEUE_URL")),
		OutboxSQSEndpoint:        strings.TrimSpace(os.Getenv("OUTBOX_SQS_ENDPOINT")),
		OutboxWebhookURL:         strings.TrimSpace(os.Getenv("OUTBOX_WEBHOOK_URL")),
		OutboxPollInterval:       pollInterval,
		OutboxBatchSize:          batchSize,
		OutboxBaseBackoff:        baseBackoff,
		OutboxMaxBackoff:         maxBackoff,
		OutboxCircuitOpenDelay:   circuitOpenDelay,
		OutboxPublishTimeout:     publishTimeout,
		OutboxCBFailureThreshold: cbThreshold,
		OutboxCBResetTimeout:     cbResetTimeout,
		RateLimitRequests:        rateLimitReqs,
		RateLimitWindow:          rateLimitWindow,
		RateLimitFailOpen:        rateLimitFailOpen,
		VelocityFailurePolicy:    velPolicy,
	}

	if cfg.DBUser == "" || cfg.DBPassword == "" || cfg.DBName == "" {
		return Config{}, fmt.Errorf("missing required database environment variables (DB_USER, DB_PASSWORD, DB_NAME)")
	}

	return cfg, nil
}

func (c Config) PostgresDSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName, c.DBSSLMode,
	)
}

func (c Config) RedisAddr() string {
	return fmt.Sprintf("%s:%s", c.RedisHost, c.RedisPort)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %s: %w", key, err)
	}
	return parsed, nil
}

func getEnvInt64(key string, fallback int64) (int64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid int64 for %s: %w", key, err)
	}
	return parsed, nil
}

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %s: %w", key, err)
	}
	return parsed, nil
}

func getEnvBool(key string, fallback bool) (bool, error) {
	raw, ok := os.LookupEnv(key)
	if !ok || raw == "" {
		return fallback, nil
	}
	val, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid bool env %s=%q: %w", key, raw, err)
	}
	return val, nil
}
