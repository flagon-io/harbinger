// Package mcp is the API's MCP server, on a host of its own (config.MCPPublicURL, https://mcp.useharbinger.com):
// Streamable HTTP, stateless, JSON-RPC over one POST per message. It answers the current revision (Version), where
// every request carries its version, and the one before it (LegacyVersion), whose initialize it answers without
// minting a session. There's no event stream, so nothing is sticky: any machine answers any request. A GET is a
// person in a browser, who gets the landing page (Landing), and the host serves its resource metadata
// (ResourceMetadata).
//
// Every request is refused before its body is read unless it carries no Origin, or one on Origins (DNS rebinding),
// and an app's OAuth access token issued for the MCP server: no token, or any other, is 401 with a challenge naming
// the resource's metadata, which is how a client finds where to authorize.
//
// Its tools are the API's operations that opted in (httpapi.Tool, ToolsFrom), listed to a token holding their
// scopes. A call is served through the API's own router, edge included, as the token's person (Dispatch): the edge's
// answer is the tool's result, a 4xx an error result in the API's error shape. A tool of one of Harbinger's own
// apps (Tool.App) is listed only where the token reaches a workspace with the app on (Reach), and installed apps'
// own tools (AppTool), named <app slug>.<tool name>, are listed the same way and called through the one operation
// that calls them (AppTools, httpapi.AppTools), which sends the call to the app.
package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The protocol versions served: the current revision, and the one before it.
const (
	Version       = "2026-07-28"
	LegacyVersion = "2025-11-25"
)

// Versions are those served, the current first, as an UnsupportedProtocolVersion error lists them.
var Versions = []string{Version, LegacyVersion}

// BasicScopes are what basic use needs, named in a 401's challenge: reading the person and listing their workspaces.
var BasicScopes = []string{scope.UserRead, scope.WorkspacesRead}

// JSON-RPC's error codes, and the MCP specification's. A refusal at the HTTP level (401, 403, 429, 503) carries its
// status as an application-defined code, outside the ranges JSON-RPC and MCP reserve.
const (
	codeParse              = -32700
	codeInvalidRequest     = -32600
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
)

// The _meta keys every request of the current revision carries.
const (
	metaProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo         = "io.modelcontextprotocol/serverInfo"
)

// maxBody is the largest request body read: a JSON-RPC request, never a file.
const maxBody = 1 << 20

// Server is the MCP endpoint.
type Server struct {
	// Origins are the origins a browser's request may come from. A request with any other Origin is 403; one with
	// none, as servers and native apps send, is let through. Empty: our clients aren't web pages.
	Origins []string
	// Authenticate proves the bearer token (auth.Credentials). Nil proves no one.
	Authenticate func(ctx context.Context, secret string) (auth.Principal, error)
	// Limit counts one request against the caller's rate limit, setting its headers on header, and reports whether
	// it's within it. Nil counts nothing.
	Limit func(ctx context.Context, header http.Header) bool
	// ResourceMetadata is the MCP server's resource metadata URL (httpapi.ResourceMetadataURL).
	ResourceMetadata string
	// Tools are the operations that opted in (ToolsFrom), and Dispatch serves a call to one.
	Tools    []Tool
	Dispatch Dispatch
	// AppTools is the operation calling the tools apps add (AppToolsFrom), which a call to one is dispatched to. Nil:
	// none is listed or called.
	AppTools *Tool
	// Reach says what's on where a token reaches: an app's operations are listed only where the app is on, and the
	// tools installed apps add there. Nil: the core's tools alone are listed.
	Reach Reach
}

type request struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Method  string         `json:"method"`
	Params  jsontext.Value `json:"params"`
}

type params struct {
	Name      string                    `json:"name"`
	URI       string                    `json:"uri"`
	Arguments map[string]any            `json:"arguments"`
	Meta      map[string]jsontext.Value `json:"_meta"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitzero"`
}

type response struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id,omitzero"`
	Result  any            `json:"result,omitzero"`
	Error   *rpcError      `json:"error,omitzero"`
}

// call is one request as it's served: its version, its principal and what it asks.
type call struct {
	ctx     context.Context
	version string
	req     request
	params  params
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store") // a person's own data, and refusals about this request
	if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains(s.Origins, origin) {
		refuse(w, http.StatusForbidden, "This origin may not call the MCP server.")
		return
	}
	p, status := s.authenticate(r)
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", s.challenge(r.Header.Get("Authorization") != ""))
		refuse(w, status, "Authorize an app for the MCP server: WWW-Authenticate says where.")
		return
	}
	if status != 0 {
		refuse(w, status, "Something went wrong on our side. Try again in a moment.")
		return
	}
	ctx := auth.WithPrincipal(r.Context(), p)
	if s.Limit != nil && !s.Limit(ctx, w.Header()) {
		refuse(w, http.StatusTooManyRequests, "Too many requests. Try again in a moment: Retry-After says when.")
		return
	}
	c, status, e := read(ctx, r)
	switch {
	case e != nil:
		write(w, status, response{JSONRPC: "2.0", ID: c.req.ID, Error: e})
	case c.req.ID == nil: // a notification: nothing to answer
		w.WriteHeader(http.StatusAccepted)
	default:
		status, res := s.serve(c)
		if status == http.StatusForbidden { // a tool call without the scopes it needs: the spec's step-up challenge
			w.Header().Set("WWW-Authenticate", res.challenge) // the edge's, naming this resource's metadata
		}
		write(w, status, res.response)
	}
}

// authenticate returns the principal r's token proves, or the status refusing it: 401 for no token, one that proves
// no one, or one that isn't an OAuth access token for the MCP server (a session, a personal access token, a token for
// the REST API); 503 when it can't be told.
func (s *Server) authenticate(r *http.Request) (auth.Principal, int) {
	scheme, secret, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	secret = strings.TrimSpace(secret)
	if !strings.EqualFold(scheme, "Bearer") || secret == "" || s.Authenticate == nil {
		return auth.Principal{}, http.StatusUnauthorized
	}
	p, err := s.Authenticate(r.Context(), secret)
	switch {
	case errors.Is(err, auth.ErrNoCredential):
		return auth.Principal{}, http.StatusUnauthorized
	case err != nil:
		return auth.Principal{}, http.StatusServiceUnavailable
	case p.Kind != credential.OAuthAccessToken || p.Resource != auth.ResourceMCP:
		return auth.Principal{}, http.StatusUnauthorized
	}
	return p, 0
}

// challenge is a 401's WWW-Authenticate: where the resource's metadata is, and the scopes basic use needs; with
// error="invalid_token" when the request sent a token that won't do here.
func (s *Server) challenge(sentToken bool) string {
	return httpapi.Challenge(s.ResourceMetadata, sentToken) + `, scope="` + strings.Join(BasicScopes, " ") + `"`
}

// read reads and checks the request: one JSON-RPC message, of a version served, its headers matching its body.
func read(ctx context.Context, r *http.Request) (call, int, *rpcError) {
	c := call{ctx: ctx}
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBody))
	if err != nil || json.Unmarshal(body, &c.req) != nil {
		c.req.ID = nil
		return c, http.StatusBadRequest, &rpcError{Code: codeParse, Message: "The body isn't one JSON-RPC message."}
	}
	if c.req.JSONRPC != "2.0" || c.req.Method == "" || string(c.req.ID) == "null" {
		return c, http.StatusBadRequest, &rpcError{Code: codeInvalidRequest,
			Message: "A request has jsonrpc \"2.0\", a method, and an id that isn't null."}
	}
	if len(c.req.Params) > 0 && json.Unmarshal(c.req.Params, &c.params) != nil {
		return c, http.StatusBadRequest, &rpcError{Code: codeInvalidParams, Message: "params isn't an object."}
	}
	if c.req.ID == nil {
		return c, 0, nil // a notification: this revision defines no headers for one
	}
	header := r.Header.Get("MCP-Protocol-Version")
	c.version = header
	if header == "" && c.req.Method == "initialize" { // the earlier revision's handshake, sent before any header
		c.version = LegacyVersion
	}
	if c.version == "" {
		return c, http.StatusBadRequest, mismatch("MCP-Protocol-Version is required.")
	}
	if !slices.Contains(Versions, c.version) {
		return c, http.StatusBadRequest, &rpcError{Code: codeUnsupportedVersion, Message: "Unsupported protocol version",
			Data: map[string]any{"supported": Versions, "requested": c.version}}
	}
	var meta string
	_ = json.Unmarshal(c.params.Meta[metaProtocolVersion], &meta)
	if meta != "" && header != "" && meta != header {
		return c, http.StatusBadRequest, mismatch("MCP-Protocol-Version doesn't match the body's protocol version.")
	}
	modern := c.version == Version
	if modern && (meta == "" || c.params.Meta[metaClientCapabilities] == nil) {
		return c, http.StatusBadRequest, &rpcError{Code: codeInvalidParams,
			Message: "_meta needs " + metaProtocolVersion + " and " + metaClientCapabilities + "."}
	}
	// The earlier revision has no Mcp-Method or Mcp-Name: checked there only when sent.
	if _, sent := r.Header["Mcp-Method"]; (modern || sent) && r.Header.Get("Mcp-Method") != c.req.Method {
		return c, http.StatusBadRequest, mismatch("Mcp-Method doesn't match the body's method.")
	}
	if want, named := nameOf(c); named {
		if _, sent := r.Header["Mcp-Name"]; modern || sent {
			if got, ok := decodeHeader(r.Header.Get("Mcp-Name")); !ok || got != want {
				return c, http.StatusBadRequest, mismatch("Mcp-Name doesn't match the body's name.")
			}
		}
	}
	return c, 0, nil
}

// nameOf is what Mcp-Name mirrors for c's method, and whether it mirrors anything.
func nameOf(c call) (string, bool) {
	switch c.req.Method {
	case "tools/call", "prompts/get":
		return c.params.Name, true
	case "resources/read":
		return c.params.URI, true
	}
	return "", false
}

// decodeHeader decodes a mirrored header's value: as it is, or, in the =?base64?…?= form, its Base64.
func decodeHeader(v string) (string, bool) {
	inner, ok := strings.CutPrefix(v, "=?base64?")
	if !ok {
		return v, v != ""
	}
	inner, ok = strings.CutSuffix(inner, "?=")
	b, err := base64.StdEncoding.DecodeString(inner)
	return string(b), ok && err == nil
}

func mismatch(msg string) *rpcError { return &rpcError{Code: codeHeaderMismatch, Message: msg} }

// answer is a response, and the challenge of a tool call refused for its scopes.
type answer struct {
	response
	challenge string
}

// serve answers c's method, with its HTTP status.
func (s *Server) serve(c call) (int, answer) {
	res := answer{JSONRPC: "2.0", ID: c.req.ID}
	var result map[string]any
	switch {
	case c.req.Method == "server/discover":
		result = map[string]any{"supportedVersions": Versions, "capabilities": capabilities(),
			"instructions": instructions}
	case c.req.Method == "initialize" && c.version == LegacyVersion:
		result = map[string]any{"protocolVersion": LegacyVersion, "capabilities": capabilities(),
			"serverInfo": serverInfo(), "instructions": instructions}
	case c.req.Method == "ping":
		result = map[string]any{}
	case c.req.Method == "tools/list":
		result = map[string]any{"tools": s.listed(c)}
	case c.req.Method == "tools/call":
		var status int
		if result, status = s.call(c, &res); result == nil {
			return status, res
		}
	default:
		res.Error = &rpcError{Code: codeMethodNotFound, Message: "Method not found: " + c.req.Method + "."}
		return http.StatusNotFound, res
	}
	if c.version == Version {
		result["resultType"] = "complete"
		result["_meta"] = map[string]any{metaServerInfo: serverInfo()}
	}
	res.Result = result
	return http.StatusOK, res
}

// listed are the tools c's token holds the scopes for, as c's version shows them, by name: the core's, an app's
// operations where the app is on in a workspace the token reaches, and the tools installed apps add there. When what's
// on can't be told, the core's alone: a list is never longer than what the token reaches.
func (s *Server) listed(c call) []any {
	p, _ := auth.PrincipalFrom(c.ctx)
	var reached Reached
	if s.Reach != nil {
		var err error
		if reached, err = s.Reach(c.ctx, p); err != nil {
			slog.ErrorContext(c.ctx, "finding the apps a token reaches", "error", err.Error())
			reached = Reached{}
		}
	}
	var tools []Tool
	for _, t := range s.Tools {
		if t.App == "" || slices.Contains(reached.Apps, t.App) {
			tools = append(tools, t)
		}
	}
	if s.AppTools != nil {
		for _, a := range reached.Tools {
			tools = append(tools, appTool(a, *s.AppTools))
		}
	}
	slices.SortFunc(tools, func(a, b Tool) int { return strings.Compare(a.Name, b.Name) })
	out := []any{}
	for _, t := range tools {
		if !slices.ContainsFunc(t.Scopes, func(name string) bool { return !p.Has(name) }) {
			out = append(out, t.listed(c.version))
		}
	}
	return out
}

// call serves a tools/call through the API's router, edge included, as c's principal, and returns its result; or
// nil, with res's error and its status: an unknown tool, or one the token lacks the scopes for, which is 403 with
// the edge's challenge. Every tool can be called, listed or not, so a missing scope is said, never hidden.
func (s *Server) call(c call, res *answer) (map[string]any, int) {
	i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == c.params.Name })
	app := i < 0 && s.AppTools != nil && strings.Contains(c.params.Name, ".")
	if (i < 0 && !app) || s.Dispatch == nil {
		res.Error = &rpcError{Code: codeInvalidParams, Message: "There's no tool named " + c.params.Name + "."}
		return nil, http.StatusOK
	}
	var (
		r   *http.Request
		err error
	)
	if app {
		r, err = s.appToolRequest(c)
	} else {
		r, err = s.Tools[i].request(c.ctx, c.params.Arguments)
	}
	if err != nil {
		b, _ := json.Marshal(httpapi.Error{Message: err.Error() + "."})
		return errorResult(string(b)), 0
	}
	p, _ := auth.PrincipalFrom(c.ctx)
	out := s.Dispatch(c.ctx, p, c.params.Name, r)
	if challenge := out.Header.Get("WWW-Authenticate"); out.Status == http.StatusForbidden &&
		strings.Contains(challenge, `error="insufficient_scope"`) {
		var e httpapi.Error
		_ = json.Unmarshal(out.Body, &e)
		res.Error, res.challenge = &rpcError{Code: http.StatusForbidden, Message: e.Message}, challenge
		return nil, http.StatusForbidden
	}
	if app {
		return appToolResult(c.version, out), 0
	}
	return result(c.version, out), 0
}

// appToolRequest is the request calling an app's tool, c's, through the operation calling apps' tools: in the
// workspace its arguments name, with the rest of them as the tool's own.
func (s *Server) appToolRequest(c call) (*http.Request, error) {
	workspace, _ := c.params.Arguments[WorkspaceArgument].(string)
	if workspace == "" {
		return nil, fmt.Errorf("%s needs %s: the workspace to call it in", c.params.Name, WorkspaceArgument)
	}
	args := map[string]any{}
	for name, value := range c.params.Arguments {
		if name != WorkspaceArgument {
			args[name] = value
		}
	}
	return s.AppTools.request(c.ctx, map[string]any{WorkspaceArgument: workspace,
		"body": map[string]any{"tool": c.params.Name, "arguments": args}})
}

const instructions = "Harbinger's tools act as the person who authorized you, in the workspaces they chose, with " +
	"the scopes they granted. Workspaces are addressed by their IDs: list them first."

func capabilities() map[string]any { return map[string]any{"tools": map[string]any{}} }

func serverInfo() map[string]any {
	return map[string]any{"name": "harbinger", "title": "Harbinger", "version": httpapi.Version}
}

// refuse writes a refusal at the HTTP level: a JSON-RPC error without an id, its code the status.
func refuse(w http.ResponseWriter, status int, msg string) {
	write(w, status, response{JSONRPC: "2.0", Error: &rpcError{Code: status, Message: msg}})
}

func write(w http.ResponseWriter, status int, res response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, res, json.Deterministic(true))
}
