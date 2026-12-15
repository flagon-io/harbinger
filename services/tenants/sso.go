package tenants

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/secretbox"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Single sign-on by OpenID Connect or SAML 2.0 (docs/engineering/single-sign-on.md#single-sign-on): a workspace's one
// connection to its identity provider, which its owners set, test and may require, and the provider's side of each
// sign-in, which identity asks for through tenants' client so the client secret never leaves this service. Identity proves the
// person and starts their session; the edge asks of every member of a workspace requiring it a session that came
// through it (internal/server).
//
// The client secret is sealed at rest (internal/secretbox), the workspace's and the connection's IDs its associated
// data, opened only to exchange a code, and never answered or logged.

const (
	// recoveryCodes is how many recovery codes an owner gets at once.
	recoveryCodes = 10
)

// WithSecrets returns the service sealing client secrets with keys (ENCRYPTION_KEY). Without them, saving or using a
// connection fails: there's nothing to seal or open with.
func (s *Service) WithSecrets(keys *secretbox.Keys) *Service {
	s.secrets = keys
	return s
}

// WithFetcher returns the service reaching identity providers through f: internal/fetch's guard, unless a test brings
// its own provider.
func (s *Service) WithFetcher(f Fetcher) *Service {
	s.oidc = newOIDC(f)
	return s
}

// WithRedirectURI returns the service showing redirect as the URI to register at a provider: the app's
// /sso/callback, one for every workspace.
func (s *Service) WithRedirectURI(redirect string) *Service {
	s.redirectURI = redirect
	return s
}

func defaultOIDC() *oidc { return newOIDC(fetch.New(providerDocument, providerTimeout)) }

func (s *Service) registerSSO(api huma.API, tags []string) {
	connection := "/workspaces/{workspaceId}/sso-connection"
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-sso-connection", Extensions: httpapi.Permission("domains:see"), Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: connection, Tags: tags,
		Summary: "Get a workspace's single sign-on",
		Description: "The workspace's connection to its identity provider, for its owners and admins: its issuer and " +
			"client ID (never its secret, which is write-only), the redirect URI to register at the provider, when " +
			"an owner last tested it, whether it's required, settings saved but not yet tested (`pending`), and which " +
			"members haven't signed in through it yet. 404 when there's none.",
	}, s.getSSO)
	huma.Register(api, huma.Operation{
		OperationID: "put-workspace-sso-connection", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPut, Path: connection, Tags: tags,
		Summary: "Save a workspace's single sign-on",
		Description: "Saves the workspace's connection to its identity provider, for its owners, by OpenID Connect " +
			"(`protocol` `oidc`, the default) or SAML 2.0 (`saml`). OpenID Connect takes the issuer URL (https; its " +
			"discovery document says the rest), the client ID the provider registered for Harbinger, and how the " +
			"client proves itself (`client_authentication`): by the client secret the provider gave " +
			"(`client_secret`, the default), or by a key of the connection's own (`private_key_jwt`), for providers " +
			"that take it, so no secret is kept at all. A secret is required the first time it's used, and kept as it " +
			"is when left out after; it's encrypted at rest and never answered. A key is made the first time it's " +
			"asked for, its private half encrypted at rest, its public half at `jwks_uri` to register at the " +
			"provider. SAML takes the provider's entity ID (`issuer`), its single sign-on URL (`sso_url`, " +
			"https) and the certificate it signs with (`certificates`, PEM), the next one too while it rolls over; " +
			"register `sp_entity_id` and `acs_url` at the provider, and have it sign its assertions. Switching " +
			"protocols replaces the other's settings. The workspace needs a verified domain first (422). Saving " +
			"doesn't change who may sign in: test it next. On a connection that's required, new settings are kept " +
			"aside (`pending`) until a test of them succeeds, so a mistake can't lock members out; on one that isn't, " +
			"they replace the old, untested.",
	}, s.putSSO)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "update-workspace-sso-connection", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPatch, Path: connection, Tags: tags,
		Middlewares: httpapi.NoStore(),
		Summary:     "Require single sign-on, or not",
		Description: "Requires single sign-on of every member of the workspace, or stops, for its owners. Only a " +
			"connection an owner has tested can be required (422). Required, every member, owners included, reaches " +
			"the workspace only from a session signed in through it in the last 24 hours, and their tokens only " +
			"while they have one; members who haven't yet lose access until they do. Requiring it answers the caller's " +
			"ten recovery codes (`recovery_codes`), shown this once: each lets an owner signed in by password or " +
			"emailed code into the workspace for an hour, should the provider fail. Stopping removes every owner's.",
	}), s.patchSSO)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-sso-connection", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: connection, Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a workspace's single sign-on",
		Description: "Removes the connection, for its owners: single sign-on is no longer required, members sign in " +
			"as they otherwise do, and every recovery code is removed.",
	}, s.deleteSSO)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "create-workspace-sso-connection-recovery-code", Extensions: httpapi.Permission("domains:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: connection + "/recovery-codes", Tags: tags,
		Middlewares:   httpapi.NoStore(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Make your recovery codes",
		Description: "Ten new recovery codes for the calling owner, replacing theirs, while the workspace requires " +
			"single sign-on (422 otherwise). Shown this once, kept only as hashes, each good once: should the " +
			"provider fail, one lets an owner signed in by password or emailed code into the workspace for an hour. " +
			"Admins and members have none.",
	}), s.createRecoveryCodes)
}

// SSOConnection is a workspace's single sign-on as the API shows it: never its client secret.
type SSOConnection struct {
	ID       typeid.SSOConnectionID `json:"id" doc:"The connection's ID."`
	Protocol string                 `json:"protocol" enum:"oidc,saml" doc:"How it signs people in: OpenID Connect (oidc) or SAML 2.0 (saml)." example:"oidc"`
	Issuer   string                 `json:"issuer" doc:"The provider: OpenID Connect's issuer URL, or SAML's entity ID." example:"https://login.example.com"`
	ClientID *string                `json:"client_id" nullable:"true" doc:"The client the provider registered for Harbinger, by OpenID Connect; null for SAML." example:"harbinger"`
	SAML     *SAMLSettings          `json:"saml,omitempty" required:"false" doc:"The provider's SAML settings; absent for OpenID Connect."`
	// ClientAuthentication is how the client proves itself at the provider's token endpoint.
	ClientAuthentication string  `json:"client_authentication" enum:"client_secret,private_key_jwt" doc:"How the client proves itself at the provider's token endpoint, by OpenID Connect: by its client secret, or by an assertion signed with the connection's own key (private_key_jwt), with no secret kept. client_secret for SAML, which has neither." example:"client_secret"`
	JWKSURI              *string `json:"jwks_uri" nullable:"true" format:"uri" doc:"Where the connection's public key is published, to register at the provider, while it proves itself by its key (or will, once pending settings are tested); null otherwise." example:"https://api.useharbinger.com/sso-connections/sso_01kc54x3swfmn9p7jcbnq7z2mv/keys"`
	// What to register at the provider: OpenID Connect's redirect URI, or SAML's entity ID and ACS URL.
	RedirectURI string         `json:"redirect_uri" format:"uri" doc:"OpenID Connect's redirect URI to register at the provider: one for every workspace." example:"https://app.useharbinger.com/sso/callback"`
	SPEntityID  string         `json:"sp_entity_id" format:"uri" doc:"SAML's service provider entity ID (the audience) to register at the provider: this workspace's own." example:"https://app.useharbinger.com/sso/saml/workspace_01kc54x3swfmn9p7jcbnq7z2mw"`
	ACSURL      string         `json:"acs_url" format:"uri" doc:"SAML's assertion consumer service URL to register at the provider, where it posts its response: this workspace's own, the same as its entity ID." example:"https://app.useharbinger.com/sso/saml/workspace_01kc54x3swfmn9p7jcbnq7z2mw"`
	TestedAt    *time.Time     `json:"tested_at" nullable:"true" doc:"When an owner last signed in through it successfully with these settings, in UTC; null until one has, and again once they change." example:"2026-12-08T09:30:00Z"`
	TestedBy    *typeid.UserID `json:"tested_by" nullable:"true" doc:"The owner who tested it, by user ID."`
	// LastTest is the last test, passed or failed, step by step.
	LastTest *SSOTestResult `json:"last_test" doc:"The last test of these settings (or of those pending), passed or failed, each check it made with what it found and, for one that failed, what to fix; null until one has run, and again once the settings change."`
	Required bool           `json:"required" doc:"Whether every member must sign in through it." example:"false"`
	Pending  *SSOSettings   `json:"pending,omitempty" required:"false" doc:"Settings saved on a required connection, waiting for a test before they replace these; absent when there are none."`
	// MembersNotSignedIn are the members with no sign-in through it yet: those who'd lose access were it required.
	MembersNotSignedIn []typeid.UserID `json:"members_not_signed_in" nullable:"false" doc:"The members, by user ID, who haven't signed in through it with this issuer yet: required, they can't reach the workspace until they do." example:"[\"user_01kc54x3swfmn9p7jcbnq7z2mv\"]"`
	RecoveryCodesLeft  int             `json:"recovery_codes_left" doc:"How many unused recovery codes the caller has." example:"10"`
	CreatedAt          time.Time       `json:"created_at" doc:"When it was first saved, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt          time.Time       `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-08T09:30:00Z"`
}

// SSOSettings are a connection's settings: never its secret.
type SSOSettings struct {
	Protocol string        `json:"protocol" enum:"oidc,saml" doc:"OpenID Connect (oidc) or SAML 2.0 (saml)." example:"oidc"`
	Issuer   string        `json:"issuer" doc:"The provider: OpenID Connect's issuer URL, or SAML's entity ID." example:"https://login.example.com"`
	ClientID *string       `json:"client_id" nullable:"true" doc:"The client the provider registered for Harbinger; null for SAML." example:"harbinger"`
	SAML     *SAMLSettings `json:"saml,omitempty" required:"false" doc:"The provider's SAML settings; absent for OpenID Connect."`
	// ClientAuthentication is how the client proves itself, by OpenID Connect.
	ClientAuthentication string `json:"client_authentication" enum:"client_secret,private_key_jwt" doc:"How the client proves itself at the provider's token endpoint; client_secret for SAML." example:"private_key_jwt"`
}

// SAMLSettings are a SAML provider's settings: where it signs people in, and the certificates it signs with.
type SAMLSettings struct {
	SSOURL       string    `json:"sso_url" format:"uri" doc:"The provider's single sign-on URL, where the browser is sent with the request (HTTP-Redirect binding)." example:"https://idp.example.com/sso/saml"`
	Certificates string    `json:"certificates" doc:"The certificates its signatures verify with, PEM: public, as its metadata gives them." example:"-----BEGIN CERTIFICATE-----\nMIIC...\n-----END CERTIFICATE-----"`
	ExpiresAt    time.Time `json:"certificates_expire_at" doc:"When the first of them expires, in UTC: a signature by an expired certificate isn't taken, so enter the next before then." example:"2027-12-08T09:30:00Z"`
}

type ssoInput struct {
	httpapi.InWorkspace
}

type ssoOutput struct {
	Body SSOConnection
}

type putSSOInput struct {
	httpapi.InWorkspace
	Body struct {
		Protocol     string `json:"protocol,omitempty" required:"false" enum:"oidc,saml" doc:"OpenID Connect (oidc, the default) or SAML 2.0 (saml)." example:"oidc"`
		Issuer       string `json:"issuer" minLength:"1" maxLength:"2048" doc:"OpenID Connect's issuer URL, https, exactly as the provider gives it; or SAML's entity ID, as its metadata gives it." example:"https://login.example.com"`
		ClientID     string `json:"client_id,omitempty" required:"false" maxLength:"512" doc:"OpenID Connect: the client ID the provider registered for Harbinger. Required for it." example:"harbinger"`
		ClientSecret string `json:"client_secret,omitempty" required:"false" maxLength:"4096" doc:"OpenID Connect, with client_secret: its client secret, required the first time, kept as it is when left out. Write-only. Never with private_key_jwt." example:"s3cr3t-from-the-provider"`
		// ClientAuthentication is how the client proves itself: client_secret unless it says.
		ClientAuthentication string `json:"client_authentication,omitempty" required:"false" enum:"client_secret,private_key_jwt" doc:"OpenID Connect: how the client proves itself at the provider's token endpoint: client_secret (the default), or private_key_jwt, by the connection's own key, for providers that take it, with no secret kept." example:"client_secret"`
		SSOURL               string `json:"sso_url,omitempty" required:"false" maxLength:"2048" doc:"SAML: the provider's single sign-on URL, https. Required for it." example:"https://idp.example.com/sso/saml"`
		Certificates         string `json:"certificates,omitempty" required:"false" maxLength:"32768" doc:"SAML: the certificate the provider signs with, PEM, and the next one while it rolls over (three at most). Required for it." example:"-----BEGIN CERTIFICATE-----\nMIIC...\n-----END CERTIFICATE-----"`
	}
}

type patchSSOInput struct {
	httpapi.InWorkspace
	Body struct {
		Required bool `json:"required" doc:"Whether every member must sign in through it." example:"true"`
	}
}

type patchSSOOutput struct {
	Body struct {
		SSOConnection
		RecoveryCodes []string `json:"recovery_codes,omitempty" required:"false" doc:"The caller's recovery codes, when requiring it made them: shown this once." example:"[\"k7m2q-x9p4w\"]"`
	}
}

type recoveryCodesOutput struct {
	Body struct {
		Codes []string `json:"codes" doc:"Ten recovery codes, shown this once, each good once." example:"[\"k7m2q-x9p4w\"]"`
	}
}

var (
	errNoSSO       = huma.Error404NotFound("This workspace has no single sign-on.")
	errNoSecretBox = errors.New("tenants: no encryption keys (WithSecrets)")
)

// ssoCaller is the caller of a single sign-on operation: owners and admins see it, owners alone change it.
func ssoCaller(ctx context.Context, change bool) (uuid.UUID, auth.Membership, error) {
	return domainsCaller(ctx, change)
}

// sealContext is what a connection's secret is sealed with besides the key: its workspace's and its own IDs, so a
// sealed value moved to another row doesn't open.
func sealContext(workspace, connection uuid.UUID) [][]byte {
	return [][]byte{workspace[:], connection[:]}
}

func (s *Service) seal(workspace, connection uuid.UUID, secret string) ([]byte, error) {
	if s.secrets == nil {
		return nil, errNoSecretBox
	}
	return s.secrets.Seal([]byte(secret), sealContext(workspace, connection)...), nil
}

func (s *Service) open(workspace, connection uuid.UUID, sealed []byte) (string, error) {
	if s.secrets == nil {
		return "", errNoSecretBox
	}
	plain, err := s.secrets.Open(sealed, sealContext(workspace, connection)...)
	return string(plain), err
}

// issuerProblem says what's wrong with an issuer URL, or "" for none: https, with a host, no credentials, query or
// fragment.
func issuerProblem(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" {
		return "isn't an https URL without a query: enter the issuer as the provider gives it, such as " +
			"https://login.example.com"
	}
	return ""
}

func (s *Service) toSSO(ctx context.Context, workspace uuid.UUID, row store.TenantsSsoConnection,
	required bool, left int64) (SSOConnection, error) {
	current := settings(row, false)
	out := SSOConnection{ID: typeid.SSOConnectionID(row.ID), Protocol: current.protocol, Issuer: current.issuer,
		ClientID: current.shownClientID(), SAML: current.shownSAML(), ClientAuthentication: current.method,
		RedirectURI: s.redirectURI,
		SPEntityID:  s.samlEntityID(workspace), ACSURL: s.samlEntityID(workspace),
		TestedAt: utc(row.TestedAt), LastTest: shownTest(row.LastTest), Required: required,
		MembersNotSignedIn: []typeid.UserID{},
		RecoveryCodesLeft:  int(left), CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC()}
	if row.TestedBy != nil {
		by := typeid.UserID(*row.TestedBy)
		out.TestedBy = &by
	}
	if row.PendingIssuer != nil {
		pending := settings(row, true)
		out.Pending = &SSOSettings{Protocol: pending.protocol, Issuer: pending.issuer,
			ClientID: pending.shownClientID(), SAML: pending.shownSAML(), ClientAuthentication: pending.method}
	}
	if row.SigningKey != nil && (row.ClientAuth == privateKeyJWT || (out.Pending != nil &&
		out.Pending.ClientAuthentication == privateKeyJWT)) {
		uri := s.jwksURI(row.ID)
		out.JWKSURI = &uri
	}
	var members []uuid.UUID
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		members, err = store.New(tx).MemberIDs(ctx)
		return err
	})
	if err != nil {
		return SSOConnection{}, err
	}
	if s.people == nil {
		return SSOConnection{}, errors.New("tenants: no identity client (WithPeople)")
	}
	linked, err := s.people.SSOLinked(ctx, workspace, row.Issuer, members)
	if err != nil {
		return SSOConnection{}, err
	}
	for _, m := range members {
		if !slices.Contains(linked, m) {
			out.MembersNotSignedIn = append(out.MembersNotSignedIn, typeid.UserID(m))
		}
	}
	return out, nil
}

// ssoState reads the workspace's connection, whether it's required, and the caller's unused recovery codes.
func ssoState(ctx context.Context, q *store.Queries, caller uuid.UUID) (store.TenantsSsoConnection, bool, int64,
	error) {
	row, err := q.SSOConnection(ctx)
	if err != nil {
		return row, false, 0, err
	}
	req, err := q.SSORequired(ctx)
	if err != nil {
		return row, false, 0, err
	}
	left, err := q.RecoveryCodesLeft(ctx, caller)
	return row, req.SsoRequired, left, err
}

func (s *Service) getSSO(ctx context.Context, _ *ssoInput) (*ssoOutput, error) {
	user, m, err := ssoCaller(ctx, false)
	if err != nil {
		return nil, err
	}
	var row store.TenantsSsoConnection
	var required bool
	var left int64
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		row, required, left, err = ssoState(ctx, store.New(tx), user)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoSSO
	}
	if err != nil {
		return nil, err
	}
	out, err := s.toSSO(ctx, m.Workspace, row, required, left)
	if err != nil {
		return nil, err
	}
	return &ssoOutput{Body: out}, nil
}

func (s *Service) putSSO(ctx context.Context, in *putSSOInput) (*ssoOutput, error) {
	user, m, err := ssoCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	want, secret, err := wantedSettings(in)
	if err != nil {
		return nil, err
	}
	if s.secrets == nil {
		return nil, errNoSecretBox
	}
	var row store.TenantsSsoConnection
	var required bool
	var left int64
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if ok, err := q.HasVerifiedDomain(ctx); err != nil {
			return err
		} else if !ok {
			return invalid("body.issuer", "needs a verified domain first: single sign-on is for the addresses at "+
				"the workspace's verified domains")
		}
		current, err := q.SSOConnection(ctx)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			id := uuid.NewV7()
			params := store.CreateSSOConnectionParams{ID: id, Protocol: want.protocol, Issuer: want.issuer,
				ClientID: want.clientID, ClientAuth: want.method, ClientSecret: want.sealed,
				SamlSsoUrl: want.samlURL(), SamlCertificates: want.samlCertificates()}
			switch {
			case want.protocol == protocolSAML:
			case want.method == privateKeyJWT:
				key, err := s.newSigningKey(m.Workspace, id)
				if err != nil {
					return err
				}
				params.SigningKey, params.SigningPublicKey, params.SigningKeyID = key.sealed, key.public, &key.id
			default:
				if secret == "" {
					return invalid("body.client_secret", "is required the first time")
				}
				if params.ClientSecret, err = s.seal(m.Workspace, id, secret); err != nil {
					return err
				}
			}
			if row, err = q.CreateSSOConnection(ctx, params); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			was := settings(current, false)
			switch {
			case want.protocol == protocolSAML:
			case want.method == privateKeyJWT:
				want.sealed = nil // none with a key
				if current.SigningKey == nil {
					key, err := s.newSigningKey(m.Workspace, current.ID)
					if err != nil {
						return err
					}
					if err := q.SetSSOSigningKey(ctx, store.SetSSOSigningKeyParams{SigningKey: key.sealed,
						SigningPublicKey: key.public, SigningKeyID: &key.id}); err != nil {
						return err
					}
				}
			default:
				// The secret given, or the one kept: the connection's, or the pending settings' where it has none.
				if was.protocol == protocolOIDC {
					want.sealed = current.ClientSecret
				}
				if len(want.sealed) == 0 && deref(current.PendingProtocol, protocolOIDC) == protocolOIDC {
					want.sealed = current.PendingClientSecret
				}
				if secret != "" {
					if want.sealed, err = s.seal(m.Workspace, current.ID, secret); err != nil {
						return err
					}
				}
				if len(want.sealed) == 0 {
					return invalid("body.client_secret", "is required: the connection has none kept")
				}
			}
			req, err := q.SSORequired(ctx)
			if err != nil {
				return err
			}
			switch {
			case secret == "" && want.same(was) && current.PendingIssuer == nil:
				row = current // nothing changed: tested, if it was, still
			case req.SsoRequired:
				p := store.SetPendingSSOSettingsParams{Protocol: &want.protocol, Issuer: &want.issuer,
					SamlSsoUrl: want.samlURL(), SamlCertificates: want.samlCertificates()}
				if want.protocol == protocolOIDC {
					p.ClientID, p.ClientAuth, p.ClientSecret = &want.clientID, &want.method, want.sealed
				}
				row, err = q.SetPendingSSOSettings(ctx, p)
			default:
				row, err = q.UpdateSSOConnection(ctx, store.UpdateSSOConnectionParams{Protocol: want.protocol,
					Issuer: want.issuer, ClientID: want.clientID, ClientAuth: want.method, ClientSecret: want.sealed,
					SamlSsoUrl: want.samlURL(), SamlCertificates: want.samlCertificates()})
			}
			if err != nil {
				return err
			}
		}
		if _, required, left, err = ssoState(ctx, q, user); err != nil {
			return err
		}
		// What's sealed here is looked over by the workspace's re-sealing job, so a key rotated out can be dropped.
		if err := scheduleReseal(ctx, tx, m.Workspace); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.SSOConnectionSaved, User: user,
			Subjects: map[string]uuid.UUID{"connection_id": row.ID}})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.toSSO(ctx, m.Workspace, row, required, left)
	if err != nil {
		return nil, err
	}
	return &ssoOutput{Body: out}, nil
}

func (s *Service) patchSSO(ctx context.Context, in *patchSSOInput) (*patchSSOOutput, error) {
	user, m, err := ssoCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	var row store.TenantsSsoConnection
	var required bool
	var left int64
	var codes []string
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		current, err := q.SSOConnection(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSSO
		}
		if err != nil {
			return err
		}
		row = current
		was, err := q.SSORequired(ctx)
		if err != nil {
			return err
		}
		if was.SsoRequired == in.Body.Required {
			_, required, left, err = ssoState(ctx, q, user)
			return err // as asked already
		}
		action := securitylog.SSOUnrequired
		if in.Body.Required {
			if !current.TestedAt.Valid {
				return invalid("body.required", "needs a tested connection: test the configuration first, so "+
					"nobody is locked out by a mistake")
			}
			action = securitylog.SSORequired
			if codes, err = replaceRecoveryCodes(ctx, q, user); err != nil {
				return err
			}
		} else if err := q.DeleteRecoveryCodes(ctx, nil); err != nil {
			return err
		}
		if err := q.RequireSSO(ctx, in.Body.Required); err != nil {
			return err
		}
		if _, required, left, err = ssoState(ctx, q, user); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: action, User: user,
			Subjects: map[string]uuid.UUID{"connection_id": current.ID}})
	})
	if err != nil {
		return nil, err
	}
	conn, err := s.toSSO(ctx, m.Workspace, row, required, left)
	if err != nil {
		return nil, err
	}
	out := &patchSSOOutput{}
	out.Body.SSOConnection, out.Body.RecoveryCodes = conn, codes
	return out, nil
}

func (s *Service) deleteSSO(ctx context.Context, _ *ssoInput) (*struct{}, error) {
	user, m, err := ssoCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		current, err := q.SSOConnection(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSSO
		}
		if err != nil {
			return err
		}
		if _, err := q.DeleteSSOConnection(ctx); err != nil {
			return err
		}
		if err := q.RequireSSO(ctx, false); err != nil {
			return err
		}
		if err := q.DeleteRecoveryCodes(ctx, nil); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.SSOConnectionRemoved, User: user,
			Subjects: map[string]uuid.UUID{"connection_id": current.ID}})
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

func (s *Service) createRecoveryCodes(ctx context.Context, _ *ssoInput) (*recoveryCodesOutput, error) {
	user, m, err := ssoCaller(ctx, true)
	if err != nil {
		return nil, err
	}
	var codes []string
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		current, err := q.SSOConnection(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoSSO
		}
		if err != nil {
			return err
		}
		if req, err := q.SSORequired(ctx); err != nil {
			return err
		} else if !req.SsoRequired {
			return huma.Error422UnprocessableEntity("Recovery codes are for a workspace that requires single " +
				"sign-on, and this one doesn't.")
		}
		if codes, err = replaceRecoveryCodes(ctx, q, user); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.SSORecoveryCodesGenerated,
			User: user, Subjects: map[string]uuid.UUID{"connection_id": current.ID}})
	})
	if err != nil {
		return nil, err
	}
	out := &recoveryCodesOutput{}
	out.Body.Codes = codes
	return out, nil
}

// replaceRecoveryCodes makes an owner's ten new recovery codes, removing theirs, and answers them: kept only as
// hashes.
func replaceRecoveryCodes(ctx context.Context, q *store.Queries, user uuid.UUID) ([]string, error) {
	if err := q.DeleteRecoveryCodes(ctx, &user); err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodes)
	hashes := make([][]byte, recoveryCodes)
	for i := range codes {
		codes[i] = newRecoveryCode()
		hashes[i] = recoveryHash(codes[i])
	}
	return codes, q.AddRecoveryCodes(ctx, store.AddRecoveryCodesParams{UserID: user, CodeHashes: hashes})
}

// newRecoveryCode is 50 random bits in lowercase base32, in two halves: k7m2q-x9p4w.
func newRecoveryCode() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b) // crypto/rand never fails: it crashes the program instead
	c := tokens.EncodeToString(b)[:10]
	return c[:5] + "-" + c[5:]
}

// recoveryHash is a recovery code's hash, as entered: case, spaces and hyphens don't matter.
func recoveryHash(code string) []byte {
	c := strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
	sum := sha256.Sum256([]byte("harbinger-recovery-code\x00" + c))
	return sum[:]
}

// The internal endpoints, identity's, through tenants' client (services/tenants/client/sso.go).

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), v); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, v)
}

func internalError(w http.ResponseWriter, r *http.Request, what string, err error) {
	slog.ErrorContext(r.Context(), "single sign-on failed", "doing", what, "error", err.Error())
	w.WriteHeader(http.StatusInternalServerError)
}

// ssoWorkspace finds the workspace an authorization names: by an address's domain, among verified domains (a domain's
// tree is one workspace's, so at most one), by its slug, or by its ID for an owner testing it. Not found is
// pgx.ErrNoRows.
func (s *Service) ssoWorkspace(ctx context.Context, in tenantsclient.SSOAuthorizationRequest) (uuid.UUID, error) {
	switch {
	case !in.Workspace.IsZero() && !in.Tester.IsZero() && in.Domain == "" && in.Slug == "":
		var member store.MemberRow
		err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) (err error) {
			member, err = store.New(tx).Member(ctx, in.Tester.UUID())
			return err
		})
		if err == nil && auth.Role(member.Role) != auth.RoleOwner {
			err = pgx.ErrNoRows
		}
		return in.Workspace.UUID(), err
	case in.Workspace.IsZero() && in.Tester.IsZero() && (in.Domain == "") != (in.Slug == ""):
		domain := ""
		if in.Domain != "" {
			var ok bool
			if domain, ok = NormalDomain(in.Domain); !ok {
				return uuid.Nil(), pgx.ErrNoRows
			}
		}
		var found uuid.UUID
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			if err := q.LookUpSSO(ctx, store.LookUpSSOParams{Domain: domain, Slug: in.Slug}); err != nil {
				return err
			}
			if in.Slug != "" {
				id, err := q.SSOSlugWorkspace(ctx, in.Slug)
				found = id
				return err
			}
			ids, err := q.SSODomainWorkspaces(ctx, domain)
			if err != nil {
				return err
			}
			if len(ids) != 1 {
				return pgx.ErrNoRows
			}
			found = ids[0]
			return nil
		})
		return found, err
	}
	return uuid.Nil(), pgx.ErrNoRows
}

// The protocols a connection speaks.
const (
	protocolOIDC = "oidc"
	protocolSAML = "saml"
)

// ssoSettings are a connection's settings, by either protocol: OpenID Connect's issuer, client ID, how the client
// proves itself (method) and its sealed secret, nil for a connection proving itself by its key (private_key_jwt); or
// SAML's entity ID (issuer), single sign-on URL and certificates (PEM), with method client_secret and no secret.
type ssoSettings struct {
	protocol, issuer, clientID, method string
	sealed                             []byte
	ssoURL, certificates               string
}

// settings are the connection's settings a sign-in uses: an owner's test uses pending ones where there are.
func settings(row store.TenantsSsoConnection, test bool) ssoSettings {
	if test && row.PendingIssuer != nil {
		return ssoSettings{protocol: deref(row.PendingProtocol, protocolOIDC), issuer: *row.PendingIssuer,
			clientID: deref(row.PendingClientID, ""), method: deref(row.PendingClientAuth, clientSecret),
			sealed: row.PendingClientSecret,
			ssoURL: deref(row.PendingSamlSsoUrl, ""), certificates: deref(row.PendingSamlCertificates, "")}
	}
	return ssoSettings{protocol: row.Protocol, issuer: row.Issuer, clientID: row.ClientID, method: row.ClientAuth,
		sealed: row.ClientSecret, ssoURL: deref(row.SamlSsoUrl, ""), certificates: deref(row.SamlCertificates, "")}
}

// credentials are how the connection proves itself with these settings: its secret or its key, opened.
func (s *Service) credentials(workspace uuid.UUID, row store.TenantsSsoConnection, c ssoSettings) (credentials, error) {
	cred := credentials{method: c.method}
	var err error
	if c.method == privateKeyJWT {
		cred.key, cred.keyID, err = s.openSigningKey(workspace, row)
	} else {
		cred.secret, err = s.open(workspace, row.ID, c.sealed)
	}
	return cred, err
}

func deref(s *string, otherwise string) string {
	if s == nil {
		return otherwise
	}
	return *s
}

// same reports whether c's settings are o's, its secret aside.
func (c ssoSettings) same(o ssoSettings) bool {
	return c.protocol == o.protocol && c.issuer == o.issuer && c.clientID == o.clientID && c.method == o.method &&
		c.ssoURL == o.ssoURL && c.certificates == o.certificates
}

// samlURL and samlCertificates are SAML's settings for the database: null for OpenID Connect.
func (c ssoSettings) samlURL() *string {
	if c.protocol != protocolSAML {
		return nil
	}
	return &c.ssoURL
}

func (c ssoSettings) samlCertificates() *string {
	if c.protocol != protocolSAML {
		return nil
	}
	return &c.certificates
}

// shownClientID is the client ID as the API shows it: null for SAML.
func (c ssoSettings) shownClientID() *string {
	if c.protocol != protocolOIDC {
		return nil
	}
	id := c.clientID
	return &id
}

// shownSAML is SAML's settings as the API shows them: null for OpenID Connect.
func (c ssoSettings) shownSAML() *SAMLSettings {
	if c.protocol != protocolSAML {
		return nil
	}
	out := &SAMLSettings{SSOURL: c.ssoURL, Certificates: c.certificates}
	certs, _ := parseCertificates(c.certificates)
	for i, cert := range certs {
		if i == 0 || cert.NotAfter.Before(out.ExpiresAt) {
			out.ExpiresAt = cert.NotAfter.UTC()
		}
	}
	return out
}

// saml is c as a SAML sign-in uses it at now: one of its certificates must be current, since a signature by an
// expired one isn't taken.
func (c ssoSettings) saml(now time.Time) (samlConfig, error) {
	certs, problem := parseCertificates(c.certificates)
	if problem != "" {
		return samlConfig{}, failFix(checkCertificate, "The certificate entered "+problem+".", "Enter the "+
			"provider's signing certificate again, from its metadata.")
	}
	current := false
	for _, cert := range certs {
		current = current || (!now.Before(cert.NotBefore) && now.Before(cert.NotAfter))
	}
	if !current {
		return samlConfig{}, failFix(checkCertificate, "The certificate entered has expired, or isn't valid yet: "+
			"a signature by it isn't taken.", "Enter the provider's current signing certificate, from its metadata.")
	}
	return samlConfig{entityID: c.issuer, ssoURL: c.ssoURL, certs: certs}, nil
}

// wantedSettings are the settings a save asks for, checked: the client secret apart, unsealed.
func wantedSettings(in *putSSOInput) (ssoSettings, string, error) {
	b := in.Body
	want := ssoSettings{protocol: b.Protocol, issuer: strings.TrimSpace(b.Issuer), method: b.ClientAuthentication}
	if want.protocol == "" {
		want.protocol = protocolOIDC
	}
	if want.method == "" {
		want.method = clientSecret
	}
	if want.protocol == protocolSAML {
		if problem := entityIDProblem(want.issuer); problem != "" {
			return want, "", invalid("body.issuer", problem)
		}
		if b.ClientID != "" || b.ClientSecret != "" || want.method != clientSecret {
			return want, "", invalid("body.client_id", "is OpenID Connect's: leave it out for SAML")
		}
		want.ssoURL = strings.TrimSpace(b.SSOURL)
		if !httpsURL(want.ssoURL) {
			return want, "", invalid("body.sso_url", "isn't an https URL: enter the provider's single sign-on URL, "+
				"as its metadata gives it")
		}
		certs, problem := parseCertificates(b.Certificates)
		if problem != "" {
			return want, "", invalid("body.certificates", problem)
		}
		var buf strings.Builder
		for _, cert := range certs {
			_ = pem.Encode(&buf, &pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}) // a strings.Builder never fails
		}
		want.certificates = buf.String()
		want.sealed = []byte{}
		return want, "", nil
	}
	if problem := issuerProblem(want.issuer); problem != "" {
		return want, "", invalid("body.issuer", problem)
	}
	want.clientID = strings.TrimSpace(b.ClientID)
	if want.clientID == "" {
		return want, "", invalid("body.client_id", "is required")
	}
	if b.SSOURL != "" || b.Certificates != "" {
		return want, "", invalid("body.sso_url", "is SAML's: leave it out for OpenID Connect")
	}
	if want.method == privateKeyJWT && b.ClientSecret != "" {
		return want, "", invalid("body.client_secret", "isn't kept with private_key_jwt: the connection proves "+
			"itself by its own key, so leave the secret out")
	}
	return want, b.ClientSecret, nil
}

func (s *Service) ssoAuthorizationEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.SSOAuthorizationRequest
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	workspace, err := s.ssoWorkspace(ctx, in)
	var row store.TenantsSsoConnection
	var ws store.TenantsWorkspace
	if err == nil {
		err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
			q := store.New(tx)
			if row, err = q.SSOConnection(ctx); err != nil {
				return err
			}
			ws, err = q.CurrentWorkspace(ctx)
			return err
		})
	}
	test := !in.Tester.IsZero()
	if err == nil && !test && !row.TestedAt.Valid {
		err = pgx.ErrNoRows // untested: not offered to members until an owner has tested it
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		internalError(w, r, "finding a workspace's single sign-on", err)
		return
	}
	c := settings(row, test)
	out := tenantsclient.SSOAuthorization{Workspace: typeid.WorkspaceID(workspace), Slug: ws.Slug,
		Connection: typeid.SSOConnectionID(row.ID), Version: row.UpdatedAt.UnixMicro(), Protocol: c.protocol}
	if in.Probe {
		answer(w, out) // there's one to use: its provider isn't asked until someone starts signing in
		return
	}
	var d diagnosis
	if c.protocol == protocolSAML {
		if err = s.samlAuthorization(workspace, c, in.State, &out); err == nil {
			d.pass(checkCertificate)
		}
	} else {
		out.ClientID = c.clientID
		var doc provider
		doc, err = s.oidc.discover(ctx, c.issuer)
		out.AuthorizationEndpoint = doc.AuthorizationEndpoint
	}
	if f, ok := errors.AsType[*ssoError](err); ok {
		out.Failure = f.wire()
		if test {
			// The test ends before it reaches the provider: kept as it went, for the settings page to say.
			if err := s.failedTest(ctx, workspace, row, row.UpdatedAt, in.Tester.UUID(), d.list(), f); err != nil {
				slog.ErrorContext(ctx, "keeping a single sign-on test", "error", err.Error())
			}
		}
	} else if err != nil {
		internalError(w, r, "starting a sign-in at a provider", err)
		return
	}
	answer(w, out)
}

// samlAuthorization fills out with where a SAML sign-in starts: the provider's single sign-on URL with the request,
// and the request's ID, which identity keeps for the response to answer. State is the sign-in's, the RelayState.
func (s *Service) samlAuthorization(workspace uuid.UUID, c ssoSettings, state string,
	out *tenantsclient.SSOAuthorization) error {
	if state == "" || len(state) > 80 {
		return errors.New("tenants: a SAML sign-in needs a state of at most 80 bytes (RelayState)")
	}
	if s.samlURL == "" {
		return errors.New("tenants: no SAML URL (WithSAMLURL)")
	}
	cfg, err := c.saml(s.oidc.now())
	if err != nil {
		return err
	}
	out.RedirectURL, out.RequestID, err = s.samlRedirect(workspace, cfg, state)
	return err
}

func (s *Service) ssoExchangeEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.SSOExchangeRequest
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	var row store.TenantsSsoConnection
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) (err error) {
		row, err = store.New(tx).SSOConnection(ctx)
		return err
	})
	if err == nil && (row.ID != in.Connection.UUID() || row.UpdatedAt.UnixMicro() != in.Version) {
		err = pgx.ErrNoRows // changed since the sign-in started: it starts again with the settings as they are
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		internalError(w, r, "reading a workspace's single sign-on", err)
		return
	}
	var d *diagnosis
	if in.Test {
		d = &diagnosis{}
	}
	out, err := s.exchange(ctx, in, row, d)
	if f, ok := errors.AsType[*ssoError](err); ok {
		if in.Test {
			// Kept as it went, for the settings page to say, and answered to identity to say at once.
			if err := s.failedTest(ctx, in.Workspace.UUID(), row, row.UpdatedAt, in.Tester.UUID(), d.list(),
				f); err != nil {
				slog.ErrorContext(ctx, "keeping a single sign-on test", "error", err.Error())
			}
		}
		answer(w, tenantsclient.SSOExchange{Failure: f.wire(), Passed: d.list()})
		return
	}
	if err != nil {
		internalError(w, r, "exchanging a single sign-on code", err)
		return
	}
	answer(w, out)
}

// exchange does the provider's side of a callback: the code for the ID token, and its checks; d collects those passed,
// for a test, which checks the address and its domain here too, so its diagnosis says which failed.
func (s *Service) exchange(ctx context.Context, in tenantsclient.SSOExchangeRequest, row store.TenantsSsoConnection,
	d *diagnosis) (tenantsclient.SSOExchange, error) {
	c := settings(row, in.Test)
	var out tenantsclient.SSOExchange
	switch {
	case c.protocol == protocolSAML && in.SAMLResponse != "":
		cfg, err := c.saml(s.oidc.now())
		if err != nil {
			return out, err
		}
		d.pass(checkCertificate)
		proof, err := s.samlVerify(in.Workspace.UUID(), cfg, in.Nonce, in.SAMLResponse, d)
		if err != nil {
			return out, err
		}
		if err := s.takeAssertion(ctx, in.Workspace.UUID(), proof); err != nil {
			return out, err
		}
		d.pass(checkReplay)
		// SAML has no email_verified: the provider asserting an address is it vouching for it, and the address must
		// be at one of the workspace's verified domains all the same, below and in identity.
		out = tenantsclient.SSOExchange{Issuer: proof.issuer, Subject: proof.subject, Email: proof.email,
			EmailVerified: true}
	case c.protocol == protocolOIDC && in.Code != "":
		cred, err := s.credentials(in.Workspace.UUID(), row, c)
		if err != nil {
			return out, err
		}
		doc, err := s.oidc.discover(ctx, c.issuer)
		if err != nil {
			return out, err
		}
		d.pass(checkDiscovery)
		raw, err := s.oidc.exchange(ctx, doc, c.clientID, cred, in.Code, in.CodeVerifier, in.RedirectURI)
		if err != nil {
			return out, err
		}
		d.pass(checkExchange)
		claims, err := s.oidc.verify(ctx, doc, c.issuer, c.clientID, in.Nonce, raw, d)
		if err != nil {
			return out, err
		}
		out = tenantsclient.SSOExchange{Issuer: claims.Issuer, Subject: claims.Subject, Email: claims.Email,
			EmailVerified: claims.verified()}
		if in.Test {
			switch {
			case address(out.Email) == "":
				return out, failFix(checkEmail, "The ID token carries no email address.", "Allow the email "+
					"scope for this client at the provider.")
			case !out.EmailVerified:
				return out, failFix(checkEmail, "The provider didn't say it verified the address "+
					"(email_verified).", "Have the provider verify the address, or send email_verified for "+
					"addresses it has.")
			}
			d.pass(checkEmail)
		}
	default:
		return out, failFix(checkExchange, "The provider answered by another protocol than the connection's.",
			"Start the test again.")
	}
	at, err := s.atVerifiedDomain(ctx, in.Workspace.UUID(), out.Email)
	if err != nil {
		return out, err
	}
	if in.Test {
		if !at {
			return out, failFix(checkDomain, "The address the provider signed you in with isn't at one of the "+
				"workspace's verified domains.", "Sign in at the provider with an address at a verified domain, or "+
				"verify that address's domain first.")
		}
		d.pass(checkDomain)
		out.Passed = d.list()
	}
	out.AtVerifiedDomain = at
	if at {
		if _, out.JoiningEnabled, err = s.joiningAt(ctx, in.Workspace.UUID(), []string{out.Email}); err != nil {
			return out, err
		}
	}
	if at && out.EmailVerified && !in.Test {
		out.Provisioned, out.Name, err = s.provisioned(ctx, in.Workspace.UUID(), out.Email)
	}
	return out, err
}

// takeAssertion spends a SAML assertion: each is good once, kept until it would have expired anyway.
func (s *Service) takeAssertion(ctx context.Context, workspace uuid.UUID, proof samlProof) error {
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.DeleteExpiredSSOAssertions(ctx); err != nil {
			return err
		}
		n, err := q.TakeSSOAssertion(ctx, store.TakeSSOAssertionParams{Issuer: proof.issuer,
			AssertionID: proof.assertionID, ExpiresAt: proof.expires})
		if err == nil && n == 0 {
			err = failFix(checkReplay, "This assertion was used already.", "Start the test again from Harbinger.")
		}
		return err
	})
}

func (s *Service) ssoTestsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.SSOTest
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	failure := testFailure(in.Failure)
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		current, err := q.SSOConnection(ctx)
		if err != nil {
			return err
		}
		if current.ID != in.Connection.UUID() || current.UpdatedAt.UnixMicro() != in.Version {
			return pgx.ErrNoRows // changed since the test started
		}
		raw, err := keptTest(settings(current, true).protocol, current.PendingIssuer != nil, in.User.UUID(),
			in.Passed, failure)
		if err != nil {
			return err
		}
		if failure != nil {
			_, err := q.SetSSOLastTest(ctx, store.SetSSOLastTestParams{LastTest: raw, ID: current.ID,
				Version: current.UpdatedAt})
			return err
		}
		row, err := q.TestedSSOConnection(ctx, store.TestedSSOConnectionParams{TestedBy: (*uuid.UUID)(&in.User),
			LastTest: raw, ID: in.Connection.UUID(), Version: time.UnixMicro(in.Version)})
		if err != nil {
			return err
		}
		return record(ctx, tx, in.Workspace.UUID(), securitylog.Event{Action: securitylog.SSOConnectionTested,
			User: in.User.UUID(), Subjects: map[string]uuid.UUID{"connection_id": row.ID}})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
	case err != nil:
		internalError(w, r, "recording a single sign-on test", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Service) ssoRecoveriesEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.SSORecovery
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	var owners []uuid.UUID
	var ws store.TenantsWorkspace
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if ws, err = q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		member, err := q.Member(ctx, in.User.UUID())
		if err != nil {
			return err
		}
		if !ws.SsoRequired || auth.Role(member.Role) != auth.RoleOwner {
			return pgx.ErrNoRows
		}
		if n, err := q.UseRecoveryCode(ctx, store.UseRecoveryCodeParams{UserID: in.User.UUID(),
			CodeHash: recoveryHash(in.Code)}); err != nil {
			return err
		} else if n != 1 {
			return pgx.ErrNoRows
		}
		if owners, err = q.Owners(ctx); err != nil {
			return err
		}
		return record(ctx, tx, in.Workspace.UUID(), securitylog.Event{Action: securitylog.SSORecoveryCodeUsed,
			User: in.User.UUID()}, in.User.UUID())
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNotFound)
		return
	case err != nil:
		internalError(w, r, "using a recovery code", err)
		return
	}
	s.tellOwnersOfRecovery(ctx, ws, in.User.UUID(), owners)
	w.WriteHeader(http.StatusNoContent)
}

// tellOwnersOfRecovery emails every owner that one of them used a recovery code: security mail, always sent. It
// stands whether or not the email goes; a miss is logged.
func (s *Service) tellOwnersOfRecovery(ctx context.Context, ws store.TenantsWorkspace, by uuid.UUID,
	owners []uuid.UUID) {
	people, err := s.peopleByID(ctx, []uuid.UUID{by})
	if err != nil {
		slog.ErrorContext(ctx, "telling owners of a recovery code", "error", err.Error())
		return
	}
	m := recoveryMessage(s.layout, RecoveryEmail{Workspace: ws.Name, Slug: ws.Slug, By: describe(people[by]),
		At: time.Now()})
	for _, owner := range owners {
		err := s.people.Tell(ctx, client.Message{User: typeid.UserID(owner), Category: client.CategorySecurity, Subject: m.Subject,
			Text: m.Text, HTML: m.HTML})
		if err != nil {
			slog.ErrorContext(ctx, "telling an owner of a recovery code", "error", err.Error())
		}
	}
}
