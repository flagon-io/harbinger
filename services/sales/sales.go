// Package sales is the Sales app: pipelines with stages, and deals that move through them, each with a value, an
// owner, an expected close, a customer and the contacts working it (docs/product/core-and-apps.md, Sales). It's a
// first-party app a workspace installs (the catalog's Pipeline, App), its operations 404 where it isn't; it requires
// Contacts, and works with Customers, both foundation apps, whose records it names by ID and checks through their
// clients, never their tables.
//
// A pipeline's stages are a status field's settings: each a key, a label and a category (open, won or lost); a deal's
// stage is one of its pipeline's keys. A deal's value is money as the core keeps it: an integer count of the
// currency's minor unit, and the currency (docs/engineering/time-place-money.md#amounts).
//
// Every write is offline-ready, as Contacts' and Customers' are (docs/engineering/architecture.md#offline-ready-writes),
// and goes through one path (write), where permission checks and change events join it.
package sales

import (
	"bytes"
	"context"
	"embed"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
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
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	contactsclient "github.com/flagon-io/harbinger/services/contacts/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	salesclient "github.com/flagon-io/harbinger/services/sales/client"
	"github.com/flagon-io/harbinger/services/sales/internal/store"
)

// Name is the service's name and its schema's.
const Name = "sales"

// App is the slug of the first-party app the service's operations are part of: the official catalog's Pipeline, in its
// sales area. The edge answers 404 for them in a workspace that hasn't installed it (httpapi.App).
const App = "pipeline"

//go:embed migrations/*.sql
var migrations embed.FS

// Contacts is how the service checks a deal's contacts: Contacts' client.
type Contacts interface {
	Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]contactsclient.Contact, error)
}

// Customers is how the service checks a deal's customer: Customers' client.
type Customers interface {
	Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer, error)
}

// Service is the sales service.
type Service struct {
	pool      *pgxpool.Pool
	keys      *idempotency.Keys
	contacts  Contacts
	customers Customers
}

// New returns the service, querying through pool as the app role.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool, keys: idempotency.New(pool, Name)} }

// WithRecords hands the service the clients it checks deals' contacts and customers through.
func (s *Service) WithRecords(contacts Contacts, customers Customers) *Service {
	s.contacts, s.customers = contacts, customers
	return s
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

// The limits.
const (
	MaxStages       = 50
	MaxDealContacts = 20
)

const (
	base      = "/workspaces/{" + httpapi.WorkspaceParam + "}"
	pipelines = base + "/pipelines"
	pipeline  = pipelines + "/{pipelineId}"
	deals     = base + "/deals"
	deal      = deals + "/{dealId}"
)

// The categories a stage may be in.
const (
	CategoryOpen = "open"
	CategoryWon  = "won"
	CategoryLost = "lost"
)

// DefaultStages are a new pipeline's when it's made without any.
var DefaultStages = []Stage{
	{Key: "lead", Label: "Lead", Category: CategoryOpen},
	{Key: "qualified", Label: "Qualified", Category: CategoryOpen},
	{Key: "proposal", Label: "Proposal", Category: CategoryOpen},
	{Key: "negotiation", Label: "Negotiation", Category: CategoryOpen},
	{Key: "won", Label: "Won", Category: CategoryWon},
	{Key: "lost", Label: "Lost", Category: CategoryLost},
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Pipelines", Description: "Sales pipelines: the stages the workspace's deals move through."},
		&huma.Tag{Name: "Deals", Description: "Deals in the workspace's sales pipelines: what each is worth, where it stands, and who it's with."})
	// Reads take deals:read and writes deals:write; each needs the permission named, is an MCP tool, but for the
	// changes feeds, and the app's own, so it answers only where the app is installed.
	reg := func(tag, permission string, op huma.Operation) huma.Operation {
		op.Tags, op.Security = []string{tag}, auth.User(scope.DealsWrite)
		op.Extensions = httpapi.Permission(permission, httpapi.App(App, httpapi.Tool()))
		if op.Method == http.MethodGet {
			op.Security = auth.User(scope.DealsRead)
		}
		if strings.HasSuffix(op.Path, "/changes") {
			op.Extensions = httpapi.Permission(permission, httpapi.App(App, httpapi.NotTool(httpapi.ChangesFeed)))
		}
		return op
	}
	writes := func(tag, permission string, op huma.Operation) huma.Operation {
		return s.keys.Accept(api, reg(tag, permission, op))
	}

	huma.Register(api, writes("Pipelines", salesclient.CreatePipelines, huma.Operation{
		OperationID: "create-pipeline", Method: http.MethodPost, Path: pipelines, DefaultStatus: http.StatusCreated,
		Summary: "Create a pipeline",
		Description: "Makes a sales pipeline named `name`, with `stages` in order: each a `key` (lowercase letters, " +
			"digits and underscores, unique in the pipeline), a `label`, and a `category`: `open`, `won` or `lost`. " +
			"Left out, the stages are Lead, Qualified, Proposal, Negotiation (open), Won and Lost. A pipeline needs " +
			"one open stage at least. Send `id` (a pipeline TypeID, UUIDv7) to create it offline, and an " +
			"`Idempotency-Key` to retry safely.",
	}), s.createPipeline)
	huma.Register(api, reg("Pipelines", salesclient.ReadPipelines, huma.Operation{
		OperationID: "list-pipelines", Method: http.MethodGet, Path: pipelines,
		Summary:     "List pipelines",
		Description: "The workspace's pipelines with their stages, oldest first, a page at a time. Changes nothing.",
	}), s.listPipelines)
	huma.Register(api, reg("Pipelines", salesclient.ReadPipelines, huma.Operation{
		OperationID: "list-pipeline-changes", Method: http.MethodGet, Path: pipelines + "/changes",
		Summary: "List changes to pipelines",
		Description: "The changes feed: every pipeline created, changed or deleted since `cursor`, in the order " +
			"written, a deleted one with `deleted_at` set. An empty page means you're caught up; its `Link` is " +
			"where to ask again. Changes nothing.",
	}), s.pipelineChanges)
	huma.Register(api, reg("Pipelines", salesclient.ReadPipelines, huma.Operation{
		OperationID: "get-pipeline", Method: http.MethodGet, Path: pipeline,
		Summary:     "Get a pipeline",
		Description: "One of the workspace's pipelines and its stages, its version in `ETag`. Changes nothing.",
	}), s.getPipeline)
	huma.Register(api, writes("Pipelines", salesclient.EditPipelines, huma.Operation{
		OperationID: "update-pipeline", Method: http.MethodPatch, Path: pipeline,
		Summary: "Update a pipeline",
		Description: "Renames the pipeline, or replaces its `stages` (in their new order). Removing a stage that " +
			"deals are in is 409: move them first. A stage's key never changes; a new key is a new stage. Send " +
			"`If-Match` to refuse (412) if it changed since you saw it, and an `Idempotency-Key` to retry safely.",
	}), s.updatePipeline)
	huma.Register(api, writes("Pipelines", salesclient.DeletePipelines, huma.Operation{
		OperationID: "delete-pipeline", Method: http.MethodDelete, Path: pipeline, DefaultStatus: http.StatusNoContent,
		Summary: "Delete a pipeline",
		Description: "Moves the pipeline to the trash. A pipeline with deals in it is 409: move or delete them " +
			"first. Deleting one already gone is 204 too. Send an `Idempotency-Key` to retry safely.",
	}), s.deletePipeline)

	huma.Register(api, writes("Deals", salesclient.CreateDeals, huma.Operation{
		OperationID: "create-deal", Method: http.MethodPost, Path: deals, DefaultStatus: http.StatusCreated,
		Summary: "Create a deal",
		Description: "Adds a deal to `pipeline_id`, in `stage` (a key of the pipeline's stages; its first stage " +
			"when left out). `value` is money in minor units: `{\"amount\": 1250000, \"currency\": \"USD\"}` is " +
			"$12,500.00. `customer_id` and `contact_ids` must be the workspace's customers and contacts. Send `id` " +
			"(a deal TypeID, UUIDv7) to create it offline: the same create again answers the deal as it is (200), " +
			"another with that ID is 409. Send an `Idempotency-Key` to retry safely.",
	}), s.createDeal)
	huma.Register(api, reg("Deals", salesclient.ReadDeals, huma.Operation{
		OperationID: "list-deals", Method: http.MethodGet, Path: deals,
		Summary: "List deals",
		Description: "The workspace's deals, newest first, a page at a time, the next page's URL in `Link`. Filter " +
			"by `pipeline_id`, `stage` (a stage's key), `customer_id`, `contact_id`, or `q` (a name containing it); " +
			"`id`, repeated, fetches up to 100 by ID. Changes nothing.",
	}), s.listDeals)
	huma.Register(api, reg("Deals", salesclient.ReadDeals, huma.Operation{
		OperationID: "list-deal-changes", Method: http.MethodGet, Path: deals + "/changes",
		Summary: "List changes to deals",
		Description: "The changes feed: every deal created, changed or deleted since `cursor`, in the order " +
			"written, a deleted one with `deleted_at` set. An empty page means you're caught up; its `Link` is " +
			"where to ask again. Changes nothing.",
	}), s.dealChanges)
	huma.Register(api, reg("Deals", salesclient.ReadDeals, huma.Operation{
		OperationID: "get-deal", Method: http.MethodGet, Path: deal,
		Summary:     "Get a deal",
		Description: "One of the workspace's deals, its version in `ETag`. Changes nothing.",
	}), s.getDeal)
	huma.Register(api, writes("Deals", salesclient.EditDeals, huma.Operation{
		OperationID: "update-deal", Method: http.MethodPatch, Path: deal,
		Summary: "Update a deal",
		Description: "Changes the deal's fields given, as a merge patch: one left out stays, one sent as `null` is " +
			"cleared (`name`, `pipeline_id` and `stage` can't be). Moving a deal on the board is " +
			"`{\"stage\": \"proposal\"}`; to another pipeline, send `pipeline_id` and a `stage` of it. " +
			"`contact_ids`, when sent, replaces the list. Send `If-Match` to refuse (412) if it changed since you " +
			"saw it, and an `Idempotency-Key` to retry safely.",
	}), s.updateDeal)
	huma.Register(api, writes("Deals", salesclient.DeleteDeals, huma.Operation{
		OperationID: "delete-deal", Method: http.MethodDelete, Path: deal, DefaultStatus: http.StatusNoContent,
		Summary: "Delete a deal",
		Description: "Moves the deal to the trash: it leaves the board and lists, and the changes feed reports it " +
			"deleted. Deleting one already gone is 204 too. Send `If-Match` to refuse (412) if it changed, and an " +
			"`Idempotency-Key` to retry safely.",
	}), s.deleteDeal)
}

// Stage is one of a pipeline's stages.
type Stage struct {
	Key      string `json:"key" pattern:"^[a-z][a-z0-9_]{0,39}$" doc:"The stage's key, which deals name; it never changes." example:"proposal"`
	Label    string `json:"label" minLength:"1" maxLength:"50" doc:"What people see." example:"Proposal"`
	Category string `json:"category" enum:"open,won,lost" doc:"Whether a deal here is still open, won or lost." example:"open"`
}

// Pipeline is a pipeline as the API shows it.
type Pipeline struct {
	ID        typeid.PipelineID `json:"id" doc:"The pipeline's ID."`
	Name      string            `json:"name" doc:"The pipeline's name." example:"Sales"`
	Stages    []Stage           `json:"stages" nullable:"false" doc:"Its stages, in order."`
	Version   int32             `json:"version" doc:"Bumped by each change; also the ETag, for If-Match." example:"1"`
	CreatedAt time.Time         `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
	DeletedAt *time.Time        `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC: set only in the changes feed's tombstones." example:"2026-12-09T10:00:00Z"`
}

// Money is an amount in its currency's minor unit, and the currency: {"amount": 1999, "currency": "USD"} is $19.99.
type Money struct {
	Amount   int64  `json:"amount" minimum:"0" doc:"The amount in the currency's minor unit (cents for USD): never a decimal." example:"1250000"`
	Currency string `json:"currency" pattern:"^[A-Z]{3}$" doc:"The ISO 4217 currency." example:"USD"`
}

// Deal is a deal as the API shows it.
type Deal struct {
	ID              typeid.DealID      `json:"id" doc:"The deal's ID."`
	Name            string             `json:"name" doc:"The deal's name." example:"Clinic refit, phase 2"`
	PipelineID      typeid.PipelineID  `json:"pipeline_id" doc:"The pipeline it's in."`
	Stage           string             `json:"stage" doc:"Its stage's key, in its pipeline." example:"proposal"`
	StageCategory   string             `json:"stage_category" enum:"open,won,lost" doc:"Its stage's category: whether it's open, won or lost." example:"open"`
	StageChangedAt  time.Time          `json:"stage_changed_at" doc:"When it moved to its stage, in UTC." example:"2026-12-08T09:30:00Z"`
	Value           *Money             `json:"value" doc:"What it's worth; null when that isn't known."`
	ExpectedCloseOn *string            `json:"expected_close_on" nullable:"true" doc:"The day it's expected to close, or null." example:"2027-01-15"`
	CustomerID      *typeid.CustomerID `json:"customer_id" nullable:"true" doc:"The customer it's with, or null."`
	ContactIDs      []typeid.ContactID `json:"contact_ids" nullable:"false" doc:"The contacts working it, in order."`
	OwnerID         *typeid.UserID     `json:"owner_id" nullable:"true" doc:"The member who owns it, or null."`
	Description     *string            `json:"description" nullable:"true" doc:"Notes on the deal, or null." example:"Wants the work done before the spring rush."`
	CustomFields    map[string]any     `json:"custom_fields" doc:"The workspace's own fields, by key. Empty until the workspace defines some." example:"{}"`
	Version         int32              `json:"version" doc:"Bumped by each change; also the ETag, for If-Match." example:"1"`
	CreatedAt       time.Time          `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt       time.Time          `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
	CreatedBy       *typeid.UserID     `json:"created_by" nullable:"true" doc:"Who created it, or null when no person did."`
	UpdatedBy       *typeid.UserID     `json:"updated_by" nullable:"true" doc:"Who last changed it, or null when no person did."`
	DeletedAt       *time.Time         `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC: set only in the changes feed's tombstones." example:"2026-12-09T10:00:00Z"`
}

// write is the one path every change to the workspace's pipelines and deals takes: in the request's tenant, claiming
// its Idempotency-Key in the same transaction. Permission checks and change events join here.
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

func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// Pipelines.

type createPipelineInput struct {
	httpapi.InWorkspace
	Body struct {
		ID     *typeid.PipelineID `json:"id,omitempty" required:"false" doc:"An ID you made for the pipeline (UUIDv7), to create it offline and retry safely."`
		Name   string             `json:"name" minLength:"1" maxLength:"100" doc:"The pipeline's name." example:"Sales"`
		Stages []Stage            `json:"stages,omitempty" required:"false" maxItems:"50" doc:"Its stages, in order; the default six when left out."`
	}
}

type pipelineOutput struct {
	Status   int
	Location string `header:"Location" doc:"The pipeline's path."`
	ETag     string `header:"ETag" doc:"The pipeline's version, for If-Match."`
	Body     Pipeline
}

type listPipelinesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listPipelinesOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Pipeline `nullable:"false"`
}

type pipelineInput struct {
	httpapi.InWorkspace
	PipelineID typeid.PipelineID `path:"pipelineId" doc:"The pipeline's ID."`
}

type updatePipelineInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	PipelineID typeid.PipelineID `path:"pipelineId" doc:"The pipeline's ID."`
	Body       struct {
		Name   *string `json:"name,omitempty" required:"false" minLength:"1" maxLength:"100" doc:"The pipeline's name." example:"Sales"`
		Stages []Stage `json:"stages,omitempty" required:"false" minItems:"1" maxItems:"50" doc:"Every stage, in order, replacing the list."`
	} `contentType:"application/merge-patch+json"`
}

type deletePipelineInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	PipelineID typeid.PipelineID `path:"pipelineId" doc:"The pipeline's ID."`
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type pipelineChangesOutput struct {
	Link string     `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": the next page, or, once caught up, the same place again later."`
	Body []Pipeline `nullable:"false"`
}

// checkStages checks a pipeline's stages: keys unique, labels trimmed, one open stage at least.
func checkStages(stages []Stage) ([]Stage, error) {
	out := make([]Stage, 0, len(stages))
	seen := map[string]bool{}
	open := false
	for i, st := range stages {
		if seen[st.Key] {
			return nil, httpapi.Invalid("body.stages["+strconv.Itoa(i)+"].key", "is another stage's")
		}
		seen[st.Key] = true
		st.Label = strings.TrimSpace(st.Label)
		if st.Label == "" {
			return nil, httpapi.Invalid("body.stages["+strconv.Itoa(i)+"].label", "is required")
		}
		open = open || st.Category == CategoryOpen
		out = append(out, st)
	}
	if !open {
		return nil, httpapi.Invalid("body.stages", "needs one open stage at least")
	}
	return out, nil
}

func (s *Service) createPipeline(ctx context.Context, in *createPipelineInput) (*pipelineOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	stages := b.Stages
	if len(stages) == 0 {
		stages = DefaultStages
	}
	stages, err := checkStages(stages)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(stages)
	if err != nil {
		return nil, err
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	var row store.SalesPipeline
	status := http.StatusCreated
	err = s.write(ctx, func(q *store.Queries) error {
		row, err = q.CreatePipeline(ctx, store.CreatePipelineParams{ID: id, Name: strings.TrimSpace(b.Name),
			Stages: raw, CreateDigest: digest, CreatedBy: actor(ctx)})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetPipeline(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && !bytes.Equal(existing.CreateDigest, digest)) {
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
	out, err := toPipeline(row)
	if err != nil {
		return nil, err
	}
	return &pipelineOutput{Status: status, Location: workspacePath(tenant) + "/pipelines/" + out.ID.String(),
		ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) listPipelines(ctx context.Context, in *listPipelinesInput) (*listPipelinesOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListPipelinesParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.SalesPipeline
	err = s.read(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListPipelines(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(p store.SalesPipeline) any { return p.ID })
	if err != nil {
		return nil, err
	}
	out, err := mapAll(rows, toPipeline)
	if err != nil {
		return nil, err
	}
	return &listPipelinesOutput{Link: link, Body: out}, nil
}

func (s *Service) pipelineChanges(ctx context.Context, in *changesInput) (*pipelineChangesOutput, error) {
	rows, link, err := feed(ctx, s, in, func(q *store.Queries, xid pgtype.Uint64, id *uuid.UUID) ([]store.SalesPipeline, error) {
		return q.PipelineChanges(ctx, store.PipelineChangesParams{AfterXid: xid, AfterID: id, RowLimit: in.Fetch()})
	}, func(p store.SalesPipeline) httpapi.FeedKey { return httpapi.FeedKey{Xid: p.ChangeXid.Uint64, ID: p.ID} })
	if err != nil {
		return nil, err
	}
	out, err := mapAll(rows, toPipeline)
	if err != nil {
		return nil, err
	}
	return &pipelineChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getPipeline(ctx context.Context, in *pipelineInput) (*pipelineOutput, error) {
	var row store.SalesPipeline
	err := s.read(ctx, func(q *store.Queries) (err error) {
		row, err = livePipeline(ctx, q.GetPipeline, in.PipelineID.UUID())
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := toPipeline(row)
	if err != nil {
		return nil, err
	}
	return &pipelineOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

// livePipeline is the workspace's pipeline of id, through get, or 404 when it isn't there or is in the trash.
func livePipeline(ctx context.Context, get func(context.Context, uuid.UUID) (store.SalesPipeline, error),
	id uuid.UUID,
) (store.SalesPipeline, error) {
	row, err := get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
		return row, errNoPipeline
	}
	return row, err
}

func (s *Service) updatePipeline(ctx context.Context, in *updatePipelineInput) (*pipelineOutput, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	var saved store.SalesPipeline
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := livePipeline(ctx, q.LockPipeline, in.PipelineID.UUID())
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		p := store.SavePipelineParams{ID: row.ID, Name: row.Name, Stages: row.Stages, UpdatedBy: actor(ctx)}
		if b.Name != nil {
			p.Name = strings.TrimSpace(*b.Name)
		}
		if b.Stages != nil {
			stages, err := checkStages(b.Stages)
			if err != nil {
				return err
			}
			var old []Stage
			if err := json.Unmarshal(row.Stages, &old); err != nil {
				return err
			}
			var removed []string
			for _, st := range old {
				if !slices.ContainsFunc(stages, func(n Stage) bool { return n.Key == st.Key }) {
					removed = append(removed, st.Key)
				}
			}
			if len(removed) > 0 {
				n, err := q.CountDealsInStages(ctx, store.CountDealsInStagesParams{PipelineID: row.ID, Stages: removed})
				if err != nil {
					return err
				}
				if n > 0 {
					return huma.Error409Conflict("Deals are in a stage this change removes. Move them to another " +
						"stage first.")
				}
			}
			if p.Stages, err = json.Marshal(stages); err != nil {
				return err
			}
		}
		saved, err = q.SavePipeline(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := toPipeline(saved)
	if err != nil {
		return nil, err
	}
	return &pipelineOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) deletePipeline(ctx context.Context, in *deletePipelineInput) (*struct{}, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := livePipeline(ctx, q.LockPipeline, in.PipelineID.UUID())
		if errors.Is(err, errNoPipeline) {
			return nil
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		n, err := q.CountDealsInStages(ctx, store.CountDealsInStagesParams{PipelineID: row.ID, Stages: []string{}})
		if err != nil {
			return err
		}
		if n > 0 {
			return huma.Error409Conflict("The pipeline has deals in it. Move or delete them first.")
		}
		_, err = q.TrashPipeline(ctx, store.TrashPipelineParams{ID: row.ID, UpdatedBy: actor(ctx)})
		return err
	})
	return nil, err
}

// Deals.

type dealBody struct {
	ID              *typeid.DealID     `json:"id,omitempty" required:"false" doc:"An ID you made for the deal (UUIDv7), to create it offline and retry safely."`
	Name            string             `json:"name" minLength:"1" maxLength:"200" doc:"The deal's name." example:"Clinic refit, phase 2"`
	PipelineID      typeid.PipelineID  `json:"pipeline_id" doc:"The pipeline it's in."`
	Stage           *string            `json:"stage,omitempty" required:"false" doc:"A stage's key in the pipeline; its first stage when left out." example:"qualified"`
	Value           *Money             `json:"value,omitempty" required:"false" doc:"What it's worth, in the currency's minor unit."`
	ExpectedCloseOn *string            `json:"expected_close_on,omitempty" required:"false" pattern:"^\\d{4}-\\d{2}-\\d{2}$" doc:"The day it's expected to close." example:"2027-01-15"`
	CustomerID      *typeid.CustomerID `json:"customer_id,omitempty" required:"false" doc:"The customer it's with: one of the workspace's customers."`
	ContactIDs      []typeid.ContactID `json:"contact_ids,omitempty" required:"false" maxItems:"20" doc:"The contacts working it, in order: the workspace's contacts."`
	OwnerID         *typeid.UserID     `json:"owner_id,omitempty" required:"false" doc:"The member who owns it."`
	Description     *string            `json:"description,omitempty" required:"false" maxLength:"10000" doc:"Notes on the deal." example:"Wants the work done before the spring rush."`
}

type createDealInput struct {
	httpapi.InWorkspace
	Body dealBody
}

type dealOutput struct {
	Status   int
	Location string `header:"Location" doc:"The deal's path."`
	ETag     string `header:"ETag" doc:"The deal's version, for If-Match."`
	Body     Deal
}

type listDealsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	PipelineID string   `query:"pipeline_id" doc:"Only this pipeline's deals." example:"pipeline_01kc5d0ksweqhgkcb9mqsmyq4v"`
	Stage      string   `query:"stage" maxLength:"40" doc:"Only deals in the stage of this key." example:"proposal"`
	CustomerID string   `query:"customer_id" doc:"Only this customer's deals." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
	ContactID  string   `query:"contact_id" doc:"Only deals this contact is on." example:"contact_01kc5d0ksweqhgkcb9mqsmyq4v"`
	Q          string   `query:"q" maxLength:"100" doc:"Finds names containing it, case aside." example:"refit"`
	ID         []string `query:"id,explode" maxItems:"100" doc:"Only these deals, by ID: repeat it, up to 100." example:"deal_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

type listDealsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Deal `nullable:"false"`
}

type dealInput struct {
	httpapi.InWorkspace
	DealID typeid.DealID `path:"dealId" doc:"The deal's ID."`
}

type updateDealInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	DealID typeid.DealID `path:"dealId" doc:"The deal's ID."`
	Body   struct {
		Name            httpapi.Patch[string]             `json:"name" required:"false" minLength:"1" maxLength:"200" doc:"The deal's name; it can't be cleared." example:"Clinic refit, phase 2"`
		PipelineID      httpapi.Patch[typeid.PipelineID]  `json:"pipeline_id" required:"false" doc:"Another pipeline to move it to, with a stage of it; it can't be cleared."`
		Stage           httpapi.Patch[string]             `json:"stage" required:"false" doc:"A stage's key in its pipeline: where it moves; it can't be cleared." example:"proposal"`
		Value           httpapi.Patch[Money]              `json:"value" required:"false" doc:"What it's worth, in minor units, or null to clear it."`
		ExpectedCloseOn httpapi.Patch[string]             `json:"expected_close_on" required:"false" pattern:"^\\d{4}-\\d{2}-\\d{2}$" doc:"The day it's expected to close, or null." example:"2027-01-15"`
		CustomerID      httpapi.Patch[typeid.CustomerID]  `json:"customer_id" required:"false" doc:"The customer it's with, or null."`
		ContactIDs      httpapi.Patch[[]typeid.ContactID] `json:"contact_ids" required:"false" maxItems:"20" doc:"Every contact on it, replacing the list; null or [] clears it."`
		OwnerID         httpapi.Patch[typeid.UserID]      `json:"owner_id" required:"false" doc:"The member who owns it, or null."`
		Description     httpapi.Patch[string]             `json:"description" required:"false" maxLength:"10000" doc:"Notes on the deal, or null to clear them." example:"Wants the work done before the spring rush."`
	} `contentType:"application/merge-patch+json"`
}

type deleteDealInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	DealID typeid.DealID `path:"dealId" doc:"The deal's ID."`
}

type dealChangesOutput struct {
	Link string `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": the next page, or, once caught up, the same place again later."`
	Body []Deal `nullable:"false"`
}

// checkRecords checks a deal's customer and contacts are the workspace's, through their apps' clients.
func (s *Service) checkRecords(ctx context.Context, customer *typeid.CustomerID, contacts []typeid.ContactID) error {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return huma.Error401Unauthorized("Sign in to continue.")
	}
	if customer != nil {
		found, err := s.customers.Lookup(ctx, tenant, []uuid.UUID{customer.UUID()})
		if err != nil {
			return err
		}
		if c, ok := found[customer.UUID()]; !ok || c.Deleted {
			return httpapi.Invalid("body.customer_id", "must be one of the workspace's customers")
		}
	}
	if len(contacts) == 0 {
		return nil
	}
	found, err := s.contacts.Lookup(ctx, tenant, typeid.UUIDs(contacts))
	if err != nil {
		return err
	}
	seen := map[typeid.ContactID]bool{}
	for i, id := range contacts {
		if c, ok := found[id.UUID()]; !ok || c.Deleted {
			return httpapi.Invalid("body.contact_ids["+strconv.Itoa(i)+"]", "must be one of the workspace's contacts")
		}
		if seen[id] {
			return httpapi.Invalid("body.contact_ids["+strconv.Itoa(i)+"]", "is listed twice")
		}
		seen[id] = true
	}
	return nil
}

// stageOf finds key among the pipeline's stages, or the first stage when key is nil.
func stageOf(p store.SalesPipeline, key *string, field string) (Stage, error) {
	var stages []Stage
	if err := json.Unmarshal(p.Stages, &stages); err != nil {
		return Stage{}, err
	}
	if key == nil {
		return stages[0], nil
	}
	for _, st := range stages {
		if st.Key == *key {
			return st, nil
		}
	}
	return Stage{}, httpapi.Invalid(field, "must be one of the pipeline's stages")
}

var day = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func parseDay(s *string, field string) (pgtype.Date, error) {
	if s == nil {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse(time.DateOnly, *s)
	if err != nil || !day.MatchString(*s) {
		return pgtype.Date{}, httpapi.Invalid(field, "must be a day, such as 2027-01-15")
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func (s *Service) createDeal(ctx context.Context, in *createDealInput) (*dealOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	closes, err := parseDay(b.ExpectedCloseOn, "body.expected_close_on")
	if err != nil {
		return nil, err
	}
	if err := s.checkRecords(ctx, b.CustomerID, b.ContactIDs); err != nil {
		return nil, err
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	var out Deal
	status := http.StatusCreated
	err = s.write(ctx, func(q *store.Queries) error {
		p, err := livePipeline(ctx, q.GetPipeline, b.PipelineID.UUID())
		if errors.Is(err, errNoPipeline) {
			return httpapi.Invalid("body.pipeline_id", "must be one of the workspace's pipelines")
		}
		if err != nil {
			return err
		}
		st, err := stageOf(p, b.Stage, "body.stage")
		if err != nil {
			return err
		}
		params := store.CreateDealParams{ID: id, Name: strings.TrimSpace(b.Name), PipelineID: p.ID, Stage: st.Key,
			ExpectedCloseOn: closes, CustomerID: customerOf(b.CustomerID), OwnerID: userOf(b.OwnerID),
			Description: trimmed(b.Description), CreateDigest: digest, CreatedBy: actor(ctx)}
		if b.Value != nil {
			params.ValueAmount, params.ValueCurrency = &b.Value.Amount, &b.Value.Currency
		}
		row, err := q.CreateDeal(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetDeal(ctx, id)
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
		if err := saveContacts(ctx, q, id, b.ContactIDs); err != nil {
			return err
		}
		out, err = s.load(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &dealOutput{Status: status, Location: workspacePath(tenant) + "/deals/" + out.ID.String(),
		ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func parseID[T any, PT interface {
	*T
	UnmarshalText([]byte) error
	UUID() uuid.UUID
}](raw, field, what string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // no filter
	}
	id, err := typeid.Parse[T, PT](raw)
	if err != nil {
		return nil, httpapi.Invalid(field, "must be "+what)
	}
	return new(PT(&id).UUID()), nil
}

func (s *Service) listDeals(ctx context.Context, in *listDealsInput) (*listDealsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListDealsParams{RowLimit: in.Fetch(), Ids: []uuid.UUID{}}
	if ok {
		params.After = &after
	}
	if params.PipelineID, err = parseID[typeid.PipelineID](in.PipelineID, "query.pipeline_id", "a pipeline ID"); err != nil {
		return nil, err
	}
	if params.CustomerID, err = parseID[typeid.CustomerID](in.CustomerID, "query.customer_id", "a customer ID"); err != nil {
		return nil, err
	}
	if params.ContactID, err = parseID[typeid.ContactID](in.ContactID, "query.contact_id", "a contact ID"); err != nil {
		return nil, err
	}
	if in.Stage != "" {
		params.Stage = &in.Stage
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Q = &q
	}
	for i, raw := range in.ID {
		id, err := parseID[typeid.DealID](raw, "query.id["+strconv.Itoa(i)+"]", "a deal ID")
		if err != nil {
			return nil, err
		}
		params.Ids = append(params.Ids, *id)
	}
	var out []Deal
	var link string
	err = s.read(ctx, func(q *store.Queries) error {
		rows, err := q.ListDeals(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(d store.SalesDeal) any { return d.ID })
		if err != nil {
			return err
		}
		out, err = s.loadAll(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listDealsOutput{Link: link, Body: out}, nil
}

func (s *Service) dealChanges(ctx context.Context, in *changesInput) (*dealChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.DealChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var out []Deal
	var link string
	err = s.read(ctx, func(q *store.Queries) error {
		rows, err := q.DealChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(d store.SalesDeal) any {
			return httpapi.FeedKey{Xid: d.ChangeXid.Uint64, ID: d.ID}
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
	return &dealChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getDeal(ctx context.Context, in *dealInput) (*dealOutput, error) {
	var out Deal
	err := s.read(ctx, func(q *store.Queries) error {
		row, err := q.GetDeal(ctx, in.DealID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return errNoDeal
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
	return &dealOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) updateDeal(ctx context.Context, in *updateDealInput) (*dealOutput, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	for field, null := range map[string]bool{"body.name": b.Name.Sent && b.Name.Null,
		"body.pipeline_id": b.PipelineID.Sent && b.PipelineID.Null, "body.stage": b.Stage.Sent && b.Stage.Null} {
		if null {
			return nil, httpapi.Invalid(field, "can't be cleared")
		}
	}
	closes, err := parseDay(patchValue(b.ExpectedCloseOn), "body.expected_close_on")
	if err != nil {
		return nil, err
	}
	var contacts []typeid.ContactID
	if b.ContactIDs.Set() {
		contacts = b.ContactIDs.Value
	}
	if err := s.checkRecords(ctx, patchValue(b.CustomerID), contacts); err != nil {
		return nil, err
	}
	var out Deal
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := q.LockDeal(ctx, in.DealID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return errNoDeal
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		p := store.SaveDealParams{ID: row.ID, Name: row.Name, PipelineID: row.PipelineID, Stage: row.Stage,
			ValueAmount: row.ValueAmount, ValueCurrency: row.ValueCurrency, ExpectedCloseOn: row.ExpectedCloseOn,
			CustomerID: row.CustomerID, OwnerID: row.OwnerID, Description: row.Description, UpdatedBy: actor(ctx)}
		if b.Name.Set() {
			p.Name = strings.TrimSpace(b.Name.Value)
		}
		if b.PipelineID.Set() || b.Stage.Set() {
			if b.PipelineID.Set() && b.PipelineID.Value.UUID() != row.PipelineID && !b.Stage.Set() {
				return httpapi.Invalid("body.stage", "is required to move the deal to another pipeline")
			}
			pid := row.PipelineID
			if b.PipelineID.Set() {
				pid = b.PipelineID.Value.UUID()
			}
			pl, err := livePipeline(ctx, q.GetPipeline, pid)
			if errors.Is(err, errNoPipeline) {
				return httpapi.Invalid("body.pipeline_id", "must be one of the workspace's pipelines")
			}
			if err != nil {
				return err
			}
			st, err := stageOf(pl, &b.Stage.Value, "body.stage")
			if !b.Stage.Set() {
				st, err = stageOf(pl, &row.Stage, "body.stage")
			}
			if err != nil {
				return err
			}
			p.PipelineID, p.Stage = pid, st.Key
		}
		if b.Value.Sent {
			p.ValueAmount, p.ValueCurrency = nil, nil
			if b.Value.Set() {
				p.ValueAmount, p.ValueCurrency = &b.Value.Value.Amount, &b.Value.Value.Currency
			}
		}
		if b.ExpectedCloseOn.Sent {
			p.ExpectedCloseOn = closes
		}
		if b.CustomerID.Sent {
			p.CustomerID = customerOf(patchValue(b.CustomerID))
		}
		if b.OwnerID.Sent {
			p.OwnerID = userOf(patchValue(b.OwnerID))
		}
		if b.Description.Sent {
			p.Description = trimmed(patchValue(b.Description))
		}
		saved, err := q.SaveDeal(ctx, p)
		if err != nil {
			return err
		}
		if b.ContactIDs.Sent {
			if err := q.ClearDealContacts(ctx, row.ID); err != nil {
				return err
			}
			if err := saveContacts(ctx, q, row.ID, contacts); err != nil {
				return err
			}
		}
		out, err = s.load(ctx, q, saved)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &dealOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) deleteDeal(ctx context.Context, in *deleteDealInput) (*struct{}, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.write(ctx, func(q *store.Queries) error {
		row, err := q.LockDeal(ctx, in.DealID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt.Valid) {
			return nil
		}
		if err != nil {
			return err
		}
		if check && row.Version != expected {
			return httpapi.PreconditionFailed()
		}
		_, err = q.TrashDeal(ctx, store.TrashDealParams{ID: row.ID, UpdatedBy: actor(ctx)})
		return err
	})
	return nil, err
}

func saveContacts(ctx context.Context, q *store.Queries, deal uuid.UUID, contacts []typeid.ContactID) error {
	for i, c := range contacts {
		if err := q.AddDealContact(ctx, store.AddDealContactParams{DealID: deal, ContactID: c.UUID(),
			Position: int16(i)}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) load(ctx context.Context, q *store.Queries, row store.SalesDeal) (Deal, error) {
	all, err := s.loadAll(ctx, q, []store.SalesDeal{row})
	if err != nil {
		return Deal{}, err
	}
	return all[0], nil
}

// loadAll is deals as the API shows them, with their contacts and their stages' categories.
func (s *Service) loadAll(ctx context.Context, q *store.Queries, rows []store.SalesDeal) ([]Deal, error) {
	ids, pids := make([]uuid.UUID, 0, len(rows)), []uuid.UUID{}
	for _, r := range rows {
		ids = append(ids, r.ID)
		if !slices.Contains(pids, r.PipelineID) {
			pids = append(pids, r.PipelineID)
		}
	}
	links, err := q.DealContacts(ctx, ids)
	if err != nil {
		return nil, err
	}
	pls, err := q.PipelinesByID(ctx, pids)
	if err != nil {
		return nil, err
	}
	categories := map[uuid.UUID]map[string]string{}
	for _, p := range pls {
		var stages []Stage
		if err := json.Unmarshal(p.Stages, &stages); err != nil {
			return nil, err
		}
		categories[p.ID] = map[string]string{}
		for _, st := range stages {
			categories[p.ID][st.Key] = st.Category
		}
	}
	byDeal := map[uuid.UUID][]typeid.ContactID{}
	for _, l := range links {
		byDeal[l.DealID] = append(byDeal[l.DealID], typeid.ContactID(l.ContactID))
	}
	out := make([]Deal, 0, len(rows))
	for _, r := range rows {
		d := Deal{ID: typeid.DealID(r.ID), Name: r.Name, PipelineID: typeid.PipelineID(r.PipelineID), Stage: r.Stage,
			StageCategory: categories[r.PipelineID][r.Stage], StageChangedAt: r.StageChangedAt.UTC(),
			ContactIDs: byDeal[r.ID], OwnerID: userID(r.OwnerID), Description: r.Description, Version: r.Version,
			CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), CreatedBy: userID(r.CreatedBy),
			UpdatedBy: userID(r.UpdatedBy), DeletedAt: deletedAt(r.DeletedAt), CustomFields: map[string]any{}}
		if d.StageCategory == "" {
			d.StageCategory = CategoryOpen
		}
		if d.ContactIDs == nil {
			d.ContactIDs = []typeid.ContactID{}
		}
		if r.ValueAmount != nil && r.ValueCurrency != nil {
			d.Value = &Money{Amount: *r.ValueAmount, Currency: *r.ValueCurrency}
		}
		if r.ExpectedCloseOn.Valid {
			d.ExpectedCloseOn = new(r.ExpectedCloseOn.Time.Format(time.DateOnly))
		}
		if r.CustomerID != nil {
			d.CustomerID = new(typeid.CustomerID(*r.CustomerID))
		}
		if len(r.CustomFields) > 0 {
			if err := json.Unmarshal(r.CustomFields, &d.CustomFields); err != nil {
				return nil, err
			}
		}
		out = append(out, d)
	}
	return out, nil
}

func toPipeline(r store.SalesPipeline) (Pipeline, error) {
	p := Pipeline{ID: typeid.PipelineID(r.ID), Name: r.Name, Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: deletedAt(r.DeletedAt)}
	if err := json.Unmarshal(r.Stages, &p.Stages); err != nil {
		return Pipeline{}, err
	}
	return p, nil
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

func customerOf(id *typeid.CustomerID) *uuid.UUID {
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
	errNoPipeline = huma.Error404NotFound("There's no such pipeline.")
	errNoDeal     = huma.Error404NotFound("There's no such deal.")
)
