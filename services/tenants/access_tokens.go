package tenants

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"

	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// The limits on a workspace's access tokens: how many may work at once, and how far ahead one may expire.
const (
	AccessTokensPerWorkspace = 50
	AccessTokenMaxExpiry     = 366 * 24 * time.Hour
)

// AccessTokenRole is the role whose permissions a workspace access token acts with, at most: an admin's, never an
// owner's. So a token can't do what its maker, an admin perhaps, couldn't, and no token takes the workspace from its
// owners: making, demoting or removing an owner, and inviting one, stay a person's.
const AccessTokenRole = auth.RoleAdmin

// A workspace's own access tokens (docs/engineering/workspaces.md#access-tokens): hbw_ tokens acting as the workspace
// itself, not as any person, made, listed and revoked by its owners and admins from a session alone.
func (s *Service) registerAccessTokens(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Workspace access tokens",
		Description: "Tokens a workspace's owners and admins make for a script or a service to call the API as the " +
			"workspace itself, not as any person: each holding only the workspace scopes it was made with, in its " +
			"own workspace alone, and working when whoever made it has left."})
	tags := []string{"Workspace access tokens"}
	noStore := httpapi.NoStore()
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-access-token", Extensions: httpapi.Permission("access-tokens:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/access-tokens", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Make a workspace access token",
		Description: "Makes a token acting as the workspace itself, not as you or anyone: it holds only `scopes`, " +
			"workspace scopes a workspace access token can hold (`GET /scopes` lists them, each scope's " +
			"`credentials` naming `workspace_access_token`), reaches this workspace alone, and works until " +
			"`expires_at`, at most 366 days ahead, or until it's revoked, whoever leaves meanwhile, you included. " +
			"`expires_at` is required: send null, explicitly, for a token that never expires, which is a risk " +
			"best avoided. Where the workspace has a maximum token lifetime (`max_token_lifetime_days`), it must " +
			"be within that many days, and null is refused (422). " +
			"Where a member's role matters, it acts as an admin would, never as an owner. Only what needs no " +
			"person takes it: anything about a person, or that only a session may do, is 403. The token is in " +
			"`token`, shown this once: send it as `Authorization: Bearer <token>`. It starts hbw_ and ends in a " +
			"checksum, so secret scanners know one when they see it. Owners and admins alone, from a session. At " +
			"most 50 of a workspace's work at once (422 past that: revoke one first). Its making is in the " +
			"workspace's security log, and an email tells each of the workspace's owners. Send an `Idempotency-Key` to retry safely: a retry gets the first answer " +
			"again, without `token`, which is never shown twice.",
	}, idempotency.WithoutField("token"))), s.createAccessToken)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-access-tokens", Extensions: httpapi.Permission("access-tokens:manage"), Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/access-tokens", Tags: tags,
		Middlewares: noStore,
		Summary:     "List a workspace's access tokens",
		Description: "The workspace's tokens, the newest first, those expired included and those revoked not: never " +
			"a token itself, only its `hint`. Owners and admins alone, from a session. A page at a time: `limit` " +
			"of them (25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link` " +
			"(rel=\"next\").",
	}, s.listAccessTokens)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-access-token", Extensions: httpapi.Permission("access-tokens:manage"), Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/access-tokens/{accessTokenId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "Get a workspace access token",
		Description: "One of the workspace's tokens, by its ID: never the token itself. One revoked, or another " +
			"workspace's, is 404, whether or not it exists. Owners and admins alone, from a session.",
	}, s.getAccessToken)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-access-token", Extensions: httpapi.Permission("access-tokens:manage"), Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/access-tokens/{accessTokenId}", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke a workspace access token",
		Description: "Revokes one of the workspace's tokens: from the next request on, it's 401 wherever it's sent. " +
			"Its revoking is in the workspace's security log, and an email tells each of the workspace's owners. " +
			"It's idempotent: one already revoked, or never " +
			"there, is 204 too, and another workspace's is left alone, the answer the same. Owners and admins " +
			"alone, from a session.",
	}, s.deleteAccessToken)
}

// WorkspaceAccessToken is one of a workspace's tokens as the API shows it: never the token itself.
type WorkspaceAccessToken struct {
	ID            typeid.WorkspaceAccessTokenID `json:"id" doc:"The token's ID."`
	Name          string                        `json:"name" doc:"What it's for, as its maker named it." example:"Nightly sync"`
	Hint          string                        `json:"hint" doc:"Enough of it to tell it apart from the workspace's others: its prefix and its last four characters." example:"hbw_…x7Qe"`
	Scopes        []string                      `json:"scopes" nullable:"false" doc:"What it may do in the workspace (GET /scopes)." example:"[\"members:read\"]"`
	CreatedBy     typeid.UserID                 `json:"created_by" doc:"Who made it, a user ID: for the record alone, since it acts as the workspace, not as them."`
	CreatedByName *string                       `json:"created_by_name" nullable:"true" doc:"Their name, when they have one." example:"Grace Hopper"`
	CreatedAt     time.Time                     `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	ExpiresAt     *time.Time                    `json:"expires_at" nullable:"true" doc:"When it stops working, in UTC, or null: it never expires, and works until it's revoked." example:"2027-03-08T09:30:00Z"`
	LastUsedAt    *time.Time                    `json:"last_used_at" nullable:"true" doc:"When it was last used, to the minute, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
}

type createAccessTokenInput struct {
	httpapi.InWorkspace
	Body struct {
		Name      string     `json:"name" minLength:"1" maxLength:"100" doc:"What it's for, 1 to 100 characters, to tell it apart." example:"Nightly sync"`
		Scopes    []string   `json:"scopes" nullable:"false" minItems:"1" maxItems:"50" uniqueItems:"true" doc:"What it may do: one or more scopes a workspace access token can hold (GET /scopes)." example:"[\"members:read\"]"`
		ExpiresAt *time.Time `json:"expires_at" required:"true" nullable:"true" doc:"When it stops working, in UTC: in the future, and at most 366 days ahead. Required: null, sent explicitly, makes a token that never expires, a risk best avoided." example:"2027-03-08T09:30:00Z"`
	}
}

type createdAccessTokenOutput struct {
	Location     string `header:"Location" doc:"The token's path." example:"/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mw/access-tokens/wat_01kc54x3swfmn9p7jcbnq7z2mv"`
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries the token." example:"no-store"`
	Body         struct {
		WorkspaceAccessToken
		Token string `json:"token,omitempty" required:"false" doc:"The token, shown this once: send it as Authorization: Bearer. A replay (Idempotent-Replayed: true) leaves it out: it's never shown twice." example:"hbw_madeUpForTheDocsNotARealToken000x7Qe"`
	}
}

// AccessTokenPath is the path of an operation on one of a workspace's access tokens.
type AccessTokenPath struct {
	httpapi.InWorkspace
	AccessTokenID typeid.WorkspaceAccessTokenID `path:"accessTokenId" doc:"The token's ID."`
}

type accessTokenOutput struct {
	Body WorkspaceAccessToken
}

type listAccessTokensInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type accessTokensOutput struct {
	Link string                 `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []WorkspaceAccessToken `nullable:"false"`
}

var errNoAccessToken = huma.Error404NotFound("There's no such access token.")

// tokenManager is the caller of an access token operation: a person, by a session (the operations' Security), with
// their membership, refused unless their role manages the workspace's access tokens.
func tokenManager(ctx context.Context) (uuid.UUID, auth.Membership, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return user, m, errSignIn
	}
	if !can(m.Role, manageAccessTokens) {
		return user, m, errForbidden("manage its access tokens: ask one of its owners or admins")
	}
	return user, m, nil
}

func (s *Service) createAccessToken(ctx context.Context, in *createAccessTokenInput) (*createdAccessTokenOutput,
	error) {
	user, m, err := tokenManager(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Body.Name)
	var problems []error
	if name == "" {
		problems = append(problems, &huma.ErrorDetail{Location: "body.name", Message: "is required"})
	}
	for i, sc := range in.Body.Scopes {
		if !scope.Holds(credential.WorkspaceAccessToken, sc) {
			problems = append(problems, &huma.ErrorDetail{Location: fmt.Sprintf("body.scopes[%d]", i),
				Message: "isn't a scope a workspace access token can hold: GET /scopes lists them"})
		}
	}
	now := time.Now()
	if e := in.Body.ExpiresAt; e != nil && !e.After(now) {
		problems = append(problems, &huma.ErrorDetail{Location: "body.expires_at", Message: "must be in the future"})
	} else if e != nil && e.After(now.Add(AccessTokenMaxExpiry)) {
		problems = append(problems, &huma.ErrorDetail{Location: "body.expires_at",
			Message: "must be at most 366 days ahead"})
	}
	if len(problems) > 0 {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.", problems...)
	}
	secret, err := credential.New(credential.WorkspaceTokenPrefix)
	if err != nil {
		return nil, err
	}
	scopes := slices.Clone(in.Body.Scopes)
	slices.Sort(scopes)
	var expires pgtype.Timestamptz
	if e := in.Body.ExpiresAt; e != nil {
		expires = pgtype.Timestamptz{Time: *e, Valid: true}
	}
	var t store.TenantsWorkspaceAccessToken
	full, pastDays := false, 0
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// One of the workspace's requests at a time, from the count to the new token: otherwise two at once would
		// both count under the limit, and both make one.
		if err := q.LockAccessTokens(ctx); err != nil {
			return err
		}
		// One past the workspace's own maximum token lifetime would be refused wherever it went: it's never made.
		// Read here, by tenants, which keeps it, wherever the request was proved.
		policy, err := q.MaxTokenLifetime(ctx)
		if err != nil {
			return err
		}
		if limit := lifetime(policy); limit > 0 && (in.Body.ExpiresAt == nil || in.Body.ExpiresAt.After(now.Add(limit))) {
			pastDays = auth.LifetimeDays(limit)
			return errPastLifetime
		}
		working, err := q.WorkingAccessTokenCount(ctx)
		if err != nil {
			return err
		}
		if working >= AccessTokensPerWorkspace {
			full = true
			return errFullTokens // rolls the key's claim back with it: a retry, after revoking one, runs afresh
		}
		t, err = q.CreateAccessToken(ctx, store.CreateAccessTokenParams{Name: name, TokenHash: tokenHash(secret),
			TokenHint: credential.Hint(secret), Scopes: scopes, CreatedBy: user, ExpiresAt: expires})
		if err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WorkspaceTokenCreated,
			User: user, Subjects: map[string]uuid.UUID{"access_token_id": t.ID}})
	})
	if pastDays > 0 {
		return nil, invalid("body.expires_at", fmt.Sprintf("must be at most %d days ahead: the workspace's maximum "+
			"token lifetime", pastDays))
	}
	if full {
		return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("This workspace has %d access tokens that work, "+
			"the most a workspace may have. Revoke one to make another.", AccessTokensPerWorkspace))
	}
	// The database checks the expiry against its own clock, a moment after ours: one at the very edge is refused there.
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok &&
		pgErr.ConstraintName == "workspace_access_tokens_expires_at_check" {
		return nil, invalid("body.expires_at", "must be in the future, and at most 366 days ahead")
	}
	if err != nil {
		return nil, err
	}
	tokens, err := s.toAccessTokens(ctx, t)
	if err != nil {
		return nil, err
	}
	s.tellOwnersOfToken(ctx, m.Workspace, user, t, false)
	out := &createdAccessTokenOutput{CacheControl: "no-store",
		Location: "/workspaces/" + typeid.WorkspaceID(m.Workspace).String() + "/access-tokens/" + typeid.WorkspaceAccessTokenID(t.ID).String()}
	out.Body.WorkspaceAccessToken, out.Body.Token = tokens[0], secret
	return out, nil
}

var (
	errFullTokens   = errors.New("too many access tokens")
	errPastLifetime = errors.New("past the workspace's maximum token lifetime")
)

// listAccessTokens is a paginated list (httpapi.Page): the next page starts after the last token's ID, the key the
// list is sorted by.
func (s *Service) listAccessTokens(ctx context.Context, in *listAccessTokensInput) (*accessTokensOutput, error) {
	_, m, err := tokenManager(ctx)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.AccessTokensParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.TenantsWorkspaceAccessToken
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).AccessTokens(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows,
		func(r store.TenantsWorkspaceAccessToken) any { return r.ID })
	if err != nil {
		return nil, err
	}
	tokens, err := s.toAccessTokens(ctx, rows...)
	if err != nil {
		return nil, err
	}
	return &accessTokensOutput{Link: link, Body: tokens}, nil
}

func (s *Service) getAccessToken(ctx context.Context, in *AccessTokenPath) (*accessTokenOutput, error) {
	_, m, err := tokenManager(ctx)
	if err != nil {
		return nil, err
	}
	id := in.AccessTokenID.UUID()
	var t store.TenantsWorkspaceAccessToken
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		t, err = store.New(tx).AccessToken(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoAccessToken
	}
	if err != nil {
		return nil, err
	}
	tokens, err := s.toAccessTokens(ctx, t)
	if err != nil {
		return nil, err
	}
	return &accessTokenOutput{Body: tokens[0]}, nil
}

// deleteAccessToken revokes one of the workspace's tokens. Idempotent: one already revoked, never there, or another
// workspace's (left alone, row-level security never showing it) is 204 all the same. Only a revoking that happens is
// logged.
func (s *Service) deleteAccessToken(ctx context.Context, in *AccessTokenPath) (*struct{}, error) {
	user, m, err := tokenManager(ctx)
	if err != nil {
		return nil, err
	}
	id := in.AccessTokenID.UUID()
	var t store.TenantsWorkspaceAccessToken
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		if t, err = store.New(tx).RevokeAccessToken(ctx, id); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WorkspaceTokenRevoked,
			User: user, Subjects: map[string]uuid.UUID{"access_token_id": id}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // revoked already, never there, or another workspace's: nothing happened, nobody's told
	}
	if err != nil {
		return nil, err
	}
	s.tellOwnersOfToken(ctx, m.Workspace, user, t, true)
	return nil, nil
}

// toAccessTokens is tokens as the API shows them, each with its maker's name from identity.
func (s *Service) toAccessTokens(ctx context.Context, rows ...store.TenantsWorkspaceAccessToken) (
	[]WorkspaceAccessToken, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.CreatedBy)
	}
	people, err := s.peopleByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceAccessToken, 0, len(rows))
	for _, r := range rows {
		t := WorkspaceAccessToken{ID: typeid.WorkspaceAccessTokenID(r.ID), Name: r.Name, Hint: credential.WorkspaceTokenPrefix + "…" +
			r.TokenHint, Scopes: r.Scopes, CreatedBy: typeid.UserID(r.CreatedBy), CreatedByName: people[r.CreatedBy].Name,
			CreatedAt: r.CreatedAt.UTC(), ExpiresAt: utcOrNil(r.ExpiresAt), LastUsedAt: utcOrNil(r.LastUsedAt)}
		out = append(out, t)
	}
	return out, nil
}

func utcOrNil(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}

// tokenHash is how a token is kept and found: its SHA-256, never the token.
func tokenHash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// AuthenticateAccessToken is the workspace a workspace access token acts as, with the scopes it holds, while it
// works: never revoked, and before it expires. One whose shape or checksum is wrong (credential.Valid) is refused
// without a lookup. It's looked up afresh every request, nothing cached, so revoking one takes effect at once.
//
// The lookup happens before anyone knows whose it is: it holds the token (app.token_hash), which lets it see that
// token's row alone, then marks it used in its workspace's tenant. The principal has no user: it acts as the
// workspace itself, with AccessTokenRole's permissions at most.
func (s *Service) AuthenticateAccessToken(ctx context.Context, secret string) (auth.Principal, error) {
	if !credential.Valid(credential.WorkspaceTokenPrefix, secret) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	h := tokenHash(secret)
	var t store.LiveAccessTokenRow
	var limit pgtype.Interval
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if err := q.HoldToken(ctx, h); err != nil {
			return err
		}
		if t, err = q.LiveAccessToken(ctx, h); err != nil {
			return err
		}
		if err := q.ActInTenant(ctx, t.TenantID); err != nil {
			return err
		}
		if limit, err = q.MaxTokenLifetime(ctx); err != nil { // the edge holds the token to it
			return err
		}
		return q.TouchAccessToken(ctx, h)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	if err != nil {
		return auth.Principal{}, err
	}
	p := auth.Principal{Kind: credential.WorkspaceAccessToken, CredentialID: t.ID, Scopes: t.Scopes,
		Workspace: t.TenantID, Role: AccessTokenRole, CredentialCreatedAt: t.CreatedAt,
		MaxTokenLifetime: lifetime(limit)}
	if t.ExpiresAt.Valid {
		p.CredentialExpiresAt = t.ExpiresAt.Time
	}
	return p, nil
}

// AccessTokenNames is the names of the workspace's access tokens with these IDs, revoked ones included, by ID: for
// the security log, which names who acted. An ID that isn't one of the workspace's is left out.
func (s *Service) AccessTokenNames(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (
	map[uuid.UUID]string, error) {
	names := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return names, nil
	}
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		rows, err := store.New(tx).AccessTokenNames(ctx, ids)
		for _, r := range rows {
			names[r.ID] = r.Name
		}
		return err
	})
	return names, err
}
