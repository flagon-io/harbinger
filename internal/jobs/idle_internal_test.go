package jobs

import (
	"testing"
	"time"
)

func TestIdleWait(t *testing.T) {
	t.Parallel()
	poll, idle := time.Second, 5*time.Second
	wait, got := poll, []time.Duration{}
	for range 5 {
		wait = idleWait(wait, poll, idle, false)
		got = append(got, wait)
	}
	want := []time.Duration{2 * time.Second, 4 * time.Second, idle, idle, idle}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("empty looks waited %v, want %v", got, want)
		}
	}
	if w := idleWait(idle, poll, idle, true); w != poll {
		t.Errorf("after a look that found jobs, waited %v, want %v", w, poll)
	}
}
