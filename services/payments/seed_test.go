package payments_test

import (
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/payments"
)

// The demo's payment account is the test provider, connected as an owner would, its webhook secret made and never
// shown, and passing its test. Seeding again, in either mode, leaves it; one disconnected since stays so. Where the
// test provider isn't offered, nothing is seeded. Another workspace sees none of it.
func TestSeeder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	w := seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"}
	if err := payments.New(nil).Seeder(w, seed.DemoPaymentAccount).Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatalf("without the test provider: %v", err)
	}
	sd := h.svc.Seeder(w, seed.DemoPaymentAccount)
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	path := "/payment-accounts/" + seed.DemoPaymentAccount.String()
	rec := h.do(ws, http.MethodGet, path, "")
	h.want(rec, http.StatusOK)
	if acct := decode[payments.Account](t, rec); acct.Provider != "test" || !acct.WebhookSecret {
		t.Fatalf("account: %+v", acct)
	}
	rec = h.do(ws, http.MethodPost, path+"/tests", "")
	h.want(rec, http.StatusOK)
	if test := decode[payments.Test](t, rec); !test.Passed {
		t.Errorf("the seeded account's test: %+v", test)
	}
	h.want(h.do(other, http.MethodGet, path, ""), http.StatusNotFound)

	h.want(h.do(ws, http.MethodDelete, path, ""), http.StatusNoContent)
	if err := sd.Seed(t.Context(), seed.Reset, nil); err != nil {
		t.Fatal(err)
	}
	if got := decode[[]payments.Account](t, h.do(ws, http.MethodGet, "/payment-accounts", "")); len(got) != 0 {
		t.Errorf("a disconnected account came back: %+v", got)
	}
}
