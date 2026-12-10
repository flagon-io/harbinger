// Package metering is how the platform counts a workspace's usage of a meter that's used too often to record one
// event at a time: API and MCP requests. A Tally adds them up in memory and records each workspace's count through
// a Recorder, the billing service's client as the binary wires it, every so often, each batch with an identifier of
// its own, kept until it's recorded, so a retry never counts twice. What's used now and then (an email, a run) is
// recorded on its own, straight through the billing service's client, by whatever used it.
//
// The platform never imports a service: the Recorder is the seam the binary fills.
package metering

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"
	"uuid"
)

// Event is one batch of a meter's usage in a workspace.
type Event struct {
	Workspace uuid.UUID
	Meter     string
	Quantity  int64
	// Key identifies the batch: the same one again is the same usage, counted once.
	Key string
	At  time.Time
}

// Recorder records usage in a workspace's ledger, counting an Event's Key once however often it's sent.
type Recorder interface {
	Record(ctx context.Context, e Event) error
}

// Every is how often a Tally records what it's counted.
const Every = 10 * time.Second

// maxPending is the most batches kept for retrying while the recorder can't be reached: past it the oldest are let
// go, and said so, rather than memory growing without bound.
const maxPending = 100_000

type counter struct {
	workspace uuid.UUID
	meter     string
}

// Tally counts usage in memory and records it in batches. Its zero value isn't usable: New.
type Tally struct {
	mu       sync.Mutex
	recorder Recorder
	counts   map[counter]int64
	// pending are batches whose recording failed, their keys kept, retried first by the next Flush.
	pending []Event
}

// New returns a tally recording through r (nil: counting, but recording nothing until RecordTo).
func New(r Recorder) *Tally { return &Tally{recorder: r, counts: map[counter]int64{}} }

// RecordTo makes r the tally's recorder.
func (t *Tally) RecordTo(r Recorder) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.recorder = r
}

// Add counts n of meter in workspace.
func (t *Tally) Add(workspace uuid.UUID, meter string, n int64) {
	if t == nil || n <= 0 || workspace == uuid.Nil() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.counts[counter{workspace, meter}] += n
}

// Flush records everything counted so far, batches that failed before first, each under its own key. A batch that
// fails again is kept, with its key, for the next Flush. The first error, if any.
func (t *Tally) Flush(ctx context.Context) error {
	t.mu.Lock()
	r := t.recorder
	if r == nil {
		t.mu.Unlock()
		return nil
	}
	now := time.Now().UTC()
	batch := t.pending
	t.pending = nil
	for c, n := range t.counts {
		batch = append(batch, Event{Workspace: c.workspace, Meter: c.meter, Quantity: n,
			Key: "tally:" + uuid.NewV7().String(), At: now})
	}
	clear(t.counts)
	t.mu.Unlock()

	var first error
	var failed []Event
	for _, e := range batch {
		if err := r.Record(ctx, e); err != nil {
			if first == nil {
				first = err
			}
			failed = append(failed, e)
		}
	}
	if len(failed) > 0 {
		t.mu.Lock()
		t.pending = append(failed, t.pending...)
		if over := len(t.pending) - maxPending; over > 0 {
			slog.ErrorContext(ctx, "usage not recorded: too many batches waiting", "batches", strconv.Itoa(over))
			t.pending = t.pending[over:]
		}
		t.mu.Unlock()
	}
	return first
}

// Run records what's counted every interval until ctx is done, then once more, so a deploy's draining keeps the
// last seconds' count.
func (t *Tally) Run(ctx context.Context, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			// ctx is done: the last flush gets a few seconds of its own.
			last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			if err := t.Flush(last); err != nil {
				slog.ErrorContext(last, "recording usage as the process stops", "error", err.Error())
			}
			cancel()
			return
		case <-tick.C:
			if err := t.Flush(ctx); err != nil {
				slog.WarnContext(ctx, "recording usage: kept to try again", "error", err.Error())
			}
		}
	}
}
