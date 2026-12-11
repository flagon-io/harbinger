package fieldservice

import (
	"context"
	"errors"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// An agreement's occurrences' jobs (fieldserviceclient.OccurrenceJobsPath): Agreements says what it wants of each
// occurrence's job, and this makes it so, as far as the work allows. An occurrence has one job, ever, keyed by the
// occurrence (work_jobs_tenant_id_occurrence_id_idx), so every item is safe to send again, concurrently too. Only a
// job nobody has touched (new, its visit nobody's) is made over or withdrawn; one under way or done is kept, and says
// so. Its visit is made with it, at the occurrence's time and window, for nobody yet: dispatch, a technician taking
// it, or route planning assigns it.

// occurrenceJobs applies each item, in its own transaction, in the order given, and answers each as it then stands.
func (s *Service) occurrenceJobs(ctx context.Context, items []fieldserviceclient.OccurrenceJob) (
	[]fieldserviceclient.OccurrenceJobState, error) {
	known, err := s.reference(ctx, items)
	if err != nil {
		return nil, err
	}
	if err := s.releaseCancelled(ctx, items); err != nil {
		return nil, err
	}
	out := make([]fieldserviceclient.OccurrenceJobState, 0, len(items))
	for _, it := range items {
		var st fieldserviceclient.OccurrenceJobState
		err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
			st, err = s.occurrenceJob(ctx, tx, it, known)
			return err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// referenced is what the items name, as Customers and the Catalog have it now.
type referenced struct {
	places    map[typeid.PlaceID]customersclient.Place
	customers map[uuid.UUID]customersclient.Customer
	items     map[typeid.ItemID]catalogclient.Item
}

func (s *Service) reference(ctx context.Context, items []fieldserviceclient.OccurrenceJob) (referenced, error) {
	ws, _ := tenancy.FromContext(ctx)
	out := referenced{places: map[typeid.PlaceID]customersclient.Place{}}
	var places, customers []uuid.UUID
	var services []typeid.ItemID
	for _, it := range items {
		if it.Want != fieldserviceclient.WantOpen {
			continue
		}
		places, customers = append(places, it.PlaceID.UUID()), append(customers, it.CustomerID.UUID())
		if it.ServiceID != nil {
			services = append(services, *it.ServiceID)
		}
	}
	if len(places) == 0 {
		return out, nil
	}
	found, err := s.customers.Places(ctx, ws, places, nil)
	if err != nil {
		return out, err
	}
	for _, p := range found {
		if !p.Deleted {
			out.places[p.ID] = p
		}
	}
	if out.customers, err = s.customers.Lookup(ctx, ws, customers); err != nil {
		return out, err
	}
	out.items, err = s.catalog.Items(ctx, services)
	return out, err
}

// releaseCancelled frees the technicians' time held by the jobs about to be cancelled, before any is written, as a
// job's own cancellation does.
func (s *Service) releaseCancelled(ctx context.Context, items []fieldserviceclient.OccurrenceJob) error {
	var bookings []typeid.BookingID
	err := s.run(ctx, func(q *store.Queries) error {
		for _, it := range items {
			if it.Want != fieldserviceclient.WantCancelled {
				continue
			}
			job, err := q.LockOccurrenceJob(ctx, new(it.OccurrenceID.UUID()))
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if job.DeletedAt != nil || (job.Status != StatusNew && job.Status != StatusScheduled) {
				continue
			}
			v, err := openVisit(ctx, q, job.ID)
			if err != nil {
				return err
			}
			if v != nil && v.BookingID != nil && it.Want == fieldserviceclient.WantCancelled {
				bookings = append(bookings, typeid.BookingID(*v.BookingID))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, b := range bookings {
		if err := s.scheduling.Cancel(ctx, b); err != nil {
			return err
		}
	}
	return nil
}

// occurrenceJob applies one item in tx.
func (s *Service) occurrenceJob(ctx context.Context, tx pgx.Tx, it fieldserviceclient.OccurrenceJob,
	known referenced) (fieldserviceclient.OccurrenceJobState, error) {
	q := store.New(tx)
	st := fieldserviceclient.OccurrenceJobState{OccurrenceID: it.OccurrenceID}
	job, err := q.LockOccurrenceJob(ctx, new(it.OccurrenceID.UUID()))
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	var visit *store.FieldserviceVisit
	tripped := false
	if exists {
		if visit, err = openVisit(ctx, q, job.ID); err != nil {
			return st, err
		}
		if tripped, err = hadTrip(ctx, q, job.ID); err != nil {
			return st, err
		}
	}
	// Untouched: new, its visit nobody's, and no technician has been out for it yet.
	untouched := exists && job.Status == StatusNew && (visit == nil || visit.ResourceID == nil) && !tripped
	customerAsked := "customer_asked"
	now := time.Now().UTC()
	switch it.Want {
	case fieldserviceclient.WantState:
	case fieldserviceclient.WantCancelled:
		switch {
		case !exists || job.DeletedAt != nil || job.Status == StatusCancelled:
		case job.Status == StatusNew || job.Status == StatusScheduled:
			if job, err = s.moveJob(ctx, q, job, StatusCancelled); err != nil {
				return st, err
			}
			if err := s.endOpenVisit(ctx, tx, job, VisitCancelled, &customerAsked, now); err != nil {
				return st, err
			}
		default:
			st.Kept = true
		}
	case fieldserviceclient.WantWithdrawn:
		switch {
		case !exists || job.DeletedAt != nil:
		case untouched || job.Status == StatusCancelled:
			if err := s.endOpenVisit(ctx, tx, job, VisitCancelled, &customerAsked, now); err != nil {
				return st, err
			}
			if _, err := q.DeleteJob(ctx, store.DeleteJobParams{ID: job.ID}); err != nil {
				return st, err
			}
			return st, nil
		default:
			st.Kept = true
		}
	case fieldserviceclient.WantOpen:
		place, ok := known.places[it.PlaceID]
		customer, cok := known.customers[it.CustomerID.UUID()]
		var item *catalogclient.Item
		if it.ServiceID != nil {
			if found, iok := known.items[*it.ServiceID]; iok && found.Active {
				item = &found
			} else {
				ok = false
			}
		}
		if !ok || !cok || customer.Deleted || place.Customer != it.CustomerID {
			st.Refused = "its customer, place or service isn't the workspace's any more"
			break
		}
		content, err := occurrenceContent(it, place, customer)
		if err != nil {
			return st, err
		}
		renew := exists && (job.DeletedAt != nil || job.Status == StatusCancelled || untouched)
		if !exists {
			made, err := q.InsertOccurrenceJob(ctx, content)
			if errors.Is(err, pgx.ErrNoRows) {
				// Made a moment ago, by a call beside this one: made over as this says, if nobody's touched it.
				job, err = q.LockOccurrenceJob(ctx, new(it.OccurrenceID.UUID()))
				if errors.Is(err, pgx.ErrNoRows) {
					// Nothing of the occurrence's: the ID is another job's.
					st.Refused = "its job's ID is another job's"
					return st, nil
				}
				if err != nil {
					return st, err
				}
				if visit, err = openVisit(ctx, q, job.ID); err != nil {
					return st, err
				}
				exists = true
				renew = job.Status == StatusNew && (visit == nil || visit.ResourceID == nil)
			} else if err != nil {
				return st, err
			} else {
				job = made
				if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: job.ID, ToStatus: StatusNew}); err != nil {
					return st, err
				}
				if err := occurrenceWork(ctx, q, job.ID, it, item, nil); err != nil {
					return st, err
				}
			}
		}
		if renew {
			from := job.Status
			r := store.RenewOccurrenceJobParams{ID: job.ID, Summary: content.Summary, Notes: content.Notes,
				CustomerID: content.CustomerID, CustomerName: content.CustomerName, PlaceID: content.PlaceID,
				PlaceLabel: content.PlaceLabel, Address: content.Address, Longitude: content.Longitude,
				Latitude: content.Latitude, ArrivalWindows: content.ArrivalWindows, WindowFrom: content.WindowFrom,
				WindowUntil: content.WindowUntil}
			if job, err = q.RenewOccurrenceJob(ctx, r); err != nil {
				return st, err
			}
			if from != StatusNew || job.DeletedAt != nil {
				if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: job.ID, FromStatus: &from,
					ToStatus: StatusNew}); err != nil {
					return st, err
				}
			}
			if err := occurrenceWork(ctx, q, job.ID, it, item, visit); err != nil {
				return st, err
			}
		}
	}
	return s.stateOf(ctx, q, st, it.OccurrenceID)
}

// hadTrip says whether anyone went out for the job: a visit of it ended completed or not completed.
func hadTrip(ctx context.Context, q *store.Queries, job uuid.UUID) (bool, error) {
	visits, err := q.JobVisits(ctx, []uuid.UUID{job})
	for _, v := range visits {
		if v.Status == VisitCompleted || v.Status == VisitNotCompleted {
			return true, err
		}
	}
	return false, err
}

// stateOf fills st with the occurrence's job as it now stands.
func (s *Service) stateOf(ctx context.Context, q *store.Queries, st fieldserviceclient.OccurrenceJobState,
	occurrence typeid.OccurrenceID) (fieldserviceclient.OccurrenceJobState, error) {
	job, err := q.LockOccurrenceJob(ctx, new(occurrence.UUID()))
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil || job.DeletedAt != nil {
		return st, err
	}
	views, err := assemble(ctx, q, []store.FieldserviceJob{job})
	if err != nil {
		return st, err
	}
	id := typeid.JobID(job.ID)
	st.JobID, st.Status, st.Visit = &id, job.Status, visitState(views[0].latest())
	return st, nil
}

// visitState is a visit as another service reads it; nil for none.
func visitState(v *store.FieldserviceVisit) *fieldserviceclient.VisitState {
	if v == nil {
		return nil
	}
	out := &fieldserviceclient.VisitState{ID: typeid.VisitID(v.ID), Status: v.Status, StatusReason: v.StatusReason,
		ArrivedAt: utc(v.ArrivedAt), CompletedAt: utc(v.CompletedAt)}
	if v.ResourceID != nil {
		r := typeid.ResourceID(*v.ResourceID)
		out.ResourceID = &r
	}
	return out
}

// moveJob moves job to status, keeping the change in its history.
func (s *Service) moveJob(ctx context.Context, q *store.Queries, job store.FieldserviceJob, to string) (
	store.FieldserviceJob, error) {
	next, err := q.SetJobStatus(ctx, store.SetJobStatusParams{Status: to, ID: job.ID})
	if err != nil {
		return next, err
	}
	from := job.Status
	return next, q.RecordStatus(ctx, store.RecordStatusParams{JobID: job.ID, FromStatus: &from, ToStatus: to})
}

// occurrenceContent is the job an occurrence makes, as the item and Customers say.
func occurrenceContent(it fieldserviceclient.OccurrenceJob, place customersclient.Place,
	customer customersclient.Customer) (store.InsertOccurrenceJobParams, error) {
	address, err := site{customer: customer, place: place}.address()
	if err != nil {
		return store.InsertOccurrenceJobParams{}, err
	}
	summary := it.Summary
	if len([]rune(summary)) > 200 {
		summary = string([]rune(summary)[:200])
	}
	// The occurrence's window is the job's arrival window, for route planning; none is any time in the day.
	var promised []ArrivalWindow
	if it.Window != nil {
		promised = []ArrivalWindow{{StartAt: it.Window.StartAt, EndAt: it.Window.EndAt}}
	}
	ws, err := checkWindows("window", promised)
	if err != nil {
		return store.InsertOccurrenceJobParams{}, err
	}
	p := store.InsertOccurrenceJobParams{ID: it.ID.UUID(), Summary: summary, Notes: it.Notes,
		CustomerID: customer.ID.UUID(), CustomerName: customer.Name, PlaceID: place.ID.UUID(),
		PlaceLabel: place.Label, Address: address, ArrivalWindows: ws.raw, WindowFrom: ws.from,
		WindowUntil: ws.until, AgreementID: new(it.AgreementID.UUID()), OccurrenceID: new(it.OccurrenceID.UUID())}
	if place.Point != nil {
		p.Longitude, p.Latitude = &place.Point.Longitude, &place.Point.Latitude
	}
	return p, nil
}

// occurrenceWork gives an occurrence's job its line (the service, at the occurrence's price) and its visit under way
// the occurrence's time and window: visit, when it has one nobody's been given, is made over; otherwise one is made.
func occurrenceWork(ctx context.Context, q *store.Queries, job uuid.UUID, it fieldserviceclient.OccurrenceJob,
	item *catalogclient.Item, visit *store.FieldserviceVisit) error {
	if err := q.ClearLines(ctx, job); err != nil {
		return err
	}
	if item != nil {
		price, currency := "0", item.UnitPrice.Currency
		if it.Price != nil {
			price, currency = strconv.FormatInt(it.Price.Amount, 10), it.Price.Currency
		}
		if _, err := q.AddLine(ctx, store.AddLineParams{JobID: job, ItemID: item.ID.UUID(), Name: item.Name,
			Kind: item.Kind, Quantity: "1", Unit: item.UnitPrice.Per, UnitPriceAmount: price,
			UnitPriceCurrency: currency, TaxBehavior: item.TaxBehavior, TaxCode: item.TaxCode,
			Duration: item.Duration}); err != nil {
			return err
		}
	}
	wall, err := it.Start.Wall()
	if err != nil {
		return err
	}
	at, err := it.Start.Instant()
	if err != nil {
		return err
	}
	seconds := it.DurationSeconds
	var winStart, winEnd *time.Time
	if it.Window != nil {
		ws, err1 := it.Window.StartAt.Wall()
		we, err2 := it.Window.EndAt.Wall()
		if err1 == nil && err2 == nil && ws.Before(we) {
			winStart, winEnd = &ws, &we
		}
	}
	if visit != nil {
		p := visitParams(*visit)
		p.StartLocal, p.Zone, p.StartsAt, p.DurationSeconds = &wall, &it.Start.Zone, &at, &seconds
		p.WindowStartLocal, p.WindowEndLocal = winStart, winEnd
		_, err := q.UpdateVisit(ctx, p)
		return err
	}
	_, err = q.CreateVisit(ctx, store.CreateVisitParams{JobID: job, Status: VisitScheduled, StartLocal: &wall,
		Zone: &it.Start.Zone, StartsAt: &at, DurationSeconds: &seconds, WindowStartLocal: winStart,
		WindowEndLocal: winEnd})
	return err
}
