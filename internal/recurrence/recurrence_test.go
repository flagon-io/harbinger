package recurrence_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/recurrence"
)

func keys(t *testing.T, r recurrence.Rule, from, to string) []string {
	t.Helper()
	f, _ := time.Parse(time.RFC3339, from)
	u, _ := time.Parse(time.RFC3339, to)
	occ, err := r.Between(f, u)
	if err != nil {
		t.Fatalf("Between: %v", err)
	}
	out := make([]string, 0, len(occ))
	for _, o := range occ {
		out = append(out, o.Key())
	}
	return out
}

// Quarterly on the second Tuesday, at 9:00 local through a clock change: the wall-clock time holds, the instant moves.
func TestQuarterlyKeepsTheWallClock(t *testing.T) {
	t.Parallel()
	r := recurrence.Rule{Rule: "FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU", Starts: "2027-01-12T09:00:00", Zone: "America/Denver"}
	got := keys(t, r, "2027-01-01T00:00:00Z", "2028-01-01T00:00:00Z")
	want := []string{"2027-01-12T09:00:00", "2027-04-13T09:00:00", "2027-07-13T09:00:00", "2027-10-12T09:00:00"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	f, _ := time.Parse(time.RFC3339, "2027-01-01T00:00:00Z")
	u, _ := time.Parse(time.RFC3339, "2027-08-01T00:00:00Z")
	occ, _ := r.Between(f, u)
	if occ[0].At.Format(time.RFC3339) != "2027-01-12T16:00:00Z" || occ[2].At.Format(time.RFC3339) != "2027-07-13T15:00:00Z" {
		t.Errorf("instants %v and %v: winter is UTC-7, summer UTC-6", occ[0].At, occ[2].At)
	}
}

// Every two weeks on chosen weekdays, in a seasonal window (BYMONTH), less an exclusion, plus an addition.
func TestWeekdaysSeasonsExclusionsAndAdditions(t *testing.T) {
	t.Parallel()
	r := recurrence.Rule{
		Rule: "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYMONTH=4,5", Starts: "2027-04-05T08:00:00", Zone: "America/Chicago",
		Exclusions: []string{"2027-04-08T08:00:00"}, Additions: []string{"2027-06-01T08:00:00"},
	}
	got := keys(t, r, "2027-01-01T00:00:00Z", "2027-07-01T00:00:00Z")
	want := []string{
		"2027-04-05T08:00:00", "2027-04-19T08:00:00", "2027-04-22T08:00:00", "2027-05-03T08:00:00",
		"2027-05-06T08:00:00", "2027-05-17T08:00:00", "2027-05-20T08:00:00", "2027-05-31T08:00:00", "2027-06-01T08:00:00",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The window is half-open, and expanding the same window twice answers the same occurrences.
func TestWindowIsHalfOpenAndStable(t *testing.T) {
	t.Parallel()
	r := recurrence.Rule{Rule: "FREQ=WEEKLY", Starts: "2027-03-01T10:00:00", Zone: "UTC"}
	a := keys(t, r, "2027-03-01T10:00:00Z", "2027-03-15T10:00:00Z")
	b := keys(t, r, "2027-03-01T10:00:00Z", "2027-03-15T10:00:00Z")
	if want := []string{"2027-03-01T10:00:00", "2027-03-08T10:00:00"}; !slices.Equal(a, want) || !slices.Equal(a, b) {
		t.Errorf("got %v and %v, want %v", a, b, want)
	}
}

func TestCheckRefuses(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]recurrence.Rule{
		"no zone":          {Rule: "FREQ=DAILY", Starts: "2027-01-01T09:00:00"},
		"a made-up zone":   {Rule: "FREQ=DAILY", Starts: "2027-01-01T09:00:00", Zone: "Mars/Olympus"},
		"an offset anchor": {Rule: "FREQ=DAILY", Starts: "2027-01-01T09:00:00Z", Zone: "UTC"},
		"minutely":         {Rule: "FREQ=MINUTELY", Starts: "2027-01-01T09:00:00", Zone: "UTC"},
		"its own DTSTART":  {Rule: "DTSTART:20270101T090000Z\nRRULE:FREQ=DAILY", Starts: "2027-01-01T09:00:00", Zone: "UTC"},
		"not a rule":       {Rule: "EVERY=TUESDAY", Starts: "2027-01-01T09:00:00", Zone: "UTC"},
		"a bad exclusion":  {Rule: "FREQ=DAILY", Starts: "2027-01-01T09:00:00", Zone: "UTC", Exclusions: []string{"tomorrow"}},
	} {
		if err := r.Check(); !errors.Is(err, recurrence.ErrRule) {
			t.Errorf("%s: %v, want ErrRule", name, err)
		}
	}
	if err := (recurrence.Rule{Rule: "FREQ=MONTHLY;BYMONTHDAY=-1", Starts: "2027-01-31T09:00:00", Zone: "Europe/Berlin"}).Check(); err != nil {
		t.Errorf("the last day of every month: %v", err)
	}
}
