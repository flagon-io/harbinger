package identity

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// People as operators see them (docs/engineering/operators.md#a-person): found by ID or an exact address, never by a
// prefix, so the search can't list people; shown with their addresses masked; and what support does to them when an
// account is taken over or abused: ending their sessions, locking the account so nothing signs in to it, and an admin
// unlocking it. Every read and every action writes the operator log, and every action the person's own security log
// too, in the same transaction.

// OperatorPersonResult is a person the operator search found.
type OperatorPersonResult struct {
	ID        typeid.UserID `json:"id" doc:"Their account's ID."`
	Name      *string       `json:"name" nullable:"true" doc:"Their name, once they've given one." example:"Ada Lovelace"`
	Email     string        `json:"email" doc:"Their primary address, masked: its first character and its domain." example:"a•••@example.com"`
	CreatedAt time.Time     `json:"created_at" doc:"When they joined, in UTC." example:"2026-12-08T09:30:00Z"`
	Locked    bool          `json:"locked" doc:"Whether their account is locked." example:"false"`
}

// OperatorPersonEmail is one of a person's addresses, masked.
type OperatorPersonEmail struct {
	ID       typeid.EmailID `json:"id" doc:"The address's ID."`
	Email    string         `json:"email" doc:"The address, masked: its first character and its domain." example:"a•••@example.com"`
	Primary  bool           `json:"primary" doc:"Whether it's the one their email goes to." example:"true"`
	Verified bool           `json:"verified" doc:"Whether they've proven they read it: every address of an account's is." example:"true"`
}

// OperatorPersonWorkspace is a workspace a person belongs to, and their role there.
type OperatorPersonWorkspace struct {
	ID   typeid.WorkspaceID `json:"id" doc:"The workspace's ID."`
	Name string             `json:"name" doc:"Its name." example:"Acme"`
	Slug string             `json:"slug" doc:"Its address." example:"acme"`
	Role string             `json:"role" enum:"owner,admin,member" doc:"Their role there." example:"owner"`
}

// OperatorPerson is a person as an operator sees them: never a secret, a token or a whole address.
type OperatorPerson struct {
	ID         typeid.UserID             `json:"id" doc:"Their account's ID."`
	Name       *string                   `json:"name" nullable:"true" doc:"Their name, once they've given one." example:"Ada Lovelace"`
	CreatedAt  time.Time                 `json:"created_at" doc:"When they joined, in UTC." example:"2026-12-08T09:30:00Z"`
	LockedAt   *time.Time                `json:"locked_at" nullable:"true" doc:"When their account was locked, in UTC, or null: it isn't." example:"2026-12-09T10:00:00Z"`
	Emails     []OperatorPersonEmail     `json:"emails" nullable:"false" doc:"Their addresses, masked, the primary first."`
	Passkeys   int64                     `json:"passkeys" doc:"How many passkeys and security keys they have: never the keys." example:"2"`
	Workspaces []OperatorPersonWorkspace `json:"workspaces" nullable:"false" doc:"The workspaces they belong to, and their role in each."`
}

// OperatorPersonSession is one of a person's live sessions: never its token.
type OperatorPersonSession struct {
	ID           typeid.SessionID `json:"id" doc:"The session's ID."`
	CreatedAt    time.Time        `json:"created_at" doc:"When it signed in, in UTC." example:"2026-12-08T09:30:00Z"`
	LastSeenAt   time.Time        `json:"last_seen_at" doc:"When it was last used, in UTC." example:"2026-12-08T10:12:00Z"`
	ExpiresAt    time.Time        `json:"expires_at" doc:"When it ends unless it's used, in UTC." example:"2026-12-22T10:12:00Z"`
	SignInMethod string           `json:"sign_in_method" doc:"How it signed in: email_code, password, sso or recovery_code." example:"email_code"`
}

type searchPeopleInput struct {
	httpapi.Page
	Q string `query:"q" minLength:"1" maxLength:"320" required:"true" doc:"A person's ID, or an address of theirs, exactly: never part of one." example:"ada@example.com"`
}

type searchPeopleOutput struct {
	Link string                 `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []OperatorPersonResult `nullable:"false"`
}

type operatorPersonInput struct {
	UserID typeid.UserID `path:"userId" doc:"The person's ID."`
}

type operatorPersonOutput struct {
	Body OperatorPerson
}

type operatorPersonSessionsInput struct {
	httpapi.Page
	UserID typeid.UserID `path:"userId" doc:"The person's ID."`
}

type operatorPersonSessionsOutput struct {
	Link string                  `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []OperatorPersonSession `nullable:"false"`
}

// operatorReason is every action's body: why, which the operator log keeps.
type operatorReason struct {
	Reason string `json:"reason" minLength:"1" maxLength:"500" doc:"Why, in the operator's words: the operator log keeps it, and the person never sees it." example:"Ticket 4512: the account was taken over"`
}

type operatorPersonActionInput struct {
	UserID typeid.UserID `path:"userId" doc:"The person's ID."`
	Body   operatorReason
}

type operatorSessionActionInput struct {
	UserID    typeid.UserID    `path:"userId" doc:"The person's ID."`
	SessionID typeid.SessionID `path:"sessionId" doc:"The session's ID."`
	Body      operatorReason
}

var errNoPerson = huma.Error404NotFound("There's no such person.")

func (s *Service) registerOperatorPeople(api huma.API) {
	tags := []string{operatorTag}
	noStore := httpapi.NoStore()
	support := auth.Operator(auth.OperatorSupport)
	person := "/operator/people/{userId}"
	huma.Register(api, huma.Operation{
		OperationID: "list-operator-people", Security: support,
		Method: http.MethodGet, Path: "/operator/people", Tags: tags,
		Middlewares: noStore,
		Summary:     "Find a person",
		Description: "The person with this ID, or with this address, matched whole (however it's cased), never by " +
			"part, so the search can't list people: at most one. Their address is masked. The operator log keeps that " +
			"a search was made and whom it found, never what was typed. For support.",
	}, s.searchPeople)
	huma.Register(api, huma.Operation{
		OperationID: "get-operator-person", Security: support,
		Method: http.MethodGet, Path: person, Tags: tags,
		Middlewares: noStore,
		Summary:     "Get a person",
		Description: "A person as an operator sees them: their name, their addresses masked, when they joined, whether " +
			"they're locked, how many passkeys they have, and their workspaces with their roles. Never a secret, a " +
			"token or a whole address. In the operator log. For support.",
	}, s.getOperatorPerson)
	huma.Register(api, huma.Operation{
		OperationID: "list-operator-person-sessions", Security: support,
		Method: http.MethodGet, Path: person + "/sessions", Tags: tags,
		Middlewares: noStore,
		Summary:     "List a person's sessions",
		Description: "Their live sessions, the newest first: when each signed in and how, and when it was last used. " +
			"Never a token. For support.",
	}, s.listOperatorPersonSessions)
	huma.Register(api, huma.Operation{
		OperationID: "delete-operator-person-sessions", Security: support,
		Method: http.MethodDelete, Path: person + "/sessions", Tags: tags,
		Middlewares: noStore,
		Summary:     "Sign a person out everywhere",
		Description: "Ends every session of theirs, at once, with a reason: in the operator log and their own security " +
			"log, and they're told by email. Their personal access tokens and apps' access are untouched. Takes the " +
			"operator's confirmation. For support.",
	}, s.deleteOperatorPersonSessions)
	huma.Register(api, huma.Operation{
		OperationID: "delete-operator-person-session", Security: support,
		Method: http.MethodDelete, Path: person + "/sessions/{sessionId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "End one of a person's sessions",
		Description: "Ends one session of theirs, with a reason: in the operator log and their own security log. A " +
			"session that's ended already, or isn't theirs, is 404. Takes the operator's confirmation. For support.",
	}, s.deleteOperatorPersonSession)
	huma.Register(api, huma.Operation{
		OperationID: "create-operator-person-lock", Security: support,
		Method: http.MethodPost, Path: person + "/locks", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Lock a person's account",
		Description: "Locks their account, with a reason: every session of theirs, and their operator sessions, end at " +
			"once; nothing signs in to it, and no token of theirs works, until an admin unlocks it. In the operator log " +
			"and their own security log, and they're told by email. Locking a locked account leaves it as it was. " +
			"Takes the operator's confirmation. For support.",
	}, s.lockPerson)
	huma.Register(api, huma.Operation{
		OperationID: "delete-operator-person-lock", Security: auth.Operator(auth.OperatorAdmin),
		Method: http.MethodDelete, Path: person + "/locks/current", Tags: tags,
		Middlewares: noStore,
		Summary:     "Unlock a person's account",
		Description: "Unlocks their account, with a reason: they sign in again, and their tokens work again. In the " +
			"operator log and their own security log, and they're told by email. An account that isn't locked is 404. " +
			"Takes the operator's confirmation. For admins.",
	}, s.unlockPerson)
}

// maskEmail is an address as an operator sees it: its first character, then its domain (a•••@example.com).
func maskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" {
		return "•••"
	}
	first, _ := utf8.DecodeRuneInString(local)
	return string(first) + "•••@" + domain
}

// operatorFrom is the operator ctx acts for, by their operator session.
func operatorFrom(ctx context.Context) (auth.Principal, error) {
	p, ok := operatorSessionOf(ctx)
	if !ok {
		return auth.Principal{}, errSignIn
	}
	return p, nil
}

func (s *Service) searchPeople(ctx context.Context, in *searchPeopleInput) (*searchPeopleOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	var found []uuid.UUID
	query := strings.TrimSpace(in.Q)
	var id typeid.UserID
	if err := id.UnmarshalText([]byte(query)); err == nil {
		found = append(found, id.UUID())
	} else if strings.Contains(query, "@") {
		u, err := q.UserIDByEmail(ctx, query)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			found = append(found, u)
		}
	}
	rows, err := q.OperatorPeople(ctx, found)
	if err != nil {
		return nil, err
	}
	out := make([]OperatorPersonResult, 0, len(rows))
	for _, r := range rows {
		if !ok || r.ID.Compare(after) > 0 {
			out = append(out, OperatorPersonResult{ID: typeid.UserID(r.ID), Name: r.Name, Email: maskEmail(r.Email),
				CreatedAt: r.CreatedAt.UTC(), Locked: r.LockedAt != nil})
		}
	}
	out, link, err := httpapi.Paginate(ctx, in.Page, out, func(r OperatorPersonResult) any { return r.ID.UUID() })
	if err != nil {
		return nil, err
	}
	if err := s.logSearch(ctx, op, out); err != nil {
		return nil, err
	}
	return &searchPeopleOutput{Link: link, Body: out}, nil
}

// logSearch writes the search to the operator log: whom it found, an entry each, or one entry naming no one.
func (s *Service) logSearch(ctx context.Context, op auth.Principal, found []OperatorPersonResult) error {
	if len(found) == 0 {
		return securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
			Action: securitylog.OperatorSearched})
	}
	for _, r := range found {
		err := securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
			Action: securitylog.OperatorSearched, Subjects: map[string]uuid.UUID{"user_id": r.ID.UUID()}})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) getOperatorPerson(ctx context.Context, in *operatorPersonInput) (*operatorPersonOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if s.workspaces == nil {
		return nil, errNoWorkspaces
	}
	id := in.UserID.UUID()
	q := store.New(s.pool)
	row, err := q.OperatorPerson(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoPerson
	}
	if err != nil {
		return nil, err
	}
	emails, err := q.UserEmails(ctx, id)
	if err != nil {
		return nil, err
	}
	memberships, err := s.workspaces.Export(ctx, id)
	if err != nil {
		return nil, err
	}
	p := OperatorPerson{ID: in.UserID, Name: row.Name, CreatedAt: row.CreatedAt.UTC(), LockedAt: utc(row.LockedAt),
		Passkeys: row.Passkeys, Emails: make([]OperatorPersonEmail, 0, len(emails)),
		Workspaces: make([]OperatorPersonWorkspace, 0, len(memberships.Memberships))}
	for _, e := range emails {
		p.Emails = append(p.Emails, OperatorPersonEmail{ID: typeid.EmailID(e.ID), Email: maskEmail(e.Email),
			Primary: e.IsPrimary, Verified: true})
	}
	for _, m := range memberships.Memberships {
		p.Workspaces = append(p.Workspaces, OperatorPersonWorkspace{ID: m.Workspace, Name: m.Name, Slug: m.Slug,
			Role: m.Role})
	}
	err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
		Action: securitylog.OperatorPersonViewed, Subjects: map[string]uuid.UUID{"user_id": id}})
	if err != nil {
		return nil, err
	}
	return &operatorPersonOutput{Body: p}, nil
}

func (s *Service) listOperatorPersonSessions(ctx context.Context, in *operatorPersonSessionsInput) (
	*operatorPersonSessionsOutput, error) {
	if _, err := operatorFrom(ctx); err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	if _, err := q.UserLockedAt(ctx, in.UserID.UUID()); errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoPerson
	} else if err != nil {
		return nil, err
	}
	params := store.UserSessionsParams{UserID: in.UserID.UUID(), IdleSince: time.Now().Add(-SessionIdle),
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
	out := make([]OperatorPersonSession, 0, len(rows))
	for _, r := range rows {
		out = append(out, OperatorPersonSession{ID: typeid.SessionID(r.ID), CreatedAt: r.CreatedAt.UTC(),
			LastSeenAt: r.LastSeenAt.UTC(), ExpiresAt: r.ExpiresAt.UTC(), SignInMethod: r.Method})
	}
	return &operatorPersonSessionsOutput{Link: link, Body: out}, nil
}

// operatorAction does change for an operator to the person named, in one transaction with its entries: the operator
// log's, with the operator's reason, and the person's own security log's, the operator its actor. A person who
// doesn't exist is 404.
func (s *Service) operatorAction(ctx context.Context, user uuid.UUID, reason, operatorAction, userAction string,
	subjects map[string]uuid.UUID, change func(q *store.Queries) error) error {
	op, err := operatorFrom(ctx)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return invalid(&huma.ErrorDetail{Location: "body.reason", Message: "says why: the operator log keeps it"})
	}
	all := map[string]uuid.UUID{"user_id": user}
	maps.Copy(all, subjects)
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockUser(ctx, user); errors.Is(err, pgx.ErrNoRows) {
			return errNoPerson
		} else if err != nil {
			return err
		}
		if err := change(q); err != nil {
			return err
		}
		err := securitylog.ForOperator(ctx, tx, securitylog.OperatorEvent{Operator: op.User, Action: operatorAction,
			Subjects: all, Reason: reason})
		if err != nil {
			return err
		}
		return securitylog.ForUser(ctx, tx, user, securitylog.Event{Action: userAction, Subjects: subjects}.By(op))
	})
}

func (s *Service) deleteOperatorPersonSessions(ctx context.Context, in *operatorPersonActionInput) (*struct{},
	error) {
	user := in.UserID.UUID()
	err := s.operatorAction(ctx, user, in.Body.Reason, securitylog.OperatorSessionsRevoked,
		securitylog.SessionsRevoked, nil, func(q *store.Queries) error {
			_, err := q.DeleteUserSessionsCount(ctx, user)
			return err
		})
	if err != nil {
		return nil, err
	}
	s.tellOfOperator(ctx, user, signedOutMessage)
	return nil, nil
}

func (s *Service) deleteOperatorPersonSession(ctx context.Context, in *operatorSessionActionInput) (*struct{},
	error) {
	user, session := in.UserID.UUID(), in.SessionID.UUID()
	err := s.operatorAction(ctx, user, in.Body.Reason, securitylog.OperatorSessionsRevoked,
		securitylog.SessionsRevoked, map[string]uuid.UUID{"session_id": session}, func(q *store.Queries) error {
			n, err := q.DeleteUserSessionCount(ctx, store.DeleteUserSessionCountParams{ID: session, UserID: user})
			if err == nil && n == 0 {
				return huma.Error404NotFound("There's no such session of theirs.")
			}
			return err
		})
	return nil, err
}

func (s *Service) lockPerson(ctx context.Context, in *operatorPersonActionInput) (*struct{}, error) {
	user := in.UserID.UUID()
	err := s.operatorAction(ctx, user, in.Body.Reason, securitylog.OperatorPersonLocked, securitylog.AccountLocked,
		nil, func(q *store.Queries) error {
			if err := q.SetUserLocked(ctx, store.SetUserLockedParams{UserID: user, Locked: true}); err != nil {
				return err
			}
			if _, err := q.DeleteUserSessionsCount(ctx, user); err != nil {
				return err
			}
			return q.DeleteOperatorSessions(ctx, user)
		})
	if err != nil {
		return nil, err
	}
	s.tellOfOperator(ctx, user, lockedMessage)
	return nil, nil
}

func (s *Service) unlockPerson(ctx context.Context, in *operatorPersonActionInput) (*struct{}, error) {
	user := in.UserID.UUID()
	err := s.operatorAction(ctx, user, in.Body.Reason, securitylog.OperatorPersonUnlocked,
		securitylog.AccountUnlocked, nil, func(q *store.Queries) error {
			was, err := q.UserLockedAt(ctx, user)
			if err != nil {
				return err
			}
			if was == nil {
				return huma.Error404NotFound("Their account isn't locked.")
			}
			return q.SetUserLocked(ctx, store.SetUserLockedParams{UserID: user, Locked: false})
		})
	if err != nil {
		return nil, err
	}
	s.tellOfOperator(ctx, user, unlockedMessage)
	return nil, nil
}

// tellOfOperator emails every address of the person's what an operator did, once it's done: whether or not it goes,
// the change stands, and a miss is logged.
func (s *Service) tellOfOperator(ctx context.Context, user uuid.UUID,
	message func(l mail.Layout, email string, at time.Time) mail.Message) {
	emails, err := store.New(s.pool).UserEmails(ctx, user)
	if err != nil {
		slog.ErrorContext(ctx, "telling of an operator's action", "error", err.Error())
		return
	}
	now := time.Now()
	for _, e := range emails {
		s.tell(ctx, "telling of an operator's action", message(s.layout, e.Email, now))
	}
}

// signedOutMessage, lockedMessage and unlockedMessage are the emails saying an operator of the install signed the
// person out everywhere, locked their account, or unlocked it.
func signedOutMessage(l mail.Layout, email string, at time.Time) mail.Message {
	return l.Compose(email, "You were signed out of Harbinger everywhere", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("You were signed out everywhere"),
			mail.Paragraph("Support signed your Harbinger account out of every device and browser, to keep it safe."),
			mail.Details(mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("Sign in again to carry on. If you didn't ask for this and don't know why, reply to " +
				"support, and change your password once you're in."),
			mail.Button("Sign in", "/login"),
		},
		Reason: accountReason,
	})
}

func lockedMessage(l mail.Layout, email string, at time.Time) mail.Message {
	return l.Compose(email, "Your Harbinger account was locked", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your account was locked"),
			mail.Paragraph("Support locked your Harbinger account, to keep it safe: every session of yours has ended, " +
				"nothing signs in to it, and no token of yours works until it's unlocked."),
			mail.Details(mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("Contact support to unlock it."),
		},
		Reason: accountReason,
	})
}

func unlockedMessage(l mail.Layout, email string, at time.Time) mail.Message {
	return l.Compose(email, "Your Harbinger account was unlocked", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your account was unlocked"),
			mail.Paragraph("Support unlocked your Harbinger account: you can sign in again, and your tokens work again."),
			mail.Details(mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If you didn't ask for this, contact support."),
			mail.Button("Sign in", "/login"),
		},
		Reason: accountReason,
	})
}
