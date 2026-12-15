package filter_test

import (
	"encoding/json/jsontext"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
)

// problemAt reports whether err is Problems with one at path saying something containing msg.
func problemAt(err error, path, msg string) bool {
	var ps fields.Problems
	return errors.As(err, &ps) && slices.ContainsFunc(ps, func(p fields.Problem) bool {
		return p.Path == path && strings.Contains(p.Message, msg)
	})
}

func nest(depth int) string {
	return strings.Repeat(`{"not": `, depth) + `{"field": "a", "op": "is_empty"}` + strings.Repeat(`}`, depth)
}

func TestParse(t *testing.T) {
	t.Parallel()
	conditions := func(n int) string {
		items := slices.Repeat([]string{`{"field": "a", "op": "is_empty"}`}, n)
		return `{"and": [` + strings.Join(items, ", ") + `]}`
	}
	for _, c := range []struct {
		raw, path, msg string
	}{
		{`[]`, "", "must be a group"},
		{`{}`, "", "must be a group"},
		{`{"or": []}`, "or", "at least one node"},
		{`{"and": [{"and": []}]}`, "and/0/and", "at least one node"},
		{`{"and": {}}`, "and", "a list of nodes"},
		{`{"and": [], "field": "a"}`, "", "not both"},
		{`{"and": [], "or": []}`, "", "not both"},
		{`{"field": "a", "op": "eq", "value": 1, "extra": 2}`, "extra", "isn't part of a filter"},
		{`{"op": "eq", "value": 1}`, "field", "is required"},
		{`{"field": "a", "value": 1}`, "op", "is required"},
		{`{"field": 5, "op": "eq"}`, "field", "is required"},
		{`{"or": [{"field": "a", "op": "eq", "value": 1}, {"nope": 1}]}`, "or/1/nope", "isn't part of a filter"},
		{`{"has": {"object": "nope", "via": "customer"}}`, "has/object", "is required"},
		{`{"has": {"object": "filtertest.invoice", "via": ""}}`, "has/via", "is required"},
		{`{"has": {"object": "filtertest.invoice", "via": "customer", "extra": 1}}`, "has", `must be {"object"`},
		{`{"has": {"object": "filtertest.invoice", "via": "customer", "count": {"gte": 0}}}`, "has/count",
			"from 1 to 10000"},
		{`{"has": {"object": "filtertest.invoice", "via": "customer", "where": {"has": {"object": "filtertest.deal",
			"via": "invoice"}}}}`, "has/where/has", "reaches one hop"},
		{`{"has": {"object": "filtertest.invoice", "via": "customer", "where": {"field": "deal.name", "op": "eq",
			"value": "x"}}}`, "has/where/field", "reaches one hop"},
		{`{"and": [{"field": "a.b", "op": "is_empty"}, {"field": "a.c", "op": "is_empty"}, {"field": "a.d",
			"op": "is_empty"}, {"has": {"object": "filtertest.invoice", "via": "customer"}}]}`, "",
			"at most 3 related-record or reference-path conditions"},
		{`{"has": {"object": "filtertest.invoice", "via": "customer"}, "field": "a"}`, "", "not both"},
		{`{"did": {}}`, "did", "reserved"},
		{conditions(filter.MaxConditions + 1), "", "at most 50 conditions"},
		{nest(filter.MaxDepth + 1), strings.Repeat("not/", filter.MaxDepth) + "not", "nests too deep"},
		{`{"field": "a", "op": "in", "value": [` + strings.Repeat(`1, `, filter.MaxValues) + `1]}`, "value",
			"at most 500 values"},
		{`{"field": "a", "op": "eq", "value": "` + strings.Repeat("é", filter.MaxText+1) + `"}`, "value",
			"at most 1000 characters"},
		{`{"field": "a", "op": "in", "value": [{"amount": "` + strings.Repeat("1", filter.MaxText+1) + `"}]}`,
			"value/0/amount", "at most 1000 characters"},
		{`{"field": "a", "op": "eq", "value": "` + strings.Repeat("x", filter.MaxBytes) + `"}`, "", "at most 64 KB"},
		{`{"and": [{"field": "a", "op": "eq", "value": 1}, {"field": "a", "op": "eq", "value": 1, "a/b": 1}]}`,
			"and/1/a~1b", "isn't part of a filter"},
	} {
		if _, err := filter.Parse(jsontext.Value(c.raw)); !problemAt(err, c.path, c.msg) {
			t.Errorf("%.80s: %v, want %q at %q", c.raw, err, c.msg, c.path)
		}
	}
	for _, raw := range []string{
		`{"and": []}`,
		`{"field": "a", "op": "is_empty"}`,
		conditions(filter.MaxConditions),
		nest(filter.MaxDepth),
		`{"field": "a", "op": "in", "value": [` + strings.Repeat(`1, `, filter.MaxValues-1) + `1]}`,
		`{"and": [{"field": "stage", "op": "in", "value": ["qualified", "proposal"]}, {"field": "owner", "op": "is_me"},
			{"or": [{"field": "amount", "op": "gte", "value": {"amount": "10000.00", "currency": "USD"}},
			{"field": "close_date", "op": "in_next", "value": {"count": 30, "unit": "day"}}]},
			{"not": {"field": "tags", "op": "has_any", "value": ["on-hold"]}}]}`,
		`{"and": [{"field": "customer.tier", "op": "eq", "value": "gold"}, {"has": {"object": "filtertest.invoice",
			"via": "customer", "where": {"field": "paid", "op": "eq", "value": false}, "count": {"gte": 3}}},
			{"not": {"has": {"object": "filtertest.invoice", "via": "customer"}}}]}`,
	} {
		if _, err := filter.Parse(jsontext.Value(raw)); err != nil {
			t.Errorf("%.80s: %v", raw, err)
		}
	}
	n, err := filter.Parse(jsontext.Value(`{"not": {"or": [{"field": "a", "op": "eq", "value": {"x": 1}}]}}`))
	if err != nil || n.Not == nil || len(n.Not.Or) != 1 || n.Not.Or[0].Field != "a" || n.Not.Or[0].Op != fields.Eq ||
		string(n.Not.Or[0].Value) != `{"x": 1}` {
		t.Errorf("the tree: %+v, %v", n, err)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	def := fields.Object{Key: "filtertest.deal", Fields: []fields.Field{
		{Key: "name", Type: fields.Text, Filterable: true},
		{Key: "notes", Type: fields.Text},
		{Key: "owner", Type: fields.Member, Filterable: true},
		{Key: "cost", Type: fields.Money, Filterable: true, Restricted: true},
		{Key: "closes", Type: fields.Date, Filterable: true},
		{Key: "essay", Type: fields.LongText, Filterable: true}, // refused by its definition's check; here, by Check
	}, Custom: []fields.Field{
		{Key: "budget", Type: fields.Money, Filterable: true, Settings: fields.Settings{Currencies: []string{"USD"}}},
		{Key: "old", Type: fields.Text, Filterable: true, Archived: true},
	}}
	person := access.Access{User: me}
	utc := filter.Context{TimeZone: "UTC"}
	for _, c := range []struct {
		raw, path, msg string
		a              access.Access
		ctx            filter.Context
	}{
		{raw: `{"field": "nope", "op": "eq", "value": 1}`, path: "field", msg: "isn't a field of this object"},
		{raw: `{"field": "old", "op": "eq", "value": "x"}`, path: "field", msg: "isn't a field of this object"},
		{raw: `{"field": "notes", "op": "eq", "value": "x"}`, path: "field", msg: "isn't filterable"},
		{raw: `{"field": "cost", "op": "is_empty"}`, path: "field", msg: "isn't filterable"},
		{raw: `{"field": "customer.tier", "op": "eq", "value": "x"}`, path: "field", msg: "through a reference"},
		{raw: `{"field": "name", "op": "gt", "value": "x"}`, path: "op", msg: "must be one of a text field's"},
		{raw: `{"field": "name", "op": "is_empty", "value": "x"}`, path: "value", msg: "must be left out"},
		{raw: `{"field": "name", "op": "eq"}`, path: "value", msg: "is required"},
		{raw: `{"field": "name", "op": "eq", "value": "  "}`, path: "value", msg: "use is_empty"},
		{raw: `{"field": "name", "op": "contains", "value": ""}`, path: "value", msg: "must have some text"},
		{raw: `{"and": [{"field": "name", "op": "eq", "value": "x"}, {"field": "budget", "op": "gte",
			"value": {"amount": "1", "currency": "EUR"}}]}`, path: "and/1/value/currency", msg: "must be one of USD"},
		{raw: `{"field": "budget", "op": "between", "value": [{"amount": "5", "currency": "USD"},
			{"amount": "1", "currency": "USD"}]}`, path: "value/1", msg: "no less than the first"},
		{raw: `{"field": "budget", "op": "currency_in", "value": ["EUR"]}`, path: "value/0", msg: "the field allows"},
		{raw: `{"field": "budget", "op": "in", "value": []}`, path: "value", msg: "at least one value"},
		{raw: `{"field": "owner", "op": "eq", "value": "team_01kc2mjksweqhgkcb9mqsmyq4v"}`, path: "value",
			msg: "must be an ID starting user_"},
		{raw: `{"field": "owner", "op": "is_me"}`, path: "op", msg: "needs a person"},
		{raw: `{"field": "closes", "op": "lt", "value": {"today": "soon"}}`, path: "value", msg: `{"today": n}`},
		{raw: `{"field": "closes", "op": "in_last", "value": {"count": 0, "unit": "day"}}`, path: "value/count",
			msg: "from 1 to 1000"},
		{raw: `{"field": "closes", "op": "in_next", "value": {"count": 3, "unit": "fortnight"}}`, path: "value/unit",
			msg: "must be one of day"},
		{raw: `{"field": "essay", "op": "contains", "value": "x"}`, path: "op", msg: "search does"},
		{raw: `{"and": []}`, ctx: filter.Context{}, path: "time_zone", msg: "IANA"},
		{raw: `{"and": []}`, ctx: filter.Context{TimeZone: "UTC", AsOf: "tomorrow"}, path: "as_of", msg: "a date"},
	} {
		n, err := filter.Parse(jsontext.Value(c.raw))
		if err != nil {
			t.Fatalf("%s: %v", c.raw, err)
		}
		ctx := c.ctx
		if c.path != "time_zone" && c.path != "as_of" {
			ctx = utc
		}
		if _, err := filter.Check(n, def, c.a, ctx); !problemAt(err, c.path, c.msg) {
			t.Errorf("%s: %v, want %q at %q", c.raw, err, c.msg, c.path)
		}
	}

	// Every problem, not the first.
	n, _ := filter.Parse(jsontext.Value(`{"or": [{"field": "nope", "op": "eq", "value": 1},
		{"field": "name", "op": "gt", "value": 1}]}`))
	var ps fields.Problems
	if _, err := filter.Check(n, def, person, utc); !errors.As(err, &ps) || len(ps) != 2 {
		t.Errorf("two problems: %v", err)
	}

	// A restricted field is filterable by whoever may read it.
	readCost := access.Access{User: me, Grants: map[string]access.Reach{"filtertest.deal.cost:read": access.All}}
	n, _ = filter.Parse(jsontext.Value(`{"field": "cost", "op": "gt", "value": {"amount": "1", "currency": "USD"}}`))
	if _, err := filter.Check(n, def, readCost, utc); err != nil {
		t.Errorf("a restricted field, with its read: %v", err)
	}
	// is_me is whoever's asking.
	n, _ = filter.Parse(jsontext.Value(`{"field": "owner", "op": "is_me"}`))
	c, err := filter.Check(n, def, person, utc)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Match(filter.Document{"owner": jsontext.Value(`"` + me.String() + `"`)}) ||
		c.Match(filter.Document{"owner": jsontext.Value(`"` + colleague.String() + `"`)}) || c.Match(nil) {
		t.Error("is_me matched someone else's, or no one's")
	}
	// The zero Node, like {"and": []}, matches everything.
	if all, err := filter.Check(filter.Node{}, def, person, utc); err != nil || !all.Match(nil) {
		t.Errorf("the zero node: %v", err)
	}
	if all, err := filter.Check(filter.All(), def, person, utc); err != nil || !all.Match(nil) {
		t.Errorf("All: %v", err)
	}
}
