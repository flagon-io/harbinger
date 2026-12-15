// Package client is the apps service's client, for other services and the edge: its internal endpoints, over HTTP
// (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The endpoints.
const (
	// AuthenticatePath proves an OAuth access token or an installation token: AuthenticateRequest in; Principal out,
	// 200, or 401 when the token proves no one.
	AuthenticatePath = "/authenticate"
	// DeparturesPath says a person is no longer in a workspace, removed or gone of their own accord: Departure in;
	// 204. Every grant of theirs stops reaching it for good, so joining again revives none, and a grant that reached
	// only it has its token families revoked. Saying it twice changes nothing more.
	DeparturesPath = "/departures"
	// ClosuresPath ends every grant a person has made, when they delete their account: Person in; 204. Each is
	// revoked with its tokens, reaches no workspace, and requests waiting for their decision are gone. Saying it twice
	// changes nothing more.
	ClosuresPath = "/closures"
	// PersonExportsPath is every grant a person has made, revoked ones included: Person in; []ExportedGrant out, 200.
	PersonExportsPath = "/person-exports"
)

// Person names a person.
type Person struct {
	User typeid.UserID `json:"user_id"`
}

// ExportedGrant is a grant a person made an app, for their export: never a token.
type ExportedGrant struct {
	ID            typeid.AuthorizationID `json:"id"`
	App           string                 `json:"app"`
	Scopes        []string               `json:"scopes"`
	WorkspaceMode string                 `json:"workspace_mode"`
	Workspaces    []typeid.WorkspaceID   `json:"workspaces"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
	LastUsedAt    *time.Time             `json:"last_used_at"`
	RevokedAt     *time.Time             `json:"revoked_at"`
}

// Departure is who left which workspace, and who removed them: themselves, when they left, or the workspace itself,
// by its access token (ByWorkspaceAccessToken), with no person (By zero).
type Departure struct {
	User                   typeid.UserID                 `json:"user_id"`
	Workspace              typeid.WorkspaceID            `json:"workspace_id"`
	By                     typeid.UserID                 `json:"by_user_id"`
	ByWorkspaceAccessToken typeid.WorkspaceAccessTokenID `json:"by_workspace_access_token_id"`
}

// AuthenticateRequest is the token to prove.
type AuthenticateRequest struct {
	Token string `json:"token"`
}

// Principal is who an OAuth access token acts for, or what an installation token acts as, as auth.Principal says, on
// the wire. An installation token's has no user, grant or resource: its kind, its own ID (InstallationToken), its
// workspace, its installation and the app's own permissions it holds.
type Principal struct {
	Kind         credential.Kind           `json:"kind"`
	User         typeid.UserID             `json:"user_id"`
	CredentialID typeid.OAuthAccessTokenID `json:"credential_id"`
	// InstallationToken is an installation token's own ID, in CredentialID's place.
	InstallationToken typeid.InstallationTokenID `json:"installation_token_id"`
	Workspace         typeid.WorkspaceID         `json:"workspace_id"`
	Installation      typeid.InstallationID      `json:"installation_id"`
	Permissions       []string                   `json:"permissions"`
	Scopes            []string                   `json:"scopes"`
	App               typeid.AppID               `json:"app_id"`
	Authorization     typeid.AuthorizationID     `json:"authorization_id"`
	Resource          string                     `json:"resource"`
	AllWorkspaces     bool                       `json:"all_workspaces"`
	Workspaces        []typeid.WorkspaceID       `json:"workspaces"`
	// CreatedAt is when the token's family began, and ExpiresAt when the token stops working (auth.Principal).
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// FromPrincipal is p on the wire.
func FromPrincipal(p auth.Principal) Principal {
	if p.Kind == credential.InstallationToken {
		return Principal{Kind: p.Kind, InstallationToken: typeid.InstallationTokenID(p.CredentialID), Scopes: p.Scopes,
			App: typeid.AppID(p.App), Workspace: typeid.WorkspaceID(p.Workspace),
			Installation: typeid.InstallationID(p.Installation), Permissions: p.Permissions,
			Workspaces: []typeid.WorkspaceID{}, CreatedAt: p.CredentialCreatedAt, ExpiresAt: p.CredentialExpiresAt}
	}
	return Principal{Kind: credential.OAuthAccessToken, User: typeid.UserID(p.User),
		CredentialID: typeid.OAuthAccessTokenID(p.CredentialID), Scopes: p.Scopes, App: typeid.AppID(p.App),
		Authorization: typeid.AuthorizationID(p.Authorization), Resource: string(p.Resource), AllWorkspaces: p.AllWorkspaces,
		Workspaces: typeid.IDs[typeid.WorkspaceID](p.Workspaces), Permissions: []string{}, CreatedAt: p.CredentialCreatedAt,
		ExpiresAt: p.CredentialExpiresAt}
}

// Client calls the apps service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// APPS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Authenticate implements auth.Credentials for OAuth access tokens (hba_) and installation tokens (hbi_).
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
	if p.Kind == credential.InstallationToken {
		return auth.Principal{Kind: credential.InstallationToken, CredentialID: p.InstallationToken.UUID(),
			Scopes: p.Scopes, App: p.App.UUID(), Workspace: p.Workspace.UUID(), Installation: p.Installation.UUID(),
			Permissions: p.Permissions, CredentialCreatedAt: p.CreatedAt, CredentialExpiresAt: p.ExpiresAt}, nil
	}
	return auth.Principal{User: p.User.UUID(), Kind: credential.OAuthAccessToken, CredentialID: p.CredentialID.UUID(),
		Scopes: p.Scopes, App: p.App.UUID(), Authorization: p.Authorization.UUID(), Resource: auth.Resource(p.Resource),
		AllWorkspaces: p.AllWorkspaces, Workspaces: typeid.UUIDs(p.Workspaces), CredentialCreatedAt: p.CreatedAt,
		CredentialExpiresAt: p.ExpiresAt}, nil
}

// Depart tells apps that d.User is no longer in d.Workspace, so no grant of theirs reaches it again.
func (c *Client) Depart(ctx context.Context, d Departure) error {
	status, err := c.rpc.Post(ctx, DeparturesPath, d, nil)
	switch {
	case err != nil:
		return err
	case status != http.StatusNoContent:
		return fmt.Errorf("apps: departing: %d", status)
	}
	return nil
}

// Close ends every grant user has made: their account is being deleted.
func (c *Client) Close(ctx context.Context, user uuid.UUID) error {
	status, err := c.rpc.Post(ctx, ClosuresPath, Person{User: typeid.UserID(user)}, nil)
	switch {
	case err != nil:
		return err
	case status != http.StatusNoContent:
		return fmt.Errorf("apps: closing: %d", status)
	}
	return nil
}

// Export is every grant user has made, revoked ones included.
func (c *Client) Export(ctx context.Context, user uuid.UUID) ([]ExportedGrant, error) {
	var grants []ExportedGrant
	status, err := c.rpc.Post(ctx, PersonExportsPath, Person{User: typeid.UserID(user)}, &grants)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("apps: export: %d", status)
	}
	return grants, nil
}
