package webhooks_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/webhooks"
)

// memberAdded is tenants' event of someone joining workspace, as webhooks' subscription reads it.
func memberAdded(workspace, user uuid.UUID, version int) events.Event {
	return events.Event{ID: uuid.NewV7(), Type: tenantsclient.WorkspaceMemberAdded.Name, Version: version,
		Source: "tenants", Position: 42, Workspace: workspace, Actor: events.Actor{Kind: events.ActorSystem},
		Subject: "member/" + typeid.UserID(user).String(), SubjectID: user, SubjectVersion: 1,
		Subjects: map[string]uuid.UUID{"user_id": user}, OccurredAt: time.Now().UTC().Truncate(time.Second),
		RequestID: "req-1", Data: jsontext.Value(`{"user_id":"` + typeid.UserID(user).String() +
			`","role":"member","via":"invitation"}`)}
}

// apply applies e as webhooks' subscription does: in its workspace's transaction.
func (a *api) apply(e events.Event) {
	a.t.Helper()
	if err := database.InTenant(a.t.Context(), a.pool, e.Workspace, func(tx pgx.Tx) error {
		return a.svc.DeliverEvent(a.t.Context(), tx, e)
	}); err != nil {
		a.t.Fatal(err)
	}
}

// ofType is the deliveries of this type, from a webhook's.
func ofType(ds []webhooks.Delivery, eventType string) []webhooks.Delivery {
	return slices.DeleteFunc(slices.Clone(ds), func(d webhooks.Delivery) bool { return d.EventType != eventType })
}

// A workspace's event is delivered, once however often it's applied, to each of its active webhooks subscribed to
// its type, and to no other workspace's: signed and sent like any delivery, its body the envelope less what's the
// platform's own.
func TestEventsAreDeliveredToTheWebhooksSubscribed(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	added := tenantsclient.WorkspaceMemberAdded.Name
	subscribed := a.create(ws, `{"url":"https://hooks.example.com/added","event_types":["`+added+`"]}`)
	elsewhere := a.create(ws, `{"url":"https://hooks.example.com/removed","event_types":["`+
		tenantsclient.WorkspaceMemberRemoved.Name+`"]}`)
	off := a.create(ws, `{"url":"https://hooks.example.com/off","active":false,"event_types":["`+added+`"]}`)
	theirs := a.create(other, `{"url":"https://hooks.example.com/theirs","event_types":["`+added+`"]}`)
	a.send() // the pings

	person := uuid.NewV7()
	e := memberAdded(ws, person, 1)
	a.apply(e)
	a.apply(e) // a replay: nothing more
	got := ofType(a.deliveries(ws, subscribed.ID.String()), added)
	if len(got) != 1 {
		t.Fatalf("the subscribed webhook has %d deliveries of the event, want 1", len(got))
	}
	for name, w := range map[string]created{"another type's": elsewhere, "an inactive": off} {
		if n := len(ofType(a.deliveries(ws, w.ID.String()), added)); n != 0 {
			t.Errorf("%s webhook has %d deliveries of the event", name, n)
		}
	}
	if n := len(ofType(a.deliveries(other, theirs.ID.String()), added)); n != 0 {
		t.Errorf("another workspace's webhook has %d deliveries of the event", n)
	}

	if n := a.send(); n != 1 {
		t.Fatalf("sent %d, want the one delivery", n)
	}
	reqs := a.recv.requests()
	last := reqs[len(reqs)-1]
	if last.url != "https://hooks.example.com/added" || last.header.Get("webhook-id") == "" ||
		last.header.Get("webhook-signature") == "" {
		t.Errorf("sent to %s with %v, want the subscribed webhook, signed", last.url, last.header)
	}
	var body map[string]jsontext.Value
	if err := json.Unmarshal(last.body, &body); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"id", "type", "version", "timestamp", "occurred_at", "workspace_id", "actor",
		"subject", "subject_version", "subjects", "data"} {
		if _, ok := body[field]; !ok {
			t.Errorf("the body has no %s: %s", field, last.body)
		}
	}
	for _, field := range []string{"position", "source", "request_id", "traceparent"} {
		if _, ok := body[field]; ok {
			t.Errorf("the body has the platform's %s: %s", field, last.body)
		}
	}
	if string(body["type"]) != `"`+added+`"` || string(body["id"]) != `"`+typeid.EventID(e.ID).String()+`"` ||
		string(body["workspace_id"]) != `"`+typeid.WorkspaceID(ws).String()+`"` {
		t.Errorf("the body %s, want the event's type, ID and workspace", last.body)
	}
}

// Webhooks lists every public type its producers declare, with its scope, and a webhook may subscribe to them; an
// internal type isn't listed, and can't be subscribed to.
func TestTheCatalogListsTheProducersPublicTypes(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	rec := a.do(ws, auth.RoleMember, http.MethodGet, "/webhook-event-types?limit=100", "")
	var types []webhooks.EventTypeOut
	decode(t, rec, &types)
	byName := map[string]webhooks.EventTypeOut{}
	for _, et := range types {
		byName[et.Name] = et
	}
	for _, d := range tenantsclient.EventTypes() {
		et, listed := byName[d.Name]
		switch {
		case d.Visibility == events.Public && (!listed || et.Scope != d.Scope || et.Description == ""):
			t.Errorf("%s listed %v as %+v, want it with its scope %q", d.Name, listed, et, d.Scope)
		case d.Visibility == events.Internal && listed:
			t.Errorf("internal %s is listed", d.Name)
		}
	}
	if _, ok := byName[webhooks.Ping]; !ok {
		t.Error("the ping isn't listed")
	}
	rec = a.do(ws, auth.RoleAdmin, http.MethodPost, "/webhooks",
		`{"url":"https://hooks.example.com/a","event_types":["`+tenantsclient.WorkspaceCreated.Name+`"]}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("subscribing to an internal type: %d %s, want 422", rec.Code, rec.Body)
	}
}

// An event in an older version than its type's newest, recorded beside it while a producer moves to the new one, is
// sent to no one: a webhook subscribes to the name, and is sent the newest.
func TestOnlyTheNewestVersionIsDelivered(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	newer := tenantsclient.WorkspaceMemberAdded.Declared()
	newer.Version = 2
	a.svc.WithProducers(webhooks.Producer{Types: append(tenantsclient.EventTypes(), newer)})
	added := tenantsclient.WorkspaceMemberAdded.Name
	w := a.create(ws, `{"url":"https://hooks.example.com/added","event_types":["`+added+`"]}`)
	person := uuid.NewV7()
	a.apply(memberAdded(ws, person, 1))
	a.apply(memberAdded(ws, person, 2))
	got := ofType(a.deliveries(ws, w.ID.String()), added)
	if len(got) != 1 {
		t.Fatalf("%d deliveries, want the newest version's alone", len(got))
	}
}
