// Package client is the identity service's client, for the edge and other services: its internal endpoints, over
// HTTP (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/rpc"
)

// The endpoints.
const (
	// AuthenticatePath proves a session's token or a personal access token: AuthenticateRequest in; Principal out,
	// 200, or 401 when it proves no one.
	AuthenticatePath = "/authenticate"
	// MessagesPath emails a person at their primary address: Message in; 204, or 404 when there's no such person.
	// The address never leaves identity.
	MessagesPath = "/messages"
)

// AuthenticateRequest is the secret to prove.
type AuthenticateRequest struct {
	Token string `json:"token"`
}

// Principal is who a session or personal access token acts for, as auth.Principal says, on the wire.
type Principal struct {
	User         uuid.UUID `json:"user_id"`
	Kind         string    `json:"kind"`
	CredentialID uuid.UUID `json:"credential_id"`
	Scopes       []string  `json:"scopes"`
	SignedInAt   time.Time `json:"signed_in_at"`
}

// FromPrincipal is p on the wire.
func FromPrincipal(p auth.Principal) Principal {
	return Principal{User: p.User, Kind: string(p.Kind), CredentialID: p.CredentialID, Scopes: p.Scopes,
		SignedInAt: p.SignedInAt}
}

// Message is an email to a person, its words the sender's: its plain text, and the HTML beside it (mail.Layout.Compose
// builds both), which identity sends as they are.
type Message struct {
	User    uuid.UUID `json:"user_id"`
	Subject string    `json:"subject"`
	Text    string    `json:"text"`
	HTML    string    `json:"html,omitempty"`
}

// ErrNoPerson is a message to someone identity doesn't know.
var ErrNoPerson = errors.New("identity: no such person")

// Client calls the identity service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// IDENTITY_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Authenticate implements auth.Credentials for sessions' tokens and personal access tokens.
func (c *Client) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	var p Principal
	status, err := c.rpc.Post(ctx, AuthenticatePath, AuthenticateRequest{Token: secret}, &p)
	switch {
	case err != nil:
		return auth.Principal{}, err
	case status == http.StatusUnauthorized:
		return auth.Principal{}, auth.ErrNoCredential
	case status != http.StatusOK:
		return auth.Principal{}, fmt.Errorf("identity: authenticating: %d", status)
	}
	return auth.Principal{User: p.User, Kind: credential.Kind(p.Kind), CredentialID: p.CredentialID,
		Scopes: p.Scopes, SignedInAt: p.SignedInAt}, nil
}

// Tell emails the person m names at their primary address.
func (c *Client) Tell(ctx context.Context, m Message) error {
	status, err := c.rpc.Post(ctx, MessagesPath, m, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return ErrNoPerson
	case status != http.StatusNoContent:
		return fmt.Errorf("identity: telling: %d", status)
	}
	return nil
}
