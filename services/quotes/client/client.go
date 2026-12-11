// Package client is the quotes service's client, for other services: the events it records, which a follower reads
// through it, in process or remote over QUOTES_URL.
package client

import (
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// App is the quotes app's key: its events' namespace, as every app's events start with its own.
const App = "quotes"

// Client calls the quotes service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// QUOTES_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Events is the quotes' log, as a follower reads it, through this client.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "quotes") }

// EventNamespaces are the namespaces the quotes' events are named in: the app's key, theirs alone.
var EventNamespaces = []string{App}

// Quote is a quote an event is about: the quote, its number and revision, and who it's for.
type Quote struct {
	Quote    typeid.QuoteID     `json:"quote_id"`
	Number   string             `json:"number"`
	Revision int32              `json:"revision"`
	Customer *typeid.CustomerID `json:"customer_id"`
	Contact  *typeid.ContactID  `json:"contact_id"`
}

// Accepted is a quote a customer accepted, and what accepting it makes: an agreement for each recurring line, and a
// job for its one-time work when Field service is installed. They're made after, through those apps' clients.
type Accepted struct {
	Quote
	Agreements []typeid.AgreementID `json:"agreement_ids"`
	Job        *typeid.JobID        `json:"job_id"`
}

// The events the quotes service records, each in the transaction of the change it describes.
var (
	QuoteSent = events.Type[Quote]{Name: "quotes.quote.sent", Version: 1, Subject: "quote",
		Visibility: events.Public, Scope: scope.QuotesRead,
		Description: "A quote was sent to its customer, or sent again with a new link. It carries the quote, never " +
			"the link."}
	QuoteAccepted = events.Type[Accepted]{Name: "quotes.quote.accepted", Version: 1, Subject: "quote",
		Visibility: events.Public, Scope: scope.QuotesRead,
		Description: "A customer accepted and signed a quote. It names the agreements and the job accepting it " +
			"makes, which are made just after."}
	QuoteDeclined = events.Type[Quote]{Name: "quotes.quote.declined", Version: 1, Subject: "quote",
		Visibility: events.Public, Scope: scope.QuotesRead,
		Description: "A customer declined a quote. Its reason stays on the quote, never in the event."}
)

// EventTypes are every type of event the quotes service records.
func EventTypes() []events.Declaration {
	return []events.Declaration{QuoteSent.Declared(), QuoteAccepted.Declared(), QuoteDeclined.Declared()}
}
