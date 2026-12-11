package documents_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/documents"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/documents/typeset"
	"github.com/flagon-io/harbinger/services/documents/typeset/typesettest"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
)

// keptFiles stands in for Files' client, keeping what it's given by workspace and ID, write-once, as Files does: a
// service never imports another, its tests included (cmd/harbinger's tests run both together).
type keptFiles struct {
	mu          sync.Mutex
	files       map[uuid.UUID]map[typeid.FileID]filesclient.Keep
	keeps       int
	unavailable bool
}

func (k *keptFiles) Keep(_ context.Context, in filesclient.Keep) (filesclient.Kept, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.unavailable {
		return filesclient.Kept{}, filesclient.ErrUnavailable
	}
	k.keeps++
	ws := in.Workspace.UUID()
	if k.files[ws] == nil {
		k.files[ws] = map[typeid.FileID]filesclient.Keep{}
	}
	if had, ok := k.files[ws][in.ID]; ok && (!bytes.Equal(had.Bytes, in.Bytes) || had.Name != in.Name) {
		return filesclient.Kept{}, filesclient.ErrTaken
	}
	k.files[ws][in.ID] = in
	sum := sha256.Sum256(in.Bytes)
	return filesclient.Kept{ID: in.ID, Version: typeid.FileVersionID(uuid.NewV7()), SHA256: hex.EncodeToString(sum[:]),
		Size: int64(len(in.Bytes))}, nil
}

func (k *keptFiles) get(ws uuid.UUID, id typeid.FileID) (filesclient.Keep, int, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	f, ok := k.files[ws][id]
	return f, k.keeps, ok
}

type world struct {
	pool   *pgxpool.Pool
	files  *keptFiles
	client *documentsclient.Client
}

func newWorld(t *testing.T, ts *typeset.Typesetter) world {
	t.Helper()
	svc := documents.New(nil)
	pool := databasetest.Open(t, migrate.Source{Schema: svc.Name(), FS: svc.Migrations()})
	files := &keptFiles{files: map[uuid.UUID]map[typeid.FileID]filesclient.Keep{}}
	svc = documents.New(pool).WithFiles(files).WithTypesetter(ts)
	return world{pool: pool, files: files,
		client: documentsclient.New(rpc.InProcess("documents", svc.Internal(), servicetoken.Ephemeral()))}
}

func render(ws uuid.UUID) documentsclient.Render {
	quote := typeid.Encode("quote", uuid.NewV7())
	return documentsclient.Render{Workspace: typeid.WorkspaceID(ws), ID: typeid.DocumentID(uuid.NewV7()),
		Name:     "Quote Q-0001, revision 1, as shown",
		Template: documentsclient.Template{Key: "quotes.quote", Version: "2026-12-11"},
		Data:     []byte(`{"title":"Quarterly maintenance plan","total":"129.00 USD"}`),
		Document: documentsclient.Document{Title: "Quote Q-0001", Language: "en",
			Date: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC), Paper: documentsclient.PaperLetter,
			Footer: "Quote Q-0001, revision 1",
			Blocks: []documentsclient.Block{documentsclient.Heading(1, "Quarterly maintenance plan"),
				documentsclient.Paragraph("", "129.00 USD a visit, every 3 months.")}},
		Records: []documentsclient.Record{{Object: "quotes.quote", ID: quote},
			{Object: "customers.customer", ID: typeid.Encode("customer", uuid.NewV7())}}}
}

func TestRenderingKeepsThePDFAndWhatWasRendered(t *testing.T) {
	t.Parallel()
	w := newWorld(t, typesettest.Open(t))
	ctx := context.Background()
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	in := render(acme)
	got, err := w.client.Render(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	kept, keeps, ok := w.files.get(acme, typeid.FileID(in.ID.UUID()))
	sum := sha256.Sum256(kept.Bytes)
	data := sha256.Sum256(in.Data)
	if !ok || got.ID != in.ID || got.File != typeid.FileID(in.ID.UUID()) || got.SHA256 != hex.EncodeToString(sum[:]) ||
		got.Size != int64(len(kept.Bytes)) || got.DataSHA256 != hex.EncodeToString(data[:]) ||
		got.Renderer != typeset.Renderer || keeps != 1 {
		t.Fatalf("rendered: %+v", got)
	}
	if kept.Name != in.Name+".pdf" || kept.ContentType != documentsclient.ContentType ||
		!bytes.HasPrefix(kept.Bytes, []byte("%PDF-")) || len(kept.Records) != 2 ||
		kept.Records[0] != (filesclient.Record{Object: "quotes.quote", ID: in.Records[0].ID}) {
		t.Errorf("kept: %s %s %+v", kept.Name, kept.ContentType, kept.Records)
	}

	// What was rendered is recorded: the template, the data byte for byte, the subject, what set it.
	var tmpl, version, subject, renderer string
	var stored []byte
	err = database.InTenant(ctx, w.pool, acme, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT template_key, template_version, subject_object, renderer, data
			FROM documents.documents WHERE id = $1`, in.ID.UUID()).Scan(&tmpl, &version, &subject, &renderer, &stored)
	})
	if err != nil || tmpl != "quotes.quote" || version != "2026-12-11" || subject != "quotes.quote" ||
		renderer != typeset.Renderer || !bytes.Equal(stored, in.Data) {
		t.Errorf("recorded: %s %s %s %s %s, %v", tmpl, version, subject, renderer, stored, err)
	}

	// The same render again is the same document, not set or kept again; another at its ID is refused.
	if again, err := w.client.Render(ctx, in); err != nil || again != got {
		t.Errorf("again: %+v, %v", again, err)
	}
	if _, keeps, _ := w.files.get(acme, got.File); keeps != 1 {
		t.Errorf("kept again: %d keeps", keeps)
	}
	other := in
	other.Data = []byte(`{"title":"Something else"}`)
	if _, err := w.client.Render(ctx, other); !errors.Is(err, documentsclient.ErrTaken) {
		t.Errorf("another document at its ID: %v", err)
	}

	// Another workspace sees none of it, and its own render at the same ID is its own.
	err = database.InTenant(ctx, w.pool, globex, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM documents.documents`).Scan(&n); err != nil || n != 0 {
			t.Errorf("another workspace's documents: %d, %v", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	theirs := in
	theirs.Workspace = typeid.WorkspaceID(globex)
	if _, err := w.client.Render(ctx, theirs); err != nil {
		t.Errorf("another workspace's render: %v", err)
	}

	// A document is written once.
	err = database.InTenant(ctx, w.pool, acme, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE documents.documents SET name = 'Something else'`)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "written once") {
		t.Errorf("changing a document: %v", err)
	}
}

func TestRenderingRefusesWhatCantBeSetAndWaitsForWhatsMissing(t *testing.T) {
	t.Parallel()
	ts := typesettest.Open(t)
	w := newWorld(t, ts)
	ctx := context.Background()
	acme := databasetest.NewTenant()

	// A document the model doesn't hold, and text the fonts can't set, are refused, and keep nothing.
	bad := render(acme)
	bad.Document.Blocks = append(bad.Document.Blocks, documentsclient.Block{Kind: "script", Text: "alert(1)"})
	if _, err := w.client.Render(ctx, bad); !errors.Is(err, documentsclient.ErrInvalid) {
		t.Errorf("a block that isn't one: %v", err)
	}
	unsettable := render(acme)
	unsettable.Document.Blocks = append(unsettable.Document.Blocks, documentsclient.Paragraph("", "𐀀𐀁"))
	if _, err := w.client.Render(ctx, unsettable); !errors.Is(err, documentsclient.ErrInvalid) {
		t.Errorf("unsettable text: %v", err)
	}
	if _, keeps, _ := w.files.get(acme, typeid.FileID{}); keeps != 0 {
		t.Errorf("kept %d", keeps)
	}
	// Data that isn't JSON, and a render with no subject, aren't renders at all.
	for name, change := range map[string]func(*documentsclient.Render){
		"data that isn't JSON": func(r *documentsclient.Render) { r.Data = []byte("{") },
		"no subject":           func(r *documentsclient.Render) { r.Records = nil },
		"a bad template":       func(r *documentsclient.Render) { r.Template.Key = "Quote" },
		"a name with a slash":  func(r *documentsclient.Render) { r.Name = "a/b" },
	} {
		r := render(acme)
		change(&r)
		if _, err := w.client.Render(ctx, r); err == nil || errors.Is(err, documentsclient.ErrUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Without Files, or a typesetter, it can't yet: the caller tries later.
	w.files.mu.Lock()
	w.files.unavailable = true
	w.files.mu.Unlock()
	if _, err := w.client.Render(ctx, render(acme)); !errors.Is(err, documentsclient.ErrUnavailable) {
		t.Errorf("with no files: %v", err)
	}
	none := documentsclient.New(rpc.InProcess("documents", documents.New(w.pool).WithFiles(w.files).
		WithTypesetter(nil).Internal(), servicetoken.Ephemeral()))
	if _, err := none.Render(ctx, render(acme)); !errors.Is(err, documentsclient.ErrUnavailable) {
		t.Errorf("with no typesetter: %v", err)
	}
}
