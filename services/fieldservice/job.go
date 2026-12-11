package fieldservice

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// A job's statuses, in the order work goes through them.
const (
	StatusNew        = "new"
	StatusScheduled  = "scheduled"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
	StatusCancelled  = "cancelled"
)

// Job is work done for a customer at one of its places.
type Job struct {
	ID         typeid.JobID   `json:"id" doc:"The job's ID."`
	Summary    string         `json:"summary" doc:"What the job is, in a line." example:"Spring tune-up, upstairs unit"`
	Notes      string         `json:"notes" doc:"Anything the technician should know, as plain text." example:"Gate code 4471. Dog in the yard."`
	Status     string         `json:"status" enum:"new,scheduled,in_progress,done,cancelled" doc:"Where the work is: new (no visit booked), scheduled (a visit booked), in_progress, done, or cancelled." example:"scheduled"`
	Customer   JobCustomer    `json:"customer" doc:"Who the work is for."`
	Place      JobPlace       `json:"place" doc:"Where the work is done: one of the customer's places."`
	Technician *JobTechnician `json:"technician" doc:"Who does the work, once assigned; null before."`
	Visit      *JobVisit      `json:"visit" doc:"The visit booked on the technician's schedule; null when none is."`
	Lines      []JobLine      `json:"lines" nullable:"false" doc:"What the job sells, from the catalog, each at the price it had when added."`
	Totals     []money.Amount `json:"totals" nullable:"false" doc:"The lines' amounts added up, one per currency: one, unless the catalog prices in several. Empty with no lines. Before tax."`
	Point      *offline.Point `json:"point" doc:"Where the place is on the map, copied with its address; null when that isn't known, and then no route can take it."`
	// What route planning reads, and what it may change.
	ArrivalWindows   []ArrivalWindow    `json:"arrival_windows" nullable:"false" doc:"When the customer was told the technician would arrive: local times in the place's zone. A route plan starts the visit in one of them; empty is any time in the technician's day."`
	RequiredSkills   []string           `json:"required_skills" nullable:"false" doc:"The skills a technician needs for it: a route plan gives it only to a resource with every one, a license's skill only while the license is valid." example:"[\"ladder\"]"`
	Priority         string             `json:"priority" enum:"low,normal,high,urgent" doc:"How much it matters: when a day can't hold everything, a route plan places the more urgent first." example:"normal"`
	Locked           bool               `json:"locked" doc:"Whether its technician and time are fixed: a route plan works around it and never moves it." example:"false"`
	PinnedResourceID *typeid.ResourceID `json:"pinned_resource_id" nullable:"true" doc:"The technician it must go to, whatever the time; null for anyone who can do it."`
	RoutePosition    *int32             `json:"route_position" nullable:"true" doc:"Its place in its technician's day, from 1, as a route plan assigned it; null when it was scheduled by hand or not at all." example:"3"`
	Version          int32              `json:"version" doc:"How many times it's been written: 1 when made. Send it in If-Match." example:"3"`
	CreatedAt        time.Time          `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt        time.Time          `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

// JobChange is one entry in the jobs' changes feed: a job as it is now, or, with deleted_at set, the tombstone of one
// deleted.
type JobChange struct {
	Job
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC, for a tombstone: drop your copy. Null otherwise." example:"2026-12-09T16:00:00Z"`
}

// JobCustomer is the job's customer, as it was named when it was set.
type JobCustomer struct {
	ID   typeid.CustomerID `json:"id" doc:"The customer's ID, in the Customers app."`
	Name string            `json:"name" doc:"Its name when the job was given it." example:"Avery Example"`
}

// JobPlace is where the job is done, as the place was when it was set.
type JobPlace struct {
	ID      typeid.PlaceID `json:"id" doc:"The place's ID, one of the customer's in the Customers app."`
	Label   string         `json:"label" doc:"Its label when the job was given it." example:"Home"`
	Address JobAddress     `json:"address" doc:"Its address when the job was given it."`
}

// JobAddress is a place's address as entered (docs/engineering/time-place-money.md#addresses).
type JobAddress struct {
	Country           string   `json:"country" doc:"ISO 3166-1 alpha-2." example:"US"`
	Lines             []string `json:"lines" nullable:"false" doc:"The street lines, in order." example:"[\"1 Example Way\"]"`
	DependentLocality string   `json:"dependent_locality" doc:"A neighborhood or district, where the country uses one." example:""`
	Locality          string   `json:"locality" doc:"The city or town." example:"Wilmington"`
	Region            string   `json:"region" doc:"The state, province or region." example:"DE"`
	PostalCode        string   `json:"postal_code" doc:"The postal code." example:"19801"`
	SortingCode       string   `json:"sorting_code" doc:"A sorting code, where the country uses one." example:""`
}

// JobTechnician is who does the job: a resource in Scheduling.
type JobTechnician struct {
	ResourceID typeid.ResourceID `json:"resource_id" doc:"The technician's resource, in Scheduling."`
	Name       string            `json:"name" doc:"Its name now; empty if it's been deleted." example:"Morgan Hale"`
}

// JobVisit is the job's visit, as it's booked in Scheduling.
type JobVisit struct {
	BookingID typeid.BookingID `json:"booking_id" doc:"The booking, in Scheduling."`
	StartAt   localtime.Time   `json:"start_at" doc:"When it starts, on the clock where it happens."`
	EndAt     localtime.Time   `json:"end_at" doc:"When it ends, on the clock where it happens."`
	Start     time.Time        `json:"start" doc:"When it starts, in UTC." example:"2027-01-05T16:00:00Z"`
	End       time.Time        `json:"end" doc:"When it ends, in UTC." example:"2027-01-05T17:30:00Z"`
}

// JobLine is one line of a job: an item from the catalog, how many, and the price it had when it was added.
type JobLine struct {
	ID          typeid.JobLineID `json:"id" doc:"The line's ID."`
	ItemID      typeid.ItemID    `json:"item_id" doc:"The catalog item it sells."`
	Name        string           `json:"name" doc:"The item's name when it was added." example:"Seasonal tune-up"`
	Kind        string           `json:"kind" enum:"service,product" doc:"A service performed or a product supplied." example:"service"`
	Quantity    money.Quantity   `json:"quantity" doc:"How many, in the price's unit."`
	UnitPrice   money.Rate       `json:"unit_price" doc:"The item's price per unit when it was added, kept as it was."`
	TaxBehavior string           `json:"tax_behavior" enum:"exclusive,inclusive" doc:"Whether tax is added to the price or in it." example:"exclusive"`
	TaxCode     string           `json:"tax_code" doc:"The item's tax code when it was added." example:"general"`
	Duration    *int64           `json:"duration" doc:"A service's usual time per unit, in seconds, when it was added; null for a product." example:"5400"`
	Amount      money.Amount     `json:"amount" doc:"The quantity at the unit price, rounded once to the minor unit, before tax."`
}

// view is a job as stored, with its lines, before what Scheduling knows of it is added.
type view struct {
	row   store.FieldserviceJob
	lines []store.JobLinesRow
}

// loadLines reads the jobs' lines, by job.
func loadLines(ctx context.Context, q *store.Queries, rows []store.FieldserviceJob) ([]view, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	lines, err := q.JobLines(ctx, ids)
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID][]store.JobLinesRow{}
	for _, l := range lines {
		by[l.JobID] = append(by[l.JobID], l)
	}
	out := make([]view, 0, len(rows))
	for _, r := range rows {
		out = append(out, view{row: r, lines: by[r.ID]})
	}
	return out, nil
}

// present turns jobs as stored into what the API answers: each technician's name and each visit as Scheduling has
// them, looked up together.
func (s *Service) present(ctx context.Context, views []view) ([]Job, error) {
	var bookingIDs []typeid.BookingID
	var resourceIDs []typeid.ResourceID
	for _, v := range views {
		if v.row.BookingID != nil {
			bookingIDs = append(bookingIDs, typeid.BookingID(*v.row.BookingID))
		}
		if v.row.ResourceID != nil && !slices.Contains(resourceIDs, typeid.ResourceID(*v.row.ResourceID)) {
			resourceIDs = append(resourceIDs, typeid.ResourceID(*v.row.ResourceID))
		}
	}
	bookings, err := s.scheduling.Bookings(ctx, bookingIDs)
	if err != nil {
		return nil, err
	}
	resources, err := s.scheduling.Resources(ctx, resourceIDs)
	if err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(views))
	for _, v := range views {
		j, err := toJob(v)
		if err != nil {
			return nil, err
		}
		if v.row.ResourceID != nil {
			id := typeid.ResourceID(*v.row.ResourceID)
			j.Technician = &JobTechnician{ResourceID: id, Name: resources[id].Name}
		}
		if v.row.BookingID != nil {
			if b, ok := bookings[typeid.BookingID(*v.row.BookingID)]; ok {
				j.Visit = &JobVisit{BookingID: b.ID, StartAt: b.StartAt, EndAt: b.EndAt, Start: b.Start.UTC(),
					End: b.End.UTC()}
			}
		}
		out = append(out, j)
	}
	return out, nil
}

func (s *Service) presentOne(ctx context.Context, v view) (Job, error) {
	jobs, err := s.present(ctx, []view{v})
	if err != nil {
		return Job{}, err
	}
	return jobs[0], nil
}

func toJob(v view) (Job, error) {
	r := v.row
	j := Job{ID: typeid.JobID(r.ID), Summary: r.Summary, Notes: r.Notes, Status: r.Status,
		Customer: JobCustomer{ID: typeid.CustomerID(r.CustomerID), Name: r.CustomerName},
		Place:    JobPlace{ID: typeid.PlaceID(r.PlaceID), Label: r.PlaceLabel},
		Lines:    make([]JobLine, 0, len(v.lines)), Totals: []money.Amount{},
		Version: r.Version, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
	if err := json.Unmarshal(r.Address, &j.Place.Address); err != nil {
		return j, err
	}
	if j.Place.Address.Lines == nil {
		j.Place.Address.Lines = []string{}
	}
	if err := addPlanning(&j, r); err != nil {
		return j, err
	}
	totals := map[string]int{}
	for _, l := range v.lines {
		line, err := toLine(l)
		if err != nil {
			return j, err
		}
		j.Lines = append(j.Lines, line)
		if i, ok := totals[line.Amount.Currency]; ok {
			j.Totals[i].Amount += line.Amount.Amount
		} else {
			totals[line.Amount.Currency] = len(j.Totals)
			j.Totals = append(j.Totals, line.Amount)
		}
	}
	return j, nil
}

func toLine(l store.JobLinesRow) (JobLine, error) {
	quantity, err := money.Normalize(l.Quantity)
	if err != nil {
		return JobLine{}, err
	}
	price, err := money.Normalize(l.UnitPriceAmount)
	if err != nil {
		return JobLine{}, err
	}
	line := JobLine{ID: typeid.JobLineID(l.ID), ItemID: typeid.ItemID(l.ItemID), Name: l.Name, Kind: l.Kind,
		Quantity:    money.Quantity{Value: quantity, Unit: l.Unit},
		UnitPrice:   money.Rate{Amount: price, Currency: l.UnitPriceCurrency, Per: l.Unit},
		TaxBehavior: l.TaxBehavior, TaxCode: l.TaxCode, Duration: l.Duration}
	line.Amount, err = line.UnitPrice.Times(line.Quantity)
	if err != nil {
		return JobLine{}, errors.Join(errors.New("fieldservice: pricing a line"), err)
	}
	return line, nil
}

// visitLength is how long a job's visit is when the caller doesn't say: its services' usual times, by quantity, or
// an hour when none has one.
func visitLength(lines []store.JobLinesRow) int64 {
	var total float64
	for _, l := range lines {
		if l.Duration == nil {
			continue
		}
		q, err := money.ParseDecimal(l.Quantity)
		if err != nil {
			continue
		}
		f, _ := q.Float64()
		total += f * float64(*l.Duration)
	}
	if total < 60 {
		return 3600
	}
	// Round up to a quarter hour, as a schedule is read.
	const quarter = 900
	n := int64(total)
	return (n + quarter - 1) / quarter * quarter
}
