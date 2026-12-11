// Package client is Invoicing's client, for other services: its events, as a follower reads them, over HTTP
// (internal/rpc), in process or remote (INVOICING_URL).
package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces Invoicing's events are named in: its app's key.
var EventNamespaces = []string{"invoicing"}

// InvoiceEvent is an invoice as its events carry it.
type InvoiceEvent struct {
	Invoice  typeid.InvoiceID  `json:"invoice_id"`
	Number   string            `json:"number"`
	Customer typeid.CustomerID `json:"customer_id"`
	Total    money.Amount      `json:"total"`
	// Balance is what's left to pay on it.
	Balance money.Amount `json:"balance"`
	DueOn   string       `json:"due_on"`
	Status  string       `json:"status"`
}

// InvoiceIssued is an invoice issued: numbered, its total fixed, sent to be paid.
var InvoiceIssued = events.Type[InvoiceEvent]{Name: "invoicing.invoice.issued", Version: 1, Subject: "invoice",
	Visibility: events.Public, Scope: scope.InvoicesRead,
	Description: "An invoice was issued: numbered, its lines and total fixed, and due. It carries its number, " +
		"customer, total and due date."}

// InvoicePaid is an invoice paid in full: its payments and credits cover its total.
var InvoicePaid = events.Type[InvoiceEvent]{Name: "invoicing.invoice.paid", Version: 1, Subject: "invoice",
	Visibility: events.Public, Scope: scope.InvoicesRead,
	Description: "An invoice was paid in full: the payments applied to it and its credit notes cover its total."}

// PaymentFailedEvent is a charge of an invoice that failed.
type PaymentFailedEvent struct {
	Invoice  typeid.InvoiceID  `json:"invoice_id"`
	Number   string            `json:"number"`
	Customer typeid.CustomerID `json:"customer_id"`
	Payment  *typeid.PaymentID `json:"payment_id"`
	Amount   money.Amount      `json:"amount"`
	// FailureCode is the provider's reason, Decline its kind (soft or hard), and Autopay whether autopay tried it.
	FailureCode string `json:"failure_code"`
	Decline     string `json:"decline"`
	Autopay     bool   `json:"autopay"`
	// Attempt is autopay's attempt on the invoice, and NextAttemptAt when it tries again: null when it won't.
	Attempt       int        `json:"attempt"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
}

// InvoicePaymentFailed is a charge of an invoice that failed: declined, or a bank debit returned.
var InvoicePaymentFailed = events.Type[PaymentFailedEvent]{Name: "invoicing.invoice.payment_failed", Version: 1,
	Subject: "invoice", Visibility: events.Public, Scope: scope.InvoicesRead,
	Description: "A charge of an invoice failed: declined, or a bank debit returned. It carries the reason, " +
		"whether trying again may work (soft) or a new payment method is needed (hard), and when autopay tries " +
		"again, if it does."}

// EventTypes are every type of event Invoicing records.
func EventTypes() []events.Declaration {
	return []events.Declaration{InvoiceIssued.Declared(), InvoicePaid.Declared(), InvoicePaymentFailed.Declared()}
}

// Client calls the invoicing service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// INVOICING_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Events is Invoicing's log, as a follower reads it, through this client.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "invoicing") }
