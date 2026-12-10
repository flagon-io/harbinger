package httpapi

import (
	"maps"
	"net/http"
	"regexp"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
)

// The assistant's actions (docs/engineering/assistant.md#actions): the assistant calls the API's own operations for
// the person asking, as them, through the same edge. Which it may call follows from what's declared already
// (ForAssistant), so every operation a service adds is the assistant's the moment it's registered, with no code of the
// assistant's for it. Two extensions say more, where an operation has it to say: the app's page showing what it
// answers (AppPage), and that it tells a member what needs them (Briefing).

// The extensions, in the OpenAPI document as on the operation.
const (
	PageExtension     = "x-app-page"
	BriefingExtension = "x-briefing"
)

// ForAssistant reports whether the assistant may call op for a person: what an app's OAuth access token may do as them
// (auth.User), in a workspace, in the document, and asking nothing the assistant can't give (a recent sign-in, an
// operator's session or confirmation). The edge holds a call to the person's membership and role, as any request.
func ForAssistant(op *huma.Operation) bool {
	if op.Hidden || Gated(op) || NeedsConfirmation(op) || !strings.Contains(op.Path, "{"+WorkspaceParam+"}") {
		return false
	}
	if asks, _ := op.Metadata[recentSignIn].(bool); asks {
		return false
	}
	return auth.Required(op.Security).Takes(credential.OAuthAccessToken)
}

// AppPage is the Extensions of an operation answering about a record, or a list, that the app shows on a page: path is
// that page's, after the workspace's slug, with the operation's path parameters in braces ("settings/webhooks/
// {webhookId}"), or "{id}" for the ID in what it answers. The assistant links every answer about it there.
func AppPage(path string) map[string]any { return map[string]any{PageExtension: path} }

// AppPageOf is op's page (AppPage), or "" for none.
func AppPageOf(op *huma.Operation) string {
	p, _ := op.Extensions[PageExtension].(string)
	return p
}

// Briefing is the Extensions of a read that tells a member what needs them, or what changed, in the workspace: open
// invitations, requests waiting for approval, failing connections. The assistant's briefing ("what's up") reads every
// one the person may, so an app adds to it by marking its own.
func Briefing() map[string]any { return map[string]any{BriefingExtension: true} }

// IsBriefing reports whether op is part of the briefing (Briefing).
func IsBriefing(op *huma.Operation) bool {
	is, _ := op.Extensions[BriefingExtension].(bool)
	return is
}

// Extensions joins operations' extensions: Extensions(Tool(), AppPage("members")).
func Extensions(each ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, m := range each {
		maps.Copy(out, m)
	}
	return out
}

// pageParam is a page path's parameter: {webhookId}, or {id}.
var pageParam = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)

// requireAssistant refuses a page or a briefing the assistant couldn't use: the API doesn't start. A page belongs to
// an operation the assistant may call, names only its path parameters or {id}, and is a path after the workspace's
// slug; a briefing is such a read, needing no more than the workspace to be called.
func requireAssistant(_ *huma.OpenAPI, op *huma.Operation) {
	if page := AppPageOf(op); page != "" {
		if !ForAssistant(op) {
			panic("httpapi: operation " + op.OperationID + " has a page, but the assistant can't call it (ForAssistant)")
		}
		if strings.HasPrefix(page, "/") || strings.Contains(page, "://") {
			panic("httpapi: operation " + op.OperationID + "'s page is a path after the workspace's slug, not " + page)
		}
		for _, m := range pageParam.FindAllStringSubmatch(page, -1) {
			if m[1] != "id" && !strings.Contains(op.Path, "{"+m[1]+"}") {
				panic("httpapi: operation " + op.OperationID + "'s page names {" + m[1] + "}, which isn't in its path")
			}
		}
	}
	if !IsBriefing(op) {
		return
	}
	if op.Method != http.MethodGet || !ForAssistant(op) {
		panic("httpapi: operation " + op.OperationID + " is in the briefing: it needs to be a read the assistant " +
			"may call (ForAssistant)")
	}
	for _, p := range op.Parameters {
		if p.Required && p.Name != WorkspaceParam {
			panic("httpapi: operation " + op.OperationID + " is in the briefing: it can't need " + p.Name)
		}
	}
}
