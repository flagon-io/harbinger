package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/services/exports"
)

// recordKinds are the records' kinds, each part's, in the archive's order: contacts, then the customers and deals that
// name them.
var recordKinds = [][2]string{{"contacts", "contacts"}, {"customers", "customers"}, {"customers", "places"},
	{"customers", "roles"}, {"sales", "pipelines"}, {"sales", "deals"}}

// created posts body to path as token and answers the record's ID, failing the test unless it's made.
func (a *platformAPI) created(token, path, body string) string {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, path, body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
	}
	var made struct {
		ID string `json:"id"`
	}
	decodeJSON(a.t, rec, &made)
	return made.ID
}

// A workspace's records come through an export and an import whole: its contacts, its customers with their places
// and roles, its pipelines and deals, each keeping its ID, so every record that names another names it still. The
// check says what would happen and writes nothing; exported again, the new workspace holds every row as the first
// did, less what each kind makes afresh. Importing again changes nothing, a record changed since is brought back to
// the archive's, undoing puts the workspace back, and a third workspace sees none of it.
func TestWorkspaceImportOfRecords(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, initech, globex := workspace("Acme"), workspace("Initech"), workspace("Globex")
	a.p.exports.WithBucket(storagetest.Open(t)).WithWorkspaces(acme.ID.UUID(), initech.ID.UUID(), globex.ID.UUID())
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}, {Workspace: initech, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	// Sales answers only where Pipeline is installed: Harbinger's apps are published, as harbinger migrate does, rather
	// than left to whichever test happened to publish them first, then Alice installs it in both her workspaces.
	if err := a.p.apps.Publish(t.Context(), databasetest.Open(t, sources()...)); err != nil {
		t.Fatalf("publishing Harbinger's apps: %v", err)
	}
	owner := []seed.Account{{ID: ps["Alice"].ID, Memberships: []seed.Membership{
		{Workspace: acme, Role: auth.RoleOwner}, {Workspace: initech, Role: auth.RoleOwner}}}}
	if err := a.p.apps.Installs([]seed.Install{{Workspace: acme, Slug: "pipeline"}, {Workspace: initech,
		Slug: "pipeline"}}).Seed(t.Context(), seed.Missing, owner); err != nil {
		t.Fatalf("installing Pipeline: %v", err)
	}
	alice := ps["Alice"].Token
	acmePath, initechPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+initech.ID.String()

	// The person is made before her organization, so the export's order, not the records', puts it first.
	maya := a.created(alice, acmePath+"/contacts", `{"kind":"person","name":"Maya Okafor","title":"Operations lead",`+
		`"emails":[{"address":"maya@brightwater.example","label":"work"}],"phones":[{"number":"+14155550123"}]}`)
	org := a.created(alice, acmePath+"/contacts", `{"kind":"organization","name":"Brightwater Dental",`+
		`"website":"https://brightwater.example"}`)
	if rec := a.do(alice, http.MethodPatch, acmePath+"/contacts/"+maya, `{"organization_id":"`+org+`"}`); rec.Code !=
		http.StatusOK {
		t.Fatalf("putting Maya in Brightwater: %d %s", rec.Code, rec.Body)
	}
	customer := a.created(alice, acmePath+"/customers", `{"contact_id":"`+org+`","currency":"USD"}`)
	a.created(alice, acmePath+"/customers/"+customer+"/places", `{"label":"Main office","address":{"country":"US",`+
		`"lines":["1550 Market St","Suite 200"],"locality":"Denver","region":"CO","postal_code":"80202"},`+
		`"notes":"Ring at the side door."}`)
	a.created(alice, acmePath+"/customers/"+customer+"/roles", `{"contact_id":"`+maya+`","role":"billing"}`)
	pipeline := a.created(alice, acmePath+"/pipelines", `{"name":"Refits","stages":[{"key":"lead","label":"Lead",`+
		`"category":"open"},{"key":"quoted","label":"Quoted","category":"open"},{"key":"won","label":"Won",`+
		`"category":"won"}]}`)
	deal := a.created(alice, acmePath+"/deals", `{"name":"Clinic refit","pipeline_id":"`+pipeline+`","stage":"quoted",`+
		`"value":{"amount":1250000,"currency":"USD"},"expected_close_on":"2027-01-15","customer_id":"`+customer+
		`","contact_ids":["`+maya+`"],"description":"Before the spring rush."}`)
	archive := a.exportArchive(alice, acme)
	for _, kind := range recordKinds {
		if got := rows(t, archive, kind[0], kind[1]); len(got) == 0 {
			t.Fatalf("%s/%s in Acme's export: none", kind[0], kind[1])
		}
	}
	if got := rows(t, archive, "contacts", "contacts"); got[0]["kind"] != "organization" {
		t.Errorf("Acme's contacts: %v, want the organization first", got)
	}

	// The check says what would happen, and writes nothing: each record would be made, keeping its ID.
	i := a.startImport(alice, initech, archive)
	i = a.importStep(alice, initech, i, "checks")
	expect := func(i exports.Import, part, kind string, create, update, unchanged int64) {
		t.Helper()
		k := kindOf(i, part, kind)
		if !k.Imported || k.Create != create || k.Update != update || k.Unchanged != unchanged || k.Skip != 0 ||
			k.Invalid != 0 {
			t.Errorf("%s/%s in the %s: %+v", part, kind, *i.Phase, k)
		}
	}
	expect(i, "contacts", "contacts", 2, 0, 0)
	for _, kind := range recordKinds[1:] {
		expect(i, kind[0], kind[1], 1, 0, 0)
	}
	if rec := a.do(alice, http.MethodGet, initechPath+"/contacts/"+maya, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("Maya in Initech after the check: %d, want 404", rec.Code)
	}

	// Applied, every record is made, by its ID, and names what it named.
	i = a.importStep(alice, initech, i, "applications")
	if i.State != "applied" {
		t.Fatalf("applied: %+v", i)
	}
	rec := a.do(alice, http.MethodGet, initechPath+"/deals/"+deal, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"customer_id":"`+customer+`"`) ||
		!strings.Contains(rec.Body.String(), `"contact_ids":["`+maya+`"]`) {
		t.Errorf("Initech's deal: %d %s, want Acme's, by its ID, naming its customer and Maya", rec.Code, rec.Body)
	}
	again := a.exportArchive(alice, initech)
	for _, kind := range recordKinds {
		was, now := rows(t, archive, kind[0], kind[1]), rows(t, again, kind[0], kind[1])
		if !equalJSON(t, was, now) {
			t.Errorf("%s/%s round-tripped: %v, want %v", kind[0], kind[1], now, was)
		}
	}

	// The same archive again changes nothing; a record changed since is brought back to the archive's.
	if rec := a.do(alice, http.MethodPatch, initechPath+"/contacts/"+maya, `{"name":"Maya Okafor-Reyes"}`); rec.Code !=
		http.StatusOK {
		t.Fatalf("renaming Initech's Maya: %d %s", rec.Code, rec.Body)
	}
	second := a.startImport(alice, initech, archive)
	second = a.importStep(alice, initech, second, "checks")
	expect(second, "contacts", "contacts", 0, 1, 1)
	for _, kind := range recordKinds[1:] {
		expect(second, kind[0], kind[1], 0, 0, 1)
	}
	var results []exports.ImportResult
	decodeJSON(t, a.do(alice, http.MethodGet, initechPath+"/imports/"+second.ID.String()+"/results", ""), &results)
	if len(results) != 1 || results[0].SourceID != maya || string(results[0].Diff["name"].To) != `"Maya Okafor"` {
		t.Errorf("the second check's results: %+v, want Maya's name back", results)
	}
	if rec := a.do(alice, http.MethodDelete, initechPath+"/imports/"+second.ID.String(), ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("discarding: %d %s", rec.Code, rec.Body)
	}

	// Another workspace sees none of it.
	if rec := a.do(ps["Bob"].Token, http.MethodGet, "/workspaces/"+globex.ID.String()+"/contacts/"+maya, ""); rec.Code !=
		http.StatusNotFound {
		t.Errorf("Maya through Globex: %d, want 404", rec.Code)
	}

	// Undone, the workspace is as it was, and Acme's records are untouched.
	i = a.importStep(alice, initech, i, "undos")
	if i.State != "undone" {
		t.Fatalf("undone: %+v", i)
	}
	after := a.exportArchive(alice, initech)
	for _, kind := range recordKinds {
		if got := rows(t, after, kind[0], kind[1]); len(got) != 0 {
			t.Errorf("Initech's %s/%s after undoing: %v, want none", kind[0], kind[1], got)
		}
	}
	acmeNow := a.exportArchive(alice, acme)
	for _, kind := range recordKinds {
		if !equalJSON(t, rows(t, archive, kind[0], kind[1]), rows(t, acmeNow, kind[0], kind[1])) {
			t.Errorf("Acme's %s/%s changed", kind[0], kind[1])
		}
	}
}
