package identity

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// An install's operators (docs/engineering/operators.md): the people who run it, kept as rows here because being one
// is a fact about a person's account, which the edge already asks identity about. The first is made by the command
// beside the database (harbinger operators grant); an install with no rows has no console.
//
// An operator signs in to the console with a passkey or a security key alone, never a password or a code, into a
// session of its own (credential.OperatorSession), which only operator operations take. It ends OperatorIdle unused,
// OperatorLifetime after it started whatever happens, and at once when they stop being an operator. Every action
// takes their key again, bound to it (Confirm).

// The operator session's limits, and a confirmation's.
const (
	OperatorIdle         = 15 * time.Minute
	OperatorLifetime     = 8 * time.Hour
	ConfirmationLifetime = 2 * time.Minute
)

// OperatorTokenPrefix begins every operator session's token (hbo: Harbinger operator), so a secret scanner knows one.
const OperatorTokenPrefix = "hbo_"

// ceremonyOperatorSignIn is signing in to the console: a ceremony for whoever's key answers.
const ceremonyOperatorSignIn = "operator_sign_in"

// operatorTag is the reference's tag for operators' operations.
const operatorTag = "Operators"

// Operator is an install's operator as the API and the command show them: never anything else of their account.
type Operator struct {
	UserID    typeid.UserID       `json:"user_id" doc:"The operator's account."`
	Name      *string             `json:"name" nullable:"true" doc:"Their name, once they've given one." example:"Ada Lovelace"`
	Email     string              `json:"email" format:"email" doc:"Their primary address." example:"ada@example.com"`
	Roles     []auth.OperatorRole `json:"roles" nullable:"false" doc:"What they may do: support, billing and admin, each a set of operator operations; an admin may do them all." example:"[\"support\"]"`
	Reason    string              `json:"reason" doc:"Why they're one." example:"On-call support"`
	CreatedAt time.Time           `json:"created_at" doc:"When they were made one, in UTC." example:"2026-12-08T09:30:00Z"`
	ExpiresAt *time.Time          `json:"expires_at" nullable:"true" doc:"When they stop being one on their own, in UTC, or null: never." example:"2027-06-30T00:00:00Z"`
}

func roles(names []string) []auth.OperatorRole {
	out := make([]auth.OperatorRole, 0, len(names))
	for _, r := range names {
		out = append(out, auth.OperatorRole(r))
	}
	return out
}

func roleNames(rs []auth.OperatorRole) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, string(r))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (s *Service) registerOperators(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: operatorTag,
		Description: "The install's operators, and their console: signing in by a passkey alone, confirming each " +
			"action with it, and what each role may see and do. Only an operator session calls these, behind the " +
			"console's gate."})
	tags := []string{operatorTag}
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "create-operator-sign-in-challenge", Method: http.MethodPost,
		Path: "/operator-sessions/challenges", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Start signing in to the console",
		Description: "Starts an operator's sign-in to the console: `options` are what the browser's " +
			"`navigator.credentials.get()` takes, for any key of this install's (a discoverable sign-in, which " +
			"asks for no address and so never says whose account exists), with a challenge good once, for five " +
			"minutes. Behind the console's gate. One network may try at most 30 times in 15 minutes, here and at " +
			"sign-in together (429 past it, with Retry-After).",
	}, s.createOperatorChallenge)
	huma.Register(api, huma.Operation{
		OperationID: "create-operator-session", Method: http.MethodPost, Path: "/operator-sessions", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Sign in to the console",
		Description: "Starts an operator session from a key's answer to a sign-in challenge: a passkey or a " +
			"security key that checked who's holding it, of an operator of this install, whose account is " +
			"active. Anything else, an answer that doesn't verify, a key that's nobody's or someone's who isn't an " +
			"operator, is 401, the same each way. The token is shown once: the console keeps it in its own cookie. " +
			"It ends after 15 minutes unused, 8 hours after it started whatever happens, and at once when its " +
			"operator stops being one. It's taken by the operator operations alone.",
	}, s.createOperatorSession)
	huma.Register(api, huma.Operation{
		OperationID: "get-current-operator-session", Security: auth.Operator(),
		Method: http.MethodGet, Path: "/operator-sessions/current", Tags: tags,
		Middlewares: noStore,
		Summary:     "Get your operator session",
		Description: "The operator session the request carries, and its operator: their roles, and when it ends.",
	}, s.getOperatorSession)
	huma.Register(api, httpapi.Unconfirmed(huma.Operation{
		OperationID: "delete-current-operator-session", Security: auth.Operator(),
		Method: http.MethodDelete, Path: "/operator-sessions/current", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Sign out of the console",
		Description:   "Ends the operator session the request carries. The operator's product session is untouched.",
	}), s.deleteOperatorSession)
	huma.Register(api, httpapi.Unconfirmed(huma.Operation{
		OperationID: "create-operator-confirmation", Security: auth.Operator(),
		Method: http.MethodPost, Path: "/operator/confirmations", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Confirm an action",
		Description: "Asks for the operator's key over one action: `options` are what `navigator.credentials.get()` " +
			"takes, for this operator's keys, with a challenge bound to the action's method, its path and its body " +
			"(as JSON in its canonical form, RFC 8785), good once, for two minutes. Send the key's answer with the " +
			"action, in `Harbinger-Confirmation`: base64url of `{\"id\": <this ID>, \"credential\": <the answer>}`. " +
			"An action with a changed amount, workspace or date is another action, and asks again; without a good " +
			"confirmation, an action is 401 with `error=\"insufficient_user_authentication\"`.",
	}), s.createOperatorConfirmation)
	huma.Register(api, huma.Operation{
		OperationID: "list-operators", Security: auth.Operator(auth.OperatorAdmin),
		Method: http.MethodGet, Path: "/operator/operators", Tags: tags,
		Middlewares: noStore,
		Summary:     "List the install's operators",
		Description: "Every operator of the install, the oldest first, with their roles, why and until when; " +
			"those whose end has passed are no longer listed. For admins.",
	}, s.listOperators)
}

type operatorChallengeOutput struct {
	Body struct {
		ID        typeid.CeremonyID `json:"id" doc:"The challenge's ID, which signing in names."`
		ExpiresAt time.Time         `json:"expires_at" doc:"When it stops working, in UTC: five minutes from now." example:"2026-12-08T09:35:00Z"`
		Options   map[string]any    `json:"options" doc:"What navigator.credentials.get() takes as its publicKey, in its JSON form (PublicKeyCredentialRequestOptionsJSON)." example:"{\"challenge\":\"bWFkZSB1cCBmb3IgdGhlIGRvY3M\",\"rpId\":\"example.com\",\"userVerification\":\"required\"}"`
	}
}

type createOperatorSessionInput struct {
	Body struct {
		ChallengeID typeid.CeremonyID `json:"challenge_id" doc:"The challenge this answers (POST /operator-sessions/challenges)."`
		Credential  map[string]any    `json:"credential" doc:"The key's answer, as PublicKeyCredential.toJSON() gives it (AuthenticationResponseJSON)." example:"{\"id\":\"AQIDBA\",\"rawId\":\"AQIDBA\",\"type\":\"public-key\",\"response\":{\"clientDataJSON\":\"eyJ0eXBlIjoid2ViYXV0aG4uZ2V0In0\",\"authenticatorData\":\"SZYN5YgO\",\"signature\":\"MEUCIQ\",\"userHandle\":\"AZsTxS6Jf0Wbqaz8LWZdmw\"}}"`
	}
}

// OperatorSession is an operator's session as the API shows it: never its token.
type OperatorSession struct {
	ID         typeid.OperatorSessionID `json:"id" doc:"The session's ID."`
	CreatedAt  time.Time                `json:"created_at" doc:"When it started, in UTC." example:"2026-12-08T09:30:00Z"`
	LastSeenAt time.Time                `json:"last_seen_at" doc:"When it was last used, in UTC: 15 minutes unused ends it." example:"2026-12-08T09:42:00Z"`
	ExpiresAt  time.Time                `json:"expires_at" doc:"When it ends whatever happens, in UTC: 8 hours after it started." example:"2026-12-08T17:30:00Z"`
	Operator   Operator                 `json:"operator" doc:"Its operator."`
}

type operatorSessionOutput struct {
	Body struct {
		Token     string    `json:"token" doc:"The session's token, shown this once: the console keeps it in its own cookie. It starts hbo_." example:"hbo_bWFkZSB1cCBmb3IgdGhlIGRvY3MsIG5vdCBhIHRva2Vu"`
		ExpiresAt time.Time `json:"expires_at" doc:"When it ends whatever happens, in UTC: 8 hours from now. 15 minutes unused ends it sooner." example:"2026-12-08T17:30:00Z"`
		Operator  Operator  `json:"operator" doc:"Who signed in."`
	}
}

type currentOperatorSessionOutput struct {
	Body OperatorSession
}

type createConfirmationInput struct {
	Body struct {
		Method string         `json:"method" enum:"POST,PUT,PATCH,DELETE" doc:"The action's method." example:"DELETE"`
		Path   string         `json:"path" minLength:"1" maxLength:"2048" pattern:"^/operator/" patternDescription:"an operator operation's path" doc:"The action's path, as it'll be requested, with no query." example:"/operator/people/user_01kc54x3swfmn9p7jcbnq7z2mv/sessions"`
		Body   map[string]any `json:"body,omitempty" required:"false" doc:"The action's body, exactly as it'll be sent; none for an action without one." example:"{\"reason\":\"Account taken over\"}"`
	}
}

type confirmationOutput struct {
	Body struct {
		ID        typeid.ConfirmationID `json:"id" doc:"The confirmation's ID, which the action's Harbinger-Confirmation names."`
		ExpiresAt time.Time             `json:"expires_at" doc:"When it stops working, in UTC: two minutes from now." example:"2026-12-08T09:32:00Z"`
		Options   map[string]any        `json:"options" doc:"What navigator.credentials.get() takes as its publicKey, in its JSON form." example:"{\"challenge\":\"bWFkZSB1cCBmb3IgdGhlIGRvY3M\",\"rpId\":\"example.com\",\"allowCredentials\":[{\"type\":\"public-key\",\"id\":\"AQIDBA\"}],\"userVerification\":\"required\"}"`
	}
}

type listOperatorsInput struct {
	httpapi.Page
}

type operatorsOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Operator `nullable:"false"`
}

var errOperatorSignIn = huma.Error401Unauthorized("That key doesn't sign in to the console: use a passkey of an " +
	"operator of this install, added in your account's settings.")

// noConsole is passkeys without a console: nothing signs in to one.
var errNoConsole = huma.Error404NotFound("This install runs no operators' console.")

func (s *Service) createOperatorChallenge(ctx context.Context, _ *struct{}) (*operatorChallengeOutput, error) {
	if s.webauthn == nil || s.passkeys.Console == "" {
		return nil, errNoConsole
	}
	if err := s.admit(ctx, signInsByClient); err != nil {
		return nil, err
	}
	assertion, session, err := s.webauthn.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
		webauthn.WithLoginOrigin(s.passkeys.Console))
	if err != nil {
		return nil, err
	}
	c, err := s.newCeremony(ctx, ceremonyOperatorSignIn, nil, session)
	if err != nil {
		return nil, err
	}
	options, err := asObject(assertion.Response)
	if err != nil {
		return nil, err
	}
	out := &operatorChallengeOutput{}
	out.Body.ID, out.Body.ExpiresAt, out.Body.Options = typeid.CeremonyID(c.ID), c.ExpiresAt.UTC(), options
	return out, nil
}

func (s *Service) createOperatorSession(ctx context.Context, in *createOperatorSessionInput) (*operatorSessionOutput,
	error) {
	if s.webauthn == nil || s.passkeys.Console == "" {
		return nil, errNoConsole
	}
	if err := s.admit(ctx, signInsByClient); err != nil {
		return nil, err
	}
	answer, err := json.Marshal(in.Body.Credential)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return nil, errOperatorSignIn
	}
	var token string
	var session store.IdentityOperatorSession
	var op Operator
	refused := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		data, live, err := takeCeremony(ctx, q, in.Body.ChallengeID.UUID(), ceremonyOperatorSignIn, nil)
		if err != nil {
			return err
		}
		if !live {
			refused = true
			return nil
		}
		used, key, err := s.checkKey(ctx, q, data, parsed, nil)
		if errors.Is(err, errKeyRefused) {
			refused = true
			return nil
		}
		if err != nil {
			return err
		}
		row, err := q.LiveOperator(ctx, used)
		if errors.Is(err, pgx.ErrNoRows) {
			refused = true
			return nil
		}
		if err != nil {
			return err
		}
		if locked, err := q.UserLockedAt(ctx, used); err != nil || locked != nil {
			refused = err == nil
			return err
		}
		if op, err = operatorOf(ctx, q, row); err != nil {
			return err
		}
		if token, err = newOperatorToken(); err != nil {
			return err
		}
		session, err = q.CreateOperatorSession(ctx, store.CreateOperatorSessionParams{TokenHash: hash(token),
			UserID: used, PasskeyID: &key, LifetimeSeconds: OperatorLifetime.Seconds()})
		return err
	})
	if err != nil {
		return nil, err
	}
	if refused {
		return nil, errOperatorSignIn
	}
	out := &operatorSessionOutput{}
	out.Body.Token, out.Body.ExpiresAt, out.Body.Operator = token, session.ExpiresAt.UTC(), op
	return out, nil
}

// errKeyRefused is a key's answer that doesn't verify, or a key that's nobody's here.
var errKeyRefused = errors.New("identity: the key's answer is refused")

// checkKey verifies a key's answer to a ceremony's challenge: for user's keys alone, or, with none, whoever's key it is
// (a discoverable sign-in, by the user handle the key gives). The key's counter and when it was last used move on. It
// answers whose key it was, and which; errKeyRefused for an answer that doesn't verify.
func (s *Service) checkKey(ctx context.Context, q *store.Queries, session webauthn.SessionData,
	parsed *protocol.ParsedCredentialAssertionData, user *uuid.UUID) (owner, passkey uuid.UUID, err error) {
	var who keyHolder
	var c *webauthn.Credential
	if user != nil {
		if who, _, err = holder(ctx, q, *user); err != nil {
			return uuid.Nil(), uuid.Nil(), err
		}
		c, err = s.webauthn.ValidateLogin(who, session, parsed)
	} else {
		var found webauthn.User
		found, c, err = s.webauthn.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
			if len(handle) != len(uuid.UUID{}) {
				return nil, errKeyRefused
			}
			id := uuid.UUID(handle)
			h, _, err := holder(ctx, q, id)
			return h, err
		}, session, parsed)
		if h, ok := found.(keyHolder); err == nil && ok {
			who = h
		} else if err == nil {
			err = errKeyRefused
		}
	}
	if err != nil || c == nil || !c.Flags.UserVerified {
		return uuid.Nil(), uuid.Nil(), errKeyRefused
	}
	row, err := q.PasskeyByCredentialID(ctx, c.ID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.UserID != who.id) {
		return uuid.Nil(), uuid.Nil(), errKeyRefused
	}
	if err != nil {
		return uuid.Nil(), uuid.Nil(), err
	}
	record, err := json.Marshal(c)
	if err != nil {
		return uuid.Nil(), uuid.Nil(), err
	}
	return who.id, row.ID, q.UsePasskey(ctx, store.UsePasskeyParams{ID: row.ID, Credential: record})
}

// operatorOf is an operator's row as the API shows it, with their name and primary address.
func operatorOf(ctx context.Context, q *store.Queries, row store.IdentityOperator) (Operator, error) {
	u, err := q.UserByID(ctx, row.UserID)
	if err != nil {
		return Operator{}, err
	}
	return Operator{UserID: typeid.UserID(row.UserID), Name: u.Name, Email: u.Email, Roles: roles(row.Roles),
		Reason: row.Reason, CreatedAt: row.CreatedAt.UTC(), ExpiresAt: utc(row.ExpiresAt)}, nil
}

// authenticateOperator is who a live operator session's token belongs to, while they're an operator: their roles
// with it. It's used again: its idle limit moves on.
func (s *Service) authenticateOperator(ctx context.Context, token string) (auth.Principal, error) {
	q := store.New(s.pool)
	session, err := q.LiveOperatorSession(ctx, store.LiveOperatorSessionParams{TokenHash: hash(token),
		IdleSince: time.Now().Add(-OperatorIdle)})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, auth.ErrNoCredential
	}
	if err != nil {
		return auth.Principal{}, err
	}
	if err := q.TouchOperatorSession(ctx, session.ID); err != nil {
		return auth.Principal{}, err
	}
	return auth.Principal{User: session.UserID, Kind: credential.OperatorSession, CredentialID: session.ID,
		SignedInAt: session.CreatedAt, OperatorRoles: roles(session.Roles)}, nil
}

// operatorSessionOf is the operator and the operator session ctx acts under, and false for any other credential.
func operatorSessionOf(ctx context.Context) (auth.Principal, bool) {
	p, ok := auth.PrincipalFrom(ctx)
	return p, ok && p.Kind == credential.OperatorSession && p.CredentialID != uuid.Nil()
}

func (s *Service) getOperatorSession(ctx context.Context, _ *struct{}) (*currentOperatorSessionOutput, error) {
	p, ok := operatorSessionOf(ctx)
	if !ok {
		return nil, errSignIn
	}
	q := store.New(s.pool)
	session, err := q.OperatorSession(ctx, store.OperatorSessionParams{ID: p.CredentialID, UserID: p.User})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	row, err := q.LiveOperator(ctx, p.User)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	op, err := operatorOf(ctx, q, row)
	if err != nil {
		return nil, err
	}
	return &currentOperatorSessionOutput{Body: OperatorSession{ID: typeid.OperatorSessionID(session.ID),
		CreatedAt: session.CreatedAt.UTC(), LastSeenAt: session.LastSeenAt.UTC(), ExpiresAt: session.ExpiresAt.UTC(),
		Operator: op}}, nil
}

func (s *Service) deleteOperatorSession(ctx context.Context, _ *struct{}) (*struct{}, error) {
	p, ok := operatorSessionOf(ctx)
	if !ok {
		return nil, errSignIn
	}
	return nil, store.New(s.pool).DeleteOperatorSession(ctx, store.DeleteOperatorSessionParams{ID: p.CredentialID,
		UserID: p.User})
}

func (s *Service) createOperatorConfirmation(ctx context.Context, in *createConfirmationInput) (*confirmationOutput,
	error) {
	p, ok := operatorSessionOf(ctx)
	if !ok {
		return nil, errSignIn
	}
	if s.webauthn == nil || s.passkeys.Console == "" {
		return nil, errNoConsole
	}
	if strings.ContainsAny(in.Body.Path, "?#") {
		return nil, invalid(&huma.ErrorDetail{Location: "body.path", Message: "is a path alone, with no query"})
	}
	var body []byte
	if in.Body.Body != nil {
		var err error
		if body, err = json.Marshal(in.Body.Body); err != nil {
			return nil, err
		}
	}
	digest, err := auth.ConfirmationDigest(in.Body.Method, in.Body.Path, body)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	h, _, err := holder(ctx, q, p.User)
	if err != nil {
		return nil, err
	}
	if len(h.keys) == 0 {
		return nil, invalid(&huma.ErrorDetail{Location: "body", Message: "you have no passkey to confirm it with"})
	}
	assertion, session, err := s.webauthn.BeginLogin(h, webauthn.WithUserVerification(protocol.VerificationRequired),
		webauthn.WithLoginOrigin(s.passkeys.Console))
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	var c store.CreateOperatorConfirmationRow
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.DeleteExpiredOperatorConfirmations(ctx); err != nil {
			return err
		}
		c, err = q.CreateOperatorConfirmation(ctx, store.CreateOperatorConfirmationParams{
			OperatorSessionID: p.CredentialID, Digest: digest, SessionData: data})
		return err
	})
	if err != nil {
		return nil, err
	}
	options, err := asObject(assertion.Response)
	if err != nil {
		return nil, err
	}
	out := &confirmationOutput{}
	out.Body.ID, out.Body.ExpiresAt, out.Body.Options = typeid.ConfirmationID(c.ID), c.ExpiresAt.UTC(), options
	return out, nil
}

// confirmationHeader is what Harbinger-Confirmation carries, base64url-encoded.
type confirmationHeader struct {
	ID         typeid.ConfirmationID `json:"id"`
	Credential map[string]any        `json:"credential"`
}

// Confirm implements auth.Confirmations: the confirmation in header is used up, and good for the action whose digest
// this is, if it's this operator session's, live, over this digest, and signed by its operator's key, checking who
// held it. Anything else is auth.ErrUnconfirmed.
func (s *Service) Confirm(ctx context.Context, p auth.Principal, header string, digest []byte) error {
	if s.webauthn == nil || p.Kind != credential.OperatorSession {
		return auth.ErrUnconfirmed
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(header, "="))
	if err != nil {
		return auth.ErrUnconfirmed
	}
	var h confirmationHeader
	if err := json.Unmarshal(raw, &h); err != nil || h.Credential == nil {
		return auth.ErrUnconfirmed
	}
	answer, err := json.Marshal(h.Credential)
	if err != nil {
		return auth.ErrUnconfirmed
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return auth.ErrUnconfirmed
	}
	confirmed := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		c, err := q.TakeOperatorConfirmation(ctx, store.TakeOperatorConfirmationParams{ID: h.ID.UUID(),
			OperatorSessionID: p.CredentialID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !c.Live || subtle.ConstantTimeCompare(c.Digest, digest) != 1 {
			return nil
		}
		var session webauthn.SessionData
		if err := json.Unmarshal(c.SessionData, &session); err != nil {
			return err
		}
		user := p.User
		_, _, err = s.checkKey(ctx, q, session, parsed, &user)
		if errors.Is(err, errKeyRefused) {
			return nil
		}
		confirmed = err == nil
		return err
	})
	if err != nil {
		return fmt.Errorf("checking a confirmation: %w", err)
	}
	if !confirmed {
		return auth.ErrUnconfirmed
	}
	return nil
}

// listOperators is a paginated list (httpapi.Page) of the install's few operators, read whole and paged here: the
// next page starts after the last one's key (operatorKey).
func (s *Service) listOperators(ctx context.Context, in *listOperatorsInput) (*operatorsOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	all, err := s.Operators(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Operator, 0, len(all))
	for _, o := range all {
		live := o.ExpiresAt == nil || o.ExpiresAt.After(time.Now())
		if live && (!ok || operatorKey(o) > after) && len(out) < int(in.Fetch()) {
			out = append(out, o)
		}
	}
	out, link, err := httpapi.Paginate(ctx, in.Page, out, func(o Operator) any { return operatorKey(o) })
	if err != nil {
		return nil, err
	}
	return &operatorsOutput{Link: link, Body: out}, nil
}

// operatorKey is an operator's place in the list, as its cursor holds it: when they were made one, then their ID,
// as text that sorts the same way.
func operatorKey(o Operator) string {
	return fmt.Sprintf("%020d:%s", o.CreatedAt.UnixNano(), o.UserID.String())
}

// Operators is every operator row, those past their end too: what `harbinger operators list` shows.
func (s *Service) Operators(ctx context.Context) ([]Operator, error) {
	rows, err := store.New(s.pool).Operators(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Operator, 0, len(rows))
	for _, r := range rows {
		out = append(out, Operator{UserID: typeid.UserID(r.UserID), Name: r.Name, Email: r.Email,
			Roles: roles(r.Roles), Reason: r.Reason, CreatedAt: r.CreatedAt.UTC(), ExpiresAt: utc(r.ExpiresAt)})
	}
	return out, nil
}

// The command's refusals, each saying what to do.
var (
	ErrNoAccount  = errors.New("no account has that address as its primary, verified address")
	ErrNoOperator = errors.New("that account isn't an operator")
)

// GrantOperator makes the account whose primary address is email an operator with roles, for reason, until until (nil:
// no end), by grantedBy (nil: the command), or changes what they are, in their own security log. An address that's no
// account's primary is ErrNoAccount: every primary address here is one its owner proved they read.
func (s *Service) GrantOperator(ctx context.Context, email string, rs []auth.OperatorRole, reason string,
	until *time.Time, grantedBy *uuid.UUID) (Operator, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 200 {
		return Operator{}, errors.New("a reason is required, at most 200 characters")
	}
	if len(rs) == 0 {
		return Operator{}, errors.New("at least one role is required: support, billing or admin")
	}
	for _, r := range rs {
		if !slices.Contains(auth.OperatorRoles, r) {
			return Operator{}, fmt.Errorf("%q isn't a role: support, billing or admin", r)
		}
	}
	if until != nil && !until.After(time.Now()) {
		return Operator{}, errors.New("the end is in the past")
	}
	var op Operator
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		id, err := q.UserIDByPrimaryEmail(ctx, strings.TrimSpace(email))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoAccount
		}
		if err != nil {
			return err
		}
		_, err = q.LiveOperator(ctx, id)
		was := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		row, err := q.GrantOperator(ctx, store.GrantOperatorParams{UserID: id, Roles: roleNames(rs),
			GrantedBy: grantedBy, Reason: reason, ExpiresAt: until})
		if err != nil {
			return err
		}
		if op, err = operatorOf(ctx, q, row); err != nil {
			return err
		}
		action := securitylog.OperatorGranted
		if was {
			action = securitylog.OperatorRolesChanged
		}
		e := securitylog.Event{Action: action}
		if grantedBy != nil {
			e.User = *grantedBy
		}
		return securitylog.ForUser(ctx, tx, id, e)
	})
	return op, err
}

// RevokeOperator ends the operator rights of the account whose primary address is email, and every operator session
// of theirs, in one transaction, in their own security log, by revokedBy (nil: the command).
func (s *Service) RevokeOperator(ctx context.Context, email, reason string, revokedBy *uuid.UUID) (Operator, error) {
	if strings.TrimSpace(reason) == "" {
		return Operator{}, errors.New("a reason is required")
	}
	var op Operator
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		id, err := q.UserIDByPrimaryEmail(ctx, strings.TrimSpace(email))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoAccount
		}
		if err != nil {
			return err
		}
		row, err := q.RevokeOperator(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoOperator
		}
		if err != nil {
			return err
		}
		if op, err = operatorOf(ctx, q, row); err != nil {
			return err
		}
		if err := q.DeleteOperatorSessions(ctx, id); err != nil {
			return err
		}
		e := securitylog.Event{Action: securitylog.OperatorRevoked}
		if revokedBy != nil {
			e.User = *revokedBy
		}
		return securitylog.ForUser(ctx, tx, id, e)
	})
	return op, err
}

// newOperatorToken is OperatorTokenPrefix and 256 random bits, URL-safe.
func newOperatorToken() (string, error) {
	t, err := newToken()
	if err != nil {
		return "", err
	}
	return OperatorTokenPrefix + strings.TrimPrefix(t, TokenPrefix), nil
}
