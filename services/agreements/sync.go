package agreements

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
)

// The seam with Field service, both ways. Out: each occurrence inside its agreement's job horizon becomes a job there,
// with an ID reserved here first, and every change to an occurrence with a job is sent again until Field service has
// that version (job_synced_version), as what the agreement wants of the job: open, cancelled or withdrawn. In: Field
// service's visit events say how each trip went, and the follower moves the occurrence on; what a call answers moves
// it on too, so a missed event is caught up by the roll.

// syncKind is one agreement's jobs made or changed in Field service: queued by every write that changes its
// occurrences, keyed by the agreement so a burst of writes is one job, and retried while Field service is away.
const syncKind = "agreements.sync"

type syncPayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Agreement uuid.UUID `json:"agreement_id"`
}

// queueSync queues the agreement's sync in tx: nothing more when one is already queued.
func queueSync(ctx context.Context, tx pgx.Tx, tenant, agreement uuid.UUID) error {
	_, err := queue.Enqueue(ctx, tx, syncKind, syncPayload{Workspace: tenant, Agreement: agreement},
		jobs.Key(agreement.String()))
	if errors.Is(err, jobs.ErrDuplicate) {
		return nil
	}
	return err
}

// queueSyncNow queues the agreement's sync in a transaction of its own.
func (s *Service) queueSyncNow(ctx context.Context, agreement uuid.UUID) error {
	tenant, _ := tenancy.FromContext(ctx)
	return s.inTenant(ctx, func(tx pgx.Tx) error { return queueSync(ctx, tx, tenant, agreement) })
}

func (s *Service) syncJob(ctx context.Context, j jobs.Job) error {
	var p syncPayload
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	return s.SyncJobs(tenancy.WithTenant(ctx, p.Workspace), p.Agreement)
}

// syncAfter syncs the agreement's jobs once its write has committed, as the request's caller waits: what fails is left
// to the sync its write queued.
func (s *Service) syncAfter(ctx context.Context, agreement uuid.UUID) {
	if err := s.SyncJobs(context.WithoutCancel(ctx), agreement); err != nil {
		slog.WarnContext(ctx, "making occurrences' jobs; left to the queued sync", "error", err.Error())
	}
}

// SyncJobs has Field service make, change or withdraw the jobs of the agreement's occurrences that need it, a page at
// a time, and keeps what it answers. Safe to run again, and beside itself: every item is idempotent there.
func (s *Service) SyncJobs(ctx context.Context, agreement uuid.UUID) error {
	if s.fieldservice == nil {
		return nil
	}
	for range 100 { // a horizon's pages at most; the rest are the next run's
		a, rows, err := s.toSync(ctx, agreement)
		if err != nil || len(rows) == 0 {
			return err
		}
		if err := s.send(ctx, a, rows, false); err != nil {
			return err
		}
		if len(rows) < fieldserviceclient.MaxOccurrenceJobs {
			return nil
		}
	}
	return nil
}

// toSync is the agreement and a page of its occurrences to send, each with its job's ID reserved.
func (s *Service) toSync(ctx context.Context, agreement uuid.UUID) (store.AgreementsAgreement,
	[]store.AgreementsVisit, error) {
	var a store.AgreementsAgreement
	var rows []store.AgreementsVisit
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if a, err = q.GetAgreement(ctx, agreement); err != nil {
			return err
		}
		now := s.now()
		rows, err = q.JobsToSync(ctx, store.JobsToSyncParams{AgreementID: agreement, FromAt: now,
			UntilAt:  now.Add(time.Duration(a.JobHorizonDays) * 24 * time.Hour),
			RowLimit: fieldserviceclient.MaxOccurrenceJobs})
		if err != nil {
			return err
		}
		for i, r := range rows {
			if r.JobID == nil {
				if rows[i].JobID, err = q.ReserveJob(ctx, store.ReserveJobParams{ID: r.ID,
					JobID: new(uuid.NewV7())}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return a, nil, nil
	}
	return a, rows, err
}

// checkPastDue asks Field service how the agreement's past-due occurrences still owed stand, changing nothing there,
// and keeps what it answers: what catches up an event the follower missed.
func (s *Service) checkPastDue(ctx context.Context, agreement uuid.UUID) error {
	if s.fieldservice == nil {
		return nil
	}
	var a store.AgreementsAgreement
	var rows []store.AgreementsVisit
	err := s.run(ctx, func(q *store.Queries) (err error) {
		if a, err = q.GetAgreement(ctx, agreement); err != nil {
			return err
		}
		rows, err = q.PastDue(ctx, store.PastDueParams{AgreementID: agreement, BeforeAt: s.now(),
			RowLimit: fieldserviceclient.MaxOccurrenceJobs})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || len(rows) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return s.send(ctx, a, rows, true)
}

// send asks Field service for rows' jobs (only their state, when ask) and keeps each answer, as of the version sent.
func (s *Service) send(ctx context.Context, a store.AgreementsAgreement, rows []store.AgreementsVisit, ask bool) error {
	items := make([]fieldserviceclient.OccurrenceJob, 0, len(rows))
	for _, r := range rows {
		it := jobFor(a, r)
		if ask {
			it.Want = fieldserviceclient.WantState
		}
		items = append(items, it)
	}
	states, err := s.fieldservice.Occurrences(ctx, items)
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		for i, st := range states {
			if i >= len(rows) {
				break
			}
			r := rows[i]
			status, reason := settled(r, st)
			p := store.SyncedParams{ID: r.ID, Version: r.Version, Status: status, StatusReason: reason}
			if st.JobID != nil {
				p.JobID = new(st.JobID.UUID())
			}
			if v := st.Visit; v != nil {
				p.FieldVisitID, p.VisitStatus, p.CompletedAt = new(v.ID.UUID()), &v.Status, v.CompletedAt
				if v.ResourceID != nil {
					p.ResourceID = new(v.ResourceID.UUID())
				}
			}
			if _, err := q.Synced(ctx, p); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err // no rows: changed since it was sent, so it's sent again
			}
		}
		return nil
	})
}

// jobFor is what an occurrence wants of its job.
func jobFor(a store.AgreementsAgreement, r store.AgreementsVisit) fieldserviceclient.OccurrenceJob {
	it := fieldserviceclient.OccurrenceJob{ID: typeid.JobID(*r.JobID), AgreementID: typeid.AgreementID(a.ID),
		OccurrenceID: typeid.OccurrenceID(r.ID), Want: fieldserviceclient.WantOpen, Summary: r.ServiceName,
		Notes: a.Notes, Start: localtime.Time{Local: r.ScheduledLocal.Format(localtime.Layout), Zone: r.Zone},
		DurationSeconds: r.DurationSeconds}
	switch {
	case r.DeletedAt != nil || r.Status == "missed":
		it.Want = fieldserviceclient.WantWithdrawn
	case r.Status == statusCancelled || r.Status == "skipped":
		it.Want = fieldserviceclient.WantCancelled
	case a.CustomerID == nil || a.PlaceID == nil:
		// An agreement from before customers and places were Customers': nowhere to send anyone.
		it.Want = fieldserviceclient.WantState
	}
	if a.CustomerID != nil {
		it.CustomerID = typeid.CustomerID(*a.CustomerID)
	}
	if a.PlaceID != nil {
		it.PlaceID = typeid.PlaceID(*a.PlaceID)
	}
	if a.ServiceID != nil {
		it.ServiceID = new(typeid.ItemID(*a.ServiceID))
	}
	if r.PriceAmount != nil {
		it.Price = &money.Amount{Amount: *r.PriceAmount, Currency: r.Currency}
	}
	if a.ArrivalWindowSeconds != nil {
		end := r.ScheduledLocal.Add(time.Duration(*a.ArrivalWindowSeconds) * time.Second)
		it.Window = &fieldserviceclient.Window{StartAt: it.Start,
			EndAt: localtime.Time{Local: end.Format(localtime.Layout), Zone: r.Zone}}
	}
	return it
}

// owed are the statuses of an occurrence still to be done, which its job's state moves on.
var owed = []string{"upcoming", "open", "booked", "scheduled", "in_progress"}

// skipReasons are a visit's reasons that mean the customer called the occurrence off: skipped, not owed.
var skipReasons = []string{"customer_declined", "customer_asked"}

// settled is the status an occurrence takes from what Field service answered of its job: its own, once it's no
// longer owed (a missed one excepted, when its visit was completed after all).
func settled(r store.AgreementsVisit, st fieldserviceclient.OccurrenceJobState) (string, *string) {
	completed := st.Visit != nil && st.Visit.Status == "completed"
	if r.DeletedAt != nil || (!slices.Contains(owed, r.Status) && (r.Status != "missed" || !completed)) {
		return r.Status, r.StatusReason
	}
	if st.JobID == nil || st.Refused != "" {
		return "upcoming", nil
	}
	return outcome(st.Visit)
}

// outcome is what a job's latest visit makes of its occurrence (docs: books' missed visits and make-ups): completed;
// skipped when the customer called it off; open again for a make-up when the trip failed for another reason; booked
// while someone is assigned; open otherwise.
func outcome(v *fieldserviceclient.VisitState) (string, *string) {
	switch {
	case v == nil:
		return "open", nil
	case v.Status == "completed":
		return "completed", nil
	case v.Status == "not_completed" || v.Status == "cancelled":
		if v.StatusReason != nil && slices.Contains(skipReasons, *v.StatusReason) {
			return "skipped", v.StatusReason
		}
		return "open", v.StatusReason
	case v.ResourceID != nil:
		return "booked", nil
	}
	return "open", nil
}

// EventFollower implements service.Consumer: Field service's visit events, moving occurrences on.
func (s *Service) EventFollower() *events.Follower {
	s.followerOnce.Do(func() {
		var subs []events.Subscription
		if s.fieldservice != nil {
			subs = append(subs, events.Subscription{Name: Name + ".visits", Source: s.fieldservice.Events(),
				Types: []events.Declaration{fieldserviceclient.VisitAssigned.Declared(),
					fieldserviceclient.VisitCompleted.Declared(), fieldserviceclient.VisitNotCompleted.Declared(),
					fieldserviceclient.VisitCancelled.Declared()}, Handle: s.visitEvent})
		}
		s.follower = events.NewFollower(s.pool, Name, subs...)
	})
	return s.follower
}

// visitEvent moves an occurrence on by its job's visit, in tx, the follower's, in the event's workspace: only by a
// visit as new as the one it last heard of, and only while it's owed, so replays and late events change nothing.
func (s *Service) visitEvent(ctx context.Context, tx pgx.Tx, e events.Event) error {
	var p fieldserviceclient.Visit
	if err := json.Unmarshal(e.Data, &p); err != nil {
		return events.Permanent(err)
	}
	if p.Occurrence == nil {
		return nil // a one-off job's: no agreement's
	}
	q := store.New(tx)
	r, err := q.LockOccurrence(ctx, p.Occurrence.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if r.FieldVisitID != nil {
		// Visits' IDs are UUIDv7s: a later visit of the job sorts after.
		pv, held := p.Visit.UUID(), *r.FieldVisitID
		older := bytes.Compare(pv[:], held[:])
		if older < 0 || (older == 0 && e.SubjectVersion <= r.OutcomeVersion) {
			return nil
		}
	}
	state := fieldserviceclient.OccurrenceJobState{JobID: &p.Job, Visit: &fieldserviceclient.VisitState{ID: p.Visit,
		Status: p.Status, StatusReason: p.StatusReason, ResourceID: p.Resource, ArrivedAt: p.ArrivedAt,
		CompletedAt: p.CompletedAt}}
	status, reason := settled(r, state)
	out := store.ApplyOutcomeParams{ID: r.ID, Status: status, FieldVisitID: new(p.Visit.UUID()),
		VisitStatus: &p.Status, StatusReason: reason, OutcomeVersion: e.SubjectVersion, CompletedAt: p.CompletedAt}
	if p.Resource != nil {
		out.ResourceID = new(p.Resource.UUID())
	}
	if _, err := q.ApplyOutcome(ctx, out); err != nil {
		return err
	}
	// The follower's transaction holds many events, so it records the event of this occurrence alone.
	return s.publishOccurrences(ctx, tx, r.ID)
}
