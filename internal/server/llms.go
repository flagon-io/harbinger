package server

import (
	"net/http"
	"strings"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/httpapi"
)

// LlmsPath is where the API serves its guide for agents (llmstxt.org).
const LlmsPath = "/llms.txt"

// llmsLink is one entry of an llms.txt section: `- [name](url): notes`.
type llmsLink struct{ name, url, notes string }

// llmsSection is an H2 section of an llms.txt: its heading, a line on what it covers, and its links.
type llmsSection struct {
	title, summary string
	links          []llmsLink
}

// llmsTxt is the API's llms.txt, as llmstxt.org lays one out: an H1 naming it, a blockquote summing it up, detail,
// then H2 sections of links, the last, Optional, what an agent short of context can skip. Every link is absolute,
// this install's, so the file read alone leads somewhere: the API's routes and its OpenAPI document, the MCP server
// where the install runs one, and the docs where it has them.
func llmsTxt(cfg config.Config) string {
	api := strings.TrimSuffix(cfg.PublicURL, "/")
	sections := []llmsSection{{
		title:   "API",
		summary: "What the API has, read from the running API.",
		links: []llmsLink{
			{"Routes", api + "/", "Every route a caller can GET, by name, as JSON: start here."},
			{"OpenAPI document", api + httpapi.OpenAPIPath + ".json",
				"Every operation: its parameters, its responses, its examples and the scopes it needs."},
		},
	}}
	if cfg.MCPPublicURL != "" {
		mcp := llmsSection{title: "MCP server", summary: "For an agent that speaks the Model Context Protocol.",
			links: []llmsLink{{"MCP server", cfg.MCPPublicURL,
				"Streamable HTTP, POST to this address, as the person who connected it; a browser gets a page " +
					"listing its tools."}}}
		if docs := cfg.Sites.DocsURL("/api/mcp.md"); docs != "" {
			mcp.links = append(mcp.links, llmsLink{"Connect an MCP client", docs,
				"How to connect, how it signs in, and what it can do."})
		}
		sections = append(sections, mcp)
	}
	if cfg.Sites.Docs != "" {
		sections = append(sections, llmsSection{title: "Docs", summary: "How to use the API, as markdown.",
			links: []llmsLink{
				{"The API", cfg.Sites.DocsURL("/api.md"), "Calling it, signing in, tokens, errors and versions."},
				{"API reference", cfg.Sites.ReferenceURL(), "The OpenAPI document, rendered as pages."},
				{"Docs index", cfg.Sites.DocsURL("/llms.txt"), "Every page of the docs, by section, as markdown."},
			}})
	}
	sections = append(sections, llmsSection{title: "Optional", links: []llmsLink{
		{"OpenAPI document, as YAML", api + httpapi.OpenAPIPath + ".yaml", "The same document."},
		{"Authorization server metadata", api + "/.well-known/oauth-authorization-server",
			"Where an app sends a person to authorize it, and where it gets its tokens (RFC 8414)."},
	}})

	var b strings.Builder
	b.WriteString("# Harbinger API\n\n")
	b.WriteString("> The API of Harbinger, the platform a business runs on: everything Harbinger does, over HTTPS, " +
		"in JSON.\n\n")
	b.WriteString("Every response is bare JSON, with snake_case fields, times in UTC (RFC 3339) and IDs as TypeIDs " +
		"(`user_01kc54x3swfmn9p7jcbnq7z2mv`); " +
		"every error is `{\"message\": …, \"errors\": {field: [...]}}`. A workspace's routes are under " +
		"`/workspaces/{workspaceId}`, and another workspace's resource is 404.\n\n")
	b.WriteString("Send a token as `Authorization: Bearer <token>`: a personal access token (`hbp_`), a workspace " +
		"access token (`hbw_`) or an app's OAuth access token (`hba_`). Pin a version with the `Api-Version` " +
		"header, by its date.\n")
	for _, s := range sections {
		b.WriteString("\n## " + s.title + "\n\n")
		if s.summary != "" {
			b.WriteString(s.summary + "\n\n")
		}
		for _, l := range s.links {
			b.WriteString("- [" + l.name + "](" + l.url + ")")
			if l.notes != "" {
				b.WriteString(": " + l.notes)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// registerLlms serves the API's llms.txt: the same for every caller, so any cache may keep it for an hour.
func registerLlms(mux *http.ServeMux, cfg config.Config) {
	body := []byte(llmsTxt(cfg))
	mux.HandleFunc("GET "+LlmsPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(body)
	})
}
