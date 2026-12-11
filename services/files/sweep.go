package files

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/files/internal/store"
)

// SweepEvery is how often each workspace's sweep runs.
const SweepEvery = time.Hour

// sweepBatch is the most of each kind one turn of a sweep deletes: the rest wait for the next.
const sweepBatch = 100

// sweepPayload is a sweep's payload: the workspace's ID alone.
type sweepPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// ensureSweep makes the workspace's sweep, in tx, if it hasn't one: with its first file.
func ensureSweep(ctx context.Context, tx pgx.Tx, workspace uuid.UUID) error {
	return queue.Ensure(ctx, tx, sweepKind, workspace.String(), sweepPayload{Workspace: workspace}, SweepEvery)
}

func (s *Service) sweepJob(ctx context.Context, j jobs.Job) error {
	var p sweepPayload
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	if s.bucket == nil {
		return nil // nothing was uploaded where there's no bucket
	}
	_, err := s.Sweep(tenancy.WithTenant(ctx, p.Workspace), p.Workspace)
	return err
}

// Sweep deletes a workspace's uploads never completed for AbandonAfter, their rows and bytes, a file left with no
// versions going to the trash; and purges files in its trash for TrashFor, rows and bytes: each a batch at a time.
// It says how many versions and files it deleted.
func (s *Service) Sweep(ctx context.Context, workspace uuid.UUID) (int, error) {
	now := s.now()
	var keys []string
	n := 0
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		abandoned, err := q.AbandonedUploads(ctx, store.AbandonedUploadsParams{Before: now.Add(-AbandonAfter),
			RowLimit: sweepBatch})
		if err != nil {
			return err
		}
		for _, v := range abandoned {
			if err := q.DeleteVersion(ctx, v.ID); err != nil {
				return err
			}
			keys = append(keys, v.Key)
			n++
			left, err := q.CountVersions(ctx, v.FileID)
			if err != nil {
				return err
			}
			if left > 0 {
				continue
			}
			if _, err := q.LockFile(ctx, v.FileID); err == nil {
				if err := s.trash(ctx, tx, q, v.FileID); err != nil {
					return err
				}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err // in the trash already, it stays there
			}
		}
		purgeBefore := now.Add(-TrashFor)
		trashed, err := q.TrashedBefore(ctx, store.TrashedBeforeParams{Before: &purgeBefore, RowLimit: sweepBatch})
		if err != nil {
			return err
		}
		for _, f := range trashed {
			ks, err := q.VersionKeys(ctx, f.ID)
			if err != nil {
				return err
			}
			keys = append(keys, ks...)
			if err := q.PurgeFile(ctx, f.ID); err != nil {
				return err
			}
			if _, err := filesclient.FilePurged.Record(ctx, tx, s.events, typeid.FileID(f.ID),
				filesclient.Gone{File: typeid.FileID(f.ID)}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	// The rows are gone first: bytes left by a failure here cost a little storage, never a link to nothing.
	s.deleteBytes(ctx, keys...)
	return n, nil
}

// recordFilesEndpoint answers a record's files, for another service through the client: newest attached first, at
// most MaxRecordFiles. A record ID that isn't a TypeID is 400.
func (s *Service) recordFilesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in filesclient.RecordFilesRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_, id, err := typeid.Split(in.Record)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := filesclient.RecordFiles{Files: []filesclient.File{}}
	err = database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.RecordFiles(ctx, store.RecordFilesParams{ObjectKey: in.Object, RecordID: id,
			RowLimit: filesclient.MaxRecordFiles})
		if err != nil {
			return err
		}
		files := make([]store.FilesFile, 0, len(rows))
		for _, row := range rows {
			files = append(files, store.FilesFile{ID: row.ID, Name: row.Name, CurrentVersionID: row.CurrentVersionID,
				Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt})
		}
		shown, err := showAll(ctx, q, files)
		if err != nil {
			return err
		}
		for i, f := range shown {
			file := filesclient.File{ID: f.ID, Name: f.Name, AttachedAt: rows[i].AttachedAt.UTC()}
			v := f.Current
			if v == nil {
				v = f.Pending
			}
			if v != nil {
				file.ContentType, file.Size = v.ContentType, v.Size
			}
			file.Ready = f.Current != nil
			out.Files = append(out.Files, file)
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "answering a record's files", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
