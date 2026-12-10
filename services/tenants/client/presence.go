package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// PresencePath is the endpoint saying which of some people and teams are a workspace's, for a field that names a
// member or a team (internal/fields): PresenceRequest in; Presence out, 200, or 404 when there's no such workspace.
const PresencePath = "/presence-checks"

// MaxPresence is the most people, and the most teams, one check names.
const MaxPresence = 1000

// PresenceRequest names the workspace, and the people and teams to look for in it.
type PresenceRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Users     []typeid.UserID    `json:"user_ids"`
	Teams     []typeid.TeamID    `json:"team_ids"`
}

// Presence is those of the request's people who aren't the workspace's members, and of its teams that aren't its.
type Presence struct {
	MissingUsers []typeid.UserID `json:"missing_user_ids"`
	MissingTeams []typeid.TeamID `json:"missing_team_ids"`
}

// Absent returns those of users who aren't members of the workspace, and of teams that aren't its teams.
func (c *Client) Absent(ctx context.Context, workspace uuid.UUID, users, teams []uuid.UUID) (missingUsers,
	missingTeams []uuid.UUID, err error) {
	in := PresenceRequest{Workspace: typeid.WorkspaceID(workspace), Users: []typeid.UserID{}, Teams: []typeid.TeamID{}}
	for _, u := range users {
		in.Users = append(in.Users, typeid.UserID(u))
	}
	for _, t := range teams {
		in.Teams = append(in.Teams, typeid.TeamID(t))
	}
	var out Presence
	status, err := c.rpc.Post(ctx, PresencePath, in, &out)
	switch {
	case err != nil:
		return nil, nil, err
	case status == http.StatusNotFound:
		return nil, nil, auth.ErrNoWorkspace
	case status != http.StatusOK:
		return nil, nil, fmt.Errorf("tenants: presence: %d", status)
	}
	for _, u := range out.MissingUsers {
		missingUsers = append(missingUsers, u.UUID())
	}
	for _, t := range out.MissingTeams {
		missingTeams = append(missingTeams, t.UUID())
	}
	return missingUsers, missingTeams, nil
}
