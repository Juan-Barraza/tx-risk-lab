package routers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Juan-Barraza/tx-risk-lab/internal/config"
)

func Setup(router *gin.Engine, db *pgxpool.Pool, rdb *redis.Client, cfg config.Config) {
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := router.Group("/api")
	v1 := api.Group("/v1")
	{
		setDecisionsRouter(v1, db, rdb, cfg)
	}
}
