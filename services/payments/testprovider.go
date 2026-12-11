package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/flagon-io/harbinger/internal/money"
)

// ProviderTest is the test provider's name: a provider built in, which moves no money and keeps nothing, for trying
// payments with no account anywhere. Its hosted fields are a choice among its test methods (TestMethods), so no number
// is ever typed, and how each payment ends follows from the method: every answer is decided by the IDs it made, so any
// machine answers the same. Its events are signed as a real provider's are, with the account's own webhook secret.
// Only on servers whose operator turned it on (PAYMENTS_TEST_PROVIDER), never in production.
const ProviderTest = "test"

// TestMethod is one of the test provider's payment methods, and how a payment from it ends.
type TestMethod struct {
	Name     string `json:"name" doc:"The test method's name, as a setup's completion chooses it." example:"visa"`
	Label    string `json:"label" doc:"What it is, and how a payment from it ends." example:"Visa ending 4242: succeeds"`
	Kind     string `json:"kind" enum:"card,bank" doc:"A card or a bank account." example:"card"`
	Brand    string `json:"brand" doc:"A card's brand." example:"visa"`
	Last4    string `json:"last4" doc:"Its last four digits." example:"4242"`
	BankName string `json:"bank_name" doc:"A bank account's bank." example:""`
	// fails is the decline code a payment from it fails with, "" for none.
	fails string
}

// TestMethods are the test provider's payment methods.
var TestMethods = []TestMethod{
	{Name: "visa", Label: "Visa ending 4242: succeeds", Kind: KindCard, Brand: "visa", Last4: "4242"},
	{Name: "mastercard", Label: "Mastercard ending 4444: succeeds", Kind: KindCard, Brand: "mastercard", Last4: "4444"},
	{Name: "visa_insufficient_funds", Label: "Visa ending 9995: declined, insufficient funds (tried again later)",
		Kind: KindCard, Brand: "visa", Last4: "9995", fails: "insufficient_funds"},
	{Name: "visa_expired", Label: "Visa ending 0069: declined, expired (never tried again)", Kind: KindCard,
		Brand: "visa", Last4: "0069", fails: "expired_card"},
	{Name: "bank", Label: "Bank account ending 6789: processes, then succeeds", Kind: KindBank, Last4: "6789",
		BankName: "Test Bank"},
	{Name: "bank_returned", Label: "Bank account ending 1116: processes, then is returned (account closed)",
		Kind: KindBank, Last4: "1116", BankName: "Test Bank", fails: "account_closed"},
}

func testMethod(name string) (TestMethod, bool) {
	i := slices.IndexFunc(TestMethods, func(m TestMethod) bool { return m.Name == name })
	if i < 0 {
		return TestMethod{}, false
	}
	return TestMethods[i], true
}

// testProvider is the Provider ProviderTest names.
type testProvider struct{}

// TestProvider is the test provider.
func TestProvider() Provider { return testProvider{} }

func (testProvider) SignatureHeader() string { return "Harbinger-Test-Signature" }

func (testProvider) Check(context.Context, Credentials) error { return nil }

func (testProvider) Customer(_ context.Context, _ Credentials, customer uuid.UUID) (string, error) {
	return "cus_test_" + hexOf(customer), nil
}

func (testProvider) StartSetup(_ context.Context, _ Credentials, setup uuid.UUID, _ string) (Setup, error) {
	ref := "seti_test_" + hexOf(setup)
	return Setup{Ref: ref, ClientSecret: ref + "_secret_test"}, nil
}

func (testProvider) FinishSetup(_ context.Context, _ Credentials, setupRef, test string) (Method, error) {
	m, ok := testMethod(test)
	if !ok {
		return Method{}, ErrSetupIncomplete
	}
	out := Method{Ref: "pm_test_" + strings.TrimPrefix(setupRef, "seti_test_") + "_" + m.Name, Kind: m.Kind,
		Brand: m.Brand, Last4: m.Last4, BankName: m.BankName}
	if m.Kind == KindCard {
		out.ExpMonth, out.ExpYear = 12, int32(time.Now().Year()+4) //nolint:gosec // a year fits an int32
	}
	return out, nil
}

// methodOf is the test method a method's or a payment's ID was made for: its name follows the first underscore after
// the prefix.
func methodOf(ref, prefix string) (TestMethod, bool) {
	rest, ok := strings.CutPrefix(ref, prefix)
	if !ok {
		return TestMethod{}, false
	}
	_, name, ok := strings.Cut(rest, "_")
	if !ok {
		return TestMethod{}, false
	}
	return testMethod(name)
}

func (testProvider) Charge(_ context.Context, _ Credentials, ch Charge) (Charged, error) {
	m, ok := methodOf(ch.MethodRef, "pm_test_")
	if !ok {
		return Charged{}, errors.New("payments: not one of the test provider's methods")
	}
	if err := ch.Amount.Validate(); err != nil {
		return Charged{}, ErrCurrency
	}
	ref := "py_test_" + digestOf(ch.Key) + "_" + m.Name
	switch {
	case m.Kind == KindBank:
		return Charged{Ref: ref, Status: StatusProcessing}, nil
	case m.fails != "":
		return Charged{Ref: ref, Status: StatusFailed, Code: m.fails, Decline: declineOf(m.fails)}, nil
	}
	return Charged{Ref: ref, Status: StatusSucceeded}, nil
}

// Status settles a bank debit the first time it's asked: it succeeds, or is returned, by its method.
func (testProvider) Status(_ context.Context, _ Credentials, ref string) (Charged, error) {
	m, ok := methodOf(ref, "py_test_")
	if !ok {
		return Charged{}, errors.New("payments: not one of the test provider's payments")
	}
	if m.fails != "" {
		return Charged{Ref: ref, Status: StatusFailed, Code: m.fails, Decline: declineOf(m.fails)}, nil
	}
	return Charged{Ref: ref, Status: StatusSucceeded}, nil
}

func (testProvider) Refund(_ context.Context, _ Credentials, _ string, _ money.Amount, key string) (Refunded, error) {
	return Refunded{Ref: "re_test_" + digestOf(key), Succeeded: true}, nil
}

func (testProvider) Detach(context.Context, Credentials, string) error { return nil }

// testEvent is an event the test provider sends.
type testEvent struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Ref     string `json:"ref"`
	Code    string `json:"code,omitempty"`
	Created int64  `json:"created"`
}

// ParseEvent checks the signature as the real provider's are checked (a timestamp and an HMAC-SHA256 of it and the
// body, within five minutes), before reading anything.
func (testProvider) ParseEvent(_ context.Context, c Credentials, payload []byte, signature string) (Event, error) {
	if err := webhook.ValidatePayload(payload, signature, c.WebhookSecret); err != nil {
		return Event{}, ErrSignature
	}
	var e testEvent
	if err := json.Unmarshal(payload, &e); err != nil || e.ID == "" {
		return Event{}, ErrSignature // signed, but not ours to read: nothing believed
	}
	ev := Event{ID: e.ID, Ref: e.Ref, At: time.Unix(e.Created, 0).UTC()}
	switch EventKind(e.Type) { //nolint:exhaustive // any other kind is ignored, by default
	case EventPaymentSucceeded:
		ev.Kind, ev.Charged = EventPaymentSucceeded, Charged{Ref: e.Ref, Status: StatusSucceeded}
	case EventPaymentFailed:
		ev.Kind = EventPaymentFailed
		ev.Charged = Charged{Ref: e.Ref, Status: StatusFailed, Code: e.Code, Decline: declineOf(e.Code)}
	case EventMethodDetached:
		ev.Kind = EventMethodDetached
	}
	return ev, nil
}

// SignTestEvent is an event as the test provider sends it, signed with secret at when: a payment succeeded or failed
// (code, its decline code), or a method detached, about ref. Its payload and its signature header's value.
func SignTestEvent(secret, id string, kind EventKind, ref, code string, when time.Time) ([]byte, string, error) {
	payload, err := json.Marshal(testEvent{ID: id, Type: string(kind), Ref: ref, Code: code, Created: when.Unix()})
	if err != nil {
		return nil, "", err
	}
	p := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: when})
	return p.Payload, p.Header, nil
}

func hexOf(id uuid.UUID) string { return strings.ReplaceAll(id.String(), "-", "") }

func digestOf(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:12])
}
