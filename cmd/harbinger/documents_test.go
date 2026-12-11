package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/documents"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/documents/typeset/typesettest"
	filesservice "github.com/flagon-io/harbinger/services/files"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
)

// TestDocumentsRenderedIntoFiles renders a document through the documents service's client, as Quotes renders an
// accepted quote: the real typesetter sets it, and Files keeps the PDF write-once in the test bucket, so it needs
// storage (make up) and the typesetter (make typesetter), and fails in CI without either.
func TestDocumentsRenderedIntoFiles(t *testing.T) {
	t.Parallel()
	a := newFilesAPI(t, storagetest.Open(t))
	ts := typesettest.Open(t)
	d := documents.New(nil)
	pool := databasetest.Open(t, migrate.Source{Schema: d.Name(), FS: d.Migrations()})
	keys := servicetoken.Ephemeral()
	d = documents.New(pool).WithTypesetter(ts).
		WithFiles(filesclient.New(rpc.InProcess("files", a.files.Internal(), keys)))
	client := documentsclient.New(rpc.InProcess(documents.Name, d.Internal(), keys))
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()

	quote, customer := typeid.Encode("quote", uuid.NewV7()), typeid.Encode("customer", uuid.NewV7())
	in := documentsclient.Render{Workspace: typeid.WorkspaceID(acme), ID: typeid.DocumentID(uuid.NewV7()),
		Name:     "Quote Q-0001, revision 1, signed",
		Template: documentsclient.Template{Key: "quotes.quote", Version: "2026-12-11.2"},
		Data:     []byte(`{"title":"Quarterly maintenance plan"}`),
		Document: documentsclient.Document{Title: "Quarterly maintenance plan, from Example Home Services",
			Language: "en", Date: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC), Paper: documentsclient.PaperLetter,
			Footer: "Quote Q-0001, revision 1",
			Blocks: []documentsclient.Block{documentsclient.Heading(1, "Quarterly maintenance plan"),
				documentsclient.Paragraph("", "For Avery Example, 王小明")}},
		Records: []documentsclient.Record{{Object: "quotes.quote", ID: quote},
			{Object: "customers.customer", ID: customer}}}
	got, err := client.Render(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}

	// Kept in Files at the document's own UUID: a PDF, write-once, attached to the quote and its customer.
	rec := a.do(acme, http.MethodGet, "/files/"+got.File.String(), "")
	a.must(rec, http.StatusOK, "the document's file")
	f := decodeAs[filesservice.File](t, rec)
	if got.File != typeid.FileID(in.ID.UUID()) || !f.WriteOnce || f.Name != in.Name+".pdf" || f.Current == nil ||
		f.Current.ContentType != "application/pdf" || f.Current.SHA256 == nil || *f.Current.SHA256 != got.SHA256 ||
		len(f.Attachments) != 2 {
		t.Fatalf("the document's file: %+v, rendered %+v", f, got)
	}
	a.must(a.do(globex, http.MethodGet, "/files/"+got.File.String(), ""), http.StatusNotFound,
		"another workspace's document")
	listed, err := filesclient.New(rpc.InProcess("files", a.files.Internal(), keys)).RecordFiles(t.Context(), acme,
		"quotes.quote", quote)
	if err != nil || len(listed) != 1 || listed[0].ID != got.File {
		t.Errorf("the quote's files: %+v, %v", listed, err)
	}

	// Its bytes, as the bucket holds them, are the PDF whose hash documents recorded.
	rec = a.do(acme, http.MethodGet, "/files/"+got.File.String()+"/link", "")
	a.must(rec, http.StatusOK, "its link")
	var link struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &link); err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(link.URL) //nolint:noctx // a test's request
	if err != nil {
		t.Fatal(err)
	}
	pdf, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	sum := sha256.Sum256(pdf)
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || hex.EncodeToString(sum[:]) != got.SHA256 ||
		!strings.Contains(string(pdf), "<pdfaid:part>2</pdfaid:part>") {
		t.Errorf("the kept PDF: %d bytes, %x", len(pdf), sum)
	}

	// Rendering it again is the same document and file; another workspace's render at the same ID is its own.
	if again, err := client.Render(t.Context(), in); err != nil || again != got {
		t.Errorf("again: %+v, %v", again, err)
	}
	theirs := in
	theirs.Workspace = typeid.WorkspaceID(globex)
	if other, err := client.Render(t.Context(), theirs); err != nil || other.SHA256 != got.SHA256 {
		t.Errorf("another workspace's: %+v, %v", other, err)
	}
}
