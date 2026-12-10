package tests

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Juan-Barraza/tx-risk-lab/internal/config"
	"github.com/Juan-Barraza/tx-risk-lab/internal/decisions"
	"github.com/Juan-Barraza/tx-risk-lab/internal/http/routers"
)

type testEnv struct {
	router   *gin.Engine
	db       *pgxpool.Pool
	rdb      *redis.Client
	tenantID string
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func setupTestEnv(t *testing.T, maxTx int64) *testEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	loadDotEnv("../.env")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("failed to load config from env: %v", err)
	}

	if os.Getenv("TEST_IN_DOCKER") != "true" {
		if cfg.DBHost == "postgres" {
			cfg.DBHost = "localhost"
		}
		if cfg.RedisHost == "redis" {
			cfg.RedisHost = "localhost"
		}
	}

	cfg.VelocityMaxTx = maxTx
	cfg.VelocityWindow = 10 * time.Minute
	cfg.RateLimitRequests = 1000
	cfg.RateLimitWindow = time.Minute
	cfg.RateLimitFailOpen = true
	cfg.VelocityFailurePolicy = decisions.PolicyFailClosed

	ctx := context.Background()

	dbPool, err := pgxpool.New(ctx, cfg.PostgresDSN())
	if err != nil {
		t.Fatalf("postgres connection error: %v", err)
	}
	if err := dbPool.Ping(ctx); err != nil {
		dbPool.Close()
		t.Fatalf("postgres ping failed (¿levantaste docker compose?): %v", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr(),
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		dbPool.Close()
		_ = rdb.Close()
		t.Fatalf("redis ping failed (¿levantaste docker compose?): %v", err)
	}

	router := gin.New()
	routers.Setup(router, dbPool, rdb, cfg, nil)

	tenantID := fmt.Sprintf("tenant-test-%d", time.Now().UnixNano())

	t.Cleanup(func() {
		_, _ = dbPool.Exec(ctx, "DELETE FROM outbox_events WHERE tenant_id = $1", tenantID)
		_, _ = dbPool.Exec(ctx, "DELETE FROM decision_audit WHERE tenant_id = $1", tenantID)
		_, _ = dbPool.Exec(ctx, "DELETE FROM idempotency_keys WHERE tenant_id = $1", tenantID)
		_ = rdb.Del(ctx, fmt.Sprintf("ratelimit:%s", tenantID)).Err()
		iter := rdb.Scan(ctx, 0, fmt.Sprintf("vel:%s:*", tenantID), 0).Iterator()
		for iter.Next(ctx) {
			_ = rdb.Del(ctx, iter.Val()).Err()
		}
		dbPool.Close()
		_ = rdb.Close()
	})

	return &testEnv{
		router:   router,
		db:       dbPool,
		rdb:      rdb,
		tenantID: tenantID,
	}
}

func (e *testEnv) postEvaluate(t *testing.T, idemKey string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/decisions/evaluate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", e.tenantID)
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}

	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func TestEvaluate_MissingIdempotencyKey(t *testing.T) {
	env := setupTestEnv(t, 5)

	rec := env.postEvaluate(t, "", decisions.EvaluateRequest{
		EventID:   "evt-no-key",
		TenantID:  env.tenantID,
		AccountID: "acc-001",
		Amount:    100,
		DeviceID:  "dev-1",
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestEvaluate_IdempotencyReplayReturnsSameResponse(t *testing.T) {
	env := setupTestEnv(t, 5)

	req := decisions.EvaluateRequest{
		EventID:   fmt.Sprintf("evt-idem-%d", time.Now().UnixNano()),
		TenantID:  env.tenantID,
		AccountID: "acc-idem",
		Amount:    250.50,
		DeviceID:  "dev-ios-01",
	}
	idemKey := fmt.Sprintf("key-idem-%d", time.Now().UnixNano())

	rec1 := env.postEvaluate(t, idemKey, req)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first call expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}

	var resp1 decisions.EvaluateResponse
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("unmarshal resp1 failed: %v", err)
	}
	if resp1.Decision != "ALLOW" || resp1.Velocity10m != 1 {
		t.Fatalf("unexpected first response: %+v", resp1)
	}

	rec2 := env.postEvaluate(t, idemKey, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("replay expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}

	var resp2 decisions.EvaluateResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("unmarshal resp2 failed: %v", err)
	}
	if resp2 != resp1 {
		t.Fatalf("expected identical replay response %+v, got %+v", resp1, resp2)
	}
}

func TestEvaluate_IdempotencyHashMismatchReturns422(t *testing.T) {
	env := setupTestEnv(t, 5)

	idemKey := fmt.Sprintf("key-mismatch-%d", time.Now().UnixNano())
	eventID := fmt.Sprintf("evt-mismatch-%d", time.Now().UnixNano())

	req1 := decisions.EvaluateRequest{
		EventID:   eventID,
		TenantID:  env.tenantID,
		AccountID: "acc-mismatch",
		Amount:    100.00,
		DeviceID:  "dev-1",
	}
	rec1 := env.postEvaluate(t, idemKey, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first call expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}

	// Misma Idempotency-Key pero monto distinto
	req2 := req1
	req2.Amount = 999.99

	rec2 := env.postEvaluate(t, idemKey, req2)
	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on payload mismatch, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

func TestEvaluate_VelocityThresholdTriggersReview(t *testing.T) {
	const maxTx int64 = 3
	env := setupTestEnv(t, maxTx)

	for i := int64(1); i <= maxTx+1; i++ {
		req := decisions.EvaluateRequest{
			EventID:   fmt.Sprintf("evt-vel-%d-%d", time.Now().UnixNano(), i),
			TenantID:  env.tenantID,
			AccountID: "acc-velocity",
			Amount:    50.00,
			DeviceID:  "dev-vel-01",
		}
		idemKey := fmt.Sprintf("key-vel-%d-%d", time.Now().UnixNano(), i)

		rec := env.postEvaluate(t, idemKey, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("tx %d expected 200, got %d: %s", i, rec.Code, rec.Body.String())
		}

		var resp decisions.EvaluateResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}

		expectedDecision := "ALLOW"
		if i > maxTx {
			expectedDecision = "REVIEW"
		}
		if resp.Decision != expectedDecision || resp.Velocity10m != i {
			t.Fatalf("tx %d: expected decision=%s velocity=%d, got %+v", i, expectedDecision, i, resp)
		}
	}
}
