package metering

import (
	"context"
	"errors"
	"sync"
	"testing"
	"uuid"
)

// recorder keeps what's recorded by key, as the ledger does: the same key twice counts once. fail makes it fail.
type recorder struct {
	mu    sync.Mutex
	fail  bool
	sent  int
	byKey map[string]Event
}

func (r *recorder) Record(_ context.Context, e Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent++
	if r.fail {
		return errors.New("billing can't be reached")
	}
	r.byKey[e.Key] = e
	return nil
}

func (r *recorder) total(workspace uuid.UUID) int64 {
	var n int64
	for _, e := range r.byKey {
		if e.Workspace == workspace {
			n += e.Quantity
		}
	}
	return n
}

func TestTally(t *testing.T) {
	t.Parallel()
	r := &recorder{byKey: map[string]Event{}}
	tally := New(r)
	a, b := uuid.NewV7(), uuid.NewV7()
	for range 3 {
		tally.Add(a, "requests", 1)
	}
	tally.Add(b, "requests", 2)
	tally.Add(uuid.Nil(), "requests", 1) // no workspace: nothing to count against
	if err := tally.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if r.total(a) != 3 || r.total(b) != 2 || len(r.byKey) != 2 {
		t.Errorf("recorded %+v", r.byKey)
	}
	// Nothing new: nothing sent.
	sent := r.sent
	if err := tally.Flush(t.Context()); err != nil || r.sent != sent {
		t.Errorf("an empty flush sent %d", r.sent-sent)
	}
}

// A batch that fails is kept with its key and sent again: the same key, so the ledger counts it once, and nothing is
// lost meanwhile.
func TestTallyRetriesWithTheSameKey(t *testing.T) {
	t.Parallel()
	r := &recorder{byKey: map[string]Event{}, fail: true}
	tally := New(r)
	a := uuid.NewV7()
	tally.Add(a, "requests", 5)
	if err := tally.Flush(t.Context()); err == nil {
		t.Fatal("a failed flush said nothing")
	}
	if len(tally.pending) != 1 {
		t.Fatalf("pending: %+v", tally.pending)
	}
	key := tally.pending[0].Key
	r.fail = false
	tally.Add(a, "requests", 1)
	if err := tally.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.byKey[key]; !ok || r.total(a) != 6 || len(tally.pending) != 0 {
		t.Errorf("after the retry: %+v, pending %+v", r.byKey, tally.pending)
	}
}

func TestTallyWithoutRecorder(t *testing.T) {
	t.Parallel()
	tally := New(nil)
	a := uuid.NewV7()
	tally.Add(a, "requests", 1)
	if err := tally.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := &recorder{byKey: map[string]Event{}}
	tally.RecordTo(r)
	if err := tally.Flush(t.Context()); err != nil || r.total(a) != 1 {
		t.Errorf("kept until a recorder: %+v", r.byKey)
	}
	var none *Tally
	none.Add(a, "requests", 1) // a nil tally counts nothing, and doesn't panic
}
