// Package securitylog is the security log (docs/engineering/apps.md#the-security-log): what happened to a person's
// account, and what happened in a workspace, for the person and the workspace's owners to read (Reader). It's the
// platform's, in its own schema, the way the rate limiter's counts are: what it records comes from every service.
//
// A person's log is read and written as them (database.AsUser), a workspace's in its tenant (database.InTenant), each
// under row-level security, and neither is ever changed: it's append-only, an entry removed only once it's past 90
// days, by retention (ExpireUser, ExpireWorkspace), and a workspace's only while no legal hold keeps it. An entry holds who acted (a person, an app
// acting as one, a workspace's own access token, acting as the workspace, or an operator of the install), what they did,
// the IDs of what they did it to, the request's ID and a hash of the client's network: never an address, a token or
// personal data.
package securitylog

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Schema is the log's schema.
const Schema = "securitylog"

//go:embed migrations/*.sql
var migrations embed.FS

// Source is the log's migrations, applied by `harbinger migrate` beside the services'.
func Source() migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: Schema, FS: sub}
}

// The actions recorded so far.
const (
	AuthorizationCreated          = "oauth.authorization.created"
	AuthorizationExpanded         = "oauth.authorization.expanded"
	AuthorizationNarrowed         = "oauth.authorization.narrowed"
	AuthorizationRevoked          = "oauth.authorization.revoked"
	AuthorizationWorkspaceRemoved = "oauth.authorization.workspace_removed"
	RefreshTokenReused            = "oauth.refresh_token.reused"
	TokenRevoked                  = "oauth.token.revoked"

	InvitationCreated  = "workspace.invitation.created"
	InvitationSent     = "workspace.invitation.sent"
	InvitationRevoked  = "workspace.invitation.revoked"
	InvitationAccepted = "workspace.invitation.accepted"
	InvitationDeclined = "workspace.invitation.declined"
	MemberAdded        = "workspace.member.added"
	MemberRoleChanged  = "workspace.member.role_changed"
	OwnershipGranted   = "workspace.ownership.granted"
	MemberRemoved      = "workspace.member.removed"
	MemberLeft         = "workspace.member.left"
	WorkspaceRenamed   = "workspace.renamed"
	SlugChanged        = "workspace.slug_changed"
	WorkspaceDeleted   = "workspace.deleted"
	// TokenLifetimeChanged is a workspace's owner setting, changing or lifting its maximum token lifetime.
	TokenLifetimeChanged = "workspace.token_lifetime_changed"
	// PlanChanged is a workspace's plan moving, or where it stands: by an owner, or by the payment provider's word.
	PlanChanged = "workspace.plan_changed"
	// ComplimentaryGranted, ComplimentaryChanged and ComplimentaryRemoved are an installation's operator granting a
	// workspace capacity without payment, changing when it lapses, or taking it back: from the console, the operator as
	// the actor, or from the command line, with none. ComplimentaryLapsed is a grant reaching its end.
	ComplimentaryGranted = "workspace.complimentary_granted"
	ComplimentaryChanged = "workspace.complimentary_changed"
	ComplimentaryRemoved = "workspace.complimentary_removed"
	ComplimentaryLapsed  = "workspace.complimentary_lapsed"
	// PaymentMethodAdded and PaymentMethodRemoved are a workspace's payment method going on file, or coming off.
	PaymentMethodAdded   = "workspace.payment_method.added"
	PaymentMethodRemoved = "workspace.payment_method.removed"
	// DomainAdded, DomainVerified and DomainRemoved are a workspace's owner adding a domain, proving it by its DNS
	// record, and removing it.
	DomainAdded    = "workspace.domain.added"
	DomainVerified = "workspace.domain.verified"
	DomainRemoved  = "workspace.domain.removed"
	// DomainCheckFailed is a verified domain's record not found by a check, the first time in a row; DomainUnverified
	// is it no longer verified: gone for long enough, or taken by a workspace that proved it controls the domain while
	// its record was gone. Neither has an actor: the platform did it.
	DomainCheckFailed = "workspace.domain.check_failed"
	DomainUnverified  = "workspace.domain.unverified"
	// DomainJoiningEnabled and DomainJoiningDisabled are a workspace's owner letting people with a verified address at
	// one of its verified domains join it without an invitation, or no longer. MemberJoined is someone doing so: in the
	// workspace's log and theirs.
	DomainJoiningEnabled  = "workspace.domain.joining_enabled"
	DomainJoiningDisabled = "workspace.domain.joining_disabled"
	MemberJoined          = "workspace.member.joined"
	// The single sign-on actions are a workspace's connection to its identity provider: its settings saved (pending
	// ones too, on a required connection), an owner's test of them succeeding, the connection removed, single sign-on
	// required of every member or no longer, an owner's recovery codes made, and one of them used.
	SSOConnectionSaved        = "workspace.sso.connection_saved"
	SSOConnectionTested       = "workspace.sso.connection_tested"
	SSOConnectionRemoved      = "workspace.sso.connection_removed"
	SSORequired               = "workspace.sso.required"
	SSOUnrequired             = "workspace.sso.unrequired"
	SSORecoveryCodesGenerated = "workspace.sso.recovery_codes_generated"
	SSORecoveryCodeUsed       = "workspace.sso.recovery_code_used"
	// The directory sync actions: a token for it made or revoked by an owner, and someone its identity provider
	// provisioned becoming a member, or deprovisioned out of the workspace, by the directory's word alone.
	SCIMTokenCreated  = "workspace.scim.token_created"
	SCIMTokenRevoked  = "workspace.scim.token_revoked"
	SCIMMemberAdded   = "workspace.scim.member_added"
	SCIMMemberRemoved = "workspace.scim.member_removed"
	// The role actions are a workspace's own roles changing (docs/engineering/permissions.md#roles): one made, its
	// name, description or draft changed, its draft published (what its members may do changing with it), or deleted.
	RoleCreated   = "workspace.role.created"
	RoleUpdated   = "workspace.role.updated"
	RolePublished = "workspace.role.published"
	RoleDeleted   = "workspace.role.deleted"
	// The team actions are a workspace's teams changing: one made, renamed (its name or slug) or deleted, what it
	// grants, the team it's in, and who's in one, with what role.
	TeamCreated           = "workspace.team.created"
	TeamRenamed           = "workspace.team.renamed"
	TeamDeleted           = "workspace.team.deleted"
	TeamGrantsChanged     = "workspace.team.grants_changed"
	TeamParentChanged     = "workspace.team.parent_changed"
	TeamMemberAdded       = "workspace.team.member_added"
	TeamMemberRemoved     = "workspace.team.member_removed"
	TeamMemberRoleChanged = "workspace.team.member_role_changed"
	// WebhookCreated, WebhookUpdated and WebhookDeleted are a workspace's webhook added, changed or removed, and
	// WebhookSecretRotated its signing secret replaced.
	WebhookCreated       = "workspace.webhook.created"
	WebhookUpdated       = "workspace.webhook.updated"
	WebhookDeleted       = "workspace.webhook.deleted"
	WebhookSecretRotated = "workspace.webhook.secret_rotated"
	// The workflow actions are a workspace's workflows (services/workflows) made, changed, paused, resumed or
	// deleted: what acts on the workspace's records, and sends its data out, without anyone pressing a button.
	WorkflowCreated = "workspace.workflow.created"
	WorkflowUpdated = "workspace.workflow.updated"
	WorkflowPaused  = "workspace.workflow.paused"
	WorkflowResumed = "workspace.workflow.resumed"
	WorkflowDeleted = "workspace.workflow.deleted"
	// AssistantTurnedOn and AssistantTurnedOff are a workspace's owner turning the assistant on or off for its
	// members: off, nothing of the workspace is sent to a model provider.
	AssistantTurnedOn  = "workspace.assistant.turned_on"
	AssistantTurnedOff = "workspace.assistant.turned_off"
	// SetupPlanSaved is an owner or admin saving the workspace's setup plan from the form, and
	// SetupPlanSavedWithAssistant one confirming the plan the assistant proposed.
	SetupPlanSaved              = "workspace.setup_plan.saved"
	SetupPlanSavedWithAssistant = "workspace.setup_plan.saved_with_assistant"
	// LegalHoldPlaced and LegalHoldReleased are a workspace's owner placing a legal hold, which keeps what it covers
	// past its retention, or releasing one.
	LegalHoldPlaced   = "workspace.legal_hold.placed"
	LegalHoldReleased = "workspace.legal_hold.released"
	// AIModelChosen is an owner choosing the model the workspace's metered AI work runs on, or going back to its
	// plan's default; AIModelRetired is the chosen model retiring, so the plan's default applies, recorded by no one.
	AIModelChosen  = "workspace.ai_model.chosen"
	AIModelRetired = "workspace.ai_model.retired"
	// AssistantActionTaken is a change the assistant made for a member, on their confirmation, through one of the
	// API's operations (the entry's operation): beside whatever the operation records itself, which says it came
	// through the assistant too.
	AssistantActionTaken = "workspace.assistant.action_taken"
	// ConnectionConnected and ConnectionDisconnected are a connection to another system made (or made again) and
	// ended, through one of the connectors; ContactsImported is contacts imported over one.
	ConnectionConnected    = "workspace.connection.connected"
	ConnectionDisconnected = "workspace.connection.disconnected"
	ContactsImported       = "workspace.connection.contacts_imported"

	// SSOSignedIn is a person signing in through a workspace's single sign-on, and SSORefused one refused there once
	// the provider named them (an address not at the workspace's verified domains, or not proven): in their own log.
	SSOSignedIn = "account.sso.signed_in"
	SSORefused  = "account.sso.refused"
	// SSOAccountCreated is an account made on a workspace's identity provider's word: an address at its verified
	// domain open to joining, with no account, signing in through its single sign-on.
	SSOAccountCreated = "account.sso.created"
	// PasskeyAdded and PasskeyRemoved are a person adding a passkey or a security key to their account, or removing
	// one.
	PasskeyAdded   = "account.passkey.added"
	PasskeyRemoved = "account.passkey.removed"
	// OperatorGranted, OperatorRolesChanged and OperatorRevoked are someone being made an install's operator, their
	// roles changing, or their no longer being one: in their own log.
	OperatorGranted      = "operator.granted"
	OperatorRolesChanged = "operator.roles_changed"
	OperatorRevoked      = "operator.revoked"
	// SessionsRevoked, AccountLocked and AccountUnlocked are an operator ending a person's sessions, one or every one
	// (the session_id subject says which), locking their account so nothing signs in to it, or unlocking it: in their
	// own log, the operator as the actor.
	SessionsRevoked = "account.sessions_revoked"
	AccountLocked   = "account.locked"
	AccountUnlocked = "account.unlocked"
	// AccountExported is a person downloading everything their account holds.
	AccountExported = "account.exported"
	// AccountDeleted is a person deleting their account. Their log outlives it, holding no personal data, and no one
	// can read it any more.
	AccountDeleted = "account.deleted"

	// What happens to a registered app, in its owner's log: the person's, or the workspace's that owns it.
	AppRegistered          = "app.registered"
	AppVersionPublished    = "app.version.published"
	AppDeleted             = "app.deleted"
	AppClientSecretCreated = "app.client_secret.created"
	AppClientSecretRevoked = "app.client_secret.revoked"

	// What happens to an app installed on a workspace, in the workspace's log.
	InstallationCreated          = "installation.created"
	InstallationRequested        = "installation.requested"
	InstallationRequestDeclined  = "installation.request_declined"
	InstallationUpgradeRequested = "installation.upgrade_requested"
	InstallationUpgraded         = "installation.upgraded"
	InstallationSuspended        = "installation.suspended"
	InstallationResumed          = "installation.resumed"
	InstallationRemoved          = "installation.removed"
	// InstallationToolCalled is a call to a tool an installed app adds: what the workspace's data left for, to the
	// app's servers, and who asked, written before it's sent.
	InstallationToolCalled = "installation.tool_called"
	// WorkspaceTokenCreated and WorkspaceTokenRevoked are a workspace access token being made, or revoked.
	WorkspaceTokenCreated = "workspace.access_token.created"
	WorkspaceTokenRevoked = "workspace.access_token.revoked"
	// ExportRequested and ExportDownloaded are an owner asking for an export of everything a workspace holds, and
	// its archive being downloaded: each time, by whom.
	ExportRequested  = "workspace.export.requested"
	ExportDownloaded = "workspace.export.downloaded"
	// ImportApplied and ImportUndone are an owner applying an import to the workspace, after its dry run, and undoing
	// one. Each change it makes is written too, as the same change made by hand is.
	ImportApplied = "workspace.import.applied"
	ImportUndone  = "workspace.import.undone"
)

// Event is one entry: an action, who did it, and the IDs of what it was done to, by name (authorization_id).
type Event struct {
	Action string
	// User and App are who acted: a person, an app acting as one, or both. Zero for none.
	User, App uuid.UUID
	// WorkspaceAccessToken is who acted when no person did: a workspace's own access token, acting as the workspace
	// itself. Zero for none.
	WorkspaceAccessToken uuid.UUID
	// Operator is who acted when an operator of the install did, by their operator session: their account, apart from
	// User, since they act as the install, never as a member. Zero for none.
	Operator uuid.UUID
	// Workflow, WorkflowRun and WorkflowOwner are who acted when a workflow did: the workflow, its run, and the member
	// who owns it, who didn't act themselves, so isn't User. Zero for none.
	Workflow, WorkflowRun, WorkflowOwner uuid.UUID
	// Via is what the person acted through: auth.ViaAssistant for the assistant, empty for anything else. By sets it
	// from the principal, so whatever an operation records of an action the assistant took says so.
	Via auth.Via
	// Operation is the API operation the action was, by its ID, where the entry records a call of one; empty for none.
	Operation string
	Subjects  map[string]uuid.UUID
	// Details is what else says what changed, by name: an upgrade's versions and the scopes it added. Never personal
	// data, a token or an address. Nil for nothing more.
	Details map[string]any
}

// By returns e with who acted from p: the person, for a workflow acting the workflow, its run and its owner, for an
// installation token its app, for any other principal with no user the workspace access token it is, and for an
// operator session the operator.
func (e Event) By(p auth.Principal) Event {
	e.Via = p.Via
	switch {
	case p.Kind == credential.OperatorSession:
		e.Operator = p.User
	case p.AsWorkflow():
		e.Workflow, e.WorkflowRun, e.WorkflowOwner = p.Workflow.ID, p.Workflow.Run, p.Workflow.Owner
	case p.AsInstallation():
		e.App = p.App
	case p.AsWorkspace():
		e.User = p.User
		e.WorkspaceAccessToken = p.CredentialID
	default:
		e.User = p.User
	}
	return e
}

// ForUser records e in user's log, in its own transaction as them.
func ForUser(ctx context.Context, db database.Beginner, user uuid.UUID, e Event) error {
	return database.AsUser(ctx, db, user, func(tx pgx.Tx) error {
		return insert(ctx, tx, "securitylog.user_events", e)
	})
}

// ForWorkspace records e in the workspace's log, in its own transaction in its tenant.
func ForWorkspace(ctx context.Context, db database.Beginner, workspace uuid.UUID, e Event) error {
	return database.InTenant(ctx, db, workspace, func(tx pgx.Tx) error {
		return insert(ctx, tx, "securitylog.workspace_events", e)
	})
}

// ExpireUser removes up to limit of user's entries made before cutoff, oldest first, in its own transaction as them,
// saying how many: what retention's sweep of a person's log removes with (internal/retention). The table's policy
// refuses any younger than 90 days, whatever cutoff says.
func ExpireUser(ctx context.Context, db database.Beginner, user uuid.UUID, cutoff time.Time, limit int) (int, error) {
	var n int
	err := database.AsUser(ctx, db, user, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM securitylog.user_events WHERE id IN (
			SELECT e.id FROM securitylog.user_events e WHERE e.user_id = $1 AND e.id < $2 AND e.created_at < $3
			ORDER BY e.id LIMIT $4)`, user, retention.Before(cutoff), cutoff, limit)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}

// ExpireWorkspace removes up to limit of the workspace's entries made before cutoff, oldest first, in its own
// transaction in its tenant, saying how many: what retention's sweep of a workspace's log removes with, once it has
// asked for the workspace's legal holds (internal/retention). The table's policy refuses any younger than 90 days,
// whatever cutoff says.
func ExpireWorkspace(ctx context.Context, db database.Beginner, workspace uuid.UUID, cutoff time.Time,
	limit int) (int, error) {
	var n int
	err := database.InTenant(ctx, db, workspace, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM securitylog.workspace_events WHERE (tenant_id, id) IN (
			SELECT e.tenant_id, e.id FROM securitylog.workspace_events e WHERE e.id < $1 AND e.created_at < $2
			ORDER BY e.id LIMIT $3)`, retention.Before(cutoff), cutoff, limit)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}

func insert(ctx context.Context, tx pgx.Tx, table string, e Event) error {
	raw, err := subjectsJSON(e.Subjects)
	if err != nil {
		return err
	}
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	rawDetails, err := json.Marshal(details)
	if err != nil {
		return err
	}
	network := clientNetwork(ctx)
	// Whatever an action the assistant took records says so, however its operation names who acted: the request's
	// principal carries it (auth.ViaAssistant).
	p, ok := auth.PrincipalFrom(ctx)
	if ok && e.Via == "" {
		e.Via = p.Via
	}
	// And whatever a workflow did records the workflow, whoever its operation says acted: never its owner as if they
	// had, nor the workspace's token.
	if ok && p.AsWorkflow() && e.Workflow == uuid.Nil() {
		e.User, e.WorkspaceAccessToken = uuid.Nil(), uuid.Nil()
		e.Workflow, e.WorkflowRun, e.WorkflowOwner = p.Workflow.ID, p.Workflow.Run, p.Workflow.Owner
	}
	_, err = tx.Exec(ctx, `INSERT INTO `+table+` (action, actor_user_id, actor_app_id,
		actor_workspace_access_token_id, actor_operator_id, actor_workflow_id, actor_workflow_run_id,
		actor_workflow_owner_id, via, operation, subjects, details, request_id, client_network)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		e.Action, nilIfZero(e.User), nilIfZero(e.App), nilIfZero(e.WorkspaceAccessToken), nilIfZero(e.Operator),
		nilIfZero(e.Workflow), nilIfZero(e.WorkflowRun), nilIfZero(e.WorkflowOwner),
		string(e.Via), e.Operation, raw, rawDetails, server.RequestID(ctx), network)
	return err
}

// subjectsJSON is subjects as an entry stores them, each by its name, refusing a name without an ID prefix.
func subjectsJSON(in map[string]uuid.UUID) ([]byte, error) {
	subjects := map[string]string{}
	for name, id := range in {
		if _, ok := subjectPrefixes[name]; !ok {
			return nil, fmt.Errorf("securitylog: subject %s has no ID prefix (subjectPrefixes)", name)
		}
		subjects[name] = id.String()
	}
	return json.Marshal(subjects)
}

// clientNetwork is a hash of the request's client's network, or nil for none: never the address.
func clientNetwork(ctx context.Context) []byte {
	if addr, ok := auth.ClientIPFrom(ctx); ok {
		sum := sha256.Sum256([]byte(auth.ClientNetwork(addr)))
		return sum[:]
	}
	return nil
}

// subjectPrefixes is the prefix of each subject's ID (package typeid), by the subject's name: how an entry names what
// it was done to outside the log, the stored UUID written as its type's ID. A subject without one isn't recorded.
var subjectPrefixes = map[string]string{
	"access_token_id":         typeid.WorkspaceAccessTokenID{}.Prefix(),
	"app_id":                  typeid.AppID{}.Prefix(),
	"app_version_id":          typeid.AppVersionID{}.Prefix(),
	"authorization_id":        typeid.AuthorizationID{}.Prefix(),
	"client_id":               typeid.ClientID{}.Prefix(),
	"client_secret_id":        typeid.ClientSecretID{}.Prefix(),
	"complimentary_grant_id":  typeid.ComplimentaryGrantID{}.Prefix(),
	"connection_id":           typeid.SSOConnectionID{}.Prefix(),
	"scim_token_id":           typeid.SCIMTokenID{}.Prefix(),
	"scim_user_id":            typeid.SCIMUserID{}.Prefix(),
	"domain_id":               typeid.DomainID{}.Prefix(),
	"export_id":               typeid.ExportID{}.Prefix(),
	"import_id":               typeid.ImportID{}.Prefix(),
	"installation_id":         typeid.InstallationID{}.Prefix(),
	"installation_request_id": typeid.InstallationRequestID{}.Prefix(),
	"previous_app_version_id": typeid.AppVersionID{}.Prefix(),
	"required_by_app_id":      typeid.AppID{}.Prefix(),
	"legal_hold_id":           typeid.LegalHoldID{}.Prefix(),
	"invitation_id":           typeid.InvitationID{}.Prefix(),
	"member_id":               typeid.UserID{}.Prefix(),
	"passkey_id":              typeid.PasskeyID{}.Prefix(),
	"session_id":              typeid.SessionID{}.Prefix(),
	"user_id":                 typeid.UserID{}.Prefix(),
	"team_id":                 typeid.TeamID{}.Prefix(),
	"role_id":                 typeid.RoleID{}.Prefix(),
	"token_family_id":         typeid.TokenFamilyID{}.Prefix(),
	"webhook_id":              typeid.WebhookID{}.Prefix(),
	"workflow_id":             typeid.WorkflowID{}.Prefix(),
	"workspace_id":            typeid.WorkspaceID{}.Prefix(),
}

// SubjectID is the ID of the subject named name, as it's stored (a UUID's text), written as its type's ID: "" for a
// value that isn't a UUID or a name without a prefix, which insert never records.
func SubjectID(name, stored string) string {
	prefix, ok := subjectPrefixes[name]
	id, err := uuid.Parse(stored)
	if !ok || err != nil {
		return ""
	}
	return typeid.Encode(prefix, id)
}

// SubjectIDs is each of an entry's subjects, as SubjectID writes it.
func SubjectIDs(stored map[string]string) map[string]string {
	out := make(map[string]string, len(stored))
	for name, id := range stored {
		if s := SubjectID(name, id); s != "" {
			out[name] = s
		}
	}
	return out
}

func nilIfZero(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil() {
		return nil
	}
	return &id
}
