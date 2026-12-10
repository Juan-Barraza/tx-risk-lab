package tests

import (
	"context"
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
	"github.com/Juan-Barraza/tx-risk-lab/internal/http/middleware"
	"github.com/Juan-Barraza/tx-risk-lab/internal/http/routers"
	"github.com/Juan-Barraza/tx-risk-lab/internal/observability"
	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
)

func setupBloque3Deps(t *testing.T) (*pgxpool.Pool, *redis.Client, config.Config) {
	t.Helper()
	loadDotEnv("../.env")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	if os.Getenv("TEST_IN_DOCKER") != "true" {
		if cfg.DBHost == "postgres" {
			cfg.DBHost = "localhost"
		}
		if cfg.RedisHost == "redis" {
			cfg.RedisHost = "localhost"
		}
	}
	cfg.RateLimitRequests = 1000
	cfg.RateLimitWindow = time.Minute

	ctx := context.Background()
	dbPool, err := pgxpool.New(ctx, cfg.PostgresDSN())
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	if err := dbPool.Ping(ctx); err != nil {
		dbPool.Close()
		t.Fatalf("postgres unavailable: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr(),
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		dbPool.Close()
		_ = rdb.Close()
		t.Fatalf("redis unavailable: %v", err)
	}

	t.Cleanup(func() {
		_, _ = dbPool.Exec(context.Background(), `DELETE FROM outbox_events WHERE tenant_id = 'tenant-b3-test'`)
		dbPool.Close()
		_ = rdb.Close()
	})

	return dbPool, rdb, cfg
}

func TestBloque3_ReclaimStuckEvents(t *testing.T) {
	dbPool, _, _ := setupBloque3Deps(t)
	ctx := context.Background()
	repo := outbox.NewRepository(dbPool)

	eventID := fmt.Sprintf("evt-b3-stuck-%d", time.Now().UnixNano())
	_, err := dbPool.Exec(ctx, `
		INSERT INTO outbox_events (
			event_id, tenant_id, aggregate_type, aggregate_id, event_type, payload, status, updated_at
		) VALUES ($1, 'tenant-b3-test', 'decision', $1, 'decision.evaluated', '{}'::jsonb, 'PROCESSING', NOW() - INTERVAL '10 minutes')
	`, eventID)
	if err != nil {
		t.Fatalf("insert stuck event: %v", err)
	}

	reclaimed, err := repo.ReclaimStuckEvents(ctx, 5*time.Minute)
	if err != nil {
		t.Fatalf("ReclaimStuckEvents failed: %v", err)
	}
	if reclaimed < 1 {
		t.Fatalf("expected at least 1 reclaimed event, got %d", reclaimed)
	}

	var status string
	if err := dbPool.QueryRow(ctx, `SELECT status FROM outbox_events WHERE event_id = $1`, eventID).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != "PENDING" {
		t.Fatalf("expected PENDING after reclaim, got %s", status)
	}
}

func TestBloque3_DeadLetterListReplayAndObservability(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbPool, rdb, cfg := setupBloque3Deps(t)
	ctx := context.Background()

	metrics := observability.NewMetrics()
	router := gin.New()
	router.Use(
		gin.Recovery(),
		middleware.RequestID(),
		middleware.Prometheus(metrics),
	)
	routers.Setup(router, dbPool, rdb, cfg, metrics)

	eventID := fmt.Sprintf("evt-b3-dlq-%d", time.Now().UnixNano())
	_, err := dbPool.Exec(ctx, `
		INSERT INTO outbox_events (
			event_id, tenant_id, aggregate_type, aggregate_id, event_type, payload, status, attempts, last_error
		) VALUES ($1, 'tenant-b3-test', 'decision', $1, 'decision.evaluated', '{"decision":"ALLOW"}'::jsonb, 'DEAD_LETTER', 5, 'webhook 502')
	`, eventID)
	if err != nil {
		t.Fatalf("insert dead letter: %v", err)
	}

	// 1. Healthchecks + X-Request-ID
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rec.Code != http.StatusOK || rec.Header().Get(middleware.RequestIDHeader) == "" {
		t.Fatalf("expected 200 and X-Request-ID on /health/ready, code=%d", rec.Code)
	}

	// 2. Listar Dead Letters
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/outbox/dead-letters?limit=20", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), eventID) {
		t.Fatalf("expected dead letter %s in response, code=%d body=%s", eventID, rec.Code, rec.Body.String())
	}

	// 3. Replay del Dead Letter
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/outbox/dead-letters/"+eventID+"/replay", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on replay, got %d body=%s", rec.Code, rec.Body.String())
	}

	var status string
	var attempts int
	if err := dbPool.QueryRow(ctx, `SELECT status, attempts FROM outbox_events WHERE event_id = $1`, eventID).Scan(&status, &attempts); err != nil {
		t.Fatalf("query replayed event: %v", err)
	}
	if status != "PENDING" || attempts != 0 {
		t.Fatalf("expected PENDING with attempts=0, got status=%s attempts=%d", status, attempts)
	}

	// 4. Segundo replay debe devolver 404 (ya no está en DEAD_LETTER)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/outbox/dead-letters/"+eventID+"/replay", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on second replay, got %d", rec.Code)
	}

	// 5. Verificar /metrics expone las métricas de HTTP
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "txrisk_http_requests_total") {
		t.Fatalf("expected prometheus metrics, code=%d", rec.Code)
	}
}
