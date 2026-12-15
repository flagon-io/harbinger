package typeid

// Every type of ID that leaves a service, and its prefix: the one place one is given out, so two types can't share
// one. A prefix is short, lowercase and singular, and names what the ID identifies, never where it's stored. A new
// type of resource adds its kind here, its alias, and its line in Types; the package's test checks each kind's prefix
// is listed, once.

type (
	user          struct{}
	session       struct{}
	email         struct{}
	pat           struct{}
	avatar        struct{}
	workspace     struct{}
	invite        struct{}
	team          struct{}
	role          struct{}
	share         struct{}
	domain        struct{}
	ssoConnection struct{}
	scimToken     struct{}
	scimUser      struct{}
	scimRequest   struct{}
	wat           struct{}
	app           struct{}
	appVersion    struct{}
	client        struct{}
	clientSecret  struct{}
	grant         struct{}
	authRequest   struct{}
	family        struct{}
	oat           struct{}
	install       struct{}
	installReq    struct{}
	installToken  struct{}
	listingRev    struct{}
	webhook       struct{}
	event         struct{}
	delivery      struct{}
	attempt       struct{}
	securityLog   struct{}
	note          struct{}
	passkey       struct{}
	ceremony      struct{}
	opSession     struct{}
	confirmation  struct{}
	contact       struct{}
	customer      struct{}
	place         struct{}
	custRole      struct{}
	pipeline      struct{}
	deal          struct{}
	conversation  struct{}
	message       struct{}
	proposal      struct{}
	export        struct{}
	importJob     struct{}
	legalHold     struct{}
	record        struct{}
	cfgRevision   struct{}
	connection    struct{}
	connRequest   struct{}
	connActivity  struct{}
	busyTime      struct{}
	calEntry      struct{}
	item          struct{}
	resource      struct{}
	booking       struct{}
	job           struct{}
	jobLine       struct{}
	agreement     struct{}
	occurrence    struct{}
	visit         struct{}
	visitEvent    struct{}
	compGrant     struct{}
	appRecord     struct{}
	jurisdiction  struct{}
	tag           struct{}
	task          struct{}
	comment       struct{}
	entry         struct{}
	territory     struct{}
	routePlan     struct{}
	address       struct{}
	file          struct{}
	fileVersion   struct{}
	quote         struct{}
	quoteLine     struct{}
	workflow      struct{}
	workflowRun   struct{}
	runStep       struct{}
	sender        struct{}
	msgTemplate   struct{}
	outMessage    struct{}
	consent       struct{}
	payAccount    struct{}
	paySetup      struct{}
	payMethod     struct{}
	payment       struct{}
	refund        struct{}
	invoice       struct{}
	invLine       struct{}
	invPayment    struct{}
	creditNote    struct{}
	taxRate       struct{}
	dashboard     struct{}
	document      struct{}
	storedQuery   struct{}
	view          struct{}
)

func (user) prefix() string          { return "user" }
func (session) prefix() string       { return "session" }
func (email) prefix() string         { return "email" }
func (pat) prefix() string           { return "pat" }
func (avatar) prefix() string        { return "avatar" }
func (workspace) prefix() string     { return "workspace" }
func (invite) prefix() string        { return "invite" }
func (team) prefix() string          { return "team" }
func (role) prefix() string          { return "role" }
func (share) prefix() string         { return "share" }
func (domain) prefix() string        { return "domain" }
func (ssoConnection) prefix() string { return "sso" }
func (scimToken) prefix() string     { return "scimtoken" }
func (scimUser) prefix() string      { return "scimuser" }
func (scimRequest) prefix() string   { return "scimreq" }
func (wat) prefix() string           { return "wat" }
func (app) prefix() string           { return "app" }
func (appVersion) prefix() string    { return "appver" }
func (client) prefix() string        { return "client" }
func (clientSecret) prefix() string  { return "secret" }
func (grant) prefix() string         { return "grant" }
func (authRequest) prefix() string   { return "authreq" }
func (family) prefix() string        { return "family" }
func (oat) prefix() string           { return "oat" }
func (install) prefix() string       { return "install" }
func (installReq) prefix() string    { return "installreq" }
func (installToken) prefix() string  { return "itok" }
func (listingRev) prefix() string    { return "listingrev" }
func (webhook) prefix() string       { return "webhook" }
func (event) prefix() string         { return "event" }
func (delivery) prefix() string      { return "delivery" }
func (attempt) prefix() string       { return "attempt" }
func (securityLog) prefix() string   { return "secevent" }
func (note) prefix() string          { return "note" }
func (passkey) prefix() string       { return "passkey" }
func (ceremony) prefix() string      { return "ceremony" }
func (opSession) prefix() string     { return "opsession" }
func (confirmation) prefix() string  { return "confirm" }
func (contact) prefix() string       { return "contact" }
func (customer) prefix() string      { return "customer" }
func (place) prefix() string         { return "place" }
func (custRole) prefix() string      { return "custrole" }
func (pipeline) prefix() string      { return "pipeline" }
func (deal) prefix() string          { return "deal" }
func (territory) prefix() string     { return "territory" }
func (routePlan) prefix() string     { return "routeplan" }
func (address) prefix() string       { return "addr" }
func (sender) prefix() string        { return "sender" }
func (msgTemplate) prefix() string   { return "msgtemplate" }
func (outMessage) prefix() string    { return "outmsg" }
func (consent) prefix() string       { return "consent" }
func (payAccount) prefix() string    { return "payacct" }
func (paySetup) prefix() string      { return "paysetup" }
func (payMethod) prefix() string     { return "paymethod" }
func (payment) prefix() string       { return "payment" }
func (refund) prefix() string        { return "refund" }
func (invoice) prefix() string       { return "invoice" }
func (invLine) prefix() string       { return "invline" }
func (invPayment) prefix() string    { return "invpay" }
func (creditNote) prefix() string    { return "credit" }
func (taxRate) prefix() string       { return "taxrate" }
func (conversation) prefix() string  { return "conv" }
func (message) prefix() string       { return "msg" }
func (proposal) prefix() string      { return "prop" }
func (export) prefix() string        { return "export" }
func (importJob) prefix() string     { return "import" }
func (legalHold) prefix() string     { return "hold" }
func (record) prefix() string        { return "rec" }
func (cfgRevision) prefix() string   { return "cfgrev" }
func (connection) prefix() string    { return "connection" }
func (connRequest) prefix() string   { return "connreq" }
func (connActivity) prefix() string  { return "connact" }
func (busyTime) prefix() string      { return "busy" }
func (calEntry) prefix() string      { return "calentry" }
func (item) prefix() string          { return "item" }
func (resource) prefix() string      { return "resource" }
func (booking) prefix() string       { return "booking" }
func (job) prefix() string           { return "job" }
func (jobLine) prefix() string       { return "jobline" }
func (agreement) prefix() string     { return "agreement" }
func (occurrence) prefix() string    { return "occurrence" }
func (visit) prefix() string         { return "visit" }
func (visitEvent) prefix() string    { return "visitevent" }
func (compGrant) prefix() string     { return "compgrant" }
func (appRecord) prefix() string     { return "apprecord" }
func (jurisdiction) prefix() string  { return "jurisdiction" }
func (tag) prefix() string           { return "tag" }
func (task) prefix() string          { return "task" }
func (comment) prefix() string       { return "comment" }
func (entry) prefix() string         { return "entry" }
func (file) prefix() string          { return "file" }
func (fileVersion) prefix() string   { return "filever" }
func (quote) prefix() string         { return "quote" }
func (quoteLine) prefix() string     { return "quoteline" }
func (workflow) prefix() string      { return "workflow" }
func (workflowRun) prefix() string   { return "workflowrun" }
func (runStep) prefix() string       { return "runstep" }
func (dashboard) prefix() string     { return "dash" }
func (document) prefix() string      { return "doc" }
func (storedQuery) prefix() string   { return "query" }
func (view) prefix() string          { return "view" }

// The ID types, one for each kind.
type (
	// UserID is an ID starting user_.
	UserID = ID[user]
	// SessionID is an ID starting session_.
	SessionID = ID[session]
	// EmailID is an ID starting email_.
	EmailID = ID[email]
	// PersonalAccessTokenID is an ID starting pat_.
	PersonalAccessTokenID = ID[pat]
	// AvatarID is an ID starting avatar_.
	AvatarID = ID[avatar]
	// WorkspaceID is an ID starting workspace_.
	WorkspaceID = ID[workspace]
	// InvitationID is an ID starting invite_.
	InvitationID = ID[invite]
	// TeamID is an ID starting team_.
	TeamID = ID[team]
	// RoleID is an ID starting role_.
	RoleID = ID[role]
	// ShareID is an ID starting share_.
	ShareID = ID[share]
	// DomainID is an ID starting domain_.
	DomainID = ID[domain]
	// SSOConnectionID is an ID starting sso_.
	SSOConnectionID = ID[ssoConnection]
	// SCIMTokenID is an ID starting scimtoken_.
	SCIMTokenID = ID[scimToken]
	// SCIMUserID is an ID starting scimuser_.
	SCIMUserID = ID[scimUser]
	// SCIMRequestID is an ID starting scimreq_.
	SCIMRequestID = ID[scimRequest]
	// WorkspaceAccessTokenID is an ID starting wat_.
	WorkspaceAccessTokenID = ID[wat]
	// AppID is an ID starting app_.
	AppID = ID[app]
	// AppVersionID is an ID starting appver_.
	AppVersionID = ID[appVersion]
	// ClientID is an ID starting client_.
	ClientID = ID[client]
	// ClientSecretID is an ID starting secret_.
	ClientSecretID = ID[clientSecret]
	// AuthorizationID is an ID starting grant_.
	AuthorizationID = ID[grant]
	// AuthorizationRequestID is an ID starting authreq_.
	AuthorizationRequestID = ID[authRequest]
	// TokenFamilyID is an ID starting family_.
	TokenFamilyID = ID[family]
	// OAuthAccessTokenID is an ID starting oat_.
	OAuthAccessTokenID = ID[oat]
	// InstallationID is an ID starting install_.
	InstallationID = ID[install]
	// InstallationRequestID is an ID starting installreq_.
	InstallationRequestID = ID[installReq]
	// InstallationTokenID is an ID starting itok_.
	InstallationTokenID = ID[installToken]
	// ListingRevisionID is an ID starting listingrev_.
	ListingRevisionID = ID[listingRev]
	// WebhookID is an ID starting webhook_.
	WebhookID = ID[webhook]
	// EventID is an ID starting event_.
	EventID = ID[event]
	// DeliveryID is an ID starting delivery_.
	DeliveryID = ID[delivery]
	// AttemptID is an ID starting attempt_.
	AttemptID = ID[attempt]
	// SecurityEventID is an ID starting secevent_.
	SecurityEventID = ID[securityLog]
	// NoteID is an ID starting note_.
	NoteID = ID[note]
	// PasskeyID is an ID starting passkey_.
	PasskeyID = ID[passkey]
	// CeremonyID is an ID starting ceremony_.
	CeremonyID = ID[ceremony]
	// OperatorSessionID is an ID starting opsession_.
	OperatorSessionID = ID[opSession]
	// ConfirmationID is an ID starting confirm_.
	ConfirmationID = ID[confirmation]
	// ContactID is an ID starting contact_.
	ContactID = ID[contact]
	// CustomerID is an ID starting customer_.
	CustomerID = ID[customer]
	// PlaceID is an ID starting place_.
	PlaceID = ID[place]
	// CustomerRoleID is an ID starting custrole_.
	CustomerRoleID = ID[custRole]
	// PipelineID is an ID starting pipeline_.
	PipelineID = ID[pipeline]
	// DealID is an ID starting deal_.
	DealID = ID[deal]
	// ConversationID is an ID starting conv_.
	ConversationID = ID[conversation]
	// MessageID is an ID starting msg_.
	MessageID = ID[message]
	// ProposalID is an ID starting prop_.
	ProposalID = ID[proposal]
	// ExportID is an ID starting export_.
	ExportID = ID[export]
	// ImportID is an ID starting import_.
	ImportID = ID[importJob]
	// LegalHoldID is an ID starting hold_.
	LegalHoldID = ID[legalHold]
	// RecordID is an ID starting rec_: a record of a custom or configured app's object, whose key goes beside it.
	RecordID = ID[record]
	// ConfigurationRevisionID is an ID starting cfgrev_.
	ConfigurationRevisionID = ID[cfgRevision]
	// ConnectionID is an ID starting connection_.
	ConnectionID = ID[connection]
	// ConnectionRequestID is an ID starting connreq_.
	ConnectionRequestID = ID[connRequest]
	// ConnectionActivityID is an ID starting connact_.
	ConnectionActivityID = ID[connActivity]
	// BusyTimeID is an ID starting busy_.
	BusyTimeID = ID[busyTime]
	// CalendarEntryID is an ID starting calentry_.
	CalendarEntryID = ID[calEntry]
	// ItemID is an ID starting item_.
	ItemID = ID[item]
	// ResourceID is an ID starting resource_.
	ResourceID = ID[resource]
	// BookingID is an ID starting booking_.
	BookingID = ID[booking]
	// JobID is an ID starting job_.
	JobID = ID[job]
	// JobLineID is an ID starting jobline_.
	JobLineID = ID[jobLine]
	// AgreementID is an ID starting agreement_.
	AgreementID = ID[agreement]
	// OccurrenceID is an ID starting occurrence_.
	OccurrenceID = ID[occurrence]
	// VisitID is an ID starting visit_.
	VisitID = ID[visit]
	// VisitEventID is an ID starting visitevent_.
	VisitEventID = ID[visitEvent]
	// ComplimentaryGrantID is an ID starting compgrant_.
	ComplimentaryGrantID = ID[compGrant]
	// ApplicationRecordID is an ID starting apprecord_.
	ApplicationRecordID = ID[appRecord]
	// JurisdictionID is an ID starting jurisdiction_.
	JurisdictionID = ID[jurisdiction]
	// TagID is an ID starting tag_.
	TagID = ID[tag]
	// TaskID is an ID starting task_.
	TaskID = ID[task]
	// CommentID is an ID starting comment_.
	CommentID = ID[comment]
	// EntryID is an ID starting entry_.
	EntryID = ID[entry]
	// TerritoryID is an ID starting territory_.
	TerritoryID = ID[territory]
	// RoutePlanID is an ID starting routeplan_.
	RoutePlanID = ID[routePlan]
	// AddressID is an ID starting addr_.
	AddressID = ID[address]
	// FileID is an ID starting file_.
	FileID = ID[file]
	// FileVersionID is an ID starting filever_.
	FileVersionID = ID[fileVersion]
	// QuoteID is an ID starting quote_.
	QuoteID = ID[quote]
	// QuoteLineID is an ID starting quoteline_.
	QuoteLineID = ID[quoteLine]
	// WorkflowID is an ID starting workflow_.
	WorkflowID = ID[workflow]
	// WorkflowRunID is an ID starting workflowrun_.
	WorkflowRunID = ID[workflowRun]
	// RunStepID is an ID starting runstep_.
	RunStepID = ID[runStep]
	// SenderID is an ID starting sender_.
	SenderID = ID[sender]
	// MessageTemplateID is an ID starting msgtemplate_.
	MessageTemplateID = ID[msgTemplate]
	// OutboundMessageID is an ID starting outmsg_.
	OutboundMessageID = ID[outMessage]
	// ConsentID is an ID starting consent_.
	ConsentID = ID[consent]
	// PaymentAccountID is an ID starting payacct_.
	PaymentAccountID = ID[payAccount]
	// PaymentSetupID is an ID starting paysetup_.
	PaymentSetupID = ID[paySetup]
	// PaymentMethodID is an ID starting paymethod_.
	PaymentMethodID = ID[payMethod]
	// PaymentID is an ID starting payment_.
	PaymentID = ID[payment]
	// RefundID is an ID starting refund_.
	RefundID = ID[refund]
	// InvoiceID is an ID starting invoice_.
	InvoiceID = ID[invoice]
	// InvoiceLineID is an ID starting invline_.
	InvoiceLineID = ID[invLine]
	// InvoicePaymentID is an ID starting invpay_.
	InvoicePaymentID = ID[invPayment]
	// CreditNoteID is an ID starting credit_.
	CreditNoteID = ID[creditNote]
	// TaxRateID is an ID starting taxrate_.
	TaxRateID = ID[taxRate]
	// DashboardID is an ID starting dash_.
	DashboardID = ID[dashboard]
	// DocumentID is an ID starting doc_.
	DocumentID = ID[document]
	// StoredQueryID is an ID starting query_.
	StoredQueryID = ID[storedQuery]
	// ViewID is an ID starting view_.
	ViewID = ID[view]
)

// Type is a type of ID: its prefix, and what it identifies.
type Type struct {
	Prefix     string
	Identifies string
}

// Types is every prefix given out, and what it identifies: the list the docs show (docs/engineering/architecture.md).
var Types = []Type{
	{"user", "A person's account. A workspace's member is named by their user ID too."},
	{"session", "A signed-in session's record, never its token."},
	{"email", "One of a person's email addresses, proven or not."},
	{"pat", "A personal access token's record, never the token."},
	{"avatar", "A picture a person uploaded."},
	{"workspace", "A workspace: a tenant."},
	{"invite", "An invitation to a workspace, never its link's token."},
	{"team", "One of a workspace's teams."},
	{"role", "One of a workspace's own roles: what it grants its members."},
	{"share", "A record shared with a member or a team, to read or to edit, beyond what their reach gives them."},
	{"domain", "One of a workspace's domains."},
	{"sso", "A workspace's single sign-on connection to its identity provider."},
	{"scimtoken", "A workspace's directory sync (SCIM) token's record, never the token."},
	{"scimuser", "A person a workspace's identity provider provisioned by directory sync (SCIM)."},
	{"scimreq", "A request a workspace's SCIM endpoint answered, as its recent activity keeps it."},
	{"wat", "A workspace access token's record, never the token."},
	{"app", "An app, registered by a person or a workspace."},
	{"appver", "One of an app's versions, its draft included."},
	{"client", "An app's OAuth client. A registered app's client_id is its client's ID."},
	{"secret", "An OAuth client's secret's record, never the secret."},
	{"grant", "A person's authorization of an app: what its tokens act under."},
	{"authreq", "An authorization request waiting for the person's consent, never its code."},
	{"family", "The tokens issued from one authorization code, refreshed one from the next."},
	{"oat", "An app's OAuth access token's record, never the token."},
	{"install", "An app installed on a workspace."},
	{"installreq", "A member's request to install an app, or to upgrade one."},
	{"itok", "An installed app's installation token's record, never the token."},
	{"listingrev", "A revision of an app's marketplace listing, submitted for review."},
	{"webhook", "One of a workspace's webhooks: an endpoint it sends events to."},
	{"event", "An event a webhook is sent: its webhook-id, the same on every attempt."},
	{"delivery", "One event's delivery to one webhook."},
	{"attempt", "One attempt at a delivery."},
	{"secevent", "An entry in a person's or a workspace's security log."},
	{"note", "A note, the reference service's."},
	{"passkey", "A person's passkey or security key, never its private key, which never leaves the device."},
	{"ceremony", "A passkey ceremony waiting for its answer: adding a key, or signing with one."},
	{"opsession", "An operator's session in the operators' console, never its token."},
	{"confirm", "A challenge an operator's key signs to confirm one action."},
	{"contact", "A contact: a person or an organization a business talks to."},
	{"customer", "A customer: the account a business bills, held by a person or an organization."},
	{"place", "One of a customer's places, where work happens for it."},
	{"custrole", "A contact's role on a customer: billing, primary and the like."},
	{"pipeline", "A sales pipeline: the stages its deals move through."},
	{"deal", "A deal in a sales pipeline."},
	{"territory", "A territory: an area technicians work on given weekdays."},
	{"routeplan", "A route plan: a day of visits ordered into each technician route."},
	{"addr", "An address: one place in a workspace, by its match key, with its stored point, precision and source."},
	{"payacct", "A workspace's account at a payment provider, its keys sealed and never shown."},
	{"paysetup", "A payment method being added for a customer through the provider's hosted fields."},
	{"paymethod", "A customer's card or bank account on file: the provider's token, never its number."},
	{"payment", "A payment taken from a customer through the provider: a charge, and how it ended."},
	{"refund", "Money given back on a payment, through the provider."},
	{"invoice", "An invoice: what a customer owes, line by line, from draft to paid or void."},
	{"invline", "One line of an invoice: an item or free text, its quantity, price and tax."},
	{"invpay", "A payment applied to an invoice, appended and never changed."},
	{"credit", "A credit note revising an issued invoice, appended and never changed."},
	{"taxrate", "One of a workspace's tax rates: a rate for a place and a tax code."},
	{"conv", "A person's conversation with the assistant, in a workspace."},
	{"msg", "One message in a conversation with the assistant."},
	{"prop", "A change the assistant proposed, for the person to confirm or decline."},
	{"export", "A workspace's export: everything it holds, built as an archive to download."},
	{"import", "A workspace's import: an export's archive, checked, then applied to it, and undone if need be."},
	{"hold", "A workspace's legal hold: what it keeps past its retention."},
	{"rec", "A record of a workspace's custom object, or a configured app's: its object's key goes beside it."},
	{"cfgrev", "A revision of a workspace's configuration: one change set to its objects and fields."},
	{"connection", "A connection to an account at another system, through one of its connectors: a member's own, or the workspace's."},
	{"connreq", "A connect flow waiting for the other system to send the person back, never its state."},
	{"connact", "Something a connection did, as its recent activity keeps it: a test, a sync, an import."},
	{"busy", "A time a member is busy, read from their connected calendar: the times alone."},
	{"calentry", "An entry an app put on a member's calendar, written to each calendar they connected."},
	{"item", "An item in a workspace's catalog: a service it performs or a product it supplies."},
	{"resource", "Something a workspace books: a member, such as a technician, or equipment or a room."},
	{"booking", "Time booked on a resource, from a local start to a local end in a zone."},
	{"job", "A job: work done for a customer at one of its places, priced from the catalog."},
	{"jobline", "One line of a job: an item from the catalog, its quantity and the price it had."},
	{"agreement", "A service agreement: recurring work for a customer at a place, at a price."},
	{"occurrence", "One visit a service agreement promises: an occurrence of its recurrence, with its own state."},
	{"visit", "A visit that performs a job: its time, its window and who does it, from scheduled to completed."},
	{"visitevent", "Something recorded at a job's visit, appended and never edited: an arrival, a completion, a note."},
	{"compgrant", "Capacity an install's operators granted a workspace without payment, standing, lapsed or ended."},
	{"apprecord", "An application record: a regulated product applied at a place, kept as it was, never changed."},
	{"jurisdiction", "One of a workspace's jurisdictions: what its application records must hold, and for how long."},
	{"tag", "One of a workspace's tags: a name and a color, applied to any of its records."},
	{"task", "A task: work for a member, due by a day or a time, on a record or on none."},
	{"comment", "A comment on a record, or a reply to one: appended, an edit a new revision."},
	{"entry", "An entry on a record's timeline: something that happened to it or around it."},
	{"file", "A workspace's file, attached to records: its name, and the versions of its bytes in the private bucket."},
	{"filever", "One version of a file: the bytes uploaded once, checked, and kept as they arrived."},
	{"quote", "A quote: a priced offer to a customer, sent for them to accept and sign, one revision of its number."},
	{"quoteline", "One line of a quote: a catalog item, billed once or on a recurrence, at the price quoted."},
	{"workflow", "A workspace's workflow: when something happens, or a date comes, what's done, without code."},
	{"workflowrun", "One run of a workflow: the event or date that started it, and how its actions went."},
	{"runstep", "One action of a workflow's run: its input, its attempts, its outcome and its error."},
	{"sender", "Who a workspace's messages are from: an email address or a phone number it sends from."},
	{"msgtemplate", "A message template: a message written once, for a purpose, sent many times."},
	{"outmsg", "A message a workspace sent, or will send, to one address: an email or a text."},
	{"consent", "An entry in a workspace's consent ledger: an address agreeing to messages, or taking it back."},
	{"dash", "A dashboard: the workspace's default, or a member's own set of report cards."},
	{"doc", "A document rendered from a template and its data, its PDF kept as a file, write-once."},
	{"query", "A stored query: a list's filter and sort, sent once by QUERY, run again by its URL until 24 hours unused."},
	{"view", "A saved view: how a person comes back to an object's list, its filter, sort, columns, grouping and layout."},
}
