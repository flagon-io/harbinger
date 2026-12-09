package apps

import (
	"context"
	"crypto/sha256"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/apps/internal/manifest"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
)

// Consent's two operations (docs/engineering/apps.md#the-flow): www passes an authorization request's parameters to
// the first, which checks and keeps it, and the person's decision to the second, which records the grant and mints
// the code.
const authorizationRequests = "/authorization-requests"

// defaultScopes are what a request naming none asks for: what basic use needs, which the MCP server's challenge
// names too.
var defaultScopes = []string{scope.UserRead, scope.WorkspacesRead}

// defaultResource is the resource a request naming none is for (RFC 8707). The one place it's decided: the REST
// API's, as apps.md says; switch it here to the MCP server's if the clients we serve leave it out.
func defaultResource() auth.Resource { return auth.ResourceAPI }

func (s *Service) registerConsent(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Authorization requests",
		Description: "Consent to an app's OAuth authorization request, as the authorization page asks it."})
	tags := []string{"Authorization requests"}
	huma.Register(api, huma.Operation{
		OperationID: "create-authorization-request", Method: http.MethodPost, Path: authorizationRequests,
		Tags: tags, Security: auth.SessionOnly(), DefaultStatus: http.StatusCreated,
		Summary: "Create an authorization request",
		Description: "Checks an OAuth authorization request's parameters, as the client sent them to the " +
			"authorization page, and keeps it for 10 minutes while the person decides: 201, with what consent " +
			"shows. An unknown client, or a redirect URI that isn't one of the client's, is 422, to show: the " +
			"browser is never sent to a redirect URI that didn't check out. A client known by its metadata " +
			"document whose host refuses us, or doesn't answer, with no copy of ours to stand in, is 503: try " +
			"again later. Once both check out, any other " +
			"error is the client's to hear: 200, with `redirect_to`, its redirect URI with the error, `state` " +
			"and `iss`, and nothing else.",
	}, s.createAuthorizationRequest)
	huma.Register(api, huma.Operation{
		OperationID: "create-authorization-request-decision", Method: http.MethodPost,
		Path: authorizationRequests + "/{authorizationRequestId}/decisions", Tags: tags,
		Security: auth.SessionOnly(), DefaultStatus: http.StatusCreated,
		Summary: "Decide an authorization request",
		Description: "Approves or denies one of the person's authorization requests, which it uses up. " +
			"Approving records the grant, or adds to it, and mints a code for the client; denying tells the " +
			"client so. Either way `redirect_to` is where to send the browser. Approving a write scope the " +
			"grant doesn't hold, or every workspace, asks for a recent sign-in: from a session started more " +
			"than 10 minutes ago it's 401, with `WWW-Authenticate` saying " +
			"`error=\"insufficient_user_authentication\"` and `max_age=600`, and the request is kept: sign in " +
			"again and retry. Another person's request, or one that expired, is 404.",
	}, s.decideAuthorizationRequest)
}

type createAuthorizationRequestInput struct {
	Body struct {
		ResponseType        string   `json:"response_type,omitempty" maxLength:"64" doc:"What the client asks for: code, the one response type." example:"code"`
		ClientID            string   `json:"client_id" minLength:"1" maxLength:"2048" doc:"The client: a registered client's ID, or the https URL of its metadata document." example:"https://agent.example.com/oauth/client-metadata.json"`
		RedirectURI         string   `json:"redirect_uri" minLength:"1" maxLength:"2048" doc:"Where the client hears the answer: one of its redirect URIs, exactly, or, if loopback, on any port." example:"http://127.0.0.1:53682/callback"`
		Scope               string   `json:"scope,omitempty" maxLength:"1024" doc:"The scopes asked for, space-separated. None asks for the client's manifest's, or user:read and workspaces:read." example:"user:read workspaces:read"`
		State               *string  `json:"state,omitempty" maxLength:"1024" doc:"The client's own value, sent back to it untouched." example:"af0ifjsldkj"`
		CodeChallenge       string   `json:"code_challenge,omitempty" maxLength:"128" doc:"The PKCE challenge: base64url, without padding, of the SHA-256 of the client's verifier." example:"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"`
		CodeChallengeMethod string   `json:"code_challenge_method,omitempty" maxLength:"16" doc:"How the challenge was made: S256, the one method." example:"S256"`
		Resource            []string `json:"resource,omitempty" maxItems:"4" doc:"What the token is for (RFC 8707): the API's URL, or its MCP server's. None is the API." example:"[\"https://mcp.useharbinger.com\"]"`
	}
}

// ConsentClient is the client as consent names it.
type ConsentClient struct {
	Name         string `json:"name" doc:"The app's name, as its manifest or metadata document says: the client's own claim." example:"Acme Supply Assistant"`
	ClientID     string `json:"client_id" doc:"The client's ID." example:"https://agent.example.com/oauth/client-metadata.json"`
	Host         string `json:"host" doc:"The client_id's hostname, when it's a URL, or empty." example:"agent.example.com"`
	RedirectHost string `json:"redirect_host" doc:"The redirect URI's hostname, which consent must show." example:"127.0.0.1"`
	Verified     bool   `json:"verified" doc:"Whether we've verified who publishes it." example:"false"`
	LoopbackOnly bool   `json:"loopback_only" doc:"Whether its every redirect URI is loopback: any app on the device could be posing as it." example:"true"`
	Source       string `json:"source" doc:"How we know it: metadata_document (fetched from its client_id), registered or seeded." example:"metadata_document"`
}

// ConsentScope is one scope asked for.
type ConsentScope struct {
	Name    string `json:"name" doc:"The scope's name, from the catalog (GET /scopes)." example:"workspaces:read"`
	Granted bool   `json:"granted" doc:"Whether the person's grant to the client already holds it: consent shows only what's new." example:"false"`
}

// ConsentGrant is the person's grant to the client so far.
type ConsentGrant struct {
	WorkspaceMode string   `json:"workspace_mode" enum:"all,selected" doc:"Whether it reaches every workspace of the person's, or those listed." example:"selected"`
	Workspaces    []string `json:"workspaces" doc:"The workspaces it reaches, by ID, when selected; otherwise empty." example:"[\"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b\"]"`
}

// AuthorizationRequest is an authorization request kept for consent, or, refused, only where to send the browser.
type AuthorizationRequest struct {
	ID         *string        `json:"id" doc:"The request's ID, to decide it by; null when refused." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9c"`
	RedirectTo *string        `json:"redirect_to" doc:"When refused: the client's redirect URI with the error, state and iss, to send the browser to. Otherwise null." example:"http://127.0.0.1:53682/callback?error=invalid_scope&iss=https%3A%2F%2Fapi.useharbinger.com"`
	Client     *ConsentClient `json:"client" doc:"The client; null when refused."`
	Scopes     []ConsentScope `json:"scopes" doc:"The scopes asked for; empty when refused."`
	Resource   *string        `json:"resource" doc:"What the token will be for: the API's URL, or its MCP server's; null when refused." example:"https://mcp.useharbinger.com"`
	Grant      *ConsentGrant  `json:"grant" doc:"The person's grant to the client so far; null when there's none, or refused."`
	ExpiresAt  *time.Time     `json:"expires_at" doc:"When the request stops being decidable, in UTC; null when refused." example:"2026-12-08T09:40:00Z"`
}

type authorizationRequestOutput struct {
	Status int
	Body   AuthorizationRequest
}

// refused is a request refused after its client and redirect URI checked out: the client is told, by redirect (RFC
// 6749 §4.1.2.1).
type refused struct{ code, description string }

func (s *Service) createAuthorizationRequest(ctx context.Context, in *createAuthorizationRequestInput) (
	*authorizationRequestOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	b := in.Body
	c, err := s.resolveClient(ctx, b.ClientID)
	switch {
	case errors.Is(err, errUnknownClient):
		return nil, invalid("body.client_id", "isn't a client we know")
	case errors.Is(err, errClientUnreachable):
		return nil, httpapi.Unavailable("The app's metadata document can't be fetched from its host right now. " +
			"Try again in a few minutes.")
	case err != nil:
		return nil, err
	}
	if !redirectMatches(c.RedirectURIs, b.RedirectURI) {
		return nil, invalid("body.redirect_uri", "isn't one of the client's redirect URIs")
	}
	refuse := func(r refused) (*authorizationRequestOutput, error) {
		to := s.redirectTo(b.RedirectURI, b.State, url.Values{"error": {r.code}, "error_description": {r.description}})
		return &authorizationRequestOutput{Status: http.StatusOK,
			Body: AuthorizationRequest{RedirectTo: &to, Scopes: []ConsentScope{}}}, nil
	}
	if b.ResponseType != "code" {
		return refuse(refused{"unsupported_response_type", "The one response type is code."})
	}
	if b.CodeChallengeMethod != "S256" || !challenge.MatchString(b.CodeChallenge) {
		return refuse(refused{"invalid_request", "PKCE is required: send code_challenge, made with S256."})
	}
	scopes, bad := requestedScopes(b.Scope, c)
	if bad != nil {
		return refuse(*bad)
	}
	resource, bad := s.requestedResource(b.Resource)
	if bad != nil {
		return refuse(*bad)
	}

	out := AuthorizationRequest{Client: consentClient(c, b.RedirectURI)}
	err = database.AsUser(ctx, s.pool, p.User, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.CreateAuthorizationRequest(ctx, store.CreateAuthorizationRequestParams{
			ClientID: c.ID, AppVersionID: c.VersionID, RedirectUri: b.RedirectURI, Scopes: scopes,
			Resource: string(resource), State: b.State, CodeChallenge: b.CodeChallenge})
		if err != nil {
			return err
		}
		id, expires, res := row.ID.String(), row.ExpiresAt.UTC(), s.resourceURL(resource)
		out.ID, out.ExpiresAt, out.Resource = &id, &expires, &res
		g, workspaces, err := liveGrant(ctx, q, p.User, c.ID)
		if g == nil || err != nil {
			out.Scopes = consentScopes(scopes, nil)
			return err
		}
		out.Scopes = consentScopes(scopes, g.Scopes)
		out.Grant = &ConsentGrant{WorkspaceMode: g.WorkspaceMode, Workspaces: make([]string, 0, len(workspaces))}
		for _, w := range workspaces {
			out.Grant.Workspaces = append(out.Grant.Workspaces, w.String())
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &authorizationRequestOutput{Status: http.StatusCreated, Body: out}, nil
}

type decideInput struct {
	ID   string `path:"authorizationRequestId" format:"uuid" doc:"The request's ID." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9c"`
	Body struct {
		Decision      string   `json:"decision" enum:"approve,deny" doc:"The person's answer." example:"approve"`
		WorkspaceMode string   `json:"workspace_mode,omitempty" enum:"all,selected" doc:"Approving: every workspace of the person's, now and later, or those listed, added to any the grant reaches." example:"selected"`
		Workspaces    []string `json:"workspaces,omitempty" maxItems:"100" doc:"Approving, selected: the workspaces picked, by ID." example:"[\"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b\"]"`
	}
}

// Decision is where the browser goes with the person's answer.
type Decision struct {
	RedirectTo string `json:"redirect_to" doc:"The client's redirect URI, with code (approved) or error=access_denied (denied), state and iss: send the browser here." example:"http://127.0.0.1:53682/callback?code=hbc_k3Jf9QmZpX2vR8tLw4NyB6cHd1sGa7Ue5Wq0Oi_2f3a&iss=https%3A%2F%2Fapi.useharbinger.com&state=af0ifjsldkj"`
}

type decisionOutput struct{ Body Decision }

func (s *Service) decideAuthorizationRequest(ctx context.Context, in *decideInput) (*decisionOutput, error) {
	p, _ := auth.PrincipalFrom(ctx)
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, noRequest()
	}
	approve := in.Body.Decision == "approve"
	var picked []uuid.UUID
	for i, w := range in.Body.Workspaces {
		ws, err := uuid.Parse(w)
		if err != nil {
			return nil, invalid("body.workspaces["+strconv.Itoa(i)+"]", "isn't a workspace's ID")
		}
		if !slices.Contains(picked, ws) {
			picked = append(picked, ws)
		}
	}
	if approve && in.Body.WorkspaceMode == "" {
		return nil, invalid("body.workspace_mode", "is required to approve")
	}
	if approve {
		if err := s.checkMemberships(ctx, p.User, picked); err != nil {
			return nil, err
		}
	}

	var out Decision
	var client uuid.UUID
	var action string
	var scopes []string
	err = database.AsUser(ctx, s.pool, p.User, func(tx pgx.Tx) error {
		q := store.New(tx)
		req, err := q.LockAuthorizationRequest(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return noRequest()
		} else if err != nil {
			return err
		}
		if !approve {
			out.RedirectTo = s.redirectTo(req.RedirectUri, req.State, url.Values{"error": {"access_denied"},
				"error_description": {"The person denied the request."}})
			return q.DeleteAuthorizationRequest(ctx, id)
		}
		client = req.ClientID
		out.RedirectTo, action, scopes, err = s.approve(ctx, tx, p, req, in.Body.WorkspaceMode, picked)
		return err
	})
	if err != nil {
		return nil, err
	}
	if action != "" {
		s.tell(ctx, p.User, client, action, scopes)
	}
	return &decisionOutput{Body: out}, nil
}

// approve records req's grant, or adds to the person's, uses req up, mints its code and logs a grant that's new or
// grew, in the person's log and each newly reached workspace's, all in tx. It returns where to send the browser, and,
// when the grant is new or grew, which (a securitylog action) and its scopes now.
func (s *Service) approve(ctx context.Context, tx pgx.Tx, p auth.Principal, req store.AppsAuthorizationRequest,
	mode string, picked []uuid.UUID) (redirect, action string, scopes []string, err error) {
	q := store.New(tx)
	g, workspaces, err := liveGrant(ctx, q, p.User, req.ClientID)
	if err != nil {
		return "", "", nil, err
	}
	var held []string
	if g != nil {
		held = g.Scopes
		if g.WorkspaceMode == "all" {
			mode = "all"
		}
	}
	added := slices.DeleteFunc(slices.Clone(req.Scopes), func(n string) bool { return slices.Contains(held, n) })
	newWorkspaces := slices.DeleteFunc(slices.Clone(picked), func(w uuid.UUID) bool {
		return slices.Contains(workspaces, w)
	})
	if mode == "selected" && len(workspaces)+len(newWorkspaces) == 0 {
		return "", "", nil, invalid("body.workspaces", "needs at least one workspace to approve")
	}
	widened := mode == "all" && (g == nil || g.WorkspaceMode != "all")
	if needsRecentSignIn(added, widened) && !signedInRecently(p) {
		return "", "", nil, huma.ErrorWithHeaders(huma.Error401Unauthorized("Confirm it's you to continue."),
			http.Header{"WWW-Authenticate": {httpapi.RecentSignInChallenge}})
	}
	if err := q.DeleteAuthorizationRequest(ctx, req.ID); err != nil {
		return "", "", nil, err
	}
	var grantID uuid.UUID
	if g == nil {
		action = securitylog.AuthorizationCreated
		grantID, err = q.CreateAuthorization(ctx, store.CreateAuthorizationParams{ClientID: req.ClientID,
			AppVersionID: req.AppVersionID, Scopes: req.Scopes, WorkspaceMode: mode})
	} else {
		grantID = g.ID
		if len(added) > 0 || len(newWorkspaces) > 0 || widened {
			action = securitylog.AuthorizationExpanded
		}
		err = q.UpdateAuthorization(ctx, store.UpdateAuthorizationParams{ID: g.ID, Scopes: union(g.Scopes, req.Scopes),
			WorkspaceMode: mode, AppVersionID: req.AppVersionID})
	}
	if err != nil {
		return "", "", nil, err
	}
	for _, w := range newWorkspaces {
		if _, err := q.AddAuthorizationWorkspace(ctx, store.AddAuthorizationWorkspaceParams{TenantID: w,
			AuthorizationID: grantID, UserID: p.User, ClientID: req.ClientID}); err != nil {
			return "", "", nil, err
		}
	}
	code, err := credential.New(credential.CodePrefix)
	if err != nil {
		return "", "", nil, err
	}
	if err := q.CreateAuthorizationCode(ctx, store.CreateAuthorizationCodeParams{CodeHash: hash(code),
		AuthorizationID: grantID, UserID: p.User, ClientID: req.ClientID, RedirectUri: req.RedirectUri,
		CodeChallenge: req.CodeChallenge, Scopes: req.Scopes, Resource: req.Resource}); err != nil {
		return "", "", nil, err
	}
	redirect = s.redirectTo(req.RedirectUri, req.State, url.Values{"code": {code}})
	if action == "" {
		return redirect, "", nil, nil
	}
	// In the grant's transaction (a savepoint of it): the grant and its entries are recorded together, or none.
	e := securitylog.Event{Action: action, User: p.User,
		Subjects: map[string]uuid.UUID{"authorization_id": grantID, "client_id": req.ClientID}}
	if err := securitylog.ForUser(ctx, tx, p.User, e); err != nil {
		return "", "", nil, err
	}
	for _, w := range newWorkspaces { // last: each sets the transaction's tenant
		if err := securitylog.ForWorkspace(ctx, tx, w, e); err != nil {
			return "", "", nil, err
		}
	}
	return redirect, action, union(held, req.Scopes), nil
}

// liveGrant is the person's live grant to a client, locked, with its workspaces, or nil.
func liveGrant(ctx context.Context, q *store.Queries, user, client uuid.UUID) (*store.AppsAuthorization,
	[]uuid.UUID, error) {
	g, err := q.LiveAuthorization(ctx, store.LiveAuthorizationParams{UserID: user, ClientID: client})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	workspaces, err := q.AuthorizationWorkspaces(ctx, g.ID)
	return &g, workspaces, err
}

func noRequest() error {
	return huma.Error404NotFound("There's no such authorization request: it may have expired. Start again from the app.")
}

func invalid(location, message string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, "The given data was invalid.",
		&huma.ErrorDetail{Location: location, Message: message})
}

// redirectTo is where the browser goes with an answer for the client: its redirect URI, with params, state (when it
// sent one) and iss (RFC 9207). The redirect URI's own query is kept.
func (s *Service) redirectTo(redirectURI string, state *string, params url.Values) string {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI // checked against the client's before this is ever reached
	}
	q := u.Query()
	maps.Copy(q, params)
	if state != nil {
		q.Set("state", *state)
	}
	q.Set("iss", s.publicURL)
	u.RawQuery = q.Encode()
	return u.String()
}

// challenge is an S256 challenge: base64url of a SHA-256, without padding.
var challenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// redirectMatches reports whether given is one of a client's redirect URIs: exactly, as strings, except that a
// loopback URI matches whatever its port (OAuth 2.1 §2.3.1), since a native app's callback takes a free port.
func redirectMatches(registered []string, given string) bool {
	if slices.Contains(registered, given) {
		return true
	}
	g, err := url.Parse(given)
	if err != nil || g.Scheme != "http" || !manifest.Loopback(g.Hostname()) || g.User != nil || g.Fragment != "" {
		return false
	}
	for _, r := range registered {
		u, err := url.Parse(r)
		if err == nil && u.Scheme == "http" && u.Hostname() == g.Hostname() && u.EscapedPath() == g.EscapedPath() &&
			u.RawQuery == g.RawQuery {
			return true
		}
	}
	return false
}

func consentClient(c client, redirectURI string) *ConsentClient {
	out := &ConsentClient{Name: c.Name, ClientID: c.ClientID, Verified: c.Verified, Source: c.Source,
		LoopbackOnly: len(c.RedirectURIs) > 0}
	if u, err := url.Parse(c.ClientID); err == nil && metadataURL(c.ClientID) {
		out.Host = u.Hostname()
	}
	if u, err := url.Parse(redirectURI); err == nil {
		out.RedirectHost = u.Hostname()
	}
	for _, r := range c.RedirectURIs {
		if u, err := url.Parse(r); err != nil || !manifest.Loopback(u.Hostname()) {
			out.LoopbackOnly = false
		}
	}
	return out
}

func consentScopes(asked, held []string) []ConsentScope {
	out := make([]ConsentScope, 0, len(asked))
	for _, n := range asked {
		out = append(out, ConsentScope{Name: n, Granted: slices.Contains(held, n)})
	}
	return out
}

// requestedScopes reads a request's scope: space-separated, each in the catalog, one an OAuth token may hold, and,
// when the client's manifest lists its scopes, one of them. None asked for is the manifest's, or defaultScopes.
func requestedScopes(raw string, c client) ([]string, *refused) {
	names := strings.Fields(raw)
	if len(names) == 0 {
		names = defaultScopes
		if c.Scopes != nil {
			names = c.Scopes
		}
	}
	for _, n := range names {
		if !scope.Holds(credential.OAuthAccessToken, n) || (c.Scopes != nil && !slices.Contains(c.Scopes, n)) {
			return nil, &refused{"invalid_scope", n + " isn't a scope this client may ask for."}
		}
	}
	out := slices.Clone(names)
	slices.Sort(out)
	return slices.Compact(out), nil
}

// requestedResource reads a request's resource (RFC 8707): one of ours, exactly, or none, for defaultResource.
func (s *Service) requestedResource(given []string) (auth.Resource, *refused) {
	switch {
	case len(given) == 0:
		return defaultResource(), nil
	case len(given) > 1:
		return "", &refused{"invalid_target", "Ask for one resource at a time."}
	case given[0] == s.resourceURL(auth.ResourceAPI):
		return auth.ResourceAPI, nil
	case given[0] == s.resourceURL(auth.ResourceMCP):
		return auth.ResourceMCP, nil
	}
	return "", &refused{"invalid_target", "That isn't a resource this server issues tokens for."}
}

// needsRecentSignIn reports whether approving asks for a recent sign-in: a write scope the grant doesn't hold yet, or
// reaching every workspace, is what someone at a stolen or abandoned session would want.
func needsRecentSignIn(added []string, widened bool) bool {
	return widened || slices.ContainsFunc(added, func(n string) bool { return strings.HasSuffix(n, ":write") })
}

// signedInRecently reports whether p's session started within httpapi.RecentSignInAge.
func signedInRecently(p auth.Principal) bool {
	return p.Kind == credential.Session && time.Since(p.SignedInAt) <= httpapi.RecentSignInAge
}

// hash is a secret as it's kept: its SHA-256.
func hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// union is a's and b's names, sorted, each once.
func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}
