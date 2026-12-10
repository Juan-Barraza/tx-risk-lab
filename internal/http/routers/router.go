package routers

import (
	"context"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/http/handler"
	"github.com/Juan-Barraza/tx-risk-lab/internal/observability"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"

	"github.com/Juan-Barraza/tx-risk-lab/internal/config"
)

func Setup(
	router *gin.Engine,
	db *pgxpool.Pool,
	rdb *redis.Client,
	cfg config.Config,
	metrics *observability.Metrics,
) {
	healthHandler := handler.NewHealthHandler(map[string]handler.CheckFunc{
		"postgres": func(ctx context.Context) error {
			return db.Ping(ctx)
		},
		"redis": func(ctx context.Context) error {
			return rdb.Ping(ctx).Err()
		},
	}, 2*time.Second)

	router.GET("/health", healthHandler.Live)
	router.GET("/health/live", healthHandler.Live)
	router.GET("/health/ready", healthHandler.Ready)

	if metrics != nil {
		router.GET("/metrics", gin.WrapH(promhttp.HandlerFor(metrics.Registry, promhttp.HandlerOpts{})))
	}

	api := router.Group("/api")
	v1 := api.Group("/v1")
	{
		setDecisionsRouter(v1, db, rdb, cfg, metrics)
		setOutboxRouter(v1, db)
	}
}
