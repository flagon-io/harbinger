package client

import (
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces payments' events are named in: payment, a core noun.
var EventNamespaces = []string{"payment"}

// PaymentEvent is a payment as its events carry it.
type PaymentEvent struct {
	Payment  typeid.PaymentID       `json:"payment_id"`
	Customer typeid.CustomerID      `json:"customer_id"`
	Method   typeid.PaymentMethodID `json:"payment_method_id"`
	Amount   money.Amount           `json:"amount"`
	Status   string                 `json:"status"`
	// FailureCode and Decline say why one failed, and whether trying again later may work (soft) or not (hard).
	FailureCode string `json:"failure_code"`
	Decline     string `json:"decline"`
	Reference   string `json:"reference"`
}

// PaymentSucceeded is a payment that succeeded: at once for a card, once settled for a bank debit.
var PaymentSucceeded = events.Type[PaymentEvent]{Name: "payment.succeeded", Version: 1, Subject: "payment",
	Visibility: events.Public, Scope: scope.PaymentsRead,
	Description: "A payment from a customer's card or bank account succeeded: at once for a card, once a bank " +
		"debit settles. It carries the amount, the customer, the method and what it paid for."}

// PaymentFailed is a payment that failed: declined, or a bank debit returned.
var PaymentFailed = events.Type[PaymentEvent]{Name: "payment.failed", Version: 1, Subject: "payment",
	Visibility: events.Public, Scope: scope.PaymentsRead,
	Description: "A payment from a customer's card or bank account failed: declined, or a bank debit returned. It " +
		"carries the provider's reason and whether trying again later may work (soft) or a new method is needed " +
		"(hard)."}

// RefundEvent is a refund as its event carries it.
type RefundEvent struct {
	Refund  typeid.RefundID  `json:"refund_id"`
	Payment typeid.PaymentID `json:"payment_id"`
	Amount  money.Amount     `json:"amount"`
}

// PaymentRefunded is money given back on a payment.
var PaymentRefunded = events.Type[RefundEvent]{Name: "payment.refunded", Version: 1, Subject: "payment",
	Visibility: events.Public, Scope: scope.PaymentsRead,
	Description: "Money was given back on a payment, all of it or part. It carries the refund's amount."}

// EventTypes are every type of event payments records.
func EventTypes() []events.Declaration {
	return []events.Declaration{PaymentSucceeded.Declared(), PaymentFailed.Declared(), PaymentRefunded.Declared()}
}

// Events is payments' log, as a follower reads it, through this client: in process, or remote over PAYMENTS_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "payments") }
