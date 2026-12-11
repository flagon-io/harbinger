package quotes

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/quotes/internal/store"
)

// fulfilKind makes what an accepted quote sold, through the clients of the apps that keep it: a job, so a failure is
// retried, and acceptance never waits on another service.
const fulfilKind = "quotes.fulfil"

type fulfilPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Quote     uuid.UUID `json:"quote_id"`
}

// errRefused is what another app refused to make: trying again won't change its mind.
var errRefused = errors.New("quotes: refused")

// refusal is a refusal, saying why for the quote's fulfilment_error, and the client's error it was.
type refusal struct {
	why   string
	cause error
}

func (r refusal) Error() string   { return r.why }
func (r refusal) Unwrap() []error { return []error{errRefused, r.cause} }

func (s *Service) fulfilJob(ctx context.Context, j jobs.Job) error {
	var p fulfilPayload
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	err := s.fulfil(ctx, p.Workspace, p.Quote)
	if err == nil {
		return nil
	}
	if errors.Is(err, errRefused) || j.Last() {
		why := "Making what it sold failed after several tries: ask your administrator to look."
		if errors.Is(err, errRefused) {
			why = err.Error()
		}
		if failed := s.setFulfilment(ctx, p.Workspace, p.Quote, FulfilmentFailed, why); failed != nil {
			return failed
		}
		return jobs.Fail(err)
	}
	return err
}

func (s *Service) setFulfilment(ctx context.Context, ws, quote uuid.UUID, state, why string) error {
	return database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) error {
		return store.New(tx).SetFulfilment(ctx, store.SetFulfilmentParams{Fulfilment: &state, FulfilmentError: why,
			ID: quote})
	})
}

// fulfil makes what an accepted quote sold: an agreement for each recurring line, and its job, at the IDs taken when
// it was accepted, so making them again is the same agreements and the same job, never more.
func (s *Service) fulfil(ctx context.Context, ws, id uuid.UUID) error {
	var v view
	err := database.InTenant(ctx, s.pool, ws, func(tx pgx.Tx) (err error) {
		v, err = load(ctx, store.New(tx), id)
		return err
	})
	if errors.Is(err, errNotFound) {
		return nil // deleted since: nothing to make
	}
	if err != nil {
		return err
	}
	if v.row.Status != StatusAccepted || v.row.Fulfilment == nil || *v.row.Fulfilment == FulfilmentDone {
		return nil
	}
	number := ""
	if v.row.Number != nil {
		number = *v.row.Number
	}
	for _, l := range v.lines {
		if l.AgreementID == nil {
			continue
		}
		c, err := creation(ws, v, l, number)
		if err != nil {
			return err
		}
		if _, err := s.agreements.Create(ctx, c); errors.Is(err, agreementsclient.ErrInvalid) ||
			errors.Is(err, agreementsclient.ErrTaken) {
			return refusal{why: fmt.Sprintf("Agreements couldn't make the agreement for %q: check its schedule "+
				"and the place.", l.Name), cause: err}
		} else if err != nil {
			return err
		}
	}
	if v.row.JobID != nil {
		if _, err := s.jobs.Create(ctx, jobCreation(ws, v, number)); errors.Is(err, fieldserviceclient.ErrInvalid) ||
			errors.Is(err, fieldserviceclient.ErrTaken) {
			return refusal{why: "Field service couldn't make the job: check the customer's place.", cause: err}
		} else if err != nil {
			return err
		}
	}
	return s.setFulfilment(ctx, ws, id, FulfilmentDone, "")
}

// creation is the agreement a recurring line becomes.
func creation(ws uuid.UUID, v view, l store.QuoteLinesRow, number string) (agreementsclient.Creation, error) {
	r := v.row
	var a Address
	if err := readAddress(r.Address, &a); err != nil {
		return agreementsclient.Creation{}, err
	}
	var rule recurrence.Rule
	if err := json.Unmarshal(l.Recurrence, &rule); err != nil {
		return agreementsclient.Creation{}, err
	}
	line, err := toLine(l, r.Zone)
	if err != nil {
		return agreementsclient.Creation{}, err
	}
	n := agreementsclient.NewAgreement{ID: typeid.AgreementID(*l.AgreementID),
		Customer: agreementsclient.Customer{Name: r.CustomerName},
		Address: agreementsclient.Address{Country: a.Country, Lines: a.Lines, Locality: a.Locality, Region: a.Region,
			PostalCode: a.PostalCode},
		Service:    agreementsclient.Service{Name: l.Name, DurationSeconds: visitSeconds(l)},
		Recurrence: rule,
		Price: agreementsclient.Price{Amount: line.Amount.Amount, Currency: line.Amount.Currency,
			Per: *l.Per},
		Notes: notes(number, l.Description)}
	if r.CustomerID != nil {
		id := typeid.CustomerID(*r.CustomerID)
		n.Customer.ID = &id
	}
	if r.PlaceID != nil {
		id := typeid.PlaceID(*r.PlaceID)
		n.PlaceID = &id
	}
	if r.Longitude != nil && r.Latitude != nil {
		n.Point = &agreementsclient.Point{Longitude: *r.Longitude, Latitude: *r.Latitude}
	}
	if line.Initial != nil {
		n.Initial = &agreementsclient.Initial{
			At:    agreementsclient.LocalTime{Local: line.Initial.At.Local, Zone: line.Initial.At.Zone},
			Price: agreementsclient.Amount{Amount: line.Initial.Price.Amount, Currency: line.Initial.Price.Currency}}
	}
	return agreementsclient.Creation{Workspace: typeid.WorkspaceID(ws), Agreement: n}, nil
}

// visitSeconds is how long one of a recurring line's visits takes: its service's usual time by the quantity, or an
// hour when it has none.
func visitSeconds(l store.QuoteLinesRow) int32 {
	if l.Duration == nil || *l.Duration <= 0 {
		return 3600
	}
	q, err := money.ParseDecimal(l.Quantity)
	if err != nil {
		return 3600
	}
	f, _ := q.Float64()
	seconds := math.Ceil(f * float64(*l.Duration))
	if seconds < 60 || seconds > 24*3600 {
		return 3600
	}
	return int32(seconds)
}

func notes(number, description string) string {
	out := "From quote " + number + "."
	if description != "" {
		out += " " + description
	}
	return out
}

// jobCreation is the job an accepted quote's one-time lines become, each at the price it was quoted at.
func jobCreation(ws uuid.UUID, v view, number string) fieldserviceclient.JobCreation {
	r := v.row
	c := fieldserviceclient.JobCreation{Workspace: typeid.WorkspaceID(ws), ID: typeid.JobID(*r.JobID),
		Summary: r.Title, Notes: notes(number, ""), CustomerID: typeid.CustomerID(*r.CustomerID),
		PlaceID: typeid.PlaceID(*r.PlaceID), Lines: []fieldserviceclient.SoldLine{}}
	for _, l := range v.lines {
		if l.Billing != OneTime {
			continue
		}
		quantity, _ := money.Normalize(l.Quantity)
		price, _ := money.Normalize(l.UnitPriceAmount)
		// The job's line takes the quote line's ID: one line, sold once, whichever app keeps it.
		c.Lines = append(c.Lines, fieldserviceclient.SoldLine{ID: typeid.JobLineID(l.ID),
			ItemID: typeid.ItemID(l.ItemID), Name: l.Name, Kind: l.Kind,
			Quantity:    money.Quantity{Value: quantity, Unit: l.Unit},
			UnitPrice:   money.Rate{Amount: price, Currency: l.Currency, Per: l.Unit},
			TaxBehavior: l.TaxBehavior, TaxCode: l.TaxCode, Duration: l.Duration})
	}
	return c
}
