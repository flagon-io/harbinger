package retention_test

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jurisdiction"
	"github.com/flagon-io/harbinger/internal/retention"
)

// holds is a workspace's legal holds, as a test sets them: changeable while a sweep runs.
type holds struct {
	mu    sync.Mutex
	by    map[uuid.UUID][]retention.Hold
	err   error
	asked int
}

func (h *holds) Holds(_ context.Context, workspace uuid.UUID) ([]retention.Hold, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked++
	return h.by[workspace], h.err
}

func (h *holds) place(workspace uuid.UUID, kinds ...string) uuid.UUID {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := uuid.NewV7()
	h.by[workspace] = append(h.by[workspace], retention.Hold{ID: id, Kinds: kinds})
	return id
}

// store is a kind's data in two workspaces: how many rows each has left.
type store struct {
	mu   sync.Mutex
	left map[uuid.UUID]int
}

func (s *store) remover(workspace uuid.UUID, after func()) func(context.Context, time.Time, int) (int, error) {
	return func(context.Context, time.Time, int) (int, error) {
		s.mu.Lock()
		n := min(s.left[workspace], 10)
		s.left[workspace] -= n
		s.mu.Unlock()
		if after != nil {
			after()
		}
		return n, nil
	}
}

func policy(t *testing.T, kind string) retention.Policy {
	t.Helper()
	p, ok := retention.Lookup(kind)
	if !ok {
		t.Fatalf("no policy for %s", kind)
	}
	return p
}

// The invariant: a legal hold always beats retention. A hold covering the kind (naming it, or naming none) stops the
// sweep before it removes anything, in its workspace alone; a hold on another kind doesn't.
func TestALegalHoldAlwaysBeatsRetention(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{retention.SecurityLog, retention.WebhookDeliveries, retention.UsageEvents} {
		for name, kinds := range map[string][]string{"naming it": {kind}, "naming none": nil} {
			t.Run(kind+" "+name, func(t *testing.T) {
				t.Parallel()
				a, b := uuid.NewV7(), uuid.NewV7()
				h := &holds{by: map[uuid.UUID][]retention.Hold{}}
				id := h.place(a, kinds...)
				h.place(b, "some_other_kind")
				s := &store{left: map[uuid.UUID]int{a: 25, b: 25}}
				res, err := retention.Run(t.Context(), retention.Sweep{Policy: policy(t, kind), Workspace: a,
					Holds: h, Batch: 10, Remove: s.remover(a, nil)})
				if err != nil || res.Removed != 0 || len(res.HeldBy) != 1 || res.HeldBy[0] != id || s.left[a] != 25 {
					t.Errorf("held: %+v (%v), %d left, want nothing removed, held by %v", res, err, s.left[a], id)
				}
				res, err = retention.Run(t.Context(), retention.Sweep{Policy: policy(t, kind), Workspace: b,
					Holds: h, Batch: 10, Remove: s.remover(b, nil)})
				if err != nil || res.Removed != 25 || res.HeldBy != nil || s.left[b] != 0 {
					t.Errorf("the other workspace, its hold on another kind: %+v (%v), want all 25 removed", res, err)
				}
			})
		}
	}
}

// A hold placed while a sweep runs stops it at its next batch: holds are asked for before every one.
func TestAHoldPlacedMidSweepStopsIt(t *testing.T) {
	t.Parallel()
	a := uuid.NewV7()
	h := &holds{by: map[uuid.UUID][]retention.Hold{}}
	s := &store{left: map[uuid.UUID]int{a: 100}}
	batches := 0
	res, err := retention.Run(t.Context(), retention.Sweep{Policy: policy(t, retention.SecurityLog), Workspace: a,
		Holds: h, Batch: 10, Remove: s.remover(a, func() {
			batches++
			if batches == 2 {
				h.place(a)
			}
		})})
	if err != nil || res.Removed != 20 || len(res.HeldBy) != 1 || s.left[a] != 80 {
		t.Errorf("held after two batches: %+v (%v), %d left, want 20 removed and the hold named", res, err, s.left[a])
	}
	if h.asked != 3 {
		t.Errorf("holds asked for %d times, want before each of the 3 batches", h.asked)
	}
}

// Retention fails closed: no way to ask for holds, or an error asking, removes nothing.
func TestRetentionFailsClosed(t *testing.T) {
	t.Parallel()
	a := uuid.NewV7()
	removed := false
	remove := func(context.Context, time.Time, int) (int, error) { removed = true; return 0, nil }
	if _, err := retention.Run(t.Context(), retention.Sweep{Policy: policy(t, retention.SecurityLog), Workspace: a,
		Remove: remove}); !errors.Is(err, retention.ErrNoHolds) || removed {
		t.Errorf("no holds to ask: %v, removed %v; want ErrNoHolds and nothing removed", err, removed)
	}
	broken := &holds{by: map[uuid.UUID][]retention.Hold{}, err: errors.New("tenants is down")}
	if _, err := retention.Run(t.Context(), retention.Sweep{Policy: policy(t, retention.UsageEvents), Workspace: a,
		Holds: broken, Remove: remove}); err == nil || removed {
		t.Errorf("asking failed: %v, removed %v; want the error and nothing removed", err, removed)
	}
	if _, err := retention.Run(t.Context(), retention.Sweep{Policy: policy(t, retention.WebhookDeliveries),
		Holds: broken, Remove: remove}); err == nil || removed {
		t.Errorf("a workspace's kind with no workspace: %v, removed %v; want an error", err, removed)
	}
	// What no workspace owns has no holds to ask for.
	res, err := retention.Run(t.Context(), retention.Sweep{Policy: policy(t, retention.Sessions), Remove: remove})
	if err != nil || !removed || res.HeldBy != nil {
		t.Errorf("sessions: %+v (%v), want swept with no holds asked", res, err)
	}
}

// The cutoff keeps the later of the policy's time and every minimum in force, measured from the lead past it.
func TestCutoffKeepsTheMinimums(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	rules := jurisdiction.Default()
	day := 24 * time.Hour
	if got := policy(t, retention.SecurityLog).Cutoff(rules, jurisdiction.Place{}, now); got != now.Add(-90*day) {
		t.Errorf("the security log's cutoff %v, want 90 days back", got)
	}
	if got := policy(t, retention.Sessions).Cutoff(rules, jurisdiction.Place{}, now); got != now {
		t.Errorf("sessions' cutoff %v, want now: gone once expired", got)
	}
	usage := policy(t, retention.UsageEvents)
	minimum := rules.Retention(usage.Record, jurisdiction.Place{}, now)
	if !minimum.Required() {
		t.Fatalf("no minimum for %s: the usage events' policy keeps them for tax records", usage.Record)
	}
	want := now.Add(-(usage.Lead + minimum.Longest(now)))
	if got := usage.Cutoff(rules, jurisdiction.Place{}, now); !got.Equal(want) || now.Sub(got) <= usage.Keep {
		t.Errorf("usage events' cutoff %v, want %v: the minimum past its lead, longer than Keep", got, want)
	}
	// Where no rule reaches, the policy's own time.
	if got := usage.Cutoff(rules, jurisdiction.Place{Country: "AQ"}, now); !got.Equal(now.Add(-usage.Keep)) {
		t.Errorf("usage events nowhere a rule reaches: %v, want Keep's", got)
	}
}

// Before sorts below every UUIDv7 made at its time or after, and above every one made before.
func TestBefore(t *testing.T) {
	t.Parallel()
	at := time.Now()
	bound := retention.Before(at)
	for range 100 {
		id := uuid.NewV7()
		if bytes.Compare(id[:], bound[:]) < 0 {
			t.Fatalf("%v, made after %v, sorts below its bound %v", id, at, bound)
		}
	}
	earlier := retention.Before(at.Add(-time.Millisecond))
	if bytes.Compare(earlier[:], bound[:]) >= 0 {
		t.Errorf("a millisecond earlier's bound %v doesn't sort below %v", earlier, bound)
	}
}

// Every policy is sound: a kind a hold can name, what it is, and a time or a minimum.
func TestThePoliciesAreSound(t *testing.T) {
	t.Parallel()
	name := regexp.MustCompile(`^[a-z][a-z_]*[a-z]$`)
	seen := map[string]bool{}
	for _, p := range retention.Policies() {
		if !name.MatchString(p.Kind) || seen[p.Kind] {
			t.Errorf("%q: a kind is lowercase words joined by underscores, given once", p.Kind)
		}
		seen[p.Kind] = true
		if p.Description == "" || (p.Action != retention.Delete && p.Action != retention.Anonymize) {
			t.Errorf("%s: needs a description and an action", p.Kind)
		}
		if p.Keep < 0 || p.Lead < 0 || (p.Lead > 0 && p.Record == "") {
			t.Errorf("%s: a lead is past a record's minimum, and no time is negative", p.Kind)
		}
		if p.Holdable != retention.Holdable(p.Kind) {
			t.Errorf("%s: Holdable disagrees with its policy", p.Kind)
		}
	}
	if retention.Holdable("no_such_kind") || retention.Holdable(retention.Sessions) {
		t.Error("only a workspace's kinds are holdable")
	}
}
