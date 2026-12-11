// Package client is the payments service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in. Every call
// acts in the workspace of the request it's made for, which the call's service token carries.
//
// It's how an app takes a payment from a customer's method on file (Invoicing's autopay and its Charge action), and
// learns how payments it asked for ended.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The internal endpoints.
const (
	// ChargesPath takes a payment: ChargeRequest in; 200 with Payment, however it ended (a decline is a failed
	// Payment, not an error). 409 when the workspace has no payment provider connected, 422 when the customer has no
	// such method on file, or no default.
	ChargesPath = "/charges"
	// PaymentLookupsPath answers payments by ID: PaymentLookup in; 200 with PaymentLookupAnswer, the workspace's among
	// them.
	PaymentLookupsPath = "/payment-lookups"
)

// MaxLookup is the most payments one lookup names.
const MaxLookup = 100

// The statuses a payment has: pending while the provider's answer isn't known, processing once it's accepted and
// not settled (a bank debit), then succeeded or failed.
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

// ChargeRequest asks for a payment from a customer's method on file.
type ChargeRequest struct {
	Customer typeid.CustomerID `json:"customer_id"`
	// Method is the one to charge, or nil for the customer's default.
	Method *typeid.PaymentMethodID `json:"payment_method_id"`
	Amount money.Amount            `json:"amount"`
	// Key makes it once: the same key again answers the same payment, never a second one.
	Key         string `json:"key"`
	Description string `json:"description"`
	// Reference is what it pays for, in the caller's words: an invoice's ID.
	Reference string `json:"reference"`
}

// Payment is a payment, as another service reads it.
type Payment struct {
	ID       typeid.PaymentID       `json:"id"`
	Customer typeid.CustomerID      `json:"customer_id"`
	Method   typeid.PaymentMethodID `json:"payment_method_id"`
	// MethodKind is card or bank, and MethodLabel how it's shown: "Visa ending 4242".
	MethodKind  string       `json:"method_kind"`
	MethodLabel string       `json:"method_label"`
	Amount      money.Amount `json:"amount"`
	Status      string       `json:"status"`
	// FailureCode is the provider's reason for a failure, and Decline its kind, soft or hard.
	FailureCode string `json:"failure_code"`
	Decline     string `json:"decline"`
	Reference   string `json:"reference"`
}

// PaymentLookup names the payments wanted.
type PaymentLookup struct {
	IDs []typeid.PaymentID `json:"ids"`
}

// PaymentLookupAnswer is the payments found.
type PaymentLookupAnswer struct {
	Payments []Payment `json:"payments"`
}

// ErrNoProvider is a workspace with no payment provider connected.
var ErrNoProvider = errors.New("payments: the workspace has no payment provider connected")

// ErrNoMethod is a customer without the method asked for on file, or without a default.
var ErrNoMethod = errors.New("payments: the customer has no such payment method on file")

// Client calls the payments service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// PAYMENTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Charge takes a payment from a customer's method on file. Retrying with the same key is always safe.
func (c *Client) Charge(ctx context.Context, r ChargeRequest) (Payment, error) {
	var out Payment
	status, err := c.rpc.Post(ctx, ChargesPath, r, &out)
	switch {
	case err != nil:
		return Payment{}, err
	case status == http.StatusConflict:
		return Payment{}, ErrNoProvider
	case status == http.StatusUnprocessableEntity:
		return Payment{}, ErrNoMethod
	case status != http.StatusOK:
		return Payment{}, fmt.Errorf("payments: taking a payment: %d", status)
	}
	return out, nil
}

// Payments are the request's workspace's payments among ids, by ID.
func (c *Client) Payments(ctx context.Context, ids []typeid.PaymentID) (map[typeid.PaymentID]Payment, error) {
	out := map[typeid.PaymentID]Payment{}
	for start := 0; start < len(ids); start += MaxLookup {
		chunk := ids[start:min(start+MaxLookup, len(ids))]
		var answer PaymentLookupAnswer
		status, err := c.rpc.Post(ctx, PaymentLookupsPath, PaymentLookup{IDs: chunk}, &answer)
		switch {
		case err != nil:
			return nil, err
		case status != http.StatusOK:
			return nil, fmt.Errorf("payments: looking up payments: %d", status)
		}
		for _, p := range answer.Payments {
			out[p.ID] = p
		}
	}
	return out, nil
}
