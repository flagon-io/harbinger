package securitylog

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
)

// UserEntry is one entry of a person's log, as their export shows it: never the hash of the client's network, which
// means nothing to them.
type UserEntry struct {
	ID          uuid.UUID         `json:"id"`
	Action      string            `json:"action"`
	ActorUserID *uuid.UUID        `json:"actor_user_id"`
	ActorAppID  *uuid.UUID        `json:"actor_app_id"`
	Subjects    map[string]string `json:"subjects"`
	RequestID   string            `json:"request_id"`
	CreatedAt   time.Time         `json:"created_at"`
}

// UserExport is every entry of user's log, the oldest first, read as them: what their account's export holds.
func UserExport(ctx context.Context, db database.Beginner, user uuid.UUID) ([]UserEntry, error) {
	out := []UserEntry{}
	err := database.AsUser(ctx, db, user, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, action, actor_user_id, actor_app_id, subjects, request_id, created_at
			FROM securitylog.user_events WHERE user_id = $1 ORDER BY id`, user)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (UserEntry, error) {
			var e UserEntry
			err := row.Scan(&e.ID, &e.Action, &e.ActorUserID, &e.ActorAppID, &e.Subjects, &e.RequestID, &e.CreatedAt)
			e.CreatedAt = e.CreatedAt.UTC()
			return e, err
		})
		return err
	})
	if out == nil {
		out = []UserEntry{}
	}
	return out, err
}
