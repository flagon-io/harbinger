package securitylog

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// UserEntry is one entry of a person's log, as their export shows it: never the hash of the client's network, which
// means nothing to them.
type UserEntry struct {
	ID          uuid.UUID         `json:"id"`
	Action      string            `json:"action"`
	ActorUserID *uuid.UUID        `json:"actor_user_id"`
	ActorAppID  *uuid.UUID        `json:"actor_app_id"`
	ActorVia    string            `json:"actor_via"`
	Operation   string            `json:"operation"`
	Subjects    map[string]string `json:"subjects"`
	RequestID   string            `json:"request_id"`
	CreatedAt   time.Time         `json:"created_at"`
}

// UserExport is every entry of user's log, the oldest first, read as them: what their account's export holds.
func UserExport(ctx context.Context, db database.Beginner, user uuid.UUID) ([]UserEntry, error) {
	out := []UserEntry{}
	err := database.AsUser(ctx, db, user, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, action, actor_user_id, actor_app_id, via, operation, subjects, request_id,
			created_at FROM securitylog.user_events WHERE user_id = $1 ORDER BY id`, user)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (UserEntry, error) {
			var e UserEntry
			err := row.Scan(&e.ID, &e.Action, &e.ActorUserID, &e.ActorAppID, &e.ActorVia, &e.Operation, &e.Subjects,
				&e.RequestID, &e.CreatedAt)
			e.CreatedAt = e.CreatedAt.UTC()
			return e, err
		})
		return err
	})
	return out, err
}

// WorkspaceEntry is one entry of a workspace's log, as its export holds it: never the hash of the client's network.
type WorkspaceEntry struct {
	ID                 typeid.SecurityEventID         `json:"id"`
	Action             string                         `json:"action"`
	ActorUserID        *typeid.UserID                 `json:"actor_user_id"`
	ActorAppID         *typeid.AppID                  `json:"actor_app_id"`
	ActorAccessTokenID *typeid.WorkspaceAccessTokenID `json:"actor_access_token_id"`
	ActorWorkflowID    *typeid.WorkflowID             `json:"actor_workflow_id"`
	ActorWorkflowRunID *typeid.WorkflowRunID          `json:"actor_workflow_run_id"`
	ActorWorkflowOwner *typeid.UserID                 `json:"actor_workflow_owner_id"`
	ActorVia           string                         `json:"actor_via"`
	Operation          string                         `json:"operation"`
	Subjects           map[string]string              `json:"subjects"`
	Details            map[string]any                 `json:"details"`
	RequestID          string                         `json:"request_id"`
	CreatedAt          time.Time                      `json:"created_at"`
}

// WorkspaceExport is the workspace's log as a kind of its export (internal/export), the oldest entry first, read a
// page at a time in its tenant: the platform's own part, read through db wherever the export is built. Where a
// service has a database of its own, the entries it wrote are in that database, and not here, until the log is read
// whole from the event spine (docs/engineering/architecture.md#what-still-couples-them).
func WorkspaceExport(db database.Beginner) export.Kind {
	return export.Kind{Name: "security_log", Description: "One entry of the workspace's " +
		"security log: who did what, to what, and when.", Columns: []string{"id", "action", "actor_user_id",
		"actor_app_id", "actor_access_token_id", "actor_workflow_id", "actor_workflow_run_id",
		"actor_workflow_owner_id", "actor_via", "operation", "subjects", "details", "request_id", "created_at"},
		Import: export.ImportInfo{Note: "A security log is the record of what happened in its own workspace: " +
			"it isn't imported, and the import is recorded in this one's."},
		Read: func(ctx context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string, error) {
			var after *uuid.UUID
			var key uuid.UUID
			if ok, err := export.After(cursor, &key); err != nil {
				return nil, "", err
			} else if ok {
				after = &key
			}
			var out []WorkspaceEntry
			err := database.InTenant(ctx, db, workspace, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, `SELECT id, action, actor_user_id, actor_app_id,
						actor_workspace_access_token_id, actor_workflow_id, actor_workflow_run_id, actor_workflow_owner_id,
						via, operation, subjects, details, request_id, created_at
					FROM securitylog.workspace_events
					WHERE tenant_id = current_setting('app.tenant_id')::uuid AND ($1::uuid IS NULL OR id > $1)
					ORDER BY id LIMIT $2`, after, limit)
				if err != nil {
					return err
				}
				out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (WorkspaceEntry, error) {
					var (
						id, user, app, token *uuid.UUID
						workflow, run, owner *uuid.UUID
						subjects             map[string]string
						e                    WorkspaceEntry
					)
					err := row.Scan(&id, &e.Action, &user, &app, &token, &workflow, &run, &owner, &e.ActorVia,
						&e.Operation, &subjects, &e.Details, &e.RequestID, &e.CreatedAt)
					e.ActorWorkflowID = (*typeid.WorkflowID)(workflow)
					e.ActorWorkflowRunID = (*typeid.WorkflowRunID)(run)
					e.ActorWorkflowOwner = (*typeid.UserID)(owner)
					if err != nil {
						return e, err
					}
					e.ID, e.Subjects, e.CreatedAt = typeid.SecurityEventID(*id), SubjectIDs(subjects), e.CreatedAt.UTC()
					if user != nil {
						v := typeid.UserID(*user)
						e.ActorUserID = &v
					}
					if app != nil {
						v := typeid.AppID(*app)
						e.ActorAppID = &v
					}
					if token != nil {
						v := typeid.WorkspaceAccessTokenID(*token)
						e.ActorAccessTokenID = &v
					}
					return e, nil
				})
				return err
			})
			if err != nil {
				return nil, "", err
			}
			page, next := export.Rows(out, limit, func(e WorkspaceEntry) any { return e.ID.UUID() })
			return page, next, nil
		}}
}
