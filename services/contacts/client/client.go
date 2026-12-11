// Package client is the contacts service's client, for other services: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// LookupsPath finds contacts by ID in a workspace: Lookup in, Found out (200). An ID that isn't one of the
// workspace's contacts, another workspace's included, is left out of the answer; a trashed one is there, Deleted.
const LookupsPath = "/contact-lookups"

// MaxLookup is the most IDs one lookup takes.
const MaxLookup = 100

// Lookup names the contacts to find, in one workspace.
type Lookup struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	IDs       []typeid.ContactID `json:"ids"`
}

// Found is what a lookup found.
type Found struct {
	Contacts []Contact `json:"contacts"`
}

// The kinds of contact.
const (
	KindPerson       = "person"
	KindOrganization = "organization"
)

// Contact is what another service learns of a contact: enough to check a reference to it, to name it
// and to reach it.
type Contact struct {
	ID   typeid.ContactID `json:"id"`
	Kind string           `json:"kind"`
	Name string           `json:"name"`
	// Deleted is whether it's in the trash: a reference to it is refused, as to one that isn't there.
	Deleted bool `json:"deleted"`
	// Emails are its email addresses, the primary first; Phones its numbers in E.164, the primary first: where a
	// message to it goes.
	Emails []string `json:"emails"`
	Phones []string `json:"phones"`
}

// Client calls the contacts service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// CONTACTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Lookup finds the workspace's contacts of ids, at most MaxLookup, by ID. One that isn't the workspace's isn't in the
// map; one in the trash is, Deleted.
func (c *Client) Lookup(ctx context.Context, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Contact, error) {
	out := map[uuid.UUID]Contact{}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > MaxLookup {
		return nil, fmt.Errorf("contacts: looking up %d contacts, more than %d", len(ids), MaxLookup)
	}
	var found Found
	status, err := c.rpc.Post(ctx, LookupsPath, Lookup{Workspace: typeid.WorkspaceID(workspace),
		IDs: typeid.IDs[typeid.ContactID](ids)}, &found)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("contacts: looking up contacts: %d", status)
	}
	for _, ct := range found.Contacts {
		out[ct.ID.UUID()] = ct
	}
	return out, nil
}
