package fields

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// checker is what a workspace holds, for values that point at something: records, members and teams.
type checker struct {
	records []Ref
	members []uuid.UUID
	teams   []uuid.UUID
}

func (c checker) MissingRecords(_ context.Context, refs []Ref) ([]Ref, error) {
	var out []Ref
	for _, r := range refs {
		if !slices.Contains(c.records, r) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (c checker) MissingMembers(_ context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	return missing(c.members, ids), nil
}

func (c checker) MissingTeams(_ context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	return missing(c.teams, ids), nil
}

func missing(have, ids []uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, id := range ids {
		if !slices.Contains(have, id) {
			out = append(out, id)
		}
	}
	return out
}

var (
	project = uuid.NewV7()
	member  = uuid.NewV7()
	team    = uuid.NewV7()
	env     = Env{
		Prefix: func(object string) string {
			if object == "example.note" {
				return "note"
			}
			return Records
		},
		Check: checker{records: []Ref{{Object: "custom.project", ID: project}}, members: []uuid.UUID{member},
			teams: []uuid.UUID{team}},
	}
)

// cases are, for every type, a definition, values it takes (on the wire) with what's stored, and values it refuses.
var cases = []struct {
	field  Field
	good   map[string]string // wire: stored
	bad    []string
	plain  string // the plain text of the first good value's stored form, when it's checked
	sample string
}{
	{field: Field{Type: Text, Settings: Settings{MaxLength: 5}},
		good: map[string]string{`" Ada "`: `"Ada"`, `"é"`: `"é"`, `"  "`: `null`},
		bad:  []string{`"too long"`, `"two\nlines"`, `5`, `["a"]`}},
	{field: Field{Type: LongText},
		good: map[string]string{`"one\r\ntwo"`: `"one\ntwo"`, `"tab\there"`: `"tab\there"`},
		bad:  []string{`"bell\u0007"`, `true`}},
	{field: Field{Type: RichText},
		good: map[string]string{`"**bold** 1 < 2"`: `"**bold** 1 < 2"`},
		bad:  []string{`"<script>alert(1)</script>"`, `"<b>bold</b>"`}},
	{field: Field{Type: Number, Settings: Settings{Min: "0", Max: "100"}},
		good: map[string]string{`42`: `42`, `0`: `0`},
		bad:  []string{`-1`, `101`, `1.5`, `"42"`, `1e3`}},
	{field: Field{Type: Number},
		good: map[string]string{`9007199254740991`: `9007199254740991`},
		bad:  []string{`9007199254740992`}},
	{field: Field{Type: Decimal, Settings: Settings{Scale: new(2), Min: "-10"}},
		good: map[string]string{`"12.5"`: `"12.50"`, `"007.10"`: `"7.10"`, `"-0"`: `"0.00"`, `"-9.99"`: `"-9.99"`},
		bad:  []string{`"1.234"`, `12.5`, `"1,5"`, `"-10.01"`, `"abc"`}},
	{field: Field{Type: Decimal},
		good: map[string]string{`"1.2500"`: `"1.25"`, `"10"`: `"10"`},
		bad:  []string{`"1.12345678901"`, `"123456789012345678901234567890123456789"`}},
	{field: Field{Type: Percentage, Settings: Settings{Max: "100"}},
		good: map[string]string{`"12.5"`: `"12.5"`}, bad: []string{`"100.5"`}, plain: "12.5%"},
	{field: Field{Type: Boolean},
		good: map[string]string{`true`: `true`, `false`: `false`}, bad: []string{`"true"`, `1`}, plain: "Yes"},
	{field: Field{Type: Date, Settings: Settings{Min: "2026-01-01"}},
		good: map[string]string{`"2027-01-04"`: `"2027-01-04"`},
		bad:  []string{`"2025-12-31"`, `"2027-02-30"`, `"04/01/2027"`, `"2027-01-04T00:00:00Z"`}},
	{field: Field{Type: DateTime},
		good: map[string]string{`"2027-01-04T09:30:00+01:00"`: `"2027-01-04T08:30:00Z"`,
			`"2027-01-04T09:30:00.1234567Z"`: `"2027-01-04T09:30:00.123456Z"`},
		bad: []string{`"2027-01-04"`, `"2027-01-04 09:30"`}},
	{field: Field{Type: Duration},
		good: map[string]string{`5400`: `5400`}, bad: []string{`-1`, `"1h"`}, plain: "1h30m0s"},
	{field: Field{Type: Select, Settings: Settings{Options: []Option{{Key: "residential", Label: "Residential"},
		{Key: "commercial", Label: "Commercial", Archived: true}}}},
		good: map[string]string{`"residential"`: `"residential"`},
		bad:  []string{`"commercial"`, `"industrial"`, `["residential"]`}, plain: "Residential"},
	{field: Field{Type: MultiSelect, Settings: Settings{MaxSelected: 2, Options: []Option{{Key: "a", Label: "A"},
		{Key: "b", Label: "B"}, {Key: "c", Label: "C"}}}},
		good: map[string]string{`["b", "a"]`: `["a","b"]`, `[]`: `null`},
		bad:  []string{`["a", "a"]`, `["a", "b", "c"]`, `["d"]`, `"a"`}, plain: "A, B"},
	{field: Field{Type: Email},
		good: map[string]string{`" Ada.Lovelace@Example.COM "`: `"Ada.Lovelace@example.com"`},
		bad:  []string{`"ada"`, `"ada@localhost"`, `"a b@example.com"`, `"ada@-example.com"`, `"Ada <ada@example.com>"`}},
	{field: Field{Type: Phone},
		good: map[string]string{`"+1 (415) 555-0123"`: `"+14155550123"`},
		bad:  []string{`"4155550123"`, `"+0123456789"`, `"+1234"`, `"+1415555012x"`}},
	{field: Field{Type: URL},
		good: map[string]string{`"HTTPS://Example.COM/Plans?a=1"`: `"https://example.com/Plans?a=1"`},
		bad:  []string{`"ftp://example.com"`, `"example.com"`, `"https://user:pw@example.com"`, `"mailto:a@b.co"`}},
	{field: Field{Type: Money, Settings: Settings{Currencies: []string{"USD", "JPY", "KWD"}}},
		good: map[string]string{`{"amount": "12.5", "currency": "USD"}`: `{"amount":"12.50","currency":"USD"}`,
			`{"amount": "1200", "currency": "JPY"}`: `{"amount":"1200","currency":"JPY"}`,
			`{"amount": "1.5", "currency": "KWD"}`:  `{"amount":"1.500","currency":"KWD"}`},
		bad: []string{`{"amount": "12.505", "currency": "USD"}`, `{"amount": "1.5", "currency": "JPY"}`,
			`{"amount": "1", "currency": "EUR"}`, `{"amount": "1", "currency": "usd"}`, `{"amount": 1, "currency": "USD"}`,
			`{"amount": "1", "currency": "USD", "per": "hour"}`},
		plain: "12.50 USD"},
	{field: Field{Type: Quantity, Settings: Settings{Units: []string{"hour", "minute"}}},
		good:  map[string]string{`{"value": "3.50", "unit": "hour"}`: `{"value":"3.5","unit":"hour"}`},
		bad:   []string{`{"value": "3", "unit": "kilogram"}`, `{"value": "3", "unit": "parsec"}`, `{"value": "x", "unit": "hour"}`},
		plain: "3.5 hour"},
	{field: Field{Type: Rate, Settings: Settings{Currency: "USD", Per: []string{"hour", "mile"}}},
		good: map[string]string{`{"amount": "0.655", "currency": "USD", "per": "mile"}`: `{"amount":"0.655","currency":"USD","per":"mile"}`,
			`{"amount": "45", "currency": "USD", "per": "hour"}`: `{"amount":"45.00","currency":"USD","per":"hour"}`},
		bad: []string{`{"amount": "45", "currency": "EUR", "per": "hour"}`, `{"amount": "45", "currency": "USD", "per": "day"}`,
			`{"amount": "45", "currency": "USD"}`}},
	{field: Field{Type: Address, Settings: Settings{Countries: []string{"US", "CA"}}},
		good: map[string]string{
			`{"lines": ["1  Market St", ""], "locality": "San Francisco", "region": "CA", "postal_code": "94105", "country": "us"}`: `{"lines":["1 Market St"],"locality":"San Francisco","region":"CA","postal_code":"94105","country":"US"}`},
		bad: []string{`{"lines": ["1 Rue"], "country": "FR"}`, `{"lines": ["1 Market St"], "country": "XX"}`,
			`{"country": "US"}`, `{"lines": ["a"], "country": "US", "city": "x"}`},
		plain: "1 Market St, San Francisco CA 94105, US"},
	{field: Field{Type: GeoPoint},
		good: map[string]string{`{"latitude": 37.7937, "longitude": -122.3949}`: `{"latitude":37.7937,"longitude":-122.3949}`,
			`{"latitude": -33.85678912, "longitude": 151.21534567}`: `{"latitude":-33.856789,"longitude":151.215346}`},
		bad: []string{`{"latitude": -122.3949, "longitude": 37.7937}`, `{"latitude": 37.7937}`, `[37.7937, -122.3949]`,
			`{"type": "Point", "coordinates": [-122.3949, 37.7937]}`},
		plain: "37.7937, -122.3949"},
	{field: Field{Type: Area},
		good: map[string]string{`{"type": "Polygon", "coordinates": [[[0,0],[1,0],[1,1],[0,0]]]}`: `{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,0]]]}`,
			`{"type": "MultiPolygon", "coordinates": [[[[0,0],[1,0],[1,1],[0,0]]]]}`: `{"type":"MultiPolygon","coordinates":[[[[0,0],[1,0],[1,1],[0,0]]]]}`},
		bad: []string{`{"type": "Polygon", "coordinates": [[[0,0],[1,0],[1,1],[0,1]]]}`, `{"type": "Polygon", "coordinates": [[[0,0],[1,0],[0,0]]]}`,
			`{"type": "Point", "coordinates": [0, 0]}`}},
	{field: Field{Type: Reference, Settings: Settings{Targets: []string{"custom.project"}}},
		good: map[string]string{`{"object": "custom.project", "id": "` + typeid.Encode("rec", project) + `"}`: `{"object":"custom.project","id":"` + project.String() + `"}`},
		bad: []string{`{"object": "custom.project", "id": "` + typeid.Encode("rec", uuid.NewV7()) + `"}`,
			`{"object": "example.note", "id": "` + typeid.Encode("note", project) + `"}`,
			`{"object": "custom.project", "id": "` + typeid.Encode("note", project) + `"}`,
			`"` + typeid.Encode("rec", project) + `"`}},
	{field: Field{Type: Member},
		good: map[string]string{`"` + typeid.Encode("user", member) + `"`: `"` + member.String() + `"`},
		bad:  []string{`"` + typeid.Encode("user", uuid.NewV7()) + `"`, `"` + typeid.Encode("team", member) + `"`}},
	{field: Field{Type: Team},
		good: map[string]string{`"` + typeid.Encode("team", team) + `"`: `"` + team.String() + `"`},
		bad:  []string{`"` + typeid.Encode("team", uuid.NewV7()) + `"`, `"` + team.String() + `"`}},
	{field: Field{Type: Status, Settings: Settings{Stages: []StatusStage{{Key: "open", Label: "Open", Category: "not_started"},
		{Key: "closed", Label: "Closed", Category: "done"}, {Key: "old", Label: "Old", Category: "abandoned", Archived: true}}}},
		good: map[string]string{`"open"`: `"open"`}, bad: []string{`"old"`, `"pending"`}, plain: "Open"},
	{field: Field{Type: Recurrence},
		good: map[string]string{`{"rule": "rrule:freq=weekly;byday=MO,-1FR", "starts": "2027-01-04T09:00:00", "zone": "America/Chicago", "except": ["2027-02-15", "2027-01-11", "2027-01-11"]}`: `{"rule":"FREQ=WEEKLY;BYDAY=MO,-1FR","starts":"2027-01-04T09:00:00","zone":"America/Chicago","except":["2027-01-11","2027-02-15"]}`},
		bad: []string{`{"rule": "BYDAY=MO", "starts": "2027-01-04T09:00:00", "zone": "UTC"}`,
			`{"rule": "FREQ=WEEKLY;COUNT=3;UNTIL=20270101", "starts": "2027-01-04T09:00:00", "zone": "UTC"}`,
			`{"rule": "FREQ=HOURLY", "starts": "2027-01-04T09:00:00", "zone": "UTC"}`,
			`{"rule": "FREQ=WEEKLY", "starts": "2027-01-04T09:00:00Z", "zone": "UTC"}`,
			`{"rule": "FREQ=WEEKLY", "starts": "2027-01-04T09:00:00", "zone": "Mars/Olympus"}`}},
}

// TestEveryType checks every definable type's values: what it takes, how it stores them, how it answers them, and what
// it refuses, each at its path.
func TestEveryType(t *testing.T) {
	t.Parallel()
	covered := map[Type]bool{}
	for _, c := range cases {
		f := c.field
		f.Key, f.Label = "value", "Value"
		covered[f.Type] = true
		t.Run(string(f.Type), func(t *testing.T) {
			t.Parallel()
			if err := f.Check(); err != nil {
				t.Fatalf("the definition: %v", err)
			}
			first := true
			for wire, stored := range c.good {
				out, err := Validate(t.Context(), env, []Field{f}, "custom_fields", Values{"value": jsontext.Value(wire)}, nil, false)
				if err != nil {
					t.Errorf("%s: %v", wire, err)
					continue
				}
				if got := string(out["value"]); got != stored {
					t.Errorf("%s: stored %s, want %s", wire, got, stored)
				}
				back := Wire(f, out["value"], env.Prefix)
				again, err := Validate(t.Context(), env, []Field{f}, "", Values{"value": back}, nil, false)
				if err != nil || string(again["value"]) != stored {
					t.Errorf("%s: its answer %s doesn't come back as itself: %s, %v", wire, back, again["value"], err)
				}
				if c.plain != "" && first && len(c.good) == 1 {
					if got := PlainText(f, out["value"]); got != c.plain {
						t.Errorf("%s: plain text %q, want %q", wire, got, c.plain)
					}
				}
				first = false
			}
			for _, wire := range c.bad {
				_, err := Validate(t.Context(), env, []Field{f}, "custom_fields", Values{"value": jsontext.Value(wire)}, nil, false)
				var ps Problems
				if !errors.As(err, &ps) || !strings.HasPrefix(ps[0].Path, "custom_fields.value") {
					t.Errorf("%s: taken, or not at its path: %v", wire, err)
				}
			}
		})
	}
	for _, info := range Types() {
		if info.Definable && !covered[info.Type] {
			t.Errorf("%s: no cases", info.Type)
		}
	}
}

// TestNotDefinable: file, formula and rollup's forms are fixed, and defining one waits on what it needs.
func TestNotDefinable(t *testing.T) {
	t.Parallel()
	for _, typ := range []Type{File, Formula, Rollup} {
		err := Field{Key: "x", Label: "X", Type: typ}.Check()
		var ps Problems
		if !errors.As(err, &ps) || ps[0].Path != "type" {
			t.Errorf("%s: defined: %v", typ, err)
		}
		if info, ok := Info(typ); !ok || info.Definable || info.Example == "" {
			t.Errorf("%s: %+v", typ, info)
		}
	}
	if f := (Field{Key: "s", Label: "S", Type: "spreadsheet"}); f.Check() == nil {
		t.Error("a type that isn't one: defined")
	}
}

func TestCatalog(t *testing.T) {
	t.Parallel()
	seen := map[Type]bool{}
	for _, info := range Types() {
		if seen[info.Type] || info.Label == "" || info.Description == "" || info.Example == "" {
			t.Errorf("%s: twice, or without a label, a description or an example", info.Type)
		}
		seen[info.Type] = true
		if !jsontext.Value(info.Example).IsValid() {
			t.Errorf("%s: its example isn't JSON", info.Type)
		}
		if info.Definable && info.Type != Status && len(info.Operators) == 0 {
			t.Errorf("%s: no operators", info.Type)
		}
		f := Field{Key: "v", Label: "V", Type: info.Type, Settings: Settings{Targets: []string{"custom.project"}}}
		if s := JSONSchema(f, nil); s["anyOf"] == nil {
			t.Errorf("%s: no schema", info.Type)
		}
	}
	if len(seen) != 29 {
		t.Errorf("%d types, want the design's 29", len(seen))
	}
	if !slices.Contains(Operators(Money), CurrencyIn) || Operators("nothing") != nil {
		t.Error("operators by type")
	}
}

func TestDefinitions(t *testing.T) {
	t.Parallel()
	bad := []struct {
		f    Field
		path string
	}{
		{Field{Key: "Budget", Label: "Budget", Type: Text}, "key"},
		{Field{Key: "budget", Label: " ", Type: Text}, "label"},
		{Field{Key: "budget", Label: "Budget", Type: Text, Settings: Settings{MaxLength: 1001}}, "settings.max_length"},
		{Field{Key: "budget", Label: "Budget", Type: Text, Settings: Settings{Currency: "USD"}}, "settings.currency"},
		{Field{Key: "budget", Label: "Budget", Type: Money, Settings: Settings{Currency: "XYZ"}}, "settings.currency"},
		{Field{Key: "budget", Label: "Budget", Type: Decimal, Settings: Settings{Scale: new(11)}}, "settings.scale"},
		{Field{Key: "budget", Label: "Budget", Type: Number, Settings: Settings{Min: "5", Max: "1"}}, "settings.max"},
		{Field{Key: "kind", Label: "Kind", Type: Select}, "settings.options"},
		{Field{Key: "kind", Label: "Kind", Type: Select, Settings: Settings{Options: []Option{{Key: "a", Label: "A"},
			{Key: "a", Label: "B"}}}}, "settings.options.1.key"},
		{Field{Key: "stage", Label: "Stage", Type: Status, Settings: Settings{Stages: []StatusStage{{Key: "a", Label: "A",
			Category: "maybe"}}}}, "settings.stages.0.category"},
		{Field{Key: "stage", Label: "Stage", Type: Status, Settings: Settings{Stages: []StatusStage{{Key: "a", Label: "A",
			Category: "done"}}, Transitions: map[string][]string{"a": {"b"}}}}, "settings.transitions"},
		{Field{Key: "ref", Label: "Ref", Type: Reference}, "settings.targets"},
		{Field{Key: "ref", Label: "Ref", Type: Reference, Settings: Settings{Targets: []string{"custom.x"},
			OnDelete: "cascade"}}, "settings.on_delete"},
		{Field{Key: "notes", Label: "Notes", Type: LongText, Filterable: true}, "filterable"},
		{Field{Key: "rate", Label: "Rate", Type: Number, Filterable: true, EffectiveDated: true}, "effective_dated"},
		{Field{Key: "stage", Label: "Stage", Type: Status, EffectiveDated: true, Settings: Settings{Stages: []StatusStage{
			{Key: "a", Label: "A", Category: "done"}}}}, "effective_dated"},
		{Field{Key: "where", Label: "Where", Type: Address, Settings: Settings{Countries: []string{"USA"}}}, "settings.countries"},
	}
	for _, c := range bad {
		var ps Problems
		if err := c.f.Check(); !errors.As(err, &ps) || !slices.ContainsFunc(ps, func(p Problem) bool { return p.Path == c.path }) {
			t.Errorf("%+v: %v, want a problem at %s", c.f, err, c.path)
		}
	}

	before := Field{Key: "kind", Label: "Kind", Type: Select, Settings: Settings{Options: []Option{{Key: "a", Label: "A"}}}}
	relabelled := before
	relabelled.Label = "Sort"
	relabelled.Settings = Settings{Options: []Option{{Key: "a", Label: "Ay", Archived: true}, {Key: "b", Label: "B"}}}
	if err := CheckChange(before, relabelled); err != nil {
		t.Errorf("relabelling, archiving and adding options: %v", err)
	}
	for _, after := range []Field{
		{Key: "kind", Label: "Kind", Type: MultiSelect, Settings: before.Settings},
		{Key: "kind", Label: "Kind", Type: Select, Settings: Settings{Options: []Option{{Key: "b", Label: "B"}}}},
		{Key: "kind", Label: "Kind", Type: Select, EffectiveDated: true, Settings: before.Settings},
	} {
		if CheckChange(before, after) == nil {
			t.Errorf("changed %+v to %+v", before, after)
		}
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	defs := []Field{
		{Key: "name", Label: "Name", Type: Text, Required: true},
		{Key: "old", Label: "Old", Type: Text, Archived: true},
		{Key: "stage", Label: "Stage", Type: Status, Settings: Settings{Initial: "open",
			Stages: []StatusStage{{Key: "open", Label: "Open", Category: "not_started"},
				{Key: "doing", Label: "Doing", Category: "in_progress"}, {Key: "done", Label: "Done", Category: "done"}},
			Transitions: map[string][]string{"open": {"doing"}, "doing": {"done", "open"}}}},
	}
	ctx := t.Context()
	got, err := Validate(ctx, env, defs, "fields", Values{"name": jsontext.Value(`"Riverside"`)}, nil, true)
	if err != nil || string(got["stage"]) != `"open"` {
		t.Errorf("a create: %v, %v: the status starts in its initial stage", got, err)
	}
	_, err = Validate(ctx, env, defs, "fields", Values{}, nil, true)
	if !isAt(err, "fields.name", "is required") {
		t.Errorf("a create without a required field: %v", err)
	}
	if _, err = Validate(ctx, env, defs, "fields", Values{"stage": jsontext.Value(`"doing"`)}, nil, false); err != nil {
		t.Errorf("a change that leaves a required field alone: %v", err)
	}
	_, err = Validate(ctx, env, defs, "fields", Values{"name": jsontext.Value(`null`)}, nil, false)
	if !isAt(err, "fields.name", "is required") {
		t.Errorf("clearing a required field: %v", err)
	}
	_, err = Validate(ctx, env, defs, "fields", Values{"nope": jsontext.Value(`1`), "old": jsontext.Value(`"x"`)}, nil, false)
	if !isAt(err, "fields.nope", "isn't a field of this object") || !isAt(err, "fields.old", "is archived: it can't be changed") {
		t.Errorf("an unknown and an archived field: %v", err)
	}
	before := Values{"stage": jsontext.Value(`"open"`)}
	_, err = Validate(ctx, env, defs, "fields", Values{"stage": jsontext.Value(`"done"`)}, before, false)
	if !isAt(err, "fields.stage", "can't move from open to done") {
		t.Errorf("a move the transitions don't allow: %v", err)
	}
	if _, err = Validate(ctx, env, defs, "fields", Values{"stage": jsontext.Value(`"doing"`)}, before, false); err != nil {
		t.Errorf("a move they allow: %v", err)
	}
	ref := Field{Key: "ref", Label: "Ref", Type: Reference, Settings: Settings{Targets: []string{"custom.project"}}}
	_, err = Validate(ctx, Env{}, []Field{ref}, "", Values{"ref": jsontext.Value(`{"object": "custom.project", "id": "` +
		typeid.Encode("rec", project) + `"}`)}, nil, false)
	if !errors.Is(err, ErrUnchecked) {
		t.Errorf("a reference with nothing to check it: %v", err)
	}

	merged, err := Merge(Values{"a": jsontext.Value(`1`), "b": jsontext.Value(`2`)}, Values{"a": jsontext.Value(`null`),
		"c": jsontext.Value(`3`)})
	if err != nil || len(merged) != 2 || merged["a"] != nil || string(merged["c"]) != "3" {
		t.Errorf("merging: %v, %v", merged, err)
	}
	if _, err := Merge(nil, Values{"big": jsontext.Value(`"` + strings.Repeat("x", MaxStored) + `"`)}); err == nil {
		t.Error("values past the limit: merged")
	}
}

func isAt(err error, path, msg string) bool {
	var ps Problems
	return errors.As(err, &ps) && slices.Contains(ps, Problem{Path: path, Message: msg})
}

func TestNumbers(t *testing.T) {
	t.Parallel()
	at := time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC)
	for format, want := range map[string]string{"PRJ-{yyyy}-{n:5}": "PRJ-2027-00042", "{n}": "42",
		"Q{yy}{mm}-{n:3}": "Q2703-042"} {
		if err := CheckFormat(format); err != nil {
			t.Errorf("%s: %v", format, err)
		}
		if got := FormatNumber(format, 42, at); got != want {
			t.Errorf("%s: %s, want %s", format, got, want)
		}
	}
	for _, bad := range []string{"", "PRJ", "{n}{n}", "{n:0}", "{n:19}", "{n:05}", "{dd}-{n}", "{n", strings.Repeat("x", 38) + "{n}"} {
		if CheckFormat(bad) == nil {
			t.Errorf("%q: taken", bad)
		}
	}
	if NumberSeries("custom.project", "P-{yyyy}-{n}", at) != "custom.project/2027" ||
		NumberSeries("custom.project", "{yy}{mm}{n}", at) != "custom.project/2027-03" ||
		NumberSeries("custom.project", "P-{n}", at) != "custom.project" {
		t.Error("series by period")
	}
}

func TestApplyPeriods(t *testing.T) {
	t.Parallel()
	v := func(s string) jsontext.Value { return jsontext.Value(`"` + s + `"`) }
	show := func(spans []span) string {
		var parts []string
		for _, s := range spans {
			parts = append(parts, s.from+".."+s.to+"="+string(s.value))
		}
		return strings.Join(parts, " ")
	}
	start := apply(nil, Change{Kind: Update, Value: v("a")})
	if got := show(start); got != `..="a"` {
		t.Fatalf("a first value: %s", got)
	}
	scheduled := apply(start, Change{Kind: Update, From: "2027-01-01", Value: v("b")})
	if got := show(scheduled); got != `..2027-01-01="a" 2027-01-01..="b"` {
		t.Errorf("an update from a day: %s", got)
	}
	// An update before a scheduled change lasts until it.
	between := apply(scheduled, Change{Kind: Update, From: "2026-06-01", Value: v("c")})
	if got := show(between); got != `..2026-06-01="a" 2026-06-01..2027-01-01="c" 2027-01-01..="b"` {
		t.Errorf("an update before a scheduled one: %s", got)
	}
	// A correction over a range spanning two periods replaces exactly that range.
	corrected := apply(between, Change{Kind: Correction, From: "2026-03-01", To: "2026-09-01", Value: v("d")})
	if got := show(corrected); got != `..2026-03-01="a" 2026-03-01..2026-09-01="d" 2026-09-01..2027-01-01="c" 2027-01-01..="b"` {
		t.Errorf("a correction over a range: %s", got)
	}
	// A correction with no end lasts as long as the period holding its start.
	whole := apply(corrected, Change{Kind: Correction, From: "2026-09-01", Value: v("e")})
	if got := show(whole); got != `..2026-03-01="a" 2026-03-01..2026-09-01="d" 2026-09-01..2027-01-01="e" 2027-01-01..="b"` {
		t.Errorf("a correction to its period's end: %s", got)
	}
	cleared := apply(whole, Change{Kind: Update, From: "2027-01-01", Value: jsontext.Value("null")})
	if got := show(cleared); !strings.HasSuffix(got, `2027-01-01..=`) {
		t.Errorf("clearing from a day: %s", got)
	}
	gap := apply([]span{{from: "2027-01-01", value: v("x")}}, Change{Kind: Update, From: "2026-01-01", Value: v("y")})
	if got := show(gap); got != `2026-01-01..2027-01-01="y" 2027-01-01..="x"` {
		t.Errorf("an update in a gap: %s", got)
	}
}
