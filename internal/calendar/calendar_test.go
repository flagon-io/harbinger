package calendar_test

import (
	"slices"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/calendar"
)

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func show(ivs []calendar.Interval) []string {
	out := make([]string, 0, len(ivs))
	for _, iv := range ivs {
		out = append(out, iv.Start.UTC().Format(time.RFC3339)+"/"+iv.End.UTC().Format(time.RFC3339))
	}
	return out
}

func same(a, b []string) bool { return slices.Equal(a, b) }

func TestOpen(t *testing.T) {
	t.Parallel()
	c := calendar.Calendar{
		Zone: "America/Denver",
		Weekly: map[string][]calendar.Hours{
			"mon": {{From: "08:00", To: "12:00"}, {From: "13:00", To: "17:00"}},
			"tue": {{From: "08:00", To: "17:00"}},
			"fri": {{From: "22:00", To: "06:00"}},
		},
		Exceptions: []calendar.Exception{
			{On: "2027-01-05", Hours: nil, Reason: "Closed"},
			{On: "2027-01-09", Hours: []calendar.Hours{{From: "09:00", To: "11:00"}}, Reason: "Make-up day"},
		},
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	// The week of Monday 2027-01-04 (Denver is -07:00 in January).
	got, err := c.Open(at("2027-01-04T00:00:00-07:00"), at("2027-01-11T00:00:00-07:00"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"2027-01-04T15:00:00Z/2027-01-04T19:00:00Z", // Monday's morning
		"2027-01-04T20:00:00Z/2027-01-05T00:00:00Z", // and afternoon
		// Tuesday the 5th is closed.
		"2027-01-09T05:00:00Z/2027-01-09T13:00:00Z", // Friday night into Saturday
		"2027-01-09T16:00:00Z/2027-01-09T18:00:00Z", // Saturday's make-up hours
	}
	if !same(show(got), want) {
		t.Errorf("got %v, want %v", show(got), want)
	}
	// Clipped to the range asked for.
	got, err = c.Open(at("2027-01-04T10:00:00-07:00"), at("2027-01-04T14:00:00-07:00"))
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"2027-01-04T17:00:00Z/2027-01-04T19:00:00Z", "2027-01-04T20:00:00Z/2027-01-04T21:00:00Z"}
	if !same(show(got), want) {
		t.Errorf("clipped: got %v, want %v", show(got), want)
	}
}

func TestOpenAcrossAClockChange(t *testing.T) {
	t.Parallel()
	c := calendar.Calendar{Zone: "America/Denver", Weekly: map[string][]calendar.Hours{"sun": {{From: "08:00", To: "17:00"}}}}
	// 2027-03-14 is the Sunday clocks go forward: 08:00 is MDT, -06:00.
	got, err := c.Open(at("2027-03-14T00:00:00Z"), at("2027-03-15T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"2027-03-14T14:00:00Z/2027-03-14T23:00:00Z"}; !same(show(got), want) {
		t.Errorf("got %v, want %v", show(got), want)
	}
}

func TestSubtract(t *testing.T) {
	t.Parallel()
	free := []calendar.Interval{{Start: at("2027-01-04T08:00:00Z"), End: at("2027-01-04T17:00:00Z")}}
	busy := []calendar.Interval{
		{Start: at("2027-01-04T07:00:00Z"), End: at("2027-01-04T09:00:00Z")},
		{Start: at("2027-01-04T12:00:00Z"), End: at("2027-01-04T13:00:00Z")},
	}
	want := []string{"2027-01-04T09:00:00Z/2027-01-04T12:00:00Z", "2027-01-04T13:00:00Z/2027-01-04T17:00:00Z"}
	if got := show(calendar.Subtract(free, busy)); !same(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]calendar.Calendar{
		"a zone that isn't":    {Zone: "Nowhere/Here"},
		"a day that isn't":     {Zone: "UTC", Weekly: map[string][]calendar.Hours{"monday": nil}},
		"a time that isn't":    {Zone: "UTC", Weekly: map[string][]calendar.Hours{"mon": {{From: "8am", To: "17:00"}}}},
		"an empty interval":    {Zone: "UTC", Weekly: map[string][]calendar.Hours{"mon": {{From: "08:00", To: "08:00"}}}},
		"a date that isn't":    {Zone: "UTC", Exceptions: []calendar.Exception{{On: "Christmas"}}},
		"a date there twice":   {Zone: "UTC", Exceptions: []calendar.Exception{{On: "2027-01-01"}, {On: "2027-01-01"}}},
		"opening at the close": {Zone: "UTC", Weekly: map[string][]calendar.Hours{"mon": {{From: "24:00", To: "08:00"}}}},
	} {
		if err := c.Validate(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
