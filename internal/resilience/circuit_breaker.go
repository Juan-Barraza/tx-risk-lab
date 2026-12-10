package resilience

import (
	"errors"
	"sync"
	"time"
)

var ErrCircuitOpen = errors.New("circuit breaker is open")
var ErrCallAborted = errors.New("protected call aborted")

type State string

const (
	StateClosed   State = "CLOSED"
	StateOpen     State = "OPEN"
	StateHalfOpen State = "HALF_OPEN"
)

type CircuitBreaker struct {
	mu               sync.RWMutex
	state            State
	failures         int
	failureThreshold int
	resetTimeout     time.Duration
	lastFailureAt    time.Time
	generation       uint64 // identificador de generacion de las peticiones,
	// agregado para no dejar pasar o alterar el resultado del circuito al momento de cambio de estado
	// en generaciones anteriores.
}

func NewCircuitBreaker(
	failureThreshold int,
	resetTimeout time.Duration,
) (*CircuitBreaker, error) {

	if failureThreshold <= 0 {
		return nil, errors.New("failure threshold must be positive")
	}

	if resetTimeout <= 0 {
		return nil, errors.New("reset timeout must be positive")
	}

	return &CircuitBreaker{
		state:            StateClosed,
		failureThreshold: failureThreshold,
		resetTimeout:     resetTimeout,
	}, nil
}

func (cb *CircuitBreaker) Execute(fn func() error) error {
	generation, err := cb.beforeCall()
	if err != nil {
		return err
	}

	completed := false

	defer func() {
		if !completed {
			cb.afterCall(generation, ErrCallAborted)
			return
		}
		cb.afterCall(generation, err)
	}()

	err = fn()

	completed = true
	return err
}

func (cb *CircuitBreaker) beforeCall() (uint64, error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {

	case StateClosed:
		return cb.generation, nil

	case StateOpen:
		if time.Since(cb.lastFailureAt) >= cb.resetTimeout {
			cb.setState(StateHalfOpen)
			return cb.generation, nil
		}

		return 0, ErrCircuitOpen

	case StateHalfOpen:
		return 0, ErrCircuitOpen

	default:
		return 0, ErrCircuitOpen
	}
}

func (cb *CircuitBreaker) afterCall(generation uint64, err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Ignorar operaciones de generaciones anteriores.
	if generation != cb.generation {
		return
	}

	// Exito
	if err == nil {
		cb.failures = 0
		cb.setState(StateClosed)
		return
	}

	// Registro de fallo
	cb.failures++
	cb.lastFailureAt = time.Now()

	if cb.state == StateHalfOpen ||
		cb.failures >= cb.failureThreshold {
		cb.setState(StateOpen)
	}
}

func (cb *CircuitBreaker) State() State {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

func (cb *CircuitBreaker) StateCode() float64 {
	switch cb.State() {
	case StateHalfOpen:
		return 1
	case StateOpen:
		return 2
	default:
		return 0
	}
}

func (cb *CircuitBreaker) setState(state State) {
	if cb.state == state {
		return
	}

	cb.state = state
	cb.generation++
}
