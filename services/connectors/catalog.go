package connectors

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
)

// A connector is one of Harbinger's apps that connects a workspace to another system: its slug, the provider it
// speaks to, what it does (its capability), whose a connection is, and what it asks for at the other system, each
// with why. The definitions are the binary's, as every first-party app's manifest is
// (docs/engineering/marketplace.md#harbingers-own-apps): once first-party apps are written into the registry at
// migrate, each becomes its app's manifest, and a connection gains its installation.

// The capabilities a connector has: what Harbinger does over its connections.
const (
	// CapabilityCalendar syncs a member's calendar both ways: their busy times in, the entries apps put on their
	// calendar out.
	CapabilityCalendar = "calendar"
	// CapabilityContacts imports contacts, once, previewed first.
	CapabilityContacts = "contacts"
)

// Whose a connection is.
const (
	// OwnerMember is a member's own: their calendar. Only they connect, test and sync it; the workspace's owners and
	// admins see it, and may disconnect it.
	OwnerMember = "member"
	// OwnerWorkspace is the workspace's: connected, tested and disconnected by its owners and admins.
	OwnerWorkspace = "workspace"
)

// Connector is a connector, as the catalog lists it.
type Connector struct {
	Slug        string `json:"slug" doc:"The connector's slug, its app's." example:"google-calendar"`
	Name        string `json:"name" doc:"Its name, naming the system it connects to." example:"Google Calendar"`
	Provider    string `json:"provider" enum:"google,microsoft,test" doc:"Who it connects to: the provider whose OAuth app the install registers, or test, the built-in test provider." example:"google"`
	Capability  string `json:"capability" enum:"calendar,contacts" doc:"What it does: calendar syncs a member's calendar both ways; contacts imports contacts once." example:"calendar"`
	Owner       string `json:"owner" enum:"member,workspace" doc:"Whose its connections are: a member's own, or the workspace's." example:"member"`
	Description string `json:"description" doc:"What it does, in a sentence." example:"Your busy times block your availability, and bookings assigned to you appear on your Google Calendar."`
	// Test marks a test connector: backed by a built-in fake provider, its data made up.
	Test      bool   `json:"test" doc:"Whether it's a test connector: backed by a built-in test provider, with no account anywhere, and everything it syncs or imports is made-up test data, marked as such. Only on servers whose operator turned test providers on." example:"false"`
	Publisher string `json:"publisher" doc:"Who publishes it." example:"Harbinger"`
	// Asks is what it asks for at the other system, in words, each with why.
	Asks []string `json:"asks" nullable:"false" doc:"What it asks for at the other system, each with why, as the connect screen says it." example:"[\"See and change events on your calendars, to read when you're busy and add what's assigned to you\"]"`
	// Configured says whether the install has the provider's OAuth app: without it, it can't be connected.
	Configured bool `json:"configured" doc:"Whether this server has the provider's OAuth app: false is not configured on this server, and it can't be connected until its operator sets it up." example:"true"`
	// scopes are what it asks the provider for.
	scopes []string
}

// catalog is every connector the binary has.
var catalog = []Connector{
	{Slug: "google-calendar", Name: "Google Calendar", Provider: providerGoogle, Capability: CapabilityCalendar,
		Owner: OwnerMember, Publisher: "Harbinger",
		Description: "Your busy times block your availability, and what's assigned to you appears on your Google " +
			"Calendar.",
		Asks: []string{"Your Google account's address, to show which account is connected",
			"See and change events on your calendars, to read when you're busy and add what's assigned to you"},
		scopes: []string{"openid", "email", "https://www.googleapis.com/auth/calendar.events"}},
	{Slug: "microsoft-calendar", Name: "Microsoft 365 calendar", Provider: providerMicrosoft,
		Capability: CapabilityCalendar, Owner: OwnerMember, Publisher: "Harbinger",
		Description: "Your busy times block your availability, and what's assigned to you appears on your Outlook " +
			"calendar.",
		Asks: []string{"Your Microsoft account's address, to show which account is connected",
			"Read and write your calendars, to read when you're busy and add what's assigned to you",
			"Stay connected, to keep your calendar in sync while you're away"},
		scopes: []string{"openid", "email", "offline_access", "User.Read", "Calendars.ReadWrite"}},
	{Slug: "google-contacts", Name: "Google Contacts", Provider: providerGoogle, Capability: CapabilityContacts,
		Owner: OwnerWorkspace, Publisher: "Harbinger",
		Description: "Import your Google contacts into the workspace's Contacts, previewed first.",
		Asks: []string{"Your Google account's address, to show which account is connected",
			"See your contacts, to import them"},
		scopes: []string{"openid", "email", "https://www.googleapis.com/auth/contacts.readonly"}},
	{Slug: "microsoft-contacts", Name: "Microsoft 365 contacts", Provider: providerMicrosoft,
		Capability: CapabilityContacts, Owner: OwnerWorkspace, Publisher: "Harbinger",
		Description: "Import your Outlook contacts into the workspace's Contacts, previewed first.",
		Asks: []string{"Your Microsoft account's address, to show which account is connected",
			"Read your contacts, to import them", "Stay connected, to import again later"},
		scopes: []string{"openid", "email", "offline_access", "User.Read", "Contacts.Read"}},
}

// connectorBySlug is the catalog's connector with this slug.
func connectorBySlug(slug string) (Connector, bool) {
	all := slices.Concat(catalog, testConnectors)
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
		if c.Capability == CapabilityCalendar {
			out = append(out, c.Slug)
		}
	}
	return out
}

// configured says whether the install can connect c: it has c's provider's OAuth app.
func (s *Service) configured(c Connector) bool {
	p, ok := s.providers[c.Provider]
	return ok && p.Configured()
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
		Method: http.MethodGet, Path: "/workspaces/{" + httpapi.WorkspaceParam + "}/connectors", Tags: []string{"Connections"},
		Summary: "List the connectors",
		Description: "Every connector this server has, for any member: what each connects to, what it does, whose " +
			"its connections are (a member's own, or the workspace's), what it asks for at the other system and why, " +
			"and whether it's `configured`: a connector whose provider's OAuth app the server hasn't been given is " +
			"listed, and can't be connected until its operator sets it up.",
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
			c.Configured = s.configured(c)
			c.Asks = slices.Clone(c.Asks)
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
