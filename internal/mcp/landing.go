package mcp

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/flagon-io/harbinger/internal/brand"
	"github.com/flagon-io/harbinger/internal/httpapi"
)

// The landing page's template, and its one style sheet and one script, inlined and allowed by their hashes; and its
// display face, inlined into the style sheet.
var (
	//go:embed landing.gohtml
	landingHTML string
	//go:embed landing.css
	landingCSS string
	//go:embed landing.js
	landingJS string
	//go:embed display.woff2
	displayFont []byte
	// The sites' favicon, the same file (internal/brand): it follows the browser's theme, as theirs does.
	favicon = brand.FaviconSVG
)

// displayGlyphs are the characters display.woff2 draws: Big Shoulders ExtraBold (the brand's display face, under the
// SIL Open Font License), subset to these alone, so the headline is the brand's for under four kilobytes. Text set in
// it is in capitals, so these cover it; landing_test.go checks every heading on the page against them. Made with
// fontTools from the Google Fonts release, instanced at weight 800:
//
//	pyftsubset BigShoulders-800.ttf --text="$displayGlyphs" --flavor=woff2 --layout-features=kern --no-hinting
const displayGlyphs = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 .,'’&·:-"

var landingTemplate = template.Must(template.New("landing").Parse(landingHTML))

// Page is what the landing page shows: the MCP server's address, its tools, and where to go next.
type Page struct {
	// URL is the MCP server's address (config.MCPPublicURL).
	URL string
	// Docs is the docs site's page on connecting a client, or empty where the install has no docs; SignIn and Settings
	// are the app's.
	Docs, SignIn, Settings string
	// Tools are the MCP server's, as ToolsFrom derived them from the API's operations.
	Tools []Tool
}

// Landing is the page a browser gets at the MCP server's address: what it is, how to connect a client, and its
// tools. Rendered once, as the API starts, from the tools the operations declare, so it never says other than what
// the server serves.
type Landing struct {
	body []byte
	csp  string
}

// NewLanding renders p.
func NewLanding(p Page) (*Landing, error) {
	type tool struct {
		Name, Title string
		ReadOnly    bool
	}
	// The CSS, JS and icon are our own embedded files, so not escaping them is the point.
	//nolint:gosec // see above: no input reaches them
	data := struct {
		Page
		Tools []tool
		CSS   template.CSS
		JS    template.JS
		Icon  template.URL
	}{
		Page: p,
		// Our own embedded files, trusted as they are. The favicon is base64, so its style element never reads as the
		// page's own.
		CSS:  template.CSS(withFont(landingCSS)),
		JS:   template.JS(landingJS),
		Icon: template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(favicon)),
	}
	for _, t := range p.Tools {
		readOnly, _ := t.Annotations["readOnlyHint"].(bool)
		data.Tools = append(data.Tools, tool{Name: t.Name, Title: t.Title, ReadOnly: readOnly})
	}
	var b bytes.Buffer
	if err := landingTemplate.Execute(&b, data); err != nil {
		return nil, err
	}
	style, err := hash(b.String(), "style")
	if err != nil {
		return nil, err
	}
	script, err := hash(b.String(), "script")
	if err != nil {
		return nil, err
	}
	csp := strings.Join([]string{"default-src 'none'", "style-src '" + style + "'", "script-src '" + script + "'",
		"img-src data:", "font-src data:", "base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'"}, "; ")
	return &Landing{body: b.Bytes(), csp: csp}, nil
}

// withFont is the style sheet with its display face inlined, as a data: URL, where it names the file.
func withFont(css string) string {
	return strings.Replace(css, "url(display.woff2)",
		"url(data:font/woff2;base64,"+base64.StdEncoding.EncodeToString(displayFont)+")", 1)
}

// hash is the CSP source allowing the page's one inline element of the tag: its content's SHA-256, taken from the
// page as rendered, so it's exactly what the browser hashes.
func hash(page, tag string) (string, error) {
	_, rest, ok := strings.Cut(page, "<"+tag+">")
	content, _, closed := strings.Cut(rest, "</"+tag+">")
	if !ok || !closed || strings.Contains(rest[len(content):], "<"+tag+">") {
		return "", fmt.Errorf("the landing page needs exactly one <%s>", tag)
	}
	sum := sha256.Sum256([]byte(content))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:]), nil
}

// ServeHTTP serves the page to a GET. MCP is POST alone, so a GET is a person, except one asking only for an event
// stream: an MCP client of the earlier revision looking for one, which is 405, as that revision expects.
func (l *Landing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "Accept")
	accept := r.Header.Get("Accept")
	if strings.Contains(accept, "text/event-stream") && !strings.Contains(accept, "text/html") {
		w.Header().Set("Allow", http.MethodPost)
		httpapi.WriteError(w, http.StatusMethodNotAllowed, "The MCP server has no event stream: POST each message.")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", l.csp)
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(l.body)
}
