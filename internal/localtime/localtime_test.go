package localtime_test

import (
	"errors"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/localtime"
)

func TestInstant(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, local, zone, want string
	}{
		{"summer in Denver", "2027-07-14T09:00:00", "America/Denver", "2027-07-14T15:00:00Z"},
		{"winter in Denver", "2027-01-14T09:00:00", "America/Denver", "2027-01-14T16:00:00Z"},
		// 2027-03-14 02:30 doesn't happen in New York: the offset before the gap (-05:00) makes it 03:30 EDT.
		{"in the spring gap", "2027-03-14T02:30:00", "America/New_York", "2027-03-14T07:30:00Z"},
		// 2027-11-07 01:30 happens twice in New York: the first, still EDT (-04:00).
		{"in the autumn overlap", "2027-11-07T01:30:00", "America/New_York", "2027-11-07T05:30:00Z"},
		{"in UTC", "2027-01-01T00:00:00", "UTC", "2027-01-01T00:00:00Z"},
		{"in a zone with no clock changes", "2027-07-14T09:00:00", "America/Phoenix", "2027-07-14T16:00:00Z"},
		{"a half-hour zone", "2027-07-14T09:00:00", "Asia/Kolkata", "2027-07-14T03:30:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := localtime.Time{Local: tc.local, Zone: tc.zone}.Instant()
			if err != nil {
				t.Fatal(err)
			}
			if got.Format(time.RFC3339) != tc.want {
				t.Errorf("got %s, want %s", got.Format(time.RFC3339), tc.want)
			}
		})
	}
}

func TestRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		t    localtime.Time
		want error
	}{
		{localtime.Time{Local: "2027-07-14T09:00:00", Zone: "Mars/Olympus"}, localtime.ErrZone},
		{localtime.Time{Local: "2027-07-14T09:00:00", Zone: ""}, localtime.ErrZone},
		{localtime.Time{Local: "2027-07-14T09:00:00", Zone: "Local"}, localtime.ErrZone},
		{localtime.Time{Local: "2027-07-14T09:00:00-06:00", Zone: "America/Denver"}, localtime.ErrLocal},
		{localtime.Time{Local: "2027-07-14 09:00", Zone: "America/Denver"}, localtime.ErrLocal},
	} {
		if err := tc.t.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v, want %v", tc.t, err, tc.want)
		}
	}
}

func TestAt(t *testing.T) {
	t.Parallel()
	loc, err := localtime.Location("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	got := localtime.At(time.Date(2027, 7, 14, 15, 0, 0, 0, time.UTC), loc)
	if got != (localtime.Time{Local: "2027-07-14T09:00:00", Zone: "America/Denver"}) {
		t.Errorf("got %+v", got)
	}
}
