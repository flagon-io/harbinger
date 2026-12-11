package applicationrecords

import (
	"context"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
	applicationrecordsclient "github.com/flagon-io/harbinger/services/applicationrecords/client"
	"github.com/flagon-io/harbinger/services/applicationrecords/internal/store"
)

// The service tells others of each record it makes through its events (docs/engineering/events.md), recorded in the
// transaction that keeps the record.

// EventNamespaces implements service.Producer.
func (s *Service) EventNamespaces() []string { return applicationrecordsclient.EventNamespaces }

// EventLog implements service.Producer.
func (s *Service) EventLog() *events.Log { return s.events }

// Components implements service.Components: its event log.
func (s *Service) Components() []migrate.Source { return []migrate.Source{events.Migrations(Name)} }

// Background implements service.Background: its event log's relay.
func (s *Service) Background(ctx context.Context) error { return s.events.Run(ctx) }

// Internal is the service's internal endpoints, for other services through its client
// (services/applicationrecords/client): never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

// publishUnpublished records the event of each of the workspace's records its log has never carried (no subject
// version): those seeded, which a seed run tells of once, and those made before application records had events.
func (s *Service) publishUnpublished(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `SELECT r.id FROM applicationrecords.records r
		WHERE NOT EXISTS (SELECT 1 FROM applicationrecords.event_subject_versions v WHERE v.subject_id = r.id)
		ORDER BY r.id`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	q := store.New(tx)
	for _, id := range ids {
		r, err := q.GetRecord(ctx, id)
		if err != nil {
			return err
		}
		if err := s.recordMade(ctx, tx, r.ApplicationrecordsRecord); err != nil {
			return err
		}
	}
	return nil
}

// recordMade records r's event in tx, the transaction that keeps it.
func (s *Service) recordMade(ctx context.Context, tx pgx.Tx, r store.ApplicationrecordsRecord) error {
	data := applicationrecordsclient.Application{ID: typeid.ApplicationRecordID(r.ID), Jurisdiction: r.Jurisdiction,
		ProductName: r.ProductName, AmountValue: r.AmountValue, AmountUnit: r.AmountUnit, AreaValue: r.AreaValue,
		AreaUnit: r.AreaUnit, AppliedAt: r.AppliedAt.UTC(), Zone: r.Zone}
	if r.CorrectsID != nil {
		data.CorrectsID = new(typeid.ApplicationRecordID(*r.CorrectsID))
	}
	if r.ProductItemID != nil {
		data.ProductItemID = new(typeid.ItemID(*r.ProductItemID))
	}
	if r.ApplicatorID != nil {
		data.ApplicatorID = new(typeid.UserID(*r.ApplicatorID))
	}
	if r.CustomerID != nil {
		data.CustomerID = new(typeid.CustomerID(*r.CustomerID))
	}
	if r.VisitID != nil {
		data.VisitID = new(typeid.VisitID(*r.VisitID))
	}
	if r.JobID != nil {
		data.JobID = new(typeid.JobID(*r.JobID))
	}
	_, err := applicationrecordsclient.ApplicationRecorded.Record(ctx, tx, s.events, data.ID, data)
	return err
}
