package tenants

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Teams are a workspace's named groups of its members (docs/engineering/workspaces.md#teams). Every member sees them
// all, and who's in each. Owners and admins create, change and delete any team and choose who's in it; a team's
// maintainers change its details and choose who's in it, but don't delete it; anyone may leave a team. A team's
// member is always a workspace member: removing someone from the workspace removes them from its teams too, in the
// same statement (the database's team_members_tenant_id_user_id_fkey).

// The roles in a team.
const (
	teamMaintainer = "maintainer"
	teamMember     = "member"
)

func (s *Service) registerTeams(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-teams", Security: auth.User(scope.TeamsRead),
		Extensions: httpapi.AnyMember(httpapi.Extensions(httpapi.AppPage("teams"), httpapi.Tool())),
		Method:     http.MethodGet, Path: "/workspaces/{workspaceId}/teams", Tags: tags,
		Summary: "List a workspace's teams",
		Description: "Every team in the workspace, by name, with how many are in each and the caller's role in it. " +
			"Any member may list them. `q` narrows it to those whose name or slug contains it, however it's cased; " +
			"`slug` to those with these slugs, comma-separated: the way to find a team by its address. A page at a " +
			"time: `limit` of them (25 unless it says, 100 at most), and, when there are more, the next page's URL " +
			"in `Link` (rel=\"next\").",
	}, s.listTeams)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-team", Security: auth.User(scope.TeamsWrite),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/teams", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a team",
		Description: "Creates a team in the workspace, for its owners and admins, with nobody in it yet. Its `slug`, " +
			"its address in the workspace, is made from its name unless one is given, and is unique in the " +
			"workspace: 422 if another team has it. `Location` is its path. Send an `Idempotency-Key` to retry " +
			"safely, or name its `id` (a UUIDv7's), as a client that works offline does: the same `id` again " +
			"answers the team as it is, with 200, when the body is the same too, and 409 when it isn't: a team made " +
			"twice is never two.",
		Extensions: httpapi.Permission("teams:manage", httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}), s.createTeam)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-team", Security: auth.User(scope.TeamsRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/teams/{teamId}", Tags: tags,
		Summary: "Get a team",
		Description: "One of the workspace's teams, by its ID, for any member. To find one by its slug, filter " +
			"the list: `GET /workspaces/{workspaceId}/teams?slug=design`.",
		Extensions: httpapi.AnyMember(httpapi.Tool()),
	}, s.getTeam)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-team", Security: auth.User(scope.TeamsWrite),
		Method: http.MethodPatch, Path: "/workspaces/{workspaceId}/teams/{teamId}", Tags: tags,
		Summary: "Change a team",
		Description: "Changes what's sent, as a JSON merge patch: `name`, `slug` (422 if another team has it) and " +
			"`description` (null removes it), for owners, admins and the team's maintainers; and `parent_id`, the team " +
			"it's in (null: none), for owners and admins, or anyone with `teams:manage`, who hold what the new parent " +
			"and the teams above it grant, since its members will: 403 naming the first they don't. A parent that's " +
			"the team or a team in it, or one that would put a team more than 8 teams deep, is 422. Answers with the team. " +
			"Send its `version` in `If-Match` to change it only as you last saw it: 412 if it has changed since.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}, s.updateTeam)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-team", Security: auth.User(scope.TeamsWrite),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/teams/{teamId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete a team",
		Description: "Deletes the team, for owners and admins: everyone in it stays in the workspace, and the teams " +
			"in it move to its parent. It can't be undone. Send its `version` in `If-Match` to delete it only as you last saw it: 412 if it has changed " +
			"since.",
		Extensions: httpapi.Permission("teams:manage", httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}, s.deleteTeam)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-team-members", Security: auth.User(scope.TeamsRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/teams/{teamId}/members", Tags: tags,
		Summary: "List a team's members",
		Description: "Everyone in the team, by when they were added, oldest first: their name, primary address, " +
			"avatar and role in the team. Any member of the workspace may list them. A page at a time: `limit` of " +
			"them (25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link` " +
			"(rel=\"next\").",
		Extensions: httpapi.AnyMember(httpapi.Tool()),
	}, s.listTeamMembers)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-team-member", Security: auth.User(scope.TeamsWrite),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/teams/{teamId}/members", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Add someone to a team",
		Description: "Adds a member of the workspace (`user_id`) to the team, as a `maintainer` or a `member` (the " +
			"default). Owners, admins and the team's maintainers. Someone who isn't in the workspace, or is in the " +
			"team already, is 422. `Location` is their path in the team. Send an `Idempotency-Key` to retry safely.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}), s.addTeamMember)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-team-member", Security: auth.User(scope.TeamsWrite),
		Method: http.MethodPatch, Path: "/workspaces/{workspaceId}/teams/{teamId}/members/{memberId}", Tags: tags,
		Summary: "Change someone's role in a team",
		Description: "Changes a team member's `role`, maintainer or member, as a JSON merge patch. Owners, admins " +
			"and the team's maintainers. Someone who isn't in the team is 404.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}, s.updateTeamMember)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-team-member", Security: auth.User(scope.TeamsWrite),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/teams/{teamId}/members/{memberId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove someone from a team, or leave it",
		Description: "Takes someone out of the team: owners, admins and the team's maintainers remove anyone, and " +
			"your own ID is leaving it, which anyone in it may do. They stay in the workspace.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}, s.deleteTeamMember)
}

// Team is one of a workspace's teams, as the API shows it, with the caller's role in it.
type Team struct {
	ID          typeid.TeamID  `json:"id" doc:"The team's ID."`
	Slug        string         `json:"slug" doc:"Its address in the workspace: app.useharbinger.com/{workspace}/teams/{slug}. Unique in the workspace." example:"design"`
	Name        string         `json:"name" doc:"Its name, as people see it." example:"Design"`
	Description *string        `json:"description" nullable:"true" doc:"What it's for, or null: none given." example:"Everyone who draws the product."`
	ParentID    *typeid.TeamID `json:"parent_id" nullable:"true" doc:"The team it's in, or null: it's at the top. Its members hold what that team, and every team above it, grants." example:"team_01kc54x3swfmn9p7jcbnq7z2mw"`
	Grants      []RoleGrant    `json:"grants" nullable:"false" doc:"What it grants its members, and those of every team in it, by permission: beside what their role grants, at the widest reach either gives."`
	MemberCount int64          `json:"member_count" doc:"How many are in it." example:"4"`
	Role        *string        `json:"role" nullable:"true" enum:"maintainer,member" doc:"The caller's role in it, or null: they aren't in it." example:"maintainer"`
	CreatedAt   time.Time      `json:"created_at" doc:"When it was created, in UTC." example:"2026-12-08T09:30:00Z"`
	Version     int32          `json:"version" doc:"Its version: 1 as it's made, and one more with each change to it, as its ETag is. Send it in If-Match to change or delete it only as you last saw it: 412 if it has changed since." example:"3"`
}

// TeamMember is someone in a team, as the API shows them.
type TeamMember struct {
	ID        typeid.UserID `json:"id" doc:"Their user ID: their ID in the team's paths, as in the workspace's."`
	Name      *string       `json:"name" nullable:"true" doc:"Their name, once they've given one." example:"Ada Lovelace"`
	Email     string        `json:"email" doc:"Their primary address." example:"ada@example.com"`
	AvatarURL *string       `json:"avatar_url" nullable:"true" format:"uri" doc:"Their picture's URL, or null: none." example:"https://harbingerusercontent.com/avatars/avatar_01kc54x3swfmn9p7jcbnq7z2mw.webp"`
	Role      string        `json:"role" enum:"maintainer,member" doc:"Their role in the team: a maintainer changes it and chooses who's in it." example:"member"`
	AddedAt   time.Time     `json:"added_at" doc:"When they were added to the team, in UTC." example:"2026-12-08T09:30:00Z"`
}

// TeamPath is the path of an operation on one team: exported, so Huma reads it where it is embedded.
type TeamPath struct {
	httpapi.InWorkspace
	TeamID typeid.TeamID `path:"teamId" doc:"The team's ID."`
}

// TeamMemberPath is the path of an operation on one of a team's members.
type TeamMemberPath struct {
	TeamPath
	MemberID typeid.UserID `path:"memberId" doc:"The member's user ID."`
}

type listTeamsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Slug []string `query:"slug" maxItems:"100" doc:"Only the teams with these slugs, comma-separated." example:"design"`
	Q    string   `query:"q" maxLength:"100" doc:"Only the teams whose name or slug contains this, however it's cased." example:"des"`
}

type listTeamsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Team `nullable:"false"`
}

type createTeamInput struct {
	httpapi.InWorkspace
	Body struct {
		ID          *typeid.TeamID `json:"id,omitempty" required:"false" doc:"Its ID, made by the client (a UUIDv7's), for a client that creates while offline; a new one when not given. One the workspace's teams already have is a retry: the team is answered as it is, with 200, when the body is the same, and 409 when it isn't." example:"team_01kc54x3swfmn9p7jcbnq7z2mv"`
		Name        string         `json:"name" minLength:"1" maxLength:"100" doc:"Its name, 1 to 100 characters." example:"Design"`
		Slug        string         `json:"slug,omitempty" required:"false" minLength:"1" maxLength:"100" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$" patternDescription:"lowercase letters and digits, in words joined by single hyphens" doc:"Its address in the workspace, 1 to 100 characters; made from its name when not given." example:"design"`
		Description string         `json:"description,omitempty" required:"false" maxLength:"500" doc:"What it's for, up to 500 characters." example:"Everyone who draws the product."`
	}
}

type updateTeamInput struct {
	TeamPath
	httpapi.Precondition
	Body struct {
		Name        httpapi.Patch[string]        `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"Its new name, 1 to 100 characters." example:"Product design"`
		Slug        httpapi.Patch[string]        `json:"slug" required:"false" minLength:"1" maxLength:"100" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$" patternDescription:"lowercase letters and digits, in words joined by single hyphens" doc:"Its new address in the workspace." example:"product-design"`
		Description httpapi.Patch[string]        `json:"description" required:"false" maxLength:"500" doc:"What it's for, up to 500 characters; null, or empty, removes it." example:"Everyone who draws the product."`
		ParentID    httpapi.Patch[typeid.TeamID] `json:"parent_id" required:"false" doc:"The team to put it in; null takes it out to the top. Owners and admins, or anyone with teams:manage, who hold what that team and those above it grant." example:"team_01kc54x3swfmn9p7jcbnq7z2mw"`
	} `contentType:"application/merge-patch+json"`
}

type deleteTeamInput struct {
	TeamPath
	httpapi.Precondition
}

type teamOutput struct {
	ETag string `header:"ETag" doc:"The team's version, for If-Match."`
	Body Team
}

type createdTeamOutput struct {
	// Status is 201 for a team made, and 200 for a create that finds its team made already.
	Status   int
	Location string `header:"Location" doc:"The team's path."`
	ETag     string `header:"ETag" doc:"The team's version, for If-Match."`
	Body     Team
}

type listTeamMembersInput struct {
	TeamPath
	httpapi.Page
}

type listTeamMembersOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []TeamMember `nullable:"false"`
}

type addTeamMemberInput struct {
	TeamPath
	Body struct {
		UserID typeid.UserID `json:"user_id" doc:"The workspace member to add: their user ID."`
		Role   string        `json:"role,omitempty" required:"false" enum:"maintainer,member" default:"member" doc:"Their role in the team: member unless it says." example:"member"`
	}
}

type updateTeamMemberInput struct {
	TeamMemberPath
	Body struct {
		Role string `json:"role" enum:"maintainer,member" doc:"Their new role in the team." example:"maintainer"`
	} `contentType:"application/merge-patch+json"`
}

type teamMemberOutput struct {
	Location string `header:"Location" doc:"Their path in the team."`
	Body     TeamMember
}

// teamKey is where a page of teams starts after: the last one's (lower(name), ID).
type teamKey struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

var (
	errNoTeam       = huma.Error404NotFound("There's no such team.")
	errNoTeamMember = huma.Error404NotFound("There's no such member of the team.")
)

// inWorkspace is who's asking, and their membership: the edge has already found it, or answered 404.
func inWorkspace(ctx context.Context) (uuid.UUID, auth.Membership, error) {
	user, ok := auth.UserFrom(ctx)
	m, in := auth.MembershipFrom(ctx)
	if !ok || !in {
		return user, m, errSignIn
	}
	return user, m, nil
}

// maintains reports whether a member with membership m, who has callerRole in a team (nil: not in it), may change the
// team's details and choose who's in it.
func maintains(m auth.Membership, callerRole *string) bool {
	return can(m, manageTeams) || callerRole != nil && *callerRole == teamMaintainer
}

// onTeam runs fn in the workspace on its team with this ID, as the caller sees it: 404 when it has none.
func (s *Service) onTeam(ctx context.Context, user uuid.UUID, m auth.Membership, id uuid.UUID,
	fn func(tx pgx.Tx, q *store.Queries, team store.TeamRow) error) error {
	return database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		team, err := q.Team(ctx, store.TeamParams{ID: id, UserID: user})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoTeam
		}
		if err != nil {
			return err
		}
		return fn(tx, q, team)
	})
}

func (s *Service) listTeams(ctx context.Context, in *listTeamsInput) (*listTeamsOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	params := store.TeamsParams{UserID: user, Slugs: in.Slug, RowLimit: in.Fetch()}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Query = &q
	}
	var after teamKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterName, params.AfterID = &after.Name, &after.ID
	}
	var rows []store.TeamsRow
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Teams(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TeamsRow) any {
		return teamKey{Name: r.SortName, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	grants := map[uuid.UUID]map[string]string{}
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		given, err := store.New(tx).TeamsGrants(ctx, ids)
		for _, g := range given {
			if grants[g.TeamID] == nil {
				grants[g.TeamID] = map[string]string{}
			}
			grants[g.TeamID][g.Permission] = g.Reach
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Team, 0, len(rows))
	for _, r := range rows {
		out = append(out, toTeam(store.TeamRow{ID: r.ID, Slug: r.Slug, Name: r.Name, Description: r.Description,
			CreatedAt: r.CreatedAt, Version: r.Version, ParentID: r.ParentID, MemberCount: r.MemberCount,
			CallerRole: r.CallerRole}, toGrants(grants[r.ID])))
	}
	return &listTeamsOutput{Link: link, Body: out}, nil
}

func (s *Service) createTeam(ctx context.Context, in *createTeamInput) (*createdTeamOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	if !can(m, manageTeams) {
		return nil, errForbidden("create teams")
	}
	name := strings.TrimSpace(in.Body.Name)
	if name == "" {
		return nil, invalid("body.name", "is required: 1 to 100 characters")
	}
	slug, field := in.Body.Slug, "body.slug"
	if slug == "" {
		if slug, field = slugFrom(name), "body.name"; slug == "" {
			return nil, invalid("body.slug", "is required: the name has no letters or digits to make one from")
		}
	}
	params := store.CreateTeamParams{Name: name, Slug: slug}
	if d := strings.TrimSpace(in.Body.Description); d != "" {
		params.Description = &d
	}
	if in.Body.ID != nil {
		if err := httpapi.CheckClientID(in.Body.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id := in.Body.ID.UUID()
		params.ID = &id
	}
	var team store.TenantsTeam
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		team, err = createTeam(ctx, tx, m.Workspace, user, params)
		return err
	})
	location := "/workspaces/" + typeid.WorkspaceID(m.Workspace).String() + "/teams/"
	if isTeamIDTaken(err) {
		// The client's retry of a create that was made: the team, as it is, when this create made it.
		if err := s.sameTeamCreate(ctx, m.Workspace, params); err != nil {
			return nil, err
		}
		out, err := s.getTeam(ctx, &TeamPath{InWorkspace: in.InWorkspace, TeamID: *in.Body.ID})
		if err != nil {
			return nil, err
		}
		return &createdTeamOutput{Status: http.StatusOK, Location: location + in.Body.ID.String(),
			ETag: out.ETag, Body: out.Body}, nil
	}
	if isTeamSlugTaken(err) {
		return nil, teamSlugTaken(field)
	}
	if err != nil {
		return nil, err
	}
	return &createdTeamOutput{Status: http.StatusCreated,
		Location: location + typeid.TeamID(team.ID).String(), ETag: httpapi.VersionTag(team.Version),
		Body: toTeam(store.TeamRow{ID: team.ID, Slug: team.Slug, Name: team.Name, Description: team.Description,
			CreatedAt: team.CreatedAt, Version: team.Version}, []RoleGrant{}),
	}, nil
}

// createTeam makes a team in tx's workspace as actor, with its create's digest, and records it: what every team is made
// by, an import's too. A team ID the workspace has already is isTeamIDTaken's error.
func createTeam(ctx context.Context, tx pgx.Tx, workspace, actor uuid.UUID, params store.CreateTeamParams) (
	store.TenantsTeam, error) {
	digest, err := teamDigest(params)
	if err != nil {
		return store.TenantsTeam{}, err
	}
	params.CreateDigest = digest
	team, err := store.New(tx).CreateTeam(ctx, params)
	if err != nil {
		return team, err
	}
	return team, record(ctx, tx, workspace, securitylog.Event{Action: securitylog.TeamCreated, User: actor,
		Subjects: map[string]uuid.UUID{"team_id": team.ID}})
}

// teamDigest is a team's create's fingerprint: what it was made with, whoever sent it.
func teamDigest(p store.CreateTeamParams) ([]byte, error) {
	return httpapi.CreateDigest(struct {
		Name        string  `json:"name"`
		Slug        string  `json:"slug"`
		Description *string `json:"description"`
	}{p.Name, p.Slug, p.Description})
}

// sameTeamCreate is nil when the workspace's team with params' ID was made by this create, and IDTaken's 409 when it
// was another, or made before creates kept their digest.
func (s *Service) sameTeamCreate(ctx context.Context, workspace uuid.UUID, params store.CreateTeamParams) error {
	want, err := teamDigest(params)
	if err != nil {
		return err
	}
	var have []byte
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		have, err = store.New(tx).TeamCreateDigest(ctx, *params.ID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !bytes.Equal(have, want)) {
		return httpapi.IDTaken()
	}
	return err
}

func (s *Service) getTeam(ctx context.Context, in *TeamPath) (*teamOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	id := in.TeamID.UUID()
	var team store.TeamRow
	var grants []RoleGrant
	err = s.onTeam(ctx, user, m, id, func(_ pgx.Tx, q *store.Queries, t store.TeamRow) (err error) {
		team = t
		grants, err = teamGrantList(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &teamOutput{ETag: httpapi.VersionTag(team.Version), Body: toTeam(team, grants)}, nil
}

func (s *Service) updateTeam(ctx context.Context, in *updateTeamInput) (*teamOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	id := in.TeamID.UUID()
	params := store.UpdateTeamParams{ID: id}
	if check {
		params.Expected = &expected
	}
	if in.Body.Name.Sent {
		name := strings.TrimSpace(in.Body.Name.Value)
		if in.Body.Name.Null || name == "" {
			return nil, invalid("body.name", "is required: 1 to 100 characters")
		}
		params.Name = &name
	}
	if in.Body.Slug.Sent {
		if in.Body.Slug.Null {
			return nil, invalid("body.slug", "is required")
		}
		params.Slug = &in.Body.Slug.Value
	}
	if in.Body.Description.Sent {
		params.SetDescription = true
		if d := strings.TrimSpace(in.Body.Description.Value); d != "" {
			params.Description = &d
		}
	}
	var parent *uuid.UUID
	if p := in.Body.ParentID; p.Sent && !p.Null {
		v := p.Value.UUID()
		parent = &v
	}
	var after store.TeamRow
	var grants []RoleGrant
	err = s.onTeam(ctx, user, m, id, func(tx pgx.Tx, q *store.Queries, before store.TeamRow) error {
		if !maintains(m, before.CallerRole) {
			return errForbidden("change this team")
		}
		if in.Body.ParentID.Sent && !can(m, manageTeams) {
			return errForbidden("move teams")
		}
		if _, err := q.UpdateTeam(ctx, params); errors.Is(err, pgx.ErrNoRows) {
			return httpapi.PreconditionFailed() // it's there (onTeam found it), at another version
		} else if err != nil {
			return err
		}
		if in.Body.ParentID.Sent {
			if err := s.moveTeam(ctx, tx, q, user, m, id, before.ParentID, parent); err != nil {
				return err
			}
		}
		var err error
		if after, err = q.Team(ctx, store.TeamParams{ID: id, UserID: user}); err != nil {
			return err
		}
		if grants, err = teamGrantList(ctx, q, id); err != nil {
			return err
		}
		if after.Name == before.Name && after.Slug == before.Slug {
			return nil
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TeamRenamed, User: user,
			Subjects: map[string]uuid.UUID{"team_id": id}})
	})
	if isTeamSlugTaken(err) {
		return nil, teamSlugTaken("body.slug")
	}
	if err != nil {
		return nil, err
	}
	return &teamOutput{ETag: httpapi.VersionTag(after.Version), Body: toTeam(after, grants)}, nil
}

func (s *Service) deleteTeam(ctx context.Context, in *deleteTeamInput) (*struct{}, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	id := in.TeamID.UUID()
	params := store.DeleteTeamParams{ID: id}
	if check {
		params.Expected = &expected
	}
	err = s.onTeam(ctx, user, m, id, func(tx pgx.Tx, q *store.Queries, team store.TeamRow) error {
		if !can(m, manageTeams) {
			return errForbidden("delete teams")
		}
		if check && team.Version != expected {
			return httpapi.PreconditionFailed()
		}
		if err := s.lowerTeams(ctx, tx, q, id, team.ParentID); err != nil {
			return err
		}
		if n, err := q.DeleteTeam(ctx, params); err != nil {
			return err
		} else if n == 0 {
			return httpapi.PreconditionFailed() // it's there (onTeam found it), at another version
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TeamDeleted, User: user,
			Subjects: map[string]uuid.UUID{"team_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

func (s *Service) listTeamMembers(ctx context.Context, in *listTeamMembersInput) (*listTeamMembersOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	id := in.TeamID.UUID()
	params := store.TeamMembersParams{TeamID: id, RowLimit: in.Fetch()}
	var after memberKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterCreatedAt, params.AfterID = pgtype.Timestamptz{Time: after.At, Valid: true}, &after.ID
	}
	var rows []store.TeamMembersRow
	err = s.onTeam(ctx, user, m, id, func(_ pgx.Tx, q *store.Queries, _ store.TeamRow) (err error) {
		rows, err = q.TeamMembers(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TeamMembersRow) any {
		return memberKey{At: r.CreatedAt, ID: r.UserID}
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.UserID
	}
	people, err := s.peopleByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]TeamMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, toTeamMember(r.UserID, r.Role, r.CreatedAt, people))
	}
	return &listTeamMembersOutput{Link: link, Body: out}, nil
}

func (s *Service) addTeamMember(ctx context.Context, in *addTeamMemberInput) (*teamMemberOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	id := in.TeamID.UUID()
	target := in.Body.UserID.UUID()
	role := in.Body.Role
	if role == "" {
		role = teamMember
	}
	var row store.AddTeamMemberRow
	err = s.onTeam(ctx, user, m, id, func(tx pgx.Tx, q *store.Queries, team store.TeamRow) (err error) {
		if !maintains(m, team.CallerRole) {
			return errForbidden("choose who's in this team")
		}
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		if row, err = q.AddTeamMember(ctx, store.AddTeamMemberParams{TeamID: id, UserID: target,
			Role: role}); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TeamMemberAdded, User: user,
			Subjects: map[string]uuid.UUID{"team_id": id, "member_id": target}})
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.ConstraintName {
		case "team_members_tenant_id_user_id_fkey":
			return nil, invalid("body.user_id", "isn't a member of the workspace")
		case "team_members_pkey":
			return nil, invalid("body.user_id", "is in the team already")
		}
	}
	if err != nil {
		return nil, err
	}
	people, err := s.peopleByID(ctx, []uuid.UUID{target})
	if err != nil {
		return nil, err
	}
	return &teamMemberOutput{
		Location: "/workspaces/" + typeid.WorkspaceID(m.Workspace).String() + "/teams/" + typeid.TeamID(id).String() + "/members/" + typeid.UserID(target).String(),
		Body:     toTeamMember(row.UserID, row.Role, row.CreatedAt, people),
	}, nil
}

func (s *Service) updateTeamMember(ctx context.Context, in *updateTeamMemberInput) (*teamMemberOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	id := in.TeamID.UUID()
	target := in.MemberID.UUID()
	var row store.SetTeamRoleRow
	err = s.onTeam(ctx, user, m, id, func(tx pgx.Tx, q *store.Queries, team store.TeamRow) error {
		current, err := q.TeamMember(ctx, store.TeamMemberParams{TeamID: id, UserID: target})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoTeamMember
		}
		if err != nil {
			return err
		}
		if !maintains(m, team.CallerRole) {
			return errForbidden("change roles in this team")
		}
		if row, err = q.SetTeamRole(ctx, store.SetTeamRoleParams{TeamID: id, UserID: target,
			Role: in.Body.Role}); err != nil || current.Role == row.Role {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TeamMemberRoleChanged, User: user,
			Subjects: map[string]uuid.UUID{"team_id": id, "member_id": target}})
	})
	if err != nil {
		return nil, err
	}
	people, err := s.peopleByID(ctx, []uuid.UUID{target})
	if err != nil {
		return nil, err
	}
	return &teamMemberOutput{Body: toTeamMember(row.UserID, row.Role, row.CreatedAt, people)}, nil
}

func (s *Service) deleteTeamMember(ctx context.Context, in *TeamMemberPath) (*struct{}, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	id := in.TeamID.UUID()
	target := in.MemberID.UUID()
	err = s.onTeam(ctx, user, m, id, func(tx pgx.Tx, q *store.Queries, team store.TeamRow) error {
		if target != user && !maintains(m, team.CallerRole) {
			// Whether they're in it or not: someone who may not choose who's in a team learns no more by asking.
			return errForbidden("choose who's in this team")
		}
		n, err := q.RemoveTeamMember(ctx, store.RemoveTeamMemberParams{TeamID: id, UserID: target})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNoTeamMember
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TeamMemberRemoved, User: user,
			Subjects: map[string]uuid.UUID{"team_id": id, "member_id": target}})
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// toTeam is a team as the API shows it, with what it grants.
func toTeam(r store.TeamRow, grants []RoleGrant) Team {
	return Team{ID: typeid.TeamID(r.ID), Slug: r.Slug, Name: r.Name, Description: r.Description,
		ParentID: teamRef(r.ParentID), Grants: grants, MemberCount: r.MemberCount, Role: r.CallerRole,
		CreatedAt: r.CreatedAt.UTC(), Version: r.Version}
}

// toTeamMember is someone in a team as the API shows them, with what identity says of them.
func toTeamMember(user uuid.UUID, role string, added time.Time, people map[uuid.UUID]client.Person) TeamMember {
	p := people[user]
	return TeamMember{ID: typeid.UserID(user), Name: p.Name, Email: p.Email, AvatarURL: p.AvatarURL, Role: role,
		AddedAt: added.UTC()}
}

// slugFrom makes a team's slug from its name: its letters and digits, lowercased, in words joined by single hyphens,
// at most 100 characters. Empty when the name has no ASCII letters or digits.
func slugFrom(name string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
		default:
			hyphen = true
		}
	}
	return strings.TrimRight(b.String()[:min(b.Len(), 100)], "-")
}

// isTeamSlugTaken reports whether err is another team in the workspace having the slug.
// isTeamIDTaken says whether err is a team made with an ID the workspace's teams already have.
func isTeamIDTaken(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.ConstraintName == "teams_pkey"
}

func isTeamSlugTaken(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.ConstraintName == "teams_tenant_id_slug_key"
}

// teamSlugTaken is 422 for a slug another team has, on the field it came from: the slug, or the name it was made from.
func teamSlugTaken(field string) error {
	if field == "body.name" {
		return invalid(field, "makes the address another team has: choose another name, or give a slug")
	}
	return invalid(field, "is taken by another team: choose another")
}
