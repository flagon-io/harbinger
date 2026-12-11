package scheduling

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/offline"
)

// What a resource can do, and where its day starts: route planning reads these through the client, beside the
// resource's calendar for the day (services/routing).

// License is a license or certificate a resource holds for regulated work: the skill it grants, held only while it's
// valid, and its number as issued.
type License struct {
	Skill      string  `json:"skill" pattern:"^[a-z0-9][a-z0-9_-]{0,63}$" doc:"The skill it grants while it's valid: lowercase letters, digits, _ and -." example:"restricted_use"`
	Number     string  `json:"number" maxLength:"100" doc:"Its number, as issued." example:"RU-204817"`
	ValidFrom  string  `json:"valid_from" format:"date" doc:"The first day it's valid." example:"2026-01-01"`
	ValidUntil *string `json:"valid_until" required:"false" nullable:"true" format:"date" doc:"The last day it's valid, or null for no end." example:"2027-12-31"`
}

// skill is a skill's name: what a job needs and a resource has, matched exactly.
var skill = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// checkSkills checks a resource's skills, answering them trimmed, each once, in the order given.
func checkSkills(field string, in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for i, s := range in {
		s = strings.TrimSpace(s)
		if !skill.MatchString(s) {
			return nil, httpapi.Invalid(fmt.Sprintf("%s[%d]", field, i),
				"is a skill: lowercase letters, digits, _ and -, up to 64")
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// checkLicenses checks a resource's licenses, answering them as stored.
func checkLicenses(field string, in []License) ([]byte, error) {
	for i, l := range in {
		at := fmt.Sprintf("%s[%d]", field, i)
		if !skill.MatchString(l.Skill) {
			return nil, httpapi.Invalid(at+".skill", "is a skill: lowercase letters, digits, _ and -, up to 64")
		}
		from, err := time.Parse(time.DateOnly, l.ValidFrom)
		if err != nil {
			return nil, httpapi.Invalid(at+".valid_from", "is a date, such as 2026-01-01")
		}
		if l.ValidUntil != nil {
			until, err := time.Parse(time.DateOnly, *l.ValidUntil)
			if err != nil || until.Before(from) {
				return nil, httpapi.Invalid(at+".valid_until", "is a date on or after valid_from, or null")
			}
		}
	}
	if in == nil {
		in = []License{}
	}
	return json.Marshal(in, json.Deterministic(true))
}

// skillsOn is what a resource can do on day (a date, 2006-01-02): its skills, then the skill of each license valid
// that day, each once.
func skillsOn(skills []string, licenses []License, day string) []string {
	out := slices.Clone(skills)
	for _, l := range licenses {
		if l.ValidFrom <= day && (l.ValidUntil == nil || day <= *l.ValidUntil) && !slices.Contains(out, l.Skill) {
			out = append(out, l.Skill)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// home is a resource's home as stored, or nil.
func home(lon, lat *float64) *offline.Point {
	if lon == nil || lat == nil {
		return nil
	}
	return &offline.Point{Longitude: *lon, Latitude: *lat}
}
