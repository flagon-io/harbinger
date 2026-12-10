// Package identity is the identity service: who people are and how they sign in. Users, their passwords and sessions,
// and the one-time codes sent by email that prove an address. A person can belong to more than one workspace:
// identity knows the person, tenants knows the memberships.
//
// Every account starts from a proven address. Signing up (POST /sign-ups) takes an address, a password and a name, and
// emails a code; trading it for a session (POST /sessions) creates the account. After that, a session comes from the
// address and either the password or a fresh code (POST /sign-in-codes), which is also how someone who's forgotten
// their password gets in. The session's token goes to www, which keeps it in an HttpOnly cookie and sends it as
// `Authorization: Bearer`; the edge asks Authenticate who it belongs to. Second factors and passkeys come next.
//
// A code and a token are secrets, stored only as their SHA-256 hashes, and a password only as its Argon2id hash; none
// is ever logged. A session ends after 14 days unused, 90 days after its sign-in at most, or when its holder ends it:
// signing out, from their list of sessions (GET /sessions), or signing out everywhere else. Each use rolls its end
// forward, so one in use lives on, to that limit; what it can do is narrowed by asking for a recent sign-in before
// anything sensitive.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/outbox"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Name is the service's name and its schema's.
const Name = "identity"

// The limits, written down (docs/engineering/architecture.md, README.md): how long a code works and how often it can be
// guessed or asked for, how often a password can be tried for an address, and how long a session lives: SessionIdle
// unused, and never past SessionLifetime from its sign-in, however much it's used.
//
// Passwords are limited by address, not account (limits.go): PasswordsPerAddress tries, right or wrong, each
// AddressWindow, counted whether or not the address has an account, so the answer past the limit (429, with
// Retry-After) is the same either way, and never says one exists. A code still signs in past it.
//
// On top of those, which each count one address, the client limits count one client network (auth.ClientNetwork: an
// IPv4 address, an IPv6 /64), whatever addresses it names, so one client can't spray passwords or codes across many
// accounts, or have codes sent to many addresses, each staying under its own limit: SignInsPerClient tries at POST
// /sessions, and CodesPerClient POST /sign-in-codes and /sign-ups together, each ClientWindow (limits.go). Past one,
// 429 with Retry-After.
const (
	CodeLifetime        = 10 * time.Minute
	CodeAttempts        = 5
	CodesPerWindow      = 5
	CodeWindow          = 15 * time.Minute
	PasswordsPerAddress = 10
	AddressWindow       = 15 * time.Minute
	SessionIdle         = 14 * 24 * time.Hour
	SessionLifetime     = 90 * 24 * time.Hour
	SignInsPerClient    = 30
	CodesPerClient      = 10
	ClientWindow        = 15 * time.Minute
	// SSODiscoveriesPerClient is how many times one client network may ask whether an address's domain has single
	// sign-on (POST /sso-discoveries), each ClientWindow: the sign-in page asks as an address is typed.
	SSODiscoveriesPerClient = 120
)

//go:embed migrations/*.sql
var migrations embed.FS

// Service is the identity service.
type Service struct {
	pool  *pgxpool.Pool
	mail  mail.Sender
	pwned PwnedPasswords
	keys  *idempotency.Keys
	// avatars is the bucket people's pictures are kept in, or nil: none configured, and avatars are off.
	avatars *storage.Bucket
	// layout is where its emails link to (WithLayout): until it's set, composing one panics.
	layout mail.Layout
	// workspaces is tenants' client (WithWorkspaces): a person's place in their workspaces, for routing a workspace's
	// notifications, deleting an account and exporting it. Without it, those fail.
	workspaces *tenantsclient.Client
	// apps is apps' client (WithApps): a person's grants, for deleting an account and exporting it.
	apps *appsclient.Client
	// redirectURI is where providers send people back to after single sign-on (WithRedirectURI): the app's
	// /sso/callback.
	redirectURI string
	// single says the install runs one workspace (WithWorkspaceMode): once it has it, a code makes an account only for
	// an address invited to it, which tenants decides.
	single bool
	// webauthn makes and checks passkeys for passkeys' relying party (WithPasskeys): nil until it's set, and the
	// passkey operations answer 503.
	webauthn *webauthn.WebAuthn
	passkeys config.Passkeys
	// box is its outbox (outbox.go): the email it accepts for other services, sent after the commit.
	box *outbox.Box
}

// WithWorkspaceMode returns the service making accounts as mode says: for anyone, or, where the install runs a single
// workspace and has it, only for an address invited to it.
func (s *Service) WithWorkspaceMode(mode config.WorkspaceMode) *Service {
	s.single = mode.Single()
	return s
}

// WithWorkspaces returns the service asking tenants, through its client, about a person's workspaces.
func (s *Service) WithWorkspaces(c *tenantsclient.Client) *Service {
	s.workspaces = c
	return s
}

// WithApps returns the service asking apps, through its client, about a person's grants.
func (s *Service) WithApps(c *appsclient.Client) *Service {
	s.apps = c
	return s
}

// errNoWorkspaces and errNoApps are what needs tenants or apps, without their clients wired: fail closed.
var (
	errNoWorkspaces = errors.New("identity: no tenants client (WithWorkspaces)")
	errNoApps       = errors.New("identity: no apps client (WithApps)")
)

// New returns the service, querying through pool as the app role, sending codes with sender, and checking new
// passwords against known breaches with pwned.
func New(pool *pgxpool.Pool, sender mail.Sender, pwned PwnedPasswords) *Service {
	s := &Service{pool: pool, mail: sender, pwned: pwned, keys: idempotency.New(pool, Name)}
	s.box = s.newOutbox()
	return s
}

// WithLayout returns the service composing its emails on l: their links and wordmark on www in its environment.
func (s *Service) WithLayout(l mail.Layout) *Service {
	s.layout = l
	return s
}

// WithAvatars returns the service keeping people's pictures in bucket (internal/storage). Without one, avatars are
// off: their operations answer 503, and the rest of the service runs.
func (s *Service) WithAvatars(bucket *storage.Bucket) *Service {
	s.avatars = bucket
	return s
}

// Name implements service.Service.
func (s *Service) Name() string { return Name }

// Migrations implements service.Service.
func (s *Service) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return sub
}

// TokenPrefix begins every session token, saying what it is (hbs: Harbinger session), so a secret scanner can
// recognize one that leaks and whoever finds one knows what they have.
const TokenPrefix = "hbs_"

// Authenticate implements auth.Credentials: who a live session's token, or a working personal access token, belongs
// to. A secret of no shape a credential has had is refused without a lookup.
func (s *Service) Authenticate(ctx context.Context, token string) (auth.Principal, error) {
	if strings.HasPrefix(token, credential.TokenPrefix) {
		return s.authenticateToken(ctx, token)
	}
	if strings.HasPrefix(token, OperatorTokenPrefix) {
		return s.authenticateOperator(ctx, token)
	}
	if !strings.HasPrefix(token, TokenPrefix) && !unprefixedToken(token) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	q := store.New(s.pool)
	session, err := q.LiveSession(ctx, store.LiveSessionParams{
		TokenHash: hash(token), IdleSince: time.Now().Add(-SessionIdle)})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	if err != nil {
		return auth.Principal{}, err
	}
	if err := q.TouchSession(ctx, store.TouchSessionParams{ID: session.ID, IdleSeconds: SessionIdle.Seconds(),
		LifetimeSeconds: SessionLifetime.Seconds()}); err != nil {
		return auth.Principal{}, err
	}
	p := auth.Principal{User: session.UserID, Kind: credential.Session, CredentialID: session.ID,
		SignedInAt: session.CreatedAt, SignInMethod: session.Method}
	if session.SignInWorkspaceID != nil {
		p.SignInWorkspace = *session.SignInWorkspaceID
	}
	return p, nil
}

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Sign-in",
		Description: "Signing up and in, by password or by a code sent by email, and the sessions they start."})
	tags := []string{"Sign-in"}
	noStore := httpapi.NoStore() // codes, tokens and people's own details: never kept by any cache
	huma.Register(api, huma.Operation{
		OperationID: "create-sign-in-code", Method: http.MethodPost, Path: "/sign-in-codes", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusAccepted,
		Summary:       "Send a sign-in code",
		Description: "Emails a six-digit code to the address, which works once, for ten minutes. The answer is the " +
			"same whether or not the address has an account: trading the code for a session creates one. An address " +
			"gets at most 5 codes in 15 minutes; past that, the answer is the same and nothing is sent. One network " +
			"may ask for at most 10 codes in 15 minutes, here and at /sign-ups together, whatever the addresses: " +
			"past that it's 429, and Retry-After says when to try again.",
	}, s.createSignInCode)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-sign-up", Method: http.MethodPost, Path: "/sign-ups", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusAccepted,
		Summary:       "Sign up",
		Description: "Emails a six-digit code to the address, holding the password and name for the account. " +
			"Trading the code for a session creates the account, so an address is proven before it has one. The " +
			"answer is the same whether or not the address has an account: if it has, the code signs into it, and " +
			"its password and name stay as they were: a sign-up never adds either to an account that exists. A " +
			"password is at least 15 characters, any of them, or at least 8 with a number and a lowercase letter " +
			"among them; at most 1024 either way, counted as Unicode code points, spaces included (422 otherwise, " +
			"saying the rule); and never one known from a data breach: it's checked against Have I Been Pwned's " +
			"Pwned Passwords by k-anonymity, so only the first five characters of its SHA-1 hash leave the API. If " +
			"that service can't answer within two seconds, the password is taken on the rule alone (failing open, " +
			"since a sign-up isn't worth an outage of its own; the miss is logged), and a breached one is refused " +
			"(422). Codes are limited as at /sign-in-codes: 5 in 15 minutes to an address, and 10 in 15 minutes " +
			"from one network, the two operations together (429, with Retry-After). Where the install runs a single " +
			"workspace and has it, the code makes an account only for an address invited to it (POST /sessions).",
	}), s.createSignUp)
	huma.Register(api, huma.Operation{
		OperationID: "create-session", Method: http.MethodPost, Path: "/sessions", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Sign in",
		Description: "Starts a session from an address and either its password or the code just emailed to it; a " +
			"code from a sign-up creates the account. The token is shown once: send it as " +
			"`Authorization: Bearer <token>`. A session ends after 14 days unused, and 90 days after it started however " +
			"much it's used: each use moves `expires_at` forward, to 14 days after that use, within the 90. A " +
			"wrong password or code is 401, the same whether or not the address " +
			"has an account. An address may have at most 10 passwords tried in 15 minutes, right or wrong, from " +
			"anywhere, whether or not it has an account: past that, a password is 429 for that address, with " +
			"Retry-After, and a code still signs in. One network may try at most 30 times in 15 minutes, right or " +
			"wrong, whatever the addresses: past that it's 429, and Retry-After says when to try again. Where the " +
			"install runs a single workspace (`WORKSPACE_MODE=single`) and has it, signing up is by invitation: a " +
			"right code for an address with no account and no invitation waiting is 403, and makes nothing.",
	}, s.createSession)
	huma.Register(api, huma.Operation{
		OperationID: "delete-current-session", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/sessions/current", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Sign out",
		Description:   "Ends the session whose token the request carries. Its token never works again.",
	}, s.deleteCurrentSession)
	huma.Register(api, huma.Operation{
		OperationID: "get-current-session", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/sessions/current", Tags: tags,
		Middlewares: noStore,
		Summary:     "Get your session",
		Description: "The session whose token the request carries: when and how it started, when it was last used, " +
			"and when it ends at the latest. Never its token, which is shown only when the session starts.",
	}, s.getCurrentSession)
	huma.Register(api, huma.Operation{
		OperationID: "list-sessions", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/sessions", Tags: tags,
		Middlewares: noStore,
		Summary:     "List your sessions",
		Description: "Every live session of the signed-in user, everywhere they've signed in, the newest first: " +
			"`is_current` marks the one the request carries. No session's token is ever shown. A page at a time: " +
			"`limit` of them (25 unless it says, 100 at most), and, when there are more, the next page's URL in " +
			"`Link` (rel=\"next\").",
	}, s.listSessions)
	huma.Register(api, huma.Operation{
		OperationID: "delete-session", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/sessions/{sessionId}", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "End a session",
		Description: "Ends one of the signed-in user's sessions, wherever it is: its token never works again. It's " +
			"idempotent: a session that's already ended, or never was, is 204 too, and another person's is left " +
			"alone, the answer the same, so it says nothing of whether it exists. Ending the current one signs out.",
	}, s.deleteSession)
	huma.Register(api, huma.Operation{
		OperationID: "delete-other-sessions", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/sessions", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Sign out everywhere else",
		Description: "Ends every one of the signed-in user's sessions except the one the request carries, which " +
			"stays signed in: for someone who's lost a device, or fears someone else is signed in as them, and " +
			"wants to stay where they are. To sign out here too, end this one after (DELETE /sessions/current).",
	}, s.deleteOtherSessions)
	s.registerProfile(api)
	s.registerTokens(api)
	s.registerNotifications(api)
	s.registerAccount(api)
	s.registerPasskeys(api)
	s.registerOperators(api)
	s.registerOperatorPeople(api)
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Single sign-on",
		Description: "A workspace's connection to its identity provider, by OpenID Connect: people at its verified " +
			"domains sign in through it, and its owners may require it of every member."})
	s.registerSSO(api, []string{"Single sign-on"})
}

// User is a person as the API shows them.
type User struct {
	ID        typeid.UserID `json:"id" doc:"The user's ID."`
	Email     string        `json:"email" format:"email" doc:"Their primary address, where the account's own mail goes." example:"ada@example.com"`
	Name      *string       `json:"name" nullable:"true" doc:"Their name, once they've given one." example:"Ada Lovelace"`
	AvatarURL *string       `json:"avatar_url" nullable:"true" format:"uri" doc:"Their picture's URL, or null: none." example:"https://harbingerusercontent.com/avatars/avatar_01kc54x3swfmn9p7jcbnq7z2mv.webp"`
	CreatedAt time.Time     `json:"created_at" doc:"When they first signed in, in UTC." example:"2026-12-08T09:30:00Z"`
	// HasPassword says whether changing their password needs the current one (PUT /users/me/password).
	HasPassword bool    `json:"has_password" doc:"Whether they have a password. Without one, they sign in by a code sent by email." example:"true"`
	Emails      []Email `json:"emails" nullable:"false" doc:"Every address they've proven they read, the primary first. Any of them signs them in."`
}

// Email is one of a person's addresses.
type Email struct {
	ID         typeid.EmailID `json:"id" doc:"The address's ID: the same once it's proven."`
	Email      string         `json:"email" format:"email" doc:"The address." example:"ada@example.com"`
	IsPrimary  bool           `json:"is_primary" doc:"Whether it's their primary address." example:"true"`
	VerifiedAt *time.Time     `json:"verified_at" nullable:"true" doc:"When they proved they read it, in UTC, or null: not yet, and until then it neither signs them in nor gets their mail." example:"2026-12-08T09:30:00Z"`
}

func toEmail(e store.IdentityEmail) Email {
	verified := e.VerifiedAt.UTC()
	return Email{ID: typeid.EmailID(e.ID), Email: e.Email, IsPrimary: e.IsPrimary, VerifiedAt: &verified}
}

// user reads a person, their addresses and their avatar.
func (s *Service) user(ctx context.Context, q *store.Queries, id uuid.UUID) (User, error) {
	u, err := q.UserByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	rows, err := q.UserEmails(ctx, id)
	if err != nil {
		return User{}, err
	}
	emails := make([]Email, 0, len(rows))
	for _, e := range rows {
		emails = append(emails, toEmail(e))
	}
	var avatar *string
	if u.AvatarKey != nil && s.avatars != nil {
		url := s.avatars.URL(*u.AvatarKey)
		avatar = &url
	}
	return User{ID: typeid.UserID(u.ID), Email: u.Email, Name: u.Name, AvatarURL: avatar, CreatedAt: u.CreatedAt.UTC(),
		HasPassword: u.HasPassword, Emails: emails}, nil
}

// Session is one of a person's sessions as the API shows them: never its token.
type Session struct {
	ID         typeid.SessionID `json:"id" doc:"The session's ID."`
	Method     string           `json:"method" enum:"password,email_code,sso,recovery_code" doc:"How it was started: by password, by a code sent by email, through a workspace's single sign-on, or by an owner's recovery code for one." example:"password"`
	IsCurrent  bool             `json:"is_current" doc:"Whether it's the session the request carries." example:"true"`
	CreatedAt  time.Time        `json:"created_at" doc:"When it started, in UTC." example:"2026-12-08T09:30:00Z"`
	LastSeenAt time.Time        `json:"last_seen_at" doc:"When it was last used, to the minute, in UTC. 14 days unused ends it." example:"2026-12-08T10:45:00Z"`
	ExpiresAt  time.Time        `json:"expires_at" doc:"When it ends unless it's used again, in UTC: 14 days after its last use, and never more than 90 days after it started. Each use moves it forward, to that limit." example:"2026-12-22T10:45:00Z"`
}

func toSession(s store.IdentitySession, current bool) Session {
	return Session{ID: typeid.SessionID(s.ID), Method: s.Method, IsCurrent: current, CreatedAt: s.CreatedAt.UTC(),
		LastSeenAt: s.LastSeenAt.UTC(), ExpiresAt: s.ExpiresAt.UTC()}
}

type sessionInput struct {
	SessionID typeid.SessionID `path:"sessionId" doc:"The session's ID."`
}

type currentSessionOutput struct {
	Body Session
}

type listSessionsInput struct {
	httpapi.Page
}

type sessionsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Session `nullable:"false"`
}

type createSignInCodeInput struct {
	Body struct {
		Email string `json:"email" format:"email" maxLength:"254" doc:"The address to send the code to." example:"ada@example.com"`
	}
}

type messageOutput struct {
	Body struct {
		Message string `json:"message" doc:"What happens next, for a person to read." example:"Check your email for a code."`
	}
}

type createSignUpInput struct {
	Body struct {
		Email    string `json:"email" format:"email" maxLength:"254" doc:"The address to send the code to, and the account's." example:"ada@example.com"`
		Password string `json:"password" minLength:"8" maxLength:"1024" doc:"The account's password: at least 15 characters, or 8 with a number and a lowercase letter, and none known from a data breach." example:"plum kettle orbit lantern meadow"`
		Name     string `json:"name" minLength:"1" maxLength:"100" doc:"Their name, as people in their workspaces see it." example:"Ada Lovelace"`
	}
}

type createSessionInput struct {
	Body struct {
		Email    string `json:"email" format:"email" maxLength:"254" doc:"The account's address, or the one the code was sent to." example:"ada@example.com"`
		Code     string `json:"code,omitempty" required:"false" pattern:"^[0-9]{6}$" patternDescription:"six digits" doc:"The six-digit code from the email. Give this or the password." example:"428913"`
		Password string `json:"password,omitempty" required:"false" maxLength:"1024" doc:"The account's password. Give this or a code." example:"correct horse battery staple"`
	}
}

type sessionOutput struct {
	Location string `header:"Location" doc:"Where the session is: /sessions/current, with its token." example:"/sessions/current"`
	Body     struct {
		Token     string    `json:"token" doc:"The session's token, shown this once: send it as Authorization: Bearer. It starts hbs_, so secret scanners know one when they see it." example:"hbs_bWFkZSB1cCBmb3IgdGhlIGRvY3MsIG5vdCBhIHRva2Vu"`
		ExpiresAt time.Time `json:"expires_at" doc:"When it ends unless it's used, in UTC: 14 days from now. Each use moves it forward, to 14 days after that use, but never more than 90 days after it started." example:"2026-12-22T09:30:00Z"`
		User      User      `json:"user"`
	}
}

type userOutput struct {
	Body User
}

var (
	errSignIn        = huma.Error401Unauthorized("Sign in to continue.")
	errWrongCode     = huma.Error401Unauthorized("That code is wrong or has expired. Ask for a new one.")
	errWrongPassword = huma.Error401Unauthorized("That email or password is wrong.")
	// errInvitationOnly is a right code for an address with no account, where the install runs a single workspace,
	// has it, and hasn't invited the address: said only to someone who proved they read it.
	errInvitationOnly = huma.Error403Forbidden("Signing up here is by invitation: ask the workspace's owners to " +
		"invite this address.")
	errCodeOrPassword = huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
		Location: "body.password", Message: "or a code is needed, not both"})
)

func (s *Service) createSignInCode(ctx context.Context, in *createSignInCodeInput) (*messageOutput, error) {
	if err := s.admit(ctx, codesByClient); err != nil {
		return nil, err
	}
	return s.sendCode(ctx, strings.TrimSpace(in.Body.Email), nil, nil)
}

func (s *Service) createSignUp(ctx context.Context, in *createSignUpInput) (*messageOutput, error) {
	if err := s.admit(ctx, codesByClient); err != nil {
		return nil, err
	}
	if problem := passwordProblem(in.Body.Password); problem != "" {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.",
			&huma.ErrorDetail{Location: "body.password", Message: problem})
	}
	// Failing open: a sign-up is worth less than an outage of its own, and the rule still holds.
	breached, err := s.pwned.Breached(ctx, in.Body.Password)
	if err != nil {
		slog.WarnContext(ctx, "a new password went unchecked against known breaches", "error", err.Error())
	}
	if breached {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.",
			&huma.ErrorDetail{Location: "body.password", Message: breachedProblem})
	}
	name := strings.TrimSpace(in.Body.Name)
	if name == "" {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.",
			&huma.ErrorDetail{Location: "body.name", Message: "is required"})
	}
	h, err := hashPassword(in.Body.Password)
	if err != nil {
		return nil, err
	}
	return s.sendCode(ctx, strings.TrimSpace(in.Body.Email), &h, &name)
}

// sendCode emails a code to an address, carrying a sign-up's password hash and name when there are any. Past the limit
// it sends nothing, and answers the same.
func (s *Service) sendCode(ctx context.Context, email string, passwordHash, name *string) (*messageOutput, error) {
	out := &messageOutput{}
	out.Body.Message = "Check your email for a code."
	var code string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// A sign-up's Idempotency-Key, kept exactly when its code is: a retry gets this answer, and no second email.
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// One request per address at a time, from the count to the new code: otherwise two at once would both count
		// under the limit, and both send.
		if err := q.LockAddress(ctx, email); err != nil {
			return err
		}
		sent, err := q.RecentSignInCodes(ctx, store.RecentSignInCodesParams{Email: email,
			Since: time.Now().Add(-CodeWindow)})
		if err != nil || sent >= CodesPerWindow {
			return err // past the limit: nothing is sent, and the answer is the same
		}
		if code, err = newCode(); err != nil {
			return err
		}
		return q.CreateSignInCode(ctx, store.CreateSignInCodeParams{
			Email: email, CodeHash: codeHash(email, code), ExpiresAt: time.Now().Add(CodeLifetime),
			PasswordHash: passwordHash, Name: name})
	})
	if err != nil {
		return nil, err
	}
	if code == "" {
		return out, nil // asking again and again sends nothing more, and says nothing different
	}
	// Sent once the code is kept, outside the transaction: the provider's time never holds the address's lock.
	if err := s.mail.Send(ctx, codeMessage(s.layout, email, code, passwordHash != nil)); err != nil {
		return nil, fmt.Errorf("sending a sign-in code: %w", err)
	}
	return out, nil
}

// codeMessage is the email carrying a code: one to sign in, or one to create an account, saying which, so nobody
// enters a sign-up's code believing they're signing in.
func codeMessage(l mail.Layout, email, code string, signUp bool) mail.Message {
	heading, what, reason := "Sign in to Harbinger", "sign in to Harbinger", "someone asked to sign in to Harbinger"
	if signUp {
		heading, what, reason = "Create your account", "create your Harbinger account", "someone signed up for Harbinger"
	}
	return l.Compose(email, "Your Harbinger code: "+code, mail.Email{
		Preheader: "It works once, for the next 10 minutes.",
		Blocks: []mail.Block{
			mail.Heading(heading),
			mail.Paragraph("Your code to " + what + " is:"),
			mail.Code(code),
			mail.Paragraph("It works once, for the next 10 minutes."),
			mail.Note("If you didn't ask for it, you can ignore this email: nobody can use it without seeing it."),
		},
		Reason: "You got this email because " + reason + " with this address.",
	})
}

func (s *Service) createSession(ctx context.Context, in *createSessionInput) (*sessionOutput, error) {
	if err := s.admit(ctx, signInsByClient); err != nil {
		return nil, err
	}
	email := strings.TrimSpace(in.Body.Email)
	if (in.Body.Code == "") == (in.Body.Password == "") {
		return nil, errCodeOrPassword
	}
	if in.Body.Password != "" {
		return s.passwordSession(ctx, email, in.Body.Password)
	}
	// Where the install runs a single workspace, a code makes an account only where tenants says one may be: asked
	// before the transaction, so no connection is held while it answers.
	open, err := s.signUpOpen(ctx, email)
	if err != nil {
		return nil, err
	}
	var signedIn User
	var session store.IdentitySession
	var token string
	wrong, closed := false, false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		code, err := q.LatestSignInCode(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && code.Attempts >= CodeAttempts) {
			wrong = true
			return nil
		}
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare(code.CodeHash, codeHash(email, in.Body.Code)) != 1 {
			wrong = true // the attempt is counted, and kept: this transaction commits
			return q.CountSignInAttempt(ctx, code.ID)
		}
		if err := q.DeleteSignInCodes(ctx, email); err != nil {
			return err
		}
		id, err := q.UserIDByEmail(ctx, email)
		created := errors.Is(err, pgx.ErrNoRows)
		if created && !open {
			closed = true // the code is used up all the same: it proved the address, and made nothing
			return nil
		}
		if created {
			id, err = signUp(ctx, q, email) // an address nobody has: its first sign-in is its owner's sign-up
		}
		if err != nil {
			return err
		}
		// A sign-up's code brings its password and name to the account it creates, and to no other. Anyone can sign
		// up with anyone's address: were a password added to an account that exists, someone who asked for a
		// sign-up's code with another's address, and got its owner to enter it, would have a password to their
		// account. An account that exists only signs in; only someone signed in changes their password.
		if created && code.PasswordHash != nil {
			if err := q.AddPassword(ctx, store.AddPasswordParams{UserID: id, Hash: *code.PasswordHash}); err != nil {
				return err
			}
		}
		if created && code.Name != nil {
			if err := q.SetNameIfUnset(ctx, store.SetNameIfUnsetParams{ID: id, Name: code.Name}); err != nil {
				return err
			}
		}
		session, token, signedIn, err = s.startSession(ctx, q, id, "email_code", nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	if wrong {
		return nil, errWrongCode
	}
	if closed {
		return nil, errInvitationOnly
	}
	out := &sessionOutput{Location: "/sessions/current"}
	out.Body.Token, out.Body.ExpiresAt, out.Body.User = token, session.ExpiresAt.UTC(), signedIn
	return out, nil
}

// signUpOpen says whether a code may make an account for email, should it have none: always, but where the install
// runs a single workspace (WithWorkspaceMode), where tenants decides. Asked whether or not the address has an account,
// and whether or not the code is right, so how long an answer takes says nothing of either.
func (s *Service) signUpOpen(ctx context.Context, email string) (bool, error) {
	if !s.single {
		return true, nil
	}
	if s.workspaces == nil {
		return false, errNoWorkspaces
	}
	return s.workspaces.SignUpOpen(ctx, email)
}

// passwordSession starts a session from an address and its password. Whether the address has an account, a password,
// or neither, a wrong answer reads the same and takes as long, and the tries are limited by address alike.
//
// identity.passwords' failures and locked_until are unused: nothing reads or writes them, and a later migration drops
// them (expand, then contract).
func (s *Service) passwordSession(ctx context.Context, email, password string) (*sessionOutput, error) {
	if err := s.admitAddress(ctx, passwordsByAddress, email); err != nil {
		return nil, err
	}
	var signedIn User
	var session store.IdentitySession
	var token string
	wrong := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		id, err := q.UserIDByEmail(ctx, email)
		var hash string
		if err == nil {
			hash, err = q.PasswordHash(ctx, id)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			_, _ = passwordMatches(decoyHash, password)
			wrong = true
			return nil
		}
		if err != nil {
			return err
		}
		ok, err := passwordMatches(hash, password)
		if err != nil || !ok {
			wrong = !ok
			return err
		}
		session, token, signedIn, err = s.startSession(ctx, q, id, "password", nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	if wrong {
		return nil, errWrongPassword
	}
	out := &sessionOutput{Location: "/sessions/current"}
	out.Body.Token, out.Body.ExpiresAt, out.Body.User = token, session.ExpiresAt.UTC(), signedIn
	return out, nil
}

// errLocked is signing in to an account an operator of the install locked.
var errLocked = huma.Error403Forbidden("This account is locked. Contact support to unlock it.")

// startSession makes a session for a person, signed in by method (through workspace's single sign-on, or its
// recovery code, for those methods), and reads them back.
func (s *Service) startSession(ctx context.Context, q *store.Queries, id uuid.UUID, method string,
	workspace *uuid.UUID) (store.IdentitySession, string, User, error) {
	if locked, err := q.UserLockedAt(ctx, id); err != nil {
		return store.IdentitySession{}, "", User{}, err
	} else if locked != nil {
		return store.IdentitySession{}, "", User{}, errLocked
	}
	token, err := newToken()
	if err != nil {
		return store.IdentitySession{}, "", User{}, err
	}
	session, err := q.CreateSession(ctx, store.CreateSessionParams{TokenHash: hash(token), UserID: id,
		Method: method, ExpiresAt: time.Now().Add(SessionIdle), SignInWorkspaceID: workspace})
	if err != nil {
		return store.IdentitySession{}, "", User{}, err
	}
	u, err := s.user(ctx, q, id)
	return session, token, u, err
}

func (s *Service) deleteCurrentSession(ctx context.Context, _ *struct{}) (*struct{}, error) {
	user, session, ok := sessionOf(ctx)
	if !ok {
		return nil, errSignIn
	}
	return nil, store.New(s.pool).DeleteUserSession(ctx, store.DeleteUserSessionParams{ID: session, UserID: user})
}

// sessionOf is the person ctx acts for and the ID of the session they signed in with, and false for any other
// credential: the session as the edge proved it, by its ID, never its token, which stays at the edge.
func sessionOf(ctx context.Context) (user, session uuid.UUID, ok bool) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok || p.Kind != credential.Session || p.CredentialID == uuid.Nil() {
		return uuid.Nil(), uuid.Nil(), false
	}
	return p.User, p.CredentialID, true
}

// currentSession is the live session ctx acts under.
func (s *Service) currentSession(ctx context.Context, q *store.Queries) (store.IdentitySession, error) {
	user, id, ok := sessionOf(ctx)
	if !ok {
		return store.IdentitySession{}, errSignIn
	}
	session, err := q.CurrentSession(ctx, store.CurrentSessionParams{ID: id, UserID: user,
		IdleSince: time.Now().Add(-SessionIdle)})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.IdentitySession{}, errSignIn // ended since the edge found it
	}
	return session, err
}

func (s *Service) getCurrentSession(ctx context.Context, _ *struct{}) (*currentSessionOutput, error) {
	session, err := s.currentSession(ctx, store.New(s.pool))
	if err != nil {
		return nil, err
	}
	return &currentSessionOutput{Body: toSession(session, true)}, nil
}

// listSessions is a paginated list (httpapi.Page): the next page starts after the last session's ID, the key the list
// is sorted by.
func (s *Service) listSessions(ctx context.Context, in *listSessionsInput) (*sessionsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	current, err := s.currentSession(ctx, q)
	if err != nil {
		return nil, err
	}
	params := store.UserSessionsParams{UserID: current.UserID, IdleSince: time.Now().Add(-SessionIdle),
		RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	rows, err := q.UserSessions(ctx, params)
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.IdentitySession) any { return r.ID })
	if err != nil {
		return nil, err
	}
	sessions := make([]Session, 0, len(rows))
	for _, row := range rows {
		sessions = append(sessions, toSession(row, row.ID == current.ID))
	}
	return &sessionsOutput{Link: link, Body: sessions}, nil
}

// deleteSession ends one of the caller's sessions. Idempotent: one already ended, never there, or another person's
// (left alone) is 204 all the same, so the answer says nothing of whether another's exists, and a retry after a
// dropped connection doesn't read as a failure of the delete that worked.
func (s *Service) deleteSession(ctx context.Context, in *sessionInput) (*struct{}, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	id := in.SessionID.UUID()
	return nil, store.New(s.pool).DeleteUserSession(ctx, store.DeleteUserSessionParams{ID: id, UserID: user})
}

// deleteOtherSessions ends every session of the caller's but the one the request carries.
func (s *Service) deleteOtherSessions(ctx context.Context, _ *struct{}) (*struct{}, error) {
	user, session, ok := sessionOf(ctx)
	if !ok {
		return nil, errSignIn
	}
	return nil, store.New(s.pool).DeleteOtherSessions(ctx, store.DeleteOtherSessionsParams{UserID: user,
		ID: session})
}

// signUp creates a person, with the address they've just proven as their primary.
func signUp(ctx context.Context, q *store.Queries, email string) (uuid.UUID, error) {
	u, err := q.CreateUser(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	if err := q.AddEmail(ctx, store.AddEmailParams{UserID: u.ID, Email: email, IsPrimary: true}); err != nil {
		return uuid.Nil(), err
	}
	// Anyone who'd added the address, unproven, can't prove it now: it's this person's.
	return u.ID, q.DeleteUnverifiedEmailsByAddress(ctx, email)
}

// newCode is six random digits, any of the million equally likely.
func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// newToken is TokenPrefix and 256 random bits, URL-safe.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return TokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// unprefixedToken says whether token has the shape tokens had before TokenPrefix: 256 bits, URL-safe, alone. Those
// sessions keep working until they end, and every one ends within SessionLifetime (90 days) of its sign-in, however
// much it's used. Once
// SessionLifetime has passed since the prefix was deployed, no unprefixed token is live: remove this fallback then,
// and refuse every token without the prefix.
func unprefixedToken(token string) bool {
	b, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(b) == 32
}

func hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// codeHash binds a code to its address, so a code is only ever good for the address it was sent to.
func codeHash(email, code string) []byte { return hash(strings.ToLower(email) + "\x00" + code) }
