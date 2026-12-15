package tenants

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Team grants and teams within teams (docs/engineering/permissions.md#teams). A team grants permissions, each at a
// reach, as a role does: a member holds what their role grants and what every team they're in grants, and the teams
// above those, each permission at the widest reach any of them gives. Owners and admins, or anyone with teams:manage,
// set what a team grants and which team it's in; a team's maintainers choose who's in it, never what it grants.
// Nobody grants what they don't hold: setting a team's grants, or putting a team in another, asks that the caller holds
// everything the team would grant, and changing a team's grants, that they hold what it grants already.

// maxTeamDepth is how many teams may be above a team: the closure's depth_check refuses more too.
const maxTeamDepth = 8

func (s *Service) registerTeamGrants(api huma.API, tags []string) {
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "update-workspace-team-grants", Security: auth.SessionOnly(),
		Method: http.MethodPut, Path: "/workspaces/{workspaceId}/teams/{teamId}/grants", Tags: tags,
		Summary: "Set what a team grants",
		Description: "Sets what the team grants, whole: each permission at its reach, as a role's grants are. Its " +
			"members, and those of every team below it, hold them from their next request, beside what their role " +
			"grants, each permission at the widest reach either gives. Only by someone who holds every permission " +
			"it would grant, and every one it grants now, at its reach or wider: 403 naming the first they don't. A " +
			"permission nobody declares, or a reach it can't have, is 422. Asks for a recent sign-in. Answers with " +
			"the team. Send its `version` in `If-Match` to change it only as you last saw it: 412 if it has changed " +
			"since.",
		Extensions: httpapi.Permission(manageTeams, httpapi.NotTool("changes who or what may reach the workspace: "+
			"a person decides it")),
	}), s.setTeamGrants)
}

type setTeamGrantsInput struct {
	TeamPath
	httpapi.Precondition
	Body struct {
		Grants []RoleGrant `json:"grants" maxItems:"2000" nullable:"false" doc:"What it grants, whole, by permission: empty grants nothing."`
	}
}

func (s *Service) setTeamGrants(ctx context.Context, in *setTeamGrantsInput) (*teamOutput, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	apps, err := s.appPermissions(ctx)
	if err != nil {
		return nil, err
	}
	grants, err := grantsOf("body.grants", in.Body.Grants, apps...)
	if err != nil {
		return nil, err
	}
	self := access.Compile(m, apps...)
	if name, beyond := teamAccess(grants, apps...).Beyond(self); beyond {
		return nil, huma.Error403Forbidden("This would grant " + name + " wider than you hold it: nobody grants " +
			"what they don't hold.")
	}
	id := in.TeamID.UUID()
	var after store.TeamRow
	var granted []RoleGrant
	err = s.onTeam(ctx, user, m, id, func(tx pgx.Tx, q *store.Queries, t store.TeamRow) error {
		if check && t.Version != expected {
			return httpapi.PreconditionFailed()
		}
		before, err := teamGrants(ctx, q, id)
		if err != nil {
			return err
		}
		if name, beyond := teamAccess(before, apps...).Beyond(self); beyond {
			return huma.Error403Forbidden("This team grants " + name + " wider than you hold it: only someone who " +
				"holds everything a team grants changes it.")
		}
		if maps.Equal(before, grants) {
			return nil
		}
		params := store.UpdateTeamParams{ID: id}
		if check {
			params.Expected = &expected
		}
		if _, err := q.UpdateTeam(ctx, params); errors.Is(err, pgx.ErrNoRows) {
			return httpapi.PreconditionFailed() // it's there (onTeam found it), at another version
		} else if err != nil {
			return err
		}
		if err := q.ClearTeamGrants(ctx, id); err != nil {
			return err
		}
		list := toGrants(grants)
		g := store.GrantToTeamParams{TeamID: id}
		for _, r := range list {
			g.Permissions, g.Reaches = append(g.Permissions, r.Permission), append(g.Reaches, r.Reach)
		}
		if len(list) > 0 {
			if err := q.GrantToTeam(ctx, g); err != nil {
				return err
			}
		}
		if err := record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TeamGrantsChanged, User: user,
			Subjects: map[string]uuid.UUID{"team_id": id}}); err != nil {
			return err
		}
		return s.teamGrantsChanged(ctx, tx, id, list)
	})
	if err != nil {
		return nil, err
	}
	err = s.onTeam(ctx, user, m, id, func(_ pgx.Tx, q *store.Queries, t store.TeamRow) (err error) {
		after = t
		granted, err = teamGrantList(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &teamOutput{ETag: httpapi.VersionTag(after.Version), Body: toTeam(after, granted)}, nil
}

// moveTeam puts the team with this ID in parent's, or at the top for nil, from where it was (before): under the
// workspace's teams lock, so two moves take turns and neither makes a cycle the other didn't see. The caller holds
// what the new parent, and the teams above it, grant: the team's members would hold it. A parent that's the team, or
// a team in it, is 422, and so is a tree more than maxTeamDepth teams deep.
func (s *Service) moveTeam(ctx context.Context, tx pgx.Tx, q *store.Queries, user uuid.UUID, m auth.Membership,
	id uuid.UUID, before, parent *uuid.UUID) error {
	if err := q.LockTeams(ctx); err != nil {
		return err
	}
	if sameTeam(before, parent) {
		return nil
	}
	if parent != nil {
		if _, err := q.Team(ctx, store.TeamParams{ID: *parent, UserID: user}); errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.parent_id", "is no team in this workspace")
		} else if err != nil {
			return err
		}
		within, err := q.IsTeamBelow(ctx, store.IsTeamBelowParams{ID: *parent, AncestorID: id})
		if err != nil {
			return err
		}
		if within {
			return invalid("body.parent_id", "is this team, or a team in it: a team can't be in itself")
		}
		above, err := q.TeamDepths(ctx, *parent)
		if err != nil {
			return err
		}
		mine, err := q.TeamDepths(ctx, id)
		if err != nil {
			return err
		}
		if above.Above+1+mine.Below > maxTeamDepth {
			return invalid("body.parent_id", "would put a team more than 8 teams deep")
		}
		gains, err := reachedGrants(ctx, q, *parent)
		if err != nil {
			return err
		}
		apps, err := s.appPermissions(ctx)
		if err != nil {
			return err
		}
		if name, beyond := teamAccess(gains, apps...).Beyond(access.Compile(m, apps...)); beyond {
			return huma.Error403Forbidden("That team grants " + name + " wider than you hold it, which this team's " +
				"members would hold: nobody grants what they don't hold.")
		}
	}
	if err := q.DetachTeam(ctx, id); err != nil {
		return err
	}
	if parent != nil {
		if err := q.AttachTeam(ctx, store.AttachTeamParams{ParentID: *parent, ID: id}); err != nil {
			return err
		}
	}
	if err := q.SetTeamParent(ctx, store.SetTeamParentParams{ID: id, ParentID: parent}); err != nil {
		return err
	}
	if err := record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TeamParentChanged, User: user,
		Subjects: map[string]uuid.UUID{"team_id": id}}); err != nil {
		return err
	}
	return s.teamParentChanged(ctx, tx, id, parent, before)
}

// lowerTeams moves the teams in the team with this ID, about to be deleted, to its parent: each a level nearer the top,
// with its event. Deleting the team takes the rest of its closure with it.
func (s *Service) lowerTeams(ctx context.Context, tx pgx.Tx, q *store.Queries, id uuid.UUID, parent *uuid.UUID) error {
	if err := q.LockTeams(ctx); err != nil {
		return err
	}
	children, err := q.ChildTeams(ctx, &id)
	if err != nil {
		return err
	}
	if len(children) == 0 {
		return nil
	}
	if err := q.CloseTeamGap(ctx, id); err != nil {
		return err
	}
	for _, c := range children {
		if err := s.teamParentChanged(ctx, tx, c, parent, &id); err != nil {
			return err
		}
	}
	return nil
}

// sameTeam reports whether two optional teams are the same, or both none.
func sameTeam(a, b *uuid.UUID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// teamAccess is what grants give, as access compares it: Compile, from grants alone, with apps, the permissions the
// workspace's installed apps declare.
func teamAccess(grants map[string]string, apps ...access.Permission) access.Access {
	if grants == nil {
		grants = map[string]string{}
	}
	return access.Compile(auth.Membership{Grants: grants}, apps...)
}

// teamGrants is what the team with this ID grants, as a membership carries it.
func teamGrants(ctx context.Context, q *store.Queries, id uuid.UUID) (map[string]string, error) {
	rows, err := q.TeamGrants(ctx, id)
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Permission] = r.Reach
	}
	return out, err
}

// teamGrantList is what the team with this ID grants, as the API shows it.
func teamGrantList(ctx context.Context, q *store.Queries, id uuid.UUID) ([]RoleGrant, error) {
	grants, err := teamGrants(ctx, q, id)
	return toGrants(grants), err
}

// reachedGrants is what a member of the team with this ID holds through it: its grants, and those of the teams above
// it, each at the widest reach.
func reachedGrants(ctx context.Context, q *store.Queries, id uuid.UUID) (map[string]string, error) {
	out, err := teamGrants(ctx, q, id)
	if err != nil {
		return nil, err
	}
	inherited, err := q.InheritedTeamGrants(ctx, id)
	for _, g := range inherited {
		out[g.Permission] = wider(out[g.Permission], g.Reach)
	}
	return out, err
}

// memberTeams is what a member's teams grant them, and the teams above those, each permission at the widest reach any
// of them gives, nil for nothing; and the teams whose records they reach at team level.
func memberTeams(ctx context.Context, q *store.Queries, user uuid.UUID) (map[string]string, []uuid.UUID, error) {
	rows, err := q.MemberTeamGrants(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	var grants map[string]string
	for _, g := range rows {
		if grants == nil {
			grants = map[string]string{}
		}
		grants[g.Permission] = wider(grants[g.Permission], g.Reach)
	}
	teams, err := q.MemberTeams(ctx, user)
	if len(teams) == 0 {
		teams = nil
	}
	return grants, teams, err
}

// wider is the wider of two reaches as the API writes them, "" being none.
func wider(a, b string) string {
	ra, _ := access.ParseReach(a)
	rb, _ := access.ParseReach(b)
	if rb > ra {
		return b
	}
	return a
}

func (s *Service) teamGrantsChanged(ctx context.Context, tx pgx.Tx, id uuid.UUID, grants []RoleGrant) error {
	out := tenantsclient.TeamGrantsChanged{Team: typeid.TeamID(id), Grants: []tenantsclient.TeamGrant{}}
	for _, g := range grants {
		out.Grants = append(out.Grants, tenantsclient.TeamGrant{Permission: g.Permission, Reach: g.Reach})
	}
	_, err := tenantsclient.WorkspaceTeamGrantsChanged.Record(ctx, tx, s.events, typeid.TeamID(id), out)
	return err
}

func (s *Service) teamParentChanged(ctx context.Context, tx pgx.Tx, id uuid.UUID, parent, before *uuid.UUID) error {
	_, err := tenantsclient.WorkspaceTeamParentChanged.Record(ctx, tx, s.events, typeid.TeamID(id),
		tenantsclient.TeamParentChanged{Team: typeid.TeamID(id), Parent: teamRef(parent),
			PreviousParent: teamRef(before)})
	return err
}

// teamRef is an optional team as the API names it.
func teamRef(id *uuid.UUID) *typeid.TeamID {
	if id == nil {
		return nil
	}
	t := typeid.TeamID(*id)
	return &t
}
