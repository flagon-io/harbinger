package billing_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/flagon-io/harbinger/services/billing"
)

// webhookSecret signs the tests' events: made up, as every key here is. Nothing here reaches Stripe.
const webhookSecret = "whsec_test_madeUpForTheTestsOnly"

// stripeMock is compose.yml's stripe-mock (HARBINGER_TEST_STRIPE_URL): skipped locally without it, failed in CI.
func stripeMock(t *testing.T) *billing.Stripe {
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
	return billing.NewStripe("sk_test_123", webhookSecret, base)
}

// signed is an event as Stripe sends it, signed with secret at when: a real signature, by Stripe's own scheme.
func signed(t *testing.T, event map[string]any, secret string, when time.Time) ([]byte, string) {
	t.Helper()
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	p := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: when})
	return p.Payload, p.Header
}

func event(kind string, object, previous map[string]any) map[string]any {
	data := map[string]any{"object": object}
	if previous != nil {
		data["previous_attributes"] = previous
	}
	return map[string]any{"id": "evt_" + strings.ReplaceAll(uuid.NewV7().String(), "-", ""), "object": "event",
		"type": kind, "api_version": "2026-11-17.clover", "created": time.Now().Unix(), "data": data}
}

// Only what's signed with the webhook's secret, recently, and unchanged since, is believed: anything else is
// ErrSignature, before any of it is read.
func TestEventSignatures(t *testing.T) {
	t.Parallel()
	p := billing.NewStripe("sk_test_123", webhookSecret, "http://127.0.0.1:1") // never called: nothing gets that far
	ignored := event("customer.created", map[string]any{"id": "cus_123", "object": "customer"}, nil)
	good, header := signed(t, ignored, webhookSecret, time.Now())
	ev, err := p.ParseEvent(t.Context(), good, header)
	if err != nil || ev.Kind != billing.EventIgnored || ev.ID != ignored["id"] {
		t.Errorf("a signed event of no use here: %+v, %v; want it read and ignored", ev, err)
	}
	other, otherHeader := signed(t, ignored, "whsec_another_secret", time.Now())
	old, oldHeader := signed(t, ignored, webhookSecret, time.Now().Add(-10*time.Minute))
	for _, tc := range []struct {
		name            string
		payload         []byte
		signature       string
		wantSignatureOK bool
	}{
		{"signed with another secret", other, otherHeader, false},
		{"signed ten minutes ago: a replay", old, oldHeader, false},
		{"changed after signing", []byte(strings.Replace(string(good), "customer.created",
			"setup_intent.succeeded", 1)), header, false},
		{"unsigned", good, "", false},
		{"a signature that isn't one", good, "t=1,v1=00", false},
		{"only the old scheme's", good, strings.Replace(header, "v1=", "v0=", 1), false},
	} {
		if _, err := p.ParseEvent(t.Context(), tc.payload, tc.signature); !errors.Is(err, billing.ErrSignature) {
			t.Errorf("%s: %v, want ErrSignature", tc.name, err)
		}
	}
}

// A finished setup, signed, is read through the provider's own records: the setup's payment method, and its card.
func TestSetupCompletedEvent(t *testing.T) {
	t.Parallel()
	p := stripeMock(t)
	workspace := uuid.NewV7()
	completed := event("setup_intent.succeeded", map[string]any{"id": "seti_123", "object": "setup_intent",
		"status": "succeeded", "customer": "cus_123", "payment_method": "pm_123",
		"metadata": map[string]string{"workspace_id": workspace.String()}}, nil)
	payload, header := signed(t, completed, webhookSecret, time.Now())
	ev, err := p.ParseEvent(t.Context(), payload, header)
	if err != nil || ev.Kind != billing.EventSetupCompleted || ev.Workspace != workspace || ev.Customer != "cus_123" ||
		ev.PaymentMethod != "pm_123" || len(ev.Card.Last4) != 4 {
		t.Errorf("a finished setup: %+v, %v", ev, err)
	}
	// A setup with no workspace of ours, or no customer, is no setup of ours.
	for name, object := range map[string]map[string]any{
		"not one of ours": {"id": "seti_1", "object": "setup_intent", "customer": "cus_123", "payment_method": "pm_1"},
		"no customer": {"id": "seti_2", "object": "setup_intent", "payment_method": "pm_1",
			"metadata": map[string]string{"workspace_id": workspace.String()}},
	} {
		payload, header := signed(t, event("setup_intent.succeeded", object, nil), webhookSecret, time.Now())
		if ev, err := p.ParseEvent(t.Context(), payload, header); err != nil || ev.Kind != billing.EventIgnored {
			t.Errorf("%s: %+v, %v; want it ignored", name, ev, err)
		}
	}
	// A payment method detached from a customer that isn't one of ours (stripe-mock's has no workspace) is ignored.
	detached := event("payment_method.detached", map[string]any{"id": "pm_123", "object": "payment_method",
		"customer": nil}, map[string]any{"customer": "cus_123"})
	payload, header = signed(t, detached, webhookSecret, time.Now())
	if ev, err := p.ParseEvent(t.Context(), payload, header); err != nil || ev.Kind != billing.EventIgnored {
		t.Errorf("a detachment from someone else's customer: %+v, %v; want it ignored", ev, err)
	}
}

// Each call the service makes is one Stripe takes, as its API describes it.
func TestStripeCalls(t *testing.T) {
	t.Parallel()
	p := stripeMock(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	workspace := uuid.NewV7()
	customer, err := p.CreateCustomer(ctx, workspace)
	if err != nil || customer == "" {
		t.Fatalf("creating a customer: %q, %v", customer, err)
	}
	page, err := p.StartSetup(ctx, customer, workspace, "http://localhost:3002/acme/settings/billing")
	if err != nil || !strings.HasPrefix(page, "https://") {
		t.Errorf("starting a setup: %q, %v", page, err)
	}
	if err := p.UseByDefault(ctx, customer, "pm_123"); err != nil {
		t.Errorf("using a payment method by default: %v", err)
	}
	if err := p.Detach(ctx, "pm_123"); err != nil {
		t.Errorf("detaching a payment method: %v", err)
	}
}
