package connectors

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The catalog is a registry: each connector declares, as data, the provider it speaks to, its capabilities (what
// Harbinger does over its connections), the owners it supports (whose a connection may be), its scopes and what it
// asks for at the other system, each with why. Its Test follows from its capabilities (tests.go), and the app's pages
// render from the registry, with nothing written for one connector. Another provider is a Provider (provider.go) and
// its entries here; another capability is its constant, what it does over a connection, and its Test's steps. The
// definitions are the binary's, as every first-party app's manifest is
// (docs/engineering/marketplace.md#harbingers-own-apps): once first-party apps are written into the registry at
// migrate, each becomes its app's manifest, and a connection gains its installation.

// The capabilities a connector has: what Harbinger does over its connections.
const (
	// CapabilityCalendar syncs a member's calendar both ways: their busy times in, the entries apps put on their
	// calendar out. Busy times are a person's, so a calendar connector is a member's alone.
	CapabilityCalendar = "calendar"
	// CapabilityContacts imports contacts, once, previewed first.
	CapabilityContacts = "contacts"
)

// Whose a connection is.
const (
	// OwnerMember is a member's own, linked in one workspace (their connected accounts): only they link, test, sync
	// and remove it, and nobody else sees it, owners and admins included. Leaving the workspace removes it.
	OwnerMember = "member"
	// OwnerWorkspace is the workspace's (its integrations): connected, tested and disconnected by its owners and
	// admins.
	OwnerWorkspace = "workspace"
)

// Connector is a connector, as the catalog lists it.
type Connector struct {
	Slug     string `json:"slug" doc:"The connector's slug, its app's." example:"google-calendar"`
	Name     string `json:"name" doc:"Its name, naming the system it connects to." example:"Google Calendar"`
	Provider string `json:"provider" enum:"google,microsoft,test,none" doc:"Who it connects to: the provider whose OAuth app the install registers; test, the built-in test provider; or none, for a connector that's planned and not built yet." example:"google"`
	// Category is what a business keeps the system for, which the app groups connectors by.
	Category string `json:"category" enum:"calendar,contacts,payments,cards,banking,accounting,payroll,communication,email,signatures,files,maps,developer,support,commerce,tax" doc:"What a business keeps the system for, which connectors are grouped by: calendar, contacts, payments, cards (corporate cards and spend), banking, accounting, payroll (and HR), communication (messaging and calls), email (and marketing), signatures, files, maps (the tiles every map is drawn from), developer (tools), support, commerce or tax." example:"calendar"`
	// Planned marks a connector to come: listed, never connectable yet.
	Planned bool `json:"planned" doc:"Whether it's planned and not built yet: listed so a workspace sees what's coming, with available false, and refused if connected." example:"false"`
	// Capabilities and Owners are what it does, and whose its connections may be.
	Capabilities []string `json:"capabilities" nullable:"false" enum:"calendar,contacts" doc:"What it does: calendar syncs a member's calendar both ways; contacts imports contacts once." example:"[\"calendar\"]"`
	Owners       []string `json:"owners" nullable:"false" enum:"member,workspace" doc:"Whose its connections may be: member, a member's own, linked among their connected accounts; workspace, the workspace's, among its integrations." example:"[\"member\"]"`
	Description  string   `json:"description" doc:"What it does, in a sentence." example:"Your busy times block your availability, and bookings assigned to you appear on your Google Calendar."`
	// Test marks a test connector: backed by a built-in fake provider, its data made up.
	Test      bool   `json:"test" doc:"Whether it's a test connector: backed by a built-in test provider, with no account anywhere, and everything it syncs or imports is made-up test data, marked as such. Only on servers whose operator turned test providers on." example:"false"`
	Publisher string `json:"publisher" doc:"Who publishes it." example:"Harbinger"`
	// Asks is what it asks for at the other system, in words, each with why.
	Asks []string `json:"asks" nullable:"false" doc:"What it asks for at the other system, each with why, as the connect screen says it." example:"[\"See and change events on your calendars, to read when you're busy and add what's assigned to you\"]"`
	// Available says whether it can be connected on this server; Unavailable says why not, when it can't.
	Available   bool          `json:"available" doc:"Whether it can be connected on this server. A connector whose provider's OAuth app the server's operator hasn't set up is still listed, with available false and why in unavailable." example:"true"`
	Unavailable *Availability `json:"unavailable" doc:"Why it can't be connected, and what the server's operator sets to change that; null when it's available."`
	// scopes are what it asks the provider for.
	scopes []string
}

// Has says whether c has the capability.
func (c Connector) Has(capability string) bool { return slices.Contains(c.Capabilities, capability) }

// Supports says whether c's connections may be owner's.
func (c Connector) Supports(owner string) bool { return slices.Contains(c.Owners, owner) }

// catalog is every connector the binary has.
var catalog = []Connector{
	{Slug: "google-calendar", Name: "Google Calendar", Provider: providerGoogle, Category: CategoryCalendar,
		Capabilities: []string{CapabilityCalendar},
		Owners:       []string{OwnerMember}, Publisher: "Harbinger",
		Description: "Your busy times block your availability, and what's assigned to you appears on your Google " +
			"Calendar.",
		Asks: []string{"Your Google account's address, to show which account is connected",
			"See and change events on your calendars, to read when you're busy and add what's assigned to you"},
		scopes: []string{"openid", "email", "https://www.googleapis.com/auth/calendar.events"}},
	{Slug: "microsoft-calendar", Name: "Microsoft 365 calendar", Provider: providerMicrosoft, Category: CategoryCalendar,
		Capabilities: []string{CapabilityCalendar}, Owners: []string{OwnerMember}, Publisher: "Harbinger",
		Description: "Your busy times block your availability, and what's assigned to you appears on your Outlook " +
			"calendar.",
		Asks: []string{"Your Microsoft account's address, to show which account is connected",
			"Read and write your calendars, to read when you're busy and add what's assigned to you",
			"Stay connected, to keep your calendar in sync while you're away"},
		scopes: []string{"openid", "email", "offline_access", "User.Read", "Calendars.ReadWrite"}},
	{Slug: "google-contacts", Name: "Google Contacts", Provider: providerGoogle, Category: CategoryContacts,
		Capabilities: []string{CapabilityContacts},
		Owners:       []string{OwnerWorkspace}, Publisher: "Harbinger",
		Description: "Import your Google contacts into the workspace's Contacts, previewed first.",
		Asks: []string{"Your Google account's address, to show which account is connected",
			"See your contacts, to import them"},
		scopes: []string{"openid", "email", "https://www.googleapis.com/auth/contacts.readonly"}},
	{Slug: "microsoft-contacts", Name: "Microsoft 365 contacts", Provider: providerMicrosoft, Category: CategoryContacts,
		Capabilities: []string{CapabilityContacts}, Owners: []string{OwnerWorkspace}, Publisher: "Harbinger",
		Description: "Import your Outlook contacts into the workspace's Contacts, previewed first.",
		Asks: []string{"Your Microsoft account's address, to show which account is connected",
			"Read your contacts, to import them", "Stay connected, to import again later"},
		scopes: []string{"openid", "email", "offline_access", "User.Read", "Contacts.Read"}},
}

// connectorBySlug is the catalog's connector with this slug.
func connectorBySlug(slug string) (Connector, bool) {
	all := slices.Concat(catalog, testConnectors, planned)
	i := slices.IndexFunc(all, func(c Connector) bool { return c.Slug == slug })
	if i < 0 {
		return Connector{}, false
	}
	return all[i], true
}

// calendarConnectors are the slugs of the connectors that sync calendars.
func calendarConnectors() []string {
	var out []string
	for _, c := range catalog {
		if c.Has(CapabilityCalendar) {
			out = append(out, c.Slug)
		}
	}
	return out
}

// Availability is why a connector can't be connected on this server, for people and the AI alike.
type Availability struct {
	Reason string `json:"reason" doc:"Why, in a few words, as the app shows it." example:"Not set up on this Harbinger yet"`
	Note   string `json:"note" doc:"What the server's operator does to make it available, in a sentence." example:"The server's operator sets GOOGLE_OAUTH_CLIENT_ID and GOOGLE_OAUTH_CLIENT_SECRET, from an OAuth app registered with Google (the self-hosting guide's Connectors page)."`
	// Settings names the settings that make it available, never their values.
	Settings []string `json:"settings" nullable:"false" doc:"The settings the server's operator sets to make it available: their names, never their values." example:"[\"GOOGLE_OAUTH_CLIENT_ID\",\"GOOGLE_OAUTH_CLIENT_SECRET\"]"`
}

// notSetUp is why a connector whose provider's OAuth app the server hasn't been given can't be connected.
const notSetUp = "Not set up on this Harbinger yet"

// providerSettings are the settings that give the server each provider's OAuth app (internal/config's
// LoadConnectors).
var providerSettings = map[string][]string{
	providerGoogle:    {"GOOGLE_OAUTH_CLIENT_ID", "GOOGLE_OAUTH_CLIENT_SECRET"},
	providerMicrosoft: {"MICROSOFT_OAUTH_CLIENT_ID", "MICROSOFT_OAUTH_CLIENT_SECRET"},
}

// configured says whether the install can connect c: it has c's provider's OAuth app.
func (s *Service) configured(c Connector) bool {
	p, ok := s.providers[c.Provider]
	return ok && p.Configured()
}

// availability is why c can't be connected on this server, or nil when it can.
func (s *Service) availability(c Connector) *Availability {
	if c.Planned {
		return &Availability{Reason: comingSoon, Note: "Harbinger doesn't connect to " + c.Name + " yet: it's planned.",
			Settings: []string{}}
	}
	if s.configured(c) {
		return nil
	}
	settings := slices.Clone(providerSettings[c.Provider])
	if settings == nil {
		settings = []string{}
	}
	note := "The server's operator sets up " + providerName(c) + "'s OAuth app (the self-hosting guide's " +
		"Connectors page)."
	if len(settings) > 0 {
		note = "The server's operator sets " + strings.Join(settings, " and ") + ", from an OAuth app registered " +
			"with " + providerName(c) + " (the self-hosting guide's Connectors page)."
	}
	return &Availability{Reason: notSetUp, Note: note, Settings: settings}
}

// notAvailable is the 422 for connecting c when it can't be connected: the catalog's reason and note.
func notAvailable(c Connector, why *Availability) error {
	detail := "isn't set up on this Harbinger yet"
	if c.Planned {
		detail = "isn't built yet"
	}
	return httpapi.NewError(http.StatusUnprocessableEntity, c.Name+" can't be connected: it's "+
		strings.ToLower(why.Reason[:1])+why.Reason[1:]+". "+why.Note,
		&huma.ErrorDetail{Location: "body.connector", Message: detail, Value: c.Slug})
}

// provider is c's provider.
func (s *Service) provider(c Connector) Provider { return s.providers[c.Provider] }

type listConnectorsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listConnectorsOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Connector `nullable:"false"`
}

func (s *Service) registerCatalog(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-connectors", Security: auth.User(scope.ConnectionsRead),
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodGet, Path: "/workspaces/{" + httpapi.WorkspaceParam + "}/connectors", Tags: []string{"Connections"},
		Summary: "List the connectors",
		Description: "Every connector this server has, for any member: what each connects to, what it does, whose " +
			"its connections are (a member's own, or the workspace's), what it asks for at the other system and why, " +
			"and whether it's `available` on this server. A connector whose provider's OAuth app the server's operator " +
			"hasn't set up is listed all the same, with `available` false and `unavailable` saying why and which " +
			"settings make it available, so the app and the AI read the same answer before anyone tries to connect it.",
	}, func(ctx context.Context, in *listConnectorsInput) (*listConnectorsOutput, error) {
		if _, _, err := caller(ctx); err != nil {
			return nil, err
		}
		var after string
		has, err := in.After(ctx, &after)
		if err != nil {
			return nil, err
		}
		out := make([]Connector, 0, len(catalog))
		for _, c := range s.catalog() {
			if has {
				has = c.Slug != after // the catalog's order is fixed: start after the cursor's
				continue
			}
			c.Unavailable = s.availability(c)
			c.Available = c.Unavailable == nil
			c.Asks, c.Capabilities, c.Owners = slices.Clone(c.Asks), slices.Clone(c.Capabilities), slices.Clone(c.Owners)
			out = append(out, c)
		}
		out = out[:min(len(out), int(in.Fetch()))]
		page, link, err := httpapi.Paginate(ctx, in.Page, out, func(c Connector) any { return c.Slug })
		if err != nil {
			return nil, err
		}
		return &listConnectorsOutput{Link: link, Body: page}, nil
	})
}
