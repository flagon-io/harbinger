package main

import (
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
)

// A record's life on a real customer, through the composed platform: records, tasks and activity each ask the
// customers service, through its client, whether the record is there and what it's called. Another workspace sees
// none of it.
func TestRecordLifeOnACustomer(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	home, other := workspace("Home"), workspace("Other")
	people := a.seedPeople(t, map[string][]seed.Membership{
		"Owner": {{Workspace: home, Role: auth.RoleOwner}}, "Stranger": {{Workspace: other, Role: auth.RoleOwner}}})
	owner, stranger := people["Owner"].Token, people["Stranger"].Token
	customers := sampleCustomers(1)
	if err := seed.Run(t.Context(), "test", seed.Missing, nil, a.p.contacts.Seeder(home, customers),
		a.p.customers.Seeder(home, customers)); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	ws := "/workspaces/" + home.ID.String()
	record := ws + "/objects/customers.customer/records/" + customers[0].ID.String()

	var tag struct {
		ID string `json:"id"`
	}
	rec := a.do(owner, http.MethodPost, ws+"/tags", `{"name":"Dog on site","color":"amber"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("making a tag: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &tag)
	if rec := a.do(owner, http.MethodPut, record+"/tags/"+tag.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("tagging the customer: %d %s", rec.Code, rec.Body)
	}
	var tags []struct {
		Name string `json:"name"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, record+"/tags", ""), &tags)
	if len(tags) != 1 || tags[0].Name != "Dog on site" {
		t.Errorf("the customer's tags: %+v", tags)
	}

	var task struct {
		Record struct {
			Name string `json:"name"`
		} `json:"record"`
	}
	rec = a.do(owner, http.MethodPost, record+"/tasks", `{"title":"Call about the gate","assignee_id":"`+
		people["Owner"].ID.String()+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a task on the customer: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &task)
	if task.Record.Name != customers[0].Name {
		t.Errorf("the task's record: %+v, want %s", task.Record, customers[0].Name)
	}

	if rec := a.do(owner, http.MethodPost, record+"/comments", `{"body":"Gate code is 4412."}`); rec.Code !=
		http.StatusCreated {
		t.Fatalf("commenting on the customer: %d %s", rec.Code, rec.Body)
	}
	var timeline []struct {
		Kind string `json:"kind"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, record+"/timeline-entries?kind=comments", ""), &timeline)
	if len(timeline) != 1 || timeline[0].Kind != "comment" {
		t.Errorf("the timeline: %+v", timeline)
	}

	// A customer that isn't there is 404; so is this one, to another workspace.
	missing := ws + "/objects/customers.customer/records/" + sampleCustomers(1)[0].ID.String()
	if rec := a.do(owner, http.MethodGet, missing+"/comments", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a customer that isn't there: %d", rec.Code)
	}
	theirs := "/workspaces/" + other.ID.String() + "/objects/customers.customer/records/" + customers[0].ID.String()
	for _, path := range []string{"/tags", "/tasks", "/comments", "/timeline-entries"} {
		if rec := a.do(stranger, http.MethodGet, theirs+path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("another workspace's customer's %s: %d", path, rec.Code)
		}
	}
}
