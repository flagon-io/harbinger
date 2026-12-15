// Package catalog is the Catalog foundation app (docs/product/core-and-apps.md#foundation-apps): what a business
// sells, the services it performs and the products it supplies, each with its price. Every workspace has it, and
// every app that prices work reads it through its client (services/catalog/client), never its tables: a job's line
// items in Field service, later a quote's and an invoice's.
//
// A price is money's rate (internal/money): an exact decimal string of the currency's minor units, its currency and
// the unit it's per, so a price finer than a cent is kept exactly and nothing holds a float. Each price carries its tax
// behavior and each item its tax code, as time, place and money decides, though tax isn't computed yet.
//
// Its items follow offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): a create takes the ID the caller made, every write an
// Idempotency-Key and If-Match, a delete leaves a tombstone, and GET .../catalog-items/changes is the feed of what
// changed since a cursor.
package catalog

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/catalog/internal/store"
)

// Name is the service's name and its schema's.
const Name = "catalog"

// ItemObject is the item's object key, as feeds and references name it.
const ItemObject = "catalog.item"

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the catalog service.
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

// items is where a workspace's catalog is.
const items = "/workspaces/{" + httpapi.WorkspaceParam + "}/catalog-items"

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Catalog",
		Description: "What a workspace sells: the services it performs and the products it supplies, and their prices."})
	tags := []string{"Catalog"}
	read, write := auth.Workspace(scope.CatalogItemsRead), auth.Workspace(scope.CatalogItemsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-catalog-item", Method: http.MethodPost, Path: items, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("catalog.item:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated,
		Summary:       "Add a catalog item",
		Description: "Adds a service or a product to the workspace's catalog, with its price per unit: an exact " +
			"decimal string of the currency's minor units (`\"12500\"` is $125.00), its ISO 4217 currency and the " +
			"unit it's per. A service may say how long it usually takes, in seconds. A regulated product carries " +
			"its `registration_number` and `active_ingredient`, as its label gives them, for application records to " +
			"copy. Send `id` to give it the ID " +
			"you made for it (an `item_` TypeID over a UUIDv7, as a device offline does): the same create sent " +
			"again answers 200 with the item as it is, changing nothing, and one with another body is 409. An ID is unique in the workspace alone. " +
			"Answers 201 with the item made, its `Location` header the new item's path. Send an `Idempotency-Key` " +
			"to retry safely.",
	}), s.createItem)
	huma.Register(api, huma.Operation{
		OperationID: "list-catalog-items", Method: http.MethodGet, Path: items, Tags: tags, Security: read,
		Extensions: httpapi.Permission("catalog.item:read", httpapi.Tool()),
		Summary:    "List catalog items",
		Description: "The workspace's catalog, by name, a page at a time: `limit` of them (25 unless it says, 100 at " +
			"most), and, when there are more, the next page's URL in `Link` (rel=\"next\"). `kind` keeps services " +
			"or products, `active` those offered or not, `regulated` the regulated products (those with a " +
			"registration number) or the rest, and `q` those whose name has it, case aside: use `q` to " +
			"find an item someone names, such as \"the furnace tune-up\". Reads only; changes nothing.",
	}, s.listItems)
	huma.Register(api, huma.Operation{
		OperationID: "get-catalog-item", Method: http.MethodGet, Path: items + "/{itemId}", Tags: tags,
		Extensions: httpapi.Permission("catalog.item:read", httpapi.Tool()),
		Security:   read,
		Summary:    "Get a catalog item",
		Description: "One of the workspace's catalog items, by its ID, with its price and the `version` to send in " +
			"`If-Match` when changing it. Any other, another workspace's included, is 404. Reads only; changes nothing.",
	}, s.getItem)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-catalog-item", Method: http.MethodPatch, Path: items + "/{itemId}", Tags: tags,
		Extensions: httpapi.Permission("catalog.item:edit", httpapi.Tool()),
		Security:   write,
		Summary:    "Change a catalog item",
		Description: "Changes only the fields sent, as a JSON merge patch: a field left out is left as it is. " +
			"A new `unit_price` applies to what is priced from now on, never to what already used it. Set `active` to " +
			"false to stop offering it: it stays on everything that used it, and a document that priced it keeps " +
			"the price it had. `duration` null clears it. Send `If-Match` with the version you saw to be refused " +
			"(412) if it changed since, and an `Idempotency-Key` to retry safely. Answers with the item.",
	}), s.updateItem)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-catalog-item", Method: http.MethodDelete, Path: items + "/{itemId}", Tags: tags,
		Extensions: httpapi.Permission("catalog.item:delete", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusNoContent,
		Summary: "Delete a catalog item",
		Description: "Deletes an item: it leaves the catalog, and the changes feed reports it removed. What priced " +
			"it keeps the price it had. It's idempotent: one already gone, or never there, is 204 too. Send " +
			"`If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.deleteItem)
	huma.Register(api, huma.Operation{
		OperationID: "list-catalog-item-changes", Method: http.MethodGet,
		Extensions: httpapi.Permission("catalog.item:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Path:       items + "/changes", Tags: tags, Security: read,
		Summary: "List what changed in the catalog",
		Description: "Every item made, changed or deleted since the cursor, in the order the changes happened, each " +
			"once, as it is now: one deleted is its tombstone, with `deleted_at` set. For keeping a copy, as a device " +
			"offline does: start with no cursor, then follow `Link` (rel=\"next\"), which every page has, an empty " +
			"one included: a feed has no last page, and an empty page means you're caught up.",
	}, s.itemChanges)
}

// Item is a catalog item as the API shows it.
type Item struct {
	ID                 typeid.ItemID `json:"id" doc:"The item's ID."`
	Kind               string        `json:"kind" enum:"service,product" doc:"What it is: a service the business performs, or a product it supplies." example:"service"`
	Name               string        `json:"name" doc:"Its name." example:"Furnace tune-up"`
	Description        string        `json:"description" doc:"What it is, for whoever sells or does it, or empty." example:"Inspect, clean and adjust a gas furnace."`
	UnitPrice          money.Rate    `json:"unit_price" doc:"Its price per unit, before any tax if its tax behavior is exclusive."`
	TaxBehavior        string        `json:"tax_behavior" enum:"exclusive,inclusive" doc:"Whether tax is added to the price (exclusive) or already in it (inclusive)." example:"exclusive"`
	TaxCode            string        `json:"tax_code" doc:"What it is to a tax provider, from its catalog of codes." example:"general"`
	Duration           *int64        `json:"duration" nullable:"true" doc:"How long a service usually takes, in whole seconds, or null." example:"5400"`
	Active             bool          `json:"active" doc:"Whether it's offered: an inactive item stays on what used it, but isn't offered for anything new." example:"true"`
	RegistrationNumber string        `json:"registration_number" doc:"A regulated product's registration number with its regulator, as its label gives it, or empty: an item with one is a regulated product, which application records copy it from." example:"12345-678"`
	ActiveIngredient   string        `json:"active_ingredient" doc:"A regulated product's active ingredients and their share, as its label gives them, or empty." example:"Ingredient A 7.9%"`
	Version            int32         `json:"version" doc:"How many times it's been written: 1 when made, one more with each change. Send it in If-Match." example:"1"`
	CreatedAt          time.Time     `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt          time.Time     `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

func toItem(r store.GetItemRow) Item {
	amount, err := money.Normalize(r.UnitPriceAmount)
	if err != nil {
		amount = r.UnitPriceAmount // the table's check holds it to a decimal: this never happens
	}
	return Item{ID: typeid.ItemID(r.ID), Kind: r.Kind, Name: r.Name, Description: r.Description,
		UnitPrice:   money.Rate{Amount: amount, Currency: r.UnitPriceCurrency, Per: r.Unit},
		TaxBehavior: r.TaxBehavior, TaxCode: r.TaxCode, Duration: r.Duration, Active: r.Active,
		RegistrationNumber: r.RegistrationNumber, ActiveIngredient: r.ActiveIngredient, Version: r.Version,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

type itemBody struct {
	ID                 *typeid.ItemID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: an item_ TypeID over a UUIDv7. One is made if it's left out."`
	Kind               string         `json:"kind" enum:"service,product" doc:"What it is: a service the business performs, or a product it supplies." example:"service"`
	Name               string         `json:"name" minLength:"1" maxLength:"200" doc:"Its name, 1 to 200 characters." example:"Furnace tune-up"`
	Description        string         `json:"description,omitempty" required:"false" maxLength:"2000" doc:"What it is, up to 2000 characters." example:"Inspect, clean and adjust a gas furnace."`
	UnitPrice          money.Rate     `json:"unit_price" doc:"Its price per unit."`
	TaxBehavior        string         `json:"tax_behavior,omitempty" required:"false" enum:"exclusive,inclusive" doc:"Whether tax is added to the price or already in it: exclusive unless it says." example:"exclusive"`
	TaxCode            string         `json:"tax_code,omitempty" required:"false" maxLength:"100" doc:"What it is to a tax provider: general unless it says." example:"general"`
	Duration           *int64         `json:"duration,omitempty" required:"false" minimum:"60" maximum:"2592000" doc:"How long a service usually takes, in whole seconds: a minute to 30 days." example:"5400"`
	Active             *bool          `json:"active,omitempty" required:"false" doc:"Whether it's offered: true unless it says." example:"true"`
	RegistrationNumber string         `json:"registration_number,omitempty" required:"false" maxLength:"100" doc:"A regulated product's registration number with its regulator, as its label gives it: an item with one is a regulated product." example:"12345-678"`
	ActiveIngredient   string         `json:"active_ingredient,omitempty" required:"false" maxLength:"500" doc:"A regulated product's active ingredients and their share, as its label gives them." example:"Ingredient A 7.9%"`
}

type createItemInput struct {
	httpapi.InWorkspace
	Body itemBody
}

// createItemOutput is a create's answer: 201 with the item made, or 200 with the item a create sent again made.
type createItemOutput struct {
	Status   int
	ETag     string `header:"ETag" doc:"The item's version, quoted."`
	Location string `header:"Location" doc:"The item's path."`
	Body     Item
}

type itemOutput struct {
	ETag     string `header:"ETag" doc:"The item's version, quoted: send it in If-Match to change it only if it hasn't changed since."`
	Location string `header:"Location" doc:"The item's path."`
	Body     Item
}

type listItemsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Kind      string `query:"kind" enum:"service,product" doc:"Only services, or only products." example:"service"`
	Active    string `query:"active" enum:"true,false" doc:"Only items offered (true), or only those that aren't (false)." example:"true"`
	Q         string `query:"q" maxLength:"200" doc:"Only items whose name has this in it, case aside." example:"tune"`
	Regulated string `query:"regulated" enum:"true,false" doc:"Only regulated products, those with a registration number (true), or only items without one (false)." example:"true"`
}

type listItemsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Item `nullable:"false"`
}

type itemInput struct {
	httpapi.InWorkspace
	ItemID typeid.ItemID `path:"itemId" doc:"The item's ID."`
}

type writeItemInput struct {
	httpapi.InWorkspace
	ItemID typeid.ItemID `path:"itemId" doc:"The item's ID."`
	httpapi.Precondition
}

type updateItemInput struct {
	httpapi.InWorkspace
	ItemID typeid.ItemID `path:"itemId" doc:"The item's ID."`
	httpapi.Precondition
	Body struct {
		Kind               httpapi.Patch[string] `json:"kind" required:"false" enum:"service,product" doc:"What it is." example:"service"`
		Name               httpapi.Patch[string] `json:"name" required:"false" minLength:"1" maxLength:"200" doc:"Its name." example:"Furnace tune-up"`
		Description        httpapi.Patch[string] `json:"description" required:"false" maxLength:"2000" doc:"What it is, or null for nothing." example:"Inspect, clean and adjust a gas furnace."`
		UnitPrice          *money.Rate           `json:"unit_price,omitempty" required:"false" doc:"Its price per unit."`
		TaxBehavior        httpapi.Patch[string] `json:"tax_behavior" required:"false" enum:"exclusive,inclusive" doc:"Whether tax is added to the price or already in it." example:"exclusive"`
		TaxCode            httpapi.Patch[string] `json:"tax_code" required:"false" maxLength:"100" doc:"What it is to a tax provider." example:"general"`
		Duration           httpapi.Patch[int64]  `json:"duration" required:"false" minimum:"60" maximum:"2592000" doc:"How long a service usually takes, in whole seconds, or null for none." example:"5400"`
		Active             httpapi.Patch[bool]   `json:"active" required:"false" doc:"Whether it's offered." example:"false"`
		RegistrationNumber httpapi.Patch[string] `json:"registration_number" required:"false" maxLength:"100" doc:"A regulated product's registration number, or null for none." example:"12345-678"`
		ActiveIngredient   httpapi.Patch[string] `json:"active_ingredient" required:"false" maxLength:"500" doc:"A regulated product's active ingredients, or null for none." example:"Ingredient A 7.9%"`
	} `contentType:"application/merge-patch+json"`
}

type itemChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

// ItemChange is one entry in the catalog's changes feed: an item as it is now, or, with deleted_at set, the tombstone
// of one deleted.
type ItemChange struct {
	Item
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC, for a tombstone: drop your copy. Null for an item made or changed." example:"2026-12-09T16:00:00Z"`
}

type itemChangesOutput struct {
	Link string       `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []ItemChange `nullable:"false"`
}

// inTenant runs fn in the context's tenant's transaction, refusing a request acting for none.
func (s *Service) inTenant(ctx context.Context, fn func(pgx.Tx) error) error {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	return database.InTenant(ctx, s.pool, t, fn)
}

func (s *Service) run(ctx context.Context, fn func(*store.Queries) error) error {
	return s.inTenant(ctx, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

// who is the person acting, for created_by and updated_by: none for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

func invalid(field, message string) error {
	return huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{Location: field,
		Message: message})
}

// checkPrice checks a price and writes its amount in its shortest form.
func checkPrice(field string, r money.Rate) (money.Rate, error) {
	amount, err := money.Normalize(r.Amount)
	if err != nil {
		return r, invalid(field+".amount", "must be a decimal of minor units, with at most 12 places: \"12500\" is $125.00")
	}
	if _, ok := money.Exponent(r.Currency); !ok {
		return r, invalid(field+".currency", "must be an ISO 4217 currency's code, in capitals: USD")
	}
	if !money.IsUnit(r.Per) {
		return r, invalid(field+".per", "must be one of the units: "+strings.Join(money.UnitKeys(), ", "))
	}
	r.Amount = amount
	return r, nil
}

// errTaken is the answer to a create naming an ID another record has.
var errTaken = huma.Error409Conflict("That ID is taken. Make a new one, or leave it out for one to be made.")

func (s *Service) createItem(ctx context.Context, in *createItemInput) (*createItemOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	price, err := checkPrice("body.unit_price", b.UnitPrice)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return nil, invalid("body.name", "is required")
	}
	params := store.CreateItemParams{Kind: b.Kind, Name: name, Description: strings.TrimSpace(b.Description),
		UnitPriceAmount: price.Amount, UnitPriceCurrency: price.Currency, Unit: price.Per,
		TaxBehavior: or(b.TaxBehavior, "exclusive"), TaxCode: or(strings.TrimSpace(b.TaxCode), "general"),
		Duration: b.Duration, Active: b.Active == nil || *b.Active,
		RegistrationNumber: strings.TrimSpace(b.RegistrationNumber),
		ActiveIngredient:   strings.TrimSpace(b.ActiveIngredient), CreatedBy: who(ctx)}
	if b.ID != nil {
		id := b.ID.UUID()
		if b.ID.IsZero() || id[6]>>4 != 7 {
			return nil, invalid("body.id", "must be an item_ TypeID over a UUIDv7")
		}
		params.ID = &id
	}
	var row store.GetItemRow
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		made, err := q.CreateItem(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is taken: by this create sent before, which answers with the item as it is, changing
			// nothing, or by another write, which is a conflict.
			row, err = q.GetItem(ctx, *params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !sameItem(row, params) {
				return errTaken
			}
			status = http.StatusOK
			return err
		}
		row = store.GetItemRow(made)
		return err
	})
	if err != nil {
		return nil, err
	}
	item := toItem(row)
	return &createItemOutput{Status: status, ETag: httpapi.VersionTag(item.Version), Location: itemPath(tenant, row.ID),
		Body: item}, nil
}

// sameItem reports whether the item row holds what the create p asks for: a create sent again.
func sameItem(row store.GetItemRow, p store.CreateItemParams) bool {
	have, err := money.ParseDecimal(row.UnitPriceAmount)
	if err != nil {
		return false
	}
	want, err := money.ParseDecimal(p.UnitPriceAmount)
	if err != nil {
		return false
	}
	sameDuration := (row.Duration == nil) == (p.Duration == nil) &&
		(row.Duration == nil || *row.Duration == *p.Duration)
	return row.Kind == p.Kind && row.Name == p.Name && row.Description == p.Description && have.Cmp(want) == 0 &&
		row.UnitPriceCurrency == p.UnitPriceCurrency && row.Unit == p.Unit && row.TaxBehavior == p.TaxBehavior &&
		row.TaxCode == p.TaxCode && sameDuration && row.Active == p.Active &&
		row.RegistrationNumber == p.RegistrationNumber && row.ActiveIngredient == p.ActiveIngredient
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// itemKey is where a page of the catalog starts: after this name, case aside, and ID.
type itemKey struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

func (s *Service) listItems(ctx context.Context, in *listItemsInput) (*listItemsOutput, error) {
	var after itemKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListItemsParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	if in.Kind != "" {
		params.Kind = &in.Kind
	}
	if in.Active != "" {
		active := in.Active == "true"
		params.Active = &active
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Query = &q
	}
	if in.Regulated != "" {
		regulated := in.Regulated == "true"
		params.Regulated = &regulated
	}
	var rows []store.ListItemsRow
	err = s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListItems(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ListItemsRow) any {
		return itemKey{Name: strings.ToLower(r.Name), ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		out = append(out, toItem(store.GetItemRow(r)))
	}
	return &listItemsOutput{Link: link, Body: out}, nil
}

func (s *Service) getItem(ctx context.Context, in *itemInput) (*itemOutput, error) {
	var row store.GetItemRow
	err := s.run(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetItem(ctx, in.ItemID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	item := toItem(row)
	return &itemOutput{ETag: httpapi.VersionTag(item.Version), Body: item}, nil
}

func (s *Service) updateItem(ctx context.Context, in *updateItemInput) (*itemOutput, error) {
	b := in.Body
	params := store.UpdateItemParams{ID: in.ItemID.UUID(), UpdatedBy: who(ctx)}
	for _, required := range []struct {
		field string
		sent  bool
		null  bool
	}{{"kind", b.Kind.Sent, b.Kind.Null}, {"name", b.Name.Sent, b.Name.Null},
		{"tax_behavior", b.TaxBehavior.Sent, b.TaxBehavior.Null},
		{"tax_code", b.TaxCode.Sent, b.TaxCode.Null}, {"active", b.Active.Sent, b.Active.Null}} {
		if required.sent && required.null {
			return nil, invalid("body."+required.field, "can't be cleared")
		}
	}
	if b.Kind.Set() {
		params.Kind = &b.Kind.Value
	}
	if b.Name.Set() {
		name := strings.TrimSpace(b.Name.Value)
		if name == "" {
			return nil, invalid("body.name", "is required")
		}
		params.Name = &name
	}
	if b.Description.Sent {
		d := strings.TrimSpace(b.Description.Value) // null clears it: the zero value
		params.Description = &d
	}
	if b.UnitPrice != nil {
		price, err := checkPrice("body.unit_price", *b.UnitPrice)
		if err != nil {
			return nil, err
		}
		params.UnitPriceAmount, params.UnitPriceCurrency, params.Unit = &price.Amount, &price.Currency, &price.Per
	}
	if b.TaxBehavior.Set() {
		params.TaxBehavior = &b.TaxBehavior.Value
	}
	if b.TaxCode.Set() {
		code := strings.TrimSpace(b.TaxCode.Value)
		if code == "" {
			return nil, invalid("body.tax_code", "is required")
		}
		params.TaxCode = &code
	}
	if b.Duration.Sent {
		params.ClearDuration = b.Duration.Null
		if b.Duration.Set() {
			params.Duration = &b.Duration.Value
		}
	}
	if b.Active.Set() {
		params.Active = &b.Active.Value
	}
	if b.RegistrationNumber.Sent {
		n := strings.TrimSpace(b.RegistrationNumber.Value) // null clears it: the zero value
		params.RegistrationNumber = &n
	}
	if b.ActiveIngredient.Sent {
		a := strings.TrimSpace(b.ActiveIngredient.Value)
		params.ActiveIngredient = &a
	}
	var row store.UpdateItemRow
	err := s.write(ctx, in.ItemID.UUID(), in.Precondition, func(q *store.Queries) (err error) {
		row, err = q.UpdateItem(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	item := toItem(store.GetItemRow(row))
	return &itemOutput{ETag: httpapi.VersionTag(item.Version), Body: item}, nil
}

func (s *Service) deleteItem(ctx context.Context, in *writeItemInput) (*struct{}, error) {
	err := s.write(ctx, in.ItemID.UUID(), in.Precondition, func(q *store.Queries) error {
		_, err := q.DeleteItem(ctx, store.DeleteItemParams{ID: in.ItemID.UUID(), UpdatedBy: who(ctx)})
		return err
	})
	if errors.Is(err, errNotFound) {
		return nil, nil // idempotent: already gone, never there, or another workspace's, alike
	}
	return nil, err
}

// write runs fn on item in the tenant's transaction, with the request's Idempotency-Key claimed, the item's row locked
// and its version checked against If-Match.
func (s *Service) write(ctx context.Context, item uuid.UUID, pre httpapi.Precondition,
	fn func(q *store.Queries) error) error {
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		version, err := q.LockItem(ctx, item)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if check && version != want {
			return httpapi.PreconditionFailed()
		}
		return fn(q)
	})
}

// feedKey is where a reader is in the changes feed: the last row's writing transaction, and its ID.
type feedKey struct {
	Xid uint64    `json:"x"`
	ID  uuid.UUID `json:"i"`
}

func (s *Service) itemChanges(ctx context.Context, in *itemChangesInput) (*itemChangesOutput, error) {
	var after feedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ItemChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.ItemChangesRow
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err = q.ItemChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.ItemChangesRow) any {
			return feedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]ItemChange, 0, len(rows))
	for _, r := range rows {
		item := toItem(store.GetItemRow{ID: r.ID, Kind: r.Kind, Name: r.Name, Description: r.Description,
			UnitPriceAmount: r.UnitPriceAmount, UnitPriceCurrency: r.UnitPriceCurrency, Unit: r.Unit,
			TaxBehavior: r.TaxBehavior, TaxCode: r.TaxCode, Duration: r.Duration, Active: r.Active,
			RegistrationNumber: r.RegistrationNumber, ActiveIngredient: r.ActiveIngredient,
			Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
		out = append(out, ItemChange{Item: item, DeletedAt: r.DeletedAt})
	}
	return &itemChangesOutput{Link: link, Body: out}, nil
}

// itemPath is the item's path, in its workspace.
func itemPath(tenant, item uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/catalog-items/" + typeid.ItemID(item).String()
}

// errNotFound is the answer for an item that doesn't exist and for another tenant's, alike.
var errNotFound = huma.Error404NotFound("There's no such catalog item.")
