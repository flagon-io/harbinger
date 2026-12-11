package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/automation"
)

// A workflow through the composed platform: tasks' task.created reaches automation through tasks' client, and the
// run's actions tag the task's customer, through records' client, and make a follow-up task on it, through tasks'
// client, each once however often it's tried. Another workspace's tasks start nothing.
func TestWorkflowTagsAndMakesTasks(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	home, other := workspace("Home"), workspace("Other")
	people := a.seedPeople(t, map[string][]seed.Membership{
		"Owner": {{Workspace: home, Role: auth.RoleOwner}}, "Stranger": {{Workspace: other, Role: auth.RoleOwner}}})
	owner, stranger := people["Owner"].Token, people["Stranger"].Token
	customers := sampleCustomers(1)
	for _, ws := range []seed.Workspace{home, other} {
		if err := seed.Run(t.Context(), "test", seed.Missing, nil, a.p.contacts.Seeder(ws, customers),
			a.p.customers.Seeder(ws, customers)); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}
	a.p.automation.WithWorkspaces(home.ID.UUID(), other.ID.UUID())
	ws, theirs := "/workspaces/"+home.ID.String(), "/workspaces/"+other.ID.String()
	record := "/objects/customers.customer/records/" + customers[0].ID.String()

	var tag struct {
		ID string `json:"id"`
	}
	rec := a.do(owner, http.MethodPost, ws+"/tags", `{"name":"Gate","color":"amber"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("making a tag: %d %s", rec.Code, rec.Body)
	}
	decodeJSON(t, rec, &tag)
	var actions []automation.ActionType
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/automation-actions", ""), &actions)
	if len(actions) != 5 {
		t.Errorf("the actions offered: %+v", actions)
	}
	for path, body := range map[string]string{
		"/message-senders": `{"channel":"email","name":"Home","address":"hello@home.example",
			"purposes":["informational"]}`,
		"/message-templates": `{"key":"gate_report","name":"Gate report","purpose":"informational",
			"email_subject":"About {{ title }}","email_body":"We're on it: {{ title }}."}`,
	} {
		if rec := a.do(owner, http.MethodPost, ws+path, body); rec.Code != http.StatusCreated {
			t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
		}
	}
	rec = a.do(owner, http.MethodPost, ws+"/workflows", `{"name":"Gate trouble",
		"trigger":{"kind":"event","event_types":["task.created"]},
		"conditions":[{"field":"data.title","op":"contains","value":"gate"}],
		"actions":[
		  {"type":"add_tag","input":{"tag_id":"`+tag.ID+`","record_object":"{{ data.record.object }}","record_id":"{{ data.record.id }}"}},
		  {"type":"create_task","input":{"title":"Check back with them","description":"About: {{ data.title }}","due_in_days":"2","record_object":"{{ data.record.object }}","record_id":"{{ data.record.id }}"}},
		  {"type":"send_message","input":{"channel":"email","template":"gate_report","to":"office@home.example","variables":"title={{ data.title }}"}}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("making the workflow: %d %s", rec.Code, rec.Body)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{}, 2)
	go func() { _ = a.p.tasks.EventLog().Run(ctx); done <- struct{}{} }()
	go func() { _ = a.p.automation.EventFollower().Run(ctx); done <- struct{}{} }()
	defer func() {
		cancel()
		<-done
		<-done
	}()

	for _, w := range []struct{ token, path string }{{owner, ws}, {stranger, theirs}} {
		if rec := a.do(w.token, http.MethodPost, w.path+record+"/tasks", `{"title":"Fix the gate"}`); rec.Code !=
			http.StatusCreated {
			t.Fatalf("a task on the customer: %d %s", rec.Code, rec.Body)
		}
	}
	// A subscription waits up to its claim interval for another test's follower to let go of it.
	var runs []automation.Run
	deadline := time.Now().Add(30 * time.Second)
	for len(runs) == 0 || runs[0].Status != "succeeded" {
		if time.Now().After(deadline) {
			t.Fatalf("the workflow never ran to the end: %+v", runs)
		}
		if _, err := a.p.automation.RunDue(t.Context(), 10); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
		decodeJSON(t, a.do(owner, http.MethodGet, ws+"/workflow-runs", ""), &runs)
	}
	var run automation.RunDetail
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/workflow-runs/"+runs[0].ID.String(), ""), &run)
	if len(run.Steps) != 3 || run.Steps[0].Status != "succeeded" || run.Steps[1].Status != "succeeded" ||
		run.Steps[2].Status != "succeeded" || !strings.Contains(string(run.Steps[1].Output), "task_") ||
		!strings.Contains(string(run.Steps[2].Output), "outmsg_") {
		t.Errorf("the run: %+v", run)
	}
	var messages []struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/messages", ""), &messages)
	if len(messages) != 1 || messages[0].Subject != "About Fix the gate" {
		t.Errorf("the messages: %+v", messages)
	}

	var tags []struct {
		Name string `json:"name"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+record+"/tags", ""), &tags)
	if len(tags) != 1 || tags[0].Name != "Gate" {
		t.Errorf("the customer's tags: %+v", tags)
	}
	var tasks []struct {
		Title     string  `json:"title"`
		DueOn     *string `json:"due_on"`
		CreatedBy *string `json:"created_by"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+record+"/tasks", ""), &tasks)
	var followUps int
	for _, task := range tasks {
		if task.Title == "Check back with them" {
			followUps++
			if task.DueOn == nil || task.CreatedBy != nil {
				t.Errorf("the follow-up: %+v", task)
			}
		}
	}
	if followUps != 1 || len(tasks) != 2 {
		t.Errorf("the customer's tasks: %+v", tasks)
	}
	// The follow-up made its own task.created, which the condition passed over: one run, not a loop.
	time.Sleep(500 * time.Millisecond)
	if _, err := a.p.automation.RunDue(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/workflow-runs", ""), &runs)
	if len(runs) != 1 {
		t.Errorf("runs: %+v", runs)
	}
	decodeJSON(t, a.do(stranger, http.MethodGet, theirs+"/workflow-runs", ""), &runs)
	if len(runs) != 0 {
		t.Errorf("another workspace's runs: %+v", runs)
	}
	decodeJSON(t, a.do(stranger, http.MethodGet, theirs+record+"/tags", ""), &tags)
	if len(tags) != 0 {
		t.Errorf("another workspace's customer's tags: %+v", tags)
	}
}
