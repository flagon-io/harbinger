package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/files/internal/store"
)

// inline are the types a link shows in the browser, once a version's bytes are found to be one: raster images and
// PDFs, which a preview draws. Anything else, SVG and HTML among them, is always a download.
var inline = []string{"image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf"}

// active are types a browser might run: never served as themselves, even as a download.
var active = []string{"text/html", "application/xhtml+xml", "image/svg+xml", "text/xml", "application/xml",
	"text/javascript", "application/javascript", "application/ecmascript", "text/ecmascript"}

// sniffed is the type a version's first bytes say it is, without parameters.
func sniffed(head []byte) string {
	t, _, err := mime.ParseMediaType(http.DetectContentType(head))
	if err != nil {
		return "application/octet-stream"
	}
	return t
}

// verdict is what checking a version's bytes found: why it's rejected, or "" if it passes.
func verdict(v store.FilesVersion, obj storage.Object, found string, sum []byte) string {
	switch {
	case obj.Size != v.Size:
		return "It isn't the size it was said to be."
	case slices.Contains(inline, v.ContentType) && found != v.ContentType:
		return "It isn't the " + v.ContentType + " it was said to be."
	case len(v.DeclaredSha256) > 0 && !bytes.Equal(v.DeclaredSha256, sum):
		return "Its SHA-256 isn't the one it was said to have."
	}
	return ""
}

type completeInput struct {
	InFile
	VersionID typeid.FileVersionID `path:"versionId" doc:"The version's ID."`
}

// completeVersion checks a version's bytes, outside any transaction (reading them may take a while), then records
// what it found with the version locked: a version completed meanwhile, by a retry, answers as it is.
func (s *Service) completeVersion(ctx context.Context, in *completeInput) (*fileOutput, error) {
	if s.bucket == nil {
		return nil, errNoFiles
	}
	fileID, versionID := in.FileID.UUID(), in.VersionID.UUID()
	var v store.FilesVersion
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.GetFile(ctx, fileID); err != nil {
			return err
		}
		var err error
		v, err = q.LockVersion(ctx, store.LockVersionParams{ID: versionID, FileID: fileID})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	var found, reason string
	var sum []byte
	if v.State == stateUploading {
		obj, err := s.bucket.Stat(ctx, v.Key)
		if errors.Is(err, storage.ErrNoObject) {
			return nil, httpapi.NewError(http.StatusUnprocessableEntity, "The file's bytes haven't arrived yet: "+
				"finish the upload, then complete it.")
		}
		if err != nil {
			return nil, err
		}
		head, err := s.bucket.Head(ctx, v.Key, 512)
		if err != nil {
			return nil, err
		}
		found = sniffed(head)
		h := sha256.New()
		if obj.Size == v.Size {
			if _, err := s.bucket.Get(ctx, v.Key, h); err != nil {
				return nil, err
			}
			sum = h.Sum(nil)
		}
		reason = verdict(v, obj, found, sum)
	}
	var f File
	var rejected bool
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.LockFile(ctx, fileID)
		if err != nil {
			return err
		}
		cur, err := q.LockVersion(ctx, store.LockVersionParams{ID: versionID, FileID: fileID})
		if err != nil {
			return err
		}
		if cur.State == stateUploading && v.State == stateUploading {
			if row, err = s.checked(ctx, tx, q, cur, found, sum, reason); err != nil {
				return err
			}
			rejected = reason != ""
		}
		f, err = show(ctx, q, row)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	if rejected {
		s.deleteBytes(ctx, v.Key)
	}
	return &fileOutput{ETag: httpapi.VersionTag(f.Version), Body: f}, nil
}

// checked records what checking v's bytes found, in tx: rejected, with why; ready, its scan skipped, where the
// install scans nothing; or checking, with a job to scan it.
func (s *Service) checked(ctx context.Context, tx pgx.Tx, q *store.Queries, v store.FilesVersion, found string,
	sum []byte, reason string) (store.FilesFile, error) {
	t, _ := tenancy.FromContext(ctx)
	params := store.CheckVersionParams{ID: v.ID, FoundType: &found, Sha256: sum, State: stateChecking,
		Scan: scanPending}
	switch {
	case reason != "":
		params.State, params.RejectedReason, params.Sha256 = stateRejected, &reason, nil
	case s.scanner == NoScanner:
		params.State, params.Scan = stateReady, scanSkipped
	}
	checked, err := q.CheckVersion(ctx, params)
	if err != nil {
		return store.FilesFile{}, err
	}
	switch checked.State {
	case stateReady:
		return s.ready(ctx, tx, q, checked)
	case stateRejected:
		if _, err := filesclient.FileVersionRejected.Record(ctx, tx, s.events, typeid.FileID(v.FileID),
			versionEvent(checked)); err != nil {
			return store.FilesFile{}, err
		}
	default:
		if _, err := queue.Enqueue(ctx, tx, scanKind, scanJob{Workspace: t, File: v.FileID, Version: v.ID},
			jobs.Key(v.ID.String())); err != nil && !errors.Is(err, jobs.ErrDuplicate) {
			return store.FilesFile{}, err
		}
	}
	return q.TouchFile(ctx, store.TouchFileParams{ID: v.FileID, UpdatedBy: who(ctx)})
}

// ready makes v its file's current version, in tx, and records file.version.ready.
func (s *Service) ready(ctx context.Context, tx pgx.Tx, q *store.Queries, v store.FilesVersion) (store.FilesFile,
	error) {
	row, err := q.SetCurrentVersion(ctx, store.SetCurrentVersionParams{ID: v.FileID, VersionID: &v.ID})
	if err != nil {
		return row, err
	}
	_, err = filesclient.FileVersionReady.Record(ctx, tx, s.events, typeid.FileID(v.FileID), versionEvent(v))
	return row, err
}

func versionEvent(v store.FilesVersion) filesclient.Version {
	t := v.ContentType
	if v.FoundType != nil && slices.Contains(inline, *v.FoundType) {
		t = *v.FoundType
	}
	return filesclient.Version{File: typeid.FileID(v.FileID), Version: typeid.FileVersionID(v.ID), ContentType: t,
		Size: v.Size}
}

// deleteBytes deletes objects from the bucket, best effort: what's left is found again by the sweep.
func (s *Service) deleteBytes(ctx context.Context, keys ...string) {
	for _, key := range keys {
		if err := s.bucket.Delete(ctx, key); err != nil {
			slog.WarnContext(ctx, "a file's bytes were left in the bucket", "error", err.Error())
		}
	}
}

// scanJob is a scan's payload: IDs alone.
type scanJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	File      uuid.UUID `json:"file_id"`
	Version   uuid.UUID `json:"version_id"`
}

// scanJob scans a version in checking: clean, it's ready; infected, it's rejected and its bytes deleted. Without a
// scanner it waits, tried again later.
func (s *Service) scanJob(ctx context.Context, j jobs.Job) error {
	var p scanJob
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	if s.bucket == nil || s.scanner == nil || s.scanner == NoScanner {
		return jobs.Again(15 * time.Minute)
	}
	ctx = tenancy.WithTenant(ctx, p.Workspace)
	var v store.FilesVersion
	err := database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) (err error) {
		v, err = store.New(tx).LockVersion(ctx, store.LockVersionParams{ID: p.Version, FileID: p.File})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && v.State != stateChecking {
		return nil // swept, or settled already
	}
	if err != nil {
		return err
	}
	pr, pw := io.Pipe()
	go func() {
		_, err := s.bucket.Get(ctx, v.Key, pw)
		pw.CloseWithError(err)
	}()
	infected, err := s.scanner.Scan(ctx, pr)
	_ = pr.Close()
	if err != nil {
		return err
	}
	err = database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		params := store.ScannedVersionParams{ID: v.ID, State: stateReady, Scan: scanClean}
		if infected {
			reason := "It was found infected, and deleted."
			params.State, params.Scan, params.RejectedReason = stateRejected, scanInfected, &reason
		}
		scanned, err := q.ScannedVersion(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if infected {
			if _, err := filesclient.FileVersionRejected.Record(ctx, tx, s.events, typeid.FileID(v.FileID),
				versionEvent(scanned)); err != nil {
				return err
			}
			_, err = q.TouchFile(ctx, store.TouchFileParams{ID: v.FileID})
			return err
		}
		_, err = s.ready(ctx, tx, q, scanned)
		return err
	})
	if err == nil && infected {
		slog.WarnContext(ctx, "an uploaded file was found infected and deleted", "file_id",
			typeid.FileID(v.FileID).String())
		s.deleteBytes(ctx, v.Key)
	}
	return err
}

type linkInput struct {
	InFile
	Variant string `query:"variant" enum:"original" default:"original" doc:"Which bytes: the original, as uploaded. Previews aren't made yet." example:"original"`
}

type linkOutput struct {
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer is a link that reads the file." example:"no-store"`
	Body         struct {
		URL       string `json:"url" format:"uri" doc:"Where to GET the bytes, straight from private storage, until expires_at." example:"https://s3.example.com/harbinger-files/workspace_01kc54x3swfmn9p7jcbnq7z2mw/file_01kc54x3swfmn9p7jcbnq7z2mv/filever_01kc54x3swfmn9p7jcbnq7z2mx?X-Amz-Signature=madeUpForTheDocs"`
		ExpiresAt string `json:"expires_at" format:"date-time" doc:"When url stops working, in UTC: 5 minutes from now." example:"2026-12-10T14:07:11Z"`
		Inline    bool   `json:"inline" doc:"Whether a browser shows it (a raster image or a PDF) rather than saving it." example:"true"`
	}
}

func (s *Service) fileLink(ctx context.Context, in *linkInput) (*linkOutput, error) {
	if s.bucket == nil {
		return nil, errNoFiles
	}
	var f store.FilesFile
	var v store.FilesVersion
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if f, err = q.GetFile(ctx, in.FileID.UUID()); err != nil {
			return err
		}
		if f.CurrentVersionID == nil {
			return errNotReady
		}
		v, err = q.LockVersion(ctx, store.LockVersionParams{ID: *f.CurrentVersionID, FileID: f.ID})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	if v.State != stateReady || v.Scan == scanInfected {
		return nil, errNotReady
	}
	r := response(v, f.Name)
	d, err := s.bucket.PresignGetAs(ctx, v.Key, r, LinkTTL)
	if err != nil {
		return nil, err
	}
	out := &linkOutput{CacheControl: "no-store"}
	out.Body.URL, out.Body.ExpiresAt, out.Body.Inline = d.URL, d.ExpiresAt.Format("2006-01-02T15:04:05Z"), r.Inline
	return out, nil
}

var errNotReady = huma.Error409Conflict("This file has no version ready to read yet: wait for its upload to be " +
	"completed and checked.")

// response is how a link answers with v's bytes: as the type they were found to be, inline, for a raster image or a
// PDF; anything else a download, as its declared type unless a browser might run it.
func response(v store.FilesVersion, name string) storage.Response {
	if v.FoundType != nil && slices.Contains(inline, *v.FoundType) {
		return storage.Response{ContentType: *v.FoundType, Inline: true, Filename: name}
	}
	t := v.ContentType
	if slices.Contains(active, t) || strings.HasPrefix(t, "text/") && t != "text/plain" && t != "text/csv" {
		t = "application/octet-stream"
	}
	return storage.Response{ContentType: t, Filename: name}
}
