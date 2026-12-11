// Package client is the sales service's client: its deals, as other services name them, over HTTP (internal/rpc), in
// process or remote.
package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// DealObject is a deal's object key, as a record's life names it.
const DealObject = "sales.deal"

// DealLookupsPath finds deals by ID in a workspace: Lookup in, Found out (200). An ID that isn't one of the
// workspace's deals, another workspace's included, is left out of the answer; a trashed one is there, Deleted.
const DealLookupsPath = "/deal-lookups"

// MaxLookup is the most IDs one lookup takes.
const MaxLookup = 100

// Lookup names the deals to find, in one workspace.
type Lookup struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	IDs       []typeid.DealID    `json:"ids"`
}

// Found is what a lookup found.
type Found struct {
	Deals []Deal `json:"deals"`
}

// Deal is what another service learns of a deal: enough to check a reference to it and to name it.
type Deal struct {
	ID      typeid.DealID `json:"id"`
	Name    string        `json:"name"`
	Deleted bool          `json:"deleted"`
}

// Client calls the sales service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// SALES_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Lookup finds the workspace's deals of ids, at most MaxLookup, by ID. One that isn't the workspace's isn't in the
// map; one in the trash is, Deleted.
func (c *Client) Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Deal, error) {
	out := map[uuid.UUID]Deal{}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > MaxLookup {
		return nil, fmt.Errorf("sales: looking up %d deals, more than %d", len(ids), MaxLookup)
	}
	var found Found
	status, err := c.rpc.Post(ctx, DealLookupsPath, Lookup{Workspace: typeid.WorkspaceID(workspace),
		IDs: typeid.IDs[typeid.DealID](ids)}, &found)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("sales: looking up deals: %d", status)
	}
	for _, d := range found.Deals {
		out[d.ID.UUID()] = d
	}
	return out, nil
}
