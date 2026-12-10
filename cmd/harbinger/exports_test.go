package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/services/exports"
)

// An owner exports everything the workspace holds, across every service, through each one's part: the export is
// built in the background, emailed to the owner who asked, downloaded by a short-lived link from the private bucket,
// and deleted once it expires. It holds the workspace's own rows alone, never another workspace's, and never a
// token, a signing secret or a hash of one. Only owners export; another workspace's export is 404; asking for each,
// and each download, is written to the security log.
func TestWorkspaceExport(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	bucket := storagetest.Open(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	a.p.exports.WithBucket(bucket).WithWorkspaces(acme.ID.UUID(), globex.ID.UUID())
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, bob := ps["Alice"].Token, ps["Bob"].Token
	acmePath, globexPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+globex.ID.String()

	// Something in each service, in both workspaces: secrets among it, which the archive must never hold.
	code, acmeToken := a.makeToken(alice, acme, "Sync", "members:read")
	if code != http.StatusCreated {
		t.Fatalf("making Acme's token: %d", code)
	}
	if code, _ := a.makeToken(bob, globex, "Globex sync", "members:read"); code != http.StatusCreated {
		t.Fatalf("making Globex's token: %d", code)
	}
	hook := func(token, path, url string) string {
		t.Helper()
		rec := a.do(token, http.MethodPost, path+"/webhooks", `{"url":"`+url+`"}`)
		var made struct {
			Secret string `json:"secret"`
		}
		if rec.Code != http.StatusCreated {
			t.Fatalf("adding a webhook: %d %s", rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &made)
		return made.Secret
	}
	acmeSecret := hook(alice, acmePath, "https://hooks.example.com/acme")
	hook(bob, globexPath, "https://hooks.example.com/globex")
	acmeHold := a.placeHold(alice, acme, `{"name":"Acme audit","reason":"An audit."}`)
	a.placeHold(bob, globex, `{"name":"Globex matter","reason":"A matter."}`)

	// Only owners export: an admin is 403, someone outside the workspace 404.
	if rec := a.do(ps["Carol"].Token, http.MethodPost, acmePath+"/exports", ""); rec.Code != http.StatusForbidden {
		t.Errorf("Carol, an admin, exporting: %d, want 403", rec.Code)
	}
	if rec := a.do(bob, http.MethodPost, acmePath+"/exports", ""); rec.Code != http.StatusNotFound {
		t.Errorf("Bob exporting Acme: %d, want 404", rec.Code)
	}

	rec := a.do(alice, http.MethodPost, acmePath+"/exports", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("exporting: %d %s", rec.Code, rec.Body)
	}
	var e exports.Export
	decodeJSON(t, rec, &e)
	if e.State != "queued" || e.RequestedBy != ps["Alice"].ID || e.Format != "harbinger.workspace_export/1" ||
		rec.Header().Get("Location") != acmePath+"/exports/"+e.ID.String() {
		t.Errorf("the export: %+v at %q", e, rec.Header().Get("Location"))
	}
	if rec := a.do(alice, http.MethodPost, acmePath+"/exports", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), e.ID.String()) {
		t.Errorf("exporting again while it's made: %d %s, want 409 naming it", rec.Code, rec.Body)
	}
	if rec := a.do(alice, http.MethodPost, acmePath+"/exports/"+e.ID.String()+"/downloads", ""); rec.Code !=
		http.StatusConflict {
		t.Errorf("downloading before it's ready: %d, want 409", rec.Code)
	}
	// Another workspace's export is 404, even to an owner asking through their own workspace.
	if rec := a.do(bob, http.MethodGet, globexPath+"/exports/"+e.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("Bob, Acme's export through Globex: %d, want 404", rec.Code)
	}

	if _, err := a.p.exports.RunDue(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	rec = a.do(alice, http.MethodGet, acmePath+"/exports/"+e.ID.String(), "")
	decodeJSON(t, rec, &e)
	if rec.Code != http.StatusOK || e.State != "ready" || e.SizeBytes == nil || *e.SizeBytes == 0 ||
		e.ExpiresAt == nil || e.Progress.Kinds != e.Progress.Total || e.Progress.Total == 0 || e.Progress.Rows == 0 {
		t.Fatalf("once built: %d %+v", rec.Code, e)
	}
	if rec := a.do(alice, http.MethodGet, acmePath+"/exports", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), e.ID.String()) {
		t.Errorf("listing: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(bob, http.MethodGet, globexPath+"/exports", ""); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("Globex's exports: %d %s, want []", rec.Code, rec.Body)
	}
	sent := a.inbox.to(ps["Alice"].Email)
	if len(sent) == 0 || !strings.Contains(sent[len(sent)-1].Subject, "is ready") ||
		!strings.Contains(sent[len(sent)-1].Text, "/"+acme.Slug+"/settings/export") ||
		strings.Contains(sent[len(sent)-1].Text, "X-Amz-") {
		t.Errorf("the email: %+v, want one saying it's ready, linking the page, never the archive", sent)
	}

	// The download is a link straight to the private bucket, for a few minutes.
	rec = a.do(alice, http.MethodPost, acmePath+"/exports/"+e.ID.String()+"/downloads", "")
	var d exports.Download
	decodeJSON(t, rec, &d)
	if rec.Code != http.StatusCreated || d.Filename != acme.Slug+"-export-"+e.CreatedAt.Format("2006-01-02")+".zip" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("downloading: %d %s", rec.Code, rec.Body)
	}
	archive := getArchive(t, d.URL, http.StatusOK)
	if int64(len(archive)) != *e.SizeBytes {
		t.Errorf("the archive is %d bytes, want %d", len(archive), *e.SizeBytes)
	}
	files := unzip(t, archive)

	var m export.Manifest
	if err := json.Unmarshal(files[export.ManifestFile], &m); err != nil {
		t.Fatalf("the manifest: %v", err)
	}
	if m.Format != export.Format || m.Version != export.Version || m.ID != e.ID || m.Workspace.ID != acme.ID ||
		m.Workspace.Slug != acme.Slug || m.Workspace.Name != acme.Name {
		t.Errorf("the manifest: %+v", m)
	}
	var names []string
	for _, p := range m.Parts {
		for _, k := range p.Kinds {
			names = append(names, p.Name+"/"+k.Name)
			if _, ok := files[k.JSON]; !ok {
				t.Errorf("%s: no %s", k.Name, k.JSON)
			}
			if _, ok := files[k.CSV]; !ok {
				t.Errorf("%s: no %s", k.Name, k.CSV)
			}
		}
	}
	for _, want := range []string{"tenants/workspace", "tenants/members", "tenants/invitations", "tenants/teams",
		"tenants/team_members", "tenants/domains", "tenants/sso_connections", "tenants/access_tokens",
		"tenants/scim_tokens", "tenants/legal_holds", "apps/installations", "apps/registered_apps", "webhooks/webhooks",
		"webhooks/deliveries", "webhooks/attempts", "billing/accounts", "billing/usage", "platform/security_log"} {
		if !slices.Contains(names, want) {
			t.Errorf("no %s in %v", want, names)
		}
	}
	members := string(files["tenants/members.jsonl"])
	if !strings.Contains(members, ps["Alice"].Email) || !strings.Contains(members, ps["Carol"].Email) {
		t.Errorf("members: %s, want Alice and Carol", members)
	}
	if !strings.Contains(string(files["tenants/access_tokens.jsonl"]), acmeToken.ID.String()) ||
		!strings.Contains(string(files["tenants/legal_holds.jsonl"]), acmeHold.ID.String()) ||
		!strings.Contains(string(files["webhooks/webhooks.jsonl"]), "hooks.example.com/acme") ||
		!strings.Contains(string(files["webhooks/deliveries.jsonl"]), `"event_type":"ping"`) ||
		!strings.Contains(string(files["platform/security_log.jsonl"]), securitylog.ExportRequested) {
		t.Errorf("the archive misses Acme's own rows")
	}
	for name, body := range files {
		for _, never := range []string{acmeToken.Token, acmeSecret, "whsec_", ps["Bob"].Email, globex.ID.String(),
			"hooks.example.com/globex", "Globex sync", "Globex matter"} {
			if bytes.Contains(body, []byte(never)) {
				t.Errorf("%s holds %q, which an export never does", name, never)
			}
		}
	}

	log := a.workspaceLog(acme.ID.UUID())
	if log[securitylog.ExportRequested] != 1 || log[securitylog.ExportDownloaded] != 1 {
		t.Errorf("Acme's log: %v, want the export and its download once each", log)
	}
	if log := a.workspaceLog(globex.ID.UUID()); log[securitylog.ExportRequested] != 0 ||
		log[securitylog.ExportDownloaded] != 0 {
		t.Errorf("Globex's log: %v, want nothing of Acme's export", log)
	}

	// Once it expires, the archive is deleted: the link no longer reads it, and the export, kept as a record, no
	// longer downloads.
	if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE exports.jobs SET run_at = now() WHERE kind = 'exports.expire'
			AND status = 'queued' AND payload->>'export_id' = $1`, e.ID.UUID().String())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.p.exports.RunDue(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	rec = a.do(alice, http.MethodGet, acmePath+"/exports/"+e.ID.String(), "")
	decodeJSON(t, rec, &e)
	if e.State != "expired" || e.SizeBytes != nil {
		t.Errorf("once expired: %+v", e)
	}
	getArchive(t, d.URL, http.StatusNotFound)
	if rec := a.do(alice, http.MethodPost, acmePath+"/exports/"+e.ID.String()+"/downloads", ""); rec.Code !=
		http.StatusConflict {
		t.Errorf("downloading once expired: %d, want 409", rec.Code)
	}
	// With it expired, another can be asked for.
	if rec := a.do(alice, http.MethodPost, acmePath+"/exports", ""); rec.Code != http.StatusCreated {
		t.Errorf("exporting again: %d %s", rec.Code, rec.Body)
	}
}

// A build that keeps failing is tried again, and on its last attempt the export fails, saying so, and the owner who
// asked is told: no archive is left behind, and another can be asked for.
func TestWorkspaceExportFails(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	broken := export.Local("broken", export.Kind{Name: "things", Columns: []string{"id"},
		Read: func(context.Context, uuid.UUID, string, int) ([]any, string, error) {
			return nil, "", errors.New("unreachable")
		}})
	a.p.exports.WithBucket(storagetest.Open(t)).WithWorkspaces(acme.ID.UUID()).WithParts(broken)
	alice, path := ps["Alice"].Token, "/workspaces/"+acme.ID.String()+"/exports"
	rec := a.do(alice, http.MethodPost, path, "")
	var e exports.Export
	decodeJSON(t, rec, &e)
	for attempt := range 3 {
		if ran, err := a.p.exports.RunDue(t.Context(), 10); err != nil || ran != 1 {
			t.Fatalf("attempt %d: ran %d, %v", attempt+1, ran, err)
		}
		// Each retry waits its backoff: make it due now.
		if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `UPDATE exports.jobs SET run_at = now() WHERE status = 'queued'
				AND payload->>'export_id' = $1`, e.ID.UUID().String())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	rec = a.do(alice, http.MethodGet, path+"/"+e.ID.String(), "")
	decodeJSON(t, rec, &e)
	if e.State != "failed" || e.Error == nil || e.CompletedAt == nil || e.SizeBytes != nil {
		t.Errorf("after its last attempt: %+v", e)
	}
	sent := a.inbox.to(ps["Alice"].Email)
	if len(sent) == 0 || !strings.Contains(sent[len(sent)-1].Subject, "couldn't be made") {
		t.Errorf("the email: %+v, want one saying it failed", sent)
	}
	if rec := a.do(alice, http.MethodPost, path, ""); rec.Code != http.StatusCreated {
		t.Errorf("asking again: %d %s", rec.Code, rec.Body)
	}
}

// Where the installation keeps no files, exports are off: asking for one is 503, and nothing is queued or logged.
func TestWorkspaceExportWithoutStorage(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme := workspace("Acme")
	ps := a.seedPeople(t, map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	if rec := a.do(ps["Alice"].Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/exports", ""); rec.Code !=
		http.StatusServiceUnavailable {
		t.Errorf("exporting without storage: %d, want 503", rec.Code)
	}
	if log := a.workspaceLog(acme.ID.UUID()); log[securitylog.ExportRequested] != 0 {
		t.Errorf("the log: %v, want nothing", log)
	}
}

// getArchive GETs url, wanting status, and returns the body.
func getArchive(t *testing.T, url string, status int) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("GET the archive: %d, want %d", res.StatusCode, status)
	}
	return body
}

// unzip is an archive's files, by name.
func unzip(t *testing.T, archive []byte) map[string][]byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = body
	}
	return out
}
