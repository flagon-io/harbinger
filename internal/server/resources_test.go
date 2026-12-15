package server

import (
	"context"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The tests' services are given their names here, beside every real one.
func init() {
	httpapi.Resources = append(slices.Clone(httpapi.Resources),
		httpapi.Resource{Space: httpapi.Root, Name: "addr", Service: "fakes"},
		httpapi.Resource{Space: httpapi.Root, Name: "broken", Service: "broken"},
		httpapi.Resource{Space: httpapi.Root, Name: "failures", Service: "failures"},
		httpapi.Resource{Space: httpapi.Root, Name: "fakes", Service: "fakes"},
		httpapi.Resource{Space: httpapi.Root, Name: "me", Service: "who"},
		httpapi.Resource{Space: httpapi.Root, Name: "op", Service: "op"},
		httpapi.Resource{Space: httpapi.Root, Name: "outside", Service: "outside"},
		httpapi.Resource{Space: httpapi.Root, Name: "refuse", Service: "refusing"},
		httpapi.Resource{Space: httpapi.Root, Name: "scoped", Service: "who"},
		httpapi.Resource{Space: httpapi.Root, Name: "secret", Service: "secret"},
		httpapi.Resource{Space: httpapi.Root, Name: "secrets", Service: "sensitive"},
		httpapi.Resource{Space: httpapi.Root, Name: "seen", Service: "seen"},
		httpapi.Resource{Space: httpapi.Root, Name: "who", Service: "who"},
		httpapi.Resource{Space: httpapi.Workspace, Name: "members/who", Service: "who"},
		httpapi.Resource{Space: httpapi.Workspace, Name: "open", Service: "undeclared"},
		httpapi.Resource{Space: httpapi.Workspace, Name: "pipeline", Service: "who"},
		httpapi.Resource{Space: httpapi.Workspace, Name: "who", Service: "who"},
	)
}

// pathService registers one operation, at path, as name.
type pathService struct{ name, path string }

func (s pathService) Name() string    { return s.name }
func (pathService) Migrations() fs.FS { return nil }
func (s pathService) Register(api huma.API) {
	op := huma.Operation{OperationID: "get-path", Method: http.MethodGet, Path: s.path, Summary: "Path",
		Description: "For a test."}
	if strings.HasPrefix(s.path, string(httpapi.Workspace)) {
		op.Security, op.Extensions = auth.User(scope.WorkspacesRead), httpapi.AnyMember()
	}
	huma.Register(api, op,
		func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}

// The API won't start with an operation under a name no one was given, or one given to another service, a
// sub-resource of another's included; under its own names, and under a sub-resource given to it below another's, it
// starts.
func TestServicesKeepToTheirNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		service, path, refused string
	}{
		{"fakes", "/fakes/{fakeId}", ""},
		{"who", "/workspaces/{workspaceId}/members/who", ""},
		{"fakes", "/unheard-of", "under no name given out"},
		{"fakes", "/workspaces/{workspaceId}/unheard-of", "under no name given out"},
		{"fakes", "/workspaces/{workspaceId}/customers", "the customers service's"},
		{"fakes", "/workspaces/{workspaceId}/customers/{customerId}/fakes", "the customers service's"},
		{"fakes", "/users/me/fakes", "under no name given out"},
		{"fakes", "/workspaces", "the tenants service's"},
	} {
		func() {
			defer func() {
				v := recover()
				switch msg, _ := v.(string); {
				case tc.refused == "" && v != nil:
					t.Errorf("%s at %s: refused: %v", tc.service, tc.path, v)
				case tc.refused != "" && !strings.Contains(msg, tc.refused):
					t.Errorf("%s at %s: %v, want refused as %q", tc.service, tc.path, v, tc.refused)
				}
			}()
			New(discard(), testConfig, Edge{}, pathService{tc.service, tc.path})
		}()
	}
}
