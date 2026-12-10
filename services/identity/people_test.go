package identity_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/rpc/rpctest"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
)

// Another service asks identity for people through its client, in process and remotely behind its service token:
// the people it names, by ID, leaving out an ID that's nobody's; and a person's verified addresses alone, lowercased,
// never one still waiting for its code.
func TestTheClientFindsPeople(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bea := a.person("Ada"), a.person("bea")
	if rec, _ := a.addEmail(ada.Token, address("ada-waiting"), nil); rec.Code != http.StatusCreated {
		t.Fatalf("adding an address: %d %s", rec.Code, rec.Body)
	}
	adaID, beaID, nobody := uuid.MustParse(ada.User.ID), uuid.MustParse(bea.User.ID), uuid.NewV7()

	keys := servicetoken.Ephemeral()
	srv := rpctest.Server(t, keys.Verifier, map[string]http.Handler{"identity": a.svc.Internal()})
	for name, c := range map[string]*identityclient.Client{
		"in process": identityclient.New(rpc.InProcess("identity", a.svc.Internal(), keys)),
		"remote":     identityclient.New(rpc.Remote("identity", srv.URL, keys.Signer)),
	} {
		people, err := c.People(t.Context(), []uuid.UUID{adaID, beaID, nobody})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(people) != 2 || people[adaID].Email != ada.User.Email || people[beaID].Email != bea.User.Email {
			t.Errorf("%s: people: %+v, want Ada and bea", name, people)
		}
		if _, ok := people[nobody]; ok {
			t.Errorf("%s: an ID that's nobody's was answered", name)
		}
		if none, err := c.People(t.Context(), nil); err != nil || len(none) != 0 {
			t.Errorf("%s: no IDs: %v %v, want none", name, none, err)
		}

		emails, err := c.VerifiedEmails(t.Context(), adaID)
		if err != nil || !slices.Equal(emails, []string{strings.ToLower(ada.User.Email)}) {
			t.Errorf("%s: Ada's verified addresses: %v %v, want her primary alone, lowercased", name, emails, err)
		}
		if emails, err := c.VerifiedEmails(t.Context(), nobody); err != nil || len(emails) != 0 {
			t.Errorf("%s: nobody's addresses: %v %v, want none", name, emails, err)
		}
	}
	if _, err := identityclient.New(rpc.Remote("identity", srv.URL, nil)).People(t.Context(), []uuid.UUID{adaID}); err == nil {
		t.Error("without a service token: no failure")
	}

	// The endpoints are never the API's: the public router doesn't have them.
	if rec := a.do(ada.Token, http.MethodPost, "/people", `{"user_ids":[]}`); rec.Code != http.StatusNotFound &&
		rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("the public API's /people: %d, want 404", rec.Code)
	}
}
