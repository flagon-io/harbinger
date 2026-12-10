package main

import (
	"archive/zip"
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/services/exports"
	"github.com/flagon-io/harbinger/services/tenants"
)

// exportArchive exports w as token, builds it, and returns its archive.
func (a *platformAPI) exportArchive(token string, w seed.Workspace) []byte {
	a.t.Helper()
	path := "/workspaces/" + w.ID.String() + "/exports"
	rec := a.do(token, http.MethodPost, path, "")
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("exporting %s: %d %s", w.Name, rec.Code, rec.Body)
	}
	var e exports.Export
	decodeJSON(a.t, rec, &e)
	if _, err := a.p.exports.RunDue(a.t.Context(), 10); err != nil {
		a.t.Fatal(err)
	}
	rec = a.do(token, http.MethodPost, path+"/"+e.ID.String()+"/downloads", "")
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("downloading %s's export: %d %s", w.Name, rec.Code, rec.Body)
	}
	var d exports.Download
	decodeJSON(a.t, rec, &d)
	return getArchive(a.t, d.URL, http.StatusOK)
}

// startImport starts an import of archive into w as token, uploads it, and returns it.
func (a *platformAPI) startImport(token string, w seed.Workspace, archive []byte) exports.Import {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, "/workspaces/"+w.ID.String()+"/imports",
		`{"size_bytes":`+strconv.Itoa(len(archive))+`}`)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("starting an import into %s: %d %s", w.Name, rec.Code, rec.Body)
	}
	var made struct {
		exports.Import
		Upload exports.ImportUpload `json:"upload"`
	}
	decodeJSON(a.t, rec, &made)
	req, err := http.NewRequestWithContext(a.t.Context(), http.MethodPut, made.Upload.URL, bytes.NewReader(archive))
	if err != nil {
		a.t.Fatal(err)
	}
	for k, v := range made.Upload.Headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		a.t.Fatalf("uploading the archive: %d", res.StatusCode)
	}
	return made.Import
}

// importStep posts to one of an import's phases (checks, applications, undos), runs its job, and returns the import.
func (a *platformAPI) importStep(token string, w seed.Workspace, i exports.Import, step string) exports.Import {
	a.t.Helper()
	path := "/workspaces/" + w.ID.String() + "/imports/" + i.ID.String()
	if rec := a.do(token, http.MethodPost, path+"/"+step, ""); rec.Code != http.StatusAccepted {
		a.t.Fatalf("%s: %d %s", step, rec.Code, rec.Body)
	}
	if _, err := a.p.exports.RunDue(a.t.Context(), 10); err != nil {
		a.t.Fatal(err)
	}
	rec := a.do(token, http.MethodGet, path, "")
	decodeJSON(a.t, rec, &i)
	return i
}

// kindOf is an import's summary of one kind.
func kindOf(i exports.Import, part, kind string) exports.ImportKind {
	for _, k := range i.Kinds {
		if k.Part == part && k.Kind == kind {
			return k
		}
	}
	return exports.ImportKind{}
}

// rows is a kind's rows in an archive, each as its fields, less the columns an import makes afresh.
func rows(t *testing.T, archive []byte, part, kind string) []map[string]any {
	t.Helper()
	files := unzip(t, archive)
	var m export.Manifest
	if err := json.Unmarshal(files[export.ManifestFile], &m); err != nil {
		t.Fatal(err)
	}
	var fresh []string
	for _, p := range m.Parts {
		for _, k := range p.Kinds {
			if p.Name == part && k.Name == kind {
				fresh = k.Import.Fresh
			}
		}
	}
	out := []map[string]any{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(files[part+"/"+kind+".jsonl"])), "\n") {
		if line == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		for _, f := range fresh {
			delete(row, f)
		}
		out = append(out, row)
	}
	return out
}

// An owner imports another workspace's export: a check first, a dry run that writes nothing and says what each row
// would become; then applying it, which makes what the check said; exported again, the new workspace holds every
// imported kind's rows as the first did, less what each kind says it makes afresh. Importing the same archive again
// changes nothing, undoing puts the workspace back, and a third workspace sees none of it.
func TestWorkspaceImport(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, initech, globex := workspace("Acme"), workspace("Initech"), workspace("Globex")
	a.p.exports.WithBucket(storagetest.Open(t)).WithWorkspaces(acme.ID.UUID(), initech.ID.UUID(), globex.ID.UUID())
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}, {Workspace: initech, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleMember}, {Workspace: initech, Role: auth.RoleMember}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice := ps["Alice"].Token
	acmePath, initechPath := "/workspaces/"+acme.ID.String(), "/workspaces/"+initech.ID.String()

	design := a.newTeam(alice, acme, `{"name":"Design","description":"Who draws it."}`)
	for _, who := range []string{"Carol", "Dan"} {
		if rec := a.do(alice, http.MethodPost, acmePath+"/teams/"+design.ID.String()+"/members",
			`{"user_id":"`+ps[who].ID.String()+`"}`); rec.Code != http.StatusCreated {
			t.Fatalf("adding %s: %d %s", who, rec.Code, rec.Body)
		}
	}
	if code, _ := a.patchWorkspace(alice, acme, `{"max_token_lifetime_days":90}`); code != http.StatusOK {
		t.Fatalf("setting Acme's token lifetime: %d", code)
	}
	if rec := a.do(alice, http.MethodPost, acmePath+"/webhooks",
		`{"url":"https://hooks.example.com/acme","description":"Sync"}`); rec.Code != http.StatusCreated {
		t.Fatalf("adding a webhook: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(alice, http.MethodPut, acmePath+"/ai-policy", `{"assistant_enabled":false}`); rec.Code != http.StatusOK {
		t.Fatalf("turning Acme's assistant off: %d %s", rec.Code, rec.Body)
	}
	archive := a.exportArchive(alice, acme)

	// Only owners import.
	if rec := a.do(ps["Carol"].Token, http.MethodPost, initechPath+"/imports", `{"size_bytes":10}`); rec.Code !=
		http.StatusForbidden {
		t.Errorf("Carol importing: %d, want 403", rec.Code)
	}
	i := a.startImport(alice, initech, archive)
	if rec := a.do(alice, http.MethodPost, initechPath+"/imports", `{"size_bytes":10}`); rec.Code !=
		http.StatusConflict || !strings.Contains(rec.Body.String(), i.ID.String()) {
		t.Errorf("a second import while one is under way: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(alice, http.MethodPost, initechPath+"/imports/"+i.ID.String()+"/applications", ""); rec.Code !=
		http.StatusConflict {
		t.Errorf("applying before it's checked: %d, want 409", rec.Code)
	}
	if rec := a.do(ps["Bob"].Token, http.MethodGet, "/workspaces/"+globex.ID.String()+"/imports/"+i.ID.String(),
		""); rec.Code != http.StatusNotFound {
		t.Errorf("Bob, Initech's import through Globex: %d, want 404", rec.Code)
	}

	// The check says what would happen, and writes nothing.
	i = a.importStep(alice, initech, i, "checks")
	if i.State != "checked" || i.Source == nil || i.Source.WorkspaceID != acme.ID {
		t.Fatalf("checked: %+v", i)
	}
	expect := func(part, kind string, create, update, unchanged, skip int64) {
		t.Helper()
		k := kindOf(i, part, kind)
		if !k.Imported || k.Create != create || k.Update != update || k.Unchanged != unchanged || k.Skip != skip ||
			k.Invalid != 0 {
			t.Errorf("%s/%s in the %s: %+v", part, kind, *i.Phase, k)
		}
	}
	expect("tenants", "workspace", 0, 1, 0, 0)
	expect("tenants", "teams", 1, 0, 0, 0)
	expect("tenants", "team_members", 1, 0, 0, 1) // Dan isn't one of Initech's members
	expect("webhooks", "webhooks", 1, 0, 0, 0)
	expect("ai", "policies", 0, 1, 0, 0) // Initech has the default, on
	if k := kindOf(i, "tenants", "members"); k.Imported || k.Note == "" || k.Rows != 3 {
		t.Errorf("members: %+v, want them not imported, saying why", k)
	}
	if k := kindOf(i, "platform", "security_log"); k.Imported || k.Note == "" {
		t.Errorf("the security log: %+v, want it not imported", k)
	}
	var results []exports.ImportResult
	decodeJSON(t, a.do(alice, http.MethodGet, initechPath+"/imports/"+i.ID.String()+"/results", ""), &results)
	if len(results) != 6 {
		t.Errorf("the check's results: %+v, want the 6 rows that change something", results)
	}
	var teams []tenants.Team
	decodeJSON(t, a.do(alice, http.MethodGet, initechPath+"/teams", ""), &teams)
	if len(teams) != 0 {
		t.Fatalf("Initech's teams after the check: %+v, want none", teams)
	}

	// Applied, it makes what the check said.
	i = a.importStep(alice, initech, i, "applications")
	if i.State != "applied" {
		t.Fatalf("applied: %+v", i)
	}
	expect("tenants", "teams", 1, 0, 0, 0)
	expect("tenants", "team_members", 1, 0, 0, 1)
	// A team keeps its ID, as a client that names what it creates does: an ID is its workspace's own.
	decodeJSON(t, a.do(alice, http.MethodGet, initechPath+"/teams", ""), &teams)
	if len(teams) != 1 || teams[0].ID != design.ID {
		t.Errorf("Initech's teams: %+v, want Acme's Design, by its ID", teams)
	}
	again := a.exportArchive(alice, initech)
	for _, kind := range [][2]string{{"tenants", "teams"}, {"webhooks", "webhooks"}} {
		was, now := rows(t, archive, kind[0], kind[1]), rows(t, again, kind[0], kind[1])
		if !equalJSON(t, was, now) {
			t.Errorf("%s/%s round-tripped: %v, want %v", kind[0], kind[1], now, was)
		}
	}
	if got := rows(t, again, "tenants", "workspace"); len(got) != 1 || got[0]["max_token_lifetime_days"] != 90.0 {
		t.Errorf("Initech's settings: %v", got)
	}
	if got := rows(t, again, "ai", "policies"); len(got) != 1 || got[0]["assistant_enabled"] != any(false) {
		t.Errorf("Initech's AI policy: %v, want the assistant off", got)
	}
	if got := rows(t, again, "tenants", "team_members"); len(got) != 1 ||
		got[0]["user_id"] != ps["Carol"].ID.String() || got[0]["role"] != "member" {
		t.Errorf("Initech's team members: %v, want Carol", got)
	}
	log := a.workspaceLog(initech.ID.UUID())
	if log[securitylog.ImportApplied] != 1 || log[securitylog.TeamCreated] != 1 ||
		log[securitylog.WebhookCreated] != 1 || log[securitylog.AssistantTurnedOff] != 1 {
		t.Errorf("Initech's log: %v", log)
	}

	// The same archive again changes nothing: every row is found as it is.
	second := a.startImport(alice, initech, archive)
	second = a.importStep(alice, initech, second, "checks")
	for _, kind := range [][2]string{{"tenants", "workspace"}, {"tenants", "teams"}, {"tenants", "team_members"},
		{"webhooks", "webhooks"}, {"ai", "policies"}} {
		if k := kindOf(second, kind[0], kind[1]); k.Create != 0 || k.Update != 0 || k.Unchanged != 1 {
			t.Errorf("%s/%s imported again: %+v", kind[0], kind[1], k)
		}
	}
	if rec := a.do(alice, http.MethodDelete, initechPath+"/imports/"+second.ID.String(), ""); rec.Code !=
		http.StatusNoContent {
		t.Fatalf("discarding: %d %s", rec.Code, rec.Body)
	}

	// Undone, the workspace is as it was.
	i = a.importStep(alice, initech, i, "undos")
	if i.State != "undone" {
		t.Fatalf("undone: %+v", i)
	}
	decodeJSON(t, a.do(alice, http.MethodGet, initechPath+"/teams", ""), &teams)
	after := a.exportArchive(alice, initech)
	if len(teams) != 0 || len(rows(t, after, "webhooks", "webhooks")) != 0 ||
		rows(t, after, "tenants", "workspace")[0]["max_token_lifetime_days"] != nil ||
		len(rows(t, after, "ai", "policies")) != 0 {
		t.Errorf("after undoing: teams %v, webhooks %v, settings %v", teams, rows(t, after, "webhooks", "webhooks"),
			rows(t, after, "tenants", "workspace"))
	}
	if log := a.workspaceLog(globex.ID.UUID()); len(log) != 0 {
		t.Errorf("Globex's log: %v, want nothing", log)
	}
	decodeJSON(t, a.do(alice, http.MethodGet, acmePath+"/teams", ""), &teams)
	if len(teams) != 1 {
		t.Errorf("Acme's teams: %v, want its one, untouched", teams)
	}
}

// rezip is archive with the file named changed by change, every other file as it was: an archive changed after its
// export, as a valid zip, whatever its files' compression.
func rezip(t *testing.T, archive []byte, name string, change func([]byte) []byte) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	changed := false
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		if closeErr := rc.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == name {
			after := change(b)
			changed = !bytes.Equal(after, b)
			b = after
		}
		fw, err := w.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatalf("%s wasn't changed", name)
	}
	return out.Bytes()
}

// An archive that isn't one, or was changed after its export, fails its check, saying why, and writes nothing.
func TestWorkspaceImportRefusesBrokenArchives(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, initech := workspace("Acme"), workspace("Initech")
	a.p.exports.WithBucket(storagetest.Open(t)).WithWorkspaces(acme.ID.UUID(), initech.ID.UUID())
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}, {Workspace: initech, Role: auth.RoleOwner}},
	})
	alice := ps["Alice"].Token
	a.newTeam(alice, acme, `{"name":"Design"}`)
	archive := a.exportArchive(alice, acme)
	tampered := rezip(t, archive, "tenants/teams.jsonl", func(b []byte) []byte {
		return bytes.Replace(b, []byte(`"Design"`), []byte(`"Desigx"`), 1)
	})
	for name, body := range map[string][]byte{"not a zip": []byte("hello"), "tampered": tampered} {
		i := a.startImport(alice, initech, body)
		i = a.importStep(alice, initech, i, "checks")
		if i.State != "failed" || i.Error == nil {
			t.Errorf("%s: %+v, want it failed, saying why", name, i)
		}
		if rec := a.do(alice, http.MethodDelete, "/workspaces/"+initech.ID.String()+"/imports/"+i.ID.String(),
			""); rec.Code != http.StatusNoContent {
			t.Fatalf("%s, discarding: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func equalJSON(t *testing.T, a, b any) bool {
	t.Helper()
	x, err := json.Marshal(a, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	y, err := json.Marshal(b, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(x, y)
}
