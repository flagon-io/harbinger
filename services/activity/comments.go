package activity

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/typeid"
	activityclient "github.com/flagon-io/harbinger/services/activity/client"
	"github.com/flagon-io/harbinger/services/activity/internal/store"
)

// MaxBody is the longest a comment may be, in characters; the table's comments_body_check holds it too.
const MaxBody = 20000

// Comment is a comment as the API shows it: its latest revision.
type Comment struct {
	ID        typeid.CommentID  `json:"id" doc:"The comment's ID."`
	Record    recordref.Named   `json:"record" doc:"The record it's on."`
	ThreadID  *typeid.CommentID `json:"thread_id" nullable:"true" doc:"The thread's first comment, for a reply; null for the first of a thread."`
	AuthorID  *typeid.UserID    `json:"author_id" nullable:"true" doc:"Who wrote it, or null for a workspace's own token."`
	Body      string            `json:"body" doc:"What it says, in CommonMark, mentions as links to mention:user_… or mention:team_…; empty once deleted." example:"[@Avery Stone](mention:user_01kc5d0ksweqhgkcb9mqsmyq4v) the dog is friendly but stays inside."`
	Mentions  []MentionOut      `json:"mentions" nullable:"false" doc:"The members and teams it mentions, in the order they appear."`
	Revision  int32             `json:"revision" doc:"Its revision: 1 as written, one more with each edit." example:"1"`
	EditedAt  *time.Time        `json:"edited_at" nullable:"true" doc:"When it was last edited, in UTC, or null." example:"2026-12-10T10:00:00Z"`
	DeletedAt *time.Time        `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC, or null." example:"2026-12-10T11:00:00Z"`
	Version   int32             `json:"version" doc:"How many times it's been written: send it in If-Match." example:"1"`
	CreatedAt time.Time         `json:"created_at" doc:"When it was written, in UTC." example:"2026-12-10T09:30:00Z"`
}

// MentionOut is someone a comment mentions.
type MentionOut struct {
	Kind string `json:"kind" enum:"user,team" doc:"Whether it's a member or a team." example:"user"`
	ID   string `json:"id" doc:"Their ID: a user_ or team_ TypeID." example:"user_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

// show is rows as the API shows them, each with its record named and its mentions, in the order its body has them.
func (s *Service) show(rows []store.ActivityComment, names map[recordref.Ref]string) []Comment {
	out := make([]Comment, 0, len(rows))
	for _, r := range rows {
		ref := recordref.Ref{Object: r.ObjectKey, ID: r.RecordID}
		c := Comment{ID: typeid.CommentID(r.ID),
			Record:   recordref.Named{Object: r.ObjectKey, ID: s.directory.Encode(ref), Name: names[ref]},
			AuthorID: userID(r.AuthorID), Body: r.Body, Mentions: []MentionOut{}, Revision: r.Revision,
			EditedAt: utc(r.EditedAt), DeletedAt: utc(r.DeletedAt), Version: r.Version, CreatedAt: r.CreatedAt.UTC()}
		if r.ThreadID != nil {
			thread := typeid.CommentID(*r.ThreadID)
			c.ThreadID = &thread
		}
		mentions, _ := ParseMentions(r.Body) // as written: what it refused never got in
		for _, m := range mentions {
			c.Mentions = append(c.Mentions, MentionOut{Kind: m.Kind, ID: m.String()})
		}
		out = append(out, c)
	}
	return out
}

func userID(u *uuid.UUID) *typeid.UserID {
	if u == nil {
		return nil
	}
	id := typeid.UserID(*u)
	return &id
}

// mentionsIn reads body's mentions, and refuses one that names neither a member nor a team of the workspace, naming
// it: nobody believes someone was told who wasn't.
func (s *Service) mentionsIn(ctx context.Context, t uuid.UUID, body string) ([]Mention, error) {
	mentions, bad := ParseMentions(body)
	if len(bad) > 0 {
		return nil, invalid("body.body", "mentions "+strings.Join(bad, ", ")+": a mention names a user_ or a team_")
	}
	if len(mentions) > MaxMentions {
		return nil, invalid("body.body", "mentions more than 50 members and teams")
	}
	if len(mentions) == 0 {
		return mentions, nil
	}
	absentUsers, absentTeams, err := s.members.Absent(ctx, t, users(mentions), teams(mentions))
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, u := range absentUsers {
		missing = append(missing, typeid.UserID(u).String())
	}
	for _, tm := range absentTeams {
		missing = append(missing, typeid.TeamID(tm).String())
	}
	if len(missing) > 0 {
		return nil, invalid("body.body", "mentions "+strings.Join(missing, ", ")+
			", not the workspace's: they'd never be told")
	}
	return mentions, nil
}

func mentionKeys(mentions []Mention) []string {
	keys := make([]string, 0, len(mentions))
	for _, m := range mentions {
		keys = append(keys, m.key())
	}
	return keys
}

// notify is the members among mentions, and also, each once, the author never among them.
func notify(author *uuid.UUID, mentions []Mention, also ...*uuid.UUID) []typeid.UserID {
	out := []typeid.UserID{}
	add := func(u uuid.UUID) {
		if (author == nil || u != *author) && !slices.Contains(out, typeid.UserID(u)) {
			out = append(out, typeid.UserID(u))
		}
	}
	for _, u := range users(mentions) {
		add(u)
	}
	for _, u := range also {
		if u != nil {
			add(*u)
		}
	}
	return out
}

func (s *Service) payload(r store.ActivityComment, mentions []Mention, notify []typeid.UserID) activityclient.Comment {
	p := activityclient.Comment{Comment: typeid.CommentID(r.ID), Record: activityclient.Record{Object: r.ObjectKey,
		ID: s.directory.Encode(recordref.Ref{Object: r.ObjectKey, ID: r.RecordID})}, Mentions: []string{},
		Notify: notify}
	if r.ThreadID != nil {
		thread := typeid.CommentID(*r.ThreadID)
		p.Thread = &thread
	}
	for _, m := range mentions {
		p.Mentions = append(p.Mentions, m.String())
	}
	return p
}

// commentBody is what a new comment, or a reply, takes.
type commentBody struct {
	ID   *typeid.CommentID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a comment_ TypeID over a UUIDv7."`
	Body string            `json:"body" minLength:"1" maxLength:"20000" doc:"What it says, in CommonMark, 1 to 20000 characters; mention someone as [@Name](mention:user_…)." example:"[@Avery Stone](mention:user_01kc5d0ksweqhgkcb9mqsmyq4v) the dog is friendly but stays inside."`
}

type createRecordCommentInput struct {
	recordref.InRecord
	Body commentBody
}

// InComment is the path of an operation on one comment: exported, so Huma reads its parameters.
type InComment struct {
	httpapi.InWorkspace
	CommentID typeid.CommentID `path:"commentId" doc:"The comment's ID."`
}

type createReplyInput struct {
	InComment
	Body commentBody
}

type createCommentOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The comment's version, quoted."`
	Body   Comment
}

type commentOutput struct {
	ETag string `header:"ETag" doc:"The comment's version, quoted."`
	Body Comment
}

var (
	errNoComment  = huma.Error404NotFound("There's no such comment.")
	errTaken      = huma.Error409Conflict("That ID is taken. Make a new one, or leave it out for one to be made.")
	errNotAuthor  = huma.Error403Forbidden("Only its author may change a comment.")
	errWasDeleted = huma.Error409Conflict("That comment was deleted: there's nothing to edit.")
)

func (s *Service) createRecordComment(ctx context.Context, in *createRecordCommentInput) (*createCommentOutput,
	error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	ref, name, err := s.record(ctx, t, in.InRecord)
	if err != nil {
		return nil, err
	}
	return s.write(ctx, t, ref, name, nil, nil, in.Body)
}

func (s *Service) createReply(ctx context.Context, in *createReplyInput) (*createCommentOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	parent, names, err := s.visibleComment(ctx, t, in.CommentID.UUID())
	if err != nil {
		return nil, err
	}
	thread := parent.ID
	if parent.ThreadID != nil {
		thread = *parent.ThreadID // one level deep: a reply to a reply joins the thread
	}
	starter := parent.AuthorID
	if parent.ThreadID != nil {
		var first store.ActivityComment
		err := s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
			first, err = q.GetComment(ctx, thread)
			return err
		})
		if err != nil {
			return nil, err
		}
		starter = first.AuthorID
	}
	ref := recordref.Ref{Object: parent.ObjectKey, ID: parent.RecordID}
	return s.write(ctx, t, ref, names[ref], &thread, starter, in.Body)
}

// write makes a comment on ref, in thread or starting one, once the record's been checked: its first revision, its
// mentions and its event, telling whom it mentions and, for a reply, the thread's first author.
func (s *Service) write(ctx context.Context, t uuid.UUID, ref recordref.Ref, name string, thread, starter *uuid.UUID,
	b commentBody) (*createCommentOutput, error) {
	body := strings.TrimSpace(b.Body)
	if body == "" {
		return nil, invalid("body.body", "is required")
	}
	mentions, err := s.mentionsIn(ctx, t, body)
	if err != nil {
		return nil, err
	}
	params := store.CreateCommentParams{ID: uuid.NewV7(), ObjectKey: ref.Object, RecordID: ref.ID, ThreadID: thread,
		AuthorID: who(ctx), Body: body}
	if b.ID != nil {
		if b.ID.IsZero() || !typeid.IsV7(*b.ID) {
			return nil, invalid("body.id", "must be a comment_ TypeID over a UUIDv7")
		}
		params.ID = b.ID.UUID()
	}
	var out Comment
	code := http.StatusCreated
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		row, err := q.CreateComment(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is taken: by this comment sent before, which answers with it as it is, or by another.
			row, err = q.GetComment(ctx, params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && (row.ObjectKey != ref.Object || row.RecordID != ref.ID ||
				row.Revision != 1 || row.Body != body || !sameID(row.ThreadID, thread)) {
				return errTaken
			}
			code = http.StatusOK
		} else if err == nil {
			if err := q.AddRevision(ctx, store.AddRevisionParams{CommentID: row.ID, Revision: 1, Body: body}); err != nil {
				return err
			}
			if err := q.SetMentions(ctx, store.SetMentionsParams{CommentID: row.ID, Keys: mentionKeys(mentions)}); err != nil {
				return err
			}
			_, err = activityclient.CommentCreated.Record(ctx, tx, s.events, typeid.CommentID(row.ID),
				s.payload(row, mentions, notify(row.AuthorID, mentions, starter)))
		}
		if err != nil {
			return err
		}
		out = s.show([]store.ActivityComment{row}, map[recordref.Ref]string{ref: name})[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &createCommentOutput{Status: code, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func sameID(a, b *uuid.UUID) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// visibleComment is a comment on a record the caller may read, and the record's name; any other, another
// workspace's included, is errNoComment.
func (s *Service) visibleComment(ctx context.Context, t, id uuid.UUID) (store.ActivityComment,
	map[recordref.Ref]string, error) {
	var row store.ActivityComment
	err := s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
		row, err = q.GetComment(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, nil, errNoComment
	}
	if err != nil {
		return row, nil, err
	}
	ref := recordref.Ref{Object: row.ObjectKey, ID: row.RecordID}
	names, err := s.readable(ctx, t, ref)
	if err != nil {
		return row, nil, err
	}
	if _, ok := names[ref]; !ok {
		return row, nil, errNoComment
	}
	return row, names, nil
}

func (s *Service) getComment(ctx context.Context, in *InComment) (*commentOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	row, names, err := s.visibleComment(ctx, t, in.CommentID.UUID())
	if err != nil {
		return nil, err
	}
	out := s.show([]store.ActivityComment{row}, names)[0]
	return &commentOutput{ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

type reviseCommentInput struct {
	InComment
	httpapi.Precondition
	Body struct {
		Body string `json:"body" minLength:"1" maxLength:"20000" doc:"What it says now, in CommonMark, 1 to 20000 characters." example:"The dog is friendly; the side gate sticks."`
	}
}

// author refuses a change by anyone but row's author: a workspace's own token is nobody's author.
func author(ctx context.Context, row store.ActivityComment) error {
	u, ok := auth.UserFrom(ctx)
	if !ok || row.AuthorID == nil || *row.AuthorID != u {
		return errNotAuthor
	}
	return nil
}

func (s *Service) reviseComment(ctx context.Context, in *reviseCommentInput) (*commentOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	_, names, err := s.visibleComment(ctx, t, in.CommentID.UUID())
	if err != nil {
		return nil, err
	}
	body := strings.TrimSpace(in.Body.Body)
	if body == "" {
		return nil, invalid("body.body", "is required")
	}
	mentions, err := s.mentionsIn(ctx, t, body)
	if err != nil {
		return nil, err
	}
	var out Comment
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		before, err := q.LockComment(ctx, in.CommentID.UUID())
		if err != nil {
			return err
		}
		if err := author(ctx, before); err != nil {
			return err
		}
		if before.DeletedAt != nil {
			return errWasDeleted
		}
		if check && before.Version != want {
			return httpapi.PreconditionFailed()
		}
		old, err := q.CommentMentions(ctx, []uuid.UUID{before.ID})
		if err != nil {
			return err
		}
		row, err := q.ReviseComment(ctx, store.ReviseCommentParams{ID: before.ID, Body: body})
		if err != nil {
			return err
		}
		if err := q.AddRevision(ctx, store.AddRevisionParams{CommentID: row.ID, Revision: row.Revision,
			Body: body}); err != nil {
			return err
		}
		if err := q.SetMentions(ctx, store.SetMentionsParams{CommentID: row.ID, Keys: mentionKeys(mentions)}); err != nil {
			return err
		}
		// Those it mentions now and didn't before are told; those mentioned already were.
		fresh := slices.DeleteFunc(slices.Clone(mentions), func(m Mention) bool {
			return slices.ContainsFunc(old, func(o store.CommentMentionsRow) bool {
				return o.Kind == m.Kind && o.Mentioned == m.ID
			})
		})
		if _, err := activityclient.CommentEdited.Record(ctx, tx, s.events, typeid.CommentID(row.ID),
			s.payload(row, mentions, notify(row.AuthorID, fresh))); err != nil {
			return err
		}
		out = s.show([]store.ActivityComment{row}, names)[0]
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoComment
	}
	if err != nil {
		return nil, err
	}
	return &commentOutput{ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

func (s *Service) deleteComment(ctx context.Context, in *InComment) (*struct{}, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	_, _, err = s.visibleComment(ctx, t, in.CommentID.UUID())
	if errors.Is(err, errNoComment) {
		return nil, nil // idempotent: never there, or another workspace's, alike
	}
	if err != nil {
		return nil, err
	}
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		before, err := q.LockComment(ctx, in.CommentID.UUID())
		if err != nil {
			return err
		}
		if err := author(ctx, before); err != nil {
			return err
		}
		if before.DeletedAt != nil {
			return nil // deleted already
		}
		row, err := q.DeleteComment(ctx, store.DeleteCommentParams{ID: before.ID, DeletedBy: who(ctx)})
		if err != nil {
			return err
		}
		if err := q.ClearRevisions(ctx, row.ID); err != nil {
			return err
		}
		if err := q.ClearMentions(ctx, row.ID); err != nil {
			return err
		}
		_, err = activityclient.CommentDeleted.Record(ctx, tx, s.events, typeid.CommentID(row.ID),
			s.payload(row, nil, []typeid.UserID{}))
		return err
	})
	return nil, err
}

type listRecordCommentsInput struct {
	recordref.InRecord
	httpapi.Page
}

type listCommentsOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Comment `nullable:"false"`
}

// timeKey is where a page ordered by time starts: after this time and ID.
type timeKey struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

func (s *Service) listRecordComments(ctx context.Context, in *listRecordCommentsInput) (*listCommentsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	ref, name, err := s.record(ctx, t, in.InRecord)
	if err != nil {
		return nil, err
	}
	var after timeKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.RecordCommentsParams{ObjectKey: ref.Object, RecordID: ref.ID, RowLimit: in.Fetch()}
	if ok {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	var out []Comment
	var link string
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		rows, err := q.RecordComments(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.ActivityComment) any {
			return timeKey{At: r.CreatedAt, ID: r.ID}
		})
		if err != nil {
			return err
		}
		out = s.show(rows, map[recordref.Ref]string{ref: name})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &listCommentsOutput{Link: link, Body: out}, nil
}

type listMentionsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Mentions string `query:"mentions" required:"true" enum:"me" doc:"Whose mentions: me, yours." example:"me"`
}

// visibleOnly is rows on records the caller may read, and the records' names.
func (s *Service) visibleOnly(ctx context.Context, t uuid.UUID, rows []store.ActivityComment) (
	[]store.ActivityComment, map[recordref.Ref]string, error) {
	refs := make([]recordref.Ref, 0, len(rows))
	for _, r := range rows {
		refs = append(refs, recordref.Ref{Object: r.ObjectKey, ID: r.RecordID})
	}
	names, err := s.readable(ctx, t, refs...)
	if err != nil {
		return nil, nil, err
	}
	return slices.DeleteFunc(rows, func(r store.ActivityComment) bool {
		_, ok := names[recordref.Ref{Object: r.ObjectKey, ID: r.RecordID}]
		return !ok
	}), names, nil
}

func (s *Service) listMentions(ctx context.Context, in *listMentionsInput) (*listCommentsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	me, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, invalid("query.mentions", "is a person's: a workspace's own token is mentioned nowhere")
	}
	var after timeKey
	more, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.MentioningParams{UserID: me, TeamIds: []uuid.UUID{}, RowLimit: in.Fetch()}
	if more {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	var rows []store.ActivityComment
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.Mentioning(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ActivityComment) any {
		return timeKey{At: r.CreatedAt, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	rows, names, err := s.visibleOnly(ctx, t, rows)
	if err != nil {
		return nil, err
	}
	return &listCommentsOutput{Link: link, Body: s.show(rows, names)}, nil
}

// feedKey is where a reader is in the changes feed: the last row's writing transaction, and its ID.
type feedKey struct {
	Xid uint64    `json:"x"`
	ID  uuid.UUID `json:"i"`
}

type commentChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type commentChangesOutput struct {
	Link string    `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []Comment `nullable:"false"`
}

func (s *Service) commentChanges(ctx context.Context, in *commentChangesInput) (*commentChangesOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var after feedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.CommentChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.ActivityComment
	var link string
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		rows, err = q.CommentChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.ActivityComment) any {
			return feedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, names, err := s.visibleOnly(ctx, t, rows)
	if err != nil {
		return nil, err
	}
	return &commentChangesOutput{Link: link, Body: s.show(rows, names)}, nil
}
