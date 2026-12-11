package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesservice "github.com/flagon-io/harbinger/services/files"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
)

// The demo's photos are kept as files, ready, their bytes in the bucket, each attached to its job by the technician
// who took it. Seeding again leaves them as they are, in either mode; a reset brings back one renamed or deleted.
// Another workspace sees none of them. It puts real bytes in the test bucket, so it needs storage (make up), and fails
// in CI without it.
func TestFilesSeeder(t *testing.T) {
	t.Parallel()
	a := newFilesAPI(t, storagetest.Open(t))
	acme, globex := databasetest.NewTenant(), databasetest.NewTenant()
	today := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	photos := seed.DemoPhotos(seed.DemoJobs(today))
	if len(photos) < 6 {
		t.Fatalf("%d photos, want the demo's", len(photos))
	}
	sd := a.files.Seeder(seed.Workspace{ID: typeid.WorkspaceID(acme), Slug: "seeded"},
		func() []seed.Photo { return photos })
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	get := func(id typeid.FileID) (filesservice.File, int) {
		rec := a.do(acme, http.MethodGet, "/files/"+id.String(), "")
		if rec.Code != http.StatusOK {
			return filesservice.File{}, rec.Code
		}
		return decodeAs[filesservice.File](t, rec), rec.Code
	}
	client := filesclient.New(rpc.InProcess("files", a.files.Internal(), servicetoken.Ephemeral()))
	for _, p := range photos {
		f, code := get(p.ID)
		sum := sha256.Sum256(p.Bytes)
		if code != http.StatusOK || f.Name != p.Name || f.Current == nil || f.Current.ID != p.Version ||
			f.Current.State != "ready" || f.Current.SHA256 == nil || *f.Current.SHA256 != hex.EncodeToString(sum[:]) ||
			f.Current.CapturedAt == nil || !f.Current.CapturedAt.Equal(p.TakenAt) || len(f.Attachments) != 1 ||
			f.Attachments[0].Object != p.Object || f.Attachments[0].ID != p.Record || f.CreatedBy == nil ||
			*f.CreatedBy != p.TakenBy.ID || f.WriteOnce {
			t.Errorf("%s: %d %+v", p.Name, code, f)
		}
		listed, err := client.RecordFiles(t.Context(), acme, p.Object, p.Record)
		found := false
		for _, l := range listed {
			found = found || l.ID == p.ID && l.Ready && l.ContentType == seed.PhotoType
		}
		if err != nil || !found {
			t.Errorf("%s isn't among its job's files: %+v, %v", p.Name, listed, err)
		}
		a.must(a.do(globex, http.MethodGet, "/files/"+p.ID.String(), ""), http.StatusNotFound,
			"another workspace's seeded photo")
	}

	// Its link shows it, inline, with the bytes the seed drew.
	rec := a.do(acme, http.MethodGet, "/files/"+photos[0].ID.String()+"/link", "")
	a.must(rec, http.StatusOK, "a photo's link")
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
	if !link.Inline || res.StatusCode != http.StatusOK || !bytes.Equal(got, photos[0].Bytes) {
		t.Errorf("reading a photo: inline %v, %d, %d bytes", link.Inline, res.StatusCode, len(got))
	}

	// Renamed and deleted, seed.Missing leaves them so; a reset puts them back.
	renamed, gone := photos[0], photos[1]
	a.must(a.do(acme, http.MethodPatch, "/files/"+renamed.ID.String(), `{"name":"Mine.jpg"}`), http.StatusOK,
		"renaming a seeded photo")
	a.must(a.do(acme, http.MethodDelete, "/files/"+gone.ID.String(), ""), http.StatusNoContent,
		"deleting a seeded photo")
	if err := sd.Seed(t.Context(), seed.Missing, nil); err != nil {
		t.Fatal(err)
	}
	if f, _ := get(renamed.ID); f.Name != "Mine.jpg" {
		t.Errorf("seed.Missing renamed a photo someone renamed: %q", f.Name)
	}
	if _, code := get(gone.ID); code != http.StatusNotFound {
		t.Errorf("seed.Missing brought back a deleted photo: %d", code)
	}
	if err := sd.Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatal(err)
	}
	if f, _ := get(renamed.ID); f.Name != renamed.Name {
		t.Errorf("a reset left a renamed photo: %q", f.Name)
	}
	if f, code := get(gone.ID); code != http.StatusOK || f.Current == nil || len(f.Attachments) != 1 {
		t.Errorf("a reset left a deleted photo: %d %+v", code, f)
	}
}

// Without a bucket, seeding keeps no photos, and isn't an error: files are off.
func TestFilesSeederWithoutABucket(t *testing.T) {
	t.Parallel()
	a := newFilesAPI(t, nil)
	ws := databasetest.NewTenant()
	photos := seed.DemoPhotos(seed.DemoJobs(time.Now()))
	sd := a.files.Seeder(seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"},
		func() []seed.Photo { return photos })
	if err := sd.Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatalf("seeding without a bucket: %v", err)
	}
	a.must(a.do(ws, http.MethodGet, "/files/"+photos[0].ID.String(), ""), http.StatusNotFound,
		"a photo seeded without a bucket")
}
