package tenants

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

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

func (s *Service) memberAdded(ctx context.Context, tx pgx.Tx, user uuid.UUID, role, via string) error {
	_, err := tenantsclient.WorkspaceMemberAdded.Record(ctx, tx, s.events, typeid.UserID(user),
		tenantsclient.MemberAdded{Member: tenantsclient.Member{User: typeid.UserID(user), Role: role}, Via: via})
	return err
}

func (s *Service) memberRoleChanged(ctx context.Context, tx pgx.Tx, user uuid.UUID, role, previous string) error {
	_, err := tenantsclient.WorkspaceMemberRoleChanged.Record(ctx, tx, s.events, typeid.UserID(user),
		tenantsclient.MemberRoleChanged{Member: tenantsclient.Member{User: typeid.UserID(user), Role: role},
			PreviousRole: previous})
	return err
}

func (s *Service) memberRemoved(ctx context.Context, tx pgx.Tx, user uuid.UUID, role, reason string) error {
	_, err := tenantsclient.WorkspaceMemberRemoved.Record(ctx, tx, s.events, typeid.UserID(user),
		tenantsclient.MemberRemoved{Member: tenantsclient.Member{User: typeid.UserID(user), Role: role},
			Reason: reason})
	return err
}
