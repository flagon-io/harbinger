package identity

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// EmailsPerUser is how many addresses a person may have, proven or waiting to be.
const EmailsPerUser = 10

func (s *Service) registerEmails(api huma.API) {
	tags := []string{accountTag}
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "list-current-user-emails", Security: auth.User(scope.UserRead),
		Method: http.MethodGet, Path: "/users/me/emails", Tags: tags,
		Middlewares: noStore,
		Summary:     "List your addresses",
		Description: "Every address of yours, the primary first, then the rest in the order you added them, those " +
			"waiting to be verified included (`verified_at` null): until it's verified, an address neither signs " +
			"you in nor gets your mail. A page at a time: `limit` of them (25 unless it says, 100 at most), and, " +
			"when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listEmails)
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-current-user-email", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/users/me/emails", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusCreated,
		Summary:       "Add an address",
		Description: "Adds an address, waiting to be verified, and emails it a six-digit code that verifies it " +
			"(`POST /users/me/emails/{emailId}/verifications`), working for ten minutes and five tries. Your " +
			"primary address is emailed that it was added. You may have at most 10 addresses, verified or not " +
			"(422 past that: remove one first); one already yours is 422. An address may be sent at most 5 codes " +
			"in 15 minutes, and one network may ask for at most 10, here, at /sign-in-codes and at /sign-ups " +
			"together (429 past either, with Retry-After). An address another account has verified answers " +
			"exactly as any other, so nobody learns whose it is, but no code is sent: its owner is emailed that " +
			"someone tried to add it, and it can never be verified here. Send an `Idempotency-Key` to retry " +
			"safely. Only a session can do it, never a token.",
	})), s.createEmail)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "delete-current-user-email", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/users/me/emails/{emailId}", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove an address",
		Description: "Removes one of your addresses, verified or not: it no longer signs you in. Your primary " +
			"address can't be removed (409: make another primary first). It's idempotent: an address already " +
			"removed, or never there, is 204 too, and another person's is left alone, the answer the same. Only a " +
			"session can do it, never a token.",
	}), s.deleteEmail)
}

type emailInput struct {
	EmailID string `path:"emailId" doc:"The address's ID." example:"019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
}

type listEmailsInput struct {
	httpapi.Page
}

type emailsOutput struct {
	Link string  `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Email `nullable:"false"`
}

type createEmailInput struct {
	Body struct {
		Email string `json:"email" format:"email" maxLength:"254" doc:"The address to add, and to send its code to." example:"ada@work.example.com"`
	}
}

type createdEmailOutput struct {
	Location string `header:"Location" doc:"The address's path." example:"/users/me/emails/019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"`
	Body     Email
}

func toUnverifiedEmail(e store.IdentityUnverifiedEmail) Email {
	return Email{ID: e.ID.String(), Email: e.Email}
}

// addresses is every address of a person's, proven or waiting, in the list's order: the primary first, then by ID
// (when each was added).
func addresses(ctx context.Context, q *store.Queries, user uuid.UUID) ([]Email, error) {
	verified, err := q.UserEmails(ctx, user)
	if err != nil {
		return nil, err
	}
	waiting, err := q.UserUnverifiedEmails(ctx, user)
	if err != nil {
		return nil, err
	}
	all := make([]Email, 0, len(verified)+len(waiting))
	for _, e := range verified {
		all = append(all, toEmail(e))
	}
	for _, e := range waiting {
		all = append(all, toUnverifiedEmail(e))
	}
	slices.SortFunc(all, func(a, b Email) int { return cmp.Compare(emailKey(a), emailKey(b)) })
	return all, nil
}

// emailKey is an address's place in the list, as its cursor holds it: the primary first, then by ID, whose text
// sorts as a UUIDv7 does, by when it was made.
func emailKey(e Email) string {
	if e.IsPrimary {
		return "0:" + e.ID
	}
	return "1:" + e.ID
}

// listEmails is a paginated list (httpapi.Page) of at most EmailsPerUser addresses, read whole and paged here: the
// next page starts after the last address's key.
func (s *Service) listEmails(ctx context.Context, in *listEmailsInput) (*emailsOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	all, err := addresses(ctx, store.New(s.pool), user)
	if err != nil {
		return nil, err
	}
	var rows []Email
	for _, e := range all {
		if (!ok || emailKey(e) > after) && len(rows) < int(in.Fetch()) {
			rows = append(rows, e)
		}
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(e Email) any { return emailKey(e) })
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []Email{}
	}
	return &emailsOutput{Link: link, Body: rows}, nil
}

func (s *Service) createEmail(ctx context.Context, in *createEmailInput) (*createdEmailOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	email := strings.TrimSpace(in.Body.Email)
	if err := s.admit(ctx, codesByClient); err != nil {
		return nil, err
	}
	if err := s.admitAddress(ctx, verificationsByAddress, email); err != nil {
		return nil, err
	}
	code, err := newCode()
	if err != nil {
		return nil, err
	}
	var added store.IdentityUnverifiedEmail
	var primary string
	var problem error
	taken := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// One of a person's requests at a time, from the count to the new address: otherwise two at once would both
		// count under the limit, and both add one.
		if err := q.LockUserEmails(ctx, user.String()); err != nil {
			return err
		}
		n, err := q.UserAddressCount(ctx, user)
		if err != nil {
			return err
		}
		if n >= EmailsPerUser {
			problem = huma.Error422UnprocessableEntity(fmt.Sprintf("You have %d addresses, the most anyone may "+
				"have. Remove one to add another.", EmailsPerUser))
			return problem // rolls the key's claim back with it: a retry, after removing one, runs afresh
		}
		owner, err := q.UserIDByEmail(ctx, email)
		switch {
		case err == nil && owner == user:
			problem = invalid(&huma.ErrorDetail{Location: "body.email", Message: "is already one of your addresses"})
			return problem
		case err == nil:
			taken = true // another's: answered as any other, and never sent a code (createEmail's doc)
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		u, err := q.UserByID(ctx, user)
		if err != nil {
			return err
		}
		primary = u.Email
		added, err = q.CreateUnverifiedEmail(ctx, store.CreateUnverifiedEmailParams{UserID: user, Email: email,
			CodeHash: codeHash(email, code), CodeExpiresAt: time.Now().Add(CodeLifetime)})
		if errors.Is(err, pgx.ErrNoRows) {
			problem = invalid(&huma.ErrorDetail{Location: "body.email", Message: "is already one of your addresses"})
			return problem
		}
		return err
	})
	if problem != nil {
		return nil, problem
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	// Sent once the address is kept, outside the transaction: the provider's time never holds the lock.
	if taken {
		s.tell(ctx, "telling of a taken address", addressTakenMessage(s.layout, email))
	} else if err := s.mail.Send(ctx, verificationMessage(s.layout, email, code)); err != nil {
		return nil, fmt.Errorf("sending a verification code: %w", err)
	}
	s.tell(ctx, "telling of an added address", addressAddedMessage(s.layout, primary, email, added.CreatedAt))
	return &createdEmailOutput{Location: "/users/me/emails/" + added.ID.String(), Body: toUnverifiedEmail(added)}, nil
}

// deleteEmail removes one of the caller's addresses, never their primary. Idempotent: one already removed, never
// there, or another person's (left alone) is 204 all the same.
func (s *Service) deleteEmail(ctx context.Context, in *emailInput) (*struct{}, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	id, err := uuid.Parse(in.EmailID)
	if err != nil {
		return nil, nil //nolint:nilerr // not an ID: no address of theirs to delete, so 204 all the same
	}
	q := store.New(s.pool)
	e, err := q.UserEmail(ctx, store.UserEmailParams{ID: id, UserID: user})
	switch {
	case err == nil && e.IsPrimary:
		return nil, huma.Error409Conflict("Your primary address can't be removed. Make another address primary " +
			"first.")
	case err == nil:
		return nil, q.DeleteUserEmail(ctx, store.DeleteUserEmailParams{ID: id, UserID: user})
	case errors.Is(err, pgx.ErrNoRows):
		return nil, q.DeleteUnverifiedEmail(ctx, store.DeleteUnverifiedEmailParams{ID: id, UserID: user})
	}
	return nil, err
}

// verificationMessage is the email carrying the code that proves an address someone's added.
func verificationMessage(l mail.Layout, email, code string) mail.Message {
	return l.Compose(email, "Your Harbinger code: "+code, mail.Email{
		Preheader: "It works for the next 10 minutes.",
		Blocks: []mail.Block{
			mail.Heading("Verify your address"),
			mail.Paragraph("Your code to add this address to your Harbinger account is:"),
			mail.Code(code),
			mail.Paragraph("It works for the next 10 minutes."),
			mail.Note("If you didn't ask for it, you can ignore this email: the address isn't added to anyone's " +
				"account without it, and nobody can use it without seeing it."),
		},
		Reason: "You got this email because someone asked to add this address to a Harbinger account.",
	})
}

// addressTakenMessage is the email to an address someone tried to add to their account while it's another's: it
// says nothing of who tried.
func addressTakenMessage(l mail.Layout, email string) mail.Message {
	return l.Compose(email, "Someone tried to add your address to a Harbinger account", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Someone tried to add your address"),
			mail.Paragraph("Someone signed in to Harbinger tried to add this address to their account. It's already " +
				"your account's, so it wasn't added, and nothing about your account changed."),
			mail.Paragraph("If this was you, you may have more than one account: sign in with this address to use " +
				"the one it belongs to."),
			mail.Button("Sign in", "/login"),
			mail.Note("If it wasn't you, there's nothing to do."),
		},
		Reason: "You got this email because this address belongs to a Harbinger account.",
	})
}

// addressAddedMessage is the email to a person's primary address saying another was added.
func addressAddedMessage(l mail.Layout, primary, added string, at time.Time) mail.Message {
	return l.Compose(primary, "An address was added to your Harbinger account", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("An address was added"),
			mail.Paragraph("The address " + added + " was added to your Harbinger account. Once it's verified, it " +
				"signs you in too."),
			mail.Details(mail.Row{Label: "Address", Value: added}, mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If this was you, there's nothing more to do."),
			mail.Paragraph("If it wasn't you, remove it from your account's addresses, change your password, and " +
				"sign out everywhere else: someone else may be signed in as you."),
			mail.Button("Review your addresses", "/settings/emails"),
		},
		Reason: accountReason,
	})
}
