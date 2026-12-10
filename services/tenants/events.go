package tenants

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// EventNamespaces implements service.Producer: tenants' events are named in workspace, theirs alone.
func (s *Service) EventNamespaces() []string { return tenantsclient.EventNamespaces }

// EventLog implements service.Producer: tenants' log, of the types its client declares (tenantsclient.EventTypes).
func (s *Service) EventLog() *events.Log { return s.events }

// The events tenants records, each in the transaction of the change it describes, in the workspace's tenant, after
// the change's write: seeding an install's workspaces (seed.go) writes its rows directly and records none.

func (s *Service) workspaceEvent(ctx context.Context, tx pgx.Tx, t events.Type[tenantsclient.Workspace],
	w store.TenantsWorkspace) error {
	_, err := t.Record(ctx, tx, s.events, typeid.WorkspaceID(w.ID), tenantsclient.Workspace{
		Workspace: typeid.WorkspaceID(w.ID), Name: w.Name, Slug: w.Slug})
	return err
}

// workspaceDeleted records the workspace's deletion, in tx, its deleting transaction, and the purge each service
// holding workspaces' data owes it (WithPurgers).
func (s *Service) workspaceDeleted(ctx context.Context, tx pgx.Tx, workspace uuid.UUID, reason string) error {
	if _, err := tenantsclient.WorkspaceDeleted.Record(ctx, tx, s.events, typeid.WorkspaceID(workspace),
		tenantsclient.WorkspaceGone{Workspace: typeid.WorkspaceID(workspace), Reason: reason}); err != nil {
		return err
	}
	return store.New(tx).ExpectPurges(ctx, store.ExpectPurgesParams{WorkspaceID: workspace, Services: s.purgers})
}

// WithPurgers returns the service owed a purge of each deleted workspace by every one of these services: those
// holding workspaces' data, which purge it (internal/purge) and confirm.
func (s *Service) WithPurgers(services ...string) *Service {
	s.purgers = services
	return s
}

// confirmPurgeEndpoint records a service's purge of a deleted workspace: internal/purge's, through tenants' client.
func (s *Service) confirmPurgeEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.WorkspacePurge
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.Workspace.IsZero() || in.Service == "" || len(in.Service) > 64 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return store.New(tx).ConfirmPurge(ctx, store.ConfirmPurgeParams{WorkspaceID: in.Workspace.UUID(),
			Service: in.Service})
	})
	if err != nil {
		slog.ErrorContext(ctx, "confirming a purge", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) memberAdded(ctx context.Context, tx pgx.Tx, user uuid.UUID, role, via string) error {
	_, err := tenantsclient.WorkspaceMemberAdded.Record(ctx, tx, s.events, typeid.UserID(user),
		tenantsclient.MemberAdded{User: typeid.UserID(user), Role: role, Via: via})
	return err
}

func (s *Service) memberRoleChanged(ctx context.Context, tx pgx.Tx, user uuid.UUID, role, previous string) error {
	_, err := tenantsclient.WorkspaceMemberRoleChanged.Record(ctx, tx, s.events, typeid.UserID(user),
		tenantsclient.MemberRoleChanged{User: typeid.UserID(user), Role: role,
			PreviousRole: previous})
	return err
}

func (s *Service) memberRemoved(ctx context.Context, tx pgx.Tx, user uuid.UUID, role, reason string) error {
	_, err := tenantsclient.WorkspaceMemberRemoved.Record(ctx, tx, s.events, typeid.UserID(user),
		tenantsclient.MemberRemoved{User: typeid.UserID(user), Role: role,
			Reason: reason})
	return err
}
