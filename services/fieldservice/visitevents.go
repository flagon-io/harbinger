package fieldservice

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// onSiteReasons are why a visit made can end with nothing done: the visit status reasons a technician gives on site.
var onSiteReasons = []string{"no_access", "not_home", "customer_declined", "part_needed", "weather",
	"unsafe_condition"}

func (s *Service) registerVisitEvents(api huma.API) {
	ext := httpapi.Extensions(httpapi.App(App), httpapi.Tool())
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "record-visit-event", Method: http.MethodPost, Path: visitsPath + "/{visitId}/events",
		Tags: tags, Security: auth.Workspace(scope.JobsWrite),
		Extensions:    httpapi.Permission("fieldservice.job:record-visits", ext),
		DefaultStatus: http.StatusCreated,
		Summary:       "Record something at a visit",
		Description: "Appends what the technician did at a visit, with when and where their device says it was: " +
			"`en_route` (on the way), `arrived` (on site: its job is in progress), `completed` (the work done, with " +
			"the customer's signature if they signed: its job is done), `not_completed` (nothing could be done, " +
			"with `reason` (no_access, not_home, customer_declined, part_needed, weather or unsafe_condition) and " +
			"what happened in `note`: its job waits for another visit), and `note`, which only records the note. " +
			"Nothing recorded is ever changed. Send `id`, made by the device (a visitevent_ TypeID), so a phone's " +
			"queue replayed later records it once: the same ID again answers what it recorded, 200. An ended visit " +
			"takes notes only (409).",
	}), s.recordVisitEvent)
	huma.Register(api, huma.Operation{
		OperationID: "list-visit-events", Method: http.MethodGet, Path: visitsPath + "/{visitId}/events",
		Tags: tags, Security: auth.Workspace(scope.JobsRead),
		Extensions:  httpapi.Permission("fieldservice.job:read", ext),
		Summary:     "What was recorded at a visit",
		Description: "Everything recorded at a visit, in the order it was done, a page at a time. Reads only.",
	}, s.listVisitEvents)
}

type recordVisitEventInput struct {
	VisitInput
	Body struct {
		ID        *typeid.VisitEventID `json:"id,omitempty" required:"false" doc:"An ID the device made (a UUIDv7's), so a replayed queue records it once." example:"visitevent_01kc54x3swfmn9p7jcbnq7z2mv"`
		Kind      string               `json:"kind" enum:"en_route,arrived,completed,not_completed,note" doc:"What's recorded." example:"completed"`
		Recorded  offline.Recorded     `json:"recorded" doc:"When and where the device says it was done."`
		Reason    string               `json:"reason,omitempty" required:"false" enum:"no_access,not_home,customer_declined,part_needed,weather,unsafe_condition" doc:"Why nothing could be done: with not_completed." example:"not_home"`
		Note      string               `json:"note,omitempty" required:"false" maxLength:"5000" doc:"What they want kept: what they saw, what was done." example:"Treated the perimeter; no activity inside."`
		SignedBy  string               `json:"signed_by,omitempty" required:"false" maxLength:"200" doc:"A completion's signer, as they gave their name." example:"Dana Whitfield"`
		Signature string               `json:"signature,omitempty" required:"false" maxLength:"300000" doc:"A completion's signature: an image's data URL (PNG or SVG)." example:"data:image/png;base64,iVBORw0KGgo="`
	}
}

type visitEventOutput struct {
	// Status is 200 for a replay of an event the device sent before, which changes nothing.
	Status int
	Body   VisitEvent
}

// onSite is where each kind takes a visit, from where it may: what it may be from, what it becomes, and what its
// job becomes.
var onSite = map[string]struct {
	from     []string
	to, work string
}{
	"en_route":      {from: []string{VisitHeld, VisitScheduled, VisitDispatched}, to: VisitEnRoute},
	"arrived":       {from: []string{VisitHeld, VisitScheduled, VisitDispatched, VisitEnRoute}, to: VisitOnSite, work: StatusInProgress},
	"completed":     {from: []string{VisitHeld, VisitScheduled, VisitDispatched, VisitEnRoute, VisitOnSite}, to: VisitCompleted, work: StatusDone},
	"not_completed": {from: []string{VisitHeld, VisitScheduled, VisitDispatched, VisitEnRoute, VisitOnSite}, to: VisitNotCompleted, work: StatusNew},
}

func (s *Service) recordVisitEvent(ctx context.Context, in *recordVisitEventInput) (*visitEventOutput, error) {
	b := in.Body
	if b.Kind == "not_completed" && !slices.Contains(onSiteReasons, b.Reason) {
		return nil, httpapi.Invalid("body.reason", "says why nothing could be done")
	}
	if b.Reason != "" && b.Kind != "not_completed" {
		return nil, httpapi.Invalid("body.reason", "comes with not_completed")
	}
	if b.Signature != "" && !strings.HasPrefix(b.Signature, "data:image/png;base64,") &&
		!strings.HasPrefix(b.Signature, "data:image/svg+xml") {
		return nil, httpapi.Invalid("body.signature", "is a PNG or SVG image's data URL")
	}
	if (b.SignedBy != "" || b.Signature != "") && b.Kind != "completed" {
		return nil, httpapi.Invalid("body.signature", "comes with a completion")
	}
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	data, _ := json.Marshal(eventData{Reason: b.Reason, SignedBy: strings.TrimSpace(b.SignedBy),
		Signature: b.Signature})
	at := b.Recorded.At.UTC()
	var e store.FieldserviceVisitEvent
	status := http.StatusCreated
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// The device's ID again: what it recorded, as it was, whatever has happened since.
		if prior, err := q.GetVisitEvent(ctx, id); err == nil {
			if prior.VisitID != in.VisitID.UUID() || prior.Kind != b.Kind || !prior.RecordedAt.Equal(at) ||
				prior.Note != b.Note {
				return httpapi.IDTaken()
			}
			e, status = prior, http.StatusOK
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		v, err := q.GetVisit(ctx, in.VisitID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoVisit
		}
		if err != nil {
			return err
		}
		// The job first, then the visit: the order every write takes them in.
		job, err := q.LockJob(ctx, v.JobID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoVisit
		}
		if err != nil {
			return err
		}
		if v, err = q.LockVisit(ctx, v.ID); err != nil {
			return err
		}
		move, moves := onSite[b.Kind]
		if moves && !slices.Contains(move.from, v.Status) && v.Status != move.to {
			return huma.Error409Conflict("It's " + strings.ReplaceAll(v.Status, "_", " ") +
				" already: only a note can be added.")
		}
		params := store.InsertVisitEventParams{ID: id, VisitID: v.ID, Kind: b.Kind, RecordedAt: at,
			AccuracyMeters: b.Recorded.Accuracy, ActorID: who(ctx), Note: b.Note, Data: data}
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
		if moves && v.Status != move.to {
			p := visitParams(v)
			p.Status = move.to
			switch move.to {
			case VisitOnSite:
				p.ArrivedAt = coalesce(p.ArrivedAt, at)
			case VisitCompleted:
				p.ArrivedAt, p.CompletedAt = coalesce(p.ArrivedAt, at), &at
			case VisitNotCompleted:
				p.StatusReason = &b.Reason
				p.CompletedAt = &at
			}
			if err := s.setVisit(ctx, tx, job, v, p); err != nil {
				return err
			}
			if move.work != "" && job.Status != move.work && !closed(job.Status) {
				if _, err := q.SetJobStatus(ctx, store.SetJobStatusParams{Status: move.work, UpdatedBy: who(ctx),
					ID: job.ID}); err != nil {
					return err
				}
				from := job.Status
				if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: job.ID, FromStatus: &from,
					ToStatus: move.work, RecordedAt: &at, ChangedBy: who(ctx)}); err != nil {
					return err
				}
			}
		} else if err := q.TouchJob(ctx, store.TouchJobParams{ID: job.ID, UpdatedBy: who(ctx)}); err != nil {
			return err
		}
		e, err = q.GetVisitEvent(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &visitEventOutput{Status: status, Body: toEvent(e)}, nil
}

type listVisitEventsInput struct {
	VisitInput
	httpapi.Page
}

type visitEventsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []VisitEvent `nullable:"false"`
}

func (s *Service) listVisitEvents(ctx context.Context, in *listVisitEventsInput) (*visitEventsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.VisitEventsParams{VisitID: in.VisitID.UUID(), RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.FieldserviceVisitEvent
	err = s.run(ctx, func(q *store.Queries) error {
		if _, err := q.GetVisit(ctx, params.VisitID); err != nil {
			return err
		}
		rows, err = q.VisitEvents(ctx, params)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoVisit
	}
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(e store.FieldserviceVisitEvent) any { return e.ID })
	if err != nil {
		return nil, err
	}
	out := make([]VisitEvent, 0, len(rows))
	for _, e := range rows {
		out = append(out, toEvent(e))
	}
	return &visitEventsOutput{Link: link, Body: out}, nil
}
