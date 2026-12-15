package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	filesservice "github.com/flagon-io/harbinger/services/files"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/objects"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/records"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
)

// filesAPI is the files service with the objects and records services it names records through, against the test
// database, as one process hosts them, each reaching the others through their clients.
type filesAPI struct {
	t     *testing.T
	mux   *http.ServeMux
	files *filesservice.Service
	pool  *pgxpool.Pool
	user  uuid.UUID
	now   time.Time
}

// newFilesAPI is the services, keeping bytes in bucket.
func newFilesAPI(t *testing.T, bucket *storage.Bucket) *filesAPI {
	t.Helper()
	o, r, f := objects.New(nil), records.New(nil), filesservice.New(nil)
	sources := []migrate.Source{{Schema: o.Name(), FS: o.Migrations()}}
	sources = append(append(sources, r.Components()...), migrate.Source{Schema: r.Name(), FS: r.Migrations()})
	sources = append(append(sources, f.Components()...), migrate.Source{Schema: f.Name(), FS: f.Migrations()})
	pool := databasetest.Open(t, sources...)
	o, r, f = objects.New(pool), records.New(pool), filesservice.New(pool)
	// Customers first: a job's customer is one of theirs.
	for _, app := range []struct {
		owner string
		objs  func() []fields.Object
	}{{customersclient.App, customersclient.Objects}, {fieldserviceclient.App, fieldserviceclient.Objects}} {
		if _, err := o.WithCatalog(app.owner, app.objs()...); err != nil {
			t.Fatal(err)
		}
	}
	keys := servicetoken.Ephemeral()
	objectsClient := objectsclient.New(rpc.InProcess("objects", o.Internal(), keys))
	r.WithObjects(objectsClient)
	a := &filesAPI{t: t, mux: http.NewServeMux(), user: uuid.NewV7(), now: time.Now(), pool: pool}
	f.WithObjects(objectsClient, recordsclient.New(rpc.InProcess("records", r.Internal(), keys))).
		WithBucket(bucket).WithScanner(filesservice.NoScanner).WithClock(func() time.Time { return a.now })
	a.files = f
	h := httpapi.New(a.mux, "", config.Sites{})
	o.Register(h)
	r.Register(h)
	f.Register(h)
	return a
}

// do sends a request in ws, as one of its members, with header's name and value pairs.
func (a *filesAPI) do(ws uuid.UUID, method, path, body string, header ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	if !strings.HasPrefix(path, "/workspaces/") {
		path = "/workspaces/" + typeid.WorkspaceID(ws).String() + path
	}
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	ctx := tenancy.WithTenant(auth.WithPrincipal(req.Context(), auth.Principal{User: a.user, Kind: credential.Session,
		CredentialID: uuid.NewV7()}), ws)
	ctx = auth.WithMembership(ctx, auth.Membership{Workspace: ws, Role: auth.RoleMember})
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func (a *filesAPI) must(rec *httptest.ResponseRecorder, status int, what string) {
	a.t.Helper()
	if rec.Code != status {
		a.t.Fatalf("%s: %d, want %d: %s", what, rec.Code, status, rec.Body)
	}
}

// uploaded is a create's answer.
type uploaded struct {
	File   filesservice.File    `json:"file"`
	Upload *filesservice.Upload `json:"upload"`
}

// jobFiles is the path of a job's files.
func jobFiles(job string) string { return "/objects/fieldservice.job/records/" + job + "/attachments" }

func photo(name string, size int) string {
	return `{"name":"` + name + `","content_type":"image/png","size":` + strconv.Itoa(size) + `}`
}

// The offline bucket: presigning needs no network, so these run without storage.
func offlineBucket(t *testing.T) *storage.Bucket {
	t.Helper()
	b, err := storage.New(storagetest.Config())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFilesOnRecords(t *testing.T) {
	t.Parallel()
	a := newFilesAPI(t, offlineBucket(t))
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	job := typeid.Encode("job", uuid.NewV7())
	customer := typeid.Encode("customer", uuid.NewV7())

	rec := a.do(acme, http.MethodPost, jobFiles(job), photo("Filter, before.png", 2048))
	a.must(rec, http.StatusCreated, "uploading to a job")
	up := decodeAs[uploaded](t, rec)
	if up.Upload == nil || !strings.Contains(up.Upload.URL, "X-Amz-Signature=") ||
		up.Upload.Headers["Content-Type"] != "image/png" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("the upload: %+v, Cache-Control %q", up.Upload, rec.Header().Get("Cache-Control"))
	}
	f := up.File
	if f.Current != nil || f.Pending == nil || f.Pending.State != "uploading" || f.Pending.Size != 2048 ||
		len(f.Attachments) != 1 || f.Attachments[0].Object != "fieldservice.job" || f.Attachments[0].ID != job ||
		f.CreatedBy == nil || f.CreatedBy.UUID() != a.user {
		t.Errorf("the file: %+v", f)
	}
	key := typeid.WorkspaceID(acme).String() + "/" + f.ID.String() + "/" + f.Pending.ID.String()
	if !strings.Contains(up.Upload.URL, key) {
		t.Errorf("the upload's key: %s, want %s", up.Upload.URL, key)
	}

	// A record ID of another object's type is 422; an object the workspace hasn't, or an ID that isn't one, too.
	a.must(a.do(acme, http.MethodPost, jobFiles(customer), photo("x.png", 1)), http.StatusUnprocessableEntity,
		"a customer's ID as a job's")
	a.must(a.do(acme, http.MethodPost, jobFiles("job_nope"), photo("x.png", 1)), http.StatusUnprocessableEntity,
		"an ID that isn't a TypeID")
	a.must(a.do(acme, http.MethodPost, "/objects/nothing.here/records/"+job+"/attachments", photo("x.png", 1)),
		http.StatusNotFound, "an object the workspace hasn't")
	a.must(a.do(acme, http.MethodGet, jobFiles(customer), ""), http.StatusUnprocessableEntity,
		"listing a customer's ID as a job's")
	a.must(a.do(acme, http.MethodPost, jobFiles(job), photo("a/b.png", 1)), http.StatusUnprocessableEntity,
		"a name with a slash")
	a.must(a.do(acme, http.MethodPost, jobFiles(job), photo("huge.png", filesservice.MaxSize+1)),
		http.StatusUnprocessableEntity, "a file past the limit")

	// A file's ID made by the client: the same create sent again answers 200 with a fresh upload; another create
	// with that ID is 409.
	mine := typeid.Encode("file", uuid.NewV7())
	body := `{"id":"` + mine + `","name":"Gate.png","content_type":"image/png","size":10}`
	a.must(a.do(acme, http.MethodPost, jobFiles(job), body), http.StatusCreated, "a create with the client's ID")
	rec = a.do(acme, http.MethodPost, jobFiles(job), body)
	a.must(rec, http.StatusOK, "the same create again")
	if again := decodeAs[uploaded](t, rec); again.File.ID.String() != mine || again.Upload == nil {
		t.Errorf("the create again: %+v", again)
	}
	a.must(a.do(acme, http.MethodPost, jobFiles(job), strings.Replace(body, "Gate", "Fence", 1)),
		http.StatusConflict, "another create with the same ID")

	// An Idempotency-Key replays the first answer, without its upload, which is shown once.
	k := "upload-" + uuid.NewV7().String()
	a.must(a.do(acme, http.MethodPost, jobFiles(job), photo("Meter.png", 5), idempotency.Header, k),
		http.StatusCreated, "an upload with a key")
	rec = a.do(acme, http.MethodPost, jobFiles(job), photo("Meter.png", 5), idempotency.Header, k)
	if rec.Code != http.StatusCreated || rec.Header().Get(idempotency.ReplayedHeader) != "true" ||
		decodeAs[uploaded](t, rec).Upload != nil {
		t.Errorf("the replay: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}

	// The job's files, newest attached first; the other workspace sees none of them, and can't touch them.
	rec = a.do(acme, http.MethodGet, jobFiles(job), "")
	a.must(rec, http.StatusOK, "the job's files")
	if list := decodeAs[[]filesservice.File](t, rec); len(list) != 3 || list[0].Name != "Meter.png" ||
		list[2].ID != f.ID {
		t.Errorf("the job's files: %+v", list)
	}
	rec = a.do(globex, http.MethodGet, jobFiles(job), "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("another workspace's list: %d %s", rec.Code, rec.Body)
	}
	other := "/workspaces/" + typeid.WorkspaceID(globex).String() + "/files/" + f.ID.String()
	a.must(a.do(globex, http.MethodGet, other, ""), http.StatusNotFound, "another workspace's file")
	a.must(a.do(globex, http.MethodPatch, other, `{"name":"Mine.png"}`), http.StatusNotFound,
		"renaming another workspace's file")
	a.must(a.do(globex, http.MethodGet, other+"/link", ""), http.StatusNotFound, "a link to another workspace's file")
	a.must(a.do(globex, http.MethodPut, "/workspaces/"+typeid.WorkspaceID(globex).String()+jobFiles(job)+"/"+
		f.ID.String(), ""), http.StatusNotFound, "attaching another workspace's file")
	a.must(a.do(globex, http.MethodDelete, other, ""), http.StatusNoContent, "deleting another workspace's file")
	a.must(a.do(acme, http.MethodGet, "/files/"+f.ID.String(), ""), http.StatusOK, "the file, after")

	// No version is ready: no link yet.
	a.must(a.do(acme, http.MethodGet, "/files/"+f.ID.String()+"/link", ""), http.StatusConflict,
		"a link before it's uploaded")

	// Renaming takes If-Match.
	a.must(a.do(acme, http.MethodPatch, "/files/"+f.ID.String(), `{"name":"Filter.png"}`, "If-Match", `"9"`),
		http.StatusPreconditionFailed, "a rename of a changed file")
	rec = a.do(acme, http.MethodPatch, "/files/"+f.ID.String(), `{"name":"Filter.png"}`, "If-Match",
		httpapi.VersionTag(f.Version))
	a.must(rec, http.StatusOK, "a rename")
	if renamed := decodeAs[filesservice.File](t, rec); renamed.Name != "Filter.png" || renamed.Version != f.Version+1 ||
		rec.Header().Get("ETag") != httpapi.VersionTag(renamed.Version) {
		t.Errorf("renamed: %+v %v", renamed, rec.Header())
	}

	// Attached to the customer too, then detached from both: the last detach puts it in the trash.
	custFiles := "/objects/customers.customer/records/" + customer + "/attachments/" + f.ID.String()
	rec = a.do(acme, http.MethodPut, custFiles, "")
	a.must(rec, http.StatusOK, "attaching to a customer")
	if both := decodeAs[filesservice.File](t, rec); len(both.Attachments) != 2 {
		t.Errorf("attached twice: %+v", both.Attachments)
	}
	a.must(a.do(acme, http.MethodPut, custFiles, ""), http.StatusOK, "attaching again")
	a.must(a.do(acme, http.MethodDelete, custFiles, ""), http.StatusNoContent, "detaching from the customer")
	a.must(a.do(acme, http.MethodGet, "/files/"+f.ID.String(), ""), http.StatusOK, "still on the job")
	a.must(a.do(acme, http.MethodDelete, jobFiles(job)+"/"+f.ID.String(), ""), http.StatusNoContent,
		"detaching from the job")
	a.must(a.do(acme, http.MethodGet, "/files/"+f.ID.String(), ""), http.StatusNotFound, "a file with nothing left")
	a.must(a.do(acme, http.MethodDelete, jobFiles(job)+"/"+f.ID.String(), ""), http.StatusNoContent,
		"detaching again")

	// Deleting one leaves a tombstone in the changes feed; deleting again is 204 too.
	a.must(a.do(acme, http.MethodDelete, "/files/"+mine, ""), http.StatusNoContent, "deleting a file")
	a.must(a.do(acme, http.MethodDelete, "/files/"+mine, ""), http.StatusNoContent, "deleting it again")
	// A change shows in the feed once every transaction older than it has finished: other tests' share the database.
	gone := map[string]bool{}
	for range 50 {
		rec = a.do(acme, http.MethodGet, "/files/changes?limit=100", "")
		a.must(rec, http.StatusOK, "the changes")
		clear(gone)
		for _, c := range decodeAs[[]filesservice.FileChange](t, rec) {
			gone[c.ID.String()] = c.DeletedAt != nil
		}
		if len(gone) == 3 && gone[mine] && gone[f.ID.String()] {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(gone) != 3 || !gone[mine] || !gone[f.ID.String()] {
		t.Errorf("the changes: %v", gone)
	}
	rec = a.do(globex, http.MethodGet, "/files/changes", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("another workspace's changes: %s", rec.Body)
	}
	if list := decodeAs[[]filesservice.File](t, a.do(acme, http.MethodGet, jobFiles(job), "")); len(list) != 1 {
		t.Errorf("the job's files, after: %+v", list)
	}

	// The client's list of a record's files, through the internal endpoint.
	client := filesclient.New(rpc.InProcess("files", a.files.Internal(), servicetoken.Ephemeral()))
	listed, err := client.RecordFiles(t.Context(), acme, "fieldservice.job", job)
	if err != nil || len(listed) != 1 || listed[0].Name != "Meter.png" || listed[0].Ready {
		t.Errorf("the client's list: %+v, %v", listed, err)
	}
	if listed, err := client.RecordFiles(t.Context(), globex, "fieldservice.job", job); err != nil ||
		len(listed) != 0 {
		t.Errorf("the client's list in another workspace: %+v, %v", listed, err)
	}
}

func TestFilesSweep(t *testing.T) {
	t.Parallel()
	a := newFilesAPI(t, offlineBucket(t))
	acme := databasetest.NewTenant()
	job := typeid.Encode("job", uuid.NewV7())
	rec := a.do(acme, http.MethodPost, jobFiles(job), photo("Never finished.png", 10))
	a.must(rec, http.StatusCreated, "an upload")
	f := decodeAs[uploaded](t, rec).File

	// A day later, the upload never completed is deleted, and its file goes to the trash, a tombstone.
	a.now = time.Now().Add(filesservice.AbandonAfter + time.Hour)
	if n, err := a.files.Sweep(tenancy.WithTenant(t.Context(), acme), acme); err != nil || n != 1 {
		t.Fatalf("the sweep: %d, %v", n, err)
	}
	a.must(a.do(acme, http.MethodGet, "/files/"+f.ID.String(), ""), http.StatusNotFound, "the swept file")
	// 30 days after that, it's purged.
	a.now = a.now.Add(filesservice.TrashFor + time.Hour)
	if n, err := a.files.Sweep(tenancy.WithTenant(t.Context(), acme), acme); err != nil || n != 1 {
		t.Fatalf("the purge: %d, %v", n, err)
	}
	for _, c := range decodeAs[[]filesservice.FileChange](t, a.do(acme, http.MethodGet, "/files/changes", "")) {
		if c.ID == f.ID {
			t.Errorf("a purged file in the feed: %+v", c)
		}
	}
}

// TestFilesUploadCompleteAndLink puts real bytes in the test bucket: it needs storage (make up), and fails in CI
// without it.
func TestFilesUploadCompleteAndLink(t *testing.T) {
	t.Parallel()
	bucket := storagetest.Open(t)
	a := newFilesAPI(t, bucket)
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	job := typeid.Encode("job", uuid.NewV7())
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 56)...)
	sum := sha256.Sum256(png)

	body := `{"name":"Filter.png","content_type":"image/png","size":64,"sha256":"` + hex.EncodeToString(sum[:]) + `"}`
	rec := a.do(acme, http.MethodPost, jobFiles(job), body)
	a.must(rec, http.StatusCreated, "an upload")
	up := decodeAs[uploaded](t, rec)
	complete := "/files/" + up.File.ID.String() + "/versions/" + up.File.Pending.ID.String() + "/completions"

	a.must(a.do(acme, http.MethodPost, complete, ""), http.StatusUnprocessableEntity, "completing before the bytes")
	put(t, up.Upload, png)
	a.must(a.do(globex, http.MethodPost, "/workspaces/"+typeid.WorkspaceID(globex).String()+complete, ""),
		http.StatusNotFound, "completing another workspace's upload")
	rec = a.do(acme, http.MethodPost, complete, "")
	a.must(rec, http.StatusOK, "completing")
	done := decodeAs[filesservice.File](t, rec)
	if done.Current == nil || done.Current.State != "ready" || done.Current.Scan != "skipped" ||
		done.Current.SHA256 == nil || *done.Current.SHA256 != hex.EncodeToString(sum[:]) || done.Pending != nil {
		t.Errorf("completed: %+v", done)
	}
	// Completing again answers as it is: idempotent.
	rec = a.do(acme, http.MethodPost, complete, "")
	a.must(rec, http.StatusOK, "completing again")
	if again := decodeAs[filesservice.File](t, rec); again.Version != done.Version {
		t.Errorf("completing again changed it: %d, then %d", done.Version, again.Version)
	}

	// The link reads it inline, for 5 minutes.
	rec = a.do(acme, http.MethodGet, "/files/"+done.ID.String()+"/link", "")
	a.must(rec, http.StatusOK, "a link")
	var link struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
		Inline    bool      `json:"inline"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &link); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link.URL)
	if !link.Inline || u.Query().Get("X-Amz-Expires") != "300" || rec.Header().Get("Cache-Control") != "no-store" ||
		time.Until(link.ExpiresAt) > filesservice.LinkTTL || time.Until(link.ExpiresAt) < 4*time.Minute {
		t.Errorf("the link: %+v, %v", link, rec.Header())
	}
	res, err := http.Get(link.URL) //nolint:noctx // a test's request
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, png) || res.Header.Get("Content-Type") != "image/png" ||
		!strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline") {
		t.Errorf("reading the link: %d %v", res.StatusCode, res.Header)
	}

	// Bytes that aren't what they were said to be are rejected, and deleted.
	rec = a.do(acme, http.MethodPost, jobFiles(job), photo("Not a picture.png", 64))
	up = decodeAs[uploaded](t, rec)
	put(t, up.Upload, bytes.Repeat([]byte("a"), 64))
	rec = a.do(acme, http.MethodPost, "/files/"+up.File.ID.String()+"/versions/"+up.File.Pending.ID.String()+
		"/completions", "")
	a.must(rec, http.StatusOK, "completing a fake")
	if fake := decodeAs[filesservice.File](t, rec); fake.Current != nil || fake.Pending == nil ||
		fake.Pending.State != "rejected" || fake.Pending.Rejected == nil {
		t.Errorf("the fake: %+v", fake)
	}
	a.must(a.do(acme, http.MethodGet, "/files/"+up.File.ID.String()+"/link", ""), http.StatusConflict,
		"a link to a rejected file")
}

// put uploads body by an upload's presigned PUT.
func put(t *testing.T, up *filesservice.Upload, body []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, up.URL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("putting the bytes: %d", res.StatusCode)
	}
}
