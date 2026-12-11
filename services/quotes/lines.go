package quotes

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// DefaultValidity is how long a quote may be accepted when its expiry isn't given: 30 days from today, in its zone.
const DefaultValidity = 30

type lineBody struct {
	ID          *typeid.QuoteLineID `json:"id,omitempty" required:"false" doc:"The ID to give the line, made by you: a quoteline_ TypeID over a UUIDv7. Send a line's own to keep it."`
	ItemID      typeid.ItemID       `json:"item_id" doc:"The catalog item it sells: an active one."`
	Quantity    string              `json:"quantity,omitempty" required:"false" pattern:"^[0-9]{1,18}(\\.[0-9]{1,12})?$" doc:"How many, in the item's unit, as an exact decimal string: 1 unless it says." example:"1"`
	UnitPrice   *money.Rate         `json:"unit_price,omitempty" required:"false" doc:"A price of your own, in the item's currency and unit: the catalog's now unless it's sent."`
	Description string              `json:"description,omitempty" required:"false" maxLength:"1000" doc:"What the customer reads about it, beside its name." example:"A full check and clean, each quarter."`
	Billing     string              `json:"billing,omitempty" required:"false" enum:"one_time,recurring" doc:"Done once (one_time, the default) or on a schedule (recurring)." example:"recurring"`
	Recurrence  *recurrence.Rule    `json:"recurrence,omitempty" required:"false" doc:"A recurring line's schedule, in the quote's zone: required for one, refused for a one-time line."`
	Per         string              `json:"per,omitempty" required:"false" enum:"visit,P1M,P3M,P6M,P1Y" doc:"What a recurring line's amount is the price of: each visit (the default), or a month, quarter, half year or year." example:"P3M"`
	Initial     *Initial            `json:"initial,omitempty" required:"false" doc:"A recurring line's first visit apart from the rest, at its own time (in the quote's zone) and price (in its currency)."`
}

// party is who a quote is for, as it keeps them: a customer (with a place, or none), or a contact.
type party struct {
	customer, contact, place *uuid.UUID
	name, label              string
	address                  []byte
	longitude, latitude      *float64
	// currency is the customer's, or "" when it has none.
	currency string
}

func (p party) fill(params *store.InsertQuoteParams) {
	params.CustomerID, params.ContactID, params.PlaceID = p.customer, p.contact, p.place
	params.CustomerName, params.PlaceLabel, params.Address = p.name, p.label, p.address
	params.Longitude, params.Latitude = p.longitude, p.latitude
}

func (p party) update(params *store.UpdateQuoteParams) {
	params.SetParty = true
	params.CustomerID, params.ContactID, params.PlaceID = p.customer, p.contact, p.place
	params.CustomerName, params.PlaceLabel, params.Address = p.name, p.label, p.address
	params.Longitude, params.Latitude = p.longitude, p.latitude
}

// party finds who a quote is for: a customer, and one of its places when one's named, or a contact.
func (s *Service) party(ctx context.Context, customer *typeid.CustomerID, place *typeid.PlaceID,
	contact *typeid.ContactID) (party, error) {
	ws, _ := tenancy.FromContext(ctx)
	switch {
	case customer != nil && contact != nil:
		return party{}, httpapi.Invalid("body.contact_id", "can't be sent with customer_id: a quote is for one")
	case customer == nil && contact == nil:
		return party{}, httpapi.Invalid("body.customer_id", "is required, or contact_id for someone who isn't a "+
			"customer yet")
	case contact != nil:
		if place != nil {
			return party{}, httpapi.Invalid("body.place_id", "is a customer's place: a quote for a contact has none")
		}
		found, err := s.contacts.Lookup(ctx, ws, []uuid.UUID{contact.UUID()})
		if err != nil {
			return party{}, err
		}
		c, ok := found[contact.UUID()]
		if !ok || c.Deleted {
			return party{}, httpapi.Invalid("body.contact_id", "isn't one of the workspace's contacts")
		}
		id := contact.UUID()
		return party{contact: &id, name: c.Name}, nil
	}
	found, err := s.customers.Lookup(ctx, ws, []uuid.UUID{customer.UUID()})
	if err != nil {
		return party{}, err
	}
	c, ok := found[customer.UUID()]
	if !ok || c.Deleted {
		return party{}, httpapi.Invalid("body.customer_id", "isn't one of the workspace's customers")
	}
	id := customer.UUID()
	p := party{customer: &id, name: c.Name, currency: c.Currency}
	if place == nil {
		return p, nil
	}
	places, err := s.customers.Places(ctx, ws, []uuid.UUID{place.UUID()}, nil)
	if err != nil {
		return party{}, err
	}
	for _, at := range places {
		if at.ID != *place || at.Deleted {
			continue
		}
		if at.Customer != *customer {
			return party{}, httpapi.Invalid("body.place_id", "isn't one of the customer's places")
		}
		lines := at.Address.Lines
		if lines == nil {
			lines = []string{}
		}
		a := at.Address
		if p.address, err = json.Marshal(Address{Country: a.Country, Lines: lines,
			DependentLocality: a.DependentLocality, Locality: a.Locality, Region: a.Region,
			PostalCode: a.PostalCode, SortingCode: a.SortingCode}, json.Deterministic(true)); err != nil {
			return party{}, err
		}
		placeID := place.UUID()
		p.place, p.label = &placeID, at.Label
		if at.Point != nil {
			p.longitude, p.latitude = &at.Point.Longitude, &at.Point.Latitude
		}
		return p, nil
	}
	return party{}, httpapi.Invalid("body.place_id", "isn't one of the workspace's places")
}

// quoteZone is the zone a new quote's dates are read in: the one sent, or its recurring lines', or UTC.
func quoteZone(zone string, lines []lineBody) (string, *time.Location, error) {
	if zone == "" {
		zone = "UTC"
		for _, l := range lines {
			if l.Recurrence != nil && l.Recurrence.Zone != "" {
				zone = l.Recurrence.Zone
				break
			}
		}
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" {
		return "", nil, httpapi.Invalid("body.zone", "isn't an IANA zone, such as America/New_York")
	}
	return zone, loc, nil
}

// expiry reads the last day a quote may be accepted ("" for DefaultValidity days from today), and the instant it ends,
// in loc: the start of the next day there.
func (s *Service) expiry(day string, loc *time.Location, field string) (on, at time.Time, err error) {
	if day == "" {
		y, m, d := s.now().In(loc).Date()
		on = time.Date(y, m, d+DefaultValidity, 0, 0, 0, 0, time.UTC)
	} else {
		if on, err = time.Parse(time.DateOnly, day); err != nil {
			return time.Time{}, time.Time{}, httpapi.Invalid(field, "must be a day, such as 2027-01-31")
		}
	}
	y, m, d := on.Date()
	return on, time.Date(y, m, d+1, 0, 0, 0, 0, loc), nil
}

// priced is a line ready to keep: its row, its ID given.
type priced struct {
	row      store.InsertLineParams
	clientID bool
}

// price reads lines' items from the catalog and checks each: its price (the item's now, or one of the caller's in
// the item's currency and unit), and a recurring line's schedule, in zone. It answers the lines ready to keep, and
// the currency they're in, every one the same: fallback (the customer's, or USD) with none. field names the lines,
// for an error.
func (s *Service) price(ctx context.Context, lines []lineBody, zone, fallback, field string) ([]priced, string,
	error) {
	if len(lines) > MaxLines {
		return nil, "", httpapi.Invalid(field, fmt.Sprintf("has more than %d lines", MaxLines))
	}
	ids := make([]typeid.ItemID, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.ItemID)
	}
	items, err := s.catalog.Items(ctx, ids)
	if err != nil {
		return nil, "", err
	}
	currency := fallback
	if len(lines) > 0 {
		if item, ok := items[lines[0].ItemID]; ok {
			currency = item.UnitPrice.Currency
		}
	}
	if currency == "" {
		currency = "USD"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, "", err
	}
	out := make([]priced, 0, len(lines))
	for i, l := range lines {
		at := fmt.Sprintf("%s[%d]", field, i)
		item, ok := items[l.ItemID]
		if !ok || !item.Active {
			return nil, "", httpapi.Invalid(at+".item_id", "isn't an active item in the workspace's catalog")
		}
		if item.UnitPrice.Currency != currency {
			return nil, "", httpapi.Invalid(at+".item_id", "is priced in "+item.UnitPrice.Currency+": every line "+
				"of a quote is in one currency, "+currency)
		}
		quantity := "1"
		if l.Quantity != "" {
			if quantity, err = money.Normalize(l.Quantity); err != nil || quantity == "0" {
				return nil, "", httpapi.Invalid(at+".quantity", "must be a decimal greater than 0")
			}
		}
		unitPrice := item.UnitPrice.Amount
		if l.UnitPrice != nil {
			if l.UnitPrice.Currency != item.UnitPrice.Currency || l.UnitPrice.Per != item.UnitPrice.Per {
				return nil, "", httpapi.Invalid(at+".unit_price", "must be in the item's currency and unit: "+
					item.UnitPrice.Currency+" per "+item.UnitPrice.Per)
			}
			if unitPrice, err = money.Normalize(l.UnitPrice.Amount); err != nil {
				return nil, "", httpapi.Invalid(at+".unit_price.amount", "must be an exact decimal")
			}
		}
		row := store.InsertLineParams{Position: int32(i), ItemID: item.ID.UUID(), Name: item.Name,
			Description: l.Description, Kind: item.Kind, Billing: OneTime, Quantity: quantity,
			Unit: item.UnitPrice.Per, UnitPriceAmount: unitPrice, Currency: currency,
			TaxBehavior: item.TaxBehavior, TaxCode: item.TaxCode, Duration: item.Duration}
		if l.Billing == Recurring {
			if err := plan(&row, l, zone, loc, currency, at); err != nil {
				return nil, "", err
			}
		} else if l.Recurrence != nil || l.Per != "" || l.Initial != nil {
			return nil, "", httpapi.Invalid(at+".billing", "must be recurring for a line with a recurrence, a "+
				"per or a first visit")
		}
		p := priced{row: row}
		if l.ID != nil {
			id := l.ID.UUID()
			if err := httpapi.CheckClientID(id, at+".id"); err != nil {
				return nil, "", err
			}
			p.row.ID, p.clientID = id, true
		} else {
			p.row.ID = uuid.NewV7()
		}
		out = append(out, p)
	}
	return out, currency, nil
}

// plan checks a recurring line's schedule and first visit, and keeps them on row.
func plan(row *store.InsertLineParams, l lineBody, zone string, loc *time.Location, currency, at string) error {
	if l.Recurrence == nil {
		return httpapi.Invalid(at+".recurrence", "is required for a recurring line")
	}
	rule := *l.Recurrence
	if rule.Zone == "" {
		rule.Zone = zone
	}
	if rule.Zone != zone {
		return httpapi.Invalid(at+".recurrence.zone", "must be the quote's zone, "+zone)
	}
	if rule.Exclusions == nil {
		rule.Exclusions = []string{}
	}
	if rule.Additions == nil {
		rule.Additions = []string{}
	}
	if err := rule.Check(); err != nil {
		return httpapi.Invalid(at+".recurrence", err.Error())
	}
	raw, err := json.Marshal(rule, json.Deterministic(true))
	if err != nil {
		return err
	}
	per := l.Per
	if per == "" {
		per = "visit"
	}
	row.Billing, row.Recurrence, row.Per = Recurring, raw, &per
	if l.Initial == nil {
		return nil
	}
	if l.Initial.At.Zone != "" && l.Initial.At.Zone != zone {
		return httpapi.Invalid(at+".initial.at.zone", "must be the quote's zone, "+zone)
	}
	local, err := recurrence.ParseLocal(l.Initial.At.Local, loc)
	if err != nil {
		return httpapi.Invalid(at+".initial.at.local", "must be a local time, such as 2027-01-05T09:00:00")
	}
	if l.Initial.Price.Currency != currency {
		return httpapi.Invalid(at+".initial.price.currency", "must be the quote's currency, "+currency)
	}
	if l.Initial.Price.Amount < 0 {
		return httpapi.Invalid(at+".initial.price.amount", "can't be negative")
	}
	// Kept as the wall-clock time it is: a timestamp without a zone, read in the quote's.
	wall := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0,
		time.UTC)
	amount := l.Initial.Price.Amount
	row.InitialLocal, row.InitialAmount = &wall, &amount
	return nil
}

// insertLines keeps a quote's lines, refusing an ID another line has.
func insertLines(ctx context.Context, q *store.Queries, quote uuid.UUID, lines []priced, field string) error {
	var ids []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, l := range lines {
		if seen[l.row.ID] {
			return httpapi.Invalid(field, "names a line ID twice")
		}
		seen[l.row.ID] = true
		if l.clientID {
			ids = append(ids, l.row.ID)
		}
	}
	if len(ids) > 0 {
		taken, err := q.LineIDTaken(ctx, ids)
		if err != nil {
			return err
		}
		if taken {
			return httpapi.Invalid(field, "has a line ID that's already taken")
		}
	}
	for _, l := range lines {
		l.row.QuoteID = quote
		if err := q.InsertLine(ctx, l.row); err != nil {
			return err
		}
	}
	return nil
}
