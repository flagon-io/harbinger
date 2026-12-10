package mcp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"html"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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
	t.Parallel()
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
// draws Harbinger's mark, and its streak from the mark's blade, from the same shape brand.ts does, so a redrawn mark
// that isn't carried here fails.
func TestLandingShowsTheMarkAndTheSteps(t *testing.T) {
	t.Parallel()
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
	// The streak is the mark's own blade, its third shape, after the two stems.
	blade := strings.SplitAfterN(string(m[3]), "Z", 3)[2]
	for _, want := range []string{`<svg class="mark" viewBox="0 0 ` + string(m[1]) + ` ` + string(m[2]) + `"`,
		`d="` + string(m[3]) + `"`, `<svg class="streak" viewBox="16 4 94 50" preserveAspectRatio="none" focusable="false"><path fill="currentColor" d="` + blade + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the masthead's mark lacks %s", want)
		}
	}
}

// The page's favicon is the sites' own (internal/brand, which make icons writes), so a tab of it looks like a
// tab of theirs, in either theme.
func TestLandingWearsTheSitesFavicon(t *testing.T) {
	t.Parallel()
	site, err := os.ReadFile(filepath.Join("..", "..", "web", "www", "app", "icon.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(site, favicon) {
		t.Error("internal/brand's favicon.svg isn't www's icon.svg: run make icons")
	}
	if !strings.Contains(string(favicon), "prefers-color-scheme:dark") {
		t.Error("the favicon doesn't follow the browser's theme")
	}
	want := `<link rel="icon" type="image/svg+xml" href="data:image/svg+xml;base64,` +
		base64.StdEncoding.EncodeToString(favicon) + `" />`
	// As the browser reads the attribute: the template writes the URL's + as &#43;.
	if !strings.Contains(html.UnescapeString(landing(t, nil).Body.String()), want) {
		t.Error("the page doesn't link its favicon")
	}
}

// Its CSP allows nothing but its own inline style and script, by their hashes, which match what's on the page.
func TestLandingCSPMatchesThePage(t *testing.T) {
	t.Parallel()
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

// An install without docs has no guide to link: the page leaves it out, rather than a link to nowhere.
func TestLandingWithoutDocs(t *testing.T) {
	t.Parallel()
	l, err := NewLanding(Page{URL: "https://mcp.example.test", SignIn: "https://example.test/login",
		Settings: "https://example.test/settings"})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	l.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if strings.Contains(body, "Read the guide") || strings.Contains(body, `href=""`) {
		t.Error("the page links a guide the install doesn't have")
	}
	if !strings.Contains(body, `href="https://example.test/login"`) {
		t.Error("the page doesn't link signing in")
	}
}

// A GET asking only for an event stream is an MCP client of the earlier revision, not a person: 405.
func TestLandingRefusesAnEventStream(t *testing.T) {
	t.Parallel()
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

// The headline's face is inlined, so the CSP allows fonts only as data: URLs, and every heading set in it is drawn by
// the subset: a heading with a character the subset lacks would fall back mid-word.
func TestLandingDisplayFace(t *testing.T) {
	t.Parallel()
	rec := landing(t, []Tool{{Name: "list-workspaces", Title: "List your workspaces"}})
	csp, body := rec.Header().Get("Content-Security-Policy"), rec.Body.String()
	if !strings.Contains(csp, "font-src data:") {
		t.Errorf("CSP %q doesn't allow the inlined face", csp)
	}
	if !strings.Contains(body, "url(data:font/woff2;base64,"+base64.StdEncoding.EncodeToString(displayFont)+")") ||
		strings.Contains(body, "url(display.woff2)") {
		t.Error("the display face isn't inlined")
	}
	if len(displayFont) == 0 || len(displayFont) > 8<<10 || string(displayFont[:4]) != "wOF2" {
		t.Errorf("display.woff2 is %d bytes, want a WOFF2 file under 8 KiB", len(displayFont))
	}
	for _, m := range regexp.MustCompile(`(?s)<(h1|h2|th)[^>]*>(.*?)</(?:h1|h2|th)>`).FindAllStringSubmatch(body, -1) {
		text := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(m[2], "")
		text = strings.NewReplacer("&middot;", "·", "&#39;", "'", "&amp;", "&").Replace(text)
		for _, r := range strings.ToUpper(strings.Join(strings.Fields(text), " ")) {
			if !strings.ContainsRune(displayGlyphs, r) {
				t.Errorf("<%s> %q has %q, which display.woff2 doesn't draw", m[1], text, r)
			}
		}
	}
}

// Flare with Acid, in both themes: every text color is AA's 4.5:1 on the grounds it sits on, the signal (which draws
// the focus ring) included; and no ember, a color outside the palette.
func TestLandingPaletteContrast(t *testing.T) {
	t.Parallel()
	light := cssVars(regexp.MustCompile(`(?s)\n:root \{(.*?)\n\}`).FindStringSubmatch(landingCSS)[1])
	dark := map[string]string{}
	maps.Copy(dark, light)
	maps.Copy(dark, cssVars(regexp.MustCompile(`(?s)prefers-color-scheme: dark\) \{\s*:root \{(.*?)\}`).
		FindStringSubmatch(landingCSS)[1]))
	for name, theme := range map[string]map[string]string{"light": light, "dark": dark} {
		for _, p := range [][2]string{{"--ink", "--bg"}, {"--ink", "--surface"}, {"--muted", "--bg"},
			{"--muted", "--surface"}, {"--signal", "--bg"}, {"--signal", "--surface"}, {"--on-signal", "--signal"}} {
			if r := ratio(theme[p[0]], theme[p[1]]); r < 4.5 {
				t.Errorf("%s: %s on %s is %.2f:1, under 4.5:1", name, p[0], p[1], r)
			}
		}
	}
	if light["--signal"] != "#4e7300" || dark["--signal"] != "#c6ff3d" {
		t.Errorf("the signal is %s and %s, want Acid's deep shade and Acid", light["--signal"], dark["--signal"])
	}
	if strings.Contains(landingCSS, "ember") || strings.Contains(landingCSS, "232 162 122") {
		t.Error("the style sheet has ember, a color outside the palette")
	}
}

func cssVars(block string) map[string]string {
	out := map[string]string{}
	for _, m := range regexp.MustCompile(`(--[\w-]+):\s*(#[0-9a-f]{6});`).FindAllStringSubmatch(block, -1) {
		out[m[1]] = m[2]
	}
	return out
}

func ratio(a, b string) float64 {
	lum := func(hex string) float64 {
		var sum float64
		for i, w := range []float64{0.2126, 0.7152, 0.0722} {
			v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
			c := float64(v) / 255
			if c <= 0.04045 {
				c /= 12.92
			} else {
				c = math.Pow((c+0.055)/1.055, 2.4)
			}
			sum += w * c
		}
		return sum
	}
	x, y := lum(a), lum(b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}
