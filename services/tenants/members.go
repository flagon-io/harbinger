package tenants

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	"github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// WithPeople returns the service asking identity, through its client, for the people it shows: members' names,
// addresses and avatars, and a person's verified addresses. Without it, what needs them fails.
func (s *Service) WithPeople(people *client.Client) *Service {
	s.people = people
	return s
}

// WithApps returns the service telling apps, through its client, when someone leaves a workspace or is removed, so
// their app grants stop reaching it for good. Without it, removing a member fails.
func (s *Service) WithApps(apps *appsclient.Client) *Service {
	s.apps = apps
	return s
}

func (s *Service) registerMembers(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-members", Security: auth.Workspace(scope.MembersRead),
		Extensions: httpapi.AnyMember(httpapi.Extensions(httpapi.AppPage("members"), httpapi.Tool())),
		Method:     http.MethodGet, Path: "/workspaces/{workspaceId}/members", Tags: tags,
		Summary: "List a workspace's members",
		Description: "Everyone in the workspace, by when they joined, oldest first: their name, primary address, " +
			"avatar and role. Any member may list them, and the workspace's own access token. A page at a time: `limit` of them (25 unless it says, 100 " +
			"at most), and, when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listMembers)
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace-member", Security: auth.Workspace(scope.MembersWrite),
		Method: http.MethodPatch, Path: "/workspaces/{workspaceId}/members/{memberId}", Tags: tags,
		Summary: "Change a member's role",
		Description: "Changes a member's `role`, as a JSON merge patch. Owners and admins change admins and members; " +
			"only an owner makes someone an owner or changes an owner's role. Anyone may lower their own role. The " +
			"last owner can't be demoted: 422. A member who isn't in the workspace is 404. Takes effect on their " +
			"next request. The workspace's own access token changes roles as an admin would: never an owner's.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}, s.updateMember)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-member", Security: auth.Workspace(scope.MembersWrite),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/members/{memberId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a member, or leave",
		Description: "Takes someone out of the workspace: owners and admins remove admins and members, and only an " +
			"owner removes an owner. Your own ID is leaving, which anyone may do, except the last owner (422). " +
			"From their next request on, they reach nothing in the workspace, by any credential, an app's included; " +
			"their account and their other workspaces are as they were. Their apps lose the workspace for good: " +
			"should they join again, no app reaches it until they grant it anew. The workspace's own access token " +
			"removes people as an admin would: never an owner.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}, s.deleteMember)
}

// Member is someone in a workspace, as the API shows them.
type Member struct {
	ID        typeid.UserID `json:"id" doc:"Their user ID: the member's ID in this workspace's paths."`
	Name      *string       `json:"name" nullable:"true" doc:"Their name, once they've given one." example:"Ada Lovelace"`
	Email     string        `json:"email" doc:"Their primary address." example:"ada@example.com"`
	AvatarURL *string       `json:"avatar_url" nullable:"true" format:"uri" doc:"Their picture's URL, or null: none." example:"https://harbingerusercontent.com/avatars/avatar_01kc54x3swfmn9p7jcbnq7z2mv.webp"`
	Role      auth.Role     `json:"role" doc:"Their role in the workspace: owner, admin, member, or the key of one of the workspace's own." example:"member"`
	JoinedAt  time.Time     `json:"joined_at" doc:"When they joined, in UTC." example:"2026-12-08T09:30:00Z"`
}

type listMembersInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listMembersOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Member `nullable:"false"`
}

// MemberPath is the path of an operation on one member: exported, so Huma reads it where it is embedded.
type MemberPath struct {
	httpapi.InWorkspace
	MemberID typeid.UserID `path:"memberId" doc:"The member's user ID."`
}

type updateMemberInput struct {
	MemberPath
	Body struct {
		Role auth.Role `json:"role" minLength:"1" maxLength:"40" doc:"Their new role: owner, admin, member, or the key of one of the workspace's own, published. Nobody gives a role holding what they don't hold." example:"admin"`
	} `contentType:"application/merge-patch+json"`
}

type memberOutput struct{ Body Member }

// memberKey is where a page of members starts after: the last one's (joined, ID).
type memberKey struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

var errNoMember = huma.Error404NotFound("There's no such member.")

func (s *Service) listMembers(ctx context.Context, in *listMembersInput) (*listMembersOutput, error) {
	m, ok := auth.MembershipFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	params := store.MembersParams{RowLimit: in.Fetch()}
	var after memberKey
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.AfterCreatedAt, params.AfterID = pgtype.Timestamptz{Time: after.At, Valid: true}, &after.ID
	}
	var rows []store.MembersRow
	err := database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Members(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.MembersRow) any {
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
	out := make([]Member, 0, len(rows))
	for _, r := range rows {
		out = append(out, toMember(r.UserID, r.Role, r.CreatedAt, people))
	}
	return &listMembersOutput{Link: link, Body: out}, nil
}

func (s *Service) updateMember(ctx context.Context, in *updateMemberInput) (*memberOutput, error) {
	p, caller, target, err := s.memberRequest(ctx, &in.MemberPath)
	if err != nil {
		return nil, err
	}
	user := p.User
	to := in.Body.Role
	apps, err := s.appPermissions(ctx)
	if err != nil {
		return nil, err
	}
	var row store.SetRoleRow
	err = s.changeMembers(ctx, caller.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		current, err := q.Member(ctx, target)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoMember
		}
		if err != nil {
			return err
		}
		self, err := actingRole(ctx, q, p, caller)
		if err != nil {
			return err
		}
		from := auth.Role(current.Role)
		toAccess, toID, err := roleAccess(ctx, q, to, "body.role", apps...)
		if err != nil {
			return err
		}
		fromGrants, err := memberGrants(ctx, q, target, from)
		if err != nil {
			return err
		}
		fromAccess := access.Compile(auth.Membership{Role: from, Grants: fromGrants}, apps...)
		_, widening := toAccess.Beyond(fromAccess)
		lowering := target == user && !widening
		if !lowering {
			if !canManage(self, from, to) {
				return errForbidden("give or change that role")
			}
			// Nobody gives a role holding more than they do, nor changes someone who holds more than they do.
			mine := access.Compile(self, apps...)
			if name, beyond := toAccess.Beyond(mine); beyond {
				return huma.Error403Forbidden("That role holds " + name + " wider than you do: nobody gives a " +
					"role holding what they don't hold.")
			}
			if name, beyond := fromAccess.Beyond(mine); beyond && target != user {
				return huma.Error403Forbidden("They hold " + name + " wider than you do: nobody changes the role " +
					"of someone holding what they don't hold.")
			}
		}
		if err := keepOwner(ctx, q, from, to); err != nil {
			return err
		}
		if to == auth.RoleOwner && from != auth.RoleOwner {
			w, err := q.CurrentWorkspace(ctx)
			if err != nil {
				return err
			}
			if err := s.checkNewOwner(ctx, q, w, target); err != nil {
				return err
			}
		}
		if row, err = q.SetRole(ctx, store.SetRoleParams{UserID: target, Role: string(to), RoleID: toID}); err != nil || from == to {
			return err
		}
		if err := s.memberRoleChanged(ctx, tx, target, string(to), string(from)); err != nil {
			return err
		}
		// Making someone an owner is the first of transferring ownership's two steps, and the one that hands it on.
		action := securitylog.MemberRoleChanged
		if to == auth.RoleOwner {
			action = securitylog.OwnershipGranted
		}
		return record(ctx, tx, caller.Workspace, securitylog.Event{Action: action,
			Subjects: map[string]uuid.UUID{"member_id": target}}.By(p), target)
	})
	if err != nil {
		return nil, err
	}
	people, err := s.peopleByID(ctx, []uuid.UUID{target})
	if err != nil {
		return nil, err
	}
	return &memberOutput{Body: toMember(row.UserID, row.Role, row.CreatedAt, people)}, nil
}

func (s *Service) deleteMember(ctx context.Context, in *MemberPath) (*struct{}, error) {
	p, caller, target, err := s.memberRequest(ctx, in)
	if err != nil {
		return nil, err
	}
	user := p.User
	err = s.changeMembers(ctx, caller.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		current, err := q.Member(ctx, target)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoMember
		}
		if err != nil {
			return err
		}
		self, err := actingRole(ctx, q, p, caller)
		if err != nil {
			return err
		}
		role := auth.Role(current.Role)
		if target != user && !canManage(self, role, role) {
			return errForbidden("remove them")
		}
		if err := keepOwner(ctx, q, role, ""); err != nil {
			return err
		}
		if _, err := q.RemoveMember(ctx, target); err != nil {
			return err
		}
		// Before the removal commits, so a failure to tell apps keeps them a member, to be removed again: apps' change
		// is the one that stands should this transaction fail after it, and a lost grant is the safe way to be wrong.
		if s.apps == nil {
			return errors.New("tenants: no apps client to tell of a departure (WithApps)")
		}
		d := appsclient.Departure{User: typeid.UserID(target), Workspace: typeid.WorkspaceID(caller.Workspace), By: typeid.UserID(user)}
		if p.AsWorkspace() && !p.AsInstallation() {
			d.ByWorkspaceAccessToken = typeid.WorkspaceAccessTokenID(p.CredentialID)
		}
		if err := s.apps.Depart(ctx, d); err != nil {
			return err
		}
		e := securitylog.Event{Action: securitylog.MemberRemoved,
			Subjects: map[string]uuid.UUID{"member_id": target}}.By(p)
		reason := tenantsclient.ReasonRemoved
		if target == user {
			e.Action = securitylog.MemberLeft
			reason = tenantsclient.ReasonLeft
		}
		if err := s.memberRemoved(ctx, tx, target, current.Role, reason); err != nil {
			return err
		}
		return record(ctx, tx, caller.Workspace, e, target)
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// memberRequest is who's asking (a person, or the workspace itself by its access token, with no user), their
// membership, and the member they name, which must be a user ID: anything else names nobody, 404.
func (s *Service) memberRequest(ctx context.Context, in *MemberPath) (p auth.Principal, m auth.Membership,
	target uuid.UUID, err error) {
	p, ok := auth.PrincipalFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return p, m, target, errSignIn
	}
	return p, m, in.MemberID.UUID(), nil
}

// actingRole is the role the caller acts with, read under the memberships' lock: a person's own, as it is now, or, for
// the workspace acting as itself, the role its principal acts with at most (auth.Principal.Role), which the edge put in
// its membership. A person who's no longer a member has none.
func actingRole(ctx context.Context, q *store.Queries, p auth.Principal, m auth.Membership) (auth.Membership,
	error) {
	if p.AsWorkspace() {
		return m, nil
	}
	self, err := q.Member(ctx, p.User)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Membership{Workspace: m.Workspace}, nil
	}
	if err != nil {
		return auth.Membership{}, err
	}
	acting := auth.Membership{Workspace: m.Workspace, Role: auth.Role(self.Role)}
	if acting.Grants, err = memberGrants(ctx, q, p.User, acting.Role); err != nil {
		return auth.Membership{}, err
	}
	acting.TeamGrants, acting.Teams, err = memberTeams(ctx, q, p.User)
	return acting, err
}

// changeMembers runs fn in the workspace's tenant, holding its memberships' lock, so changes to them take turns and
// each sees what the last left. A commit that would leave the workspace with no owner is errLastOwner, whatever
// path got there (the database's memberships_owner_check).
func (s *Service) changeMembers(ctx context.Context, workspace uuid.UUID,
	fn func(tx pgx.Tx, q *store.Queries) error) error {
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		return fn(tx, q)
	})
	if isOwnerCheck(err) {
		return errLastOwner
	}
	return err
}

// keepOwner refuses taking an owner's role away (to anything else, or "" for removing them) when they're the last.
func keepOwner(ctx context.Context, q *store.Queries, from, to auth.Role) error {
	if from != auth.RoleOwner || to == auth.RoleOwner {
		return nil
	}
	owners, err := q.OwnerCount(ctx)
	if err != nil {
		return err
	}
	if owners <= 1 {
		return errLastOwner
	}
	return nil
}

// peopleByID asks identity for the people with these IDs.
func (s *Service) peopleByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]client.Person, error) {
	if s.people == nil {
		return nil, errors.New("tenants: no identity client (WithPeople)")
	}
	return s.people.People(ctx, ids)
}

// toMember is a membership as the API shows it, with what identity says of the person.
func toMember(user uuid.UUID, role string, joined time.Time, people map[uuid.UUID]client.Person) Member {
	p := people[user]
	return Member{ID: typeid.UserID(user), Name: p.Name, Email: p.Email, AvatarURL: p.AvatarURL, Role: auth.Role(role),
		JoinedAt: joined.UTC()}
}

// isOwnerCheck reports whether err is the database refusing a workspace with no owner.
func isOwnerCheck(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.ConstraintName == "memberships_owner_check"
}
