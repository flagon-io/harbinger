package identity_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/rpc/rpctest"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
)

// A message is accepted once per idempotency key: a sender delivering the same message again (its outbox's at least
// once) emails the person once, and another key is another email.
func TestMessagesAreAcceptedOncePerKey(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := address("ada")
	a.askCode(ada)
	_, s := a.signIn(ada, a.inbox.code(t, ada))
	c := identityclient.New(rpc.InProcess("identity", a.svc.Internal(), servicetoken.Ephemeral()))
	m := identityclient.Message{User: typeid.UserID(s.User.ID.UUID()), Category: identityclient.CategorySecurity,
		Subject: "An app was authorized", Text: "Acme Supply Assistant can now act as you."}
	before := a.inbox.count(ada)
	key := uuid.NewV7().String()
	for range 3 {
		if err := c.Tell(rpc.WithIdempotencyKey(t.Context(), key), m); err != nil {
			t.Fatal(err)
		}
	}
	a.svc.Outbox().Wait()
	if got := a.inbox.count(ada) - before; got != 1 {
		t.Errorf("the same key three times sent %d, want 1", got)
	}
	if err := c.Tell(rpc.WithIdempotencyKey(t.Context(), uuid.NewV7().String()), m); err != nil {
		t.Fatal(err)
	}
	a.svc.Outbox().Wait()
	if got := a.inbox.count(ada) - before; got != 2 {
		t.Errorf("another key: %d sent in all, want 2", got)
	}
}

// The client proves sessions and tells people as the service does, in process and remotely behind its service token:
// each of two people's sessions proves them alone, and a message to one reaches their primary address alone.
func TestClient(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := address("ada"), address("bob")
	people := map[string]session{}
	for _, email := range []string{ada, bob} {
		a.askCode(email)
		rec, s := a.signIn(email, a.inbox.code(t, email))
		if rec.Code != http.StatusCreated {
			t.Fatalf("signing in %s: %d %s", email, rec.Code, rec.Body)
		}
		people[email] = s
	}

	keys := servicetoken.Ephemeral()
	srv := rpctest.Server(t, keys.Verifier, map[string]http.Handler{"identity": a.svc.Internal()})
	for name, c := range map[string]*identityclient.Client{
		"in process": identityclient.New(rpc.InProcess("identity", a.svc.Internal(), keys)),
		"remote":     identityclient.New(rpc.Remote("identity", srv.URL, keys.Signer)),
	} {
		for email, s := range people {
			p, err := c.Authenticate(t.Context(), s.Token)
			if err != nil || p.User != s.User.ID.UUID() || p.Kind != credential.Session || p.SignedInAt.IsZero() {
				t.Errorf("%s: %s's session: %+v %v", name, email, p, err)
			}
		}
		if _, err := c.Authenticate(t.Context(), "hbs_unknown"); !errors.Is(err, auth.ErrNoCredential) {
			t.Errorf("%s: an unknown session: %v", name, err)
		}
		for email, s := range people {
			if id, err := c.PersonByEmail(t.Context(), strings.ToUpper(email)); err != nil || typeid.UserID(id) != s.User.ID {
				t.Errorf("%s: whose %s is: %v %v, want %s, however it's cased", name, email, id, err, s.User.ID)
			}
		}
		if _, err := c.PersonByEmail(t.Context(), address("nobody")); !errors.Is(err, identityclient.ErrNoPerson) {
			t.Errorf("%s: whose an address nobody has is: %v, want ErrNoPerson", name, err)
		}

		before := a.inbox.count(ada)
		m := identityclient.Message{User: typeid.UserID(people[ada].User.ID.UUID()),
			Category: identityclient.CategorySecurity, Subject: "An app was authorized",
			Text: "Acme Supply Assistant can now act as you."}
		err := c.Tell(t.Context(), m)
		a.svc.Outbox().Wait() // accepted, then sent: what was sent is read at once
		if err != nil || a.inbox.count(ada) != before+1 ||
			a.inbox.last(t, ada).Subject != m.Subject {
			t.Errorf("%s: telling ada: %v", name, err)
		}
		if a.inbox.count(bob) != 1 { // the sign-in code alone
			t.Errorf("%s: bob got ada's message", name)
		}
		if err := c.Tell(t.Context(), identityclient.Message{User: typeid.UserID(uuid.NewV7()),
			Category: identityclient.CategorySecurity, Subject: "s", Text: "t"}); !errors.Is(err,
			identityclient.ErrNoPerson) {
			t.Errorf("%s: telling no one: %v", name, err)
		}
		uncategorized := m
		uncategorized.Category = "newsletters"
		if err := c.Tell(t.Context(), uncategorized); err == nil || a.inbox.count(ada) != before+1 {
			t.Errorf("%s: a category identity doesn't know: %v, want refused and nothing sent", name, err)
		}
	}
	if _, err := identityclient.New(rpc.Remote("identity", srv.URL, nil)).Authenticate(t.Context(), people[ada].Token); err == nil ||
		errors.Is(err, auth.ErrNoCredential) {
		t.Errorf("without a service token: %v, want a failure to tell", err)
	}
}
