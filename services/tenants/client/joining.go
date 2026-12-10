package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// DomainJoinsPath joins a person to a workspace at one of its verified domains open to joining
// (docs/engineering/single-sign-on.md#joining-at-a-verified-domain), by one of their verified addresses: identity's,
// for an account it has just made on the workspace's identity provider's word. DomainJoin in; 204 joined, or a member
// already; 404 when none of their addresses is at a domain open to joining there.
const DomainJoinsPath = "/domain-joins"

// DomainJoin is a person joining a workspace at its verified domain.
type DomainJoin struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	User      typeid.UserID      `json:"user_id"`
}

// ErrNotJoinable is a workspace the person may not join at a verified domain.
var ErrNotJoinable = errors.New("tenants: not open to joining")

// JoinAtDomain joins user to workspace at one of its verified domains open to joining: ErrNotJoinable when it isn't
// open to them.
func (c *Client) JoinAtDomain(ctx context.Context, in DomainJoin) error {
	status, err := c.rpc.Post(ctx, DomainJoinsPath, in, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return ErrNotJoinable
	case status != http.StatusNoContent:
		return fmt.Errorf("tenants: domain join: %d", status)
	}
	return nil
}
