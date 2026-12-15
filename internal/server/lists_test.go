package server

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
)

func init() {
	httpapi.Resources = append(slices.Clone(httpapi.Resources),
		httpapi.Resource{Space: httpapi.Workspace, Name: "things", Service: "things"})
}

// thingsService lists servertest.thing, by GET and QUERY, answering who asked, where, and the method: an object's
// list as ListAs reaches it. Its one other operation isn't a list.
type thingsService struct{}

func (thingsService) Name() string      { return "things" }
func (thingsService) Migrations() fs.FS { return nil }
func (thingsService) Register(api huma.API) {
	type in struct{ httpapi.InWorkspace }
	who := func(ctx context.Context, _ *in) (*whoOutput, error) {
		out := &whoOutput{}
		if user, ok := auth.UserFrom(ctx); ok {
			out.Body.User = user.String()
		}
		if m, ok := auth.MembershipFrom(ctx); ok {
			out.Body.Tenant, out.Body.Role = m.Workspace.String(), string(m.Role)
		}
		return out, nil
	}
	op := huma.Operation{OperationID: "list-things", Method: http.MethodGet, Path: "/workspaces/{workspaceId}/things",
		Security: auth.User(scope.WorkspacesRead), Summary: "List things", Description: "For a test.",
		Extensions: httpapi.Object("servertest.thing", httpapi.AnyMember())}
	huma.Register(api, op, who)
	op.OperationID, op.Method, op.Summary, op.Extensions = "query-things", httpapi.QueryMethod, "Query things",
		httpapi.AnyMember()
	httpapi.RegisterQuery(api, op, who)
	huma.Register(api, huma.Operation{OperationID: "get-things-count", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/things/count", Security: auth.User(scope.WorkspacesRead),
		Summary: "Count things", Description: "For a test.", Extensions: httpapi.AnyMember()}, who)
}

// ListAs runs an object's list through the edge as whoever the request is from: in their workspace as them, in one
// they aren't in 404, an object nothing lists ErrNoList, and no one ErrNoPrincipal. The edge takes a request it
// dispatched for an object's list alone.
func TestListAs(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{Workspaces: fakeWorkspaces{}}, thingsService{})
	as := auth.WithPrincipal(t.Context(), auth.Principal{User: alice, Kind: credential.Session})

	res, err := h.ListAs(as, "servertest.thing", acme, nil, []byte(`{}`))
	if err != nil || res.Status != http.StatusOK {
		t.Fatalf("her list: %v, %d %s", err, res.Status, res.Body)
	}
	var body struct {
		User   string `json:"user"`
		Tenant string `json:"tenant"`
		Role   string `json:"role"`
	}
	if err := json.Unmarshal(res.Body, &body); err != nil || body.User != alice.String() ||
		body.Tenant != acme.String() || body.Role != "owner" {
		t.Errorf("listed as %+v (%v), want alice, an owner, in acme", body, err)
	}
	if res, err := h.ListAs(as, "servertest.thing", globex, nil, []byte(`{}`)); err != nil ||
		res.Status != http.StatusNotFound {
		t.Errorf("a workspace she isn't in: %v, %d", err, res.Status)
	}
	if _, err := h.ListAs(as, "servertest.other", acme, nil, nil); !errors.Is(err, filter.ErrNoList) {
		t.Errorf("an object nothing lists: %v", err)
	}
	if _, err := h.ListAs(t.Context(), "servertest.thing", acme, nil, nil); !errors.Is(err, ErrNoPrincipal) {
		t.Errorf("as no one: %v", err)
	}

	doc := h.api.OpenAPI()
	if !listsObject(h.api, doc.Paths["/workspaces/{workspaceId}/things"].Get) {
		t.Error("the list's GET isn't a list")
	}
	if listsObject(h.api, doc.Paths["/workspaces/{workspaceId}/things/count"].Get) {
		t.Error("another operation is a list")
	}
}
