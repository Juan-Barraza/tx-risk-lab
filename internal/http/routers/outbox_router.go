package routers

import (
	"github.com/Juan-Barraza/tx-risk-lab/internal/http/handler"
	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setOutboxRouter(rg *gin.RouterGroup, db *pgxpool.Pool) {
	outboxRepo := outbox.NewRepository(db)
	outboxHandler := handler.NewOutboxHandler(outboxRepo)

	group := rg.Group("/outbox")
	group.GET("/dead-letters", outboxHandler.ListDeadLetters)
	group.POST("/dead-letters/:event_id/replay", outboxHandler.ReplayDeadLetter)
}
