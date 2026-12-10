package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/validation"
	"github.com/flagon-io/harbinger/internal/config"
)

type widget struct {
	Name  string `json:"name" minLength:"1" example:"Sprocket"`
	Parts []struct {
		Count int `json:"count" minimum:"1" example:"2"`
	} `json:"parts"`
}

// testSites is the rest of a test's install: an app, and docs.
var testSites = config.Sites{App: "https://app.example.test", Docs: "https://docs.example.test"}

// testAPI has one operation that validates a body, and one that fails with a cause the caller mustn't see.
func testAPI(publicURL string) *http.ServeMux { return testAPIIn(publicURL, testSites) }

func testAPIIn(publicURL string, sites config.Sites) *http.ServeMux {
	mux := http.NewServeMux()
	api := New(mux, publicURL, sites)
	huma.Register(api, op("create-widget", http.MethodPost, "/widgets"),
		func(context.Context, *struct{ Body widget }) (*struct{}, error) { return nil, nil })
	huma.Register(api, op("list-widgets", http.MethodGet, "/widgets"),
		func(context.Context, *struct{}) (*struct{}, error) {
			return nil, errors.New("dial tcp 10.0.0.7:5432: password authentication failed for user harbinger_app")
		})
	huma.Register(api, op("get-widget", http.MethodGet, "/widgets/{widgetId}"),
		func(context.Context, *struct {
			ID string `path:"widgetId"`
		}) (*struct{}, error) {
			return nil, huma.Error404NotFound("There's no such widget.")
		})
	return mux
}

func op(id, method, path string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: path, Summary: id, Description: "For a test."}
}

// An operation without a summary or a description stops the API from starting.
func TestOperationsAreDocumented(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("registered an undocumented operation")
		}
	}()
	huma.Register(New(http.NewServeMux(), "", testSites), huma.Operation{OperationID: "x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}

// Every body an operation takes or answers with has an example, on the media type or on every field, nested ones
// included, or the API doesn't start.
func TestBodiesHaveExamples(t *testing.T) {
	t.Parallel()
	type bare struct {
		Name string `json:"name"`
	}
	type nested struct {
		Name  string `json:"name" example:"Sprocket"`
		Parts []bare `json:"parts"`
	}
	registers := func(register func(huma.API)) bool {
		t.Helper()
		defer func() { _ = recover() }()
		register(New(http.NewServeMux(), "", testSites))
		return true
	}
	for name, c := range map[string]struct {
		register func(huma.API)
		ok       bool
	}{
		"every field has one": {func(api huma.API) {
			huma.Register(api, op("a", http.MethodPost, "/a"),
				func(context.Context, *struct{ Body widget }) (*struct{ Body widget }, error) { return nil, nil })
		}, true},
		"a request body without": {func(api huma.API) {
			huma.Register(api, op("a", http.MethodPost, "/a"),
				func(context.Context, *struct{ Body bare }) (*struct{}, error) { return nil, nil })
		}, false},
		"a response body without": {func(api huma.API) {
			huma.Register(api, op("a", http.MethodGet, "/a"),
				func(context.Context, *struct{}) (*struct{ Body bare }, error) { return nil, nil })
		}, false},
		"a nested field without": {func(api huma.API) {
			huma.Register(api, op("a", http.MethodGet, "/a"),
				func(context.Context, *struct{}) (*struct{ Body nested }, error) { return nil, nil })
		}, false},
		"the media type's own": {func(api huma.API) {
			o := op("a", http.MethodGet, "/a")
			o.Responses = map[string]*huma.Response{"200": {Description: "A bare one.",
				Content: map[string]*huma.MediaType{"application/json": {Example: map[string]string{"name": "x"}}}}}
			huma.Register(api, o, func(context.Context, *struct{}) (*struct{ Body bare }, error) { return nil, nil })
		}, true},
	} {
		if got := registers(c.register); got != c.ok {
			t.Errorf("%s: registered %v, want %v", name, got, c.ok)
		}
	}
}

func send(h http.Handler, method, path, body string) (*httptest.ResponseRecorder, Error) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var e Error
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	return rec, e
}

// Every error, whoever writes it, is {message, errors}: fields by dot path, never the values sent.
func TestErrorShape(t *testing.T) {
	t.Parallel()
	h := testAPI("")
	cases := []struct {
		name, body string
		status     int
		errors     map[string][]string
	}{
		{"invalid values", `{"name":"","parts":[{"count":0}]}`, http.StatusUnprocessableEntity, map[string][]string{
			"name": {"The name must be at least 1 character."}, "parts.0.count": {"The count must be at least 1."},
		}},
		{"a missing field", `{"parts":[]}`, http.StatusUnprocessableEntity, map[string][]string{
			"name": {"The name is required."},
		}},
		{"an unknown field", `{"name":"a","parts":[],"secret":"hunter2"}`, http.StatusUnprocessableEntity,
			map[string][]string{"secret": {"The secret isn't a field this request takes."}}},
		{"a field named in another case", `{"Name":"a","parts":[]}`, http.StatusUnprocessableEntity,
			map[string][]string{"Name": {"The Name isn't a field this request takes."},
				"name": {"The name is required."}}},
		{"a field named twice", `{"name":"a","name":"b","parts":[]}`, http.StatusBadRequest, nil},
		{"not JSON", `{"name":`, http.StatusBadRequest, nil},
		{"no body", ``, http.StatusBadRequest, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rec, e := send(h, http.MethodPost, "/widgets", c.body)
			if rec.Code != c.status || e.Message == "" || !reflect.DeepEqual(e.Errors, c.errors) {
				t.Errorf("%d %s, want %d with errors %v", rec.Code, rec.Body, c.status, c.errors)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type %q", ct)
			}
			if strings.Contains(rec.Body.String(), "hunter2") {
				t.Errorf("echoed the input: %s", rec.Body)
			}
		})
	}
}

// An empty list is [], never null, whether the operation made it or left it nil: in a body, and as the body.
func TestEmptyListsAreEmpty(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	api := New(mux, "", testSites)
	huma.Register(api, op("get-widget", http.MethodGet, "/widget"),
		func(context.Context, *struct{}) (*struct{ Body widget }, error) {
			return &struct{ Body widget }{Body: widget{Name: "Sprocket"}}, nil
		})
	huma.Register(api, op("list-widgets", http.MethodGet, "/widgets"),
		func(context.Context, *struct{}) (*struct{ Body []widget }, error) {
			return &struct{ Body []widget }{}, nil
		})
	for path, want := range map[string]string{"/widget": `{"name":"Sprocket","parts":[]}`, "/widgets": `[]`} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
			t.Errorf("GET %s: %d %s, want %s", path, rec.Code, got, want)
		}
	}
}

// A body that isn't an object is wrong as a whole: the message says so, with no field to name.
func TestWholeBodyError(t *testing.T) {
	t.Parallel()
	rec, e := send(testAPI(""), http.MethodPost, "/widgets", `[]`)
	if rec.Code != http.StatusUnprocessableEntity || e.Errors != nil || e.Message != "The request body must be an object." {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// A 500's cause is for our logs: the caller gets a generic message, and nothing of the cause.
func TestServerErrorHidesItsCause(t *testing.T) {
	t.Parallel()
	rec, e := send(testAPI(""), http.MethodGet, "/widgets", "")
	if rec.Code != http.StatusInternalServerError || e.Message == "" || e.Errors != nil ||
		strings.Contains(rec.Body.String(), "10.0.0.7") || strings.Contains(rec.Body.String(), "harbinger_app") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// An operation's own error is written as it was made.
func TestOperationError(t *testing.T) {
	t.Parallel()
	rec, e := send(testAPI(""), http.MethodGet, "/widgets/abc", "")
	if rec.Code != http.StatusNotFound || e.Message != "There's no such widget." {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// The root links to every GET route by its operation's name, the document and the reference, at the public URL.
func TestRoot(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	testAPI("https://api.example.test/").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	var links map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &links); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := map[string]string{
		"widgets_url": "https://api.example.test/widgets",
		"widget_url":  "https://api.example.test/widgets/{widgetId}",
		"openapi_url": "https://api.example.test/openapi.json",
		"docs_url":    "https://docs.example.test/api/reference",
	}
	if !reflect.DeepEqual(links, want) {
		t.Errorf("GET /: %v, want %v", links, want)
	}
}

// An install without docs has no reference to link: the OpenAPI document is it, and the root names nothing else.
func TestRootWithoutDocs(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	testAPIIn("https://api.example.test", config.Sites{App: "https://app.example.test"}).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	var links map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &links); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if _, ok := links["docs_url"]; ok || links["openapi_url"] != "https://api.example.test/openapi.json" {
		t.Errorf("GET / without docs: %v", links)
	}
}

// The root is the root alone: the operation at / doesn't answer every other path.
func TestRootIsOnlyTheRoot(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	testAPI("").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /nope: %d %s", rec.Code, rec.Body)
	}
}

// The document is served, with the public URL as its server, and errors' schema is the API's shape.
func TestOpenAPIDocument(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	testAPI("https://api.example.test").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, OpenAPIPath+".json", nil))
	var doc struct {
		Servers []struct {
			URL string `json:"url"`
		} `json:"servers"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d: %v", rec.Code, err)
	}
	if len(doc.Servers) != 1 || doc.Servers[0].URL != "https://api.example.test" {
		t.Errorf("servers %+v", doc.Servers)
	}
	props := doc.Components.Schemas["Error"].Properties
	if len(props) != 2 || props["message"] == nil || props["errors"] == nil {
		t.Errorf("the Error schema: %v", props)
	}
	if strings.Contains(rec.Body.String(), "$schema") {
		t.Error("bodies would carry $schema")
	}
}

// The document names whoever runs the install as its contact, from its settings: its site, or with none, its app. It
// names no one else, its examples included.
func TestOpenAPIDocumentNamesTheInstall(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		sites config.Sites
		want  string
	}{
		{config.Sites{App: "https://app.example.test", Site: "https://example.test"}, "https://example.test"},
		{config.Sites{App: "https://app.example.test"}, "https://app.example.test"},
	} {
		rec := httptest.NewRecorder()
		testAPIIn("https://api.example.test", tc.sites).
			ServeHTTP(rec, httptest.NewRequest(http.MethodGet, OpenAPIPath+".json", nil))
		var doc struct {
			Info struct {
				Contact map[string]string `json:"contact"`
			} `json:"info"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%d: %v", rec.Code, err)
		}
		if !reflect.DeepEqual(doc.Info.Contact, map[string]string{"url": tc.want}) {
			t.Errorf("%+v: contact %v, want %s", tc.sites, doc.Info.Contact, tc.want)
		}
		if strings.Contains(rec.Body.String(), "useharbinger") || strings.Contains(rec.Body.String(), "Flagon") {
			t.Errorf("%+v: the document names another install", tc.sites)
		}
	}
}

func TestFieldPath(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"body.items[3].tags":     "items.3.tags",
		"body.a[0].b[12].c":      "a.0.b.12.c",
		"path.noteId":            "noteId",
		"query.limit":            "limit",
		"header.Idempotency-Key": "Idempotency-Key",
		"body":                   "",
	} {
		if got := fieldPath(in); got != want {
			t.Errorf("fieldPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// Each message is a sentence naming its field, and never repeats a parser's error, which can quote the input.
func TestSentences(t *testing.T) {
	t.Parallel()
	leak := errors.New(`invalid UUID "hunter2"`)
	for _, c := range []struct{ field, msg, want string }{
		{"items.0.quantity", fmt.Sprintf(validation.MsgExpectedMinimumNumber, 1), "The quantity must be at least 1."},
		{"first_name", fmt.Sprintf(validation.MsgExpectedMinLength, 1), "The first name must be at least 1 character."},
		{"tags.2", validation.MsgExpectedString, "This item must be text."},
		{"", validation.MsgExpectedObject, "The request body must be an object."},
		{"owner_id", fmt.Sprintf(validation.MsgExpectedRFC4122UUID, leak), "The owner id must be a UUID."},
		{"email", fmt.Sprintf(validation.MsgExpectedRFC5322Email, leak), "The email must be an email address."},
	} {
		if got := sentence(c.field, c.msg); got != c.want {
			t.Errorf("sentence(%q, %q) = %q, want %q", c.field, c.msg, got, c.want)
		}
	}
}

// Without a resource there's no metadata to name, and a challenge names none.
func TestChallengeWithoutMetadata(t *testing.T) {
	t.Parallel()
	if got := ResourceMetadataURL(""); got != "" {
		t.Errorf("ResourceMetadataURL(\"\") = %q, want none", got)
	}
	if Challenge("", true) != `Bearer realm="harbinger", error="invalid_token"` {
		t.Errorf("without a public URL: %s", Challenge("", true))
	}
}

// A resource's metadata is at the well-known path on its own host, followed by its path, if it has one (RFC 9728).
func TestResourceMetadataURL(t *testing.T) {
	t.Parallel()
	for resource, want := range map[string]string{
		"https://mcp.useharbinger.com":  "https://mcp.useharbinger.com/.well-known/oauth-protected-resource",
		"https://api.useharbinger.com/": "https://api.useharbinger.com/.well-known/oauth-protected-resource",
		"http://localhost:8080/mcp":     "http://localhost:8080/.well-known/oauth-protected-resource/mcp",
	} {
		if got := ResourceMetadataURL(resource); got != want {
			t.Errorf("ResourceMetadataURL(%q) = %q, want %q", resource, got, want)
		}
	}
}

// A query parameter the operation doesn't take is 422, naming it, never quietly ignored.
func TestUnknownQueryParameters(t *testing.T) {
	t.Parallel()
	rec, e := send(testAPI(""), http.MethodGet, "/widgets/w1?colour=red", "")
	if rec.Code != http.StatusUnprocessableEntity || len(e.Errors["colour"]) != 1 {
		t.Errorf("an unknown query parameter: %d %s, want 422 naming colour", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "red") {
		t.Errorf("the value was echoed: %s", rec.Body)
	}
}

// An Accept the API can't produce is 406, in the error shape as JSON; one that takes JSON, or anything, gets it.
func TestAccept(t *testing.T) {
	t.Parallel()
	h := testAPI("")
	for accept, want := range map[string]int{
		"":                                   http.StatusNotFound,
		"application/json":                   http.StatusNotFound,
		"application/json; charset=utf-8":    http.StatusNotFound,
		"*/*":                                http.StatusNotFound,
		"application/*":                      http.StatusNotFound,
		"text/html, */*;q=0.8":               http.StatusNotFound,
		"text/html":                          http.StatusNotAcceptable,
		"application/xml":                    http.StatusNotAcceptable,
		"text/html, */*;q=0":                 http.StatusNotAcceptable,
		"application/xml, application/*;q=0": http.StatusNotAcceptable,
	} {
		req := httptest.NewRequest(http.MethodGet, "/widgets/w1", nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var e Error
		if rec.Code != want || rec.Header().Get("Content-Type") != "application/json" ||
			json.Unmarshal(rec.Body.Bytes(), &e) != nil || e.Message == "" {
			t.Errorf("Accept %q: %d %q %s, want %d in the error shape", accept, rec.Code,
				rec.Header().Get("Content-Type"), rec.Body, want)
		}
	}
}

// An operation that declares a media type of its own (a stream of server-sent events) answers a request accepting it,
// as the app asks for the assistant's reply; its errors are still JSON, and a type it doesn't declare is still 406.
func TestAcceptAnOperationsOwnMediaType(t *testing.T) {
	t.Parallel()
	const doneEvent = "event: done\ndata: {}\n\n"
	mux := http.NewServeMux()
	api := New(mux, "", testSites)
	stream := op("stream-widget", http.MethodGet, "/widgets/{widgetId}/stream")
	stream.Responses = map[string]*huma.Response{"200": {Description: "Events.", Content: map[string]*huma.MediaType{
		"text/event-stream": {Schema: &huma.Schema{Type: huma.TypeString}, Example: doneEvent},
	}}}
	huma.Register(api, stream, func(_ context.Context, in *struct {
		ID string `path:"widgetId"`
	}) (*huma.StreamResponse, error) {
		if in.ID != "w1" {
			return nil, huma.Error404NotFound("There's no such widget.")
		}
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			ctx.SetHeader("Content-Type", "text/event-stream")
			_, _ = ctx.BodyWriter().Write([]byte(doneEvent))
		}}, nil
	})
	for _, tc := range []struct {
		widget, accept, wantType string
		want                     int
	}{
		{"w1", "text/event-stream", "text/event-stream", http.StatusOK},
		{"w1", "text/*", "text/event-stream", http.StatusOK},
		{"w1", "text/event-stream, application/json;q=0.5", "text/event-stream", http.StatusOK},
		{"w1", "", "text/event-stream", http.StatusOK},
		{"w2", "text/event-stream", "application/json", http.StatusNotFound},
		{"w1", "text/event-stream;q=0", "application/json", http.StatusNotAcceptable},
		{"w1", "text/html", "application/json", http.StatusNotAcceptable},
	} {
		req := httptest.NewRequest(http.MethodGet, "/widgets/"+tc.widget+"/stream", nil)
		if tc.accept != "" {
			req.Header.Set("Accept", tc.accept)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.want || !strings.HasPrefix(rec.Header().Get("Content-Type"), tc.wantType) {
			t.Errorf("%s with Accept %q: %d %q %s, want %d %s", tc.widget, tc.accept, rec.Code,
				rec.Header().Get("Content-Type"), rec.Body, tc.want, tc.wantType)
		}
	}
	// A request accepting nothing it declares still gets the API's own JSON on an operation that answers JSON.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/widgets/w1", nil)
	req.Header.Set("Accept", "text/event-stream")
	testAPI("").ServeHTTP(rec, req)
	if rec.Code != http.StatusNotAcceptable {
		t.Errorf("text/event-stream on a JSON operation: %d, want 406", rec.Code)
	}
}

// InWorkspace declares the very parameter the edge reads, so an operation embedding it documents the path it's served
// at: a struct tag can't name the constant, so this holds them together.
func TestInWorkspaceDeclaresTheParam(t *testing.T) {
	t.Parallel()
	field, _ := reflect.TypeFor[InWorkspace]().FieldByName("WorkspaceID")
	if got := field.Tag.Get("path"); got != WorkspaceParam {
		t.Errorf("InWorkspace's path parameter is %q, want %q", got, WorkspaceParam)
	}
}
