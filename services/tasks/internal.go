package tasks

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/tenancy"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
)

// createEndpoint makes a task as the workspace itself, for a service acting for it (a workflow's run): checked as the
// API's create is, its record by its owner and its assignee by tenants, and made under the caller's ID, so the same
// create sent again answers with the task it made. Its events say no person made it.
func (s *Service) createEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tasksclient.CreateRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil ||
		in.Workspace.IsZero() || in.ID.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	t := in.Workspace.UUID()
	ctx := tenancy.WithTenant(r.Context(), t)
	var ref *recordref.Ref
	if in.Record != nil {
		parsed, err := s.directory.Parse(in.Record.Object, in.Record.ID)
		if err != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		ok, err := s.readable(ctx, t, parsed)
		if err != nil {
			slog.ErrorContext(ctx, "making a task: checking its record", "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		ref = &parsed
	}
	id := in.ID
	made, err := s.create(ctx, t, recordTaskBody{ID: &id, Title: in.Title, Description: in.Description,
		AssigneeID: in.Assignee, DueOn: in.DueOn}, ref)
	var status huma.StatusError
	switch {
	case errors.As(err, &status):
		w.WriteHeader(status.GetStatus())
		return
	case err != nil:
		slog.ErrorContext(ctx, "making a task", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(made.Status)
	_ = json.MarshalWrite(w, tasksclient.Created{Task: made.Body.ID})
}
