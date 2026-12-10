package httpapi

import (
	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
)

// ToolExtension marks an operation that's also an MCP tool (true), or one decided not to be (false), in the OpenAPI
// document as on the operation.
const ToolExtension = "x-mcp-tool"

// AppToolsExtension marks the operation that calls an installed app's own tools (AppTools): the MCP server serves the
// apps' tools through it.
const AppToolsExtension = "x-mcp-app-tools"

// Tool is the Extensions of an operation that's also a tool on the MCP server (internal/mcp): its name the operation's
// ID, its title and description the operation's, its input the operation's parameters and body. A tool call is served
// through the API's own router, edge included, as the app's person: the same checks, the same answers.
//
// Only an operation an app's OAuth access token may call can be one (auth.User): never one for sessions alone
// (auth.SessionOnly), nor one asking for a recent sign-in (RecentSignIn), nor a hidden one. The API refuses to start
// otherwise.
func Tool() map[string]any { return map[string]any{ToolExtension: true} }

// IsTool reports whether op is a tool (Tool).
func IsTool(op *huma.Operation) bool {
	is, _ := op.Extensions[ToolExtension].(bool)
	return is
}

// NotTool is the Extensions of an operation an app's OAuth access token may call that's decided not to be a tool,
// and why: every such operation is a tool or says it isn't (cmd/harbinger's TestEveryOperationDecidesTool), so a new
// one can't skip the decision. The reason is for whoever reads the code: an operation that changes who may reach a
// workspace, or moves everything it holds, stays a person's to do in the product, and a changes feed keeps a copy in
// step, which isn't a question anyone asks. Merged with others (App's) as Tool is.
func NotTool(why string) map[string]any {
	if why == "" {
		panic("httpapi: NotTool needs the reason an operation isn't a tool")
	}
	return map[string]any{ToolExtension: false}
}

// ChangesFeed is why a changes feed isn't a tool (NotTool): it keeps an offline copy in step, which isn't a question
// a person or an agent asks.
const ChangesFeed = "a changes feed keeps an offline copy in step: not a question anyone asks"

// Decided reports whether op says whether it's a tool: Tool, NotTool or AppTools.
func Decided(op *huma.Operation) bool {
	_, ok := op.Extensions[ToolExtension].(bool)
	return ok
}

// AppTools is the Extensions of the operation that calls the tools an installed app adds, its manifest's
// (docs/engineering/apps.md#tools-apps-add): the MCP server lists those tools itself, and serves a call to one
// through this operation, edge included. It isn't a tool of its own, and needs Security: auth.User(...).
func AppTools() map[string]any { return map[string]any{ToolExtension: false, AppToolsExtension: true} }

// IsAppTools reports whether op calls the tools apps add (AppTools).
func IsAppTools(op *huma.Operation) bool {
	is, _ := op.Extensions[AppToolsExtension].(bool)
	return is
}

// recentSignIn marks, in an operation's Metadata, that it asks for a recent sign-in (RecentSignIn).
const recentSignIn = "recentSignIn"

// requireTool refuses a tool an app's OAuth access token can't call, or that asks for a recent sign-in, or that
// isn't documented: the API doesn't start.
func requireTool(_ *huma.OpenAPI, op *huma.Operation) {
	if !IsTool(op) && !IsAppTools(op) {
		return
	}
	if asks, _ := op.Metadata[recentSignIn].(bool); asks {
		panic("httpapi: operation " + op.OperationID + " asks for a recent sign-in: it can't be a tool")
	}
	if op.Hidden || !auth.Required(op.Security).Takes(credential.OAuthAccessToken) {
		panic("httpapi: operation " + op.OperationID + " is a tool: it needs Security: auth.User(...), and to be " +
			"in the document")
	}
}
