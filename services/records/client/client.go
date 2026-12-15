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
	"github.com/flagon-io/harbinger/internal/filter"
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

// IDs answers another service's list about a custom object's records, for a related condition (filter.IDsQuery),
// as the caller in ctx: what a list reaching custom objects from another service is given (filter.Related's IDs).
func (c *Client) IDs(ctx context.Context, q filter.IDsQuery) ([]uuid.UUID, error) {
	return filter.RemoteIDs(c.rpc)(ctx, q)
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

// NamesPath is the endpoint naming those of some of an object's records that are a workspace's, out of its trash:
// NamesRequest in; Names out, 200.
const NamesPath = "/record-names"

// NamesRequest names the workspace, the object and the records.
type NamesRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Object    string             `json:"object"`
	IDs       []uuid.UUID        `json:"ids"`
}

// Names are those of the request's records that are there, each with its display name.
type Names struct {
	Records []NamedRecord `json:"records"`
}

// NamedRecord is a record that's there, and what names it.
type NamedRecord struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// Names returns those of an object's records ids that are workspace's, out of its trash, each with its display name:
// the readable check a record's life asks of a custom object's records.
func (c *Client) Names(ctx context.Context, workspace uuid.UUID, object string, ids []uuid.UUID) (map[uuid.UUID]string,
	error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var names Names
	status, err := c.rpc.Post(ctx, NamesPath, NamesRequest{Workspace: typeid.WorkspaceID(workspace), Object: object,
		IDs: ids}, &names)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("records: names: %d", status)
	}
	for _, r := range names.Records {
		out[r.ID] = r.Name
	}
	return out, nil
}

// TagPath is the endpoint putting a tag on a record, or taking it off, as the workspace itself, for a service acting
// for it (a workflow's run): TagRequest in; 204 out, idempotent either way. 404 is a record or a tag that isn't the
// workspace's, 409 an archived tag put on: either fails the same way every time.
const TagPath = "/record-tags"

// TagRequest is a tag to put on a record (On), or take off: the workspace, the record by its object's key and its
// TypeID, and the tag.
type TagRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Object    string             `json:"object"`
	Record    string             `json:"record_id"`
	Tag       typeid.TagID       `json:"tag_id"`
	On        bool               `json:"on"`
}

// RefusedError is a call refused for what it asked, not for the service being out of reach: sent again, it fails the same
// way.
type RefusedError struct{ Status int }

func (e *RefusedError) Error() string {
	return fmt.Sprintf("records: refused: %d %s", e.Status, http.StatusText(e.Status))
}

// SetTag puts the tag on the record, or takes it off, as the workspace itself.
func (c *Client) SetTag(ctx context.Context, in TagRequest) error {
	status, err := c.rpc.Post(ctx, TagPath, in, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusNoContent || status == http.StatusOK:
		return nil
	case status >= 400 && status < 500 && status != http.StatusTooManyRequests:
		return &RefusedError{Status: status}
	}
	return fmt.Errorf("records: tag: %d", status)
}
