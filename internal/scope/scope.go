// Package scope is the catalog of what a credential may be allowed to do: each scope's name, what it allows, and
// which kinds of credential may hold one. A session holds every scope; a personal access token holds those its maker
// chose, from those a token may hold; an OAuth access token those its person granted, from the same. A workspace
// access token, which acts as its workspace rather than as a person, holds only workspace scopes, and of those only
// what makes sense without a person (an installation token, acting as an installed app, holds the same): never a user scope, nor one whose operations name who did it (an invitation's
// sender).
//
// Every scope has a level: a user scope acts on the person (their account, the list of their workspaces), and a
// workspace scope acts inside a workspace, so an OAuth token holding one reaches only the workspaces its grant does.
//
// A scope is added with the first operation that checks it, never ahead of one: a scope nothing checks would promise
// a limit the API doesn't keep. An operation names the scopes it needs in its Security (auth.User), and the API's
// house rules (cmd/harbinger) check every scope named there is here. GET /scopes serves the catalog.
//
// Names are `<resource>:<action>`, the resource as its collection is named in the API's paths (workspaces), and the
// action read or write; write doesn't imply read.
package scope

import (
	"slices"

	"github.com/flagon-io/harbinger/internal/credential"
)

// Scope is one thing a credential may be allowed to do.
type Scope struct {
	// Name is how the API, the document and a token name it.
	Name string
	// Description says what it allows, for a person choosing a token's scopes.
	Description string
	// Level says what it acts on: the person, or inside a workspace.
	Level Level
	// Kinds are the kinds of credential that may hold it.
	Kinds []credential.Kind
}

// Level is what a scope acts on.
type Level string

// The levels.
const (
	// LevelUser acts on the person: their account, and the workspaces they belong to as a list.
	LevelUser Level = "user"
	// LevelWorkspace acts inside a workspace, so it's bounded by an OAuth grant's workspaces.
	LevelWorkspace Level = "workspace"
)

// The scopes.
const (
	UserRead         = "user:read"
	UserWrite        = "user:write"
	WorkspacesRead   = "workspaces:read"
	WorkspacesWrite  = "workspaces:write"
	MembersRead      = "members:read"
	MembersWrite     = "members:write"
	InvitationsRead  = "invitations:read"
	InvitationsWrite = "invitations:write"
	TeamsRead        = "teams:read"
	TeamsWrite       = "teams:write"
	// AgreementsRead and AgreementsWrite are a workspace's service agreements and the occurrences they promise
	// (services/agreements).
	AgreementsRead  = "agreements:read"
	AgreementsWrite = "agreements:write"
	// ApplicationRecordsRead and ApplicationRecordsWrite are a workspace's application records and its jurisdictions
	// (services/applicationrecords).
	ApplicationRecordsRead  = "application-records:read"
	ApplicationRecordsWrite = "application-records:write"
	// ReportsRead is a workspace's reports and the dashboards a member sees, and DashboardsWrite making and changing
	// dashboards (services/reporting).
	ReportsRead     = "reports:read"
	DashboardsWrite = "dashboards:write"
	// ViewsRead and ViewsWrite are a workspace's saved views: those a member sees, and running them, and making and
	// changing them (services/search).
	ViewsRead  = "views:read"
	ViewsWrite = "views:write"
	// RoutesRead and RoutesWrite are a workspace's territories and route plans (services/routing).
	RoutesRead  = "routes:read"
	RoutesWrite = "routes:write"
	// InvoicesRead and InvoicesWrite are a workspace's invoices, what's applied to them, its customers' balances and
	// autopay, and its invoicing settings (services/invoicing).
	InvoicesRead  = "invoices:read"
	InvoicesWrite = "invoices:write"
	// PaymentsRead and PaymentsWrite are a workspace's payments: its provider's account, its customers' payment
	// methods on file, the payments taken and refunded (services/payments).
	PaymentsRead  = "payments:read"
	PaymentsWrite = "payments:write"
	// WorkflowsRead and WorkflowsWrite are a workspace's workflows and their runs (services/workflows).
	WorkflowsRead  = "workflows:read"
	WorkflowsWrite = "workflows:write"
	// SecurityEventsRead reads a workspace's security log (internal/securitylog).
	SecurityEventsRead = "security-events:read"
	WebhooksRead       = "webhooks:read"
	WebhooksWrite      = "webhooks:write"
	// AppsRead and AppsWrite are the apps a workspace owns (services/apps' registered apps): never their client
	// secrets, which a signed-in session alone makes, lists and revokes.
	AppsRead  = "apps:read"
	AppsWrite = "apps:write"
	// InstallationsRead and InstallationsWrite are the apps installed on a workspace, and the requests for them.
	InstallationsRead  = "installations:read"
	InstallationsWrite = "installations:write"
	// ExportsRead and ExportsWrite are a workspace's exports (services/exports): listing them and downloading their
	// archives, and asking for one.
	ExportsRead  = "exports:read"
	ExportsWrite = "exports:write"
	// LegalHoldsRead reads a workspace's legal holds. Placing and releasing one take a session: no token does.
	LegalHoldsRead = "legal-holds:read"
	// ObjectsRead and ObjectsWrite are a workspace's objects, their fields and its configuration's revisions
	// (services/objects); RecordsRead and RecordsWrite the records of its custom objects (services/records).
	ObjectsRead  = "objects:read"
	ObjectsWrite = "objects:write"
	RecordsRead  = "records:read"
	RecordsWrite = "records:write"
	// ConnectionsRead and ConnectionsWrite are a workspace's connections to other systems (services/connectors): never
	// their tokens, which nothing reads back.
	ConnectionsRead  = "connections:read"
	ConnectionsWrite = "connections:write"
	// CalendarRead and CalendarWrite are members' calendars as connectors sync them: their busy times, and the entries
	// apps put on them.
	CalendarRead  = "calendar:read"
	CalendarWrite = "calendar:write"
	// ContactsRead and ContactsWrite are a workspace's contacts (services/contacts), CustomersRead and
	// CustomersWrite its customers with their places and roles (services/customers), and DealsRead and DealsWrite
	// the Sales app's deals and the pipelines they move through (services/sales).
	ContactsRead   = "contacts:read"
	ContactsWrite  = "contacts:write"
	CustomersRead  = "customers:read"
	CustomersWrite = "customers:write"
	DealsRead      = "deals:read"
	DealsWrite     = "deals:write"
	// AppToolsWrite calls the tools installed apps add to a workspace (services/apps): each also needs the scopes it
	// names, and runs in the app, outside Harbinger.
	AppToolsWrite = "app-tools:write"
	// CatalogItemsRead and CatalogItemsWrite are a workspace's catalog: the services and products it sells
	// (services/catalog).
	CatalogItemsRead  = "catalog-items:read"
	CatalogItemsWrite = "catalog-items:write"
	// ResourcesRead and ResourcesWrite are what a workspace books, and when each is open (services/scheduling).
	ResourcesRead  = "resources:read"
	ResourcesWrite = "resources:write"
	// BookingsRead and BookingsWrite are the time booked on them, and the open slots left (services/scheduling).
	BookingsRead  = "bookings:read"
	BookingsWrite = "bookings:write"
	// JobsRead and JobsWrite are a workspace's jobs: the work it does at its customers' places, their lines, visits
	// and status (services/fieldservice).
	JobsRead  = "jobs:read"
	JobsWrite = "jobs:write"
	// AddressesRead and AddressesWrite are a workspace's addresses, each one place with its stored point, and the
	// suggestions while typing one (services/places).
	AddressesRead  = "addresses:read"
	AddressesWrite = "addresses:write"
	// TagsRead and TagsWrite are a workspace's tags and the records they're applied to (services/records), TasksRead
	// and TasksWrite its tasks (services/tasks), CommentsRead and CommentsWrite the comments on its records and
	// TimelineRead their timelines (services/activity): a record's life (docs/engineering/records-life.md).
	TagsRead      = "tags:read"
	TagsWrite     = "tags:write"
	TasksRead     = "tasks:read"
	TasksWrite    = "tasks:write"
	CommentsRead  = "comments:read"
	CommentsWrite = "comments:write"
	TimelineRead  = "timeline:read"
	// FilesRead and FilesWrite are the files attached to a workspace's records (services/files).
	FilesRead  = "files:read"
	FilesWrite = "files:write"
	// MessagesRead and MessagesWrite are what a workspace sends the people it deals with, by email and text, and what
	// it sends them with: its messages, templates, senders and sending settings (services/messaging). ConsentsRead
	// and ConsentsWrite are its consent ledger: what each address has agreed to receive.
	MessagesRead  = "messages:read"
	MessagesWrite = "messages:write"
	ConsentsRead  = "consents:read"
	ConsentsWrite = "consents:write"
	// QuotesRead and QuotesWrite are a workspace's quotes: their lines, sending them, and how customers answered
	// (services/quotes).
	QuotesRead  = "quotes:read"
	QuotesWrite = "quotes:write"
)

// tokens are the kinds that may hold what a person may hand a token: a session, which holds everything, and the
// tokens acting as the person, made by them or granted to an app.
var tokens = []credential.Kind{credential.Session, credential.PersonalAccessToken, credential.OAuthAccessToken}

// workspaceTokens are those, and the tokens acting with no person too, a workspace's own and an installed app's: for a
// workspace scope that needs no person behind it.
var workspaceTokens = append(slices.Clone(tokens), credential.WorkspaceAccessToken, credential.InstallationToken)

var catalog = []Scope{
	{Name: UserRead, Description: "Read your own account: your name and your addresses.", Level: LevelUser,
		Kinds: tokens},
	{Name: UserWrite, Description: "Change your own profile: your name and your avatar.", Level: LevelUser,
		Kinds: tokens},
	{Name: WorkspacesRead, Description: "List the workspaces you belong to, and read each, with your role in it.",
		Level: LevelUser, Kinds: tokens},
	{Name: WorkspacesWrite, Description: "Create workspaces, which you then own.", Level: LevelUser, Kinds: tokens},
	{Name: MembersRead, Description: "List a workspace's members, with their names, addresses and roles.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: MembersWrite, Description: "Change members' roles and remove members, as your role allows, or leave.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: InvitationsRead, Description: "List a workspace's pending invitations, if your role manages its members.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: InvitationsWrite, Description: "Invite people to a workspace, and resend or revoke invitations, if your " +
		"role manages its members.", Level: LevelWorkspace, Kinds: tokens},
	{Name: TeamsRead, Description: "List a workspace's teams and who's in each.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: TeamsWrite, Description: "Create, change and delete a workspace's teams, and add and remove their " +
		"members, as your role or your place in a team allows, or leave a team.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: SecurityEventsRead, Description: "Read a workspace's security log: who did what in it, and when, if you " +
		"own it.", Level: LevelWorkspace, Kinds: tokens},
	{Name: WebhooksRead, Description: "Read a workspace's webhooks and their deliveries, if your role manages them.",
		Level: LevelWorkspace, Kinds: tokens},
	{Name: WebhooksWrite, Description: "Add, change and remove a workspace's webhooks, send them pings, redeliver, " +
		"and rotate their secrets, if your role manages them.", Level: LevelWorkspace, Kinds: tokens},
	{Name: AppsRead, Description: "Read the apps a workspace owns and their versions, if you own or administer it.",
		Level: LevelWorkspace, Kinds: tokens},
	{Name: AppsWrite, Description: "Register apps a workspace owns, change them and publish their versions, if you " +
		"own or administer it. Never their client secrets.", Level: LevelWorkspace, Kinds: tokens},
	{Name: InstallationsRead, Description: "List the apps installed on a workspace and the requests for more, and " +
		"the apps it may install.", Level: LevelWorkspace, Kinds: tokens},
	{Name: InstallationsWrite, Description: "Install, suspend and uninstall apps on a workspace and answer requests " +
		"for them, if you own or administer it, or ask for an app to be installed.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: ExportsRead, Description: "List a workspace's exports and download their archives, everything it " +
		"holds, if you own it.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ExportsWrite, Description: "Export everything a workspace holds, if you own it.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: LegalHoldsRead, Description: "Read a workspace's legal holds, in force and released, if you own it.",
		Level: LevelWorkspace, Kinds: tokens},
	{Name: ObjectsRead, Description: "Read a workspace's objects, their fields, and its configuration's revisions.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: ObjectsWrite, Description: "Make and change a workspace's custom objects and fields, and apply, import " +
		"and revert its configuration, if you own or administer it.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: RecordsRead, Description: "Read the records of a workspace's custom objects.", Level: LevelWorkspace,
		Kinds: workspaceTokens},
	{Name: RecordsWrite, Description: "Create, change, delete and restore the records of a workspace's custom " +
		"objects.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: ConnectionsRead, Description: "Read a workspace's connections to other systems, their tests and recent " +
		"activity: every one if you own or administer it, otherwise your own. Never a token.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: ConnectionsWrite, Description: "Test, sync and disconnect a workspace's connections to other systems, and " +
		"import from them, as your role allows. Connecting one is a signed-in person's alone.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: CalendarRead, Description: "Read when a workspace's members are busy by their connected calendars, and the " +
		"entries apps put on their calendars.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: CalendarWrite, Description: "Put entries on your own calendar, or, if you own or administer the workspace, " +
		"on any member's, and remove them.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ContactsRead, Description: "Read a workspace's contacts: people and organizations, with their emails and " +
		"phones.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ContactsWrite, Description: "Add, change and delete a workspace's contacts.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: CustomersRead, Description: "Read a workspace's customers, with their places and the contacts in their " +
		"roles.", Level: LevelWorkspace, Kinds: tokens},
	{Name: CustomersWrite, Description: "Add, change and delete a workspace's customers, their places and roles.",
		Level: LevelWorkspace, Kinds: tokens},
	{Name: DealsRead, Description: "Read the deals in a workspace's sales pipelines, and the pipelines.",
		Level: LevelWorkspace, Kinds: tokens},
	{Name: DealsWrite, Description: "Add, move, change and delete deals, and a workspace's sales pipelines.",
		Level: LevelWorkspace, Kinds: tokens},
	{Name: AppToolsWrite, Description: "Call the tools of apps installed on a workspace, each within the scopes it " +
		"needs: the app runs it, on its own servers, and is told who asked.", Level: LevelWorkspace, Kinds: tokens},
	{Name: CatalogItemsRead, Description: "Read a workspace's catalog: its services and products and their prices.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: CatalogItemsWrite, Description: "Add and change the services and products in a workspace's catalog, " +
		"their prices included.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: ResourcesRead, Description: "Read what a workspace books, its technicians among them, and their working " +
		"hours.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: ResourcesWrite, Description: "Add and change what a workspace books, and their working hours.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: BookingsRead, Description: "Read the time booked in a workspace's schedule, and find open slots.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: BookingsWrite, Description: "Book, move and cancel time in a workspace's schedule.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: JobsRead, Description: "Read a workspace's jobs: their customers, places, lines, technicians and visits.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: JobsWrite, Description: "Create and change a workspace's jobs: their lines, their visits and their status.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: QuotesRead, Description: "Read a workspace's quotes: their customers, lines and totals, and how each was " +
		"answered, signatures included.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: QuotesWrite, Description: "Make, change, send, revise and void a workspace's quotes.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: FilesRead, Description: "Read the files attached to a workspace's records, and get links to download " +
		"them.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: FilesWrite, Description: "Upload files, attach them to a workspace's records and detach them, rename " +
		"them and delete them.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: WorkflowsRead, Description: "Read a workspace's workflows, what each does and when, and their runs.",
		Level: LevelWorkspace, Kinds: tokens},
	{Name: WorkflowsWrite, Description: "Make, change, pause and delete a workspace's workflows, and retry their " +
		"failed runs, if your role manages them.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ReportsRead, Description: "Read a workspace's reports, export them as CSV, and read its default " +
		"dashboard and your own, with their cards' numbers.", Level: LevelWorkspace, Kinds: tokens},
	{Name: DashboardsWrite, Description: "Make, rename, change and delete your own dashboards, and, as an owner or " +
		"admin, the workspace's default.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ViewsRead, Description: "Read the saved views you see, the workspace's, your teams' and your own, and " +
		"list each one's records, as far as you may read them.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ViewsWrite, Description: "Make, change and delete your own saved views, and, if your role shares views, " +
		"the workspace's and your teams'.", Level: LevelWorkspace, Kinds: tokens},
	{Name: AgreementsRead, Description: "Read a workspace's service agreements, the occurrences they promise and " +
		"how each went.", Level: LevelWorkspace, Kinds: tokens},
	{Name: AgreementsWrite, Description: "Make, change, pause and cancel a workspace's service agreements, and " +
		"with them their occurrences and those occurrences' jobs.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ApplicationRecordsRead, Description: "Read a workspace's application records, their reports, and its " +
		"jurisdictions.", Level: LevelWorkspace, Kinds: tokens},
	{Name: ApplicationRecordsWrite, Description: "Make and correct a workspace's application records, and add, " +
		"change and remove its jurisdictions.", Level: LevelWorkspace, Kinds: tokens},
	{Name: AddressesRead, Description: "Read a workspace's addresses, with their points on the map, find those in " +
		"an area, and get suggestions while typing one.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: AddressesWrite, Description: "Add a workspace's addresses, and pin or confirm where they are.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: TagsRead, Description: "Read a workspace's tags and which of its records each is on.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: TagsWrite, Description: "Make, change and delete a workspace's tags, and apply them to records and take " +
		"them off.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: TasksRead, Description: "Read a workspace's tasks: who they're for, when they're due and the records " +
		"they're on.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: TasksWrite, Description: "Make, assign, complete, change and delete a workspace's tasks.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: CommentsRead, Description: "Read the comments on a workspace's records, and where you were mentioned.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: CommentsWrite, Description: "Comment on a workspace's records, mentioning members and teams, and edit " +
		"and delete your own comments.", Level: LevelWorkspace, Kinds: tokens},
	{Name: TimelineRead, Description: "Read a record's timeline: its comments and what happened to it and around it.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: RoutesRead, Description: "Read a workspace's territories and route plans.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: RoutesWrite, Description: "Make, change and delete a workspace's territories, and plan its days' " +
		"routes, assigning each visit its technician, place in their day and start.", Level: LevelWorkspace,
		Kinds: tokens},
	{Name: MessagesRead, Description: "Read the messages a workspace sent and will send, what happened to each, and " +
		"its templates, senders and sending settings.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: MessagesWrite, Description: "Send messages to a workspace's contacts by email and text, cancel and " +
		"resend them, and, as an owner or admin, change its templates, senders and sending settings.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: ConsentsRead, Description: "Read what each of a workspace's contacts' addresses and numbers has agreed " +
		"to receive, and the ledger it's kept in.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: ConsentsWrite, Description: "Record an address or number agreeing to messages, or taking it back, with " +
		"how and where.", Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: InvoicesRead, Description: "Read a workspace's invoices, their lines, payments and credit notes, its " +
		"customers' balances and aging, and its invoicing settings and tax rates.", Level: LevelWorkspace,
		Kinds: workspaceTokens},
	{Name: InvoicesWrite, Description: "Make, issue, void and credit a workspace's invoices, record payments on " +
		"them, turn customers' autopay on and off, and change its invoicing settings and tax rates.",
		Level: LevelWorkspace, Kinds: workspaceTokens},
	{Name: PaymentsRead, Description: "Read a workspace's payments and refunds, its customers' payment methods on " +
		"file (never their numbers), and its payment provider's account.", Level: LevelWorkspace,
		Kinds: workspaceTokens},
	{Name: PaymentsWrite, Description: "Take payments from customers' payment methods on file, refund them, add and " +
		"remove payment methods, and connect the workspace's payment provider.", Level: LevelWorkspace,
		Kinds: workspaceTokens},
}

// All is every scope, by name.
func All() []Scope {
	all := slices.Clone(catalog)
	slices.SortFunc(all, func(a, b Scope) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		}
		return 0
	})
	return all
}

// Lookup returns the scope with this name, and false when there's none.
func Lookup(name string) (Scope, bool) {
	i := slices.IndexFunc(catalog, func(s Scope) bool { return s.Name == name })
	if i < 0 {
		return Scope{}, false
	}
	return catalog[i], true
}

// Holds reports whether a credential of kind may hold the scope with this name: false for a scope that isn't one.
func Holds(kind credential.Kind, name string) bool {
	s, ok := Lookup(name)
	return ok && slices.Contains(s.Kinds, kind)
}
