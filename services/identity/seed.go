package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// Seed implements seed.Seeder: identity's share of the seeded accounts, each a person with their name, one verified
// address (their primary) and their password. It writes them directly, as an account that had signed up would be:
// the password isn't checked against known breaches, which is for passwords people choose, but it's held to the same
// rule as every other.
//
// seed.Missing makes a person who doesn't exist yet and leaves one who does as they are, signed in. seed.Reset puts
// each back as written: their name, their address alone (any they'd added gone), their password (which revokes every
// personal access token of theirs, as setting any password does), with every session ended, every code sent to them
// forgotten, and no wrong passwords counted against their address.
//
// A sample person (seed.Account.Sample) has no password, and their address is on example.com, where mail reaches
// nobody: they're never signed in as, only seen in their workspace.
//
// Each person is seeded in a transaction of their own, holding their lock, so two seedings at once take turns.
func (s *Service) Seed(ctx context.Context, mode seed.Mode, accounts []seed.Account) error {
	for _, a := range accounts {
		if a.Sample != (a.Password == "") {
			return fmt.Errorf("seeding %s: a sample person has no password, and everyone else one", a.Email)
		}
		if problem := passwordProblem(a.Password); !a.Sample && problem != "" {
			return fmt.Errorf("seeding %s: the password %s", a.Email, problem)
		}
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return seedAccount(ctx, tx, mode, a) }); err != nil {
			return fmt.Errorf("seeding %s: %w", a.Email, err)
		}
	}
	return nil
}

func seedAccount(ctx context.Context, tx pgx.Tx, mode seed.Mode, a seed.Account) error {
	q := store.New(tx)
	if err := q.LockSeededUser(ctx, a.ID.String()); err != nil {
		return err
	}
	if mode == seed.Missing {
		exists, err := q.UserExists(ctx, a.ID.UUID())
		if err != nil || exists {
			return err // there already: left as it is
		}
	}
	if err := q.PutSeededUser(ctx, store.PutSeededUserParams{ID: a.ID.UUID(), Name: &a.Name}); err != nil {
		return err
	}
	if err := q.DeleteUserEmails(ctx, a.ID.UUID()); err != nil {
		return err
	}
	if err := q.DeleteUserUnverifiedEmails(ctx, a.ID.UUID()); err != nil {
		return err
	}
	err := q.AddEmail(ctx, store.AddEmailParams{UserID: a.ID.UUID(), Email: a.Email, IsPrimary: true})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "emails_email_key" {
		return errors.New("the address is another account's")
	}
	if err != nil {
		return err
	}
	if a.Sample {
		if err := q.DeletePassword(ctx, a.ID.UUID()); err != nil {
			return err
		}
	} else {
		h, err := hashPassword(a.Password)
		if err != nil {
			return err
		}
		if err := q.SetPassword(ctx, store.SetPasswordParams{UserID: a.ID.UUID(), Hash: h}); err != nil {
			return err
		}
	}
	if err := q.DeleteUserSessions(ctx, a.ID.UUID()); err != nil {
		return err
	}
	if err := q.DeleteSignInCodes(ctx, a.Email); err != nil {
		return err
	}
	// The passwords tried for the address (limits.go): a seeded account someone locked out signs in again.
	return q.DeleteClientLimit(ctx, hash(passwordsByAddress.name+"\x00"+strings.ToLower(a.Email)))
}
