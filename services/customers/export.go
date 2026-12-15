package customers

import (
	"context"
	"encoding/json/v2"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/customers/internal/store"
)

// The service's part of a workspace's export and import (internal/export): its customers, their places and the roles
// contacts hold on them. An import makes each through the writes the API makes, keeping its ID, so whatever names it
// (a deal) names it still; one the workspace has by that ID is brought to the row's fields. A customer names a
// contact by ID: the export's contacts come before its customers, so an import makes the contact first. A delete is
// never exported: what's in the trash stays with its workspace.

// Components implements service.Components: its import ledger's tables, and internal/filter's stored queries for
// its customers' list, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{export.LedgerMigrations(Name), filter.Migrations(Name)}
}

// ExportedCustomer is a customer, as the export holds it.
type ExportedCustomer struct {
	ID           typeid.CustomerID `json:"id"`
	ContactID    typeid.ContactID  `json:"contact_id"`
	Kind         string            `json:"kind"`
	Name         string            `json:"name"`
	Currency     *string           `json:"currency"`
	OwnerID      *typeid.UserID    `json:"owner_id"`
	CustomFields map[string]any    `json:"custom_fields"`
	Version      int32             `json:"version"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	CreatedBy    *typeid.UserID    `json:"created_by"`
	UpdatedBy    *typeid.UserID    `json:"updated_by"`
}

// ExportedPlace is one of a customer's places, as the export holds it.
type ExportedPlace struct {
	ID         typeid.PlaceID    `json:"id"`
	CustomerID typeid.CustomerID `json:"customer_id"`
	Label      string            `json:"label"`
	Address    Address           `json:"address"`
	Point      *GeoPoint         `json:"point"`
	Notes      *string           `json:"notes"`
	Version    int32             `json:"version"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
	CreatedBy  *typeid.UserID    `json:"created_by"`
	UpdatedBy  *typeid.UserID    `json:"updated_by"`
}

// ExportedRole is a contact's role on a customer, as the export holds it.
type ExportedRole struct {
	ID         typeid.CustomerRoleID `json:"id"`
	CustomerID typeid.CustomerID     `json:"customer_id"`
	ContactID  typeid.ContactID      `json:"contact_id"`
	Role       string                `json:"role"`
	Version    int32                 `json:"version"`
	CreatedAt  time.Time             `json:"created_at"`
	CreatedBy  *typeid.UserID        `json:"created_by"`
}

// The columns an import makes afresh: the write's own.
var fresh = []string{"version", "created_at", "updated_at", "created_by", "updated_by"}

// exportKinds are the service's kinds, each before those that name it.
func (s *Service) exportKinds() []export.Kind {
	return []export.Kind{
		{
			Name: "customers", Description: "A customer: an account held by a contact, a person or an organization.",
			Columns: []string{"id", "contact_id", "kind", "name", "currency", "owner_id", "custom_fields", "version",
				"created_at", "updated_at", "created_by", "updated_by"},
			Import: export.ImportInfo{Imported: true, Fresh: append([]string{"custom_fields"}, fresh...),
				Note: "Each keeps its ID, and its contact, which the workspace has to have: the export's contacts " +
					"come first. A customer the workspace has by the same ID is updated to match. Custom fields come " +
					"through once the workspace defines its own."},
			Read: s.exportCustomers,
			Importer: &export.Importer{Source: export.SourceField("id"), Apply: s.importCustomer,
				Revert: revertCustomer},
		},
		{
			Name: "places", Description: "One of a customer's places: where work happens for it, with its address " +
				"and notes.",
			Columns: []string{"id", "customer_id", "label", "address", "notes", "version", "created_at", "updated_at",
				"created_by", "updated_by"},
			Import: export.ImportInfo{Imported: true, Fresh: fresh, Note: "Each keeps its ID. A place the workspace " +
				"has by the same ID is updated to match."},
			Read:     s.exportPlaces,
			Importer: &export.Importer{Source: export.SourceField("id"), Apply: importPlace, Revert: revertPlace},
		},
		{
			Name: "roles", Description: "A contact's role on a customer: primary, admin, billing, authorized or " +
				"read_only.",
			Columns: []string{"id", "customer_id", "contact_id", "role", "version", "created_at", "created_by"},
			Import: export.ImportInfo{Imported: true, Fresh: []string{"version", "created_at", "created_by"},
				Note: "Each keeps its ID. A contact who holds the role on the customer already keeps the one they " +
					"hold."},
			Read:     s.exportRoles,
			Importer: &export.Importer{Source: export.SourceField("id"), Apply: s.importRole, Revert: revertRole},
		},
	}
}

func (s *Service) exportCustomers(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any,
	string, error) {
	return export.ByID(ctx, s.pool, workspace, cursor, limit,
		func(tx pgx.Tx, after *uuid.UUID, n int32) ([]store.CustomersCustomer, error) {
			return store.New(tx).ExportCustomers(ctx, store.ExportCustomersParams{After: after, RowLimit: n})
		}, func(r store.CustomersCustomer) uuid.UUID { return r.ID },
		func(r store.CustomersCustomer) (any, error) {
			c, err := toCustomer(r)
			return ExportedCustomer{ID: c.ID, ContactID: c.ContactID, Kind: c.Kind, Name: c.Name, Currency: c.Currency,
				OwnerID: c.OwnerID, CustomFields: c.CustomFields, Version: c.Version, CreatedAt: c.CreatedAt,
				UpdatedAt: c.UpdatedAt, CreatedBy: c.CreatedBy, UpdatedBy: c.UpdatedBy}, err
		})
}

func (s *Service) exportPlaces(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	return export.ByID(ctx, s.pool, workspace, cursor, limit,
		func(tx pgx.Tx, after *uuid.UUID, n int32) ([]store.CustomersPlace, error) {
			return store.New(tx).ExportPlaces(ctx, store.ExportPlacesParams{After: after, RowLimit: n})
		}, func(r store.CustomersPlace) uuid.UUID { return r.ID },
		func(r store.CustomersPlace) (any, error) {
			p := toPlace(r)
			return ExportedPlace{ID: p.ID, CustomerID: p.CustomerID, Label: p.Label, Address: p.Address,
				Point: p.Point, Notes: p.Notes, Version: p.Version, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
				CreatedBy: p.CreatedBy, UpdatedBy: p.UpdatedBy}, nil
		})
}

func (s *Service) exportRoles(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	return export.ByID(ctx, s.pool, workspace, cursor, limit,
		func(tx pgx.Tx, after *uuid.UUID, n int32) ([]store.CustomersRole, error) {
			return store.New(tx).ExportRoles(ctx, store.ExportRolesParams{After: after, RowLimit: n})
		}, func(r store.CustomersRole) uuid.UUID { return r.ID },
		func(r store.CustomersRole) (any, error) {
			o := toRole(r)
			return ExportedRole{ID: o.ID, CustomerID: o.CustomerID, ContactID: o.ContactID, Role: o.Role,
				Version: o.Version, CreatedAt: o.CreatedAt, CreatedBy: o.CreatedBy}, nil
		})
}

// customerOf is the workspace's customer a row of another kind names: the one this import makes of that customer's
// row, or the workspace's own. In a dry run, one this import plans to make isn't there yet, and isn't checked.
func customerOf(ctx context.Context, q *store.Queries, row export.Row, id typeid.CustomerID) (typeid.CustomerID,
	error) {
	made, known, err := row.Resolve("customers", id.String())
	if err != nil {
		return id, err
	}
	if known {
		if id, err = typeid.Parse[typeid.CustomerID](made); err != nil {
			return id, err
		}
		if row.DryRun {
			return id, nil
		}
	}
	if err := liveCustomer(ctx, q, id); errors.Is(err, errNoCustomer) {
		return id, httpapi.Invalid("body.customer_id", "must be one of the workspace's customers")
	} else if err != nil {
		return id, err
	}
	return id, nil
}

// heldBy is the workspace's contact of id, and whether it has it: in a dry run, one it doesn't have yet may be one
// this import's contacts make, which come first. Contacts are another service's, checked through its client.
func (s *Service) heldBy(ctx context.Context, row export.Row, id typeid.ContactID) (kind string, ok bool,
	err error) {
	found, err := s.contacts.Lookup(ctx, row.Workspace, []uuid.UUID{id.UUID()})
	if err != nil {
		return "", false, err
	}
	c, ok := found[id.UUID()]
	if !ok || c.Deleted {
		if row.DryRun {
			return "", true, nil
		}
		return "", false, nil
	}
	return c.Kind, true, nil
}

// importedCustomer is a customer, as an import takes it and as its undo puts it back.
type importedCustomer struct {
	ID        typeid.CustomerID `json:"id"`
	ContactID typeid.ContactID  `json:"contact_id"`
	Kind      string            `json:"kind"`
	Name      string            `json:"name"`
	Currency  *string           `json:"currency"`
	OwnerID   *typeid.UserID    `json:"owner_id"`
}

func (s *Service) importCustomer(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedCustomer
	if err := json.Unmarshal(row.Data, &in); err != nil || in.ID.IsZero() || in.ContactID.IsZero() {
		return export.Refused("It isn't a customer's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 200:
		return export.RefusedFor(httpapi.Invalid("body.name", "must be 1 to 200 characters"))
	case in.Currency != nil && !currencyCode.MatchString(*in.Currency):
		return export.RefusedFor(httpapi.Invalid("body.currency", "must be an ISO 4217 code, such as USD"))
	}
	kind, ok, err := s.heldBy(ctx, row, in.ContactID)
	if err != nil {
		return export.Result{}, err
	}
	if !ok {
		return export.RefusedFor(httpapi.Invalid("body.contact_id", "must be one of the workspace's contacts"))
	}
	if kind != "" {
		in.Kind = kind // the contact's, as the API copies it
	}
	id, err := export.TargetID(row, in.ID.UUID())
	if err != nil {
		return export.Result{}, err
	}
	q := store.New(tx)
	have, err := q.GetCustomer(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return export.Result{}, err
	case have.DeletedAt.Valid:
		id = uuid.NewV7() // its ID is in the workspace's trash: it's made anew
	default:
		before := importedCustomer{ID: typeid.CustomerID(have.ID), ContactID: typeid.ContactID(have.ContactID),
			Kind: have.Kind, Name: have.Name, Currency: have.Currency, OwnerID: userID(have.OwnerID)}
		if before.ContactID != in.ContactID {
			return export.Refused("The workspace's customer with its ID is held by another contact: who holds a " +
				"customer never changes."), nil
		}
		diff := export.Diffs{}
		diff.Add("name", before.Name, in.Name)
		diff.Add("currency", before.Currency, in.Currency)
		diff.Add("owner_id", before.OwnerID, in.OwnerID)
		res := export.Result{Outcome: export.Update, Target: before.ID.String(), Diff: diff,
			Before: export.Value(before)}
		if len(diff) == 0 {
			return export.Result{Outcome: export.Unchanged, Target: res.Target}, nil
		}
		if row.DryRun {
			return res, nil
		}
		return res, putCustomer(ctx, q, have.ID, in, row.Actor)
	}
	in.ID = typeid.CustomerID(id)
	res := export.Result{Outcome: export.Create, Target: in.ID.String()}
	if row.DryRun {
		return res, nil
	}
	body := createCustomerInput{}.Body // the create's own body, as the API would have had it
	body.ID, body.ContactID, body.Name, body.Currency, body.OwnerID = &in.ID, in.ContactID, &in.Name, in.Currency,
		in.OwnerID
	digest, err := httpapi.CreateDigest(body)
	if err != nil {
		return export.Result{}, err
	}
	_, err = q.CreateCustomer(ctx, store.CreateCustomerParams{ID: id, ContactID: in.ContactID.UUID(), Kind: in.Kind,
		Name: in.Name, Currency: in.Currency, OwnerID: userOf(in.OwnerID), CreateDigest: digest,
		CreatedBy: &row.Actor})
	return res, err
}

// putCustomer makes the customer of id what c is, as actor: what an import's update and its undo write. Who holds it
// never changes.
func putCustomer(ctx context.Context, q *store.Queries, id uuid.UUID, c importedCustomer, actor uuid.UUID) error {
	_, err := q.SaveCustomer(ctx, store.SaveCustomerParams{ID: id, Name: c.Name, Currency: c.Currency,
		OwnerID: userOf(c.OwnerID), UpdatedBy: &actor})
	return err
}

func revertCustomer(ctx context.Context, tx pgx.Tx, c export.Change) error {
	_, id, err := typeid.Split(c.Target)
	if err != nil {
		return err
	}
	q := store.New(tx)
	if c.Action == export.Create {
		_, err := q.TrashCustomer(ctx, store.TrashCustomerParams{ID: id, UpdatedBy: &c.Actor})
		return export.Gone(err)
	}
	var before importedCustomer
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	return export.Gone(putCustomer(ctx, q, id, before, c.Actor))
}

// importedPlace is a place, as an import takes it and as its undo puts it back.
type importedPlace struct {
	ID         typeid.PlaceID    `json:"id"`
	CustomerID typeid.CustomerID `json:"customer_id"`
	Label      string            `json:"label"`
	Address    Address           `json:"address"`
	Point      *GeoPoint         `json:"point"`
	Notes      *string           `json:"notes"`
}

// check is p as the API keeps it, or the 422 the API answers it with.
func (p importedPlace) check() (importedPlace, error) {
	p.Label, p.Notes = strings.TrimSpace(p.Label), trimmed(p.Notes)
	addr, err := normalizeAddress(p.Address, "body.address")
	if err != nil {
		return p, err
	}
	p.Address = addr
	lng, lat, err := checkPoint(p.Point, "body.point")
	if err != nil {
		return p, err
	}
	p.Point = toPoint(lng, lat)
	long := func(s *string, n int) bool { return s != nil && utf8.RuneCountInString(*s) > n }
	switch {
	case p.Label == "" || utf8.RuneCountInString(p.Label) > 100:
		return p, httpapi.Invalid("body.label", "must be 1 to 100 characters")
	case long(p.Notes, 2000):
		return p, httpapi.Invalid("body.notes", "must be at most 2000 characters")
	case len(addr.Lines) > 5:
		return p, httpapi.Invalid("body.address.lines", "may have 5 lines at most")
	case slices.ContainsFunc([]*string{addr.DependentLocality, addr.Locality, addr.Region},
		func(s *string) bool { return long(s, 100) }) || long(addr.PostalCode, 20) || long(addr.SortingCode, 20):
		return p, httpapi.Invalid("body.address", "has a part longer than the API takes")
	}
	return p, nil
}

func importPlace(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedPlace
	if err := json.Unmarshal(row.Data, &in); err != nil || in.ID.IsZero() || in.CustomerID.IsZero() {
		return export.Refused("It isn't a place's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	in, err := in.check()
	if err != nil {
		return export.RefusedFor(err)
	}
	q := store.New(tx)
	if in.CustomerID, err = customerOf(ctx, q, row, in.CustomerID); err != nil {
		return export.RefusedFor(err)
	}
	id, err := export.TargetID(row, in.ID.UUID())
	if err != nil {
		return export.Result{}, err
	}
	have, err := q.GetPlace(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return export.Result{}, err
	case have.DeletedAt.Valid:
		id = uuid.NewV7() // its ID is in the workspace's trash: it's made anew
	default:
		p := toPlace(have)
		before := importedPlace{ID: p.ID, CustomerID: p.CustomerID, Label: p.Label, Address: p.Address,
			Point: p.Point, Notes: p.Notes}
		if before.CustomerID != in.CustomerID {
			return export.Refused("The workspace's place with its ID is another customer's: a place never moves " +
				"between customers."), nil
		}
		diff := export.Diffs{}
		diff.Add("label", before.Label, in.Label)
		diff.Add("address", before.Address, in.Address)
		diff.Add("point", before.Point, in.Point)
		diff.Add("notes", before.Notes, in.Notes)
		target := before.ID.String()
		if len(diff) == 0 {
			return export.Result{Outcome: export.Unchanged, Target: target}, nil
		}
		res := export.Result{Outcome: export.Update, Target: target, Diff: diff, Before: export.Value(before)}
		if row.DryRun {
			return res, nil
		}
		return res, putPlace(ctx, q, have.ID, in, row.Actor)
	}
	in.ID = typeid.PlaceID(id)
	res := export.Result{Outcome: export.Create, Target: in.ID.String()}
	if row.DryRun {
		return res, nil
	}
	digest, err := httpapi.CreateDigest(placeBody{ID: &in.ID, Label: in.Label, Address: in.Address, Point: in.Point,
		Notes: in.Notes})
	if err != nil {
		return export.Result{}, err
	}
	a := in.Address
	_, err = q.CreatePlace(ctx, store.CreatePlaceParams{ID: id, CustomerID: in.CustomerID.UUID(), Label: in.Label,
		Country: a.Country, Lines: a.Lines, DependentLocality: a.DependentLocality, Locality: a.Locality,
		Region: a.Region, PostalCode: a.PostalCode, SortingCode: a.SortingCode, Notes: in.Notes,
		Longitude: longitude(in.Point), Latitude: latitude(in.Point), CreateDigest: digest, CreatedBy: &row.Actor})
	return res, err
}

// putPlace makes the place of id what p is, as actor: what an import's update and its undo write.
func putPlace(ctx context.Context, q *store.Queries, id uuid.UUID, p importedPlace, actor uuid.UUID) error {
	a := p.Address
	_, err := q.SavePlace(ctx, store.SavePlaceParams{ID: id, Label: p.Label, Country: a.Country, Lines: a.Lines,
		DependentLocality: a.DependentLocality, Locality: a.Locality, Region: a.Region, PostalCode: a.PostalCode,
		SortingCode: a.SortingCode, Notes: p.Notes, Longitude: longitude(p.Point), Latitude: latitude(p.Point),
		UpdatedBy: &actor})
	return err
}

// longitude and latitude are a point's, or none without one.
func longitude(p *GeoPoint) *float64 {
	if p == nil {
		return nil
	}
	return &p.Longitude
}

func latitude(p *GeoPoint) *float64 {
	if p == nil {
		return nil
	}
	return &p.Latitude
}

func revertPlace(ctx context.Context, tx pgx.Tx, c export.Change) error {
	_, id, err := typeid.Split(c.Target)
	if err != nil {
		return err
	}
	q := store.New(tx)
	if c.Action == export.Create {
		_, err := q.TrashPlace(ctx, store.TrashPlaceParams{ID: id, UpdatedBy: &c.Actor})
		return export.Gone(err)
	}
	var before importedPlace
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	return export.Gone(putPlace(ctx, q, id, before, c.Actor))
}

// importedRole is a role, as an import takes it.
type importedRole struct {
	ID         typeid.CustomerRoleID `json:"id"`
	CustomerID typeid.CustomerID     `json:"customer_id"`
	ContactID  typeid.ContactID      `json:"contact_id"`
	Role       string                `json:"role"`
}

func (s *Service) importRole(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedRole
	if err := json.Unmarshal(row.Data, &in); err != nil || in.ID.IsZero() || in.CustomerID.IsZero() ||
		in.ContactID.IsZero() {
		return export.Refused("It isn't a role's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	if !slices.Contains(Roles, in.Role) {
		return export.RefusedFor(httpapi.Invalid("body.role",
			"must be primary, admin, billing, authorized or read_only"))
	}
	q := store.New(tx)
	var err error
	if in.CustomerID, err = customerOf(ctx, q, row, in.CustomerID); err != nil {
		return export.RefusedFor(err)
	}
	if _, ok, err := s.heldBy(ctx, row, in.ContactID); err != nil {
		return export.Result{}, err
	} else if !ok {
		return export.RefusedFor(httpapi.Invalid("body.contact_id", "must be one of the workspace's contacts"))
	}
	id, err := export.TargetID(row, in.ID.UUID())
	if err != nil {
		return export.Result{}, err
	}
	// Roles are never changed: the same role is there already, by its ID or as the contact's on the customer.
	have, err := q.GetRole(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return export.Result{}, err
	case have.DeletedAt.Valid:
		id = uuid.NewV7() // its ID is in the workspace's trash: it's made anew
	case have.CustomerID != in.CustomerID.UUID() || have.ContactID != in.ContactID.UUID() || have.Role != in.Role:
		return export.Refused("The workspace's role with its ID is another: a role never changes."), nil
	default:
		return export.Result{Outcome: export.Unchanged, Target: typeid.CustomerRoleID(have.ID).String()}, nil
	}
	held, err := q.HeldRole(ctx, store.HeldRoleParams{CustomerID: in.CustomerID.UUID(),
		ContactID: in.ContactID.UUID(), Role: in.Role})
	if err == nil {
		return export.Result{Outcome: export.Unchanged, Target: typeid.CustomerRoleID(held.ID).String()}, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return export.Result{}, err
	}
	in.ID = typeid.CustomerRoleID(id)
	res := export.Result{Outcome: export.Create, Target: in.ID.String()}
	if row.DryRun {
		return res, nil
	}
	body := createRoleInput{}.Body // the create's own body, as the API would have had it
	body.ID, body.ContactID, body.Role = &in.ID, in.ContactID, in.Role
	digest, err := httpapi.CreateDigest(body)
	if err != nil {
		return export.Result{}, err
	}
	_, err = q.CreateRole(ctx, store.CreateRoleParams{ID: id, CustomerID: in.CustomerID.UUID(),
		ContactID: in.ContactID.UUID(), Role: in.Role, CreateDigest: digest, CreatedBy: &row.Actor})
	return res, err
}

func revertRole(ctx context.Context, tx pgx.Tx, c export.Change) error {
	_, id, err := typeid.Split(c.Target)
	if err != nil {
		return err
	}
	_, err = store.New(tx).TrashRole(ctx, store.TrashRoleParams{ID: id, UpdatedBy: &c.Actor})
	return export.Gone(err)
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
