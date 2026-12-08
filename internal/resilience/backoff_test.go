package resilience

import (
	"testing"
	"time"
)

func TestBackoffWithJitter_Validation(t *testing.T) {
	if _, err := BackoffWithJitter(1, 0, time.Second); err == nil {
		t.Fatal("expected error when base <= 0")
	}
	if _, err := BackoffWithJitter(1, time.Second, 0); err == nil {
		t.Fatal("expected error when maxDelay <= 0")
	}
}

func TestBackoffWithJitter_BoundsAndNoOverflow(t *testing.T) {
	base := 100 * time.Millisecond
	maxDelay := 2 * time.Second
	minWait := base / 2

	for _, attempt := range []int{0, 1, 2, 5, 50, 1000} {
		for range 20 {
			d, err := BackoffWithJitter(attempt, base, maxDelay)
			if err != nil {
				t.Fatalf("attempt %d unexpected err: %v", attempt, err)
			}
			if d < minWait || d > maxDelay {
				t.Fatalf("attempt %d: delay %v outside [%v, %v]", attempt, d, minWait, maxDelay)
			}
		}
	}
}

func TestBackoffWithJitter_MaxDelayLessOrEqualMinWait(t *testing.T) {
	base := 100 * time.Millisecond

	for _, maxDelay := range []time.Duration{40 * time.Millisecond, 50 * time.Millisecond} {
		d, err := BackoffWithJitter(1, base, maxDelay)
		if err != nil {
			t.Fatalf("maxDelay=%v unexpected err: %v", maxDelay, err)
		}
		if d != maxDelay {
			t.Fatalf("expected %v when maxDelay <= base/2, got %v", maxDelay, d)
		}
	}
}
