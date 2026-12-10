package client

import (
	"github.com/flagon-io/harbinger/internal/typeid"

	"context"
	"fmt"
	"net/http"
	"time"
	"uuid"
)

// Single sign-on's endpoints of identity's, for the edge and tenants.
const (
	// SignOnsPath says whether a person has a live session signed in through a workspace's single sign-on since a
	// time: SignOnRequest in; SignOn out, 200. What lets their tokens into a workspace that requires it.
	SignOnsPath = "/sign-ons"
	// SSOLinksPath says which of some people have signed in through a workspace's single sign-on with an issuer:
	// SSOLinksRequest in; SSOLinks out, 200.
	SSOLinksPath = "/sso-links"
)

// SignOnRequest names the person, the workspace and since when.
type SignOnRequest struct {
	User      typeid.UserID      `json:"user_id"`
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Since     time.Time          `json:"since"`
}

// SignOn says whether they have.
type SignOn struct {
	SignedIn bool `json:"signed_in"`
}

// SSOLinksRequest names the workspace, its issuer and the people.
type SSOLinksRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Issuer    string             `json:"issuer"`
	Users     []typeid.UserID    `json:"user_ids"`
}

// SSOLinks are those of them who have.
type SSOLinks struct {
	Linked []typeid.UserID `json:"linked"`
}

// SignedInThrough implements auth.SignOns.
func (c *Client) SignedInThrough(ctx context.Context, user, workspace uuid.UUID, since time.Time) (bool, error) {
	var out SignOn
	status, err := c.rpc.Post(ctx, SignOnsPath, SignOnRequest{User: typeid.UserID(user), Workspace: typeid.WorkspaceID(workspace),
		Since: since}, &out)
	switch {
	case err != nil:
		return false, err
	case status != http.StatusOK:
		return false, fmt.Errorf("identity: sign-ons: %d", status)
	}
	return out.SignedIn, nil
}

// SSOLinked is which of users have signed in through the workspace's single sign-on with issuer.
func (c *Client) SSOLinked(ctx context.Context, workspace uuid.UUID, issuer string, users []uuid.UUID) (
	[]uuid.UUID, error) {
	var out SSOLinks
	status, err := c.rpc.Post(ctx, SSOLinksPath, SSOLinksRequest{Workspace: typeid.WorkspaceID(workspace), Issuer: issuer,
		Users: typeid.IDs[typeid.UserID](users)},
		&out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("identity: sso links: %d", status)
	}
	return typeid.UUIDs(out.Linked), nil
}
