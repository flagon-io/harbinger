package scheduling

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/calendar"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/scheduling/internal/store"
)

func (s *Service) registerResources(api huma.API) {
	tags := []string{"Scheduling"}
	read, write := auth.Workspace(scope.ResourcesRead), auth.Workspace(scope.ResourcesWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-resource", Method: http.MethodPost, Path: resources, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("scheduling.resource:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated,
		Summary:       "Add a resource",
		Description: "Adds something the workspace books: a member who does the work (a technician: send their " +
			"`user_id`), or equipment or a room. Its `calendar` says when it's open: weekly local hours in an IANA " +
			"zone, and exceptions by date; open slots are found only in those hours. A member has one resource at " +
			"most. `skills` say what it can do, `licenses` what it may do while each is valid (each grants a skill), " +
			"and `home` where a route planned for it starts and ends. Send `id` to give it the ID you made (a `resource_` TypeID over a UUIDv7): the same create sent " +
			"again answers 200 with it, changing nothing, and an ID taken by anything else is 409. Answers 201 with " +
			"the resource. Send an `Idempotency-Key` to retry safely.",
	}), s.createResource)
	huma.Register(api, huma.Operation{
		OperationID: "list-resources", Method: http.MethodGet, Path: resources, Tags: tags, Security: read,
		Extensions: httpapi.Permission("scheduling.resource:read", httpapi.Tool()),
		Summary:    "List resources",
		Description: "The workspace's resources by name, a page at a time, with each one's working calendar. `q` " +
			"keeps those whose name has it, case aside (to find \"Sam\"), `user_id` the member's own, and `active` " +
			"those that can be booked or not. Reads only; changes nothing.",
	}, s.listResources)
	huma.Register(api, huma.Operation{
		OperationID: "get-resource", Method: http.MethodGet, Path: resources + "/{resourceId}", Tags: tags,
		Extensions: httpapi.Permission("scheduling.resource:read", httpapi.Tool()),
		Security:   read,
		Summary:    "Get a resource",
		Description: "One of the workspace's resources, with its working calendar and the `version` to send in " +
			"`If-Match`. Any other, another workspace's included, is 404. Reads only; changes nothing.",
	}, s.getResource)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-resource", Method: http.MethodPatch, Path: resources + "/{resourceId}", Tags: tags,
		Extensions: httpapi.Permission("scheduling.resource:edit", httpapi.Tool()),
		Security:   write,
		Summary:    "Change a resource",
		Description: "Changes only the fields sent, as a JSON merge patch. A `calendar` sent replaces the whole " +
			"calendar (its zone, weekly hours and exceptions); bookings already made stay where they are, even " +
			"outside the new hours. `active` false stops it being offered for new bookings; `user_id` null unlinks " +
			"the member. `skills` and `licenses` sent replace the whole list; `home` null clears it. Send `If-Match` with the version you saw to be refused (412) if it changed since, and an " +
			"`Idempotency-Key` to retry safely. Answers with the resource.",
	}), s.updateResource)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-resource", Method: http.MethodDelete, Path: resources + "/{resourceId}", Tags: tags,
		Extensions: httpapi.Permission("scheduling.resource:delete", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusNoContent,
		Summary: "Delete a resource",
		Description: "Deletes a resource with no bookings still to come: one that has some is 409, so move or " +
			"cancel them first, or set `active` false instead. Its past bookings stay. Idempotent: one already " +
			"gone is 204 too. Send `If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.deleteResource)
	huma.Register(api, huma.Operation{
		OperationID: "list-resource-changes", Method: http.MethodGet, Path: resources + "/changes", Tags: tags,
		Extensions: httpapi.Permission("scheduling.resource:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Security:   read,
		Summary:    "List what changed in the resources",
		Description: "Every resource made, changed or deleted since the cursor, in the order the changes happened, " +
			"each once, as it is now: one deleted is its tombstone, with `deleted_at` set. For keeping a copy, as a " +
			"device offline does: start with no cursor, then follow `Link`, on every page: an empty page means " +
			"you're caught up. Reads only; changes nothing.",
	}, s.resourceChanges)
}

// Resource is something a workspace books.
type Resource struct {
	ID        typeid.ResourceID `json:"id" doc:"The resource's ID."`
	Name      string            `json:"name" doc:"Its name, as people know it." example:"Morgan Hale"`
	UserID    *typeid.UserID    `json:"user_id" nullable:"true" doc:"The member it is, for a person; null for equipment or a room."`
	Calendar  calendar.Calendar `json:"calendar" doc:"When it's open: weekly local hours in its zone, and exceptions by date."`
	Active    bool              `json:"active" doc:"Whether it can be booked: an inactive one keeps its bookings, but isn't offered." example:"true"`
	Skills    []string          `json:"skills" nullable:"false" doc:"What it can do: a job needing a skill goes only to a resource with it." example:"[\"ladder\",\"lift_certified\"]"`
	Licenses  []License         `json:"licenses" nullable:"false" doc:"Its licenses for regulated work: each grants its skill while it's valid."`
	Home      *offline.Point    `json:"home" doc:"Where a route planned for it starts and ends, such as a technician's home; null for the territory's depot."`
	Version   int32             `json:"version" doc:"How many times it's been written: 1 when made. Send it in If-Match." example:"1"`
	CreatedAt time.Time         `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt time.Time         `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

// ResourceChange is one entry in the resources' changes feed: a resource as it is now, or, with deleted_at set, the
// tombstone of one deleted.
type ResourceChange struct {
	Resource
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it was deleted, in UTC, for a tombstone: drop your copy. Null otherwise." example:"2026-12-09T16:00:00Z"`
}

func toResource(r store.SchedulingResource) (Resource, error) {
	out := Resource{ID: typeid.ResourceID(r.ID), Name: r.Name, Active: r.Active, Version: r.Version,
		Skills: r.Skills, Home: home(r.HomeLongitude, r.HomeLatitude), CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC()}
	if out.Skills == nil {
		out.Skills = []string{}
	}
	if err := json.Unmarshal(r.Licenses, &out.Licenses); err != nil {
		return out, err
	}
	if out.Licenses == nil {
		out.Licenses = []License{}
	}
	if r.UserID != nil {
		u := typeid.UserID(*r.UserID)
		out.UserID = &u
	}
	if err := json.Unmarshal(r.Calendar, &out.Calendar); err != nil {
		return out, err
	}
	if out.Calendar.Weekly == nil {
		out.Calendar.Weekly = map[string][]calendar.Hours{}
	}
	if out.Calendar.Exceptions == nil {
		out.Calendar.Exceptions = []calendar.Exception{}
	}
	return out, nil
}

// checkCalendar checks a calendar, answering it as stored.
func checkCalendar(field string, c calendar.Calendar) ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, httpapi.Invalid(field, err.Error())
	}
	return json.Marshal(c, json.Deterministic(true))
}

type createResourceInput struct {
	httpapi.InWorkspace
	Body resourceBody
}

type resourceBody struct {
	ID       *typeid.ResourceID `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a resource_ TypeID over a UUIDv7. One is made if it's left out."`
	Name     string             `json:"name" minLength:"1" maxLength:"200" doc:"Its name, 1 to 200 characters." example:"Morgan Hale"`
	UserID   *typeid.UserID     `json:"user_id,omitempty" required:"false" doc:"The member it is, for a person."`
	Calendar calendar.Calendar  `json:"calendar" doc:"When it's open: weekly local hours in an IANA zone, and exceptions by date."`
	Active   *bool              `json:"active,omitempty" required:"false" doc:"Whether it can be booked: true unless it says." example:"true"`
	Skills   []string           `json:"skills,omitempty" required:"false" maxItems:"50" doc:"What it can do: lowercase letters, digits, _ and -." example:"[\"ladder\"]"`
	Licenses []License          `json:"licenses,omitempty" required:"false" maxItems:"50" doc:"Its licenses for regulated work, each granting a skill while it's valid."`
	Home     *offline.Point     `json:"home,omitempty" required:"false" doc:"Where a route planned for it starts and ends; the territory's depot when left out."`
}

type resourceOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The resource's version, quoted: send it in If-Match."`
	Body   Resource
}

type resourceInput struct {
	httpapi.InWorkspace
	ResourceID typeid.ResourceID `path:"resourceId" doc:"The resource's ID."`
}

type writeResourceInput struct {
	httpapi.InWorkspace
	ResourceID typeid.ResourceID `path:"resourceId" doc:"The resource's ID."`
	httpapi.Precondition
}

type updateResourceInput struct {
	httpapi.InWorkspace
	ResourceID typeid.ResourceID `path:"resourceId" doc:"The resource's ID."`
	httpapi.Precondition
	Body struct {
		Name     httpapi.Patch[string]        `json:"name" required:"false" minLength:"1" maxLength:"200" doc:"Its name." example:"Morgan Hale"`
		UserID   httpapi.Patch[string]        `json:"user_id" required:"false" doc:"The member it is (a user_ TypeID), or null to unlink them." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
		Calendar *calendar.Calendar           `json:"calendar,omitempty" required:"false" doc:"Its whole working calendar, replacing the one it has."`
		Active   httpapi.Patch[bool]          `json:"active" required:"false" doc:"Whether it can be booked." example:"false"`
		Skills   httpapi.Patch[[]string]      `json:"skills" required:"false" maxItems:"50" doc:"What it can do, replacing the list; null or [] for none." example:"[\"ladder\"]"`
		Licenses httpapi.Patch[[]License]     `json:"licenses" required:"false" maxItems:"50" doc:"Its licenses, replacing the list; null or [] for none."`
		Home     httpapi.Patch[offline.Point] `json:"home" required:"false" doc:"Where a route planned for it starts and ends; null for the territory's depot."`
	} `contentType:"application/merge-patch+json"`
}

type listResourcesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Active string `query:"active" enum:"true,false" doc:"Only those that can be booked (true), or only those that can't (false)." example:"true"`
	UserID string `query:"user_id" doc:"Only the member's own resource: a user_ TypeID." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Q      string `query:"q" maxLength:"200" doc:"Only those whose name has this in it, case aside." example:"morgan"`
}

type listResourcesOutput struct {
	Link string     `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Resource `nullable:"false"`
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type resourceChangesOutput struct {
	Link string           `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []ResourceChange `nullable:"false"`
}

var errResourceTaken = huma.Error409Conflict("That member already has a resource. Change theirs instead.")

func (s *Service) createResource(ctx context.Context, in *createResourceInput) (*resourceOutput, error) {
	b := in.Body
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return nil, httpapi.Invalid("body.name", "is required")
	}
	cal, err := checkCalendar("body.calendar", b.Calendar)
	if err != nil {
		return nil, err
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	params := store.CreateResourceParams{Name: name, Calendar: cal, Active: b.Active == nil || *b.Active,
		CreateDigest: digest, CreatedBy: who(ctx)}
	if params.Skills, err = checkSkills("body.skills", b.Skills); err != nil {
		return nil, err
	}
	if params.Licenses, err = checkLicenses("body.licenses", b.Licenses); err != nil {
		return nil, err
	}
	if b.Home != nil {
		params.HomeLongitude, params.HomeLatitude = &b.Home.Longitude, &b.Home.Latitude
	}
	if b.UserID != nil {
		u := b.UserID.UUID()
		params.UserID = &u
	}
	if b.ID != nil {
		id := b.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
		params.ID = &id
	}
	status := http.StatusCreated
	var row store.SchedulingResource
	err = s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err = q.CreateResource(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is taken: by this create sent before, which answers with the resource as it is, or by another.
			have, err := q.ResourceDigest(ctx, *params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(have, digest) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			if row, err = q.GetResource(ctx, *params.ID); errors.Is(err, pgx.ErrNoRows) {
				return httpapi.IDTaken()
			}
			status = http.StatusOK
			return err
		}
		return err
	})
	if isConstraint(err, "resources_tenant_id_user_id_idx") {
		return nil, errResourceTaken
	}
	if err != nil {
		return nil, err
	}
	return s.resourceAnswer(status, row)
}

func (s *Service) resourceAnswer(status int, row store.SchedulingResource) (*resourceOutput, error) {
	r, err := toResource(row)
	if err != nil {
		return nil, err
	}
	return &resourceOutput{Status: status, ETag: httpapi.VersionTag(r.Version), Body: r}, nil
}

// resourceKey is where a page of resources starts: after this name, case aside, and ID.
type resourceKey struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

func (s *Service) listResources(ctx context.Context, in *listResourcesInput) (*listResourcesOutput, error) {
	var after resourceKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListResourcesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	if in.Active != "" {
		active := in.Active == "true"
		params.Active = &active
	}
	if in.UserID != "" {
		u, err := typeid.Decode("user", in.UserID)
		if err != nil {
			return nil, httpapi.Invalid("query.user_id", "must be a user_ TypeID")
		}
		params.UserID = &u
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Query = &q
	}
	var rows []store.SchedulingResource
	err = s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListResources(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.SchedulingResource) any {
		return resourceKey{Name: strings.ToLower(r.Name), ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Resource, 0, len(rows))
	for _, r := range rows {
		res, err := toResource(r)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return &listResourcesOutput{Link: link, Body: out}, nil
}

func (s *Service) getResource(ctx context.Context, in *resourceInput) (*resourceOutput, error) {
	var row store.SchedulingResource
	err := s.run(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetResource(ctx, in.ResourceID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.resourceAnswer(http.StatusOK, row)
}

func (s *Service) updateResource(ctx context.Context, in *updateResourceInput) (*resourceOutput, error) {
	b := in.Body
	params := store.UpdateResourceParams{ID: in.ResourceID.UUID(), UpdatedBy: who(ctx)}
	if (b.Name.Sent && b.Name.Null) || (b.Active.Sent && b.Active.Null) {
		return nil, httpapi.Invalid("body", "name and active can't be cleared")
	}
	if b.Name.Set() {
		name := strings.TrimSpace(b.Name.Value)
		if name == "" {
			return nil, httpapi.Invalid("body.name", "is required")
		}
		params.Name = &name
	}
	if b.UserID.Sent {
		params.ClearUserID = b.UserID.Null
		if b.UserID.Set() {
			u, err := typeid.Decode("user", b.UserID.Value)
			if err != nil {
				return nil, httpapi.Invalid("body.user_id", "must be a user_ TypeID")
			}
			params.UserID = &u
		}
	}
	if b.Calendar != nil {
		cal, err := checkCalendar("body.calendar", *b.Calendar)
		if err != nil {
			return nil, err
		}
		params.Calendar = cal
	}
	if b.Active.Set() {
		params.Active = &b.Active.Value
	}
	if b.Skills.Sent {
		skills, err := checkSkills("body.skills", b.Skills.Value)
		if err != nil {
			return nil, err
		}
		params.Skills = skills
	}
	if b.Licenses.Sent {
		licenses, err := checkLicenses("body.licenses", b.Licenses.Value)
		if err != nil {
			return nil, err
		}
		params.Licenses = licenses
	}
	if b.Home.Sent {
		params.ClearHome = b.Home.Null
		if b.Home.Set() {
			params.HomeLongitude, params.HomeLatitude = &b.Home.Value.Longitude, &b.Home.Value.Latitude
		}
	}
	var row store.SchedulingResource
	err := s.write(ctx, in.Precondition, func(q *store.Queries) (int32, error) {
		return q.LockResource(ctx, in.ResourceID.UUID())
	}, func(q *store.Queries) (err error) {
		row, err = q.UpdateResource(ctx, params)
		return err
	})
	if isConstraint(err, "resources_tenant_id_user_id_idx") {
		return nil, errResourceTaken
	}
	if err != nil {
		return nil, err
	}
	return s.resourceAnswer(http.StatusOK, row)
}

func (s *Service) deleteResource(ctx context.Context, in *writeResourceInput) (*struct{}, error) {
	id := in.ResourceID.UUID()
	err := s.write(ctx, in.Precondition, func(q *store.Queries) (int32, error) {
		return q.LockResource(ctx, id)
	}, func(q *store.Queries) error {
		n, err := q.CountResourceBookings(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return huma.Error409Conflict("It has bookings still to come. Move or cancel them first, or set " +
				"active to false to stop new ones.")
		}
		_, err = q.DeleteResource(ctx, store.DeleteResourceParams{ID: id, UpdatedBy: who(ctx)})
		return err
	})
	if errors.Is(err, errNotFound) {
		return nil, nil // idempotent: already gone, never there, or another workspace's, alike
	}
	return nil, err
}

func (s *Service) resourceChanges(ctx context.Context, in *changesInput) (*resourceChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ResourceChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.SchedulingResource
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err = q.ResourceChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.SchedulingResource) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]ResourceChange, 0, len(rows))
	for _, r := range rows {
		res, err := toResource(r)
		if err != nil {
			return nil, err
		}
		out = append(out, ResourceChange{Resource: res, DeletedAt: r.DeletedAt})
	}
	return &resourceChangesOutput{Link: link, Body: out}, nil
}
