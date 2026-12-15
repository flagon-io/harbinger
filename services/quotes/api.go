package quotes

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// MaxLines is the most lines a quote has.
const MaxLines = 100

func (s *Service) registerQuotes(api huma.API) {
	read, write := auth.Workspace(scope.QuotesRead), auth.Workspace(scope.QuotesWrite)
	app := httpapi.Extensions(httpapi.App(App), httpapi.Tool())
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-quote", Method: http.MethodPost, Path: quotesPath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("quotes.quote:create", app), DefaultStatus: http.StatusCreated,
		Summary: "Create a quote",
		Description: "Makes a draft quote: who it's for (`customer_id`, with one of its places as `place_id`, or " +
			"`contact_id` for someone who isn't a customer yet), and what it offers as `lines`, each a catalog item " +
			"at the item's price now, or at a `unit_price` of your own in the item's currency and unit. A line is " +
			"`one_time` (done once, which accepting makes a job when Field service is installed) or `recurring`, " +
			"with its `recurrence`, what its amount is the price of (`per`: each `visit`, or a period, P1M, P3M, " +
			"P6M or P1Y) and an optional first visit at a price of its own (`initial`); accepting makes each " +
			"recurring line an agreement. Dates and schedules are read in `zone` (UTC unless sent); it may be " +
			"accepted until the end of `expires_on` there (30 days from today unless sent). It has no number until " +
			"it's sent. Send `id` to give it the ID you made (a `quote_` TypeID over a UUIDv7): the same create sent " +
			"again answers 200 with it, and an ID taken by anything else is 409. Send an `Idempotency-Key` to retry " +
			"safely. Answers 201 with the quote.",
	}), s.createQuote)
	huma.Register(api, huma.Operation{
		OperationID: "list-quotes", Method: http.MethodGet, Path: quotesPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("quotes.quote:read", app),
		Summary:    "List quotes",
		Description: "The workspace's quotes, newest first, a page at a time, each with its lines and totals. " +
			"`status` keeps those in one status (`expired` for sent ones past their expiry), `customer_id` one " +
			"customer's, `number` every revision of one number, and `q` those whose title, number or customer's " +
			"name has it, case aside. Use it for \"which quotes are still out\". Reads only; changes nothing.",
	}, s.listQuotes)
	huma.Register(api, huma.Operation{
		OperationID: "get-quote", Method: http.MethodGet, Path: quotePath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("quotes.quote:read", app),
		Summary:    "Get a quote",
		Description: "One of the workspace's quotes, with its lines and totals, its acceptance and signature once " +
			"accepted, what accepting made, and the `version` to send in `If-Match`. Any other, another " +
			"workspace's included, is 404. Reads only; changes nothing.",
	}, s.getQuote)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-quote", Method: http.MethodPatch, Path: quotePath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("quotes.quote:edit", app),
		Summary:    "Change a draft quote",
		Description: "Changes only the fields sent, as a JSON merge patch, of a draft: its title, message, zone, " +
			"expiry, who it's for, or its `lines`, which replace every line (send a line's `id` to keep it). A " +
			"quote that's been sent can't change: revise it (`POST /quotes/{quoteId}/revisions`), which is 409 " +
			"here. Send `If-Match` with the version you saw to be refused (412) if it changed since, and an " +
			"`Idempotency-Key` to retry safely. Answers with the quote.",
	}), s.updateQuote)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-quote", Method: http.MethodDelete, Path: quotePath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("quotes.quote:delete", app), DefaultStatus: http.StatusNoContent,
		Summary: "Delete a draft quote",
		Description: "Deletes a draft. A quote that's been sent keeps its number and its record: void it " +
			"instead (`POST /quotes/{quoteId}/status-changes`), which is 409 here. Idempotent: one already gone is " +
			"204 too. Send `If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.deleteQuote)
	huma.Register(api, huma.Operation{
		OperationID: "list-quote-changes", Method: http.MethodGet, Path: quotesPath + "/changes", Tags: tags,
		Security:   read,
		Extensions: httpapi.Permission("quotes.quote:read", httpapi.App(App), httpapi.NotTool(httpapi.ChangesFeed)),
		Summary:    "List what changed in the quotes",
		Description: "Every quote made, changed or deleted since the cursor, in the order the changes happened, " +
			"each once, as it is now: one deleted is its tombstone, with `deleted_at` set. For keeping a copy: " +
			"start with no cursor, then follow `Link`, on every page: an empty page means you're caught up. A " +
			"quote expiring is no change: its status is worked out as it's read. Reads only; changes nothing.",
	}, s.quoteChanges)
}

type quoteInput struct {
	httpapi.InWorkspace
	QuoteID typeid.QuoteID `path:"quoteId" doc:"The quote's ID."`
}

type writeQuoteInput struct {
	httpapi.InWorkspace
	QuoteID typeid.QuoteID `path:"quoteId" doc:"The quote's ID."`
	httpapi.Precondition
}

type quoteOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The quote's version, quoted: send it in If-Match."`
	Body   Quote
}

type createQuoteInput struct {
	httpapi.InWorkspace
	Body quoteBody
}

type quoteBody struct {
	ID         *typeid.QuoteID    `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a quote_ TypeID over a UUIDv7. One is made if it's left out."`
	Title      string             `json:"title" minLength:"1" maxLength:"200" doc:"What it's for, in a line." example:"Quarterly maintenance plan"`
	CustomerID *typeid.CustomerID `json:"customer_id,omitempty" required:"false" doc:"Who it's for: a customer_ TypeID, from the Customers app. Send this or contact_id."`
	PlaceID    *typeid.PlaceID    `json:"place_id,omitempty" required:"false" doc:"Where the work is: one of the customer's places, a place_ TypeID. A quote with recurring lines needs one to be sent."`
	ContactID  *typeid.ContactID  `json:"contact_id,omitempty" required:"false" doc:"Who it's for, when they aren't a customer yet: a contact_ TypeID, from the Contacts app."`
	Zone       string             `json:"zone,omitempty" required:"false" maxLength:"64" doc:"The IANA zone its dates and schedules are read in: UTC unless sent, or the recurring lines' when they have one." example:"America/New_York"`
	ExpiresOn  string             `json:"expires_on,omitempty" required:"false" format:"date" doc:"The last day it may be accepted, in its zone: 30 days from today unless sent." example:"2027-01-31"`
	Message    string             `json:"message,omitempty" required:"false" maxLength:"5000" doc:"A note to the customer, shown with the quote." example:"Thanks for having us out. Here's the plan we talked about."`
	Lines      []lineBody         `json:"lines,omitempty" required:"false" maxItems:"100" doc:"What it offers, in order."`
}

type updateQuoteInput struct {
	httpapi.InWorkspace
	QuoteID typeid.QuoteID `path:"quoteId" doc:"The quote's ID."`
	httpapi.Precondition
	Body struct {
		Title      httpapi.Patch[string]     `json:"title" required:"false" minLength:"1" maxLength:"200" doc:"What it's for." example:"Quarterly maintenance plan, two units"`
		Message    httpapi.Patch[string]     `json:"message" required:"false" maxLength:"5000" doc:"A note to the customer; null clears it." example:"Updated with the second unit."`
		Zone       httpapi.Patch[string]     `json:"zone" required:"false" maxLength:"64" doc:"The IANA zone its dates and schedules are read in." example:"America/New_York"`
		ExpiresOn  httpapi.Patch[string]     `json:"expires_on" required:"false" format:"date" doc:"The last day it may be accepted; null for 30 days from today." example:"2027-02-15"`
		CustomerID httpapi.Patch[string]     `json:"customer_id" required:"false" doc:"Another customer, a customer_ TypeID; null for none, with contact_id sent." example:"customer_01kc54x3swfmn9p7jcbnq7z2mv"`
		PlaceID    httpapi.Patch[string]     `json:"place_id" required:"false" doc:"Another of the customer's places, a place_ TypeID; null for none." example:"place_01kc54x3swfmn9p7jcbnq7z2mv"`
		ContactID  httpapi.Patch[string]     `json:"contact_id" required:"false" doc:"A contact who isn't a customer yet, a contact_ TypeID; null for none." example:"contact_01kc54x3swfmn9p7jcbnq7z2mv"`
		Lines      httpapi.Patch[[]lineBody] `json:"lines" required:"false" maxItems:"100" doc:"Every line, replacing those it has, in order; send a line's id to keep it."`
	} `contentType:"application/merge-patch+json"`
}

type listQuotesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Status     string `query:"status" enum:"draft,sent,accepted,declined,expired,void,superseded" doc:"Only quotes in this status." example:"sent"`
	CustomerID string `query:"customer_id" doc:"Only this customer's quotes: a customer_ TypeID." example:"customer_01kc54x3swfmn9p7jcbnq7z2mv"`
	Number     string `query:"number" maxLength:"40" doc:"Only the revisions of this number." example:"Q-0001"`
	Q          string `query:"q" maxLength:"200" doc:"Only those whose title, number or customer's name has this in it, case aside." example:"maintenance"`
}

type listQuotesOutput struct {
	Link string  `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Quote `nullable:"false"`
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type quoteChangesOutput struct {
	Link string        `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []QuoteChange `nullable:"false"`
}

func (s *Service) createQuote(ctx context.Context, in *createQuoteInput) (*quoteOutput, error) {
	b := in.Body
	title := strings.TrimSpace(b.Title)
	if title == "" {
		return nil, httpapi.Invalid("body.title", "is required")
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	who := who(ctx)
	params := store.InsertQuoteParams{Revision: 1, Title: title, Message: b.Message, CreateDigest: digest,
		CreatedBy: who}
	if b.ID != nil {
		id := b.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
		params.ID = &id
	}
	p, err := s.party(ctx, b.CustomerID, b.PlaceID, b.ContactID)
	if err != nil {
		return nil, err
	}
	p.fill(&params)
	zone, loc, err := quoteZone(b.Zone, b.Lines)
	if err != nil {
		return nil, err
	}
	params.Zone = zone
	if params.ExpiresOn, params.ExpiresAt, err = s.expiry(b.ExpiresOn, loc, "body.expires_on"); err != nil {
		return nil, err
	}
	lines, currency, err := s.price(ctx, b.Lines, zone, p.currency, "body.lines")
	if err != nil {
		return nil, err
	}
	params.Currency = currency
	status := http.StatusCreated
	var v view
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.InsertQuote(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is taken: by this create sent before, which answers with the quote as it is, or by another.
			have, err := q.QuoteDigest(ctx, *params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(have, digest) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			status = http.StatusOK
			v, err = load(ctx, q, *params.ID)
			if errors.Is(err, errNotFound) {
				return httpapi.IDTaken()
			}
			return err
		}
		if err != nil {
			return err
		}
		if err := insertLines(ctx, q, row.ID, lines, "body.lines"); err != nil {
			return err
		}
		v, err = load(ctx, q, row.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(status, v)
}

// answer is the quote, as an operation answers it.
func (s *Service) answer(status int, v view) (*quoteOutput, error) {
	out, err := toQuote(v, s.now())
	if err != nil {
		return nil, err
	}
	return &quoteOutput{Status: status, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

// load reads one quote, with its lines and acceptance.
func load(ctx context.Context, q *store.Queries, id uuid.UUID) (view, error) {
	row, err := q.GetQuote(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return view{}, errNotFound
	}
	if err != nil {
		return view{}, err
	}
	views, err := loadViews(ctx, q, []store.QuotesQuote{row})
	if err != nil {
		return view{}, err
	}
	return views[0], nil
}

// quoteKey is where a page of quotes starts: before this creation time and ID.
type quoteKey struct {
	Created time.Time `json:"c"`
	ID      uuid.UUID `json:"i"`
}

func (s *Service) listQuotes(ctx context.Context, in *listQuotesInput) (*listQuotesOutput, error) {
	var after quoteKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListQuotesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterCreated, params.AfterID = &after.Created, &after.ID
	}
	if in.Status != "" {
		params.Status = &in.Status
	}
	if in.CustomerID != "" {
		id, err := typeid.Decode("customer", in.CustomerID)
		if err != nil {
			return nil, httpapi.Invalid("query.customer_id", "must be a customer_ TypeID")
		}
		params.CustomerID = &id
	}
	if n := strings.TrimSpace(in.Number); n != "" {
		params.Number = &n
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Query = &q
	}
	var views []view
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.ListQuotes(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.QuotesQuote) any {
			return quoteKey{Created: r.CreatedAt, ID: r.ID}
		})
		if err != nil {
			return err
		}
		views, err = loadViews(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]Quote, 0, len(views))
	for _, v := range views {
		quote, err := toQuote(v, now)
		if err != nil {
			return nil, err
		}
		out = append(out, quote)
	}
	return &listQuotesOutput{Link: link, Body: out}, nil
}

func (s *Service) getQuote(ctx context.Context, in *quoteInput) (*quoteOutput, error) {
	var v view
	err := s.run(ctx, func(q *store.Queries) (err error) {
		v, err = load(ctx, q, in.QuoteID.UUID())
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(http.StatusOK, v)
}

// errNotDraft is the answer to changing or deleting a quote that's been sent.
var errNotDraft = huma.Error409Conflict("This quote has been sent, so it can't change: revise it for a new " +
	"version, or void it.")

func (s *Service) updateQuote(ctx context.Context, in *updateQuoteInput) (*quoteOutput, error) {
	b := in.Body
	id := in.QuoteID.UUID()
	if (b.Title.Sent && b.Title.Null) || (b.Zone.Sent && b.Zone.Null) || (b.Lines.Sent && b.Lines.Null) {
		return nil, httpapi.Invalid("body", "title, zone and lines can't be cleared")
	}
	params := store.UpdateQuoteParams{ID: id, UpdatedBy: who(ctx)}
	if b.Title.Set() {
		title := strings.TrimSpace(b.Title.Value)
		if title == "" {
			return nil, httpapi.Invalid("body.title", "is required")
		}
		params.Title = &title
	}
	if b.Message.Sent {
		message := b.Message.Value
		params.Message = &message
	}
	var v view
	err := s.write(ctx, id, in.Precondition, func(_ pgx.Tx, q *store.Queries, row store.QuotesQuote) error {
		if row.Status != StatusDraft {
			return errNotDraft
		}
		currency := row.Currency
		if b.CustomerID.Sent || b.PlaceID.Sent || b.ContactID.Sent {
			customer, place, contact, err := patchedParty(row, b.CustomerID, b.PlaceID, b.ContactID)
			if err != nil {
				return err
			}
			p, err := s.party(ctx, customer, place, contact)
			if err != nil {
				return err
			}
			p.update(&params)
			if p.currency != "" {
				currency = p.currency
			}
		}
		zone := row.Zone
		if b.Zone.Set() {
			zone = b.Zone.Value
		}
		loc, err := time.LoadLocation(zone)
		if err != nil || zone == "" || zone == "Local" {
			return httpapi.Invalid("body.zone", "isn't an IANA zone, such as America/New_York")
		}
		if zone != row.Zone {
			params.Zone = &zone
		}
		if b.ExpiresOn.Sent || zone != row.Zone {
			day := row.ExpiresOn.Format(time.DateOnly)
			if b.ExpiresOn.Sent {
				day = b.ExpiresOn.Value // "" when cleared: the default
			}
			on, at, err := s.expiry(day, loc, "body.expires_on")
			if err != nil {
				return err
			}
			params.ExpiresOn, params.ExpiresAt = &on, &at
		}
		existing, err := q.QuoteLines(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		if !b.Lines.Sent && zone != row.Zone {
			for _, l := range existing {
				if l.Billing == Recurring {
					return httpapi.Invalid("body.lines", "must be sent again with the new zone: a recurring "+
						"line's schedule is in its quote's zone")
				}
			}
		}
		if b.Lines.Sent {
			lines, lineCurrency, err := s.price(ctx, b.Lines.Value, zone, currency, "body.lines")
			if err != nil {
				return err
			}
			params.Currency = &lineCurrency
			if err := q.DeleteLines(ctx, id); err != nil {
				return err
			}
			if err := insertLines(ctx, q, id, lines, "body.lines"); err != nil {
				return err
			}
		} else if currency != row.Currency && len(existing) == 0 {
			params.Currency = &currency
		}
		if _, err := q.UpdateQuote(ctx, params); err != nil {
			return err
		}
		v, err = load(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(http.StatusOK, v)
}

// patchedParty is who a draft is for once a patch's customer_id, place_id and contact_id are applied to it.
func patchedParty(row store.QuotesQuote, customer, place, contact httpapi.Patch[string]) (*typeid.CustomerID,
	*typeid.PlaceID, *typeid.ContactID, error) {
	var c *typeid.CustomerID
	var p *typeid.PlaceID
	var k *typeid.ContactID
	if row.CustomerID != nil {
		id := typeid.CustomerID(*row.CustomerID)
		c = &id
	}
	if row.PlaceID != nil {
		id := typeid.PlaceID(*row.PlaceID)
		p = &id
	}
	if row.ContactID != nil {
		id := typeid.ContactID(*row.ContactID)
		k = &id
	}
	if customer.Sent {
		c = nil
		if customer.Set() {
			u, err := typeid.Decode("customer", customer.Value)
			if err != nil {
				return nil, nil, nil, httpapi.Invalid("body.customer_id", "must be a customer_ TypeID")
			}
			id := typeid.CustomerID(u)
			c = &id
			if !place.Sent {
				p = nil // another customer's place can't stay
			}
		}
	}
	if place.Sent {
		p = nil
		if place.Set() {
			u, err := typeid.Decode("place", place.Value)
			if err != nil {
				return nil, nil, nil, httpapi.Invalid("body.place_id", "must be a place_ TypeID")
			}
			id := typeid.PlaceID(u)
			p = &id
		}
	}
	if contact.Sent {
		k = nil
		if contact.Set() {
			u, err := typeid.Decode("contact", contact.Value)
			if err != nil {
				return nil, nil, nil, httpapi.Invalid("body.contact_id", "must be a contact_ TypeID")
			}
			id := typeid.ContactID(u)
			k = &id
		}
	}
	if c != nil && contact.Set() {
		return nil, nil, nil, httpapi.Invalid("body.contact_id", "can't be sent with a customer: send "+
			"customer_id null with it")
	}
	if c != nil {
		k = nil // a customer's quote names its customer, not a contact
	}
	return c, p, k, nil
}

func (s *Service) deleteQuote(ctx context.Context, in *writeQuoteInput) (*struct{}, error) {
	id := in.QuoteID.UUID()
	err := s.write(ctx, id, in.Precondition, func(_ pgx.Tx, q *store.Queries, row store.QuotesQuote) error {
		if row.Status != StatusDraft {
			return errNotDraft
		}
		return q.DeleteQuote(ctx, store.DeleteQuoteParams{ID: id, UpdatedBy: who(ctx)})
	})
	if errors.Is(err, errNotFound) {
		return nil, nil // idempotent: already gone, never there, or another workspace's, alike
	}
	return nil, err
}

func (s *Service) quoteChanges(ctx context.Context, in *changesInput) (*quoteChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.QuoteChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var views []view
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.QuoteChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.QuotesQuote) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		if err != nil {
			return err
		}
		views, err = loadViews(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]QuoteChange, 0, len(views))
	for _, v := range views {
		quote, err := toQuote(v, now)
		if err != nil {
			return nil, err
		}
		out = append(out, QuoteChange{Quote: quote, DeletedAt: v.row.DeletedAt})
	}
	return &quoteChangesOutput{Link: link, Body: out}, nil
}
