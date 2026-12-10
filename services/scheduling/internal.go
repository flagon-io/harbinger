package scheduling

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/typeid"
	schedulingclient "github.com/flagon-io/harbinger/services/scheduling/client"
	"github.com/flagon-io/harbinger/services/scheduling/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/scheduling/client),
// in process or over the private network: never on the public API. Each acts in the workspace the call's service
// token carries, as the request it's made for does, and runs the same code as the operation it mirrors.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+schedulingclient.BookingsPath, s.bookEndpoint)
	mux.HandleFunc("POST "+schedulingclient.BookingMovesPath, s.moveEndpoint)
	mux.HandleFunc("POST "+schedulingclient.BookingCancellationsPath, s.cancelEndpoint)
	mux.HandleFunc("POST "+schedulingclient.BookingLookupsPath, s.bookingLookupsEndpoint)
	mux.HandleFunc("POST "+schedulingclient.ResourceLookupsPath, s.resourceLookupsEndpoint)
	return mux
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), v); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

// answer writes out, or err's status: an operation's refusal keeps its status, anything else is a 500, logged.
func answer(ctx context.Context, w http.ResponseWriter, out any, err error) {
	var status huma.StatusError
	switch {
	case errors.As(err, &status):
		w.WriteHeader(status.GetStatus())
	case err != nil:
		slog.ErrorContext(ctx, "answering a scheduling call", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	case out == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, out)
	}
}

func clientBooking(b Booking) schedulingclient.Booking {
	return schedulingclient.Booking{ID: b.ID, ResourceID: b.ResourceID, StartAt: b.StartAt, EndAt: b.EndAt,
		Start: b.Period.StartAt, End: b.Period.EndAt, Title: b.Title, Version: b.Version}
}

func (s *Service) bookEndpoint(w http.ResponseWriter, r *http.Request) {
	var in schedulingclient.Book
	if !read(w, r, &in) {
		return
	}
	ctx := r.Context()
	body := bookingBody{ID: &in.ID, ResourceID: in.ResourceID, StartAt: in.StartAt, Duration: &in.Duration,
		Title: in.Title}
	if in.Subject != nil {
		body.Subject = &BookingSubject{Object: in.Subject.Object, ID: in.Subject.ID}
	}
	out, err := s.createBooking(ctx, &createBookingInput{Body: body})
	if err != nil {
		answer(ctx, w, nil, err)
		return
	}
	answer(ctx, w, clientBooking(out.Body), nil)
}

func (s *Service) moveEndpoint(w http.ResponseWriter, r *http.Request) {
	var in schedulingclient.Move
	if !read(w, r, &in) {
		return
	}
	ctx := r.Context()
	op := &updateBookingInput{BookingID: in.ID}
	op.Body.ResourceID, op.Body.StartAt, op.Body.Duration = in.ResourceID, in.StartAt, in.Duration
	out, err := s.updateBooking(ctx, op)
	if err != nil {
		answer(ctx, w, nil, err)
		return
	}
	answer(ctx, w, clientBooking(out.Body), nil)
}

func (s *Service) cancelEndpoint(w http.ResponseWriter, r *http.Request) {
	var in schedulingclient.Cancellation
	if !read(w, r, &in) {
		return
	}
	ctx := r.Context()
	_, err := s.deleteBooking(ctx, &writeBookingInput{BookingID: in.ID})
	answer(ctx, w, nil, err)
}

// lookupIDs decodes a lookup's IDs with prefix, refusing more than the most.
func lookupIDs(w http.ResponseWriter, r *http.Request, prefix string) ([]uuid.UUID, bool) {
	var in schedulingclient.Lookup
	if !read(w, r, &in) {
		return nil, false
	}
	if len(in.IDs) > schedulingclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return nil, false
	}
	ids := make([]uuid.UUID, 0, len(in.IDs))
	for _, s := range in.IDs {
		u, err := typeid.Decode(prefix, s)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return nil, false
		}
		ids = append(ids, u)
	}
	return ids, true
}

func (s *Service) bookingLookupsEndpoint(w http.ResponseWriter, r *http.Request) {
	ids, ok := lookupIDs(w, r, "booking")
	if !ok {
		return
	}
	ctx := r.Context()
	var rows []store.GetBookingsRow
	err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.GetBookings(ctx, ids)
		return err
	})
	out := schedulingclient.Bookings{Bookings: make([]schedulingclient.Booking, 0, len(rows))}
	for _, row := range rows {
		out.Bookings = append(out.Bookings, clientBooking(toBooking(store.GetBookingRow(row))))
	}
	answer(ctx, w, out, err)
}

func (s *Service) resourceLookupsEndpoint(w http.ResponseWriter, r *http.Request) {
	ids, ok := lookupIDs(w, r, "resource")
	if !ok {
		return
	}
	ctx := r.Context()
	var rows []store.SchedulingResource
	err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.GetResources(ctx, ids)
		return err
	})
	out := schedulingclient.Resources{Resources: make([]schedulingclient.Resource, 0, len(rows))}
	for _, row := range rows {
		res, cerr := toResource(row)
		if cerr != nil {
			err = cerr
			break
		}
		out.Resources = append(out.Resources, schedulingclient.Resource{ID: res.ID, Name: res.Name,
			UserID: res.UserID, Zone: res.Calendar.Zone, Active: res.Active})
	}
	answer(ctx, w, out, err)
}
