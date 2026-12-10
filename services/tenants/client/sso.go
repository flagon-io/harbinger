package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// Single sign-on's endpoints (docs/engineering/single-sign-on.md#signing-in): tenants keeps a workspace's connection
// and holds its client secret; identity proves the person, asking tenants to start and finish the provider's side, so
// the secret never leaves tenants.
const (
	// SSOAuthorizationsPath finds a workspace's single sign-on and where its provider authorizes: SSOAuthorizationRequest
	// in; SSOAuthorization out, 200. Its Failure is set when the provider's discovery document fails; 404 when there's
	// no such connection, or none a sign-in may use (untested), or the tester isn't one of its owners: one answer.
	SSOAuthorizationsPath = "/sso-authorizations"
	// SSOExchangesPath trades the provider's code for its ID token, and checks the token: SSOExchangeRequest in;
	// SSOExchange out, 200, its Failure set when the exchange or a check fails; 404 when the connection has changed
	// or gone since the sign-in started. Not idempotent: a provider takes a code once.
	SSOExchangesPath = "/sso-exchanges"
	// SSOTestsPath records an owner's successful test of a connection's settings, which puts pending ones in place:
	// SSOTest in; 204, or 404 when the settings changed since the test started.
	SSOTestsPath = "/sso-tests"
	// SSORecoveriesPath spends an owner's recovery code for a workspace that requires single sign-on: SSORecovery in;
	// 204, or 404 for a code that isn't theirs, is used, or a workspace that doesn't require it: one answer.
	SSORecoveriesPath = "/sso-recoveries"
)

// SSOAuthorizationRequest names the workspace by one of: an address's domain (a person's, as they sign in), its slug
// (its own sign-in link), or its ID with the owner testing it (Tester). Probe asks only whether there's one a sign-in
// may use, without reaching its provider: the sign-in page offering it as an address is typed.
type SSOAuthorizationRequest struct {
	Domain    string             `json:"domain,omitempty"`
	Slug      string             `json:"slug,omitempty"`
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Tester    typeid.UserID      `json:"tester_id"`
	Probe     bool               `json:"probe,omitempty"`
}

// SSOAuthorization is where to send the person: the provider's authorization endpoint, for the client the workspace
// registered. Version names the settings, so a test records only the settings it tested.
type SSOAuthorization struct {
	Workspace             typeid.WorkspaceID     `json:"workspace_id"`
	Slug                  string                 `json:"slug"`
	Connection            typeid.SSOConnectionID `json:"connection_id"`
	Version               int64                  `json:"version"`
	AuthorizationEndpoint string                 `json:"authorization_endpoint"`
	ClientID              string                 `json:"client_id"`
	Failure               *SSOFailure            `json:"failure,omitempty"`
}

// SSOExchangeRequest is the provider's code, and what the sign-in started with: the PKCE verifier, the nonce and the
// redirect URI. Test uses the settings an owner is testing (pending ones, where there are).
type SSOExchangeRequest struct {
	Workspace    typeid.WorkspaceID     `json:"workspace_id"`
	Connection   typeid.SSOConnectionID `json:"connection_id"`
	Version      int64                  `json:"version"`
	Test         bool                   `json:"test"`
	Code         string                 `json:"code"`
	CodeVerifier string                 `json:"code_verifier"`
	Nonce        string                 `json:"nonce"`
	RedirectURI  string                 `json:"redirect_uri"`
}

// SSOExchange is what the provider's ID token proves, once every check has passed: the issuer, the subject, the
// address and whether the provider verified it, whether the address is at one of the workspace's verified domains,
// and whether that domain is open to joining, so an address with no account may have one made on the provider's
// word. Or the Failure.
type SSOExchange struct {
	Issuer           string      `json:"issuer"`
	Subject          string      `json:"subject"`
	Email            string      `json:"email"`
	EmailVerified    bool        `json:"email_verified"`
	AtVerifiedDomain bool        `json:"at_verified_domain"`
	JoiningEnabled   bool        `json:"joining_enabled"`
	Failure          *SSOFailure `json:"failure,omitempty"`
}

// SSOFailure is what failed, for an owner testing it to fix: Step is discovery, exchange or id_token, Message says
// what in words (never a secret, nor what the provider sent beyond its error code).
type SSOFailure struct {
	Step    string `json:"step"`
	Message string `json:"message"`
}

// SSOTest is an owner's test that succeeded.
type SSOTest struct {
	Workspace  typeid.WorkspaceID     `json:"workspace_id"`
	Connection typeid.SSOConnectionID `json:"connection_id"`
	Version    int64                  `json:"version"`
	User       typeid.UserID          `json:"user_id"`
}

// SSORecovery is an owner's recovery code for a workspace.
type SSORecovery struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	User      typeid.UserID      `json:"user_id"`
	Code      string             `json:"code"`
}

// ErrNoSSO is a workspace without single sign-on a sign-in may use, or a recovery code that isn't good.
var ErrNoSSO = errors.New("tenants: no such single sign-on")

// SSOAuthorization finds a workspace's single sign-on: ErrNoSSO when there's none to use.
func (c *Client) SSOAuthorization(ctx context.Context, in SSOAuthorizationRequest) (SSOAuthorization, error) {
	var out SSOAuthorization
	status, err := c.rpc.Post(ctx, SSOAuthorizationsPath, in, &out)
	switch {
	case err != nil:
		return SSOAuthorization{}, err
	case status == http.StatusNotFound:
		return SSOAuthorization{}, ErrNoSSO
	case status != http.StatusOK:
		return SSOAuthorization{}, fmt.Errorf("tenants: sso authorization: %d", status)
	}
	return out, nil
}

// SSOExchange trades a code for what its ID token proves: ErrNoSSO when the connection changed or went meanwhile.
func (c *Client) SSOExchange(ctx context.Context, in SSOExchangeRequest) (SSOExchange, error) {
	var out SSOExchange
	status, err := c.rpc.Post(ctx, SSOExchangesPath, in, &out)
	switch {
	case err != nil:
		return SSOExchange{}, err
	case status == http.StatusNotFound:
		return SSOExchange{}, ErrNoSSO
	case status != http.StatusOK:
		return SSOExchange{}, fmt.Errorf("tenants: sso exchange: %d", status)
	}
	return out, nil
}

// SSOTested records a successful test: ErrNoSSO when the settings changed since it started.
func (c *Client) SSOTested(ctx context.Context, in SSOTest) error {
	status, err := c.rpc.Post(ctx, SSOTestsPath, in, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return ErrNoSSO
	case status != http.StatusNoContent:
		return fmt.Errorf("tenants: sso test: %d", status)
	}
	return nil
}

// SSORecover spends an owner's recovery code: ErrNoSSO for a code that isn't good.
func (c *Client) SSORecover(ctx context.Context, in SSORecovery) error {
	status, err := c.rpc.Post(ctx, SSORecoveriesPath, in, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return ErrNoSSO
	case status != http.StatusNoContent:
		return fmt.Errorf("tenants: sso recovery: %d", status)
	}
	return nil
}
