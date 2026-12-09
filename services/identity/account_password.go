package identity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

func (s *Service) registerPassword(api huma.API) {
	tags := []string{accountTag}
	noStore := httpapi.NoStore()
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "set-current-user-password", Security: auth.SessionOnly(),
		Method: http.MethodPut, Path: "/users/me/password", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Change your password",
		Description: "Sets your password, replacing the one you have, or giving you one if you sign in only by " +
			"codes (`has_password` on `GET /users/me` says which). With a password, `current_password` is needed, " +
			"and a wrong one is 422 on it; each try counts against your primary address's limit on passwords, 10 " +
			"in 15 minutes, right or wrong, as signing in does (429 past it, with Retry-After). The new password " +
			"follows the rule at sign-up: at least 15 characters, or 8 with a number and a lowercase letter, at " +
			"most 1024, and none known from a data breach (checked by " +
			"k-anonymity, failing open if that check can't answer in two seconds). It signs out every other " +
			"session of yours, keeping this one, revokes every personal access token of yours, and emails your " +
			"primary address that it changed. Only a session can do it, never a token.",
	}), s.setPassword)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "delete-current-user-password", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/users/me/password", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove your password",
		Description: "Removes your password: from now on you sign in by a code sent to one of your addresses, " +
			"which always works. Your sessions and tokens stay as they are, and your primary address is emailed " +
			"that it was removed. Without a password it's 204 all the same. Only a session can do it, never a " +
			"token.",
	}), s.deletePassword)
}

type setPasswordInput struct {
	Body struct {
		CurrentPassword string `json:"current_password,omitempty" required:"false" maxLength:"1024" doc:"Your password now: needed when you have one." example:"correct horse battery staple"`
		Password        string `json:"password" minLength:"8" maxLength:"1024" doc:"Your new password: at least 15 characters, or 8 with a number and a lowercase letter, and none known from a data breach." example:"plum kettle orbit lantern meadow"`
	}
}

func (s *Service) setPassword(ctx context.Context, in *setPasswordInput) (*struct{}, error) {
	p, ok := auth.PrincipalFrom(ctx)
	token, signedIn := auth.SessionTokenFrom(ctx)
	if !ok || !signedIn {
		return nil, errSignIn
	}
	if problem := passwordProblem(in.Body.Password); problem != "" {
		return nil, invalid(&huma.ErrorDetail{Location: "body.password", Message: problem})
	}
	q := store.New(s.pool)
	u, err := q.UserByID(ctx, p.User)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	if u.HasPassword {
		if in.Body.CurrentPassword == "" {
			return nil, invalid(&huma.ErrorDetail{Location: "body.current_password",
				Message: "is required: you have a password"})
		}
		if err := s.checkPassword(ctx, q, u.ID, u.Email, in.Body.CurrentPassword); err != nil {
			return nil, err
		}
	}
	// Failing open, as at sign-up: the rule still holds.
	breached, err := s.pwned.Breached(ctx, in.Body.Password)
	if err != nil {
		slog.WarnContext(ctx, "a new password went unchecked against known breaches", "error", err.Error())
	}
	if breached {
		return nil, invalid(&huma.ErrorDetail{Location: "body.password", Message: breachedProblem})
	}
	h, err := hashPassword(in.Body.Password)
	if err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// Revokes every token of theirs in the same statement (queries.sql).
		if err := q.SetPassword(ctx, store.SetPasswordParams{UserID: u.ID, Hash: h}); err != nil {
			return err
		}
		return q.DeleteOtherSessions(ctx, store.DeleteOtherSessionsParams{UserID: u.ID, TokenHash: hash(token)})
	})
	if err != nil {
		return nil, err
	}
	s.tell(ctx, "telling of a changed password", passwordChangedMessage(s.layout, u.Email, time.Now(), u.HasPassword))
	return nil, nil
}

// checkPassword checks a person's current password, counting the try against their address's limit on passwords
// (limits.go), as signing in does: wrong, it's 422 on current_password; past the limit, 429.
func (s *Service) checkPassword(ctx context.Context, q *store.Queries, user uuid.UUID, email, password string) error {
	if err := s.admitAddress(ctx, passwordsByAddress, email); err != nil {
		return err
	}
	current, err := q.PasswordHash(ctx, user)
	if err != nil {
		return err
	}
	ok, err := passwordMatches(current, password)
	if err != nil {
		return err
	}
	if !ok {
		return invalid(&huma.ErrorDetail{Location: "body.current_password", Message: "is wrong"})
	}
	return nil
}

func (s *Service) deletePassword(ctx context.Context, _ *struct{}) (*struct{}, error) {
	id, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	q := store.New(s.pool)
	u, err := q.UserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil || !u.HasPassword {
		return nil, err
	}
	if err := q.DeletePassword(ctx, id); err != nil {
		return nil, err
	}
	s.tell(ctx, "telling of a removed password", passwordRemovedMessage(s.layout, u.Email, time.Now()))
	return nil, nil
}

// tell sends a security email once what it tells of is done: whether or not it goes, the change stands, and a miss
// is logged, with what it was telling of.
func (s *Service) tell(ctx context.Context, what string, m mail.Message) {
	if err := s.mail.Send(ctx, m); err != nil {
		slog.ErrorContext(ctx, "sending a security email", "what", what, "error", err.Error())
	}
}

// when is a moment as security emails write it.
func when(t time.Time) string { return t.UTC().Format("Monday 2 January 2006 at 15:04 UTC") }

// passwordChangedMessage is the email saying a password was changed, or set for the first time.
func passwordChangedMessage(l mail.Layout, email string, at time.Time, changed bool) mail.Message {
	what, subject, heading := "changed", "Your Harbinger password was changed", "Your password was changed"
	if !changed {
		what, subject, heading = "set", "A password was set on your Harbinger account", "A password was set"
	}
	return l.Compose(email, subject, mail.Email{
		Blocks: []mail.Block{
			mail.Heading(heading),
			mail.Paragraph("The password for your Harbinger account was " + what + ". Every other session was " +
				"signed out, and every personal access token revoked."),
			mail.Details(mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If this was you, there's nothing more to do."),
			mail.Paragraph("If it wasn't you, someone else may be signed in as you: sign in with a code sent to " +
				"this address, change your password, and sign out everywhere else from your account's sessions."),
			mail.Button("Review your sessions", "/settings/sessions"),
		},
		Reason: accountReason,
	})
}

// passwordRemovedMessage is the email saying a password was removed.
func passwordRemovedMessage(l mail.Layout, email string, at time.Time) mail.Message {
	return l.Compose(email, "Your Harbinger password was removed", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your password was removed"),
			mail.Paragraph("The password for your Harbinger account was removed. You sign in with a code sent by " +
				"email now."),
			mail.Details(mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If this was you, there's nothing more to do."),
			mail.Paragraph("If it wasn't you, someone else may be signed in as you: sign in with a code sent to " +
				"this address, set a password, and sign out everywhere else from your account's sessions."),
			mail.Button("Review your sessions", "/settings/sessions"),
		},
		Reason: accountReason,
	})
}

// accountReason is the footer of an email about a change to a person's account, sent to its address.
const accountReason = "You got this email because it's about your Harbinger account."
