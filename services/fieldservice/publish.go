package fieldservice

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
	fieldserviceclient "github.com/flagon-io/harbinger/services/fieldservice/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

// The field service tells others what changed through its events (docs/engineering/events.md): every transaction
// that writes in a workspace records, before it commits, an event for each job it wrote, carrying the job as it now
// stands. Found by the jobs' change_xid, which every write to a job, its lines or its status sets, so no write path
// can forget one: they all run in inWorkspace.

// EventNamespaces implements service.Producer.
func (s *Service) EventNamespaces() []string { return fieldserviceclient.EventNamespaces }

// EventLog implements service.Producer.
func (s *Service) EventLog() *events.Log { return s.events }

// Components implements service.Components: its event log; internal/fields' index table and periods, for jobs'
// custom values; and internal/filter's stored queries, for the jobs' list.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{events.Migrations(Name), fields.Migrations(Name), filter.Migrations(Name)}
}

// Background implements service.Background: its event log's relay.
func (s *Service) Background(ctx context.Context) error { return s.events.Run(ctx) }

// inWorkspace runs fn in the workspace's transaction and records the events of what it wrote, in it.
func (s *Service) inWorkspace(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	return database.InTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return s.publish(ctx, tx)
	})
}

// publish records an event for each job tx wrote.
func (s *Service) publish(ctx context.Context, tx pgx.Tx) error {
	q := store.New(tx)
	written, err := q.JobsWrittenHere(ctx)
	if err != nil {
		return err
	}
	return s.record(ctx, tx, written)
}

// publishUnpublished records an event for each of the workspace's jobs its log has never carried (no subject version):
// those written before the field service had events, which a seed run tells of once. A job tx wrote is publish's.
func (s *Service) publishUnpublished(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `SELECT j.id FROM fieldservice.work_jobs j
		WHERE j.change_xid IS DISTINCT FROM pg_current_xact_id_if_assigned()
		AND NOT EXISTS (SELECT 1 FROM fieldservice.event_subject_versions v WHERE v.subject_id = j.id)`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) == 0 {
		return err
	}
	q := store.New(tx)
	jobs, err := q.JobsByID(ctx, ids)
	if err != nil {
		return err
	}
	return s.record(ctx, tx, jobs)
}

// record records an event for each of written, as it now stands.
func (s *Service) record(ctx context.Context, tx pgx.Tx, written []store.FieldserviceJob) error {
	q := store.New(tx)
	if len(written) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(written))
	for _, w := range written {
		ids = append(ids, w.ID)
	}
	done, err := q.LastDone(ctx, ids)
	if err != nil {
		return err
	}
	doneAt := map[uuid.UUID]time.Time{}
	for _, d := range done {
		doneAt[d.JobID] = d.DoneAt
	}
	lines, err := q.JobLines(ctx, ids)
	if err != nil {
		return err
	}
	byJob := map[uuid.UUID][]store.JobLinesRow{}
	for _, l := range lines {
		byJob[l.JobID] = append(byJob[l.JobID], l)
	}
	for _, w := range written {
		var completed *time.Time
		if at, ok := doneAt[w.ID]; ok {
			completed = &at
		}
		data, err := jobState(w, byJob[w.ID], completed)
		if err != nil {
			return err
		}
		if _, err := fieldserviceclient.JobChanged.Record(ctx, tx, s.events, data.ID, data); err != nil {
			return err
		}
	}
	return nil
}

// errNoJob is a job's event made without its row: never, since publish reads the rows it records.
var errNoJob = errors.New("fieldservice: a job's event without its job")

func jobState(r store.FieldserviceJob, lines []store.JobLinesRow, completed *time.Time) (fieldserviceclient.JobState,
	error) {
	if r.ID == uuid.Nil() {
		return fieldserviceclient.JobState{}, errNoJob
	}
	j, err := toJob(view{row: r, lines: lines})
	if err != nil {
		return fieldserviceclient.JobState{}, err
	}
	out := fieldserviceclient.JobState{ID: typeid.JobID(r.ID), Summary: r.Summary, ServiceName: r.Summary,
		Status: r.Status, CustomerID: typeid.CustomerID(r.CustomerID), CustomerName: r.CustomerName,
		CompletedAt: utc(completed), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
		DeletedAt: utc(r.DeletedAt)}
	for _, l := range j.Lines {
		if l.Kind == "service" {
			out.ServiceName = l.Name
			break
		}
	}
	if len(j.Totals) > 0 {
		out.Amount, out.Currency = j.Totals[0].Amount, j.Totals[0].Currency
	}
	if r.ResourceID != nil {
		t := typeid.ResourceID(*r.ResourceID)
		out.TechnicianID = &t
	}
	if r.OccurrenceID != nil && r.AgreementID != nil {
		a, oc := typeid.AgreementID(*r.AgreementID), typeid.OccurrenceID(*r.OccurrenceID)
		out.AgreementID, out.OccurrenceID = &a, &oc
	}
	return out, nil
}
