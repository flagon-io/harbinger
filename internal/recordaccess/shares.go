package recordaccess

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Sharing (docs/engineering/permissions.md#the-record-level): a protected object's record shared with a member or a
// team, to read or to edit, beyond what their reach gives them. Its owning service registers the operations beside the
// record's own path (Operations), each handler calling its Shares: listing needs the record readable; sharing and
// taking a share back need <object>:share, which the edge asks, and edit's reach on the record, which Postgres
// answers. A share never gives delete.

// Share is a record shared with a member or a team, as the API shows it.
type Share struct {
	ID        typeid.ShareID `json:"id" doc:"The share's ID."`
	UserID    *typeid.UserID `json:"user_id" nullable:"true" doc:"The member it's shared with, or null: it's shared with a team."`
	TeamID    *typeid.TeamID `json:"team_id" nullable:"true" doc:"The team it's shared with, its members and those of every team in it, or null: it's shared with a member."`
	Access    string         `json:"access" enum:"read,edit" doc:"What they may do with it: read it, or read and edit it." example:"read"`
	CreatedAt time.Time      `json:"created_at" doc:"When it was shared, in UTC." example:"2026-12-15T09:30:00Z"`
}

// NewShare is a share to make: with a member or a team, one of them.
type NewShare struct {
	UserID *typeid.UserID `json:"user_id,omitempty" required:"false" doc:"The member to share it with. Not with team_id."`
	TeamID *typeid.TeamID `json:"team_id,omitempty" required:"false" doc:"The team to share it with: its members, and those of every team in it. Not with user_id."`
	Access string         `json:"access" enum:"read,edit" doc:"What they may do with it: read it, or read and edit it." example:"read"`
}

// Shares is one protected object's shares, in its owning service's schema.
type Shares struct {
	pool   database.Beginner
	object string
	table  string
	shares string
}

// For is the shares of a protected object (access.ProtectRecords), kept in its table's schema: it panics, so the
// process doesn't start, for an object without the record level.
func For(pool database.Beginner, object string) *Shares {
	for _, p := range access.ProtectedObjects() {
		if p.Object == object {
			schema, table, _ := strings.Cut(p.Table, ".")
			return &Shares{pool: pool, object: object, table: pgx.Identifier{schema, table}.Sanitize(),
				shares: pgx.Identifier{schema, "record_shares"}.Sanitize()}
		}
	}
	panic(fmt.Sprintf("recordaccess: %s doesn't have the record level", object))
}

// Operations are a protected object's share operations, beside base, its record's path
// ("/workspaces/{workspaceId}/notes/{noteId}"): list, create and delete, for its owning service to register with its
// handlers, each calling the Shares. noun names a record in what they say ("note").
func (s *Shares) Operations(noun, base string, tags []string, read, write []map[string][]string) (list, create,
	remove huma.Operation) {
	list = huma.Operation{
		OperationID: "list-" + noun + "-shares", Method: http.MethodGet, Path: base + "/shares", Tags: tags,
		Security: read,
		Summary:  "List who a " + noun + " is shared with",
		Description: "The members and teams the " + noun + " is shared with beyond what their reach gives them, " +
			"oldest first, each to read it or to edit it. For anyone who may read the " + noun + ". A page at a time: " +
			"`limit` of them (25 unless it says, 100 at most), and, when there are more, the next page's URL in " +
			"`Link` (rel=\"next\").",
		Extensions: httpapi.Permission(s.object+":"+string(access.Read), httpapi.Tool()),
	}
	create = huma.Operation{
		OperationID: "create-" + noun + "-share", Method: http.MethodPost, Path: base + "/shares", Tags: tags,
		Security: write, DefaultStatus: http.StatusCreated,
		Summary: "Share a " + noun,
		Description: "Shares the " + noun + " with a member (`user_id`) or a team (`team_id`, its members and those " +
			"of every team in it), to `read` it or to `edit` it, beyond what their reach gives them. Sharing it again " +
			"with the same member or team changes what they may do. For anyone who may share " + noun + "s and edit " +
			"this one: 403 otherwise. A share never lets anyone delete it. `Location` is the share's path. Send an " +
			"`Idempotency-Key` to retry safely.",
		Extensions: httpapi.Permission(s.object+":"+string(access.Share), httpapi.NotTool("changes who may "+
			"reach a record: a person decides it")),
	}
	remove = huma.Operation{
		OperationID: "delete-" + noun + "-share", Method: http.MethodDelete, Path: base + "/shares/{shareId}",
		Tags: tags, Security: write, DefaultStatus: http.StatusNoContent,
		Summary: "Stop sharing a " + noun,
		Description: "Takes a share back: the member or team keeps only what their reach gives them. For anyone " +
			"who may share " + noun + "s and edit this one: 403 otherwise.",
		Extensions: httpapi.Permission(s.object+":"+string(access.Share), httpapi.NotTool("changes who may "+
			"reach a record: a person decides it")),
	}
	return list, create, remove
}

var (
	errNoShare   = huma.Error404NotFound("There's no such share.")
	errNotEdited = huma.Error403Forbidden("Only someone who may edit it changes who it's shared with.")
)

// errNoRecord is a record the caller can't read: there's no such record, as far as they know.
func errNoRecord(noun string) error { return huma.Error404NotFound("There's no such " + noun + ".") }

// shareKey is where a page of shares starts after: the last one's ID, a UUIDv7, so in the order they were made.
type shareKey struct {
	ID uuid.UUID `json:"i"`
}

// List is a page of who the record with this ID is shared with, for a caller who may read it: errNoRecord otherwise.
func (s *Shares) List(ctx context.Context, workspace, record uuid.UUID, noun string, p httpapi.Page) ([]Share,
	string, error) {
	var after *uuid.UUID
	var key shareKey
	if ok, err := p.After(ctx, &key); err != nil {
		return nil, "", err
	} else if ok {
		after = &key.ID
	}
	var out []Share
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		if err := s.readable(ctx, tx, record, noun); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, user_id, team_id, access, created_at FROM `+s.shares+`
			WHERE object = $1 AND record_id = $2 AND ($3::uuid IS NULL OR id > $3)
			ORDER BY id LIMIT $4`, s.object, record, after, p.Fetch())
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, scanShare)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	out, link, err := httpapi.Paginate(ctx, p, out, func(sh Share) any { return shareKey{ID: sh.ID.UUID()} })
	if out == nil {
		out = []Share{}
	}
	return out, link, err
}

// Create shares the record with this ID as in says, by the member by, for a caller who may edit it: errNotEdited
// otherwise, and errNoRecord for one they can't read. Sharing with the same member or team again changes the access.
func (s *Shares) Create(ctx context.Context, workspace, record, by uuid.UUID, noun string, in NewShare) (Share, error) {
	if (in.UserID == nil) == (in.TeamID == nil) {
		return Share{}, huma.Error422UnprocessableEntity("Share it with a member (user_id) or a team (team_id): "+
			"one of them.", &huma.ErrorDetail{Location: "body.user_id", Message: "or team_id, one of them"})
	}
	var user, team *uuid.UUID
	if in.UserID != nil {
		u := in.UserID.UUID()
		user = &u
	} else {
		t := in.TeamID.UUID()
		team = &t
	}
	var actor *uuid.UUID
	if by != uuid.Nil() {
		actor = &by
	}
	var out Share
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		if err := s.editable(ctx, tx, record, noun); err != nil {
			return err
		}
		row, err := tx.Query(ctx, `INSERT INTO `+s.shares+` (object, record_id, user_id, team_id, access, created_by)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (tenant_id, object, record_id, coalesce(user_id, team_id))
			DO UPDATE SET access = excluded.access
			RETURNING id, user_id, team_id, access, created_at`, s.object, record, user, team, in.Access, actor)
		if err != nil {
			return err
		}
		out, err = pgx.CollectExactlyOneRow(row, scanShare)
		return err
	})
	return out, err
}

// Delete takes back the share with this ID of the record with this ID, for a caller who may edit it.
func (s *Shares) Delete(ctx context.Context, workspace, record, share uuid.UUID, noun string) error {
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		if err := s.editable(ctx, tx, record, noun); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM `+s.shares+` WHERE object = $1 AND record_id = $2 AND id = $3`,
			s.object, record, share)
		if err == nil && tag.RowsAffected() == 0 {
			return errNoShare
		}
		return err
	})
}

// readable is nil when the caller may read the record with this ID: the record level answers, as for any query.
func (s *Shares) readable(ctx context.Context, tx pgx.Tx, record uuid.UUID, noun string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+s.table+` WHERE id = $1)`, record).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errNoRecord(noun)
	}
	return nil
}

// editable is nil when the caller may edit the record with this ID: locking it for an update asks the record level
// for edit's reach. One they can read but not edit is errNotEdited.
func (s *Shares) editable(ctx context.Context, tx pgx.Tx, record uuid.UUID, noun string) error {
	if err := s.readable(ctx, tx, record, noun); err != nil {
		return err
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM `+s.table+` WHERE id = $1 FOR UPDATE`, record).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotEdited
	}
	return err
}

func scanShare(row pgx.CollectableRow) (Share, error) {
	var sh Share
	var id uuid.UUID
	var user, team *uuid.UUID
	if err := row.Scan(&id, &user, &team, &sh.Access, &sh.CreatedAt); err != nil {
		return sh, err
	}
	sh.ID, sh.CreatedAt = typeid.ShareID(id), sh.CreatedAt.UTC()
	if user != nil {
		u := typeid.UserID(*user)
		sh.UserID = &u
	}
	if team != nil {
		t := typeid.TeamID(*team)
		sh.TeamID = &t
	}
	return sh, nil
}
