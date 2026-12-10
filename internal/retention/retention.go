// Package retention is how long the platform keeps what it keeps, and what a legal hold does to that
// (docs/engineering/compliance.md#retention-and-legal-hold).
//
// Each kind of kept data has a policy: how long it's kept by default, the kind of record the jurisdiction rules set a
// minimum for (internal/jurisdiction), and whether a workspace's legal hold suspends it. Whatever removes kept data
// past its time does so through Run, and only through Run, which:
//
//   - keeps everything the policy or any minimum in force still asks for: the cutoff is the later of the two;
//   - asks for the workspace's legal holds before it removes anything, and again before every batch, and removes
//     nothing while one covers the kind;
//   - fails closed: no way to ask for holds, or an error asking, removes nothing.
//
// The invariant is that a legal hold always beats retention. A hold covers a kind when it names it or names no kind at
// all; whatever narrower scope a hold may come to have (a person, a stretch of time) only narrows what it holds, so a
// hold read as covering its whole kind keeps at least as much as it asks for.
package retention

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/jurisdiction"
)

// Action is what becomes of data past its time.
type Action string

// The actions.
const (
	// Delete removes it.
	Delete Action = "delete"
	// Anonymize keeps it, with whatever names a person taken out.
	Anonymize Action = "anonymize"
)

// Policy is one kind of kept data's retention.
type Policy struct {
	// Kind names it, as a legal hold names what it holds: lowercase words joined by underscores.
	Kind string
	// Description says what it is, for the people placing a hold.
	Description string
	// Keep is how long it's kept after it's made, by default.
	Keep time.Duration
	// Record is the kind of record whose minimums the jurisdiction rules set (jurisdiction.Rules.Retention), or empty:
	// none.
	Record string
	// Lead is the longest the event a minimum is measured from (a filing, a last use) may come after the data is
	// made: the cutoff keeps Lead past the longest minimum, so a minimum measured from a later event is still kept.
	Lead time.Duration
	// Action is what becomes of it past its time.
	Action Action
	// Holdable says whether a workspace's legal hold suspends it: what a workspace owns. What a person owns, or
	// nobody does (an expired session), isn't a workspace's to hold.
	Holdable bool
}

// The platform's kinds.
const (
	// SecurityLog is a workspace's security log (internal/securitylog's workspace_events).
	SecurityLog = "security_log"
	// PersonSecurityLog is a person's own security log (internal/securitylog's user_events).
	PersonSecurityLog = "person_security_log"
	// WebhookDeliveries are a workspace's webhook deliveries and their attempts (services/webhooks).
	WebhookDeliveries = "webhook_deliveries"
	// UsageEvents are a workspace's metered usage (services/billing's usage_events).
	UsageEvents = "usage_events"
	// Sessions are people's signed-in sessions past their expiry (services/identity).
	Sessions = "sessions"
)

// SecurityLogKeep is how long a security log entry is kept: 90 days, the audit history every plan includes
// (docs/product/pricing.md). The security log's tables refuse to delete anything younger, whoever asks.
const SecurityLogKeep = 90 * 24 * time.Hour

var catalog = []Policy{
	{Kind: SecurityLog, Description: "A workspace's security log: who did what in it, and when.",
		Keep: SecurityLogKeep, Action: Delete, Holdable: true},
	{Kind: PersonSecurityLog, Description: "A person's own security log: what happened to their account.",
		Keep: SecurityLogKeep, Action: Delete},
	{Kind: WebhookDeliveries, Description: "A workspace's webhook deliveries, what each sent and every attempt.",
		Keep: 30 * 24 * time.Hour, Action: Delete, Holdable: true},
	{Kind: UsageEvents, Description: "A workspace's metered usage, which its invoices are made from.",
		Keep: 397 * 24 * time.Hour, Record: "tax_records", Lead: 22 * 31 * 24 * time.Hour, Action: Delete,
		Holdable: true},
	{Kind: Sessions, Description: "Signed-in sessions, once they've expired.", Action: Delete},
}

// Policies is every kind's policy, by kind.
func Policies() []Policy {
	all := slices.Clone(catalog)
	slices.SortFunc(all, func(a, b Policy) int { return compare(a.Kind, b.Kind) })
	return all
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Lookup is the policy of kind, and false when there's none.
func Lookup(kind string) (Policy, bool) {
	i := slices.IndexFunc(catalog, func(p Policy) bool { return p.Kind == kind })
	if i < 0 {
		return Policy{}, false
	}
	return catalog[i], true
}

// Holdable reports whether kind is a kind a legal hold may name.
func Holdable(kind string) bool {
	p, ok := Lookup(kind)
	return ok && p.Holdable
}

// Cutoff is when data of the policy's kind made before may go, at place as of now: the later of Keep's and every
// minimum in force's, the minimum's measured from Lead after it was made. An unknown place has every rule's minimum.
func (p Policy) Cutoff(rules *jurisdiction.Rules, place jurisdiction.Place, now time.Time) time.Time {
	keep := p.Keep
	if p.Record == "" {
		return now.Add(-keep)
	}
	if a := rules.Retention(p.Record, place, now); a.Required() {
		keep = max(keep, p.Lead+a.Longest(now))
	}
	return now.Add(-keep)
}

// Before is the least UUIDv7 made at t's millisecond: every UUIDv7 made before it sorts below, so a table keyed by
// UUIDv7 finds what's past a cutoff by its key's index (id < Before(cutoff)), never by reading every row.
func Before(t time.Time) uuid.UUID {
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(max(t.UnixMilli(), 0)))
	var id uuid.UUID
	copy(id[:6], ms[2:]) // the 48-bit timestamp leading a UUIDv7
	return id
}

// Hold is a workspace's legal hold, as retention reads it.
type Hold struct {
	ID uuid.UUID
	// Kinds are what it holds; none is everything the workspace keeps.
	Kinds []string
}

// Covers reports whether the hold keeps data of kind.
func (h Hold) Covers(kind string) bool { return len(h.Kinds) == 0 || slices.Contains(h.Kinds, kind) }

// Holds says what legal holds a workspace has in force: the tenants service's, through its client, or its own.
type Holds interface {
	Holds(ctx context.Context, workspace uuid.UUID) ([]Hold, error)
}

// ErrNoHolds is a sweep of what a hold may cover with no way to ask for holds: it removes nothing.
var ErrNoHolds = errors.New("retention: no way to ask for the workspace's legal holds, so nothing is removed")

// Sweep is one pass removing a workspace's data of a kind past its time.
type Sweep struct {
	Policy Policy
	// Workspace is whose data it is; zero for what no workspace owns (a person's, an expired session).
	Workspace uuid.UUID
	// Place is where the workspace is, for the minimums; the zero Place is unknown, which has every minimum.
	Place jurisdiction.Place
	// Rules are the jurisdiction rules: jurisdiction.Default() unless a test says.
	Rules *jurisdiction.Rules
	// Holds is how the workspace's legal holds are found: required for a holdable kind.
	Holds Holds
	// Now is the time the cutoff is measured from: time.Now() unless a test says.
	Now time.Time
	// Batch is how many Remove takes at a time: 500 unless it says.
	Batch int
	// Remove removes up to limit of the data made before cutoff, oldest first, in a transaction of its own, saying how
	// many it removed. Fewer than limit means there's no more.
	Remove func(ctx context.Context, before time.Time, limit int) (int, error)
}

// Result is what a sweep did.
type Result struct {
	// Cutoff is when the data it removed was made before.
	Cutoff time.Time
	// Removed is how many it removed.
	Removed int
	// HeldBy are the holds that stopped it: none when it ran to the end.
	HeldBy []uuid.UUID
}

// Run removes what the sweep's policy no longer keeps, a batch at a time, pacing between batches (jobs.Pace), unless a
// legal hold covers it: holds are asked for before the first batch and before every one after, so a hold placed while
// it runs stops it at the next.
func Run(ctx context.Context, s Sweep) (Result, error) {
	if s.Remove == nil {
		return Result{}, errors.New("retention: a sweep needs something to remove with")
	}
	if s.Policy.Holdable && s.Workspace == (uuid.UUID{}) {
		return Result{}, fmt.Errorf("retention: %s is a workspace's, so a sweep of it names one", s.Policy.Kind)
	}
	rules := s.Rules
	if rules == nil {
		rules = jurisdiction.Default()
	}
	now := s.Now
	if now.IsZero() {
		now = time.Now()
	}
	batch := s.Batch
	if batch <= 0 {
		batch = 500
	}
	res := Result{Cutoff: s.Policy.Cutoff(rules, s.Place, now)}
	for {
		held, err := s.held(ctx)
		if err != nil || len(held) > 0 {
			res.HeldBy = held
			return res, err
		}
		n, err := s.Remove(ctx, res.Cutoff, batch)
		res.Removed += n
		if err != nil || n < batch {
			return res, err
		}
		if err := jobs.Pace(ctx); err != nil {
			return res, err
		}
	}
}

// held is the holds covering the sweep's kind in its workspace: none for a kind no hold covers.
func (s Sweep) held(ctx context.Context) ([]uuid.UUID, error) {
	if !s.Policy.Holdable {
		return nil, nil
	}
	if s.Holds == nil {
		return nil, ErrNoHolds
	}
	holds, err := s.Holds.Holds(ctx, s.Workspace)
	if err != nil {
		return nil, fmt.Errorf("retention: asking for the workspace's legal holds, so nothing is removed: %w", err)
	}
	var ids []uuid.UUID
	for _, h := range holds {
		if h.Covers(s.Policy.Kind) {
			ids = append(ids, h.ID)
		}
	}
	return ids, nil
}
