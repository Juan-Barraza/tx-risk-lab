package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Barraza/tx-risk-lab/internal/decisions"
	"github.com/Juan-Barraza/tx-risk-lab/internal/idempotency"
)

type DecisionService interface {
	Evaluate(
		ctx context.Context,
		idemKey string,
		rawBody []byte,
		req decisions.EvaluateRequest,
	) (decisions.Result, error)
}

type DecisionsHandler struct {
	service DecisionService
}

func NewDecisionsHandler(service DecisionService) *DecisionsHandler {
	return &DecisionsHandler{service: service}
}

func (h *DecisionsHandler) Evaluate(c *gin.Context) {
	idemKey := c.GetHeader("Idempotency-Key")
	if idemKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header is required"})
		return
	}

	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil || len(rawBody) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request body is required"})
		return
	}

	var req decisions.EvaluateRequest
	if err := json.Unmarshal(rawBody, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json payload"})
		return
	}
	if req.EventID == "" || req.TenantID == "" || req.AccountID == "" || req.Amount <= 0 || req.DeviceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing or invalid required fields"})
		return
	}

	res, err := h.service.Evaluate(c.Request.Context(), idemKey, rawBody, req)
	if err != nil {
		switch {
		case errors.Is(err, idempotency.ErrHashMismatch):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		case errors.Is(err, idempotency.ErrInProgress):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		case errors.Is(err, decisions.ErrVelocityUnavailable):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		}
		return
	}

	c.Data(res.StatusCode, "application/json", res.Body)
}
