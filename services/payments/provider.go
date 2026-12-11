package payments

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/money"
)

// Provider is a payment provider: the system that keeps a workspace's customers' cards and bank accounts and moves
// their money. The service speaks to one only through this, so the rest of Harbinger never knows which it is: Stripe
// (stripe.go), or the test provider (testprovider.go), which moves no money. Every call is made with the workspace's
// own account (Credentials): the money is the workspace's, never Harbinger's.
//
// Card and bank details never reach Harbinger. A payment method is added in the provider's hosted fields, in the
// person's browser, against a setup the provider made (StartSetup): what comes back is its token, and what's shown of
// it (FinishSetup).
type Provider interface {
	// Check proves the account's keys work, asking the provider for nothing that changes anything.
	Check(ctx context.Context, c Credentials) error
	// Customer makes the provider's customer for one of the workspace's customers, once however often it's asked
	// (its ID is the key): its ID at the provider.
	Customer(ctx context.Context, c Credentials, customer uuid.UUID) (string, error)
	// StartSetup opens a setup for adding a payment method to a customer (the provider's customer, customerRef), keyed by
	// setup, so starting the same one again answers the same setup: its ID at the provider, and the secret the hosted
	// fields complete it with in the browser.
	StartSetup(ctx context.Context, c Credentials, setup uuid.UUID, customerRef string) (Setup, error)
	// FinishSetup reads a setup the hosted fields completed: the payment method it saved. ErrSetupIncomplete when it
	// hasn't been completed. test is what the test provider's own form chose (a test card's name); every real
	// provider ignores it.
	FinishSetup(ctx context.Context, c Credentials, setupRef, test string) (Method, error)
	// Charge takes amount from a customer's method off session, keyed by key: asked again with the same key, the
	// provider answers the same payment, never a second one. A decline is a Charged that failed, not an error; an
	// error is an answer the provider didn't give, which the same key asks about again.
	Charge(ctx context.Context, c Credentials, ch Charge) (Charged, error)
	// Status asks how a payment the provider took (its ID, ref) stands now: for one still processing, or whose events
	// were missed.
	Status(ctx context.Context, c Credentials, ref string) (Charged, error)
	// Refund gives amount back on a payment, keyed by key, as Charge is.
	Refund(ctx context.Context, c Credentials, paymentRef string, amount money.Amount, key string) (Refunded, error)
	// Detach takes a payment method off its customer at the provider. One already gone is no error.
	Detach(ctx context.Context, c Credentials, methodRef string) error
	// ParseEvent checks an event the provider sent is signed with the account's webhook secret, recently, before
	// reading anything of it, and reads it: ErrSignature if it isn't. An event of no use here is EventIgnored.
	ParseEvent(ctx context.Context, c Credentials, payload []byte, signature string) (Event, error)
	// SignatureHeader is the request header the provider signs its events in.
	SignatureHeader() string
}

// Credentials are a workspace's account at its provider, unsealed for one call.
type Credentials struct {
	Account        uuid.UUID
	Workspace      uuid.UUID
	SecretKey      string
	PublishableKey string
	WebhookSecret  string
}

// Setup is a setup the provider opened.
type Setup struct {
	Ref          string
	ClientSecret string
}

// Method kinds.
const (
	KindCard = "card"
	KindBank = "bank"
)

// Method is a payment method on file, as the provider describes it: its token and what's shown of it, never its
// number.
type Method struct {
	Ref      string
	Kind     string
	Brand    string
	Last4    string
	ExpMonth int32
	ExpYear  int32
	BankName string
}

// Charge is a payment asked of the provider.
type Charge struct {
	Key         string
	Amount      money.Amount
	CustomerRef string
	MethodRef   string
	Description string
	// Workspace and Payment name it in the provider's metadata, so its events name them back.
	Payment uuid.UUID
}

// The statuses a payment has.
const (
	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusSucceeded  = "succeeded"
	StatusFailed     = "failed"
)

// The kinds of decline: soft may succeed if tried again later; hard needs another payment method.
const (
	DeclineSoft = "soft"
	DeclineHard = "hard"
)

// Charged is how a payment stands at the provider.
type Charged struct {
	Ref    string
	Status string // processing, succeeded or failed
	// Code is the provider's reason for a failure (insufficient_funds), and Decline its kind.
	Code    string
	Decline string
}

// Refunded is how a refund stands at the provider.
type Refunded struct {
	Ref       string
	Succeeded bool
}

// ErrSignature is an event that isn't the provider's: unsigned, signed with another secret, or too old.
var ErrSignature = errors.New("payments: the event isn't signed by the provider")

// ErrSetupIncomplete is a setup the hosted fields haven't completed.
var ErrSetupIncomplete = errors.New("payments: the setup isn't complete")

// ErrCurrency is an amount the provider can't take in its currency, or in that amount of it.
var ErrCurrency = errors.New("payments: the provider can't take that amount in that currency")

// EventKind is what an event the provider sent says happened.
type EventKind string

const (
	// EventIgnored is anything of no use here: answered, and nothing done.
	EventIgnored EventKind = ""
	// EventPaymentSucceeded is a payment that succeeded: a bank debit settling, or one whose answer was lost.
	EventPaymentSucceeded EventKind = "payment_succeeded"
	// EventPaymentFailed is a payment that failed, a bank debit returned included.
	EventPaymentFailed EventKind = "payment_failed"
	// EventSetupSucceeded is a setup the hosted fields completed: its method goes on file, whether or not the browser
	// came back to say so.
	EventSetupSucceeded EventKind = "setup_succeeded"
	// EventMethodDetached is a payment method taken off its customer at the provider.
	EventMethodDetached EventKind = "method_detached"
)

// Event is an event the provider sent, as the service reads it.
type Event struct {
	ID   string
	Kind EventKind
	// Ref is what it's about at the provider: a payment's, a setup's or a method's ID.
	Ref     string
	Charged Charged
	At      time.Time
}

// hardDeclines are the providers' decline codes another try won't fix: the card is gone, refused for good, or needs
// the customer. Every other decline is soft (insufficient funds, a temporary issuer problem), retried later.
var hardDeclines = map[string]bool{
	"expired_card": true, "incorrect_number": true,
	"invalid_account": true, "lost_card": true, "stolen_card": true, "pickup_card": true, "restricted_card": true,
	"card_not_supported": true, "currency_not_supported": true, "do_not_honor": true, "fraudulent": true,
	"authentication_required": true, "account_closed": true, "no_account": true, "debit_not_authorized": true,
	"revocation_of_authorization": true, "invalid_account_number": true,
}

// declineOf is a decline code's kind.
func declineOf(code string) string {
	if hardDeclines[code] {
		return DeclineHard
	}
	return DeclineSoft
}
