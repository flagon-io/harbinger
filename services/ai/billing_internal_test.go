package ai

import (
	"testing"
	"time"
)

// A call's cost is the exact decimal of dollars billing's ledger takes, never a float's.
func TestDollars(t *testing.T) {
	t.Parallel()
	for micros, want := range map[int64]string{1: "0.000001", 1500: "0.0015", 1_000_000: "1", 12_345_678: "12.345678",
		2_500_000: "2.5"} {
		if got := dollars(micros); got != want {
			t.Errorf("dollars(%d) = %q, want %q", micros, got, want)
		}
	}
}

// A call billing couldn't take waits longer the older it is, from 30 seconds to an hour.
func TestRetryAfter(t *testing.T) {
	t.Parallel()
	for age, want := range map[time.Duration]time.Duration{0: 30 * time.Second, 4 * time.Minute: time.Minute,
		24 * time.Hour: time.Hour} {
		if got := retryAfter(age); got != want {
			t.Errorf("retryAfter(%s) = %s, want %s", age, got, want)
		}
	}
}
