package scheduling

import (
	"context"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/calendar"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/scheduling/internal/store"
)

// Open slots' limits.
const (
	// MaxSlotRange is the longest range open slots are found in.
	MaxSlotRange = 31 * 24 * time.Hour
)

func (s *Service) registerSlots(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-open-slots", Method: http.MethodGet, Path: openSlots, Tags: []string{"Scheduling"},
		Extensions: httpapi.Permission("scheduling.booking:read", httpapi.Tool()),
		Security:   auth.Workspace(scope.BookingsRead, scope.ResourcesRead),
		Summary:    "Find open slots",
		Description: "Times a resource could be booked for `duration` seconds between `from` and `to` (instants, " +
			"31 days apart at most): inside its working calendar's hours and clear of its bookings, starting every " +
			"`step` seconds (15 minutes unless it says), earliest first, then by resource. Each slot gives its " +
			"local times in the resource's zone, ready to send to `POST .../bookings`. `resource_id` (repeat it, or " +
			"separate IDs with commas) keeps to those resources; without it, every active one. A page at a time: " +
			"`limit` of them (25 unless it says, 100 at most), the next page's URL in `Link`. Reads only; changes " +
			"nothing: a slot isn't held until it's booked.",
	}, s.listOpenSlots)
}

// Slot is a time a resource could be booked.
type Slot struct {
	ResourceID typeid.ResourceID `json:"resource_id" doc:"The resource that's free."`
	StartAt    localtime.Time    `json:"start_at" doc:"When it starts, local, in the resource's zone."`
	EndAt      localtime.Time    `json:"end_at" doc:"When it ends, local, in the same zone."`
	Period     BookingPeriod     `json:"period" doc:"The instants it runs between."`
}

type openSlotsInput struct {
	httpapi.InWorkspace
	From        time.Time `query:"from" required:"true" doc:"The earliest a slot may start, RFC 3339." example:"2027-01-05T15:00:00Z"`
	To          time.Time `query:"to" required:"true" doc:"The latest a slot may end, RFC 3339." example:"2027-01-06T01:00:00Z"`
	Duration    int64     `query:"duration" required:"true" minimum:"60" maximum:"86400" doc:"How long the slot is, in whole seconds." example:"5400"`
	Step        int64     `query:"step" minimum:"300" maximum:"86400" doc:"How far apart slots may start, in whole seconds: 900 unless it says." example:"900"`
	ResourceIDs []string  `query:"resource_id" doc:"Only these resources: resource_ TypeIDs." example:"resource_01kc54x3swfmn9p7jcbnq7z2mv"`
	httpapi.Page
}

type openSlotsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Slot `nullable:"false"`
}

func (s *Service) listOpenSlots(ctx context.Context, in *openSlotsInput) (*openSlotsOutput, error) {
	if !in.To.After(in.From) {
		return nil, httpapi.Invalid("query.to", "must be after from")
	}
	if in.To.Sub(in.From) > MaxSlotRange {
		return nil, httpapi.Invalid("query.to", "must be 31 days after from at most")
	}
	var after slotKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	ids, err := resourceIDs("query.resource_id", in.ResourceIDs)
	if err != nil {
		return nil, err
	}
	step := time.Duration(cmp(in.Step, 900)) * time.Second
	length := time.Duration(in.Duration) * time.Second
	var rows []store.SchedulingResource
	busy := map[uuid.UUID][]calendar.Interval{}
	err = s.run(ctx, func(q *store.Queries) (err error) {
		if len(ids) > 0 {
			rows, err = q.GetResources(ctx, ids)
		} else {
			active := true
			rows, err = q.ListResources(ctx, store.ListResourcesParams{Active: &active, RowLimit: 500})
		}
		if err != nil {
			return err
		}
		all := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			all = append(all, r.ID)
		}
		taken, err := q.BusyBetween(ctx, store.BusyBetweenParams{ResourceIds: all, FromAt: in.From, ToAt: in.To})
		for _, b := range taken {
			busy[b.ResourceID] = append(busy[b.ResourceID], calendar.Interval{Start: b.StartAt, End: b.EndAt})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []Slot
	for _, row := range rows {
		r, err := toResource(row)
		if err != nil {
			return nil, err
		}
		if !r.Active {
			continue
		}
		open, err := r.Calendar.Open(in.From, in.To)
		if err != nil {
			continue // a calendar that no longer reads (a zone gone from the database) offers nothing
		}
		loc, _ := localtime.Location(r.Calendar.Zone)
		for _, free := range calendar.Subtract(open, busy[row.ID]) {
			// Starts on the step, counted from the range's start, so slots line up across resources.
			steps := int64((free.Start.Sub(in.From) + step - 1) / step)
			first := in.From.Add(time.Duration(steps * int64(step)))
			for start := first; !start.Add(length).After(free.End); start = start.Add(step) {
				end := start.Add(length)
				out = append(out, Slot{ResourceID: r.ID, StartAt: localtime.At(start, loc),
					EndAt: localtime.At(end, loc), Period: BookingPeriod{StartAt: start.UTC(), EndAt: end.UTC()}})
			}
		}
	}
	slices.SortFunc(out, func(a, b Slot) int {
		if c := a.Period.StartAt.Compare(b.Period.StartAt); c != 0 {
			return c
		}
		return a.ResourceID.UUID().Compare(b.ResourceID.UUID())
	})
	if ok {
		at, _ := slices.BinarySearchFunc(out, after, func(s Slot, k slotKey) int {
			if c := s.Period.StartAt.Compare(k.Start); c != 0 {
				return c
			}
			return s.ResourceID.UUID().Compare(k.ResourceID)
		})
		for at < len(out) && out[at].Period.StartAt.Equal(after.Start) && out[at].ResourceID.UUID() == after.ResourceID {
			at++
		}
		out = out[at:]
	}
	out = out[:min(len(out), int(in.Fetch()))]
	out, link, err := httpapi.Paginate(ctx, in.Page, out, func(s Slot) any {
		return slotKey{Start: s.Period.StartAt, ResourceID: s.ResourceID.UUID()}
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Slot{}
	}
	return &openSlotsOutput{Link: link, Body: out}, nil
}

// slotKey is where a page of open slots starts: after this start, and resource.
type slotKey struct {
	Start      time.Time `json:"s"`
	ResourceID uuid.UUID `json:"r"`
}

// cmp is v, or fallback when v is zero.
func cmp(v, fallback int64) int64 {
	if v == 0 {
		return fallback
	}
	return v
}
