package records

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/tenancy"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	"github.com/flagon-io/harbinger/services/records/internal/store"
)

// Internal is the service's internal endpoints, for every app checking values (services/records/client), for a
// service tagging a record as a workspace, and for other services' lists' related conditions on custom objects'
// records, answered as their caller (filter.ServeIDs): never on the public API.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+filter.IDsPath, filter.ServeIDs(map[string]filter.IDs{
		fields.CustomNamespace + ".*": s.records().Answer}))
	mux.HandleFunc("POST "+recordsclient.ReferencesPath, s.referencesEndpoint)
	mux.HandleFunc("POST "+recordsclient.NamesPath, s.namesEndpoint)
	mux.HandleFunc("POST "+recordsclient.TagPath, s.tagEndpoint)
	return mux
}

// tagEndpoint puts a tag on a record, or takes it off, as the workspace itself, for a service acting for it (a
// workflow's run): checked as the API's is, the record by its owner. No person applied it.
func (s *Service) tagEndpoint(w http.ResponseWriter, r *http.Request) {
	var in recordsclient.TagRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil ||
		in.Workspace.IsZero() || in.Tag.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := tenancy.WithTenant(r.Context(), in.Workspace.UUID())
	err := s.setTag(ctx, &recordTagInput{WorkspaceID: in.Workspace,
		ObjectID: in.Object, RecordID: in.Record, TagID: in.Tag}, in.On)
	var status huma.StatusError
	switch {
	case errors.As(err, &status):
		w.WriteHeader(status.GetStatus())
	case err != nil:
		slog.ErrorContext(ctx, "tagging a record", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// namesEndpoint names those of some of an object's records that are the workspace's, out of its trash: the readable
// check a record's life asks of a custom object's records. Another workspace's record isn't there, as one that never
// was.
func (s *Service) namesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in recordsclient.NamesRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil ||
		in.Workspace.IsZero() || in.Object == "" || len(in.IDs) > recordsclient.MaxReferences {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	out := recordsclient.Names{Records: []recordsclient.NamedRecord{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		rows, err := store.New(tx).DirectoryNames(ctx, store.DirectoryNamesParams{Object: in.Object, Ids: in.IDs})
		for _, row := range rows {
			out.Records = append(out.Records, recordsclient.NamedRecord{ID: row.ID, Name: row.DisplayName})
		}
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "naming records", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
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
