package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/files/internal/store"
)

// Seeder returns the seed.Seeder that keeps a seeded workspace's photos (seed.DemoPhotos): each a file at the seed's
// fixed ID, its one version ready with the seed's bytes, put in the private bucket, and attached to its record by the
// technician who took it. It writes in the workspace's tenant, its own tables and its own bucket only. Without a
// bucket (WithBucket) it keeps none, and says so.
func (s *Service) Seeder(ws seed.Workspace, photos func() []seed.Photo) seed.Seeder {
	return seeder{s: s, ws: ws, photos: photos}
}

type seeder struct {
	s      *Service
	ws     seed.Workspace
	photos func() []seed.Photo
}

// Seed implements seed.Seeder. seed.Missing makes each file that doesn't exist yet and leaves one that does as it is;
// seed.Reset puts each back as written: its name, out of the trash, its seeded version current with its bytes in the
// bucket again, and attached to its record. A version someone added since stays, behind it.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	if sd.s.bucket == nil {
		slog.InfoContext(ctx, "the seeded photos are skipped: files are off, with no private bucket",
			"workspace", sd.ws.Slug)
		return nil
	}
	for _, p := range sd.photos() {
		if err := sd.seed(ctx, mode, p); err != nil {
			return fmt.Errorf("seeding %s's photos: %s: %w", sd.ws.Slug, p.ID, err)
		}
	}
	return nil
}

func (sd seeder) seed(ctx context.Context, mode seed.Mode, p seed.Photo) error {
	prefix, record, err := typeid.Split(p.Record)
	if err != nil || !fields.ValidObjectKey(p.Object) {
		return fmt.Errorf("its record %s %q isn't one", p.Object, p.Record)
	}
	ws, by := sd.ws.ID.UUID(), p.TakenBy.ID.UUID()
	file, v := p.ID.UUID(), p.Version.UUID()
	sum := sha256.Sum256(p.Bytes)
	at := p.TakenAt.UTC()
	return database.InTenant(ctx, sd.s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		n, err := q.SeedFile(ctx, store.SeedFileParams{ID: file, Name: p.Name, CreatedBy: &by,
			Reset: mode == seed.Reset})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil // there already, and seed.Missing leaves it be
		}
		key := objectKey(ws, file, v)
		version, err := q.SeedVersion(ctx, store.SeedVersionParams{ID: v, FileID: file, Key: key,
			Size: int64(len(p.Bytes)), ContentType: seed.PhotoType, Sha256: sum[:], CapturedAt: &at, UploadedBy: &by})
		if err != nil {
			return err
		}
		attached, err := q.Attach(ctx, store.AttachParams{FileID: file, ObjectKey: p.Object, RecordID: record,
			RecordPrefix: prefix, AttachedBy: &by})
		if err != nil {
			return err
		}
		if attached > 0 {
			if _, err := filesclient.FileAttached.Record(ctx, tx, sd.s.events, p.ID,
				filesclient.Attachment{File: p.ID, Object: p.Object, Record: p.Record}); err != nil {
				return err
			}
		}
		if _, err := sd.s.ready(ctx, tx, q, version); err != nil {
			return err
		}
		if err := ensureSweep(ctx, tx, ws); err != nil {
			return err
		}
		// The bytes go in the bucket last, inside the transaction, as a kept file's do: a failure leaves no row.
		return sd.s.bucket.Put(ctx, key, seed.PhotoType, bytes.NewReader(p.Bytes), int64(len(p.Bytes)))
	})
}
