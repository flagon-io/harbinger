package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// A person's account as a whole: everything it holds, downloaded at once, and deleting it. Both are the person's
// alone, by a session, never a token.
//
// The export is built when it's asked for and answered at once, as JSON: identity's part from its own tables, the
// workspaces' and apps' parts through their clients, and the person's security log. Nothing is kept to download
// later, so there's no copy of anyone's data waiting anywhere, and nothing to expire.
//
// Deleting the account takes the person out of every workspace (tenants), ends every app's access (apps), and then
// deletes everything identity holds of them: addresses, password, sessions, personal access tokens, avatars and
// notification settings. A workspace they're the only owner of, with other members, stops it before anything changes,
// so no workspace is left with members and no owner; one they're the only member of is deleted with it.

func (s *Service) registerAccount(api huma.API) {
	tags := []string{accountTag}
	noStore := httpapi.NoStore()
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "create-current-user-export", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/users/me/exports", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusOK,
		Summary:       "Export your account",
		Description: "Everything your account holds, as one JSON document, answered at once and kept nowhere: your " +
			"profile, every address (those waiting to be verified too), when your password was last set, your " +
			"live sessions, your personal access tokens (revoked ones too), your notification settings, your " +
			"workspaces and your role in each, the invitations waiting for you, every app you've given access, and " +
			"your security log. Never a secret: no session's or token's value, no password, no code. What's in a " +
			"workspace is the workspace's, not your account's. It's written to your security log. Only a session " +
			"can do it, never a token.",
	}), s.exportAccount)
	huma.Register(api, huma.Operation{
		OperationID: "get-current-user-deletion-check", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/users/me/deletion-checks", Tags: tags,
		Middlewares: noStore,
		Summary:     "Check what deleting your account would do",
		Description: "What deleting your account would do to each of your workspaces, and whether anything stops " +
			"it (`ready`). A workspace you're the only owner of, with other members, stops it (`blocks`): make " +
			"another member an owner, or delete the workspace, first. One you're the only member of is deleted " +
			"with your account (`deleted`), unless it has a legal hold in force, which keeps it and stops the " +
			"deletion too (`held`) until the hold is released; you leave any other (`left`). Nothing changes. Only " +
			"a session can ask.",
	}, s.checkDeletion)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "delete-current-user", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/users/me", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete your account",
		Description: "Deletes your account, with your primary address typed out in `confirm` (422 if it isn't, " +
			"however it's cased). While you're the only owner of a workspace with other members, it's 409, naming " +
			"them, and nothing changes: `GET /users/me/deletion-checks` lists them. Otherwise you leave every " +
			"workspace, those you're the only member of are deleted (as deleting a workspace does), the invitations " +
			"to your account go, every app you've given access loses it, and your addresses, password, sessions, " +
			"personal access tokens, avatar and notification settings are deleted at once: this session ends with " +
			"them. Your primary address is emailed that it's done. Your security log keeps the record that it " +
			"was, holding no personal data, and no one can read it any more. It can't be undone. Only a session " +
			"can do it, never a token.",
	}), s.deleteAccount)
}

// AccountExport is everything a person's account holds.
type AccountExport struct {
	ExportedAt           time.Time               `json:"exported_at" doc:"When it was made, in UTC." example:"2026-12-09T09:30:00Z"`
	User                 User                    `json:"user" doc:"You, and every address of yours, those waiting to be verified included."`
	PasswordSetAt        *time.Time              `json:"password_set_at" nullable:"true" doc:"When your password was last set, in UTC, or null: you have none." example:"2026-12-08T09:30:00Z"`
	Sessions             []Session               `json:"sessions" nullable:"false" doc:"Your live sessions, the newest first. Never a token."`
	PersonalAccessTokens []ExportedToken         `json:"personal_access_tokens" nullable:"false" doc:"Every personal access token you've made, revoked ones included, the newest first. Never a token."`
	NotificationSettings NotificationSettings    `json:"notification_settings" doc:"Where, and which, notifications reach you."`
	Workspaces           []ExportedWorkspace     `json:"workspaces" nullable:"false" doc:"The workspaces you belong to, and your role in each."`
	Invitations          []ExportedInvitation    `json:"invitations" nullable:"false" doc:"The invitations waiting for you, expired ones included."`
	Authorizations       []ExportedAuthorization `json:"authorizations" nullable:"false" doc:"Every app you've given access to your account, revoked ones included."`
	SecurityLog          []ExportedEvent         `json:"security_log" nullable:"false" doc:"Your security log, the oldest first."`
}

// ExportedToken is a personal access token, as an export shows it: never the token.
type ExportedToken struct {
	PersonalAccessToken
	RevokedAt *time.Time `json:"revoked_at" nullable:"true" doc:"When it was revoked, in UTC, or null: it wasn't." example:"2026-12-09T09:30:00Z"`
}

// ExportedWorkspace is a workspace a person belongs to.
type ExportedWorkspace struct {
	ID       typeid.WorkspaceID `json:"id" doc:"The workspace's ID."`
	Slug     string             `json:"slug" doc:"Its slug: its address." example:"acme"`
	Name     string             `json:"name" doc:"Its name." example:"Acme Supply"`
	Role     string             `json:"role" enum:"owner,admin,member" doc:"Your role in it." example:"owner"`
	JoinedAt time.Time          `json:"joined_at" doc:"When you joined it, in UTC." example:"2026-12-08T09:30:00Z"`
}

// ExportedInvitation is an invitation waiting for a person.
type ExportedInvitation struct {
	ID            typeid.InvitationID `json:"id" doc:"The invitation's ID."`
	WorkspaceID   typeid.WorkspaceID  `json:"workspace_id" doc:"The workspace's ID."`
	WorkspaceName string              `json:"workspace_name" doc:"The workspace's name." example:"Acme Supply"`
	Role          string              `json:"role" enum:"owner,admin,member" doc:"The role you'd have." example:"member"`
	Email         *string             `json:"email" nullable:"true" doc:"The address it was sent to, or null: it's to your account." example:"ada@example.com"`
	InvitedBy     typeid.UserID       `json:"invited_by" doc:"Who invited you, by their user ID."`
	CreatedAt     time.Time           `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	ExpiresAt     time.Time           `json:"expires_at" doc:"When it stops working, in UTC." example:"2026-12-15T09:30:00Z"`
}

// ExportedAuthorization is an app a person gave access to their account.
type ExportedAuthorization struct {
	ID            typeid.AuthorizationID `json:"id" doc:"The grant's ID."`
	App           string                 `json:"app" doc:"The app's name." example:"Acme Supply assistant"`
	Scopes        []string               `json:"scopes" nullable:"false" doc:"What it may do." example:"[\"user:read\",\"workspaces:read\"]"`
	WorkspaceMode string                 `json:"workspace_mode" enum:"all,selected" doc:"Whether it reaches all your workspaces, or those selected." example:"selected"`
	Workspaces    []typeid.WorkspaceID   `json:"workspaces" nullable:"false" doc:"The workspaces it reaches, by ID, when they're selected."`
	CreatedAt     time.Time              `json:"created_at" doc:"When you first gave it, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt     time.Time              `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
	LastUsedAt    *time.Time             `json:"last_used_at" nullable:"true" doc:"When the app last used it, in UTC, or null: never." example:"2026-12-08T10:45:00Z"`
	RevokedAt     *time.Time             `json:"revoked_at" nullable:"true" doc:"When it was revoked, in UTC, or null: it wasn't." example:"2026-12-09T09:30:00Z"`
}

// ExportedEvent is one entry of a person's security log.
type ExportedEvent struct {
	ID          typeid.SecurityEventID `json:"id" doc:"The entry's ID."`
	Action      string                 `json:"action" doc:"What happened." example:"oauth.authorization.created"`
	ActorUserID *typeid.UserID         `json:"actor_user_id" nullable:"true" doc:"Who did it, by user ID, or null: no person."`
	ActorAppID  *typeid.AppID          `json:"actor_app_id" nullable:"true" doc:"The app that did it, or null: none."`
	Subjects    map[string]string      `json:"subjects" doc:"What it was done to, by name, each an ID." example:"{\"authorization_id\":\"grant_01kc54x3swfmn9p7jcbnq7z2my\"}"`
	RequestID   string                 `json:"request_id" doc:"The ID of the request that did it, when there was one." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a91"`
	CreatedAt   time.Time              `json:"created_at" doc:"When, in UTC." example:"2026-12-08T09:30:00Z"`
}

type exportOutput struct {
	ContentDisposition string `header:"Content-Disposition" doc:"An attachment, named for the day: harbinger-account-<date>.json." example:"attachment; filename=\"harbinger-account-2026-12-09.json\""`
	Body               AccountExport
}

// AccountDeletion is what deleting a person's account would do.
type AccountDeletion struct {
	Ready      bool                `json:"ready" doc:"Whether it can be deleted now: no workspace stops it." example:"false"`
	Workspaces []DeletionWorkspace `json:"workspaces" nullable:"false" doc:"Each of your workspaces, and what deleting your account does to it."`
}

// DeletionWorkspace is one of a person's workspaces, and what deleting their account does to it.
type DeletionWorkspace struct {
	ID      typeid.WorkspaceID `json:"id" doc:"The workspace's ID."`
	Slug    string             `json:"slug" doc:"Its slug: its address." example:"acme"`
	Name    string             `json:"name" doc:"Its name." example:"Acme Supply"`
	Role    string             `json:"role" enum:"owner,admin,member" doc:"Your role in it." example:"owner"`
	Members int64              `json:"members" doc:"How many members it has, you included." example:"3"`
	Outcome string             `json:"outcome" enum:"blocks,held,deleted,left" doc:"What happens to it: blocks, you're its only owner and it has other members, so it stops the deletion until you make another member an owner or delete it; held, you're its only member and it has a legal hold in force, so it stops the deletion until the hold is released; deleted, you're its only member, and it goes with your account; left, you leave it." example:"blocks"`
}

type deletionOutput struct{ Body AccountDeletion }

type deleteAccountInput struct {
	Confirm string `query:"confirm" required:"true" maxLength:"254" doc:"Your primary address, typed out: what it takes to delete your account." example:"ada@example.com"`
}

func (s *Service) exportAccount(ctx context.Context, _ *struct{}) (*exportOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	if s.workspaces == nil {
		return nil, errNoWorkspaces
	}
	if s.apps == nil {
		return nil, errNoApps
	}
	now := time.Now().UTC()
	out := AccountExport{ExportedAt: now}
	q := store.New(s.pool)
	var err error
	if out.User, err = s.user(ctx, q, user); errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	} else if err != nil {
		return nil, err
	}
	if out.User.Emails, err = addresses(ctx, q, user); err != nil {
		return nil, err
	}
	if set, err := q.PasswordChangedAt(ctx, user); err == nil {
		set = set.UTC()
		out.PasswordSetAt = &set
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	sessions, err := q.ExportSessions(ctx, store.ExportSessionsParams{UserID: user,
		IdleSince: time.Now().Add(-SessionIdle)})
	if err != nil {
		return nil, err
	}
	current, _ := auth.PrincipalFrom(ctx)
	out.Sessions = make([]Session, 0, len(sessions))
	for _, r := range sessions {
		out.Sessions = append(out.Sessions, Session{ID: typeid.SessionID(r.ID), Method: r.Method,
			IsCurrent: r.ID == current.CredentialID, CreatedAt: r.CreatedAt.UTC(), LastSeenAt: r.LastSeenAt.UTC(),
			ExpiresAt: r.ExpiresAt.UTC()})
	}
	tokens, err := q.ExportPersonalAccessTokens(ctx, user)
	if err != nil {
		return nil, err
	}
	out.PersonalAccessTokens = make([]ExportedToken, 0, len(tokens))
	for _, t := range tokens {
		out.PersonalAccessTokens = append(out.PersonalAccessTokens, ExportedToken{
			PersonalAccessToken: toToken(store.IdentityPersonalAccessToken{ID: t.ID, Name: t.Name,
				TokenHint: t.TokenHint, Scopes: t.Scopes, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt,
				LastUsedAt: t.LastUsedAt}),
			RevokedAt: utc(t.RevokedAt)})
	}
	settings, err := s.notificationSettings(ctx, user)
	if err != nil {
		return nil, err
	}
	out.NotificationSettings = settings.Body
	if err := s.exportWorkspaces(ctx, user, &out); err != nil {
		return nil, err
	}
	if err := s.exportAuthorizations(ctx, user, &out); err != nil {
		return nil, err
	}
	if err := securitylog.ForUser(ctx, s.pool, user, securitylog.Event{Action: securitylog.AccountExported,
		User: user}); err != nil {
		return nil, err
	}
	// Read last, so it holds the export's own entry.
	entries, err := securitylog.UserExport(ctx, s.pool, user)
	if err != nil {
		return nil, err
	}
	out.SecurityLog = make([]ExportedEvent, 0, len(entries))
	for _, e := range entries {
		out.SecurityLog = append(out.SecurityLog, ExportedEvent{ID: typeid.SecurityEventID(e.ID), Action: e.Action,
			ActorUserID: (*typeid.UserID)(e.ActorUserID), ActorAppID: (*typeid.AppID)(e.ActorAppID), Subjects: securitylog.SubjectIDs(e.Subjects),
			RequestID: e.RequestID, CreatedAt: e.CreatedAt})
	}
	return &exportOutput{Body: out,
		ContentDisposition: `attachment; filename="harbinger-account-` + now.Format(time.DateOnly) + `.json"`}, nil
}

// exportWorkspaces fills in what tenants holds of user, asked through its client.
func (s *Service) exportWorkspaces(ctx context.Context, user uuid.UUID, out *AccountExport) error {
	e, err := s.workspaces.Export(ctx, user)
	if err != nil {
		return err
	}
	out.Workspaces = make([]ExportedWorkspace, 0, len(e.Memberships))
	for _, m := range e.Memberships {
		out.Workspaces = append(out.Workspaces, ExportedWorkspace{ID: m.Workspace, Slug: m.Slug,
			Name: m.Name, Role: m.Role, JoinedAt: m.JoinedAt.UTC()})
	}
	out.Invitations = make([]ExportedInvitation, 0, len(e.Invitations))
	for _, i := range e.Invitations {
		out.Invitations = append(out.Invitations, ExportedInvitation{ID: i.ID,
			WorkspaceID: i.Workspace, WorkspaceName: i.WorkspaceName, Role: i.Role, Email: i.Email,
			InvitedBy: i.InvitedBy, CreatedAt: i.CreatedAt.UTC(), ExpiresAt: i.ExpiresAt.UTC()})
	}
	return nil
}

// exportAuthorizations fills in what apps holds of user, asked through its client.
func (s *Service) exportAuthorizations(ctx context.Context, user uuid.UUID, out *AccountExport) error {
	grants, err := s.apps.Export(ctx, user)
	if err != nil {
		return err
	}
	out.Authorizations = make([]ExportedAuthorization, 0, len(grants))
	for _, g := range grants {
		out.Authorizations = append(out.Authorizations, ExportedAuthorization{ID: g.ID, App: g.App,
			Scopes: g.Scopes, WorkspaceMode: g.WorkspaceMode, Workspaces: g.Workspaces, CreatedAt: g.CreatedAt.UTC(),
			UpdatedAt: g.UpdatedAt.UTC(), LastUsedAt: utc(g.LastUsedAt), RevokedAt: utc(g.RevokedAt)})
	}
	return nil
}

func (s *Service) checkDeletion(ctx context.Context, _ *struct{}) (*deletionOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	if s.workspaces == nil {
		return nil, errNoWorkspaces
	}
	plan, err := s.workspaces.ClosurePlan(ctx, user)
	if err != nil {
		return nil, err
	}
	return &deletionOutput{Body: toDeletion(plan)}, nil
}

// toDeletion is tenants' plan for an account's deletion, as the API shows it.
func toDeletion(plan tenantsclient.ClosurePlan) AccountDeletion {
	out := AccountDeletion{Ready: !plan.Blocked(), Workspaces: make([]DeletionWorkspace, 0, len(plan.Workspaces))}
	for _, w := range plan.Workspaces {
		out.Workspaces = append(out.Workspaces, DeletionWorkspace{ID: w.Workspace, Slug: w.Slug, Name: w.Name,
			Role: w.Role, Members: w.Members, Outcome: w.Outcome})
	}
	return out
}

func (s *Service) deleteAccount(ctx context.Context, in *deleteAccountInput) (*struct{}, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	if s.workspaces == nil {
		return nil, errNoWorkspaces
	}
	if s.apps == nil {
		return nil, errNoApps
	}
	u, err := store.New(s.pool).UserByID(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(in.Confirm), u.Email) {
		return nil, invalid(&huma.ErrorDetail{Location: "confirm",
			Message: "isn't your primary address: type it out to delete your account"})
	}
	// The workspaces first: one that stops it stops everything, before anything changes.
	if err := s.workspaces.Close(ctx, user); errors.Is(err, tenantsclient.ErrClosureBlocked) {
		return nil, s.blocked(ctx, user)
	} else if err != nil {
		return nil, err
	}
	if err := s.apps.Close(ctx, user); err != nil {
		return nil, err
	}
	var files []string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockUser(ctx, user); err != nil {
			return err
		}
		if err := q.DeleteAddressCodes(ctx, user); err != nil {
			return err
		}
		var err error
		if files, err = q.UserAvatarKeys(ctx, user); err != nil {
			return err
		}
		if _, err := q.DeleteUser(ctx, user); err != nil {
			return err
		}
		// Their log outlives them, unread, until it's past its time (retention.go).
		if err := scheduleForgetLog(ctx, tx, user, time.Now()); err != nil {
			return err
		}
		return securitylog.ForUser(ctx, tx, user, securitylog.Event{Action: securitylog.AccountDeleted, User: user})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn // deleted meanwhile, by another request
	}
	if err != nil {
		return nil, err
	}
	s.tell(ctx, "telling of a deleted account", accountDeletedMessage(s.layout, u.Email, time.Now()))
	if s.avatars != nil {
		s.deleteFiles(ctx, files...)
	}
	return nil, nil
}

// blocked is the 409 refusing a deletion, naming each workspace that stops it.
func (s *Service) blocked(ctx context.Context, user uuid.UUID) error {
	plan, err := s.workspaces.ClosurePlan(ctx, user)
	if err != nil {
		return err
	}
	var details []error
	var names, held []string
	for _, w := range plan.Workspaces {
		switch w.Outcome {
		case tenantsclient.OutcomeBlocks:
			names = append(names, w.Name)
			details = append(details, &huma.ErrorDetail{Location: "workspaces." + w.Slug,
				Message: "you're its only owner, and it has other members: make another member an owner, or " +
					"delete it, first"})
		case tenantsclient.OutcomeHeld:
			held = append(held, w.Name)
			details = append(details, &huma.ErrorDetail{Location: "workspaces." + w.Slug,
				Message: "it has a legal hold in force, which keeps it: release the hold first"})
		}
	}
	switch {
	case len(names) == 0 && len(held) == 0: // it changed meanwhile: nothing stops it now
		return huma.Error409Conflict("A workspace of yours changed while your account was being deleted. Try again.")
	case len(names) == 0:
		return huma.Error409Conflict(strings.Join(held, ", ")+" has a legal hold in force, which keeps it: "+
			"release the hold before you delete your account.", details...)
	}
	return huma.Error409Conflict("You're the only owner of "+strings.Join(names, ", ")+", with other members in it. "+
		"Make another member an owner, or delete it, before you delete your account.", details...)
}

// accountDeletedMessage is the email saying an account was deleted, to the address that was its primary.
func accountDeletedMessage(l mail.Layout, email string, at time.Time) mail.Message {
	return l.Compose(email, "Your Harbinger account was deleted", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your account was deleted"),
			mail.Paragraph("Your Harbinger account, and everything it held, was deleted. You've left every " +
				"workspace you were in, and those you were the only member of were deleted with it."),
			mail.Details(mail.Row{Label: "Address", Value: email}, mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("It can't be undone. To use Harbinger again, sign up: it starts a new account."),
			mail.Note("If you didn't delete it, someone else was able to sign in as you. This address is free: " +
				"signing up with it makes a new account that's yours alone."),
		},
		Reason: "You got this email because it's about your Harbinger account.",
	})
}
