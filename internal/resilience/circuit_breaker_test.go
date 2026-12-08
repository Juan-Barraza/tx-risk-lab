package resilience

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestNewCircuitBreaker_Validation(t *testing.T) {
	if _, err := NewCircuitBreaker(0, time.Second); err == nil {
		t.Fatal("expected error for non-positive failureThreshold")
	}
	if _, err := NewCircuitBreaker(3, 0); err == nil {
		t.Fatal("expected error for non-positive resetTimeout")
	}
}

func TestCircuitBreaker_OpensAfterThresholdAndRecovers(t *testing.T) {
	cb, err := NewCircuitBreaker(2, 40*time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	boom := errors.New("downstream failed")

	// 1er fallo: sigue CLOSED.
	if err := cb.Execute(func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if cb.State() != StateClosed {
		t.Fatalf("expected CLOSED after 1 failure, got %s", cb.State())
	}

	// 2do fallo: alcanza threshold -> OPEN.
	if err := cb.Execute(func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if cb.State() != StateOpen {
		t.Fatalf("expected OPEN after 2 failures, got %s", cb.State())
	}

	// Llamada inmediata mientras está OPEN -> ErrCircuitOpen sin ejecutar fn.
	called := false
	err = cb.Execute(func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}
	if called {
		t.Fatal("fn should not be executed while circuit is OPEN")
	}

	// Esperamos el resetTimeout -> HALF_OPEN -> éxito -> CLOSED.
	time.Sleep(50 * time.Millisecond)

	if err := cb.Execute(func() error { return nil }); err != nil {
		t.Fatalf("expected nil on probe success, got %v", err)
	}
	if cb.State() != StateClosed {
		t.Fatalf("expected CLOSED after half-open success, got %s", cb.State())
	}
}

func TestCircuitBreaker_HalfOpenRejectsConcurrentAndReopensOnFailure(t *testing.T) {
	cb, err := NewCircuitBreaker(1, 30*time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_ = cb.Execute(func() error { return errors.New("fail") })
	time.Sleep(40 * time.Millisecond)

	started := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()
		_ = cb.Execute(func() error {
			close(started)
			<-release
			return errors.New("probe failed")
		})
	}()

	<-started

	// Segunda llamada concurrente en HALF_OPEN debe ser rechazada inmediatamente.
	err = cb.Execute(func() error { return nil })
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen for concurrent call in HALF_OPEN, got %v", err)
	}

	close(release)
	wg.Wait()

	if cb.State() != StateOpen {
		t.Fatalf("expected OPEN after half-open probe failure, got %s", cb.State())
	}
}

func TestCircuitBreaker_PanicCountsAsFailure(t *testing.T) {
	cb, err := NewCircuitBreaker(1, time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic to propagate")
		}
		if cb.State() != StateOpen {
			t.Fatalf("expected OPEN after panic, got %s", cb.State())
		}
	}()

	_ = cb.Execute(func() error {
		panic("unexpected crash")
	})
}

func TestCircuitBreaker_ClosedSuccessResetsFailures(t *testing.T) {
	cb, err := NewCircuitBreaker(2, time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 1 fallo no abre el circuito.
	_ = cb.Execute(func() error { return errors.New("fail 1") })

	// Un éxito en CLOSED debe resetear failures y pasar por setState(StateClosed) sin cambiar estado.
	if err := cb.Execute(func() error { return nil }); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}

	// Otro fallo suelto tampoco debe abrir el circuito porque failures volvió a 0.
	_ = cb.Execute(func() error { return errors.New("fail 2") })
	if cb.State() != StateClosed {
		t.Fatalf("expected CLOSED after reset, got %s", cb.State())
	}
}

func TestCircuitBreaker_StaleGenerationIgnored(t *testing.T) {
	cb, err := NewCircuitBreaker(1, time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)

	// Llamada 1 entra en generación 0 y queda en vuelo.
	go func() {
		defer wg.Done()
		_ = cb.Execute(func() error {
			close(entered)
			<-release
			return nil
		})
	}()

	<-entered

	// Llamada 2 falla y abre el circuito (sube generation a 1).
	_ = cb.Execute(func() error { return errors.New("trip") })
	if cb.State() != StateOpen {
		t.Fatalf("expected OPEN, got %s", cb.State())
	}

	// Llamada 1 termina con éxito usando generación vieja (0): debe ignorarse y seguir OPEN.
	close(release)
	wg.Wait()

	if cb.State() != StateOpen {
		t.Fatalf("expected OPEN after stale generation finished, got %s", cb.State())
	}
}

func TestCircuitBreaker_UnknownStateReturnsCircuitOpen(t *testing.T) {
	cb, err := NewCircuitBreaker(1, time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cb.state = State("UNKNOWN")
	if err := cb.Execute(func() error { return nil }); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen for unknown state, got %v", err)
	}
}
