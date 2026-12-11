package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/files/internal/store"
)

// errWriteOnce is the answer to changing a write-once file: kept as a record, it stays as it was made.
var errWriteOnce = huma.Error409Conflict("This file is kept as a record, as it was made: it can't be renamed, " +
	"replaced, detached or deleted.")

// keepEndpoint keeps a file a service made (filesclient.Keep): write-once, its bytes in the bucket and its version
// ready as it's made, attached to the caller's records. Nobody uploads it, so nothing's sniffed against a declared
// type or scanned: the caller made the bytes. The same keep again answers the same file; another at its ID is 409.
// The bytes go in the bucket inside the transaction, so a failure leaves no row; a row's commit failing after leaves
// bytes no row names, under a key never used again.
func (s *Service) keepEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in filesclient.Keep
	// The bytes travel as base64, a third more than themselves, with room for the rest.
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, filesclient.MaxKeep/3*4+64<<10), &in); err != nil ||
		in.Workspace.IsZero() || in.ID.IsZero() || len(in.Bytes) == 0 || len(in.Bytes) > filesclient.MaxKeep ||
		len(in.Records) == 0 || !validType(in.ContentType) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	name, err := fileName(in.Name, "name")
	if err != nil || len(name) > 255 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	records := make([]record, 0, len(in.Records))
	for _, rec := range in.Records {
		prefix, id, err := typeid.Split(rec.ID)
		if err != nil || !fields.ValidObjectKey(rec.Object) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		records = append(records, record{object: rec.Object, id: id, prefix: prefix})
	}
	if s.bucket == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	sum := sha256.Sum256(in.Bytes)
	digest, err := httpapi.CreateDigest(struct {
		Name, ContentType string
		SHA256            []byte
		Records           []filesclient.Record
	}{name, in.ContentType, sum[:], in.Records})
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	ws, fileID := in.Workspace.UUID(), in.ID.UUID()
	var out filesclient.Kept
	err = database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		made, err := q.CreateWriteOnceFile(ctx, store.CreateWriteOnceFileParams{ID: fileID, Name: name,
			CreateDigest: digest})
		if errors.Is(err, pgx.ErrNoRows) {
			return s.keptAgain(ctx, q, fileID, digest, &out)
		}
		if err != nil {
			return err
		}
		v := uuid.NewV7()
		key := objectKey(ws, made.ID, v)
		found := sniffed(in.Bytes[:min(len(in.Bytes), 512)])
		version, err := q.CreateReadyVersion(ctx, store.CreateReadyVersionParams{ID: v, FileID: made.ID, Key: key,
			Size: int64(len(in.Bytes)), ContentType: in.ContentType, FoundType: &found, Sha256: sum[:]})
		if err != nil {
			return err
		}
		for _, rec := range records {
			if _, err := q.AttachAs(ctx, store.AttachAsParams{FileID: made.ID, ObjectKey: rec.object,
				RecordID: rec.id, RecordPrefix: rec.prefix}); err != nil {
				return err
			}
			if _, err := filesclient.FileAttached.Record(ctx, tx, s.events, typeid.FileID(made.ID),
				filesclient.Attachment{File: typeid.FileID(made.ID), Object: rec.object,
					Record: rec.typeID()}); err != nil {
				return err
			}
		}
		if _, err := s.ready(ctx, tx, q, version); err != nil {
			return err
		}
		if err := s.bucket.Put(ctx, key, in.ContentType, bytes.NewReader(in.Bytes),
			int64(len(in.Bytes))); err != nil {
			return err
		}
		out = filesclient.Kept{ID: typeid.FileID(made.ID), Version: typeid.FileVersionID(v),
			SHA256: hex.EncodeToString(sum[:]), Size: int64(len(in.Bytes))}
		return nil
	})
	switch {
	case errors.Is(err, errWriteOnce):
		w.WriteHeader(http.StatusConflict)
		return
	case err != nil:
		slog.ErrorContext(ctx, "keeping a file", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}

// keptAgain answers a keep sent again at an ID that's taken: the same file, as it was kept, when its digest is this
// keep's; errWriteOnce (409) when it's another's.
func (s *Service) keptAgain(ctx context.Context, q *store.Queries, id uuid.UUID, digest []byte,
	out *filesclient.Kept) error {
	f, err := q.GetFile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errWriteOnce // trashed, or another workspace's: never this keep's
	}
	if err != nil {
		return err
	}
	if !f.WriteOnce || !bytes.Equal(f.CreateDigest, digest) || f.CurrentVersionID == nil {
		return errWriteOnce
	}
	v, err := q.LockVersion(ctx, store.LockVersionParams{ID: *f.CurrentVersionID, FileID: f.ID})
	if err != nil {
		return err
	}
	*out = filesclient.Kept{ID: typeid.FileID(f.ID), Version: typeid.FileVersionID(v.ID),
		SHA256: hex.EncodeToString(v.Sha256), Size: v.Size}
	return nil
}

// validType is a media type as files keep one: lowercase, without parameters.
func validType(t string) bool {
	if len(t) < 3 || len(t) > 255 {
		return false
	}
	slash := false
	for i, c := range t {
		switch {
		case c == '/' && !slash && i > 0 && i < len(t)-1:
			slash = true
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', slices.Contains([]rune("!#$&^_.+-"), c):
		default:
			return false
		}
	}
	return slash
}
