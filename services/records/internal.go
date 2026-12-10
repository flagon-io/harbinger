package records

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	"github.com/flagon-io/harbinger/services/records/internal/store"
)

// Internal is the service's internal endpoints, for every app checking values (services/records/client): never on
// the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+recordsclient.ReferencesPath, s.referencesEndpoint)
	return mux
}

// referencesEndpoint says which of some records aren't the workspace's, or are in its trash: for an app checking a
// reference before it keeps one. Another workspace's record is missing, as one that never was.
func (s *Service) referencesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in recordsclient.ReferencesRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 128<<10), &in); err != nil ||
		in.Workspace.IsZero() || len(in.Refs) > recordsclient.MaxReferences {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	refs := make([]fields.Ref, 0, len(in.Refs))
	for _, ref := range in.Refs {
		refs = append(refs, fields.Ref{Object: ref.Object, ID: ref.ID})
	}
	out := recordsclient.References{Missing: []recordsclient.Ref{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		gone, err := missing(ctx, store.New(tx), refs)
		for _, g := range gone {
			out.Missing = append(out.Missing, recordsclient.Ref{Object: g.Object, ID: g.ID})
		}
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "checking references", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
