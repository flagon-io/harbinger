package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
)

// llmsLinkLine is a line of an llms.txt section's list: `- [name](url)`, then optionally `: notes`.
var llmsLinkLine = regexp.MustCompile(`^- \[([^\]]+)\]\(([^)\s]+)\)(: .+)?$`)

// parsedLlms is an llms.txt read as a parser following llmstxt.org reads one.
type parsedLlms struct {
	title, summary string
	sections       map[string][]string // each H2's links' URLs
	order          []string
}

func parseLlms(t *testing.T, text string) parsedLlms {
	t.Helper()
	head, rest, _ := strings.Cut(text, "\n## ")
	lines := strings.Split(head, "\n")
	if !strings.HasPrefix(lines[0], "# ") {
		t.Fatalf("an llms.txt starts with an H1, not %q", lines[0])
	}
	p := parsedLlms{title: strings.TrimPrefix(lines[0], "# "), sections: map[string][]string{}}
	if len(lines) > 2 && strings.HasPrefix(lines[2], "> ") {
		p.summary = strings.TrimPrefix(lines[2], "> ")
	}
	for block := range strings.SplitSeq("## "+rest, "\n## ") {
		heading, body, _ := strings.Cut(strings.TrimPrefix(block, "## "), "\n")
		p.order = append(p.order, heading)
		for line := range strings.SplitSeq(body, "\n") {
			if !strings.HasPrefix(line, "- ") {
				continue
			}
			m := llmsLinkLine.FindStringSubmatch(line)
			if m == nil {
				t.Fatalf("%s has a line that isn't a link: %q", heading, line)
			}
			p.sections[heading] = append(p.sections[heading], m[2])
		}
	}
	return p
}

// The API's llms.txt is laid out as llmstxt.org says, every link absolute and this install's: its routes and its
// OpenAPI document, the MCP server, and the docs. It's plain text any cache may keep, noindex outside production.
func TestLlmsTxt(t *testing.T) {
	t.Parallel()
	h := New(discard(), testConfig, Edge{})
	rec := get(h, "https://api.example.test/llms.txt", nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		rec.Header().Get("Cache-Control") != "public, max-age=3600" || rec.Header().Get("X-Robots-Tag") != "noindex" {
		t.Fatalf("GET /llms.txt: %d %v", rec.Code, rec.Header())
	}
	p := parseLlms(t, rec.Body.String())
	if p.title != "Harbinger API" || !strings.Contains(p.summary, "platform a business runs on") {
		t.Errorf("title %q, summary %q", p.title, p.summary)
	}
	if want := []string{"API", "MCP server", "Docs", "Optional"}; strings.Join(p.order, ",") != strings.Join(want, ",") {
		t.Errorf("sections %v, want %v", p.order, want)
	}
	for heading, links := range p.sections {
		for _, link := range links {
			u, err := url.Parse(link)
			if err != nil || !u.IsAbs() || !strings.HasSuffix(u.Host, ".example.test") {
				t.Errorf("%s: %s isn't an absolute address of this install's", heading, link)
			}
		}
	}
	for heading, want := range map[string]string{
		"API":        "https://api.example.test/openapi.json",
		"MCP server": "https://mcp.example.test",
		"Docs":       "https://docs.example.test/llms.txt",
	} {
		if !strings.Contains(strings.Join(p.sections[heading], " "), want) {
			t.Errorf("%s doesn't link to %s: %v", heading, want, p.sections[heading])
		}
	}
}

// An install without docs or an MCP server names neither; coming soon, there's no llms.txt, as there's nothing else;
// and the MCP server's host has none of the API's.
func TestLlmsTxtFollowsTheInstall(t *testing.T) {
	t.Parallel()
	bare := New(discard(), config.Config{Env: config.EnvTest, PublicURL: "https://api.example.test",
		Sites: config.Sites{App: "https://app.example.test"}}, Edge{})
	rec := get(bare, "/llms.txt", nil)
	p := parseLlms(t, rec.Body.String())
	if want := []string{"API", "Optional"}; rec.Code != 200 || strings.Join(p.order, ",") != strings.Join(want, ",") ||
		strings.Contains(rec.Body.String(), "docs.") || strings.Contains(rec.Body.String(), "mcp.") {
		t.Errorf("without docs or an MCP server: %d %v\n%s", rec.Code, p.order, rec.Body)
	}
	closed := testConfig
	closed.ComingSoon = true
	if rec := get(New(discard(), closed, Edge{}), "/llms.txt", nil); rec.Code != 404 {
		t.Errorf("coming soon: %d, want 404", rec.Code)
	}
	h := New(discard(), testConfig, Edge{})
	if rec := serve(h, http.MethodGet, "https://mcp.example.test/llms.txt", "", nil); rec.Code != 404 {
		t.Errorf("on the MCP server's host: %d, want 404", rec.Code)
	}
}
