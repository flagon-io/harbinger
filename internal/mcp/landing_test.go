package mcp

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func landing(t *testing.T, tools []Tool) *httptest.ResponseRecorder {
	t.Helper()
	l, err := NewLanding(Page{URL: "https://mcp.example.test", Docs: "https://docs.example.test/api/mcp",
		SignIn: "https://example.test/login", Settings: "https://example.test/settings", Tools: tools})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	l.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

// The page lists every tool the server serves, by name and title, saying which only read; escaped, as any text is.
func TestLandingListsTheTools(t *testing.T) {
	rec := landing(t, []Tool{
		{Name: "list-workspaces", Title: "List your workspaces", Annotations: map[string]any{"readOnlyHint": true}},
		{Name: "create-workspace", Title: "Create a <workspace>", Annotations: map[string]any{"readOnlyHint": false}},
	})
	body := rec.Body.String()
	for _, row := range []string{
		`<code>list-workspaces</code></td>\s*<td>List your workspaces</td>\s*<td><span class="tag">reads</span>`,
		`<code>create-workspace</code></td>\s*<td>Create a &lt;workspace&gt;</td>\s*` +
			`<td><span class="tag acts">changes</span>`,
	} {
		if !regexp.MustCompile(row).MatchString(body) {
			t.Errorf("the page lacks the row %s", row)
		}
	}
	for _, want := range []string{
		`<code id="url">https://mcp.example.test</code>`, `data-copy="https://mcp.example.test"`,
		`href="https://docs.example.test/api/mcp"`, `href="https://example.test/login"`,
		`href="https://example.test/settings"`, `<main id="main">`, `prefers-reduced-motion`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if strings.Contains(body, "No tools yet") {
		t.Error("the page says there are no tools")
	}
	if !strings.Contains(landing(t, nil).Body.String(), "No tools yet") {
		t.Error("without tools, the page doesn't say so")
	}
}

// The address and its Copy button stand alone, signing in instead of a key is said in the steps, and the masthead
// draws Harbinger's mark from the same shape brand.ts does, so a redrawn mark that isn't carried here fails.
func TestLandingShowsTheMarkAndTheSteps(t *testing.T) {
	body := landing(t, nil).Body.String()
	if strings.Contains(body, "Streamable HTTP") {
		t.Error("the line under the address is back")
	}
	if !regexp.MustCompile(`</button>\s*</div>\s*<p class="hint" id="copied" role="status"></p>\s*</section>`).
		MatchString(body) {
		t.Error("something stands under the address besides the copy status")
	}
	if !strings.Contains(body, "Sign in when your client asks</strong>, instead of pasting a key") {
		t.Error("the steps don't say signing in replaces a key")
	}
	brand, err := os.ReadFile(filepath.Join("..", "..", "web", "ui", "src", "lib", "brand.ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`export const mark = \{\s*width: (\d+),\s*height: (\d+),\s*d: "([^"]+)"`).FindSubmatch(brand)
	if m == nil {
		t.Fatal("brand.ts has no mark")
	}
	for _, want := range []string{`<svg class="mark" viewBox="0 0 ` + string(m[1]) + ` ` + string(m[2]) + `"`,
		`d="` + string(m[3]) + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the masthead's mark lacks %s", want)
		}
	}
}

// Its CSP allows nothing but its own inline style and script, by their hashes, which match what's on the page.
func TestLandingCSPMatchesThePage(t *testing.T) {
	rec := landing(t, nil)
	csp, body := rec.Header().Get("Content-Security-Policy"), rec.Body.String()
	for _, tag := range []string{"style", "script"} {
		m := regexp.MustCompile(`(?s)<`+tag+`>(.*?)</`+tag+`>`).FindAllStringSubmatch(body, -1)
		if len(m) != 1 {
			t.Fatalf("%d <%s> on the page, want one", len(m), tag)
		}
		sum := sha256.Sum256([]byte(m[0][1]))
		if want := tag + "-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %s", csp, want)
		}
	}
	for _, want := range []string{"default-src 'none'", "frame-ancestors 'none'", "base-uri 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %s", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(body, " style=") {
		t.Error("the page needs unsafe-inline")
	}
}

// A GET asking only for an event stream is an MCP client of the earlier revision, not a person: 405.
func TestLandingRefusesAnEventStream(t *testing.T) {
	l, err := NewLanding(Page{URL: "https://mcp.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	for accept, want := range map[string]int{"text/event-stream": 405, "text/html, text/event-stream": 200, "": 200,
		"*/*": 200} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept", accept)
		rec := httptest.NewRecorder()
		l.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Accept %q: %d, want %d", accept, rec.Code, want)
		}
	}
}
