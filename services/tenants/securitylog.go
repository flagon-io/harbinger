package tenants

import (
	"context"
	"uuid"
)

// SecurityLog is where tenants records what changes in a workspace, and to whom (docs/engineering/workspaces.md#the-security-log):
// the platform's security log (internal/securitylog), which cmd/harbinger hands the service (WithSecurityLog). An
// entry is written once the change is, and a failure to write one is the log's to report: the change stands.
type SecurityLog interface {
	// ForWorkspace records e in the workspace's log.
	ForWorkspace(ctx context.Context, workspace uuid.UUID, e LogEvent)
	// ForUser records e in the person's own log.
	ForUser(ctx context.Context, user uuid.UUID, e LogEvent)
}

// LogEvent is one entry: what happened, who did it, and the IDs of what it was done to, by name (member_id). Never an
// address or a name.
type LogEvent struct {
	Action   string
	User     uuid.UUID
	Subjects map[string]uuid.UUID
}

// The actions tenants records.
const (
	ActionInvitationCreated  = "workspace.invitation.created"
	ActionInvitationSent     = "workspace.invitation.sent"
	ActionInvitationRevoked  = "workspace.invitation.revoked"
	ActionInvitationAccepted = "workspace.invitation.accepted"
	ActionInvitationDeclined = "workspace.invitation.declined"
	ActionMemberRoleChanged  = "workspace.member.role_changed"
	ActionMemberRemoved      = "workspace.member.removed"
	ActionMemberLeft         = "workspace.member.left"
	ActionRenamed            = "workspace.renamed"
	ActionSlugChanged        = "workspace.slug_changed"
	ActionDeleted            = "workspace.deleted"
)

// WithSecurityLog returns the service recording to log.
func (s *Service) WithSecurityLog(log SecurityLog) *Service {
	s.log = log
	return s
}

// record writes e to the workspace's log and, given people, to each of theirs.
func (s *Service) record(ctx context.Context, workspace uuid.UUID, e LogEvent, people ...uuid.UUID) {
	if s.log == nil {
		return
	}
	if workspace != uuid.Nil() {
		s.log.ForWorkspace(ctx, workspace, e)
	}
	for _, p := range people {
		s.log.ForUser(ctx, p, e)
	}
}
