package quotes

import (
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/geoip"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
	quotesclient "github.com/flagon-io/harbinger/services/quotes/client"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// ConsentVersion is the version of ConsentText a customer agrees to by accepting: a change to the text is a new
// version, so each acceptance records exactly what it agreed to.
const ConsentVersion = "2026-12-11"

// ConsentText is what a customer agrees to by accepting a quote, with the seller's name for each %[1]s: to the quote,
// to sign it electronically, and to receive its records electronically, with what consumer consent's disclosure says
// (docs/compliance/electronic-signatures#consumer-consent-comes-first in the owner's playbook): what it covers, a
// paper copy for the asking, withdrawing and what that does, and what reading and keeping the records needs.
const ConsentText = "By typing my name and signing, I accept this quote and agree to pay for what it offers on its " +
	"terms. I agree to sign electronically, and that my electronic signature is as binding as one on paper. I agree " +
	"to receive this quote, its signed copy and the records of this purchase electronically from %[1]s. I can ask " +
	"%[1]s for a paper copy at any time, and withdraw this consent by telling them, after which they send me paper " +
	"records; withdrawing doesn't undo what I've signed. Reading and keeping these records needs a web browser and " +
	"a way to save or print a page."

// consentText is ConsentText as a quote from seller shows it.
func consentText(seller string) string { return fmt.Sprintf(ConsentText, seller) }

// ConsentChannel is where consent to electronic records is given today: on the quote's link, opened in the
// customer's own browser.
const ConsentChannel = "quote_link"

// MaxSignature is the most a drawn signature may be, as a PNG's data URL.
const MaxSignature = 200 * 1024

// The statuses of a quote as its link shows it.
const (
	PublicOpen      = "open"
	PublicWithdrawn = "withdrawn"
)

func (s *Service) registerLinks(api huma.API) {
	link := []string{"Quotes"}
	huma.Register(api, huma.Operation{
		OperationID: "get-quote-link", Method: http.MethodGet, Path: linkPath, Tags: link,
		Summary: "Open a quote's link",
		Description: "The quote a link names, as its customer sees it, with no sign-in: who it's from, what it " +
			"offers and what it comes to, until when it may be accepted, and the consent accepting it agrees to. " +
			"A link is the quote's latest send's: an earlier one, one whose quote was voided or superseded by a " +
			"revision, or one that's mistyped, is 404, as is one whose workspace no longer has Quotes. Reads only; " +
			"changes nothing.",
	}, s.getLink)
	huma.Register(api, huma.Operation{
		OperationID: "accept-quote", Method: http.MethodPost, Path: linkPath + "/acceptances", Tags: link,
		Summary: "Accept a quote",
		Description: "Accepts the quote a link names, with no sign-in: the customer's name as they typed it, the " +
			"signature they drew (a PNG's data URL, at most 200 KB), and the `consent_version` they agreed to, the " +
			"link's own (409 when it's changed since they opened it). It's kept as evidence with the time, the " +
			"address it came from and the browser, and the SHA-256 of the quote as they were shown it; their " +
			"consent to electronic records is kept as its own record, first. Just after, the quote as shown and " +
			"as signed is rendered as a PDF and kept in Files, write-once, and accepting makes an agreement for each " +
			"recurring line and a job for the one-time work. A quote " +
			"that's declined, expired or withdrawn is 409; one accepted already answers as it is, changing " +
			"nothing, so retrying is safe.",
	}, s.acceptQuote)
	huma.Register(api, huma.Operation{
		OperationID: "decline-quote", Method: http.MethodPost, Path: linkPath + "/declines", Tags: link,
		Summary: "Decline a quote",
		Description: "Declines the quote a link names, with no sign-in, saying why if the customer wishes. The " +
			"seller may revise it and send it again. A quote that's accepted, expired or withdrawn is 409; one " +
			"declined already answers as it is, changing nothing, so retrying is safe.",
	}, s.declineQuote)
}

// LinkToken is a quote link's token, in its path: exported, so the operations embedding it read it.
type LinkToken struct {
	Token string `path:"quoteLinkId" minLength:"16" maxLength:"256" pattern:"^[A-Za-z0-9_-]+$" doc:"The link's token, from the link the quote was sent with."`
}

// PublicQuote is a quote as its link shows it, to whoever has the link.
type PublicQuote struct {
	document
	Status     string            `json:"status" enum:"open,accepted,declined,expired,withdrawn" doc:"Where it stands: open (waiting for an answer), accepted, declined, expired, or withdrawn (voided, or replaced by a revision)." example:"open"`
	Acceptance *PublicAcceptance `json:"acceptance" doc:"Who accepted it, and when; null until it's accepted."`
	DecidedAt  *time.Time        `json:"decided_at" doc:"When it was accepted, declined or withdrawn, in UTC; null while it's open." example:"2026-12-11T10:00:00Z"`
}

// document is a quote as its customer is shown it to accept: what accepting it agrees to, hashed as evidence.
type document struct {
	Number       *string      `json:"number" doc:"Its number." example:"Q-0001"`
	Revision     int32        `json:"revision" doc:"Which revision of its number it is." example:"1"`
	Title        string       `json:"title" doc:"What it's for." example:"Quarterly maintenance plan"`
	Message      string       `json:"message" doc:"The seller's note." example:"Thanks for having us out."`
	From         string       `json:"from" doc:"Who it's from: the workspace's name when it was sent." example:"Example Home Services"`
	CustomerName string       `json:"customer_name" doc:"Who it's for." example:"Avery Example"`
	Address      *Address     `json:"address" doc:"Where the work is; null for none."`
	Currency     string       `json:"currency" doc:"Its currency, ISO 4217." example:"USD"`
	Lines        []PublicLine `json:"lines" nullable:"false" doc:"What it offers, in order."`
	Totals       Totals       `json:"totals" doc:"What it comes to: paid once, and what recurs. Before tax."`
	ExpiresOn    string       `json:"expires_on" format:"date" doc:"The last day it may be accepted, in its zone." example:"2027-01-31"`
	Zone         string       `json:"zone" doc:"The IANA zone its dates and schedules are read in." example:"America/New_York"`
	Consent      Consent      `json:"consent" doc:"What accepting it agrees to."`
}

// PublicLine is a quote's line as its customer is shown it.
type PublicLine struct {
	Name        string           `json:"name" doc:"What it is." example:"Seasonal maintenance visit"`
	Description string           `json:"description" doc:"More about it." example:"A full check and clean, each quarter."`
	Billing     string           `json:"billing" enum:"one_time,recurring" doc:"Done once, or on a schedule." example:"recurring"`
	Quantity    money.Quantity   `json:"quantity" doc:"How many, in the price's unit."`
	UnitPrice   money.Rate       `json:"unit_price" doc:"The price per unit."`
	Amount      money.Amount     `json:"amount" doc:"The quantity at the unit price: for a recurring line, the price per its per."`
	Recurrence  *recurrence.Rule `json:"recurrence" doc:"A recurring line's schedule; null for a one-time line."`
	Per         *string          `json:"per" enum:"visit,P1M,P3M,P6M,P1Y" doc:"What a recurring line's amount is the price of; null for a one-time line." example:"P3M"`
	Initial     *Initial         `json:"initial" doc:"A recurring line's first visit, at its own time and price; null for none."`
}

// Consent is what accepting a quote agrees to, by version.
type Consent struct {
	Version string `json:"version" doc:"Its version: send it back to accept." example:"2026-12-10"`
	Text    string `json:"text" doc:"What it says." example:"By typing my name and signing, I accept this quote..."`
}

// PublicAcceptance is who accepted a quote, and when, as its link shows it.
type PublicAcceptance struct {
	SignedName string    `json:"signed_name" doc:"The name they typed." example:"Avery Example"`
	AcceptedAt time.Time `json:"accepted_at" doc:"When, in UTC." example:"2026-12-11T10:00:00Z"`
}

type publicOutput struct {
	Body PublicQuote
}

// publicStatus is where a quote stands as its link shows it, at now.
func publicStatus(r store.QuotesQuote, now time.Time) string {
	switch st := status(r, now); st {
	case StatusSent:
		return PublicOpen
	case StatusVoid, StatusSuperseded, StatusDraft:
		return PublicWithdrawn
	default:
		return st
	}
}

// toDocument is a quote as its customer is shown it to accept.
func toDocument(v view) (document, error) {
	r := v.row
	d := document{Number: r.Number, Revision: r.Revision, Title: r.Title, Message: r.Message, From: r.SellerName,
		CustomerName: r.CustomerName, Currency: r.Currency, ExpiresOn: r.ExpiresOn.Format(time.DateOnly),
		Zone: r.Zone, Consent: Consent{Version: ConsentVersion, Text: consentText(r.SellerName)}}
	if r.PlaceID != nil {
		d.Address = &Address{}
		if err := readAddress(r.Address, d.Address); err != nil {
			return d, err
		}
	}
	lines, totals, err := toLines(v.lines, r.Currency, r.Zone)
	if err != nil {
		return d, err
	}
	d.Lines, d.Totals = make([]PublicLine, 0, len(lines)), totals
	for _, l := range lines {
		d.Lines = append(d.Lines, PublicLine{Name: l.Name, Description: l.Description, Billing: l.Billing,
			Quantity: l.Quantity, UnitPrice: l.UnitPrice, Amount: l.Amount, Recurrence: l.Recurrence, Per: l.Per,
			Initial: l.Initial})
	}
	return d, nil
}

// digest is the SHA-256 of the document as JSON, its keys in a fixed order: what the customer was shown, as evidence.
func (d document) digest() ([]byte, error) {
	b, err := json.Marshal(d, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

func toPublic(v view, now time.Time) (PublicQuote, error) {
	d, err := toDocument(v)
	if err != nil {
		return PublicQuote{}, err
	}
	out := PublicQuote{document: d, Status: publicStatus(v.row, now)}
	if v.row.DecidedAt != nil {
		at := v.row.DecidedAt.UTC()
		out.DecidedAt = &at
	}
	if a := v.acceptance; a != nil {
		out.Acceptance = &PublicAcceptance{SignedName: a.SignedName, AcceptedAt: a.AcceptedAt.UTC()}
	}
	return out, nil
}

// errNoLink is the answer for a link that names no quote: mistyped, stopped, or its workspace's Quotes gone, alike.
var errNoLink = huma.Error404NotFound("This link doesn't open a quote. It may have been replaced by a newer one: " +
	"ask whoever sent it for the latest.")

// atLink runs fn on the quote a link's token names, locked, in its workspace's transaction: the workspace is in the
// token, and the quote found by the token's hash. With the workspace no longer having Quotes, it's errNoLink.
func (s *Service) atLink(ctx context.Context, token string,
	fn func(tx pgx.Tx, q *store.Queries, workspace uuid.UUID, v view) error) error {
	ws, hash, ok := readToken(token)
	if !ok {
		return errNoLink
	}
	installed, err := s.apps.Installed(ctx, ws, App)
	if err != nil {
		return err
	}
	if !installed {
		return errNoLink
	}
	return database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.QuoteByLink(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoLink
		}
		if err != nil {
			return err
		}
		views, err := loadViews(ctx, q, []store.QuotesQuote{row})
		if err != nil {
			return err
		}
		return fn(tx, q, ws, views[0])
	})
}

func (s *Service) getLink(ctx context.Context, in *LinkToken) (*publicOutput, error) {
	var out PublicQuote
	err := s.atLink(ctx, in.Token, func(_ pgx.Tx, _ *store.Queries, _ uuid.UUID, v view) (err error) {
		out, err = toPublic(v, s.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return &publicOutput{Body: out}, nil
}

type acceptInput struct {
	LinkToken
	UserAgent string `header:"User-Agent" doc:"The browser, kept with the acceptance as evidence."`
	Body      struct {
		SignedName     string `json:"signed_name" minLength:"1" maxLength:"200" doc:"The customer's full name, as they type it." example:"Avery Example"`
		Signature      string `json:"signature" maxLength:"204800" pattern:"^data:image/png;base64,[A-Za-z0-9+/=]+$" doc:"The signature they drew, as a PNG's data URL, at most 200 KB." example:"data:image/png;base64,iVBORw0KGgo="`
		ConsentVersion string `json:"consent_version" maxLength:"40" doc:"The version of the consent they agreed to, as the link showed it." example:"2026-12-10"`
	}
}

// errClosed is the answer to an answer for a quote that's no longer open.
func errClosed(st string) error {
	switch st {
	case StatusExpired:
		return huma.Error409Conflict("This quote has expired. Ask whoever sent it for a new one.")
	case PublicWithdrawn:
		return huma.Error409Conflict("This quote has been withdrawn. Ask whoever sent it for the latest.")
	default:
		return huma.Error409Conflict("This quote has been " + st + " already.")
	}
}

// fulfilment is what an acceptance makes: the agreement for each recurring line, and the job for the one-time work.
type fulfilment struct {
	agreements map[uuid.UUID]uuid.UUID // by line
	job        *uuid.UUID
}

func (f fulfilment) empty() bool { return len(f.agreements) == 0 && f.job == nil }

// fulfilment is what accepting v makes: an agreement for each recurring line, and a job for its one-time lines when it's a
// customer's at one of its places and the workspace has Field service. IDs are taken now, so making them again is safe.
func (s *Service) fulfilment(ctx context.Context, ws uuid.UUID, v view) (fulfilment, error) {
	f := fulfilment{agreements: map[uuid.UUID]uuid.UUID{}}
	oneTime := false
	for _, l := range v.lines {
		if l.Billing == Recurring {
			f.agreements[l.ID] = uuid.NewV7()
		} else {
			oneTime = true
		}
	}
	if oneTime && v.row.CustomerID != nil && v.row.PlaceID != nil {
		installed, err := s.apps.Installed(ctx, ws, FieldServiceApp)
		if err != nil {
			return f, err
		}
		if installed {
			id := uuid.NewV7()
			f.job = &id
		}
	}
	return f, nil
}

func (s *Service) acceptQuote(ctx context.Context, in *acceptInput) (*publicOutput, error) {
	b := in.Body
	name := strings.TrimSpace(b.SignedName)
	if name == "" {
		return nil, httpapi.Invalid("body.signed_name", "is required")
	}
	if len(b.Signature) > MaxSignature {
		return nil, httpapi.Invalid("body.signature", "is more than 200 KB")
	}
	if b.ConsentVersion != ConsentVersion {
		return nil, huma.Error409Conflict("What accepting agrees to has changed since this quote was opened: " +
			"open its link again, and read it before you accept.")
	}
	ua := in.UserAgent
	if len(ua) > 500 {
		ua = ua[:500]
	}
	var out PublicQuote
	err := s.atLink(ctx, in.Token, func(tx pgx.Tx, q *store.Queries, ws uuid.UUID, v view) error {
		now := s.now()
		switch st := publicStatus(v.row, now); st {
		case PublicOpen:
		case StatusAccepted:
			var err error
			out, err = toPublic(v, now)
			return err
		default:
			return errClosed(st)
		}
		d, err := toDocument(v)
		if err != nil {
			return err
		}
		sum, err := d.digest()
		if err != nil {
			return err
		}
		// The consent first, its own record, then the acceptance relying on it.
		consent := store.InsertConsentParams{QuoteID: v.row.ID, CustomerID: v.row.CustomerID,
			ContactID: v.row.ContactID, Version: d.Consent.Version, Text: d.Consent.Text, Channel: ConsentChannel,
			UserAgent: ua}
		if addr, ok := auth.ClientIPFrom(ctx); ok {
			consent.IpAddress = &addr
			if l, ok := geoip.Locate(s.locator, addr); ok {
				consent.IpCountry, consent.IpRegion, consent.IpCity = l.Columns()
			}
		}
		given, err := q.InsertConsent(ctx, consent)
		if err != nil {
			return err
		}
		acceptance, err := q.InsertAcceptance(ctx, store.InsertAcceptanceParams{QuoteID: v.row.ID, SignedName: name,
			Signature: b.Signature, ConsentVersion: b.ConsentVersion, DocumentSha256: sum,
			IpAddress: consent.IpAddress, IpCountry: consent.IpCountry, IpRegion: consent.IpRegion,
			IpCity: consent.IpCity, UserAgent: ua, ConsentID: &given.ID})
		if err != nil {
			return err
		}
		if err := s.queueKeep(ctx, tx, ws, acceptance); err != nil {
			return err
		}
		f, err := s.fulfilment(ctx, ws, v)
		if err != nil {
			return err
		}
		agreements := []typeid.AgreementID{}
		for _, l := range v.lines {
			id, ok := f.agreements[l.ID]
			if !ok {
				continue
			}
			agreements = append(agreements, typeid.AgreementID(id))
			if err := q.SetLineAgreement(ctx, store.SetLineAgreementParams{AgreementID: &id, ID: l.ID}); err != nil {
				return err
			}
		}
		state := FulfilmentDone
		if !f.empty() {
			state = FulfilmentPending
		}
		row, err := q.Decide(ctx, store.DecideParams{Status: StatusAccepted, Fulfilment: &state, JobID: f.job,
			ID: v.row.ID})
		if err != nil {
			return err
		}
		accepted := quotesclient.Accepted{Quote: event(row), Agreements: agreements}
		if f.job != nil {
			job := typeid.JobID(*f.job)
			accepted.Job = &job
		}
		if _, err := quotesclient.QuoteAccepted.Record(ctx, tx, s.events, typeid.QuoteID(row.ID),
			accepted); err != nil {
			return err
		}
		if !f.empty() {
			if _, err := queue.Enqueue(ctx, tx, fulfilKind, fulfilPayload{Workspace: ws, Quote: row.ID},
				jobs.Key(row.ID.String())); err != nil && !errors.Is(err, jobs.ErrDuplicate) {
				return err
			}
		}
		v, err = load(ctx, q, row.ID)
		if err != nil {
			return err
		}
		out, err = toPublic(v, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &publicOutput{Body: out}, nil
}

type declineInput struct {
	LinkToken
	Body struct {
		Reason string `json:"reason,omitempty" required:"false" maxLength:"1000" doc:"Why, if the customer wishes to say." example:"Going with a smaller plan for now."`
	}
}

func (s *Service) declineQuote(ctx context.Context, in *declineInput) (*publicOutput, error) {
	var out PublicQuote
	err := s.atLink(ctx, in.Token, func(tx pgx.Tx, q *store.Queries, _ uuid.UUID, v view) error {
		now := s.now()
		switch st := publicStatus(v.row, now); st {
		case PublicOpen:
		case StatusDeclined:
			var err error
			out, err = toPublic(v, now)
			return err
		default:
			return errClosed(st)
		}
		row, err := q.Decide(ctx, store.DecideParams{Status: StatusDeclined,
			DeclineReason: strings.TrimSpace(in.Body.Reason), ID: v.row.ID})
		if err != nil {
			return err
		}
		if _, err := quotesclient.QuoteDeclined.Record(ctx, tx, s.events, typeid.QuoteID(row.ID),
			event(row)); err != nil {
			return err
		}
		if v, err = load(ctx, q, row.ID); err != nil {
			return err
		}
		out, err = toPublic(v, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &publicOutput{Body: out}, nil
}
