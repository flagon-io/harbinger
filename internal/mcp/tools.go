package mcp

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
)

// Tool is an operation that opted in as a tool (httpapi.Tool), as the MCP server lists and calls it; or a tool an
// installed app adds (AppTool), which the server lists as one and calls through the operation that calls apps' tools.
type Tool struct {
	Name, Title, Description  string
	InputSchema, OutputSchema map[string]any
	Annotations               map[string]any
	// Scopes are those an OAuth access token needs to call it: it's listed only to a token holding them all.
	Scopes []string
	// App is the app it's part of, by slug: for an operation, its httpapi.App, one of Harbinger's own apps, and empty
	// for the core's, which every workspace has; for a tool an app adds, that app's. An app's tools are listed only
	// where it's on in a workspace the token reaches (Reach).
	App string

	method, path, contentType string
	params                    map[string]param // by argument name
	op                        *huma.Operation
	reg                       huma.Registry
}

// Method is the HTTP method of the tool's operation.
func (t Tool) Method() string { return t.method }

// Operation is the operation the tool calls.
func (t Tool) Operation() *huma.Operation { return t.op }

// Request builds the operation's request from a call's arguments, or says what's wrong with them: an argument it
// doesn't take, a path's argument missing, or a body that doesn't match the operation's schema.
func (t Tool) Request(ctx context.Context, args map[string]any) (*http.Request, error) {
	if err := t.checkBody(args["body"]); err != nil {
		return nil, err
	}
	return t.request(ctx, args)
}

// checkBody checks a body against its operation's schema, as the API will: what's wrong is said before anything is
// asked of anyone.
func (t Tool) checkBody(body any) error {
	if t.op == nil || t.op.RequestBody == nil || body == nil {
		return nil
	}
	mt := t.op.RequestBody.Content[t.contentType]
	if mt == nil || mt.Schema == nil {
		return nil
	}
	// Through JSON, so the value is as the API reads it: numbers as float64, objects as maps.
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("%s's body isn't JSON", t.Name)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("%s's body isn't JSON", t.Name)
	}
	res := &huma.ValidateResult{}
	huma.Validate(t.reg, mt.Schema, huma.NewPathBuffer([]byte("body"), 0), huma.ModeWriteToServer, v, res)
	if len(res.Errors) == 0 {
		return nil
	}
	msgs := make([]string, 0, len(res.Errors))
	for _, e := range res.Errors {
		msgs = append(msgs, e.Error())
	}
	return fmt.Errorf("%s's body: %s", t.Name, strings.Join(msgs, "; "))
}

// param is where an argument goes in the operation's request: a path or query parameter's name, or the body.
type param struct{ in, name string }

// Dispatch serves a tool's request through the API's router as p, and returns the response.
type Dispatch func(ctx context.Context, p auth.Principal, tool string, r *http.Request) Response

// Response is an operation's answer to a tool's request.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// ToolsFrom derives the tools from the document's operations that opted in, by name: each tool's fields from its
// operation's, its arguments its path parameters, its query parameters and its body, as body.
func ToolsFrom(doc *huma.OpenAPI) []Tool { return OperationsFrom(doc, httpapi.IsTool) }

// OperationsFrom derives a tool, as ToolsFrom does, from each of the document's operations keep keeps: the
// assistant's actions are those httpapi.ForAssistant keeps.
func OperationsFrom(doc *huma.OpenAPI, keep func(*huma.Operation) bool) []Tool {
	var tools []Tool
	for path, item := range doc.Paths {
		for method, op := range map[string]*huma.Operation{http.MethodGet: item.Get, http.MethodPost: item.Post,
			http.MethodPut: item.Put, http.MethodPatch: item.Patch, http.MethodDelete: item.Delete} {
			if op != nil && keep(op) {
				tools = append(tools, tool(doc.Components.Schemas, method, path, op))
			}
		}
	}
	slices.SortFunc(tools, func(a, b Tool) int { return strings.Compare(a.Name, b.Name) })
	return tools
}

// AppToolsFrom is the document's operation that calls the tools apps add (httpapi.AppTools), as a tool: what a call
// to one of them is served through. False when the document has none.
func AppToolsFrom(doc *huma.OpenAPI) (Tool, bool) {
	for path, item := range doc.Paths {
		if item.Post != nil && httpapi.IsAppTools(item.Post) {
			return tool(doc.Components.Schemas, http.MethodPost, path, item.Post), true
		}
	}
	return Tool{}, false
}

func tool(reg huma.Registry, method, path string, op *huma.Operation) Tool {
	t := Tool{Name: op.OperationID, Title: op.Summary, Description: op.Description, method: method, path: path,
		op: op, reg: reg,
		App:    httpapi.AppOf(op),
		params: map[string]param{}, Scopes: auth.Required(op.Security).Scopes[credential.OAuthAccessToken],
		Annotations: map[string]any{
			"readOnlyHint":    method == http.MethodGet,
			"idempotentHint":  method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete,
			"destructiveHint": method == http.MethodDelete,
			"openWorldHint":   false,
		}}
	properties, required := map[string]any{}, []string{}
	for _, p := range op.Parameters {
		if p.In != "path" && p.In != "query" {
			continue
		}
		arg := snake(p.Name)
		s := inline(reg, p.Schema)
		if _, ok := s["description"]; !ok && p.Description != "" {
			s["description"] = p.Description
		}
		properties[arg], t.params[arg] = s, param{in: p.In, name: p.Name}
		if p.Required || p.In == "path" {
			required = append(required, arg)
		}
	}
	// A path parameter the operation's input doesn't declare (the edge reads the workspace's itself) is still the
	// request's: a string argument like any other.
	for _, m := range pathParam.FindAllStringSubmatch(path, -1) {
		arg := snake(m[1])
		if _, ok := t.params[arg]; !ok {
			properties[arg] = map[string]any{"type": "string"}
			t.params[arg] = param{in: "path", name: m[1]}
			required = append(required, arg)
		}
	}
	if op.RequestBody != nil {
		for ct, mt := range op.RequestBody.Content {
			t.contentType = ct
			properties["body"], t.params["body"] = inline(reg, mt.Schema), param{in: "body"}
		}
		if op.RequestBody.Required {
			required = append(required, "body")
		}
	}
	slices.Sort(required)
	t.InputSchema = map[string]any{"type": "object", "properties": properties, "required": required,
		"additionalProperties": false}
	for _, status := range []string{"200", "201"} {
		if res, ok := op.Responses[status]; ok && res.Content["application/json"] != nil {
			t.OutputSchema = inline(reg, res.Content["application/json"].Schema)
			break
		}
	}
	return t
}

// inline is s as JSON, every $ref to the document's schemas replaced by the schema, so a tool's schema stands alone.
func inline(reg huma.Registry, s *huma.Schema) map[string]any {
	if m, ok := resolve(reg, asJSON(s), 0).(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// resolve replaces each {"$ref": …} in v by the schema it names, to a depth: a type containing itself ends in {}.
func resolve(reg huma.Registry, v any, depth int) any {
	switch x := v.(type) {
	case map[string]any:
		if ref, ok := x["$ref"].(string); ok {
			s := reg.SchemaFromRef(ref)
			if s == nil || depth >= 8 {
				return map[string]any{}
			}
			return resolve(reg, asJSON(s), depth+1)
		}
		for k, sub := range x {
			x[k] = resolve(reg, sub, depth)
		}
	case []any:
		for i, sub := range x {
			x[i] = resolve(reg, sub, depth)
		}
	}
	return v
}

func asJSON(s *huma.Schema) any {
	var v any
	if b, err := json.Marshal(s); err == nil && s != nil {
		_ = json.Unmarshal(b, &v)
	}
	return v
}

var (
	upper     = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	pathParam = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)
)

// snake is a parameter's name as an argument's: workspaceId is workspace_id.
func snake(name string) string { return strings.ToLower(upper.ReplaceAllString(name, "${1}_${2}")) }

// listed is t as tools/list shows it in version: 2025-11-25's output schema is an object's alone.
func (t Tool) listed(version string) map[string]any {
	m := map[string]any{"name": t.Name, "title": t.Title, "description": t.Description,
		"inputSchema": t.InputSchema, "annotations": t.Annotations}
	if t.OutputSchema != nil && (version == Version || t.OutputSchema["type"] == "object") {
		m["outputSchema"] = t.OutputSchema
	}
	return m
}

// request builds the operation's request from a call's arguments, or says what's wrong with them.
func (t Tool) request(ctx context.Context, args map[string]any) (*http.Request, error) {
	path, query, body := t.path, url.Values{}, []byte(nil)
	for arg, value := range args {
		p, ok := t.params[arg]
		switch {
		case !ok:
			return nil, fmt.Errorf("%s takes no argument %s", t.Name, arg)
		case p.in == "body":
			body, _ = json.Marshal(value)
		case p.in == "path":
			path = strings.ReplaceAll(path, "{"+p.name+"}", url.PathEscape(text(value)))
		default:
			query.Set(p.name, text(value))
		}
	}
	if strings.Contains(path, "{") {
		return nil, fmt.Errorf("%s needs each of its path's arguments", t.Name)
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	r, err := http.NewRequestWithContext(ctx, t.method, path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Accept", "application/json")
	if body != nil {
		r.Header.Set("Content-Type", t.contentType)
	}
	return r, nil
}

// text is an argument as a parameter's value: a list comma-separated, as the API's lists are.
func text(v any) string {
	if list, ok := v.([]any); ok {
		parts := make([]string, len(list))
		for i, item := range list {
			parts[i] = text(item)
		}
		return strings.Join(parts, ",")
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

var nextLink = regexp.MustCompile(`<([^>]*)>;\s*rel="next"`)

// result is a tool call's result from the operation's response, in version: its body as structuredContent and as
// text, or, for a 4xx, our error shape as an error result; for a 5xx, only that something went wrong. A list with
// more says how to ask for the next page.
func result(version string, res Response) map[string]any {
	if res.Status >= http.StatusInternalServerError {
		return errorResult(`{"message":"Something went wrong on our side. Try again in a moment."}`)
	}
	if res.Status >= http.StatusBadRequest {
		return errorResult(strings.TrimSpace(string(res.Body)))
	}
	body := bytes.TrimSpace(res.Body)
	if len(body) == 0 {
		body = []byte("null")
	}
	content := []any{map[string]any{"type": "text", "text": string(body)}}
	if m := nextLink.FindStringSubmatch(res.Header.Get("Link")); m != nil {
		if u, err := url.Parse(m[1]); err == nil && u.Query().Get("cursor") != "" {
			content = append(content, map[string]any{"type": "text",
				"text": "There are more: call again with the same arguments and cursor " + u.Query().Get("cursor") + "."})
		}
	}
	out := map[string]any{"content": content, "isError": false}
	var structured any
	_ = json.Unmarshal(body, &structured)
	if _, isObject := structured.(map[string]any); version == Version || isObject {
		out["structuredContent"] = structured
	}
	return out
}

func errorResult(text string) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": true}
}

// Reach says what's on in the workspaces a principal reaches: those of its person's its grant does. tools/list shows
// an app's operations only where the app is on, and the tools installed apps add there.
type Reach func(ctx context.Context, p auth.Principal) (Reached, error)

// Reached is what's on where a principal reaches: Harbinger's own apps, by slug, foundation apps included, and the
// tools installed apps add, each as the version installed has it.
type Reached struct {
	Apps  []string
	Tools []AppTool
}

// AppTool is a tool an installed app adds, from its manifest (docs/engineering/apps.md#tools-apps-add).
type AppTool struct {
	// App is the app's slug, and AppName its name. The tool is named <App>.<Name>.
	App, AppName string
	// Name, Description, InputSchema and Scopes are the manifest's: Scopes those a token needs to call it, beyond
	// the scopes of the operation calling apps' tools.
	Name, Description string
	InputSchema       map[string]any
	Scopes            []string
}

// WorkspaceArgument is the argument every tool an app adds takes beside its own: the workspace it's called in, by
// ID. An app's tool may not take an argument of that name (internal/manifest).
const WorkspaceArgument = "workspace_id"

// appTool is a as the MCP server lists it, called through caller, the operation calling apps' tools: named by the
// app's slug and the tool's name, its input the manifest's with the workspace added, its scopes caller's and the
// manifest's. It runs on the app's servers, so nothing vouches for it: not read-only, maybe destructive, and reaching
// beyond Harbinger.
func appTool(a AppTool, caller Tool) Tool {
	input := map[string]any{"type": "object"}
	maps.Copy(input, a.InputSchema)
	properties := map[string]any{}
	if p, ok := input["properties"].(map[string]any); ok {
		maps.Copy(properties, p)
	}
	properties[WorkspaceArgument] = map[string]any{"type": "string",
		"description": "The workspace to call it in, by ID: one the app is installed on."}
	input["properties"] = properties
	required := []any{WorkspaceArgument}
	if r, ok := input["required"].([]any); ok {
		for _, name := range r {
			if name != WorkspaceArgument {
				required = append(required, name)
			}
		}
	}
	input["required"] = required
	scopes := slices.Clone(caller.Scopes)
	for _, s := range a.Scopes {
		if !slices.Contains(scopes, s) {
			scopes = append(scopes, s)
		}
	}
	return Tool{Name: a.App + "." + a.Name, Title: a.AppName + ": " + a.Name, Description: a.Description,
		InputSchema: input, Scopes: scopes, App: a.App, Annotations: map[string]any{
			"readOnlyHint": false, "idempotentHint": false, "destructiveHint": true, "openWorldHint": true}}
}

// appToolCall is what the operation calling apps' tools answers (services/apps' ToolCall): whether the app's tool
// failed, and its result or what went wrong.
type appToolCall struct {
	IsError bool           `json:"is_error"`
	Result  jsontext.Value `json:"result"`
	Message string         `json:"message"`
}

// appToolResult is a tool call's result from the operation calling apps' tools, in version: the app's result as a
// tool's result, or its failure as an error result in the API's error shape. A refusal of the call itself is the
// operation's, as for any tool.
func appToolResult(version string, res Response) map[string]any {
	var out appToolCall
	if res.Status != http.StatusOK || json.Unmarshal(res.Body, &out) != nil {
		return result(version, res)
	}
	if out.IsError {
		b, _ := json.Marshal(httpapi.Error{Message: out.Message})
		return errorResult(string(b))
	}
	return result(version, Response{Status: http.StatusOK, Header: http.Header{}, Body: out.Result})
}
