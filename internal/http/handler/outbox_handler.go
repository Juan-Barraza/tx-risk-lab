package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
)

type OutboxAdminStore interface {
	ListDeadLetters(ctx context.Context, limit int) ([]outbox.Event, error)
	ReplayDeadLetter(ctx context.Context, eventID string) error
}

type OutboxHandler struct {
	store OutboxAdminStore
}

func NewOutboxHandler(store OutboxAdminStore) *OutboxHandler {
	return &OutboxHandler{store: store}
}

func (h *OutboxHandler) ListDeadLetters(c *gin.Context) {
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be a positive integer"})
			return
		}
		limit = parsed
	}

	events, err := h.store.ListDeadLetters(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list dead letters"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"count":  len(events),
		"events": events,
	})
}

func (h *OutboxHandler) ReplayDeadLetter(c *gin.Context) {
	eventID := c.Param("event_id")
	if eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "event_id is required"})
		return
	}

	err := h.store.ReplayDeadLetter(c.Request.Context(), eventID)
	if err != nil {
		if errors.Is(err, outbox.ErrDeadLetterNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to replay dead letter"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "requeued",
		"event_id": eventID,
	})
}
