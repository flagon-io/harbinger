package messaging

import (
	"encoding/json/v2"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// Internal is the service's internal endpoints, for other services through its client (services/messaging/client), in
// process or over the private network: never on the public API. Each acts in the workspace the call's service token
// carries, as the request it's made for does, but a send as a workspace, which names its own.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+messagingclient.SendsPath, s.sendEndpoint)
	mux.HandleFunc("POST "+messagingclient.WorkspaceSendsPath, s.workspaceSendEndpoint)
	mux.HandleFunc("POST "+messagingclient.TimelinesPath, s.timelineEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

// workspaceSendEndpoint sends a message as the workspace it names, for a service acting for it with no request behind
// it (a workflow's run): checked and sent as any other send, by no person.
func (s *Service) workspaceSendEndpoint(w http.ResponseWriter, r *http.Request) {
	var in messagingclient.WorkspaceSend
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := tenancy.WithTenant(r.Context(), in.Workspace.UUID())
	row, created, err := s.send(ctx, in.Send, false)
	var se huma.StatusError
	switch {
	case errors.As(err, &se):
		writeJSON(w, se.GetStatus(), se)
		return
	case err != nil:
		logError(ctx, "sending a message as a workspace", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	status := http.StatusAccepted
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, status, messagingclient.Sent{Message: typeid.OutboundMessageID(row.ID), State: row.State})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}

func (s *Service) sendEndpoint(w http.ResponseWriter, r *http.Request) {
	var in messagingclient.Send
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	row, created, err := s.send(r.Context(), in, false)
	var se huma.StatusError
	switch {
	case errors.As(err, &se):
		writeJSON(w, se.GetStatus(), se)
		return
	case err != nil:
		logError(r.Context(), "sending a message", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	status := http.StatusAccepted
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, status, messagingclient.Sent{Message: typeid.OutboundMessageID(row.ID), State: row.State})
}

func (s *Service) timelineEndpoint(w http.ResponseWriter, r *http.Request) {
	var in messagingclient.Timeline
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil ||
		in.Contact == nil && in.Record == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	p := store.MessagesForParams{RowLimit: min(limit, 200)}
	if in.Contact != nil {
		c := in.Contact.UUID()
		p.ContactID = &c
	}
	if in.Record != nil {
		p.RecordObject, p.RecordID = &in.Record.Object, &in.Record.ID
	}
	var rows []store.MessagingMessage
	ctx := r.Context()
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).MessagesFor(ctx, p)
		return err
	})
	if err != nil {
		logError(r.Context(), "reading a timeline", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out := messagingclient.Messages{Messages: make([]messagingclient.Summary, 0, len(rows))}
	for _, m := range rows {
		out.Messages = append(out.Messages, messagingclient.Summary{ID: typeid.OutboundMessageID(m.ID),
			Channel: m.Channel, Purpose: m.Purpose, To: m.ToAddress, Subject: m.EmailSubject, Body: m.Body,
			State: m.State, Reason: deref(m.Reason), CreatedAt: m.CreatedAt.UTC(), SentAt: utc(m.SentAt)})
	}
	writeJSON(w, http.StatusOK, out)
}
