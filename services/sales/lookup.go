package sales

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	salesclient "github.com/flagon-io/harbinger/services/sales/client"
	"github.com/flagon-io/harbinger/services/sales/internal/store"
)

// dealLookupEndpoint finds the workspace's deals by ID, for another service through the client: a record's life names
// a deal by it, and checks it's there before attaching anything to it.
func (s *Service) dealLookupEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in salesclient.Lookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || in.Workspace.IsZero() ||
		len(in.IDs) > salesclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	found := salesclient.Found{Deals: []salesclient.Deal{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		rows, err := store.New(tx).LookupDeals(ctx, typeid.UUIDs(in.IDs))
		for _, row := range rows {
			found.Deals = append(found.Deals, salesclient.Deal{ID: typeid.DealID(row.ID), Name: row.Name,
				Deleted: row.DeletedAt.Valid})
		}
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "looking up deals", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, found)
}
