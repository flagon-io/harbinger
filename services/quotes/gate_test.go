package quotes_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/services/quotes"
)

// Every workspace operation is the Quotes app's, so the edge answers it only in a workspace that installed the app;
// a link's are for anyone with the link, with no session, and never a tool.
func TestEveryOperationIsTheApps(t *testing.T) {
	t.Parallel()
	api := httpapi.New(http.NewServeMux(), "", config.Sites{})
	quotes.New(nil).Register(api)
	n, links := 0, 0
	for path, item := range api.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			switch {
			case op == nil:
			case strings.HasPrefix(path, "/workspaces/"):
				n++
				if got := httpapi.AppOf(op); got != quotes.App {
					t.Errorf("%s %s is the app %q's, want %q", op.Method, path, got, quotes.App)
				}
			case strings.HasPrefix(path, "/quote-links/"):
				links++
				if len(op.Security) != 0 || httpapi.IsTool(op) {
					t.Errorf("%s %s needs no one, and isn't a tool", op.Method, path)
				}
			}
		}
	}
	if n == 0 || links != 3 {
		t.Fatalf("%d workspace operations and %d link operations registered", n, links)
	}
}
