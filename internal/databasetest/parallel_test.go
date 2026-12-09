package databasetest

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// However many tests ask at once, no more than the places there are hold one, and a test asking twice holds one.
func TestHoldLimitsTheTestsAtOnce(t *testing.T) {
	t.Parallel()
	var (
		now, most atomic.Int32
		mu        sync.Mutex
	)
	t.Run("group", func(t *testing.T) {
		t.Parallel()
		for range 3 * Parallel {
			t.Run("test", func(t *testing.T) {
				t.Parallel()
				hold(t)
				hold(t) // the same test again: the same place
				n := now.Add(1)
				mu.Lock()
				most.Store(max(most.Load(), n))
				mu.Unlock()
				t.Cleanup(func() { now.Add(-1) })
				time.Sleep(10 * time.Millisecond) // long enough for every place to fill
			})
		}
	})
	t.Cleanup(func() { // once every test is done
		if got, places := int(most.Load()), cap(places); got < 1 || got > places {
			t.Errorf("%d tests held a place at once, want 1 to %d", got, places)
		}
		if len(places) != 0 {
			t.Errorf("%d places still held, want none once the tests are done", len(places))
		}
	})
}
