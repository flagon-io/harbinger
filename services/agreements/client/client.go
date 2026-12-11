// Package client is the agreements service's client, for other services: its event log, over HTTP (internal/rpc),
// in process or remote.
package client

import "github.com/flagon-io/harbinger/internal/rpc"

// Client calls the agreements service's internal endpoints.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// AGREEMENTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }
