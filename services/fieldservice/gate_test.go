package fieldservice_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/services/fieldservice"
)

// Every operation is the Field service app's, so the edge answers it only in a workspace that installed the app.
func TestEveryOperationIsTheApps(t *testing.T) {
	t.Parallel()
	api := httpapi.New(http.NewServeMux(), "", config.Sites{})
	fieldservice.New(nil).Register(api)
	n := 0
	for path, item := range api.OpenAPI().Paths {
		if !strings.HasPrefix(path, "/workspaces/") {
			continue // the API's own, from httpapi.New
		}
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			n++
			if got := httpapi.AppOf(op); got != fieldservice.App {
				t.Errorf("%s %s is the app %q's, want %q", op.Method, path, got, fieldservice.App)
			}
		}
	}
	if n == 0 {
		t.Fatal("no operations registered")
	}
}
