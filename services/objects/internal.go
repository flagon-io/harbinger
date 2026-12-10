package objects

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/objects/internal/store"
)

// Internal is the service's internal endpoints, for the services that keep records, through its client
// (services/objects/client): never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+objectsclient.SchemasPath, s.schemaEndpoint)
	return mux
}

var errMissing = errors.New("no such object")

// schemaEndpoint answers an object's definitions in a workspace. The head is read before the definitions, in one
// transaction: a revision committed between the two leaves the answer labelled older than what it holds, so the
// caller asks again next time, never the reverse, which would keep it on stale definitions.
func (s *Service) schemaEndpoint(w http.ResponseWriter, r *http.Request) {
	var in objectsclient.SchemaRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() ||
		!fields.ValidObjectKey(in.Object) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := objectsclient.Schema{Prefixes: map[string]string{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		head, err := q.Head(ctx)
		if err != nil {
			return err
		}
		out.Revision = head
		if in.Known != 0 && in.Known == head {
			out.Unchanged = true
			return nil
		}
		o, found, err := s.object(ctx, q, in.Object)
		if err != nil {
			return err
		}
		if !found {
			return errMissing
		}
		out.Object = o
		for _, f := range append(o.Fields, o.Custom...) {
			for _, t := range f.Settings.Targets {
				out.Prefixes[t] = s.prefix(t)
			}
		}
		return nil
	})
	switch {
	case errors.Is(err, errMissing):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		slog.ErrorContext(ctx, "answering an object's definitions", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
