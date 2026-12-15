package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/example"
	"github.com/flagon-io/harbinger/services/records"
)

// The field level's house rule (docs/engineering/permissions.md#the-field-level): every operation of every object
// with a restricted field, sent as a member, who holds none, answers nothing of it. Its value never comes back, from
// any operation, and its key never does from the object's records or its definition: a field the caller may not read
// is absent, not null. The operations are the API's own, read from its OpenAPI document, so a new one is held to
// the rule as it's added. Each workspace holds the same restricted values, and neither's come back.
func TestRestrictedFieldsNeverComeBack(t *testing.T) {
	t.Parallel()
	a := newRecordsAPI(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	type seeded struct{ project, note string }
	seed := map[[16]byte]seeded{}
	for _, w := range [][16]byte{ws, other} {
		a.define(w)
		for _, f := range []string{
			`{"key": "hidden_margin", "label": "Margin", "type": "text", "restricted": true, "filterable": true}`,
			`{"key": "hidden_rate", "label": "Rate", "type": "text", "restricted": true, "effective_dated": true}`,
		} {
			a.must(a.do(w, http.MethodPost, "/objects/custom.project/fields", f), http.StatusCreated, "a field")
		}
		a.must(a.do(w, http.MethodPost, "/objects/example.note/fields",
			`{"key": "hidden_code", "label": "Code", "type": "text", "restricted": true}`), http.StatusCreated, "a field")
		rec := a.doAs(auth.RoleOwner, w, http.MethodPost, "/objects/custom.project/records", `{"fields": {
			"name": "Bridge", "hidden_margin": "SENTINEL-margin", "hidden_rate": "SENTINEL-rate"}}`)
		a.must(rec, http.StatusCreated, "a project")
		project := decodeAs[records.Record](t, rec)
		rec = a.doAs(auth.RoleOwner, w, http.MethodPost, "/notes", `{"body": "Gate",
			"custom_fields": {"hidden_code": "SENTINEL-code"}}`)
		a.must(rec, http.StatusCreated, "a note")
		note := decodeAs[example.Note](t, rec)
		seed[w] = seeded{project: project.ID.String(), note: note.ID.String()}
	}

	raw, err := json.Marshal(a.api.OpenAPI())
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]jsontext.Value `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	params := map[string]string{
		"{workspaceId}": typeid.WorkspaceID(ws).String(), "{objectId}": "custom.project",
		"{recordId}": seed[ws].project, "{noteId}": seed[ws].note, "{fieldId}": "hidden_rate",
	}
	sent := 0
	for _, path := range slices.Sorted(maps.Keys(doc.Paths)) {
		if !strings.HasPrefix(path, "/workspaces/") {
			continue
		}
		for _, method := range slices.Sorted(maps.Keys(doc.Paths[path])) {
			m := strings.ToUpper(strings.TrimPrefix(method, "x-"))
			if !slices.Contains([]string{"GET", "POST", "PATCH", "PUT", "QUERY"}, m) {
				continue // a delete answers nothing; the rest aren't methods
			}
			concrete := path
			for p, v := range params {
				concrete = strings.ReplaceAll(concrete, p, v)
			}
			objects := []string{"custom.project"}
			if strings.Contains(path, "{objectId}") {
				objects = append(objects, "example.note")
			}
			for _, obj := range objects {
				target := strings.ReplaceAll(concrete, "custom.project", obj)
				if strings.Contains(target, "{") {
					target = strings.NewReplacer("{", "", "}", "").Replace(target) // an ID it can't name: a 404 or 422
				}
				var rec = a.doAs(auth.RoleMember, ws, m, target, `{}`, "Content-Type", contentType(m))
				sent++
				body := rec.Body.String()
				if strings.Contains(body, "SENTINEL") {
					t.Errorf("%s %s: a restricted value came back: %d %s", m, target, rec.Code, body)
				}
				if !strings.Contains(path, "configuration-revisions") && strings.Contains(body, "hidden_") {
					t.Errorf("%s %s: a restricted field came back: %d %s", m, target, rec.Code, body)
				}
			}
		}
	}
	if sent < 20 {
		t.Errorf("sent %d operations: the document's paths weren't walked", sent)
	}

	// The owner, who holds every field, sees them all, and the other workspace's never.
	rec := a.doAs(auth.RoleOwner, ws, http.MethodGet, "/objects/custom.project/records/"+seed[ws].project, "")
	if !strings.Contains(rec.Body.String(), "SENTINEL-margin") || !strings.Contains(rec.Body.String(), "SENTINEL-rate") {
		t.Errorf("the owner's record: %s", rec.Body)
	}
	rec = a.doAs(auth.RoleOwner, ws, http.MethodGet, "/objects/custom.project/records/"+seed[other].project, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("the other workspace's record: %d %s", rec.Code, rec.Body)
	}
}

// contentType is what a request with a body sends: a merge patch for PATCH.
func contentType(method string) string {
	if method == http.MethodPatch {
		return "application/merge-patch+json"
	}
	return "application/json"
}
