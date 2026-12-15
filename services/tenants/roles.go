package tenants

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Roles are what a member may do in a workspace (docs/engineering/permissions.md#roles): the three built-in roles,
// fixed, and the workspace's own. One of its own is a key, fixed once made, a name and a description, and versions of
// what it grants: editing changes its draft, and publishing the draft changes what every member with the role may do,
// on their next request. Nobody grants what they don't hold: a role is published, and given to someone, only by a
// member holding everything it grants, at its reach or wider.

// builtinRoles are the built-in roles, most first, as the API describes them.
var builtinRoles = []struct {
	key               auth.Role
	name, description string
}{
	{auth.RoleOwner, "Owner", "Runs the workspace: every permission, its billing and its owners."},
	{auth.RoleAdmin, "Admin", "Manages the workspace's people, apps and settings: every permission but its owners', " +
		"its address and its domains."},
	{auth.RoleMember, "Member", "Works in the workspace: reads, creates and changes its records, and deletes their " +
		"own."},
}

func (s *Service) registerRoles(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-permissions", Method: http.MethodGet, Path: "/permissions", Tags: tags,
		Summary: "List the permissions",
		Description: "Every permission the install's services and apps declare: its name, what it lets someone do, " +
			"the scope a token needs for it, the object it acts on (null for one that acts on none), the reaches it " +
			"can be granted at, and what the built-in admin and member roles hold of it. Owners hold every one. " +
			"Anyone may list them, signed in or not: they're what a role is made of. A page at a time: `limit` of " +
			"them (25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link` " +
			"(rel=\"next\").",
	}, s.listPermissions)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-permissions", Security: auth.User(scope.MembersRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/permissions", Tags: tags,
		Summary: "List what a workspace's roles may grant",
		Description: "Every permission a role or a team may grant in the workspace: the install's catalog, as " +
			"`GET /permissions` lists it, and the permissions the apps installed on the workspace declare of their " +
			"own, each with its `app`. An app's own acts on no records, so it's granted at all alone; owners hold " +
			"every one, and admins and members those its app says. An app suspended or uninstalled declares none " +
			"here, and a grant of one holds nothing until it's on again. A restricted field's permissions aren't " +
			"listed: they're granted by name (`<object>.<field>:read` or `:edit`). Any member may list them. A page " +
			"at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, the next page's " +
			"URL in `Link` (rel=\"next\").",
		Extensions: httpapi.AnyMember(httpapi.Tool()),
	}, s.listWorkspacePermissions)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-roles", Security: auth.User(scope.MembersRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/roles", Tags: tags,
		Summary: "List a workspace's roles",
		Description: "The built-in roles, owner, admin and member, then the workspace's own, by name: each with what " +
			"its members hold, how many hold it, and, for one of the workspace's own, its draft. Any member may " +
			"list them. A page at a time: `limit` of them (25 unless it says, 100 at most), and, when there are more, " +
			"the next page's URL in `Link` (rel=\"next\").",
		Extensions: httpapi.AnyMember(httpapi.Tool()),
	}, s.listRoles)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-role", Security: auth.User(scope.MembersRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/roles/{roleId}", Tags: tags,
		Summary: "Get a role",
		Description: "One of the workspace's roles, by its key: a built-in role's (`owner`, `admin`, `member`) or " +
			"one of the workspace's own, by its ID. Any member may get it.",
		Extensions: httpapi.AnyMember(httpapi.Tool()),
	}, s.getRole)
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-role", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/roles", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a role",
		Description: "Makes one of the workspace's own roles, with a draft of what it grants: `grants`, or what the " +
			"role named in `from` grants, or nothing. Nobody holds it until its draft is published. Its `key` is " +
			"fixed once made, unique in the workspace, and never a built-in role's, nor `billing`, `guest` or " +
			"`custom`, kept for built-in roles to come: 422. `Location` is its path. Asks for a recent sign-in. " +
			"Send an `Idempotency-Key` to retry safely, or name its `id` (a UUIDv7's): the same `id` again answers " +
			"the role as it is, with 200, when the body is the same too, and 409 when it isn't.",
		Extensions: httpapi.Permission(manageRoles),
	})), s.createRole)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-role", Security: auth.User(scope.MembersWrite),
		Method: http.MethodPatch, Path: "/workspaces/{workspaceId}/roles/{roleId}", Tags: tags,
		Summary: "Change a role",
		Description: "Changes what's sent, as a JSON merge patch: `name`, `description` (null removes it) and " +
			"`grants`, which replaces its draft's grants whole, making a draft when it has none. What its members " +
			"hold changes only when the draft is published. Send its `version` in `If-Match` to change it only as " +
			"you last saw it: 412 if it has changed since. A built-in role never changes: 422.",
		Extensions: httpapi.Permission(manageRoles, httpapi.NotTool("changes what people may do in the workspace: "+
			"a person decides it")),
	}, s.updateRole)
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-role-publication", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/roles/{roleId}/publications", Tags: tags,
		Summary: "Publish a role",
		Description: "Publishes the role's draft: every member with the role holds what it grants from their next " +
			"request. Only by someone who holds every permission it grants, at its reach or wider: 403 naming the " +
			"first they don't. A role without a draft is 422. Asks for a recent sign-in. Send its `version` in " +
			"`If-Match` to publish only what you last saw: 412 if it has changed since. Send an `Idempotency-Key` to " +
			"retry safely.",
		Extensions: httpapi.Permission(manageRoles),
	})), s.publishRole)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-role", Security: auth.User(scope.MembersWrite),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/roles/{roleId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete a role",
		Description: "Deletes one of the workspace's own roles and its versions. A role members hold is 422, " +
			"saying how many: give them another first. A built-in role is 422. Send its `version` in `If-Match` to " +
			"delete it only as you last saw it: 412 if it has changed since.",
		Extensions: httpapi.Permission(manageRoles, httpapi.NotTool("changes what people may do in the workspace: "+
			"a person decides it")),
	}, s.deleteRole)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-member-access", Security: auth.User(scope.MembersRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/members/{memberId}/access", Tags: tags,
		Summary: "Explain what a member may do",
		Description: "Every permission the member holds, at its reach, and where it comes from: their role, or a " +
			"team, one they're in or a team above one, each grant once. They hold a permission at the widest reach " +
			"of its grants. For the member themselves, and anyone who may manage roles; anyone else is 403.",
		Extensions: httpapi.AnyMember(httpapi.Tool()),
	}, s.getMemberAccess)
}

// PermissionBody is one of the catalog's permissions, as the API shows it.
type PermissionBody struct {
	Name        string   `json:"name" doc:"Its name: <resource>:<action>." example:"crm.deal:approve-discount"`
	Description string   `json:"description" doc:"What it lets someone do." example:"Approve a discount on a deal."`
	Scope       string   `json:"scope" doc:"The scope a token needs to use it." example:"crm.deals:write"`
	Object      *string  `json:"object" nullable:"true" doc:"The object it acts on, or null: it acts on no records." example:"crm.deal"`
	Action      string   `json:"action" doc:"What it does: one of the standard actions, or custom." example:"custom"`
	Reaches     []string `json:"reaches" doc:"The reaches it can be granted at: own, team and all for an object's, all alone otherwise." example:"[\"own\",\"team\",\"all\"]"`
	Admins      string   `json:"admins" enum:"none,own,team,all" doc:"What the built-in admin role holds of it." example:"all"`
	Members     string   `json:"members" enum:"none,own,team,all" doc:"What the built-in member role holds of it." example:"none"`
	App         *string  `json:"app" nullable:"true" doc:"The installed app that declares it, by slug, or null: one of the install's services does." example:"null"`
}

// RoleGrant is a permission a role grants, at its reach.
type RoleGrant struct {
	Permission string `json:"permission" minLength:"3" maxLength:"200" doc:"The permission's name." example:"crm.deal:read"`
	Reach      string `json:"reach" enum:"own,team,all" doc:"How much of its object's records it covers: the holder's own, their teams', or all. One that acts on no records is all." example:"team"`
}

// RoleDraft is a role's draft: what publishing it would grant.
type RoleDraft struct {
	Version   int32       `json:"version" doc:"The version publishing it makes." example:"2"`
	Grants    []RoleGrant `json:"grants" nullable:"false" doc:"What it grants, by permission."`
	CreatedAt time.Time   `json:"created_at" doc:"When the draft was begun, in UTC." example:"2026-12-15T09:30:00Z"`
}

// Role is one of a workspace's roles, as the API shows it.
type Role struct {
	ID               *typeid.RoleID `json:"id" nullable:"true" doc:"Its ID, or null for a built-in role."`
	Key              string         `json:"key" doc:"Its key, fixed: what a membership's role names." example:"dispatcher"`
	Name             string         `json:"name" doc:"Its name, as people see it." example:"Dispatcher"`
	Description      *string        `json:"description" nullable:"true" doc:"What it's for, or null." example:"Plans and changes the day's routes."`
	BuiltIn          bool           `json:"built_in" doc:"Whether it's one of the built-in roles, which never change." example:"false"`
	PublishedVersion *int32         `json:"published_version" nullable:"true" doc:"The version its members hold; null for a built-in role, and until it's first published." example:"1"`
	Grants           []RoleGrant    `json:"grants" nullable:"false" doc:"What its members hold, by permission: a built-in role's, or its published version's; empty until it's published."`
	Draft            *RoleDraft     `json:"draft" doc:"Its draft, or null: none, or a built-in role."`
	MemberCount      int64          `json:"member_count" doc:"How many members hold it." example:"3"`
	Version          int32          `json:"version" doc:"Its version, for If-Match: 1 as it's made, one more with each change; 0 for a built-in role." example:"2"`
	CreatedAt        *time.Time     `json:"created_at" nullable:"true" doc:"When it was made, in UTC; null for a built-in role." example:"2026-12-15T09:30:00Z"`
	UpdatedAt        *time.Time     `json:"updated_at" nullable:"true" doc:"When it last changed, in UTC; null for a built-in role." example:"2026-12-15T10:00:00Z"`
}

// MemberAccess is what a member holds, and from where.
type MemberAccess struct {
	Role   string        `json:"role" doc:"Their role's key." example:"dispatcher"`
	Grants []AccessGrant `json:"grants" nullable:"false" doc:"Every grant of a permission they hold, by name: once from their role, and once from each team that grants it, its own or through a team above it. They hold each at the widest reach of its grants."`
}

// AccessGrant is a permission a member holds, at its reach, and from where.
type AccessGrant struct {
	Permission string         `json:"permission" doc:"The permission's name." example:"crm.deal:read"`
	Reach      string         `json:"reach" enum:"own,team,all" doc:"How much of its object's records it covers." example:"all"`
	From       string         `json:"from" enum:"role,team" doc:"Where it comes from: their role, or a team." example:"role"`
	Team       *typeid.TeamID `json:"team_id" nullable:"true" doc:"The team granting it, when it's a team's: one they're in, or a team above one." example:"team_01kc54x3swfmn9p7jcbnq7z2mw"`
}

// RolePath is the path of an operation on one role.
type RolePath struct {
	httpapi.InWorkspace
	RoleKey string `path:"roleId" maxLength:"60" doc:"The role's ID, or a built-in role's key: owner, admin or member." example:"role_01kc54x3swfmn9p7jcbnq7z2mv"`
}

type listPermissionsInput struct{ httpapi.Page }

type listWorkspacePermissionsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listPermissionsOutput struct {
	Link string           `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []PermissionBody `nullable:"false"`
}

type listRolesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listRolesOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Role `nullable:"false"`
}

type roleOutput struct {
	ETag string `header:"ETag" doc:"The role's version, for If-Match."`
	Body Role
}

type createdRoleOutput struct {
	// Status is 201 for a role made, and 200 for a create that finds its role made already.
	Status   int
	Location string `header:"Location" doc:"The role's path."`
	ETag     string `header:"ETag" doc:"The role's version, for If-Match."`
	Body     Role
}

type createRoleInput struct {
	httpapi.InWorkspace
	Body struct {
		ID          *typeid.RoleID `json:"id,omitempty" required:"false" doc:"Its ID, made by the client (a UUIDv7's); a new one when not given. One the workspace's roles already have is a retry: the role is answered as it is, with 200, when the body is the same, and 409 when it isn't." example:"role_01kc54x3swfmn9p7jcbnq7z2mv"`
		Key         string         `json:"key" minLength:"1" maxLength:"40" pattern:"^[a-z][a-z0-9]*(-[a-z0-9]+)*$" patternDescription:"lowercase letters and digits, starting with a letter, in words joined by single hyphens" doc:"Its key, fixed once made: unique in the workspace." example:"dispatcher"`
		Name        string         `json:"name" minLength:"1" maxLength:"100" doc:"Its name, 1 to 100 characters." example:"Dispatcher"`
		Description string         `json:"description,omitempty" required:"false" maxLength:"500" doc:"What it's for, up to 500 characters." example:"Plans and changes the day's routes."`
		From        string         `json:"from,omitempty" required:"false" maxLength:"40" doc:"A role to start from: its draft grants what that role's members hold. A built-in role's key, or one of the workspace's own, published. Not with grants." example:"member"`
		Grants      []RoleGrant    `json:"grants,omitempty" required:"false" maxItems:"2000" doc:"What its draft grants, by permission. Not with from."`
	}
}

type updateRoleInput struct {
	RolePath
	httpapi.Precondition
	Body struct {
		Name        httpapi.Patch[string]      `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"Its new name, 1 to 100 characters." example:"Dispatch lead"`
		Description httpapi.Patch[string]      `json:"description" required:"false" maxLength:"500" doc:"What it's for, up to 500 characters; null, or empty, removes it." example:"Plans the day's routes."`
		Grants      httpapi.Patch[[]RoleGrant] `json:"grants" required:"false" maxItems:"2000" doc:"What its draft grants, whole, by permission."`
	} `contentType:"application/merge-patch+json"`
}

type publishRoleInput struct {
	RolePath
	httpapi.Precondition
}

type deleteRoleInput struct {
	RolePath
	httpapi.Precondition
}

type memberAccessOutput struct{ Body MemberAccess }

var (
	errNoRole      = huma.Error404NotFound("There's no such role.")
	errBuiltinRole = invalid("path.roleId", "is a built-in role: those never change")
)

// grantsOf is grants as a membership carries them (auth.Membership.Grants), checked against the catalog and apps, the
// permissions the workspace's installed apps declare (access.CheckGrants), each refusal on field.
func grantsOf(field string, grants []RoleGrant, apps ...access.Permission) (map[string]string, error) {
	out := make(map[string]string, len(grants))
	for _, g := range grants {
		if _, twice := out[g.Permission]; twice {
			return nil, invalid(field, g.Permission+": granted twice")
		}
		out[g.Permission] = g.Reach
	}
	if _, err := access.CheckGrants(out, apps...); err != nil {
		return nil, invalid(field, err.Error())
	}
	return out, nil
}

// encodeGrants is grants as role_versions keeps them: [{"permission": ..., "reach": ...}], by permission.
func encodeGrants(grants map[string]string) ([]byte, error) {
	list := toGrants(grants)
	return json.Marshal(list)
}

// decodeGrants is the grants role_versions keeps, as a membership carries them.
func decodeGrants(raw []byte) (map[string]string, error) {
	var list []RoleGrant
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(list))
	for _, g := range list {
		out[g.Permission] = g.Reach
	}
	return out, nil
}

// toGrants is grants as the API shows them, by permission.
func toGrants(grants map[string]string) []RoleGrant {
	out := make([]RoleGrant, 0, len(grants))
	for _, name := range slices.Sorted(maps.Keys(grants)) {
		out = append(out, RoleGrant{Permission: name, Reach: grants[name]})
	}
	return out
}

// isBuiltin reports whether key is a built-in role's.
func isBuiltin(key auth.Role) bool { return validRole(key) }

// roleAccess is what the role with this key holds in q's workspace, and its ID when it's one of the workspace's own:
// a built-in role's, from the catalog, or the published version of one of the workspace's own. One that's neither,
// or one not yet published, is errNotARole on field. apps are the permissions the workspace's installed apps declare.
func roleAccess(ctx context.Context, q *store.Queries, key auth.Role, field string, apps ...access.Permission) (
	access.Access, *uuid.UUID, error) {
	if isBuiltin(key) {
		return access.Builtin(key, apps...), nil, nil
	}
	r, err := q.RoleByKey(ctx, string(key))
	if errors.Is(err, pgx.ErrNoRows) || err == nil && r.PublishedVersion == nil {
		return access.Access{}, nil, invalid(field, "isn't a role: owner, admin, member, or one of the "+
			"workspace's own, published")
	}
	if err != nil {
		return access.Access{}, nil, err
	}
	grants, err := publishedGrants(ctx, q, r.ID)
	if err != nil {
		return access.Access{}, nil, err
	}
	return access.Compile(auth.Membership{Role: key, Grants: grants}, apps...), &r.ID, nil
}

// publishedGrants is what the published version of q's workspace's role with this ID grants.
func publishedGrants(ctx context.Context, q *store.Queries, id uuid.UUID) (map[string]string, error) {
	versions, err := q.RoleVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, v := range versions {
		if v.PublishedAt.Valid {
			return decodeGrants(v.Grants)
		}
	}
	return map[string]string{}, nil
}

// memberGrants is what user's role grants them in q's workspace, when it's one of the workspace's own (auth.Membership.Grants):
// nil for a built-in role.
func memberGrants(ctx context.Context, q *store.Queries, user uuid.UUID, role auth.Role) (map[string]string, error) {
	if isBuiltin(role) {
		return nil, nil
	}
	row, err := q.MemberRoleGrants(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]string{}, nil // a role without a published version holds nothing
	}
	if err != nil {
		return nil, err
	}
	return decodeGrants(row.Grants)
}

func (s *Service) listPermissions(ctx context.Context, in *listPermissionsInput) (*listPermissionsOutput, error) {
	out, link, err := page(ctx, in.Page, permissionBodies(nil), func(_ int, p PermissionBody) string { return p.Name })
	if err != nil {
		return nil, err
	}
	return &listPermissionsOutput{Link: link, Body: out}, nil
}

func (s *Service) listWorkspacePermissions(ctx context.Context, in *listWorkspacePermissionsInput) (
	*listPermissionsOutput, error) {
	if _, _, err := inWorkspace(ctx); err != nil {
		return nil, err
	}
	var installed []appsclient.AppPermission
	if s.apps != nil {
		m, _ := auth.MembershipFrom(ctx)
		var err error
		if installed, err = s.apps.InstalledPermissions(ctx, m.Workspace); err != nil {
			return nil, err
		}
	}
	out, link, err := page(ctx, in.Page, permissionBodies(installed),
		func(_ int, p PermissionBody) string { return p.Name })
	if err != nil {
		return nil, err
	}
	return &listPermissionsOutput{Link: link, Body: out}, nil
}

// permissionBodies is the catalog, and installed, the permissions of the apps a workspace has on, as the API shows
// them, by name.
func permissionBodies(installed []appsclient.AppPermission) []PermissionBody {
	apps := appsclient.AccessPermissions(installed)
	admin, member := access.Builtin(auth.RoleAdmin, apps...), access.Builtin(auth.RoleMember, apps...)
	out := []PermissionBody{}
	for _, p := range append(access.Declared(), apps...) {
		b := PermissionBody{Name: p.Name, Description: p.Description, Scope: p.Scope, Action: string(p.Action),
			Reaches: []string{access.All.String()}, Admins: admin.Reach(p.Name).String(),
			Members: member.Reach(p.Name).String()}
		if p.Object != "" {
			object := p.Object
			b.Object = &object
			b.Reaches = []string{access.Own.String(), access.Team.String(), access.All.String()}
		}
		if i := slices.IndexFunc(installed, func(a appsclient.AppPermission) bool { return a.Name == p.Name }); i >= 0 {
			app := installed[i].App
			b.App = &app
		}
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b PermissionBody) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// appPermissions is what the apps the request's workspace has on declare of their own (apps' client): what its roles
// and teams may grant there beside the catalog, and what a member's access compiles with. None outside a workspace,
// or without apps' client, so a grant of one is no grant: it fails closed.
func (s *Service) appPermissions(ctx context.Context) ([]access.Permission, error) {
	m, ok := auth.MembershipFrom(ctx)
	if !ok || s.apps == nil {
		return nil, nil
	}
	installed, err := s.apps.InstalledPermissions(ctx, m.Workspace)
	if err != nil {
		return nil, err
	}
	return appsclient.AccessPermissions(installed), nil
}

// rolesIn runs fn in the request's workspace: who's asking, their membership, and the workspace's queries.
func (s *Service) rolesIn(ctx context.Context, fn func(tx pgx.Tx, q *store.Queries, user uuid.UUID,
	m auth.Membership) error) error {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return err
	}
	return database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		return fn(tx, store.New(tx), user, m)
	})
}

// builtinRole is a built-in role as the API shows it, with how many hold it.
func builtinRole(i int, counts map[string]int64) Role {
	b := builtinRoles[i]
	description := b.description
	return Role{Key: string(b.key), Name: b.name, Description: &description, BuiltIn: true,
		Grants: toGrants(access.Builtin(b.key).Map()), MemberCount: counts[string(b.key)]}
}

// customRole is one of the workspace's own roles as the API shows it, with its published grants and its draft.
func customRole(ctx context.Context, q *store.Queries, r store.RolesRow) (Role, error) {
	id := typeid.RoleID(r.ID)
	created, updated := r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	out := Role{ID: &id, Key: r.Key, Name: r.Name, Description: r.Description, PublishedVersion: r.PublishedVersion,
		Grants: []RoleGrant{}, MemberCount: r.MemberCount, Version: r.Version, CreatedAt: &created, UpdatedAt: &updated}
	versions, err := q.RoleVersions(ctx, r.ID)
	if err != nil {
		return out, err
	}
	for _, v := range versions {
		grants, err := decodeGrants(v.Grants)
		if err != nil {
			return out, err
		}
		if v.PublishedAt.Valid {
			out.Grants = toGrants(grants)
			continue
		}
		out.Draft = &RoleDraft{Version: v.Version, Grants: toGrants(grants), CreatedAt: v.CreatedAt.UTC()}
	}
	return out, nil
}

// roleByKey is the workspace's role with this key as the API shows it: errNoRole when it has none.
func roleByKey(ctx context.Context, q *store.Queries, key string) (Role, error) {
	for i, b := range builtinRoles {
		if string(b.key) == key {
			counts, err := roleCounts(ctx, q)
			if err != nil {
				return Role{}, err
			}
			return builtinRole(i, counts), nil
		}
	}
	r, err := q.RoleByKey(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Role{}, errNoRole
	}
	if err != nil {
		return Role{}, err
	}
	return customRole(ctx, q, store.RolesRow(r))
}

// keyOf is the key of the role a path names: a built-in role by its key, or one of q's workspace's own by its ID.
// Anything else is errNoRole.
func keyOf(ctx context.Context, q *store.Queries, param string) (string, error) {
	if isBuiltin(auth.Role(param)) {
		return param, nil
	}
	id, err := typeid.Parse[typeid.RoleID](param)
	if err != nil {
		return "", errNoRole
	}
	key, err := q.RoleKey(ctx, id.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNoRole
	}
	return key, err
}

// roleCounts is how many of q's workspace's members hold each role, by its key.
func roleCounts(ctx context.Context, q *store.Queries) (map[string]int64, error) {
	rows, err := q.MemberRoleCounts(ctx)
	counts := map[string]int64{}
	for _, r := range rows {
		counts[r.Role] = r.Members
	}
	return counts, err
}

func (s *Service) listRoles(ctx context.Context, in *listRolesInput) (*listRolesOutput, error) {
	out := []Role{}
	err := s.rolesIn(ctx, func(_ pgx.Tx, q *store.Queries, _ uuid.UUID, _ auth.Membership) error {
		counts, err := roleCounts(ctx, q)
		if err != nil {
			return err
		}
		for i := range builtinRoles {
			out = append(out, builtinRole(i, counts))
		}
		rows, err := q.Roles(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			role, err := customRole(ctx, q, r)
			if err != nil {
				return err
			}
			out = append(out, role)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out, link, err := page(ctx, in.Page, out, func(_ int, r Role) string { return r.Key })
	if err != nil {
		return nil, err
	}
	return &listRolesOutput{Link: link, Body: out}, nil
}

func (s *Service) getRole(ctx context.Context, in *RolePath) (*roleOutput, error) {
	var role Role
	err := s.rolesIn(ctx, func(_ pgx.Tx, q *store.Queries, _ uuid.UUID, _ auth.Membership) (err error) {
		key, err := keyOf(ctx, q, in.RoleKey)
		if err != nil {
			return err
		}
		role, err = roleByKey(ctx, q, key)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &roleOutput{ETag: httpapi.VersionTag(role.Version), Body: role}, nil
}

func (s *Service) createRole(ctx context.Context, in *createRoleInput) (*createdRoleOutput, error) {
	b := in.Body
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return nil, invalid("body.name", "is required: 1 to 100 characters")
	}
	if isBuiltin(auth.Role(b.Key)) || slices.Contains([]string{"billing", "guest", "custom"}, b.Key) {
		return nil, invalid("body.key", "is kept for a built-in role: choose another")
	}
	if b.From != "" && b.Grants != nil {
		return nil, invalid("body.from", "is for starting from a role's grants: send it or grants, not both")
	}
	apps, err := s.appPermissions(ctx)
	if err != nil {
		return nil, err
	}
	grants := map[string]string{}
	if b.Grants != nil {
		if grants, err = grantsOf("body.grants", b.Grants, apps...); err != nil {
			return nil, err
		}
	}
	params := store.CreateRoleParams{Key: b.Key, Name: name}
	if d := strings.TrimSpace(b.Description); d != "" {
		params.Description = &d
	}
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id := b.ID.UUID()
		params.ID = &id
	}
	digest, err := httpapi.CreateDigest(struct {
		Key         string            `json:"key"`
		Name        string            `json:"name"`
		Description *string           `json:"description"`
		From        string            `json:"from"`
		Grants      map[string]string `json:"grants"`
	}{params.Key, params.Name, params.Description, b.From, grants})
	if err != nil {
		return nil, err
	}
	params.CreateDigest = digest
	var role Role
	err = s.rolesIn(ctx, func(tx pgx.Tx, q *store.Queries, user uuid.UUID, m auth.Membership) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		if b.From != "" {
			from, _, err := roleAccess(ctx, q, auth.Role(b.From), "body.from", apps...)
			if err != nil {
				return err
			}
			grants = from.Map()
		}
		row, err := q.CreateRole(ctx, params)
		if err != nil {
			return err
		}
		raw, err := encodeGrants(grants)
		if err != nil {
			return err
		}
		if err := q.SaveRoleDraft(ctx, store.SaveRoleDraftParams{RoleID: row.ID, Grants: raw}); err != nil {
			return err
		}
		if role, err = customRole(ctx, q, store.RolesRow{ID: row.ID, Key: row.Key, Name: row.Name,
			Description: row.Description, PublishedVersion: row.PublishedVersion, Version: row.Version,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.RoleCreated, User: user,
			Subjects: map[string]uuid.UUID{"role_id": row.ID}})
	})
	location := "/workspaces/" + in.WorkspaceID.String() + "/roles/"
	if isConstraint(err, "roles_pkey") {
		// The client's retry of a create that was made: the role, as it is, when this create made it.
		if err := s.sameRoleCreate(ctx, *params.ID, digest); err != nil {
			return nil, err
		}
		out, err := s.getRole(ctx, &RolePath{InWorkspace: in.InWorkspace, RoleKey: b.ID.String()})
		if err != nil {
			return nil, err
		}
		return &createdRoleOutput{Status: http.StatusOK, Location: location + b.ID.String(), ETag: out.ETag,
			Body: out.Body}, nil
	}
	if isConstraint(err, "roles_tenant_id_key_key") {
		return nil, invalid("body.key", "is another role's in the workspace: choose another")
	}
	if err != nil {
		return nil, err
	}
	return &createdRoleOutput{Status: http.StatusCreated, Location: location + role.ID.String(),
		ETag: httpapi.VersionTag(role.Version), Body: role}, nil
}

// sameRoleCreate is nil when the workspace's role with this ID was made by a create with this digest, and IDTaken's
// 409 otherwise.
func (s *Service) sameRoleCreate(ctx context.Context, id uuid.UUID, want []byte) error {
	return s.rolesIn(ctx, func(_ pgx.Tx, q *store.Queries, _ uuid.UUID, _ auth.Membership) error {
		have, err := q.RoleCreateDigest(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(have, want) {
			return httpapi.IDTaken()
		}
		return err
	})
}

func (s *Service) updateRole(ctx context.Context, in *updateRoleInput) (*roleOutput, error) {
	if isBuiltin(auth.Role(in.RoleKey)) {
		return nil, errBuiltinRole
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	params := store.UpdateRoleParams{}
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
	if in.Body.Description.Sent {
		params.SetDescription = true
		if d := strings.TrimSpace(in.Body.Description.Value); d != "" {
			params.Description = &d
		}
	}
	var grants []byte
	if in.Body.Grants.Sent {
		apps, err := s.appPermissions(ctx)
		if err != nil {
			return nil, err
		}
		checked, err := grantsOf("body.grants", in.Body.Grants.Value, apps...)
		if err != nil {
			return nil, err
		}
		if grants, err = encodeGrants(checked); err != nil {
			return nil, err
		}
	}
	var role Role
	err = s.rolesIn(ctx, func(tx pgx.Tx, q *store.Queries, user uuid.UUID, m auth.Membership) error {
		key, err := keyOf(ctx, q, in.RoleKey)
		if err != nil {
			return err
		}
		r, err := q.RoleByKey(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRole
		}
		if err != nil {
			return err
		}
		params.ID = r.ID
		if _, err := q.UpdateRole(ctx, params); errors.Is(err, pgx.ErrNoRows) {
			return httpapi.PreconditionFailed() // it's there, at another version
		} else if err != nil {
			return err
		}
		if grants != nil {
			if err := saveDraft(ctx, q, r.ID, grants); err != nil {
				return err
			}
		}
		if role, err = roleByKey(ctx, q, key); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.RoleUpdated, User: user,
			Subjects: map[string]uuid.UUID{"role_id": r.ID}})
	})
	if err != nil {
		return nil, err
	}
	return &roleOutput{ETag: httpapi.VersionTag(role.Version), Body: role}, nil
}

// saveDraft makes grants the draft of q's workspace's role with this ID: its draft's, or a new draft's, the version
// after its latest.
func saveDraft(ctx context.Context, q *store.Queries, id uuid.UUID, grants []byte) error {
	n, err := q.UpdateRoleDraft(ctx, store.UpdateRoleDraftParams{RoleID: id, Grants: grants})
	if err != nil || n > 0 {
		return err
	}
	return q.SaveRoleDraft(ctx, store.SaveRoleDraftParams{RoleID: id, Grants: grants})
}

func (s *Service) publishRole(ctx context.Context, in *publishRoleInput) (*roleOutput, error) {
	if isBuiltin(auth.Role(in.RoleKey)) {
		return nil, errBuiltinRole
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	apps, err := s.appPermissions(ctx)
	if err != nil {
		return nil, err
	}
	var role Role
	err = s.rolesIn(ctx, func(tx pgx.Tx, q *store.Queries, user uuid.UUID, m auth.Membership) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		key, err := keyOf(ctx, q, in.RoleKey)
		if err != nil {
			return err
		}
		before, err := roleByKey(ctx, q, key)
		if err != nil {
			return err
		}
		if before.Draft == nil {
			return invalid("path.roleId", "has no draft to publish: change its grants first")
		}
		draft := map[string]string{}
		for _, g := range before.Draft.Grants {
			draft[g.Permission] = g.Reach
		}
		// A permission taken away since the draft was saved (an app uninstalled), or a reach no longer allowed, is
		// refused here.
		grants, err := access.CheckGrants(draft, apps...)
		if err != nil {
			return invalid("path.roleId", "has a draft that can't be published: "+err.Error())
		}
		self := access.Compile(m, apps...)
		if name, beyond := grants.Beyond(self); beyond {
			return huma.Error403Forbidden("This role grants " + name + " wider than you hold it: nobody publishes " +
				"a role granting what they don't hold.")
		}
		params := store.PublishRoleParams{ID: before.ID.UUID(), PublishedBy: &user}
		if check {
			params.Expected = &expected
		}
		if _, err := q.PublishRole(ctx, params); errors.Is(err, pgx.ErrNoRows) {
			return httpapi.PreconditionFailed()
		} else if err != nil {
			return err
		}
		if role, err = roleByKey(ctx, q, key); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.RolePublished, User: user,
			Subjects: map[string]uuid.UUID{"role_id": before.ID.UUID()}})
	})
	if err != nil {
		return nil, err
	}
	return &roleOutput{ETag: httpapi.VersionTag(role.Version), Body: role}, nil
}

func (s *Service) deleteRole(ctx context.Context, in *deleteRoleInput) (*struct{}, error) {
	if isBuiltin(auth.Role(in.RoleKey)) {
		return nil, errBuiltinRole
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	err = s.rolesIn(ctx, func(tx pgx.Tx, q *store.Queries, user uuid.UUID, m auth.Membership) error {
		key, err := keyOf(ctx, q, in.RoleKey)
		if err != nil {
			return err
		}
		r, err := q.RoleByKey(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRole
		}
		if err != nil {
			return err
		}
		if r.MemberCount > 0 {
			return heldRole(r.MemberCount)
		}
		params := store.DeleteRoleParams{ID: r.ID}
		if check {
			params.Expected = &expected
		}
		if n, err := q.DeleteRole(ctx, params); err != nil {
			return err
		} else if n == 0 {
			return httpapi.PreconditionFailed()
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.RoleDeleted, User: user,
			Subjects: map[string]uuid.UUID{"role_id": r.ID}})
	})
	if isConstraint(err, "memberships_tenant_id_role_id_fkey") {
		// Given to someone between the count and the delete.
		return nil, heldRole(1)
	}
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// heldRole refuses deleting a role n members hold.
func heldRole(n int64) error {
	members := " members"
	if n == 1 {
		members = " member"
	}
	return invalid("path.roleId", "is held by "+strconv.FormatInt(n, 10)+members+": give them another role first")
}

func (s *Service) getMemberAccess(ctx context.Context, in *MemberPath) (*memberAccessOutput, error) {
	apps, err := s.appPermissions(ctx)
	if err != nil {
		return nil, err
	}
	var out MemberAccess
	err = s.rolesIn(ctx, func(_ pgx.Tx, q *store.Queries, user uuid.UUID, m auth.Membership) error {
		target := in.MemberID.UUID()
		if target != user && !can(m, manageRoles) {
			return errForbidden("see what another member may do")
		}
		row, err := q.Member(ctx, target)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoMember
		}
		if err != nil {
			return err
		}
		grants, err := memberGrants(ctx, q, target, auth.Role(row.Role))
		if err != nil {
			return err
		}
		role := access.Compile(auth.Membership{Role: auth.Role(row.Role), Grants: grants}, apps...)
		through, err := q.MemberTeamGrants(ctx, target)
		if err != nil {
			return err
		}
		out = MemberAccess{Role: row.Role, Grants: []AccessGrant{}}
		for _, g := range toGrants(role.Map()) {
			out.Grants = append(out.Grants, AccessGrant{Permission: g.Permission, Reach: g.Reach, From: "role"})
		}
		for _, g := range through {
			if _, declared := access.Lookup(g.Permission); !declared && !slices.ContainsFunc(apps,
				func(p access.Permission) bool { return p.Name == g.Permission }) {
				continue // a permission an app took away since the team was given it, or an app uninstalled
			}
			team := typeid.TeamID(g.TeamID)
			out.Grants = append(out.Grants, AccessGrant{Permission: g.Permission, Reach: g.Reach, From: "team",
				Team: &team})
		}
		slices.SortStableFunc(out.Grants, func(a, b AccessGrant) int { return strings.Compare(a.Permission, b.Permission) })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &memberAccessOutput{Body: out}, nil
}

// isConstraint reports whether err is Postgres refusing a write for the constraint with this name.
func isConstraint(err error, name string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.ConstraintName == name
}

// page cuts a list held whole to p, each item keyed for the cursor by key: the items after the cursor's, LIMIT one
// past the page, as every list.
func page[T any](ctx context.Context, p httpapi.Page, items []T, key func(int, T) string) ([]T, string, error) {
	var after string
	ok, err := p.After(ctx, &after)
	if err != nil {
		return nil, "", err
	}
	type keyed struct {
		key  string
		item T
	}
	rest := make([]keyed, 0, len(items))
	for i, it := range items {
		rest = append(rest, keyed{key(i, it), it})
	}
	if ok {
		at := slices.IndexFunc(rest, func(k keyed) bool { return k.key == after })
		rest = rest[at+1:] // an item gone since is a cursor past the end: the list's end
		if at < 0 {
			rest = nil
		}
	}
	rest, link, err := httpapi.Paginate(ctx, p, rest, func(k keyed) any { return k.key })
	if err != nil {
		return nil, "", err
	}
	out := make([]T, 0, len(rest))
	for _, k := range rest {
		out = append(out, k.item)
	}
	return out, link, nil
}
