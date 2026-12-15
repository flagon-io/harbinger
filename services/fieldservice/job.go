package fieldservice

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
)

// A visit's statuses: the first five under way, the last three ended.
const (
	VisitHeld         = "held"
	VisitScheduled    = "scheduled"
	VisitDispatched   = "dispatched"
	VisitEnRoute      = "en_route"
	VisitOnSite       = "on_site"
	VisitCompleted    = "completed"
	VisitNotCompleted = "not_completed"
	VisitCancelled    = "cancelled"
)

// open says whether a visit with this status is under way: not ended completed, not completed or cancelled.
func open(status string) bool {
	return status != VisitCompleted && status != VisitNotCompleted && status != VisitCancelled
}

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
	ID           typeid.JobID         `json:"id" doc:"The job's ID."`
	Summary      string               `json:"summary" doc:"What the job is, in a line." example:"Spring tune-up, upstairs unit"`
	Notes        string               `json:"notes" doc:"Anything the technician should know, as plain text." example:"Gate code 4471. Dog in the yard."`
	Status       string               `json:"status" enum:"new,scheduled,in_progress,done,cancelled" doc:"Where the work is: new (no technician's visit booked), scheduled (one booked), in_progress (on site), done, or cancelled." example:"scheduled"`
	Source       string               `json:"source" enum:"occurrence,request" doc:"Where it came from: an agreement's occurrence (agreement_id and occurrence_id name them), or a request, made here." example:"request"`
	AgreementID  *typeid.AgreementID  `json:"agreement_id" doc:"The agreement whose occurrence made it, or null." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	OccurrenceID *typeid.OccurrenceID `json:"occurrence_id" doc:"The agreement's occurrence it does, or null." example:"occurrence_01kc54x3swfmn9p7jcbnq7z2mv"`
	Customer     JobCustomer          `json:"customer" doc:"Who the work is for."`
	Place        JobPlace             `json:"place" doc:"Where the work is done: one of the customer's places."`
	Technician   *JobTechnician       `json:"technician" doc:"Who does its latest visit, once assigned; null before, and once that visit is cancelled."`
	Visit        *Visit               `json:"visit" doc:"Its latest visit: the one under way, if there is one. Null when it has none."`
	Visits       []Visit              `json:"visits" nullable:"false" doc:"Every visit it has had, oldest first: one, unless a trip ended with the work not done and another was booked."`
	Lines        []JobLine            `json:"lines" nullable:"false" doc:"What the job sells, from the catalog, each at the price it had when added."`
	Totals       []money.Amount       `json:"totals" nullable:"false" doc:"The lines' amounts added up, one per currency: one, unless the catalog prices in several. Empty with no lines. Before tax."`
	Point        *offline.Point       `json:"point" doc:"Where the place is on the map, copied with its address; null when that isn't known, and then no route can take it."`
	// What route planning reads, and what it may change.
	ArrivalWindows   []ArrivalWindow    `json:"arrival_windows" nullable:"false" doc:"When the customer was told the technician would arrive: local times in the place's zone. A route plan starts the visit in one of them; empty is any time in the technician's day. An agreement's occurrence's job has its occurrence's window."`
	RequiredSkills   []string           `json:"required_skills" nullable:"false" doc:"The skills a technician needs for it: a route plan gives it only to a resource with every one, a license's skill only while the license is valid." example:"[\"ladder\"]"`
	Priority         string             `json:"priority" enum:"low,normal,high,urgent" doc:"How much it matters: when a day can't hold everything, a route plan places the more urgent first." example:"normal"`
	Locked           bool               `json:"locked" doc:"Whether its visits' technician and time are fixed: a route plan works around them and never moves them. A single visit is locked with PATCH /visits/{visitId}." example:"false"`
	PinnedResourceID *typeid.ResourceID `json:"pinned_resource_id" nullable:"true" doc:"The technician it must go to, whatever the time; null for anyone who can do it."`
	RoutePosition    *int32             `json:"route_position" nullable:"true" doc:"Its latest visit's place in its technician's day, from 1; null when it has none." example:"3"`
	CustomFields     fields.Values      `json:"custom_fields" doc:"The workspace's fields' values, by key (GET /workspaces/{workspaceId}/objects/fieldservice.job): a restricted one only to whoever may read it."`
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

// Visit is a visit that performs a job: when, in what window, by whom, and where it stands.
type Visit struct {
	ID            typeid.VisitID    `json:"id" doc:"The visit's ID." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	JobID         typeid.JobID      `json:"job_id" doc:"The job it performs." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	Status        string            `json:"status" enum:"held,scheduled,dispatched,en_route,on_site,completed,not_completed,cancelled" doc:"Where it stands: scheduled (planned, assigned or not), dispatched, en_route, on_site, then completed (the work done), not_completed (nothing could be done on site) or cancelled (called off before anyone went)." example:"scheduled"`
	StatusReason  *string           `json:"status_reason" enum:"no_access,not_home,customer_declined,part_needed,weather,unsafe_condition,technician_unavailable,customer_asked,expired,address_not_found,id_check_failed,item_damaged" doc:"Why it was not completed or cancelled; null otherwise." example:"not_home"`
	StartAt       *localtime.Time   `json:"start_at" doc:"When it starts, on the clock where it happens; null when it has no time yet."`
	EndAt         *localtime.Time   `json:"end_at" doc:"When it ends, on the clock where it happens; null when it has no time yet."`
	Start         *time.Time        `json:"start" doc:"When it starts, in UTC; null when it has no time yet." example:"2027-01-05T16:00:00Z"`
	End           *time.Time        `json:"end" doc:"When it ends, in UTC; null when it has no time yet." example:"2027-01-05T17:30:00Z"`
	Window        *VisitWindow      `json:"window" doc:"The time the customer was promised the technician would arrive in, or null."`
	Technician    *JobTechnician    `json:"technician" doc:"Who does it, once assigned; null before."`
	BookingID     *typeid.BookingID `json:"booking_id" doc:"The booking holding the technician's time, in Scheduling, or null."`
	RoutePosition *int32            `json:"route_position" doc:"Its place in its technician's day, from 1, or null." example:"3"`
	IsLocked      bool              `json:"is_locked" doc:"Pinned where it is: route planning leaves it." example:"false"`
	ArrivedAt     *time.Time        `json:"arrived_at" doc:"When the technician arrived, by their device, in UTC; null before." example:"2027-01-05T16:04:00Z"`
	CompletedAt   *time.Time        `json:"completed_at" doc:"When it was completed, by the technician's device, in UTC; null before." example:"2027-01-05T17:12:00Z"`
	Version       int32             `json:"version" doc:"How many times it's been written: 1 when made. Send it in If-Match." example:"2"`
	CreatedAt     time.Time         `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt     time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

// VisitWindow is an arrival window: local wall-clock times in the visit's zone.
type VisitWindow struct {
	Start localtime.Time `json:"start" doc:"The earliest the technician arrives, on the clock where it happens."`
	End   localtime.Time `json:"end" doc:"The latest, on the same clock."`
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

// view is a job as stored, with its lines and visits, before what Scheduling knows of it is added.
type view struct {
	row    store.FieldserviceJob
	lines  []store.JobLinesRow
	visits []store.FieldserviceVisit
}

// latest is the job's visit under way, or its last one; nil for none.
func (v view) latest() *store.FieldserviceVisit {
	for i := range v.visits {
		if open(v.visits[i].Status) {
			return &v.visits[i]
		}
	}
	if len(v.visits) == 0 {
		return nil
	}
	return &v.visits[len(v.visits)-1]
}

// assemble reads the jobs' lines and visits, by job.
func assemble(ctx context.Context, q *store.Queries, rows []store.FieldserviceJob) ([]view, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	lines, err := q.JobLines(ctx, ids)
	if err != nil {
		return nil, err
	}
	visits, err := q.JobVisits(ctx, ids)
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID][]store.JobLinesRow{}
	for _, l := range lines {
		by[l.JobID] = append(by[l.JobID], l)
	}
	trips := map[uuid.UUID][]store.FieldserviceVisit{}
	for _, v := range visits {
		trips[v.JobID] = append(trips[v.JobID], v)
	}
	out := make([]view, 0, len(rows))
	for _, r := range rows {
		out = append(out, view{row: r, lines: by[r.ID], visits: trips[r.ID]})
	}
	return out, nil
}

// present turns jobs as stored into what the API answers: each visit's time and technician as Scheduling has them,
// looked up together, and the workspace's fields' values as of today.
func (s *Service) present(ctx context.Context, views []view) ([]Job, error) {
	return s.presentAs(ctx, nil, views, "", nil)
}

// presentAs is present, the custom values read in tx (in a transaction of their own when nil) as of asOf (today when
// ""), against def (the workspace's definitions when nil).
func (s *Service) presentAs(ctx context.Context, tx pgx.Tx, views []view, asOf string, def *filter.Definition) ([]Job,
	error) {
	custom, err := s.customOf(ctx, tx, views, asOf, def)
	if err != nil {
		return nil, err
	}
	var all []store.FieldserviceVisit
	for _, v := range views {
		all = append(all, v.visits...)
	}
	sched, err := s.lookup(ctx, all)
	if err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(views))
	for _, v := range views {
		j, err := toJob(v)
		if err != nil {
			return nil, err
		}
		if c, ok := custom[v.row.ID]; ok {
			j.CustomFields = c
		}
		for _, r := range v.visits {
			j.Visits = append(j.Visits, sched.visit(r))
		}
		if l := v.latest(); l != nil {
			lv := sched.visit(*l)
			j.Visit = &lv
			if l.Status != VisitCancelled {
				j.Technician, j.RoutePosition = lv.Technician, lv.RoutePosition
			}
		}
		out = append(out, j)
	}
	return out, nil
}

// scheduled is what Scheduling has of some visits: their bookings and their technicians.
type scheduled struct {
	bookings  map[typeid.BookingID]schedulingclient.Booking
	resources map[typeid.ResourceID]schedulingclient.Resource
}

// lookup reads the visits' bookings and technicians from Scheduling, together.
func (s *Service) lookup(ctx context.Context, visits []store.FieldserviceVisit) (scheduled, error) {
	var bookingIDs []typeid.BookingID
	var resourceIDs []typeid.ResourceID
	for _, v := range visits {
		if v.BookingID != nil {
			bookingIDs = append(bookingIDs, typeid.BookingID(*v.BookingID))
		}
		if v.ResourceID != nil && !slices.Contains(resourceIDs, typeid.ResourceID(*v.ResourceID)) {
			resourceIDs = append(resourceIDs, typeid.ResourceID(*v.ResourceID))
		}
	}
	var out scheduled
	var err error
	if out.bookings, err = s.scheduling.Bookings(ctx, bookingIDs); err != nil {
		return out, err
	}
	out.resources, err = s.scheduling.Resources(ctx, resourceIDs)
	return out, err
}

// visit is a visit as the API answers it: its time its booking's when it has one, its own otherwise.
func (sc scheduled) visit(r store.FieldserviceVisit) Visit {
	v := Visit{ID: typeid.VisitID(r.ID), JobID: typeid.JobID(r.JobID), Status: r.Status, StatusReason: r.StatusReason,
		RoutePosition: r.RoutePosition, IsLocked: r.IsLocked, ArrivedAt: utc(r.ArrivedAt),
		CompletedAt: utc(r.CompletedAt), Version: r.Version, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
	if r.ResourceID != nil {
		id := typeid.ResourceID(*r.ResourceID)
		v.Technician = &JobTechnician{ResourceID: id, Name: sc.resources[id].Name}
	}
	if r.BookingID != nil {
		id := typeid.BookingID(*r.BookingID)
		v.BookingID = &id
		if b, ok := sc.bookings[id]; ok {
			start, end := b.Start.UTC(), b.End.UTC()
			v.StartAt, v.EndAt, v.Start, v.End = &b.StartAt, &b.EndAt, &start, &end
		}
	}
	if v.Start == nil && r.StartLocal != nil && r.Zone != nil && r.StartsAt != nil {
		if loc, err := localtime.Location(*r.Zone); err == nil {
			start := r.StartsAt.UTC()
			end := start.Add(time.Duration(deref(r.DurationSeconds, 3600)) * time.Second)
			sa, ea := localtime.At(start, loc), localtime.At(end, loc)
			v.StartAt, v.EndAt, v.Start, v.End = &sa, &ea, &start, &end
		}
	}
	if r.WindowStartLocal != nil && r.WindowEndLocal != nil && r.Zone != nil {
		v.Window = &VisitWindow{
			Start: localtime.Time{Local: r.WindowStartLocal.Format(localtime.Layout), Zone: *r.Zone},
			End:   localtime.Time{Local: r.WindowEndLocal.Format(localtime.Layout), Zone: *r.Zone}}
	}
	return v
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func deref[T any](p *T, otherwise T) T {
	if p == nil {
		return otherwise
	}
	return *p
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
	j := Job{ID: typeid.JobID(r.ID), Summary: r.Summary, Notes: r.Notes, Status: r.Status, Source: r.Source,
		Customer: JobCustomer{ID: typeid.CustomerID(r.CustomerID), Name: r.CustomerName},
		Place:    JobPlace{ID: typeid.PlaceID(r.PlaceID), Label: r.PlaceLabel},
		Visits:   []Visit{}, Lines: make([]JobLine, 0, len(v.lines)), Totals: []money.Amount{}, CustomFields: fields.Values{},
		Version: r.Version, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
	if r.AgreementID != nil && r.OccurrenceID != nil {
		a, o := typeid.AgreementID(*r.AgreementID), typeid.OccurrenceID(*r.OccurrenceID)
		j.AgreementID, j.OccurrenceID = &a, &o
	}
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
