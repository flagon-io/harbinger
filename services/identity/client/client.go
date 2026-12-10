// Package client is the identity service's client, for the edge and other services: its internal endpoints, over
// HTTP (internal/rpc), in process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The endpoints.
const (
	// AuthenticatePath proves a session's token or a personal access token: AuthenticateRequest in; Principal out,
	// 200, or 401 when it proves no one.
	AuthenticatePath = "/authenticate"
	// MessagesPath emails a person: Message in; 202, accepted and sent through identity's outbox, or 404 when
	// there's no such person, or 400 for a category identity doesn't know. Identity decides where, and whether, by the
	// message's category and the person's notification settings: security mail always goes, to their primary address;
	// any other category goes unless they've turned it off, to the address they route its workspace's mail to, or
	// their default. The address never leaves identity, and a message the person turned off is 202 too. A call with an
	// Idempotency-Key (rpc.WithIdempotencyKey) is accepted once: the same key again is 202, and sends nothing more.
	MessagesPath = "/messages"
	// PeoplePath is the people with some IDs, as another service may show them to those it has found may see them
	// (a workspace's members, to each other): PeopleRequest in, at most MaxPeople; []Person out, 200, leaving out an
	// ID that's nobody's.
	PeoplePath = "/people"
	// VerifiedEmailsPath is the addresses a person has proven, for a service to match against what was sent to them
	// (an invitation), never to show anyone but them: VerifiedEmailsRequest in; []string out, 200, none for someone
	// who doesn't exist.
	VerifiedEmailsPath = "/verified-emails"
	// PersonByEmailPath is whose proven address this is, for what makes someone a workspace's member by their
	// address alone (the seed's real owners, internal/seed): PersonByEmailRequest in; PersonByEmail out, 200, or 404
	// when no account has proven it.
	PersonByEmailPath = "/person-by-email"
	// ConfirmPath checks an operator's confirmation of an action (auth.Confirmations): ConfirmRequest in; 204 when
	// it's good, and used up, or 401 when it isn't.
	ConfirmPath = "/confirm"
)

// AuthenticateRequest is the secret to prove.
type AuthenticateRequest struct {
	Token string `json:"token"`
}

// Principal is who a session or personal access token acts for, as auth.Principal says, on the wire.
type Principal struct {
	User         typeid.UserID `json:"user_id"`
	Kind         string        `json:"kind"`
	CredentialID string        `json:"credential_id"`
	Scopes       []string      `json:"scopes"`
	SignedInAt   time.Time     `json:"signed_in_at"`
	// SignInMethod is how a session signed in, and SignInWorkspace the workspace whose single sign-on, or recovery
	// code, it came through (auth.Principal).
	SignInMethod    string             `json:"sign_in_method,omitempty"`
	SignInWorkspace typeid.WorkspaceID `json:"sign_in_workspace_id"`
	// CredentialCreatedAt and CredentialExpiresAt are a token's making and expiry, zero for none (auth.Principal).
	CredentialCreatedAt time.Time `json:"credential_created_at,omitzero"`
	CredentialExpiresAt time.Time `json:"credential_expires_at,omitzero"`
	// OperatorRoles are an operator session's operator's roles.
	OperatorRoles []string `json:"operator_roles,omitempty"`
}

// FromPrincipal is p on the wire.
func FromPrincipal(p auth.Principal) Principal {
	out := Principal{User: typeid.UserID(p.User), Kind: string(p.Kind),
		CredentialID: credentialID(p.Kind, p.CredentialID), Scopes: p.Scopes,
		SignedInAt: p.SignedInAt, SignInMethod: p.SignInMethod, SignInWorkspace: typeid.WorkspaceID(p.SignInWorkspace),
		CredentialCreatedAt: p.CredentialCreatedAt, CredentialExpiresAt: p.CredentialExpiresAt}
	for _, r := range p.OperatorRoles {
		out.OperatorRoles = append(out.OperatorRoles, string(r))
	}
	return out
}

// Message is an email to a person, its words the sender's: its plain text, and the HTML beside it (mail.Layout.Compose
// builds both), which identity sends as they are. Category says what kind it is (one of the Category constants), and
// Workspace which workspace it's about, if one: what decides where, and whether, it goes.
type Message struct {
	User      typeid.UserID       `json:"user_id"`
	Category  string              `json:"category"`
	Workspace *typeid.WorkspaceID `json:"workspace_id,omitempty"`
	Subject   string              `json:"subject"`
	Text      string              `json:"text"`
	HTML      string              `json:"html,omitempty"`
}

// The categories of what identity sends for another service: the catalog, with what a person sees of each, is
// identity's (notifications.go).
const (
	// CategorySecurity is what's about a person's account and who can reach it (an app granted access, signed out),
	// and, to a workspace's owners, its security (an access token made, a recovery code used, a verified domain lost):
	// always sent, to their primary address, whatever their settings say, so no one who gets into the account can
	// quietly stop what would tell its owner.
	CategorySecurity = "security"
	// CategoryInvitations is an invitation to a person's account to join a workspace. They may turn it off: the
	// invitation still waits for them in the app.
	CategoryInvitations = "invitations"
)

// ErrNoPerson is a message to someone identity doesn't know.
var ErrNoPerson = errors.New("identity: no such person")

// Client calls the identity service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// IDENTITY_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// ConfirmRequest is an operator's confirmation, the operator session it's for, and the digest of the action it must
// be over (auth.ConfirmationDigest).
type ConfirmRequest struct {
	Operator typeid.UserID            `json:"operator_id"`
	Session  typeid.OperatorSessionID `json:"operator_session_id"`
	Header   string                   `json:"confirmation"`
	Digest   []byte                   `json:"digest"`
}

// Confirm implements auth.Confirmations.
func (c *Client) Confirm(ctx context.Context, p auth.Principal, header string, digest []byte) error {
	if p.Kind != credential.OperatorSession {
		return auth.ErrUnconfirmed
	}
	status, err := c.rpc.Post(ctx, ConfirmPath, ConfirmRequest{Operator: typeid.UserID(p.User),
		Session: typeid.OperatorSessionID(p.CredentialID), Header: header, Digest: digest}, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusUnauthorized:
		return auth.ErrUnconfirmed
	case status != http.StatusNoContent:
		return fmt.Errorf("identity: confirming: %d", status)
	}
	return nil
}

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
	id, err := parseCredentialID(credential.Kind(p.Kind), p.CredentialID)
	if err != nil {
		return auth.Principal{}, fmt.Errorf("identity: authenticating: %w", err)
	}
	out := auth.Principal{User: p.User.UUID(), Kind: credential.Kind(p.Kind), CredentialID: id,
		Scopes: p.Scopes, SignedInAt: p.SignedInAt, SignInMethod: p.SignInMethod,
		SignInWorkspace: p.SignInWorkspace.UUID(), CredentialCreatedAt: p.CredentialCreatedAt,
		CredentialExpiresAt: p.CredentialExpiresAt}
	for _, r := range p.OperatorRoles {
		out.OperatorRoles = append(out.OperatorRoles, auth.OperatorRole(r))
	}
	return out, nil
}

// credentialID is a credential's ID as it travels: a session's or a personal access token's, as its kind says.
func credentialID(kind credential.Kind, id uuid.UUID) string {
	if kind == credential.PersonalAccessToken {
		return typeid.PersonalAccessTokenID(id).String()
	}
	if kind == credential.OperatorSession {
		return typeid.OperatorSessionID(id).String()
	}
	return typeid.SessionID(id).String()
}

// parseCredentialID reads a credential's ID as credentialID wrote it.
func parseCredentialID(kind credential.Kind, s string) (uuid.UUID, error) {
	if kind == credential.PersonalAccessToken {
		id, err := typeid.Parse[typeid.PersonalAccessTokenID](s)
		return id.UUID(), err
	}
	if kind == credential.OperatorSession {
		id, err := typeid.Parse[typeid.OperatorSessionID](s)
		return id.UUID(), err
	}
	id, err := typeid.Parse[typeid.SessionID](s)
	return id.UUID(), err
}

// Tell has identity email the person m names, where their settings say, once it's accepted (202): with ctx's
// idempotency key (rpc.WithIdempotencyKey), once however often it's called.
func (c *Client) Tell(ctx context.Context, m Message) error {
	status, err := c.rpc.Post(ctx, MessagesPath, m, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return ErrNoPerson
	case status != http.StatusAccepted:
		return fmt.Errorf("identity: telling: %d", status)
	}
	return nil
}

// MaxPeople is the most people identity answers for in one request; People asks in requests of up to that many.
const MaxPeople = 100

// PeopleRequest names the people by ID.
type PeopleRequest struct {
	IDs []typeid.UserID `json:"user_ids"`
}

// Person is someone as another service may show them: their name (null until they give one), their primary address
// and their avatar's URL, or null.
type Person struct {
	ID        typeid.UserID `json:"id"`
	Name      *string       `json:"name"`
	Email     string        `json:"email"`
	AvatarURL *string       `json:"avatar_url"`
}

// VerifiedEmailsRequest names the person.
type VerifiedEmailsRequest struct {
	User typeid.UserID `json:"user_id"`
}

// PersonByEmailRequest names the address.
type PersonByEmailRequest struct {
	Email string `json:"email"`
}

// PersonByEmail is the account that has proven an address.
type PersonByEmail struct {
	ID typeid.UserID `json:"id"`
}

// People returns the people with these IDs, by ID; an ID that's nobody's is left out. Asked for in requests of up to
// MaxPeople, each ID once.
func (c *Client) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error) {
	out := make(map[uuid.UUID]Person, len(ids))
	var unique []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	for chunk := range slices.Chunk(unique, MaxPeople) {
		var people []Person
		status, err := c.rpc.Post(ctx, PeoplePath, PeopleRequest{IDs: typeid.IDs[typeid.UserID](chunk)}, &people)
		switch {
		case err != nil:
			return nil, err
		case status != http.StatusOK:
			return nil, fmt.Errorf("identity: people: %d", status)
		}
		for _, p := range people {
			out[p.ID.UUID()] = p
		}
	}
	return out, nil
}

// VerifiedEmails returns the addresses a person has proven, lowercased: none for someone who doesn't exist.
func (c *Client) VerifiedEmails(ctx context.Context, user uuid.UUID) ([]string, error) {
	var emails []string
	status, err := c.rpc.Post(ctx, VerifiedEmailsPath, VerifiedEmailsRequest{User: typeid.UserID(user)}, &emails)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("identity: verified emails: %d", status)
	}
	for i, e := range emails {
		emails[i] = strings.ToLower(e)
	}
	return emails, nil
}

// PersonByEmail returns the ID of the account that has proven this address, however it's cased: ErrNoPerson when none
// has, an address still waiting for its code included.
func (c *Client) PersonByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	var p PersonByEmail
	status, err := c.rpc.Post(ctx, PersonByEmailPath, PersonByEmailRequest{Email: email}, &p)
	switch {
	case err != nil:
		return uuid.Nil(), err
	case status == http.StatusNotFound:
		return uuid.Nil(), ErrNoPerson
	case status != http.StatusOK:
		return uuid.Nil(), fmt.Errorf("identity: person by email: %d", status)
	}
	return p.ID.UUID(), nil
}
