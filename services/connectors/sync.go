package connectors

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
	"github.com/flagon-io/harbinger/services/connectors/syncengine"
)

// Calendar sync, on the sync engine (syncengine): each calendar connection reads its calendar's changes since its
// cursor every few minutes (connectors.sync, a periodic job per connection), and at once when it's connected or asked
// (connectors.sync_now). Each change is one of three things:
//
//   - an event we wrote, by its link (or our marker on it): the engine decides. Our own write coming back is skipped;
//     someone's change to it is put back, and one they removed is written again, since Harbinger is its record;
//   - anyone else's event: a busy time, made, moved or removed with it, its times alone; free or declined ones block
//     nothing;
//   - after reading the calendar whole (the first time, weekly after, or when the provider no longer takes the
//     cursor): every busy time it no longer has, removed.
//
// Entries go out the other way (connectors.push, one job an entry): each of the member's calendars gets it written,
// changed or removed, as its link's versions say it's due (syncengine.Outbound).

const (
	syncKind    = "connectors.sync"
	syncNowKind = "connectors.sync_now"
	pushKind    = "connectors.push"
	// syncEvery is how often a calendar is read, as the fallback to anything faster.
	syncEvery = 5 * time.Minute
	// rereadEvery is how often a calendar is read whole again, so its window moves with time.
	rereadEvery = 7 * 24 * time.Hour
	// streamCalendar is the stream of a calendar's events, its cursor's name; streamEntries the links of our entries.
	streamCalendar = "calendar"
	streamEntries  = "calendar_entries"
	// rule is calendar entries' conflict rule: Harbinger is their record.
	rule = syncengine.OursWins
)

type syncPayload struct {
	Workspace  uuid.UUID `json:"workspace_id"`
	Connection uuid.UUID `json:"connection_id"`
}

type pushPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Entry     uuid.UUID `json:"entry_id"`
}

// startSync schedules a calendar connection's sync, reads it now, and queues writing the member's entries to it, in
// tx: the transaction that connects it.
func (s *Service) startSync(ctx context.Context, tx pgx.Tx, q *store.Queries, workspace, connection,
	user uuid.UUID) error {
	p := syncPayload{Workspace: workspace, Connection: connection}
	if err := queue.Schedule(ctx, tx, syncKind, connection.String(), p, syncEvery); err != nil {
		return err
	}
	if _, err := queue.Enqueue(ctx, tx, syncNowKind, p, jobs.Key(connection.String())); err != nil &&
		!errors.Is(err, jobs.ErrDuplicate) {
		return err
	}
	entries, err := q.MemberEntries(ctx, user)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := schedulePush(ctx, tx, workspace, e); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) syncJob(ctx context.Context, j jobs.Job) error {
	var p syncPayload
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop
	}
	return s.Sync(ctx, p.Workspace, p.Connection)
}

// syncResult is what a sync did, to say in its activity.
type syncResult struct {
	read, removed, restored int
	whole                   bool
}

func (r syncResult) summary() string {
	if r.read == 0 && r.removed == 0 && r.restored == 0 {
		if r.whole {
			return "Read the calendar whole: nothing busy in the next 120 days."
		}
		return "Synced: nothing changed."
	}
	out := fmt.Sprintf("Synced: %s read", plural(r.read, "busy time", "busy times"))
	if r.removed > 0 {
		out += ", " + plural(r.removed, "no longer busy", "no longer busy")
	}
	if r.restored > 0 {
		out += fmt.Sprintf("; %s changed on the calendar put back as Harbinger has %s",
			plural(r.restored, "entry", "entries"), map[bool]string{true: "it", false: "them"}[r.restored == 1])
	}
	return out + "."
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Sync reads a calendar connection's changes now: what its jobs run. A connection that's gone ends its schedule; one
// waiting to be connected again, or failing, is kept, and says why in its activity.
func (s *Service) Sync(ctx context.Context, workspace, id uuid.UUID) error {
	var r conn
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		r, err = q.GetConnection(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.DeletedAt != nil) {
		return jobs.ErrStop
	}
	if err != nil {
		return err
	}
	c, ok := connectorBySlug(r.Connector)
	if !ok || !c.Has(CapabilityCalendar) || r.UserID == nil {
		return jobs.ErrStop
	}
	if left, err := s.leave(ctx, workspace, r); err != nil || left {
		if left {
			return jobs.ErrStop
		}
		return err
	}
	if r.Status == statusReauthorize {
		return nil // nothing to read with until it's connected again
	}
	started := s.now()
	res, err := s.syncCalendar(ctx, workspace, r, c)
	took := s.now().Sub(started)
	if err != nil {
		s.recordIn(ctx, workspace, id, activity{kind: "sync", summary: reasonOf(c, err), duration: took},
			reasonOf(c, err), errors.Is(err, ErrRevoked))
		if d, ok := retryAfter(err); ok {
			return jobs.Again(d) // as soon as the provider said, and no sooner
		}
		return nil // tried again at its next turn, every few minutes
	}
	s.watch(ctx, workspace, r, c)
	quiet := res.read == 0 && res.removed == 0 && res.restored == 0 && !res.whole && r.LastError == nil
	if quiet {
		// Nothing to say: when it last synced is enough, so its activity keeps what mattered.
		return s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
			return q.MarkWorked(ctx, store.MarkWorkedParams{ID: id, Synced: true})
		})
	}
	s.recordIn(ctx, workspace, id, activity{kind: "sync", ok: true, summary: res.summary(), duration: took}, "", false)
	return nil
}

// leave removes r, a member's own, if its member has left the workspace: forgotten as if they'd removed it themselves,
// its grant revoked. It's asked at each sync, every few minutes, so a member's accounts go within minutes of them.
func (s *Service) leave(ctx context.Context, workspace uuid.UUID, r conn) (bool, error) {
	if s.members == nil || r.UserID == nil {
		return false, nil
	}
	_, err := s.members.Membership(ctx, *r.UserID, workspace)
	if !errors.Is(err, auth.ErrNoWorkspace) {
		return false, nil // still a member, or tenants can't say just now: asked again at the next sync
	}
	var rel released
	gone := false
	err = s.inTenant(ctx, workspace, func(tx pgx.Tx, q *store.Queries) error {
		current, err := q.GetConnection(ctx, r.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && current.DeletedAt != nil) {
			gone = true
			return nil
		}
		if err != nil {
			return err
		}
		rel, err = s.forget(ctx, tx, q, workspace, current, *r.UserID, "Removed: they left the workspace")
		return err
	})
	if err != nil {
		return false, err
	}
	if !gone {
		s.release(ctx, rel)
	}
	return true, nil
}

func (s *Service) syncCalendar(ctx context.Context, workspace uuid.UUID, r conn, c Connector) (syncResult, error) {
	var res syncResult
	access, err := s.access(ctx, workspace, r.ID)
	if err != nil {
		return res, err
	}
	p := s.provider(c)
	var cursor string
	err = s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
		cur, err := q.GetCursor(ctx, store.GetCursorParams{ConnectionID: r.ID, Stream: streamCalendar})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return err
		}
		if s.now().Sub(cur.FullAt) < rereadEvery {
			cursor = cur.Cursor
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	now := s.now()
	window := Window{Start: now.Add(-24 * time.Hour), End: now.Add(120 * 24 * time.Hour)}
	var events []Event
	next := ""
	// whole says the read began from no cursor: everything in the window, so what it doesn't see is gone.
	whole := cursor == ""
	for {
		page, err := p.CalendarChanges(ctx, access, cursor, next, window)
		if errors.Is(err, ErrCursorExpired) && cursor != "" {
			cursor, next, events, whole = "", "", nil, true // too old for them: read it whole
			continue
		}
		if err != nil {
			return res, err
		}
		events = append(events, page.Events...)
		if page.Next == "" {
			cursor = page.Cursor
			break
		}
		next = page.Next
		if len(events) > 20000 {
			return res, errTooMany
		}
	}
	res.whole = whole
	err = s.inTenant(ctx, workspace, func(tx pgx.Tx, q *store.Queries) error {
		var seen []string
		for _, ev := range events {
			link, err := q.LinkByExternalID(ctx, store.LinkByExternalIDParams{ConnectionID: r.ID,
				Stream: streamEntries, ExternalID: ev.ID})
			switch {
			case err == nil:
				d := syncengine.Decide(rule, syncengine.Link{ExternalID: link.ExternalID,
					ExternalVersion: link.ExternalVersion, LocalVersion: link.LocalVersion, Digest: link.Digest},
					syncengine.Change{Version: ev.Version, Removed: ev.Removed, Digest: ev.Digest})
				switch d { //nolint:exhaustive // Echo, Apply and Forget change nothing here: no link of an entry is applied
				case syncengine.Restore:
					// Ours is written over theirs: the link kept, its version cleared so the push is due.
					if err := q.SaveLink(ctx, store.SaveLinkParams{ConnectionID: r.ID, Stream: streamEntries,
						LocalID: link.LocalID, ExternalID: link.ExternalID, ExternalVersion: ev.Version,
						LocalVersion: 0, Digest: link.Digest}); err != nil {
						return err
					}
				case syncengine.Recreate:
					if err := q.DeleteLink(ctx, store.DeleteLinkParams{ConnectionID: r.ID, Stream: streamEntries,
						LocalID: link.LocalID}); err != nil {
						return err
					}
				}
				if d == syncengine.Restore || d == syncengine.Recreate {
					res.restored++
					if err := schedulePush(ctx, tx, workspace, link.LocalID); err != nil {
						return err
					}
				}
				continue
			case !errors.Is(err, pgx.ErrNoRows):
				return err
			}
			if ev.Entry != "" {
				continue // ours, written by a connection we no longer link it from: never a busy time
			}
			if ev.Removed || ev.Free {
				if err := q.RemoveBusyTime(ctx, store.RemoveBusyTimeParams{ConnectionID: r.ID,
					ExternalID: ev.ID}); err != nil {
					return err
				}
				if !whole {
					res.removed++
				}
				continue
			}
			seen = append(seen, ev.ID)
			if err := q.UpsertBusyTime(ctx, store.UpsertBusyTimeParams{ConnectionID: r.ID, UserID: *r.UserID,
				ExternalID: ev.ID, StartAt: ev.Start, EndAt: ev.End, Test: c.Test}); err != nil {
				return err
			}
			res.read++
		}
		if whole {
			n, err := q.RemoveBusyTimesNotSeen(ctx, store.RemoveBusyTimesNotSeenParams{ConnectionID: r.ID,
				Seen: append([]string{}, seen...)})
			if err != nil {
				return err
			}
			res.removed += int(n)
		}
		return q.SaveCursor(ctx, store.SaveCursorParams{ConnectionID: r.ID, Stream: streamCalendar, Cursor: cursor,
			Whole: whole})
	})
	return res, err
}

var errTooMany = errors.New("the calendar has more changes than a sync reads at once")

func (s *Service) pushJob(ctx context.Context, j jobs.Job) error {
	var p pushPayload
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop
	}
	return s.Push(ctx, p.Workspace, p.Entry)
}

// Push writes an entry out to each calendar its member connected, as it stands now: made, changed or removed, and
// taken off a calendar it no longer belongs on (its member changed, or the calendar's disconnected).
func (s *Service) Push(ctx context.Context, workspace, id uuid.UUID) error {
	var e entryRow
	var targets []store.SyncableConnectionsRow
	var links []store.LinksOfLocalRow
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		e, err = q.GetCalendarEntry(ctx, id)
		if err != nil {
			return err
		}
		if targets, err = q.SyncableConnections(ctx, store.SyncableConnectionsParams{UserID: e.UserID,
			Connectors: calendarConnectors()}); err != nil {
			return err
		}
		links, err = q.LinksOfLocal(ctx, store.LinksOfLocalParams{Stream: streamEntries, LocalID: id})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return jobs.ErrStop
	}
	if err != nil {
		return err
	}
	var failed error
	target := map[uuid.UUID]bool{}
	for _, t := range targets {
		if e.DeletedAt == nil {
			target[t.ID] = true
		}
	}
	// Off the calendars it no longer belongs on.
	for _, l := range links {
		if target[l.ConnectionID] {
			continue
		}
		if err := s.unpush(ctx, workspace, l.ConnectionID, id, l.ExternalID); err != nil {
			failed = err
		}
	}
	for _, t := range targets {
		if !target[t.ID] {
			continue
		}
		if err := s.pushTo(ctx, workspace, t.ID, t.Connector, e); err != nil {
			failed = err
		}
	}
	if failed != nil {
		if errors.Is(failed, ErrRevoked) || errors.Is(failed, ErrNotConfigured) {
			return nil // waits for the connection to be connected again, which pushes it
		}
		return failed // retried with backoff
	}
	// Changed while it was written out: once more.
	var now entryRow
	err = s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		now, err = q.GetCalendarEntry(ctx, id)
		return err
	})
	if err == nil && now.Version != e.Version {
		return jobs.Again(time.Second)
	}
	return nil
}

// unpush removes an entry's event from a connection's calendar, and its link.
func (s *Service) unpush(ctx context.Context, workspace, connection, entry uuid.UUID, externalID string) error {
	var r conn
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		r, err = q.GetConnection(ctx, connection)
		return err
	})
	if err != nil {
		return err
	}
	if r.DeletedAt == nil && r.Status != statusReauthorize {
		c, _ := connectorBySlug(r.Connector)
		access, err := s.access(ctx, workspace, connection)
		if err == nil {
			err = s.provider(c).DeleteEvent(ctx, access, externalID)
		}
		if err != nil {
			s.recordIn(ctx, workspace, connection, activity{kind: "push", summary: reasonOf(c, err)}, reasonOf(c, err),
				errors.Is(err, ErrRevoked))
			return err
		}
		s.recordIn(ctx, workspace, connection, activity{kind: "push", ok: true,
			summary: "Took an entry off the calendar."}, "", false)
	}
	return s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
		return q.DeleteLink(ctx, store.DeleteLinkParams{ConnectionID: connection, Stream: streamEntries, LocalID: entry})
	})
}

// pushTo writes an entry to one connection's calendar when it's due.
func (s *Service) pushTo(ctx context.Context, workspace, connection uuid.UUID, slug string, e entryRow) error {
	c, _ := connectorBySlug(slug)
	var link *syncengine.Link
	err := s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
		l, err := q.GetLink(ctx, store.GetLinkParams{ConnectionID: connection, Stream: streamEntries, LocalID: e.ID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return err
		}
		link = &syncengine.Link{ExternalID: l.ExternalID, ExternalVersion: l.ExternalVersion,
			LocalVersion: l.LocalVersion, Digest: l.Digest}
		return nil
	})
	if err != nil {
		return err
	}
	if !syncengine.Outbound(link, e.Version) {
		return nil
	}
	started := s.now()
	access, err := s.access(ctx, workspace, connection)
	if err != nil {
		s.recordIn(ctx, workspace, connection, activity{kind: "push", summary: reasonOf(c, err)}, reasonOf(c, err),
			errors.Is(err, ErrRevoked))
		return pushFailed(err)
	}
	out := OutEvent{Entry: typeidEntry(e.ID), Title: e.Title, Description: e.Description, Location: e.Location,
		Start: e.StartAt, End: e.EndAt}
	existing := ""
	if link != nil {
		existing = link.ExternalID
	}
	p := s.provider(c)
	extID, version, err := p.PutEvent(ctx, access, existing, out)
	if errors.Is(err, ErrNotFound) && existing != "" {
		extID, version, err = p.PutEvent(ctx, access, "", out) // gone from their side: written again
	}
	took := s.now().Sub(started)
	if err != nil {
		s.recordIn(ctx, workspace, connection, activity{kind: "push", summary: reasonOf(c, err), duration: took},
			reasonOf(c, err), errors.Is(err, ErrRevoked))
		return pushFailed(err)
	}
	summary := "Added an entry to the calendar."
	if existing != "" {
		summary = "Updated an entry on the calendar."
	}
	return s.inTenant(ctx, workspace, func(_ pgx.Tx, q *store.Queries) error {
		if err := q.SaveLink(ctx, store.SaveLinkParams{ConnectionID: connection, Stream: streamEntries, LocalID: e.ID,
			ExternalID: extID, ExternalVersion: version, LocalVersion: e.Version,
			Digest: outDigest(e.Title, e.Location, e.StartAt, e.EndAt)}); err != nil {
			return err
		}
		return s.record(ctx, q, connection, activity{kind: "push", ok: true, summary: summary, duration: took}, "",
			false)
	})
}

// pushFailed is what a push's job does after err: waits as long as the provider asked; stops for a connection that
// needs connecting again, which writes the member's entries anew once it is; and otherwise tries again, backing off.
func pushFailed(err error) error {
	if d, ok := retryAfter(err); ok {
		return jobs.Again(d)
	}
	if errors.Is(err, ErrRevoked) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotConfigured) {
		return nil
	}
	return err
}
