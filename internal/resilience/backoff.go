package resilience

import (
	"fmt"
	"math/rand/v2"
	"time"
)

// BackoffWithJitter calcula un retraso exponencial limitado
// con jitter aleatorio y un mínimo fijo de base/2.
func BackoffWithJitter(attempt int, base, maxDelay time.Duration) (time.Duration, error) {
	if base <= 0 || maxDelay <= 0 {
		return 0, fmt.Errorf("base and maxDelay must be positive")
	}

	if attempt < 1 {
		attempt = 1
	}

	delay := min(base, maxDelay)

	// Incrementar exponencialmente sin desbordamiento.
	for i := 1; i < attempt && delay < maxDelay; i++ {

		if delay > maxDelay/2 {
			delay = maxDelay
			break
		}

		delay *= 2
	}

	// jitter: distribuye uniformemente los reintentos en [base/2, delay]
	// para no reintentar inmediatamente en 0ms ni todos al mismo segundo.
	minWait := base / 2
	if delay <= minWait {
		return delay, nil
	}
	return minWait + time.Duration(rand.Int64N(int64(delay-minWait))), nil
}
