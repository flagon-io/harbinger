package main

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	workflowsservice "github.com/flagon-io/harbinger/services/workflows"
)

// A workflow through the composed platform: tasks' task.created reaches workflows through tasks' client, and the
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
	a.p.workflows.WithWorkspaces(home.ID.UUID(), other.ID.UUID())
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
	var actions []workflowsservice.ActionType
	decodeJSON(t, a.do(owner, http.MethodGet, ws+"/workflow-actions", ""), &actions)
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
	done := make(chan struct{}, 3)
	go func() { _ = a.p.tasks.EventLog().Run(ctx); done <- struct{}{} }()
	go func() { _ = a.p.workflows.EventFollower().Run(ctx); done <- struct{}{} }()
	go func() { _ = a.p.activity.EventFollower().Run(ctx); done <- struct{}{} }()
	defer func() {
		cancel()
		<-done
		<-done
		<-done
	}()
	waitForCursors(t, a.p.pools.of("workflows"), "workflows", a.p.workflows.EventFollower().Subscriptions()...)
	waitForCursors(t, a.p.pools.of("activity"), "activity", a.p.activity.EventFollower().Subscriptions()...)

	for _, w := range []struct{ token, path string }{{owner, ws}, {stranger, theirs}} {
		if rec := a.do(w.token, http.MethodPost, w.path+record+"/tasks", `{"title":"Fix the gate"}`); rec.Code !=
			http.StatusCreated {
			t.Fatalf("a task on the customer: %d %s", rec.Code, rec.Body)
		}
	}
	// A subscription waits up to its claim interval for another test's follower to let go of it.
	var runs []workflowsservice.Run
	deadline := time.Now().Add(30 * time.Second)
	for len(runs) == 0 || runs[0].Status != "succeeded" {
		if time.Now().After(deadline) {
			workflowDiagnosis(t)
			t.Fatalf("the workflow never ran to the end: %+v", runs)
		}
		if _, err := a.p.workflows.RunDue(t.Context(), 10); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
		decodeJSON(t, a.do(owner, http.MethodGet, ws+"/workflow-runs", ""), &runs)
	}
	var run workflowsservice.RunDetail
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
	// The follow-up is the workflow's, not its owner's: on the customer's timeline, the workflow made it, in its run,
	// on behalf of its owner.
	var timeline []struct {
		ActorID  *string `json:"actor_id"`
		Workflow *struct {
			ID      string `json:"id"`
			RunID   string `json:"run_id"`
			OwnerID string `json:"owner_id"`
		} `json:"workflow"`
		Entry *struct {
			Data struct {
				Title string `json:"title"`
			} `json:"data"`
		} `json:"entry"`
	}
	deadline = time.Now().Add(30 * time.Second)
	for {
		decodeJSON(t, a.do(owner, http.MethodGet, ws+record+"/timeline-entries?kind=entries", ""), &timeline)
		if len(timeline) == 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var byWorkflow int
	for _, item := range timeline {
		switch {
		case item.Entry == nil:
		case item.Entry.Data.Title == "Check back with them":
			byWorkflow++
			if item.ActorID != nil || item.Workflow == nil || item.Workflow.ID != runs[0].WorkflowID.String() ||
				item.Workflow.RunID != runs[0].ID.String() || item.Workflow.OwnerID != people["Owner"].ID.String() {
				t.Errorf("the workflow's entry: %+v %+v", item.ActorID, item.Workflow)
			}
		case item.Workflow != nil || item.ActorID == nil || *item.ActorID != people["Owner"].ID.String():
			t.Errorf("the owner's entry: %+v %+v", item.ActorID, item.Workflow)
		}
	}
	if byWorkflow != 1 {
		t.Errorf("the timeline: %+v", timeline)
	}
	// The follow-up made its own task.created, which the workflow doesn't follow, as it follows no workflow's
	// changes: one run, not a loop.
	time.Sleep(500 * time.Millisecond)
	if _, err := a.p.workflows.RunDue(t.Context(), 10); err != nil {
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

// A workflow acts with no more than its owner's role, asked each time it acts, and one whose changes would start
// itself again is stopped, the stopped run kept to say why. Two workflows, through the composed platform: one, an
// admin's, that follows workflows' changes and makes a task about each task, which would start it again for ever; and
// one, another admin's, that makes a task too. With the first admin a member now, the first acts as a member; with the
// second admin gone, the second never acts: paused when the leaving reaches it (owner_left), or, if a task reached it
// first, its run failing for want of an owner.
func TestWorkflowLoopsAndOwners(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	home, other := workspace("Home"), workspace("Other")
	people := a.seedPeople(t, map[string][]seed.Membership{
		"Owner": {{Workspace: home, Role: auth.RoleOwner}}, "Admin": {{Workspace: home, Role: auth.RoleAdmin}},
		"Leaver": {{Workspace: home, Role: auth.RoleAdmin}}, "Stranger": {{Workspace: other, Role: auth.RoleOwner}}})
	owner, admin, leaver := people["Owner"].Token, people["Admin"].Token, people["Leaver"].Token
	customers := sampleCustomers(1)
	if err := seed.Run(t.Context(), "test", seed.Missing, nil, a.p.contacts.Seeder(home, customers),
		a.p.customers.Seeder(home, customers)); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	a.p.workflows.WithWorkspaces(home.ID.UUID(), other.ID.UUID())
	ws := "/workspaces/" + home.ID.String()
	record := "/objects/customers.customer/records/" + customers[0].ID.String()

	workflow := func(token, name, word string, follow bool) string {
		t.Helper()
		rec := a.do(token, http.MethodPost, ws+"/workflows", `{"name":"`+name+`",
			"trigger":{"kind":"event","event_types":["task.created"],"from_workflows":`+strconv.FormatBool(follow)+`},
			"conditions":[{"field":"data.title","op":"contains","value":"`+word+`"}],
			"actions":[{"type":"create_task","input":{"title":"Again: {{ data.title }}",
			  "record_object":"{{ data.record.object }}","record_id":"{{ data.record.id }}"}}]}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("making %s: %d %s", name, rec.Code, rec.Body)
		}
		var w struct {
			ID      string `json:"id"`
			OwnerID string `json:"owner_id"`
		}
		decodeJSON(t, rec, &w)
		if w.OwnerID == "" {
			t.Errorf("%s's owner: %+v", name, w)
		}
		return w.ID
	}
	loop := workflow(admin, "Loop", "fence", true)
	gone := workflow(leaver, "Gone", "shed", false)
	if rec := a.do(owner, http.MethodPatch, ws+"/members/"+people["Admin"].ID.String(), `{"role":"member"}`); rec.Code !=
		http.StatusOK {
		t.Fatalf("making the admin a member: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(owner, http.MethodDelete, ws+"/members/"+people["Leaver"].ID.String(), ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("removing the leaver: %d %s", rec.Code, rec.Body)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{}, 2)
	go func() { _ = a.p.tasks.EventLog().Run(ctx); done <- struct{}{} }()
	go func() { _ = a.p.workflows.EventFollower().Run(ctx); done <- struct{}{} }()
	defer func() {
		cancel()
		<-done
		<-done
	}()
	waitForCursors(t, a.p.pools.of("workflows"), "workflows", a.p.workflows.EventFollower().Subscriptions()...)
	for _, title := range []string{"Mend the fence", "Paint the shed"} {
		if rec := a.do(owner, http.MethodPost, ws+record+"/tasks", `{"title":"`+title+`"}`); rec.Code !=
			http.StatusCreated {
			t.Fatalf("a task on the customer: %d %s", rec.Code, rec.Body)
		}
	}

	// Loop runs once, as a member, and its own task starts it again only to be stopped; Gone never acts, its owner
	// gone: paused, or its run failed.
	pausedForOwner := func() bool {
		var w struct {
			Status       string  `json:"status"`
			PausedReason *string `json:"paused_reason"`
		}
		decodeJSON(t, a.do(owner, http.MethodGet, ws+"/workflows/"+gone, ""), &w)
		return w.Status == "paused" && w.PausedReason != nil && *w.PausedReason == "owner_left"
	}
	goneSettled := func(runs []workflowsservice.Run) bool {
		return len(runs) >= 1 && finished(runs) || len(runs) == 0 && pausedForOwner()
	}
	byWorkflow := map[string][]workflowsservice.Run{}
	deadline := time.Now().Add(30 * time.Second)
	for len(byWorkflow[loop]) < 2 || !finished(byWorkflow[loop]) || !goneSettled(byWorkflow[gone]) {
		if time.Now().After(deadline) {
			workflowDiagnosis(t, loop, gone)
			t.Fatalf("the runs never finished: %+v", byWorkflow)
		}
		if _, err := a.p.workflows.RunDue(t.Context(), 10); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
		var runs []workflowsservice.Run
		decodeJSON(t, a.do(owner, http.MethodGet, ws+"/workflow-runs", ""), &runs)
		byWorkflow = map[string][]workflowsservice.Run{}
		for _, r := range runs {
			byWorkflow[r.WorkflowID.String()] = append(byWorkflow[r.WorkflowID.String()], r)
		}
	}
	var statuses []string
	for _, r := range byWorkflow[loop] {
		statuses = append(statuses, r.Status)
		if r.Status == "stopped" && (len(r.CausedBy) != 1 || r.CausedBy[0].String() != loop ||
			!strings.Contains(r.Error, "loop")) {
			t.Errorf("the stopped run: %+v", r)
		}
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []string{"stopped", "succeeded"}) {
		t.Errorf("Loop's runs: %+v", byWorkflow[loop])
	}
	switch r := byWorkflow[gone]; {
	case len(r) == 0 && pausedForOwner():
	case len(r) == 1 && r[0].Status == "failed" && strings.Contains(r[0].Error, "owner"):
	default:
		t.Errorf("Gone's runs: %+v", r)
	}
	var tasks []struct {
		Title string `json:"title"`
	}
	decodeJSON(t, a.do(owner, http.MethodGet, ws+record+"/tasks", ""), &tasks)
	if len(tasks) != 3 {
		t.Errorf("the customer's tasks: %+v", tasks)
	}
}

// finished says whether every run of runs is done with.
func finished(runs []workflowsservice.Run) bool {
	for _, r := range runs {
		if r.Status != "succeeded" && r.Status != "failed" && r.Status != "stopped" {
			return false
		}
	}
	return true
}

// workflowDiagnosis logs, for runs that never finished, where workflows got to: its subscriptions to each producer,
// then each of workflows, its triggers and its runs. It reads as a superuser, past every policy.
func workflowDiagnosis(t *testing.T, workflows ...string) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	db, err := pgx.Connect(ctx, databasetest.SuperuserURL())
	if err != nil {
		t.Logf("connecting as a superuser: %v", err)
		return
	}
	defer func() { _ = db.Close(ctx) }()
	show := func(what, query string, args ...any) {
		rows, err := db.Query(ctx, query, args...)
		if err == nil {
			var found []map[string]any
			if found, err = pgx.CollectRows(rows, pgx.RowToMap); err == nil {
				t.Logf("%s: %v", what, found)
				return
			}
		}
		t.Logf("%s: %v", what, err)
	}
	show("tasks' log", `SELECT (SELECT position FROM tasks.event_head) AS head,
		(SELECT count(*) FROM tasks.event_outbox) AS unrelayed`)
	show("tenants' log", `SELECT (SELECT position FROM tenants.event_head) AS head,
		(SELECT count(*) FROM tenants.event_outbox) AS unrelayed`)
	show("subscriptions", `SELECT name, position, state, leased_by, leased_until - now() AS lease_left
		FROM workflows.event_subscriptions WHERE name IN ('workflows.triggers.tasks', 'workflows.triggers.tenants')`)
	show("dead letters", `SELECT subscription, error, parked_at FROM workflows.event_dead_letters`)
	for _, w := range workflows {
		id, err := typeid.Parse[typeid.WorkflowID](w)
		if err != nil {
			t.Logf("%s: %v", w, err)
			continue
		}
		show(w, `SELECT status, paused_reason, deleted_at, version, updated_at FROM workflows.workflows WHERE id = $1`,
			id.UUID())
		show(w+"'s triggers", `SELECT event_type FROM workflows.triggers WHERE workflow_id = $1`, id.UUID())
		show(w+"'s runs", `SELECT status, subject_id, error, created_at FROM workflows.runs WHERE workflow_id = $1`,
			id.UUID())
	}
}
