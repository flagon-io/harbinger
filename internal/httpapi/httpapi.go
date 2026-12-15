// Package httpapi is the API every service registers its operations on: Huma over the standard library's ServeMux.
// Huma reads each operation's Go types to validate its requests and to write the API's OpenAPI document, so the
// document and the code can't drift apart. The API serves the document at /openapi.json and /openapi.yaml, and at / an
// index of every route, so a caller can find their way from the root. The reference to read is the docs site's
// (docs.useharbinger.com/api/reference), rendered from the same document: the API serves no pages of its own.
//
// Every error, Huma's own included, has the API's one shape: a message for people and, for invalid values, the
// fields at fault, by dot path. Values a caller sent are never echoed back.
//
//	{"message": "The given data was invalid.", "errors": {"slug": ["The slug must be at least 3 characters."]}}
package httpapi

import (
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/errortracking"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Title and Version are the API's in its OpenAPI document. Version changes when the API's contract does, not with
// each build.
const (
	Title   = "Harbinger API"
	Version = "0.1.0"
)

// OpenAPIPath is where the API serves its document, as .json and .yaml.
const OpenAPIPath = "/openapi"

// Realm is the protection space every 401's challenge names.
const Realm = "harbinger"

// bearer begins a Bearer challenge: the realm, and the resource's metadata when there's one to name.
func bearer(resourceMetadata string) string {
	if resourceMetadata == "" {
		return `Bearer realm="` + Realm + `"`
	}
	return `Bearer realm="` + Realm + `", resource_metadata="` + resourceMetadata + `"`
}

// Challenge is the WWW-Authenticate header every 401 carries (RFC 6750): how to authenticate, where the resource's
// metadata is (RFC 9728), and, when the request sent a credential that proves no one (unknown, malformed, expired,
// revoked or signed out), error="invalid_token", so a client knows to drop it rather than retry with it. It never says
// which of those it was.
func Challenge(resourceMetadata string, invalidToken bool) string {
	c := bearer(resourceMetadata)
	if invalidToken {
		c += `, error="invalid_token"`
	}
	return c
}

// ScopeChallenge is the WWW-Authenticate header of a 403 refusing a credential that proved who's calling but may not
// do this (RFC 6750's insufficient_scope): description says why, for a person, and scopes, when there are any, are
// those it lacks, space-separated, so a client knows which to ask for (the MCP spec's step-up).
func ScopeChallenge(resourceMetadata, description string, scopes ...string) string {
	c := bearer(resourceMetadata) + `, error="insufficient_scope", error_description="` + description + `"`
	if len(scopes) > 0 {
		c += `, scope="` + strings.Join(scopes, " ") + `"`
	}
	return c
}

// WorkspaceParam is the path parameter naming the workspace an operation acts in, by its ID:
// /workspaces/{workspaceId}/... . Its operations embed InWorkspace in their input.
const WorkspaceParam = "workspaceId"

// InWorkspace is the input of an operation acting in a workspace, /workspaces/{workspaceId}/...: embed it in the
// operation's own. The edge (internal/server) has made the workspace the request's tenant, through the caller's
// membership, before the operation runs, or answered 404: an operation acts for the tenant in its context (package
// tenancy), never for this value.
type InWorkspace struct {
	WorkspaceID typeid.WorkspaceID `path:"workspaceId" doc:"The workspace's ID."`
}

// NoStore is the Middlewares of an operation whose responses must never be kept by any cache (Cache-Control:
// no-store): those carrying a secret, such as a session's token, or a person's own details. The server's default for
// the rest is private, no-cache (internal/server).
func NoStore() huma.Middlewares {
	return huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
		ctx.SetHeader("Cache-Control", "no-store")
		next(ctx)
	}}
}

// ResourceMetadataPath is where a resource's metadata is served on its own host (RFC 9728 §3.1): the well-known
// path, followed by the resource's path, if it has one.
func ResourceMetadataPath(resource string) string {
	u, err := url.Parse(resource)
	if err != nil {
		return "/.well-known/oauth-protected-resource"
	}
	return "/.well-known/oauth-protected-resource" + strings.TrimSuffix(u.Path, "/")
}

// ResourceMetadataURL is the URL of resource's metadata (RFC 9728 §3.1), the resource being its identifier (the MCP
// server's is https://mcp.useharbinger.com, whose metadata is at
// https://mcp.useharbinger.com/.well-known/oauth-protected-resource). A challenge names it as resource_metadata, so
// a client finds the authorization server from a refusal.
func ResourceMetadataURL(resource string) string {
	u, err := url.Parse(resource)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "" // no resource (tests of a service alone): none to name
	}
	return u.Scheme + "://" + u.Host + ResourceMetadataPath(resource)
}

// oauthScopes is the catalog (internal/scope) as an OAuth flow lists it: the scopes an OAuth access token may hold,
// each with its description.
func oauthScopes() map[string]string {
	scopes := map[string]string{}
	for _, s := range scope.All() {
		if scope.Holds(credential.OAuthAccessToken, s.Name) {
			scopes[s.Name] = s.Description
		}
	}
	return scopes
}

// New returns the API, serving its operations on mux. publicURL is where callers reach it
// (https://api.useharbinger.com), for the root's links and the document's server; sites is the rest of the install,
// for its OAuth consent page (the app's) and its reference (the docs', where it has them). A service declares the tags
// its operations use (api.OpenAPI().Tags), each with a description.
func New(mux *http.ServeMux, publicURL string, sites config.Sites) huma.API {
	publicURL = strings.TrimSuffix(publicURL, "/")
	cfg := huma.DefaultConfig(Title, Version)
	cfg.Components.Schemas = NewRegistry() // each service's types named for it (SchemaName), so no two can collide
	cfg.Info.Description = "The platform a business runs on. Every response is bare JSON; every error is " +
		"`{\"message\": …, \"errors\": {field: [...]}}`. Pin a version with the `Api-Version` header, by its date; " +
		"without one, the oldest supported version answers. Start at `/`, which lists every route."
	// Who to ask about it is whoever runs the install: its site, or with none, its app.
	if home := sites.Home(); home != "" {
		cfg.Info.Contact = &huma.Contact{URL: home}
	}
	cfg.Tags = []*huma.Tag{{Name: "Meta", Description: "The API itself: what it has, and where."}}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		auth.SessionScheme: {
			Type: "http", Scheme: "bearer", BearerFormat: "hbs_…",
			Description: "A session's token, from `POST /sessions`, sent as `Authorization: Bearer <token>`. It's " +
				"opaque, shown once, and ends after 14 days unused, 90 days after sign-in at most, or on signing " +
				"out. A session holds every scope, and only a session manages the account: its sessions and its " +
				"personal access tokens. An operation that needs a caller answers 401 without a live credential.",
		},
		auth.TokenScheme: {
			Type: "http", Scheme: "bearer", BearerFormat: "hbp_…",
			Description: "A personal access token, from `POST /personal-access-tokens`, for a script or a tool, sent " +
				"as `Authorization: Bearer <token>`. It holds only the scopes it was made with (`GET /scopes`), and " +
				"each operation that takes one lists the scopes it needs: a token without them is 403, its " +
				"`WWW-Authenticate` naming them. It works until it expires or is revoked; one that doesn't is 401, " +
				"on any operation.",
		},
		auth.OAuthScheme: {
			Type: "oauth2",
			Description: "An app's access token, acting as the person who authorized it, sent as `Authorization: " +
				"Bearer <token>`. It starts `hba_`, works for an hour, and holds the scopes the person granted, in " +
				"the workspaces they picked: another workspace is 404. It's issued for one resource, this API or " +
				"the MCP server, and refused at the other. Each operation that takes one lists the scopes it needs, " +
				"the same as a personal access token's.",
			Flows: &huma.OAuthFlows{AuthorizationCode: &huma.OAuthFlow{
				AuthorizationURL: sites.AuthorizeURL(),
				TokenURL:         publicURL + "/oauth/token",
				RefreshURL:       publicURL + "/oauth/token",
				Scopes:           oauthScopes(),
			}},
		},
		auth.WorkspaceTokenScheme: {
			Type: "http", Scheme: "bearer", BearerFormat: "hbw_…",
			Description: "A workspace access token, from `POST /workspaces/{workspaceId}/access-tokens`, made by the " +
				"workspace's owners and admins, sent as `Authorization: Bearer <token>`. It acts as the workspace " +
				"itself, not as any person, so it keeps working when whoever made it leaves. It reaches its own " +
				"workspace alone (any other is 404), holds only the workspace scopes it was made with " +
				"(`GET /scopes`), and only operations that need no person take it: anything about a person, or " +
				"that only a session may do, is 403. It works until it expires or is revoked; one that doesn't is " +
				"401, on any operation.",
		},
		auth.InstallationTokenScheme: {
			Type: "http", Scheme: "bearer", BearerFormat: "hbi_…",
			Description: "An installation token, which an app installed on a workspace mints for itself at " +
				"`POST /oauth/token` (`grant_type=client_credentials`, its client secret by HTTP Basic, and the " +
				"`installation_id`), sent as `Authorization: Bearer <token>`. It acts as the app itself, not as any " +
				"person, in the one workspace it's installed on (any other is 404), for an hour, holding the " +
				"installation's scopes it was minted with. It may do what those scopes' permissions allow, on every " +
				"record, never a restricted field, and only operations that need no person take it, as a workspace " +
				"access token. It stops working when the installation is suspended or uninstalled: 401.",
		},
		auth.OperatorScheme: {
			Type: "http", Scheme: "bearer", BearerFormat: "hbo_…",
			Description: "An operator session's token, from `POST /operator-sessions`, signed in with a passkey at " +
				"the operators' console, sent as `Authorization: Bearer <token>`. Only operations under " +
				"`/operator/` take it, and they take nothing else. It ends after 15 minutes unused, 8 hours after " +
				"sign-in at most, on signing out, or when its operator is revoked. Each operation lists the roles it " +
				"needs; an admin holds them all. An action that changes something also asks for a key's " +
				"confirmation (`POST /operator/confirmations`).",
		},
	}
	// A query parameter the operation doesn't take is 422, naming it, as an unknown body field is: never ignored.
	cfg.RejectUnknownQueryParameters = true
	// An Accept naming nothing the API can produce is 406, not JSON anyway. Saying nothing, or */*, still gets JSON
	// (acceptAnything).
	cfg.NoFormatFallback = true
	cfg.Formats = map[string]huma.Format{"application/json": JSONFormat, "json": JSONFormat}
	cfg.OnAddOperation = append(cfg.OnAddOperation, requireDocs, documentVersion, requireTool,
		requireAssistant)
	cfg.CreateHooks = nil // DefaultConfig's adds $schema to bodies and Link headers to responses: ours are bare
	cfg.SchemasPath = ""
	cfg.OpenAPIPath = OpenAPIPath
	cfg.DocsPath = "" // the reference is the docs site's (config.Sites.ReferenceURL)
	if publicURL != "" {
		cfg.Servers = []*huma.Server{{URL: publicURL}}
	}
	api := huma.NewAPI(cfg, rootAdapter{humago.NewAdapter(mux, "")})
	api.UseMiddleware(negotiate(api), versioned(api), validated, withRequest(publicURL))
	registerRoot(api, publicURL, sites)
	return api
}

// negotiate settles what a response will be before its operation runs. A request that accepts JSON among anything (no
// Accept, or */* or application/*, as fetch and curl send by default) gets it: Huma matches only the types an Accept
// names. One accepting a media type its operation declares (the assistant's reply, text/event-stream) is the
// operation's to answer, and its errors still JSON: the operation writes that type itself, Huma the errors. One
// accepting nothing the operation or the API can produce is 406, in the error shape as JSON, before the operation
// runs: Huma, finding that out only as it writes, would panic.
func negotiate(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		r, _ := humago.Unwrap(ctx)
		accept := ctx.Header("Accept")
		if acceptsAnything(accept) || declares(ctx.Operation(), accept) {
			r.Header.Set("Accept", "application/json")
		} else if _, err := api.Negotiate(accept); err != nil {
			r.Header.Set("Accept", "application/json") // for the 406 itself
			_ = huma.WriteErr(api, ctx, http.StatusNotAcceptable,
				"The API answers in JSON alone: accept application/json.")
			return
		}
		next(ctx)
	}
}

// acceptsAnything reports whether an Accept header is empty or takes any type, or any application/ type, at a
// quality above 0.
func acceptsAnything(accept string) bool {
	if strings.TrimSpace(accept) == "" {
		return true
	}
	for mediaRange := range strings.SplitSeq(accept, ",") {
		mediaType, params, _ := strings.Cut(mediaRange, ";")
		if t := strings.TrimSpace(mediaType); t != "*/*" && t != "application/*" {
			continue
		}
		if quality(params) > 0 {
			return true
		}
	}
	return false
}

// declares reports whether an Accept names, at a quality above 0, a media type one of the operation's responses
// declares: exactly, or by its type's range (text/*).
func declares(op *huma.Operation, accept string) bool {
	if op == nil || strings.TrimSpace(accept) == "" {
		return false
	}
	for mediaRange := range strings.SplitSeq(accept, ",") {
		mediaType, params, _ := strings.Cut(mediaRange, ";")
		want := strings.ToLower(strings.TrimSpace(mediaType))
		if want == "" || quality(params) <= 0 {
			continue
		}
		for _, resp := range op.Responses {
			for declared := range resp.Content {
				d := strings.ToLower(declared)
				if d == want || (strings.HasSuffix(want, "/*") && strings.HasPrefix(d, strings.TrimSuffix(want, "*"))) {
					return true
				}
			}
		}
	}
	return false
}

// quality is a media range's q parameter, 1 when it has none.
func quality(params string) float64 {
	for param := range strings.SplitSeq(params, ";") {
		name, value, _ := strings.Cut(param, "=")
		if strings.EqualFold(strings.TrimSpace(name), "q") {
			q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				return 0
			}
			return q
		}
	}
	return 1
}

// requireDocs refuses an operation the document can't explain, or the API doesn't start: each has a summary and a
// description, and every body it takes or answers with has an example, either the media type's own or one on every
// field (`example:"..."`), so the reference shows a caller what to send and what comes back.
func requireDocs(doc *huma.OpenAPI, op *huma.Operation) {
	if op.Hidden {
		return
	}
	if op.Summary == "" || op.Description == "" {
		panic("httpapi: operation " + op.OperationID + " needs a summary and a description")
	}
	var bodies []string
	if op.RequestBody != nil {
		for ct, mt := range op.RequestBody.Content {
			if !mediaTypeHasExample(doc.Components.Schemas, mt) {
				bodies = append(bodies, "its request body ("+ct+")")
			}
		}
	}
	for status, res := range op.Responses {
		for ct, mt := range res.Content {
			if !mediaTypeHasExample(doc.Components.Schemas, mt) {
				bodies = append(bodies, "its "+status+" response ("+ct+")")
			}
		}
	}
	if len(bodies) > 0 {
		slices.Sort(bodies)
		panic("httpapi: operation " + op.OperationID + " needs an example for " + strings.Join(bodies, ", ") +
			": on the media type, or on every field")
	}
}

// mediaTypeHasExample reports whether a body has an example: its own, or one for every field its schema has.
func mediaTypeHasExample(reg huma.Registry, mt *huma.MediaType) bool {
	if mt.Example != nil || len(mt.Examples) > 0 {
		return true
	}
	return mt.Schema != nil && schemaHasExample(reg, mt.Schema, map[string]bool{})
}

// schemaHasExample reports whether s has an example, or, for an object, every property has one, or, for an array, its
// items have. A schema already being checked further up (a type that contains itself) is taken as checked there.
func schemaHasExample(reg huma.Registry, s *huma.Schema, checking map[string]bool) bool {
	if s.Ref != "" {
		if checking[s.Ref] {
			return true
		}
		checking[s.Ref] = true
		defer delete(checking, s.Ref)
		if s = reg.SchemaFromRef(s.Ref); s == nil {
			return false
		}
	}
	switch {
	case len(s.Examples) > 0:
		return true
	case len(s.Properties) > 0:
		for _, p := range s.Properties {
			if !schemaHasExample(reg, p, checking) {
				return false
			}
		}
		return true
	case s.Items != nil:
		return schemaHasExample(reg, s.Items, checking)
	}
	return false
}

// rootAdapter serves the operation at / on the pattern "/{$}", the root alone: a ServeMux pattern "/" would answer
// every path nothing else matches, and those are 404.
type rootAdapter struct{ huma.Adapter }

func (a rootAdapter) Handle(op *huma.Operation, handler func(huma.Context)) {
	if op.Path != "/" {
		a.Adapter.Handle(op, handler)
		return
	}
	root := *op
	root.Path = "/{$}"
	a.Adapter.Handle(&root, handler)
}

type rootOutput struct {
	Body map[string]string
}

// registerRoot serves GET /: a link to every GET route, named for its operation (list-notes is notes_url), and to
// the document and the reference. Built on the first request, once every service has registered.
func registerRoot(api huma.API, publicURL string, sites config.Sites) {
	var once sync.Once
	var links map[string]string
	huma.Register(api, huma.Operation{
		OperationID: "get-root",
		Method:      http.MethodGet,
		Path:        "/",
		Summary:     "List the API's routes",
		Description: "Links to every route a caller can GET, its path parameters in braces, and to this API's " +
			"OpenAPI document and, where the install has docs, its reference. Start here to find your way around.",
		Tags: []string{"Meta"},
		Responses: map[string]*huma.Response{"200": {
			Description: "Each route's name and its URL.",
			Content: map[string]*huma.MediaType{"application/json": {Example: map[string]string{
				"docs_url":    "https://docs.example.com/api/reference",
				"openapi_url": "https://api.example.com/openapi.json",
			}}},
		}},
	}, func(context.Context, *struct{}) (*rootOutput, error) {
		once.Do(func() { links = rootLinks(api.OpenAPI(), publicURL, sites) })
		return &rootOutput{Body: links}, nil
	})
}

func rootLinks(doc *huma.OpenAPI, publicURL string, sites config.Sites) map[string]string {
	links := map[string]string{"openapi_url": publicURL + OpenAPIPath + ".json"}
	// The reference, where the install has docs; without them, the OpenAPI document is the reference.
	if reference := sites.ReferenceURL(); reference != "" {
		links["docs_url"] = reference
	}
	for path, item := range doc.Paths {
		op := item.Get
		if op == nil || op.Hidden || path == "/" {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(op.OperationID, "get-"), "list-")
		links[strings.ReplaceAll(name, "-", "_")+"_url"] = publicURL + path
	}
	return links
}

// Error is the body of every error response.
type Error struct {
	status  int
	Message string              `json:"message" doc:"What went wrong, for a person to read." example:"The given data was invalid."`
	Errors  map[string][]string `json:"errors,omitempty" doc:"The fields at fault, by dot path, and what's wrong with each." example:"{\"slug\":[\"The slug must be at least 3 characters.\"]}"`
}

func (e *Error) Error() string { return e.Message }

// GetStatus is the response's HTTP status, which Huma reads (huma.StatusError).
func (e *Error) GetStatus() int { return e.status }

// NewError returns the error shape with status and message: what an operation returns for an error it expects, such
// as huma.Error404NotFound("There's no such note.").
func NewError(status int, message string, errs ...error) huma.StatusError {
	e := &Error{status: status, Message: message}
	if m, ok := messages[message]; ok {
		e.Message = m // one of Huma's own: in our words
	}
	if status >= http.StatusInternalServerError {
		e.Message = "Something went wrong on our side. Try again in a moment."
		return e // the cause is for our logs, never for the caller
	}
	if status == http.StatusBadRequest {
		// The request couldn't be read, so no value was checked: there are no fields to name.
		if message == "validation failed" {
			e.Message = "The request couldn't be read: its body isn't valid JSON."
		}
		return e
	}
	for _, err := range errs {
		d, ok := err.(huma.ErrorDetailer)
		if !ok || err == nil {
			continue
		}
		detail := d.ErrorDetail() // its Value is the caller's own input: never sent back
		// A parameter's own parser (an ID's, package typeid) words its message as the API does: Huma's preamble goes.
		field, msg := fieldPath(detail.Location), strings.TrimPrefix(detail.Message, "invalid value: ")
		if name, ok := strings.CutPrefix(msg, requiredPrefix); ok {
			if name, ok = strings.CutSuffix(name, requiredSuffix); ok {
				// The error is the object's, missing a field: it belongs on the field.
				field = strings.TrimPrefix(field+"."+name, ".")
				msg = "is required"
			}
		}
		if field == "" {
			e.Message = sentence(field, msg) // the body as a whole, not one field
			continue
		}
		if e.Errors == nil {
			e.Errors = map[string][]string{}
		}
		e.Errors[field] = append(e.Errors[field], sentence(field, msg))
	}
	return e
}

// Unavailable is a 503 saying, in message, what isn't available and why, for a person to read: unlike every other
// 5xx, whose message only says something went wrong, it's one the API means to give, never a failure's cause.
func Unavailable(message string) huma.StatusError {
	return &Error{status: http.StatusServiceUnavailable, Message: message}
}

// messages puts the messages Huma writes in the API's words.
var messages = map[string]string{
	"validation failed":         "The given data was invalid.",
	"request body is required":  "The request needs a body.",
	"request body read timeout": "The request body took too long to arrive.",
}

var index = regexp.MustCompile(`\[(\d+)\]`)

// fieldPath turns Huma's location (body.items[0].quantity, path.noteId, query.limit) into the field's dot path
// (items.0.quantity, noteId, limit). The body as a whole has none: "".
func fieldPath(location string) string {
	if location == "body" {
		return ""
	}
	p := index.ReplaceAllString(location, ".$1")
	for _, in := range []string{"body.", "path.", "query.", "header.", "cookie."} {
		if rest, ok := strings.CutPrefix(p, in); ok {
			return rest
		}
	}
	return p
}

func init() {
	huma.NewError = NewError
	// Errors at 5xx are logged here, with the request's context (so the line carries its request_id), since the
	// caller never sees their cause, and reported to error tracking with the same causes and request_id.
	huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
		if status >= http.StatusInternalServerError {
			causes := make([]string, 0, len(errs))
			for _, err := range errs {
				if err != nil {
					causes = append(causes, err.Error())
				}
			}
			slog.ErrorContext(ctx.Context(), "request failed", "error", msg, "causes", causes)
			route := ""
			if op := ctx.Operation(); op != nil {
				route = op.Path
			}
			errortracking.Error(ctx.Context(), route, msg, errs...)
		}
		return NewError(status, msg, errs...)
	}
}

// JSONFormat is how the API reads and writes JSON: encoding/json/v2 both ways. A nil list or map is [] or {}, and a
// map's keys are written sorted, so the same response is the same bytes (its ETag). A request body's names match
// exactly as written (snake_case, case and all), as Huma's validation does too (ValidateStrictCasing), and a name
// given twice is refused.
var JSONFormat = huma.Format{
	Marshal:   func(w io.Writer, v any) error { return json.MarshalWrite(w, v, json.Deterministic(true)) },
	Unmarshal: func(data []byte, v any) error { return json.Unmarshal(data, v) },
}

// Huma's validation matches a body's names to its fields regardless of case by default, as encoding/json v1 did;
// v2 doesn't, so neither does the validation: a field in another case is unknown, never quietly dropped.
func init() { huma.ValidateStrictCasing = true }

// WriteError writes the error shape, for a response outside any operation (an unknown path, a method a path doesn't
// take).
func WriteError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, Error{Message: message})
}
