// Package contacts is the Contacts foundation app: everyone a business talks to, people and organizations, before or
// without any sale (docs/product/core-and-apps.md#foundation-apps). Every workspace has it; it's built as an app in
// every way, a service with its own schema and a client others call it through (client), so Customers and Sales
// refer to its contacts by ID and check them through the client, never its tables.
//
// A contact is a person or an organization: a name, a person's title and organization, an organization's website,
// emails and phones in order (the first the primary), and an owner, one of the workspace's members. Its own fields
// are typed columns; custom values will ride beside them in custom_fields once objects and fields defines them
// (docs/engineering/objects-and-fields.md#where-values-live).
//
// Every write is offline-ready (docs/engineering/architecture.md#offline-ready-writes): a create may name its own ID
// and is idempotent on it, every write takes an Idempotency-Key, every contact has a version, its ETag, which If-Match
// checks, a delete leaves a tombstone, and GET .../contacts/changes is the feed of what changed since a cursor. Every
// change goes through one path (write), where permission checks and change events join it.
package contacts

import (
	"bytes"
	"context"
	"embed"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	"github.com/flagon-io/harbinger/services/contacts/internal/store"
)

// Name is the service's name and its schema's.
const Name = "contacts"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the contacts service.
type Service struct {
	pool *pgxpool.Pool
	keys *idempotency.Keys
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool, keys: idempotency.New(pool, Name)} }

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

// The limits on a contact.
const (
	MaxName     = 200
	MaxEmails   = 20
	MaxPhones   = 20
	MaxLabel    = 40
	MaxWebsite  = 2048
	MaxQuery    = 100
	maxIDFilter = 100
)

const (
	contacts = "/workspaces/{" + httpapi.WorkspaceParam + "}/contacts"
	contact  = contacts + "/{contactId}"
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Contacts",
		Description: "Everyone the workspace talks to: people and organizations, with their emails, phones and owner."})
	tags := []string{"Contacts"}
	read, write := auth.User(scope.ContactsRead), auth.User(scope.ContactsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-contact", Method: http.MethodPost, Path: contacts, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("contacts.contact:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a contact",
		Description: "Adds a person or an organization to the workspace's contacts. `kind` is `person` or " +
			"`organization` and never changes. A person may have a `title` and an `organization_id` (an organization " +
			"contact); an organization may have a `website`. `emails` and `phones` are in order, the first the " +
			"primary; phones are E.164 (`+14155550123`). Send `id`, a contact TypeID you made (UUIDv7), to create it " +
			"offline: sending the same create again answers the contact as it is (200), and a different body with " +
			"that ID is 409. Send an `Idempotency-Key` to retry safely. Answers the contact, its path in `Location`.",
	}), s.createContact)
	huma.Register(api, huma.Operation{
		OperationID: "list-contacts", Method: http.MethodGet, Path: contacts, Tags: tags, Security: read,
		Extensions: httpapi.Permission("contacts.contact:read", httpapi.Tool()),
		Summary:    "List contacts",
		Description: "The workspace's contacts, by name (A to Z), a page at a time, the next page's URL in `Link`. " +
			"`q` finds a name containing it or an email address starting with it, case aside; `kind` keeps people " +
			"or organizations; `organization_id` keeps an organization's people; `id`, repeated, fetches up to 100 " +
			"contacts by ID. Changes nothing.",
	}, s.listContacts)
	huma.Register(api, huma.Operation{
		OperationID: "list-contact-changes", Method: http.MethodGet, Path: contacts + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.Permission("contacts.contact:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List changes to contacts",
		Description: "The changes feed, for keeping a copy in step (an offline app's): every contact created, changed " +
			"or deleted since `cursor`, at its current version, in the order they were written. A deleted contact " +
			"comes with `deleted_at` set: remove your copy. Start with no cursor; follow `Link` for the next page, " +
			"and when a page comes back empty you're caught up: ask the same `Link` again later. Changes nothing.",
	}, s.contactChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-contact", Method: http.MethodGet, Path: contact, Tags: tags, Security: read,
		Extensions: httpapi.Permission("contacts.contact:read", httpapi.Tool()),
		Summary:    "Get a contact",
		Description: "One of the workspace's contacts, its version in `ETag`. A deleted contact, or another " +
			"workspace's, is 404. Changes nothing.",
	}, s.getContact)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-contact", Method: http.MethodPatch, Path: contact, Tags: tags, Security: write,
		Extensions: httpapi.Permission("contacts.contact:edit", httpapi.Tool()),
		Summary:    "Update a contact",
		Description: "Changes the contact's fields given, as a merge patch: a field left out stays as it is, and one " +
			"sent as `null` is cleared (`name` can't be). `emails` and `phones`, when sent, replace the whole list. " +
			"`kind` never changes. Send the version you last saw in `If-Match` to refuse the change (412) if someone " +
			"changed the contact since. Bumps its `version`. Send an `Idempotency-Key` to retry safely.",
	}), s.updateContact)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-contact", Method: http.MethodDelete, Path: contact, Tags: tags,
		Security: write, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("contacts.contact:delete", httpapi.Tool()),
		Summary:    "Delete a contact",
		Description: "Moves the contact to the trash: it leaves lists and lookups, and the changes feed reports it " +
			"deleted. Customers and deals that name it keep its ID. Deleting one already deleted, or that never was, " +
			"is 204 too. Send the version in `If-Match` to refuse (412) if it changed since you saw it. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.deleteContact)
}

// ContactEmail is one of a contact's email addresses.
type ContactEmail struct {
	Address string  `json:"address" minLength:"3" maxLength:"254" doc:"The address; its domain is kept lowercase." example:"maya@example.com"`
	Label   *string `json:"label" required:"false" maxLength:"40" nullable:"true" doc:"What it's for, such as work or home, or null." example:"work"`
}

// ContactPhone is one of a contact's phone numbers.
type ContactPhone struct {
	Number string  `json:"number" minLength:"8" maxLength:"16" doc:"The number in E.164: a plus, the country code, then the number, no spaces." example:"+14155550123"`
	Label  *string `json:"label" required:"false" maxLength:"40" nullable:"true" doc:"What it's for, such as mobile or office, or null." example:"mobile"`
}

// Contact is a contact as the API shows it.
type Contact struct {
	ID             typeid.ContactID  `json:"id" doc:"The contact's ID."`
	Kind           string            `json:"kind" enum:"person,organization" doc:"Whether it's a person or an organization. Never changes." example:"person"`
	Name           string            `json:"name" doc:"The person's or organization's name." example:"Maya Okafor"`
	Title          *string           `json:"title" nullable:"true" doc:"A person's job title, or null; always null for an organization." example:"Operations lead"`
	OrganizationID *typeid.ContactID `json:"organization_id" nullable:"true" doc:"A person's organization, a contact of kind organization, or null."`
	Website        *string           `json:"website" nullable:"true" doc:"An organization's website, or null; always null for a person." example:"https://brightwater.example.com"`
	Emails         []ContactEmail    `json:"emails" nullable:"false" doc:"ContactEmail addresses, the first the primary."`
	Phones         []ContactPhone    `json:"phones" nullable:"false" doc:"ContactPhone numbers, the first the primary."`
	OwnerID        *typeid.UserID    `json:"owner_id" nullable:"true" doc:"The member who owns the contact, or null."`
	CustomFields   map[string]any    `json:"custom_fields" doc:"The workspace's own fields, by key. Empty until the workspace defines some." example:"{}"`
	Version        int32             `json:"version" doc:"Bumped by each change; also the ETag, for If-Match." example:"1"`
	CreatedAt      time.Time         `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt      time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
	CreatedBy      *typeid.UserID    `json:"created_by" nullable:"true" doc:"Who created it, or null when no person did."`
	UpdatedBy      *typeid.UserID    `json:"updated_by" nullable:"true" doc:"Who last changed it, or null when no person did."`
	DeletedAt      *time.Time        `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC: set only in the changes feed's tombstones." example:"2026-12-09T10:00:00Z"`
}

type contactBody struct {
	ID             *typeid.ContactID `json:"id,omitempty" required:"false" doc:"An ID you made for the contact (UUIDv7), to create it offline and retry safely. Made for you when left out."`
	Kind           string            `json:"kind" enum:"person,organization" doc:"person or organization." example:"person"`
	Name           string            `json:"name" minLength:"1" maxLength:"200" doc:"The person's or organization's name." example:"Maya Okafor"`
	Title          *string           `json:"title,omitempty" required:"false" maxLength:"200" doc:"A person's job title." example:"Operations lead"`
	OrganizationID *typeid.ContactID `json:"organization_id,omitempty" required:"false" doc:"A person's organization: a contact of kind organization."`
	Website        *string           `json:"website,omitempty" required:"false" maxLength:"2048" doc:"An organization's website, an http or https URL." example:"https://brightwater.example.com"`
	Emails         []ContactEmail    `json:"emails,omitempty" required:"false" maxItems:"20" doc:"ContactEmail addresses, the first the primary."`
	Phones         []ContactPhone    `json:"phones,omitempty" required:"false" maxItems:"20" doc:"ContactPhone numbers in E.164, the first the primary."`
	OwnerID        *typeid.UserID    `json:"owner_id,omitempty" required:"false" doc:"The member who owns the contact."`
}

type createContactInput struct {
	httpapi.InWorkspace
	Body contactBody
}

type contactOutput struct {
	Status   int
	Location string `header:"Location" doc:"The contact's path."`
	ETag     string `header:"ETag" doc:"The contact's version, for If-Match."`
	Body     Contact
}

type listContactsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Q              string   `query:"q" maxLength:"100" doc:"Finds names containing it, or email addresses starting with it, case aside." example:"maya"`
	Kind           string   `query:"kind" enum:"person,organization" doc:"Only people, or only organizations." example:"person"`
	OrganizationID string   `query:"organization_id" doc:"Only this organization's people: a contact ID." example:"contact_01kc5d0ksweqhgkcb9mqsmyq4v"`
	ID             []string `query:"id,explode" maxItems:"100" doc:"Only these contacts, by ID: repeat it, up to 100." example:"contact_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

type listContactsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Contact `nullable:"false"`
}

type contactInput struct {
	httpapi.InWorkspace
	ContactID typeid.ContactID `path:"contactId" doc:"The contact's ID."`
}

type updateContactInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	ContactID typeid.ContactID `path:"contactId" doc:"The contact's ID."`
	Body      struct {
		Name           httpapi.Patch[string]           `json:"name" required:"false" minLength:"1" maxLength:"200" doc:"The name; it can't be cleared." example:"Maya Okafor"`
		Title          httpapi.Patch[string]           `json:"title" required:"false" minLength:"1" maxLength:"200" doc:"A person's job title, or null to clear it." example:"Operations lead"`
		OrganizationID httpapi.Patch[typeid.ContactID] `json:"organization_id" required:"false" doc:"A person's organization, or null to clear it."`
		Website        httpapi.Patch[string]           `json:"website" required:"false" minLength:"1" maxLength:"2048" doc:"An organization's website, or null to clear it." example:"https://brightwater.example.com"`
		Emails         httpapi.Patch[[]ContactEmail]   `json:"emails" required:"false" maxItems:"20" doc:"Every email address, replacing the list; null or [] clears it."`
		Phones         httpapi.Patch[[]ContactPhone]   `json:"phones" required:"false" maxItems:"20" doc:"Every phone number, replacing the list; null or [] clears it."`
		OwnerID        httpapi.Patch[typeid.UserID]    `json:"owner_id" required:"false" doc:"The member who owns the contact, or null for none."`
	} `contentType:"application/merge-patch+json"`
}

type deleteContactInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	ContactID typeid.ContactID `path:"contactId" doc:"The contact's ID."`
}

// write is the one path every change to the workspace's contacts takes: in the request's tenant, claiming its
// Idempotency-Key in the same transaction. Permission checks and change events join here.
func (s *Service) write(ctx context.Context, fn func(q *store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		return fn(store.New(tx))
	})
}

// read runs fn with the queries in the request's tenant.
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

// actor is the member acting, or nil when no person is (a workspace's own token).
func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

func (s *Service) createContact(ctx context.Context, in *createContactInput) (*contactOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	emails, phones, err := normalize(b.Kind, b.Title, b.Website, b.Emails, b.Phones)
	if err != nil {
		return nil, err
	}
	b.Emails, b.Phones = emails, phones
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	var out Contact
	status := http.StatusCreated
	err = s.write(ctx, func(q *store.Queries) error {
		if err := checkOrganization(ctx, q, b.Kind, uuid.Nil(), b.OrganizationID); err != nil {
			return err
		}
		row, err := q.CreateContact(ctx, store.CreateContactParams{ID: id, Kind: b.Kind, Name: strings.TrimSpace(b.Name),
			Title: trimmed(b.Title), OrganizationID: uuidOf(b.OrganizationID), Website: b.Website,
			OwnerID: userOf(b.OwnerID), CreateDigest: digest, CreatedBy: actor(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is there already: this create again, answered as it is, or another.
			existing, err := q.GetContact(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && !bytes.Equal(existing.CreateDigest, digest)) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			status = http.StatusOK
			out, err = s.load(ctx, q, existing)
			return err
		}
		if err != nil {
			return err
		}
		if err := saveChannels(ctx, q, id, emails, phones); err != nil {
			return err
		}
		out, err = s.load(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &contactOutput{Status: status, Location: contactPath(tenant, out.ID.UUID()),
		ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) listContacts(ctx context.Context, in *listContactsInput) (*listContactsOutput, error) {
	var after struct {
		Name string    `json:"n"`
		ID   uuid.UUID `json:"i"`
	}
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListContactsParams{RowLimit: in.Fetch(), Ids: []uuid.UUID{}}
	if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Q = &q
	}
	if in.Kind != "" {
		params.Kind = &in.Kind
	}
	if in.OrganizationID != "" {
		org, err := typeid.Parse[typeid.ContactID](in.OrganizationID)
		if err != nil {
			return nil, invalid("query.organization_id", "must be a contact ID")
		}
		u := org.UUID()
		params.OrganizationID = &u
	}
	for i, raw := range in.ID {
		id, err := typeid.Parse[typeid.ContactID](raw)
		if err != nil {
			return nil, invalid("query.id["+strconv.Itoa(i)+"]", "must be a contact ID")
		}
		params.Ids = append(params.Ids, id.UUID())
	}
	var out []Contact
	var link string
	err = s.read(ctx, func(q *store.Queries) error {
		rows, err := q.ListContacts(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(c store.ContactsContact) any {
			after.Name, after.ID = strings.ToLower(c.Name), c.ID
			return after
		})
		if err != nil {
			return err
		}
		out, err = s.loadAll(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listContactsOutput{Link: link, Body: out}, nil
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type changesOutput struct {
	Link string    `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": the next page, or, once caught up, the same place again later."`
	Body []Contact `nullable:"false"`
}

func (s *Service) contactChanges(ctx context.Context, in *changesInput) (*changesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ContactChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var out []Contact
	var link string
	err = s.read(ctx, func(q *store.Queries) error {
		rows, err := q.ContactChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(c store.ContactsContact) any {
			return httpapi.FeedKey{Xid: c.ChangeXid.Uint64, ID: c.ID}
		})
		if err != nil {
			return err
		}
		out, err = s.loadAll(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &changesOutput{Link: link, Body: out}, nil
}

func (s *Service) getContact(ctx context.Context, in *contactInput) (*contactOutput, error) {
	var out Contact
	err := s.read(ctx, func(q *store.Queries) error {
		row, err := q.GetContact(ctx, in.ContactID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		out, err = s.load(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &contactOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) updateContact(ctx context.Context, in *updateContactInput) (*contactOutput, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	if b.Name.Sent && b.Name.Null {
		return nil, invalid("body.name", "can't be cleared")
	}
	var out Contact
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := q.LockContact(ctx, in.ContactID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		p := store.SaveContactParams{ID: row.ID, Name: row.Name, Title: row.Title, OrganizationID: row.OrganizationID,
			Website: row.Website, OwnerID: row.OwnerID, UpdatedBy: actor(ctx)}
		if b.Name.Set() {
			p.Name = strings.TrimSpace(b.Name.Value)
		}
		if b.Title.Sent {
			p.Title = trimmed(patchValue(b.Title))
		}
		if b.Website.Sent {
			p.Website = patchValue(b.Website)
		}
		if b.OwnerID.Sent {
			p.OwnerID = userOf(patchValue(b.OwnerID))
		}
		if b.OrganizationID.Sent {
			org := patchValue(b.OrganizationID)
			if err := checkOrganization(ctx, q, row.Kind, row.ID, org); err != nil {
				return err
			}
			p.OrganizationID = uuidOf(org)
		}
		emails, phones, err := normalize(row.Kind, p.Title, p.Website, b.Emails.Value, b.Phones.Value)
		if err != nil {
			return err
		}
		saved, err := q.SaveContact(ctx, p)
		if err != nil {
			return err
		}
		if b.Emails.Sent {
			if err := q.ClearEmails(ctx, row.ID); err != nil {
				return err
			}
			if err := saveChannels(ctx, q, row.ID, emails, nil); err != nil {
				return err
			}
		}
		if b.Phones.Sent {
			if err := q.ClearPhones(ctx, row.ID); err != nil {
				return err
			}
			if err := saveChannels(ctx, q, row.ID, nil, phones); err != nil {
				return err
			}
		}
		out, err = s.load(ctx, q, saved)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &contactOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) deleteContact(ctx context.Context, in *deleteContactInput) (*struct{}, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := q.LockContact(ctx, in.ContactID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return nil // gone already, or never was: what was asked for is so
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		_, err = q.TrashContact(ctx, store.TrashContactParams{ID: row.ID, UpdatedBy: actor(ctx)})
		return err
	})
	return nil, err
}

// load is a contact as the API shows it, with its emails and phones.
func (s *Service) load(ctx context.Context, q *store.Queries, row store.ContactsContact) (Contact, error) {
	all, err := s.loadAll(ctx, q, []store.ContactsContact{row})
	if err != nil {
		return Contact{}, err
	}
	return all[0], nil
}

func (s *Service) loadAll(ctx context.Context, q *store.Queries, rows []store.ContactsContact) ([]Contact, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	emails, err := q.ListEmails(ctx, ids)
	if err != nil {
		return nil, err
	}
	phones, err := q.ListPhones(ctx, ids)
	if err != nil {
		return nil, err
	}
	byEmail, byPhone := map[uuid.UUID][]ContactEmail{}, map[uuid.UUID][]ContactPhone{}
	for _, e := range emails {
		byEmail[e.ContactID] = append(byEmail[e.ContactID], ContactEmail{Address: e.Address, Label: e.Label})
	}
	for _, p := range phones {
		byPhone[p.ContactID] = append(byPhone[p.ContactID], ContactPhone{Number: p.Number, Label: p.Label})
	}
	out := make([]Contact, 0, len(rows))
	for _, r := range rows {
		c := Contact{ID: typeid.ContactID(r.ID), Kind: r.Kind, Name: r.Name, Title: r.Title, Website: r.Website,
			Emails: byEmail[r.ID], Phones: byPhone[r.ID], Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
			UpdatedAt: r.UpdatedAt.UTC(), CustomFields: map[string]any{}}
		if c.Emails == nil {
			c.Emails = []ContactEmail{}
		}
		if c.Phones == nil {
			c.Phones = []ContactPhone{}
		}
		if r.OrganizationID != nil {
			c.OrganizationID = new(typeid.ContactID(*r.OrganizationID))
		}
		if r.OwnerID != nil {
			c.OwnerID = new(typeid.UserID(*r.OwnerID))
		}
		if r.CreatedBy != nil {
			c.CreatedBy = new(typeid.UserID(*r.CreatedBy))
		}
		if r.UpdatedBy != nil {
			c.UpdatedBy = new(typeid.UserID(*r.UpdatedBy))
		}
		if r.DeletedAt.Valid {
			c.DeletedAt = new(r.DeletedAt.Time.UTC())
		}
		if len(r.CustomFields) > 0 {
			if err := json.Unmarshal(r.CustomFields, &c.CustomFields); err != nil {
				return nil, err
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func saveChannels(ctx context.Context, q *store.Queries, id uuid.UUID, emails []ContactEmail, phones []ContactPhone) error {
	for i, e := range emails {
		if err := q.AddEmail(ctx, store.AddEmailParams{ContactID: id, Position: int16(i), Address: e.Address,
			Label: e.Label}); err != nil {
			return err
		}
	}
	for i, p := range phones {
		if err := q.AddPhone(ctx, store.AddPhoneParams{ContactID: id, Position: int16(i), Number: p.Number,
			Label: p.Label}); err != nil {
			return err
		}
	}
	return nil
}

var e164 = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)

// normalize checks what depends on the kind and the values' forms, and returns the emails (domains lowercased) and
// phones as they're kept.
func normalize(kind string, title, website *string, emails []ContactEmail, phones []ContactPhone) ([]ContactEmail, []ContactPhone, error) {
	var details []error
	if kind == contactsclient.KindOrganization && title != nil {
		details = append(details, detail("body.title", "is a person's: an organization has none"))
	}
	if website != nil {
		if kind == contactsclient.KindPerson {
			details = append(details, detail("body.website", "is an organization's: a person has none"))
		} else if u, err := url.Parse(*website); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			details = append(details, detail("body.website", "must be an http or https URL"))
		}
	}
	outEmails := make([]ContactEmail, 0, len(emails))
	seen := map[string]bool{}
	for i, e := range emails {
		addr := strings.TrimSpace(e.Address)
		parsed, err := mail.ParseAddress(addr)
		local, domain, ok := strings.Cut(addr, "@")
		if err != nil || parsed.Address != addr || !ok || local == "" || !strings.Contains(domain, ".") {
			details = append(details, detail("body.emails["+strconv.Itoa(i)+"].address", "must be an email address"))
			continue
		}
		addr = local + "@" + strings.ToLower(domain)
		if seen[strings.ToLower(addr)] {
			details = append(details, detail("body.emails["+strconv.Itoa(i)+"].address", "is listed twice"))
			continue
		}
		seen[strings.ToLower(addr)] = true
		outEmails = append(outEmails, ContactEmail{Address: addr, Label: trimmed(e.Label)})
	}
	outPhones := make([]ContactPhone, 0, len(phones))
	for i, p := range phones {
		n := strings.TrimSpace(p.Number)
		if !e164.MatchString(n) {
			details = append(details, detail("body.phones["+strconv.Itoa(i)+"].number",
				"must be in E.164: a plus, the country code, then the number, such as +14155550123"))
			continue
		}
		if slices.ContainsFunc(outPhones, func(o ContactPhone) bool { return o.Number == n }) {
			details = append(details, detail("body.phones["+strconv.Itoa(i)+"].number", "is listed twice"))
			continue
		}
		outPhones = append(outPhones, ContactPhone{Number: n, Label: trimmed(p.Label)})
	}
	if len(details) > 0 {
		return nil, nil, httpapi.NewError(http.StatusUnprocessableEntity, "The given data was invalid.", details...)
	}
	return outEmails, outPhones, nil
}

// checkOrganization checks a person's organization is one of the workspace's organizations, not deleted.
func checkOrganization(ctx context.Context, q *store.Queries, kind string, self uuid.UUID, org *typeid.ContactID) error {
	if org == nil {
		return nil
	}
	if kind != contactsclient.KindPerson {
		return invalid("body.organization_id", "is a person's: an organization has none")
	}
	row, err := q.GetContact(ctx, org.UUID())
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.DeletedAt.Valid || row.Kind != contactsclient.KindOrganization ||
		row.ID == self)) {
		return invalid("body.organization_id", "must be one of the workspace's organizations")
	}
	return err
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

func uuidOf(id *typeid.ContactID) *uuid.UUID {
	if id == nil {
		return nil
	}
	return new(id.UUID())
}

func userOf(id *typeid.UserID) *uuid.UUID {
	if id == nil {
		return nil
	}
	return new(id.UUID())
}

func detail(location, message string) error {
	return &huma.ErrorDetail{Location: location, Message: message}
}

func invalid(location, message string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, "The given data was invalid.", detail(location, message))
}

// contactPath is the contact's path in its workspace, the tenant.
func contactPath(tenant, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/contacts/" + typeid.ContactID(id).String()
}

var (
	errNotFound = huma.Error404NotFound("There's no such contact.")
)

// Internal is the service's internal handler, for other services through its client, and its part of a workspace's
// export and import, by the contract every part keeps (internal/export).
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+contactsclient.LookupsPath, s.lookupEndpoint)
	kinds := s.exportKinds()
	export.Mount(mux, kinds...)
	export.MountImports(mux, s.pool, Name, kinds...)
	return mux
}

func (s *Service) lookupEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in contactsclient.Lookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || in.Workspace.IsZero() ||
		len(in.IDs) > contactsclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	found := contactsclient.Found{Contacts: []contactsclient.Contact{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		ids := typeid.UUIDs(in.IDs)
		rows, err := q.LookupContacts(ctx, ids)
		if err != nil {
			return err
		}
		emails, err := q.ListEmails(ctx, ids)
		if err != nil {
			return err
		}
		phones, err := q.ListPhones(ctx, ids)
		if err != nil {
			return err
		}
		for _, row := range rows {
			ct := contactsclient.Contact{ID: typeid.ContactID(row.ID), Kind: row.Kind, Name: row.Name,
				Deleted: row.DeletedAt.Valid, Emails: []string{}, Phones: []string{}}
			for _, e := range emails {
				if e.ContactID == row.ID {
					ct.Emails = append(ct.Emails, e.Address)
				}
			}
			for _, p := range phones {
				if p.ContactID == row.ID {
					ct.Phones = append(ct.Phones, p.Number)
				}
			}
			found.Contacts = append(found.Contacts, ct)
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "looking up contacts", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, found)
}
