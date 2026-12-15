package search

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	searchclient "github.com/flagon-io/harbinger/services/search/client"
	"github.com/flagon-io/harbinger/services/search/internal/store"
)

const viewsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/views"

var (
	readViews  = auth.User(scope.ViewsRead)
	writeViews = auth.User(scope.ViewsWrite)
)

// The limits on a view's definition, beside its filter's own (internal/filter).
const (
	// MaxColumns is the most columns a view shows.
	MaxColumns = 100
	// MaxWidth is the widest a column is, in pixels.
	MaxWidth = 2000
)

// The owners a view has.
const (
	OwnerMember    = "member"
	OwnerTeam      = "team"
	OwnerWorkspace = "workspace"
)

// Column is one of a view's columns: a field, by key, and how wide it's shown.
type Column struct {
	Field string `json:"field" minLength:"1" maxLength:"200" doc:"The field's key: one of the object's, or created_at or updated_at." example:"stage"`
	Width int    `json:"width" required:"false" minimum:"0" maximum:"2000" doc:"How wide it's shown, in pixels: 0 for the app's choice." example:"160"`
}

// Grouping is what a view groups its records by.
type Grouping struct {
	Field string `json:"field" minLength:"1" maxLength:"200" doc:"The field's key: a select, status, member, team or reference field, or a date." example:"stage"`
	By    string `json:"by" required:"false" enum:"day,week,month," doc:"For a date, the span each group covers: day when left out; nothing for any other field." example:"week"`
}

// Layout is how a view lays its records out, and by which fields.
type Layout struct {
	Type     string `json:"type" enum:"list,board,calendar,map,timeline" doc:"list; board, by a select or status field; calendar, by a date; map, by an address or a point; timeline, by a range of dates." example:"board"`
	Field    string `json:"field" required:"false" maxLength:"200" doc:"The field it's laid out by: a board's column, a calendar's or a timeline's start, a map's place. Nothing for a list." example:"stage"`
	EndField string `json:"end_field" required:"false" maxLength:"200" doc:"Where a calendar's entry or a timeline's bar ends, a date: a timeline needs it, a calendar may have it." example:"due_on"`
}

// Definition is what a view shows: its query, as the object's list takes it, and how it's laid out.
type Definition struct {
	Filter   filter.Filter `json:"filter" required:"false" doc:"Which records, in the filter language: every one when left out."`
	Sort     string        `json:"sort" required:"false" maxLength:"500" doc:"The fields to sort by, comma-separated, each - for descending: the object's order when empty." example:"-created_at"`
	TimeZone string        `json:"time_zone" required:"false" maxLength:"64" doc:"The IANA time zone dates relative to today are read in: UTC when empty." example:"America/Chicago"`
	Columns  []Column      `json:"columns" required:"false" nullable:"false" maxItems:"100" doc:"The fields it shows, in order: the app's choice when empty."`
	GroupBy  *Grouping     `json:"group_by" required:"false" doc:"What it groups its records by: nothing when null."`
	Layout   Layout        `json:"layout" required:"false" doc:"How it lays them out: a list when left out."`
}

// View is a saved view as the API shows it.
type View struct {
	ID         typeid.ViewID  `json:"id" doc:"The view's ID." example:"view_01kc54x3swfmn9p7jcbnq7z2mv"`
	Object     string         `json:"object" doc:"The object whose records it lists, by key." example:"example.note"`
	Name       string         `json:"name" doc:"What it's called." example:"Open, mine"`
	OwnerKind  string         `json:"owner_kind" enum:"member,team,workspace" doc:"Whose it is: a member's own, which they alone see; a team's, which its members see; or the workspace's, which every member sees." example:"member"`
	MemberID   *typeid.UserID `json:"member_id" doc:"The member whose own it is: null unless owner_kind is member." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	TeamID     *typeid.TeamID `json:"team_id" doc:"The team whose it is: null unless owner_kind is team." example:"team_01kc54x3swfmn9p7jcbnq7z2mv"`
	CreatedBy  *typeid.UserID `json:"created_by" doc:"Who made it, or null when no person did." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Definition Definition     `json:"definition" doc:"What it shows, and how."`
	Version    int64          `json:"version" doc:"Its version, one more on every write: its ETag." example:"1"`
	CreatedAt  time.Time      `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-15T09:30:00Z"`
	UpdatedAt  time.Time      `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-15T09:30:00Z"`
	DeletedAt  *time.Time     `json:"deleted_at" doc:"When it was deleted, in UTC: only ever set in the changes feed." example:"2026-12-16T09:30:00Z"`
}

func toView(v store.SearchView) View {
	out := View{ID: typeid.ViewID(v.ID), Object: v.Object, Name: v.Name, OwnerKind: v.OwnerKind, Version: v.Version,
		CreatedAt: v.CreatedAt.UTC(), UpdatedAt: v.UpdatedAt.UTC()}
	switch {
	case v.OwnerKind == OwnerMember && v.OwnerID != nil:
		out.MemberID = new(typeid.UserID(*v.OwnerID))
	case v.OwnerKind == OwnerTeam && v.OwnerID != nil:
		out.TeamID = new(typeid.TeamID(*v.OwnerID))
	}
	if v.CreatedBy != nil {
		out.CreatedBy = new(typeid.UserID(*v.CreatedBy))
	}
	if v.DeletedAt != nil {
		out.DeletedAt = new(v.DeletedAt.UTC())
	}
	_ = json.Unmarshal(v.Definition, &out.Definition) // written only as a checked definition
	if out.Definition.Columns == nil {
		out.Definition.Columns = []Column{}
	}
	return out
}

// Record is one of a view's records, as the object's list shows it.
type Record struct { //nolint:recvcheck // read through a pointer, as json does; written and described as a value
	Raw jsontext.Value
}

// UnmarshalJSONFrom implements json.UnmarshalerFrom: the record as its list gave it.
func (r *Record) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v, err := dec.ReadValue()
	r.Raw = v.Clone()
	return err
}

// MarshalJSONTo implements json.MarshalerTo.
func (r Record) MarshalJSONTo(enc *jsontext.Encoder) error { return enc.WriteValue(r.Raw) }

// Schema implements huma.SchemaProvider.
func (Record) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeObject, AdditionalProperties: true,
		Description: "A record, exactly as the object's list shows it.",
		Examples:    []any{map[string]any{"id": "note_01kc54x3swfmn9p7jcbnq7z2mv", "body": "Gate code is 4412."}}}
}

func (s *Service) registerViews(api huma.API) {
	tags := []string{"Views"}
	huma.Register(api, huma.Operation{
		OperationID: "list-views", Method: http.MethodGet, Path: viewsPath, Tags: tags, Security: readViews,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "List views",
		Description: "The saved views you see, oldest first: the workspace's, your teams', and your own. `object` " +
			"keeps those of one object's list.",
	}, s.listViews)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-view", Method: http.MethodPost, Path: viewsPath, Tags: tags, Security: writeViews,
		Extensions: httpapi.AnyMember(httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Create a view",
		Description: "Saves a view of an object's list: your own, or, if you may share views, a team's you're in " +
			"or the workspace's. Its filter and sort are checked against the object's fields as your list would " +
			"check them, so one that can't run is 422. Send `id`, a view ID the client made, to make it safely " +
			"from a queue: the same ID and body again answers the view it made (200), never a second; another " +
			"body under that ID is 409. An `Idempotency-Key` works too.",
	}), s.createView)
	huma.Register(api, huma.Operation{
		OperationID: "view-changes", Method: http.MethodGet, Path: viewsPath + "/changes", Tags: tags,
		Security: readViews, Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "Views changed since a cursor",
		Description: "Every view you see made, changed or deleted after the cursor, in the order the changes were " +
			"made, deleted ones as tombstones (`deleted_at` set). `Link` always names where to ask next.",
	}, s.viewChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-view", Method: http.MethodGet, Path: viewsPath + "/{viewId}", Tags: tags,
		Security: readViews, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Get a view",
		Description: "One of the views you see. Another member's own, a team's you aren't in, or another " +
			"workspace's, is 404.",
	}, s.getView)
	huma.Register(api, huma.Operation{
		OperationID: "update-view", Method: http.MethodPatch, Path: viewsPath + "/{viewId}", Tags: tags,
		Security: writeViews, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Update a view",
		Description: "Renames a view, replaces its definition, or changes whose it is, as a merge patch: what's " +
			"left out is left alone. Your own is yours to change; a shared one is changed by its maker or by " +
			"whoever may share views (403 for anyone else), and making one shared needs that too. Send its " +
			"version as `If-Match` to refuse the change (412) if it changed since.",
	}, s.updateView)
	huma.Register(api, huma.Operation{
		OperationID: "delete-view", Method: http.MethodDelete, Path: viewsPath + "/{viewId}", Tags: tags,
		Security: writeViews, DefaultStatus: http.StatusNoContent, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Delete a view",
		Description: "Deletes a view, kept as a tombstone in the changes feed: your own, or a shared one you made " +
			"or may share views to change. Idempotent: one already gone is 204.",
	}, s.deleteView)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-view-copy", Method: http.MethodPost, Path: viewsPath + "/{viewId}/copies", Tags: tags,
		Security: writeViews, Extensions: httpapi.AnyMember(httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Copy a view",
		Description: "Makes a view of your own from one you see, a shared one most often, with its definition as " +
			"it is now: yours to change without changing theirs. Its name is the original's unless you give one. " +
			"Send `id`, as for a create, to make it safely from a queue.",
	}), s.copyView)
	huma.Register(api, huma.Operation{
		OperationID: "list-view-records", Method: http.MethodGet, Path: viewsPath + "/{viewId}/records",
		Tags: tags, Security: readViews, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "List a view's records",
		Description: "The records a view shows, a page at a time: the object's own list, run now with the view's " +
			"filter and sort, as you. So they're current, and they're exactly the records and fields you may see: " +
			"a list you may not read is its refusal, and a filter that no longer fits the object's fields is 422. " +
			"`limit` of them (25 unless it says, 100 at most), the next page's URL in `Link`, and `count=true` " +
			"answers the total in `Total-Count`.",
	}, s.viewRecords)
}

// ViewInput names a view.
type ViewInput struct {
	httpapi.InWorkspace
	ViewID typeid.ViewID `path:"viewId" doc:"The view's ID."`
}

type viewOutput struct {
	ETag string `header:"ETag" doc:"The view's version, quoted: what If-Match names."`
	Body View
}

type createdViewOutput struct {
	// Status is 200 for a replay of a create the client made before, which changes nothing.
	Status   int
	Location string `header:"Location" doc:"The view's path."`
	ETag     string `header:"ETag" doc:"The view's version, quoted: what If-Match names."`
	Body     View
}

func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

var errNoView = huma.Error404NotFound("There's no such view.")

// member is the person acting, or none (a workspace's token, which has no views of its own).
func member(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

// shares is whether the caller may share views (searchclient.ShareViews).
func shares(ctx context.Context) bool { return access.Can(ctx, searchclient.ShareViews) }

// mayChange is whether the caller may change v: their own, or a shared one they made or may share views to change.
// One they can't see never reaches here: Postgres keeps it from them.
func mayChange(ctx context.Context, v store.SearchView) bool {
	if v.OwnerKind == OwnerMember || shares(ctx) {
		return true
	}
	m := member(ctx)
	return m != nil && v.CreatedBy != nil && *v.CreatedBy == *m
}

func viewPath(ctx context.Context, id uuid.UUID) string {
	tenant, _ := tenancy.FromContext(ctx)
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/views/" + typeid.ViewID(id).String()
}

type listViewsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Object string `query:"object" maxLength:"200" doc:"Only the views of this object's list, by its key." example:"example.note"`
}

type viewsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []View `nullable:"false"`
}

// listKey is where a page of views ends: the last one's creation and ID.
type listKey struct {
	At time.Time `json:"a"`
	ID uuid.UUID `json:"i"`
}

func (s *Service) listViews(ctx context.Context, in *listViewsInput) (*viewsOutput, error) {
	var after listKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListViewsParams{RowLimit: in.Fetch()}
	if in.Object != "" {
		params.Object = &in.Object
	}
	if ok {
		params.AfterAt, params.AfterID = &after.At, after.ID
	}
	var rows []store.SearchView
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListViews(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(v store.SearchView) any {
		return listKey{At: v.CreatedAt, ID: v.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]View, 0, len(rows))
	for _, v := range rows {
		out = append(out, toView(v))
	}
	return &viewsOutput{Link: link, Body: out}, nil
}

// createViewBody is a view to make.
type createViewBody struct {
	ID         *typeid.ViewID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to make it safely from a queue." example:"view_01kc54x3swfmn9p7jcbnq7z2mv"`
	Object     string         `json:"object" minLength:"1" maxLength:"200" doc:"The object whose records it lists, by key (GET /workspaces/{workspaceId}/objects)." example:"example.note"`
	Name       string         `json:"name" minLength:"1" maxLength:"100" doc:"What it's called." example:"Open, mine"`
	OwnerKind  string         `json:"owner_kind,omitempty" required:"false" enum:"member,team,workspace" doc:"Whose it is: member, your own, when left out; team or workspace if you may share views." example:"member"`
	TeamID     *typeid.TeamID `json:"team_id,omitempty" required:"false" doc:"The team whose it is, one you're in: only, and always, for owner_kind team." example:"team_01kc54x3swfmn9p7jcbnq7z2mv"`
	Definition Definition     `json:"definition" doc:"What it shows, and how."`
}

type createViewInput struct {
	httpapi.InWorkspace
	Body createViewBody
}

func (s *Service) createView(ctx context.Context, in *createViewInput) (*createdViewOutput, error) {
	b := in.Body
	if b.OwnerKind == "" {
		b.OwnerKind = OwnerMember
	}
	owner, err := ownerOf(ctx, b.OwnerKind, b.TeamID, "body")
	if err != nil {
		return nil, err
	}
	def, err := s.check(ctx, b.Object, b.Definition, "body.definition")
	if err != nil {
		return nil, err
	}
	return s.insert(ctx, b.ID, b.Object, b.Name, b.OwnerKind, owner, def)
}

// ownerOf is the owner_id of a view owned as kind, for teamID when it's a team's, or what's wrong with it, at body:
// a view of one's own needs a person; a shared one, views:share; a team's, a team the caller is in.
func ownerOf(ctx context.Context, kind string, teamID *typeid.TeamID, body string) (*uuid.UUID, error) {
	if kind != OwnerTeam && teamID != nil {
		return nil, httpapi.Invalid(body+".team_id", "is only for a team's view: leave it out, or set owner_kind "+
			"to team")
	}
	switch kind {
	case OwnerMember:
		m := member(ctx)
		if m == nil {
			return nil, huma.Error403Forbidden("A view of your own is a member's: make it signed in as one.")
		}
		return m, nil
	case OwnerTeam, OwnerWorkspace:
		if !shares(ctx) {
			return nil, huma.Error403Forbidden(access.Refusal(searchclient.ShareViews))
		}
	}
	if kind == OwnerWorkspace {
		return nil, nil //nolint:nilnil // the workspace's view has no owner_id
	}
	if teamID == nil {
		return nil, httpapi.Invalid(body+".team_id", "is required for a team's view")
	}
	team := teamID.UUID()
	if a, _ := access.FromContext(ctx); !slices.Contains(a.Teams, team) {
		return nil, httpapi.Invalid(body+".team_id", "is a team you're in, or one below it")
	}
	return &team, nil
}

// insert makes a view, by the client's ID when it sent one: the same ID and body again answers the view it made.
func (s *Service) insert(ctx context.Context, clientID *typeid.ViewID, object, name, ownerKind string,
	owner *uuid.UUID, def []byte) (*createdViewOutput, error) {
	id := uuid.NewV7()
	if clientID != nil {
		if err := httpapi.CheckClientID(clientID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = clientID.UUID()
	}
	digest, err := httpapi.CreateDigest(map[string]any{"object": object, "name": name, "owner_kind": ownerKind,
		"owner": owner, "definition": jsontext.Value(def)})
	if err != nil {
		return nil, err
	}
	var v store.SearchView
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		n, err := q.InsertView(ctx, store.InsertViewParams{ID: id, Object: object, OwnerKind: ownerKind,
			OwnerID: owner, Name: name, Definition: def, CreatedBy: member(ctx), CreateDigest: digest})
		if err != nil {
			return err
		}
		v, err = q.GetView(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken() // another's, which the caller doesn't see
		}
		if err != nil {
			return err
		}
		if n == 0 {
			// The client's ID again: what it made, if this is what made it.
			if !bytes.Equal(v.CreateDigest, digest) || v.DeletedAt != nil {
				return httpapi.IDTaken()
			}
			status = http.StatusOK
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &createdViewOutput{Status: status, Location: viewPath(ctx, v.ID), ETag: etag(v.Version),
		Body: toView(v)}, nil
}

// check is d, checked against object's definition in the request's workspace and the caller's access, as it's stored:
// its filter and sort as the object's list will check them (filter.CheckQuery), its columns, grouping and layout each
// naming a field of the object that fits. Every problem is 422, at its place under at.
func (s *Service) check(ctx context.Context, object string, d Definition, at string) ([]byte, error) {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	if s.objects == nil {
		return nil, httpapi.Unavailable("Views can't be saved here: objects' definitions can't be reached.")
	}
	sc, err := s.objects.Schema(ctx, tenant, object)
	if errors.Is(err, objectsclient.ErrNoObject) {
		return nil, httpapi.Invalid(strings.TrimSuffix(at, ".definition")+".object", "is one of the workspace's "+
			"objects, by key")
	}
	if err != nil {
		return nil, err
	}
	a, _ := access.FromContext(ctx)
	if len(d.Filter.Raw) == 0 || d.Filter.Raw.Kind() == 'n' {
		d.Filter.Raw = jsontext.Value(`{"and":[]}`)
	}
	if err := filter.CheckQuery(filter.Definition{Object: sc.Object, Prefix: sc.Prefix}, a,
		filter.Query{Filter: d.Filter, Sort: d.Sort, TimeZone: d.TimeZone},
		func(path string) string { return at + "." + path }); err != nil {
		return nil, err
	}
	if d.Columns == nil {
		d.Columns = []Column{}
	}
	if d.Layout.Type == "" {
		d.Layout.Type = "list"
	}
	if d.GroupBy != nil && d.GroupBy.By == "" && isDate(field(sc.Object, d.GroupBy.Field)) {
		d.GroupBy.By = "day"
	}
	if err := checkLayout(sc.Object, d, at); err != nil {
		return nil, err
	}
	if err := d.Filter.Raw.Canonicalize(jsontext.CanonicalizeRawInts(false),
		jsontext.CanonicalizeRawFloats(false)); err != nil {
		return nil, err
	}
	return json.Marshal(d, json.Deterministic(true))
}

// field is the object's field with key, created_at and updated_at among them, or the zero Field.
func field(o fields.Object, key string) fields.Field {
	if f, ok := o.Field(key); ok {
		return f
	}
	for _, f := range filter.System {
		if f.Key == key {
			return f
		}
	}
	return fields.Field{}
}

func isDate(f fields.Field) bool { return f.Type == fields.Date || f.Type == fields.DateTime }

// The types a view groups by, and lays a board, a calendar and a map out by.
var (
	groupable = []fields.Type{fields.Select, fields.Status, fields.Member, fields.Team, fields.Reference, fields.Date,
		fields.DateTime}
	layable = map[string][]fields.Type{
		"board":    {fields.Select, fields.Status},
		"calendar": {fields.Date, fields.DateTime},
		"map":      {fields.Address, fields.GeoPoint},
		"timeline": {fields.Date, fields.DateTime},
	}
)

// checkLayout is 422 for a column, a grouping or a layout naming a field the object doesn't have, or one of a type it
// can't be laid out by. An archived field is refused: a view naming one is saved before it goes, and kept.
func checkLayout(o fields.Object, d Definition, at string) error {
	var problems []error
	bad := func(where, msg string) {
		problems = append(problems, &huma.ErrorDetail{Location: at + where, Message: msg})
	}
	known := func(key string) (fields.Field, bool) {
		f := field(o, key)
		return f, f.Key != "" && !f.Archived
	}
	if len(d.Columns) > MaxColumns {
		bad(".columns", "has at most "+strconv.Itoa(MaxColumns)+" columns")
	}
	seen := map[string]bool{}
	for i, c := range d.Columns {
		where := ".columns[" + strconv.Itoa(i) + "]"
		if _, ok := known(c.Field); !ok {
			bad(where+".field", "is one of the object's fields")
		}
		if seen[c.Field] {
			bad(where+".field", "is shown once")
		}
		seen[c.Field] = true
		if c.Width < 0 || c.Width > MaxWidth {
			bad(where+".width", "is 0 to "+strconv.Itoa(MaxWidth))
		}
	}
	if g := d.GroupBy; g != nil {
		f, ok := known(g.Field)
		switch {
		case !ok:
			bad(".group_by.field", "is one of the object's fields")
		case !slices.Contains(groupable, f.Type):
			bad(".group_by.field", "is a select, status, member, team or reference field, or a date")
		case !isDate(f) && g.By != "":
			bad(".group_by.by", "is only for a date")
		}
	}
	l := d.Layout
	if l.Type == "list" {
		if l.Field != "" || l.EndField != "" {
			bad(".layout.field", "is nothing for a list")
		}
	} else {
		if f, ok := known(l.Field); !ok || !slices.Contains(layable[l.Type], f.Type) {
			bad(".layout.field", map[string]string{
				"board": "is a select or status field", "calendar": "is a date", "map": "is an address or a point",
				"timeline": "is a date",
			}[l.Type])
		}
		switch {
		case l.EndField == "" && l.Type == "timeline":
			bad(".layout.end_field", "is required for a timeline: where each bar ends")
		case l.EndField != "" && l.Type != "timeline" && l.Type != "calendar":
			bad(".layout.end_field", "is only for a calendar or a timeline")
		case l.EndField != "":
			if f, ok := known(l.EndField); !ok || !isDate(f) {
				bad(".layout.end_field", "is a date")
			}
		}
	}
	if len(problems) > 0 {
		return httpapi.NewError(http.StatusUnprocessableEntity, "validation failed", problems...)
	}
	return nil
}

func (s *Service) getView(ctx context.Context, in *ViewInput) (*viewOutput, error) {
	v, err := s.view(ctx, in.ViewID)
	if err != nil {
		return nil, err
	}
	return &viewOutput{ETag: etag(v.Version), Body: toView(v)}, nil
}

// view is the view the caller sees with id, not deleted, or 404.
func (s *Service) view(ctx context.Context, id typeid.ViewID) (store.SearchView, error) {
	var v store.SearchView
	err := s.run(ctx, func(q *store.Queries) (err error) {
		v, err = q.GetView(ctx, id.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && v.DeletedAt != nil {
		return v, errNoView
	}
	return v, err
}

type updateViewInput struct {
	ViewInput
	offline.IfMatch
	Body struct {
		Name       httpapi.Patch[string]        `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"What it's called." example:"Open, mine"`
		OwnerKind  httpapi.Patch[string]        `json:"owner_kind" required:"false" enum:"member,team,workspace" doc:"Whose it is: member for your own; team or workspace, if you may share views." example:"workspace"`
		TeamID     httpapi.Patch[typeid.TeamID] `json:"team_id" required:"false" doc:"The team whose it is, one you're in: with owner_kind team." example:"team_01kc54x3swfmn9p7jcbnq7z2mv"`
		Definition httpapi.Patch[Definition]    `json:"definition" required:"false" doc:"What it shows, and how, replacing what it has."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateView(ctx context.Context, in *updateViewInput) (*viewOutput, error) {
	b := in.Body
	for name, null := range map[string]bool{"name": b.Name.Sent && b.Name.Null,
		"owner_kind": b.OwnerKind.Sent && b.OwnerKind.Null, "definition": b.Definition.Sent && b.Definition.Null} {
		if null {
			return nil, httpapi.Invalid("body."+name, "is required")
		}
	}
	var cur store.SearchView
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		cur, err = q.GetView(ctx, in.ViewID.UUID())
		return err
	}); errors.Is(err, pgx.ErrNoRows) || err == nil && cur.DeletedAt != nil {
		return nil, errNoView
	} else if err != nil {
		return nil, err
	}
	// Checked before the write's transaction, which asks the objects service nothing.
	def := cur.Definition
	if b.Definition.Set() {
		var err error
		if def, err = s.check(ctx, cur.Object, b.Definition.Value, "body.definition"); err != nil {
			return nil, err
		}
	}
	var v store.SearchView
	err := s.run(ctx, func(q *store.Queries) error {
		cur, err := q.LockView(ctx, in.ViewID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoView
		}
		if err != nil {
			return err
		}
		if !mayChange(ctx, cur) {
			return huma.Error403Forbidden("A shared view is changed by its maker, or by whoever may share views.")
		}
		if err := in.Check(cur.Version); err != nil {
			return err
		}
		name, kind, owner := cur.Name, cur.OwnerKind, cur.OwnerID
		if b.Name.Set() {
			name = b.Name.Value
		}
		if b.OwnerKind.Set() || b.TeamID.Sent {
			if b.OwnerKind.Set() {
				kind = b.OwnerKind.Value
			}
			var team *typeid.TeamID
			switch {
			case b.TeamID.Set():
				team = &b.TeamID.Value
			case !b.TeamID.Sent && kind == OwnerTeam && cur.OwnerKind == OwnerTeam && owner != nil:
				team = new(typeid.TeamID(*owner))
			}
			if owner, err = ownerOf(ctx, kind, team, "body"); err != nil {
				return err
			}
		}
		v, err = q.UpdateView(ctx, store.UpdateViewParams{ID: cur.ID, Name: name, Definition: def, OwnerKind: kind,
			OwnerID: owner})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &viewOutput{ETag: etag(v.Version), Body: toView(v)}, nil
}

func (s *Service) deleteView(ctx context.Context, in *ViewInput) (*struct{}, error) {
	err := s.run(ctx, func(q *store.Queries) error {
		cur, err := q.LockView(ctx, in.ViewID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // gone already, never there, or not the caller's to see: 204 alike
		}
		if err != nil {
			return err
		}
		if !mayChange(ctx, cur) {
			return huma.Error403Forbidden("A shared view is deleted by its maker, or by whoever may share views.")
		}
		return q.DeleteView(ctx, cur.ID)
	})
	return nil, err
}

type copyViewInput struct {
	ViewInput
	Body struct {
		ID   *typeid.ViewID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to make it safely from a queue." example:"view_01kc54x3swfmn9p7jcbnq7z2mv"`
		Name string         `json:"name,omitempty" required:"false" maxLength:"100" doc:"What the copy's called: the original's name when left out." example:"Open, mine"`
	}
}

// copyView makes a view of the caller's own from one they see, its definition as it is. It's checked again, against
// the object's fields now and the caller's access: a copy is saved as any view is.
func (s *Service) copyView(ctx context.Context, in *copyViewInput) (*createdViewOutput, error) {
	orig, err := s.view(ctx, in.ViewID)
	if err != nil {
		return nil, err
	}
	owner, err := ownerOf(ctx, OwnerMember, nil, "body")
	if err != nil {
		return nil, err
	}
	var d Definition
	if err := json.Unmarshal(orig.Definition, &d); err != nil {
		return nil, err
	}
	def, err := s.check(ctx, orig.Object, d, "body.definition")
	if err != nil {
		return nil, err
	}
	name := in.Body.Name
	if name == "" {
		name = orig.Name
	}
	return s.insert(ctx, in.Body.ID, orig.Object, name, OwnerMember, owner, def)
}

type viewChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type viewChangesOutput struct {
	Link string `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []View `nullable:"false"`
}

func (s *Service) viewChanges(ctx context.Context, in *viewChangesInput) (*viewChangesOutput, error) {
	var from offline.Cursor
	if _, err := in.After(ctx, &from); err != nil {
		return nil, err
	}
	var rows []store.SearchView
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ViewChanges(ctx, store.ViewChangesParams{Xact: strconv.FormatUint(from.Xact, 10),
			AfterID: from.ID, RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := offline.Feed(ctx, in.Page, from, rows, func(v store.SearchView) offline.Cursor {
		x, _ := strconv.ParseUint(v.ChangedXact, 10, 64)
		return offline.Cursor{Xact: x, ID: v.ID}
	}, toView)
	if err != nil {
		return nil, err
	}
	return &viewChangesOutput{Link: link, Body: out}, nil
}

type viewRecordsInput struct {
	ViewInput
	httpapi.Page
	Count bool `query:"count" doc:"Whether to answer the total in Total-Count, 10000+ beyond 10,000." example:"true"`
}

type viewRecordsOutput struct {
	Link       string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	TotalCount string   `header:"Total-Count" doc:"How many records match, when count=true: 10000+ beyond 10,000."`
	Body       []Record `nullable:"false"`
}

// cursorOf is the cursor in a list's Link, its next page's.
var cursorOf = regexp.MustCompile(`<([^>]*)>;\s*rel="next"`)

// viewRecords runs a view: its object's list, by QUERY with the view's filter, sort and time zone, as the caller,
// through the owner. The list's page is the answer, its next page's cursor carried into this one's Link, so paging
// stays on the view, and the list's refusal is the view's.
func (s *Service) viewRecords(ctx context.Context, in *viewRecordsInput) (*viewRecordsOutput, error) {
	v, err := s.view(ctx, in.ViewID)
	if err != nil {
		return nil, err
	}
	if s.lists == nil {
		return nil, httpapi.Unavailable("A view's records can't be listed in this process: the API isn't here.")
	}
	var d Definition
	if err := json.Unmarshal(v.Definition, &d); err != nil {
		return nil, err
	}
	body, err := json.Marshal(filter.Query{Filter: d.Filter, Sort: d.Sort, TimeZone: d.TimeZone})
	if err != nil {
		return nil, err
	}
	q := url.Values{"limit": {strconv.Itoa(in.Limit)}}
	if in.Cursor != "" {
		q.Set("cursor", in.Cursor)
	}
	if in.Count {
		q.Set("count", "true")
	}
	tenant, _ := tenancy.FromContext(ctx)
	res, err := s.lists.ListAs(ctx, v.Object, tenant, q, body)
	if err != nil {
		if errors.Is(err, filter.ErrNoList) {
			return nil, huma.Error409Conflict("This view's object has no list to run it through yet.")
		}
		return nil, err
	}
	if res.Status != http.StatusOK {
		return nil, passOn(res.Status, res.Body)
	}
	var records []Record
	if err := json.Unmarshal(res.Body, &records); err != nil {
		return nil, err
	}
	if records == nil {
		records = []Record{}
	}
	out := &viewRecordsOutput{TotalCount: res.Header.Get("Total-Count"), Body: records}
	if m := cursorOf.FindStringSubmatch(res.Header.Get("Link")); m != nil {
		if u, err := url.Parse(m[1]); err == nil && u.Query().Get("cursor") != "" {
			next := url.Values{"cursor": {u.Query().Get("cursor")}, "limit": {strconv.Itoa(in.Limit)}}
			if in.Count {
				next.Set("count", "true")
			}
			out.Link = httpapi.PageLink(ctx, "", next)
		}
	}
	return out, nil
}

// passed is a refusal from the object's list, passed on as it was: its status, message and fields.
type passed struct {
	status  int
	Message string              `json:"message"`
	Errors  map[string][]string `json:"errors,omitempty"`
}

func (e *passed) Error() string  { return e.Message }
func (e *passed) GetStatus() int { return e.status }

// passOn is the list's refusal as the view's: a 4xx as it said it, anything else a failure of ours.
func passOn(status int, body []byte) error {
	if status < http.StatusBadRequest || status >= http.StatusInternalServerError {
		return errors.New("search: the object's list answered " + strconv.Itoa(status))
	}
	e := &passed{status: status}
	if err := json.Unmarshal(body, e); err != nil || e.Message == "" {
		e.Message = http.StatusText(status)
	}
	return e
}
