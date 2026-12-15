package agreements

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

const occurrencesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/occurrences"

func (s *Service) registerOccurrences(api huma.API) {
	tags := []string{"Occurrences"}
	huma.Register(api, huma.Operation{
		OperationID: "list-occurrences", Method: http.MethodGet, Path: occurrencesPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("agreements.occurrence:read", httpapi.Tool()),
		Summary:    "List occurrences in a period",
		Description: "The occurrences agreements promise that are due between `from` and `until` (instants, " +
			"half-open), in order, a page at a time, narrowed to statuses and agreements if it says: what's owed " +
			"(`upcoming`, `open`, `booked`), what was done, skipped or missed. With `first`, only each agreement's " +
			"first, such as its next visit owed. Each names its job in Field service once it has one; who does it, " +
			"and when exactly, is that job's visit's.",
	}, s.listOccurrences)
	huma.Register(api, huma.Operation{
		OperationID: "occurrence-changes", Method: http.MethodGet, Path: occurrencesPath + "/changes", Tags: tags,
		Security:   read,
		Extensions: httpapi.Permission("agreements.occurrence:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Summary:    "Occurrences changed since a cursor",
		Description: "Every occurrence made, changed or taken back after the cursor, in the order the changes were " +
			"made, taken-back ones as tombstones: what an offline client keeps its copy current with. Changes " +
			"nothing. The Link header always names the next page: follow it now while pages come back full, and " +
			"later to catch up; an empty page means caught up.",
	}, s.occurrenceChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-occurrence", Method: http.MethodGet, Path: occurrencesPath + "/{occurrenceId}", Tags: tags,
		Security:   read,
		Extensions: httpapi.Permission("agreements.occurrence:read", httpapi.Tool()),
		Summary:    "Get an occurrence",
		Description: "One occurrence: when it's due, what's done, where, for whom, where it stands, and its job in " +
			"Field service. Another workspace's is 404.",
	}, s.getOccurrence)
}

// OccurrenceInput names an occurrence in a workspace: the input of its operations.
type OccurrenceInput struct {
	httpapi.InWorkspace
	OccurrenceID typeid.OccurrenceID `path:"occurrenceId" doc:"The occurrence's ID."`
}

type occurrenceOutput struct {
	ETag string `header:"ETag" doc:"The occurrence's version, quoted."`
	Body Occurrence
}

var errNoOccurrence = huma.Error404NotFound("There's no such occurrence.")

type listOccurrencesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	From         time.Time            `query:"from" required:"true" doc:"The start of the period, an instant." example:"2027-01-11T05:00:00Z"`
	Until        time.Time            `query:"until" required:"true" doc:"Its end, an instant, not included: at most 400 days after from." example:"2027-04-11T05:00:00Z"`
	Status       []string             `query:"status" enum:"upcoming,open,booked,completed,skipped,missed,cancelled" doc:"Only those in these statuses, comma-separated." example:"open,booked"`
	AgreementIDs []typeid.AgreementID `query:"agreement_id" maxItems:"100" doc:"Only these agreements' occurrences, comma-separated." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	First        bool                 `query:"first" doc:"Only each agreement's first occurrence in the period (and statuses): its next visit, from now on." example:"true"`
}

type occurrencesOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Occurrence `nullable:"false"`
}

type occurrenceKey struct {
	At time.Time `json:"at"`
	ID uuid.UUID `json:"id"`
}

// legacyOf adds to statuses the old ones each was before occurrences had their own.
func legacyOf(statuses []string) []string {
	out := append([]string{}, statuses...)
	for old, now := range legacyStatus {
		for _, s := range statuses {
			if s == now {
				out = append(out, old)
			}
		}
	}
	return out
}

func (s *Service) listOccurrences(ctx context.Context, in *listOccurrencesInput) (*occurrencesOutput, error) {
	if !in.Until.After(in.From) || in.Until.Sub(in.From) > 400*24*time.Hour {
		return nil, invalid("query.until", "is after from, by 400 days at most")
	}
	var after occurrenceKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListOccurrencesParams{FromAt: in.From, UntilAt: in.Until, Statuses: legacyOf(in.Status),
		AgreementIds: make([]uuid.UUID, 0, len(in.AgreementIDs)), First: in.First, RowLimit: in.Fetch()}
	for _, id := range in.AgreementIDs {
		params.AgreementIds = append(params.AgreementIds, id.UUID())
	}
	if ok {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	var rows []store.AgreementsVisit
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListOccurrences(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(v store.AgreementsVisit) any {
		return occurrenceKey{At: v.ScheduledAt, ID: v.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Occurrence, 0, len(rows))
	for _, v := range rows {
		out = append(out, toOccurrence(v))
	}
	return &occurrencesOutput{Link: link, Body: out}, nil
}

type occurrenceChangesOutput struct {
	Link string       `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Occurrence `nullable:"false"`
}

func (s *Service) occurrenceChanges(ctx context.Context, in *ChangesInput) (*occurrenceChangesOutput, error) {
	from, err := in.from(ctx)
	if err != nil {
		return nil, err
	}
	var rows []store.AgreementsVisit
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.OccurrenceChanges(ctx, store.OccurrenceChangesParams{Xact: xactOf(from), ID: from.ID,
			RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := offline.Feed(ctx, in.Page, from, rows,
		func(v store.AgreementsVisit) offline.Cursor { return cursorOf(v.ChangedXact, v.ID) }, toOccurrence)
	if err != nil {
		return nil, err
	}
	return &occurrenceChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getOccurrence(ctx context.Context, in *OccurrenceInput) (*occurrenceOutput, error) {
	var v store.AgreementsVisit
	err := s.run(ctx, func(q *store.Queries) (err error) {
		v, err = q.GetOccurrence(ctx, in.OccurrenceID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && v.DeletedAt != nil) {
		return nil, errNoOccurrence
	}
	if err != nil {
		return nil, err
	}
	return &occurrenceOutput{ETag: etag(v.Version), Body: toOccurrence(v)}, nil
}
