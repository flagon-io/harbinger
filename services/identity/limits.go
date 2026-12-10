package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// limit is a limit on one client network's requests (auth.ClientNetwork), or on those naming one address, whoever
// makes them: Limit a Window, in a burst of up to Limit, coming back one every Window/Limit (the generic cell rate
// algorithm). It's counted in Postgres (identity.client_limits), so every Machine running the API counts the same
// requests, and a deploy forgets nothing.
type limit struct {
	name   string
	limit  int
	window time.Duration
	// refusal is the 429's message, with %s for how long to wait: "Try again in %s."
	refusal string
}

var (
	// signInsByClient counts every try at POST /sessions, right or wrong: one client spraying passwords or codes
	// across many accounts, each under its own limit.
	signInsByClient = limit{name: "sign-in", limit: SignInsPerClient, window: ClientWindow,
		refusal: "Too many attempts to sign in from your network. Try again in %s."}
	// codesByClient counts every POST /sign-in-codes and /sign-ups together, each of which sends an email: one client
	// asking for codes to many addresses, each under its own limit.
	codesByClient = limit{name: "code", limit: CodesPerClient, window: ClientWindow,
		refusal: "Too many codes asked for from your network. Try again in %s."}
	// discoveriesByClient counts every POST /sso-discoveries: one client asking domain after domain which have single
	// sign-on. What it learns is a domain's, never an account's or a workspace's, but it's asked no faster than people
	// type.
	discoveriesByClient = limit{name: "sso-discovery", limit: SSODiscoveriesPerClient, window: ClientWindow,
		refusal: "Too many lookups from your network. Try again in %s."}
	// passwordsByAddress counts every password tried for one address, right or wrong, from anywhere, whether or not
	// the address has an account, so the answer never says whether it has: many clients guessing one account's
	// password. A code still signs in past it, so nobody can lock anyone out of their account by trying.
	passwordsByAddress = limit{name: "password", limit: PasswordsPerAddress, window: AddressWindow,
		refusal: "Too many passwords tried for this address. Try again in %s, or sign in with a code sent by email."}
	// verificationsByAddress counts every code sent to prove an address someone's added (emails.go), whoever adds
	// it: as many as a sign-in code's address may have, so adding an address can't be used to flood its inbox.
	verificationsByAddress = limit{name: "verification", limit: CodesPerWindow, window: CodeWindow,
		refusal: "Too many codes sent to this address. Try again in %s."}
)

// admit counts one request from the context's client against l, and refuses it past the limit: 429, with
// Retry-After saying when one more will be allowed.
func (s *Service) admit(ctx context.Context, l limit) error {
	addr, _ := auth.ClientIPFrom(ctx)
	return s.charge(ctx, l, auth.ClientNetwork(addr))
}

// admitAddress counts one request naming email against l, however it's cased, and refuses it past the limit as admit
// does.
func (s *Service) admitAddress(ctx context.Context, l limit, email string) error {
	return s.charge(ctx, l, strings.ToLower(strings.TrimSpace(email)))
}

// charge counts one request against l for what it counts (a client's network, an address), kept only as a hash
// with the limit's name.
func (s *Service) charge(ctx context.Context, l limit, counted string) error {
	key := hash(l.name + "\x00" + counted)
	interval := l.window.Seconds() / float64(l.limit)
	q := store.New(s.pool)
	_, err := q.ChargeClient(ctx, store.ChargeClientParams{Key: key, IntervalSeconds: interval,
		WindowSeconds: l.window.Seconds()})
	if !errors.Is(err, pgx.ErrNoRows) {
		return err // admitted, or a failure
	}
	wait, err := q.ClientRetryAfter(ctx, store.ClientRetryAfterParams{Key: key, IntervalSeconds: interval,
		WindowSeconds: l.window.Seconds()})
	if errors.Is(err, pgx.ErrNoRows) {
		wait, err = 1, nil // its row was just cleared: it may go again
	}
	if err != nil {
		return err
	}
	when := "a minute"
	if minutes := (wait + 59) / 60; minutes > 1 {
		when = fmt.Sprintf("%d minutes", minutes)
	}
	return huma.ErrorWithHeaders(huma.Error429TooManyRequests(fmt.Sprintf(l.refusal, when)),
		http.Header{"Retry-After": {strconv.Itoa(int(wait))}})
}
