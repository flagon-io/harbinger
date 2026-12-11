package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesservice "github.com/flagon-io/harbinger/services/files"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
)

// TestFilesKeptWriteOnce keeps a file through the client, as Quotes keeps a signed quote: it puts real bytes in the
// test bucket, so it needs storage (make up), and fails in CI without it.
func TestFilesKeptWriteOnce(t *testing.T) {
	t.Parallel()
	a := newFilesAPI(t, storagetest.Open(t))
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	client := filesclient.New(rpc.InProcess("files", a.files.Internal(), servicetoken.Ephemeral()))
	quote, customer := typeid.Encode("quote", uuid.NewV7()), typeid.Encode("customer", uuid.NewV7())
	page := []byte("<!doctype html><html lang=\"en\"><title>Quote</title><p>Signed.</p></html>")
	sum := sha256.Sum256(page)
	keep := filesclient.Keep{Workspace: typeid.WorkspaceID(acme), ID: typeid.FileID(uuid.NewV7()),
		Name: "Quote Q-0001, revision 1, signed.html", ContentType: "text/html", Bytes: page,
		Records: []filesclient.Record{{Object: "quotes.quote", ID: quote}, {Object: "customers.customer", ID: customer}}}
	kept, err := client.Keep(t.Context(), keep)
	if err != nil || kept.ID != keep.ID || kept.SHA256 != hex.EncodeToString(sum[:]) || kept.Size != int64(len(page)) {
		t.Fatalf("kept: %+v, %v", kept, err)
	}
	// The same keep again is the same file; another at its ID is refused.
	if again, err := client.Keep(t.Context(), keep); err != nil || again != kept {
		t.Errorf("kept again: %+v, %v", again, err)
	}
	other := keep
	other.Bytes = []byte("<!doctype html><p>Something else.</p>")
	if _, err := client.Keep(t.Context(), other); !errors.Is(err, filesclient.ErrTaken) {
		t.Errorf("another file at its ID: %v", err)
	}
	renamed := keep
	renamed.Name = "Another name.html"
	if _, err := client.Keep(t.Context(), renamed); !errors.Is(err, filesclient.ErrTaken) {
		t.Errorf("another name at its ID: %v", err)
	}

	// It's ready, write-once, attached to both records; another workspace can't see it.
	path := "/files/" + kept.ID.String()
	rec := a.do(acme, http.MethodGet, path, "")
	a.must(rec, http.StatusOK, "the kept file")
	f := decodeAs[filesservice.File](t, rec)
	if !f.WriteOnce || f.Current == nil || f.Current.State != "ready" || f.Current.SHA256 == nil ||
		*f.Current.SHA256 != kept.SHA256 || len(f.Attachments) != 2 || f.CreatedBy != nil {
		t.Errorf("the kept file: %+v", f)
	}
	a.must(a.do(globex, http.MethodGet, path, ""), http.StatusNotFound, "another workspace's kept file")
	listed, err := client.RecordFiles(t.Context(), acme, "customers.customer", customer)
	if err != nil || len(listed) != 1 || listed[0].ID != kept.ID || !listed[0].Ready {
		t.Errorf("the customer's files: %+v, %v", listed, err)
	}

	// It can't be renamed, deleted or detached; attaching it to another record adds a reference, and is allowed.
	a.must(a.do(acme, http.MethodPatch, path, `{"name":"Mine.html"}`), http.StatusConflict, "renaming it")
	a.must(a.do(acme, http.MethodDelete, path, ""), http.StatusConflict, "deleting it")
	a.must(a.do(acme, http.MethodDelete, "/objects/customers.customer/records/"+customer+"/attachments/"+
		kept.ID.String(), ""), http.StatusConflict, "detaching it")
	a.must(a.do(acme, http.MethodPut, jobFiles(typeid.Encode("job", uuid.NewV7()))+"/"+kept.ID.String(), ""),
		http.StatusOK, "attaching it to another record")
	// Nor by any query: the database refuses it.
	for name, stmt := range map[string]string{
		"renamed":   "UPDATE files.files SET name = 'x' WHERE id = $1",
		"trashed":   "UPDATE files.files SET deleted_at = now() WHERE id = $1",
		"unmarked":  "UPDATE files.files SET write_once = false WHERE id = $1",
		"rehashed":  "UPDATE files.versions SET sha256 = sha256(sha256) WHERE file_id = $1",
		"moved":     "UPDATE files.versions SET key = key || 'x' WHERE file_id = $1",
		"repointed": "UPDATE files.files SET current_version_id = uuidv7() WHERE id = $1",
	} {
		err := database.InTenant(t.Context(), a.pool, acme, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), stmt, kept.ID.UUID())
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "write-once") {
			t.Errorf("%s by a query: %v", name, err)
		}
	}

	// Its link downloads it, never as a page of ours, and reads the bytes kept.
	rec = a.do(acme, http.MethodGet, path+"/link", "")
	a.must(rec, http.StatusOK, "its link")
	var link struct {
		URL    string `json:"url"`
		Inline bool   `json:"inline"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &link); err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(link.URL) //nolint:noctx // a test's request
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if link.Inline || res.StatusCode != http.StatusOK || !bytes.Equal(got, page) ||
		strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
		!strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("reading it: %d %v", res.StatusCode, res.Header)
	}
}

func TestFilesKeptWithoutABucket(t *testing.T) {
	t.Parallel()
	a := newFilesAPI(t, nil)
	client := filesclient.New(rpc.InProcess("files", a.files.Internal(), servicetoken.Ephemeral()))
	_, err := client.Keep(t.Context(), filesclient.Keep{Workspace: typeid.WorkspaceID(databasetest.NewTenant()),
		ID: typeid.FileID(uuid.NewV7()), Name: "Quote.html", ContentType: "text/html", Bytes: []byte("<p>x</p>"),
		Records: []filesclient.Record{{Object: "quotes.quote", ID: typeid.Encode("quote", uuid.NewV7())}}})
	if !errors.Is(err, filesclient.ErrUnavailable) {
		t.Errorf("keeping a file with no bucket: %v", err)
	}
}
