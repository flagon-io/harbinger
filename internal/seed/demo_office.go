package seed

import (
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's office: the tasks on its people's lists (DemoTasks, Tasks'), the messages it sent its customers about
// their visits (DemoMessages, Messaging's), and the workflows that run beside them (DemoWorkflows, Workflows'). Every
// ID is fixed: tasks 019b0000-5eed-7000-8047-N, messages -8048-N and workflows -8049-N.

// The objects a demo task is on, by their keys.
const (
	CustomerObject = "customers.customer"
	JobObject      = "fieldservice.job"
)

// Task is one of the demo's tasks: what's to be done, for whom, by when, on a customer or a job or on none.
type Task struct {
	ID          typeid.TaskID
	Title       string
	Description string
	// Assignee is who it's for, and CreatedBy who made it: the office manager, unless a technician noted it.
	Assignee  Account
	CreatedBy Account
	// DueOn is the day it's due, YYYY-MM-DD in DemoZone, or none.
	DueOn string
	Done  bool
	// Object is the key of the object its record is of (CustomerObject, JobObject), and Record the record's ID; none
	// for a task on no record.
	Object string
	Record uuid.UUID
}

// DemoTasks are the demo's tasks, due around today in DemoZone: the office manager's (the overdue invoices, a paused
// plan, a quote to send, the dispatch board), and the technicians' notes on their jobs (jobs, as DemoJobs makes
// them), a few done already.
func DemoTasks(today time.Time, jobs []Job) []Task {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // the binary carries the zone database (time/tzdata)
	}
	now := today.In(loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	due := func(days int) string { return day.AddDate(0, 0, days).Format("2006-01-02") }
	office := DemoOfficeManager
	customer := func(c Customer) (string, uuid.UUID) { return CustomerObject, c.ID.UUID() }
	// The jobs the technicians' notes are on: the first done and the first to come of a kind.
	find := func(summary string, done bool) Job {
		for _, j := range jobs {
			if j.Summary == summary && (j.Status == "done") == done && j.Technician >= 0 {
				return j
			}
		}
		return jobs[0]
	}
	repair, replace, upgrade := find("No heat: diagnose and repair", true), find("Replace the old unit", false),
		find("Thermostat upgrade", true)
	tech := func(j Job) Account { return DemoTechnicians[j.Technician] }
	invoices := DemoInvoices(today, nil)
	overdue := []Customer{}
	for _, inv := range invoices {
		if inv.Paid == nil {
			overdue = append(overdue, inv.Customer)
		}
	}
	paused := DemoAgreements(today)[19].Customer
	out := []Task{
		{Title: "Call about the overdue invoice", Assignee: office, CreatedBy: office, DueOn: due(0),
			Description: "Thirty days' terms ran out weeks ago. Ask whether they'd like to pay by card over the phone."},
		{Title: "Call about the overdue invoice", Assignee: office, CreatedBy: office, DueOn: due(1),
			Description: "Second reminder: the invoice is more than a month past due."},
		{Title: "Check in on the paused plan", Assignee: office, CreatedBy: office, DueOn: due(7),
			Description: "They paused while renovating. Ask whether it's done, and resume the plan if so."},
		{Title: "Send the quote for the new unit", Assignee: office, CreatedBy: office, DueOn: due(2),
			Description: "The draft is ready: check the price with Tess before sending."},
		{Title: "Book the new jobs on the dispatch board", Assignee: office, CreatedBy: office, DueOn: due(0),
			Description: "Six jobs and this month's plan visits are waiting for a technician."},
		{Title: "Renew the liability insurance certificate", Assignee: office, CreatedBy: office, DueOn: due(21)},
		{Title: "Confirm tomorrow's first visits", Assignee: office, CreatedBy: office, DueOn: due(-1), Done: true},
		{Title: "Order a replacement blower motor", Assignee: tech(repair), CreatedBy: tech(repair), DueOn: due(2),
			Description: "The old one is running hot. Part number is in the job's notes; quote the customer first."},
		{Title: "Take photos of the old unit before removing it", Assignee: tech(replace), CreatedBy: office,
			DueOn: replace.Start[:min(10, len(replace.Start))]},
		{Title: "Follow up: asked about a second thermostat upstairs", Assignee: tech(upgrade),
			CreatedBy: tech(upgrade), DueOn: due(-1), Done: true},
		{Title: "Restock filters in the van", Assignee: DemoTechnicians[2], CreatedBy: DemoTechnicians[2],
			DueOn: due(0)},
	}
	out[0].Object, out[0].Record = customer(overdue[0])
	out[1].Object, out[1].Record = customer(overdue[len(overdue)-1])
	out[2].Object, out[2].Record = customer(paused)
	out[3].Object, out[3].Record = customer(DemoCustomers[24])
	out[7].Object, out[7].Record = JobObject, repair.ID.UUID()
	out[8].Object, out[8].Record = JobObject, replace.ID.UUID()
	out[9].Object, out[9].Record = JobObject, upgrade.ID.UUID()
	for i := range out {
		out[i].ID = typeid.TaskID(fixed(0x47, i+1))
		if out[i].DueOn == "" {
			out[i].DueOn = due(0)
		}
	}
	return out
}

// Message is one of the demo's messages to a customer, from a template, about a job: sent, and delivered or failed.
type Message struct {
	ID       typeid.OutboundMessageID
	Channel  string
	Template string
	Customer Customer
	Job      Job
	// Variables are the template's, filled in.
	Variables map[string]string
	SentAt    time.Time
	// State is delivered or failed, and Reason why one failed.
	State  string
	Reason string
}

// DemoMessages are the demo's messages around today (jobs, as DemoJobs makes them): a service report by email after
// each visit done the working day before today, and a reminder by text, the afternoon before, of each of today's
// visits. One email bounced and one text couldn't be delivered.
func DemoMessages(today time.Time, jobs []Job) []Message {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // the binary carries the zone database (time/tzdata)
	}
	now := today.In(loc)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	before := previousWorkday(day)
	var out []Message
	for _, j := range jobs {
		if j.Technician < 0 || len(j.Start) < 10 {
			continue
		}
		start, err := time.ParseInLocation("2006-01-02T15:04:05", j.Start, loc)
		if err != nil {
			continue
		}
		n := int(j.ID.UUID()[15])
		first, _, _ := strings.Cut(j.Customer.Name, " ")
		technician := DemoResources[j.Technician].Person.Name
		switch {
		case start.Before(day) && j.Status == "done":
			m := Message{ID: typeid.OutboundMessageID(fixed(0x48, 100+n)), Channel: "email",
				Template: "service_report", Customer: j.Customer, Job: j,
				Variables: map[string]string{"first_name": first, "technician": technician,
					"date": start.Format("Monday, January 2"), "summary": j.Summary},
				SentAt: start.Add(time.Duration(j.Duration)*time.Second + 15*time.Minute), State: "delivered"}
			if n%11 == 5 {
				m.State, m.Reason = "failed", "bounced"
			}
			out = append(out, m)
		case !start.Before(day) && start.Before(day.AddDate(0, 0, 1)):
			end := start.Add(2 * time.Hour)
			m := Message{ID: typeid.OutboundMessageID(fixed(0x48, 200+n)), Channel: "sms",
				Template: "appointment_reminder", Customer: j.Customer, Job: j,
				Variables: map[string]string{"date": start.Format("Monday, January 2"),
					"window": fmt.Sprintf("%s and %s", start.Format("3:04 PM"), end.Format("3:04 PM"))},
				SentAt: time.Date(before.Year(), before.Month(), before.Day(), 16, 0, 0, 0, loc).Add(
					time.Duration(n) * time.Minute), State: "delivered"}
			if n%11 == 7 {
				m.State, m.Reason = "failed", "undeliverable"
			}
			out = append(out, m)
		}
	}
	return out
}

// Workflow is one of the demo's workflows: what it's called and for, who owns it (its actions run with no more than
// their role), and what it does, as the API's definition takes it (a trigger, conditions and actions), in JSON.
type Workflow struct {
	ID          typeid.WorkflowID
	Name        string
	Description string
	Owner       Account
	Definition  string
}

// DemoWorkflows are the demo's five workflows, owned by its office manager: each follows an event the workspace's
// workflows can follow (messaging's, tasks' and the workspace's own) and makes the office a task to act on it.
var DemoWorkflows = func() []Workflow {
	office := DemoOfficeManager.ID.String()
	task := func(title, description, due, record string) string {
		in := fmt.Sprintf(`"title":%q,"description":%q,"assignee_id":%q,"due_in_days":%q`, title, description,
			office, due)
		if record != "" {
			in += `,"record_object":"fieldservice.job","record_id":` + fmt.Sprintf("%q", record)
		}
		return `[{"type":"create_task","input":{` + in + `}}]`
	}
	def := func(trigger, conditions, actions string) string {
		return `{"trigger":{"kind":"event","event_types":[` + trigger + `]},"conditions":[` + conditions +
			`],"actions":` + actions + `}`
	}
	return []Workflow{
		{typeid.WorkflowID(fixed(0x49, 1)), "Call when a reminder text fails",
			"A visit's reminder couldn't be texted: the office calls the customer to confirm instead.",
			DemoOfficeManager, def(`"message.failed"`, `{"field":"data.channel","op":"eq","value":"sms"}`,
				task("Call to confirm a visit: a text didn't reach the customer",
					"Messaging said: {{ data.reason }}. Check the number on file while you're on the phone.", "0", ""))},
		{typeid.WorkflowID(fixed(0x49, 2)), "Get a new address when an email bounces",
			"A service report or reminder bounced: the office asks the customer for an address that works.",
			DemoOfficeManager, def(`"message.failed"`, `{"field":"data.channel","op":"eq","value":"email"},`+
				`{"field":"data.reason","op":"eq","value":"bounced"}`,
				task("Ask for a new email address: a message bounced",
					"Their service reports aren't reaching them. Update the contact once you have it.", "2", ""))},
		{typeid.WorkflowID(fixed(0x49, 3)), "Note an opt-out on the plan",
			"A customer opted out of a kind of message: the office notes it, so reminders go another way.",
			DemoOfficeManager, def(`"consent.changed"`, `{"field":"data.action","op":"eq","value":"revoked"}`,
				task("Note an opt-out: {{ data.channel }}, {{ data.purpose }}",
					"Reminders and reports on this channel won't go out. Agree another way to reach them.", "1", ""))},
		{typeid.WorkflowID(fixed(0x49, 4)), "Review a job's finished follow-up",
			"A technician closed a follow-up on a job: the office reviews it and quotes any new work it found.",
			DemoOfficeManager, def(`"task.completed"`, `{"field":"data.record.object","op":"eq","value":"fieldservice.job"}`,
				task("Review the follow-up: {{ data.title }}",
					"Add what it turned up to the job, and quote any new work.", "1", "{{ data.record.id }}"))},
		{typeid.WorkflowID(fixed(0x49, 5)), "Welcome a new team member",
			"Someone joined the team: the office plans their first week.",
			DemoOfficeManager, def(`"workspace.member.added"`, `{"field":"data.via","op":"eq","value":"invitation"}`,
				task("Welcome a new team member: set their hours and a ride-along",
					"Give them a resource in the schedule, a territory, and a day riding along with Morgan.", "3", ""))},
	}
}()
