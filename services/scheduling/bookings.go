package scheduling

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/scheduling/internal/store"
)

// MaxBooking is the longest a booking may be.
const MaxBooking = 14 * 24 * time.Hour

func (s *Service) registerBookings(api huma.API) {
	tags := []string{"Scheduling"}
	read, write := auth.Workspace(scope.BookingsRead), auth.Workspace(scope.BookingsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-booking", Method: http.MethodPost, Path: bookings, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("scheduling.booking:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated,
		Summary:       "Book time on a resource",
		Description: "Books a resource from `start_at` to `end_at`, local times in one IANA zone (9:00 to 10:30 in " +
			"America/Denver), or from `start_at` for `duration` seconds. The range is half-open, so 9:00 to 10:00 " +
			"and 10:00 to 11:00 don't overlap. A resource is never booked twice at once: a booking that overlaps " +
			"another of the same resource is 409, and nothing is booked; find free time with `GET .../open-slots`. " +
			"Hours outside the resource's working calendar may still be booked. `subject` names what it's for in " +
			"another app (a job). Send `id` to give it the ID you made (a `booking_` TypeID over a UUIDv7): the " +
			"same create sent again answers 200, changing nothing. Answers 201 with the booking. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.createBooking)
	huma.Register(api, huma.Operation{
		OperationID: "list-bookings", Method: http.MethodGet, Path: bookings, Tags: tags, Security: read,
		Extensions: httpapi.Permission("scheduling.booking:read", httpapi.Tool()),
		Summary:    "List bookings",
		Description: "The workspace's bookings by start time, a page at a time. `from` and `to` (instants, RFC " +
			"3339) keep those meeting that range, such as a day; `resource_id` (repeat it, or separate IDs with " +
			"commas) keeps one person's or several, for a route or a board; `subject_object` with `subject_id` " +
			"keeps one record's (a job's). To answer \"what's on Sam's route today\", find Sam's resource with " +
			"`GET .../resources?q=sam`, then list its bookings from the day's start to its end. Reads only; " +
			"changes nothing.",
	}, s.listBookings)
	huma.Register(api, huma.Operation{
		OperationID: "get-booking", Method: http.MethodGet, Path: bookings + "/{bookingId}", Tags: tags,
		Extensions: httpapi.Permission("scheduling.booking:read", httpapi.Tool()),
		Security:   read,
		Summary:    "Get a booking",
		Description: "One of the workspace's bookings, with its local times, the instants they are, and the " +
			"`version` to send in `If-Match`. Any other, another workspace's included, is 404. Reads only; changes " +
			"nothing.",
	}, s.getBooking)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-booking", Method: http.MethodPatch, Path: bookings + "/{bookingId}", Tags: tags,
		Extensions: httpapi.Permission("scheduling.booking:edit", httpapi.Tool()),
		Security:   write,
		Summary:    "Move or change a booking",
		Description: "Moves a booking to another time or resource, or changes its title, as a JSON merge patch: a " +
			"field left out stays as it is. Send `start_at` alone to move it and keep its length (\"move Tuesday's " +
			"2pm to Thursday\": the same local time on Thursday); send `end_at` or `duration` too to change its " +
			"length; `resource_id` hands it to another resource. A move that would overlap another booking of the " +
			"resource is 409, and changes nothing. Send `If-Match` with the version you saw to be refused (412) " +
			"if it changed since, and an `Idempotency-Key` to retry safely. Answers with the booking.",
	}), s.updateBooking)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-booking", Method: http.MethodDelete, Path: bookings + "/{bookingId}", Tags: tags,
		Extensions: httpapi.Permission("scheduling.booking:delete", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusNoContent,
		Summary: "Cancel a booking",
		Description: "Cancels a booking: the time is free again, and the changes feed reports it deleted. What it " +
			"was for (a job) isn't changed: that's its app's. Idempotent: one already cancelled is 204 too. Send " +
			"`If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.deleteBooking)
	huma.Register(api, huma.Operation{
		OperationID: "list-booking-changes", Method: http.MethodGet, Path: bookings + "/changes", Tags: tags,
		Extensions: httpapi.Permission("scheduling.booking:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Security:   read,
		Summary:    "List what changed in the bookings",
		Description: "Every booking made, moved or cancelled since the cursor, in the order the changes happened, " +
			"each once, as it is now: one cancelled is its tombstone, with `deleted_at` set. For keeping a copy, as " +
			"a device offline does: start with no cursor, then follow `Link`, on every page: an empty page means " +
			"you're caught up. Reads only; changes nothing.",
	}, s.bookingChanges)
}

// BookingPeriod is a half-open range of instants, [start_at, end_at).
type BookingPeriod struct {
	StartAt time.Time `json:"start_at" doc:"Its start, in UTC." example:"2027-01-05T16:00:00Z"`
	EndAt   time.Time `json:"end_at" doc:"Its end, in UTC: the first moment after it." example:"2027-01-05T17:30:00Z"`
}

// BookingSubject is what a booking is for, in another app: an object's key and the record's ID.
type BookingSubject struct {
	Object string `json:"object" pattern:"^[a-z][a-z0-9_]*\\.[a-z][a-z0-9_]*$" doc:"The record's object, as app.object." example:"fieldservice.job"`
	ID     string `json:"id" maxLength:"90" doc:"The record's ID, a TypeID." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
}

// Booking is time booked on a resource.
type Booking struct {
	ID         typeid.BookingID  `json:"id" doc:"The booking's ID."`
	ResourceID typeid.ResourceID `json:"resource_id" doc:"The resource booked."`
	StartAt    localtime.Time    `json:"start_at" doc:"When it starts, local, in its zone."`
	EndAt      localtime.Time    `json:"end_at" doc:"When it ends, local, in the same zone."`
	Period     BookingPeriod     `json:"period" doc:"The instants it runs between, derived from its local times."`
	Duration   int64             `json:"duration" doc:"How long it is, in whole seconds." example:"5400"`
	Title      string            `json:"title" doc:"What it is, for people, or empty." example:"Furnace tune-up"`
	Subject    *BookingSubject   `json:"subject" required:"false" doc:"What it's for in another app, or null."`
	Version    int32             `json:"version" doc:"How many times it's been written: 1 when made. Send it in If-Match." example:"1"`
	CreatedAt  time.Time         `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt  time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

// BookingChange is one entry in the bookings' changes feed: a booking as it is now, or, with deleted_at set, the
// tombstone of one cancelled.
type BookingChange struct {
	Booking
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was cancelled, in UTC, for a tombstone: drop your copy. Null otherwise." example:"2026-12-09T16:00:00Z"`
}

func toBooking(r store.GetBookingRow) Booking {
	b := Booking{ID: typeid.BookingID(r.ID), ResourceID: typeid.ResourceID(r.ResourceID),
		StartAt:  localtime.Time{Local: r.StartLocal.Format(localtime.Layout), Zone: r.Zone},
		EndAt:    localtime.Time{Local: r.EndLocal.Format(localtime.Layout), Zone: r.Zone},
		Period:   BookingPeriod{StartAt: r.StartAt.UTC(), EndAt: r.EndAt.UTC()},
		Duration: int64(r.EndAt.Sub(r.StartAt) / time.Second), Title: r.Title, Version: r.Version,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
	if r.SubjectObject != nil && r.SubjectID != nil && r.SubjectPrefix != nil {
		b.Subject = &BookingSubject{Object: *r.SubjectObject, ID: typeid.Encode(*r.SubjectPrefix, *r.SubjectID)}
	}
	return b
}

type bookingBody struct {
	ID         *typeid.BookingID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a booking_ TypeID over a UUIDv7. One is made if it's left out."`
	ResourceID typeid.ResourceID `json:"resource_id" doc:"The resource to book."`
	StartAt    localtime.Time    `json:"start_at" doc:"When it starts: a local time and its IANA zone."`
	EndAt      *localtime.Time   `json:"end_at,omitempty" required:"false" doc:"When it ends, local, in the same zone. Send this or duration."`
	Duration   *int64            `json:"duration,omitempty" required:"false" minimum:"60" maximum:"1209600" doc:"How long it is, in whole seconds, instead of end_at." example:"5400"`
	Title      string            `json:"title,omitempty" required:"false" maxLength:"200" doc:"What it is, for people." example:"Furnace tune-up"`
	Subject    *BookingSubject   `json:"subject,omitempty" required:"false" doc:"What it's for in another app."`
}

type createBookingInput struct {
	httpapi.InWorkspace
	Body bookingBody
}

type bookingOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The booking's version, quoted: send it in If-Match."`
	Body   Booking
}

type bookingInput struct {
	httpapi.InWorkspace
	BookingID typeid.BookingID `path:"bookingId" doc:"The booking's ID."`
}

type writeBookingInput struct {
	httpapi.InWorkspace
	BookingID typeid.BookingID `path:"bookingId" doc:"The booking's ID."`
	httpapi.Precondition
}

type updateBookingInput struct {
	httpapi.InWorkspace
	BookingID typeid.BookingID `path:"bookingId" doc:"The booking's ID."`
	httpapi.Precondition
	Body struct {
		ResourceID *typeid.ResourceID    `json:"resource_id,omitempty" required:"false" doc:"The resource to hand it to."`
		StartAt    *localtime.Time       `json:"start_at,omitempty" required:"false" doc:"Its new start, local, in its zone: alone, it moves the booking and keeps its length."`
		EndAt      *localtime.Time       `json:"end_at,omitempty" required:"false" doc:"Its new end, local, in the start's zone."`
		Duration   *int64                `json:"duration,omitempty" required:"false" minimum:"60" maximum:"1209600" doc:"Its new length, in whole seconds, instead of end_at." example:"3600"`
		Title      httpapi.Patch[string] `json:"title" required:"false" maxLength:"200" doc:"What it is, or null for nothing." example:"Furnace repair"`
	} `contentType:"application/merge-patch+json"`
}

type listBookingsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	From          time.Time `query:"from" doc:"Only those ending after this instant, RFC 3339." example:"2027-01-05T07:00:00Z"`
	To            time.Time `query:"to" doc:"Only those starting before this instant, RFC 3339." example:"2027-01-06T07:00:00Z"`
	ResourceIDs   []string  `query:"resource_id" doc:"Only these resources' bookings: resource_ TypeIDs." example:"resource_01kc54x3swfmn9p7jcbnq7z2mv"`
	SubjectObject string    `query:"subject_object" doc:"With subject_id, only the bookings for this record: its object." example:"fieldservice.job"`
	SubjectID     string    `query:"subject_id" doc:"With subject_object, the record's ID." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
}

type listBookingsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Booking `nullable:"false"`
}

type bookingChangesOutput struct {
	Link string          `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []BookingChange `nullable:"false"`
}

// errBooked is a booking's answer when it would overlap another of its resource's.
var errBooked = huma.Error409Conflict("That resource is already booked for some of that time. Find an open slot, " +
	"or book another resource.")

var objectKey = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

// span is a booking's times, checked: its local start and end, read as UTC, its zone, and the instants they are.
type span struct {
	startLocal, endLocal time.Time
	zone                 string
	startAt, endAt       time.Time
}

// newSpan checks a start, and an end or a duration, at field.
func newSpan(field string, start localtime.Time, end *localtime.Time, duration *int64) (span, error) {
	var sp span
	if err := start.Validate(); err != nil {
		return sp, httpapi.Invalid(field+".start_at", err.Error())
	}
	loc, _ := localtime.Location(start.Zone)
	sp.zone = loc.String()
	sp.startLocal, _ = start.Wall()
	sp.startAt, _ = start.Instant()
	switch {
	case end != nil && duration != nil:
		return sp, httpapi.Invalid(field+".end_at", "send end_at or duration, not both")
	case end != nil:
		if end.Zone != start.Zone {
			return sp, httpapi.Invalid(field+".end_at.zone", "must be the start's zone")
		}
		if err := end.Validate(); err != nil {
			return sp, httpapi.Invalid(field+".end_at", err.Error())
		}
		sp.endLocal, _ = end.Wall()
		sp.endAt, _ = end.Instant()
	case duration != nil:
		sp.endAt = sp.startAt.Add(time.Duration(*duration) * time.Second)
		sp.endLocal = wall(sp.endAt.In(loc))
	default:
		return sp, httpapi.Invalid(field+".end_at", "send end_at or duration")
	}
	if !sp.endAt.After(sp.startAt) || !sp.endLocal.After(sp.startLocal) {
		return sp, httpapi.Invalid(field+".end_at", "must be after start_at")
	}
	if sp.endAt.Sub(sp.startAt) > MaxBooking {
		return sp, httpapi.Invalid(field+".end_at", "a booking is 14 days at most")
	}
	return sp, nil
}

// wall is t's wall clock, as a time in UTC: how a local time is stored.
func wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

// checkResource refuses a booking of a resource that isn't there or can't be booked.
func checkResource(ctx context.Context, q *store.Queries, id uuid.UUID, field string) error {
	r, err := q.GetResource(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Invalid(field, "isn't one of the workspace's resources")
	}
	if err != nil {
		return err
	}
	if !r.Active {
		return httpapi.Invalid(field, "isn't active, so it can't be booked")
	}
	return nil
}

func (s *Service) createBooking(ctx context.Context, in *createBookingInput) (*bookingOutput, error) {
	b := in.Body
	sp, err := newSpan("body", b.StartAt, b.EndAt, b.Duration)
	if err != nil {
		return nil, err
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	params := store.CreateBookingParams{ResourceID: b.ResourceID.UUID(), StartLocal: sp.startLocal,
		EndLocal: sp.endLocal, Zone: sp.zone, StartAt: sp.startAt, EndAt: sp.endAt, Title: strings.TrimSpace(b.Title),
		CreateDigest: digest, CreatedBy: who(ctx)}
	if b.Subject != nil {
		if !objectKey.MatchString(b.Subject.Object) {
			return nil, httpapi.Invalid("body.subject.object", "must be an object's key, as fieldservice.job")
		}
		prefix, id, err := typeid.Split(b.Subject.ID)
		if err != nil {
			return nil, httpapi.Invalid("body.subject.id", "must be a TypeID")
		}
		params.SubjectObject, params.SubjectID, params.SubjectPrefix = &b.Subject.Object, &id, &prefix
	}
	if b.ID != nil {
		id := b.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
		params.ID = &id
	}
	status := http.StatusCreated
	var row store.GetBookingRow
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		made, err := q.CreateBooking(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			have, err := q.BookingDigest(ctx, *params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(have, digest) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			if row, err = q.GetBooking(ctx, *params.ID); errors.Is(err, pgx.ErrNoRows) {
				return httpapi.IDTaken()
			}
			status = http.StatusOK
			return err
		}
		if err != nil {
			return err
		}
		row = store.GetBookingRow(made)
		return checkResource(ctx, q, params.ResourceID, "body.resource_id")
	})
	return bookingAnswer(status, row, err)
}

func bookingAnswer(status int, row store.GetBookingRow, err error) (*bookingOutput, error) {
	if isConstraint(err, "bookings_no_overlap") {
		return nil, errBooked
	}
	if isConstraint(err, "bookings_resource_id_fkey") {
		return nil, httpapi.Invalid("body.resource_id", "isn't one of the workspace's resources")
	}
	if err != nil {
		return nil, err
	}
	b := toBooking(row)
	return &bookingOutput{Status: status, ETag: httpapi.VersionTag(b.Version), Body: b}, nil
}

// bookingKey is where a page of bookings starts: after this start, and ID.
type bookingKey struct {
	Start time.Time `json:"s"`
	ID    uuid.UUID `json:"i"`
}

func (s *Service) listBookings(ctx context.Context, in *listBookingsInput) (*listBookingsOutput, error) {
	var after bookingKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListBookingsParams{RowLimit: in.Fetch(), ResourceIds: []uuid.UUID{}}
	if ok {
		params.AfterStart, params.AfterID = &after.Start, &after.ID
	}
	if !in.From.IsZero() {
		params.EndsAfter = &in.From
	}
	if !in.To.IsZero() {
		params.StartsBefore = &in.To
	}
	ids, err := resourceIDs("query.resource_id", in.ResourceIDs)
	if err != nil {
		return nil, err
	}
	params.ResourceIds = ids
	if in.SubjectObject != "" || in.SubjectID != "" {
		_, id, err := typeid.Split(in.SubjectID)
		if err != nil || !objectKey.MatchString(in.SubjectObject) {
			return nil, httpapi.Invalid("query.subject_id", "send subject_object and subject_id together: an "+
				"object's key and a TypeID")
		}
		params.SubjectObject, params.SubjectID = &in.SubjectObject, &id
	}
	var rows []store.ListBookingsRow
	err = s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListBookings(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ListBookingsRow) any {
		return bookingKey{Start: r.StartAt, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Booking, 0, len(rows))
	for _, r := range rows {
		out = append(out, toBooking(store.GetBookingRow(r)))
	}
	return &listBookingsOutput{Link: link, Body: out}, nil
}

// resourceIDs reads resource IDs from a query, each repeated or comma-separated.
func resourceIDs(field string, values []string) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			if part = strings.TrimSpace(part); part == "" {
				continue
			}
			u, err := typeid.Decode("resource", part)
			if err != nil {
				return nil, httpapi.Invalid(field, "must be resource_ TypeIDs")
			}
			out = append(out, u)
		}
	}
	if len(out) > 100 {
		return nil, httpapi.Invalid(field, "100 at most")
	}
	return out, nil
}

func (s *Service) getBooking(ctx context.Context, in *bookingInput) (*bookingOutput, error) {
	var row store.GetBookingRow
	err := s.run(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetBooking(ctx, in.BookingID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	return bookingAnswer(http.StatusOK, row, err)
}

func (s *Service) updateBooking(ctx context.Context, in *updateBookingInput) (*bookingOutput, error) {
	b := in.Body
	id := in.BookingID.UUID()
	var row store.GetBookingRow
	err := s.write(ctx, in.Precondition, func(q *store.Queries) (int32, error) {
		return q.LockBooking(ctx, id)
	}, func(q *store.Queries) error {
		cur, err := q.GetBooking(ctx, id)
		if err != nil {
			return err
		}
		params, err := moved(cur, b.ResourceID, b.StartAt, b.EndAt, b.Duration)
		if err != nil {
			return err
		}
		params.Title, params.UpdatedBy = cur.Title, who(ctx)
		if b.Title.Sent {
			params.Title = strings.TrimSpace(b.Title.Value) // null clears it: the zero value
		}
		if b.ResourceID != nil {
			if err := checkResource(ctx, q, params.ResourceID, "body.resource_id"); err != nil {
				return err
			}
		}
		made, err := q.UpdateBooking(ctx, params)
		row = store.GetBookingRow(made)
		return err
	})
	return bookingAnswer(http.StatusOK, row, err)
}

// moved is cur's update for a move: to another resource, another start (keeping its length unless an end or a
// duration comes too), or both.
func moved(cur store.GetBookingRow, resource *typeid.ResourceID, start, end *localtime.Time,
	duration *int64) (store.UpdateBookingParams, error) {
	p := store.UpdateBookingParams{ID: cur.ID, ResourceID: cur.ResourceID, StartLocal: cur.StartLocal,
		EndLocal: cur.EndLocal, Zone: cur.Zone, StartAt: cur.StartAt, EndAt: cur.EndAt}
	if resource != nil {
		p.ResourceID = resource.UUID()
	}
	if start == nil && end == nil && duration == nil {
		return p, nil
	}
	from := localtime.Time{Local: cur.StartLocal.Format(localtime.Layout), Zone: cur.Zone}
	if start != nil {
		from = *start
	}
	if end == nil && duration == nil {
		keep := int64(cur.EndAt.Sub(cur.StartAt) / time.Second)
		duration = &keep
	}
	sp, err := newSpan("body", from, end, duration)
	if err != nil {
		return p, err
	}
	p.StartLocal, p.EndLocal, p.Zone, p.StartAt, p.EndAt = sp.startLocal, sp.endLocal, sp.zone, sp.startAt, sp.endAt
	return p, nil
}

func (s *Service) deleteBooking(ctx context.Context, in *writeBookingInput) (*struct{}, error) {
	id := in.BookingID.UUID()
	err := s.write(ctx, in.Precondition, func(q *store.Queries) (int32, error) {
		return q.LockBooking(ctx, id)
	}, func(q *store.Queries) error {
		_, err := q.DeleteBooking(ctx, store.DeleteBookingParams{ID: id, UpdatedBy: who(ctx)})
		return err
	})
	if errors.Is(err, errNotFound) {
		return nil, nil // idempotent: already cancelled, never there, or another workspace's, alike
	}
	return nil, err
}

func (s *Service) bookingChanges(ctx context.Context, in *changesInput) (*bookingChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.BookingChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.BookingChangesRow
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err = q.BookingChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.BookingChangesRow) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]BookingChange, 0, len(rows))
	for _, r := range rows {
		out = append(out, BookingChange{Booking: toBooking(store.GetBookingRow(r)), DeletedAt: r.DeletedAt})
	}
	return &bookingChangesOutput{Link: link, Body: out}, nil
}
