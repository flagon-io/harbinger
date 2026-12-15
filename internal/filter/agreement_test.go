package filter_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The agreement test: for every operator of every type a list can filter, against values chosen to sit on every
// boundary (empty, equal, either side, other currencies, units and days), the SQL a filter compiles to, run in real
// Postgres under row-level security beside a second workspace holding the same values, selects exactly the records
// Match does in memory. Each condition runs twice: on an app's built-in field, in its typed column, and on a
// workspace's custom field, in the index table, or, for a text's pattern, in the record's custom values whole, so a
// value longer than the index keeps (200 characters) matches past them too.

const schema = "filtertest"

const object = "filtertest.thing"

var (
	me, colleague, stranger = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	mine, below, theirs     = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	project1, project2      = uuid.NewV7(), uuid.NewV7()
	task                    = uuid.NewV7()
	// now is 22:00 on 14 March in Chicago, the day its clocks go forward: 03:00 on the 15th in UTC.
	now = time.Date(2027, 3, 15, 3, 0, 0, 0, time.UTC)
)

// q is s as a JSON string.
func q(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func ref(object string, id uuid.UUID) string {
	return `{"object": "` + object + `", "id": "` + typeid.Encode(fields.Records, id) + `"}`
}

// spec is a type as the test filters it: a field's settings, the values records hold (on the wire), and values to
// filter by beyond those, by operator.
type spec struct {
	field  fields.Field
	values []string
	more   map[fields.Operator][]string
	// column is the built-in field's columns and their SQL types: its value's, then its parts'.
	column []string
}

var relatives = []string{`{"count": 1, "unit": "day"}`, `{"count": 7, "unit": "day"}`, `{"count": 1, "unit": "week"}`,
	`{"count": 1, "unit": "month"}`, `{"count": 1, "unit": "quarter"}`, `{"count": 1, "unit": "year"}`}

var specs = []spec{
	{field: fields.Field{Type: fields.Text},
		values: []string{`"Ada"`, `"ada lovelace"`, `"Bob 50% off_now"`, `"back\\slash 'quote'"`, `"Zed"`, `"Émile"`,
			q(strings.Repeat("x", 250) + "tail")},
		more: map[fields.Operator][]string{
			fields.Eq: {`"ada"`, `"'; DROP TABLE filtertest.things; --"`, q(strings.Repeat("x", 250) + "tall")},
			fields.Contains: {`"ada"`, `"50%"`, `"%"`, `"_"`, `"f_n"`, `"\\"`, `"'"`, `"LOVE"`, `"xxx"`, `"éMILE"`,
				`"') OR TRUE --"`, `"tail"`, `"xTAIL"`, q(strings.Repeat("x", 201))},
			fields.StartsWith: {`"Ada"`, `"b"`, `"%"`, `"back\\"`, q(strings.Repeat("x", 250) + "t")}},
		column: []string{"text"}},
	{field: fields.Field{Type: fields.Email},
		values: []string{`"ada@example.com"`, `"Bob@Example.org"`, `"carol@sub.example.com"`},
		more: map[fields.Operator][]string{fields.Contains: {`"example"`, `"BOB"`, `"_"`},
			fields.EndsWith: {`"example.com"`, `".org"`, `"%"`}},
		column: []string{"text"}},
	{field: fields.Field{Type: fields.Phone},
		values: []string{`"+14155550123"`, `"+442071838750"`, `"+14155550199"`},
		more:   map[fields.Operator][]string{fields.StartsWith: {`"+1"`, `"+44"`, `"+1415555012"`, `"_"`}},
		column: []string{"text"}},
	{field: fields.Field{Type: fields.URL},
		values: []string{`"https://example.com/plans"`, `"https://Example.org/a_b"`, `"http://example.net/a%20b"`,
			q("https://example.com/" + strings.Repeat("a", 250) + "/end")},
		more: map[fields.Operator][]string{fields.Contains: {`"example"`, `"a_b"`, `"PLANS"`, `"%20"`, `"ab"`,
			`"/END"`}},
		column: []string{"text"}},
	{field: fields.Field{Type: fields.Number},
		values: []string{`-5`, `0`, `42`, `9007199254740991`}, column: []string{"bigint"}},
	{field: fields.Field{Type: fields.Decimal},
		values: []string{`"-1.5"`, `"0"`, `"10.25"`, `"10.250"`, `"1234.5"`},
		more:   map[fields.Operator][]string{fields.Eq: {`"10.2500000001"`}}, column: []string{"numeric"}},
	{field: fields.Field{Type: fields.Percentage},
		values: []string{`"0"`, `"12.5"`, `"100"`}, column: []string{"numeric"}},
	{field: fields.Field{Type: fields.Duration},
		values: []string{`0`, `60`, `5400`}, column: []string{"bigint"}},
	{field: fields.Field{Type: fields.Boolean}, values: []string{`true`, `false`}, column: []string{"boolean"}},
	{field: fields.Field{Type: fields.Date},
		values: []string{`"2027-03-14"`, `"2027-03-13"`, `"2027-03-15"`, `"2027-02-14"`, `"2027-04-14"`,
			`"2026-03-14"`, `"2027-06-30"`},
		more: map[fields.Operator][]string{fields.Eq: {`{"today": 0}`, `{"today": 1}`},
			fields.Lt: {`{"today": 0}`}, fields.Gte: {`{"today": -1}`}, fields.InLast: relatives, fields.InNext: relatives},
		column: []string{"date"}},
	{field: fields.Field{Type: fields.DateTime},
		values: []string{`"2027-03-15T03:00:00Z"`, `"2027-03-14T05:00:00Z"`, `"2027-03-14T04:59:59Z"`,
			`"2027-03-15T05:00:00Z"`, `"2027-03-20T12:00:00.123456Z"`, `"2026-12-01T00:00:00+02:00"`},
		more: map[fields.Operator][]string{fields.Eq: {`{"today": 0}`}, fields.Lt: {`{"today": 0}`},
			fields.Gte: {`{"today": 1}`}, fields.InLast: relatives, fields.InNext: relatives},
		column: []string{"timestamptz"}},
	{field: fields.Field{Type: fields.Select, Settings: fields.Settings{Options: []fields.Option{
		{Key: "a", Label: "A"}, {Key: "b", Label: "B"}, {Key: "c", Label: "C"}, {Key: "d", Label: "D", Archived: true}}}},
		values: []string{`"a"`, `"b"`, `"c"`}, more: map[fields.Operator][]string{fields.Eq: {`"d"`}},
		column: []string{"text"}},
	{field: fields.Field{Type: fields.Status, Settings: fields.Settings{Stages: []fields.Stage{
		{Key: "open", Label: "Open", Category: "not_started"}, {Key: "doing", Label: "Doing", Category: "in_progress"},
		{Key: "done", Label: "Done", Category: "done"}, {Key: "lost", Label: "Lost", Category: "abandoned"}}}},
		values: []string{`"open"`, `"doing"`, `"done"`, `"lost"`},
		more: map[fields.Operator][]string{fields.CategoryIn: {`["done", "abandoned"]`, `["not_started"]`,
			`["in_progress"]`}},
		column: []string{"text"}},
	{field: fields.Field{Type: fields.MultiSelect, Settings: fields.Settings{Options: []fields.Option{
		{Key: "a", Label: "A"}, {Key: "b", Label: "B"}, {Key: "c", Label: "C"}, {Key: "d", Label: "D"}}}},
		values: []string{`["a"]`, `["a", "b"]`, `["b", "c"]`, `["c"]`},
		more: map[fields.Operator][]string{
			fields.HasAny:  {`["a"]`, `["b", "c"]`, `["d"]`},
			fields.HasAll:  {`["a", "b"]`, `["c"]`, `["a", "a"]`, `["a", "d"]`},
			fields.HasNone: {`["a"]`, `["c", "b"]`, `["d"]`}},
		column: []string{"text[]"}},
	{field: fields.Field{Type: fields.Money},
		values: []string{`{"amount": "10.00", "currency": "USD"}`, `{"amount": "10", "currency": "EUR"}`,
			`{"amount": "9.99", "currency": "USD"}`, `{"amount": "-3", "currency": "USD"}`,
			`{"amount": "1000", "currency": "JPY"}`},
		more:   map[fields.Operator][]string{fields.CurrencyIn: {`["USD"]`, `["EUR", "JPY"]`, `["GBP"]`}},
		column: []string{"numeric", "text"}},
	{field: fields.Field{Type: fields.Quantity},
		values: []string{`{"value": "1", "unit": "hour"}`, `{"value": "60", "unit": "minute"}`,
			`{"value": "59", "unit": "minute"}`, `{"value": "1", "unit": "kilogram"}`,
			`{"value": "1000", "unit": "gram"}`, `{"value": "1.5", "unit": "mile"}`,
			`{"value": "0.0254", "unit": "meter"}`, `{"value": "1", "unit": "inch"}`},
		more: map[fields.Operator][]string{fields.Gt: {`{"value": "3599", "unit": "second"}`},
			fields.Eq: {`{"value": "0.000001", "unit": "tonne"}`}},
		column: []string{"numeric", "text"}},
	{field: fields.Field{Type: fields.Rate},
		values: []string{`{"amount": "45.00", "currency": "USD", "per": "hour"}`,
			`{"amount": "0.655", "currency": "USD", "per": "mile"}`,
			`{"amount": "50", "currency": "USD", "per": "hour"}`, `{"amount": "45", "currency": "EUR", "per": "hour"}`},
		column: []string{"numeric", "text", "text"}},
	{field: fields.Field{Type: fields.Reference, Settings: fields.Settings{
		Targets: []string{"custom.project", "custom.task"}}},
		values: []string{ref("custom.project", project1), ref("custom.project", project2), ref("custom.task", task)},
		column: []string{"uuid"}},
	{field: fields.Field{Type: fields.Member},
		values: []string{q(typeid.Encode("user", me)), q(typeid.Encode("user", colleague)),
			q(typeid.Encode("user", stranger))},
		column: []string{"uuid"}},
	{field: fields.Field{Type: fields.Team},
		values: []string{q(typeid.Encode("team", mine)), q(typeid.Encode("team", below)),
			q(typeid.Encode("team", theirs))},
		column: []string{"uuid"}},
}

// suffixes are a built-in field's columns' suffixes: its value's, then its parts'.
func suffixes(t fields.Type) []string {
	switch t {
	case fields.Money:
		return []string{"", "_currency"}
	case fields.Quantity:
		return []string{"", "_unit"}
	case fields.Rate:
		return []string{"", "_currency", "_unit"}
	default:
	}
	return []string{""}
}

// definition is the object: each type twice, built in (b_<type>) and custom (c_<type>), every one filterable.
func definition() fields.Object {
	o := fields.Object{Key: object, Label: "Thing", PluralLabel: "Things", Owner: "filtertest", Prefix: "thing"}
	for _, s := range specs {
		for _, kind := range []string{"b_", "c_"} {
			f := s.field
			f.Key, f.Label, f.Filterable = kind+string(f.Type), string(f.Type), true
			if kind == "b_" {
				o.Fields = append(o.Fields, f)
			} else {
				o.Custom = append(o.Custom, f)
			}
		}
	}
	return o
}

func table() fields.Table {
	t := fields.Table{Alias: "t", Object: object, Columns: map[string]fields.Column{}, Index: schema,
		Values: "custom_fields"}
	for _, s := range specs {
		key := "b_" + string(s.field.Type)
		col := fields.Column{Name: key}
		for _, suffix := range suffixes(s.field.Type)[1:] {
			if suffix == "_currency" {
				col.Currency = key + suffix
			} else {
				col.Unit = key + suffix
			}
		}
		t.Columns[key] = col
	}
	return t
}

func migrations() fstest.MapFS {
	var cols []string
	for _, s := range specs {
		for i, typ := range s.column {
			cols = append(cols, fmt.Sprintf("  b_%s%s %s,", s.field.Type, suffixes(s.field.Type)[i], typ))
		}
	}
	sql := `-- +goose Up
CREATE TABLE filtertest.things (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
` + strings.Join(cols, "\n") + `
  CONSTRAINT things_pkey PRIMARY KEY (tenant_id, id)
);
ALTER TABLE filtertest.things ENABLE ROW LEVEL SECURITY;
ALTER TABLE filtertest.things FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON filtertest.things
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
-- +goose Down
DROP TABLE filtertest.things;
`
	// Each record's custom values whole, which a custom text's pattern reads: a migration of its own, as the test
	// database keeps what's applied.
	values := `-- +goose Up
ALTER TABLE filtertest.things ADD COLUMN custom_fields jsonb NOT NULL DEFAULT '{}';
-- +goose Down
ALTER TABLE filtertest.things DROP COLUMN custom_fields;
`
	return fstest.MapFS{"00001_things.sql": {Data: []byte(sql)}, "00002_custom_fields.sql": {Data: []byte(values)}}
}

// everything is in the workspace: what references, members and teams point at.
type everything struct{}

func (everything) MissingRecords(context.Context, []fields.Ref) ([]fields.Ref, error) {
	return nil, nil
}

func (everything) MissingMembers(context.Context, []uuid.UUID) ([]uuid.UUID, error) { return nil, nil }

func (everything) MissingTeams(context.Context, []uuid.UUID) ([]uuid.UUID, error) { return nil, nil }

// world is the records, the same in two workspaces: one record per value of every type, the n-th value of each in
// the n-th record, and one past the longest list holding none.
type world struct {
	pool  *pgxpool.Pool
	def   fields.Object
	ours  uuid.UUID
	docs  map[uuid.UUID]filter.Document
	table fields.Table
}

var (
	worldOnce sync.Once
	theWorld  *world
	errWorld  error
)

func setup(t *testing.T) *world {
	t.Helper()
	pool := databasetest.Open(t, fields.Migrations(schema), filter.Migrations(schema),
		migrate.Source{Schema: schema, FS: migrations()})
	worldOnce.Do(func() { theWorld, errWorld = build(context.Background(), pool) })
	if errWorld != nil {
		t.Fatalf("the records: %v", errWorld)
	}
	w := *theWorld
	w.pool = pool
	return &w
}

func build(ctx context.Context, pool *pgxpool.Pool) (*world, error) {
	w := &world{def: definition(), ours: databasetest.NewTenant(), docs: map[uuid.UUID]filter.Document{},
		table: table()}
	rows := 0
	for _, s := range specs {
		rows = max(rows, len(s.values)+1)
	}
	env := fields.Env{Check: everything{}}
	store := fields.NewStore(schema)
	for _, tenant := range []uuid.UUID{w.ours, databasetest.NewTenant()} {
		err := database.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
			for r := range rows {
				in := fields.Values{}
				for _, s := range specs {
					if r < len(s.values) {
						in["b_"+string(s.field.Type)] = jsontext.Value(s.values[r])
						in["c_"+string(s.field.Type)] = jsontext.Value(s.values[r])
					}
				}
				stored, err := fields.Validate(ctx, env, slices.Concat(w.def.Fields, w.def.Custom), "", in, nil, true)
				if err != nil {
					return fmt.Errorf("record %d: %w", r, err)
				}
				id := uuid.NewV7()
				if err := insert(ctx, tx, id, stored); err != nil {
					return fmt.Errorf("record %d: %w", r, err)
				}
				var custom []string
				for _, f := range w.def.Custom {
					custom = append(custom, f.Key)
				}
				if err := store.Index(ctx, tx, "", object, id, w.def.Custom, stored, custom); err != nil {
					return fmt.Errorf("record %d's index: %w", r, err)
				}
				if tenant == w.ours {
					w.docs[id] = filter.Document(stored)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return w, nil
}

// insert writes a record's built-in columns from its stored values.
func insert(ctx context.Context, tx pgx.Tx, id uuid.UUID, stored fields.Values) error {
	values := fields.Values{}
	for key, v := range stored {
		if strings.HasPrefix(key, "c_") {
			values[key] = v
		}
	}
	custom, err := json.Marshal(values, json.Deterministic(true))
	if err != nil {
		return err
	}
	names, holders := []string{"id", "custom_fields"}, []string{"$1::text::uuid", "$2::jsonb"}
	args := []any{id.String(), string(custom)}
	add := func(name, typ string, v any) {
		args = append(args, v)
		names = append(names, name)
		cast := "::text::" + typ
		if typ == "text[]" {
			cast = "::text[]"
		}
		holders = append(holders, fmt.Sprintf("$%d%s", len(args), cast))
	}
	for _, s := range specs {
		key := "b_" + string(s.field.Type)
		raw := stored[key]
		if len(raw) == 0 || raw.Kind() == 'n' {
			continue
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		switch v := v.(type) {
		case map[string]any:
			switch s.field.Type {
			case fields.Reference:
				add(key, "uuid", v["id"])
			case fields.Quantity:
				add(key, "numeric", v["value"])
				add(key+"_unit", "text", v["unit"])
			default: // money and rate
				add(key, "numeric", v["amount"])
				add(key+"_currency", "text", v["currency"])
				if s.field.Type == fields.Rate {
					add(key+"_unit", "text", v["per"])
				}
			}
		case []any:
			keys := make([]string, 0, len(v))
			for _, k := range v {
				keys = append(keys, fmt.Sprint(k))
			}
			add(key, "text[]", keys)
		default:
			text := string(raw)
			if s, ok := v.(string); ok {
				text = s
			}
			add(key, s.column[0], text)
		}
	}
	_, err = tx.Exec(ctx, "INSERT INTO filtertest.things ("+strings.Join(names, ", ")+") VALUES ("+
		strings.Join(holders, ", ")+")", args...)
	return err
}

// operands are the values to filter a type's field by with op: the records' own for an equality or a comparison,
// lists and ranges of them, and the spec's more.
func operands(s spec, op fields.Operator) []string {
	var out []string
	switch op {
	case fields.IsEmpty, fields.IsNotEmpty, fields.IsMe, fields.IsMine:
		return []string{""}
	case fields.Eq, fields.Neq, fields.Lt, fields.Lte, fields.Gt, fields.Gte:
		out = slices.Clone(s.values)
	case fields.In, fields.NotIn:
		for i := 0; i+1 < len(s.values); i += 2 {
			out = append(out, "["+s.values[i]+", "+s.values[i+1]+"]")
		}
		out = append(out, "["+s.values[len(s.values)-1]+"]")
	case fields.Between:
		for i := 0; i+1 < len(s.values); i++ {
			out = append(out, "["+s.values[i]+", "+s.values[i+1]+"]", "["+s.values[i+1]+", "+s.values[i]+"]")
		}
		out = append(out, "["+s.values[0]+", "+s.values[0]+"]")
	default:
	}
	more := s.more[op]
	if op == fields.Neq {
		more = s.more[fields.Eq]
	}
	return append(out, more...)
}

func TestAgreement(t *testing.T) {
	t.Parallel()
	w := setup(t)
	who := access.Access{User: me, Teams: []uuid.UUID{mine, below}}
	ctx := filter.Context{TimeZone: "America/Chicago", Now: now}
	var mu sync.Mutex
	total := 0
	for _, s := range specs {
		t.Run(string(s.field.Type), func(t *testing.T) {
			t.Parallel()
			err := database.InTenant(t.Context(), w.pool, w.ours, func(tx pgx.Tx) error {
				for _, op := range fields.Operators(s.field.Type) {
					ran := 0
					for _, value := range operands(s, op) {
						for _, kind := range []string{"b_", "c_"} {
							n := filter.Node{Field: kind + string(s.field.Type), Op: op}
							if value != "" {
								n.Value = jsontext.Value(value)
							}
							checked, err := filter.Check(n, w.def, who, ctx)
							if err != nil {
								continue // a range the wrong way round, or across currencies: refused, never compiled
							}
							w.agree(t, tx, checked, fmt.Sprintf("%s %s %s", n.Field, op, value))
							ran++
						}
					}
					if ran == 0 {
						t.Errorf("%s %s: no condition ran", s.field.Type, op)
					}
					mu.Lock()
					total += ran
					mu.Unlock()
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Cleanup(func() { t.Logf("%d conditions agreed", total) })
}

// agree runs c's SQL and its Match over our workspace's records, and fails unless they select the same ones.
func (w *world) agree(t *testing.T, tx pgx.Tx, c filter.Checked, what string) {
	t.Helper()
	where, args := c.SQL(w.table, 1)
	rows, err := tx.Query(t.Context(), "SELECT id::text FROM filtertest.things t WHERE "+where, args...)
	if err != nil {
		t.Fatalf("%s: %v\n%s", what, err, where)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("%s: %v\n%s", what, err, where)
	}
	var matched []string
	for id, d := range w.docs {
		if c.Match(d) {
			matched = append(matched, id.String())
		}
	}
	slices.Sort(ids)
	slices.Sort(matched)
	if !slices.Equal(ids, matched) {
		t.Errorf("%s: SQL selected %d records, Match %d\nSQL:   %v\nMatch: %v\n%s %v", what, len(ids), len(matched),
			w.values(ids, what), w.values(matched, what), where, args)
	}
}

// values are the records' values of the field a failure names, to show what disagreed.
func (w *world) values(ids []string, what string) []string {
	key, _, _ := strings.Cut(what, " ")
	var out []string
	for _, id := range ids {
		out = append(out, string(w.docs[uuid.MustParse(id)][key]))
	}
	return out
}

// Groups agree too: and, or and not over conditions on several fields, the negations matching empty values, built in
// and custom side by side.
func TestAgreementGroups(t *testing.T) {
	t.Parallel()
	w := setup(t)
	who := access.Access{User: me, Teams: []uuid.UUID{mine}}
	ctx := filter.Context{TimeZone: "UTC", Now: now}
	for _, raw := range []string{
		`{"and": []}`,
		`{"and": [{"field": "b_select", "op": "in", "value": ["a", "b"]}, {"field": "c_member", "op": "is_me"}]}`,
		`{"or": [{"field": "c_money", "op": "gte", "value": {"amount": "10", "currency": "USD"}},
			{"field": "b_date", "op": "in_next", "value": {"count": 30, "unit": "day"}}]}`,
		`{"not": {"field": "c_multi_select", "op": "has_any", "value": ["a"]}}`,
		`{"not": {"field": "b_text", "op": "eq", "value": "Ada"}}`,
		`{"not": {"field": "c_status", "op": "neq", "value": "open"}}`,
		`{"and": [{"not": {"or": [{"field": "b_number", "op": "lt", "value": 0},
			{"field": "c_number", "op": "is_empty"}]}}, {"field": "c_boolean", "op": "eq", "value": true}]}`,
		`{"or": [{"field": "c_text", "op": "contains", "value": "%"}, {"not": {"field": "b_team", "op": "is_mine"}}]}`,
	} {
		n, err := filter.Parse(jsontext.Value(raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		c, err := filter.Check(n, w.def, who, ctx)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		err = database.InTenant(t.Context(), w.pool, w.ours, func(tx pgx.Tx) error {
			w.agree(t, tx, c, raw)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// A compiled filter's placeholders start at next, one per argument, so it joins a query that has its own.
func TestSQLNumbersFromNext(t *testing.T) {
	t.Parallel()
	n, err := filter.Parse(jsontext.Value(`{"or": [{"field": "b_text", "op": "eq", "value": "a"},
		{"field": "c_text", "op": "eq", "value": "b"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	c, err := filter.Check(n, definition(), access.Access{}, filter.Context{TimeZone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	where, args := c.SQL(table(), 4)
	for i := range args {
		if !strings.Contains(where, fmt.Sprintf("$%d", 4+i)) {
			t.Errorf("$%d isn't in %s", 4+i, where)
		}
	}
	if strings.Contains(where, "$3") || strings.Contains(where, fmt.Sprintf("$%d", 4+len(args))) {
		t.Errorf("a placeholder outside the arguments: %s", where)
	}
	for _, s := range []string{`'a'`, `'b'`} {
		if strings.Contains(where, s) {
			t.Errorf("a value in the statement: %s", where)
		}
	}
}
