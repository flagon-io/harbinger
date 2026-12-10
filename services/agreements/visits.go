package agreements

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

const visitsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/visits"

func (s *Service) registerVisits(api huma.API) {
	tags := []string{"Visits"}
	huma.Register(api, huma.Operation{
		OperationID: "list-visits", Method: http.MethodGet, Path: visitsPath, Tags: tags, Security: read, Extensions: httpapi.Tool(),
		Summary: "List visits in a period",
		Description: "The visits agreements have made that are planned between `from` and `until` (instants, " +
			"half-open), in order, a page at a time: everyone's, one technician's (`technician_id`), or those " +
			"nobody is assigned yet (`unassigned=true`), narrowed to a status if it says. A day's route is its " +
			"technician's visits that day, by `route_position`.",
	}, s.listVisits)
	huma.Register(api, huma.Operation{
		OperationID: "visit-changes", Method: http.MethodGet, Path: visitsPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.NotTool(httpapi.ChangesFeed), Summary: "Visits changed since a cursor",
		Description: "Every visit made, changed or taken back after the cursor, in the order the changes were " +
			"made, narrowed to one technician's if it says: what a technician's phone keeps its day current with. " +
			"Changes nothing. The Link header always names the next page: follow it now while pages come back " +
			"full, and later to catch up; an empty page means caught up.",
	}, s.visitChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-visit", Method: http.MethodGet, Path: visitsPath + "/{visitId}", Tags: tags,
		Security: read, Extensions: httpapi.Tool(), Summary: "Get a visit",
		Description: "One visit, with where and when it is, what's done there, who's to do it and how far it's got.",
	}, s.getVisit)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-visit", Method: http.MethodPatch, Path: visitsPath + "/{visitId}", Tags: tags,
		Security: write, Extensions: httpapi.Tool(), Summary: "Assign, order or move a visit",
		Description: "Changes what's sent of a visit (a merge patch): who's to do it (`technician_id`, null for " +
			"nobody), its place in their day (`route_position`), and when it's planned for (`scheduled`, a local " +
			"time in the visit's zone). It doesn't change the agreement. Send If-Match with its version: 412 when " +
			"it's changed since.",
	}), s.updateVisit)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "record-visit-event", Method: http.MethodPost, Path: visitsPath + "/{visitId}/events",
		Tags: tags, Security: write, Extensions: httpapi.Tool(), DefaultStatus: http.StatusCreated, Summary: "Record something at a visit",
		Description: "Appends what a person did at a visit, with when and where their device says it was: " +
			"`started` moves it to in progress, `completed` (with the customer's signature, if they signed) " +
			"completes it, `skipped` (with why, in `note`) skips it, and `note` only records the note. Nothing " +
			"recorded is ever changed. Send `id`, made by the client, so a phone's queue replayed later records it " +
			"once: the same ID again answers what it recorded. A completed or skipped visit takes notes only (409).",
	}), s.recordEvent)
	huma.Register(api, huma.Operation{
		OperationID: "list-visit-events", Method: http.MethodGet, Path: visitsPath + "/{visitId}/events",
		Tags: tags, Security: read, Extensions: httpapi.Tool(), Summary: "What was recorded at a visit",
		Description: "Everything recorded at a visit, in the order it was done.",
	}, s.listEvents)
}

// VisitInput names a visit in a workspace: the input of its operations.
type VisitInput struct {
	httpapi.InWorkspace
	VisitID typeid.VisitID `path:"visitId" doc:"The visit's ID."`
}

type visitOutput struct {
	ETag string `header:"ETag" doc:"The visit's version, quoted: what If-Match names."`
	Body Visit
}

var errNoVisit = huma.Error404NotFound("There's no such visit.")

type listVisitsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	From         time.Time `query:"from" required:"true" doc:"The start of the period, an instant." example:"2027-01-11T05:00:00Z"`
	Until        time.Time `query:"until" required:"true" doc:"Its end, an instant, not included: at most 62 days after from." example:"2027-01-12T05:00:00Z"`
	TechnicianID string    `query:"technician_id" doc:"Only this member's." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Unassigned   bool      `query:"unassigned" doc:"Only those nobody is assigned yet." example:"false"`
	Status       string    `query:"status" enum:"scheduled,in_progress,completed,skipped,cancelled" doc:"Only those with this status."`
}

type listVisitsOutput struct {
	Link string  `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Visit `nullable:"false"`
}

type visitKey struct {
	At time.Time `json:"at"`
	ID uuid.UUID `json:"id"`
}

func (s *Service) listVisits(ctx context.Context, in *listVisitsInput) (*listVisitsOutput, error) {
	if !in.Until.After(in.From) || in.Until.Sub(in.From) > 62*24*time.Hour {
		return nil, invalid("query.until", "is after from, by 62 days at most")
	}
	var after visitKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListVisitsParams{FromAt: in.From, UntilAt: in.Until, Unassigned: in.Unassigned, RowLimit: in.Fetch()}
	if ok {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	if in.TechnicianID != "" {
		id, err := typeid.Parse[typeid.UserID](in.TechnicianID)
		if err != nil {
			return nil, invalid("query.technician_id", "is a member's user ID")
		}
		params.TechnicianID = new(id.UUID())
	}
	if in.Status != "" {
		params.Status = &in.Status
	}
	var rows []store.AgreementsVisit
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListVisits(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(v store.AgreementsVisit) any {
		return visitKey{At: v.ScheduledAt, ID: v.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Visit, 0, len(rows))
	for _, v := range rows {
		out = append(out, toVisit(v))
	}
	return &listVisitsOutput{Link: link, Body: out}, nil
}

type visitChangesInput struct {
	ChangesInput
	TechnicianID string `query:"technician_id" doc:"Only this member's visits." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
}

type visitChangesOutput struct {
	Link string  `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Visit `nullable:"false"`
}

func (s *Service) visitChanges(ctx context.Context, in *visitChangesInput) (*visitChangesOutput, error) {
	from, err := in.from(ctx)
	if err != nil {
		return nil, err
	}
	params := store.VisitChangesParams{Xact: xactOf(from), ID: from.ID, RowLimit: in.Fetch()}
	if in.TechnicianID != "" {
		id, err := typeid.Parse[typeid.UserID](in.TechnicianID)
		if err != nil {
			return nil, invalid("query.technician_id", "is a member's user ID")
		}
		params.TechnicianID = new(id.UUID())
	}
	var rows []store.AgreementsVisit
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.VisitChanges(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := offline.Feed(ctx, in.Page, from, rows,
		func(v store.AgreementsVisit) offline.Cursor { return cursorOf(v.ChangedXact, v.ID) }, toVisit)
	if err != nil {
		return nil, err
	}
	return &visitChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getVisit(ctx context.Context, in *VisitInput) (*visitOutput, error) {
	var v store.AgreementsVisit
	err := s.run(ctx, func(q *store.Queries) (err error) {
		v, err = q.GetVisit(ctx, in.VisitID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && v.DeletedAt != nil) {
		return nil, errNoVisit
	}
	if err != nil {
		return nil, err
	}
	return &visitOutput{ETag: etag(v.Version), Body: toVisit(v)}, nil
}

type updateVisitInput struct {
	VisitInput
	offline.IfMatch
	Body struct {
		TechnicianID  httpapi.Patch[typeid.UserID] `json:"technician_id" required:"false" doc:"The member who's to do it; null for nobody."`
		RoutePosition httpapi.Patch[int32]         `json:"route_position" required:"false" minimum:"1" maximum:"500" doc:"Its place in its technician's day, from 1; null for none." example:"3"`
		Scheduled     *LocalTime                   `json:"scheduled" required:"false" doc:"When it's planned for: a local time in the visit's zone."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateVisit(ctx context.Context, in *updateVisitInput) (*visitOutput, error) {
	if _, _, err := in.Version(); err != nil {
		return nil, err
	}
	b := in.Body
	var v store.AgreementsVisit
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := q.LockVisit(ctx, in.VisitID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoVisit
		}
		if err != nil {
			return err
		}
		if err := in.Check(cur.Version); err != nil {
			return err
		}
		p := store.AssignVisitParams{ID: cur.ID, TechnicianID: cur.TechnicianID, RoutePosition: cur.RoutePosition,
			ScheduledLocal: cur.ScheduledLocal, ScheduledAt: cur.ScheduledAt}
		if b.TechnicianID.Sent {
			p.TechnicianID = nil
			if b.TechnicianID.Set() {
				p.TechnicianID = new(b.TechnicianID.Value.UUID())
			}
		}
		if b.RoutePosition.Sent {
			p.RoutePosition = nil
			if b.RoutePosition.Set() {
				p.RoutePosition = &b.RoutePosition.Value
			}
		}
		if b.Scheduled != nil {
			if cur.Status != "scheduled" {
				return huma.Error409Conflict("Only a visit not yet started can be moved: this one is " + cur.Status + ".")
			}
			if b.Scheduled.Zone != cur.Zone {
				return invalid("body.scheduled.zone", "is the visit's zone, "+cur.Zone)
			}
			loc, err := time.LoadLocation(cur.Zone)
			if err != nil {
				return err
			}
			t, err := recurrence.ParseLocal(b.Scheduled.Local, loc)
			if err != nil {
				return invalid("body.scheduled.local", "is a local time, such as 2027-01-12T09:00:00")
			}
			p.ScheduledLocal, p.ScheduledAt = wall(t), t.UTC()
		}
		v, err = q.AssignVisit(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &visitOutput{ETag: etag(v.Version), Body: toVisit(v)}, nil
}

type recordEventInput struct {
	VisitInput
	Body struct {
		ID        *typeid.VisitEventID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), so a replayed queue records it once." example:"visitevent_01kc54x3swfmn9p7jcbnq7z2mv"`
		Kind      string               `json:"kind" enum:"started,completed,skipped,note" doc:"What's recorded." example:"completed"`
		Recorded  offline.Recorded     `json:"recorded" doc:"When and where the device says it was done."`
		Note      string               `json:"note,omitempty" required:"false" maxLength:"5000" doc:"What they want kept: a skip's reason, what they saw." example:"Treated the perimeter; no activity inside."`
		SignedBy  string               `json:"signed_by,omitempty" required:"false" maxLength:"200" doc:"A completion's signer, as they gave their name." example:"Dana Whitfield"`
		Signature string               `json:"signature,omitempty" required:"false" maxLength:"300000" doc:"A completion's signature: an image's data URL (PNG or SVG)." example:"data:image/png;base64,iVBORw0KGgo="`
	}
}

type eventOutput struct {
	// Status is 200 for a replay of a create the client made before, which changes nothing.
	Status int
	Body   VisitEvent
}

func (s *Service) recordEvent(ctx context.Context, in *recordEventInput) (*eventOutput, error) {
	b := in.Body
	if b.Kind == "skipped" && strings.TrimSpace(b.Note) == "" {
		return nil, invalid("body.note", "says why it was skipped")
	}
	if b.Signature != "" && !strings.HasPrefix(b.Signature, "data:image/png;base64,") &&
		!strings.HasPrefix(b.Signature, "data:image/svg+xml") {
		return nil, invalid("body.signature", "is a PNG or SVG image's data URL")
	}
	if (b.SignedBy != "" || b.Signature != "") && b.Kind != "completed" {
		return nil, invalid("body.signature", "comes with a completion")
	}
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	data, _ := json.Marshal(eventData{SignedBy: strings.TrimSpace(b.SignedBy), Signature: b.Signature})
	var e store.AgreementsVisitEvent
	status := http.StatusCreated
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// The client's ID again: what it recorded, as it was, whatever has happened since.
		if prior, err := q.GetVisitEvent(ctx, id); err == nil {
			if prior.VisitID != in.VisitID.UUID() || prior.Kind != b.Kind || !prior.RecordedAt.Equal(b.Recorded.At) ||
				prior.Note != b.Note {
				return httpapi.IDTaken()
			}
			e, status = prior, http.StatusOK
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		v, err := q.LockVisit(ctx, in.VisitID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoVisit
		}
		if err != nil {
			return err
		}
		done := v.Status == "completed" || v.Status == "skipped" || v.Status == "cancelled"
		if done && b.Kind != "note" {
			return huma.Error409Conflict("It's " + v.Status + " already: only a note can be added.")
		}
		params := store.InsertVisitEventParams{ID: id, VisitID: v.ID, Kind: b.Kind, RecordedAt: b.Recorded.At.UTC(),
			AccuracyMeters: b.Recorded.Accuracy, ActorID: actor(ctx), Note: b.Note, Data: data}
		if b.Recorded.Point != nil {
			params.Longitude, params.Latitude = &b.Recorded.Point.Longitude, &b.Recorded.Point.Latitude
		}
		n, err := q.InsertVisitEvent(ctx, params)
		if err != nil {
			return err
		}
		if n == 0 {
			return httpapi.IDTaken()
		}
		at := b.Recorded.At.UTC()
		switch b.Kind {
		case "started":
			if v.Status == "scheduled" {
				_, err = q.SetVisitStatus(ctx, store.SetVisitStatusParams{ID: v.ID, Status: "in_progress", StartedAt: &at})
			}
		case "completed":
			_, err = q.SetVisitStatus(ctx, store.SetVisitStatusParams{ID: v.ID, Status: "completed", StartedAt: &at,
				CompletedAt: &at})
		case "skipped":
			_, err = q.SetVisitStatus(ctx, store.SetVisitStatusParams{ID: v.ID, Status: "skipped"})
		}
		if err != nil {
			return err
		}
		e, err = q.GetVisitEvent(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &eventOutput{Status: status, Body: toEvent(e)}, nil
}

type pagedVisitInput struct {
	VisitInput
	httpapi.Page
}

type eventsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []VisitEvent `nullable:"false"`
}

func (s *Service) listEvents(ctx context.Context, in *pagedVisitInput) (*eventsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.VisitEventsParams{VisitID: in.VisitID.UUID(), RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.AgreementsVisitEvent
	if err := s.run(ctx, func(q *store.Queries) error {
		if _, err := q.GetVisit(ctx, params.VisitID); errors.Is(err, pgx.ErrNoRows) {
			return errNoVisit
		} else if err != nil {
			return err
		}
		rows, err = q.VisitEvents(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(e store.AgreementsVisitEvent) any { return e.ID })
	if err != nil {
		return nil, err
	}
	out := make([]VisitEvent, 0, len(rows))
	for _, e := range rows {
		out = append(out, toEvent(e))
	}
	return &eventsOutput{Link: link, Body: out}, nil
}
