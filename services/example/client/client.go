package client

import (
	"context"
	"uuid"

	"github.com/flagon-io/harbinger/internal/filter"
	"github.com/flagon-io/harbinger/internal/rpc"
)

// Client is the example service's client: its internal endpoints over internal/rpc, in process or remote.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// EXAMPLE_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// IDs answers another service's list about notes, for a related condition (filter.IDsQuery), as the caller in ctx:
// what a list reaching notes from another service is given (filter.Related's IDs).
func (c *Client) IDs(ctx context.Context, q filter.IDsQuery) ([]uuid.UUID, error) {
	return filter.RemoteIDs(c.rpc)(ctx, q)
}
