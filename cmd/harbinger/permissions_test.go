package main

import (
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/apps"
)

// Every workspace operation says no, generated from the route list (docs/engineering/permissions.md#proof): called
// by a member or an admin whose role doesn't hold its permission, it's 403 naming the permission, before it reads a
// parameter or a body; by someone in another workspace, 404. One whose permission the role holds isn't refused for it.
func TestEveryOperationSaysNo(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Carol": {{Workspace: acme, Role: auth.RoleAdmin}},
		"Dan":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	h, ok := a.h.(interface{ OpenAPI() *huma.OpenAPI })
	if !ok {
		t.Fatal("the API serves no OpenAPI document")
	}
	doc := h.OpenAPI()
	// Every app is on in Acme (a foundation app always is), so its operations reach the permission check: off,
	// they're 404 first.
	if err := a.p.apps.Publish(t.Context(), databasetest.Open(t, sources()...)); err != nil {
		t.Fatalf("publishing Harbinger's apps: %v", err)
	}
	var installs []seed.Install
	owner := []seed.Account{{ID: ps["Alice"].ID, Memberships: []seed.Membership{{Workspace: acme,
		Role: auth.RoleOwner}}}}
	for _, path := range slices.Sorted(maps.Keys(doc.Paths)) {
		for _, op := range operations(doc.Paths[path]) {
			app := httpapi.AppOf(op)
			if app != "" && !apps.IsFoundation(app) &&
				!slices.ContainsFunc(installs, func(i seed.Install) bool { return i.Slug == app }) {
				installs = append(installs, seed.Install{Workspace: acme, Slug: app})
			}
		}
	}
	if err := a.p.apps.Installs(installs).Seed(t.Context(), seed.Missing, owner); err != nil {
		t.Fatalf("installing every app: %v", err)
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	refused, held := 0, 0
	for _, path := range slices.Sorted(maps.Keys(doc.Paths)) {
		if !strings.Contains(path, "{workspaceId}") {
			continue
		}
		for _, op := range operations(doc.Paths[path]) {
			name := httpapi.PermissionOf(op)
			if name == "" || name == httpapi.AnyMemberPermission {
				continue
			}
			url := func(w seed.Workspace) string {
				return param.ReplaceAllString(strings.ReplaceAll(path, "{workspaceId}", w.ID.String()), "x")
			}
			if rec := a.do(ps["Bob"].Token, op.Method, url(acme), "{}"); rec.Code != http.StatusNotFound {
				t.Errorf("%s %s, by another workspace's owner: %d, want 404", op.Method, path, rec.Code)
			}
			for who, role := range map[string]auth.Role{"Dan": auth.RoleMember, "Carol": auth.RoleAdmin} {
				holds := access.Builtin(role).Holds(name)
				if holds && op.Method != http.MethodGet {
					continue // it would act: what it does is its own tests'
				}
				rec := a.do(ps[who].Token, op.Method, url(acme), "{}")
				named := rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), name)
				switch {
				case !holds && !named:
					t.Errorf("%s %s, by an %s without %s: %d %s, want 403 naming it", op.Method, path, role, name,
						rec.Code, rec.Body)
				case holds && named:
					t.Errorf("%s %s, by an %s holding %s: refused for it", op.Method, path, role, name)
				case holds:
					held++
				default:
					refused++
				}
			}
		}
	}
	t.Logf("refused %d calls for their permission, and let %d by", refused, held)
	if refused == 0 || held == 0 {
		t.Errorf("refused %d and let %d by: the route list reached no operation either way", refused, held)
	}
}

// operations are a path's operations, hidden ones too: they're served all the same.
func operations(item *huma.PathItem) []*huma.Operation {
	var out []*huma.Operation
	for _, op := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Patch} {
		if op != nil {
			out = append(out, op)
		}
	}
	return out
}
