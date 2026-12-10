// Package recurrence expands a recurring thing's rule into its occurrences (docs/engineering/time-place-money.md#recurrence):
// an RFC 5545 rule anchored at a local time in an IANA zone, with exceptions (EXDATE) and additions (RDATE), so 9:00
// stays 9:00 across every clock change. It's the only code that expands a rule.
//
//   - The rule is RRULE's grammar, kept as its string, checked when it's written (Rule.Check). Every part is taken
//     but FREQ=SECONDLY and FREQ=MINUTELY, which no business schedule needs and which make expansion unbounded, and
//     DTSTART, which is the anchor's, never the rule's.
//   - The anchor, exclusions and additions are local times ("2027-01-04T09:00:00") in Zone.
//   - A rule with neither COUNT nor UNTIL runs forever, and is expanded only over a window (Rule.Between).
//   - Each occurrence keeps its local time, which keys it (with its series) wherever an occurrence becomes a record,
//     and the instant derived from it, through Go's zone database alone: Postgres never converts between zones.
//
// Working calendars apply after expansion, never inside the rule: an occurrence on a closed day is moved by its
// owner's policy, not by a longer rule.
package recurrence

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// LocalLayout is a local time's wire form: a wall-clock time, with no offset, read in a zone.
const LocalLayout = "2006-01-02T15:04:05"

// Rule is a recurrence as objects and fields' recurrence type writes it.
type Rule struct {
	Rule       string   `json:"rule" minLength:"1" maxLength:"500" doc:"The rule, in RFC 5545's RRULE grammar, without DTSTART: every part but FREQ=SECONDLY and FREQ=MINUTELY." example:"FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU"`
	Starts     string   `json:"starts" doc:"The first occurrence, a local time in zone, which every other keeps the wall-clock time of." example:"2027-01-12T09:00:00"`
	Zone       string   `json:"zone" doc:"The IANA zone the local times are in." example:"America/Denver"`
	Exclusions []string `json:"exclusions" required:"false" nullable:"false" maxItems:"500" doc:"Occurrences skipped (RFC 5545's EXDATE), as local times in zone." example:"[]"`
	Additions  []string `json:"additions" required:"false" nullable:"false" maxItems:"500" doc:"Occurrences added (RFC 5545's RDATE), as local times in zone." example:"[]"`
}

// Occurrence is one occurrence of a rule.
type Occurrence struct {
	// Local is its wall-clock time, in its rule's zone's location: what keys it, with its series.
	Local time.Time
	// At is the instant derived from Local, in UTC.
	At time.Time
}

// Key is the occurrence's local time as the wire writes one: with its series, what keys it wherever it's a record.
func (o Occurrence) Key() string { return o.Local.Format(LocalLayout) }

// ErrRule is a rule that can't be expanded, with why.
var ErrRule = errors.New("recurrence: invalid rule")

// Check says whether the rule is one Between can expand, and why not: its zone, its anchor, its rule's grammar and
// parts, and its exclusions' and additions' times.
func (r Rule) Check() error {
	_, err := r.compile()
	return err
}

// Location is the rule's zone, from Go's zone database.
func (r Rule) Location() (*time.Location, error) {
	if r.Zone == "" || r.Zone == "Local" {
		return nil, fmt.Errorf("%w: zone is an IANA zone, such as America/Denver", ErrRule)
	}
	loc, err := time.LoadLocation(r.Zone)
	if err != nil {
		return nil, fmt.Errorf("%w: %q isn't an IANA zone", ErrRule, r.Zone)
	}
	return loc, nil
}

// ParseLocal reads a local time in loc.
func ParseLocal(s string, loc *time.Location) (time.Time, error) {
	t, err := time.ParseInLocation(LocalLayout, s, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %q isn't a local time, such as 2027-01-12T09:00:00", ErrRule, s)
	}
	return t, nil
}

type compiled struct {
	loc        *time.Location
	rule       *rrule.RRule
	exclusions map[string]bool
	additions  []time.Time
}

func (r Rule) compile() (compiled, error) {
	loc, err := r.Location()
	if err != nil {
		return compiled{}, err
	}
	start, err := ParseLocal(r.Starts, loc)
	if err != nil {
		return compiled{}, err
	}
	text := strings.TrimPrefix(strings.TrimSpace(r.Rule), "RRULE:")
	upper := strings.ToUpper(text)
	if strings.Contains(upper, "DTSTART") {
		return compiled{}, fmt.Errorf("%w: the rule has no DTSTART: starts anchors it", ErrRule)
	}
	opt, err := rrule.StrToROptionInLocation(text, loc)
	if err != nil {
		return compiled{}, fmt.Errorf("%w: %w", ErrRule, err)
	}
	if opt.Freq == rrule.SECONDLY || opt.Freq == rrule.MINUTELY {
		return compiled{}, fmt.Errorf("%w: FREQ is YEARLY, MONTHLY, WEEKLY, DAILY or HOURLY", ErrRule)
	}
	opt.Dtstart = start
	rule, err := rrule.NewRRule(*opt)
	if err != nil {
		return compiled{}, fmt.Errorf("%w: %w", ErrRule, err)
	}
	c := compiled{loc: loc, rule: rule, exclusions: map[string]bool{}}
	for _, s := range r.Exclusions {
		t, err := ParseLocal(s, loc)
		if err != nil {
			return compiled{}, err
		}
		c.exclusions[t.Format(LocalLayout)] = true
	}
	for _, s := range r.Additions {
		t, err := ParseLocal(s, loc)
		if err != nil {
			return compiled{}, err
		}
		c.additions = append(c.additions, t)
	}
	return c, nil
}

// Between is the rule's occurrences whose instants are in [from, to), plus its additions there, less its exclusions,
// in order. A window is required, since a rule may run forever.
func (r Rule) Between(from, to time.Time) ([]Occurrence, error) {
	c, err := r.compile()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Occurrence
	add := func(t time.Time) {
		key := t.In(c.loc).Format(LocalLayout)
		if c.exclusions[key] || seen[key] {
			return
		}
		at := t.UTC()
		if at.Before(from) || !at.Before(to) {
			return
		}
		seen[key] = true
		out = append(out, Occurrence{Local: t.In(c.loc), At: at})
	}
	for _, t := range c.rule.Between(from.Add(-time.Second), to, true) {
		add(t)
	}
	for _, t := range c.additions {
		add(t)
	}
	slices.SortFunc(out, func(a, b Occurrence) int { return a.At.Compare(b.At) })
	return out, nil
}
