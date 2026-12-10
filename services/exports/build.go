package exports

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/exports/internal/store"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
)

// An export is built by a job on the platform's runner (internal/jobs, docs/engineering/architecture.md#background-
// jobs), which every API machine runs: buildKind reads every part a page at a time into an archive on the machine's
// disk, puts it in the bucket, marks the export ready and emails the owner who asked; expireKind, due when it
// expires, deletes the archive. A build run again (its machine stopped, or the database failed it) starts over: the
// archive is whole or not made. The last attempt's failure fails the export, and tells the owner.

// queue is the service's jobs, in its own schema.
var queue = jobs.NewQueue(Name)

const (
	buildKind  = "exports.build"
	expireKind = "exports.expire"
	// buildAttempts is how many times a build is tried before the export fails.
	buildAttempts = 3
	// progressEvery is how often a build writes how far it has come.
	progressEvery = 2 * time.Second
	// stale is how long an export may go without a word from its build before asking again replaces it: its build
	// was lost (every machine running it stopped), since one that's working writes its progress every few seconds.
	stale = time.Hour
)

// buildJob is a build's, or an expiry's, payload: IDs alone.
type buildJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Export    uuid.UUID `json:"export_id"`
}

// Background implements service.Background: its job runner, paced to its database, building and expiring exports.
func (s *Service) Background(ctx context.Context) error {
	return s.runner(jobs.NewPacer(s.pool)).Run(ctx)
}

// RunDue runs, one after another, the service's due jobs in the workspaces WithWorkspaces names, up to limit of each
// kind, as its runner does, and says how many ran: for tests, which share one database.
func (s *Service) RunDue(ctx context.Context, limit int) (int, error) {
	return s.runner(nil).RunDue(ctx, limit)
}

// runner is the service's job runner, waiting on pacer (nil: never): every workspace's jobs, or only those
// WithWorkspaces names.
func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	// A build runs as long as it needs, its lease renewed; two at once on a machine at most, so exports never crowd
	// out what else it runs.
	r.Register(jobs.Kind{Name: buildKind, Handler: s.build, Concurrency: 2, Lease: time.Minute,
		Backoff: time.Minute, MaxBackoff: 15 * time.Minute},
		jobs.Kind{Name: expireKind, Handler: s.expire, Lease: time.Minute},
		jobs.Kind{Name: importCheckKind, Handler: s.checkImport, Concurrency: 2, Lease: time.Minute,
			Backoff: 30 * time.Second, MaxBackoff: 10 * time.Minute},
		jobs.Kind{Name: importApplyKind, Handler: s.applyImport, Concurrency: 2, Lease: time.Minute,
			Backoff: 30 * time.Second, MaxBackoff: 10 * time.Minute},
		jobs.Kind{Name: importUndoKind, Handler: s.undoImport, Lease: time.Minute, Backoff: 30 * time.Second,
			MaxBackoff: 10 * time.Minute},
		jobs.Kind{Name: importExpireKind, Handler: s.expireImport, Lease: time.Minute})
	for _, ws := range s.only {
		r.Only = append(r.Only, map[string]string{"workspace_id": ws.String()})
	}
	return r
}

// objectKey is where an export's archive is kept in the bucket: under exports/, never public.
func objectKey(workspace, id uuid.UUID) string {
	return "exports/" + typeid.WorkspaceID(workspace).String() + "/" + typeid.ExportID(id).String() + ".zip"
}

// allParts are what an export reads: every service's part, then the platform's own.
func (s *Service) allParts() []export.Part {
	return append(append([]export.Part{}, s.parts...), export.Local("platform", securitylog.WorkspaceExport(s.pool)))
}

func (s *Service) build(ctx context.Context, j jobs.Job) error {
	var p buildJob
	if err := j.Decode(&p); err != nil || p.Workspace == uuid.Nil() || p.Export == uuid.Nil() {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	if s.bucket == nil {
		return errors.New("exports: no bucket to keep the archive in")
	}
	var e store.ExportsExport
	err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		e, err = q.StartExport(ctx, p.Export)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // ready, failed or expired already: nothing to build
	}
	if err != nil {
		return err
	}
	name, slug, err := s.workspaces.WorkspaceName(ctx, p.Workspace)
	if errors.Is(err, auth.ErrNoWorkspace) {
		s.fail(ctx, p, e, "The workspace was deleted before its export was made.", false)
		return jobs.ErrStop
	}
	if err != nil {
		return s.failed(ctx, j, p, e, err)
	}
	m, size, err := s.write(ctx, p, e, name, slug)
	if err != nil {
		return s.failed(ctx, j, p, e, err)
	}
	expires := time.Now().UTC().Add(Keep).Truncate(time.Second)
	var rows int64
	for _, part := range m.Parts {
		for _, k := range part.Kinds {
			rows += k.Rows
		}
	}
	key := objectKey(p.Workspace, p.Export)
	var done int64
	err = s.inTenant(ctx, p.Workspace, func(tx pgx.Tx, q *store.Queries) (err error) {
		done, err = q.FinishExport(ctx, store.FinishExportParams{ObjectKey: &key, SizeBytes: &size,
			KindsTotal: int32(kinds(m)), RowsWritten: rows, ExpiresAt: &expires, ID: p.Export}) //nolint:gosec // a count of kinds
		if err != nil || done == 0 {
			return err
		}
		_, err = queue.Enqueue(ctx, tx, expireKind, p, jobs.Key(p.Export.String()), jobs.RunAt(expires))
		return err
	})
	if err != nil {
		return err
	}
	if done == 0 {
		// It was failed while it was built (stale, and another asked for): its archive is never downloaded.
		if err := s.bucket.Delete(ctx, key); err != nil && !errors.Is(err, storage.ErrNoObject) {
			return fmt.Errorf("exports: deleting an archive no export keeps: %w", err)
		}
		return nil
	}
	s.tell(ctx, p.Workspace, e.RequestedBy, readyMessage(s.layout, ReadyEmail{Workspace: name, Slug: slug,
		Rows: rows, Kinds: kinds(m), Size: size, Expires: expires}))
	return nil
}

func kinds(m export.Manifest) int {
	n := 0
	for _, p := range m.Parts {
		n += len(p.Kinds)
	}
	return n
}

// write builds the archive on the machine's disk, then puts it in the bucket, returning its manifest and its size.
func (s *Service) write(ctx context.Context, p buildJob, e store.ExportsExport, name, slug string) (export.Manifest,
	int64, error) {
	f, err := os.CreateTemp(s.tempDir, "harbinger-export-*.zip")
	if err != nil {
		return export.Manifest{}, 0, err
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}()
	head := export.Manifest{ID: typeid.ExportID(e.ID), RequestedAt: e.CreatedAt.UTC().Truncate(time.Second),
		Workspace: export.ManifestWorkspace{ID: typeid.WorkspaceID(p.Workspace), Slug: slug, Name: name}}
	last := time.Now()
	m, err := export.Build(ctx, f, p.Workspace, head, s.allParts(), export.Options{TempDir: s.tempDir,
		Between: func(ctx context.Context, pr export.Progress) error {
			if time.Since(last) >= progressEvery {
				last = time.Now()
				if err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
					return q.ExportProgress(ctx, store.ExportProgressParams{KindsDone: int32(pr.Kinds), //nolint:gosec // counts of kinds
						KindsTotal: int32(pr.Total), RowsWritten: pr.Rows, ID: p.Export}) //nolint:gosec // counts of kinds
				}); err != nil {
					return err
				}
			}
			return jobs.Pace(ctx) // background work yields to requests
		}})
	if err != nil {
		return export.Manifest{}, 0, err
	}
	size, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return export.Manifest{}, 0, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return export.Manifest{}, 0, err
	}
	if err := s.bucket.Put(ctx, objectKey(p.Workspace, p.Export), "application/zip", f, size); err != nil {
		return export.Manifest{}, 0, err
	}
	return m, size, nil
}

// failed answers a build's failure as the runner takes it: retried while it has attempts left, and on its last, the
// export failed and its owner told.
func (s *Service) failed(ctx context.Context, j jobs.Job, p buildJob, e store.ExportsExport, err error) error {
	slog.ErrorContext(ctx, "building an export", "export_id", typeid.ExportID(p.Export).String(),
		"attempt", j.Attempt, "error", err.Error())
	if !j.Last() || ctx.Err() != nil {
		return err
	}
	s.fail(ctx, p, e, "It couldn't be made: ask for another, and if that fails too, tell support.", true)
	return jobs.Fail(err)
}

// fail marks the export failed, saying why, and tells the owner who asked when tell says to.
func (s *Service) fail(ctx context.Context, p buildJob, e store.ExportsExport, why string, tell bool) {
	err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		_, err := q.FailExport(ctx, store.FailExportParams{Error: &why, ID: p.Export})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "failing an export", "error", err.Error())
		return
	}
	if !tell {
		return
	}
	name, slug, err := s.workspaces.WorkspaceName(ctx, p.Workspace)
	if err != nil {
		slog.ErrorContext(ctx, "naming an export's workspace", "error", err.Error())
		return
	}
	s.tell(ctx, p.Workspace, e.RequestedBy, failedMessage(s.layout, FailedEmail{Workspace: name, Slug: slug,
		At: e.CreatedAt}))
}

// tell emails the owner who asked, through identity, which alone knows their address: security mail, always sent,
// since an export carries everything the workspace holds. A miss is logged: the export stands either way.
func (s *Service) tell(ctx context.Context, workspace, user uuid.UUID, m mail.Message) {
	ws := typeid.WorkspaceID(workspace)
	if err := s.people.Tell(ctx, identityclient.Message{User: typeid.UserID(user),
		Category: identityclient.CategorySecurity, Workspace: &ws, Subject: m.Subject, Text: m.Text,
		HTML: m.HTML}); err != nil {
		slog.ErrorContext(ctx, "telling an owner of their export", "error", err.Error())
	}
}

// expire deletes an export's archive once it's past its time: the export stays, as the record that it was made.
func (s *Service) expire(ctx context.Context, j jobs.Job) error {
	var p buildJob
	if err := j.Decode(&p); err != nil || p.Workspace == uuid.Nil() || p.Export == uuid.Nil() {
		return jobs.ErrStop
	}
	if s.bucket == nil {
		return errors.New("exports: no bucket to delete the archive from")
	}
	// The archive goes first: deleted, then marked expired, so a failure between leaves it to be deleted again,
	// never one kept that nothing will delete.
	key := objectKey(p.Workspace, p.Export)
	if err := s.bucket.Delete(ctx, key); err != nil && !errors.Is(err, storage.ErrNoObject) {
		return fmt.Errorf("exports: deleting an archive: %w", err)
	}
	// An export no longer ready (expired already) is left as it is.
	return s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		_, err := q.ExpireExport(ctx, p.Export)
		return err
	})
}
