package httpapi

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// Space is where a resource's name is given out: the API's root, a workspace, the signed-in person's account, or the
// operators' console. A name is the first segment of a path after its space (customers in
// /workspaces/{workspaceId}/customers/{customerId}/places), and the same name in two spaces is two names.
type Space string

// The spaces, each a path prefix. A path that is a space's own (/workspaces/{workspaceId}, /users/me) is its root
// name's: workspaces, users.
const (
	Root      Space = "/"
	Workspace Space = "/workspaces/{" + WorkspaceParam + "}/"
	Account   Space = "/users/me/"
	Operator  Space = "/operator/"
)

// Resource is a name given to the one service that serves it, and every path under it. Name is a single segment
// (customers) or, for a sub-resource the design gives to a service other than its parent's, the path to it from the
// space (objects/{objectId}/records). App is the first-party app the service is, by its slug in the official catalog,
// or "" for the core's.
type Resource struct {
	Space   Space
	Name    string
	Service string
	App     string
}

// Registry is the names given out, each once.
type Registry []Resource

// Resources is every top-level resource name in the API and the service it's given to: the one place one is given
// out, so two services, or two apps, can never claim the same path and break each other. A service's operations under
// a name that isn't here, or is another's, stop the API starting (ClaimResources). A sub-resource (customers'
// /customers/{customerId}/places) is its parent's and needs no line; one served by another service does, and nothing
// else may add one. Names the core's designs have planned are given to the service that will serve them, so no app
// takes one first. Third-party apps never have paths under the API's: they're reached on their own servers. A test
// with services of its own gives them their names in its package's init, never anywhere else.
var Resources = Registry{
	// The API's root.
	{Root, "apps", "apps", ""},
	{Root, "authorization-requests", "apps", ""},
	{Root, "authorized-apps", "apps", ""},
	{Root, "billing-events", "billing", ""},
	{Root, "installable-apps", "apps", ""},
	{Root, "invitations", "tenants", ""},
	{Root, "joinable-workspaces", "tenants", ""},
	{Root, "operator", "identity", ""}, // the operators' console's space: its own paths are below
	{Root, "operator-sessions", "identity", ""},
	{Root, "personal-access-tokens", "identity", ""},
	{Root, "plans", "tenants", ""},
	{Root, "scopes", "identity", ""},
	{Root, "sessions", "identity", ""},
	{Root, "sign-in-codes", "identity", ""},
	{Root, "sign-ups", "identity", ""},
	{Root, "sso-callbacks", "identity", ""},
	{Root, "sso-connections", "tenants", ""},
	{Root, "sso-discoveries", "identity", ""},
	{Root, "sso-recovery-sessions", "identity", ""},
	{Root, "sso-sign-ins", "identity", ""},
	{Root, "users", "identity", ""}, // /users/me, and the account's space below it
	{Root, "webhook-event-types", "webhooks", ""},
	{Root, "workspace-joins", "tenants", ""},
	{Root, "workspaces", "tenants", ""}, // /workspaces and /workspaces/{workspaceId}, and the workspace's space
	{Root, "connection-notifications", "connectors", ""},
	{Root, "field-types", "objects", ""},
	{Root, "payment-events", "payments", ""},
	// A quote as its customer reaches it, by the link it was sent: no session, the link's token alone.
	{Root, "quote-links", "quotes", "quotes"},
	// Planned: docs/engineering/marketplace.md.
	{Root, "categories", "apps", ""},
	{Root, "listing-categories", "apps", ""},
	{Root, "listings", "apps", ""},
	{Root, "publishers", "apps", ""},
	// Planned: docs/engineering/notifications.md.
	{Root, "notification-types", "notifications", ""},
	// Planned: docs/engineering/permissions.md.
	{Root, "permissions", "tenants", ""},
	// Planned: docs/engineering/forms-portal-documents.md.
	{Root, "forms", "portal", ""},

	// The signed-in person's account: /users/me/...
	{Account, "avatars", "identity", ""},
	{Account, "deletion-checks", "identity", ""},
	{Account, "emails", "identity", ""},
	{Account, "exports", "identity", ""},
	{Account, "notification-settings", "identity", ""},
	{Account, "passkey-registrations", "identity", ""},
	{Account, "passkeys", "identity", ""},
	{Account, "password", "identity", ""},
	{Account, "security-events", "securitylog", ""},
	// Planned: docs/engineering/notifications.md.
	{Account, "notification-counts", "notifications", ""},
	{Account, "notification-preferences", "notifications", ""},

	// The operators' console: /operator/...
	{Operator, "ai-costs", "ai", ""},
	{Operator, "confirmations", "identity", ""},
	{Operator, "operator-events", "securitylog", ""},
	{Operator, "operators", "identity", ""},
	{Operator, "people", "identity", ""},
	{Operator, "workspaces", "tenants", ""},
	{Operator, "workspaces/{workspaceId}/ai-usage-periods", "ai", ""},

	// A workspace: /workspaces/{workspaceId}/...
	{Workspace, "access-tokens", "tenants", ""},
	{Workspace, "ai-policy", "ai", ""},
	{Workspace, "ai-usage-periods", "ai", ""},
	{Workspace, "apps", "apps", ""},
	{Workspace, "authorized-apps", "apps", ""},
	{Workspace, "available-apps", "apps", ""},
	{Workspace, "billing-periods", "billing", ""},
	{Workspace, "contacts", "contacts", "contacts"},
	{Workspace, "conversations", "ai", ""},
	{Workspace, "customer-places", "customers", "customers"},
	{Workspace, "customer-roles", "customers", "customers"},
	{Workspace, "customers", "customers", "customers"},
	{Workspace, "deals", "sales", "pipeline"},
	{Workspace, "domains", "tenants", ""},
	{Workspace, "entitlements", "tenants", ""},
	{Workspace, "exports", "exports", ""},
	{Workspace, "imports", "exports", ""},
	{Workspace, "installation-requests", "apps", ""},
	{Workspace, "installations", "apps", ""},
	{Workspace, "invitations", "tenants", ""},
	{Workspace, "legal-holds", "tenants", ""},
	{Workspace, "listings", "apps", ""},
	{Workspace, "members", "tenants", ""},
	{Workspace, "payment-method-setups", "billing", ""},
	{Workspace, "payment-methods", "billing", ""},
	{Workspace, "pipelines", "sales", "pipeline"},
	{Workspace, "scim-requests", "tenants", ""},
	{Workspace, "scim-tests", "tenants", ""},
	{Workspace, "scim-tokens", "tenants", ""},
	{Workspace, "security-events", "securitylog", ""},
	{Workspace, "setup-plan", "apps", ""},
	{Workspace, "setup-recommendations", "apps", ""},
	{Workspace, "sso-connection", "tenants", ""},
	{Workspace, "teams", "tenants", ""},
	{Workspace, "webhooks", "webhooks", ""},
	// The reference service's, which no environment runs. A record's notes (docs/engineering/records-life.md) are
	// activity's: the reference moves to another name when they're built.
	{Workspace, "notes", "example", ""},
	// Agreements, and the occurrences they promise.
	{Workspace, "agreements", "agreements", "agreements"},
	{Workspace, "occurrences", "agreements", "agreements"},
	// Application records, and the jurisdictions whose rules they keep.
	{Workspace, "application-records", "applicationrecords", ""},
	{Workspace, "jurisdictions", "applicationrecords", ""},
	// The catalog: what a business sells.
	{Workspace, "catalog-items", "catalog", "catalog"},
	// Connectors: connections to the tools a business keeps, and what they sync.
	{Workspace, "busy-times", "connectors", ""},
	{Workspace, "calendar-entries", "connectors", ""},
	{Workspace, "connection-callbacks", "connectors", ""},
	{Workspace, "connection-requests", "connectors", ""},
	{Workspace, "connections", "connectors", ""},
	{Workspace, "connectors", "connectors", ""},
	// Messaging: what a workspace sends the people it deals with, and what they've agreed to receive.
	{Workspace, "consent-states", "messaging", ""},
	{Workspace, "consents", "messaging", ""},
	{Workspace, "message-senders", "messaging", ""},
	{Workspace, "message-templates", "messaging", ""},
	{Workspace, "messages", "messaging", ""},
	{Workspace, "messaging-settings", "messaging", ""},
	// Objects, their fields and records (docs/engineering/objects-and-fields.md). An object's records are records'.
	{Workspace, "configuration-revisions", "objects", ""},
	{Workspace, "objects", "objects", ""},
	{Workspace, "objects/{objectId}/record-changes", "records", ""},
	{Workspace, "objects/{objectId}/record-upserts", "records", ""},
	{Workspace, "objects/{objectId}/records", "records", ""},
	{Workspace, "record-batches", "records", ""},
	{Workspace, "records", "records", ""},
	// Places: the workspace's addresses, each one place with its stored point, and suggestions while typing one.
	{Workspace, "address-searches", "places", ""},
	{Workspace, "address-suggestions", "places", ""},
	{Workspace, "addresses", "places", ""},
	// Routing: territories and a day's routes.
	{Workspace, "route-plans", "routing", "routing"},
	{Workspace, "territories", "routing", "routing"},
	// Scheduling: bookings of resources, and the slots open for them.
	{Workspace, "bookings", "scheduling", "scheduling"},
	{Workspace, "open-slots", "scheduling", "scheduling"},
	{Workspace, "resources", "scheduling", "scheduling"},
	// Planned: docs/engineering/records-life.md. A record's files, activity and tasks are their services'.
	{Workspace, "comments", "activity", ""},
	{Workspace, "file-links", "files", ""},
	{Workspace, "files", "files", ""},
	{Workspace, "objects/{objectId}/records/{recordId}/attachments", "files", ""},
	{Workspace, "objects/{objectId}/records/{recordId}/comments", "activity", ""},
	{Workspace, "objects/{objectId}/records/{recordId}/followers", "activity", ""},
	{Workspace, "objects/{objectId}/records/{recordId}/notes", "activity", ""},
	{Workspace, "objects/{objectId}/records/{recordId}/tasks", "tasks", ""},
	{Workspace, "objects/{objectId}/records/{recordId}/timeline-entries", "activity", ""},
	{Workspace, "objects/{objectId}/record-tags", "records", ""},
	{Workspace, "tags", "records", ""},
	{Workspace, "task-batches", "tasks", ""},
	{Workspace, "tasks", "tasks", ""},
	{Workspace, "timeline-entries", "activity", ""},
	// Planned: docs/engineering/search.md, and saved views, docs/engineering/filters.md.
	{Workspace, "search", "search", ""},
	{Workspace, "views", "search", ""},
	// Reporting: reports over the apps' events, and dashboards of their cards; goals and metrics are planned
	// (docs/engineering/reporting.md).
	{Workspace, "dashboards", "reporting", ""},
	{Workspace, "goals", "reporting", ""},
	{Workspace, "metrics", "reporting", ""},
	{Workspace, "reports", "reporting", ""},
	// Planned: docs/engineering/notifications.md.
	{Workspace, "notification-stream", "notifications", ""},
	{Workspace, "notification-threads", "notifications", ""},
	{Workspace, "notifications", "notifications", ""},
	// Workflows (docs/engineering/workflows.md): workflows, their runs, and the triggers and actions they can use,
	// served; apps' events and approvals, planned (docs/engineering/approvals.md).
	{Workspace, "app-events", "workflows", ""},
	{Workspace, "approval-delegations", "workflows", ""},
	{Workspace, "approval-policies", "workflows", ""},
	{Workspace, "approval-requests", "workflows", ""},
	{Workspace, "workflow-actions", "workflows", ""},
	{Workspace, "workflow-runs", "workflows", ""},
	{Workspace, "workflow-triggers", "workflows", ""},
	{Workspace, "workflows", "workflows", ""},
	// Planned: docs/engineering/permissions.md.
	{Workspace, "permissions", "tenants", ""},
	{Workspace, "roles", "tenants", ""},
	// Planned: docs/engineering/locale-and-offline.md.
	{Workspace, "batches", "sync", ""},
	{Workspace, "changes", "sync", ""},
	{Workspace, "devices", "sync", ""},
	// Planned: a workspace's events, from the event spine (docs/engineering/events.md).
	{Workspace, "events", "events", ""},
	// Planned: docs/engineering/forms-portal-documents.md.
	{Workspace, "documents", "documents", ""},
	{Workspace, "envelopes", "documents", ""},
	{Workspace, "forms", "portal", ""},
	// Planned: docs/engineering/marketplace.md.
	{Workspace, "publisher", "apps", ""},
	{Workspace, "tool-calls", "apps", ""},
	{Workspace, "jobs", "fieldservice", "field-service"},
	{Workspace, "visits", "fieldservice", "field-service"},
	// Payments: the workspace's payment provider, its customers' payment methods, payments and refunds.
	{Workspace, "customer-payment-methods", "payments", ""},
	{Workspace, "customer-payment-setups", "payments", ""},
	{Workspace, "payment-accounts", "payments", ""},
	{Workspace, "payments", "payments", ""},
	// Invoicing: invoices, what's applied to them, and what customers owe.
	{Workspace, "customer-balances", "invoicing", "invoicing"},
	{Workspace, "invoice-batches", "invoicing", "invoicing"},
	{Workspace, "invoices", "invoicing", "invoicing"},
	{Workspace, "invoicing-settings", "invoicing", "invoicing"},
	{Workspace, "receivables", "invoicing", "invoicing"},
	{Workspace, "tax-rates", "invoicing", "invoicing"},
	// Quotes: priced offers to customers, sent, then accepted and signed, or declined.
	{Workspace, "quotes", "quotes", "quotes"},
}

// spaces are the spaces other than the root, each tried before it.
var spaces = []Space{Workspace, Account, Operator}

// locate is the space a path is in and its segments after it: /workspaces/{workspaceId}/customers is customers in
// the workspace's, and /workspaces/{workspaceId} itself is workspaces/{workspaceId} in the root's.
func locate(path string) (Space, []string) {
	for _, s := range spaces {
		if rest, ok := strings.CutPrefix(path, string(s)); ok && rest != "" {
			return s, strings.Split(rest, "/")
		}
	}
	rest := strings.TrimPrefix(path, "/")
	if rest == "" {
		return Root, nil
	}
	return Root, strings.Split(rest, "/")
}

// Of is the resource a path is under: the longest name in its space it starts with.
func (rs Registry) Of(path string) (Resource, bool) {
	space, segs := locate(path)
	var found Resource
	var longest int
	for _, r := range rs {
		name := strings.Split(r.Name, "/")
		if r.Space == space && len(name) > longest && len(name) <= len(segs) && slices.Equal(name, segs[:len(name)]) {
			found, longest = r, len(name)
		}
	}
	return found, longest > 0
}

// Claim says why service may not serve an operation at path, or nil if it may: its name must be given to service.
func (rs Registry) Claim(service, path string) error {
	r, ok := rs.Of(path)
	switch {
	case !ok:
		return fmt.Errorf("%s is under no name given out: give its name to %s in httpapi.Resources", path, service)
	case service == "":
		return fmt.Errorf("%s is the %s service's, but no service registered it", path, r.Service)
	case r.Service != service:
		return fmt.Errorf("%s is under %s, the %s service's: services keep to their own paths", path,
			r.Space.path(r.Name), r.Service)
	}
	return nil
}

// path is the path name has in s.
func (s Space) path(name string) string { return string(s) + name }

var (
	kebabName   = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	paramName   = regexp.MustCompile(`^\{[a-z][A-Za-z0-9]*Id\}$`)
	serviceName = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
)

// Check says what's wrong with the registry, or nil: each name is given out once, in a space, to a service named as
// services are; it's kebab-case, and a sub-resource's path names its parents' IDs ({objectId}) and is under another
// service's name, the one case it's needed.
func (rs Registry) Check() error {
	var errs []error
	seen := map[string]bool{}
	for _, r := range rs {
		at := r.Space.path(r.Name)
		if seen[at] {
			errs = append(errs, fmt.Errorf("%s is given out twice", at))
		}
		seen[at] = true
		if !slices.Contains(spaces, r.Space) && r.Space != Root {
			errs = append(errs, fmt.Errorf("%s: %q isn't a space", at, r.Space))
		}
		if !serviceName.MatchString(r.Service) {
			errs = append(errs, fmt.Errorf("%s: %q isn't a service's name", at, r.Service))
		}
		if r.App != "" && !kebabName.MatchString(r.App) {
			errs = append(errs, fmt.Errorf("%s: %q isn't an app's slug", at, r.App))
		}
		segs := strings.Split(r.Name, "/")
		for i, seg := range segs {
			if !kebabName.MatchString(seg) && (i%2 == 0 || !paramName.MatchString(seg)) {
				errs = append(errs, fmt.Errorf("%s: %q isn't a kebab-case name, or a parent's ID", at, seg))
			}
		}
		if len(segs) > 1 {
			parent, ok := rs.Of(r.Space.path(strings.Join(segs[:len(segs)-1], "/")))
			if !ok || parent.Service == r.Service {
				errs = append(errs, fmt.Errorf("%s: a sub-resource needs a line only under another service's name", at))
			}
		}
	}
	return errors.Join(errs...)
}

// ClaimResources makes api refuse, as it starts, an operation outside its service's names in rs (Registry.Claim),
// as it refuses one without a summary (requireDocs). It returns how to register a service's operations: as service,
// whose names they must be under.
func ClaimResources(api huma.API, rs Registry) func(service string, register func()) {
	var current string
	api.OpenAPI().OnAddOperation = append(api.OpenAPI().OnAddOperation, func(_ *huma.OpenAPI, op *huma.Operation) {
		if err := rs.Claim(current, op.Path); err != nil {
			panic("httpapi: operation " + op.OperationID + ": " + err.Error())
		}
	})
	return func(service string, register func()) {
		current = service
		defer func() { current = "" }()
		register()
	}
}
