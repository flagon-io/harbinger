package tenants

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/elimity-com/scim"
	scimerrors "github.com/elimity-com/scim/errors"
	"github.com/elimity-com/scim/optional"
	"github.com/elimity-com/scim/schema"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/service"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/identity/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Directory sync by SCIM 2.0 (docs/engineering/single-sign-on.md#directory-sync): a workspace's identity provider
// provisions and deprovisions its members. Its owners make the tokens the provider sends (hbd_, kept as their
// hashes), through the API's operations here; the provider calls the SCIM endpoint, a plain route
// (service.Router) whose wire format RFC 7644 fixes, which elimity-com/scim serves: the protocol (its resource types,
// schemas, filters, PATCH's operations, its errors) is the library's, and what a provisioned person does to the
// workspace's members is ours, below.
//
// A provisioned person is kept as the provider sent them (tenants.scim_users), at an address at one of the
// workspace's verified domains. While the provider has them active, the account at that address is a member: at once
// when there's an account, else when they first sign in through the workspace's single sign-on, which makes them one.
// Deactivated or deleted, they're out of the workspace, as if an owner had removed them, its last owner excepted.

const (
	// SCIMPath is where a workspace's SCIM endpoint is, under the API: SCIM's own paths (/Users,
	// /ServiceProviderConfig, ...) follow it.
	SCIMPath = "/workspaces/{workspaceId}/scim/v2"
	// SCIMTokensPerWorkspace is how many directory sync tokens a workspace may have at once: one for its provider, and
	// another while it rotates.
	SCIMTokensPerWorkspace = 5
	// scimBodyMax is the most of a SCIM request's body read: RFC 7644's ServiceProviderConfig says bulk's limit,
	// which no single resource comes near.
	scimBodyMax = 1 << 20
)

// scimBaseURL is a workspace's SCIM endpoint, as its provider is told it: under the API's public URL (WithPublicURL).
func (s *Service) scimBaseURL(workspace uuid.UUID) string {
	return s.publicURL + strings.Replace(SCIMPath, "{workspaceId}", typeid.WorkspaceID(workspace).String(), 1)
}

// Routes implements service.Router: each workspace's SCIM endpoint.
func (s *Service) Routes(mux service.Mux) {
	mux.HandleFunc(SCIMPath+"/", s.scimEndpoint)
}

func (s *Service) registerSCIMTokens(api huma.API, tags []string) {
	path := "/workspaces/{workspaceId}/scim-tokens"
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-scim-tokens", Extensions: httpapi.Permission("domains:see"), Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: path, Tags: tags,
		Middlewares: httpapi.NoStore(),
		Summary:     "List a workspace's directory sync tokens",
		Description: "The tokens the workspace's identity provider sends to its SCIM endpoint (`base_url`), the " +
			"newest first, for its owners and admins: never a token itself, only its `hint`. At most five.",
	}, s.listSCIMTokens)
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-scim-token", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: path, Tags: tags,
		Middlewares:   httpapi.NoStore(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Make a directory sync token",
		Description: "Makes a token for the workspace's identity provider to provision and deprovision its members " +
			"by SCIM 2.0, for its owners: enter it at the provider with the endpoint, `base_url`. The token is in " +
			"`token`, shown this once; it starts hbd_ and ends in a checksum, so secret scanners know one when they " +
			"see it, and works at that endpoint alone, until it's revoked. At most five at once (422 past that). " +
			"Its making is in the workspace's security log.",
	}, idempotency.WithoutField("token"))), s.createSCIMToken)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-scim-token", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: path + "/{scimTokenId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke a directory sync token",
		Description: "Revokes one of the workspace's directory sync tokens, for its owners: from the next request on, " +
			"the provider sending it is refused (401). Its revoking is in the workspace's security log. One already " +
			"revoked, or another workspace's, is 404.",
	}, s.deleteSCIMToken)
}

// SCIMToken is one of a workspace's directory sync tokens as the API shows it: never the token itself.
type SCIMToken struct {
	ID         typeid.SCIMTokenID `json:"id" doc:"The token's ID."`
	Name       string             `json:"name" doc:"What it's for, as its maker named it." example:"Identity provider"`
	Hint       string             `json:"hint" doc:"Enough of it to tell it apart: its prefix and its last four characters." example:"hbd_…x7Qe"`
	BaseURL    string             `json:"base_url" format:"uri" doc:"The workspace's SCIM endpoint, where the token works: what to enter at the provider as its base URL." example:"https://api.useharbinger.com/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mw/scim/v2"`
	CreatedBy  typeid.UserID      `json:"created_by" doc:"The owner who made it."`
	CreatedAt  time.Time          `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	LastUsedAt *time.Time         `json:"last_used_at" nullable:"true" doc:"When the provider last used it, to the minute, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
}

type scimTokensInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type scimTokensOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []SCIMToken `nullable:"false"`
}

type createSCIMTokenInput struct {
	httpapi.InWorkspace
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"100" doc:"What it's for, 1 to 100 characters." example:"Identity provider"`
	}
}

type createdSCIMTokenOutput struct {
	Body struct {
		SCIMToken
		Token string `json:"token" doc:"The token, shown this once: the provider sends it as Authorization: Bearer." example:"hbd_madeUpForTheDocsNotARealToken000x7Qe"`
	}
}

type scimTokenInput struct {
	httpapi.InWorkspace
	SCIMTokenID typeid.SCIMTokenID `path:"scimTokenId" doc:"The token's ID."`
}

var errNoSCIMToken = huma.Error404NotFound("There's no such directory sync token.")

func (s *Service) toSCIMToken(workspace uuid.UUID, t store.TenantsScimToken) SCIMToken {
	return SCIMToken{ID: typeid.SCIMTokenID(t.ID), Name: t.Name, Hint: credential.DirectoryTokenPrefix + "…" + t.TokenHint,
		BaseURL: s.scimBaseURL(workspace), CreatedBy: typeid.UserID(t.CreatedBy), CreatedAt: t.CreatedAt.UTC(),
		LastUsedAt: utc(t.LastUsedAt)}
}

func (s *Service) listSCIMTokens(ctx context.Context, in *scimTokensInput) (*scimTokensOutput, error) {
	_, m, err := ssoCaller(ctx, false)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.SCIMTokensParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.TenantsScimToken
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).SCIMTokens(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(t store.TenantsScimToken) any { return t.ID })
	if err != nil {
		return nil, err
	}
	out := &scimTokensOutput{Link: link, Body: []SCIMToken{}}
	for _, t := range rows {
		out.Body = append(out.Body, s.toSCIMToken(m.Workspace, t))
	}
	return out, nil
}

func (s *Service) createSCIMToken(ctx context.Context, in *createSCIMTokenInput) (*createdSCIMTokenOutput, error) {
	user, m, err := ssoCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Body.Name)
	if name == "" {
		return nil, invalid("body.name", "is required")
	}
	secret, err := credential.New(credential.DirectoryTokenPrefix)
	if err != nil {
		return nil, err
	}
	var t store.TenantsScimToken
	full := errors.New("full")
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil { // one change to who may provision at a time, so the count holds
			return err
		}
		n, err := q.SCIMTokenCount(ctx)
		if err != nil {
			return err
		}
		if n >= SCIMTokensPerWorkspace {
			return full
		}
		if t, err = q.CreateSCIMToken(ctx, store.CreateSCIMTokenParams{Name: name, TokenHash: tokenHash(secret),
			TokenHint: credential.Hint(secret), CreatedBy: user}); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.SCIMTokenCreated, User: user,
			Subjects: map[string]uuid.UUID{"scim_token_id": t.ID}})
	})
	if errors.Is(err, full) {
		return nil, huma.Error422UnprocessableEntity("This workspace has five directory sync tokens, the most it may " +
			"have. Revoke one to make another.")
	}
	if err != nil {
		return nil, err
	}
	out := &createdSCIMTokenOutput{}
	out.Body.SCIMToken, out.Body.Token = s.toSCIMToken(m.Workspace, t), secret
	return out, nil
}

func (s *Service) deleteSCIMToken(ctx context.Context, in *scimTokenInput) (*struct{}, error) {
	user, m, err := ssoCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		id, err := store.New(tx).DeleteSCIMToken(ctx, in.SCIMTokenID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSCIMToken
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.SCIMTokenRevoked, User: user,
			Subjects: map[string]uuid.UUID{"scim_token_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// The SCIM endpoint.

type scimCallerKey struct{}

// scimCaller is who's calling a workspace's SCIM endpoint: the workspace, by one of its tokens, or by its own test's
// credential (test, token zero), which only reads. note is what the request did, for its recent activity.
type scimCaller struct {
	workspace, token uuid.UUID
	test             bool
	note             *scimNote
}

// scimEndpoint authenticates the provider by its token, in the workspace the path names, and hands the request to
// the SCIM server. A token that isn't one of that workspace's, or a workspace that isn't, is 401 alike: the token proves
// nothing about anywhere else.
func (s *Service) scimEndpoint(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("workspaceId")
	ws, parseErr := typeid.Parse[typeid.WorkspaceID](raw)
	secret, ok := bearerToken(r.Header.Get("Authorization"))
	if parseErr != nil || !ok || !credential.Valid(credential.DirectoryTokenPrefix, secret) {
		scimRefuse(w)
		return
	}
	ctx := r.Context()
	var token uuid.UUID
	test := false
	err := database.InTenant(ctx, s.pool, ws.UUID(), func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		token, err = q.UseSCIMToken(ctx, tokenHash(secret))
		if errors.Is(err, pgx.ErrNoRows) {
			_, err = q.UseSCIMTestCredential(ctx, tokenHash(secret))
			test = err == nil
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		scimRefuse(w)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "authenticating a directory sync token", "error", err.Error())
		writeSCIMError(w, scimerrors.ScimErrorInternal)
		return
	}
	caller := scimCaller{workspace: ws.UUID(), token: token, test: test, note: &scimNote{}}
	rec := &scimRecorder{ResponseWriter: w}
	start := time.Now()
	defer func() {
		s.recordSCIM(context.WithoutCancel(ctx), caller, r.Method,
			strings.TrimPrefix(r.URL.Path, "/workspaces/"+raw+"/scim/v2"), rec.status, time.Since(start))
	}()
	w = rec
	if test && r.Method != http.MethodGet {
		writeSCIMError(w, scimerrors.ScimError{Status: http.StatusForbidden,
			Detail: "A directory sync test's credential only reads."})
		return
	}
	r = r.WithContext(context.WithValue(ctx, scimCallerKey{}, caller))
	r.Body = http.MaxBytesReader(w, r.Body, scimBodyMax)
	server, err := scim.NewServer(&scim.ServerArgs{
		ServiceProviderConfig: &scim.ServiceProviderConfig{
			DocumentationURI: optional.NewString("https://docs.useharbinger.com/engineering/single-sign-on#directory-sync"),
			AuthenticationSchemes: []scim.AuthenticationScheme{{Type: scim.AuthenticationTypeOauthBearerToken,
				Name: "Bearer token", Description: "A directory sync token (hbd_) its owners made for the workspace.",
				Primary: true}},
			MaxResults: 100, SupportFiltering: true, SupportPatch: true,
		},
		ResourceTypes: []scim.ResourceType{{ID: optional.NewString("User"), Name: "User", Endpoint: "/Users",
			Description: optional.NewString("A person the workspace's identity provider provisions."),
			Schema:      schema.CoreUserSchema(), Handler: scimUsers{s: s}}},
	}, scim.WithBaseURL(s.scimBaseURL(ws.UUID())))
	if err != nil {
		slog.ErrorContext(ctx, "starting the SCIM server", "error", err.Error())
		writeSCIMError(w, scimerrors.ScimErrorInternal)
		return
	}
	http.StripPrefix("/workspaces/"+raw+"/scim", server).ServeHTTP(w, r)
}

// bearerToken is the token in an Authorization header's Bearer scheme.
func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return "", false
	}
	return strings.TrimSpace(token), true
}

func scimRefuse(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="scim"`)
	writeSCIMError(w, scimerrors.ScimError{Status: http.StatusUnauthorized,
		Detail: "This directory sync token doesn't work here: it's mistyped, revoked, or another workspace's."})
}

// writeSCIMError answers a SCIM error, as RFC 7644 section 3.12 shapes it.
func writeSCIMError(w http.ResponseWriter, e scimerrors.ScimError) {
	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(e.Status)
	body := map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:Error"},
		"status": strconv.Itoa(e.Status)}
	if e.Detail != "" {
		body["detail"] = e.Detail
	}
	if e.ScimType != "" {
		body["scimType"] = e.ScimType
	}
	answer(w, body)
}

// scimUsers is the User resource type's handler: scim.ResourceHandler.
type scimUsers struct{ s *Service }

func callerOf(r *http.Request) scimCaller {
	c, _ := r.Context().Value(scimCallerKey{}).(scimCaller) // set by scimEndpoint before any handler runs
	return c
}

// scimUser is a provisioned person as the provider sent them, checked.
type scimUser struct {
	userName, email                            string
	externalID, givenName, familyName, display *string
	active                                     bool
}

func scimInvalid(detail string) scimerrors.ScimError {
	return scimerrors.ScimError{ScimType: scimerrors.ScimTypeInvalidValue, Detail: detail,
		Status: http.StatusBadRequest}
}

var errSCIMNotFound = scimerrors.ScimError{Status: http.StatusNotFound, Detail: "There's no such user."}

// attr reads a resource's attribute, its name in any case, as SCIM's names are.
func attr(attrs map[string]any, name string) (any, bool) {
	for k, v := range attrs {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return nil, false
}

func attrString(attrs map[string]any, name string) *string {
	v, _ := attr(attrs, name)
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil
	}
	s = strings.TrimSpace(s)
	return &s
}

// toSCIMUser reads a User's attributes: userName, its address (the primary of emails, or the first, or else the
// userName when it's an address), name, displayName, externalId and active (true unless it says).
func toSCIMUser(attrs map[string]any) (scimUser, error) {
	var u scimUser
	name := attrString(attrs, "userName")
	if name == nil || len(*name) > 256 {
		return u, scimInvalid("userName is required, 256 characters at most.")
	}
	u.userName = *name
	u.externalID, u.display = attrString(attrs, "externalId"), attrString(attrs, "displayName")
	if n, ok := attr(attrs, "name"); ok {
		if m, ok := n.(map[string]any); ok {
			u.givenName, u.familyName = attrString(m, "givenName"), attrString(m, "familyName")
		}
	}
	for _, p := range []*string{u.externalID, u.display, u.givenName, u.familyName} {
		if p != nil && len(*p) > 256 {
			return u, scimInvalid("An attribute is longer than 256 characters.")
		}
	}
	u.active = true
	if a, ok := attr(attrs, "active"); ok && a != nil {
		b, ok := a.(bool)
		if !ok {
			return u, scimInvalid("active is a boolean.")
		}
		u.active = b
	}
	if emails, ok := attr(attrs, "emails"); ok {
		list, _ := emails.([]any)
		for _, e := range list {
			m, _ := e.(map[string]any)
			value := attrString(m, "value")
			if value == nil {
				continue
			}
			p, _ := attr(m, "primary")
			primary, _ := p.(bool)
			if u.email == "" || primary {
				u.email = address(*value)
			}
		}
	}
	if u.email == "" {
		u.email = address(u.userName)
	}
	if u.email == "" {
		return u, scimInvalid("The user needs an email address: send emails, or a userName that's one.")
	}
	return u, nil
}

// scimResource is a provisioned person as SCIM shows them.
func scimResource(u store.TenantsScimUser) scim.Resource {
	attrs := scim.ResourceAttributes{"userName": u.UserName, "active": u.Active,
		"emails": []any{map[string]any{"value": u.Email, "type": "work", "primary": true}}}
	name := map[string]any{}
	if u.GivenName != nil {
		name["givenName"] = *u.GivenName
	}
	if u.FamilyName != nil {
		name["familyName"] = *u.FamilyName
	}
	if len(name) > 0 {
		attrs["name"] = name
	}
	if u.DisplayName != nil {
		attrs["displayName"] = *u.DisplayName
	}
	created, modified := u.CreatedAt.UTC(), u.UpdatedAt.UTC()
	res := scim.Resource{ID: typeid.SCIMUserID(u.ID).String(), Attributes: attrs,
		Meta: scim.Meta{Created: &created, LastModified: &modified,
			Version: `W/"` + strconv.FormatInt(u.UpdatedAt.UnixMicro(), 10) + `"`}}
	if u.ExternalID != nil {
		res.ExternalID = optional.NewString(*u.ExternalID)
	}
	return res
}

// filterable is a resource's attributes with its id and externalId, which a filter may name too.
func filterable(res scim.Resource) map[string]any {
	m := map[string]any{"id": res.ID}
	maps.Copy(m, res.Attributes)
	if res.ExternalID.Present() {
		m["externalId"] = res.ExternalID.Value()
	}
	return m
}

// write checks u and stores it, as a new person (id nil) or over the one with this ID, and moves the workspace's
// members to match, all in one transaction under the members' lock: the answer is the person as stored.
func (h scimUsers) write(r *http.Request, id *uuid.UUID, u scimUser) (scim.Resource, error) {
	ctx, c, s := r.Context(), callerOf(r), h.s
	if at, err := s.atVerifiedDomain(ctx, c.workspace, u.email); err != nil {
		return scim.Resource{}, err
	} else if !at {
		return scim.Resource{}, scimInvalid("The user's address isn't at one of the workspace's verified domains.")
	}
	account, err := s.accountAt(ctx, u.email)
	if err != nil {
		return scim.Resource{}, err
	}
	var row store.TenantsScimUser
	err = s.changeMembers(ctx, c.workspace, func(tx pgx.Tx, q *store.Queries) error {
		var before *store.TenantsScimUser
		if id != nil {
			was, err := q.SCIMUser(ctx, *id)
			if errors.Is(err, pgx.ErrNoRows) {
				return errSCIMNotFound
			}
			if err != nil {
				return err
			}
			before = &was
			if was.Email == u.email && was.UserID != nil {
				account = was.UserID // the same address: the account it's linked to stays, whatever identity says
			}
		}
		var err error
		if before != nil && before.Active && !u.active && c.note != nil {
			c.note.deactivated = true
		}
		if before == nil {
			row, err = q.CreateSCIMUser(ctx, store.CreateSCIMUserParams{UserName: u.userName, ExternalID: u.externalID,
				Email: u.email, GivenName: u.givenName, FamilyName: u.familyName, DisplayName: u.display,
				Active: u.active, UserID: account})
		} else {
			row, err = q.UpdateSCIMUser(ctx, store.UpdateSCIMUserParams{ID: before.ID, UserName: u.userName,
				ExternalID: u.externalID, Email: u.email, GivenName: u.givenName, FamilyName: u.familyName,
				DisplayName: u.display, Active: u.active, UserID: account})
		}
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return scimerrors.ScimError{ScimType: scimerrors.ScimTypeUniqueness, Status: http.StatusConflict,
				Detail: "Another user has this userName or address, or is the same account."}
		}
		if err != nil {
			return err
		}
		return s.syncMember(ctx, tx, q, c, before, &row)
	})
	if err != nil {
		return scim.Resource{}, scimError(err)
	}
	return scimResource(row), nil
}

// accountAt is the account whose proven address this is, or nil for none.
func (s *Service) accountAt(ctx context.Context, email string) (*uuid.UUID, error) {
	if s.people == nil {
		return nil, errors.New("tenants: no identity client (WithPeople)")
	}
	id, err := s.people.PersonByEmail(ctx, email)
	if errors.Is(err, client.ErrNoPerson) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// syncMember moves the workspace's members to match a provisioned person, before and after a change (after nil for
// deleted): linked to an account and active, they're a member, as they were or as a member; otherwise the account it
// was linked to is out of the workspace, as an owner removing them would leave it, unless it's the last owner (409).
func (s *Service) syncMember(ctx context.Context, tx pgx.Tx, q *store.Queries, c scimCaller,
	before, after *store.TenantsScimUser) error {
	var member *uuid.UUID
	if after != nil && after.Active {
		member = after.UserID
	}
	if before != nil && before.UserID != nil && (member == nil || *member != *before.UserID) {
		if err := s.deprovision(ctx, tx, q, c, before.ID, *before.UserID); err != nil {
			return err
		}
	}
	if member == nil {
		return nil
	}
	if _, err := q.Member(ctx, *member); err == nil {
		return nil // a member already, with the role they have
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := q.AddMember(ctx, store.AddMemberParams{UserID: *member, Role: string(auth.RoleMember)}); err != nil {
		return err
	}
	if err := s.memberAdded(ctx, tx, *member, string(auth.RoleMember), tenantsclient.ViaDirectory); err != nil {
		return err
	}
	return record(ctx, tx, c.workspace, securitylog.Event{Action: securitylog.SCIMMemberAdded,
		Subjects: c.subjects(*member, after.ID)}, *member)
}

// subjects are a directory sync entry's: the member, the person provisioned, and the token that did it, when one did.
func (c scimCaller) subjects(member, scimUser uuid.UUID) map[string]uuid.UUID {
	out := map[string]uuid.UUID{"member_id": member, "scim_user_id": scimUser}
	if c.token != uuid.Nil() {
		out["scim_token_id"] = c.token
	}
	return out
}

// deprovision takes user out of the workspace, deprovisioned by its directory, unless they're its last owner (409).
func (s *Service) deprovision(ctx context.Context, tx pgx.Tx, q *store.Queries, c scimCaller, scimUser,
	user uuid.UUID) error {
	current, err := q.Member(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := keepOwner(ctx, q, auth.Role(current.Role), ""); err != nil {
		return scimerrors.ScimError{Status: http.StatusConflict,
			Detail: "This is the workspace's last owner: make another owner first."}
	}
	if _, err := q.RemoveMember(ctx, user); err != nil {
		return err
	}
	if s.apps == nil {
		return errors.New("tenants: no apps client to tell of a departure (WithApps)")
	}
	if err := s.apps.Depart(ctx, appsclient.Departure{User: typeid.UserID(user),
		Workspace: typeid.WorkspaceID(c.workspace)}); err != nil {
		return err
	}
	if err := s.memberRemoved(ctx, tx, user, current.Role, tenantsclient.ReasonDeprovisioned); err != nil {
		return err
	}
	return record(ctx, tx, c.workspace, securitylog.Event{Action: securitylog.SCIMMemberRemoved,
		Subjects: c.subjects(user, scimUser)}, user)
}

// scimError is err as the SCIM server answers it: a ScimError as it is, anything else 500, logged.
func scimError(err error) error {
	if e, ok := errors.AsType[scimerrors.ScimError](err); ok {
		return e
	}
	if errors.Is(err, errLastOwner) {
		return scimerrors.ScimError{Status: http.StatusConflict,
			Detail: "This is the workspace's last owner: make another owner first."}
	}
	return err
}

func parseSCIMUserID(id string) (uuid.UUID, bool) {
	parsed, err := typeid.Parse[typeid.SCIMUserID](id)
	return parsed.UUID(), err == nil
}

// Create implements scim.ResourceHandler.
func (h scimUsers) Create(r *http.Request, attrs scim.ResourceAttributes) (scim.Resource, error) {
	u, err := toSCIMUser(attrs)
	if err != nil {
		return scim.Resource{}, err
	}
	return h.write(r, nil, u)
}

// Get implements scim.ResourceHandler.
func (h scimUsers) Get(r *http.Request, id string) (scim.Resource, error) {
	parsed, ok := parseSCIMUserID(id)
	if !ok {
		return scim.Resource{}, errSCIMNotFound
	}
	ctx := r.Context()
	var row store.TenantsScimUser
	err := database.InTenant(ctx, h.s.pool, callerOf(r).workspace, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).SCIMUser(ctx, parsed)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return scim.Resource{}, errSCIMNotFound
	}
	if err != nil {
		return scim.Resource{}, err
	}
	return scimResource(row), nil
}

// GetAll implements scim.ResourceHandler: every provisioned person the filter passes, a page at a time (startIndex,
// 1-based, and count).
func (h scimUsers) GetAll(r *http.Request, params scim.ListRequestParams) (scim.Page, error) {
	ctx := r.Context()
	var rows []store.TenantsScimUser
	err := database.InTenant(ctx, h.s.pool, callerOf(r).workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).SCIMUsers(ctx)
		return err
	})
	if err != nil {
		return scim.Page{}, err
	}
	page := scim.Page{Resources: []scim.Resource{}}
	for _, row := range rows {
		res := scimResource(row)
		if params.FilterValidator != nil && params.FilterValidator.PassesFilter(filterable(res)) != nil {
			continue
		}
		page.TotalResults++
		if page.TotalResults >= params.StartIndex && len(page.Resources) < params.Count {
			page.Resources = append(page.Resources, res)
		}
	}
	return page, nil
}

// Replace implements scim.ResourceHandler.
func (h scimUsers) Replace(r *http.Request, id string, attrs scim.ResourceAttributes) (scim.Resource, error) {
	parsed, ok := parseSCIMUserID(id)
	if !ok {
		return scim.Resource{}, errSCIMNotFound
	}
	u, err := toSCIMUser(attrs)
	if err != nil {
		return scim.Resource{}, err
	}
	return h.write(r, &parsed, u)
}

// Patch implements scim.ResourceHandler: each operation applied to the person as stored, in order, then written as
// a replacement would be.
func (h scimUsers) Patch(r *http.Request, id string, ops []scim.PatchOperation) (scim.Resource, error) {
	res, err := h.Get(r, id)
	if err != nil {
		return scim.Resource{}, err
	}
	attrs := filterable(res)
	for _, op := range ops {
		if err := applyPatch(attrs, op); err != nil {
			return scim.Resource{}, err
		}
	}
	u, err := toSCIMUser(attrs)
	if err != nil {
		return scim.Resource{}, err
	}
	parsed, _ := parseSCIMUserID(id)
	return h.write(r, &parsed, u)
}

// applyPatch applies one PATCH operation (RFC 7644 section 3.5.2) to attrs: with no path, its value's attributes
// replace those named; with one, the attribute it names, or the sub-attribute of name; a path filtering emails names
// the address.
func applyPatch(attrs map[string]any, op scim.PatchOperation) error {
	if op.Path == nil {
		values, ok := op.Value.(map[string]any)
		if !ok {
			return scimInvalid("A PATCH operation without a path takes an object of attributes.")
		}
		for k, v := range values {
			if sub, ok := v.(map[string]any); ok && strings.EqualFold(k, "name") {
				name, _ := attrs["name"].(map[string]any)
				if name == nil {
					name = map[string]any{}
				}
				maps.Copy(name, sub)
				attrs["name"] = name
				continue
			}
			setAttr(attrs, k, v, op.Op)
		}
		return nil
	}
	name := op.Path.AttributePath.AttributeName
	sub := op.Path.AttributePath.SubAttribute
	if op.Path.SubAttribute != nil {
		sub = op.Path.SubAttribute
	}
	switch {
	case strings.EqualFold(name, "emails") && (op.Path.ValueExpression != nil || sub != nil):
		if op.Op == scim.PatchOperationRemove {
			return scimInvalid("The user's address can be replaced, not removed.")
		}
		value, _ := op.Value.(string)
		attrs["emails"] = []any{map[string]any{"value": value, "primary": true}}
	case sub != nil:
		parent, _ := attrs[name].(map[string]any)
		if parent == nil {
			parent = map[string]any{}
		}
		setAttr(parent, *sub, op.Value, op.Op)
		attrs[name] = parent
	default:
		setAttr(attrs, name, op.Value, op.Op)
	}
	return nil
}

// setAttr sets or removes the attribute named, in any case.
func setAttr(attrs map[string]any, name string, value any, op string) {
	for k := range attrs {
		if strings.EqualFold(k, name) {
			delete(attrs, k)
		}
	}
	if op != scim.PatchOperationRemove {
		attrs[name] = value
	}
}

// Delete implements scim.ResourceHandler: the person is gone from the directory, and their account out of the
// workspace.
func (h scimUsers) Delete(r *http.Request, id string) error {
	parsed, ok := parseSCIMUserID(id)
	if !ok {
		return errSCIMNotFound
	}
	ctx, c, s := r.Context(), callerOf(r), h.s
	err := s.changeMembers(ctx, c.workspace, func(tx pgx.Tx, q *store.Queries) error {
		row, err := q.DeleteSCIMUser(ctx, parsed)
		if errors.Is(err, pgx.ErrNoRows) {
			return errSCIMNotFound
		}
		if err != nil {
			return err
		}
		return s.syncMember(ctx, tx, q, c, &row, nil)
	})
	return scimError(err)
}

// provisioned reports whether the workspace's directory has someone active at this address with no account linked
// yet, and their name as it gave it.
func (s *Service) provisioned(ctx context.Context, workspace uuid.UUID, email string) (bool, string, error) {
	var row store.TenantsScimUser
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).UnlinkedSCIMUser(ctx, email)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	name := deref(row.DisplayName, "")
	if name == "" {
		name = strings.TrimSpace(deref(row.GivenName, "") + " " + deref(row.FamilyName, ""))
	}
	return true, name, nil
}

// ssoProvisionsEndpoint links the person provisioned at an address to the account that just signed in through the
// workspace's single sign-on with it, and makes them a member: identity's, once it has proved them.
func (s *Service) ssoProvisionsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.SSOProvision
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	err := s.changeMembers(ctx, in.Workspace.UUID(), func(tx pgx.Tx, q *store.Queries) error {
		row, err := q.UnlinkedSCIMUser(ctx, in.Email)
		if err != nil {
			return err
		}
		user := in.User.UUID()
		after, err := q.UpdateSCIMUser(ctx, store.UpdateSCIMUserParams{ID: row.ID, UserName: row.UserName,
			ExternalID: row.ExternalID, Email: row.Email, GivenName: row.GivenName, FamilyName: row.FamilyName,
			DisplayName: row.DisplayName, Active: row.Active, UserID: &user})
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return pgx.ErrNoRows // the account is another provisioned person's already
		}
		if err != nil {
			return err
		}
		return s.syncMember(ctx, tx, q, scimCaller{workspace: in.Workspace.UUID()}, &row, &after)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
	case err != nil:
		internalError(w, r, "making a provisioned person a member", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
