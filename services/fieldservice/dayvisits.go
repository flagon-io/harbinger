package fieldservice

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// visitsPath is where a workspace's visits are, every job's: a day's work, as a technician, the schedule and route
// planning read it.
const visitsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/visits"

func (s *Service) registerDayVisits(api huma.API) {
	read, write := auth.Workspace(scope.JobsRead), auth.Workspace(scope.JobsWrite)
	ext := httpapi.Extensions(httpapi.App(App), httpapi.Tool())
	huma.Register(api, huma.Operation{
		OperationID: "list-visits", Method: http.MethodGet, Path: visitsPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("fieldservice.job:read", ext),
		Summary:    "List visits in a period",
		Description: "The visits starting between `from` and `until` (instants, half-open), every job's, by start, a " +
			"page at a time, each with its job's summary, customer and place: everyone's, one technician's " +
			"(`technician`, a resource_ TypeID), or those nobody is assigned yet (`unassigned=true`), narrowed to " +
			"statuses if it says. A technician's day (\"what's on Sam's route today\") is their visits that day, in " +
			"`route_position` order. Reads only; changes nothing.",
	}, s.listDayVisits)
	huma.Register(api, huma.Operation{
		OperationID: "list-visit-changes", Method: http.MethodGet, Path: visitsPath + "/changes", Tags: tags,
		Security: read,
		Extensions: httpapi.Permission("fieldservice.job:read",
			httpapi.Extensions(httpapi.App(App), httpapi.NotTool(httpapi.ChangesFeed))),
		Summary: "List what changed in the visits",
		Description: "Every visit made or changed since the cursor, in the order the changes happened, each once, as " +
			"it is now: what a technician's device keeps its day current with. Visits are never deleted: an ended " +
			"one says how it ended. Start with no cursor, then follow `Link`, on every page: an empty page means " +
			"you're caught up. Reads only; changes nothing.",
	}, s.visitChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-visit", Method: http.MethodGet, Path: visitsPath + "/{visitId}", Tags: tags,
		Security: read, Extensions: httpapi.Permission("fieldservice.job:read", ext),
		Summary: "Get a visit",
		Description: "One visit, with its job's summary, customer and place, its time and window, its technician and " +
			"place in their day, and where it stands. Another workspace's is 404. Reads only; changes nothing.",
	}, s.getDayVisit)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-visit", Method: http.MethodPatch, Path: visitsPath + "/{visitId}", Tags: tags,
		Security: write, Extensions: httpapi.Permission("fieldservice.job:edit", ext),
		Summary: "Order, pin or promise a visit",
		Description: "Changes only what's sent, as a JSON merge patch: its place in its technician's day " +
			"(`route_position`, null for none), whether route planning must leave it where it is (`is_locked`), and " +
			"the window the customer was promised (`window`, local times in the visit's zone, null for none). Its " +
			"technician and time are booked through its job (`PUT /jobs/{jobId}/visit`), and what's done on site is " +
			"recorded with `POST /visits/{visitId}/events`. An ended visit is 409. Send `If-Match` with the visit's " +
			"version to be refused (412) if it changed since, and an `Idempotency-Key` to retry safely. Answers " +
			"with the visit.",
	}), s.updateDayVisit)
}

// DayVisit is a visit with what a technician needs of its job: what, for whom, and where.
type DayVisit struct {
	Visit
	Job VisitJob `json:"job" doc:"The job it performs, in brief."`
}

// VisitJob is a visit's job, in brief.
type VisitJob struct {
	ID           typeid.JobID         `json:"id" doc:"The job's ID."`
	Summary      string               `json:"summary" doc:"What the job is, in a line." example:"Quarterly exterior service"`
	Notes        string               `json:"notes" doc:"Anything the technician should know." example:"Gate code 4471."`
	Status       string               `json:"status" enum:"new,scheduled,in_progress,done,cancelled" doc:"Where the work is." example:"scheduled"`
	Source       string               `json:"source" enum:"occurrence,request" doc:"An agreement's occurrence, or a request." example:"occurrence"`
	AgreementID  *typeid.AgreementID  `json:"agreement_id" doc:"The agreement whose occurrence made it, or null." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	OccurrenceID *typeid.OccurrenceID `json:"occurrence_id" doc:"The agreement's occurrence it does, or null." example:"occurrence_01kc54x3swfmn9p7jcbnq7z2mv"`
	Customer     JobCustomer          `json:"customer" doc:"Who the work is for."`
	Place        JobPlace             `json:"place" doc:"Where it's done."`
}

type dayVisitOutput struct {
	ETag string `header:"ETag" doc:"The visit's version, quoted: send it in If-Match."`
	Body DayVisit
}

// VisitInput names one of the workspace's visits in the path. It's exported because operations embed it, and Huma
// binds only an exported embedded struct's parameters.
type VisitInput struct {
	httpapi.InWorkspace
	VisitID typeid.VisitID `path:"visitId" doc:"The visit's ID."`
}

type listDayVisitsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	From       time.Time `query:"from" required:"true" doc:"The start of the period, an instant." example:"2027-01-11T05:00:00Z"`
	Until      time.Time `query:"until" required:"true" doc:"Its end, an instant, not included: at most 62 days after from." example:"2027-01-12T05:00:00Z"`
	Technician string    `query:"technician" doc:"Only this technician's: a resource_ TypeID." example:"resource_01kc54x3swfmn9p7jcbnq7z2mv"`
	Unassigned bool      `query:"unassigned" doc:"Only those nobody is assigned yet." example:"false"`
	Status     []string  `query:"status" enum:"held,scheduled,dispatched,en_route,on_site,completed,not_completed,cancelled" doc:"Only those in these statuses, comma-separated." example:"scheduled"`
}

type listDayVisitsOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []DayVisit `nullable:"false"`
}

// dayKey is where a page of visits starts: after this start and ID.
type dayKey struct {
	At time.Time `json:"at"`
	ID uuid.UUID `json:"id"`
}

func (s *Service) listDayVisits(ctx context.Context, in *listDayVisitsInput) (*listDayVisitsOutput, error) {
	if !in.Until.After(in.From) || in.Until.Sub(in.From) > 62*24*time.Hour {
		return nil, httpapi.Invalid("query.until", "is after from, by 62 days at most")
	}
	var after dayKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListVisitsParams{FromAt: &in.From, UntilAt: &in.Until, Unassigned: in.Unassigned,
		Statuses: in.Status, RowLimit: in.Fetch()}
	if params.Statuses == nil {
		params.Statuses = []string{}
	}
	if ok {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	if in.Technician != "" {
		id, err := typeid.Decode("resource", in.Technician)
		if err != nil {
			return nil, httpapi.Invalid("query.technician", "must be a resource_ TypeID")
		}
		params.ResourceID = &id
	}
	var rows []store.FieldserviceVisit
	var link string
	var jobRows map[uuid.UUID]store.FieldserviceJob
	err = s.run(ctx, func(q *store.Queries) error {
		found, err := q.ListVisits(ctx, params)
		if err != nil {
			return err
		}
		for _, r := range found {
			rows = append(rows, r.FieldserviceVisit)
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(v store.FieldserviceVisit) any {
			return dayKey{At: *v.StartsAt, ID: v.ID}
		})
		if err != nil {
			return err
		}
		jobRows, err = jobsOf(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := s.presentDay(ctx, rows, jobRows)
	if err != nil {
		return nil, err
	}
	return &listDayVisitsOutput{Link: link, Body: out}, nil
}

// jobsOf reads the visits' jobs, by ID.
func jobsOf(ctx context.Context, q *store.Queries, visits []store.FieldserviceVisit) (map[uuid.UUID]store.FieldserviceJob,
	error) {
	ids := []uuid.UUID{}
	for _, v := range visits {
		ids = append(ids, v.JobID)
	}
	out := map[uuid.UUID]store.FieldserviceJob{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListJobs(ctx, store.ListJobsParams{Statuses: []string{}, Ids: ids, RowLimit: int32(len(ids))}) //nolint:gosec // a page's jobs, at most its limit
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, err
}

// presentDay is the visits as the API answers them, each with its job in brief: a deleted job's are left out.
func (s *Service) presentDay(ctx context.Context, rows []store.FieldserviceVisit,
	jobs map[uuid.UUID]store.FieldserviceJob) ([]DayVisit, error) {
	sched, err := s.lookup(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]DayVisit, 0, len(rows))
	for _, r := range rows {
		j, ok := jobs[r.JobID]
		if !ok {
			continue
		}
		brief, err := briefOf(j)
		if err != nil {
			return nil, err
		}
		out = append(out, DayVisit{Visit: sched.visit(r), Job: brief})
	}
	return out, nil
}

func briefOf(r store.FieldserviceJob) (VisitJob, error) {
	j, err := toJob(view{row: r})
	if err != nil {
		return VisitJob{}, err
	}
	return VisitJob{ID: j.ID, Summary: j.Summary, Notes: j.Notes, Status: j.Status, Source: j.Source,
		AgreementID: j.AgreementID, OccurrenceID: j.OccurrenceID, Customer: j.Customer, Place: j.Place}, nil
}

func (s *Service) getDayVisit(ctx context.Context, in *VisitInput) (*dayVisitOutput, error) {
	return s.dayVisit(ctx, in.VisitID.UUID())
}

// dayVisit reads one visit, with its job in brief: 404 for none, another workspace's, or a deleted job's.
func (s *Service) dayVisit(ctx context.Context, id uuid.UUID) (*dayVisitOutput, error) {
	var row store.FieldserviceVisit
	var jobRows map[uuid.UUID]store.FieldserviceJob
	err := s.run(ctx, func(q *store.Queries) (err error) {
		if row, err = q.GetVisit(ctx, id); err != nil {
			return err
		}
		jobRows, err = jobsOf(ctx, q, []store.FieldserviceVisit{row})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoVisit
	}
	if err != nil {
		return nil, err
	}
	out, err := s.presentDay(ctx, []store.FieldserviceVisit{row}, jobRows)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errNoVisit
	}
	return &dayVisitOutput{ETag: httpapi.VersionTag(out[0].Version), Body: out[0]}, nil
}

type updateDayVisitInput struct {
	VisitInput
	httpapi.Precondition
	Body struct {
		RoutePosition httpapi.Patch[int32]       `json:"route_position" required:"false" minimum:"1" maximum:"500" doc:"Its place in its technician's day, from 1; null for none." example:"3"`
		IsLocked      *bool                      `json:"is_locked,omitempty" required:"false" doc:"Pinned where it is: route planning leaves it." example:"true"`
		Window        httpapi.Patch[windowInput] `json:"window" required:"false" doc:"The window the customer was promised, in the visit's zone; null for none."`
	} `contentType:"application/merge-patch+json"`
}

type windowInput struct {
	Start string `json:"start" pattern:"^\\d{4}-\\d{2}-\\d{2}T\\d{2}:\\d{2}:\\d{2}$" doc:"The earliest the technician arrives, a local time." example:"2027-01-12T08:00:00"`
	End   string `json:"end" pattern:"^\\d{4}-\\d{2}-\\d{2}T\\d{2}:\\d{2}:\\d{2}$" doc:"The latest, after start." example:"2027-01-12T12:00:00"`
}

var errVisitEnded = huma.Error409Conflict("The visit has ended, so it can't be changed: book another through its job.")

func (s *Service) updateDayVisit(ctx context.Context, in *updateDayVisitInput) (*dayVisitOutput, error) {
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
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
		if check && cur.Version != want {
			return httpapi.PreconditionFailed()
		}
		if !open(cur.Status) {
			return errVisitEnded
		}
		p := visitParams(cur)
		if b.RoutePosition.Sent {
			p.RoutePosition = nil
			if b.RoutePosition.Set() {
				p.RoutePosition = &b.RoutePosition.Value
			}
		}
		if b.IsLocked != nil {
			p.IsLocked = *b.IsLocked
		}
		if b.Window.Sent {
			p.WindowStartLocal, p.WindowEndLocal = nil, nil
			if b.Window.Set() {
				if cur.Zone == nil {
					return httpapi.Invalid("body.window", "needs the visit's time first: book it through its job")
				}
				start, err1 := localtime.Time{Local: b.Window.Value.Start, Zone: *cur.Zone}.Wall()
				end, err2 := localtime.Time{Local: b.Window.Value.End, Zone: *cur.Zone}.Wall()
				if err := errors.Join(err1, err2); err != nil || !start.Before(end) {
					return httpapi.Invalid("body.window", "is two local times, the start before the end")
				}
				p.WindowStartLocal, p.WindowEndLocal = &start, &end
			}
		}
		_, err = q.UpdateVisit(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.dayVisit(ctx, in.VisitID.UUID())
}

type visitChangesOutput struct {
	Link string  `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []Visit `nullable:"false"`
}

func (s *Service) visitChanges(ctx context.Context, in *changesInput) (*visitChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.VisitChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.FieldserviceVisit
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		found, err := q.VisitChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, found, func(r store.FieldserviceVisit) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	sched, err := s.lookup(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]Visit, 0, len(rows))
	for _, r := range rows {
		out = append(out, sched.visit(r))
	}
	return &visitChangesOutput{Link: link, Body: out}, nil
}

// VisitEvent is something recorded at a visit, by the technician's device.
type VisitEvent struct {
	ID         typeid.VisitEventID `json:"id" doc:"The event's ID, the client's own when it made one." example:"visitevent_01kc54x3swfmn9p7jcbnq7z2mv"`
	VisitID    typeid.VisitID      `json:"visit_id" doc:"The visit." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	Kind       string              `json:"kind" enum:"en_route,arrived,completed,not_completed,note" doc:"What was recorded." example:"completed"`
	Recorded   offline.Recorded    `json:"recorded" doc:"When and where, by the device."`
	ReceivedAt time.Time           `json:"received_at" doc:"When the server got it, in UTC." example:"2026-12-10T15:42:11Z"`
	ActorID    *typeid.UserID      `json:"actor_id" doc:"Who recorded it." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Note       string              `json:"note" doc:"What they wrote." example:"Treated the perimeter; no activity inside."`
	Reason     string              `json:"reason,omitzero" doc:"Why a visit was not completed." example:"not_home"`
	SignedBy   string              `json:"signed_by,omitzero" doc:"A completion's signer's name, as they gave it." example:"Dana Whitfield"`
	Signature  string              `json:"signature,omitzero" doc:"A completion's signature, as an image's data URL." example:"data:image/png;base64,iVBORw0KGgo="`
}

// eventData is what a kind adds to an event, kept in its data.
type eventData struct {
	Reason    string `json:"reason,omitzero"`
	SignedBy  string `json:"signed_by,omitzero"`
	Signature string `json:"signature,omitzero"`
}

func toEvent(e store.FieldserviceVisitEvent) VisitEvent {
	out := VisitEvent{ID: typeid.VisitEventID(e.ID), VisitID: typeid.VisitID(e.VisitID), Kind: e.Kind,
		Recorded:   offline.Recorded{At: e.RecordedAt.UTC(), Accuracy: e.AccuracyMeters},
		ReceivedAt: e.ReceivedAt.UTC(), Note: e.Note}
	if e.Longitude != nil && e.Latitude != nil {
		out.Recorded.Point = &offline.Point{Longitude: *e.Longitude, Latitude: *e.Latitude}
	}
	if e.ActorID != nil {
		id := typeid.UserID(*e.ActorID)
		out.ActorID = &id
	}
	var d eventData
	_ = json.Unmarshal(e.Data, &d) // written by this service: always an object
	out.Reason, out.SignedBy, out.Signature = d.Reason, d.SignedBy, d.Signature
	return out
}
