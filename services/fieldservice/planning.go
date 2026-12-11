package fieldservice

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// What route planning (services/routing) reads of a job and its visit under way, and what it may change: the job's
// arrival windows, skills, priority, lock and pin, and the visit's technician, booking, lock and place in its
// technician's day.

// A job's priorities, least first.
const (
	PriorityLow    = "low"
	PriorityNormal = "normal"
	PriorityHigh   = "high"
	PriorityUrgent = "urgent"
)

// ArrivalWindow is when the customer was told the technician would arrive: a local start and end in the place's zone,
// as they were promised ("Tuesday, 8 to noon"), never an instant.
type ArrivalWindow struct {
	StartAt localtime.Time `json:"start_at" doc:"The earliest arrival, on the clock where the work is."`
	EndAt   localtime.Time `json:"end_at" doc:"The latest arrival, in the same zone."`
}

// skillName is a skill: what a job needs and a resource in Scheduling has, matched exactly.
var skillName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// checkSkills checks the skills a job needs, answering them trimmed, each once, in the order given.
func checkSkills(field string, in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for i, s := range in {
		s = strings.TrimSpace(s)
		if !skillName.MatchString(s) {
			return nil, httpapi.Invalid(fmt.Sprintf("%s[%d]", field, i),
				"is a skill: lowercase letters, digits, _ and -, up to 64")
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// windows is a job's arrival windows as stored, and the earliest start and latest end among them as instants: nil
// for none.
type windows struct {
	raw         []byte
	from, until *time.Time
}

// checkWindows checks arrival windows: each a local time that exists in its zone, ending after it starts, all in one
// zone.
func checkWindows(field string, in []ArrivalWindow) (windows, error) {
	var out windows
	for i, w := range in {
		at := fmt.Sprintf("%s[%d]", field, i)
		if err := w.StartAt.Validate(); err != nil {
			return out, httpapi.Invalid(at+".start_at", err.Error())
		}
		if err := w.EndAt.Validate(); err != nil {
			return out, httpapi.Invalid(at+".end_at", err.Error())
		}
		if w.EndAt.Zone != w.StartAt.Zone || w.StartAt.Zone != in[0].StartAt.Zone {
			return out, httpapi.Invalid(at+".end_at", "is in the same zone as every window's start")
		}
		start, _ := w.StartAt.Instant()
		end, _ := w.EndAt.Instant()
		if !end.After(start) {
			return out, httpapi.Invalid(at+".end_at", "is after start_at")
		}
		if out.from == nil || start.Before(*out.from) {
			out.from = &start
		}
		if out.until == nil || end.After(*out.until) {
			out.until = &end
		}
	}
	if in == nil {
		in = []ArrivalWindow{}
	}
	var err error
	out.raw, err = json.Marshal(in, json.Deterministic(true))
	return out, err
}

// movable says whether a plan may move the job's visit v (nil: the one it'll make): neither locked, and neither under
// way nor closed.
func movable(r store.FieldserviceJob, v *store.FieldserviceVisit) bool {
	return !r.Locked && (r.Status == StatusNew || r.Status == StatusScheduled) &&
		(v == nil || !v.IsLocked && (v.Status == VisitHeld || v.Status == VisitScheduled))
}

// addPlanning adds what route planning reads to a job, as the API answers it.
func addPlanning(j *Job, r store.FieldserviceJob) error {
	j.RequiredSkills, j.Priority, j.Locked = r.RequiredSkills, r.Priority, r.Locked
	if j.RequiredSkills == nil {
		j.RequiredSkills = []string{}
	}
	if r.Longitude != nil && r.Latitude != nil {
		j.Point = &offline.Point{Longitude: *r.Longitude, Latitude: *r.Latitude}
	}
	if r.PinnedResourceID != nil {
		j.PinnedResourceID = new(typeid.ResourceID(*r.PinnedResourceID))
	}
	if err := json.Unmarshal(r.ArrivalWindows, &j.ArrivalWindows); err != nil {
		return err
	}
	if j.ArrivalWindows == nil {
		j.ArrivalWindows = []ArrivalWindow{}
	}
	return nil
}

// oneLine is an address on one line, for a list.
func oneLine(a JobAddress) string {
	parts := slices.Clone(a.Lines)
	for _, p := range []string{a.Locality, strings.TrimSpace(a.Region + " " + a.PostalCode)} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}
