package mcp

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/scope"
)

var alice = uuid.NewV7()

// credentials stand in for the edge's: an OAuth access token for the MCP server, one for the REST API, a session,
// a personal access token, and one that can't be checked.
func credentials(_ context.Context, secret string) (auth.Principal, error) {
	oauth := auth.Principal{User: alice, Kind: credential.OAuthAccessToken, Scopes: []string{scope.WorkspacesRead},
		AllWorkspaces: true}
	switch secret {
	case "hba_mcp":
		oauth.Resource = auth.ResourceMCP
		return oauth, nil
	case "hba_api":
		oauth.Resource = auth.ResourceAPI
		return oauth, nil
	case "hbs_session":
		return auth.Principal{User: alice, Kind: credential.Session}, nil
	case "hbp_token":
		return auth.Principal{User: alice, Kind: credential.PersonalAccessToken, Scopes: []string{scope.UserRead}}, nil
	case "down":
		return auth.Principal{}, errors.New("the database is down")
	}
	return auth.Principal{}, auth.ErrNoCredential
}

const metadata = "https://mcp.example.test/.well-known/oauth-protected-resource"

func server() *Server {
	return &Server{Authenticate: credentials, ResourceMetadata: metadata, Origins: []string{"https://ok.example.test"}}
}

// body is a request of the current revision for method, with params' fields and the _meta it must carry.
func body(method string, params map[string]any) string {
	if params == nil {
		params = map[string]any{}
	}
	params["_meta"] = map[string]any{metaProtocolVersion: Version, metaClientCapabilities: map[string]any{}}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	return string(b)
}

// headers are a request of the current revision's for method, by the MCP server's token.
func headers(method string) map[string]string {
	return map[string]string{"Authorization": "Bearer hba_mcp", "MCP-Protocol-Version": Version, "Mcp-Method": method}
}

func post(s *Server, header map[string]string, b string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(b))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func with(h map[string]string, kv ...string) map[string]string {
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			delete(h, kv[i])
		} else {
			h[kv[i]] = kv[i+1]
		}
	}
	return h
}

// Each refusal, with its status and JSON-RPC code: who may call, from where, and requests whose headers don't say
// what their bodies do.
func TestRefusals(t *testing.T) {
	t.Parallel()
	list := body("tools/list", nil)
	call := body("tools/call", map[string]any{"name": "list-workspaces"})
	noMeta := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, tc := range []struct {
		name   string
		header map[string]string
		body   string
		status int
		code   int
	}{
		{"another origin", with(headers("tools/list"), "Origin", "https://evil.example.test"), list, 403, 403},
		{"no token", with(headers("tools/list"), "Authorization", ""), list, 401, 401},
		{"a dead token", with(headers("tools/list"), "Authorization", "Bearer hba_revoked"), list, 401, 401},
		{"a token for the REST API", with(headers("tools/list"), "Authorization", "Bearer hba_api"), list, 401, 401},
		{"a session", with(headers("tools/list"), "Authorization", "Bearer hbs_session"), list, 401, 401},
		{"a personal access token", with(headers("tools/list"), "Authorization", "Bearer hbp_token"), list, 401, 401},
		{"credentials down", with(headers("tools/list"), "Authorization", "Bearer down"), list, 503, 503},
		{"not JSON", headers("tools/list"), "{", 400, codeParse},
		{"a batch", headers("tools/list"), "[" + list + "]", 400, codeParse},
		{"a null id", headers("tools/list"), `{"jsonrpc":"2.0","id":null,"method":"ping"}`, 400, codeInvalidRequest},
		{"no version header", with(headers("tools/list"), "MCP-Protocol-Version", ""), list, 400, codeHeaderMismatch},
		{"an unsupported version", with(headers("tools/list"), "MCP-Protocol-Version", "2024-11-05"), list, 400,
			codeUnsupportedVersion},
		{"the header's version isn't the body's", with(headers("tools/list"), "MCP-Protocol-Version", LegacyVersion),
			list, 400, codeHeaderMismatch},
		{"no _meta", headers("tools/list"), noMeta, 400, codeInvalidParams},
		{"no Mcp-Method", with(headers("tools/list"), "Mcp-Method", ""), list, 400, codeHeaderMismatch},
		{"another Mcp-Method", headers("ping"), list, 400, codeHeaderMismatch},
		{"no Mcp-Name", headers("tools/call"), call, 400, codeHeaderMismatch},
		{"another Mcp-Name", with(headers("tools/call"), "Mcp-Name", "get-workspace"), call, 400, codeHeaderMismatch},
		{"a bad Base64 Mcp-Name", with(headers("tools/call"), "Mcp-Name", "=?base64?!!?="), call, 400,
			codeHeaderMismatch},
		{"an unknown method", headers("prompts/list"), body("prompts/list", nil), 404, codeMethodNotFound},
		{"initialize, in this revision", headers("initialize"), body("initialize", nil), 404, codeMethodNotFound},
	} {
		rec := post(server(), tc.header, tc.body)
		var res struct {
			Error rpcError `json:"error"`
		}
		if rec.Code != tc.status || json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Error.Code != tc.code {
			t.Errorf("%s: %d %s, want %d with code %d", tc.name, rec.Code, rec.Body, tc.status, tc.code)
		}
	}
}

// A 401 says where to authorize and what basic use needs; and that the token sent won't do, when one was.
func TestChallenge(t *testing.T) {
	t.Parallel()
	list := body("tools/list", nil)
	want := `Bearer realm="harbinger", resource_metadata="` + metadata + `", scope="user:read workspaces:read"`
	if got := post(server(), with(headers("tools/list"), "Authorization", ""), list).Header().Get("WWW-Authenticate"); got != want {
		t.Errorf("no token: %q, want %q", got, want)
	}
	want = `Bearer realm="harbinger", resource_metadata="` + metadata + `", error="invalid_token", ` +
		`scope="user:read workspaces:read"`
	if got := post(server(), with(headers("tools/list"), "Authorization", "Bearer hbs_session"), list).Header().Get("WWW-Authenticate"); got != want {
		t.Errorf("a session: %q, want %q", got, want)
	}
}

// What's served: discovery, an empty tools/list, a Base64 Mcp-Name and an allowed origin let through, a notification
// accepted, and the earlier revision's initialize answered without a session.
func TestServes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		header map[string]string
		body   string
		status int
		want   string
	}{
		{"discovery", headers("server/discover"), body("server/discover", nil), 200, `"supportedVersions":["2026-07-28","2025-11-25"]`},
		{"tools", headers("tools/list"), body("tools/list", nil), 200, `"tools":[]`},
		{"an allowed origin", with(headers("tools/list"), "Origin", "https://ok.example.test"), body("tools/list", nil), 200,
			`"resultType":"complete"`},
		{"a Base64 name", with(headers("tools/call"), "Mcp-Name", "=?base64?bm9wZQ==?="),
			body("tools/call", map[string]any{"name": "nope"}), 200, `"code":-32602`},
		{"a notification", headers("notifications/cancelled"), `{"jsonrpc":"2.0","method":"notifications/cancelled"}`,
			202, ""},
		{"initialize, earlier", map[string]string{"Authorization": "Bearer hba_mcp"},
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{}}}`,
			200, `"protocolVersion":"2025-11-25"`},
		{"tools, earlier", map[string]string{"Authorization": "Bearer hba_mcp", "MCP-Protocol-Version": LegacyVersion},
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, 200, `"tools":[]`},
		// An empty result is still a result: {}, never left out, which would make the answer no answer.
		{"a ping, earlier", map[string]string{"Authorization": "Bearer hba_mcp", "MCP-Protocol-Version": LegacyVersion},
			`{"jsonrpc":"2.0","id":3,"method":"ping"}`, 200, `"result":{}`},
	} {
		rec := post(server(), tc.header, tc.body)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) || rec.Header().Get("Mcp-Session-Id") != "" {
			t.Errorf("%s: %d %s, want %d with %s", tc.name, rec.Code, rec.Body, tc.status, tc.want)
		}
	}
}

// A tool's result: the body as structuredContent and text, a list text alone on 2025-11-25, a next page's cursor
// said, a 4xx our error shape as an error result, and a 5xx only that something went wrong.
func TestResult(t *testing.T) {
	t.Parallel()
	list := Response{Status: 200, Body: []byte(`[{"id":"a"}]`),
		Header: http.Header{"Link": {`<https://api.example.test/workspaces?cursor=abc&limit=1>; rel="next"`}}}
	for _, tc := range []struct {
		name, version string
		res           Response
		want          string
	}{
		{"an object", Version, Response{Status: 200, Body: []byte(`{"id":"a"}`)},
			`{"content":[{"text":"{\"id\":\"a\"}","type":"text"}],"isError":false,"structuredContent":{"id":"a"}}`},
		{"a list", Version, list, `{"content":[{"text":"[{\"id\":\"a\"}]","type":"text"},{"text":"There are more: ` +
			`call again with the same arguments and cursor abc.","type":"text"}],"isError":false,` +
			`"structuredContent":[{"id":"a"}]}`},
		{"a list, earlier", LegacyVersion, Response{Status: 200, Body: []byte(`[]`)},
			`{"content":[{"text":"[]","type":"text"}],"isError":false}`},
		{"a 404", Version, Response{Status: 404, Body: []byte(`{"message":"There's no such workspace."}` + "\n")},
			`{"content":[{"text":"{\"message\":\"There's no such workspace.\"}","type":"text"}],"isError":true}`},
		{"a 500", Version, Response{Status: 500, Body: []byte(`{"message":"the database is down"}`)},
			`{"content":[{"text":"{\"message\":\"Something went wrong on our side. Try again in a moment.\"}",` +
				`"type":"text"}],"isError":true}`},
	} {
		if tc.res.Header == nil {
			tc.res.Header = http.Header{}
		}
		if got, _ := json.Marshal(result(tc.version, tc.res), json.Deterministic(true)); string(got) != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", tc.name, got, tc.want)
		}
	}
}
