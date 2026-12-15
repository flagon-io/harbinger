// Package customers is the Customers foundation app: the commercial relationship, an account held by a person or an
// organization, with its places and the contacts who act for it (docs/product/core-and-apps.md#foundation-apps).
// Every workspace has it. It's built as an app in every way: its own service and schema, and a client (client) other
// apps reach it through. It requires Contacts, whose contacts it names by ID and checks through Contacts' client,
// never its tables.
//
// A customer is held by one contact, a person or an organization, its kind copied from the contact. Its places are
// where work happens for it, apart from where its bills go, each an address and notes. Contacts hold roles on it:
// primary, admin, billing, authorized and read-only.
//
// Every write is offline-ready, as Contacts' are (docs/engineering/architecture.md#offline-ready-writes): client-made
// IDs, Idempotency-Key on every write, versions with If-Match, tombstones and a changes feed per object. Every change
// goes through one path (write), where permission checks and change events join it.
package customers

import (
	"bytes"
	"context"
	"embed"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/customers/internal/store"
	placesclient "github.com/flagon-io/harbinger/services/places/client"
)

// Name is the service's name and its schema's.
const Name = "customers"

//go:embed migrations/*.sql
var migrations embed.FS

// Contacts is how the service checks the contacts a customer names: Contacts' client.
type Contacts interface {
	Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact, error)
}

// Places is how the service finds a place's address, and its stored point, in Places: Places' client.
type Places interface {
	Resolve(ctx context.Context, workspace uuid.UUID, a placesclient.Entered, by *uuid.UUID) (placesclient.Address, error)
}

// Service is the customers service.
type Service struct {
	pool     *pgxpool.Pool
	keys     *idempotency.Keys
	contacts Contacts
	places   Places
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool, keys: idempotency.New(pool, Name)} }

// WithContacts hands the service Contacts' client, which it checks the contacts customers name through.
func (s *Service) WithContacts(c Contacts) *Service { s.contacts = c; return s }

// WithPlaces hands the service Places' client, which each place's address resolves through: the place then names
// its address there, and takes its point from it, or from a person's entrance pin within the address's radius.
// Without it, a place keeps the point it's given, as entered.
func (s *Service) WithPlaces(p Places) *Service { s.places = p; return s }

// Objects implements service.Objects: the customer, so files and a record's life attach to customers by reference.
func (s *Service) Objects() (string, []fields.Object) {
	return customersclient.App, customersclient.Objects()
}

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

const (
	customers = "/workspaces/{" + httpapi.WorkspaceParam + "}/customers"
	customer  = customers + "/{customerId}"
	places    = customer + "/places"
	place     = places + "/{placeId}"
	roles     = customer + "/roles"
	role      = roles + "/{roleId}"
	changesOf = "/workspaces/{" + httpapi.WorkspaceParam + "}/"
)

// Roles are the roles a contact may hold on a customer.
var Roles = []string{"primary", "admin", "billing", "authorized", "read_only"}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Customers",
		Description: "The accounts the workspace bills, each held by a person or an organization, with its places " +
			"and the contacts who act for it."})
	tags := []string{"Customers"}
	// Reads take customers:read and writes customers:write; each is an MCP tool, but for the changes feeds, and
	// keeps the permission it names (client/permissions.go).
	reg := func(op huma.Operation) huma.Operation {
		op.Tags, op.Security = tags, auth.User(scope.CustomersWrite)
		tool := httpapi.Tool()
		if op.Method == http.MethodGet {
			op.Security = auth.User(scope.CustomersRead)
		}
		if strings.HasSuffix(op.Path, "/changes") {
			tool = httpapi.NotTool(httpapi.ChangesFeed)
		}
		op.Extensions = httpapi.Extensions(op.Extensions, tool)
		return op
	}
	writes := func(op huma.Operation) huma.Operation { return s.keys.Accept(api, reg(op)) }

	huma.Register(api, writes(huma.Operation{
		OperationID: "create-customer", Method: http.MethodPost, Path: customers, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("customers.customer:create"),
		Summary:    "Create a customer",
		Description: "Makes a customer held by `contact_id`, one of the workspace's contacts, a person or an " +
			"organization: the customer's `kind` is the contact's. `name` is the contact's unless given. `currency` " +
			"is an ISO 4217 code. Send `id`, a customer TypeID you made (UUIDv7), to create it offline: the same " +
			"create again answers the customer as it is (200), a different one with that ID is 409. Send an " +
			"`Idempotency-Key` to retry safely. Answers the customer, its path in `Location`.",
	}), s.createCustomer)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-customers", Method: http.MethodGet, Path: customers,
		Extensions: httpapi.Permission("customers.customer:read"),
		Summary:    "List customers",
		Description: "The workspace's customers, by name (A to Z), a page at a time, the next page's URL in `Link`. " +
			"`q` finds names containing it, case aside; `contact_id` keeps the customers that contact holds or " +
			"has a role on; `id`, repeated, fetches up to 100 by ID. Changes nothing.",
	}), s.listCustomers)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-customer-changes", Method: http.MethodGet, Path: customers + "/changes",
		Extensions: httpapi.Permission("customers.customer:read"),
		Summary:    "List changes to customers",
		Description: "The changes feed, for keeping a copy in step: every customer created, changed or deleted " +
			"since `cursor`, at its current version, in the order written; a deleted one has `deleted_at` set. " +
			"Follow `Link`; an empty page means you're caught up, and its `Link` is where to ask again. Changes nothing.",
	}), s.customerChanges)
	huma.Register(api, reg(huma.Operation{
		OperationID: "get-customer", Method: http.MethodGet, Path: customer,
		Extensions: httpapi.Permission("customers.customer:read"),
		Summary:    "Get a customer",
		Description: "One of the workspace's customers, its version in `ETag`. A deleted customer, or another " +
			"workspace's, is 404. Changes nothing.",
	}), s.getCustomer)
	huma.Register(api, writes(huma.Operation{
		OperationID: "update-customer", Method: http.MethodPatch, Path: customer,
		Extensions: httpapi.Permission("customers.customer:edit"),
		Summary:    "Update a customer",
		Description: "Changes the customer's `name`, `currency` or `owner_id`, as a merge patch: a field left out " +
			"stays, one sent as `null` is cleared (`name` can't be). Who holds it never changes. Send the version " +
			"you last saw in `If-Match` to refuse (412) if it changed since. Bumps its `version`. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.updateCustomer)
	huma.Register(api, writes(huma.Operation{
		OperationID: "delete-customer", Method: http.MethodDelete, Path: customer, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("customers.customer:delete"),
		Summary:    "Delete a customer",
		Description: "Moves the customer to the trash, with its places and roles: they leave lists, and the " +
			"changes feeds report them deleted. Deals that name it keep its ID. Deleting one already gone is 204 " +
			"too. Send the version in `If-Match` to refuse (412) if it changed. Send an `Idempotency-Key` to retry safely.",
	}), s.deleteCustomer)

	huma.Register(api, writes(huma.Operation{
		OperationID: "create-place", Method: http.MethodPost, Path: places, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("customers.customer:edit"),
		Summary:    "Add a place to a customer",
		Description: "Adds a place where work happens for the customer: a `label`, an `address` (the country, " +
			"ISO 3166-1 alpha-2, and at least one line are required; the rest as the country uses them), an " +
			"entrance `point` on the map (`{\"latitude\": 39.7447, \"longitude\": -75.5466}`, to six decimals) and " +
			"`notes`, such as how to get in. The address is found or added in the workspace's addresses, and the " +
			"place takes its point from there, with its precision, source and zone; a `point` sent is a person's " +
			"pin, and must be within the address's pin radius of its point (422 otherwise). Send `id`, a place " +
			"TypeID you made (UUIDv7), to create it offline. Send an `Idempotency-Key` to retry safely.",
	}), s.createPlace)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-places", Method: http.MethodGet, Path: places,
		Extensions:  httpapi.Permission("customers.customer:read"),
		Summary:     "List a customer's places",
		Description: "The customer's places, oldest first, a page at a time. Changes nothing.",
	}), s.listPlaces)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-place-changes", Method: http.MethodGet, Path: changesOf + "customer-places/changes",
		Extensions: httpapi.Permission("customers.customer:read"),
		Summary:    "List changes to customers' places",
		Description: "The changes feed of every customer's places: each created, changed or deleted since " +
			"`cursor`, in the order written, a deleted one with `deleted_at` set. Changes nothing.",
	}), s.placeChanges)
	huma.Register(api, reg(huma.Operation{
		OperationID: "get-place", Method: http.MethodGet, Path: place,
		Extensions:  httpapi.Permission("customers.customer:read"),
		Summary:     "Get a customer's place",
		Description: "One of the customer's places, its version in `ETag`. Changes nothing.",
	}), s.getPlace)
	huma.Register(api, writes(huma.Operation{
		OperationID: "update-place", Method: http.MethodPatch, Path: place,
		Extensions: httpapi.Permission("customers.customer:edit"),
		Summary:    "Update a customer's place",
		Description: "Changes the place's `label`, `address` (replaced whole when sent), `point` or `notes`, as a merge " +
			"patch. A new address without a `point` moves the place to the address's point; a `point` is a person's " +
			"pin, within the address's pin radius, and null puts it back on the address's point. Send `If-Match` to " +
			"refuse (412) if it changed since. Send an `Idempotency-Key` to retry safely.",
	}), s.updatePlace)
	huma.Register(api, writes(huma.Operation{
		OperationID: "delete-place", Method: http.MethodDelete, Path: place, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("customers.customer:edit"),
		Summary:    "Remove a customer's place",
		Description: "Moves the place to the trash. Removing one already gone is 204 too. Send `If-Match` to " +
			"refuse (412) if it changed. Send an `Idempotency-Key` to retry safely.",
	}), s.deletePlace)

	huma.Register(api, writes(huma.Operation{
		OperationID: "create-customer-role", Method: http.MethodPost, Path: roles, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("customers.customer:edit"),
		Summary:    "Give a contact a role on a customer",
		Description: "Gives `contact_id`, one of the workspace's contacts, a `role` on the customer: `primary`, " +
			"`admin`, `billing`, `authorized` or `read_only`. A contact may hold several roles, and act for several " +
			"customers; holding the same role twice is 409. Send `id` (UUIDv7) to create it offline. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.createRole)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-customer-roles", Method: http.MethodGet, Path: roles,
		Extensions:  httpapi.Permission("customers.customer:read"),
		Summary:     "List a customer's roles",
		Description: "Who acts for the customer, and as what: its roles, oldest first, a page at a time. Changes nothing.",
	}), s.listRoles)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-customer-role-changes", Method: http.MethodGet, Path: changesOf + "customer-roles/changes",
		Extensions: httpapi.Permission("customers.customer:read"),
		Summary:    "List changes to customers' roles",
		Description: "The changes feed of every customer's roles: each given or removed since `cursor`, in the " +
			"order written, a removed one with `deleted_at` set. Changes nothing.",
	}), s.roleChanges)
	huma.Register(api, writes(huma.Operation{
		OperationID: "delete-customer-role", Method: http.MethodDelete, Path: role, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("customers.customer:edit"),
		Summary:    "Remove a contact's role on a customer",
		Description: "Takes the role away: the contact no longer acts for the customer as it. Removing one " +
			"already gone is 204 too. Send an `Idempotency-Key` to retry safely.",
	}), s.deleteRole)
}

// Customer is a customer as the API shows it.
type Customer struct {
	ID           typeid.CustomerID `json:"id" doc:"The customer's ID."`
	ContactID    typeid.ContactID  `json:"contact_id" doc:"The contact who holds it: a person or an organization."`
	Kind         string            `json:"kind" enum:"person,organization" doc:"Whether a person or an organization holds it." example:"organization"`
	Name         string            `json:"name" doc:"The customer's name." example:"Brightwater Dental"`
	Currency     *string           `json:"currency" nullable:"true" doc:"The ISO 4217 currency it's billed in, or null." example:"USD"`
	OwnerID      *typeid.UserID    `json:"owner_id" nullable:"true" doc:"The member who owns it, or null."`
	CustomFields map[string]any    `json:"custom_fields" doc:"The workspace's own fields, by key. Empty until the workspace defines some." example:"{}"`
	Version      int32             `json:"version" doc:"Bumped by each change; also the ETag, for If-Match." example:"1"`
	CreatedAt    time.Time         `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt    time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
	CreatedBy    *typeid.UserID    `json:"created_by" nullable:"true" doc:"Who created it, or null when no person did."`
	UpdatedBy    *typeid.UserID    `json:"updated_by" nullable:"true" doc:"Who last changed it, or null when no person did."`
	DeletedAt    *time.Time        `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC: set only in the changes feed's tombstones." example:"2026-12-09T10:00:00Z"`
}

// Address is a place's address, as the core's address type has it: the country leads, then the lines and the
// administrative levels, as entered (docs/engineering/time-place-money.md#addresses).
type Address struct {
	Country           string   `json:"country" pattern:"^[A-Z]{2}$" doc:"The country, ISO 3166-1 alpha-2." example:"US"`
	Lines             []string `json:"lines" minItems:"1" maxItems:"5" doc:"The street lines, in order: at least one." example:"[\"1550 Market St\",\"Suite 200\"]"`
	DependentLocality *string  `json:"dependent_locality" required:"false" nullable:"true" maxLength:"100" doc:"A neighbourhood or district, where the country uses one." example:"Capitol Hill"`
	Locality          *string  `json:"locality" required:"false" nullable:"true" maxLength:"100" doc:"The city or town." example:"Denver"`
	Region            *string  `json:"region" required:"false" nullable:"true" maxLength:"100" doc:"The state, province or region." example:"CO"`
	PostalCode        *string  `json:"postal_code" required:"false" nullable:"true" maxLength:"20" doc:"The postal code." example:"80202"`
	SortingCode       *string  `json:"sorting_code" required:"false" nullable:"true" maxLength:"20" doc:"A sorting code, where the country uses one." example:"CEDEX 7"`
}

// GeoPoint is a point on the map as the core's geo_point field keeps it: WGS 84 decimal degrees, as named fields,
// to six decimals (about 11 cm) (docs/engineering/time-place-money.md).
type GeoPoint struct {
	Latitude  float64 `json:"latitude" minimum:"-90" maximum:"90" doc:"Degrees north of the equator, south negative." example:"39.744700"`
	Longitude float64 `json:"longitude" minimum:"-180" maximum:"180" doc:"Degrees east of Greenwich, west negative." example:"-75.546600"`
}

// checkPoint checks a point is on the earth, and rounds it to six decimals.
func checkPoint(p *GeoPoint, field string) (lng, lat *float64, err error) {
	if p == nil {
		return nil, nil, nil
	}
	if p.Latitude < -90 || p.Latitude > 90 {
		return nil, nil, httpapi.Invalid(field+".latitude", "must be a latitude, from -90 to 90")
	}
	if p.Longitude < -180 || p.Longitude > 180 {
		return nil, nil, httpapi.Invalid(field+".longitude", "must be a longitude, from -180 to 180")
	}
	x, y := sixDecimals(p.Longitude), sixDecimals(p.Latitude)
	return &x, &y, nil
}

func sixDecimals(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func toPoint(lng, lat *float64) *GeoPoint {
	if lng == nil || lat == nil {
		return nil
	}
	return &GeoPoint{Latitude: *lat, Longitude: *lng}
}

// Place is one of a customer's places.
type Place struct {
	ID         typeid.PlaceID    `json:"id" doc:"The place's ID."`
	CustomerID typeid.CustomerID `json:"customer_id" doc:"The customer it's for."`
	Label      string            `json:"label" doc:"What the customer calls it." example:"Main office"`
	Address    Address           `json:"address" doc:"Where it is."`
	Point      *GeoPoint         `json:"point" doc:"Where to go on the map: a person's entrance pin, or its address's point; null when that isn't known."`
	// Where the point came from, from Places (docs/engineering/places.md).
	AddressID      *typeid.AddressID `json:"address_id" nullable:"true" doc:"The workspace's address it's at, in Places; null until its address is resolved there."`
	PointPrecision *string           `json:"point_precision" nullable:"true" enum:"rooftop,parcel,street,locality,postal_code" doc:"How good the point is, or null when that isn't known." example:"rooftop"`
	PointSource    *string           `json:"point_source" nullable:"true" doc:"Where the point came from: person_pin for a person's pin, sample for a seeded one, or the geocoder's key; null when that isn't known." example:"nominatim"`
	Zone           *string           `json:"zone" nullable:"true" doc:"The IANA time zone at the point, or null." example:"America/New_York"`
	Notes          *string           `json:"notes" nullable:"true" doc:"Notes for whoever goes there, or null." example:"Ring at the side door."`
	Version        int32             `json:"version" doc:"Bumped by each change; also the ETag, for If-Match." example:"1"`
	CreatedAt      time.Time         `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt      time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
	CreatedBy      *typeid.UserID    `json:"created_by" nullable:"true" doc:"Who added it, or null when no person did."`
	UpdatedBy      *typeid.UserID    `json:"updated_by" nullable:"true" doc:"Who last changed it, or null when no person did."`
	DeletedAt      *time.Time        `json:"deleted_at" nullable:"true" doc:"When it was removed, in UTC: set only in the changes feed's tombstones." example:"2026-12-09T10:00:00Z"`
}

// CustomerRole is a contact's role on a customer.
type CustomerRole struct {
	ID         typeid.CustomerRoleID `json:"id" doc:"The role's ID."`
	CustomerID typeid.CustomerID     `json:"customer_id" doc:"The customer."`
	ContactID  typeid.ContactID      `json:"contact_id" doc:"The contact who holds the role."`
	Role       string                `json:"role" enum:"primary,admin,billing,authorized,read_only" doc:"What they act as." example:"billing"`
	Version    int32                 `json:"version" doc:"Bumped by each change." example:"1"`
	CreatedAt  time.Time             `json:"created_at" doc:"When it was given, in UTC." example:"2026-12-08T09:30:00Z"`
	CreatedBy  *typeid.UserID        `json:"created_by" nullable:"true" doc:"Who gave it, or null when no person did."`
	DeletedAt  *time.Time            `json:"deleted_at" nullable:"true" doc:"When it was removed, in UTC: set only in the changes feed's tombstones." example:"2026-12-09T10:00:00Z"`
}

type createCustomerInput struct {
	httpapi.InWorkspace
	Body struct {
		ID        *typeid.CustomerID `json:"id,omitempty" required:"false" doc:"An ID you made for the customer (UUIDv7), to create it offline and retry safely."`
		ContactID typeid.ContactID   `json:"contact_id" doc:"Who holds it: one of the workspace's contacts, a person or an organization."`
		Name      *string            `json:"name,omitempty" required:"false" minLength:"1" maxLength:"200" doc:"Its name; the contact's when left out." example:"Brightwater Dental"`
		Currency  *string            `json:"currency,omitempty" required:"false" pattern:"^[A-Z]{3}$" doc:"The ISO 4217 currency it's billed in." example:"USD"`
		OwnerID   *typeid.UserID     `json:"owner_id,omitempty" required:"false" doc:"The member who owns it."`
	}
}

type customerOutput struct {
	Status   int
	Location string `header:"Location" doc:"The customer's path."`
	ETag     string `header:"ETag" doc:"The customer's version, for If-Match."`
	Body     Customer
}

type listCustomersInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Q         string   `query:"q" maxLength:"100" doc:"Finds names containing it, case aside." example:"bright"`
	ContactID string   `query:"contact_id" doc:"Only the customers this contact holds or has a role on." example:"contact_01kc5d0ksweqhgkcb9mqsmyq4v"`
	ID        []string `query:"id,explode" maxItems:"100" doc:"Only these customers, by ID: repeat it, up to 100." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

type listCustomersOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Customer `nullable:"false"`
}

type customerInput struct {
	httpapi.InWorkspace
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
}

type updateCustomerInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
	Body       struct {
		Name     httpapi.Patch[string]        `json:"name" required:"false" minLength:"1" maxLength:"200" doc:"Its name; it can't be cleared." example:"Brightwater Dental"`
		Currency httpapi.Patch[string]        `json:"currency" required:"false" pattern:"^[A-Z]{3}$" doc:"The ISO 4217 currency, or null for none." example:"USD"`
		OwnerID  httpapi.Patch[typeid.UserID] `json:"owner_id" required:"false" doc:"The member who owns it, or null for none."`
	} `contentType:"application/merge-patch+json"`
}

type deleteCustomerInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type customerChangesOutput struct {
	Link string     `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": the next page, or, once caught up, the same place again later."`
	Body []Customer `nullable:"false"`
}

// write is the one path every change to the workspace's customers, places and roles takes: in the request's tenant,
// claiming its Idempotency-Key in the same transaction. Permission checks and change events join here.
func (s *Service) write(ctx context.Context, fn func(q *store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		return fn(store.New(tx))
	})
}

func (s *Service) read(ctx context.Context, fn func(q *store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

// contact is the workspace's contact of id, or a 422 at field when it isn't one, or is in the trash.
func (s *Service) contact(ctx context.Context, id typeid.ContactID, field string) (contactsclient.Contact, error) {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return contactsclient.Contact{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	found, err := s.contacts.Lookup(ctx, tenant, []uuid.UUID{id.UUID()})
	if err != nil {
		return contactsclient.Contact{}, err
	}
	c, ok := found[id.UUID()]
	if !ok || c.Deleted {
		return contactsclient.Contact{}, httpapi.Invalid(field, "must be one of the workspace's contacts")
	}
	return c, nil
}

func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

func (s *Service) createCustomer(ctx context.Context, in *createCustomerInput) (*customerOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	holder, err := s.contact(ctx, b.ContactID, "body.contact_id")
	if err != nil {
		return nil, err
	}
	name := holder.Name
	if t := trimmed(b.Name); t != nil {
		name = *t
	}
	var out Customer
	status := http.StatusCreated
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := q.CreateCustomer(ctx, store.CreateCustomerParams{ID: id, ContactID: b.ContactID.UUID(),
			Kind: holder.Kind, Name: name, Currency: b.Currency, OwnerID: userOf(b.OwnerID), CreateDigest: digest,
			CreatedBy: actor(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetCustomer(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && !bytes.Equal(existing.CreateDigest, digest)) {
				return httpapi.IDTaken()
			}
			status, row = http.StatusOK, existing
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		out, err = toCustomer(row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &customerOutput{Status: status, Location: workspacePath(tenant) + "/customers/" + out.ID.String(),
		ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) listCustomers(ctx context.Context, in *listCustomersInput) (*listCustomersOutput, error) {
	var after struct {
		Name string    `json:"n"`
		ID   uuid.UUID `json:"i"`
	}
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListCustomersParams{RowLimit: in.Fetch(), Ids: []uuid.UUID{}}
	if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Q = &q
	}
	if in.ContactID != "" {
		c, err := typeid.Parse[typeid.ContactID](in.ContactID)
		if err != nil {
			return nil, httpapi.Invalid("query.contact_id", "must be a contact ID")
		}
		params.ContactID = new(c.UUID())
	}
	for i, raw := range in.ID {
		id, err := typeid.Parse[typeid.CustomerID](raw)
		if err != nil {
			return nil, httpapi.Invalid("query.id["+strconv.Itoa(i)+"]", "must be a customer ID")
		}
		params.Ids = append(params.Ids, id.UUID())
	}
	var rows []store.CustomersCustomer
	var link string
	err = s.read(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListCustomers(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(c store.CustomersCustomer) any {
		after.Name, after.ID = strings.ToLower(c.Name), c.ID
		return after
	})
	if err != nil {
		return nil, err
	}
	out, err := mapAll(rows, toCustomer)
	if err != nil {
		return nil, err
	}
	return &listCustomersOutput{Link: link, Body: out}, nil
}

func (s *Service) customerChanges(ctx context.Context, in *changesInput) (*customerChangesOutput, error) {
	rows, link, err := feed(ctx, s, in, func(q *store.Queries, xid pgtype.Uint64, id *uuid.UUID) ([]store.CustomersCustomer, error) {
		return q.CustomerChanges(ctx, store.CustomerChangesParams{AfterXid: xid, AfterID: id, RowLimit: in.Fetch()})
	}, func(c store.CustomersCustomer) httpapi.FeedKey {
		return httpapi.FeedKey{Xid: c.ChangeXid.Uint64, ID: c.ID}
	})
	if err != nil {
		return nil, err
	}
	out, err := mapAll(rows, toCustomer)
	if err != nil {
		return nil, err
	}
	return &customerChangesOutput{Link: link, Body: out}, nil
}

// feed reads one page of a changes feed after the cursor, with the Link where to ask next.
func feed[T any](ctx context.Context, s *Service, in *changesInput,
	query func(*store.Queries, pgtype.Uint64, *uuid.UUID) ([]T, error), key func(T) httpapi.FeedKey,
) ([]T, string, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, "", err
	}
	var xid pgtype.Uint64
	var id *uuid.UUID
	if ok {
		xid, id = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []T
	err = s.read(ctx, func(q *store.Queries) (err error) {
		rows, err = query(q, xid, id)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return httpapi.Feed(ctx, in.Page, rows, func(r T) any { return key(r) })
}

func (s *Service) getCustomer(ctx context.Context, in *customerInput) (*customerOutput, error) {
	var row store.CustomersCustomer
	err := s.read(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetCustomer(ctx, in.CustomerID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
		return nil, errNoCustomer
	}
	if err != nil {
		return nil, err
	}
	out, err := toCustomer(row)
	if err != nil {
		return nil, err
	}
	return &customerOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) updateCustomer(ctx context.Context, in *updateCustomerInput) (*customerOutput, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	if b.Name.Sent && b.Name.Null {
		return nil, httpapi.Invalid("body.name", "can't be cleared")
	}
	var saved store.CustomersCustomer
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := q.LockCustomer(ctx, in.CustomerID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return errNoCustomer
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		p := store.SaveCustomerParams{ID: row.ID, Name: row.Name, Currency: row.Currency, OwnerID: row.OwnerID,
			UpdatedBy: actor(ctx)}
		if b.Name.Set() {
			p.Name = strings.TrimSpace(b.Name.Value)
		}
		if b.Currency.Sent {
			p.Currency = patchValue(b.Currency)
		}
		if b.OwnerID.Sent {
			p.OwnerID = userOf(patchValue(b.OwnerID))
		}
		saved, err = q.SaveCustomer(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := toCustomer(saved)
	if err != nil {
		return nil, err
	}
	return &customerOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) deleteCustomer(ctx context.Context, in *deleteCustomerInput) (*struct{}, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := q.LockCustomer(ctx, in.CustomerID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return nil
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		by := actor(ctx)
		// Its places and roles go with it, each a tombstone of its own in its feed.
		ps, err := q.PlacesOfCustomers(ctx, []uuid.UUID{row.ID})
		if err != nil {
			return err
		}
		for _, p := range ps {
			if _, err := q.TrashPlace(ctx, store.TrashPlaceParams{ID: p.ID, UpdatedBy: by}); err != nil {
				return err
			}
		}
		rs, err := q.ListRoles(ctx, store.ListRolesParams{CustomerID: row.ID, RowLimit: 10000})
		if err != nil {
			return err
		}
		for _, r := range rs {
			if _, err := q.TrashRole(ctx, store.TrashRoleParams{ID: r.ID, UpdatedBy: by}); err != nil {
				return err
			}
		}
		_, err = q.TrashCustomer(ctx, store.TrashCustomerParams{ID: row.ID, UpdatedBy: by})
		return err
	})
	return nil, err
}

// Places.

type placeBody struct {
	ID      *typeid.PlaceID `json:"id,omitempty" required:"false" doc:"An ID you made for the place (UUIDv7), to create it offline and retry safely."`
	Label   string          `json:"label" minLength:"1" maxLength:"100" doc:"What the customer calls it." example:"Main office"`
	Address Address         `json:"address" doc:"Where it is."`
	Point   *GeoPoint       `json:"point,omitempty" required:"false" doc:"Where it is on the map."`
	Notes   *string         `json:"notes,omitempty" required:"false" maxLength:"2000" doc:"Notes for whoever goes there." example:"Ring at the side door."`
}

type createPlaceInput struct {
	httpapi.InWorkspace
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
	Body       placeBody
}

type placeOutput struct {
	Status   int
	Location string `header:"Location" doc:"The place's path."`
	ETag     string `header:"ETag" doc:"The place's version, for If-Match."`
	Body     Place
}

type listPlacesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
}

type listPlacesOutput struct {
	Link string  `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Place `nullable:"false"`
}

type placeInput struct {
	httpapi.InWorkspace
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
	PlaceID    typeid.PlaceID    `path:"placeId" doc:"The place's ID."`
}

type updatePlaceInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
	PlaceID    typeid.PlaceID    `path:"placeId" doc:"The place's ID."`
	Body       struct {
		Label   httpapi.Patch[string]   `json:"label" required:"false" minLength:"1" maxLength:"100" doc:"What the customer calls it; it can't be cleared." example:"Main office"`
		Address *Address                `json:"address,omitempty" required:"false" doc:"Where it is, replaced whole; it can't be cleared."`
		Point   httpapi.Patch[GeoPoint] `json:"point" required:"false" doc:"Where it is on the map, or null when that isn't known."`
		Notes   httpapi.Patch[string]   `json:"notes" required:"false" maxLength:"2000" doc:"Notes for whoever goes there, or null to clear them." example:"Ring at the side door."`
	} `contentType:"application/merge-patch+json"`
}

type deletePlaceInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
	PlaceID    typeid.PlaceID    `path:"placeId" doc:"The place's ID."`
}

type placeChangesOutput struct {
	Link string  `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": the next page, or, once caught up, the same place again later."`
	Body []Place `nullable:"false"`
}

// liveCustomer is the request's customer, locked when lock, or 404 when it isn't there or is in the trash.
func liveCustomer(ctx context.Context, q *store.Queries, id typeid.CustomerID) error {
	row, err := q.GetCustomer(ctx, id.UUID())
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
		return errNoCustomer
	}
	return err
}

// located is where a place is: the address it's at in Places, and its point, with how good it is, where it came
// from, and the zone there. Every field is nil where it isn't known.
type located struct {
	address           *uuid.UUID
	lng, lat          *float64
	precision, source *string
	zone              *string
}

// locate is where a place at a, with pin, a person's entrance pin or nil, is: a resolved in Places, the place on the
// pin when it's within the address's pin radius (422 at field otherwise), or on the address's point. Without Places,
// it's the pin as entered.
func (s *Service) locate(ctx context.Context, tenant uuid.UUID, a Address, pin *GeoPoint, field string) (located, error) {
	var out located
	lng, lat, err := checkPoint(pin, field)
	if err != nil {
		return out, err
	}
	if lng != nil {
		out.lng, out.lat, out.source = lng, lat, new(geo.PersonPin)
	}
	if s.places == nil {
		return out, nil
	}
	s0 := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	addr, err := s.places.Resolve(ctx, tenant, placesclient.Entered{Country: a.Country, Lines: a.Lines,
		DependentLocality: s0(a.DependentLocality), Locality: s0(a.Locality), Region: s0(a.Region),
		PostalCode: s0(a.PostalCode), SortingCode: s0(a.SortingCode)}, actor(ctx))
	if errors.Is(err, placesclient.ErrInvalid) {
		return out, httpapi.Invalid("body.address", "isn't an address Places takes: check its lines and levels")
	}
	if err != nil {
		return out, err
	}
	out.address = new(addr.ID.UUID())
	if addr.Zone != "" {
		out.zone = new(addr.Zone)
	}
	if lng != nil {
		if err := addr.CheckPin(geo.Point{Latitude: *lat, Longitude: *lng}); errors.Is(err, placesclient.ErrPinTooFar) {
			return out, httpapi.Invalid(field, "is too far from the address's point: put it within "+
				strconv.FormatFloat(addr.PinRadius, 'f', 0, 64)+" metres of it, or correct the address")
		} else if err != nil {
			return out, httpapi.Invalid(field, err.Error())
		}
		out.precision = new(string(geo.Rooftop))
		return out, nil
	}
	if addr.Point != nil {
		x, y := sixDecimals(addr.Point.Longitude), sixDecimals(addr.Point.Latitude)
		out.lng, out.lat = &x, &y
		out.precision, out.source = new(string(addr.Precision)), new(addr.Source)
	}
	return out, nil
}

func (s *Service) createPlace(ctx context.Context, in *createPlaceInput) (*placeOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	addr, err := normalizeAddress(b.Address, "body.address")
	if err != nil {
		return nil, err
	}
	if _, _, err := checkPoint(b.Point, "body.point"); err != nil {
		return nil, err
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	// The address resolves in Places before the place is written, for a customer that's there: a retry finds the
	// same address by its match key.
	if err := s.read(ctx, func(q *store.Queries) error { return liveCustomer(ctx, q, in.CustomerID) }); err != nil {
		return nil, err
	}
	at, err := s.locate(ctx, tenant, addr, b.Point, "body.point")
	if err != nil {
		return nil, err
	}
	var row store.CustomersPlace
	status := http.StatusCreated
	err = s.write(ctx, func(q *store.Queries) error {
		if err := liveCustomer(ctx, q, in.CustomerID); err != nil {
			return err
		}
		row, err = q.CreatePlace(ctx, store.CreatePlaceParams{ID: id, CustomerID: in.CustomerID.UUID(),
			Label: strings.TrimSpace(b.Label), Country: addr.Country, Lines: addr.Lines,
			DependentLocality: addr.DependentLocality, Locality: addr.Locality, Region: addr.Region,
			PostalCode: addr.PostalCode, SortingCode: addr.SortingCode, Notes: trimmed(b.Notes), Longitude: at.lng,
			Latitude: at.lat, AddressID: at.address, PointPrecision: at.precision, PointSource: at.source,
			Zone: at.zone, CreateDigest: digest, CreatedBy: actor(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetPlace(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!bytes.Equal(existing.CreateDigest, digest) ||
				existing.CustomerID != in.CustomerID.UUID())) {
				return httpapi.IDTaken()
			}
			status, row = http.StatusOK, existing
			return err
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	out := toPlace(row)
	return &placeOutput{Status: status, ETag: httpapi.VersionTag(out.Version), Body: out,
		Location: workspacePath(tenant) + "/customers/" + in.CustomerID.String() + "/places/" + out.ID.String()}, nil
}

func (s *Service) listPlaces(ctx context.Context, in *listPlacesInput) (*listPlacesOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListPlacesParams{CustomerID: in.CustomerID.UUID(), RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.CustomersPlace
	err = s.read(ctx, func(q *store.Queries) (err error) {
		if err := liveCustomer(ctx, q, in.CustomerID); err != nil {
			return err
		}
		rows, err = q.ListPlaces(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(p store.CustomersPlace) any { return p.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Place, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPlace(r))
	}
	return &listPlacesOutput{Link: link, Body: out}, nil
}

func (s *Service) placeChanges(ctx context.Context, in *changesInput) (*placeChangesOutput, error) {
	rows, link, err := feed(ctx, s, in, func(q *store.Queries, xid pgtype.Uint64, id *uuid.UUID) ([]store.CustomersPlace, error) {
		return q.PlaceChanges(ctx, store.PlaceChangesParams{AfterXid: xid, AfterID: id, RowLimit: in.Fetch()})
	}, func(p store.CustomersPlace) httpapi.FeedKey {
		return httpapi.FeedKey{Xid: p.ChangeXid.Uint64, ID: p.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Place, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPlace(r))
	}
	return &placeChangesOutput{Link: link, Body: out}, nil
}

// thePlace is the customer's place of the request, or 404 when it isn't there, is in the trash, or is another's.
func thePlace(row store.CustomersPlace, err error) func(typeid.CustomerID) (store.CustomersPlace, error) {
	return func(customer typeid.CustomerID) (store.CustomersPlace, error) {
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.DeletedAt.Valid || row.CustomerID != customer.UUID())) {
			return row, errNoPlace
		}
		return row, err
	}
}

func (s *Service) getPlace(ctx context.Context, in *placeInput) (*placeOutput, error) {
	var row store.CustomersPlace
	err := s.read(ctx, func(q *store.Queries) error {
		var err error
		row, err = thePlace(q.GetPlace(ctx, in.PlaceID.UUID()))(in.CustomerID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := toPlace(row)
	return &placeOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) updatePlace(ctx context.Context, in *updatePlaceInput) (*placeOutput, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	if b.Label.Sent && b.Label.Null {
		return nil, httpapi.Invalid("body.label", "can't be cleared")
	}
	if _, _, err := checkPoint(patchValue(b.Point), "body.point"); err != nil {
		return nil, err
	}
	tenant, _ := tenancy.FromContext(ctx)
	var saved store.CustomersPlace
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := thePlace(q.LockPlace(ctx, in.PlaceID.UUID()))(in.CustomerID)
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		p := store.SavePlaceParams{ID: row.ID, Label: row.Label, Country: row.Country, Lines: row.Lines,
			DependentLocality: row.DependentLocality, Locality: row.Locality, Region: row.Region,
			PostalCode: row.PostalCode, SortingCode: row.SortingCode, Notes: row.Notes, Longitude: row.Longitude,
			Latitude: row.Latitude, AddressID: row.AddressID, PointPrecision: row.PointPrecision,
			PointSource: row.PointSource, Zone: row.Zone, UpdatedBy: actor(ctx)}
		if b.Label.Set() {
			p.Label = strings.TrimSpace(b.Label.Value)
		}
		if b.Address != nil {
			a, err := normalizeAddress(*b.Address, "body.address")
			if err != nil {
				return err
			}
			p.Country, p.Lines, p.DependentLocality, p.Locality, p.Region, p.PostalCode, p.SortingCode =
				a.Country, a.Lines, a.DependentLocality, a.Locality, a.Region, a.PostalCode, a.SortingCode
		}
		if b.Notes.Sent {
			p.Notes = trimmed(patchValue(b.Notes))
		}
		if err := s.relocate(ctx, tenant, row, &p, b.Address != nil, b.Point); err != nil {
			return err
		}
		saved, err = q.SavePlace(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := toPlace(saved)
	return &placeOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

// relocate moves p, the place row was, to where its address (moved when moved) and point say: a point sent is a
// person's pin, null puts it back on the address's point, and a new address without one moves it to the address's
// point, unless it's the same address in Places and the place was on a person's pin, which it keeps. Without Places,
// only a point sent moves it.
func (s *Service) relocate(ctx context.Context, tenant uuid.UUID, row store.CustomersPlace, p *store.SavePlaceParams,
	moved bool, point httpapi.Patch[GeoPoint]) error {
	if !point.Sent && (!moved || s.places == nil) {
		return nil
	}
	a := Address{Country: p.Country, Lines: p.Lines, DependentLocality: p.DependentLocality, Locality: p.Locality,
		Region: p.Region, PostalCode: p.PostalCode, SortingCode: p.SortingCode}
	at, err := s.locate(ctx, tenant, a, patchValue(point), "body.point")
	if err != nil {
		return err
	}
	if !point.Sent && row.PointSource != nil && *row.PointSource == geo.PersonPin && row.AddressID != nil &&
		at.address != nil && *at.address == *row.AddressID {
		// The same address, written another way: the person's pin stays.
		at.lng, at.lat, at.precision, at.source = row.Longitude, row.Latitude, row.PointPrecision, row.PointSource
	}
	p.Longitude, p.Latitude, p.AddressID, p.PointPrecision, p.PointSource, p.Zone =
		at.lng, at.lat, at.address, at.precision, at.source, at.zone
	return nil
}

func (s *Service) deletePlace(ctx context.Context, in *deletePlaceInput) (*struct{}, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := thePlace(q.LockPlace(ctx, in.PlaceID.UUID()))(in.CustomerID)
		if errors.Is(err, errNoPlace) {
			return nil
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		_, err = q.TrashPlace(ctx, store.TrashPlaceParams{ID: row.ID, UpdatedBy: actor(ctx)})
		return err
	})
	return nil, err
}

// Roles.

type createRoleInput struct {
	httpapi.InWorkspace
	CustomerID typeid.CustomerID `path:"customerId" doc:"The customer's ID."`
	Body       struct {
		ID        *typeid.CustomerRoleID `json:"id,omitempty" required:"false" doc:"An ID you made for the role (UUIDv7), to create it offline and retry safely."`
		ContactID typeid.ContactID       `json:"contact_id" doc:"The contact who'll hold it: one of the workspace's contacts."`
		Role      string                 `json:"role" enum:"primary,admin,billing,authorized,read_only" doc:"What they'll act as." example:"billing"`
	}
}

type roleOutput struct {
	Status   int
	Location string `header:"Location" doc:"The role's path."`
	Body     CustomerRole
}

type listRolesOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []CustomerRole `nullable:"false"`
}

type roleInput struct {
	httpapi.InWorkspace
	CustomerID typeid.CustomerID     `path:"customerId" doc:"The customer's ID."`
	RoleID     typeid.CustomerRoleID `path:"roleId" doc:"The role's ID."`
}

type roleChangesOutput struct {
	Link string         `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": the next page, or, once caught up, the same place again later."`
	Body []CustomerRole `nullable:"false"`
}

func (s *Service) createRole(ctx context.Context, in *createRoleInput) (*roleOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	if _, err := s.contact(ctx, b.ContactID, "body.contact_id"); err != nil {
		return nil, err
	}
	var row store.CustomersRole
	status := http.StatusCreated
	err = s.write(ctx, func(q *store.Queries) error {
		if err := liveCustomer(ctx, q, in.CustomerID); err != nil {
			return err
		}
		row, err = q.CreateRole(ctx, store.CreateRoleParams{ID: id, CustomerID: in.CustomerID.UUID(),
			ContactID: b.ContactID.UUID(), Role: b.Role, CreateDigest: digest, CreatedBy: actor(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetRole(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!bytes.Equal(existing.CreateDigest, digest) ||
				existing.CustomerID != in.CustomerID.UUID())) {
				return httpapi.IDTaken()
			}
			status, row = http.StatusOK, existing
			return err
		}
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "roles_held_key" {
			return huma.Error409Conflict("The contact already holds this role on the customer.")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	out := toRole(row)
	return &roleOutput{Status: status, Body: out,
		Location: workspacePath(tenant) + "/customers/" + in.CustomerID.String() + "/roles/" + out.ID.String()}, nil
}

func (s *Service) listRoles(ctx context.Context, in *listPlacesInput) (*listRolesOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListRolesParams{CustomerID: in.CustomerID.UUID(), RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.CustomersRole
	err = s.read(ctx, func(q *store.Queries) (err error) {
		if err := liveCustomer(ctx, q, in.CustomerID); err != nil {
			return err
		}
		rows, err = q.ListRoles(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.CustomersRole) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]CustomerRole, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRole(r))
	}
	return &listRolesOutput{Link: link, Body: out}, nil
}

func (s *Service) roleChanges(ctx context.Context, in *changesInput) (*roleChangesOutput, error) {
	rows, link, err := feed(ctx, s, in, func(q *store.Queries, xid pgtype.Uint64, id *uuid.UUID) ([]store.CustomersRole, error) {
		return q.RoleChanges(ctx, store.RoleChangesParams{AfterXid: xid, AfterID: id, RowLimit: in.Fetch()})
	}, func(r store.CustomersRole) httpapi.FeedKey { return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID} })
	if err != nil {
		return nil, err
	}
	out := make([]CustomerRole, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRole(r))
	}
	return &roleChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) deleteRole(ctx context.Context, in *roleInput) (*struct{}, error) {
	err := s.write(ctx, func(q *store.Queries) error {
		row, err := q.LockRole(ctx, in.RoleID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.DeletedAt.Valid || row.CustomerID != in.CustomerID.UUID())) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = q.TrashRole(ctx, store.TrashRoleParams{ID: row.ID, UpdatedBy: actor(ctx)})
		return err
	})
	return nil, err
}

// Shapes.

func toCustomer(r store.CustomersCustomer) (Customer, error) {
	c := Customer{ID: typeid.CustomerID(r.ID), ContactID: typeid.ContactID(r.ContactID), Kind: r.Kind, Name: r.Name,
		Currency: r.Currency, OwnerID: userID(r.OwnerID), Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(), CreatedBy: userID(r.CreatedBy), UpdatedBy: userID(r.UpdatedBy),
		DeletedAt: deletedAt(r.DeletedAt), CustomFields: map[string]any{}}
	if len(r.CustomFields) > 0 {
		if err := json.Unmarshal(r.CustomFields, &c.CustomFields); err != nil {
			return Customer{}, err
		}
	}
	return c, nil
}

func toPlace(r store.CustomersPlace) Place {
	return Place{ID: typeid.PlaceID(r.ID), CustomerID: typeid.CustomerID(r.CustomerID), Label: r.Label,
		Address: Address{Country: r.Country, Lines: r.Lines, DependentLocality: r.DependentLocality,
			Locality: r.Locality, Region: r.Region, PostalCode: r.PostalCode, SortingCode: r.SortingCode},
		Point: toPoint(r.Longitude, r.Latitude), AddressID: addressID(r.AddressID), PointPrecision: r.PointPrecision,
		PointSource: r.PointSource, Zone: r.Zone, Notes: r.Notes, Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(), CreatedBy: userID(r.CreatedBy), UpdatedBy: userID(r.UpdatedBy), DeletedAt: deletedAt(r.DeletedAt)}
}

func addressID(id *uuid.UUID) *typeid.AddressID {
	if id == nil {
		return nil
	}
	return new(typeid.AddressID(*id))
}

func toRole(r store.CustomersRole) CustomerRole {
	return CustomerRole{ID: typeid.CustomerRoleID(r.ID), CustomerID: typeid.CustomerID(r.CustomerID),
		ContactID: typeid.ContactID(r.ContactID), Role: r.Role, Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
		CreatedBy: userID(r.CreatedBy), DeletedAt: deletedAt(r.DeletedAt)}
}

func mapAll[T, U any](rows []T, f func(T) (U, error)) ([]U, error) {
	out := make([]U, 0, len(rows))
	for _, r := range rows {
		u, err := f(r)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// normalizeAddress trims what was typed, drops empty lines and parts, and upper-cases the country.
func normalizeAddress(a Address, field string) (Address, error) {
	out := Address{Country: strings.ToUpper(strings.TrimSpace(a.Country)), DependentLocality: trimmed(a.DependentLocality),
		Locality: trimmed(a.Locality), Region: trimmed(a.Region), PostalCode: trimmed(a.PostalCode),
		SortingCode: trimmed(a.SortingCode), Lines: []string{}}
	for _, l := range a.Lines {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			out.Lines = append(out.Lines, l)
		}
	}
	if !countryCode.MatchString(out.Country) {
		return out, httpapi.Invalid(field+".country", "must be a country's two-letter code, such as US")
	}
	if len(out.Lines) == 0 {
		return out, httpapi.Invalid(field+".lines", "needs at least one line")
	}
	return out, nil
}

func patchValue[T any](p httpapi.Patch[T]) *T {
	if !p.Set() {
		return nil
	}
	return &p.Value
}

func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func userOf(id *typeid.UserID) *uuid.UUID {
	if id == nil {
		return nil
	}
	return new(id.UUID())
}

func userID(u *uuid.UUID) *typeid.UserID {
	if u == nil {
		return nil
	}
	return new(typeid.UserID(*u))
}

func deletedAt(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return new(t.Time.UTC())
}

func workspacePath(tenant uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String()
}

var (
	errNoCustomer = huma.Error404NotFound("There's no such customer.")
	errNoPlace    = huma.Error404NotFound("There's no such place.")
)

// Internal is the service's internal handler, for other services through its client, and its part of a workspace's
// export and import, by the contract every part keeps (internal/export).
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+customersclient.LookupsPath, s.lookupEndpoint)
	mux.HandleFunc("POST "+customersclient.PlaceLookupsPath, s.placeLookupEndpoint)
	kinds := s.exportKinds()
	export.Mount(mux, kinds...)
	export.MountImports(mux, s.pool, Name, kinds...)
	return mux
}

func (s *Service) lookupEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in customersclient.Lookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || in.Workspace.IsZero() ||
		len(in.IDs) > customersclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	found := customersclient.Found{Customers: []customersclient.Customer{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		rows, err := store.New(tx).LookupCustomers(ctx, typeid.UUIDs(in.IDs))
		for _, row := range rows {
			c := customersclient.Customer{ID: typeid.CustomerID(row.ID), Contact: typeid.ContactID(row.ContactID),
				Kind: row.Kind, Name: row.Name, Deleted: row.DeletedAt.Valid}
			if row.Currency != nil {
				c.Currency = *row.Currency
			}
			found.Customers = append(found.Customers, c)
		}
		return err
	})
	answer(w, r, found, err)
}

func (s *Service) placeLookupEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in customersclient.PlaceLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 32<<10), &in); err != nil || in.Workspace.IsZero() ||
		len(in.IDs) > customersclient.MaxLookup || len(in.Customers) > customersclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	found := customersclient.FoundPlaces{Places: []customersclient.Place{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		byID, err := q.LookupPlaces(ctx, typeid.UUIDs(in.IDs))
		if err != nil {
			return err
		}
		byCustomer, err := q.PlacesOfCustomers(ctx, typeid.UUIDs(in.Customers))
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for _, p := range append(byID, byCustomer...) {
			if seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			found.Places = append(found.Places, clientPlace(p))
		}
		return nil
	})
	answer(w, r, found, err)
}

func clientPlace(p store.CustomersPlace) customersclient.Place {
	s := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	out := customersclient.Place{ID: typeid.PlaceID(p.ID), Customer: typeid.CustomerID(p.CustomerID), Label: p.Label,
		Notes: s(p.Notes), Deleted: p.DeletedAt.Valid, Address: customersclient.Address{Country: p.Country,
			Lines: p.Lines, DependentLocality: s(p.DependentLocality), Locality: s(p.Locality), Region: s(p.Region),
			PostalCode: s(p.PostalCode), SortingCode: s(p.SortingCode)},
		AddressID: addressID(p.AddressID), Zone: s(p.Zone)}
	if p.Longitude != nil && p.Latitude != nil {
		out.Point = &customersclient.Point{Longitude: *p.Longitude, Latitude: *p.Latitude}
		out.Precision, out.Source = s(p.PointPrecision), s(p.PointSource)
	}
	return out
}

func answer(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		slog.ErrorContext(r.Context(), "answering a customers lookup", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, v)
}
