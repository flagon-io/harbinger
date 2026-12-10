// Package localtime is a wall-clock time somewhere: what a person meant by "9:00 in Denver next July"
// (docs/engineering/time-place-money.md#the-four-kinds). It's kept as the local time and its IANA zone, never an
// offset, and the instant is derived from it in Go, against the one zone database the binary carries (time/tzdata):
// Postgres never converts between zones.
//
// Clock changes follow RFC 5545: a local time that doesn't exist (2:30 on the morning clocks go forward) is read with
// the offset before the gap, so it lands at 3:30; one that happens twice (1:30 on the morning clocks go back) is the
// first of the two.
package localtime

import (
	"errors"
	"time"

	_ "time/tzdata" // one zone database, the toolchain's, whatever the machine has
)

// Layout is a local time on the wire: no offset, no fraction.
const Layout = "2006-01-02T15:04:05"

// Time is a local time and its zone: {"local": "2027-07-14T09:00:00", "zone": "America/Denver"}.
type Time struct {
	Local string `json:"local" pattern:"^\\d{4}-\\d{2}-\\d{2}T\\d{2}:\\d{2}:\\d{2}$" doc:"The wall-clock time, with no offset." example:"2027-07-14T09:00:00"`
	Zone  string `json:"zone" minLength:"1" maxLength:"64" doc:"The IANA time zone it's in." example:"America/Denver"`
}

// Errors a Time's check gives.
var (
	ErrLocal = errors.New("isn't a local time, as 2027-07-14T09:00:00")
	ErrZone  = errors.New("isn't an IANA time zone, as America/Denver")
)

// Location is the zone named, or ErrZone. UTC is a zone; an empty name or Local isn't.
func Location(zone string) (*time.Location, error) {
	if zone == "" || zone == "Local" {
		return nil, ErrZone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, ErrZone
	}
	return loc, nil
}

// Wall is the local time's fields, read in no zone: ErrLocal if it isn't one.
func (t Time) Wall() (time.Time, error) {
	w, err := time.Parse(Layout, t.Local)
	if err != nil {
		return time.Time{}, ErrLocal
	}
	return w, nil
}

// Instant is the moment the local time is, by RFC 5545's rule for clock changes, in UTC.
func (t Time) Instant() (time.Time, error) {
	loc, err := Location(t.Zone)
	if err != nil {
		return time.Time{}, err
	}
	w, err := t.Wall()
	if err != nil {
		return time.Time{}, err
	}
	return Resolve(w, loc), nil
}

// Resolve is the instant the wall-clock time w (its fields, whatever its location) is in loc: the first of two in an
// overlap, and the offset before the gap in a gap.
func Resolve(w time.Time, loc *time.Location) time.Time {
	asUTC := time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), 0, time.UTC)
	// The offsets either side: no zone changes its offset twice in three days.
	_, before := asUTC.Add(-36 * time.Hour).In(loc).Zone()
	_, after := asUTC.Add(36 * time.Hour).In(loc).Zone()
	var found []time.Time
	for _, off := range []int{before, after} {
		c := asUTC.Add(-time.Duration(off) * time.Second)
		if sameWall(c.In(loc), asUTC) {
			found = append(found, c)
		}
	}
	switch {
	case len(found) == 0: // a gap: the offset before it
		return asUTC.Add(-time.Duration(before) * time.Second).UTC()
	case len(found) == 2 && found[1].Before(found[0]):
		return found[1].UTC()
	default:
		return found[0].UTC()
	}
}

func sameWall(a, w time.Time) bool {
	ay, am, ad := a.Date()
	wy, wm, wd := w.Date()
	return ay == wy && am == wm && ad == wd && a.Hour() == w.Hour() && a.Minute() == w.Minute() &&
		a.Second() == w.Second()
}

// At is the local time an instant is in zone loc.
func At(instant time.Time, loc *time.Location) Time {
	return Time{Local: instant.In(loc).Format(Layout), Zone: loc.String()}
}

// Validate checks the local time and its zone.
func (t Time) Validate() error {
	if _, err := t.Wall(); err != nil {
		return err
	}
	_, err := Location(t.Zone)
	return err
}
