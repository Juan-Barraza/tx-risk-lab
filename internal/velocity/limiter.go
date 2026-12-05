package velocity

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	client     *redis.Client
	window     time.Duration
	maxAllowed int64
}

func NewLimiter(client *redis.Client, window time.Duration, maxAllowed int64) *Limiter {
	return &Limiter{
		client:     client,
		window:     window,
		maxAllowed: maxAllowed,
	}
}

type CheckResult struct {
	Count   int64
	Allowed bool
}

// RecordAndCheck registra el evento con su timestamp (en ms) como score,
// elimina los eventos fuera de la ventana deslizante y devuelve el conteo actual.
func (l *Limiter) RecordAndCheck(ctx context.Context, tenantID, accountID, eventID string, now time.Time) (CheckResult, error) {
	key := fmt.Sprintf("vel:%s:%s", tenantID, accountID)

	nowMs := now.UnixMilli()
	// Todo lo que tenga score menor o igual a este valor ya está fuera de la ventana
	minScoreMs := now.Add(-l.window).UnixMilli()

	pipe := l.client.TxPipeline()

	// 1. Limpiar eventos viejos fuera de la ventana
	pipe.ZRemRangeByScore(ctx, key, "-inf", fmt.Sprintf("%d", minScoreMs))

	// 2. Agregar el evento actual usando el timestamp como score
	pipe.ZAdd(ctx, key, redis.Z{
		Score:  float64(nowMs),
		Member: eventID,
	})

	// 3. Contar cuántos eventos quedan dentro de la ventana
	countCmd := pipe.ZCard(ctx, key)

	// 4. Refrescar TTL para liberar memoria si la cuenta deja de operar
	pipe.Expire(ctx, key, l.window+time.Minute)

	if _, err := pipe.Exec(ctx); err != nil {
		return CheckResult{}, fmt.Errorf("redis velocity pipeline failed: %w", err)
	}

	count := countCmd.Val()
	return CheckResult{
		Count:   count,
		Allowed: count <= l.maxAllowed,
	}, nil
}
