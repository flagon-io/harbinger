package identity

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// CodeResendInterval is how long after a code to prove an address another may be sent to it.
const CodeResendInterval = time.Minute

func (s *Service) registerEmailVerification(api huma.API) {
	tags := []string{accountTag}
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "create-current-user-email-verification", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/users/me/emails/{emailId}/verifications", Tags: tags,
		Middlewares: noStore,
		Summary:     "Verify an address",
		Description: "Verifies one of your addresses with the six-digit code emailed to it: from then on it signs " +
			"you in, and can be your primary. A code works for ten minutes and five tries; past either, or wrong, " +
			"it's 422 on `code`: ask for a new one (`POST /users/me/emails/{emailId}/verification-codes`). " +
			"Answers with the address, `verified_at` set; one already verified answers the same, so a retry is " +
			"safe without an `Idempotency-Key`. Another person's address, or none, is 404. Only a session can do " +
			"it, never a token.",
	}, s.verifyEmail)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-current-user-email-verification-code", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/users/me/emails/{emailId}/verification-codes", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusAccepted,
		Summary:       "Send a new verification code",
		Description: "Emails a new six-digit code to one of your addresses waiting to be verified; the code sent " +
			"before stops working. One a minute at most (429 sooner, with Retry-After), and within the limits on " +
			"adding an address: 5 codes to an address in 15 minutes, and 10 from one network. An address " +
			"another account has verified answers the same and is sent nothing. A verified address, another " +
			"person's, or none, is 404. Send an `Idempotency-Key` to retry safely. Only a session can do it, " +
			"never a token.",
	}), s.resendVerificationCode)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "update-current-user-email", Security: auth.SessionOnly(),
		Method: http.MethodPatch, Path: "/users/me/emails/{emailId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "Make an address your primary",
		Description: "Makes a verified address of yours your primary, where your account's own mail goes, as a " +
			"JSON merge patch (`{\"is_primary\": true}`); the one before becomes an ordinary address. A new primary " +
			"revokes every personal access token of yours, and the address that was primary is emailed that it " +
			"changed. `is_primary` can only be set true: make another address primary instead. An address not yet " +
			"verified is 409; another person's, or none, 404. Only a session can do it, never a token.",
	}), s.updateEmail)
}

var errNoEmail = huma.Error404NotFound("There's no such address of yours.")

type verifyEmailInput struct {
	EmailID string `path:"emailId" doc:"The address's ID." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
	Body    struct {
		Code string `json:"code" pattern:"^[0-9]{6}$" patternDescription:"six digits" doc:"The six-digit code from the email." example:"428913"`
	}
}

type emailOutput struct {
	Body Email
}

type updateEmailInput struct {
	EmailID string `path:"emailId" doc:"The address's ID." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
	Body    struct {
		IsPrimary httpapi.Patch[bool] `json:"is_primary" required:"false" doc:"true makes it your primary." example:"true"`
	} `contentType:"application/merge-patch+json"`
}

var errWrongVerification = invalid(&huma.ErrorDetail{Location: "body.code",
	Message: "is wrong or has expired: ask for a new one"})

func (s *Service) verifyEmail(ctx context.Context, in *verifyEmailInput) (*emailOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	id, err := uuid.Parse(in.EmailID)
	if err != nil {
		return nil, errNoEmail
	}
	var out Email
	wrong := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		w, err := q.LockUnverifiedEmail(ctx, store.LockUnverifiedEmailParams{ID: id, UserID: user})
		if errors.Is(err, pgx.ErrNoRows) {
			return verifiedAlready(ctx, q, id, user, &out)
		}
		if err != nil {
			return err
		}
		if w.Attempts >= CodeAttempts || !w.CodeExpiresAt.After(time.Now()) {
			wrong = true
			return nil
		}
		if subtle.ConstantTimeCompare(w.CodeHash, codeHash(w.Email, in.Body.Code)) != 1 {
			wrong = true // the attempt is counted, and kept: this transaction commits
			return q.CountVerificationAttempt(ctx, w.ID)
		}
		// Another account's address is never verified here, whatever the code (createEmail sends it none): it's
		// answered as a wrong one.
		if _, err := q.UserIDByEmail(ctx, w.Email); !errors.Is(err, pgx.ErrNoRows) {
			if err != nil {
				return err
			}
			wrong = true
			return q.CountVerificationAttempt(ctx, w.ID)
		}
		e, err := q.AddVerifiedEmail(ctx, store.AddVerifiedEmailParams{ID: w.ID, UserID: user, Email: w.Email})
		if err != nil {
			return err
		}
		out = toEmail(e)
		// This wait, and anyone else's on the address: it's this person's now.
		return q.DeleteUnverifiedEmailsByAddress(ctx, w.Email)
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "emails_email_key" {
		return nil, errWrongVerification // proven by someone else at the same moment
	}
	if err != nil {
		return nil, err
	}
	if wrong {
		return nil, errWrongVerification
	}
	return &emailOutput{Body: out}, nil
}

// verifiedAlready reads one of a person's verified addresses into out, for a verification asked of one that's
// already proven: answered as if it had just been. Not theirs, or none, is errNoEmail.
func verifiedAlready(ctx context.Context, q *store.Queries, id, user uuid.UUID, out *Email) error {
	e, err := q.UserEmail(ctx, store.UserEmailParams{ID: id, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoEmail
	}
	if err != nil {
		return err
	}
	*out = toEmail(e)
	return nil
}

func (s *Service) resendVerificationCode(ctx context.Context, in *emailInput) (*messageOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	id, err := uuid.Parse(in.EmailID)
	if err != nil {
		return nil, errNoEmail
	}
	code, err := newCode()
	if err != nil {
		return nil, err
	}
	var email string
	taken := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		w, err := q.LockUnverifiedEmail(ctx, store.LockUnverifiedEmailParams{ID: id, UserID: user})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoEmail
		}
		if err != nil {
			return err
		}
		if wait := CodeResendInterval - time.Since(w.CodeSentAt); wait > 0 {
			return huma.ErrorWithHeaders(huma.Error429TooManyRequests(
				"A code was sent to this address in the last minute. Try again in a minute."),
				http.Header{"Retry-After": {strconv.Itoa(int((wait + time.Second - 1) / time.Second))}})
		}
		if err := s.admit(ctx, codesByClient); err != nil {
			return err
		}
		if err := s.admitAddress(ctx, verificationsByAddress, w.Email); err != nil {
			return err
		}
		_, err = q.UserIDByEmail(ctx, w.Email)
		switch {
		case err == nil:
			taken = true // another's: renewed alike, and sent nothing
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		email = w.Email
		return q.RenewVerificationCode(ctx, store.RenewVerificationCodeParams{ID: w.ID,
			CodeHash: codeHash(w.Email, code), CodeExpiresAt: time.Now().Add(CodeLifetime)})
	})
	if err != nil {
		return nil, err
	}
	if !taken {
		if err := s.mail.Send(ctx, verificationMessage(s.layout, email, code)); err != nil {
			return nil, fmt.Errorf("sending a verification code: %w", err)
		}
	}
	out := &messageOutput{}
	out.Body.Message = "Check your email for a code."
	return out, nil
}

func (s *Service) updateEmail(ctx context.Context, in *updateEmailInput) (*emailOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	if p := in.Body.IsPrimary; p.Sent && (p.Null || !p.Value) {
		return nil, invalid(&huma.ErrorDetail{Location: "body.is_primary",
			Message: "can only be true: make another address primary instead"})
	}
	id, err := uuid.Parse(in.EmailID)
	if err != nil {
		return nil, errNoEmail
	}
	var out store.IdentityEmail
	var before string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockUserEmails(ctx, user.String()); err != nil {
			return err
		}
		e, err := q.UserEmail(ctx, store.UserEmailParams{ID: id, UserID: user})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := q.LockUnverifiedEmail(ctx, store.LockUnverifiedEmailParams{ID: id, UserID: user}); err == nil {
				return huma.Error409Conflict("That address isn't verified yet. Verify it first.")
			}
			return errNoEmail
		}
		if err != nil {
			return err
		}
		out = e
		if !in.Body.IsPrimary.Set() || e.IsPrimary {
			return nil // nothing to change
		}
		// The old primary first: one primary each (emails_primary_key).
		if before, err = q.UnsetPrimaryEmail(ctx, user); err != nil {
			return err
		}
		if out, err = q.SetPrimaryEmail(ctx, store.SetPrimaryEmailParams{ID: id, UserID: user}); err != nil {
			return err
		}
		// A token was made under the old primary's watch: whoever changes it because someone else got in mustn't
		// leave that someone one.
		return q.RevokeUserTokens(ctx, user)
	})
	if err != nil {
		return nil, err
	}
	if before != "" {
		s.tell(ctx, "telling of a new primary address", primaryChangedMessage(s.layout, before, out.Email, time.Now()))
	}
	return &emailOutput{Body: toEmail(out)}, nil
}

// primaryChangedMessage is the email to the address that was primary, saying another is now.
func primaryChangedMessage(l mail.Layout, before, after string, at time.Time) mail.Message {
	return l.Compose(before, "Your Harbinger account's primary address was changed", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your primary address was changed"),
			mail.Paragraph("Your Harbinger account's primary address was changed from this one to " + after + ". " +
				"Your account's mail goes there now, and every personal access token was revoked."),
			mail.Details(mail.Row{Label: "New primary address", Value: after}, mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If this was you, there's nothing more to do."),
			mail.Paragraph("If it wasn't you, someone else may be signed in as you: sign in with a code sent to " +
				"this address, make it primary again, change your password, and sign out everywhere else."),
			mail.Button("Sign in", "/login"),
		},
		Reason: accountReason,
	})
}
