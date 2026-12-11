package sales

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
	salesclient "github.com/flagon-io/harbinger/services/sales/client"
	"github.com/flagon-io/harbinger/services/sales/internal/store"
)

// The service's part of a workspace's export and import (internal/export): its pipelines, then its deals. An import
// makes each through the writes the API makes, keeping its ID; one the workspace has by that ID is brought to the
// row's fields. A deal names its customer and contacts by ID: the export's contacts and customers come before its
// deals, so an import makes them first. A delete is never exported: what's in the trash stays with its workspace.

// Components implements service.Components: its import ledger's tables, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{export.LedgerMigrations(Name)}
}

// Internal is the service's internal handler, for other services over HTTP (internal/rpc): its deals by ID, and its
// part of a workspace's export and import, by the contract every part keeps (internal/export).
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+salesclient.DealLookupsPath, s.dealLookupEndpoint)
	kinds := s.exportKinds()
	export.Mount(mux, kinds...)
	export.MountImports(mux, s.pool, Name, kinds...)
	return mux
}

// ExportedPipeline is a pipeline, as the export holds it.
type ExportedPipeline struct {
	ID        typeid.PipelineID `json:"id"`
	Name      string            `json:"name"`
	Stages    []Stage           `json:"stages"`
	Version   int32             `json:"version"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	CreatedBy *typeid.UserID    `json:"created_by"`
	UpdatedBy *typeid.UserID    `json:"updated_by"`
}

// ExportedDeal is a deal, as the export holds it.
type ExportedDeal struct {
	ID              typeid.DealID      `json:"id"`
	Name            string             `json:"name"`
	PipelineID      typeid.PipelineID  `json:"pipeline_id"`
	Stage           string             `json:"stage"`
	StageChangedAt  time.Time          `json:"stage_changed_at"`
	Value           *Money             `json:"value"`
	ExpectedCloseOn *string            `json:"expected_close_on"`
	CustomerID      *typeid.CustomerID `json:"customer_id"`
	ContactIDs      []typeid.ContactID `json:"contact_ids"`
	OwnerID         *typeid.UserID     `json:"owner_id"`
	Description     *string            `json:"description"`
	CustomFields    map[string]any     `json:"custom_fields"`
	Version         int32              `json:"version"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	CreatedBy       *typeid.UserID     `json:"created_by"`
	UpdatedBy       *typeid.UserID     `json:"updated_by"`
}

// exportKinds are the service's kinds, pipelines before the deals in them.
func (s *Service) exportKinds() []export.Kind {
	fresh := []string{"version", "created_at", "updated_at", "created_by", "updated_by"}
	return []export.Kind{
		{
			Name: "pipelines", Description: "A pipeline, and its stages in order: each a key deals name, a label, " +
				"and whether a deal there is open, won or lost.",
			Columns: []string{"id", "name", "stages", "version", "created_at", "updated_at", "created_by",
				"updated_by"},
			Import: export.ImportInfo{Imported: true, Fresh: fresh, Note: "Each keeps its ID. A pipeline the " +
				"workspace has by the same ID is updated to match, unless that takes away a stage its deals are in."},
			Read:     s.exportPipelines,
			Importer: &export.Importer{Source: export.SourceField("id"), Apply: importPipeline, Revert: revertPipeline},
		},
		{
			Name: "deals", Description: "A deal: its pipeline and stage, what it's worth, when it's expected to " +
				"close, its customer and the contacts working it.",
			Columns: []string{"id", "name", "pipeline_id", "stage", "stage_changed_at", "value", "expected_close_on",
				"customer_id", "contact_ids", "owner_id", "description", "custom_fields", "version", "created_at",
				"updated_at", "created_by", "updated_by"},
			Import: export.ImportInfo{Imported: true, Fresh: append([]string{"stage_changed_at", "custom_fields"},
				fresh...), Note: "Each keeps its ID, its customer and its contacts, which the workspace has to " +
				"have: the export's contacts and customers come first. A deal the workspace has by the same ID is " +
				"updated to match. Custom fields come through once the workspace defines its own."},
			Read:     s.exportDeals,
			Importer: &export.Importer{Source: export.SourceField("id"), Apply: s.importDeal, Revert: revertDeal},
		},
	}
}

func (s *Service) exportPipelines(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any,
	string, error) {
	return export.ByID(ctx, s.pool, workspace, cursor, limit,
		func(tx pgx.Tx, after *uuid.UUID, n int32) ([]store.SalesPipeline, error) {
			return store.New(tx).ExportPipelines(ctx, store.ExportPipelinesParams{After: after, RowLimit: n})
		}, func(r store.SalesPipeline) uuid.UUID { return r.ID },
		func(r store.SalesPipeline) (any, error) {
			p, err := toPipeline(r)
			return ExportedPipeline{ID: p.ID, Name: p.Name, Stages: p.Stages, Version: p.Version,
				CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, CreatedBy: userID(r.CreatedBy),
				UpdatedBy: userID(r.UpdatedBy)}, err
		})
}

func (s *Service) exportDeals(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string,
	error) {
	// A page's deals are read with their contacts in the page's transaction, then each as the export holds it.
	var deals map[uuid.UUID]Deal
	return export.ByID(ctx, s.pool, workspace, cursor, limit,
		func(tx pgx.Tx, after *uuid.UUID, n int32) ([]store.SalesDeal, error) {
			q := store.New(tx)
			rows, err := q.ExportDeals(ctx, store.ExportDealsParams{After: after, RowLimit: n})
			if err != nil {
				return nil, err
			}
			loaded, err := s.loadAll(ctx, q, rows)
			deals = make(map[uuid.UUID]Deal, len(loaded))
			for _, d := range loaded {
				deals[d.ID.UUID()] = d
			}
			return rows, err
		}, func(r store.SalesDeal) uuid.UUID { return r.ID },
		func(r store.SalesDeal) (any, error) {
			d := deals[r.ID]
			return ExportedDeal{ID: d.ID, Name: d.Name, PipelineID: d.PipelineID, Stage: d.Stage,
				StageChangedAt: d.StageChangedAt, Value: d.Value, ExpectedCloseOn: d.ExpectedCloseOn,
				CustomerID: d.CustomerID, ContactIDs: d.ContactIDs, OwnerID: d.OwnerID, Description: d.Description,
				CustomFields: d.CustomFields, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
				CreatedBy: d.CreatedBy, UpdatedBy: d.UpdatedBy}, nil
		})
}

// importedPipeline is a pipeline, as an import takes it and as its undo puts it back.
type importedPipeline struct {
	ID     typeid.PipelineID `json:"id"`
	Name   string            `json:"name"`
	Stages []Stage           `json:"stages"`
}

// check is p as the API keeps it, or the 422 the API answers it with.
func (p importedPipeline) check() (importedPipeline, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 100 {
		return p, httpapi.Invalid("body.name", "must be 1 to 100 characters")
	}
	if len(p.Stages) == 0 || len(p.Stages) > 50 {
		return p, httpapi.Invalid("body.stages", "must be 1 to 50 stages")
	}
	for i, st := range p.Stages {
		field := "body.stages[" + strconv.Itoa(i) + "]"
		switch {
		case !stageKey.MatchString(st.Key):
			return p, httpapi.Invalid(field+".key", "must be a lowercase letter, then up to 39 letters, digits "+
				"and underscores")
		case utf8.RuneCountInString(strings.TrimSpace(st.Label)) > 50:
			return p, httpapi.Invalid(field+".label", "must be at most 50 characters")
		case !slices.Contains([]string{CategoryOpen, CategoryWon, CategoryLost}, st.Category):
			return p, httpapi.Invalid(field+".category", "must be open, won or lost")
		}
	}
	var err error
	p.Stages, err = checkStages(p.Stages)
	return p, err
}

func importPipeline(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedPipeline
	if err := json.Unmarshal(row.Data, &in); err != nil || in.ID.IsZero() {
		return export.Refused("It isn't a pipeline's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	in, err := in.check()
	if err != nil {
		return export.RefusedFor(err)
	}
	id, err := export.TargetID(row, in.ID.UUID())
	if err != nil {
		return export.Result{}, err
	}
	q := store.New(tx)
	have, err := q.GetPipeline(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return export.Result{}, err
	case have.DeletedAt.Valid:
		id = uuid.NewV7() // its ID is in the workspace's trash: it's made anew
	default:
		p, err := toPipeline(have)
		if err != nil {
			return export.Result{}, err
		}
		before := importedPipeline{ID: p.ID, Name: p.Name, Stages: p.Stages}
		diff := export.Diffs{}
		diff.Add("name", before.Name, in.Name)
		diff.Add("stages", before.Stages, in.Stages)
		target := before.ID.String()
		if len(diff) == 0 {
			return export.Result{Outcome: export.Unchanged, Target: target}, nil
		}
		if err := keepsDealsStages(ctx, q, have.ID, before.Stages, in.Stages); errors.Is(err, errStageInUse) {
			return export.Refused("It takes away a stage the workspace's deals in its pipeline are in: move " +
				"them to another stage first."), nil
		} else if err != nil {
			return export.Result{}, err
		}
		res := export.Result{Outcome: export.Update, Target: target, Diff: diff, Before: export.Value(before)}
		if row.DryRun {
			return res, nil
		}
		return res, putPipeline(ctx, q, have.ID, in, row.Actor)
	}
	in.ID = typeid.PipelineID(id)
	res := export.Result{Outcome: export.Create, Target: in.ID.String()}
	if row.DryRun {
		return res, nil
	}
	body := createPipelineInput{}.Body // the create's own body, as the API would have had it
	body.ID, body.Name, body.Stages = &in.ID, in.Name, in.Stages
	digest, err := httpapi.CreateDigest(body)
	if err != nil {
		return export.Result{}, err
	}
	raw, err := json.Marshal(in.Stages)
	if err != nil {
		return export.Result{}, err
	}
	_, err = q.CreatePipeline(ctx, store.CreatePipelineParams{ID: id, Name: in.Name, Stages: raw,
		CreateDigest: digest, CreatedBy: &row.Actor})
	return res, err
}

// errStageInUse is a change taking away a stage a pipeline's deals are in.
var errStageInUse = errors.New("sales: a stage its deals are in")

// keepsDealsStages is nil unless going from stages before to after takes away a stage the pipeline's deals are in,
// errStageInUse, as the API refuses it.
func keepsDealsStages(ctx context.Context, q *store.Queries, pipeline uuid.UUID, before, after []Stage) error {
	var removed []string
	for _, st := range before {
		if !slices.ContainsFunc(after, func(n Stage) bool { return n.Key == st.Key }) {
			removed = append(removed, st.Key)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	n, err := q.CountDealsInStages(ctx, store.CountDealsInStagesParams{PipelineID: pipeline, Stages: removed})
	if err != nil {
		return err
	}
	if n > 0 {
		return errStageInUse
	}
	return nil
}

// putPipeline makes the pipeline of id what p is, as actor: what an import's update and its undo write.
func putPipeline(ctx context.Context, q *store.Queries, id uuid.UUID, p importedPipeline, actor uuid.UUID) error {
	raw, err := json.Marshal(p.Stages)
	if err != nil {
		return err
	}
	_, err = q.SavePipeline(ctx, store.SavePipelineParams{ID: id, Name: p.Name, Stages: raw, UpdatedBy: &actor})
	return err
}

func revertPipeline(ctx context.Context, tx pgx.Tx, c export.Change) error {
	_, id, err := typeid.Split(c.Target)
	if err != nil {
		return err
	}
	q := store.New(tx)
	if c.Action == export.Create {
		_, err := q.TrashPipeline(ctx, store.TrashPipelineParams{ID: id, UpdatedBy: &c.Actor})
		return export.Gone(err)
	}
	var before importedPipeline
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	return export.Gone(putPipeline(ctx, q, id, before, c.Actor))
}

// importedDeal is a deal, as an import takes it and as its undo puts it back.
type importedDeal struct {
	ID              typeid.DealID      `json:"id"`
	Name            string             `json:"name"`
	PipelineID      typeid.PipelineID  `json:"pipeline_id"`
	Stage           string             `json:"stage"`
	Value           *Money             `json:"value"`
	ExpectedCloseOn *string            `json:"expected_close_on"`
	CustomerID      *typeid.CustomerID `json:"customer_id"`
	ContactIDs      []typeid.ContactID `json:"contact_ids"`
	OwnerID         *typeid.UserID     `json:"owner_id"`
	Description     *string            `json:"description"`
}

// check is d's own fields as the API keeps them, or the 422 the API answers them with.
func (d importedDeal) check() (importedDeal, error) {
	d.Name, d.Description = strings.TrimSpace(d.Name), trimmed(d.Description)
	if d.ContactIDs == nil {
		d.ContactIDs = []typeid.ContactID{}
	}
	switch {
	case d.Name == "" || utf8.RuneCountInString(d.Name) > 200:
		return d, httpapi.Invalid("body.name", "must be 1 to 200 characters")
	case d.Description != nil && utf8.RuneCountInString(*d.Description) > 10000:
		return d, httpapi.Invalid("body.description", "must be at most 10000 characters")
	case d.Value != nil && (d.Value.Amount < 0 || !currencyCode.MatchString(d.Value.Currency)):
		return d, httpapi.Invalid("body.value", "must be a non-negative amount in an ISO 4217 currency")
	case len(d.ContactIDs) > MaxDealContacts:
		return d, httpapi.Invalid("body.contact_ids", "may list 20 contacts at most")
	}
	_, err := parseDay(d.ExpectedCloseOn, "expected_close_on")
	return d, err
}

// records checks the deal's customer and contacts are the workspace's, through their services' clients. In a dry run,
// one the workspace doesn't have yet may be one this import makes: the export's contacts and customers come first.
func (s *Service) records(ctx context.Context, row export.Row, d importedDeal) error {
	if d.CustomerID != nil {
		found, err := s.customers.Lookup(ctx, row.Workspace, []uuid.UUID{d.CustomerID.UUID()})
		if err != nil {
			return err
		}
		if c, ok := found[d.CustomerID.UUID()]; (!ok || c.Deleted) && !row.DryRun {
			return httpapi.Invalid("body.customer_id", "must be one of the workspace's customers")
		}
	}
	if len(d.ContactIDs) == 0 {
		return nil
	}
	found, err := s.contacts.Lookup(ctx, row.Workspace, typeid.UUIDs(d.ContactIDs))
	if err != nil {
		return err
	}
	for i, id := range d.ContactIDs {
		field := "body.contact_ids[" + strconv.Itoa(i) + "]"
		if c, ok := found[id.UUID()]; (!ok || c.Deleted) && !row.DryRun {
			return httpapi.Invalid(field, "must be one of the workspace's contacts")
		}
		if slices.Index(d.ContactIDs, id) != i {
			return httpapi.Invalid(field, "is listed twice")
		}
	}
	return nil
}

// pipelineOf is the deal's pipeline in the workspace, the one this import makes of its row or the workspace's own,
// with its stages; in a dry run, one this import plans isn't there yet, and comes without.
func pipelineOf(ctx context.Context, q *store.Queries, row export.Row, id typeid.PipelineID) (typeid.PipelineID,
	*store.SalesPipeline, error) {
	made, known, err := row.Resolve("pipelines", id.String())
	if err != nil {
		return id, nil, err
	}
	if known {
		if id, err = typeid.Parse[typeid.PipelineID](made); err != nil {
			return id, nil, err
		}
		if row.DryRun {
			return id, nil, nil
		}
	}
	p, err := livePipeline(ctx, q.GetPipeline, id.UUID())
	if errors.Is(err, errNoPipeline) {
		return id, nil, httpapi.Invalid("body.pipeline_id", "must be one of the workspace's pipelines")
	}
	return id, &p, err
}

func (s *Service) importDeal(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedDeal
	if err := json.Unmarshal(row.Data, &in); err != nil || in.ID.IsZero() || in.PipelineID.IsZero() {
		return export.Refused("It isn't a deal's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	in, err := in.check()
	if err != nil {
		return export.RefusedFor(err)
	}
	if err := s.records(ctx, row, in); err != nil {
		return export.RefusedFor(err)
	}
	q := store.New(tx)
	var pipeline *store.SalesPipeline
	if in.PipelineID, pipeline, err = pipelineOf(ctx, q, row, in.PipelineID); err != nil {
		return export.RefusedFor(err)
	}
	if pipeline != nil {
		if _, err := stageOf(*pipeline, &in.Stage, "stage"); err != nil {
			return export.RefusedFor(err)
		}
	}
	id, err := export.TargetID(row, in.ID.UUID())
	if err != nil {
		return export.Result{}, err
	}
	have, err := q.GetDeal(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return export.Result{}, err
	case have.DeletedAt.Valid:
		id = uuid.NewV7() // its ID is in the workspace's trash: it's made anew
	default:
		d, err := s.load(ctx, q, have)
		if err != nil {
			return export.Result{}, err
		}
		before := importedDeal{ID: d.ID, Name: d.Name, PipelineID: d.PipelineID, Stage: d.Stage, Value: d.Value,
			ExpectedCloseOn: d.ExpectedCloseOn, CustomerID: d.CustomerID, ContactIDs: d.ContactIDs,
			OwnerID: d.OwnerID, Description: d.Description}
		diff := export.Diffs{}
		diff.Add("name", before.Name, in.Name)
		diff.Add("pipeline_id", before.PipelineID, in.PipelineID)
		diff.Add("stage", before.Stage, in.Stage)
		diff.Add("value", before.Value, in.Value)
		diff.Add("expected_close_on", before.ExpectedCloseOn, in.ExpectedCloseOn)
		diff.Add("customer_id", before.CustomerID, in.CustomerID)
		diff.Add("contact_ids", before.ContactIDs, in.ContactIDs)
		diff.Add("owner_id", before.OwnerID, in.OwnerID)
		diff.Add("description", before.Description, in.Description)
		target := before.ID.String()
		if len(diff) == 0 {
			return export.Result{Outcome: export.Unchanged, Target: target}, nil
		}
		res := export.Result{Outcome: export.Update, Target: target, Diff: diff, Before: export.Value(before)}
		if row.DryRun {
			return res, nil
		}
		return res, putDeal(ctx, q, have.ID, in, row.Actor)
	}
	in.ID = typeid.DealID(id)
	res := export.Result{Outcome: export.Create, Target: in.ID.String()}
	if row.DryRun {
		return res, nil
	}
	digest, err := httpapi.CreateDigest(dealBody{ID: &in.ID, Name: in.Name, PipelineID: in.PipelineID,
		Stage: &in.Stage, Value: in.Value, ExpectedCloseOn: in.ExpectedCloseOn, CustomerID: in.CustomerID,
		ContactIDs: in.ContactIDs, OwnerID: in.OwnerID, Description: in.Description})
	if err != nil {
		return export.Result{}, err
	}
	closes, err := parseDay(in.ExpectedCloseOn, "expected_close_on")
	if err != nil {
		return export.Result{}, err
	}
	params := store.CreateDealParams{ID: id, Name: in.Name, PipelineID: in.PipelineID.UUID(), Stage: in.Stage,
		ExpectedCloseOn: closes, CustomerID: customerOf(in.CustomerID), OwnerID: userOf(in.OwnerID),
		Description: in.Description, CreateDigest: digest, CreatedBy: &row.Actor}
	if in.Value != nil {
		params.ValueAmount, params.ValueCurrency = &in.Value.Amount, &in.Value.Currency
	}
	if _, err := q.CreateDeal(ctx, params); err != nil {
		return export.Result{}, err
	}
	return res, saveContacts(ctx, q, id, in.ContactIDs)
}

// putDeal makes the deal of id what d is, as actor: what an import's update and its undo write.
func putDeal(ctx context.Context, q *store.Queries, id uuid.UUID, d importedDeal, actor uuid.UUID) error {
	closes, err := parseDay(d.ExpectedCloseOn, "expected_close_on")
	if err != nil {
		return err
	}
	params := store.SaveDealParams{ID: id, Name: d.Name, PipelineID: d.PipelineID.UUID(), Stage: d.Stage,
		ExpectedCloseOn: closes, CustomerID: customerOf(d.CustomerID), OwnerID: userOf(d.OwnerID),
		Description: d.Description, UpdatedBy: &actor}
	if d.Value != nil {
		params.ValueAmount, params.ValueCurrency = &d.Value.Amount, &d.Value.Currency
	}
	if _, err := q.SaveDeal(ctx, params); err != nil {
		return err
	}
	if err := q.ClearDealContacts(ctx, id); err != nil {
		return err
	}
	return saveContacts(ctx, q, id, d.ContactIDs)
}

func revertDeal(ctx context.Context, tx pgx.Tx, c export.Change) error {
	_, id, err := typeid.Split(c.Target)
	if err != nil {
		return err
	}
	q := store.New(tx)
	if c.Action == export.Create {
		_, err := q.TrashDeal(ctx, store.TrashDealParams{ID: id, UpdatedBy: &c.Actor})
		return export.Gone(err)
	}
	var before importedDeal
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	return export.Gone(putDeal(ctx, q, id, before, c.Actor))
}

// The forms the API's schema checks a stage's key and a currency against.
var (
	stageKey     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
)
