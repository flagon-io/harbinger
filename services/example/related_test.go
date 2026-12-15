package example_test

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/recordaccess"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/example"
	exampleclient "github.com/flagon-io/harbinger/services/example/client"
)

// A note's filter reaches one hop to related records (docs/engineering/filters.md#compiling-to-sql): within the
// service, a note's parent, another note; and in another service, items, which reference a note and which a note
// references. The other service here is the test's own, relatedtest: a table in a schema of its own, under the record
// level, listed through filter.Listing and answering over its internal endpoint behind service tokens, as any
// service's would.

// item is the other service's object: a level, and a reference to a note.
var item = fields.Object{Key: "relatedtest.item", Label: "Item", PluralLabel: "Items", Owner: "relatedtest",
	Prefix: fields.Records, Fields: []fields.Field{
		{Key: "level", Label: "Level", Type: fields.Text, Filterable: true},
		{Key: "note", Label: "Note", Type: fields.Reference, Filterable: true,
			Settings: fields.Settings{Targets: []string{exampleclient.Note.Key}}},
	}}

// Items are under the record level: a member reaches their own, an admin all of them.
func init() {
	access.Register(access.Permission{Name: item.Key + ":read", Description: "See the items.", Scope: scope.RecordsRead,
		Object: item.Key, Action: access.Read, Members: access.Own, Admins: access.All})
	access.ProtectRecords(access.Protected{Object: item.Key, Table: "relatedtest.items"})
}

// itemsMigrations are the other service's: its items, tenant-owned, under the record level.
var itemsMigrations = fstest.MapFS{"20261215120000_items.sql": {Data: []byte(`-- +goose Up
CREATE TABLE relatedtest.items (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  level text NOT NULL,
  note_id uuid,
  owner_id uuid,
  team_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT items_pkey PRIMARY KEY (tenant_id, id)
);
CREATE INDEX items_tenant_id_note_id_idx ON relatedtest.items (tenant_id, note_id);
CREATE INDEX items_tenant_id_level_id_idx ON relatedtest.items (tenant_id, level, id);
ALTER TABLE relatedtest.items ENABLE ROW LEVEL SECURITY;
ALTER TABLE relatedtest.items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON relatedtest.items
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CALL relatedtest.protect_records('relatedtest.items', 'relatedtest.item');
-- +goose Down
DROP TABLE relatedtest.items;
`)}}

// items is the other service's list of items: only what answers another's related conditions.
func items(pool *pgxpool.Pool) filter.Listing[struct{}] {
	return filter.Listing[struct{}]{
		Definition: func(context.Context) (filter.Definition, error) { return filter.Definition{Object: item}, nil },
		From:       "relatedtest.items",
		Table: fields.Table{Alias: "t", Object: item.Key, Index: "relatedtest", Columns: map[string]fields.Column{
			"level": {Name: "level"}, "note": {Name: "note_id"}, "created_at": {Name: "created_at"}}},
		Schema: "relatedtest",
		InTenant: func(ctx context.Context, fn func(pgx.Tx) error) error {
			t, ok := tenancy.FromContext(ctx)
			if !ok {
				return auth.ErrNoWorkspace
			}
			return database.InTenant(ctx, pool, t, fn)
		},
	}
}

// people are the members: alice and carol in acme, alice an admin and carol a member; dave in acme with a role of
// the workspace's own that sees notes but not items; bob an admin in globex.
type people map[uuid.UUID]auth.Membership

func (people) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if id, err := uuid.Parse(token); err == nil {
		return auth.Principal{User: id, Kind: credential.Session, CredentialID: id}, nil
	}
	return auth.Principal{}, auth.ErrNoCredential
}

func (p people) Membership(_ context.Context, user, workspace uuid.UUID) (auth.Membership, error) {
	m, ok := p[user]
	if !ok || m.Workspace != workspace {
		return auth.Membership{}, auth.ErrNoWorkspace
	}
	return m, nil
}

// related is the notes' list reaching items through the other service's client, with alice, carol and dave in acme
// and bob in globex.
type related struct {
	*lists
	carol, dave uuid.UUID
}

func newRelated(t *testing.T) *related {
	t.Helper()
	svc := example.New(nil)
	pool := databasetest.Open(t, sources(svc)...)
	itemsPool := databasetest.Open(t, recordaccess.Migrations("relatedtest"),
		migrate.Source{Schema: "relatedtest", FS: itemsMigrations})
	r := &related{lists: &lists{t: t, pool: pool, alice: uuid.NewV7(), bob: uuid.NewV7(),
		acme: databasetest.NewTenant(), glob: databasetest.NewTenant()}, carol: uuid.NewV7(), dave: uuid.NewV7()}
	edge := people{
		r.alice: {Workspace: r.acme, Role: auth.RoleAdmin},
		r.carol: {Workspace: r.acme, Role: auth.RoleMember},
		r.dave: {Workspace: r.acme, Role: auth.RoleMember, Grants: map[string]string{
			exampleclient.ReadNotes: "all", exampleclient.CreateNotes: "all"}},
		r.bob: {Workspace: r.glob, Role: auth.RoleAdmin},
	}
	keys := servicetoken.Ephemeral()
	internal := filter.ServeIDs(map[string]filter.IDs{item.Key: items(itemsPool).Answer})
	owners := map[string]filter.IDs{"relatedtest": filter.RemoteIDs(rpc.InProcess("relatedtest", internal, keys))}
	r.h = server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: edge, Workspaces: edge},
		example.New(pool).WithObjects(definitions{}, everyone{}).WithOwners(owners))
	return r
}

// bodies is the notes a QUERY of node lists, as user, by body, sorted.
func (r *related) bodies(user uuid.UUID, node string) ([]string, int, string) {
	r.t.Helper()
	rec := r.send(user, httpapiQuery, "/notes?limit=100", `{"filter": `+node+`}`)
	if rec.Code != http.StatusOK {
		return nil, rec.Code, rec.Body.String()
	}
	var notes []example.Note
	decode(r.t, rec, &notes)
	out := []string{}
	for _, n := range notes {
		out = append(out, n.Body)
	}
	slices.Sort(out)
	return out, rec.Code, ""
}

// family makes, in user's workspace, two parents and the notes under them: c1 and c4 under p-gold, c2 under p-plain,
// and c3 under none.
func (r *related) family(user uuid.UUID) map[string]example.Note {
	r.t.Helper()
	notes := map[string]example.Note{}
	notes["p-gold"] = r.create(user, "p-gold", `"code": "P-gold"`)
	notes["p-plain"] = r.create(user, "p-plain", `"code": "P-plain"`)
	for _, c := range []struct{ body, parent string }{{"c1", "p-gold"}, {"c2", "p-plain"}, {"c3", ""}, {"c4", "p-gold"}} {
		values := `"code": "` + c.body + `"`
		if c.parent != "" {
			values += `, "parent": {"object": "example.note", "id": "` + notes[c.parent].ID.String() + `"}`
		}
		notes[c.body] = r.create(user, c.body, values)
	}
	return notes
}

// Within the service: a path through a note's parent, and a has over the notes whose parent it is, each an EXISTS
// in the list's own transaction; by every door; never another workspace's.
func TestRelatedWithinAService(t *testing.T) {
	t.Parallel()
	r := newRelated(t)
	r.family(r.alice)
	r.family(r.bob)
	for _, c := range []struct {
		filter string
		want   []string
	}{
		{`{"field": "parent.code", "op": "eq", "value": "P-gold"}`, []string{"c1", "c4"}},
		// neq matches what has no parent, as it matches an empty value.
		{`{"field": "parent.code", "op": "neq", "value": "P-gold"}`, []string{"c2", "c3", "p-gold", "p-plain"}},
		{`{"field": "parent.code", "op": "not_in", "value": ["P-gold", "P-plain"]}`,
			[]string{"c3", "p-gold", "p-plain"}},
		{`{"has": {"object": "example.note", "via": "parent", "where": {"field": "code", "op": "eq", "value": "c1"}}}`,
			[]string{"p-gold"}},
		{`{"has": {"object": "example.note", "via": "parent"}}`, []string{"p-gold", "p-plain"}},
		{`{"has": {"object": "example.note", "via": "parent", "count": {"gte": 2}}}`, []string{"p-gold"}},
		{`{"not": {"has": {"object": "example.note", "via": "parent"}}}`, []string{"c1", "c2", "c3", "c4"}},
		{`{"and": [{"field": "parent.code", "op": "starts_with", "value": "P-"}, {"field": "code", "op": "in",
			"value": ["c1", "c2", "c3"]}]}`, []string{"c1", "c2"}},
	} {
		for _, user := range []uuid.UUID{r.alice, r.bob} {
			got, code, body := r.bodies(user, c.filter)
			if !slices.Equal(got, c.want) {
				t.Errorf("%s: %d %v %s, want %v", c.filter, code, got, body, c.want)
			}
		}
	}
	// The query string's shorthand reaches through a reference too.
	rec := r.send(r.alice, http.MethodGet, "/notes?parent.code=P-gold&count=true", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Total-Count") != "2" {
		t.Errorf("GET ?parent.code=P-gold: %d %s %v", rec.Code, rec.Body, rec.Header())
	}
}

// What a related condition refuses through the edge, each 422 at its place: a restricted field on the far side to a
// member who can't read it (an admin can), a second hop, more than three, and an object the caller can't see.
func TestRelatedRefusesThroughTheEdge(t *testing.T) {
	t.Parallel()
	r := newRelated(t)
	r.create(r.alice, "one", `"secret": "s3cret"`)
	for _, c := range []struct {
		user        uuid.UUID
		filter, key string
	}{
		{r.carol, `{"field": "parent.secret", "op": "eq", "value": "s3cret"}`, "filter/field"},
		{r.carol, `{"has": {"object": "example.note", "via": "parent", "where": {"field": "secret", "op": "eq",
			"value": "s3cret"}}}`, "filter/has/where/field"},
		{r.alice, `{"field": "parent.parent.code", "op": "eq", "value": "x"}`, "filter/field"},
		{r.alice, `{"has": {"object": "example.note", "via": "parent", "where": {"field": "parent.code",
			"op": "eq", "value": "x"}}}`, "filter/has/where/field"},
		{r.alice, `{"and": [{"field": "parent.code", "op": "eq", "value": "x"}, {"field": "parent.code",
			"op": "eq", "value": "y"}, {"field": "item.level", "op": "eq", "value": "z"},
			{"has": {"object": "example.note", "via": "parent"}}]}`, "filter"},
		{r.alice, `{"has": {"object": "example.note", "via": "code"}}`, "filter/has/via"},
		{r.alice, `{"has": {"object": "nothere.thing", "via": "note"}}`, "filter/has/object"},
		{r.dave, `{"has": {"object": "relatedtest.item", "via": "note"}}`, "filter/has/object"},
		{r.dave, `{"field": "item.level", "op": "eq", "value": "gold"}`, "filter/field"},
	} {
		rec := r.send(c.user, httpapiQuery, "/notes", `{"filter": `+c.filter+`}`)
		var e struct {
			Errors map[string][]string `json:"errors"`
		}
		decode(t, rec, &e)
		if rec.Code != http.StatusUnprocessableEntity || len(e.Errors[c.key]) == 0 {
			t.Errorf("%s: %d %s, want 422 at %s", c.filter, rec.Code, rec.Body, c.key)
		}
		if strings.Contains(rec.Body.String(), "s3cret") {
			t.Errorf("echoed the value: %s", rec.Body)
		}
	}
}

// addItems keeps items in tenant as the system would, each a level, the note it references (or none) and its owner.
func (r *related) addItems(tenant uuid.UUID, rows ...[3]any) {
	r.t.Helper()
	err := database.InTenant(access.AsSystem(r.t.Context()), r.pool, tenant, func(tx pgx.Tx) error {
		for _, row := range rows {
			if _, err := tx.Exec(r.t.Context(), `INSERT INTO relatedtest.items (level, note_id, owner_id)
				VALUES ($1, $2, $3)`, row[:]...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		r.t.Fatal(err)
	}
}

// itemID is the ID of tenant's item at level whose note is note, as its TypeID.
func (r *related) itemID(tenant uuid.UUID, level string, owner uuid.UUID) string {
	r.t.Helper()
	var id uuid.UUID
	err := database.InTenant(access.AsSystem(r.t.Context()), r.pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(r.t.Context(), `SELECT id FROM relatedtest.items WHERE level = $1 AND owner_id = $2
			ORDER BY id LIMIT 1`, level, owner).Scan(&id)
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return `{"object": "` + item.Key + `", "id": "` + typeidRec(id) + `"}`
}

// Through a client: a has over another service's items, and a path through a note's item, each answered by the
// items' owner as the caller, so only the items the caller reaches count (carol, a member, reaches her own; alice, an
// admin, all of them), never another workspace's.
func TestRelatedThroughAClient(t *testing.T) {
	t.Parallel()
	r := newRelated(t)
	notes := r.family(r.alice)
	theirs := r.family(r.bob)
	r.addItems(r.acme,
		[3]any{"gold", notes["c1"].ID.UUID(), r.alice}, [3]any{"gold", notes["c1"].ID.UUID(), r.carol},
		[3]any{"plain", notes["c2"].ID.UUID(), r.alice}, [3]any{"gold", notes["c3"].ID.UUID(), r.alice},
		[3]any{"silver", nil, r.alice})
	r.addItems(r.glob, [3]any{"gold", theirs["c2"].ID.UUID(), r.bob})
	// c2 references alice's first gold item, and c4 the silver one.
	r.update(r.alice, notes["c2"], `"item": `+r.itemID(r.acme, "gold", r.alice))
	r.update(r.alice, notes["c4"], `"item": `+r.itemID(r.acme, "silver", r.alice))
	gold := `{"has": {"object": "relatedtest.item", "via": "note", "where": {"field": "level", "op": "eq",
		"value": "gold"}}}`
	for _, c := range []struct {
		user   uuid.UUID
		filter string
		want   []string
	}{
		{r.alice, gold, []string{"c1", "c3"}},
		{r.carol, gold, []string{"c1"}},
		{r.bob, gold, []string{"c2"}},
		{r.alice, `{"has": {"object": "relatedtest.item", "via": "note", "count": {"gte": 2}}}`, []string{"c1"}},
		{r.carol, `{"has": {"object": "relatedtest.item", "via": "note", "count": {"gte": 2}}}`, []string{}},
		{r.alice, `{"has": {"object": "relatedtest.item", "via": "note", "where": {"field": "level", "op": "eq",
			"value": "plain"}}}`, []string{"c2"}},
		{r.alice, `{"field": "item.level", "op": "eq", "value": "gold"}`, []string{"c2"}},
		{r.alice, `{"field": "item.level", "op": "in", "value": ["gold", "silver"]}`, []string{"c2", "c4"}},
		{r.carol, `{"field": "item.level", "op": "eq", "value": "gold"}`, []string{}},
		{r.bob, `{"field": "item.level", "op": "eq", "value": "gold"}`, []string{}},
		{r.alice, `{"and": [` + gold + `, {"field": "parent.code", "op": "eq", "value": "P-gold"}]}`,
			[]string{"c1"}},
	} {
		got, code, body := r.bodies(c.user, c.filter)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s as %v: %d %v %s, want %v", c.filter, c.user, code, got, body, c.want)
		}
	}
	// The other service checks the condition against its own object too: a level it can't compare is its 422, where
	// the condition is.
	rec := r.send(r.alice, httpapiQuery, "/notes", `{"filter": {"has": {"object": "relatedtest.item", "via": "note",
		"where": {"field": "level", "op": "gt", "value": "x"}}}}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"filter/has/where/op"`) {
		t.Errorf("a condition the items can't take: %d %s", rec.Code, rec.Body)
	}
}

// Another service's answer holds at most 10,000 IDs: past it, the condition is 422, naming it.
func TestRelatedCap(t *testing.T) {
	t.Parallel()
	r := newRelated(t)
	r.create(r.alice, "one", "")
	err := database.InTenant(access.AsSystem(t.Context()), r.pool, r.acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO relatedtest.items (level, note_id)
			SELECT 'bulk', uuidv7() FROM generate_series(1, $1::int)`, filter.MaxRelatedIDs+1)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for level, want := range map[string]int{"bulk": http.StatusUnprocessableEntity, "none": http.StatusOK} {
		rec := r.send(r.alice, httpapiQuery, "/notes", `{"filter": {"and": [{"field": "code", "op": "eq",
			"value": "x"}, {"has": {"object": "relatedtest.item", "via": "note", "where": {"field": "level",
			"op": "eq", "value": "`+level+`"}}}]}}`)
		if rec.Code != want || (want != http.StatusOK && !strings.Contains(rec.Body.String(), `"filter/and/1/has"`)) {
			t.Errorf("%s: %d %.300s, want %d", level, rec.Code, rec.Body, want)
		}
	}
}

// update changes a note's custom values as user.
func (r *related) update(user uuid.UUID, n example.Note, values string) {
	r.t.Helper()
	rec := r.send(user, http.MethodPatch, "/notes/"+n.ID.String(), `{"custom_fields": {`+values+`}}`,
		"Content-Type", "application/merge-patch+json")
	if rec.Code != http.StatusOK {
		r.t.Fatalf("updating %s: %d %s", n.Body, rec.Code, rec.Body)
	}
}

// typeidRec is a record's ID as a reference to an item names it.
func typeidRec(id uuid.UUID) string { return typeid.Encode(fields.Records, id) }
