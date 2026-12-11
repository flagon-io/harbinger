package quotes

import (
	"context"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// A quote's statuses. Expired is never stored: it's a sent quote past its expiry, worked out as it's read.
const (
	StatusDraft      = "draft"
	StatusSent       = "sent"
	StatusAccepted   = "accepted"
	StatusDeclined   = "declined"
	StatusExpired    = "expired"
	StatusVoid       = "void"
	StatusSuperseded = "superseded"
)

// How a line is billed.
const (
	OneTime   = "one_time"
	Recurring = "recurring"
)

// How making what an accepted quote sold went.
const (
	FulfilmentPending = "pending"
	FulfilmentDone    = "done"
	FulfilmentFailed  = "failed"
)

// Quote is a priced offer to a customer: one revision of its number.
type Quote struct {
	ID              typeid.QuoteID    `json:"id" doc:"The quote's ID."`
	Number          *string           `json:"number" doc:"Its number, given when it's first sent, gapless in the workspace and kept by every revision; null while a first draft." example:"Q-0001"`
	Revision        int32             `json:"revision" doc:"Which revision of its number it is: 1, then one more each time a sent quote is revised." example:"1"`
	SupersedesID    *typeid.QuoteID   `json:"supersedes_id" doc:"The revision it was made from, which sending it supersedes; null for a first."`
	Title           string            `json:"title" doc:"What it's for, in a line." example:"Quarterly maintenance plan"`
	Status          string            `json:"status" enum:"draft,sent,accepted,declined,expired,void,superseded" doc:"Where it is: draft (being written), sent (waiting for the customer), accepted, declined, expired (sent, and past its expiry), void (withdrawn), or superseded (a later revision was sent)." example:"sent"`
	Customer        QuoteCustomer     `json:"customer" doc:"Who it's for, as named when it was set."`
	ContactID       *typeid.ContactID `json:"contact_id" doc:"The contact it's for, from the Contacts app, when it's for someone who isn't a customer yet; null otherwise."`
	Place           *QuotePlace       `json:"place" doc:"Where the work is: one of the customer's places, as it was when set; null for none."`
	Zone            string            `json:"zone" doc:"The IANA zone its dates and schedules are read in." example:"America/New_York"`
	Currency        string            `json:"currency" doc:"The currency every line is priced in, ISO 4217." example:"USD"`
	ExpiresOn       string            `json:"expires_on" format:"date" doc:"The last day it may be accepted, in its zone." example:"2027-01-31"`
	Message         string            `json:"message" doc:"A note to the customer, shown with the quote." example:"Thanks for having us out. Here's the plan we talked about."`
	Lines           []QuoteLine       `json:"lines" nullable:"false" doc:"What it offers, in order, each at the price it had when set."`
	Totals          Totals            `json:"totals" doc:"What it comes to: paid once, and what recurs. Before tax."`
	SentAt          *time.Time        `json:"sent_at" doc:"When it was last sent, in UTC; null before." example:"2026-12-10T15:00:00Z"`
	SentTo          *string           `json:"sent_to" doc:"The address it was last sent to; null when its link was handed over another way." example:"avery@example.com"`
	DecidedAt       *time.Time        `json:"decided_at" doc:"When it was accepted, declined, voided or superseded, in UTC; null while it's open." example:"2026-12-11T10:00:00Z"`
	DeclineReason   *string           `json:"decline_reason" doc:"Why the customer declined, if they said; null otherwise." example:"Going with a smaller plan for now."`
	VoidReason      *string           `json:"void_reason" doc:"Why it was voided; null otherwise." example:"Sent to the wrong customer."`
	Acceptance      *Acceptance       `json:"acceptance" doc:"The customer's acceptance and signature, once accepted; null otherwise."`
	JobID           *typeid.JobID     `json:"job_id" doc:"The job its one-time work became, in Field service, once accepted; null otherwise."`
	Fulfilment      *string           `json:"fulfilment" enum:"pending,done,failed" doc:"How making what it sold is going, once accepted: pending, done, or failed (see fulfilment_error); null otherwise." example:"done"`
	FulfilmentError *string           `json:"fulfilment_error" doc:"Why making what it sold failed; null otherwise." example:""`
	Version         int32             `json:"version" doc:"How many times it's been written: 1 when made. Send it in If-Match." example:"3"`
	CreatedAt       time.Time         `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt       time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
}

// QuoteChange is one entry in the quotes' changes feed: a quote as it is now, or, with deleted_at set, the tombstone
// of one deleted.
type QuoteChange struct {
	Quote
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC, for a tombstone: drop your copy. Null otherwise." example:"2026-12-11T16:00:00Z"`
}

// QuoteCustomer is who a quote is for: a customer, or a contact, by name.
type QuoteCustomer struct {
	ID   *typeid.CustomerID `json:"id" doc:"The customer, in the Customers app; null for a contact who isn't one."`
	Name string             `json:"name" doc:"Its name when it was set." example:"Avery Example"`
}

// QuotePlace is where a quote's work is, as the place was when set.
type QuotePlace struct {
	ID      typeid.PlaceID `json:"id" doc:"The place, one of the customer's in the Customers app."`
	Label   string         `json:"label" doc:"Its label when it was set." example:"Home"`
	Address Address        `json:"address" doc:"Its address when it was set."`
}

// Address is a place's address as entered (docs/engineering/time-place-money.md#addresses).
type Address struct {
	Country           string   `json:"country" doc:"ISO 3166-1 alpha-2." example:"US"`
	Lines             []string `json:"lines" nullable:"false" doc:"The street lines, in order." example:"[\"1 Example Way\"]"`
	DependentLocality string   `json:"dependent_locality" doc:"A neighborhood or district, where the country uses one." example:""`
	Locality          string   `json:"locality" doc:"The city or town." example:"Wilmington"`
	Region            string   `json:"region" doc:"The state, province or region." example:"DE"`
	PostalCode        string   `json:"postal_code" doc:"The postal code." example:"19801"`
	SortingCode       string   `json:"sorting_code" doc:"A sorting code, where the country uses one." example:""`
}

// QuoteLine is one line of a quote: an item from the catalog, how many, the price it had when set, and, for a
// recurring line, its schedule.
type QuoteLine struct {
	ID          typeid.QuoteLineID  `json:"id" doc:"The line's ID."`
	ItemID      typeid.ItemID       `json:"item_id" doc:"The catalog item it sells."`
	Name        string              `json:"name" doc:"The item's name when it was set." example:"Seasonal maintenance visit"`
	Description string              `json:"description" doc:"What the customer reads about it, beside its name." example:"A full check and clean, each quarter."`
	Kind        string              `json:"kind" enum:"service,product" doc:"A service performed or a product supplied." example:"service"`
	Billing     string              `json:"billing" enum:"one_time,recurring" doc:"Whether it's done once, on acceptance, or on a schedule, which accepting makes an agreement." example:"recurring"`
	Quantity    money.Quantity      `json:"quantity" doc:"How many, in the price's unit: for a recurring line, each time."`
	UnitPrice   money.Rate          `json:"unit_price" doc:"The price per unit when it was set, kept as it was."`
	Amount      money.Amount        `json:"amount" doc:"The quantity at the unit price, rounded once to the minor unit, before tax: for a recurring line, the price per its per."`
	TaxBehavior string              `json:"tax_behavior" enum:"exclusive,inclusive" doc:"Whether tax is added to the price or in it." example:"exclusive"`
	TaxCode     string              `json:"tax_code" doc:"The item's tax code when it was set." example:"general"`
	Duration    *int64              `json:"duration" doc:"A service's usual time per unit, in seconds; null for a product." example:"5400"`
	Recurrence  *recurrence.Rule    `json:"recurrence" doc:"A recurring line's schedule: its visits; null for a one-time line."`
	Per         *string             `json:"per" enum:"visit,P1M,P3M,P6M,P1Y" doc:"What a recurring line's amount is the price of: each visit, or a month, quarter, half year or year; null for a one-time line." example:"P3M"`
	Initial     *Initial            `json:"initial" doc:"A recurring line's first visit apart from the rest, at its own time and price; null for none."`
	AgreementID *typeid.AgreementID `json:"agreement_id" doc:"The agreement a recurring line became, once accepted; null otherwise."`
}

// Initial is a recurring line's first visit, at its own time and price: a start-up fee, paid once.
type Initial struct {
	At    LocalTime    `json:"at" doc:"When it is, a wall-clock time in the quote's zone."`
	Price money.Amount `json:"price" doc:"Its price, in the quote's currency."`
}

// LocalTime is a wall-clock time in an IANA zone.
type LocalTime struct {
	Local string `json:"local" doc:"The wall-clock time, with no offset." example:"2027-01-05T09:00:00"`
	Zone  string `json:"zone" doc:"The IANA zone it's in." example:"America/New_York"`
}

// Totals are what a quote comes to: what's paid once (its one-time lines and its recurring lines' first visits), and
// what recurs, one entry for each per.
type Totals struct {
	OneTime   money.Amount     `json:"one_time" doc:"What's paid once: the one-time lines, and the recurring lines' first visits."`
	Recurring []RecurringTotal `json:"recurring" nullable:"false" doc:"What recurs, by what it's the price of, in the order the lines name them."`
}

// RecurringTotal is the recurring lines' amounts of one per, added up.
type RecurringTotal struct {
	Amount   int64  `json:"amount" doc:"The amount, in the currency's minor unit." example:"14900"`
	Currency string `json:"currency" doc:"ISO 4217." example:"USD"`
	Per      string `json:"per" enum:"visit,P1M,P3M,P6M,P1Y" doc:"What it's the price of." example:"P3M"`
}

// Acceptance is a customer's acceptance of a quote, as evidence: what they typed and drew, what they agreed to, and
// when and from where.
type Acceptance struct {
	SignedName     string            `json:"signed_name" doc:"The name they typed." example:"Avery Example"`
	Signature      string            `json:"signature" doc:"The signature they drew, as a PNG's data URL." example:"data:image/png;base64,iVBORw0KGgo="`
	AcceptedAt     time.Time         `json:"accepted_at" doc:"When, by the server's clock, in UTC." example:"2026-12-11T10:00:00Z"`
	IPAddress      *string           `json:"ip_address" doc:"The address it came from; null when it isn't known." example:"203.0.113.7"`
	IPLocation     *IPLocation       `json:"ip_location" doc:"Where the address is, approximately, from the server's GeoIP database when it was accepted: where its network says it is, not where the person was. Null when it couldn't be placed."`
	UserAgent      string            `json:"user_agent" doc:"The browser, as it named itself." example:"Mozilla/5.0"`
	DocumentSHA256 string            `json:"document_sha256" doc:"The SHA-256, in hex, of the quote as it was shown to them." example:"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	ConsentVersion string            `json:"consent_version" doc:"The version of the consent they agreed to." example:"2026-12-11"`
	Consent        *GivenConsent     `json:"consent" doc:"Their consent to electronic records, its own record, given before the acceptance relying on it; null for an acceptance made before consent was kept apart."`
	Documents      *AcceptedDocument `json:"documents" doc:"The quote as they saw it and as they signed it, rendered as PDFs and kept in Files, write-once, with their hashes; null until they're kept, just after accepting."`
}

// IPLocation is where an address's network is, approximately.
type IPLocation struct {
	Country string  `json:"country" doc:"The country, ISO 3166-1 alpha-2." example:"US"`
	Region  *string `json:"region" nullable:"true" doc:"The region, by its English name; null when it isn't known." example:"California"`
	City    *string `json:"city" nullable:"true" doc:"The city, by its English name; null when it isn't known." example:"San Francisco"`
}

// GivenConsent is consent to electronic records as it was given: the text shown, its version, where, when and from
// what.
type GivenConsent struct {
	Version    string      `json:"version" doc:"The version of the text they agreed to." example:"2026-12-11"`
	Text       string      `json:"text" doc:"The text as it was shown to them, the seller's name in it." example:"By typing my name and signing, I accept this quote..."`
	Channel    string      `json:"channel" enum:"quote_link" doc:"Where it was shown and given: the quote's link, opened in their browser." example:"quote_link"`
	GivenAt    time.Time   `json:"given_at" doc:"When, by the server's clock, in UTC." example:"2026-12-11T10:00:00Z"`
	IPAddress  *string     `json:"ip_address" doc:"The address it came from; null when it isn't known." example:"203.0.113.7"`
	IPLocation *IPLocation `json:"ip_location" doc:"Where the address is, approximately, from the server's GeoIP database when it was given. Null when it couldn't be placed."`
	UserAgent  string      `json:"user_agent" doc:"The browser, as it named itself." example:"Mozilla/5.0"`
}

// AcceptedDocument is an acceptance's rendered documents: the quote as shown, and as signed, each a write-once file.
type AcceptedDocument struct {
	ContentType     string        `json:"content_type" doc:"The files' type: a PDF, archival and accessible (PDF/A-2a and PDF/UA-1)." example:"application/pdf"`
	TemplateVersion string        `json:"template_version" doc:"The version of the template they were rendered with." example:"2026-12-11"`
	PresentedFileID typeid.FileID `json:"presented_file_id" doc:"The quote as it was shown, before signing: a file in Files."`
	PresentedSHA256 string        `json:"presented_sha256" doc:"Its SHA-256, in hex." example:"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	SignedFileID    typeid.FileID `json:"signed_file_id" doc:"The quote as signed, with the name, the time and the signature: a file in Files."`
	SignedSHA256    string        `json:"signed_sha256" doc:"Its SHA-256, in hex." example:"60303ae22b998861bce3b28f33eec1be758a213c86c93c076dbe9f558c11c752"`
	KeptAt          time.Time     `json:"kept_at" doc:"When they were kept, in UTC." example:"2026-12-11T10:00:05Z"`
}

// view is a quote as stored, with its lines and its acceptance, the consent it relied on and its kept documents.
type view struct {
	row        store.QuotesQuote
	lines      []store.QuoteLinesRow
	acceptance *store.QuotesAcceptance
	consent    *store.QuotesConsent
	document   *store.QuotesDocument
}

// loadViews reads the quotes' lines and acceptances.
func loadViews(ctx context.Context, q *store.Queries, rows []store.QuotesQuote) ([]view, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	lines, err := q.QuoteLines(ctx, ids)
	if err != nil {
		return nil, err
	}
	accepted, err := q.Acceptances(ctx, ids)
	if err != nil {
		return nil, err
	}
	byQuote := map[uuid.UUID][]store.QuoteLinesRow{}
	for _, l := range lines {
		byQuote[l.QuoteID] = append(byQuote[l.QuoteID], l)
	}
	acceptances := map[uuid.UUID]*store.QuotesAcceptance{}
	var consentIDs []uuid.UUID
	for i := range accepted {
		acceptances[accepted[i].QuoteID] = &accepted[i]
		if id := accepted[i].ConsentID; id != nil {
			consentIDs = append(consentIDs, *id)
		}
	}
	consents := map[uuid.UUID]*store.QuotesConsent{}
	documents := map[uuid.UUID]*store.QuotesDocument{}
	if len(accepted) > 0 {
		given, err := q.Consents(ctx, consentIDs)
		if err != nil {
			return nil, err
		}
		for i := range given {
			consents[given[i].ID] = &given[i]
		}
		kept, err := q.Documents(ctx, ids)
		if err != nil {
			return nil, err
		}
		for i := range kept {
			documents[kept[i].AcceptanceID] = &kept[i]
		}
	}
	out := make([]view, 0, len(rows))
	for _, r := range rows {
		v := view{row: r, lines: byQuote[r.ID], acceptance: acceptances[r.ID]}
		if a := v.acceptance; a != nil {
			v.document = documents[a.ID]
			if a.ConsentID != nil {
				v.consent = consents[*a.ConsentID]
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// status is a quote's status as read at now: a sent quote past its expiry is expired.
func status(r store.QuotesQuote, now time.Time) string {
	if r.Status == StatusSent && !now.Before(r.ExpiresAt) {
		return StatusExpired
	}
	return r.Status
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// toQuote is a quote as the API answers it, at now.
func toQuote(v view, now time.Time) (Quote, error) {
	r := v.row
	out := Quote{ID: typeid.QuoteID(r.ID), Number: r.Number, Revision: r.Revision, Title: r.Title,
		Status: status(r, now), Customer: QuoteCustomer{Name: r.CustomerName}, Zone: r.Zone, Currency: r.Currency,
		ExpiresOn: r.ExpiresOn.Format(time.DateOnly), Message: r.Message, SentTo: nonEmpty(r.SentTo),
		DeclineReason: nonEmpty(r.DeclineReason), VoidReason: nonEmpty(r.VoidReason), Fulfilment: r.Fulfilment,
		FulfilmentError: nonEmpty(r.FulfilmentError), Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC()}
	if r.SupersedesID != nil {
		id := typeid.QuoteID(*r.SupersedesID)
		out.SupersedesID = &id
	}
	if r.CustomerID != nil {
		id := typeid.CustomerID(*r.CustomerID)
		out.Customer.ID = &id
	}
	if r.ContactID != nil {
		id := typeid.ContactID(*r.ContactID)
		out.ContactID = &id
	}
	if r.PlaceID != nil {
		out.Place = &QuotePlace{ID: typeid.PlaceID(*r.PlaceID), Label: r.PlaceLabel}
		if err := readAddress(r.Address, &out.Place.Address); err != nil {
			return out, err
		}
	}
	if r.SentAt != nil {
		at := r.SentAt.UTC()
		out.SentAt = &at
	}
	if r.DecidedAt != nil {
		at := r.DecidedAt.UTC()
		out.DecidedAt = &at
	}
	if r.JobID != nil {
		id := typeid.JobID(*r.JobID)
		out.JobID = &id
	}
	lines, totals, err := toLines(v.lines, r.Currency, r.Zone)
	if err != nil {
		return out, err
	}
	out.Lines, out.Totals = lines, totals
	if a := v.acceptance; a != nil {
		out.Acceptance = &Acceptance{SignedName: a.SignedName, Signature: a.Signature, AcceptedAt: a.AcceptedAt.UTC(),
			UserAgent: a.UserAgent, DocumentSHA256: hex.EncodeToString(a.DocumentSha256),
			ConsentVersion: a.ConsentVersion}
		if a.IpAddress != nil {
			ip := a.IpAddress.String()
			out.Acceptance.IPAddress = &ip
		}
		if a.IpCountry != nil {
			out.Acceptance.IPLocation = &IPLocation{Country: *a.IpCountry, Region: a.IpRegion, City: a.IpCity}
		}
		if c := v.consent; c != nil {
			out.Acceptance.Consent = &GivenConsent{Version: c.Version, Text: c.Text, Channel: c.Channel,
				GivenAt: c.GivenAt.UTC(), UserAgent: c.UserAgent}
			if c.IpAddress != nil {
				ip := c.IpAddress.String()
				out.Acceptance.Consent.IPAddress = &ip
			}
			if c.IpCountry != nil {
				out.Acceptance.Consent.IPLocation = &IPLocation{Country: *c.IpCountry, Region: c.IpRegion,
					City: c.IpCity}
			}
		}
		if d := v.document; d != nil {
			out.Acceptance.Documents = &AcceptedDocument{ContentType: d.ContentType,
				TemplateVersion: d.TemplateVersion, PresentedFileID: typeid.FileID(d.PresentedFileID),
				PresentedSHA256: hex.EncodeToString(d.PresentedSha256), SignedFileID: typeid.FileID(d.SignedFileID),
				SignedSHA256: hex.EncodeToString(d.SignedSha256), KeptAt: d.KeptAt.UTC()}
		}
	}
	return out, nil
}

func readAddress(raw []byte, a *Address) error {
	if len(raw) == 0 {
		a.Lines = []string{}
		return nil
	}
	if err := json.Unmarshal(raw, a); err != nil {
		return err
	}
	if a.Lines == nil {
		a.Lines = []string{}
	}
	return nil
}

// toLines turns a quote's lines into what the API answers, and adds them up.
func toLines(rows []store.QuoteLinesRow, currency, zone string) ([]QuoteLine, Totals, error) {
	out := make([]QuoteLine, 0, len(rows))
	totals := Totals{OneTime: money.Amount{Currency: currency}, Recurring: []RecurringTotal{}}
	for _, l := range rows {
		line, err := toLine(l, zone)
		if err != nil {
			return nil, totals, err
		}
		out = append(out, line)
		if line.Billing == OneTime {
			totals.OneTime.Amount += line.Amount.Amount
			continue
		}
		if line.Initial != nil {
			totals.OneTime.Amount += line.Initial.Price.Amount
		}
		found := false
		for i := range totals.Recurring {
			if totals.Recurring[i].Per == *line.Per {
				totals.Recurring[i].Amount += line.Amount.Amount
				found = true
			}
		}
		if !found {
			totals.Recurring = append(totals.Recurring, RecurringTotal{Amount: line.Amount.Amount,
				Currency: line.Amount.Currency, Per: *line.Per})
		}
	}
	return out, totals, nil
}

func toLine(l store.QuoteLinesRow, zone string) (QuoteLine, error) {
	quantity, err := money.Normalize(l.Quantity)
	if err != nil {
		return QuoteLine{}, err
	}
	price, err := money.Normalize(l.UnitPriceAmount)
	if err != nil {
		return QuoteLine{}, err
	}
	line := QuoteLine{ID: typeid.QuoteLineID(l.ID), ItemID: typeid.ItemID(l.ItemID), Name: l.Name,
		Description: l.Description, Kind: l.Kind, Billing: l.Billing,
		Quantity:    money.Quantity{Value: quantity, Unit: l.Unit},
		UnitPrice:   money.Rate{Amount: price, Currency: l.Currency, Per: l.Unit},
		TaxBehavior: l.TaxBehavior, TaxCode: l.TaxCode, Duration: l.Duration, Per: l.Per}
	if line.Amount, err = line.UnitPrice.Times(line.Quantity); err != nil {
		return QuoteLine{}, errors.Join(errors.New("quotes: pricing a line"), err)
	}
	if len(l.Recurrence) > 0 {
		var rule recurrence.Rule
		if err := json.Unmarshal(l.Recurrence, &rule); err != nil {
			return QuoteLine{}, err
		}
		if rule.Exclusions == nil {
			rule.Exclusions = []string{}
		}
		if rule.Additions == nil {
			rule.Additions = []string{}
		}
		line.Recurrence = &rule
	}
	if l.InitialLocal != nil && l.InitialAmount != nil {
		line.Initial = &Initial{At: LocalTime{Local: l.InitialLocal.Format(recurrence.LocalLayout), Zone: zone},
			Price: money.Amount{Amount: *l.InitialAmount, Currency: l.Currency}}
	}
	if l.AgreementID != nil {
		id := typeid.AgreementID(*l.AgreementID)
		line.AgreementID = &id
	}
	return line, nil
}
