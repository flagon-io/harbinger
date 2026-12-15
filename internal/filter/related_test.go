package filter_test

import (
	"context"
	"encoding/json/jsontext"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
)

// The objects a related condition reaches in these tests: deals, the list's, with a reference to an account; and
// invoices, which reference a deal, in another service.
var (
	deal = fields.Object{Key: "filtertest.deal", Fields: []fields.Field{
		{Key: "name", Type: fields.Text, Filterable: true},
		{Key: "account", Type: fields.Reference, Filterable: true,
			Settings: fields.Settings{Targets: []string{"filtertest.account"}}},
		{Key: "either", Type: fields.Reference, Filterable: true,
			Settings: fields.Settings{Targets: []string{"filtertest.account", "filtertest.invoice"}}},
		{Key: "hidden", Type: fields.Reference, Filterable: true, Restricted: true,
			Settings: fields.Settings{Targets: []string{"filtertest.account"}}},
		{Key: "plain", Type: fields.Text, Filterable: true},
	}}
	account = fields.Object{Key: "filtertest.account", Fields: []fields.Field{
		{Key: "tier", Type: fields.Text, Filterable: true},
		{Key: "secret", Type: fields.Text, Filterable: true, Restricted: true},
	}}
	invoice = fields.Object{Key: "filtertest.invoice", Fields: []fields.Field{
		{Key: "paid", Type: fields.Boolean, Filterable: true},
		{Key: "deal", Type: fields.Reference, Filterable: true,
			Settings: fields.Settings{Targets: []string{"filtertest.deal"}}},
		{Key: "note", Type: fields.Text},
	}}
	readsAll = access.Access{User: me, Grants: map[string]access.Reach{"filtertest.account:read": access.All,
		"filtertest.invoice:read": access.All}}
)

// remote answers as another service would: asked, it records the question, and answers ids, or problems.
type remote struct {
	asked []filter.IDsQuery
	ids   []uuid.UUID
	err   error
}

func (r *remote) answer(_ context.Context, q filter.IDsQuery) ([]uuid.UUID, error) {
	r.asked = append(r.asked, q)
	return r.ids, r.err
}

// relatedTo is a list's Related: accounts in the same service, invoices in another, asked through inv.
func relatedTo(inv *remote) func(string) (filter.Related, error) {
	return func(object string) (filter.Related, error) {
		switch object {
		case account.Key:
			return filter.Related{Definition: filter.Definition{Object: account}, From: "filtertest.accounts",
				Table: fields.Table{Alias: "t", Object: account.Key, Index: "filtertest",
					Columns: map[string]fields.Column{"tier": {Name: "tier"}, "secret": {Name: "secret"}}}}, nil
		case invoice.Key:
			return filter.Related{Definition: filter.Definition{Object: invoice}, IDs: inv.answer}, nil
		}
		return filter.Related{}, filter.ErrUnreachable
	}
}

var dealTable = fields.Table{Alias: "t", Object: deal.Key, Index: "filtertest",
	Columns: map[string]fields.Column{"name": {Name: "name"}, "account": {Name: "account_id"},
		"plain": {Name: "plain"}}}

func checkRelated(t *testing.T, raw string, a access.Access, related func(string) (filter.Related, error)) (
	filter.Checked, error) {
	t.Helper()
	n, err := filter.Parse(jsontext.Value(raw))
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return filter.Check(n, deal, a, filter.Context{TimeZone: "UTC", Related: related})
}

// What a related condition refuses, each at its place: an object that isn't one or the caller can't read, a via
// that isn't a reference to this object, a reference to more than one object, a field the caller can't read on
// either side, and either kind where nothing else can be read, as in Match's places.
func TestRelatedRefuses(t *testing.T) {
	t.Parallel()
	inv := &remote{}
	for _, c := range []struct {
		raw, path, msg string
		a              access.Access
		none           bool
	}{
		{raw: `{"has": {"object": "filtertest.nope", "via": "deal"}}`, path: "has/object", msg: "this list can reach"},
		{raw: `{"has": {"object": "filtertest.invoice", "via": "deal"}}`, a: access.Access{User: me, Grants: map[string]access.Reach{}},
			path: "has/object", msg: "takes filtertest.invoice:read"},
		{raw: `{"has": {"object": "filtertest.invoice", "via": "paid"}}`, path: "has/via", msg: "reference field"},
		{raw: `{"has": {"object": "filtertest.invoice", "via": "nope"}}`, path: "has/via", msg: "isn't a field"},
		{raw: `{"has": {"object": "filtertest.invoice", "via": "deal", "where": {"field": "note", "op": "eq",
			"value": "x"}}}`, path: "has/where/field", msg: "isn't filterable"},
		{raw: `{"field": "account.secret", "op": "eq", "value": "x"}`, path: "field", msg: "isn't filterable"},
		{raw: `{"field": "hidden.tier", "op": "eq", "value": "x"}`, path: "field", msg: "isn't filterable"},
		{raw: `{"field": "either.tier", "op": "eq", "value": "x"}`, path: "field", msg: "more than one object"},
		{raw: `{"field": "plain.tier", "op": "eq", "value": "x"}`, path: "field", msg: "isn't a reference"},
		{raw: `{"field": "account.tier", "op": "gt", "value": "x"}`, path: "op", msg: "text field's"},
		{raw: `{"field": "account.tier", "op": "eq", "value": "x"}`, a: access.Access{User: me, Grants: map[string]access.Reach{}}, path: "field",
			msg: "takes filtertest.account:read"},
		{raw: `{"has": {"object": "filtertest.invoice", "via": "deal"}}`, none: true, path: "has",
			msg: "need a read"},
		{raw: `{"field": "account.tier", "op": "eq", "value": "x"}`, none: true, path: "field",
			msg: "through a reference"},
	} {
		a := c.a
		if a.Grants == nil {
			a = readsAll
		}
		related := relatedTo(inv)
		if c.none {
			related = nil
		}
		if _, err := checkRelated(t, c.raw, a, related); !problemAt(err, c.path, c.msg) {
			t.Errorf("%s: %v, want %q at %q", c.raw, err, c.msg, c.path)
		}
	}
	if len(inv.asked) != 0 {
		t.Errorf("Check asked another service: %v", inv.asked)
	}
}

// Within a service a related condition is an EXISTS over the related table under its own base condition, its values
// parameters; another service's is asked by Resolve, as the caller, then matched by the IDs it answers.
func TestRelatedCompiles(t *testing.T) {
	t.Parallel()
	inv := &remote{ids: []uuid.UUID{uuid.NewV7()}}
	c, err := checkRelated(t, `{"and": [{"field": "account.tier", "op": "eq", "value": "gold"},
		{"has": {"object": "filtertest.invoice", "via": "deal", "where": {"field": "paid", "op": "eq", "value": false},
		"count": {"gte": 2}}}]}`, readsAll, relatedTo(inv))
	if err != nil {
		t.Fatal(err)
	}
	if c.Match(filter.Document{}) {
		t.Error("a related condition matched a document: it needs a read")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("compiled another service's condition before Resolve")
			}
		}()
		c.SQL(dealTable, 1)
	}()
	if err := c.Resolve(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(inv.asked) != 1 || inv.asked[0].Object != invoice.Key || inv.asked[0].Via != "deal" ||
		inv.asked[0].Target != deal.Key || inv.asked[0].Count != 2 || inv.asked[0].TimeZone != "UTC" ||
		!strings.Contains(string(inv.asked[0].Filter), `"paid"`) {
		t.Errorf("asked %+v", inv.asked)
	}
	where, args := c.SQL(dealTable, 1)
	for _, want := range []string{`(SELECT * FROM filtertest.accounts "t" WHERE TRUE) "r1"`,
		`"r1".id = "t"."account_id"`, `"t".id = ANY(`} {
		if !strings.Contains(where, want) {
			t.Errorf("%s\nlacks %s", where, want)
		}
	}
	if strings.Contains(where, "gold") || len(args) < 2 {
		t.Errorf("a value in the statement: %s %v", where, args)
	}
}

// Another service's answer: its problems where the condition is, and past MaxRelatedIDs the condition is refused.
func TestRelatedResolveRefuses(t *testing.T) {
	t.Parallel()
	raw := `{"or": [{"field": "name", "op": "eq", "value": "x"}, {"has": {"object": "filtertest.invoice",
		"via": "deal", "where": {"field": "paid", "op": "eq", "value": true}}}]}`
	inv := &remote{err: fields.Problems{{Path: "field", Message: "can't be filtered on"}}}
	c, err := checkRelated(t, raw, readsAll, relatedTo(inv))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Resolve(t.Context()); !problemAt(err, "or/1/has/where/field", "can't be filtered on") {
		t.Errorf("their problem: %v", err)
	}
	inv = &remote{ids: make([]uuid.UUID, filter.MaxRelatedIDs+1)}
	c, _ = checkRelated(t, raw, readsAll, relatedTo(inv))
	if err := c.Resolve(t.Context()); !problemAt(err, "or/1/has", "more than 10000") {
		t.Errorf("past the cap: %v", err)
	}
	inv = &remote{ids: make([]uuid.UUID, filter.MaxRelatedIDs)}
	c, _ = checkRelated(t, raw, readsAll, relatedTo(inv))
	if err := c.Resolve(t.Context()); err != nil {
		t.Errorf("at the cap: %v", err)
	}
}
