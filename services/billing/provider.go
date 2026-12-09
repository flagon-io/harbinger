package billing

import (
	"context"
	"errors"
	"time"
	"uuid"
)

// Provider is the payment provider: who keeps a workspace's payment method and, later, bills it. The service speaks
// to it only through this, so the rest of Harbinger never knows which provider it is (Stripe, in stripe.go).
type Provider interface {
	// CreateCustomer makes the provider's customer for a workspace, its ID in the customer's metadata, so an event
	// about the customer names the workspace by the provider's own word. Its ID.
	CreateCustomer(ctx context.Context, workspace uuid.UUID) (string, error)
	// StartSetup opens the provider's hosted page for adding a payment method to customer, which comes back to
	// returnURL whether it's finished or not. The page's URL.
	StartSetup(ctx context.Context, customer string, workspace uuid.UUID, returnURL string) (string, error)
	// UseByDefault makes paymentMethod what the customer's invoices are charged to.
	UseByDefault(ctx context.Context, customer, paymentMethod string) error
	// Detach takes a payment method off its customer. One already detached is no error.
	Detach(ctx context.Context, paymentMethod string) error
	// DeleteCustomer deletes a customer, with every payment method it has, for a workspace that's gone: nothing of it
	// is ever charged again. One already gone is no error.
	DeleteCustomer(ctx context.Context, customer string) error
	// ParseEvent checks an event the provider sent is signed with the webhook's secret, recently, and reads it:
	// ErrSignature if it isn't. An event the service has no use for is EventIgnored: so is a finished setup whose
	// payment method isn't its customer's any more (replaced or removed since: a late or replayed event).
	ParseEvent(ctx context.Context, payload []byte, signature string) (Event, error)
}

// ErrSignature is an event that isn't the provider's: unsigned, signed with another secret, or too old.
var ErrSignature = errors.New("billing: the event isn't signed by the provider")

// EventKind is what an event the provider sends says happened.
type EventKind string

const (
	// EventIgnored is anything the service has no use for: answered, and nothing done.
	EventIgnored EventKind = ""
	// EventSetupCompleted is a payment method added on the hosted page: now on file.
	EventSetupCompleted EventKind = "setup_completed"
	// EventPaymentMethodDetached is a payment method taken off its customer, by us or at the provider.
	EventPaymentMethodDetached EventKind = "payment_method_detached"
)

// Card is what's shown of a payment method: never its number.
type Card struct {
	Brand string
	Last4 string
}

// Event is an event the provider sent, as the service reads it.
type Event struct {
	ID   string
	Kind EventKind
	// Workspace is the one the customer belongs to, by the provider's own record (its metadata), and Customer the
	// provider's customer: the service checks it's the one it keeps for the workspace before believing anything.
	Workspace     uuid.UUID
	Customer      string
	PaymentMethod string
	Card          Card
	// At is when the provider made the setup, by its clock: of two setups, the later one's payment method is the one
	// on file, whatever order their events arrive in.
	At time.Time
}
