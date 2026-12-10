package catalog

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
	catalogclient "github.com/flagon-io/harbinger/services/catalog/client"
	"github.com/flagon-io/harbinger/services/catalog/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/catalog/client), in
// process or over the private network: never on the public API. Each acts in the workspace the call's service token
// carries, as the request it's made for does.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+catalogclient.ItemLookupsPath, s.itemLookupsEndpoint)
	return mux
}

func (s *Service) itemLookupsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in catalogclient.ItemLookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil ||
		len(in.IDs) > catalogclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ids := make([]uuid.UUID, 0, len(in.IDs))
	for _, id := range in.IDs {
		ids = append(ids, id.UUID())
	}
	var rows []store.GetItemsRow
	ctx := r.Context()
	err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.GetItems(ctx, ids)
		return err
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "looking up catalog items", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out := catalogclient.ItemLookupAnswer{Items: make([]catalogclient.Item, 0, len(rows))}
	for _, row := range rows {
		it := toItem(store.GetItemRow(row))
		out.Items = append(out.Items, catalogclient.Item{ID: typeid.ItemID(row.ID), Kind: it.Kind, Name: it.Name,
			UnitPrice: it.UnitPrice, TaxBehavior: it.TaxBehavior, TaxCode: it.TaxCode, Duration: it.Duration,
			Active: it.Active})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
