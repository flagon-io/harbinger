// Package calendar is a working calendar: when something is open, as weekly local hours and exceptions by date
// (docs/engineering/time-place-money.md#working-calendars), and the open intervals it gives over a range of instants.
//
// Hours are local, several a day; an interval may run past midnight ("22:00" to "06:00") and belongs to the day it
// starts on. A weekday with no hours is closed. An exception replaces a date's hours: none closes it, and some open a
// day that's normally closed. Holiday sets and layering (a resource's calendar over its place's over the
// workspace's) come with the places service; a calendar here stands alone.
package calendar

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/flagon-io/harbinger/internal/localtime"
)

// Days are the weekly keys, Sunday first as time.Weekday counts.
var Days = [7]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// Hours is one open interval in a day, local: from "08:00" to "12:00". "24:00" ends a day.
type Hours struct {
	From string `json:"from" pattern:"^([01]\\d|2[0-3]):[0-5]\\d$" doc:"When it opens, local, as HH:MM." example:"08:00"`
	To   string `json:"to" pattern:"^(([01]\\d|2[0-3]):[0-5]\\d|24:00)$" doc:"When it closes, local, as HH:MM: before from runs past midnight, and 24:00 is the day's end." example:"17:00"`
}

// Exception is a date's own hours: none closes it.
type Exception struct {
	On     string  `json:"on" format:"date" doc:"The date." example:"2026-12-24"`
	Hours  []Hours `json:"hours" nullable:"false" maxItems:"8" doc:"Its hours that day, local: empty to close it." `
	Reason string  `json:"reason,omitempty" required:"false" maxLength:"200" doc:"Why, for people." example:"Christmas Eve"`
}

// Calendar is a working calendar.
type Calendar struct {
	Zone       string             `json:"zone" minLength:"1" maxLength:"64" doc:"The IANA time zone its hours are in." example:"America/Denver"`
	Weekly     map[string][]Hours `json:"weekly" doc:"Each weekday's hours (sun, mon, tue, wed, thu, fri, sat), local: a day left out or empty is closed." example:"{\"mon\":[{\"from\":\"08:00\",\"to\":\"17:00\"}],\"sun\":[]}"`
	Exceptions []Exception        `json:"exceptions" nullable:"false" maxItems:"400" doc:"Dates with other hours than their weekday's, or closed."`
}

// Interval is a half-open range of instants, [Start, End).
type Interval struct {
	Start, End time.Time
}

var clock = regexp.MustCompile(`^(([01]\d|2[0-3]):[0-5]\d|24:00)$`)

// minutes is HH:MM as minutes since midnight.
func minutes(hhmm string) (int, error) {
	if !clock.MatchString(hhmm) {
		return 0, fmt.Errorf("%q isn't a time of day, as 08:00", hhmm)
	}
	return int(hhmm[0]-'0')*600 + int(hhmm[1]-'0')*60 + int(hhmm[3]-'0')*10 + int(hhmm[4]-'0'), nil
}

// Validate checks the calendar: its zone, its days, each interval, and each exception's date, once each.
func (c Calendar) Validate() error {
	if _, err := localtime.Location(c.Zone); err != nil {
		return fmt.Errorf("zone %w", err)
	}
	for day, hours := range c.Weekly {
		if !slices.Contains(Days[:], day) {
			return fmt.Errorf("weekly: %q isn't a weekday: use sun, mon, tue, wed, thu, fri or sat", day)
		}
		if err := checkHours(hours); err != nil {
			return fmt.Errorf("weekly.%s: %w", day, err)
		}
	}
	seen := map[string]bool{}
	for i, e := range c.Exceptions {
		if _, err := time.Parse(time.DateOnly, e.On); err != nil {
			return fmt.Errorf("exceptions[%d].on: isn't a date, as 2026-12-24", i)
		}
		if seen[e.On] {
			return fmt.Errorf("exceptions[%d].on: %s is there twice", i, e.On)
		}
		seen[e.On] = true
		if err := checkHours(e.Hours); err != nil {
			return fmt.Errorf("exceptions[%d].hours: %w", i, err)
		}
	}
	return nil
}

func checkHours(hours []Hours) error {
	if len(hours) > 8 {
		return errors.New("at most 8 intervals a day")
	}
	for _, h := range hours {
		from, err := minutes(h.From)
		if err != nil || from == 24*60 {
			return fmt.Errorf("from: %q isn't a time of day, as 08:00", h.From)
		}
		to, err := minutes(h.To)
		if err != nil {
			return err
		}
		if from == to {
			return fmt.Errorf("%s to %s is empty", h.From, h.To)
		}
	}
	return nil
}

// Open is the calendar's open intervals that meet [from, to), clipped to it, in order, merged where they touch.
func (c Calendar) Open(from, to time.Time) ([]Interval, error) {
	loc, err := localtime.Location(c.Zone)
	if err != nil {
		return nil, err
	}
	exceptions := make(map[string][]Hours, len(c.Exceptions))
	for _, e := range c.Exceptions {
		exceptions[e.On] = e.Hours
	}
	// From the day before (an interval past midnight starts on it) to the last day.
	first := from.In(loc).AddDate(0, 0, -1)
	last := to.In(loc)
	var out []Interval
	for d := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, time.UTC); !d.After(
		time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
		hours, ok := exceptions[d.Format(time.DateOnly)]
		if !ok {
			hours = c.Weekly[Days[d.Weekday()]]
		}
		for _, h := range hours {
			fm, err := minutes(h.From)
			if err != nil {
				return nil, err
			}
			tm, err := minutes(h.To)
			if err != nil {
				return nil, err
			}
			end := d
			if tm <= fm { // past midnight, into the next day
				end = d.AddDate(0, 0, 1)
			}
			start := localtime.Resolve(d.Add(time.Duration(fm)*time.Minute), loc)
			stop := localtime.Resolve(end.Add(time.Duration(tm)*time.Minute), loc)
			if stop.After(from) && start.Before(to) {
				out = append(out, Interval{Start: maxTime(start, from), End: minTime(stop, to)})
			}
		}
	}
	return merge(out), nil
}

func merge(in []Interval) []Interval {
	slices.SortFunc(in, func(a, b Interval) int { return a.Start.Compare(b.Start) })
	var out []Interval
	for _, iv := range in {
		if n := len(out); n > 0 && !iv.Start.After(out[n-1].End) {
			out[n-1].End = maxTime(out[n-1].End, iv.End)
			continue
		}
		out = append(out, iv)
	}
	return out
}

// Subtract is free minus busy: what's left of the intervals free once those in busy are taken out. Both in order.
func Subtract(free, busy []Interval) []Interval {
	var out []Interval
	for _, f := range free {
		cur := f
		for _, b := range busy {
			if !b.End.After(cur.Start) || !b.Start.Before(cur.End) {
				continue
			}
			if b.Start.After(cur.Start) {
				out = append(out, Interval{Start: cur.Start, End: b.Start})
			}
			cur.Start = b.End
			if !cur.Start.Before(cur.End) {
				break
			}
		}
		if cur.Start.Before(cur.End) {
			out = append(out, cur)
		}
	}
	return out
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
