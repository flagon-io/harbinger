package connectors

// The contract tests prove our requests are the providers' own, without reaching them: every call the Google and
// Microsoft providers make runs through a transport that records it, and each is checked against the provider's
// published description, pinned in testdata/specs by the date it was fetched (each with a .source.txt saying where
// from and how it was cut): Google's discovery documents for the Calendar and People APIs, and an extract of
// Microsoft Graph v1.0's OpenAPI description. For each request: its method and path are an operation the spec has;
// every query parameter is one that operation declares; every field of its JSON body is a property of the operation's
// request schema, all the way down; and every field we read from an answer is a property of its response schema.
// The OAuth endpoints, which neither spec covers, are checked against RFC 6749 and RFC 7636's parameter names, and the
// sign-in's claims against OpenID Connect's. Then the providers' documented answers (testdata/samples, shaped as their
// reference pages show them) go through our parsers, and what we make of them is checked.

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
)

const (
	googleCalendarSpec = "specs/google-calendar-v3.2026-12-10.json"
	googlePeopleSpec   = "specs/google-people-v1.2026-12-10.json"
	graphSpec          = "specs/microsoft-graph-v1.0.2026-12-10.json"
)

// recorder is a transport that keeps every request and answers it as answer says.
type recorder struct {
	mu     sync.Mutex
	got    []recorded
	answer func(r *http.Request) (int, string)
}

type recorded struct {
	method string
	url    *url.URL
	header http.Header
	body   []byte
}

func (rec *recorder) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	rec.mu.Lock()
	rec.got = append(rec.got, recorded{method: r.Method, url: r.URL, header: r.Header.Clone(), body: body})
	answer := rec.answer
	rec.mu.Unlock()
	r.Body = io.NopCloser(bytes.NewReader(body)) // for answer to read again
	status, out := http.StatusOK, "{}"
	if answer != nil {
		status, out = answer(r)
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
}

// last is the last request made, and forgets them all.
func (rec *recorder) last(t *testing.T) recorded {
	t.Helper()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.got) == 0 {
		t.Fatal("no request was made")
	}
	r := rec.got[len(rec.got)-1]
	rec.got = nil
	return r
}

func (rec *recorder) answering(status int, body string) {
	rec.mu.Lock()
	rec.answer = func(*http.Request) (int, string) { return status, body }
	rec.mu.Unlock()
}

var contractApp = config.OAuthApp{ClientID: "contract-client", ClientSecret: "contract-secret"}

func contractGoogle() (*google, *recorder) {
	rec := &recorder{}
	return newGoogle(providerGoogle, contractApp, GoogleEndpoints(), &http.Client{Transport: rec}), rec
}

func contractMicrosoft() (*microsoft, *recorder) {
	rec := &recorder{}
	p := NewMicrosoftWith(contractApp, MicrosoftEndpoints("common"), &http.Client{Transport: rec})
	m, _ := p.(*microsoft)
	return m, rec
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := fs.ReadFile(testdata, path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return v
}

func sample(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(testdata, "samples/"+name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// testdata is the specs and the samples.
var testdata = os.DirFS("testdata")

func str(v any) string {
	s, _ := v.(string)
	return s
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// spec is a provider's description: how its operations are found, and its schemas, by reference.
type spec struct {
	name string
	// ref resolves a reference to a schema.
	ref func(string) map[string]any
	// operation finds the operation for a method and URL: its parameter names, and its request and response schemas.
	operation func(method string, u *url.URL) (op, bool)
}

type op struct {
	params   []string
	request  map[string]any
	response map[string]any
}

// resolve is s's schema node with its references followed, and allOf and anyOf merged: the properties it has, and
// what its items or its additional properties are.
func (s spec) resolve(node map[string]any) map[string]any {
	for range 20 {
		ref, ok := node["$ref"].(string)
		if !ok {
			break
		}
		node = s.ref(ref)
	}
	if node == nil {
		return nil
	}
	merged := map[string]any{}
	maps.Copy(merged, node)
	props := map[string]any{}
	maps.Copy(props, obj(node["properties"]))
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		list, _ := node[key].([]any)
		for _, part := range list {
			r := s.resolve(obj(part))
			if r == nil {
				continue
			}
			maps.Copy(props, obj(r["properties"]))
			for _, k := range []string{"items", "additionalProperties"} {
				if _, ok := merged[k]; !ok && r[k] != nil {
					merged[k] = r[k]
				}
			}
		}
	}
	merged["properties"] = props
	return merged
}

// fields checks that every field of v, all the way down, is a property of schema, saying where one isn't.
func (s spec) fields(t reporter, where string, schema map[string]any, v any) {
	t.Helper()
	r := s.resolve(schema)
	if r == nil {
		t.Errorf("%s: %s has no schema here", s.name, where)
		return
	}
	switch x := v.(type) {
	case map[string]any:
		if extra := obj(r["additionalProperties"]); extra != nil && len(obj(r["properties"])) == 0 {
			for k, item := range x {
				s.fields(t, where+"."+k, extra, item)
			}
			return
		}
		for k, item := range x {
			prop := obj(obj(r["properties"])[k])
			if prop == nil {
				t.Errorf("%s: %s.%s isn't in the spec", s.name, where, k)
				continue
			}
			s.fields(t, where+"."+k, prop, item)
		}
	case []any:
		for _, item := range x {
			s.fields(t, where+"[]", obj(r["items"]), item)
		}
	}
}

// reads checks that every field a type of ours reads, by its json tags, all the way down, is a property of schema.
// allowed are fields the spec doesn't list that the provider documents elsewhere (an OData annotation, say).
func (s spec) reads(t reporter, where string, schema map[string]any, typ reflect.Type, allowed ...string) {
	t.Helper()
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
		typ = typ.Elem()
		if r := s.resolve(schema); r != nil && r["items"] != nil {
			schema = obj(r["items"])
		}
	}
	if typ.Kind() != reflect.Struct || typ == reflect.TypeFor[time.Time]() {
		return
	}
	r := s.resolve(schema)
	if r == nil {
		t.Errorf("%s: %s has no schema here", s.name, where)
		return
	}
	for f := range typ.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		if slices.Contains(allowed, name) {
			continue
		}
		prop := obj(obj(r["properties"])[name])
		if prop == nil {
			t.Errorf("%s: we read %s.%s, which isn't in the spec", s.name, where, name)
			continue
		}
		if f.Type.Kind() == reflect.Map {
			if extra := s.resolve(prop); extra == nil || extra["additionalProperties"] == nil {
				t.Errorf("%s: we read %s.%s as a map, which the spec doesn't make one", s.name, where, name)
			}
			continue
		}
		s.reads(t, where+"."+name, prop, f.Type, allowed...)
	}
}

// template is a path template as a pattern: {+name} any path, {name} one segment, and a function's () optional,
// since Graph takes a function called with no parameters either way.
func template(prefix, path string) *regexp.Regexp {
	p := regexp.QuoteMeta(path)
	p = regexp.MustCompile(`\\\{\\\+[^}]+\\\}`).ReplaceAllString(p, `.+`)
	p = regexp.MustCompile(`\\\{[^}]+\\\}`).ReplaceAllString(p, `[^/]+`)
	p = strings.ReplaceAll(p, `\(\)`, `(\(\))?`)
	return regexp.MustCompile("^" + regexp.QuoteMeta(prefix) + p + "$")
}

// googleSpec is a discovery document as a spec.
func googleSpec(t *testing.T, path string) spec {
	t.Helper()
	doc := readJSON(t, path)
	schemas := obj(doc["schemas"])
	base := str(doc["rootUrl"]) + str(doc["servicePath"])
	var methods []map[string]any
	var walk func(res map[string]any)
	walk = func(res map[string]any) {
		for _, r := range res {
			for _, m := range obj(obj(r)["methods"]) {
				methods = append(methods, obj(m))
			}
			walk(obj(obj(r)["resources"]))
		}
	}
	walk(obj(doc["resources"]))
	return spec{name: path,
		ref: func(name string) map[string]any { return obj(schemas[name]) },
		operation: func(method string, u *url.URL) (op, bool) {
			at := u.Scheme + "://" + u.Host + u.EscapedPath()
			// The most specific method matching: {+name} matches any path, so the longest template wins.
			var best map[string]any
			for _, m := range methods {
				if m["httpMethod"] == method && template(base, str(m["path"])).MatchString(at) &&
					(best == nil || len(str(m["path"])) > len(str(best["path"]))) {
					best = m
				}
			}
			for _, m := range []map[string]any{best} {
				if m == nil {
					continue
				}
				var params []string
				for name, p := range obj(m["parameters"]) {
					if obj(p)["location"] == "query" {
						params = append(params, name)
					}
				}
				return op{params: params, request: obj(m["request"]), response: obj(m["response"])}, true
			}
			return op{}, false
		}}
}

// microsoftSpec is the Graph extract as a spec.
func microsoftSpec(t *testing.T) spec {
	t.Helper()
	doc := readJSON(t, graphSpec)
	components := obj(doc["components"])
	ref := func(name string) map[string]any {
		parts := strings.Split(strings.TrimPrefix(name, "#/components/"), "/")
		if len(parts) != 2 {
			return nil
		}
		return obj(obj(components[parts[0]])[parts[1]])
	}
	content := func(node map[string]any) map[string]any {
		for range 5 {
			r, ok := node["$ref"].(string)
			if !ok {
				break
			}
			node = ref(r)
		}
		return obj(obj(obj(node["content"])["application/json"])["schema"])
	}
	return spec{name: graphSpec, ref: ref,
		operation: func(method string, u *url.URL) (op, bool) {
			at := u.Scheme + "://" + u.Host + u.EscapedPath()
			for path, ops := range obj(doc["paths"]) {
				if !template("https://graph.microsoft.com/v1.0", path).MatchString(at) {
					continue
				}
				o := obj(obj(ops)[strings.ToLower(method)])
				if o == nil {
					continue
				}
				var params []string
				list, _ := o["parameters"].([]any)
				for _, p := range list {
					p := obj(p)
					if r, ok := p["$ref"].(string); ok {
						p = ref(r)
					}
					if p["in"] == "query" {
						params = append(params, str(p["name"]))
					}
				}
				responses := obj(o["responses"])
				var res map[string]any
				for _, code := range []string{"2XX", "200", "201"} {
					if responses[code] != nil {
						res = content(obj(responses[code]))
						break
					}
				}
				return op{params: params, request: content(obj(o["requestBody"])), response: res}, true
			}
			return op{}, false
		}}
}

// check checks a request against s: its operation, its query's parameters, and its body's fields. It answers the
// operation, for checking what's read from the answer.
func (s spec) check(t *testing.T, r recorded) op {
	t.Helper()
	o, ok := s.operation(r.method, r.url)
	if !ok {
		t.Fatalf("%s: %s %s is no operation in the spec", s.name, r.method, r.url.Path)
	}
	for name := range r.url.Query() {
		if !slices.Contains(o.params, name) {
			t.Errorf("%s: %s %s sends ?%s, which the operation doesn't declare (it has %v)", s.name, r.method,
				r.url.Path, name, o.params)
		}
	}
	if len(r.body) > 0 {
		if o.request == nil {
			t.Fatalf("%s: %s %s sends a body, which the operation takes none of", s.name, r.method, r.url.Path)
		}
		var body any
		if err := json.Unmarshal(r.body, &body); err != nil {
			t.Fatalf("the body isn't JSON: %v", err)
		}
		s.fields(t, "body", o.request, body)
	}
	return o
}

// selected checks that every property a $select names is one of schema's.
func (s spec) selected(t *testing.T, r recorded, schema string) {
	t.Helper()
	props := obj(s.resolve(map[string]any{"$ref": schema})["properties"])
	for name := range strings.SplitSeq(r.url.Query().Get("$select"), ",") {
		if props[name] == nil {
			t.Errorf("%s: $select names %s, which %s hasn't", s.name, name, schema)
		}
	}
}

func form(t *testing.T, r recorded) url.Values {
	t.Helper()
	if r.method != http.MethodPost || r.header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Fatalf("not a form post: %s %s", r.method, r.header.Get("Content-Type"))
	}
	v, err := url.ParseQuery(string(r.body))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func keys(v url.Values) []string { return slices.Sorted(maps.Keys(v)) }

// The OAuth side, which no discovery document covers: the authorization request (RFC 6749 section 4.1.1, with RFC
// 7636 section 4.3's challenge), the code's exchange (section 4.1.3, RFC 7636 section 4.5, the client authenticating
// by section 2.3.1's form parameters), a refresh (section 6), Google's revocation (RFC 7009 section 2.1), and the
// token answer (section 5.1 and 5.2).
func TestContractOAuth(t *testing.T) {
	t.Parallel()
	g, grec := contractGoogle()
	m, mrec := contractMicrosoft()
	scopes := []string{"openid", "email"}
	for _, c := range []struct {
		name  string
		url   string
		host  string
		extra []string
	}{
		{"google", g.AuthorizeURL("st", "ch", "https://app.example.com/cb", scopes), "accounts.google.com",
			[]string{"access_type", "include_granted_scopes", "prompt"}},
		{"microsoft", m.AuthorizeURL("st", "ch", "https://app.example.com/cb", scopes), "login.microsoftonline.com",
			[]string{"prompt"}},
	} {
		u, _ := url.Parse(c.url)
		want := append([]string{"client_id", "code_challenge", "code_challenge_method", "redirect_uri", "response_type",
			"scope", "state"}, c.extra...)
		slices.Sort(want)
		if got := keys(u.Query()); u.Scheme != "https" || u.Host != c.host || !slices.Equal(got, want) {
			t.Errorf("%s authorize: %s %v, want %v", c.name, u.Host, got, want)
		}
		if q := u.Query(); q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" ||
			q.Get("scope") != "openid email" {
			t.Errorf("%s authorize: %v", c.name, q)
		}
	}

	answer := `{"access_token":"at","refresh_token":"rt","expires_in":3599,"scope":"openid email","token_type":"Bearer"}`
	for _, c := range []struct {
		name string
		rec  *recorder
		p    Provider
		host string
	}{{"google", grec, g, "oauth2.googleapis.com"}, {"microsoft", mrec, m, "login.microsoftonline.com"}} {
		c.rec.answering(http.StatusOK, answer)
		tok, err := c.p.Exchange(t.Context(), "the-code", "the-verifier", "https://app.example.com/cb")
		if err != nil || tok.Access != "at" || tok.Refresh != "rt" || tok.ExpiresAt.IsZero() ||
			!slices.Equal(tok.Scopes, scopes) {
			t.Errorf("%s exchange: %+v %v", c.name, tok, err)
		}
		r := c.rec.last(t)
		f := form(t, r)
		if got, want := keys(f), []string{"client_id", "client_secret", "code", "code_verifier", "grant_type",
			"redirect_uri"}; r.url.Host != c.host || !slices.Equal(got, want) || f.Get("grant_type") != "authorization_code" {
			t.Errorf("%s exchange: %s %v", c.name, r.url, got)
		}
		if _, err := c.p.Refresh(t.Context(), "rt", scopes); err != nil {
			t.Errorf("%s refresh: %v", c.name, err)
		}
		f = form(t, c.rec.last(t))
		// The identity platform requires the scopes again on a refresh; Google takes none.
		want := []string{"client_id", "client_secret", "grant_type", "refresh_token"}
		if c.name == "microsoft" {
			want = []string{"client_id", "client_secret", "grant_type", "refresh_token", "scope"}
		}
		if got := keys(f); !slices.Equal(got, want) || f.Get("grant_type") != "refresh_token" {
			t.Errorf("%s refresh: %v", c.name, got)
		}
		// An invalid_grant (section 5.2) is a grant revoked; invalid_client is the install's app.
		c.rec.answering(http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
		if _, err := c.p.Refresh(t.Context(), "rt", scopes); err != ErrRevoked { //nolint:errorlint // its own sentinel
			t.Errorf("%s invalid_grant: %v", c.name, err)
		}
		c.rec.answering(http.StatusUnauthorized, `{"error":"invalid_client"}`)
		if _, err := c.p.Refresh(t.Context(), "rt", scopes); err != errClient { //nolint:errorlint // its own sentinel
			t.Errorf("%s invalid_client: %v", c.name, err)
		}
	}
	// What we read of a token answer is section 5.1 and 5.2's.
	for f := range reflect.TypeFor[tokenAnswer]().Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !slices.Contains([]string{"access_token", "token_type", "expires_in", "refresh_token", "scope", "error"}, name) {
			t.Errorf("we read %s from a token answer, which RFC 6749 doesn't define", name)
		}
	}

	grec.answering(http.StatusOK, "")
	if err := g.Revoke(t.Context(), "rt"); err != nil {
		t.Fatal(err)
	}
	r := grec.last(t)
	if f := form(t, r); r.url.String() != "https://oauth2.googleapis.com/revoke" || !slices.Equal(keys(f), []string{"token"}) {
		t.Errorf("revoke: %s %v", r.url, keys(f))
	}
	grec.answering(http.StatusBadRequest, `{"error":"invalid_token"}`)
	if err := g.Revoke(t.Context(), "rt"); err != nil {
		t.Errorf("revoking a token already revoked: %v", err)
	}
	if err := m.Revoke(t.Context(), "rt"); err != ErrNoRevocation { //nolint:errorlint // its own sentinel
		t.Errorf("microsoft revoke: %v", err)
	}

	// Google's account is OpenID Connect's userinfo: the sub and email claims (Core 1.0, section 5.1).
	grec.answering(http.StatusOK, `{"sub":"110169484474386276334","email":"pat@example.com","email_verified":true,"picture":"https://example.com/p.png"}`)
	acct, err := g.Account(t.Context(), "at")
	r = grec.last(t)
	if err != nil || acct.ID != "110169484474386276334" || acct.Email != "pat@example.com" ||
		r.url.String() != "https://openidconnect.googleapis.com/v1/userinfo" || r.header.Get("Authorization") != "Bearer at" {
		t.Errorf("userinfo: %+v %v %s", acct, err, r.url)
	}
}

func TestContractGoogleCalendar(t *testing.T) {
	t.Parallel()
	s := googleSpec(t, googleCalendarSpec)
	g, rec := contractGoogle()
	ctx := t.Context()
	window := Window{Start: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 4, 8, 0, 0, 0, 0, time.UTC)}
	rec.answering(http.StatusOK, sample(t, "google-events-list.json"))

	// A whole read, its next page, and an incremental one: the same operation, events.list.
	page, err := g.CalendarChanges(ctx, "at", "", "", window)
	if err != nil {
		t.Fatal(err)
	}
	r := rec.last(t)
	o := s.check(t, r)
	q := r.url.Query()
	if q.Get("timeMin") != "2026-12-09T00:00:00Z" || q.Get("singleEvents") != "true" || q.Get("showDeleted") != "true" ||
		q.Get("syncToken") != "" {
		t.Errorf("a whole read: %v", q)
	}
	s.reads(t, "events.list", o.response, reflect.TypeFor[struct {
		Items         []googleEvent `json:"items"`
		NextPageToken string        `json:"nextPageToken"`
		NextSyncToken string        `json:"nextSyncToken"`
		TimeZone      string        `json:"timeZone"`
		AccessRole    string        `json:"accessRole"`
	}]())

	if _, err := g.CalendarChanges(ctx, "at", "", "next-page", window); err != nil {
		t.Fatal(err)
	}
	r = rec.last(t)
	s.check(t, r)
	if r.url.Query().Get("pageToken") != "next-page" || r.url.Query().Get("timeMin") == "" {
		t.Errorf("a whole read's next page keeps its parameters: %v", r.url.Query())
	}
	if _, err := g.CalendarChanges(ctx, "at", "sync-token", "", window); err != nil {
		t.Fatal(err)
	}
	r = rec.last(t)
	s.check(t, r)
	// events.list: a syncToken can't be sent with timeMin, timeMax, updatedMin, q, orderBy, iCalUID or the extended
	// property filters (its documented restriction): answered 400 if it is.
	for _, never := range []string{"timeMin", "timeMax", "updatedMin", "q", "orderBy", "iCalUID",
		"privateExtendedProperty", "sharedExtendedProperty"} {
		if r.url.Query().Has(never) {
			t.Errorf("an incremental read sends %s with its syncToken", never)
		}
	}
	if r.url.Query().Get("syncToken") != "sync-token" {
		t.Errorf("incremental: %v", r.url.Query())
	}
	// A sync token too old is 410 Gone: read whole again.
	rec.answering(http.StatusGone, `{"error":{"code":410,"message":"Sync token is no longer valid, a full sync is required.","errors":[{"domain":"global","reason":"fullSyncRequired"}]}}`)
	if _, err := g.CalendarChanges(ctx, "at", "old", "", window); err != ErrCursorExpired { //nolint:errorlint // its own sentinel
		t.Errorf("410: %v", err)
	}
	rec.last(t)

	// The access check is events.list too, reading the calendar's accessRole.
	rec.answering(http.StatusOK, `{"kind":"calendar#events","accessRole":"reader","items":[]}`)
	if writable, err := g.CalendarAccess(ctx, "at"); err != nil || writable {
		t.Errorf("access: %v %v", writable, err)
	}
	s.check(t, rec.last(t))

	// What the sample answer comes to.
	want := map[string]Event{
		"4eahs9ghkhrvkld72hogu9ph3e": {Start: time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)},
		// All day in the calendar's zone, America/New_York: from its midnight.
		"allday01":    {Start: time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 17, 5, 0, 0, 0, time.UTC)},
		"cancelled01": {Removed: true},
		"declined01":  {Free: true, Start: time.Date(2026, 12, 17, 14, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)},
		"free01":      {Free: true, Start: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)},
		"ours01": {Entry: "calentry_01kc54x3swfmn9p7jcbnq7z2mv", Start: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC),
			End: time.Date(2026, 12, 18, 16, 0, 0, 0, time.UTC)},
	}
	if page.Cursor != "CPDAlvWDx70CEPDAlvWDx70CGAU=" || page.Next != "" || len(page.Events) != len(want) {
		t.Fatalf("page: %+v", page)
	}
	for _, e := range page.Events {
		w := want[e.ID]
		if e.Removed != w.Removed || e.Free != w.Free || !e.Start.Equal(w.Start) || !e.End.Equal(w.End) ||
			e.Entry != w.Entry || e.Version == "" {
			t.Errorf("%s: %+v, want %+v", e.ID, e, w)
		}
		if e.ID == "ours01" && !bytes.Equal(e.Digest, outDigest("Furnace tune-up", "14 Elm St", w.Start, w.End)) {
			t.Error("our own event's digest isn't what we wrote: its echo would look like someone's change")
		}
	}

	// Writing an entry: events.insert, events.update and events.delete, their bodies the Event schema's.
	out := OutEvent{Entry: "calentry_01kc54x3swfmn9p7jcbnq7z2mv", Title: "Furnace tune-up", Description: "Side door",
		Location: "14 Elm St", Start: want["ours01"].Start, End: want["ours01"].End}
	rec.answering(http.StatusOK, `{"kind":"calendar#event","id":"new01","etag":"\"1\"","status":"confirmed"}`)
	id, version, err := g.PutEvent(ctx, "at", "", out)
	if err != nil || id != "new01" || version != `"1"` {
		t.Fatalf("insert: %s %s %v", id, version, err)
	}
	r = rec.last(t)
	if r.method != http.MethodPost {
		t.Errorf("insert is %s", r.method)
	}
	o = s.check(t, r)
	s.reads(t, "event", o.response, reflect.TypeFor[googleEvent]())
	if _, _, err := g.PutEvent(ctx, "at", "new01", out); err != nil {
		t.Fatal(err)
	}
	if r = rec.last(t); r.method != http.MethodPut || !strings.HasSuffix(r.url.Path, "/events/new01") {
		t.Errorf("update: %s %s", r.method, r.url.Path)
	} else {
		s.check(t, r)
	}
	rec.answering(http.StatusNotFound, `{"error":{"code":404,"message":"Not Found"}}`)
	if _, _, err := g.PutEvent(ctx, "at", "gone01", out); err != ErrNotFound { //nolint:errorlint // its own sentinel
		t.Errorf("update of one gone: %v", err)
	}
	rec.last(t)
	rec.answering(http.StatusNoContent, "")
	if err := g.DeleteEvent(ctx, "at", "new01"); err != nil {
		t.Fatal(err)
	}
	s.check(t, rec.last(t))
	rec.answering(http.StatusGone, `{"error":{"code":410,"message":"Resource has been deleted"}}`)
	if err := g.DeleteEvent(ctx, "at", "new01"); err != nil {
		t.Errorf("deleting one already deleted: %v", err)
	}

	// Notifications: events.watch, its body and answer the Channel schema's, and channels.stop.
	until := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)
	rec.answer = func(r *http.Request) (int, string) {
		var in googleChannel
		_ = json.UnmarshalRead(r.Body, &in)
		return http.StatusOK, `{"kind":"api#channel","id":"` + in.ID + `","resourceId":"ret08u3rv24htgh289g",` +
			`"resourceUri":"https://www.googleapis.com/calendar/v3/calendars/primary/events?alt=json",` +
			`"token":"` + in.Token + `","expiration":"1797499800000"}`
	}
	ch, err := g.Watch(ctx, "at", "https://api.example.com/connection-notifications/connection_01kc54x3swfmn9p7jcbnq7z2mv",
		"the-token", until)
	if err != nil || ch.ID == "" || ch.Resource != "ret08u3rv24htgh289g" || !ch.Expires.Equal(until) {
		t.Fatalf("watch: %+v %v", ch, err)
	}
	r = rec.last(t)
	var sent googleChannel
	if json.Unmarshal(r.body, &sent) != nil || sent.Type != "web_hook" || sent.Token != "the-token" ||
		sent.Expiration != "1797499800000" || !strings.HasPrefix(sent.Address, "https://") {
		t.Errorf("watch sent %s", r.body)
	}
	o = s.check(t, r)
	s.reads(t, "channel", o.response, reflect.TypeFor[googleChannel]())
	rec.answering(http.StatusNoContent, "")
	if err := g.Unwatch(ctx, "at", ch); err != nil {
		t.Fatal(err)
	}
	s.check(t, rec.last(t))
	rec.answering(http.StatusNotFound, `{"error":{"code":404,"message":"Channel 'x' not found for project '1'"}}`)
	if err := g.Unwatch(ctx, "at", ch); err != nil {
		t.Errorf("stopping one already stopped: %v", err)
	}
	rec.last(t)

	// A provider asking us to slow down says for how long.
	rec.answering(http.StatusTooManyRequests, `{"error":{"code":429,"message":"Rate Limit Exceeded"}}`)
	rec.mu.Lock()
	rec.answer = func(*http.Request) (int, string) { return http.StatusTooManyRequests, "{}" }
	rec.mu.Unlock()
	if _, err := g.CalendarChanges(ctx, "at", "", "", window); err == nil {
		t.Error("a 429 passed")
	} else if d, ok := retryAfter(err); !ok || d != 30*time.Second {
		t.Errorf("a 429 without Retry-After: %v %v", d, ok)
	}
}

func TestContractGooglePeople(t *testing.T) {
	t.Parallel()
	s := googleSpec(t, googlePeopleSpec)
	g, rec := contractGoogle()
	rec.answering(http.StatusOK, sample(t, "google-people-connections.json"))
	list, next, err := g.Contacts(t.Context(), "at", "")
	if err != nil {
		t.Fatal(err)
	}
	r := rec.last(t)
	o := s.check(t, r)
	if r.url.String() != "https://people.googleapis.com/v1/people/me/connections?pageSize=200&personFields=names%2CemailAddresses%2CphoneNumbers%2Corganizations" {
		t.Errorf("connections: %s", r.url)
	}
	// Every person field asked for is one of Person's.
	person := obj(s.resolve(map[string]any{"$ref": "Person"})["properties"])
	for f := range strings.SplitSeq(r.url.Query().Get("personFields"), ",") {
		if person[f] == nil {
			t.Errorf("personFields asks for %s, which Person hasn't", f)
		}
	}
	s.reads(t, "connections", o.response, reflect.TypeFor[struct {
		Connections []struct {
			ResourceName string `json:"resourceName"`
			Names        []struct {
				DisplayName string `json:"displayName"`
			} `json:"names"`
			EmailAddresses []struct {
				Value string `json:"value"`
			} `json:"emailAddresses"`
			PhoneNumbers []struct {
				Value string `json:"value"`
			} `json:"phoneNumbers"`
			Organizations []struct {
				Name string `json:"name"`
			} `json:"organizations"`
		} `json:"connections"`
		NextPageToken string `json:"nextPageToken"`
	}]())
	if next != "GhwKGgoYCgwI2N2gogYQwMLxswISBQiEBxgBGAEgAQ" || len(list) != 2 {
		t.Fatalf("page: %d %q", len(list), next)
	}
	if c := list[0]; c != (ExternalContact{ExternalID: "people/c7142312034657412431", Name: "Avery Lin",
		Email: "avery@example.com", Phone: "+1 555-0100", Company: "Northwind Supply"}) {
		t.Errorf("first: %+v", c)
	}
	if c := list[1]; c != (ExternalContact{ExternalID: "people/c2309817465017283", Phone: "+1 555-0190"}) {
		t.Errorf("second: %+v", c)
	}
	if _, _, err := g.Contacts(t.Context(), "at", next); err != nil {
		t.Fatal(err)
	}
	if r = rec.last(t); r.url.Query().Get("pageToken") != next {
		t.Errorf("next page: %s", r.url)
	}
	s.check(t, r)
}

func TestContractMicrosoftGraph(t *testing.T) {
	t.Parallel()
	s := microsoftSpec(t)
	m, rec := contractMicrosoft()
	ctx := t.Context()
	window := Window{Start: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 4, 8, 0, 0, 0, 0, time.UTC)}

	// The account: /me, selecting the user's id, mail and userPrincipalName.
	rec.answering(http.StatusOK, `{"@odata.context":"https://graph.microsoft.com/v1.0/$metadata#users(id,mail,userPrincipalName)/$entity","id":"87d349ed-44d7-43e1-9a83-5f2406dee5bd","mail":null,"userPrincipalName":"pat@example.com"}`)
	acct, err := m.Account(ctx, "at")
	if err != nil || acct.ID != "87d349ed-44d7-43e1-9a83-5f2406dee5bd" || acct.Email != "pat@example.com" {
		t.Errorf("me: %+v %v", acct, err)
	}
	r := rec.last(t)
	s.check(t, r)
	s.selected(t, r, "#/components/schemas/microsoft.graph.user")

	// The access check: the calendar's canEdit.
	rec.answering(http.StatusOK, `{"canEdit":true}`)
	if writable, err := m.CalendarAccess(ctx, "at"); err != nil || !writable {
		t.Errorf("calendar: %v %v", writable, err)
	}
	r = rec.last(t)
	s.check(t, r)
	s.selected(t, r, "#/components/schemas/microsoft.graph.calendar")

	// The calendar view's delta: the first call with its window, then each link Graph gives, followed as it is.
	rec.answering(http.StatusOK, sample(t, "graph-delta-page1.json"))
	first, err := m.CalendarChanges(ctx, "at", "", "", window)
	if err != nil {
		t.Fatal(err)
	}
	r = rec.last(t)
	o := s.check(t, r)
	if q := r.url.Query(); q.Get("startDateTime") != "2026-12-09T00:00:00Z" || q.Get("endDateTime") != "2027-04-08T00:00:00Z" ||
		r.header.Get("Prefer") != `outlook.timezone="UTC"` {
		t.Errorf("delta: %s %v", r.url, r.header)
	}
	// @removed is an annotation the delta query documents, not a property of event.
	s.reads(t, "delta", o.response, reflect.TypeFor[struct {
		Value     []graphEvent `json:"value"`
		NextLink  string       `json:"@odata.nextLink"`
		DeltaLink string       `json:"@odata.deltaLink"`
	}](), "@removed", "@odata.nextLink", "@odata.deltaLink")
	deltaResponse := obj(s.resolve(map[string]any{"$ref": "#/components/schemas/BaseDeltaFunctionResponse"})["properties"])
	if deltaResponse["@odata.nextLink"] == nil || deltaResponse["@odata.deltaLink"] == nil {
		t.Error("the delta response has no @odata.nextLink or @odata.deltaLink")
	}
	if first.Next == "" || first.Cursor != "" || len(first.Events) != 2 || first.Events[0].Free ||
		!first.Events[0].Start.Equal(time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC)) || !first.Events[1].Free ||
		first.Events[0].Version != "EZ9r3czxY0m2jz8c45czkwAAFXcvIw==" {
		t.Fatalf("first page: %+v", first)
	}
	rec.answering(http.StatusOK, sample(t, "graph-delta-page2.json"))
	second, err := m.CalendarChanges(ctx, "at", "", first.Next, window)
	if err != nil {
		t.Fatal(err)
	}
	if r = rec.last(t); r.url.String() != first.Next {
		t.Errorf("the next link wasn't followed as it is: %s", r.url)
	}
	if second.Next != "" || second.Cursor == "" || len(second.Events) != 2 || !second.Events[0].Removed ||
		!second.Events[1].Removed {
		t.Fatalf("second page: %+v", second)
	}
	if _, err := m.CalendarChanges(ctx, "at", second.Cursor, "", window); err != nil {
		t.Fatal(err)
	}
	if r = rec.last(t); r.url.String() != second.Cursor {
		t.Errorf("the delta link wasn't followed as it is: %s", r.url)
	}
	// A link that isn't Graph's is never followed; a delta link too old is 410 syncStateNotFound.
	if _, err := m.CalendarChanges(ctx, "at", "https://example.com/steal", "", window); err != ErrCursorExpired { //nolint:errorlint // its own sentinel
		t.Errorf("a foreign link: %v", err)
	}
	rec.answering(http.StatusGone, `{"error":{"code":"syncStateNotFound","message":"The sync state generation is not found."}}`)
	if _, err := m.CalendarChanges(ctx, "at", second.Cursor, "", window); err != ErrCursorExpired { //nolint:errorlint // its own sentinel
		t.Errorf("410: %v", err)
	}
	rec.last(t)

	// Writing an entry: events POST, PATCH and DELETE, their bodies event's, the marker a single-value property.
	out := OutEvent{Entry: "calentry_01kc54x3swfmn9p7jcbnq7z2mv", Title: "Furnace tune-up", Description: "Side door",
		Location: "14 Elm St", Start: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 18, 16, 0, 0, 0, time.UTC)}
	rec.answering(http.StatusCreated, `{"id":"AAMkNEW=","changeKey":"ck1","subject":"Furnace tune-up"}`)
	id, version, err := m.PutEvent(ctx, "at", "", out)
	if err != nil || id != "AAMkNEW=" || version != "ck1" {
		t.Fatalf("create: %s %s %v", id, version, err)
	}
	r = rec.last(t)
	o = s.check(t, r)
	s.reads(t, "event", o.response, reflect.TypeFor[graphEvent](), "@removed")
	var body map[string]any
	_ = json.Unmarshal(r.body, &body)
	if props, _ := body["singleValueExtendedProperties"].([]any); len(props) != 1 ||
		!strings.HasPrefix(str(obj(props[0])["id"]), "String {") {
		t.Errorf("the marker: %s", r.body)
	}
	rec.answering(http.StatusOK, `{"id":"AAMkNEW=","changeKey":"ck2"}`)
	if _, _, err := m.PutEvent(ctx, "at", "AAMkNEW=", out); err != nil {
		t.Fatal(err)
	}
	if r = rec.last(t); r.method != http.MethodPatch {
		t.Errorf("update is %s", r.method)
	}
	s.check(t, r)
	rec.answering(http.StatusNoContent, "")
	if err := m.DeleteEvent(ctx, "at", "AAMkNEW="); err != nil {
		t.Fatal(err)
	}
	s.check(t, rec.last(t))
	rec.answering(http.StatusNotFound, `{"error":{"code":"ErrorItemNotFound","message":"The specified object was not found in the store."}}`)
	if err := m.DeleteEvent(ctx, "at", "AAMkNEW="); err != nil {
		t.Errorf("deleting one gone: %v", err)
	}
	rec.last(t)

	// Notifications: a subscription to the account's events, its body and answer subscription's, for no longer than
	// Graph keeps one; then deleted.
	rec.answering(http.StatusCreated, `{"@odata.context":"https://graph.microsoft.com/v1.0/$metadata#subscriptions/$entity",`+
		`"id":"7f105c7d-2dc5-4530-97cd-4e7ae6534c07","resource":"me/events","changeType":"created,updated,deleted",`+
		`"clientState":"the-token","notificationUrl":"https://api.example.com/connection-notifications/c",`+
		`"expirationDateTime":"2026-12-12T09:30:00.0000000Z"}`)
	ch, err := m.Watch(ctx, "at", "https://api.example.com/connection-notifications/c", "the-token",
		time.Now().Add(7*24*time.Hour))
	if err != nil || ch.ID != "7f105c7d-2dc5-4530-97cd-4e7ae6534c07" ||
		!ch.Expires.Equal(time.Date(2026, 12, 12, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("subscribe: %+v %v", ch, err)
	}
	r = rec.last(t)
	o = s.check(t, r)
	s.reads(t, "subscription", o.response, reflect.TypeFor[graphSubscription]())
	var sub graphSubscription
	_ = json.Unmarshal(r.body, &sub)
	asked, _ := time.Parse(time.RFC3339, sub.ExpirationDateTime)
	if sub.Resource != "me/events" || sub.ClientState != "the-token" || asked.After(time.Now().Add(graphLongest)) {
		t.Errorf("subscribe sent %s", r.body)
	}
	rec.answering(http.StatusNoContent, "")
	if err := m.Unwatch(ctx, "at", ch); err != nil {
		t.Fatal(err)
	}
	s.check(t, rec.last(t))

	// Contacts: /me/contacts, selecting contact's fields, then its next link.
	rec.answering(http.StatusOK, sample(t, "graph-contacts.json"))
	list, next, err := m.Contacts(ctx, "at", "")
	if err != nil {
		t.Fatal(err)
	}
	r = rec.last(t)
	o = s.check(t, r)
	s.selected(t, r, "#/components/schemas/microsoft.graph.contact")
	s.reads(t, "contacts", o.response, reflect.TypeFor[struct {
		Value []struct {
			ID             string `json:"id"`
			DisplayName    string `json:"displayName"`
			EmailAddresses []struct {
				Address string `json:"address"`
			} `json:"emailAddresses"`
			MobilePhone    string   `json:"mobilePhone"`
			BusinessPhones []string `json:"businessPhones"`
			HomePhones     []string `json:"homePhones"`
			CompanyName    string   `json:"companyName"`
		} `json:"value"`
		NextLink string `json:"@odata.nextLink"`
	}]())
	if next == "" || len(list) != 2 {
		t.Fatalf("contacts: %d %q", len(list), next)
	}
	if c := list[0]; c != (ExternalContact{ExternalID: "AAMkAGI2THVSAAA=", Name: "Jordan Patel", Email: "jordan@example.com",
		Phone: "+1 555 0101", Company: "Bluebird Services"}) {
		t.Errorf("first: %+v", c)
	}
	if c := list[1]; c != (ExternalContact{ExternalID: "AAMkAGI2THVSAAB=", Name: "Sam Okafor", Phone: "+1 555 0102"}) {
		t.Errorf("second: %+v", c)
	}
	rec.answering(http.StatusOK, `{"value":[]}`)
	if _, _, err := m.Contacts(ctx, "at", next); err != nil {
		t.Fatal(err)
	}
	if r = rec.last(t); r.url.String() != next {
		t.Errorf("the next link wasn't followed as it is: %s", r.url)
	}

	// Asked to slow down, Graph says how long in Retry-After, and we wait that long.
	rec.mu.Lock()
	rec.answer = nil
	rec.mu.Unlock()
	slow := &recorder{}
	slowClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		res, _ := slow.RoundTrip(r)
		res.StatusCode = http.StatusTooManyRequests
		res.Header.Set("Retry-After", "7")
		return res, nil
	})}
	sm, _ := NewMicrosoftWith(contractApp, MicrosoftEndpoints("common"), slowClient).(*microsoft)
	if _, err := sm.CalendarChanges(context.Background(), "at", "", "", window); err == nil {
		t.Error("a 429 passed")
	} else if d, ok := retryAfter(err); !ok || d != 7*time.Second {
		t.Errorf("Retry-After: %v %v", d, ok)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// reporter is where a check says what it found: the test, or complaints, to prove a check finds what it should.
type reporter interface {
	Helper()
	Errorf(format string, args ...any)
}

type complaints []string

func (c *complaints) Helper() {}

func (c *complaints) Errorf(format string, args ...any) {
	*c = append(*c, fmt.Sprintf(format, args...))
}

// The checks find what they're for: a field the spec hasn't, sent or read, nested or not, is said; one it has isn't.
func TestContractChecksFindMismatches(t *testing.T) {
	t.Parallel()
	g, gs := googleSpec(t, googleCalendarSpec), microsoftSpec(t)
	event := map[string]any{"$ref": "Event"}
	for _, c := range []struct {
		name string
		s    spec
		body string
		want int
	}{
		{"google, as written", g, `{"summary":"x","start":{"dateTime":"t","timeZone":"UTC"},"extendedProperties":{"private":{"any":"v"}}}`, 0},
		{"google, a made-up field", g, `{"title":"x"}`, 1},
		{"google, a made-up nested field", g, `{"start":{"instant":"t"}}`, 1},
		{"google, in a list", g, `{"attendees":[{"self":true,"mood":"ok"}]}`, 1},
		{"graph, as written", gs, `{"subject":"x","body":{"contentType":"text","content":"y"},"singleValueExtendedProperties":[{"id":"i","value":"v"}]}`, 0},
		{"graph, a made-up field", gs, `{"title":"x"}`, 1},
		{"graph, a made-up nested field", gs, `{"location":{"name":"x"}}`, 1},
	} {
		var body any
		if err := json.Unmarshal([]byte(c.body), &body); err != nil {
			t.Fatal(err)
		}
		schema := event
		if c.s.name == graphSpec {
			schema = map[string]any{"$ref": "#/components/schemas/microsoft.graph.event"}
		}
		var got complaints
		c.s.fields(&got, "body", schema, body)
		if len(got) != c.want {
			t.Errorf("%s: %d complaints, want %d: %v", c.name, len(got), c.want, got)
		}
	}
	var got complaints
	g.reads(&got, "event", event, reflect.TypeFor[struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Start struct {
			Instant string `json:"instant"`
		} `json:"start"`
	}]())
	if len(got) != 2 {
		t.Errorf("reads: %v", got)
	}
	// An operation the spec hasn't, and a parameter it doesn't declare.
	u, _ := url.Parse("https://www.googleapis.com/calendar/v3/calendars/primary/agenda")
	if _, ok := g.operation(http.MethodGet, u); ok {
		t.Error("a made-up path matched an operation")
	}
	u, _ = url.Parse("https://www.googleapis.com/calendar/v3/calendars/primary/events")
	if o, ok := g.operation(http.MethodGet, u); !ok || slices.Contains(o.params, "since") || !slices.Contains(o.params, "syncToken") {
		t.Errorf("events.list's parameters: %v %v", ok, o.params)
	}
	u, _ = url.Parse("https://graph.microsoft.com/v1.0/me/calendarView/delta")
	if o, ok := gs.operation(http.MethodGet, u); !ok || !slices.Contains(o.params, "startDateTime") || slices.Contains(o.params, "since") {
		t.Errorf("delta's parameters: %v %v", ok, o.params)
	}
}
