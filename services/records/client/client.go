// Package client is the records service's client: whether the records values point at exist in a workspace, over
// HTTP (internal/rpc), in process or remote; and the checker every app validating values with internal/fields uses.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// ReferencesPath is the endpoint saying which records of some aren't a workspace's, or are in its trash:
// ReferencesRequest in; References out, 200.
const ReferencesPath = "/reference-checks"

// MaxReferences is the most records one check names.
const MaxReferences = 1000

// Ref is a record: its object's key and its ID, bare.
type Ref struct {
	Object string    `json:"object"`
	ID     uuid.UUID `json:"id"`
}

// ReferencesRequest names the workspace and the records.
type ReferencesRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Refs      []Ref              `json:"refs"`
}

// References are those of the request's records that aren't there.
type References struct {
	Missing []Ref `json:"missing"`
}

// Client is the client.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// RECORDS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Missing returns those of refs that aren't records of workspace out of its trash.
func (c *Client) Missing(ctx context.Context, workspace uuid.UUID, refs []fields.Ref) ([]fields.Ref, error) {
	in := ReferencesRequest{Workspace: typeid.WorkspaceID(workspace), Refs: make([]Ref, 0, len(refs))}
	for _, r := range refs {
		in.Refs = append(in.Refs, Ref{Object: r.Object, ID: r.ID})
	}
	var out References
	status, err := c.rpc.Post(ctx, ReferencesPath, in, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("records: references: %d", status)
	}
	missing := make([]fields.Ref, 0, len(out.Missing))
	for _, r := range out.Missing {
		missing = append(missing, fields.Ref{Object: r.Object, ID: r.ID})
	}
	return missing, nil
}

// People says which of some people and teams aren't a workspace's: the tenants service's client.
type People interface {
	Absent(ctx context.Context, workspace uuid.UUID, users, teams []uuid.UUID) ([]uuid.UUID, []uuid.UUID, error)
}

// Checker is the fields.Checker every app validating values uses: records through the records service, people and
// teams through the tenants service, each in the request's workspace (package tenancy).
type Checker struct {
	Records *Client
	People  People
}

var errNoWorkspace = errors.New("records: checking values outside a workspace")

// MissingRecords implements fields.Checker.
func (c Checker) MissingRecords(ctx context.Context, refs []fields.Ref) ([]fields.Ref, error) {
	ws, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, errNoWorkspace
	}
	return c.Records.Missing(ctx, ws, refs)
}

// MissingMembers implements fields.Checker.
func (c Checker) MissingMembers(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	ws, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, errNoWorkspace
	}
	users, _, err := c.People.Absent(ctx, ws, ids, nil)
	return users, err
}

// MissingTeams implements fields.Checker.
func (c Checker) MissingTeams(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	ws, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, errNoWorkspace
	}
	_, teams, err := c.People.Absent(ctx, ws, nil, ids)
	return teams, err
}
