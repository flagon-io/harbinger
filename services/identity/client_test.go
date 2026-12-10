package identity_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/rpc"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
)

// The client proves sessions and tells people as the service does, in process and remotely behind the internal token:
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

	token := strings.Repeat("t", rpc.MinTokenLength)
	srv := httptest.NewServer(rpc.Guard(token, a.svc.Internal()))
	defer srv.Close()
	for name, c := range map[string]*identityclient.Client{
		"in process": identityclient.New(rpc.InProcess(a.svc.Internal())),
		"remote":     identityclient.New(rpc.Remote(srv.URL, token)),
	} {
		for email, s := range people {
			p, err := c.Authenticate(t.Context(), s.Token)
			if err != nil || p.User.String() != s.User.ID || p.Kind != credential.Session || p.SignedInAt.IsZero() {
				t.Errorf("%s: %s's session: %+v %v", name, email, p, err)
			}
		}
		if _, err := c.Authenticate(t.Context(), "hbs_unknown"); !errors.Is(err, auth.ErrNoCredential) {
			t.Errorf("%s: an unknown session: %v", name, err)
		}

		before := a.inbox.count(ada)
		m := identityclient.Message{User: uuid.MustParse(people[ada].User.ID),
			Category: identityclient.CategorySecurity, Subject: "An app was authorized",
			Text: "Acme Supply Assistant can now act as you."}
		if err := c.Tell(t.Context(), m); err != nil || a.inbox.count(ada) != before+1 ||
			a.inbox.last(t, ada).Subject != m.Subject {
			t.Errorf("%s: telling ada: %v", name, err)
		}
		if a.inbox.count(bob) != 1 { // the sign-in code alone
			t.Errorf("%s: bob got ada's message", name)
		}
		if err := c.Tell(t.Context(), identityclient.Message{User: uuid.NewV7(),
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
	if _, err := identityclient.New(rpc.Remote(srv.URL, "")).Authenticate(t.Context(), people[ada].Token); err == nil ||
		errors.Is(err, auth.ErrNoCredential) {
		t.Errorf("without the internal token: %v, want a failure to tell", err)
	}
}
