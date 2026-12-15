package main

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/services/customers"
	"github.com/flagon-io/harbinger/services/example"
	"github.com/flagon-io/harbinger/services/identity"
	"github.com/flagon-io/harbinger/services/sales"
)

// The API's house rules, checked over the document it serves (and the example's operations, which every service is
// copied from), so a new operation can't quietly break one. They're the playbook's API conventions, as a test.
func TestOpenAPIHouseRules(t *testing.T) {
	t.Parallel()
	services := append(newPlatform(nil, nil, identity.PwnedPasswords{}).hosts(), service.Service(example.New(nil)))
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{}, services...)
	doc := h.OpenAPI()
	reg := doc.Components.Schemas
	// Each top-level name is given out once (httpapi.Resources); server.New has refused a service's operation under
	// another's.
	if err := httpapi.Resources.Check(); err != nil {
		t.Error(err)
	}
	for _, path := range slices.Sorted(maps.Keys(doc.Paths)) {
		checkPath(t, path)
		if _, ok := httpapi.Resources.Of(path); !ok && path != "/" {
			t.Errorf("%s: under no name given out (httpapi.Resources)", path)
		}
		item := doc.Paths[path]
		for _, op := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Patch,
			httpapi.QueryOf(item)} {
			if op == nil || op.Hidden {
				continue
			}
			name := op.Method + " " + path
			if op.Summary == "" || op.Description == "" {
				t.Errorf("%s: needs a summary and a description", name)
			}
			checkSecurity(t, doc, name, op)
			checkParameters(t, reg, name, op)
			checkBodies(t, reg, name, op)
			if isList(op) {
				checkPaginated(t, name, op)
			}
			if op.Method == http.MethodPost && !idempotency.AcceptsKeys(op) && !postsWithoutKeys[op.OperationID] {
				t.Errorf("%s: a POST that creates accepts Idempotency-Key (idempotency.Keys.Accept)", name)
			}
		}
	}
	for _, problem := range objectListProblems(doc, services) {
		t.Error(problem)
	}
	// A workspace's own objects are no service's to declare: the records service's list of many takes each one's.
	if !slices.ContainsFunc(slices.Collect(maps.Values(doc.Paths)), func(item *huma.PathItem) bool {
		return item.Get != nil && httpapi.ObjectOf(item.Get) == fields.CustomNamespace+".*"
	}) {
		t.Error("custom.*: no list takes a workspace's own objects' filter: the records service's, through filter.List")
	}
	names := map[string]bool{}
	for _, svc := range services {
		names[svc.Name()] = true
	}
	for _, name := range slices.Sorted(maps.Keys(reg.Map())) {
		checkSchemaName(t, reg, names, name)
		checkFields(t, reg, name, reg.Map()[name])
	}
}

// listsWithoutFilters are the objects whose list doesn't go through internal/filter yet, and why. Every other
// object's does.
var listsWithoutFilters = map[string]string{
	"customers.customer": "its list moves onto filter.List with its own filterable fields, in a change of its own",
	"fieldservice.job":   "its list moves onto filter.List with its own filterable fields, in a change of its own",
}

// objectListProblems: every object a service declares has its list (internal/filter's filter.List): a GET naming
// the object (httpapi.ObjectExtension) that takes the sort and pages, its path's QUERY taking filter's body, the
// filter and the sort, and its stored query's GET beside it; and so does every list of many objects (custom.*, the
// workspace's own objects', whose definitions no service declares). The house rule of docs/engineering/filters.md.
func objectListProblems(doc *huma.OpenAPI, services []service.Service) []string {
	var problems []string
	lists := map[string]string{}
	for path, item := range doc.Paths {
		if item.Get != nil && httpapi.ObjectOf(item.Get) != "" {
			lists[httpapi.ObjectOf(item.Get)] = path
		}
	}
	query := doc.Components.Schemas.Schema(reflect.TypeFor[filter.Query](), true, "")
	takesFilter := func(path string) {
		item := doc.Paths[path]
		if !slices.ContainsFunc(item.Get.Parameters, func(p *huma.Param) bool {
			return p.In == "query" && p.Name == "sort"
		}) {
			problems = append(problems, "GET "+path+": an object's list takes sort")
		}
		q := httpapi.QueryOf(item)
		if q == nil || q.RequestBody == nil || q.RequestBody.Content["application/json"] == nil ||
			q.RequestBody.Content["application/json"].Schema.Ref != query.Ref {
			problems = append(problems, path+": an object's list takes QUERY with the filter and sort "+
				"(filter.Query)")
		}
		if !slices.ContainsFunc(item.Get.Parameters, func(p *huma.Param) bool {
			return p.In == "query" && p.Name == "query_id"
		}) {
			problems = append(problems, "GET "+path+": an object's list runs its stored queries (query_id)")
		}
	}
	for _, svc := range services {
		o, ok := svc.(service.Objects)
		if !ok {
			continue
		}
		_, objs := o.Objects()
		for _, obj := range objs {
			path, ok := lists[obj.Key]
			if _, exempt := listsWithoutFilters[obj.Key]; exempt {
				if ok {
					problems = append(problems, obj.Key+": its list goes through filter.List: take it out of "+
						"listsWithoutFilters")
				}
				continue
			}
			if !ok {
				problems = append(problems, obj.Key+": no list takes its filter: register it with filter.List")
				continue
			}
			takesFilter(path)
		}
	}
	for key, path := range lists {
		if strings.HasSuffix(key, ".*") {
			takesFilter(path)
		}
	}
	if s := doc.Components.Schemas.SchemaFromRef(query.Ref); s == nil || s.Properties["filter"] == nil ||
		s.Properties["sort"] == nil {
		problems = append(problems, "filter.Query: want the filter and the sort")
	}
	return problems
}

// plainList is a service whose object's list is a plain GET, not filter.List's.
type plainList struct{ *example.Service }

func (plainList) Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-notes", Method: http.MethodGet,
		Path: "/workspaces/{workspaceId}/notes", Summary: "List notes", Description: "Notes."},
		func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}

// The house rule catches an object's list that doesn't take the filter.
func TestAnObjectsListTakesTheFilter(t *testing.T) {
	t.Parallel()
	for name, svc := range map[string]service.Service{"filter.List": example.New(nil),
		"a plain GET": plainList{example.New(nil)}} {
		api := httpapi.New(http.NewServeMux(), "", config.Sites{})
		svc.Register(api)
		problems := objectListProblems(api.OpenAPI(), []service.Service{svc})
		if (len(problems) == 0) != (name == "filter.List") {
			t.Errorf("%s: %v", name, problems)
		}
	}
}

// schemaName is a schema's name: a service's, then the type's (customers.Customer), or the platform's type's alone
// (Error).
var schemaName = regexp.MustCompile(`^(?:([a-z][a-z0-9-]*)\.)?[A-Z][A-Za-z0-9]*$`)

// checkSchemaName: every schema is named for its service (httpapi.SchemaName), one that's in the API, or is the
// platform's; and none is Huma's numbered fallback for two types with no name given the same one (CreateInputBody1),
// which would name a schema by the order the services registered in.
func checkSchemaName(t *testing.T, reg huma.Registry, services map[string]bool, name string) {
	t.Helper()
	m := schemaName.FindStringSubmatch(name)
	switch {
	case m == nil:
		t.Errorf("schema %s: named neither <service>.<Type> nor <Type> (httpapi.SchemaName)", name)
	case m[1] != "" && !services[m[1]]:
		t.Errorf("schema %s: names %q, which isn't a service in the API", name, m[1])
	case strings.TrimRight(name, "0123456789") != name && reg.Map()[strings.TrimRight(name, "0123456789")] != nil:
		t.Errorf("schema %s: two types with no name share %s's; name one", name, strings.TrimRight(name, "0123456789"))
	}
}

// Two services' types of the same name are two schemas, each named for its service, never a collision: one service
// can't take a name from another, or stop the API starting by reusing it.
func TestSchemaNamesAreTheServices(t *testing.T) {
	t.Parallel()
	reg := httpapi.NewRegistry()
	a := reg.Schema(reflect.TypeFor[customers.Service](), true, "")
	b := reg.Schema(reflect.TypeFor[sales.Service](), true, "")
	if a.Ref != httpapi.SchemaPrefix+"customers.Service" || b.Ref != httpapi.SchemaPrefix+"sales.Service" {
		t.Errorf("refs %q and %q", a.Ref, b.Ref)
	}

	// A type with no name, an operation's Body, is the service's that registers the operation.
	api := httpapi.New(http.NewServeMux(), "", config.Sites{})
	example.New(nil).Register(api)
	if api.OpenAPI().Components.Schemas.Map()["example.CreateNoteInputBody"] == nil {
		t.Errorf("example's body: %v", slices.Sorted(maps.Keys(api.OpenAPI().Components.Schemas.Map())))
	}
}

// postsWithoutKeys are the POSTs that don't take an Idempotency-Key, and why.
var postsWithoutKeys = map[string]bool{
	// Its answer is a stream, the assistant's reply as it's written, which a key can't keep to replay; and a retry is
	// another message in the conversation, the person's to send, counted against their limit.
	"create-conversation-message": true,
	// Locking a locked account leaves it as it was, and the operator's confirmation it takes is good once: a retry
	// asks for another.
	"create-operator-person-lock": true,
	// The operator's confirmation it takes is good once, so it's never replayed: a retry asks for another, and makes
	// the grant again, ending the one before, which leaves the workspace as one grant would.
	"create-operator-complimentary-grant": true,
	// Its answer carries a session's token, which a key would keep, to replay; and a retried sign-in is harmless: it
	// starts another session.
	"create-session": true,
	// It makes nothing: it answers whether an address's domain has single sign-on, the same every time.
	"create-sso-discovery": true,
	// It makes nothing: it answers which addresses are in an area, posted for the area's size.
	"search-addresses": true,
	// It makes nothing: it answers what the official catalog recommends for the answers given, the same every time.
	"create-setup-recommendation": true,
	// Verifying a verified address answers as verifying it did, so a retry is safe without a key.
	"create-current-user-email-verification": true,
	// TODO: accept keys here once identity's rework lands; it shares its claim with POST /sign-ups, which does.
	"create-sign-in-code": true,
	// A call to an app's tool is the app's to make idempotent, on its own servers: Harbinger keeps no answer of an
	// app's, and passes the call on as asked, each written to the security log.
	"create-tool-call": true,
	// A retry keeps another request, for 10 minutes, harmless: only the one a decision names is used.
	"create-authorization-request": true,
	// Its answer carries a code, which a key would keep, to replay; and the first decision uses its request up, so a
	// retry is 404.
	"create-authorization-request-decision": true,
	// The payment provider's event carries its own ID, and handling it twice leaves things as once.
	"create-billing-event": true,
	// A calendar provider's notification only queues a sync, which a second queues no second of.
	"create-connection-notification": true,
	// Its answer is the person's whole account, built afresh and kept nowhere: a key would keep a copy of it to
	// replay, and a retry is only another export.
	"create-current-user-export": true,
	// Its answer is a link that reads a workspace's whole archive, which a key would keep to replay; and a retry only
	// makes another link, recorded as the first was.
	"create-workspace-export-download": true,
	// Each starts one phase of an import, a change of its state that a retry can't make twice: while the phase runs,
	// or once it's done, asking again is 409.
	"create-workspace-import-check":       true,
	"create-workspace-import-application": true,
	"create-workspace-import-undo":        true,
	// A retry opens another of the provider's hosted pages, harmless: only one finished puts a payment method on file,
	// and its answer, the page's address, isn't worth keeping.
	"create-workspace-payment-method-setup": true,
	// Its answer carries the browser's binding, a secret a key would keep; and a retry only starts another sign-in,
	// which nobody finishes.
	"create-sso-sign-in": true,
	// Its answer carries a session's token, and the sign-in it finishes is used up by the first try: a retry is 422.
	"create-sso-callback": true,
	// Its answer carries a session's token, and the recovery code it spends is good once.
	"create-sso-recovery-session": true,
	// Its answer is the owner's recovery codes, which a key would keep; a retry makes new ones, replacing those.
	"create-workspace-sso-connection-recovery-code": true,
	// A registration's challenge is good once, for five minutes: a retry starts another, harmless, and only the one a
	// key answers is used.
	"create-passkey-registration": true,
	// The registration it finishes is used up by the first try, so a retry is 422, and adds no second key.
	"create-passkey": true,
	// A retry starts another sign-in challenge, which nobody answers.
	"create-operator-sign-in-challenge": true,
	// Its answer carries an operator session's token, which a key would keep, to replay; and the challenge it answers
	// is used up by the first try.
	"create-operator-session": true,
	// A retry makes another challenge, good once for two minutes: only the one a key answers confirms anything.
	"create-operator-confirmation": true,
	// A test or a check makes nothing to keep: a retry runs it again, which its limit counts.
	"test-workspace-directory-sync": true,
	"create-workspace-domain-check": true,
	"create-payment-account-test":   true,
	// A payment provider's event carries its own ID, and handling it twice leaves things as once.
	"create-payment-event": true,
	// A customer's answer to a quote, by its link, with no session: a key is kept in a workspace, which only the link
	// names, and answering again as before answers with the quote as it is, changing nothing.
	"accept-quote":  true,
	"decline-quote": true,
}

// publicOperations are those anyone may call, declaring no Security, and why. Every other operation declares the
// credentials it takes (auth.User, auth.SessionOnly).
var publicOperations = map[string]bool{
	"get-root":            true, // where a caller starts
	"list-permissions":    true, // what a role is made of: the install's catalog, the same for everyone
	"create-sign-in-code": true, // the way in
	"create-sign-up":      true,
	"create-session":      true,
	// Signing in through a workspace's single sign-on: the way in for those whose provider proves who they are.
	"create-sso-sign-in":  true,
	"create-sso-callback": true,
	// Whether an address's domain signs in through single sign-on: asked as it's typed, before anyone's signed in.
	"create-sso-discovery": true,
	// A connection's public key, for its identity provider to fetch: a provider has no credential of ours.
	"get-sso-connection-keys": true,
	"list-scopes":             true, // what a token can hold, before anyone makes one
	// The kinds of field an object can have, and each one's settings: the same for everyone.
	"list-field-types": true,
	// The marketplace's categories, and how many listings each holds: the same for everyone.
	"list-listing-categories": true,
	// What a webhook can be sent, before anyone adds one: the same for everyone.
	"list-webhook-event-types": true,
	// The payment provider's, proven by its signature over the event, not by a credential.
	"create-billing-event": true,
	// A workspace's payment provider's, proven by its signature over the event with the account's own secret.
	"create-payment-event": true,
	// A calendar provider's, proven by its channel's token, not by a credential.
	"create-connection-notification": true,
	// Signing in to the operators' console: a passkey proves who it is, and the console's gate stands in front.
	"create-operator-sign-in-challenge": true,
	"create-operator-session":           true,
	// A quote as its customer opens it, and their answer: the link's unguessable token proves they were sent it, and a
	// customer has no account.
	"get-quote-link": true,
	"accept-quote":   true,
	"decline-quote":  true,
}

// checkSecurity: every operation declares who may call it, or is public by name; each scheme it names is the
// document's, and every scope a token needs is in the catalog (internal/scope) and one a token can hold.
func checkSecurity(t *testing.T, doc *huma.OpenAPI, name string, op *huma.Operation) {
	t.Helper()
	req := auth.Required(op.Security)
	if req.Declared() == publicOperations[op.OperationID] {
		t.Errorf("%s: declares a caller: %v; public by name (publicOperations): %v; want exactly one", name,
			req.Declared(), publicOperations[op.OperationID])
	}
	for _, kind := range req.Kinds {
		if doc.Components.SecuritySchemes[string(kind)] == nil {
			t.Errorf("%s: takes %q, which isn't a security scheme of the document", name, kind)
		}
	}
	if req.Takes(credential.PersonalAccessToken) && len(req.Scopes[credential.PersonalAccessToken]) == 0 {
		t.Errorf("%s: takes a token needing no scope: name the scopes it needs", name)
	}
	for kind, scopes := range req.Scopes {
		if kind == credential.OperatorSession {
			// An operator session's are roles, not scopes, which auth.Operator checks as the API starts.
			continue
		}
		for _, s := range scopes {
			if !scope.Holds(kind, s) {
				t.Errorf("%s: needs %q of a %s, which isn't a scope it can hold (internal/scope)", name, s, kind)
			}
		}
	}
}

var (
	kebab       = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	snake       = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	placeholder = regexp.MustCompile(`^\{[a-z][a-zA-Z0-9]*Id\}$`)
	// singletons are the path segments that name one thing, not a collection: the caller's own (/users/me), the
	// session a request carries (/sessions/current), a person's one password (/users/me/password), a workspace's
	// one single sign-on connection (/workspaces/{workspaceId}/sso-connection), its one AI policy
	// (/workspaces/{workspaceId}/ai-policy), its one setup plan (/workspaces/{workspaceId}/setup-plan), a job's one
	// visit (/workspaces/{workspaceId}/jobs/{jobId}/visit), a route plan's one application
	// (/workspaces/{workspaceId}/route-plans/{routePlanId}/application), and the operators' console's own operations
	// (/operator/people), which are its namespace, not a collection; and a file's link to its bytes
	// (/workspaces/{workspaceId}/files/{fileId}/link).
	singletons = []string{"me", "current", "password", "sso-connection", "ai-policy", "setup-plan", "visit",
		"application", "operator", "link"}
	// irregularPlurals are plural nouns that don't end in s.
	irregularPlurals = []string{"people"}
	// files are the path segments naming a file a GET answers with in a format of its own, by its format's extension,
	// last in their paths: a jurisdiction's application records as CSV (/application-records/report.csv).
	files = []string{"report.csv"}
)

// checkPath: plural kebab-case nouns, and placeholders in camelCase, the resource's name plus Id ({noteId}).
func checkPath(t *testing.T, path string) {
	t.Helper()
	if path == "/" {
		return
	}
	for seg := range strings.SplitSeq(strings.TrimPrefix(path, "/"), "/") {
		switch {
		case slices.Contains(files, seg):
			if !strings.HasSuffix(path, "/"+seg) {
				t.Errorf("%s: file %q is last in its path", path, seg)
			}
		case strings.HasPrefix(seg, "{"):
			if !placeholder.MatchString(seg) {
				t.Errorf("%s: placeholder %s isn't the resource's name plus Id, in camelCase ({noteId})", path, seg)
			}
		case !kebab.MatchString(seg):
			t.Errorf("%s: segment %q isn't kebab-case", path, seg)
		case !strings.HasSuffix(seg, "s") && !slices.Contains(singletons, seg) && !slices.Contains(irregularPlurals, seg):
			t.Errorf("%s: segment %q isn't a plural noun", path, seg)
		}
	}
}

// checkParameters: query parameters in snake_case, and every example valid against its parameter's schema.
func checkParameters(t *testing.T, reg huma.Registry, name string, op *huma.Operation) {
	t.Helper()
	for _, p := range op.Parameters {
		if p.In == "query" && !snake.MatchString(p.Name) {
			t.Errorf("%s: query parameter %q isn't snake_case", name, p.Name)
		}
		if p.Example != nil && p.Schema != nil {
			validate(t, reg, name+" parameter "+p.Name, p.Schema, p.Example, huma.ModeWriteToServer)
		}
	}
}

// checkBodies: every body taken and answered has an example, its media type's own or one on every field, and every
// one is valid against its schema.
func checkBodies(t *testing.T, reg huma.Registry, name string, op *huma.Operation) {
	t.Helper()
	type body struct {
		what string
		mt   *huma.MediaType
		mode huma.ValidateMode
	}
	var bodies []body
	if op.RequestBody != nil {
		for ct, mt := range op.RequestBody.Content {
			bodies = append(bodies, body{"request body (" + ct + ")", mt, huma.ModeWriteToServer})
		}
	}
	for status, res := range op.Responses {
		for ct, mt := range res.Content {
			bodies = append(bodies, body{status + " response (" + ct + ")", mt, huma.ModeReadFromServer})
		}
	}
	for _, b := range bodies {
		what := name + " " + b.what
		switch {
		case b.mt.Example != nil:
			if b.mt.Schema != nil {
				validate(t, reg, what, b.mt.Schema, b.mt.Example, b.mode)
			}
		case b.mt.Schema != nil && exampleOf(reg, b.mt.Schema) != nil:
			validate(t, reg, what+", from its fields' examples", b.mt.Schema, exampleOf(reg, b.mt.Schema), b.mode)
		default:
			t.Errorf("%s: has no example", what)
		}
	}
}

// exampleOf builds a body from its schema's examples: the schema's own, or, for an object, one from each field's, or,
// for an array, one item's. Nil when a part has none.
func exampleOf(reg huma.Registry, s *huma.Schema) any {
	if s.Ref != "" {
		s = reg.SchemaFromRef(s.Ref)
	}
	switch {
	case len(s.Examples) > 0:
		return s.Examples[0]
	case len(s.Properties) > 0:
		obj := map[string]any{}
		for name, p := range s.Properties {
			v := exampleOf(reg, p)
			if v == nil {
				return nil
			}
			obj[name] = v
		}
		return obj
	case s.Items != nil:
		if v := exampleOf(reg, s.Items); v != nil {
			return []any{v}
		}
	}
	return nil
}

// checkFields: every field of every schema in snake_case, and each field's examples valid against it.
func checkFields(t *testing.T, reg huma.Registry, schema string, s *huma.Schema) {
	t.Helper()
	for name, p := range s.Properties {
		if !snake.MatchString(name) {
			t.Errorf("schema %s: field %q isn't snake_case", schema, name)
		}
		for _, ex := range p.Examples {
			validate(t, reg, "schema "+schema+" field "+name, p, ex, huma.ModeReadFromServer)
		}
	}
}

// isList reports whether op lists a collection: a GET answering a bare array.
func isList(op *huma.Operation) bool {
	if op.Method != http.MethodGet {
		return false
	}
	res := op.Responses["200"]
	if res == nil || res.Content["application/json"] == nil || res.Content["application/json"].Schema == nil {
		return strings.HasPrefix(op.OperationID, "list-")
	}
	return res.Content["application/json"].Schema.Type == huma.TypeArray || strings.HasPrefix(op.OperationID, "list-")
}

// checkPaginated: a list takes limit and cursor (httpapi.Page) and says where the next page is in Link.
func checkPaginated(t *testing.T, name string, op *huma.Operation) {
	t.Helper()
	for _, param := range []string{"limit", "cursor"} {
		if !slices.ContainsFunc(op.Parameters, func(p *huma.Param) bool { return p.In == "query" && p.Name == param }) {
			t.Errorf("%s: a list takes %s (embed httpapi.Page)", name, param)
		}
	}
	if res := op.Responses["200"]; res == nil || res.Headers["Link"] == nil {
		t.Errorf("%s: a list answers with the next page in a Link header", name)
	}
}

// validate checks an example against its schema with Huma's own validator, the one requests are checked with, after
// a trip through JSON, so it's checked as a caller would send or receive it.
func validate(t *testing.T, reg huma.Registry, what string, s *huma.Schema, ex any, mode huma.ValidateMode) {
	t.Helper()
	raw, err := json.Marshal(ex)
	if err != nil {
		t.Errorf("%s: example doesn't marshal: %v", what, err)
		return
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Errorf("%s: example doesn't unmarshal: %v", what, err)
		return
	}
	s.PrecomputeMessages()
	res := &huma.ValidateResult{}
	huma.Validate(reg, s, huma.NewPathBuffer(make([]byte, 0, 128), 0), mode, v, res)
	for _, err := range res.Errors {
		t.Errorf("%s: example isn't valid: %v", what, err)
	}
}

// What an operator sees of a person is what support needs, never what proves who they are: no operator operation
// answers with a field naming a password, a hash, a secret, a code, a key's private half or a token, but the sign-in
// that gives an operator their own session's token (docs/engineering/operators.md).
func TestOperatorsSeeNoSecrets(t *testing.T) {
	t.Parallel()
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest}, server.Edge{},
		newPlatform(nil, nil, identity.PwnedPasswords{}).hosts()...)
	doc := h.OpenAPI()
	reg := doc.Components.Schemas
	denied := []string{"password", "hash", "secret", "code", "private", "token", "session_data", "credential"}
	for path, item := range doc.Paths {
		if !strings.HasPrefix(path, "/operator/") && !strings.HasPrefix(path, "/operator-sessions") {
			continue
		}
		for _, op := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Patch} {
			if op == nil {
				continue
			}
			for status, res := range op.Responses {
				for _, mt := range res.Content {
					for _, field := range fieldsOf(reg, mt.Schema, map[string]bool{}) {
						if op.OperationID == "create-operator-session" && field == "token" {
							continue // the operator's own session, shown once
						}
						for _, d := range denied {
							if strings.Contains(field, d) {
								t.Errorf("%s %s %s: answers with %q", op.Method, path, status, field)
							}
						}
					}
				}
			}
		}
	}
}

// fieldsOf is every field name in s, its nested objects' and items' too.
func fieldsOf(reg huma.Registry, s *huma.Schema, seen map[string]bool) []string {
	if s == nil {
		return nil
	}
	if s.Ref != "" {
		if seen[s.Ref] {
			return nil
		}
		seen[s.Ref] = true
		s = reg.SchemaFromRef(s.Ref)
	}
	var names []string
	for name, p := range s.Properties {
		names = append(names, name)
		names = append(names, fieldsOf(reg, p, seen)...)
	}
	names = append(names, fieldsOf(reg, s.Items, seen)...)
	for _, sub := range append(append(s.OneOf, s.AnyOf...), s.AllOf...) {
		names = append(names, fieldsOf(reg, sub, seen)...)
	}
	return names
}
