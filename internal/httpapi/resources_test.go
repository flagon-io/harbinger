package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/config"
)

// Every name is given out once, in a space, to a service, and a sub-resource only below another service's name.
func TestResourcesAreGivenOutOnce(t *testing.T) {
	t.Parallel()
	if err := Resources.Check(); err != nil {
		t.Error(err)
	}
	for _, tc := range []struct {
		name    string
		reg     Registry
		refused string
	}{
		{"twice", Registry{{Workspace, "deals", "sales", ""}, {Workspace, "deals", "orders", ""}}, "given out twice"},
		{"in two spaces", Registry{{Root, "apps", "apps", ""}, {Workspace, "apps", "apps", ""}}, ""},
		{"not kebab-case", Registry{{Workspace, "Deals", "sales", ""}}, "kebab-case"},
		{"no service", Registry{{Workspace, "deals", "", ""}}, "service's name"},
		{"no space", Registry{{"/elsewhere/", "deals", "sales", ""}}, "isn't a space"},
		{"a sub-resource of its own", Registry{{Workspace, "deals", "sales", ""},
			{Workspace, "deals/{dealId}/notes", "sales", ""}}, "another service's name"},
		{"a sub-resource of no one's", Registry{{Workspace, "deals/{dealId}/notes", "notes", ""}},
			"another service's name"},
		{"a sub-resource of another's", Registry{{Workspace, "deals", "sales", ""},
			{Workspace, "deals/{dealId}/notes", "notes", ""}}, ""},
		{"a sub-resource's parent unnamed", Registry{{Workspace, "deals", "sales", ""},
			{Workspace, "deals/{id}/notes", "notes", ""}}, "a parent's ID"},
	} {
		err := tc.reg.Check()
		switch {
		case tc.refused == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.refused != "" && (err == nil || !strings.Contains(err.Error(), tc.refused)):
			t.Errorf("%s: %v, want %q", tc.name, err, tc.refused)
		}
	}
}

// A path is its name's, in its space: the longest name it starts with. A sub-resource is its parent's unless given
// to another, and a space's own path is its root name's.
func TestResourceOf(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"/workspaces/{workspaceId}/customers":                                   "customers",
		"/workspaces/{workspaceId}/customers/{customerId}/places":               "customers",
		"/workspaces/{workspaceId}/objects/{objectId}":                          "objects",
		"/workspaces/{workspaceId}/objects/{objectId}/records/{recordId}":       "records",
		"/workspaces/{workspaceId}/objects/{objectId}/records/{recordId}/tags":  "records",
		"/workspaces/{workspaceId}/objects/{objectId}/records/{recordId}/notes": "activity",
		"/workspaces/{workspaceId}":                                             "tenants",
		"/workspaces":                                                           "tenants",
		"/users/me":                                                             "identity",
		"/users/me/security-events":                                             "securitylog",
		"/operator/workspaces/{workspaceId}":                                    "tenants",
		"/sessions/current":                                                     "identity",
		"/workspaces/{workspaceId}/unheard-of":                                  "",
		"/":                                                                     "",
	} {
		r, ok := Resources.Of(path)
		if r.Service != want || ok != (want != "") {
			t.Errorf("%s: %q, %v; want %q", path, r.Service, ok, want)
		}
	}
}

// A service may serve only under its names: one given out to no one is refused, as is another service's, a
// sub-resource below it included, and an operation registered outside any service.
func TestClaim(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		service, path, refused string
	}{
		{"customers", "/workspaces/{workspaceId}/customers/{customerId}/places", ""},
		{"records", "/workspaces/{workspaceId}/objects/{objectId}/records", ""},
		{"sales", "/workspaces/{workspaceId}/unheard-of", "under no name given out"},
		{"sales", "/unheard-of", "under no name given out"},
		{"sales", "/workspaces/{workspaceId}/customers", "the customers service's"},
		{"sales", "/workspaces/{workspaceId}/customers/{customerId}/deals", "the customers service's"},
		{"objects", "/workspaces/{workspaceId}/objects/{objectId}/records", "the records service's"},
		{"sales", "/workspaces/{workspaceId}/search", "the search service's"},
		{"", "/workspaces/{workspaceId}/customers", "no service registered it"},
	} {
		err := Resources.Claim(tc.service, tc.path)
		switch {
		case tc.refused == "" && err != nil:
			t.Errorf("%s at %s: %v", tc.service, tc.path, err)
		case tc.refused != "" && (err == nil || !strings.Contains(err.Error(), tc.refused)):
			t.Errorf("%s at %s: %v, want %q", tc.service, tc.path, err, tc.refused)
		}
	}
}

// ClaimResources refuses, as the operation is registered, one outside its service's names.
func TestClaimResources(t *testing.T) {
	t.Parallel()
	api := New(http.NewServeMux(), "", config.Sites{})
	as := ClaimResources(api, Resources)
	register := func(path string) {
		huma.Register(api, huma.Operation{OperationID: "get-" + strings.ReplaceAll(strings.Trim(path, "/{}"), "/", "-"),
			Method: http.MethodGet, Path: path, Summary: "Get", Description: "For a test."},
			func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	}
	as("example", func() { register("/workspaces/{workspaceId}/notes") })
	defer func() {
		if v, _ := recover().(string); !strings.Contains(v, "the customers service's") {
			t.Errorf("refused as %q", v)
		}
	}()
	as("example", func() { register("/workspaces/{workspaceId}/customers") })
}
