// Package client is the apps service's client, for other services and the edge: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/rpc"
)

// AuthenticatePath is the endpoint proving an OAuth access token: AuthenticateRequest in; Principal out, 200, or 401
// when the token proves no one.
const AuthenticatePath = "/authenticate"

// AuthenticateRequest is the token to prove.
type AuthenticateRequest struct {
	Token string `json:"token"`
}

// Principal is who an OAuth access token acts for, as auth.Principal says, on the wire.
type Principal struct {
	User          uuid.UUID   `json:"user_id"`
	CredentialID  uuid.UUID   `json:"credential_id"`
	Scopes        []string    `json:"scopes"`
	App           uuid.UUID   `json:"app_id"`
	Authorization uuid.UUID   `json:"authorization_id"`
	Resource      string      `json:"resource"`
	AllWorkspaces bool        `json:"all_workspaces"`
	Workspaces    []uuid.UUID `json:"workspaces"`
}

// FromPrincipal is p on the wire.
func FromPrincipal(p auth.Principal) Principal {
	return Principal{User: p.User, CredentialID: p.CredentialID, Scopes: p.Scopes, App: p.App,
		Authorization: p.Authorization, Resource: string(p.Resource), AllWorkspaces: p.AllWorkspaces,
		Workspaces: p.Workspaces}
}

// Client calls the apps service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// APPS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Authenticate implements auth.Credentials for OAuth access tokens (hba_).
func (c *Client) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	var p Principal
	status, err := c.rpc.Post(ctx, AuthenticatePath, AuthenticateRequest{Token: secret}, &p)
	switch {
	case err != nil:
		return auth.Principal{}, err
	case status == http.StatusUnauthorized:
		return auth.Principal{}, auth.ErrNoCredential
	case status != http.StatusOK:
		return auth.Principal{}, fmt.Errorf("apps: authenticating: %d", status)
	}
	return auth.Principal{User: p.User, Kind: credential.OAuthAccessToken, CredentialID: p.CredentialID,
		Scopes: p.Scopes, App: p.App, Authorization: p.Authorization, Resource: auth.Resource(p.Resource),
		AllWorkspaces: p.AllWorkspaces, Workspaces: p.Workspaces}, nil
}
