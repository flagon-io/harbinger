package exports

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/exports/client"
	"github.com/flagon-io/harbinger/services/exports/internal/store"
)

// A workspace's import (docs/engineering/import-and-export.md#import): an owner uploads an export's archive, straight
// to the private bucket; asks for a check, a dry run of every row that writes nothing and keeps what each would
// become; reviews it; then applies it, and can undo it. Each runs as a job on the service's queue, through every
// part's import endpoints (internal/export), in process or remote.

// The limits an import keeps to.
const (
	// MaxImportSize is the largest archive an import takes: 1 GiB.
	MaxImportSize = 1 << 30
	// UploadLifetime is how long an import's upload link works.
	UploadLifetime = 30 * time.Minute
	// KeepUpload is how long an uploaded archive is kept: an import not applied by then is discarded.
	KeepUpload = 7 * 24 * time.Hour
)

const importsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/imports"

func (s *Service) registerImports(api huma.API) {
	tags := []string{"Imports"}
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Imports", Description: "An export's archive " +
		"brought into a workspace: checked first by a dry run that writes nothing, applied once reviewed, and " +
		"undone if need be. Free on every plan."})
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-import", Security: auth.User(scope.ExportsWrite),
		Method: http.MethodPost, Path: importsPath, Tags: tags,
		Middlewares: httpapi.NoStore(), DefaultStatus: http.StatusCreated,
		Summary: "Start an import",
		Description: "Starts importing an export's archive (`harbinger.workspace_export`, from this installation or " +
			"another): say its size in bytes (at most 1 GiB), and get a URL to `PUT` the zip to, straight from the " +
			"browser, with `upload.headers` and exactly that many bytes, within 30 minutes. Then check it " +
			"(`POST .../checks`). Only the workspace's owners import: anyone else is 403. One import is under way " +
			"in a workspace at a time: while another is, it's 409, naming it. Where the install keeps no files, " +
			"it's 503. Send an `Idempotency-Key` to retry safely: a retry gets the first answer again, without " +
			"`upload`, which is shown once.",
		Extensions: httpapi.Permission(client.ManageImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, idempotency.WithoutField("upload")), s.createImport)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-imports", Security: auth.User(scope.ExportsRead),
		Method: http.MethodGet, Path: importsPath, Tags: tags,
		Summary: "List the workspace's imports",
		Description: "The workspace's imports, the newest first, each with where it stands, a page at a time: " +
			"`limit` of them (25 unless it says, 100 at most), and, when there are more, the next page's URL in " +
			"`Link` (rel=\"next\"). Each one's `kinds` is empty here: get it for them. Only its owners see them: " +
			"anyone else is 403.",
		Extensions: httpapi.Permission(client.SeeImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.listImports)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-import", Security: auth.User(scope.ExportsRead),
		Method: http.MethodGet, Path: importsPath + "/{importId}", Tags: tags,
		Summary: "Get an import",
		Description: "One of the workspace's imports: where it stands, the archive it reads, and its latest phase's " +
			"summary, a kind a line, with how many rows would come to (checking), or came to (applying), each " +
			"outcome. What to poll while it runs. Only its owners see it: anyone else is 403. Another workspace's " +
			"is 404.",
		Extensions: httpapi.Permission(client.SeeImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.getImport)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-import-results", Security: auth.User(scope.ExportsRead),
		Method: http.MethodGet, Path: importsPath + "/{importId}/results", Tags: tags,
		Summary: "List an import's results",
		Description: "The diff: each row of the import's latest phase that would come to, or came to, something " +
			"other than unchanged (create, update, skip or invalid), with what changes, in the archive's order, a " +
			"page at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, the next " +
			"page's URL in `Link` (rel=\"next\"). Only its owners see them: anyone else is 403.",
		Extensions: httpapi.Permission(client.SeeImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.listImportResults)
	huma.Register(api, huma.Operation{
		OperationID: "create-workspace-import-check", Security: auth.User(scope.ExportsWrite),
		Method: http.MethodPost, Path: importsPath + "/{importId}/checks", Tags: tags,
		DefaultStatus: http.StatusAccepted,
		Summary:       "Check an import",
		Description: "Checks the uploaded archive, then runs every row as a dry run, writing nothing: `state` is " +
			"`checking`, then `checked`, with its summary and its results to review. An import is checked again " +
			"the same way, before it's applied. An archive that isn't uploaded, or isn't the size said, is 409; so " +
			"is an import that's running, applied or discarded. Only its owners check it: anyone else is 403.",
		Extensions: httpapi.Permission(client.ManageImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.createImportCheck)
	huma.Register(api, huma.Operation{
		OperationID: "create-workspace-import-application", Security: auth.User(scope.ExportsWrite),
		Method: http.MethodPost, Path: importsPath + "/{importId}/applications", Tags: tags,
		DefaultStatus: http.StatusAccepted,
		Summary:       "Apply an import",
		Description: "Applies a checked import to the workspace, row by row, as its check said, each change written " +
			"to the security log: `state` is `applying`, then `applied`. A row imported again changes nothing " +
			"twice, so an import stopped partway picks up where it stopped. Only a checked import is applied: any " +
			"other is 409. Only its owners apply it: anyone else is 403.",
		Extensions: httpapi.Permission(client.ManageImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.createImportApplication)
	huma.Register(api, huma.Operation{
		OperationID: "create-workspace-import-undo", Security: auth.User(scope.ExportsWrite),
		Method: http.MethodPost, Path: importsPath + "/{importId}/undos", Tags: tags,
		DefaultStatus: http.StatusAccepted,
		Summary:       "Undo an import",
		Description: "Undoes an applied import, or one that failed partway: what it made is deleted, what it " +
			"changed is put back, the newest first, each change written to the security log. Something since " +
			"deleted by hand stays deleted. `state` is `undoing`, then `undone`. Any other import is 409. Only " +
			"its owners undo it: anyone else is 403.",
		Extensions: httpapi.Permission(client.ManageImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.createImportUndo)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-import", Security: auth.User(scope.ExportsWrite),
		Method: http.MethodDelete, Path: importsPath + "/{importId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Discard an import",
		Description: "Discards an import that hasn't been applied (uploading, checked, or failed before applying), " +
			"deleting its archive, so another can start. One that's running, or was applied, is 409. Only its " +
			"owners discard it: anyone else is 403.",
		Extensions: httpapi.Permission(client.ManageImports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.deleteImport)
}

// Import is an import as the API shows it.
type Import struct {
	ID          typeid.ImportID `json:"id" doc:"The import's ID."`
	State       string          `json:"state" enum:"uploading,checking,checked,applying,applied,undoing,undone,failed,discarded" doc:"Where it stands: uploading, waiting for its archive; checking, its dry run under way; checked, its dry run to review; applying; applied; undoing; undone; failed (error says why); discarded." example:"checked"`
	RequestedBy typeid.UserID   `json:"requested_by" doc:"The owner who started it."`
	SizeBytes   int64           `json:"size_bytes" doc:"Its archive's size, in bytes." example:"482113"`
	Source      *ImportSource   `json:"source" doc:"What the archive says it is, from its manifest, once it's checked; null before."`
	Phase       *string         `json:"phase" nullable:"true" enum:"check,apply" doc:"Its latest phase: check, the dry run, or apply; null before either." example:"check"`
	Error       *string         `json:"error" nullable:"true" doc:"Why it failed, or null: it didn't." example:"It isn't an export's archive: its manifest is missing."`
	Kinds       []ImportKind    `json:"kinds" nullable:"false" doc:"Its latest phase's summary, a kind of object a line, in the archive's order: empty in a list."`
	CreatedAt   time.Time       `json:"created_at" doc:"When it was started, in UTC." example:"2026-12-08T09:30:00Z"`
	CheckedAt   *time.Time      `json:"checked_at" nullable:"true" doc:"When its last check finished, in UTC, or null." example:"2026-12-08T09:31:00Z"`
	AppliedAt   *time.Time      `json:"applied_at" nullable:"true" doc:"When it was applied, in UTC, or null." example:"2026-12-08T09:35:00Z"`
	UndoneAt    *time.Time      `json:"undone_at" nullable:"true" doc:"When it was undone, in UTC, or null." example:"2026-12-08T10:00:00Z"`
	ExpiresAt   time.Time       `json:"expires_at" doc:"When its archive is deleted, in UTC: an import not applied by then is discarded." example:"2026-12-15T09:30:00Z"`
}

// ImportSource is what an archive says it is.
type ImportSource struct {
	WorkspaceID   typeid.WorkspaceID `json:"workspace_id" doc:"The workspace it was exported from, in the installation it was exported from."`
	WorkspaceName string             `json:"workspace_name" doc:"That workspace's name." example:"Acme"`
	ExportID      typeid.ExportID    `json:"export_id" doc:"The export it was."`
	ExportedAt    time.Time          `json:"exported_at" doc:"When it was made, in UTC." example:"2026-12-08T09:00:00Z"`
}

// ImportKind is one kind of object in an import's phase.
type ImportKind struct {
	Part        string `json:"part" doc:"The part of the workspace it belongs to: a service's, or an app's." example:"tenants"`
	Kind        string `json:"kind" doc:"Its name in the archive." example:"teams"`
	Description string `json:"description" doc:"What one row is." example:"A team."`
	Imported    bool   `json:"imported" doc:"Whether the workspace takes its rows: when not, note says why, and what to do instead." example:"true"`
	Note        string `json:"note" doc:"What an import doesn't carry over of its rows, or why it isn't imported." example:"A team the workspace has by the same slug is updated, not made again."`
	Rows        int64  `json:"rows" doc:"Its rows in the archive." example:"12"`
	Create      int64  `json:"create" doc:"Rows that become, or would become, a new object." example:"10"`
	Update      int64  `json:"update" doc:"Rows that change an object the workspace has." example:"1"`
	Unchanged   int64  `json:"unchanged" doc:"Rows whose object the workspace has as they are." example:"1"`
	Skip        int64  `json:"skip" doc:"Rows left out, each saying why (someone who isn't a member)." example:"0"`
	Invalid     int64  `json:"invalid" doc:"Rows the workspace refuses, each saying why." example:"0"`
}

// ImportResult is one row of an import's phase, and what became of it, or would.
type ImportResult struct {
	Part     string                 `json:"part" doc:"Its kind's part." example:"tenants"`
	Kind     string                 `json:"kind" doc:"Its kind." example:"teams"`
	Line     int64                  `json:"line" doc:"Its line in its kind's JSON Lines file, from 1." example:"3"`
	SourceID string                 `json:"source_id" doc:"Its ID in the archive." example:"team_01kc54x3swfmn9p7jcbnq7z2mv"`
	Outcome  string                 `json:"outcome" enum:"create,update,skip,invalid" doc:"What becomes, or became, of it." example:"create"`
	TargetID *string                `json:"target_id" nullable:"true" doc:"What it became in the workspace, as its part names it, or null: nothing, or not yet (a check)." example:"0194f2a0-7c1e-7d2a-9b1e-4c5d6e7f8a9b"`
	Diff     map[string]export.Diff `json:"diff" nullable:"false" doc:"What an update changes, by field: from what the workspace has, to what the row has." example:"{\"name\":{\"from\":\"Design\",\"to\":\"Product design\"}}"`
	Message  *string                `json:"message" nullable:"true" doc:"Why it's skipped or refused, or what to do next with what it became." example:"Switched off, with a new signing secret: rotate it, give the receiver the new one, then turn it on."`
}

func toImport(i store.ExportsImport, kinds []store.ExportsImportKind) Import {
	out := Import{ID: typeid.ImportID(i.ID), State: i.State, RequestedBy: typeid.UserID(i.RequestedBy),
		SizeBytes: i.SizeBytes, Phase: i.Phase, Error: i.Error, Kinds: make([]ImportKind, 0, len(kinds)),
		CreatedAt: i.CreatedAt.UTC(), CheckedAt: utc(i.CheckedAt), AppliedAt: utc(i.AppliedAt),
		UndoneAt: utc(i.UndoneAt), ExpiresAt: i.ExpiresAt.UTC()}
	if i.SourceWorkspaceID != nil && i.SourceExportID != nil && i.ExportedAt != nil && i.SourceWorkspaceName != nil {
		out.Source = &ImportSource{WorkspaceID: typeid.WorkspaceID(*i.SourceWorkspaceID),
			WorkspaceName: *i.SourceWorkspaceName, ExportID: typeid.ExportID(*i.SourceExportID),
			ExportedAt: i.ExportedAt.UTC()}
	}
	for _, k := range kinds {
		out.Kinds = append(out.Kinds, ImportKind{Part: k.Part, Kind: k.Kind, Description: k.Description,
			Imported: k.Imported, Note: k.Note, Rows: k.Rows, Create: k.Creates, Update: k.Updates,
			Unchanged: k.Unchanged, Skip: k.Skips, Invalid: k.Invalid})
	}
	return out
}

type createImportInput struct {
	httpapi.InWorkspace
	Body struct {
		SizeBytes int64 `json:"size_bytes" minimum:"1" maximum:"1073741824" doc:"The archive's size, in bytes: at most 1 GiB." example:"482113"`
	}
}

// ImportUpload is where to put an import's archive.
type ImportUpload struct {
	URL       string            `json:"url" format:"uri" doc:"Where to PUT the zip, shown once: it works for this one file until expires_at." example:"https://storage.example.com/harbinger-files/imports/workspace_01kc54x3swfmn9p7jcbnq7z2mw/import_01kc54x3swfmn9p7jcbnq7z2mv.zip?X-Amz-Signature=madeUpForTheDocs"`
	Headers   map[string]string `json:"headers" doc:"The headers to send with the PUT, as they are." example:"{\"Content-Type\":\"application/zip\"}"`
	ExpiresAt time.Time         `json:"expires_at" doc:"When url stops working, in UTC." example:"2026-12-08T10:00:00Z"`
}

type createdImportOutput struct {
	Location string `header:"Location" doc:"The import's path."`
	Body     struct {
		Import
		Upload *ImportUpload `json:"upload,omitempty" required:"false" doc:"Where to upload the archive, shown once. A replay (Idempotent-Replayed: true) leaves it out."`
	}
}

type importOutput struct {
	Body Import
}

type listImportsOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Import `nullable:"false"`
}

type importInput struct {
	httpapi.InWorkspace
	ImportID typeid.ImportID `path:"importId" doc:"The import's ID."`
}

type importResultsInput struct {
	httpapi.InWorkspace
	ImportID typeid.ImportID `path:"importId" doc:"The import's ID."`
	httpapi.Page
}

type importResultsOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []ImportResult `nullable:"false"`
}

func importPath(workspace, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(workspace).String() + "/imports/" + typeid.ImportID(id).String()
}

// importKey is where an import's archive is kept in the bucket: under imports/, never public.
func importKey(workspace, id uuid.UUID) string {
	return "imports/" + typeid.WorkspaceID(workspace).String() + "/" + typeid.ImportID(id).String() + ".zip"
}

func (s *Service) createImport(ctx context.Context, in *createImportInput) (*createdImportOutput, error) {
	p, m, err := owner(ctx, client.ManageImports)
	if err != nil {
		return nil, err
	}
	if s.bucket == nil {
		return nil, errNoStorage
	}
	id := uuid.NewV7()
	key := importKey(m.Workspace, id)
	var i store.ExportsImport
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		expires := time.Now().UTC().Add(KeepUpload).Truncate(time.Second)
		if i, err = q.CreateImport(ctx, store.CreateImportParams{ID: id, RequestedBy: p.User, ObjectKey: key,
			SizeBytes: in.Body.SizeBytes, ExpiresAt: expires}); err != nil {
			return err
		}
		_, err = queue.Enqueue(ctx, tx, importExpireKind, importJob{Workspace: m.Workspace, Import: id},
			jobs.Key(id.String()), jobs.RunAt(expires))
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "imports_active_key" {
		return nil, s.importUnderWay(ctx, m.Workspace)
	}
	if err != nil {
		return nil, err
	}
	up, err := s.bucket.PresignPut(ctx, key, "application/zip", in.Body.SizeBytes, UploadLifetime)
	if err != nil {
		return nil, err
	}
	out := &createdImportOutput{Location: importPath(m.Workspace, id)}
	out.Body.Import = toImport(i, nil)
	out.Body.Upload = &ImportUpload{URL: up.URL, Headers: up.Headers, ExpiresAt: up.ExpiresAt}
	return out, nil
}

// importUnderWay is the 409 for starting an import while another is under way, naming it.
func (s *Service) importUnderWay(ctx context.Context, workspace uuid.UUID) error {
	var i store.ExportsImport
	if err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		i, err = q.ActiveImport(ctx)
		return err
	}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return huma.Error409Conflict("An import is under way in the workspace already: " +
		typeid.ImportID(i.ID).String() + ". Apply or discard it first.")
}

func (s *Service) listImports(ctx context.Context, in *listInput) (*listImportsOutput, error) {
	_, m, err := owner(ctx, client.SeeImports)
	if err != nil {
		return nil, err
	}
	params := store.ImportsParams{RowLimit: in.Fetch()}
	var after uuid.UUID
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	var rows []store.ExportsImport
	if err := s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.Imports(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(i store.ExportsImport) any { return i.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Import, 0, len(rows))
	for _, i := range rows {
		out = append(out, toImport(i, nil))
	}
	return &listImportsOutput{Link: link, Body: out}, nil
}

var errNoImport = huma.Error404NotFound("There's no such import.")

// findImport is one of the workspace's imports, with its latest phase's summary.
func (s *Service) findImport(ctx context.Context, workspace uuid.UUID, id typeid.ImportID) (store.ExportsImport,
	[]store.ExportsImportKind, error) {
	var i store.ExportsImport
	var kinds []store.ExportsImportKind
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		if i, err = q.GetImport(ctx, id.UUID()); err != nil || i.Phase == nil {
			return err
		}
		kinds, err = q.ImportKinds(ctx, store.ImportKindsParams{ImportID: i.ID, Phase: *i.Phase})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return i, nil, errNoImport
	}
	return i, kinds, err
}

func (s *Service) getImport(ctx context.Context, in *importInput) (*importOutput, error) {
	_, m, err := owner(ctx, client.SeeImports)
	if err != nil {
		return nil, err
	}
	i, kinds, err := s.findImport(ctx, m.Workspace, in.ImportID)
	if err != nil {
		return nil, err
	}
	return &importOutput{Body: toImport(i, kinds)}, nil
}

// resultKey is a result's place, as a cursor holds it.
type resultKey struct {
	Position int32 `json:"p"`
	Line     int64 `json:"l"`
}

func (s *Service) listImportResults(ctx context.Context, in *importResultsInput) (*importResultsOutput, error) {
	_, m, err := owner(ctx, client.SeeImports)
	if err != nil {
		return nil, err
	}
	i, _, err := s.findImport(ctx, m.Workspace, in.ImportID)
	if err != nil {
		return nil, err
	}
	out := &importResultsOutput{Body: []ImportResult{}}
	if i.Phase == nil {
		return out, nil
	}
	params := store.ImportResultsParams{ImportID: i.ID, Phase: *i.Phase, RowLimit: in.Fetch()}
	var after resultKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterPosition, params.AfterLine = &after.Position, &after.Line
	}
	var rows []store.ImportResultsRow
	if err := s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.ImportResults(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ImportResultsRow) any {
		return resultKey{Position: r.Position, Line: r.Line}
	})
	if err != nil {
		return nil, err
	}
	out.Link = link
	for _, r := range rows {
		res := ImportResult{Part: r.Part, Kind: r.Kind, Line: r.Line + 1, SourceID: r.SourceID, Outcome: r.Outcome,
			TargetID: r.TargetID, Diff: map[string]export.Diff{}, Message: r.Message}
		if *i.Phase == phaseCheck {
			res.TargetID = nil // a check's targets are what an apply would make: none of them exists
		}
		if len(r.Diff) > 0 {
			if err := json.Unmarshal(r.Diff, &res.Diff); err != nil {
				return nil, err
			}
		}
		out.Body = append(out.Body, res)
	}
	return out, nil
}

// The phases.
const (
	phaseCheck = "check"
	phaseApply = "apply"
)

func (s *Service) createImportCheck(ctx context.Context, in *importInput) (*importOutput, error) {
	_, m, err := owner(ctx, client.ManageImports)
	if err != nil {
		return nil, err
	}
	if s.bucket == nil {
		return nil, errNoStorage
	}
	i, _, err := s.findImport(ctx, m.Workspace, in.ImportID)
	if err != nil {
		return nil, err
	}
	if i.State == "uploading" {
		obj, err := s.bucket.Stat(ctx, i.ObjectKey)
		if errors.Is(err, storage.ErrNoObject) {
			return nil, huma.Error409Conflict("Its archive isn't uploaded yet: PUT it to the upload URL first.")
		}
		if err != nil {
			return nil, err
		}
		if obj.Size != i.SizeBytes {
			return nil, huma.Error409Conflict("Its archive isn't the size it was said to be: start another import.")
		}
	}
	return s.startPhase(ctx, m.Workspace, i, phaseCheck, "checking", []string{"uploading", "checked", "failed"},
		importCheckKind, nil)
}

func (s *Service) createImportApplication(ctx context.Context, in *importInput) (*importOutput, error) {
	p, m, err := owner(ctx, client.ManageImports)
	if err != nil {
		return nil, err
	}
	i, _, err := s.findImport(ctx, m.Workspace, in.ImportID)
	if err != nil {
		return nil, err
	}
	return s.startPhase(ctx, m.Workspace, i, phaseApply, "applying", []string{"checked"}, importApplyKind,
		func(tx pgx.Tx) error {
			return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.ImportApplied,
				Subjects: map[string]uuid.UUID{"import_id": i.ID}}.By(p))
		})
}

// startPhase begins a phase from the states it starts from, clearing what a run before left, and queues its job, in
// one transaction with also, when given: 409 from any other state.
func (s *Service) startPhase(ctx context.Context, workspace uuid.UUID, i store.ExportsImport, phase, state string,
	from []string, kind string, also func(pgx.Tx) error) (*importOutput, error) {
	if i.State == "failed" && i.ApplyStartedAt != nil {
		return nil, huma.Error409Conflict("It failed while it was applied: undo it, then start another.")
	}
	moved := false
	err := s.inTenant(ctx, workspace, func(tx pgx.Tx, q *store.Queries) error {
		n, err := q.StartPhase(ctx, store.StartPhaseParams{State: state, Phase: &phase, ID: i.ID, FromStates: from})
		if err != nil || n == 0 {
			return err
		}
		moved = true
		if err := q.ClearKinds(ctx, store.ClearKindsParams{ImportID: i.ID, Phase: phase}); err != nil {
			return err
		}
		if err := q.ClearResults(ctx, store.ClearResultsParams{ImportID: i.ID, Phase: phase}); err != nil {
			return err
		}
		if _, err := queue.Enqueue(ctx, tx, kind, importJob{Workspace: workspace, Import: i.ID},
			jobs.Key(i.ID.String()), jobs.MaxAttempts(importAttempts)); err != nil {
			return err
		}
		if also != nil {
			return also(tx)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !moved {
		return nil, huma.Error409Conflict("It can't be " + map[string]string{phaseCheck: "checked",
			phaseApply: "applied"}[phase] + " now: it's " + i.State + ".")
	}
	i, kinds, err := s.findImport(ctx, workspace, typeid.ImportID(i.ID))
	if err != nil {
		return nil, err
	}
	return &importOutput{Body: toImport(i, kinds)}, nil
}

func (s *Service) createImportUndo(ctx context.Context, in *importInput) (*importOutput, error) {
	p, m, err := owner(ctx, client.ManageImports)
	if err != nil {
		return nil, err
	}
	i, _, err := s.findImport(ctx, m.Workspace, in.ImportID)
	if err != nil {
		return nil, err
	}
	moved := false
	if err := s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		n, err := q.StartUndo(ctx, i.ID)
		if err != nil || n == 0 {
			return err
		}
		moved = true
		if _, err := queue.Enqueue(ctx, tx, importUndoKind, importJob{Workspace: m.Workspace, Import: i.ID},
			jobs.Key(i.ID.String()), jobs.MaxAttempts(importAttempts)); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.ImportUndone,
			Subjects: map[string]uuid.UUID{"import_id": i.ID}}.By(p))
	}); err != nil {
		return nil, err
	}
	if !moved {
		return nil, huma.Error409Conflict("Only an applied import is undone, or one that failed while it was " +
			"applied: this one is " + i.State + ".")
	}
	i, kinds, err := s.findImport(ctx, m.Workspace, in.ImportID)
	if err != nil {
		return nil, err
	}
	return &importOutput{Body: toImport(i, kinds)}, nil
}

func (s *Service) deleteImport(ctx context.Context, in *importInput) (*struct{}, error) {
	_, m, err := owner(ctx, client.ManageImports)
	if err != nil {
		return nil, err
	}
	i, _, err := s.findImport(ctx, m.Workspace, in.ImportID)
	if err != nil {
		return nil, err
	}
	if err := s.discard(ctx, m.Workspace, i); errors.Is(err, errNotDiscardable) {
		return nil, huma.Error409Conflict("Only an import that hasn't been applied is discarded: this one is " +
			i.State + ".")
	} else if err != nil {
		return nil, err
	}
	return nil, nil
}

var errNotDiscardable = errors.New("exports: the import can't be discarded")

// discard discards an import not applied: marked so, its parts' dry runs forgotten and its archive deleted.
func (s *Service) discard(ctx context.Context, workspace uuid.UUID, i store.ExportsImport) error {
	var n int64
	if err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		n, err = q.DiscardImport(ctx, i.ID)
		return err
	}); err != nil {
		return err
	}
	if n == 0 {
		return errNotDiscardable
	}
	for _, p := range s.parts {
		if err := p.Discard(ctx, export.DiscardRequest{Workspace: typeid.WorkspaceID(workspace),
			Batch: typeid.ImportID(i.ID)}); err != nil {
			return err
		}
	}
	if s.bucket != nil {
		if err := s.bucket.Delete(ctx, i.ObjectKey); err != nil && !errors.Is(err, storage.ErrNoObject) {
			return err
		}
	}
	return nil
}
