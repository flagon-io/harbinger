package payments_test

import (
	"errors"
	"net"
	"net/url"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/services/payments"
)

// stripeMock is compose.yml's stripe-mock (HARBINGER_TEST_STRIPE_URL): skipped locally without it, failed in CI.
// Nothing here reaches Stripe, and every key is made up.
func stripeMock(t *testing.T) (*payments.Stripe, payments.Credentials) {
	t.Helper()
	base := os.Getenv("HARBINGER_TEST_STRIPE_URL")
	if base == "" {
		base = "http://127.0.0.1:12111"
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(t.Context(), "tcp", u.Host)
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("stripe-mock: %v", err)
		}
		t.Skipf("no stripe-mock (run make up): %v", err)
	}
	_ = conn.Close()
	return payments.NewStripe(base), payments.Credentials{Account: uuid.NewV7(), Workspace: uuid.NewV7(),
		SecretKey: "sk_test_123", PublishableKey: "pk_test_123", WebhookSecret: "whsec_test_madeUpForTheTestsOnly"}
}

// The Stripe adapter speaks Stripe's API as Stripe describes it: every call the provider contract makes, against
// stripe-mock.
func TestStripeAdapterSpeaksTheAPI(t *testing.T) {
	t.Parallel()
	s, c := stripeMock(t)
	ctx := t.Context()
	if err := s.Check(ctx, c); err != nil {
		t.Fatalf("check: %v", err)
	}
	customer, err := s.Customer(ctx, c, uuid.NewV7())
	if err != nil || customer == "" {
		t.Fatalf("customer: %q %v", customer, err)
	}
	setup, err := s.StartSetup(ctx, c, uuid.NewV7(), customer)
	if err != nil || setup.Ref == "" || setup.ClientSecret == "" {
		t.Fatalf("setup: %+v %v", setup, err)
	}
	// stripe-mock answers its fixture for any setup: one with a card saved.
	if m, err := s.FinishSetup(ctx, c, setup.Ref, ""); err != nil && !errors.Is(err, payments.ErrSetupIncomplete) {
		t.Fatalf("finishing: %+v %v", m, err)
	}
	charged, err := s.Charge(ctx, c, payments.Charge{Key: "harbinger-payment-test", CustomerRef: customer,
		MethodRef: "pm_card_visa", Amount: money.Amount{Amount: 12500, Currency: "USD"}, Payment: uuid.NewV7(),
		Description: "Invoice INV-0001"})
	if err != nil || charged.Ref == "" || charged.Status == "" {
		t.Fatalf("charge: %+v %v", charged, err)
	}
	if got, err := s.Status(ctx, c, charged.Ref); err != nil || got.Ref == "" {
		t.Fatalf("status: %+v %v", got, err)
	}
	if r, err := s.Refund(ctx, c, charged.Ref, money.Amount{Amount: 500, Currency: "USD"}, "refund-test"); err != nil ||
		r.Ref == "" {
		t.Fatalf("refund: %+v %v", r, err)
	}
	if err := s.Detach(ctx, c, "pm_card_visa"); err != nil {
		t.Fatalf("detach: %v", err)
	}
}
