package connectors

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// The changes feed (docs/engineering/connectors.md#the-changes-feed): every record apps sync carries changed_xid, the
// transaction that last changed it, and a feed lists what changed after a cursor in that order, tombstones included.
// It reads only up to the oldest transaction still running (pg_snapshot_xmin), so one that began earlier and commits
// later is listed on a later read rather than skipped. A cursor is the last change listed: its transaction and its ID.

// FeedInput is a changes feed's query.
type FeedInput struct {
	Cursor string `query:"cursor" maxLength:"200" doc:"Where to read from: as the last page's Link header names it; empty to start from the beginning." example:"MTIzNDU2OjAxOTNjN2Ex"`
	Limit  int    `query:"limit" minimum:"1" maximum:"500" default:"100" doc:"How many to list at most." example:"100"`
}

// feedCursor is a cursor read: the transaction and the ID of the last change listed.
type feedCursor struct {
	xid int64
	id  uuid.UUID
}

func (c feedCursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.xid, 10) + ":" + c.id.String()))
}

var errBadCursor = httpapi.NewError(http.StatusUnprocessableEntity, "That cursor isn't one this feed gave: start "+
	"again without one.")

func readCursor(s string) (feedCursor, error) {
	if s == "" {
		return feedCursor{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return feedCursor{}, errBadCursor
	}
	x, id, ok := strings.Cut(string(raw), ":")
	if !ok {
		return feedCursor{}, errBadCursor
	}
	xid, err := strconv.ParseInt(x, 10, 64)
	if err != nil || xid < 0 {
		return feedCursor{}, errBadCursor
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return feedCursor{}, errBadCursor
	}
	return feedCursor{xid: xid, id: u}, nil
}

// connectionChangesOutput is a page of the connections feed.
type connectionChangesOutput struct {
	Link string       `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": this feed from after the last change here. Keep it and ask again later; an empty page means caught up."`
	Body []Connection `nullable:"false" doc:"What changed, oldest change first, each at its current version; a tombstone has deleted_at set."`
}

type connectionChangesInput struct {
	httpapi.InWorkspace
	FeedInput
}

func (s *Service) connectionChanges(ctx context.Context, in *connectionChangesInput) (*connectionChangesOutput, error) {
	m, user, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	cur, err := readCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	mine, workspace, _ := listing(ctx, user, "")
	params := store.ConnectionChangesParams{AfterXid: strconv.FormatInt(cur.xid, 10), AfterID: cur.id,
		Mine: mine, Workspace: workspace, RowLimit: int32(in.Limit) + 1} //nolint:gosec // at most 500
	var rows []store.ConnectionChangesRow
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.ConnectionChanges(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &connectionChangesOutput{}
	next := in.Cursor
	out.Body = []Connection{}
	if len(rows) > in.Limit {
		rows = rows[:in.Limit]
	}
	for _, r := range rows {
		out.Body = append(out.Body, toConnection(conn{ID: r.ID, Connector: r.Connector,
			UserID: r.UserID, ConnectedBy: r.ConnectedBy, AccountID: r.AccountID, AccountEmail: r.AccountEmail,
			Scopes: r.Scopes, Status: r.Status, AccessTokenExpiresAt: r.AccessTokenExpiresAt,
			LastSuccessAt: r.LastSuccessAt, LastSyncedAt: r.LastSyncedAt, LastError: r.LastError,
			LastErrorAt: r.LastErrorAt, LastTest: r.LastTest, LastTestedAt: r.LastTestedAt, Version: r.Version,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, DeletedAt: r.DeletedAt}))
		next = feedCursor{xid: r.Changed, id: r.ID}.String()
	}
	out.Link = httpapi.CursorLink(ctx, next)
	return out, nil
}
