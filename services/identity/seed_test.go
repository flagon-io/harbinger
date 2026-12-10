package identity_test

import (
	"net/http"
	"sync"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
)

// seededAccounts are two accounts no other test or run uses (the test database is shared, so never seed.Accounts).
func seededAccounts() []seed.Account {
	return []seed.Account{
		{ID: typeid.UserID(uuid.NewV7()), Name: "Ada Seeded", Kind: "Workspace owner", Email: address("ada"),
			Password: "ada's seeded password"},
		{ID: typeid.UserID(uuid.NewV7()), Name: "Bob Seeded", Kind: "New", Email: address("bob"),
			Password: "bob's seeded password"},
	}
}

func (a *api) seed(mode seed.Mode, accounts []seed.Account) {
	a.t.Helper()
	if err := identity.New(a.pool, nil, identity.PwnedPasswords{}).Seed(a.t.Context(), mode, accounts); err != nil {
		a.t.Fatalf("seeding (%s): %v", mode, err)
	}
}

// Seeded, each account signs in with its published password, as the person written, at the address written alone,
// verified; and seeding only what's missing, again, changes nothing and signs nobody out.
func TestSeedMissingTwiceIsANoOp(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts := seededAccounts()
	a.seed(seed.Missing, accounts)
	tokens := map[string]string{}
	for _, acct := range accounts {
		rec, s := a.passwordSignIn(acct.Email, acct.Password)
		if rec.Code != http.StatusCreated || s.User.ID != acct.ID || s.User.Name == nil ||
			*s.User.Name != acct.Name || len(s.User.Emails) != 1 || s.User.Emails[0].Email != acct.Email ||
			!s.User.Emails[0].IsPrimary || s.User.Emails[0].VerifiedAt.IsZero() {
			t.Fatalf("signing in as %s: %d %s", acct.Name, rec.Code, rec.Body)
		}
		tokens[acct.Email] = s.Token
	}
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.users SET name = 'Renamed' WHERE id = $1`,
		accounts[0].ID); err != nil {
		t.Fatal(err)
	}

	a.seed(seed.Missing, accounts)
	for _, acct := range accounts {
		if rec := a.do(tokens[acct.Email], http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
			t.Errorf("%s after seeding what's missing again: %d, want still signed in", acct.Name, rec.Code)
		}
	}
	var name string
	if err := a.pool.QueryRow(t.Context(), `SELECT name FROM identity.users WHERE id = $1`, accounts[0].ID).
		Scan(&name); err != nil || name != "Renamed" {
		t.Errorf("a seeded account that exists: name %q (%v), want it left as it was", name, err)
	}
}

// Resetting puts each account back as written: a changed password and name restored, and every session ended, its
// own alone: another account's sessions stay.
func TestSeedResetRestoresAndSignsOut(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts := seededAccounts()
	ada, bob := accounts[0], accounts[1]
	a.seed(seed.Reset, accounts)
	_, adas := a.passwordSignIn(ada.Email, ada.Password)
	other := address("other")
	a.askCode(other)
	_, others := a.signIn(other, a.inbox.code(t, other))

	// Ada's password becomes Bob's, and her name changes, as if she'd changed both.
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.passwords SET hash = (SELECT hash FROM identity.passwords
		WHERE user_id = $2) WHERE user_id = $1`, ada.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(t.Context(), `UPDATE identity.users SET name = 'Renamed' WHERE id = $1`, ada.ID); err != nil {
		t.Fatal(err)
	}
	if rec, _ := a.passwordSignIn(ada.Email, bob.Password); rec.Code != http.StatusCreated {
		t.Fatalf("the changed password: %d", rec.Code)
	}

	a.seed(seed.Reset, accounts)
	if rec := a.do(adas.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("ada's session after a reset: %d, want 401", rec.Code)
	}
	if rec := a.do(others.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("another account's session after a reset: %d, want 200", rec.Code)
	}
	if rec, _ := a.passwordSignIn(ada.Email, bob.Password); rec.Code != http.StatusUnauthorized {
		t.Errorf("the changed password after a reset: %d, want 401", rec.Code)
	}
	rec, s := a.passwordSignIn(ada.Email, ada.Password)
	if rec.Code != http.StatusCreated || s.User.Name == nil || *s.User.Name != ada.Name {
		t.Errorf("the published password after a reset: %d %s", rec.Code, rec.Body)
	}
}

// Two seedings at once, as a deploy's and one by hand might be, take turns and both finish.
func TestSeedConcurrently(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	accounts := seededAccounts()
	svc := identity.New(a.pool, nil, identity.PwnedPasswords{})
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() {
			mode := seed.Reset
			if i%2 == 1 {
				mode = seed.Missing
			}
			errs[i] = svc.Seed(t.Context(), mode, accounts)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Errorf("seeding at once: %v", err)
		}
	}
	if rec, _ := a.passwordSignIn(accounts[0].Email, accounts[0].Password); rec.Code != http.StatusCreated {
		t.Errorf("after seeding at once: %d", rec.Code)
	}
}

// A password the API wouldn't take is refused before anything is written, and an address that's another account's is
// never taken from it.
func TestSeedRefuses(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	short := seededAccounts()[:1]
	short[0].Password = "too short"
	svc := identity.New(a.pool, nil, identity.PwnedPasswords{})
	if err := svc.Seed(t.Context(), seed.Reset, short); err == nil {
		t.Error("a short password: want an error")
	}
	taken := address("taken")
	a.askCode(taken)
	_, owner := a.signIn(taken, a.inbox.code(t, taken))
	thief := seededAccounts()[:1]
	thief[0].Email = taken
	if err := svc.Seed(t.Context(), seed.Reset, thief); err == nil {
		t.Error("another account's address: want an error")
	}
	if rec := a.do(owner.Token, http.MethodGet, "/users/me", ""); rec.Code != http.StatusOK {
		t.Errorf("the address's owner after a refused seeding: %d", rec.Code)
	}
}
