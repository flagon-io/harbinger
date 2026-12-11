package apps

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/signing"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
)

// toolApps stand in for apps' servers: each URL answers as it's told, and every request is kept.
type toolApps struct {
	mu       sync.Mutex
	answers  map[string]func() (*fetch.Response, error)
	received []toolReceived
}

type toolReceived struct {
	url    string
	header http.Header
	body   []byte
}

func (a *toolApps) answer(url string, f func() (*fetch.Response, error)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.answers == nil {
		a.answers = map[string]func() (*fetch.Response, error){}
	}
	a.answers[url] = f
}

func (a *toolApps) last() toolReceived {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.received) == 0 {
		return toolReceived{}
	}
	return a.received[len(a.received)-1]
}

// Post implements Poster.
func (a *toolApps) Post(_ context.Context, url string, header http.Header, body []byte) (*fetch.Response, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.received = append(a.received, toolReceived{url: url, header: header.Clone(), body: body})
	if f, ok := a.answers[url]; ok {
		return f()
	}
	return nil, fetch.ErrRefused
}

func answers(status int, body string) func() (*fetch.Response, error) {
	return func() (*fetch.Response, error) {
		return &fetch.Response{Status: status, Header: http.Header{}, Body: []byte(body)}, nil
	}
}

const toolURL = "https://planner.example/harbinger/tools/plan-visit"

// planVisit is a tool definition, as an app's owner registers it.
func planVisit(description string) []map[string]any {
	return []map[string]any{{"name": "plan-visit", "description": description, "url": toolURL,
		"input_schema": map[string]any{"type": "object", "properties": map[string]any{
			"deal_id": map[string]any{"type": "string"}}, "required": []string{"deal_id"}},
		"scopes": []string{scope.MembersRead}}}
}

// mcpToken is an app's token for the MCP server, alice's, reaching workspaces, with scopes.
func mcpToken(user uuid.UUID, scopes []string, workspaces ...uuid.UUID) auth.Principal {
	return auth.Principal{User: user, Kind: credential.OAuthAccessToken, CredentialID: uuid.NewV7(),
		App: uuid.NewV7(), Scopes: scopes, Resource: auth.ResourceMCP, Workspaces: workspaces}
}

// A registered app's tools: registered with its version, accepted whole by the workspace that installs it, reached
// only there, and called on the app's servers with a credential Harbinger signs for the installation, each call in
// the workspace's security log. A token without the tool's scopes, a workspace without the app, and every way the
// app can fail are each said; a version that changes a tool waits for the workspace to accept it.
func TestAppTools(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice, bob := session(d.alice, time.Minute), session(d.bob, time.Minute)
	app := d.register(alice, d.acme, map[string]any{"visibility": "public",
		"tools": planVisit("Plans a visit for a deal.")})
	if len(app.Tools) != 1 || app.Tools[0].Name != "plan-visit" || app.Tools[0].Scopes[0] != scope.MembersRead {
		t.Fatalf("registered: %+v", app.Tools)
	}
	v := d.publish(alice, app)
	var installed Installation
	if rec := d.do(alice, http.MethodPost, ws(d.acme)+"/installations", map[string]string{"app_id": app.ID.String(),
		"app_version_id": v.ID.String()}, &installed); rec.Code != http.StatusCreated || len(installed.Tools) != 1 {
		t.Fatalf("installing: %d %s", rec.Code, rec.Body)
	}
	name := app.Slug + ".plan-visit"

	// Reached in acme, where it's installed, never in globex, where it isn't.
	for _, tc := range []struct {
		workspaces []uuid.UUID
		want       int
	}{{[]uuid.UUID{d.acme}, 1}, {[]uuid.UUID{d.globex}, 0}, {[]uuid.UUID{d.acme, d.globex}, 1}} {
		r, err := d.svc.ToolReach(t.Context(), tc.workspaces)
		if err != nil || len(r.Tools) != tc.want || !slices.Contains(r.Apps, FoundationAppsOn()[0]) {
			t.Errorf("reach of %v: %+v, %v, want %d tools", tc.workspaces, r, err, tc.want)
		}
	}

	// A call: the app gets the arguments and a credential it can check, and its answer is the result.
	d.apps.answer(toolURL, answers(http.StatusOK, `{"proposed": "2026-12-14T09:00:00Z"}`))
	token := mcpToken(d.alice, []string{scope.AppToolsWrite, scope.MembersRead}, d.acme)
	var call ToolCall
	rec := d.do(token, http.MethodPost, ws(d.acme)+"/tool-calls", map[string]any{"tool": name,
		"arguments": map[string]any{"deal_id": "deal_1"}}, &call)
	if rec.Code != http.StatusOK || call.IsError || !strings.Contains(fmt.Sprint(call.Result), "2026-12-14") {
		t.Fatalf("calling: %d %s", rec.Code, rec.Body)
	}
	got := d.apps.last()
	var sent toolRequest
	if err := json.Unmarshal(got.body, &sent); err != nil || got.url != toolURL || sent.Tool != "plan-visit" ||
		sent.Arguments["deal_id"] != "deal_1" || sent.WorkspaceID.UUID() != d.acme || sent.UserID.UUID() != d.alice ||
		sent.InstallationID != installed.ID {
		t.Errorf("sent: %s to %s, %v", got.body, got.url, err)
	}
	var jwks map[string]any
	d.do(alice, http.MethodGet, signing.JWKSPath, nil, &jwks)
	claims, err := signing.Verify(jwks, strings.TrimPrefix(got.header.Get("Authorization"), "Bearer "))
	sum := sha256.Sum256(got.body)
	if err != nil || claims["aud"] != toolURL || claims["sub"] != installed.ID.String() || claims["iss"] != testAPI ||
		claims["workspace_id"] != typeid.WorkspaceID(d.acme).String() ||
		claims["body_sha256"] != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Errorf("credential: %v, %v", claims, err)
	}
	if exp, iat := claims["exp"].(float64), claims["iat"].(float64); exp-iat != 60 { //nolint:forcetypeassert // checked above
		t.Errorf("credential lifetime: %v seconds, want 60", exp-iat)
	}
	if n := d.logged(d.acme, securitylog.InstallationToolCalled); n != 1 {
		t.Errorf("acme's log: %d calls, want 1", n)
	}

	// Refused before it's sent: a token without the tool's scope, a workspace without the app.
	before := len(d.apps.received)
	if rec := d.do(mcpToken(d.alice, []string{scope.AppToolsWrite}, d.acme), http.MethodPost, ws(d.acme)+"/tool-calls",
		map[string]any{"tool": name, "arguments": map[string]any{}}, nil); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), scope.MembersRead) {
		t.Errorf("without the tool's scope: %d %s, want 403 naming it", rec.Code, rec.Body)
	}
	if rec := d.do(bob, http.MethodPost, ws(d.globex)+"/tool-calls", map[string]any{"tool": name,
		"arguments": map[string]any{}}, nil); rec.Code != http.StatusNotFound {
		t.Errorf("in globex, which hasn't installed it: %d, want 404", rec.Code)
	}
	if rec := d.do(alice, http.MethodPost, ws(d.acme)+"/tool-calls", map[string]any{"tool": app.Slug + ".other",
		"arguments": map[string]any{}}, nil); rec.Code != http.StatusNotFound {
		t.Errorf("a tool the app doesn't add: %d, want 404", rec.Code)
	}
	if len(d.apps.received) != before || d.logged(d.globex, securitylog.InstallationToolCalled) != 0 {
		t.Errorf("a refused call reached the app, or globex's log")
	}

	// Each way the app fails is the call's error, said plainly.
	for _, tc := range []struct {
		answer func() (*fetch.Response, error)
		want   string
	}{
		{answers(http.StatusUnprocessableEntity, `{"message": "There's no such deal."}`), "There's no such deal."},
		{answers(http.StatusForbidden, `nope`), "The app refused the call (403)."},
		{answers(http.StatusBadGateway, ``), "The app failed (502)."},
		{answers(http.StatusOK, `<html>`), "The app's answer wasn't JSON."},
		{func() (*fetch.Response, error) { return nil, fetch.ErrRefused }, "https, on a public host"},
		{func() (*fetch.Response, error) { return nil, fetch.ErrTooLarge }, "over 256 KB"},
		{func() (*fetch.Response, error) { return nil, context.DeadlineExceeded }, "within 10 seconds"},
	} {
		d.apps.answer(toolURL, tc.answer)
		var failed ToolCall
		rec := d.do(alice, http.MethodPost, ws(d.acme)+"/tool-calls", map[string]any{"tool": name,
			"arguments": map[string]any{"deal_id": "deal_1"}}, &failed)
		if rec.Code != http.StatusOK || !failed.IsError || !strings.Contains(failed.Message, tc.want) ||
			failed.Result != nil {
			t.Errorf("an app failing: %d %s, want %q", rec.Code, rec.Body, tc.want)
		}
	}

	// A new version that changes the tool asks acme first: until an owner accepts, the tool stays as accepted.
	d.do(alice, http.MethodPatch, "/apps/"+app.ID.String(), map[string]any{
		"tools": planVisit("Plans a visit, and books it.")}, nil)
	d.publish(alice, app)
	reached := func() string {
		r, err := d.svc.ToolReach(t.Context(), []uuid.UUID{d.acme})
		if err != nil || len(r.Tools) != 1 {
			t.Fatalf("reach: %+v, %v", r, err)
		}
		return r.Tools[0].Description
	}
	if got := reached(); got != "Plans a visit for a deal." {
		t.Errorf("before it's accepted: %q", got)
	}
	var pending []InstallationRequest
	d.do(alice, http.MethodGet, ws(d.acme)+"/installation-requests", nil, &pending)
	if len(pending) != 1 || pending[0].Kind != "upgrade" || !slices.Equal(pending[0].AddedTools, []string{"plan-visit"}) ||
		len(pending[0].AddedScopes) != 0 {
		t.Fatalf("the upgrade asked: %+v", pending)
	}
	if rec := d.do(alice, http.MethodPatch, ws(d.acme)+"/installation-requests/"+pending[0].ID.String(),
		map[string]string{"status": "approved"}, nil); rec.Code != http.StatusOK {
		t.Fatalf("accepting: %d %s", rec.Code, rec.Body)
	}
	if got := reached(); got != "Plans a visit, and books it." {
		t.Errorf("once it's accepted: %q", got)
	}

	// One that leaves the tools as they are applies at once.
	d.do(alice, http.MethodPatch, "/apps/"+app.ID.String(), map[string]any{"description": "Plans and books visits."}, nil)
	d.publish(alice, app)
	d.do(alice, http.MethodGet, ws(d.acme)+"/installation-requests", nil, &pending)
	if len(pending) != 0 {
		t.Errorf("a version changing no tool asked: %+v", pending)
	}
}

// A tool's input may not take the workspace, which the MCP server adds, and its address must be a public host's.
func TestToolDefinitionsRefused(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	alice := session(d.alice, time.Minute)
	for field, tools := range map[string][]map[string]any{
		"tools.0.input_schema": {{"name": "t", "description": "d", "url": toolURL, "scopes": []string{},
			"input_schema": map[string]any{"type": "object", "properties": map[string]any{
				"workspace_id": map[string]any{"type": "string"}}}}},
		"tools.0.url": {{"name": "t", "description": "d", "url": "https://127.0.0.1/t", "scopes": []string{},
			"input_schema": map[string]any{"type": "object"}}},
		"tools.0.scopes.0": {{"name": "t", "description": "d", "url": toolURL,
			"scopes": []string{scope.TeamsRead}, "input_schema": map[string]any{"type": "object"}}},
	} {
		body := map[string]any{"slug": slug("tooled"), "name": "Tooled", "tools": tools,
			"installation_scopes": []map[string]string{{"name": "members:read", "reason": "Assigns visits."}}}
		rec := d.do(alice, http.MethodPost, ws(d.acme)+"/apps", body, nil)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), field) {
			t.Errorf("%s: %d %s", field, rec.Code, rec.Body)
		}
	}
}

// The internal endpoint answers what ToolReach does, on the wire.
func TestToolReachEndpoint(t *testing.T) {
	t.Parallel()
	d := newDevs(t)
	r, err := appsclient.New(rpc.InProcess("apps", d.svc.Internal(), servicetoken.Ephemeral())).ToolReach(t.Context(), []uuid.UUID{d.acme})
	if err != nil || len(r.Tools) != 0 || !slices.Contains(r.Apps, FoundationAppsOn()[0]) {
		t.Errorf("reach: %+v, %v", r, err)
	}
}
