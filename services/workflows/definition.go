package workflows

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/localtime"
)

// Definition is what a workflow does: its trigger, the conditions a run needs, and its actions, in order. It's data,
// never code: a value in an action's input is a template over the event's fields, and nothing else.
type Definition struct {
	Trigger    Trigger     `json:"trigger"`
	Conditions []Condition `json:"conditions" nullable:"false" maxItems:"20" doc:"What must hold of the event for a run to start, every one of them: none for every event."`
	Actions    []Action    `json:"actions" nullable:"false" minItems:"1" maxItems:"10" doc:"What a run does, in order: each runs once the one before it has succeeded."`
}

// The kinds of trigger.
const (
	TriggerEvent = "event"
	TriggerDate  = "date"
)

// Trigger is what starts a run: an event of one of its types, or a date an event about a record carries, some days
// before or after.
type Trigger struct {
	Kind       string   `json:"kind" enum:"event,date" doc:"event: a run for each event of these types. date: a run when a date on the record an event of these types is about comes, offset_days before or after; each later event about the record moves it, or keeps it, when it carries no date." example:"event"`
	EventTypes []string `json:"event_types" nullable:"false" minItems:"1" maxItems:"10" doc:"The event types it follows: public types, as GET /workflow-triggers lists them." example:"[\"task.completed\"]"`
	DateField  string   `json:"date_field,omitempty" required:"false" maxLength:"200" doc:"For a date trigger, the field holding the date, by path in the event (data.due_on): a date (2027-01-04) or a time (RFC 3339)." example:"data.due_on"`
	OffsetDays int      `json:"offset_days,omitempty" required:"false" minimum:"-365" maximum:"365" doc:"For a date trigger, how many days after the date it fires: negative for before." example:"-1"`
	TimeOfDay  string   `json:"time_of_day,omitempty" required:"false" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"For a date trigger, the time it fires on its day, in zone: 09:00 unless it says, for a date; for a time, the time itself unless it says." example:"09:00"`
	Zone       string   `json:"zone,omitempty" required:"false" maxLength:"64" doc:"For a date trigger, the IANA time zone its day and time are in: UTC unless it says." example:"America/New_York"`
	// FromWorkflows lets another workflow's changes start it: off, the default, only a person's, an app's, a token's
	// or the platform's do. Its own never do, through however many others.
	FromWorkflows bool `json:"from_workflows,omitempty" required:"false" doc:"Whether events another workflow's actions caused start it, as part of a chain of at most 10 workflows: false, the default, for only what people, apps, tokens and the platform do. A workflow's own changes never start it, directly or through others." example:"false"`
}

// Condition compares a field of the event with a value.
type Condition struct {
	Field string         `json:"field" maxLength:"200" doc:"The field, by path in the event: type, subject, actor.kind, or data.<field> for its payload's." example:"data.status"`
	Op    string         `json:"op" enum:"eq,neq,gt,gte,lt,lte,contains,in,exists,not_exists" doc:"How it compares: equal, not equal, greater (or equal), less (or equal) as numbers, dates or text; contains, for text or a list; in, one of a list; exists and not_exists, whatever its value." example:"eq"`
	Value jsontext.Value `json:"value,omitempty" required:"false" doc:"What it's compared with: any JSON value, a list for in; none for exists and not_exists." example:"\"done\""`
}

// Action is one thing a run does: an action from the catalog (GET /workflow-actions), with its input, each value a
// template.
type Action struct {
	Type  string            `json:"type" maxLength:"64" doc:"The action, as GET /workflow-actions lists it." example:"call_webhook"`
	Input map[string]string `json:"input" nullable:"false" doc:"The action's input, by key: text, where {{ data.<field> }} and the event's other fields stand for their values." example:"{\"url\":\"https://hooks.example.com/visits\"}"`
}

var (
	pathPattern     = regexp.MustCompile(`^[a-z_][a-z0-9_]*(\.[a-z0-9_]+)*$`)
	templatePattern = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)
)

// MaxInput is the longest an action's input value may be.
const MaxInput = 4000

func invalid(location, message string) *huma.ErrorDetail {
	return &huma.ErrorDetail{Location: location, Message: message}
}

// check reports what's wrong with d, as the API's details under at (body), against the event types it may follow
// (types) and the actions it may take (actions): nil when nothing is.
func (d *Definition) check(at string, types []string, actions map[string]ActionKind) []error {
	var errs []error
	add := func(location, message string) { errs = append(errs, invalid(at+"."+location, message)) }
	t := &d.Trigger
	if len(t.EventTypes) == 0 {
		add("trigger.event_types", "names at least one event type")
	}
	seen := map[string]bool{}
	for i, et := range t.EventTypes {
		switch {
		case !slices.Contains(types, et):
			add(fmt.Sprintf("trigger.event_types.%d", i), "is an event type a workflow can follow, as GET /workflow-triggers lists them")
		case seen[et]:
			add(fmt.Sprintf("trigger.event_types.%d", i), "is named once")
		}
		seen[et] = true
	}
	switch t.Kind {
	case TriggerEvent:
		if t.DateField != "" || t.OffsetDays != 0 || t.TimeOfDay != "" || t.Zone != "" {
			add("trigger", "has date_field, offset_days, time_of_day and zone only for a date trigger")
		}
	case TriggerDate:
		if !pathPattern.MatchString(t.DateField) {
			add("trigger.date_field", "is a field's path in the event, such as data.due_on")
		}
		if t.Zone != "" {
			if _, err := localtime.Location(t.Zone); err != nil {
				add("trigger.zone", "is an IANA time zone, such as America/New_York")
			}
		}
	default:
		add("trigger.kind", "is event or date")
	}
	for i, c := range d.Conditions {
		loc := fmt.Sprintf("conditions.%d", i)
		if !pathPattern.MatchString(c.Field) {
			add(loc+".field", "is a field's path in the event, such as data.status")
		}
		switch c.Op {
		case "exists", "not_exists":
			if len(c.Value) > 0 {
				add(loc+".value", "isn't given for "+c.Op)
			}
		case "in":
			var list []any
			if json.Unmarshal(c.Value, &list) != nil {
				add(loc+".value", "is a list for in")
			}
		case "eq", "neq", "gt", "gte", "lt", "lte", "contains":
			if len(c.Value) == 0 {
				add(loc+".value", "is what it's compared with")
			}
		default:
			add(loc+".op", "is one of eq, neq, gt, gte, lt, lte, contains, in, exists, not_exists")
		}
	}
	if len(d.Actions) == 0 {
		add("actions", "has at least one action")
	}
	for i, a := range d.Actions {
		loc := fmt.Sprintf("actions.%d", i)
		kind, ok := actions[a.Type]
		if !ok {
			add(loc+".type", "is an action a workflow can take, as GET /workflow-actions lists them")
			continue
		}
		for _, in := range kind.Inputs {
			if in.Required && strings.TrimSpace(a.Input[in.Key]) == "" {
				add(loc+".input."+in.Key, "is required")
			}
		}
		for key, v := range a.Input {
			if !slices.ContainsFunc(kind.Inputs, func(in Input) bool { return in.Key == key }) {
				add(loc+".input."+key, "isn't an input of "+a.Type)
				continue
			}
			if len(v) > MaxInput {
				add(loc+".input."+key, fmt.Sprintf("is at most %d characters", MaxInput))
			}
			for _, m := range templatePattern.FindAllStringSubmatch(v, -1) {
				if !pathPattern.MatchString(m[1]) {
					add(loc+".input."+key, "names fields by path, such as {{ data.title }}")
				}
			}
		}
		if kind.check != nil {
			for key, message := range kind.check(a.Input) {
				add(loc+".input."+key, message)
			}
		}
	}
	return errs
}

// Document is what a run reads: an event, as JSON, less what's the platform's own.
type Document map[string]any

// lookup is the value at path in d, and whether there is one.
func (d Document) lookup(path string) (any, bool) {
	var cur any = map[string]any(d)
	for part := range strings.SplitSeq(path, ".") {
		switch v := cur.(type) {
		case map[string]any:
			next, ok := v[part]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(v) {
				return nil, false
			}
			cur = v[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// text is a value as a template writes it: text as itself, a number or a boolean as JSON writes it, null as nothing,
// and a list or an object as JSON.
func text(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

// render is s with every {{ path }} replaced by its value in d, nothing for a field d hasn't.
func (d Document) render(s string) string {
	return templatePattern.ReplaceAllStringFunc(s, func(m string) string {
		path := strings.TrimSpace(m[2 : len(m)-2])
		v, _ := d.lookup(path)
		return text(v)
	})
}

// renderAll renders each of an action's inputs.
func (d Document) renderAll(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = strings.TrimSpace(d.render(v))
	}
	return out
}

// holds says whether every condition holds of d.
func (d Document) holds(cs []Condition) bool {
	for _, c := range cs {
		if !d.holdsOne(c) {
			return false
		}
	}
	return true
}

func (d Document) holdsOne(c Condition) bool {
	got, ok := d.lookup(c.Field)
	switch c.Op {
	case "exists":
		return ok && got != nil
	case "not_exists":
		return !ok || got == nil
	}
	var want any
	if json.Unmarshal(c.Value, &want) != nil {
		return false
	}
	switch c.Op {
	case "eq":
		return ok && equal(got, want)
	case "neq":
		return !ok || !equal(got, want)
	case "in":
		list, _ := want.([]any)
		return ok && slices.ContainsFunc(list, func(w any) bool { return equal(got, w) })
	case "contains":
		switch g := got.(type) {
		case string:
			w, isText := want.(string)
			return isText && strings.Contains(strings.ToLower(g), strings.ToLower(w))
		case []any:
			return slices.ContainsFunc(g, func(item any) bool { return equal(item, want) })
		}
		return false
	}
	if !ok {
		return false
	}
	n, ok := compare(got, want)
	if !ok {
		return false
	}
	switch c.Op {
	case "gt":
		return n > 0
	case "gte":
		return n >= 0
	case "lt":
		return n < 0
	case "lte":
		return n <= 0
	}
	return false
}

// equal is JSON equality: numbers by value, text exactly, lists and objects whole.
func equal(a, b any) bool { return reflect.DeepEqual(a, b) }

// compare orders a against b, as numbers, as times when both are dates or times, or as text: -1, 0 or 1, and whether
// they can be ordered at all.
func compare(a, b any) (int, bool) {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		if !ok {
			return 0, false
		}
		switch {
		case x < y:
			return -1, true
		case x > y:
			return 1, true
		}
		return 0, true
	case string:
		y, ok := b.(string)
		if !ok {
			return 0, false
		}
		if tx, okx := parseWhen(x); okx {
			if ty, oky := parseWhen(y); oky {
				return tx.Compare(ty), true
			}
		}
		return strings.Compare(x, y), true
	}
	return 0, false
}

// parseWhen reads a time (RFC 3339) or a date (2027-01-04, midnight UTC).
func parseWhen(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// firesAt is when a date trigger fires for d: the date at its field, offset, at its time of day in its zone; and
// false when d carries no date there.
func (t Trigger) firesAt(d Document) (time.Time, bool) {
	v, ok := d.lookup(t.DateField)
	s, isText := v.(string)
	if !ok || !isText {
		return time.Time{}, false
	}
	loc := time.UTC
	if t.Zone != "" {
		if l, err := localtime.Location(t.Zone); err == nil {
			loc = l
		}
	}
	var day time.Time
	clock := t.TimeOfDay
	if at, err := time.Parse(time.RFC3339Nano, s); err == nil {
		if clock == "" {
			return at.In(loc).AddDate(0, 0, t.OffsetDays).UTC(), true
		}
		day = at.In(loc)
	} else if d, err := time.Parse(time.DateOnly, s); err == nil {
		day = d
		if clock == "" {
			clock = "09:00"
		}
	} else {
		return time.Time{}, false
	}
	hm, _ := time.Parse("15:04", clock)
	return time.Date(day.Year(), day.Month(), day.Day()+t.OffsetDays, hm.Hour(), hm.Minute(), 0, 0, loc).UTC(), true
}
