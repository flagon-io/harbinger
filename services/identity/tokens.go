package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// The limits on personal access tokens: how many may work at once, each person's, and how far ahead one may expire.
const (
	TokensPerUser  = 50
	TokenMaxExpiry = 366 * 24 * time.Hour
)

func (s *Service) registerTokens(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Personal access tokens",
		Description: "Tokens a person makes for a script or a tool to call the API as them, each holding only the " +
			"scopes they choose, and the scopes there are."})
	tags := []string{"Personal access tokens"}
	noStore := httpapi.NoStore()
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-personal-access-token", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/personal-access-tokens", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Make a personal access token",
		Description: "Makes a token for a script or a tool to call the API as you, holding only `scopes` " +
			"(`GET /scopes` lists them), until `expires_at`, at most 366 days ahead, or until it's revoked. " +
			"`expires_at` is required: send null, explicitly, for a token that never expires, which is a risk best " +
			"avoided. The token is in `token`, shown this once: send it as `Authorization: Bearer <token>`. It " +
			"starts hbp_ and ends in a checksum, so secret scanners know one when they see it. An email to your " +
			"primary address says it was made. At most 50 of yours work at once (422 past that: revoke one first). " +
			"Only a session can make one, never a token. Send an `Idempotency-Key` to retry safely: a retry gets " +
			"the first answer again, without `token`, which is never shown twice.",
	}, idempotency.WithoutField("token"))), s.createToken)
	huma.Register(api, huma.Operation{
		OperationID: "list-personal-access-tokens", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/personal-access-tokens", Tags: tags,
		Middlewares: noStore,
		Summary:     "List your personal access tokens",
		Description: "Your tokens, the newest first, those expired included and those revoked not: never a token " +
			"itself, only its `hint`. A page at a time: `limit` of them (25 unless it says, 100 at most), and, " +
			"when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listTokens)
	huma.Register(api, huma.Operation{
		OperationID: "get-personal-access-token", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/personal-access-tokens/{tokenId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "Get a personal access token",
		Description: "One of your tokens, by its ID: never the token itself. One revoked, or another person's, is " +
			"404, whether or not it exists.",
	}, s.getToken)
	huma.Register(api, huma.Operation{
		OperationID: "delete-personal-access-token", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/personal-access-tokens/{tokenId}", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke a personal access token",
		Description: "Revokes one of your tokens: from the next request on, it's 401 wherever it's sent. It's " +
			"idempotent: one already revoked, or never there, is 204 too, and another person's is left alone, the " +
			"answer the same.",
	}, s.deleteToken)
	huma.Register(api, huma.Operation{
		OperationID: "list-scopes", Method: http.MethodGet, Path: "/scopes", Tags: tags,
		Middlewares: huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
			ctx.SetHeader("Cache-Control", "public, max-age=300") // the same for everyone, and changes with a deploy
			next(ctx)
		}},
		Summary: "List the scopes",
		Description: "Every scope a credential can hold: what each allows, and which kinds of credential may hold " +
			"it, and its level: what it acts on. A session holds every one; a personal access token, those it was " +
			"made with; an app's OAuth access token, those its person granted it; a workspace access token, those " +
			"it was made with, from the workspace scopes it may hold. Each operation that " +
			"takes a token lists the scopes it needs. Anyone may ask. A page at a time, by name: `limit` of them " +
			"(25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link` " +
			"(rel=\"next\").",
	}, s.listScopes)
}

// PersonalAccessToken is one of a person's tokens as the API shows it: never the token itself.
type PersonalAccessToken struct {
	ID         typeid.PersonalAccessTokenID `json:"id" doc:"The token's ID."`
	Name       string                       `json:"name" doc:"What it's for, as its maker named it." example:"Deploy script"`
	Hint       string                       `json:"hint" doc:"Enough of it to tell it apart from your others: its prefix and its last four characters." example:"hbp_…x7Qe"`
	Scopes     []string                     `json:"scopes" nullable:"false" doc:"What it may do (GET /scopes)." example:"[\"user:read\",\"workspaces:read\"]"`
	CreatedAt  time.Time                    `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	ExpiresAt  *time.Time                   `json:"expires_at" nullable:"true" doc:"When it stops working, in UTC, or null: it works until it's revoked." example:"2027-03-08T09:30:00Z"`
	LastUsedAt *time.Time                   `json:"last_used_at" nullable:"true" doc:"When it was last used, to the minute, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
}

func toToken(t store.IdentityPersonalAccessToken) PersonalAccessToken {
	return PersonalAccessToken{ID: typeid.PersonalAccessTokenID(t.ID), Name: t.Name, Hint: credential.TokenPrefix + "…" + t.TokenHint,
		Scopes: t.Scopes, CreatedAt: t.CreatedAt.UTC(), ExpiresAt: utc(t.ExpiresAt), LastUsedAt: utc(t.LastUsedAt)}
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

type createTokenInput struct {
	Body struct {
		Name      string     `json:"name" minLength:"1" maxLength:"100" doc:"What it's for, 1 to 100 characters, to tell it apart." example:"Deploy script"`
		Scopes    []string   `json:"scopes" nullable:"false" minItems:"1" maxItems:"50" uniqueItems:"true" doc:"What it may do: one or more scopes a token can hold (GET /scopes)." example:"[\"user:read\",\"workspaces:read\"]"`
		ExpiresAt *time.Time `json:"expires_at" required:"true" nullable:"true" doc:"When it stops working, in UTC: in the future, and at most 366 days ahead. Required: null, sent explicitly, makes a token that never expires, a risk best avoided." example:"2027-03-08T09:30:00Z"`
	}
}

type createdTokenOutput struct {
	Location     string `header:"Location" doc:"The token's path." example:"/personal-access-tokens/pat_01kc54x3swfmn9p7jcbnq7z2mv"`
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries the token." example:"no-store"`
	Body         struct {
		PersonalAccessToken
		Token string `json:"token,omitempty" required:"false" doc:"The token, shown this once: send it as Authorization: Bearer. A replay (Idempotent-Replayed: true) leaves it out: it's never shown twice." example:"hbp_madeUpForTheDocsNotARealToken000x7Qe"`
	}
}

type tokenInput struct {
	TokenID typeid.PersonalAccessTokenID `path:"tokenId" doc:"The token's ID."`
}

type tokenOutput struct {
	Body PersonalAccessToken
}

type listTokensInput struct {
	httpapi.Page
}

type tokensOutput struct {
	Link string                `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []PersonalAccessToken `nullable:"false"`
}

var errNoToken = huma.Error404NotFound("There's no such personal access token.")

func invalid(details ...error) error {
	return huma.Error422UnprocessableEntity("The given data was invalid.", details...)
}

func (s *Service) createToken(ctx context.Context, in *createTokenInput) (*createdTokenOutput, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	name := strings.TrimSpace(in.Body.Name)
	var problems []error
	if name == "" {
		problems = append(problems, &huma.ErrorDetail{Location: "body.name", Message: "is required"})
	}
	for i, sc := range in.Body.Scopes {
		if !scope.Holds(credential.PersonalAccessToken, sc) {
			problems = append(problems, &huma.ErrorDetail{Location: fmt.Sprintf("body.scopes[%d]", i),
				Message: "isn't a scope a token can hold: GET /scopes lists them"})
		}
	}
	now := time.Now()
	if e := in.Body.ExpiresAt; e != nil && !e.After(now) {
		problems = append(problems, &huma.ErrorDetail{Location: "body.expires_at", Message: "must be in the future"})
	} else if e != nil && e.After(now.Add(TokenMaxExpiry)) {
		problems = append(problems, &huma.ErrorDetail{Location: "body.expires_at",
			Message: "must be at most 366 days ahead"})
	}
	if len(problems) > 0 {
		return nil, invalid(problems...)
	}
	secret, err := credential.New(credential.TokenPrefix)
	if err != nil {
		return nil, err
	}
	scopes := slices.Clone(in.Body.Scopes)
	slices.Sort(scopes)
	var t store.IdentityPersonalAccessToken
	full := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// One of a person's requests at a time, from the count to the new token: otherwise two at once would both
		// count under the limit, and both make one.
		if err := q.LockUserTokens(ctx, p.User.String()); err != nil {
			return err
		}
		working, err := q.WorkingTokenCount(ctx, p.User)
		if err != nil {
			return err
		}
		if working >= TokensPerUser {
			full = true
			return errFull // rolls the key's claim back with it: a retry, after revoking one, runs afresh
		}
		t, err = q.CreatePersonalAccessToken(ctx, store.CreatePersonalAccessTokenParams{UserID: p.User, Name: name,
			TokenHash: hash(secret), TokenHint: credential.Hint(secret), Scopes: scopes, ExpiresAt: in.Body.ExpiresAt})
		return err
	})
	if full {
		return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("You have %d personal access tokens that work, "+
			"the most anyone may have. Revoke one to make another.", TokensPerUser))
	}
	if err != nil {
		return nil, err
	}
	s.tellOfToken(ctx, p.User, t)
	out := &createdTokenOutput{Location: "/personal-access-tokens/" + typeid.PersonalAccessTokenID(t.ID).String(), CacheControl: "no-store"}
	out.Body.PersonalAccessToken, out.Body.Token = toToken(t), secret
	return out, nil
}

// tellOfToken emails the person's primary address that a token was made: its name, its scopes and when, so someone
// who's got into their account can't leave a token behind unnoticed. Never the token. Sent once it's kept; the token
// is made whether or not the email goes, since failing now would lose the only answer showing it: a miss is logged.
func (s *Service) tellOfToken(ctx context.Context, user uuid.UUID, t store.IdentityPersonalAccessToken) {
	u, err := store.New(s.pool).UserByID(ctx, user)
	if err == nil {
		err = s.mail.Send(ctx, tokenMessage(s.layout, u.Email, t))
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling of a new personal access token", "error", err.Error())
	}
}

// tokenMessage is the email saying a token was made.
func tokenMessage(l mail.Layout, email string, t store.IdentityPersonalAccessToken) mail.Message {
	expires := "Never: it works until it's revoked"
	if t.ExpiresAt != nil {
		expires = t.ExpiresAt.UTC().Format("Monday 2 January 2006, 15:04 UTC")
	}
	blocks := []mail.Block{
		mail.Heading("A personal access token was added"),
		mail.Paragraph("A personal access token named \"" + t.Name + "\" was added to your Harbinger account."),
		mail.Details(mail.Row{Label: "Name", Value: t.Name}, mail.Row{Label: "It can", Value: strings.Join(t.Scopes,
			", ")}, mail.Row{Label: "Expires", Value: expires}, mail.Row{Label: "When", Value: when(t.CreatedAt)}),
	}
	if t.ExpiresAt == nil {
		blocks = append(blocks, mail.Paragraph("This token never expires. A token that never expires is a risk: "+
			"anyone who gets hold of it can use it for as long as nobody revokes it. Consider revoking it and making "+
			"one with an expiration date."))
	}
	return l.Compose(email, "A personal access token was added to your Harbinger account", mail.Email{
		Blocks: append(blocks,
			mail.Paragraph("If this was you, there's nothing more to do."),
			mail.Paragraph("If it wasn't you, revoke it now from your account's personal access tokens, and change "+
				"your password: someone else may be able to sign in as you."),
			mail.Button("Review your tokens", "/settings/tokens"),
		),
		Reason: accountReason,
	})
}

var errFull = errors.New("too many tokens")

// listTokens is a paginated list (httpapi.Page): the next page starts after the last token's ID, the key the list is
// sorted by.
func (s *Service) listTokens(ctx context.Context, in *listTokensInput) (*tokensOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.UserPersonalAccessTokensParams{UserID: user, RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	rows, err := store.New(s.pool).UserPersonalAccessTokens(ctx, params)
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows,
		func(r store.IdentityPersonalAccessToken) any { return r.ID })
	if err != nil {
		return nil, err
	}
	tokens := make([]PersonalAccessToken, 0, len(rows))
	for _, row := range rows {
		tokens = append(tokens, toToken(row))
	}
	return &tokensOutput{Link: link, Body: tokens}, nil
}

func (s *Service) getToken(ctx context.Context, in *tokenInput) (*tokenOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	id := in.TokenID.UUID()
	t, err := store.New(s.pool).UserPersonalAccessToken(ctx, store.UserPersonalAccessTokenParams{ID: id, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoToken
	}
	if err != nil {
		return nil, err
	}
	return &tokenOutput{Body: toToken(t)}, nil
}

// deleteToken revokes one of the caller's tokens. Idempotent: one already revoked, never there, or another person's
// (left alone) is 204 all the same, so the answer says nothing of whether another's exists.
func (s *Service) deleteToken(ctx context.Context, in *tokenInput) (*struct{}, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	id := in.TokenID.UUID()
	return nil, store.New(s.pool).RevokePersonalAccessToken(ctx,
		store.RevokePersonalAccessTokenParams{ID: id, UserID: user})
}

// Scope is a scope as the API shows it.
type Scope struct {
	Name        string   `json:"name" doc:"The scope's name, as an operation's security and a token name it." example:"workspaces:read"`
	Description string   `json:"description" doc:"What it allows, for a person choosing a token's scopes." example:"List the workspaces you belong to, and read each, with your role in it."`
	Level       string   `json:"level" enum:"user,workspace" doc:"What it acts on: user, the person themselves (their account, the list of their workspaces), or workspace, inside a workspace, so an app's token holding it reaches only the workspaces it was granted." example:"user"`
	Credentials []string `json:"credentials" nullable:"false" enum:"session,personal_access_token,oauth_access_token,workspace_access_token" doc:"The kinds of credential that may hold it." example:"[\"session\",\"personal_access_token\",\"oauth_access_token\"]"`
}

type listScopesInput struct {
	httpapi.Page
}

type scopesOutput struct {
	Link string  `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Scope `nullable:"false"`
}

// listScopes is the catalog (internal/scope), a page at a time by name: the next page starts after the last name.
func (s *Service) listScopes(ctx context.Context, in *listScopesInput) (*scopesOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []scope.Scope
	for _, sc := range scope.All() {
		if (!ok || sc.Name > after) && len(rows) < int(in.Fetch()) {
			rows = append(rows, sc)
		}
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(sc scope.Scope) any { return sc.Name })
	if err != nil {
		return nil, err
	}
	scopes := make([]Scope, 0, len(rows))
	for _, sc := range rows {
		kinds := make([]string, 0, len(sc.Kinds))
		for _, k := range sc.Kinds {
			kinds = append(kinds, string(k))
		}
		scopes = append(scopes, Scope{Name: sc.Name, Description: sc.Description, Level: string(sc.Level),
			Credentials: kinds})
	}
	return &scopesOutput{Link: link, Body: scopes}, nil
}

// authenticateToken is who a personal access token belongs to, with the scopes it holds, while it works: never
// revoked, and before it expires. One whose shape or checksum is wrong (credential.Valid) is refused without a
// lookup. It's looked up afresh every request, nothing cached, so revoking one takes effect at once.
func (s *Service) authenticateToken(ctx context.Context, secret string) (auth.Principal, error) {
	if !credential.Valid(credential.TokenPrefix, secret) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	t, err := store.New(s.pool).LivePersonalAccessToken(ctx, hash(secret))
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	if err != nil {
		return auth.Principal{}, err
	}
	p := auth.Principal{User: t.UserID, Kind: credential.PersonalAccessToken, CredentialID: t.ID,
		Scopes: t.Scopes, CredentialCreatedAt: t.CreatedAt}
	if t.ExpiresAt != nil {
		p.CredentialExpiresAt = *t.ExpiresAt
	}
	return p, nil
}
