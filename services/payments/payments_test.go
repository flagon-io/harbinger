package payments_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/payments"
	paymentsclient "github.com/flagon-io/harbinger/services/payments/client"
)

// customers stands in for the customers service, keeping each workspace's apart.
type customers struct {
	mu  sync.Mutex
	all map[uuid.UUID]map[uuid.UUID]customersclient.Customer
}

func (c *customers) Lookup(_ context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]customersclient.Customer,
	error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[uuid.UUID]customersclient.Customer{}
	for _, id := range ids {
		if cu, ok := c.all[ws][id]; ok {
			out[id] = cu
		}
	}
	return out, nil
}

func (c *customers) add(ws uuid.UUID) typeid.CustomerID {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := typeid.CustomerID(uuid.NewV7())
	if c.all[ws] == nil {
		c.all[ws] = map[uuid.UUID]customersclient.Customer{}
	}
	c.all[ws][id.UUID()] = customersclient.Customer{ID: id, Kind: "person", Name: "Avery Example", Currency: "USD"}
	return id
}

type harness struct {
	t      *testing.T
	mux    *http.ServeMux
	svc    *payments.Service
	client *paymentsclient.Client
	people *customers
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	svc := payments.New(nil)
	pool := databasetest.Open(t, append([]migrate.Source{{Schema: payments.Name, FS: svc.Migrations()}},
		svc.Components()...)...)
	h := &harness{t: t, mux: http.NewServeMux(),
		people: &customers{all: map[uuid.UUID]map[uuid.UUID]customersclient.Customer{}}}
	h.svc = payments.New(pool).WithTestProvider(true).WithCustomers(h.people).
		WithPublicURL("https://api.example.test")
	h.svc.Register(httpapi.New(h.mux, "", config.Sites{}))
	h.client = paymentsclient.New(rpc.InProcess("payments", h.svc.Internal(), servicetoken.Ephemeral()))
	return h
}

func (h *harness) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	full := path
	if tenant != uuid.Nil() {
		full = "/workspaces/" + typeid.WorkspaceID(tenant).String() + path
	}
	req := httptest.NewRequest(method, full, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	if tenant != uuid.Nil() {
		req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

func (h *harness) want(rec *httptest.ResponseRecorder, status int) {
	h.t.Helper()
	if rec.Code != status {
		h.t.Fatalf("got %d, want %d: %s", rec.Code, status, rec.Body)
	}
}

const secret = "whsec_test_secret_for_payments"

// workspace is a workspace with the test provider connected, and a customer with the test method named on file.
type workspace struct {
	tenant   uuid.UUID
	account  typeid.PaymentAccountID
	customer typeid.CustomerID
	method   payments.PaymentMethod
}

func (h *harness) workspace(method string) workspace {
	h.t.Helper()
	w := workspace{tenant: databasetest.NewTenant(), account: typeid.PaymentAccountID(uuid.NewV7())}
	rec := h.do(w.tenant, http.MethodPost, "/payment-accounts", `{"id":"`+w.account.String()+
		`","provider":"test","webhook_secret":"`+secret+`"}`)
	h.want(rec, http.StatusCreated)
	w.customer = h.people.add(w.tenant)
	w.method = h.addMethod(w, method, false)
	return w
}

func (h *harness) addMethod(w workspace, method string, makeDefault bool) payments.PaymentMethod {
	h.t.Helper()
	def := "false"
	if makeDefault {
		def = "true"
	}
	rec := h.do(w.tenant, http.MethodPost, "/customer-payment-setups", `{"customer_id":"`+w.customer.String()+
		`","make_default":`+def+`}`)
	h.want(rec, http.StatusCreated)
	setup := decode[payments.PaymentSetup](h.t, rec)
	if len(setup.TestMethods) == 0 || setup.ClientSecret == "" {
		h.t.Fatalf("a test setup: %+v", setup)
	}
	rec = h.do(w.tenant, http.MethodPost, "/customer-payment-methods", `{"payment_setup_id":"`+setup.ID.String()+
		`","test_method":"`+method+`"}`)
	h.want(rec, http.StatusCreated)
	return decode[payments.PaymentMethod](h.t, rec)
}

func usd(n int64) money.Amount { return money.Amount{Amount: n, Currency: "USD"} }

func (h *harness) charge(w workspace, key string, amount int64, method *typeid.PaymentMethodID) paymentsclient.Payment {
	h.t.Helper()
	p, err := h.client.Charge(tenancy.WithTenant(h.t.Context(), w.tenant), paymentsclient.ChargeRequest{
		Customer: w.customer, Method: method, Amount: usd(amount), Key: key, Description: "A test",
		Reference: "ref-" + key})
	if err != nil {
		h.t.Fatalf("charging: %v", err)
	}
	return p
}

func TestAccountsKeepWorkspacesApart(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a := h.workspace("visa")
	b := databasetest.NewTenant()

	rec := h.do(a.tenant, http.MethodGet, "/payment-accounts/"+a.account.String(), "")
	h.want(rec, http.StatusOK)
	acct := decode[payments.Account](t, rec)
	if acct.Provider != "test" || !acct.WebhookSecret || acct.WebhookURL !=
		"https://api.example.test/payment-events/"+a.account.String() {
		t.Fatalf("account: %+v", acct)
	}
	if strings.Contains(rec.Body.String(), secret) {
		t.Fatal("the webhook's secret is shown")
	}
	// Another workspace's account is 404, and its list is empty.
	h.want(h.do(b, http.MethodGet, "/payment-accounts/"+a.account.String(), ""), http.StatusNotFound)
	if got := decode[[]payments.Account](t, h.do(b, http.MethodGet, "/payment-accounts", "")); len(got) != 0 {
		t.Fatalf("workspace b sees %d accounts", len(got))
	}
	// One account a workspace.
	h.want(h.do(a.tenant, http.MethodPost, "/payment-accounts", `{"provider":"test"}`), http.StatusConflict)
	// Live keys are refused before Stripe is asked.
	rec = h.do(b, http.MethodPost, "/payment-accounts", `{"provider":"stripe","secret_key":"sk_live_x",`+
		`"publishable_key":"pk_live_x"}`)
	h.want(rec, http.StatusUnprocessableEntity)
	// The same create again answers the same account.
	h.want(h.do(a.tenant, http.MethodPost, "/payment-accounts", `{"id":"`+a.account.String()+`","provider":"test"}`),
		http.StatusOK)

	rec = h.do(a.tenant, http.MethodPost, "/payment-accounts/"+a.account.String()+"/tests", "")
	h.want(rec, http.StatusOK)
	if test := decode[payments.Test](t, rec); !test.Passed || len(test.Steps) != 4 {
		t.Fatalf("test: %+v", test)
	}
	h.want(h.do(b, http.MethodPost, "/payment-accounts/"+a.account.String()+"/tests", ""), http.StatusNotFound)
	h.want(h.do(b, http.MethodDelete, "/payment-accounts/"+a.account.String(), ""), http.StatusNoContent)
	h.want(h.do(a.tenant, http.MethodGet, "/payment-accounts/"+a.account.String(), ""), http.StatusOK)
}

func TestMethodsOnFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a, b := h.workspace("visa"), h.workspace("visa")
	if !a.method.IsDefault || a.method.Label != "Visa ending 4242" {
		t.Fatalf("a customer's first method is their default: %+v", a.method)
	}
	// A setup for another workspace's customer is 404.
	h.want(h.do(b.tenant, http.MethodPost, "/customer-payment-setups", `{"customer_id":"`+a.customer.String()+`"}`),
		http.StatusNotFound)
	h.want(h.do(b.tenant, http.MethodGet, "/customer-payment-methods/"+a.method.ID.String(), ""),
		http.StatusNotFound)

	second := h.addMethod(a, "bank", true)
	if !second.IsDefault || second.Kind != "bank" {
		t.Fatalf("made default: %+v", second)
	}
	rec := h.do(a.tenant, http.MethodGet, "/customer-payment-methods?customer_id="+a.customer.String(), "")
	h.want(rec, http.StatusOK)
	list := decode[[]payments.PaymentMethod](t, rec)
	if len(list) != 2 || list[0].IsDefault || !list[1].IsDefault {
		t.Fatalf("methods: %+v", list)
	}
	// Back to the card, refused once it moved on.
	h.want(h.do(a.tenant, http.MethodPatch, "/customer-payment-methods/"+a.method.ID.String(), `{"is_default":true}`,
		"If-Match", `"1"`), http.StatusPreconditionFailed)
	rec = h.do(a.tenant, http.MethodPatch, "/customer-payment-methods/"+a.method.ID.String(), `{"is_default":true}`)
	h.want(rec, http.StatusOK)
	h.want(h.do(a.tenant, http.MethodDelete, "/customer-payment-methods/"+second.ID.String(), ""),
		http.StatusNoContent)
	h.want(h.do(a.tenant, http.MethodDelete, "/customer-payment-methods/"+second.ID.String(), ""),
		http.StatusNoContent)
	// The feed shows a change once every transaction older than it has ended, other tests' included: wait for it.
	var changes []payments.MethodChange
	gone := false
	for deadline := time.Now().Add(30 * time.Second); !gone && time.Now().Before(deadline); {
		rec = h.do(a.tenant, http.MethodGet, "/customer-payment-methods/changes", "")
		h.want(rec, http.StatusOK)
		changes = decode[[]payments.MethodChange](t, rec)
		for _, c := range changes {
			gone = gone || c.ID == second.ID && c.DeletedAt != nil
		}
		if !gone {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if !gone {
		t.Fatalf("no tombstone in %+v", changes)
	}
}

func TestChargesAreIdempotent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a, b := h.workspace("visa"), h.workspace("visa")
	first := h.charge(a, "invoice-1:1", 12500, nil)
	again := h.charge(a, "invoice-1:1", 12500, nil)
	if first.Status != paymentsclient.StatusSucceeded || first.ID != again.ID {
		t.Fatalf("the same key twice: %+v then %+v", first, again)
	}
	// The same key in another workspace is that workspace's own.
	if other := h.charge(b, "invoice-1:1", 12500, nil); other.ID == first.ID {
		t.Fatal("a key crossed workspaces")
	}
	// The same key for another amount is refused.
	_, err := h.client.Charge(tenancy.WithTenant(t.Context(), a.tenant), paymentsclient.ChargeRequest{
		Customer: a.customer, Amount: usd(1), Key: "invoice-1:1"})
	if err == nil {
		t.Fatal("a key reused for another amount was taken")
	}
	// Another workspace's payment isn't found.
	found, err := h.client.Payments(tenancy.WithTenant(t.Context(), b.tenant), []typeid.PaymentID{first.ID})
	if err != nil || len(found) != 0 {
		t.Fatalf("workspace b found %v, %v", found, err)
	}
	// Through the API, by Idempotency-Key.
	body := `{"customer_id":"` + a.customer.String() + `","amount":{"amount":500,"currency":"USD"}}`
	one := h.do(a.tenant, http.MethodPost, "/payments", body, "Idempotency-Key", "k-1")
	h.want(one, http.StatusCreated)
	two := h.do(a.tenant, http.MethodPost, "/payments", body, "Idempotency-Key", "k-1")
	if decode[payments.Payment](t, one).ID != decode[payments.Payment](t, two).ID {
		t.Fatal("the same Idempotency-Key took two payments")
	}
	rec := h.do(a.tenant, http.MethodGet, "/payments?customer_id="+a.customer.String(), "")
	if list := decode[[]payments.Payment](t, rec); len(list) != 2 {
		t.Fatalf("listed %d payments", len(list))
	}
	h.want(h.do(b.tenant, http.MethodGet, "/payments/"+first.ID.String(), ""), http.StatusNotFound)
	// No method on file: 422; none named of theirs: 422.
	other := h.people.add(a.tenant)
	_, err = h.client.Charge(tenancy.WithTenant(t.Context(), a.tenant), paymentsclient.ChargeRequest{
		Customer: other, Amount: usd(1), Key: "x"})
	if !errors.Is(err, paymentsclient.ErrNoMethod) {
		t.Fatalf("no method: %v", err)
	}
	_, err = h.client.Charge(tenancy.WithTenant(t.Context(), b.tenant), paymentsclient.ChargeRequest{
		Customer: b.customer, Method: &a.method.ID, Amount: usd(1), Key: "y"})
	if !errors.Is(err, paymentsclient.ErrNoMethod) {
		t.Fatalf("another workspace's method: %v", err)
	}
	none := databasetest.NewTenant()
	_, err = h.client.Charge(tenancy.WithTenant(t.Context(), none), paymentsclient.ChargeRequest{
		Customer: typeid.CustomerID(uuid.NewV7()), Amount: usd(1), Key: "z"})
	if !errors.Is(err, paymentsclient.ErrNoProvider) {
		t.Fatalf("no provider: %v", err)
	}
}

func TestDeclines(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, c := range []struct{ method, code, decline string }{
		{"visa_insufficient_funds", "insufficient_funds", paymentsclient.DeclineSoft},
		{"visa_expired", "expired_card", paymentsclient.DeclineHard},
	} {
		w := h.workspace(c.method)
		p := h.charge(w, "k", 100, nil)
		if p.Status != paymentsclient.StatusFailed || p.FailureCode != c.code || p.Decline != c.decline {
			t.Errorf("%s: %+v", c.method, p)
		}
	}
}

func TestBankDebitsSettleByCheckAndEvents(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	w := h.workspace("bank")
	p := h.charge(w, "k-bank", 9900, nil)
	if p.Status != paymentsclient.StatusProcessing || p.MethodKind != "bank" {
		t.Fatalf("a bank debit: %+v", p)
	}
	// The provider's event settles it, once.
	ref := payments.RefOfTestPayment(p.ID.UUID(), "bank")
	send := func(id, kind, code, sig string) *httptest.ResponseRecorder {
		payload, header, err := payments.SignTestEvent(secret, id, payments.EventKind(kind), ref, code, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if sig != "" {
			header = sig
		}
		return h.do(uuid.Nil(), http.MethodPost, "/payment-events/"+w.account.String(), string(payload),
			"Harbinger-Test-Signature", header)
	}
	h.want(send("evt_1", "payment_failed", "account_closed", "t=1,v1=00"), http.StatusBadRequest)
	h.want(send("evt_1", "payment_succeeded", "", ""), http.StatusNoContent)
	h.want(send("evt_1", "payment_succeeded", "", ""), http.StatusNoContent) // replayed: nothing more
	// Out of order, a failure after success moves nothing.
	h.want(send("evt_2", "payment_failed", "account_closed", ""), http.StatusNoContent)
	found, err := h.client.Payments(tenancy.WithTenant(t.Context(), w.tenant), []typeid.PaymentID{p.ID})
	if err != nil || found[p.ID].Status != paymentsclient.StatusSucceeded {
		t.Fatalf("after its events: %+v, %v", found, err)
	}
	// Signed with another secret, or sent to an account that isn't there: 400.
	payload, header, _ := payments.SignTestEvent("whsec_other", "evt_3", payments.EventPaymentSucceeded, ref, "",
		time.Now())
	h.want(h.do(uuid.Nil(), http.MethodPost, "/payment-events/"+w.account.String(), string(payload),
		"Harbinger-Test-Signature", header), http.StatusBadRequest)
	h.want(h.do(uuid.Nil(), http.MethodPost, "/payment-events/"+typeid.PaymentAccountID(uuid.NewV7()).String(),
		string(payload), "Harbinger-Test-Signature", header), http.StatusBadRequest)

	// A returned debit is settled by the check job asking.
	returned := h.addMethod(w, "bank_returned", false)
	p = h.charge(w, "k-returned", 9900, &returned.ID)
	if err := h.svc.Check(t.Context(), w.tenant, p.ID.UUID(), 1); err != nil {
		t.Fatal(err)
	}
	found, _ = h.client.Payments(tenancy.WithTenant(t.Context(), w.tenant), []typeid.PaymentID{p.ID})
	if got := found[p.ID]; got.Status != paymentsclient.StatusFailed || got.Decline != paymentsclient.DeclineHard {
		t.Fatalf("returned: %+v", got)
	}
}

func TestRefunds(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	w, other := h.workspace("visa"), h.workspace("visa")
	p := h.charge(w, "k", 10000, nil)
	path := "/payments/" + p.ID.String() + "/refunds"
	h.want(h.do(w.tenant, http.MethodPost, path, `{"amount":4000,"reason":"Part"}`), http.StatusCreated)
	h.want(h.do(w.tenant, http.MethodPost, path, `{"amount":7000}`), http.StatusUnprocessableEntity)
	h.want(h.do(other.tenant, http.MethodPost, path, `{"amount":1}`), http.StatusNotFound)
	h.want(h.do(w.tenant, http.MethodPost, path, `{}`), http.StatusCreated)
	got := decode[payments.Payment](t, h.do(w.tenant, http.MethodGet, "/payments/"+p.ID.String(), ""))
	if got.AmountRefunded.Amount != 10000 || len(got.Refunds) != 2 {
		t.Fatalf("refunded: %+v", got)
	}
}

func TestStripeAmounts(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in       money.Amount
		amount   int64
		currency string
		err      bool
	}{
		{money.Amount{Amount: 12500, Currency: "USD"}, 12500, "usd", false},
		{money.Amount{Amount: 500, Currency: "JPY"}, 500, "jpy", false},
		{money.Amount{Amount: 1230, Currency: "KWD"}, 1230, "kwd", false},
		{money.Amount{Amount: 1235, Currency: "KWD"}, 0, "", true},
		{money.Amount{Amount: 7, Currency: "ISK"}, 700, "isk", false},
		{money.Amount{Amount: 1, Currency: "XXX1"}, 0, "", true},
	} {
		amount, currency, err := payments.StripeAmount(c.in)
		if (err != nil) != c.err || amount != c.amount || currency != c.currency {
			t.Errorf("%+v: %d %s %v", c.in, amount, currency, err)
		}
	}
}

func TestDeclineKinds(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]string{"insufficient_funds": "soft", "card_declined": "soft",
		"processing_error": "soft", "expired_card": "hard", "stolen_card": "hard", "account_closed": "hard"} {
		if got := payments.DeclineOf(code); got != want {
			t.Errorf("%s: %s, want %s", code, got, want)
		}
	}
	for attempt, hours := range map[int]int64{1: 1, 2: 2, 3: 4, 5: 16, 6: 24, 20: 24} {
		if got := payments.CheckBackoff(attempt); got != hours {
			t.Errorf("attempt %d: %dh, want %dh", attempt, got, hours)
		}
	}
}

// Stripe's events are checked offline: signed here with the account's secret, never sent by Stripe.
func TestStripeEventsAreSigned(t *testing.T) {
	t.Parallel()
	s := payments.NewStripe("http://127.0.0.1:1") // never called
	payload := []byte(`{"id":"evt_1","object":"event","api_version":"2020-01-01",` +
		`"type":"payment_intent.payment_failed","created":` + strconv.FormatInt(time.Now().Unix(), 10) + `,"data":{"object":` +
		`{"id":"pi_1","object":"payment_intent","status":"requires_payment_method","last_payment_error":` +
		`{"code":"card_declined","decline_code":"insufficient_funds"}}}}`)
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: "whsec_a"})
	c := payments.Credentials{WebhookSecret: "whsec_a"}
	ev, err := s.ParseEvent(t.Context(), c, payload, signed.Header)
	if err != nil || ev.Kind != payments.EventPaymentFailed || ev.Ref != "pi_1" ||
		ev.Charged.Code != "insufficient_funds" || ev.Charged.Decline != "soft" {
		t.Fatalf("event: %+v, %v", ev, err)
	}
	if _, err := s.ParseEvent(t.Context(), payments.Credentials{WebhookSecret: "whsec_b"}, payload,
		signed.Header); !errors.Is(err, payments.ErrSignature) {
		t.Fatalf("another secret: %v", err)
	}
}
