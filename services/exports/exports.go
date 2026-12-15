// Package exports is the exports service: everything a workspace holds, built as one archive for its owners to
// download, free on every plan, whenever they ask (docs/engineering/import-and-export.md).
//
// An owner asks (POST /workspaces/{workspaceId}/exports); the export is a job on the service's own queue
// (internal/jobs), which reads every part through the export seam (internal/export): each service's part over its
// internal endpoints, in process or remote, and the platform's own, the security log, where the job runs. The archive
// is put in the private bucket (internal/storage), and the owner who asked is emailed that it's ready, through
// identity. It's downloaded by a link that works for five minutes, made each time it's asked for, for 7 days; then
// its job deletes the archive, and the export is kept as the record that it was made. Asking for one, and each
// download, is written to the workspace's security log.
package exports

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/exports/client"
	"github.com/flagon-io/harbinger/services/exports/internal/store"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Name is the service's name and its schema's.
const Name = "exports"

//go:embed migrations/*.sql
var migrations embed.FS

// The times an export keeps to.
const (
	// Keep is how long an archive can be downloaded once it's made: then it's deleted.
	Keep = 7 * 24 * time.Hour
	// LinkLifetime is how long a download's link works: long enough to start it, never long enough to pass around.
	LinkLifetime = 5 * time.Minute
)

// Service is the exports service.
type Service struct {
	pool *pgxpool.Pool
	keys *idempotency.Keys
	// bucket keeps archives (WithBucket): without one, exports answer 503.
	bucket *storage.Bucket
	// parts are what an export reads (WithParts): every service's part, then the platform's.
	parts []export.Part
	// people is identity's client, which emails the owner who asked; workspaces is tenants', which names the
	// workspace.
	people     *identityclient.Client
	workspaces *tenantsclient.Client
	layout     mail.Layout
	// tempDir is where an archive is built before it's put in the bucket: the system's unless a test says.
	tempDir string
	// only are the workspaces whose jobs the service's runner claims: nil, deployed, for every one.
	only []uuid.UUID
}

// New returns the service, querying through pool as the app role. Its export reads the platform's own part, the
// workspace's security log, through pool too; WithParts adds the services'.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, keys: idempotency.New(pool, Name), layout: mail.PreviewLayout}
}

// WithBucket returns the service keeping archives in bucket: without one (none configured), asking for an export is
// 503.
func (s *Service) WithBucket(bucket *storage.Bucket) *Service {
	s.bucket = bucket
	return s
}

// WithParts returns the service exporting these parts, in this order, before the platform's own: each service's,
// through its internal endpoints (export.Remote).
func (s *Service) WithParts(parts ...export.Part) *Service {
	s.parts = parts
	return s
}

// WithPeople returns the service emailing through identity's client and naming workspaces through tenants'.
func (s *Service) WithPeople(people *identityclient.Client, workspaces *tenantsclient.Client) *Service {
	s.people, s.workspaces = people, workspaces
	return s
}

// WithLayout returns the service composing its emails on l, which links them to the app in its environment.
func (s *Service) WithLayout(l mail.Layout) *Service {
	s.layout = l
	return s
}

// WithTempDir returns the service building archives in dir: for tests.
func (s *Service) WithTempDir(dir string) *Service {
	s.tempDir = dir
	return s
}

// WithWorkspaces returns the service's job runner claiming only these workspaces' jobs: for tests, which share one
// database side by side. Deployed, it claims every workspace's.
func (s *Service) WithWorkspaces(ids ...uuid.UUID) *Service {
	s.only = ids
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

// Components implements service.Components: its job queue's table, in its schema.
func (s *Service) Components() []migrate.Source { return []migrate.Source{jobs.Migrations(Name)} }

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Exports", Description: "Everything a " +
		"workspace holds, as one archive its owners download: free on every plan, whenever they ask, to keep or to " +
		"take elsewhere."})
	tags := []string{"Exports"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-export", Security: auth.User(scope.ExportsWrite),
		Method: http.MethodPost, Path: path, Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Export everything in the workspace",
		Description: "Starts an export of everything the workspace holds, built in the background: `state` is " +
			"`queued`, then `building` (with its `progress`), then `ready`, when the owner who asked is emailed. " +
			"Its archive is a zip of every kind of object as JSON Lines and as CSV, with a manifest " +
			"(`manifest.json`) naming each; it can be downloaded for 7 days (`POST .../downloads`). Free on every " +
			"plan. Only the workspace's owners export it: anyone else is 403. While another export is queued or " +
			"building it's 409, naming it. Where the install keeps no files, it's 503. It's written to the " +
			"workspace's security log. `Location` is the export's path. Send an `Idempotency-Key` to retry " +
			"safely: a retry with the same key gets the first answer again.",
		Extensions: httpapi.Permission(client.ManageExports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}), s.createExport)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-exports", Security: auth.User(scope.ExportsRead),
		Method: http.MethodGet, Path: path, Tags: tags,
		Summary: "List the workspace's exports",
		Description: "The workspace's exports, the newest first, each with where it stands, a page at a time: " +
			"`limit` of them (25 unless it says, 100 at most), and, when there are more, the next page's URL in " +
			"`Link` (rel=\"next\"). Only its owners see them: anyone else is 403.",
		Extensions: httpapi.Permission(client.SeeExports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.listExports)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-export", Security: auth.User(scope.ExportsRead),
		Method: http.MethodGet, Path: path + "/{exportId}", Tags: tags,
		Summary: "Get an export",
		Description: "One of the workspace's exports, and how far it has come: what to poll while it's built. " +
			"Only its owners see it: anyone else is 403. Another workspace's is 404.",
		Extensions: httpapi.Permission(client.SeeExports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.getExport)
	huma.Register(api, huma.Operation{
		OperationID: "create-workspace-export-download", Security: auth.User(scope.ExportsRead),
		Method: http.MethodPost, Path: path + "/{exportId}/downloads", Tags: tags,
		DefaultStatus: http.StatusCreated, Middlewares: httpapi.NoStore(),
		Summary: "Download an export",
		Description: "A link to download a ready export's archive, straight from storage: it works for five " +
			"minutes, so ask for one each time. An export that isn't ready yet, failed or has expired is 409. Each " +
			"is written to the workspace's security log. Only its owners download it: anyone else is 403.",
		Extensions: httpapi.Permission(client.SeeExports,
			httpapi.NotTool("moves everything a workspace holds in or out: an owner does it in settings")),
	}, s.createDownload)
	s.registerImports(api)
}

// path is where a workspace's exports are.
const path = "/workspaces/{" + httpapi.WorkspaceParam + "}/exports"

// Export is an export as the API shows it.
type Export struct {
	ID          typeid.ExportID `json:"id" doc:"The export's ID."`
	State       string          `json:"state" enum:"queued,building,ready,failed,expired" doc:"Where it stands: queued, its job waiting; building, reading everything; ready, its archive downloadable until expires_at; failed, given up (error says why); expired, its archive deleted." example:"ready"`
	RequestedBy typeid.UserID   `json:"requested_by" doc:"The owner who asked for it, by user ID: who's emailed when it's ready."`
	Progress    Progress        `json:"progress" doc:"How far it has come."`
	SizeBytes   *int64          `json:"size_bytes" nullable:"true" doc:"Its archive's size, in bytes, while it's ready; null otherwise." example:"482113"`
	Format      string          `json:"format" doc:"Its archive's format, and the version of it, as its manifest names them." example:"harbinger.workspace_export/1"`
	Error       *string         `json:"error" nullable:"true" doc:"Why it failed, or null: it didn't." example:"It couldn't be made: try again, and if it fails again, tell support."`
	CreatedAt   time.Time       `json:"created_at" doc:"When it was asked for, in UTC." example:"2026-12-08T09:30:00Z"`
	StartedAt   *time.Time      `json:"started_at" nullable:"true" doc:"When its build began, in UTC, or null: it hasn't." example:"2026-12-08T09:30:02Z"`
	CompletedAt *time.Time      `json:"completed_at" nullable:"true" doc:"When it was ready, or failed, in UTC, or null: neither yet." example:"2026-12-08T09:31:40Z"`
	ExpiresAt   *time.Time      `json:"expires_at" nullable:"true" doc:"When its archive is deleted, or was, 7 days after it was made, in UTC; null until it's ready." example:"2026-12-15T09:31:40Z"`
}

// Progress is how far an export's build has come.
type Progress struct {
	Kinds int32 `json:"kinds" doc:"The kinds of object written so far." example:"12"`
	Total int32 `json:"total" doc:"The kinds of object there are to write: 0 until its build has counted them." example:"17"`
	Rows  int64 `json:"rows" doc:"The rows written so far." example:"18240"`
}

func toExport(e store.ExportsExport) Export {
	out := Export{ID: typeid.ExportID(e.ID), State: e.State, RequestedBy: typeid.UserID(e.RequestedBy),
		Progress:  Progress{Kinds: e.KindsDone, Total: e.KindsTotal, Rows: e.RowsWritten},
		SizeBytes: e.SizeBytes, Format: format, Error: e.Error, CreatedAt: e.CreatedAt.UTC(),
		StartedAt: utc(e.StartedAt), CompletedAt: utc(e.CompletedAt), ExpiresAt: utc(e.ExpiresAt)}
	return out
}

// format is the archive's format and its version, as an export shows them.
var format = export.Format + "/" + strconv.Itoa(export.Version)

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

type createInput struct {
	httpapi.InWorkspace
}

type exportOutput struct {
	Location string `header:"Location" doc:"The export's path."`
	Body     Export
}

type listInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Export `nullable:"false"`
}

type exportInput struct {
	httpapi.InWorkspace
	ExportID typeid.ExportID `path:"exportId" doc:"The export's ID."`
}

// Download is a link to download an export's archive.
type Download struct {
	URL       string    `json:"url" format:"uri" doc:"Where to GET the archive, straight from storage: it works until expires_at, for this one file." example:"https://storage.example.com/harbinger-files/exports/workspace_01kc54x3swfmn9p7jcbnq7z2mw/export_01kc54x3swfmn9p7jcbnq7z2mv.zip?X-Amz-Signature=madeUpForTheDocs"`
	Filename  string    `json:"filename" doc:"The name it's saved as." example:"acme-export-2026-12-08.zip"`
	ExpiresAt time.Time `json:"expires_at" doc:"When the link stops working, five minutes after it was made, in UTC." example:"2026-12-08T09:35:00Z"`
}

type downloadOutput struct {
	Body Download
}

var (
	errSignIn    = huma.Error401Unauthorized("Sign in to continue.")
	errOwners    = huma.Error403Forbidden("Only the workspace's owners export it.")
	errNoExport  = huma.Error404NotFound("There's no such export.")
	errNoStorage = huma.Error503ServiceUnavailable("Exports are off: this installation keeps no files.")
)

// owner is the caller, refused unless the request's access holds permission: anyone else is 403, since they know the
// workspace exists.
func owner(ctx context.Context, permission string) (auth.Principal, auth.Membership, error) {
	p, ok := auth.PrincipalFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace || p.User == uuid.Nil() {
		return p, m, errSignIn
	}
	if !access.Can(ctx, permission) {
		return p, m, errOwners
	}
	return p, m, nil
}

// inTenant runs fn with the queries in the workspace's transaction.
func (s *Service) inTenant(ctx context.Context, workspace uuid.UUID, fn func(pgx.Tx, *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

func exportPath(workspace, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(workspace).String() + "/exports/" + typeid.ExportID(id).String()
}

// createExport queues the export and its job in one transaction, with the security log's record of who asked: all
// three, or none.
func (s *Service) createExport(ctx context.Context, _ *createInput) (*exportOutput, error) {
	p, m, err := owner(ctx, client.ManageExports)
	if err != nil {
		return nil, err
	}
	if s.bucket == nil {
		return nil, errNoStorage
	}
	var e store.ExportsExport
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		lost := "Its build stopped before it finished: ask for another."
		if _, err := q.FailStale(ctx, store.FailStaleParams{Error: &lost, Before: time.Now().Add(-stale)}); err != nil {
			return err
		}
		if e, err = q.CreateExport(ctx, p.User); err != nil {
			return err
		}
		if _, err := queue.Enqueue(ctx, tx, buildKind, buildJob{Workspace: m.Workspace, Export: e.ID},
			jobs.Key(e.ID.String()), jobs.MaxAttempts(buildAttempts)); err != nil {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.ExportRequested,
			Subjects: map[string]uuid.UUID{"export_id": e.ID}}.By(p))
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "exports_building_key" {
		return nil, s.building(ctx, m.Workspace)
	}
	if err != nil {
		return nil, err
	}
	return &exportOutput{Location: exportPath(m.Workspace, e.ID), Body: toExport(e)}, nil
}

// building is the 409 for asking while another export is being made, naming it.
func (s *Service) building(ctx context.Context, workspace uuid.UUID) error {
	var e store.ExportsExport
	if err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		e, err = q.Building(ctx)
		return err
	}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return huma.Error409Conflict("An export of the workspace is being made already: " +
		typeid.ExportID(e.ID).String() + ". Wait for it to be ready, then ask again if you need another.")
}

func (s *Service) listExports(ctx context.Context, in *listInput) (*listOutput, error) {
	_, m, err := owner(ctx, client.SeeExports)
	if err != nil {
		return nil, err
	}
	params := store.ExportsParams{RowLimit: in.Fetch()}
	var after uuid.UUID
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	var rows []store.ExportsExport
	if err := s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.Exports(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(e store.ExportsExport) any { return e.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Export, 0, len(rows))
	for _, e := range rows {
		out = append(out, toExport(e))
	}
	return &listOutput{Link: link, Body: out}, nil
}

func (s *Service) find(ctx context.Context, workspace uuid.UUID, id typeid.ExportID) (store.ExportsExport, error) {
	var e store.ExportsExport
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		e, err = q.Export(ctx, id.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return e, errNoExport
	}
	return e, err
}

func (s *Service) getExport(ctx context.Context, in *exportInput) (*exportOutput, error) {
	_, m, err := owner(ctx, client.SeeExports)
	if err != nil {
		return nil, err
	}
	e, err := s.find(ctx, m.Workspace, in.ExportID)
	if err != nil {
		return nil, err
	}
	return &exportOutput{Location: exportPath(m.Workspace, e.ID), Body: toExport(e)}, nil
}

// createDownload makes a link to the archive, and writes who asked for it to the workspace's log: the link alone
// reads it, so each is recorded as a download.
func (s *Service) createDownload(ctx context.Context, in *exportInput) (*downloadOutput, error) {
	p, m, err := owner(ctx, client.SeeExports)
	if err != nil {
		return nil, err
	}
	if s.bucket == nil {
		return nil, errNoStorage
	}
	e, err := s.find(ctx, m.Workspace, in.ExportID)
	if err != nil {
		return nil, err
	}
	if e.State != "ready" || e.ObjectKey == nil || e.ExpiresAt == nil || !time.Now().Before(*e.ExpiresAt) {
		return nil, huma.Error409Conflict("Only a ready export downloads: this one is " + stateWords(e) + ".")
	}
	// The workspace's slug names the file: tenants', as it is now (a membership forwarded to this process carries none).
	_, slug, err := s.workspaces.WorkspaceName(ctx, m.Workspace)
	if err != nil {
		return nil, err
	}
	name := filename(slug, e.CreatedAt)
	d, err := s.bucket.PresignGet(ctx, *e.ObjectKey, name, LinkLifetime)
	if err != nil {
		return nil, err
	}
	if err := securitylog.ForWorkspace(ctx, s.pool, m.Workspace, securitylog.Event{
		Action: securitylog.ExportDownloaded, Subjects: map[string]uuid.UUID{"export_id": e.ID}}.By(p)); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "export downloaded", "export_id", typeid.ExportID(e.ID).String())
	return &downloadOutput{Body: Download{URL: d.URL, Filename: name, ExpiresAt: d.ExpiresAt}}, nil
}

// stateWords is where an export stands, as a sentence ends with it.
func stateWords(e store.ExportsExport) string {
	switch e.State {
	case "queued", "building":
		return "still being made"
	case "failed":
		return "one that failed"
	}
	return "expired"
}

// filename is what an archive is saved as: the workspace's slug and the day it was asked for.
func filename(slug string, at time.Time) string {
	if slug == "" {
		slug = "workspace"
	}
	return slug + "-export-" + at.UTC().Format("2006-01-02") + ".zip"
}
