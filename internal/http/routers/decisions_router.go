package routers

import (
	"log/slog"

	"github.com/Juan-Barraza/tx-risk-lab/internal/http/middleware"
	"github.com/Juan-Barraza/tx-risk-lab/internal/observability"
	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
	"github.com/Juan-Barraza/tx-risk-lab/internal/ratelimit"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Juan-Barraza/tx-risk-lab/internal/config"
	"github.com/Juan-Barraza/tx-risk-lab/internal/decisions"
	"github.com/Juan-Barraza/tx-risk-lab/internal/http/handler"
	"github.com/Juan-Barraza/tx-risk-lab/internal/idempotency"
	"github.com/Juan-Barraza/tx-risk-lab/internal/velocity"
)

func setDecisionsRouter(
	rg *gin.RouterGroup,
	db *pgxpool.Pool,
	rdb *redis.Client,
	cfg config.Config,
	metrics *observability.Metrics,
) {
	idemStore := idempotency.NewStore(db)
	velLimiter := velocity.NewLimiter(rdb, cfg.VelocityWindow, cfg.VelocityMaxTx)
	outboxRepo := outbox.NewRepository(db)
	decRepo := decisions.NewPostgresRepository(db, outboxRepo)
	decService := decisions.NewService(decRepo, idemStore, velLimiter).
		WithMetrics(metrics).
		WithFailurePolicy(cfg.VelocityFailurePolicy)
	decHandler := handler.NewDecisionsHandler(decService)

	rl, _ := ratelimit.NewLimiter(rdb, cfg.RateLimitRequests, cfg.RateLimitWindow)

	group := rg.Group("/decisions")
	group.Use(middleware.RateLimit(rl, cfg.RateLimitFailOpen, slog.Default(), metrics))
	group.POST("/evaluate", decHandler.Evaluate)

}
