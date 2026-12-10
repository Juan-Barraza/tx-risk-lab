package middleware

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Juan-Barraza/tx-risk-lab/internal/observability"
	"github.com/Juan-Barraza/tx-risk-lab/internal/ratelimit"
)

const TenantIDHeader = "X-Tenant-ID"

type RateLimiter interface {
	Allow(ctx context.Context, key string) (ratelimit.Result, error)
}

type RateLimitMetrics interface {
	IncRateLimit(result string)
}

func RateLimit(limiter RateLimiter, failOpen bool, logger *slog.Logger, metrics RateLimitMetrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil {
			c.Next()
			return
		}

		key := c.GetHeader(TenantIDHeader)
		if key == "" {
			key = "ip:" + c.ClientIP()
		}

		res, err := limiter.Allow(c.Request.Context(), key)
		if err != nil {
			log := observability.LoggerWithRequestID(c.Request.Context(), logger)
			if failOpen {
				log.Warn("rate limiter unavailable, allowing request (fail-open)", "key", key, "err", err)
				if metrics != nil {
					metrics.IncRateLimit("fail_open")
				}
				c.Next()
				return
			}

			log.Error("rate limiter unavailable, rejecting request (fail-closed)", "key", key, "err", err)
			if metrics != nil {
				metrics.IncRateLimit("fail_closed")
			}
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error": "rate limiter unavailable",
			})
			return
		}

		c.Header("X-RateLimit-Limit", strconv.Itoa(res.Limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))

		if !res.Allowed {
			retryAfterSec := max(int(math.Ceil(res.RetryAfter.Seconds())), 1)
			c.Header("Retry-After", strconv.Itoa(retryAfterSec))
			if metrics != nil {
				metrics.IncRateLimit("rejected")
			}
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":               "rate limit exceeded",
				"retry_after_seconds": retryAfterSec,
			})
			return
		}

		if metrics != nil {
			metrics.IncRateLimit("allowed")
		}
		c.Next()
	}
}
