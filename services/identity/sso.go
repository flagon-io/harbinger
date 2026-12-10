package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Signing in through a workspace's single sign-on (docs/engineering/single-sign-on.md#signing-in). Identity proves the
// person; tenants keeps the workspace's connection and holds its secret, and does the provider's side through its
// client: finding the connection, and trading the provider's code for what its ID token proves.
//
//  1. POST /sso-sign-ins names the workspace (an address at its verified domains, or its slug), and answers where to
//     send the browser: the provider's authorization endpoint, with PKCE (S256), a state and a nonce, each 256 random
//     bits, kept 10 minutes and once only; and a binding, for the app to keep in a cookie, so the callback completes
//     only in the browser that started it.
//  2. POST /sso-callbacks takes the provider's code and state, with the binding: tenants exchanges the code and checks
//     the ID token; identity then asks that the address is proven by the provider and at one of the workspace's
//     verified domains, and finds the person: one already linked to the issuer and subject, or the account the
//     address is one of. Then a session, signed in by sso through that workspace.
//
// An owner tests a connection by the same flow (test_workspace_id), from their session: success records the test, and
// links them, and starts no session. An owner of a workspace that requires single sign-on, signed in by Harbinger's own
// means, trades a recovery code for a session that satisfies it for an hour (POST /sso-recovery-sessions).

// SSORequestLifetime is how long a sign-in may take at the provider.
const SSORequestLifetime = 10 * time.Minute

// WithRedirectURI returns the service telling providers to send people back to redirect: the app's /sso/callback.
func (s *Service) WithRedirectURI(redirect string) *Service {
	s.redirectURI = redirect
	return s
}

func (s *Service) registerSSO(api huma.API, tags []string) {
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "create-sso-sign-in", Method: http.MethodPost, Path: "/sso-sign-ins", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Start signing in through single sign-on",
		Description: "Starts a sign-in through a workspace's single sign-on, found by the address being signed in " +
			"(`email`, at one of the workspace's verified domains) or the workspace's slug (`workspace_slug`, its own " +
			"sign-in link): answers the provider's address to send the browser to (`authorization_url`: its " +
			"authorization endpoint for OpenID Connect, its single sign-on URL with an AuthnRequest for SAML), and a " +
			"`binding` to keep in the browser, in a cookie only the app reads, and send back with the callback, so a " +
			"sign-in completes only in the browser that started it. It works for 10 minutes, once. A workspace with " +
			"no tested single sign-on is 404, whether or not it exists. An owner tests their workspace's " +
			"connection, with the settings saved, by `test_workspace_id` from their session instead. One network may " +
			"start at most 30 sign-ins in 15 minutes, as at POST /sessions (429, with Retry-After).",
	}, s.createSSOSignIn)
	huma.Register(api, huma.Operation{
		OperationID: "create-sso-discovery", Method: http.MethodPost, Path: "/sso-discoveries", Tags: tags,
		Middlewares: noStore,
		Summary:     "Ask whether an address signs in through single sign-on",
		Description: "Whether the address being typed on the sign-in page is at a verified domain, or under one, of " +
			"a workspace with a tested single sign-on (`single_sign_on`): where it is, the page offers it at once. " +
			"The answer is the domain's alone, whatever comes before the @, whether or not anyone has an account " +
			"with it, and names no workspace: what starting a sign-in with the address (POST /sso-sign-ins) says " +
			"anyway. One network may ask 120 times in 15 minutes (429, with Retry-After).",
	}, s.createSSODiscovery)
	huma.Register(api, huma.Operation{
		OperationID: "create-sso-callback", Method: http.MethodPost, Path: "/sso-callbacks", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Finish signing in through single sign-on",
		Description: "Finishes a sign-in with what the provider sent back (`state`, and OpenID Connect's `code` or " +
			"the `saml_response` a SAML provider posted) and the browser's `binding`. OpenID Connect: the ID token " +
			"must be signed by the provider's keys, issued by the connection's issuer for its client, current, and " +
			"carry this sign-in's nonce, the address in it proven by the provider. SAML: the assertion must be signed " +
			"itself by one of the connection's certificates, issued by its entity ID, in response to this sign-in's " +
			"request, addressed and restricted to the workspace, current, and never seen before. Either way the " +
			"address must be at one of the workspace's verified domains. The person is the account already linked to " +
			"the provider's identity, or the account the address is one of, which it links. An address with no " +
			"account has one made, on the provider's word, where the workspace's directory sync provisioned it, or " +
			"its domain is open to joining there, and joins the workspace as a member; anywhere else it's refused. " +
			"Answers a session's token, shown once, signed in through the workspace's single sign-on. For an owner's " +
			"test, from the session that started it, it records the test, links them, and starts no session " +
			"(`test` true, no `token`). Anything that fails is 422, saying which step and why.",
	}, s.createSSOCallback)
	huma.Register(api, huma.Operation{
		OperationID: "create-sso-recovery-session", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/sso-recovery-sessions", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Recover access with a recovery code",
		Description: "For an owner of a workspace that requires single sign-on, signed in by password or emailed " +
			"code, when its provider fails them: spends one of their recovery codes and answers a new session, " +
			"shown once, that reaches the workspace for an hour, enough to fix or turn off its single sign-on. Every " +
			"owner is emailed, and the workspace's security log says so. A code that isn't theirs, or is used, or a " +
			"workspace that doesn't require single sign-on, is 422, one answer for all.",
	}, s.createRecoverySession)
}

type createSSOSignInInput struct {
	Body struct {
		Email           string              `json:"email,omitempty" required:"false" format:"email" maxLength:"254" doc:"The address being signed in: its workspace is the one whose verified domain it's at. Give this, workspace_slug or test_workspace_id." example:"ada@example.com"`
		WorkspaceSlug   string              `json:"workspace_slug,omitempty" required:"false" maxLength:"40" doc:"The workspace's slug, from its own sign-in link." example:"acme"`
		TestWorkspaceID *typeid.WorkspaceID `json:"test_workspace_id,omitempty" required:"false" doc:"The workspace whose connection the signed-in owner is testing."`
	}
}

type createSSODiscoveryInput struct {
	Body struct {
		Email string `json:"email" minLength:"3" maxLength:"254" doc:"The address being typed: only its domain is looked at." example:"ada@example.com"`
	}
}

type ssoDiscoveryOutput struct {
	Body struct {
		SingleSignOn bool `json:"single_sign_on" doc:"Whether the address's domain signs in through a workspace's single sign-on: start it with POST /sso-sign-ins." example:"true"`
	}
}

type ssoSignInOutput struct {
	Body struct {
		AuthorizationURL string    `json:"authorization_url" format:"uri" doc:"Where to send the browser: the provider's authorization endpoint, or its SAML single sign-on URL, for this sign-in." example:"https://login.example.com/authorize?client_id=harbinger&response_type=code"`
		Binding          string    `json:"binding" doc:"Keep it in the browser, in a cookie only the app reads, and send it back with the callback: a secret." example:"Zm9yIHRoZSBkb2NzLCBub3QgYSBiaW5kaW5nIGF0IGFsbA"`
		ExpiresAt        time.Time `json:"expires_at" doc:"When the sign-in stops working, in UTC: 10 minutes from now." example:"2026-12-08T09:40:00Z"`
	}
}

type createSSOCallbackInput struct {
	Body struct {
		State        string `json:"state" minLength:"1" maxLength:"128" doc:"The state the provider sent back: OpenID Connect's state, or SAML's RelayState." example:"c3RhdGUgZm9yIHRoZSBkb2NzLCBub3QgYSByZWFsIG9uZQ"`
		Code         string `json:"code,omitempty" required:"false" maxLength:"2048" doc:"OpenID Connect: the authorization code the provider sent back. Give this or saml_response." example:"provider-code"`
		SAMLResponse string `json:"saml_response,omitempty" required:"false" maxLength:"262144" doc:"SAML: the SAMLResponse the provider posted, base64, as it came. Give this or code." example:"PHNhbWxwOlJlc3BvbnNlIC4uLj4="`
		Binding      string `json:"binding" minLength:"1" maxLength:"128" doc:"The binding POST /sso-sign-ins answered, from the browser's cookie." example:"Zm9yIHRoZSBkb2NzLCBub3QgYSBiaW5kaW5nIGF0IGFsbA"`
	}
}

type ssoCallbackOutput struct {
	Body struct {
		Test          bool               `json:"test" doc:"Whether it was an owner's test: recorded, with no session started." example:"false"`
		WorkspaceID   typeid.WorkspaceID `json:"workspace_id" doc:"The workspace whose single sign-on it was."`
		WorkspaceSlug string             `json:"workspace_slug" doc:"Its slug, where to go next." example:"acme"`
		Token         *string            `json:"token,omitempty" required:"false" doc:"The session's token, shown this once; absent for a test." example:"hbs_bWFkZSB1cCBmb3IgdGhlIGRvY3MsIG5vdCBhIHRva2Vu"`
		ExpiresAt     *time.Time         `json:"expires_at,omitempty" required:"false" doc:"When the session ends unless it's used, in UTC; absent for a test." example:"2026-12-22T09:30:00Z"`
		User          *User              `json:"user,omitempty" required:"false" doc:"Who signed in; absent for a test."`
	}
}

type createRecoverySessionInput struct {
	Body struct {
		WorkspaceID typeid.WorkspaceID `json:"workspace_id" doc:"The workspace that requires single sign-on."`
		Code        string             `json:"code" minLength:"1" maxLength:"32" doc:"One of your recovery codes for it." example:"k7m2q-x9p4w"`
	}
}

func errSSO(f *tenantsclient.SSOFailure) error {
	msg := "Single sign-on didn't work (" + f.Step + "): " + f.Message
	if f.Fix != "" {
		msg += " " + f.Fix
	}
	return huma.Error422UnprocessableEntity(msg)
}

var (
	errNoSSO = huma.Error404NotFound("There's no single sign-on for that: sign in with your password or an " +
		"emailed code.")
	errSSOExpired = huma.Error422UnprocessableEntity("This sign-in expired, was used already, or was started in " +
		"another browser: start it again.")
	errNoTenants = errors.New("identity: no tenants client (WithWorkspaces)")
)

// random is 32 random bytes, URL-safe.
func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand never fails: it crashes the program instead
	return base64.RawURLEncoding.EncodeToString(b)
}

// createSSODiscovery says whether an address's domain has single sign-on a sign-in may use: the domain's answer, the
// same for every address at it, naming no workspace (docs/engineering/single-sign-on.md#offered-by-the-address).
func (s *Service) createSSODiscovery(ctx context.Context, in *createSSODiscoveryInput) (*ssoDiscoveryOutput, error) {
	if s.workspaces == nil {
		return nil, errNoTenants
	}
	if err := s.admit(ctx, discoveriesByClient); err != nil {
		return nil, err
	}
	out := &ssoDiscoveryOutput{}
	_, domain, found := strings.Cut(strings.TrimSpace(in.Body.Email), "@")
	if !found || domain == "" {
		return out, nil
	}
	_, err := s.workspaces.SSOAuthorization(ctx, tenantsclient.SSOAuthorizationRequest{Domain: domain, Probe: true})
	switch {
	case errors.Is(err, tenantsclient.ErrNoSSO):
		return out, nil
	case err != nil:
		return nil, err
	}
	out.Body.SingleSignOn = true
	return out, nil
}

func (s *Service) createSSOSignIn(ctx context.Context, in *createSSOSignInInput) (*ssoSignInOutput, error) {
	if s.workspaces == nil {
		return nil, errNoTenants
	}
	if err := s.admit(ctx, signInsByClient); err != nil {
		return nil, err
	}
	b := in.Body
	var req tenantsclient.SSOAuthorizationRequest
	var tester *uuid.UUID
	switch {
	case b.TestWorkspaceID != nil && b.Email == "" && b.WorkspaceSlug == "":
		user, _, ok := sessionOf(ctx)
		if !ok {
			return nil, errSignIn
		}
		id := b.TestWorkspaceID.UUID()
		req.Workspace, req.Tester, tester = typeid.WorkspaceID(id), typeid.UserID(user), &user
	case b.Email != "" && b.WorkspaceSlug == "" && b.TestWorkspaceID == nil:
		_, domain, found := strings.Cut(strings.TrimSpace(b.Email), "@")
		if !found || domain == "" {
			return nil, errNoSSO
		}
		req.Domain = domain
	case b.WorkspaceSlug != "" && b.Email == "" && b.TestWorkspaceID == nil:
		req.Slug = strings.ToLower(strings.TrimSpace(b.WorkspaceSlug))
	default:
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
			Location: "body", Message: "give one of email, workspace_slug and test_workspace_id"})
	}
	state, nonce, verifier, binding := random(), random(), random(), random()
	req.State = state
	authz, err := s.workspaces.SSOAuthorization(ctx, req)
	if errors.Is(err, tenantsclient.ErrNoSSO) {
		return nil, errNoSSO
	}
	if err != nil {
		return nil, err
	}
	if authz.Failure != nil {
		return nil, errSSO(authz.Failure)
	}
	if authz.Protocol == "saml" {
		// SAML's response answers its request by the request's ID, kept where OpenID Connect keeps its nonce; it has
		// no PKCE.
		nonce, verifier = authz.RequestID, ""
	}
	expires := time.Now().Add(SSORequestLifetime)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.DeleteExpiredSSORequests(ctx); err != nil {
			return err
		}
		return q.CreateSSORequest(ctx, store.CreateSSORequestParams{StateHash: hash(state),
			BindingHash: hash(binding), Nonce: nonce, CodeVerifier: verifier, WorkspaceID: authz.Workspace.UUID(),
			ConnectionID: authz.Connection.UUID(), SettingsVersion: authz.Version, TesterID: tester, ExpiresAt: expires})
	})
	if err != nil {
		return nil, err
	}
	out := &ssoSignInOutput{}
	out.Body.Binding, out.Body.ExpiresAt = binding, expires.UTC()
	if authz.Protocol == "saml" {
		out.Body.AuthorizationURL = authz.RedirectURL
		return out, nil
	}
	u, err := url.Parse(authz.AuthorizationEndpoint)
	if err != nil {
		return nil, err
	}
	challenge := sha256.Sum256([]byte(verifier))
	query := u.Query()
	for k, v := range map[string]string{"response_type": "code", "client_id": authz.ClientID,
		"redirect_uri": s.redirectURI, "scope": "openid email", "state": state, "nonce": nonce,
		"code_challenge":        base64.RawURLEncoding.EncodeToString(challenge[:]),
		"code_challenge_method": "S256"} {
		query.Set(k, v)
	}
	u.RawQuery = query.Encode()
	out.Body.AuthorizationURL = u.String()
	return out, nil
}

func (s *Service) createSSOCallback(ctx context.Context, in *createSSOCallbackInput) (*ssoCallbackOutput, error) {
	if s.workspaces == nil {
		return nil, errNoTenants
	}
	if err := s.admit(ctx, signInsByClient); err != nil {
		return nil, err
	}
	if (in.Body.Code == "") == (in.Body.SAMLResponse == "") {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
			Location: "body", Message: "give one of code and saml_response"})
	}
	// Used up whatever happens next: a state answers once.
	req, err := store.New(s.pool).TakeSSORequest(ctx, hash(in.Body.State))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSSOExpired
	}
	if err != nil {
		return nil, err
	}
	if !req.Live || subtle.ConstantTimeCompare(req.BindingHash, hash(in.Body.Binding)) != 1 {
		return nil, errSSOExpired
	}
	test := req.TesterID != nil
	if test {
		if user, _, ok := sessionOf(ctx); !ok || user != *req.TesterID {
			return nil, errSSOExpired // a test completes in the session that started it
		}
	}
	exchange := tenantsclient.SSOExchangeRequest{Workspace: typeid.WorkspaceID(req.WorkspaceID),
		Connection: typeid.SSOConnectionID(req.ConnectionID), Version: req.SettingsVersion, Test: test, Code: in.Body.Code,
		CodeVerifier: req.CodeVerifier, SAMLResponse: in.Body.SAMLResponse, Nonce: req.Nonce, RedirectURI: s.redirectURI}
	if test {
		exchange.Tester = typeid.UserID(*req.TesterID)
	}
	proved, err := s.workspaces.SSOExchange(ctx, exchange)
	if errors.Is(err, tenantsclient.ErrNoSSO) {
		return nil, huma.Error422UnprocessableEntity("The workspace's single sign-on changed while you were " +
			"signing in: start again.")
	}
	if err != nil {
		return nil, err
	}
	if proved.Failure != nil {
		return nil, errSSO(proved.Failure)
	}
	user, created, refusal, err := s.ssoPerson(ctx, req, proved)
	if err != nil {
		return nil, err
	}
	if refusal != "" {
		if user != uuid.Nil() {
			s.logSSO(ctx, user, securitylog.SSORefused, req.WorkspaceID)
		}
		if test {
			s.failTest(ctx, req, proved, "There's no Harbinger account with the address the provider signed you in "+
				"with.", "Sign in at the provider as yourself, with one of your account's addresses.")
		}
		return nil, huma.Error422UnprocessableEntity(refusal)
	}
	out := &ssoCallbackOutput{}
	out.Body.Test, out.Body.WorkspaceID = test, typeid.WorkspaceID(req.WorkspaceID)
	if test {
		if *req.TesterID != user {
			s.failTest(ctx, req, proved, "The provider signed in an address that's another account's.",
				"Sign in at the provider as yourself, with one of your account's addresses.")
			return nil, huma.Error422UnprocessableEntity("Single sign-on didn't work (account): the provider " +
				"signed in " + proved.Email + ", which is another account's. Test it as yourself.")
		}
		err := s.workspaces.SSOTested(ctx, tenantsclient.SSOTest{Workspace: typeid.WorkspaceID(req.WorkspaceID),
			Connection: typeid.SSOConnectionID(req.ConnectionID), Version: req.SettingsVersion, User: typeid.UserID(user),
			Passed: proved.Passed})
		if errors.Is(err, tenantsclient.ErrNoSSO) {
			return nil, huma.Error422UnprocessableEntity("The settings changed while you were testing them: test " +
				"them again.")
		}
		if err != nil {
			return nil, err
		}
	}
	if err := s.link(ctx, user, req, proved); err != nil {
		return nil, err
	}
	if created || (proved.Provisioned && !test) {
		if created {
			s.logSSO(ctx, user, securitylog.SSOAccountCreated, req.WorkspaceID)
		}
		if proved.Provisioned && !test {
			// Provisioned by the workspace's directory sync, and linked to no account until now: this one is theirs,
			// and a member. Gone from the directory meanwhile, they're signed in all the same, a member of nothing new.
			err = s.workspaces.SSOProvisioned(ctx, tenantsclient.SSOProvision{
				Workspace: typeid.WorkspaceID(req.WorkspaceID), User: typeid.UserID(user), Email: proved.Email})
			if errors.Is(err, tenantsclient.ErrNoSSO) {
				err = nil
			}
		} else {
			// Made on the provider's word, for this workspace: they join it, as anyone at the domain may.
			err = s.workspaces.JoinAtDomain(ctx, tenantsclient.DomainJoin{Workspace: typeid.WorkspaceID(req.WorkspaceID),
				User: typeid.UserID(user)})
			if errors.Is(err, tenantsclient.ErrNotJoinable) {
				err = nil
			}
		}
		if err != nil {
			return nil, err
		}
	}
	m, err := s.workspaces.Membership(ctx, user, req.WorkspaceID)
	switch {
	case err == nil:
		out.Body.WorkspaceSlug = m.Slug
	case !errors.Is(err, auth.ErrNoWorkspace):
		return nil, err
	}
	if test {
		return out, nil
	}
	var session store.IdentitySession
	var token string
	var signedIn User
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		session, token, signedIn, err = s.startSession(ctx, store.New(tx), user, auth.SignInSSO, &req.WorkspaceID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.logSSO(ctx, user, securitylog.SSOSignedIn, req.WorkspaceID)
	expires := session.ExpiresAt.UTC()
	out.Body.Token, out.Body.ExpiresAt, out.Body.User = &token, &expires, &signedIn
	return out, nil
}

// failTest keeps an owner's test that every check of tenants' passed, and identity refused: the account the provider
// signed in isn't theirs. Kept with the settings it tested, for their page to say step by step; a miss is logged.
func (s *Service) failTest(ctx context.Context, req store.TakeSSORequestRow, proved tenantsclient.SSOExchange,
	message, fix string) {
	err := s.workspaces.SSOTested(ctx, tenantsclient.SSOTest{Workspace: typeid.WorkspaceID(req.WorkspaceID),
		Connection: typeid.SSOConnectionID(req.ConnectionID), Version: req.SettingsVersion,
		User: typeid.UserID(*req.TesterID), Passed: proved.Passed,
		Failure: &tenantsclient.SSOFailure{Step: "account", Message: message, Fix: fix}})
	if err != nil && !errors.Is(err, tenantsclient.ErrNoSSO) {
		slog.ErrorContext(ctx, "keeping a single sign-on test", "error", err.Error())
	}
}

// ssoPerson is who the provider proved, and why they're refused, if they are: the address must be proven by the
// provider and at one of the workspace's verified domains, so a provider can't speak for an address it doesn't own.
// The person is the account linked to the issuer and subject already, whatever the address says now, or else the
// account the address is one of. An address with no account has one made, on the provider's word (created), where
// the address's domain is open to joining the workspace and it isn't an owner's test; anywhere else it's refused. user
// is set, where it's known, even when refused, for their security log.
func (s *Service) ssoPerson(ctx context.Context, req store.TakeSSORequestRow, proved tenantsclient.SSOExchange) (
	user uuid.UUID, created bool, refusal string, err error) {
	q := store.New(s.pool)
	user, err = q.ExternalIdentity(ctx, store.ExternalIdentityParams{ConnectionID: req.ConnectionID,
		WorkspaceID: req.WorkspaceID, Issuer: proved.Issuer, Subject: proved.Subject})
	if errors.Is(err, pgx.ErrNoRows) && proved.Email != "" {
		user, err = q.UserIDByEmail(ctx, proved.Email)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		user, err = uuid.Nil(), nil
	}
	if err != nil {
		return uuid.Nil(), false, "", err
	}
	switch {
	case !proved.EmailVerified:
		return user, false, "Single sign-on didn't work (email): the provider didn't say it verified the address, " +
			"so it can't vouch for it.", nil
	case !proved.AtVerifiedDomain:
		return user, false, "Single sign-on didn't work (domain): the address the provider signed in isn't at one " +
			"of the workspace's verified domains.", nil
	case user == uuid.Nil() && proved.Provisioned && req.TesterID == nil:
		// The workspace's directory provisioned them, and its provider has just proven the address: their account
		// is made on its word.
		user, err = s.provisionAccount(ctx, proved)
		return user, err == nil, "", err
	case user == uuid.Nil() && (!proved.JoiningEnabled || req.TesterID != nil):
		return user, false, "Single sign-on didn't work (account): there's no Harbinger account with the address " +
			"the provider signed in. Sign up, or ask to be invited, first.", nil
	case user == uuid.Nil():
		user, created, err = s.signUpOnProvidersWord(ctx, proved.Email)
		return user, created, "", err
	}
	return user, false, "", nil
}

// signUpOnProvidersWord makes an account with the address the workspace's provider proved, as its primary: the
// provider vouched for it, at a domain the workspace owns and has opened to joining. Made meanwhile, by another
// sign-in or a sign-up, it's that account, and made is false.
func (s *Service) signUpOnProvidersWord(ctx context.Context, email string) (user uuid.UUID, made bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		user, err = signUp(ctx, store.New(tx), email)
		return err
	})
	if err != nil {
		if found, findErr := store.New(s.pool).UserIDByEmail(ctx, email); findErr == nil {
			return found, false, nil
		}
		return uuid.Nil(), false, err
	}
	return user, true, nil
}

// provisionAccount makes the account for someone the workspace's directory sync provisioned, signing in through its
// single sign-on for the first time: the address the provider proved is their primary, proven, and their name is the
// one the directory gave, when it gave one.
func (s *Service) provisionAccount(ctx context.Context, proved tenantsclient.SSOExchange) (uuid.UUID, error) {
	var user uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if user, err = signUp(ctx, q, strings.ToLower(strings.TrimSpace(proved.Email))); err != nil {
			return err
		}
		name := strings.TrimSpace(proved.Name)
		if name == "" || utf8.RuneCountInString(name) > 100 {
			return nil
		}
		return q.SetUserName(ctx, store.SetUserNameParams{ID: user, Name: &name})
	})
	return user, err
}

// link records that the provider's identity is user's, through this workspace's single sign-on.
func (s *Service) link(ctx context.Context, user uuid.UUID, req store.TakeSSORequestRow,
	proved tenantsclient.SSOExchange) error {
	linked, err := store.New(s.pool).LinkExternalIdentity(ctx, store.LinkExternalIdentityParams{UserID: user,
		WorkspaceID: req.WorkspaceID, ConnectionID: req.ConnectionID, Issuer: proved.Issuer,
		Subject: proved.Subject})
	if err != nil {
		return err
	}
	if linked != user {
		return huma.Error422UnprocessableEntity("Single sign-on didn't work (account): the provider's identity " +
			"is another account's.")
	}
	return nil
}

// logSSO writes a single sign-on sign-in, or its refusal, to the person's log. A miss is logged, never the answer.
func (s *Service) logSSO(ctx context.Context, user uuid.UUID, action string, workspace uuid.UUID) {
	err := securitylog.ForUser(ctx, s.pool, user, securitylog.Event{Action: action, User: user,
		Subjects: map[string]uuid.UUID{"workspace_id": workspace}})
	if err != nil {
		slog.ErrorContext(ctx, "recording a single sign-on", "error", err.Error())
	}
}

func (s *Service) createRecoverySession(ctx context.Context, in *createRecoverySessionInput) (*sessionOutput, error) {
	if s.workspaces == nil {
		return nil, errNoTenants
	}
	p, ok := auth.PrincipalFrom(ctx)
	if !ok || p.Kind != credential.Session {
		return nil, errSignIn
	}
	if p.SignInMethod != "password" && p.SignInMethod != "email_code" {
		return nil, huma.Error403Forbidden("A recovery code takes a session signed in by your password or an " +
			"emailed code.")
	}
	if err := s.admit(ctx, signInsByClient); err != nil {
		return nil, err
	}
	workspace := in.Body.WorkspaceID.UUID()
	err := s.workspaces.SSORecover(ctx, tenantsclient.SSORecovery{Workspace: typeid.WorkspaceID(workspace), User: typeid.UserID(p.User),
		Code: in.Body.Code})
	if err != nil && (errors.Is(err, tenantsclient.ErrNoSSO) || workspace == uuid.Nil()) {
		return nil, huma.Error422UnprocessableEntity("That recovery code doesn't work: it isn't yours, it's been " +
			"used, or the workspace doesn't require single sign-on.")
	}
	if err != nil {
		return nil, err
	}
	var session store.IdentitySession
	var token string
	var signedIn User
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		session, token, signedIn, err = s.startSession(ctx, store.New(tx), p.User, auth.SignInRecoveryCode,
			&workspace)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &sessionOutput{Location: "/sessions/current"}
	out.Body.Token, out.Body.ExpiresAt, out.Body.User = token, session.ExpiresAt.UTC(), signedIn
	return out, nil
}

// The internal endpoints: the edge's question about tokens under a requirement, and tenants' about who has signed in
// through a connection.

func (s *Service) signOnsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.SignOnRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	signedIn, err := store.New(s.pool).SignedInThrough(r.Context(), store.SignedInThroughParams{UserID: in.User.UUID(),
		WorkspaceID: (*uuid.UUID)(&in.Workspace), Since: in.Since, IdleSince: time.Now().Add(-SessionIdle)})
	if err != nil {
		slog.ErrorContext(r.Context(), "finding a single sign-on session", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, identityclient.SignOn{SignedIn: signedIn})
}

func (s *Service) ssoLinksEndpoint(w http.ResponseWriter, r *http.Request) {
	var in identityclient.SSOLinksRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 1<<20), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	linked, err := store.New(s.pool).SSOLinked(r.Context(), store.SSOLinkedParams{WorkspaceID: in.Workspace.UUID(),
		Issuer: in.Issuer, UserIds: typeid.UUIDs(in.Users)})
	if err != nil {
		slog.ErrorContext(r.Context(), "finding single sign-on links", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, identityclient.SSOLinks{Linked: typeid.IDs[typeid.UserID](linked)})
}
