package apps

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// The roadmap's side of the catalog (docs/product/core-and-apps.md#how-far-along-an-app-is): what each stage means, in
// the words every page that shows one uses; each app's paragraph; and, for an app not finished, the connectors a
// workspace can use meanwhile. Written here, beside the catalog, so the catalog's lines stay one each.

// Stage is what a status promises, as every page that shows it says it: its badge, and the line explaining it.
type Stage struct {
	Status AppStatus `json:"status"`
	// Label is its badge's words; an available app shows none.
	Label string `json:"label"`
	// Note says what the stage promises, in a line.
	Note string `json:"note"`
}

// stages are the three stages, in order. Planned is on the roadmap and not committed: a direction, which may change
// before it's built, never a date.
var stages = []Stage{
	{Status: Planned, Label: "On the roadmap · not committed",
		Note: "Designed, not built or scheduled, and it may change before it is: nothing to install yet. Until then, " +
			"the integrations named with it do the job, each marked coming until it can be connected."},
	{Status: InDevelopment, Label: "In development",
		Note: "Being built now: it works once installed, and more arrives as it's built."},
	{Status: Available, Label: "Available",
		Note: "Finished: it does everything its listing says."},
}

// about is each app's paragraph, by slug, and the connectors a workspace can use meanwhile: their slugs in the
// connectors' registry (services/connectors, whose copy is ConnectorsPath), each existing there, which
// TestMeanwhileConnectorsExist holds to. A planned app names what does its job until it's built; an app in
// development, what works beside it while it's finished; an available one, none.
var about = map[string]struct {
	description string
	meanwhile   []string
}{
	"contacts": {description: "Every person and organization the business deals with, before a sale or without one, " +
		"with who owns each relationship. Every other app that knows a person starts here.",
		meanwhile: []string{"google-contacts", "microsoft-contacts"}},
	"customers": {description: "The accounts the business bills: a person's or an organization's, their places and " +
		"the contacts who act for each. Quotes, jobs, agreements and invoices all hang off a customer.",
		meanwhile: []string{"quickbooks", "xero"}},
	"pipeline": {description: "Leads and deals by stage, each with its owner, value and next step, on a board or a " +
		"list. Moving a deal along is a click, and every move is on its timeline."},
	"quotes": {description: "Priced proposals built from the catalog, sent to a customer, and accepted with a " +
		"signature, by Harbinger's own signing or a provider's. An accepted quote becomes the work and the invoice.",
		meanwhile: []string{"quickbooks", "xero", "docusign", "dropbox-sign", "pandadoc"}},
	"forecasting": {description: "What the pipeline is likely to bring in, and when: weighted by stage, rolled up by " +
		"owner and team, and set against targets."},
	"inbox": {description: "Email and messages from every channel in one place, shared with a team or kept to " +
		"yourself, each conversation assigned, answered and filed against the contact it's with.",
		meanwhile: []string{"gmail", "outlook-mail", "twilio", "slack"}},
	"support-desk": {description: "Customers' questions and requests as tickets: queued, assigned, answered and " +
		"closed, each tied to the customer and everything else known about them.",
		meanwhile: []string{"zendesk", "intercom", "freshdesk"}},
	"knowledge-base": {description: "Answers written once and published, for customers or for staff, organized into " +
		"collections and found by search.",
		meanwhile: []string{"zendesk", "intercom", "freshdesk"}},
	"customer-portal": {description: "A signed-in place for a business's customers to see their orders, tickets, " +
		"invoices and agreements, and to pay or ask for help without a phone call.",
		meanwhile: []string{"stripe", "quickbooks"}},
	"campaigns": {description: "A marketing push planned, run and measured: who it's for, what went out, and what " +
		"it brought in.",
		meanwhile: []string{"mailchimp"}},
	"email": {description: "Newsletters and follow-up sequences, sent from the workspace's own records to the " +
		"people who agreed to receive them, with opens, replies and unsubscribes kept.",
		meanwhile: []string{"mailchimp", "resend", "gmail", "outlook-mail"}},
	"segments": {description: "Groups of contacts defined by a filter that keep themselves current, for campaigns, " +
		"email and reports to use.",
		meanwhile: []string{"mailchimp"}},
	"forms": {description: "Sign-up and request forms, on the business's own site or a page of ours, that land as " +
		"records, assigned and followed up, rather than emails."},
	"catalog": {description: "The products and services the business sells, each with its prices, units and taxes, " +
		"which quotes, jobs, orders and invoices price from.",
		meanwhile: []string{"shopify", "quickbooks"}},
	"orders": {description: "Every order for goods, online or in person, from placed through paid, picked and " +
		"delivered.",
		meanwhile: []string{"shopify", "woocommerce", "square"}},
	"inventory": {description: "What's on hand at each location, what's moved in and out, and what's running low " +
		"enough to reorder.",
		meanwhile: []string{"shopify", "woocommerce", "quickbooks"}},
	"agreements": {description: "Recurring commitments to customers: what's done, how often and at what price, " +
		"with the visits they promise planned ahead and their renewals tracked.",
		meanwhile: []string{"docusign", "dropbox-sign", "quickbooks"}},
	"purchasing": {description: "Suppliers, the purchase orders sent to them, and what's due to arrive, received " +
		"against the order.",
		meanwhile: []string{"quickbooks", "xero", "netsuite"}},
	"invoicing": {description: "Invoices from quotes, jobs, orders and agreements, sent to the customer, paid " +
		"online, and chased when they're late.",
		meanwhile: []string{"quickbooks", "xero", "freshbooks", "stripe"}},
	"projects": {description: "Work delivered as a project: its plan, owners, milestones and tasks, and how close " +
		"it is to the finish line.",
		meanwhile: []string{"jira", "linear"}},
	"tasks": {description: "Work for a member, due on a day or by a time, on any record or on none, moving from to " +
		"do through doing to done. Every app's follow-ups are tasks."},
	"scheduling": {description: "Calendars, appointments and jobs, booked against members' and teams' availability, " +
		"with each member's own calendar kept in step.",
		meanwhile: []string{"google-calendar", "microsoft-calendar"}},
	"field-service": {description: "Jobs done at customers' places: priced from the catalog, booked on the " +
		"schedule, routed and dispatched to technicians, and completed on site.",
		meanwhile: []string{"quickbooks", "xero"}},
	"time": {description: "Hours recorded against the work they went into, gathered into timesheets that a manager " +
		"approves, ready for payroll or billing.",
		meanwhile: []string{"gusto", "rippling", "adp"}},
	"employees": {description: "The people who work for the business: their positions, managers, start dates and " +
		"details, linked to their member accounts.",
		meanwhile: []string{"gusto", "rippling", "adp", "deel"}},
	"onboarding": {description: "A new hire's first weeks as a checklist, with each step assigned to whoever runs " +
		"it, so every new person starts the same way.",
		meanwhile: []string{"rippling", "deel", "gusto"}},
	"time-off": {description: "Requests for leave, who approves them, what's left of each allowance, and who's out " +
		"this week.",
		meanwhile: []string{"gusto", "rippling", "adp"}},
	"recognition": {description: "Thanks for good work in the open, points to spend on rewards, and birthdays and " +
		"work anniversaries marked on the day."},
	"expenses": {description: "Receipts captured, expenses approved by the right person, and the money paid back.",
		meanwhile: []string{"expensify", "brex", "ramp", "american-express"}},
	"billing": {description: "Subscriptions and recurring charges to customers, invoiced and collected on schedule, " +
		"with upgrades, pauses and cancellations handled.",
		meanwhile: []string{"stripe", "paypal"}},
	"financial-reporting": {description: "Revenue, costs and margins from the workspace's own invoices and expenses, " +
		"as they happen, without a spreadsheet.",
		meanwhile: []string{"quickbooks", "xero", "netsuite"}},
	"dashboards": {description: "The numbers a business checks every morning, from every app, on one screen of " +
		"its own arranging."},
	"reports": {description: "A question asked of the workspace's data, answered as a table or a chart, saved, " +
		"shared and scheduled."},
	"analytics": {description: "Trends across every app over time: what's growing, what's slipping, and where."},
	"connectors": {description: "Links to the systems a business already keeps: members' calendars and the " +
		"workspace's contacts today, and the rest as each is built, every one tested step by step."},
	"sync": {description: "Records kept in step both ways with a connected system, so nothing is typed twice and " +
		"each side shows the other's changes."},
	"webhooks": {description: "Every change in the workspace announced, signed, to the URLs its owners add, retried " +
		"when a delivery fails."},
	"import-export": {description: "Data brought in from spreadsheets and other software, and everything the " +
		"workspace holds taken out whole, whenever its owners ask, on every plan."},
	"custom-objects": {description: "The workspace's own kinds of record and its own fields on any record, named " +
		"its way, versioned, and used everywhere a built-in one is."},
	"workflows": {description: "When something happens, or a date comes round, check conditions and act: send, " +
		"create, assign or update, without code, with every run recorded."},
	"approvals": {description: "Sign-off by the right person before a quote, purchase, expense or change goes " +
		"ahead, with who approved what and when on the record."},
	"app-builder": {description: "Screens of the workspace's own, laid out on its own data, for the jobs no app " +
		"does quite the way it works."},
	"apps": {description: "The workspace's own tools and others' apps, connected with access of their own: only " +
		"the scopes an owner or admin accepted, each with its reason."},
	"api": {description: "Everything Harbinger does, from code: every operation documented, every write safe to " +
		"retry, every ID typed."},
	"agents": {description: "AI agents that work in Harbinger through MCP with a member's permissions and no more, " +
		"proposing changes for a person to accept."},
	"marketplace": {description: "Apps from Harbinger and others, each listing saying what it adds and asks for, " +
		"installed in a click by an owner or admin."},
}

// RoadmapPath is where the web apps' copy of the roadmap is, from the repository's root: the stages' words, and each
// app's paragraph and connectors meanwhile. Apart from the catalog's copy, which client code on every workspace page
// carries, so only the pages that show them do.
const RoadmapPath = "web/config/roadmap.json"

// Roadmapped is an app's entry in the roadmap's copy.
type Roadmapped struct {
	Description string   `json:"description"`
	Meanwhile   []string `json:"meanwhile"`
}

// RoadmapJSON is the web apps' copy of the roadmap (RoadmapPath).
func RoadmapJSON() []byte {
	apps := make(map[string]Roadmapped, len(Official.Apps))
	for _, a := range Official.Apps {
		apps[a.Slug] = Roadmapped{Description: a.Description, Meanwhile: a.Meanwhile}
	}
	b, err := json.Marshal(struct {
		Generated string                `json:"generated"`
		Stages    []Stage               `json:"stages"`
		Apps      map[string]Roadmapped `json:"apps"`
	}{"by go generate ./services/apps, from services/apps/roadmap.go: change it there, never here", Official.Stages,
		apps}, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		panic(err) // plain data: it always encodes
	}
	return append(b, '\n')
}

// described is c with its stages, and each app's paragraph and connectors meanwhile from about.
func described(c Catalog) Catalog {
	c.Stages = stages
	for i, a := range c.Apps {
		c.Apps[i].Description = about[a.Slug].description
		c.Apps[i].Meanwhile = about[a.Slug].meanwhile
	}
	return c
}
