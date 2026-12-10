// Package client is the objects service's client, for every service that keeps records: an object's definitions in a
// workspace, over HTTP (internal/rpc), in process or remote, cached by the workspace's configuration's revision.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"uuid"

	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// SchemasPath is the endpoint answering an object's definitions in a workspace: SchemaRequest in; Schema out, 200, or
// 404 when the workspace has no such object.
const SchemasPath = "/schemas"

// SchemaRequest names the workspace and the object, and the revision of the workspace's configuration the caller
// holds the object's definitions as of, 0 for none: when it's still the latest, the answer is Unchanged, without them.
type SchemaRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Object    string             `json:"object"`
	Known     int64              `json:"known_revision"`
}

// Schema is an object's definitions as of a revision: its built-in fields and the workspace's, and the prefix of the
// records' IDs of every object its references may point at.
type Schema struct {
	Revision  int64             `json:"revision"`
	Unchanged bool              `json:"unchanged"`
	Object    fields.Object     `json:"object"`
	Prefixes  map[string]string `json:"prefixes"`
}

// Prefix is the prefix of the records' IDs of an object the schema's references may point at, "" for none.
func (s Schema) Prefix(object string) string { return s.Prefixes[object] }

// ErrNoObject is the workspace having no such object.
var ErrNoObject = errors.New("objects: no such object")

// Client is the client. It keeps each object's definitions it's been given, by workspace, and asks only whether the
// workspace's configuration has moved on since.
type Client struct {
	rpc   *rpc.Client
	mu    sync.Mutex
	cache map[cacheKey]Schema
}

type cacheKey struct {
	workspace uuid.UUID
	object    string
}

// maxCached is how many objects' definitions a client keeps before it starts afresh.
const maxCached = 10000

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// OBJECTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c, cache: map[cacheKey]Schema{}} }

// Schema returns object's definitions in workspace as of its configuration's latest revision.
func (c *Client) Schema(ctx context.Context, workspace uuid.UUID, object string) (Schema, error) {
	key := cacheKey{workspace, object}
	c.mu.Lock()
	held, ok := c.cache[key]
	c.mu.Unlock()
	in := SchemaRequest{Workspace: typeid.WorkspaceID(workspace), Object: object}
	if ok {
		in.Known = held.Revision
	}
	var out Schema
	status, err := c.rpc.Post(ctx, SchemasPath, in, &out)
	switch {
	case err != nil:
		return Schema{}, err
	case status == http.StatusNotFound:
		return Schema{}, ErrNoObject
	case status != http.StatusOK:
		return Schema{}, fmt.Errorf("objects: schema: %d", status)
	case out.Unchanged && ok:
		return held, nil
	case out.Unchanged:
		return Schema{}, errors.New("objects: schema: unchanged from nothing")
	}
	c.mu.Lock()
	if len(c.cache) >= maxCached {
		c.cache = map[cacheKey]Schema{}
	}
	c.cache[key] = out
	c.mu.Unlock()
	return out, nil
}
