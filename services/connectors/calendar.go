package connectors

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	connectorsclient "github.com/flagon-io/harbinger/services/connectors/client"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// Calendar sync's two directions, each a record both sides keep:
//
//   - In: a member's busy times, read from each calendar they connected (sync.go), the times alone. Any member may
//     read when another is busy, as people in one business see each other's free and busy times.
//   - Out: calendar entries, what apps put on a member's calendar (a booking assigned to them), written to each
//     calendar they connected (push.go), and kept there: Harbinger is their record, so a change made to one on the
//     calendar is put back (the conflict rule, harbinger_wins).

const maxWindow = 62 * 24 * time.Hour

// BusyTime is a time a member is busy by one of their connected calendars.
type BusyTime struct {
	ID           typeid.BusyTimeID   `json:"id" doc:"The busy time's ID."`
	MemberID     typeid.UserID       `json:"member_id" doc:"The member it's theirs."`
	ConnectionID typeid.ConnectionID `json:"connection_id" doc:"The calendar connection it was read from."`
	StartAt      time.Time           `json:"start_at" doc:"When it starts, in UTC." example:"2026-12-10T15:00:00Z"`
	EndAt        time.Time           `json:"end_at" doc:"When it ends, in UTC: the range is half-open, so it's free from this moment." example:"2026-12-10T16:00:00Z"`
	Test         bool                `json:"test" doc:"Whether it was read from a test connection: made-up test data, never a real person's time." example:"false"`
	Version      int64               `json:"version" doc:"Its version, bumped on every change." example:"1"`
	UpdatedAt    time.Time           `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt    *time.Time          `json:"deleted_at,omitempty" required:"false" nullable:"true" doc:"In the changes feed, when it stopped being busy (removed, moved away, declined); never set in a list." example:"2026-12-10T09:30:00Z"`
}

// CalendarEntry is an entry an app put on a member's calendar.
type CalendarEntry struct {
	ID          typeid.CalendarEntryID `json:"id" doc:"The entry's ID."`
	MemberID    typeid.UserID          `json:"member_id" doc:"The member whose calendar it's on."`
	Source      string                 `json:"source" doc:"The app it's from, by its namespace." example:"scheduling"`
	SourceID    string                 `json:"source_id" doc:"What it is in that app, by the app's own ID for it." example:"booking_01kc54x3swfmn9p7jcbnq7z2mw"`
	Title       string                 `json:"title" doc:"Its title, as the calendar shows it." example:"Furnace tune-up: 14 Elm St"`
	Description string                 `json:"description" doc:"Its notes." example:"Side door; the dog is friendly."`
	Location    string                 `json:"location" doc:"Where." example:"14 Elm St, Springfield"`
	StartAt     time.Time              `json:"start_at" doc:"When it starts, in UTC." example:"2026-12-11T15:00:00Z"`
	EndAt       time.Time              `json:"end_at" doc:"When it ends, in UTC." example:"2026-12-11T16:30:00Z"`
	Version     int64                  `json:"version" doc:"Its version, bumped on every change: send it in If-Match to change it only as you have it." example:"1"`
	CreatedAt   time.Time              `json:"created_at" doc:"When it was put on, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt   time.Time              `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt   *time.Time             `json:"deleted_at" nullable:"true" doc:"When it was taken off, for a tombstone; null otherwise." example:"2026-12-10T09:30:00Z"`
}

type entryRow = store.GetCalendarEntryRow

func toEntry(r entryRow) CalendarEntry {
	return CalendarEntry{ID: typeid.CalendarEntryID(r.ID), MemberID: typeid.UserID(r.UserID), Source: r.Source,
		SourceID: r.SourceID, Title: r.Title, Description: r.Description, Location: r.Location,
		StartAt: r.StartAt.UTC(), EndAt: r.EndAt.UTC(), Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utcp(r.DeletedAt)}
}

func (s *Service) registerCalendar(api huma.API) {
	tags := []string{"Calendars"}
	read, write := auth.User(scope.CalendarRead), auth.User(scope.CalendarWrite)
	base := "/workspaces/{" + httpapi.WorkspaceParam + "}"
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-busy-times", Security: auth.Workspace(scope.CalendarRead),
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodGet, Path: base + "/busy-times", Tags: tags,
		Summary: "List when a member is busy",
		Description: "When `member_id` is busy between `start_at` and `end_at` (at most 62 days apart; the next 7 " +
			"days unless it says), by every calendar they connected, earliest first: the times alone, never what " +
			"they're for. Events marked free and invitations they declined don't count; entries Harbinger put on " +
			"their calendar aren't listed again here. Any member may ask about any member, as availability is " +
			"shared in a business. Empty for a member with no calendar connected.",
	}, s.listBusyTimes)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-busy-time-changes", Security: auth.Workspace(scope.CalendarRead),
		Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Method:     http.MethodGet, Path: base + "/busy-times/changes", Tags: tags,
		Summary: "List changes to busy times",
		Description: "Every busy time that changed after `cursor`, ended ones as tombstones (`deleted_at` set), " +
			"oldest change first, for an app keeping its own copy of members' availability, offline included: " +
			"start without a cursor, then follow the `Link` header's next page, now and later: an empty page means " +
			"caught up. None is ever skipped. Up to `limit` (100 unless it says, 500 at most) a page.",
	}, s.busyTimeChanges)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-calendar-entries", Security: read, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method: http.MethodGet, Path: base + "/calendar-entries", Tags: tags,
		Summary: "List what's on a member's calendar from Harbinger",
		Description: "The entries apps put on `member_id`'s calendar (the caller's own unless it says) between " +
			"`start_at` and `end_at` (the next 7 days unless it says, at most 62 days apart), earliest first: what's " +
			"assigned to them, written to each calendar they connected.",
	}, s.listEntries)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-calendar-entry-changes", Security: read,
		Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Method:     http.MethodGet, Path: base + "/calendar-entries/changes", Tags: tags,
		Summary: "List changes to calendar entries",
		Description: "Every calendar entry that changed after `cursor`, removed ones as tombstones, oldest change " +
			"first: everyone's for owners and admins, the caller's own otherwise. Start without a cursor, then " +
			"follow the `Link` header's next page, now and later: an empty page means caught up. None is ever skipped.",
	}, s.entryChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-calendar-entry", Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodGet, Path: base + "/calendar-entries/{calendarEntryId}", Tags: tags,
		Summary:     "Get a calendar entry",
		Description: "One entry: the member's own, or any for owners and admins. Removed ones are 404.",
	}, s.getEntry)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "put-workspace-calendar-entry", Security: write,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodPut, Path: base + "/calendar-entries/{calendarEntryId}", Tags: tags,
		Summary: "Put an entry on a member's calendar",
		Description: "Puts an entry on a member's calendar by an ID the caller chose, or changes it: made with 201, " +
			"changed with 200, and unchanged, sent again as it is, 200 with the same version. It's written to each " +
			"calendar the member connected within moments, and kept there: changed on the calendar, it's put back. " +
			"A member puts entries on their own calendar; owners and admins on anyone's. `If-Match` with the " +
			"version you have refuses it (412) if it changed since. An ID that's another workspace's, or a removed " +
			"entry's, is 409.",
	}), s.putEntry)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-workspace-calendar-entry", Security: write,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodDelete, Path: base + "/calendar-entries/{calendarEntryId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Take an entry off a member's calendar",
		Description: "Takes it off every calendar it was written to, leaving a tombstone in the changes feed. " +
			"`If-Match` with the version you have refuses it (412) if it changed since. Idempotent: one already " +
			"removed, or never there, is 204.",
	}), s.deleteEntry)
}

// window reads a requested span: the next 7 days unless it says, at most 62 days.
func (s *Service) window(startAt, endAt time.Time) (start, end time.Time, err error) {
	if startAt.IsZero() {
		startAt = s.now()
	}
	if endAt.IsZero() {
		endAt = startAt.Add(7 * 24 * time.Hour)
	}
	if !endAt.After(startAt) || endAt.Sub(startAt) > maxWindow {
		return startAt, endAt, httpapi.NewError(http.StatusUnprocessableEntity, "end_at must be after start_at, "+
			"and at most 62 days later.")
	}
	return startAt, endAt, nil
}

type busyInput struct {
	httpapi.InWorkspace
	httpapi.Page
	MemberID typeid.UserID `query:"member_id" required:"true" doc:"The member to ask about."`
	StartAt  time.Time     `query:"start_at" doc:"From when, in UTC; now unless it says." example:"2026-12-10T00:00:00Z"`
	EndAt    time.Time     `query:"end_at" doc:"Until when, in UTC; 7 days after start_at unless it says." example:"2026-12-17T00:00:00Z"`
}

type busyOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []BusyTime `nullable:"false"`
}

// startKey is a calendar list's sort key: when a row starts, then its ID.
type startKey struct {
	At time.Time `json:"at"`
	ID uuid.UUID `json:"id"`
}

func (s *Service) listBusyTimes(ctx context.Context, in *busyInput) (*busyOutput, error) {
	m, in2 := auth.MembershipFrom(ctx)
	if !in2 {
		return nil, errSignIn
	}
	start, end, err := s.window(in.StartAt, in.EndAt)
	if err != nil {
		return nil, err
	}
	var after startKey
	has, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []store.BusyTimesPageRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.BusyTimesPage(ctx, store.BusyTimesPageParams{UserID: in.MemberID.UUID(), StartAt: start,
			EndAt: end, HasAfter: has, AfterStart: after.At, AfterID: after.ID, RowLimit: in.Fetch()})
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.BusyTimesPageRow) any {
		return startKey{At: r.StartAt, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := &busyOutput{Link: link, Body: make([]BusyTime, 0, len(rows))}
	for _, r := range rows {
		out.Body = append(out.Body, BusyTime{ID: typeid.BusyTimeID(r.ID), MemberID: typeid.UserID(r.UserID),
			ConnectionID: typeid.ConnectionID(r.ConnectionID), StartAt: r.StartAt.UTC(), EndAt: r.EndAt.UTC(),
			Test: r.Test, Version: r.Version, UpdatedAt: r.UpdatedAt.UTC()})
	}
	return out, nil
}

type busyChangesInput struct {
	httpapi.InWorkspace
	FeedInput
}

type busyChangesOutput struct {
	Link string     `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": this feed from after the last change here. Keep it and ask again later; an empty page means caught up."`
	Body []BusyTime `nullable:"false" doc:"What changed, oldest change first, each at its current version; a tombstone has deleted_at set."`
}

func (s *Service) busyTimeChanges(ctx context.Context, in *busyChangesInput) (*busyChangesOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	cur, err := readCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	var rows []store.BusyTimeChangesRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.BusyTimeChanges(ctx, store.BusyTimeChangesParams{AfterXid: strconv.FormatInt(cur.xid, 10), AfterID: cur.id,
			RowLimit: int32(in.Limit) + 1}) //nolint:gosec // at most 500
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &busyChangesOutput{}
	next := in.Cursor
	out.Body = []BusyTime{}
	if len(rows) > in.Limit {
		rows = rows[:in.Limit]
	}
	for _, r := range rows {
		out.Body = append(out.Body, BusyTime{ID: typeid.BusyTimeID(r.ID),
			MemberID: typeid.UserID(r.UserID), ConnectionID: typeid.ConnectionID(r.ConnectionID),
			StartAt: r.StartAt.UTC(), EndAt: r.EndAt.UTC(), Test: r.Test, Version: r.Version,
			UpdatedAt: r.UpdatedAt.UTC(), DeletedAt: utcp(r.DeletedAt)})
		next = feedCursor{xid: r.Changed, id: r.ID}.String()
	}
	out.Link = httpapi.CursorLink(ctx, next)
	return out, nil
}

type entriesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	MemberID typeid.UserID `query:"member_id" doc:"Whose calendar: the caller's own unless it says."`
	StartAt  time.Time     `query:"start_at" doc:"From when, in UTC; now unless it says." example:"2026-12-10T00:00:00Z"`
	EndAt    time.Time     `query:"end_at" doc:"Until when, in UTC; 7 days after start_at unless it says." example:"2026-12-17T00:00:00Z"`
}

type entriesOutput struct {
	Link string          `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []CalendarEntry `nullable:"false"`
}

var errOthersCalendar = huma.Error403Forbidden("Only owners and admins see and change entries on another " +
	"member's calendar.")

func (s *Service) listEntries(ctx context.Context, in *entriesInput) (*entriesOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	member := user
	if !in.MemberID.IsZero() {
		member = in.MemberID.UUID()
	}
	if member != user && !manages(ctx) {
		return nil, errOthersCalendar
	}
	start, end, err := s.window(in.StartAt, in.EndAt)
	if err != nil {
		return nil, err
	}
	var after startKey
	has, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []store.ListCalendarEntriesRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.ListCalendarEntries(ctx, store.ListCalendarEntriesParams{UserID: member, StartAt: start,
			EndAt: end, HasAfter: has, AfterStart: after.At, AfterID: after.ID, RowLimit: in.Fetch()})
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ListCalendarEntriesRow) any {
		return startKey{At: r.StartAt, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := &entriesOutput{Link: link, Body: make([]CalendarEntry, 0, len(rows))}
	for _, r := range rows {
		out.Body = append(out.Body, toEntry(entryRow(r)))
	}
	return out, nil
}

type entryChangesInput struct {
	httpapi.InWorkspace
	FeedInput
}

type entryChangesOutput struct {
	Link string          `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": this feed from after the last change here. Keep it and ask again later; an empty page means caught up."`
	Body []CalendarEntry `nullable:"false" doc:"What changed, oldest change first, each at its current version; a tombstone has deleted_at set."`
}

func (s *Service) entryChanges(ctx context.Context, in *entryChangesInput) (*entryChangesOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	cur, err := readCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	params := store.CalendarEntryChangesParams{AfterXid: strconv.FormatInt(cur.xid, 10), AfterID: cur.id, RowLimit: int32(in.Limit) + 1} //nolint:gosec // at most 500
	if !manages(ctx) {
		params.OnlyUser = &user
	}
	var rows []store.CalendarEntryChangesRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.CalendarEntryChanges(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &entryChangesOutput{}
	next := in.Cursor
	out.Body = []CalendarEntry{}
	if len(rows) > in.Limit {
		rows = rows[:in.Limit]
	}
	for _, r := range rows {
		out.Body = append(out.Body, toEntry(entryRow{ID: r.ID, UserID: r.UserID, Source: r.Source,
			SourceID: r.SourceID, Title: r.Title, Description: r.Description, Location: r.Location,
			StartAt: r.StartAt, EndAt: r.EndAt, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			DeletedAt: r.DeletedAt}))
		next = feedCursor{xid: r.Changed, id: r.ID}.String()
	}
	out.Link = httpapi.CursorLink(ctx, next)
	return out, nil
}

// EntryPath is the path of an operation on one calendar entry.
type EntryPath struct {
	httpapi.InWorkspace
	CalendarEntryID typeid.CalendarEntryID `path:"calendarEntryId" doc:"The entry's ID: one you chose, to make it."`
}

type entryOutput struct {
	ETag string `header:"ETag" doc:"Its version, as \"3\": send it in If-Match to change it only as you have it." example:"\"3\""`
	Body CalendarEntry
}

func (s *Service) getEntry(ctx context.Context, in *EntryPath) (*entryOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	var r entryRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		r, err = q.GetCalendarEntry(ctx, in.CalendarEntryID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (r.DeletedAt != nil || (r.UserID != user && !manages(ctx)))) {
		return nil, errNoEntry
	}
	if err != nil {
		return nil, err
	}
	return &entryOutput{ETag: etag(r.Version), Body: toEntry(r)}, nil
}

var errNoEntry = huma.Error404NotFound("There's no such calendar entry.")

type putEntryInput struct {
	EntryPath
	IfMatch string `header:"If-Match" doc:"The version you have, as \"3\": refused (412) if it's changed since." example:"\"3\""`
	Body    struct {
		MemberID    typeid.UserID `json:"member_id" doc:"The member whose calendar it goes on."`
		Title       string        `json:"title" minLength:"1" maxLength:"200" doc:"Its title." example:"Furnace tune-up: 14 Elm St"`
		Description string        `json:"description,omitempty" required:"false" maxLength:"4000" doc:"Its notes." example:"Side door; the dog is friendly."`
		Location    string        `json:"location,omitempty" required:"false" maxLength:"500" doc:"Where." example:"14 Elm St, Springfield"`
		StartAt     time.Time     `json:"start_at" doc:"When it starts, in UTC." example:"2026-12-11T15:00:00Z"`
		EndAt       time.Time     `json:"end_at" doc:"When it ends, in UTC: after start_at." example:"2026-12-11T16:30:00Z"`
		Source      string        `json:"source,omitempty" required:"false" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The app it's from, by its namespace; api unless it says." example:"api"`
		SourceID    string        `json:"source_id,omitempty" required:"false" maxLength:"200" doc:"What it is in that app; the entry's ID unless it says." example:"job-1182"`
	}
}

type putEntryOutput struct {
	Status   int
	Location string `header:"Location" doc:"The entry's path."`
	Body     CalendarEntry
}

var errEntryTaken = httpapi.NewError(http.StatusConflict, "That ID is taken: another entry's, or one that was "+
	"removed. Choose a new one.")

func (s *Service) putEntry(ctx context.Context, in *putEntryInput) (*putEntryOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	member := in.Body.MemberID.UUID()
	if member != user && !manages(ctx) {
		return nil, errOthersCalendar
	}
	if !in.Body.EndAt.After(in.Body.StartAt) {
		return nil, httpapi.NewError(http.StatusUnprocessableEntity, "end_at must be after start_at.")
	}
	id := in.CalendarEntryID.UUID()
	source, sourceID := in.Body.Source, in.Body.SourceID
	if source == "" {
		source = "api"
	}
	if sourceID == "" {
		sourceID = in.CalendarEntryID.String()
	}
	var row entryRow
	created := false
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotencyClaim(ctx, tx); err != nil {
			return err
		}
		existing, err := q.GetCalendarEntry(ctx, id)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			created = true
		case err != nil:
			return err
		case existing.DeletedAt != nil, existing.Source != source || existing.SourceID != sourceID:
			return errEntryTaken
		case existing.UserID != user && !manages(ctx):
			return errOthersCalendar
		case !matches(in.IfMatch, existing.Version):
			return errPrecondition
		}
		row, err = s.put(ctx, tx, q, m.Workspace, store.PutCalendarEntryParams{ID: id, UserID: member, Source: source,
			SourceID: sourceID, Title: in.Body.Title, Description: in.Body.Description, Location: in.Body.Location,
			StartAt: in.Body.StartAt.UTC(), EndAt: in.Body.EndAt.UTC()})
		return err
	})
	if isUniqueViolation(err) || isRLSViolation(err) {
		return nil, errEntryTaken
	}
	if err != nil {
		return nil, err
	}
	out := &putEntryOutput{Status: http.StatusOK, Body: toEntry(row),
		Location: "/workspaces/" + typeid.WorkspaceID(m.Workspace).String() + "/calendar-entries/" + in.CalendarEntryID.String()}
	if created {
		out.Status = http.StatusCreated
	}
	return out, nil
}

// put writes an entry in tx and queues writing it out, answering it as it stands: unchanged when nothing changed.
func (s *Service) put(ctx context.Context, tx pgx.Tx, q *store.Queries, workspace uuid.UUID,
	p store.PutCalendarEntryParams) (entryRow, error) {
	r, err := q.PutCalendarEntry(ctx, p)
	if errors.Is(err, pgx.ErrNoRows) {
		return q.GetCalendarEntry(ctx, p.ID) // as it was: nothing changed
	}
	if err != nil {
		return entryRow{}, err
	}
	return entryRow(r), schedulePush(ctx, tx, workspace, r.ID)
}

type deleteEntryInput struct {
	EntryPath
	IfMatch string `header:"If-Match" doc:"The version you have, as \"3\": refused (412) if it's changed since." example:"\"3\""`
}

func (s *Service) deleteEntry(ctx context.Context, in *deleteEntryInput) (*struct{}, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotencyClaim(ctx, tx); err != nil {
			return err
		}
		r, err := q.GetCalendarEntry(ctx, in.CalendarEntryID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if r.DeletedAt != nil {
			return nil
		}
		if r.UserID != user && !manages(ctx) {
			return errOthersCalendar
		}
		if !matches(in.IfMatch, r.Version) {
			return errPrecondition
		}
		if _, err := q.RemoveCalendarEntry(ctx, r.ID); err != nil {
			return err
		}
		return schedulePush(ctx, tx, m.Workspace, r.ID)
	})
	return nil, err
}

// Internal is the service's internal endpoints, for other services through its client
// (services/connectors/client), in process or over the private network: never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+connectorsclient.CalendarEntriesPath, s.putEntryEndpoint)
	mux.HandleFunc("POST "+connectorsclient.CalendarEntryRemovalsPath, s.removeEntryEndpoint)
	mux.HandleFunc("POST "+connectorsclient.BusyTimeQueriesPath, s.busyEndpoint)
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, v)
}

func (s *Service) putEntryEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in connectorsclient.CalendarEntry
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || in.Workspace.IsZero() ||
		in.Member.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || len(title) > 200 || len(in.Description) > 4000 || len(in.Location) > 500 ||
		!in.EndAt.After(in.StartAt) || in.SourceID == "" || len(in.SourceID) > 200 || in.Source == "" ||
		len(in.Source) > 40 {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	ws := in.Workspace.UUID()
	var row entryRow
	err := s.inTenant(ctx, ws, func(tx pgx.Tx, q *store.Queries) error {
		id := uuid.NewV7()
		existing, err := q.CalendarEntryBySource(ctx, store.CalendarEntryBySourceParams{Source: in.Source,
			SourceID: in.SourceID})
		switch {
		case err == nil:
			id = existing.ID
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		row, err = s.put(ctx, tx, q, ws, store.PutCalendarEntryParams{ID: id, UserID: in.Member.UUID(),
			Source: in.Source, SourceID: in.SourceID, Title: title, Description: in.Description, Location: in.Location,
			StartAt: in.StartAt.UTC(), EndAt: in.EndAt.UTC()})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "connectors: putting a calendar entry", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, connectorsclient.PutAnswer{ID: typeid.CalendarEntryID(row.ID), Version: row.Version})
}

func (s *Service) removeEntryEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in connectorsclient.EntryKey
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() ||
		in.Source == "" || in.SourceID == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ws := in.Workspace.UUID()
	err := s.inTenant(ctx, ws, func(tx pgx.Tx, q *store.Queries) error {
		e, err := q.CalendarEntryBySource(ctx, store.CalendarEntryBySourceParams{Source: in.Source,
			SourceID: in.SourceID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && e.DeletedAt != nil) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := q.RemoveCalendarEntry(ctx, e.ID); err != nil {
			return err
		}
		return schedulePush(ctx, tx, ws, e.ID)
	})
	if err != nil {
		slog.ErrorContext(ctx, "connectors: removing a calendar entry", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) busyEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in connectorsclient.BusyQuery
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil || in.Workspace.IsZero() ||
		len(in.Members) == 0 || len(in.Members) > 200 || !in.EndAt.After(in.StartAt) ||
		in.EndAt.Sub(in.StartAt) > maxWindow {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ids := make([]uuid.UUID, 0, len(in.Members))
	for _, m := range in.Members {
		ids = append(ids, m.UUID())
	}
	var rows []store.ListBusyTimesRow
	err := s.inTenant(ctx, in.Workspace.UUID(), func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.ListBusyTimes(ctx, store.ListBusyTimesParams{UserIds: ids, StartAt: in.StartAt,
			EndAt: in.EndAt})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "connectors: reading busy times", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out := make([]connectorsclient.BusyTime, 0, len(rows))
	for _, b := range rows {
		out = append(out, connectorsclient.BusyTime{Member: typeid.UserID(b.UserID), StartAt: b.StartAt.UTC(),
			EndAt: b.EndAt.UTC(), Test: b.Test})
	}
	writeJSON(w, out)
}

// schedulePush queues writing an entry out to its member's calendars, in tx. One already queued reads the entry as
// it is when it runs, so it covers this change too.
func schedulePush(ctx context.Context, tx pgx.Tx, workspace, entry uuid.UUID) error {
	_, err := queue.Enqueue(ctx, tx, pushKind, pushPayload{Workspace: workspace, Entry: entry},
		jobs.Key(entry.String()))
	if errors.Is(err, jobs.ErrDuplicate) {
		return nil
	}
	return err
}
