package quotes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	quotesclient "github.com/flagon-io/harbinger/services/quotes/client"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// NumberFormat is how a quote's number is written: Q-0001, then Q-0002, gapless in the workspace (fields'
// number formats).
const NumberFormat = "Q-{n:4}"

// numberSeries is the counter quotes' numbers are taken from: one series, never reset.
var numberSeries = fields.NumberSeries("quotes.quote", NumberFormat, time.Time{})

func (s *Service) registerSending(api huma.API) {
	write := auth.Workspace(scope.QuotesWrite)
	app := httpapi.Extensions(httpapi.App(App), httpapi.Tool())
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "send-quote", Method: http.MethodPost, Path: quotePath + "/deliveries", Tags: tags,
		Security: write, Extensions: httpapi.Permission("quotes.quote:send", app),
		Summary: "Send a quote",
		Description: "Sends a draft, or a sent quote again: it's numbered on its first send (Q-0001, gapless in " +
			"the workspace; a revision keeps its number), and given a new link, which the customer opens without " +
			"signing in to accept and sign it, or decline it. The link is in the answer this once, and never " +
			"kept: sending again makes a new one and stops the last. Sending a revision supersedes the one it was " +
			"made from, whose link stops. Send `email` to say where it went: Harbinger doesn't send mail for it " +
			"yet (`delivered` is false), so hand the link over yourself. It needs at least one line, an expiry " +
			"after today, and a place for any recurring line (409 otherwise). Send `If-Match` with the version you " +
			"saw to be refused (412) if it changed since, and an `Idempotency-Key` to retry safely: a retry answers " +
			"without the link.",
	}, idempotency.WithoutField("link")), s.sendQuote)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "revise-quote", Method: http.MethodPost, Path: quotePath + "/revisions", Tags: tags,
		Security: write, Extensions: httpapi.Permission("quotes.quote:edit", app), DefaultStatus: http.StatusCreated,
		Summary: "Revise a quote",
		Description: "Makes the next revision of a quote that's been sent, declined or has expired: a draft under " +
			"the same number, a copy of it to change and send. The quote it's made from stays as it is, its link " +
			"working, until the revision is sent. A quote has one next revision: revising it again is 409, as is " +
			"revising a draft, an accepted quote or a void one. Send `If-Match` with the version you saw to be " +
			"refused (412) if it changed since, and an `Idempotency-Key` to retry safely. Answers 201 with the " +
			"revision.",
	}), s.reviseQuote)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "change-quote-status", Method: http.MethodPost, Path: quotePath + "/status-changes",
		Tags: tags, Security: write, Extensions: httpapi.Permission("quotes.quote:void", app),
		Summary: "Void a quote",
		Description: "Withdraws a quote that's been sent, declined or has expired: `status` `void`, with the " +
			"`reason`. Its link stops working, and it keeps its number. A draft is deleted instead, and an " +
			"accepted quote stays accepted (409). Send `If-Match` with the version you saw to be refused (412) if " +
			"it changed since, and an `Idempotency-Key` to retry safely. Answers with the quote.",
	}), s.changeStatus)
}

type sendQuoteInput struct {
	httpapi.InWorkspace
	QuoteID typeid.QuoteID `path:"quoteId" doc:"The quote's ID."`
	httpapi.Precondition
	Body struct {
		Email string `json:"email,omitempty" required:"false" maxLength:"320" format:"email" doc:"Where it's going, kept on the quote: Harbinger doesn't send mail for it yet." example:"avery@example.com"`
	}
}

// Delivery is a quote sent: the quote, and its link, shown this once.
type Delivery struct {
	Quote     Quote  `json:"quote" doc:"The quote, sent."`
	Link      string `json:"link" doc:"The link the customer opens to accept or decline it, with no sign-in: shown this once, never kept, and stopped by the next send." example:"https://app.useharbinger.com/quote/AbCdEf"`
	Delivered bool   `json:"delivered" doc:"Whether Harbinger delivered it: false, as it doesn't send mail for quotes yet. Hand the link over yourself." example:"false"`
}

type deliveryOutput struct {
	ETag string `header:"ETag" doc:"The quote's version, quoted: send it in If-Match."`
	Body Delivery
}

// errUnsendable is a quote that isn't ready to send, saying why.
func errUnsendable(why string) error {
	return huma.Error409Conflict("This quote can't be sent yet: " + why + ".")
}

// newToken is a link's token: the workspace's ID, so the link finds its tenant with no session, then 32 random bytes,
// which make it unguessable. Only its SHA-256 is kept.
func newToken(workspace uuid.UUID) (string, []byte) {
	b := make([]byte, 16+32)
	copy(b, workspace[:])
	_, _ = rand.Read(b[16:]) // crypto/rand never fails: it crashes the program instead
	token := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256(b)
	return token, sum[:]
}

// readToken is the workspace a link's token names and the hash it's kept by, or false for a token that can't be one.
func readToken(token string) (uuid.UUID, []byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) != 16+32 {
		return uuid.UUID{}, nil, false
	}
	var ws uuid.UUID
	copy(ws[:], b[:16])
	sum := sha256.Sum256(b)
	return ws, sum[:], true
}

func (s *Service) sendQuote(ctx context.Context, in *sendQuoteInput) (*deliveryOutput, error) {
	ws, _ := tenancy.FromContext(ctx)
	seller, _, err := s.workspaces.WorkspaceName(ctx, ws)
	if err != nil {
		return nil, err
	}
	id := in.QuoteID.UUID()
	token, hash := newToken(ws)
	email := strings.TrimSpace(in.Body.Email)
	var v view
	err = s.write(ctx, id, in.Precondition, func(tx pgx.Tx, q *store.Queries, row store.QuotesQuote) error {
		switch st := status(row, s.now()); st {
		case StatusDraft, StatusSent:
		case StatusExpired:
			return errUnsendable("it's expired: revise it for a new expiry")
		default:
			return huma.Error409Conflict("This quote is " + st + ", so it can't be sent again.")
		}
		lines, err := q.QuoteLines(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return errUnsendable("it has no lines")
		}
		for _, l := range lines {
			if l.Billing == Recurring && row.PlaceID == nil {
				return errUnsendable("a recurring line needs a place, where its visits are: quote a customer at " +
					"one of its places")
			}
		}
		if !s.now().Before(row.ExpiresAt) {
			return errUnsendable("its expiry has passed: choose a later day")
		}
		params := store.MarkSentParams{LinkHash: hash, SentTo: email, SentBy: who(ctx), SellerName: seller, ID: id}
		if row.Number == nil {
			n, err := s.counters.Next(ctx, tx, numberSeries)
			if err != nil {
				return err
			}
			number := fields.FormatNumber(NumberFormat, n, s.now())
			params.Number = &number
		}
		sent, err := q.MarkSent(ctx, params)
		if err != nil {
			return err
		}
		if row.Status == StatusDraft && row.SupersedesID != nil {
			if err := q.Supersede(ctx, *row.SupersedesID); err != nil {
				return err
			}
		}
		if _, err := quotesclient.QuoteSent.Record(ctx, tx, s.events, typeid.QuoteID(id), event(sent)); err != nil {
			return err
		}
		v, err = load(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := toQuote(v, s.now())
	if err != nil {
		return nil, err
	}
	return &deliveryOutput{ETag: httpapi.VersionTag(out.Version),
		Body: Delivery{Quote: out, Link: s.sites.AppURL("/quote/" + token)}}, nil
}

// event is a quote as its events carry it.
func event(r store.QuotesQuote) quotesclient.Quote {
	e := quotesclient.Quote{Quote: typeid.QuoteID(r.ID), Revision: r.Revision}
	if r.Number != nil {
		e.Number = *r.Number
	}
	if r.CustomerID != nil {
		id := typeid.CustomerID(*r.CustomerID)
		e.Customer = &id
	}
	if r.ContactID != nil {
		id := typeid.ContactID(*r.ContactID)
		e.Contact = &id
	}
	return e
}

func (s *Service) reviseQuote(ctx context.Context, in *writeQuoteInput) (*quoteOutput, error) {
	id := in.QuoteID.UUID()
	var v view
	err := s.write(ctx, id, in.Precondition, func(_ pgx.Tx, q *store.Queries, row store.QuotesQuote) error {
		switch st := status(row, s.now()); st {
		case StatusSent, StatusDeclined, StatusExpired:
		default:
			return huma.Error409Conflict("This quote is " + st + ", so it can't be revised.")
		}
		loc, err := time.LoadLocation(row.Zone)
		if err != nil {
			return err
		}
		expiresOn, expiresAt := row.ExpiresOn, row.ExpiresAt
		if !s.now().Before(expiresAt) {
			if expiresOn, expiresAt, err = s.expiry("", loc, "body.expires_on"); err != nil {
				return err
			}
		}
		next := uuid.NewV7()
		params := store.InsertQuoteParams{ID: &next, Number: row.Number, Revision: row.Revision + 1,
			SupersedesID: &row.ID, Title: row.Title, CustomerID: row.CustomerID, ContactID: row.ContactID,
			CustomerName: row.CustomerName, PlaceID: row.PlaceID, PlaceLabel: row.PlaceLabel, Address: row.Address,
			Longitude: row.Longitude, Latitude: row.Latitude, Zone: row.Zone, Currency: row.Currency,
			ExpiresOn: expiresOn, ExpiresAt: expiresAt, Message: row.Message, CreatedBy: who(ctx)}
		// A revision already made (the one revision a quote has, or its number's next) inserts nothing.
		if _, err := q.InsertQuote(ctx, params); errors.Is(err, pgx.ErrNoRows) {
			return huma.Error409Conflict("This quote has been revised already: change its revision instead.")
		} else if err != nil {
			return err
		}
		lines, err := q.QuoteLines(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		for _, l := range lines {
			if err := q.InsertLine(ctx, store.InsertLineParams{ID: uuid.NewV7(), QuoteID: next, Position: l.Position,
				ItemID: l.ItemID, Name: l.Name, Description: l.Description, Kind: l.Kind, Billing: l.Billing,
				Quantity: l.Quantity, Unit: l.Unit, UnitPriceAmount: l.UnitPriceAmount, Currency: l.Currency,
				TaxBehavior: l.TaxBehavior, TaxCode: l.TaxCode, Duration: l.Duration, Recurrence: l.Recurrence,
				Per: l.Per, InitialLocal: l.InitialLocal, InitialAmount: l.InitialAmount}); err != nil {
				return err
			}
		}
		// The quote it's made from changes too, its revision being made: its version moves, so a copy learns it.
		if _, err := q.TouchQuote(ctx, store.TouchQuoteParams{UpdatedBy: who(ctx), ID: id}); err != nil {
			return err
		}
		v, err = load(ctx, q, next)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(http.StatusCreated, v)
}

type changeStatusInput struct {
	httpapi.InWorkspace
	QuoteID typeid.QuoteID `path:"quoteId" doc:"The quote's ID."`
	httpapi.Precondition
	Body struct {
		Status string `json:"status" enum:"void" doc:"What it becomes: void, withdrawn." example:"void"`
		Reason string `json:"reason" minLength:"1" maxLength:"1000" doc:"Why, kept on the quote." example:"Sent to the wrong customer."`
	}
}

func (s *Service) changeStatus(ctx context.Context, in *changeStatusInput) (*quoteOutput, error) {
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" {
		return nil, httpapi.Invalid("body.reason", "is required")
	}
	id := in.QuoteID.UUID()
	var v view
	err := s.write(ctx, id, in.Precondition, func(_ pgx.Tx, q *store.Queries, row store.QuotesQuote) error {
		switch st := status(row, s.now()); st {
		case StatusSent, StatusDeclined, StatusExpired:
		case StatusDraft:
			return huma.Error409Conflict("This quote is a draft: delete it instead.")
		default:
			return huma.Error409Conflict("This quote is " + st + ", so it can't be voided.")
		}
		if _, err := q.Decide(ctx, store.DecideParams{Status: StatusVoid, DeclineReason: row.DeclineReason,
			VoidReason: reason, UpdatedBy: who(ctx), ID: id}); err != nil {
			return err
		}
		var err error
		v, err = load(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(http.StatusOK, v)
}
