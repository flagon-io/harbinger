package events

import "testing"

func TestRecheckWhileHeard(t *testing.T) {
	t.Parallel()
	l := NewLog(nil, "recheck")
	if got := l.recheck(); got != recheck {
		t.Errorf("unheard, a read rechecks every %v, want %v", got, recheck)
	}
	l.listeners.Add(1)
	if got := l.recheck(); got != heardRecheck {
		t.Errorf("heard, a read rechecks every %v, want %v", got, heardRecheck)
	}
	l.listeners.Add(-1)
	if got := l.recheck(); got != recheck {
		t.Errorf("no longer heard, a read rechecks every %v, want %v", got, recheck)
	}
}

func TestRelayBacksOffWhileIdle(t *testing.T) {
	t.Parallel()
	wait := RelayEvery
	for range 6 {
		wait = relayWait(wait, false)
	}
	if wait != RelayIdle {
		t.Errorf("idle, the relay waits %v, want %v", wait, RelayIdle)
	}
	if w := relayWait(wait, true); w != RelayEvery {
		t.Errorf("after moving events, the relay waits %v, want %v", w, RelayEvery)
	}
}
