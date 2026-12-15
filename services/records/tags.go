package records

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/records/internal/store"
)

// A workspace's tags (docs/engineering/records-life.md#tags-owners-and-statuses): its list, each a name unique in the
// workspace case aside and a color, and which records of any object each is on, by reference. A record is reached
// through the directory of a record's life (internal/recordref), which asks its owner whether the caller may read it
// before a tag goes on, comes off, or is listed: one that isn't there is 404, another workspace's alike.
//
// Tags follow offline-ready writes: a create takes the caller's ID, every write an Idempotency-Key, a change If-Match,
// a delete leaves a tombstone, and GET .../tags/changes is the feed. Applying and removing are a set's add and remove,
// each idempotent, so two people tagging the same record offline both land.

// WithDirectory sets the directory of a record's life: the objects whose records may be tagged, and their owners.
func (s *Service) WithDirectory(d *recordref.Directory) *Service { s.directory = d; return s }

const (
	tagsPath       = "/workspaces/{" + httpapi.WorkspaceParam + "}/tags"
	recordTagsPath = recordref.RecordPath + "/tags"
	recordTagsList = "/workspaces/{" + httpapi.WorkspaceParam + "}/objects/{objectId}/record-tags"
)

// Colors are the colors a tag may have: the design system's palette's names.
var Colors = []string{"gray", "red", "orange", "amber", "yellow", "green", "teal", "blue", "indigo", "violet", "pink"}

func (s *Service) registerTags(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Tags",
		Description: "A workspace's tags, and the records of any object they're on."})
	tags := []string{"Tags"}
	read, write := auth.Workspace(scope.TagsRead), auth.Workspace(scope.TagsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-tag", Method: http.MethodPost, Path: tagsPath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("tags:manage", httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Create a tag",
		Description: "Adds a tag to the workspace: a name, unique in the workspace case aside (409 when another " +
			"tag has it), a color from the palette and a description. Send `id` to give it the ID you made for it " +
			"(a `tag_` TypeID over a UUIDv7): the same create sent again answers 200 with the tag as it is, and one " +
			"with another body is 409. Send an `Idempotency-Key` to retry safely.",
	}), s.createTag)
	huma.Register(api, huma.Operation{
		OperationID: "list-tags", Method: http.MethodGet, Path: tagsPath, Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "List tags",
		Description: "The workspace's tags, by name, a page at a time. `archived` keeps those archived or not, and " +
			"`q` those whose name has it, case aside. Reads only; changes nothing.",
	}, s.listTags)
	huma.Register(api, huma.Operation{
		OperationID: "get-tag", Method: http.MethodGet, Path: tagsPath + "/{tagId}", Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "Get a tag",
		Description: "One of the workspace's tags, with the `version` to send in `If-Match` when changing it. Any " +
			"other, another workspace's included, is 404. Reads only; changes nothing.",
	}, s.getTag)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-tag", Method: http.MethodPatch, Path: tagsPath + "/{tagId}", Tags: tags, Security: write,
		Extensions: httpapi.Permission("tags:manage", httpapi.Tool()),
		Summary:    "Change a tag",
		Description: "Renames, recolors, describes, archives or restores a tag, as a merge patch: only the fields " +
			"sent change. An archived tag is offered nowhere new and stays on the records it's on. A name another " +
			"tag has is 409. Send `If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.updateTag)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-tag", Method: http.MethodDelete, Path: tagsPath + "/{tagId}", Tags: tags,
		Security: write, DefaultStatus: http.StatusNoContent,
		Extensions: httpapi.Permission("tags:manage", httpapi.Tool()),
		Summary:    "Delete a tag",
		Description: "Deletes a tag and takes it off every record it was on; its name is free again. It's " +
			"idempotent: one already gone, or never there, is 204 too. Send `If-Match` with the version you saw to " +
			"be refused (412) if it changed since.",
	}), s.deleteTag)
	huma.Register(api, huma.Operation{
		OperationID: "list-tag-changes", Method: http.MethodGet, Path: tagsPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what changed in the tags",
		Description: "Every tag made, changed or deleted since the cursor, in the order the changes happened, each " +
			"once, as it is now: one deleted is its tombstone, with `deleted_at` set. Follow `Link` (rel=\"next\"), " +
			"which every page has: an empty page means you're caught up.",
	}, s.tagChanges)
	huma.Register(api, huma.Operation{
		OperationID: "list-tagged-records", Method: http.MethodGet, Path: tagsPath + "/{tagId}/records", Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "List a tag's records",
		Description: "The records the tag is on that you may read, of one object (`object`) or every one, each " +
			"with its name, a page at a time: the records a list filtered by the tag shows. Reads only; changes " +
			"nothing.",
	}, s.taggedRecords)
	huma.Register(api, huma.Operation{
		OperationID: "list-record-tags", Method: http.MethodGet, Path: recordTagsPath, Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "List a record's tags",
		Description: "The tags on one record, of any object, by name: its flags. A record you may not read, or " +
			"another workspace's, is 404. Reads only; changes nothing.",
	}, s.recordTags)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "apply-record-tag", Method: http.MethodPut, Path: recordTagsPath + "/{tagId}", Tags: tags,
		Security: write, DefaultStatus: http.StatusNoContent, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Tag a record",
		Description: "Puts a tag on a record of any object. It's idempotent: a tag already on it stays as it was. " +
			"An archived tag is 409. A record you may not read, or a tag that isn't the workspace's, is 404.",
	}), s.applyTag)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "remove-record-tag", Method: http.MethodDelete, Path: recordTagsPath + "/{tagId}", Tags: tags,
		Security: write, DefaultStatus: http.StatusNoContent, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:     "Untag a record",
		Description: "Takes a tag off a record. It's idempotent: a tag that isn't on it is 204 too.",
	}), s.removeTag)
	huma.Register(api, huma.Operation{
		OperationID: "get-records-tags", Method: http.MethodGet, Path: recordTagsList, Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "Get the tags on some records",
		Description: "The tags on each of up to 100 of an object's records (`record_id`, repeated), for a list's " +
			"page: each record you may read, with its tags' IDs by name. Reads only; changes nothing.",
	}, s.recordsTags)
}

// Tag is a tag as the API shows it.
type Tag struct {
	ID          typeid.TagID `json:"id" doc:"The tag's ID."`
	Name        string       `json:"name" doc:"Its name, unique in the workspace case aside." example:"Dog on site"`
	Color       string       `json:"color" enum:"gray,red,orange,amber,yellow,green,teal,blue,indigo,violet,pink" doc:"Its color, from the design system's palette." example:"amber"`
	Description string       `json:"description" doc:"What it means, or empty." example:"Someone must keep the dog inside before work starts."`
	Archived    bool         `json:"archived" doc:"Whether it's archived: offered nowhere new, kept on its records." example:"false"`
	Version     int32        `json:"version" doc:"How many times it's been written: send it in If-Match." example:"1"`
	CreatedAt   time.Time    `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt   time.Time    `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
}

func toTag(t store.RecordsTag) Tag {
	return Tag{ID: typeid.TagID(t.ID), Name: t.Name, Color: t.Color, Description: t.Description,
		Archived: t.Archived, Version: t.Version, CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC()}
}

type createTagInput struct {
	httpapi.InWorkspace
	Body struct {
		ID          *typeid.TagID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a tag_ TypeID over a UUIDv7."`
		Name        string        `json:"name" minLength:"1" maxLength:"60" doc:"Its name, 1 to 60 characters, unique in the workspace case aside." example:"Dog on site"`
		Color       string        `json:"color,omitempty" required:"false" enum:"gray,red,orange,amber,yellow,green,teal,blue,indigo,violet,pink" doc:"Its color: gray unless it says." example:"amber"`
		Description string        `json:"description,omitempty" required:"false" maxLength:"500" doc:"What it means, up to 500 characters." example:"Someone must keep the dog inside before work starts."`
	}
}

type createTagOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The tag's version, quoted."`
	Body   Tag
}

type tagOutput struct {
	ETag string `header:"ETag" doc:"The tag's version, quoted: send it in If-Match to change it only if it hasn't changed since."`
	Body Tag
}

// InTag is the path of an operation on one tag: exported, so Huma reads its parameters.
type InTag struct {
	httpapi.InWorkspace
	TagID typeid.TagID `path:"tagId" doc:"The tag's ID."`
}

type writeTagInput struct {
	InTag
	httpapi.Precondition
}

type updateTagInput struct {
	InTag
	httpapi.Precondition
	Body struct {
		Name        httpapi.Patch[string] `json:"name" required:"false" minLength:"1" maxLength:"60" doc:"Its name." example:"Gate code"`
		Color       httpapi.Patch[string] `json:"color" required:"false" enum:"gray,red,orange,amber,yellow,green,teal,blue,indigo,violet,pink" doc:"Its color." example:"blue"`
		Description httpapi.Patch[string] `json:"description" required:"false" maxLength:"500" doc:"What it means, or null for nothing." example:"Ask the office for today's code."`
		Archived    httpapi.Patch[bool]   `json:"archived" required:"false" doc:"Whether it's archived." example:"true"`
	} `contentType:"application/merge-patch+json"`
}

type listTagsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Archived string `query:"archived" enum:"true,false" doc:"Only archived tags (true), or only those that aren't (false)." example:"false"`
	Q        string `query:"q" maxLength:"60" doc:"Only tags whose name has this in it, case aside." example:"dog"`
}

type listTagsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Tag  `nullable:"false"`
}

// TagChange is one entry in the tags' changes feed: a tag as it is now, or, with deleted_at set, its tombstone.
type TagChange struct {
	Tag
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC, for a tombstone: drop your copy." example:"2026-12-10T16:00:00Z"`
}

type tagChangesOutput struct {
	Link string      `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []TagChange `nullable:"false"`
}

func invalidTag(field, message string) error {
	return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
		&huma.ErrorDetail{Location: field, Message: message})
}

var (
	errNoTag      = huma.Error404NotFound("There's no such tag.")
	errTagName    = huma.Error409Conflict("Another tag has that name. Choose another, or use that tag.")
	errTagTaken   = huma.Error409Conflict("That ID is taken. Make a new one, or leave it out for one to be made.")
	errTagArchive = huma.Error409Conflict("That tag is archived: restore it before putting it on a record.")
)

// nameTaken reports whether err is the unique name's index refusing a write.
func nameTaken(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "tags_tenant_id_name_key"
}

// who is the person acting, or nil for a workspace acting as itself.
func who(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

func (s *Service) createTag(ctx context.Context, in *createTagInput) (*createTagOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	b := in.Body
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return nil, invalidTag("body.name", "is required")
	}
	color := b.Color
	if color == "" {
		color = "gray"
	}
	params := store.CreateTagParams{ID: uuid.NewV7(), Name: name, Color: color,
		Description: strings.TrimSpace(b.Description), CreatedBy: who(ctx)}
	if b.ID != nil {
		if b.ID.IsZero() || !typeid.IsV7(*b.ID) {
			return nil, invalidTag("body.id", "must be a tag_ TypeID over a UUIDv7")
		}
		params.ID = b.ID.UUID()
	}
	var row store.RecordsTag
	status := http.StatusCreated
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		made, err := q.CreateTag(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is taken: by this create sent before, which answers with the tag as it is, or by another.
			row, err = q.GetTag(ctx, params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && (row.Name != params.Name || row.Color != params.Color ||
				row.Description != params.Description) {
				return errTagTaken
			}
			status = http.StatusOK
			return err
		}
		row = made
		return err
	})
	if nameTaken(err) {
		return nil, errTagName
	}
	if err != nil {
		return nil, err
	}
	tag := toTag(row)
	return &createTagOutput{Status: status, ETag: httpapi.VersionTag(tag.Version), Body: tag}, nil
}

// tagKey is where a page of tags starts: after this name, case aside, and ID.
type tagKey struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

func (s *Service) listTags(ctx context.Context, in *listTagsInput) (*listTagsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var after tagKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListTagsParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	if in.Archived != "" {
		archived := in.Archived == "true"
		params.Archived = &archived
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Query = &q
	}
	var rows []store.RecordsTag
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.ListTags(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.RecordsTag) any {
		return tagKey{Name: strings.ToLower(r.Name), ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Tag, 0, len(rows))
	for _, r := range rows {
		out = append(out, toTag(r))
	}
	return &listTagsOutput{Link: link, Body: out}, nil
}

func (s *Service) getTag(ctx context.Context, in *InTag) (*tagOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var row store.RecordsTag
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
		row, err = q.GetTag(ctx, in.TagID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoTag
	}
	if err != nil {
		return nil, err
	}
	tag := toTag(row)
	return &tagOutput{ETag: httpapi.VersionTag(tag.Version), Body: tag}, nil
}

func (s *Service) updateTag(ctx context.Context, in *updateTagInput) (*tagOutput, error) {
	b := in.Body
	params := store.UpdateTagParams{ID: in.TagID.UUID(), UpdatedBy: who(ctx)}
	for field, cleared := range map[string]bool{"name": b.Name.Sent && b.Name.Null,
		"color": b.Color.Sent && b.Color.Null, "archived": b.Archived.Sent && b.Archived.Null} {
		if cleared {
			return nil, invalidTag("body."+field, "can't be cleared")
		}
	}
	if b.Name.Set() {
		name := strings.TrimSpace(b.Name.Value)
		if name == "" {
			return nil, invalidTag("body.name", "is required")
		}
		params.Name = &name
	}
	if b.Color.Set() {
		params.Color = &b.Color.Value
	}
	if b.Description.Sent {
		d := strings.TrimSpace(b.Description.Value)
		params.Description = &d
	}
	if b.Archived.Set() {
		params.Archived = &b.Archived.Value
	}
	var row store.RecordsTag
	err := s.writeTag(ctx, in.TagID.UUID(), in.Precondition, func(q *store.Queries) (err error) {
		row, err = q.UpdateTag(ctx, params)
		return err
	})
	if nameTaken(err) {
		return nil, errTagName
	}
	if err != nil {
		return nil, err
	}
	tag := toTag(row)
	return &tagOutput{ETag: httpapi.VersionTag(tag.Version), Body: tag}, nil
}

func (s *Service) deleteTag(ctx context.Context, in *writeTagInput) (*struct{}, error) {
	err := s.writeTag(ctx, in.TagID.UUID(), in.Precondition, func(q *store.Queries) error {
		if _, err := q.DeleteTag(ctx, store.DeleteTagParams{ID: in.TagID.UUID(), UpdatedBy: who(ctx)}); err != nil {
			return err
		}
		return q.ClearTag(ctx, in.TagID.UUID())
	})
	if errors.Is(err, errNoTag) {
		return nil, nil // idempotent: already gone, never there, or another workspace's, alike
	}
	return nil, err
}

// writeTag runs fn on a tag in the tenant's transaction, with the request's Idempotency-Key claimed, the tag's row
// locked and its version checked against If-Match.
func (s *Service) writeTag(ctx context.Context, tag uuid.UUID, pre httpapi.Precondition,
	fn func(q *store.Queries) error) error {
	t, err := tenant(ctx)
	if err != nil {
		return err
	}
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		version, err := q.LockTag(ctx, tag)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoTag
		}
		if err != nil {
			return err
		}
		if check && version != want {
			return httpapi.PreconditionFailed()
		}
		return fn(q)
	})
}

// feedKey is where a reader is in a changes feed: the last row's writing transaction, and its ID.
type feedKey struct {
	Xid uint64    `json:"x"`
	ID  uuid.UUID `json:"i"`
}

type tagChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

func (s *Service) tagChanges(ctx context.Context, in *tagChangesInput) (*tagChangesOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var after feedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.TagChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.RecordsTag
	var link string
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		rows, err = q.TagChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.RecordsTag) any {
			return feedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]TagChange, 0, len(rows))
	for _, r := range rows {
		out = append(out, TagChange{Tag: toTag(r), DeletedAt: r.DeletedAt})
	}
	return &tagChangesOutput{Link: link, Body: out}, nil
}

// readable is the readable check for one record: its reference, or recordref.ErrNoRecord.
func (s *Service) readable(ctx context.Context, t uuid.UUID, in recordref.InRecord) (recordref.Ref, error) {
	ref, err := in.Ref(s.directory)
	if err != nil {
		return ref, err
	}
	found, err := s.directory.Readable(ctx, t, []recordref.Ref{ref})
	if err != nil {
		return ref, err
	}
	if _, ok := found[ref]; !ok {
		return ref, recordref.ErrNoRecord
	}
	return ref, nil
}

type recordTagsInput struct {
	recordref.InRecord
	httpapi.Page
}

type recordTagsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Tag  `nullable:"false"`
}

// nameKey is where a page of tags by name starts: after this name, case aside, and ID.
type nameKey struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

func (s *Service) recordTags(ctx context.Context, in *recordTagsInput) (*recordTagsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	ref, err := s.readable(ctx, t, in.InRecord)
	if err != nil {
		return nil, err
	}
	var after nameKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []store.RecordsTag
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.RecordTags(ctx, store.RecordTagsParams{ObjectKey: ref.Object, RecordID: ref.ID})
		return err
	})
	if err != nil {
		return nil, err
	}
	// A record's tags are a few of the workspace's set: read whole, and paged here, in the query's order.
	key := func(r store.RecordsTag) nameKey { return nameKey{Name: strings.ToLower(r.Name), ID: r.ID} }
	if ok {
		// After the last one shown; or, if it's been taken off since, after its name.
		if i := slices.IndexFunc(rows, func(r store.RecordsTag) bool { return r.ID == after.ID }); i >= 0 {
			rows = rows[i+1:]
		} else {
			rows = slices.DeleteFunc(rows, func(r store.RecordsTag) bool { return key(r).Name <= after.Name })
		}
	}
	rows = rows[:min(len(rows), int(in.Fetch()))]
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.RecordsTag) any { return key(r) })
	if err != nil {
		return nil, err
	}
	out := make([]Tag, 0, len(rows))
	for _, r := range rows {
		out = append(out, toTag(r))
	}
	return &recordTagsOutput{Link: link, Body: out}, nil
}

type recordTagInput struct {
	recordref.InRecord
	TagID typeid.TagID `path:"tagId" doc:"The tag's ID."`
}

func (s *Service) applyTag(ctx context.Context, in *recordTagInput) (*struct{}, error) {
	return nil, s.setTag(ctx, in, true)
}

func (s *Service) removeTag(ctx context.Context, in *recordTagInput) (*struct{}, error) {
	return nil, s.setTag(ctx, in, false)
}

// setTag puts the tag on the record, or takes it off, once the record's owner says the caller may read it.
func (s *Service) setTag(ctx context.Context, in *recordTagInput, on bool) error {
	t, err := tenant(ctx)
	if err != nil {
		return err
	}
	ref, err := s.readable(ctx, t, in.InRecord)
	if err != nil {
		return err
	}
	return s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		tag, err := q.GetTag(ctx, in.TagID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			if !on {
				return nil // idempotent: a tag gone is on nothing
			}
			return errNoTag
		}
		if err != nil {
			return err
		}
		if !on {
			return q.RemoveTag(ctx, store.RemoveTagParams{ObjectKey: ref.Object, RecordID: ref.ID, TagID: tag.ID})
		}
		if tag.Archived {
			return errTagArchive
		}
		return q.ApplyTag(ctx, store.ApplyTagParams{ObjectKey: ref.Object, RecordID: ref.ID, TagID: tag.ID,
			AppliedBy: who(ctx)})
	})
}

type taggedRecordsInput struct {
	InTag
	httpapi.Page
	Object string `query:"object" maxLength:"81" doc:"Only records of this object, by its key." example:"customers.customer"`
}

type taggedRecordsOutput struct {
	Link string            `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []recordref.Named `nullable:"false"`
}

// refKey is where a page of a tag's records starts: after this object and record.
type refKey struct {
	Object string    `json:"o"`
	ID     uuid.UUID `json:"i"`
}

func (s *Service) taggedRecords(ctx context.Context, in *taggedRecordsInput) (*taggedRecordsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	var after refKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.TaggedRecordsParams{TagID: in.TagID.UUID(), RowLimit: in.Fetch()}
	if ok {
		params.AfterObject, params.AfterID = &after.Object, &after.ID
	}
	if in.Object != "" {
		params.ObjectKey = &in.Object
	}
	var rows []store.TaggedRecordsRow
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		if _, err := q.GetTag(ctx, in.TagID.UUID()); err != nil {
			return err
		}
		rows, err = q.TaggedRecords(ctx, params)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoTag
	}
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TaggedRecordsRow) any {
		return refKey{Object: r.ObjectKey, ID: r.RecordID}
	})
	if err != nil {
		return nil, err
	}
	refs := make([]recordref.Ref, 0, len(rows))
	for _, r := range rows {
		refs = append(refs, recordref.Ref{Object: r.ObjectKey, ID: r.RecordID})
	}
	names, err := s.directory.Readable(ctx, t, refs)
	if err != nil {
		return nil, err
	}
	out := make([]recordref.Named, 0, len(refs))
	for _, r := range refs {
		if name, ok := names[r]; ok {
			out = append(out, recordref.Named{Object: r.Object, ID: s.directory.Encode(r), Name: name})
		}
	}
	return &taggedRecordsOutput{Link: link, Body: out}, nil
}

type recordsTagsInput struct {
	httpapi.InWorkspace
	ObjectID  string   `path:"objectId" maxLength:"81" doc:"The records' object, by its key." example:"customers.customer"`
	RecordIDs []string `query:"record_id,explode" minItems:"1" maxItems:"100" doc:"The records, by their IDs: repeat it, up to 100." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
}

// RecordTags is the tags on one record of a list's page.
type RecordTags struct {
	RecordID string         `json:"record_id" doc:"The record's ID." example:"customer_01kc5d0ksweqhgkcb9mqsmyq4v"`
	TagIDs   []typeid.TagID `json:"tag_ids" nullable:"false" doc:"The tags on it, by name."`
}

type recordsTagsOutput struct {
	Body struct {
		Records []RecordTags `json:"records" nullable:"false" doc:"Each record you may read, with its tags."`
	}
}

func (s *Service) recordsTags(ctx context.Context, in *recordsTagsInput) (*recordsTagsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	refs := make([]recordref.Ref, 0, len(in.RecordIDs))
	for i, id := range in.RecordIDs {
		ref, err := s.directory.Parse(in.ObjectID, id)
		if errors.Is(err, recordref.ErrNoObject) {
			return nil, errNoObject
		}
		if err != nil {
			return nil, invalidTag("query.record_id["+strconv.Itoa(i)+"]", "isn't an ID of the object's records")
		}
		refs = append(refs, ref)
	}
	names, err := s.directory.Readable(ctx, t, refs)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(refs))
	for _, r := range refs {
		if _, ok := names[r]; ok {
			ids = append(ids, r.ID)
		}
	}
	var rows []store.RecordsTagsRow
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.RecordsTags(ctx, store.RecordsTagsParams{ObjectKey: in.ObjectID, RecordIds: ids})
		return err
	})
	if err != nil {
		return nil, err
	}
	byRecord := map[uuid.UUID][]typeid.TagID{}
	for _, r := range rows {
		byRecord[r.RecordID] = append(byRecord[r.RecordID], typeid.TagID(r.TagID))
	}
	out := make([]RecordTags, 0, len(ids))
	for _, id := range ids {
		tagIDs := byRecord[id]
		if tagIDs == nil {
			tagIDs = []typeid.TagID{}
		}
		out = append(out, RecordTags{RecordID: s.directory.Encode(recordref.Ref{Object: in.ObjectID, ID: id}),
			TagIDs: tagIDs})
	}
	res := &recordsTagsOutput{}
	res.Body.Records = out
	return res, nil
}
