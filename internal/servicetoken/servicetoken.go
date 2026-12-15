// Package servicetoken is how a process proves to a service in another what the API proved about a request: the fast
// path a split service trusts, with no call back to identity or tenants.
//
// The API authenticates the caller at the edge (internal/server): their credential, their membership of the workspace
// the request names, its scopes, its rate limit. For each call it then makes to a service (an operation it forwards, a
// client's call over internal/rpc) it signs a service token: a JWT, EdDSA over Ed25519, whose audience is the service's
// name and whose claims are the assertion, the principal and membership the edge resolved and the client's address. A
// service verifies it with public keys alone and puts exactly what the edge would have in the request's context
// (Assertion.Context), so its handlers read the principal (auth.PrincipalFrom), the membership and the tenant
// (tenancy.FromContext) as they do in the API's process, and database.InTenant takes the tenant from a verified claim.
// Without a valid token for it, a service serves nothing (Guard).
//
// A token is the API's assertion to its own services, never a credential: no client ever holds one, and the
// credentials callers hold stay opaque (docs/engineering/apps.md#credentials). It lives TTL, seconds, so it proves one
// request's worth of a decision the edge made against live data, never a session.
//
// The fast path: a token signed for the same service and the same assertion in the last TTL/2 is handed out again
// rather than signed anew, and a token a verifier has accepted is accepted again from memory until it expires. Signing
// and verifying are then a map lookup (bench_test.go).
//
// Keys rotate without downtime: each token names its key (kid, from the public key), and a verifier trusts every
// public key it's given. Add the new public key everywhere, move signing to the new private key, then drop the old
// public key once its last token has expired, TTL later.
package servicetoken

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/credential"
)

const (
	// Header carries a service token on every call to a service's process: a header of its own, so a forwarded
	// request keeps an Authorization header that an endpoint proving its own caller reads (OAuth's token endpoint).
	Header = "Harbinger-Service-Token"
	// Issuer is the one issuer a verifier accepts.
	Issuer = "harbinger"
	// TTL is how long a token lives: long enough for transit and a little clock skew, short enough that it proves
	// one request, never a session.
	TTL = 30 * time.Second

	// leeway is the clock skew tolerated on a token's expiry. Its issue time isn't checked against the clock at all:
	// a split service's clock running behind the API's mustn't refuse every token, and a token can't live longer
	// than TTL however its times are set.
	leeway = 5 * time.Second
	// reuse is how long a signed token is handed out again for the same audience and assertion: half its life, so
	// every token a service receives still has at least TTL/2 to live.
	reuse = TTL / 2
	// cacheSize bounds a signer's and a verifier's memory: about one entry per caller active in a TTL.
	cacheSize = 10_000
)

// The settings carrying the keys, each base64 (standard encoding, canonical: no whitespace or line breaks).
const (
	// SigningKeySetting is the 32-byte Ed25519 seed a process signs with: a secret, on every process that calls a
	// service in another (the API, and a service calling one elsewhere).
	SigningKeySetting = "SERVICE_TOKEN_SIGNING_KEY"
	// PublicKeysSetting is the 32-byte Ed25519 public keys a process trusts, comma-separated: every signing process's,
	// on every process serving INTERNAL_PORT, and more than one while a key is rotated.
	PublicKeysSetting = "SERVICE_TOKEN_PUBLIC_KEYS"
)

// devSeed is the development key's seed, for APP_ENV=local only, so local processes trust each other with nothing
// set. It's public on purpose: Load refuses it, and its public key, in every other environment.
var devSeed = func() []byte { s := sha256.Sum256([]byte("harbinger local service token key")); return s[:] }()

// Assertion is what a token asserts: what the edge proved about a request.
type Assertion struct {
	// Principal is who the request acts for, and by which credential; the zero Principal when it proved no one (a
	// sign-in, the edge's own question about a credential).
	Principal auth.Principal
	// Membership is the principal's in the workspace the request acts in, which makes it the tenant; zero outside
	// one.
	Membership auth.Membership
	// ClientIP is the address the edge found the request came from, for what counts by client; the zero Addr when it
	// couldn't tell. Personal data: counted by, never logged.
	ClientIP netip.Addr
}

// validate refuses an assertion no edge makes: a credential's details without a kind of credential, a kind it doesn't
// know (so a kind added without a way here fails closed), or a membership without a principal or with an unknown role.
func (a Assertion) validate() error {
	p := a.Principal
	switch {
	case p.Kind == "":
		if !isZero(p) || !a.Membership.IsZero() {
			return errors.New("servicetoken: an assertion proving no one carries a principal's details")
		}
		return nil
	case !slices.Contains(credential.Kinds, p.Kind):
		return fmt.Errorf("servicetoken: %q isn't a kind of credential", p.Kind)
	case p.CredentialID == uuid.Nil():
		return errors.New("servicetoken: a principal without its credential's ID")
	}
	if a.Membership.IsZero() {
		return nil
	}
	if a.Membership.Workspace == uuid.Nil() {
		return errors.New("servicetoken: a membership without its workspace")
	}
	builtin := slices.Contains([]auth.Role{auth.RoleOwner, auth.RoleAdmin, auth.RoleMember}, a.Membership.Role)
	switch {
	case p.AsInstallation():
		// An installed app has no role: its membership is its scopes' permissions alone (access.Installation).
		if a.Membership.Role != "" {
			return fmt.Errorf("servicetoken: an installation with the role %q", a.Membership.Role)
		}
	case builtin && a.Membership.Grants != nil:
		return fmt.Errorf("servicetoken: the built-in role %q with grants of its own", a.Membership.Role)
	case !builtin && (a.Membership.Role == "" || a.Membership.Grants == nil):
		return fmt.Errorf("servicetoken: %q isn't a role, or is a workspace's own without its grants",
			a.Membership.Role)
	}
	return nil
}

func isZero(p auth.Principal) bool {
	return p.User == uuid.Nil() && p.CredentialID == uuid.Nil() && len(p.Scopes) == 0 && p.SignedInAt.IsZero() &&
		p.CredentialCreatedAt.IsZero() && p.CredentialExpiresAt.IsZero() && p.MaxTokenLifetime == 0 &&
		p.SignInMethod == "" && p.SignInWorkspace == uuid.Nil() && p.App == uuid.Nil() && p.Authorization == uuid.Nil() && p.Resource == "" &&
		!p.AllWorkspaces && len(p.Workspaces) == 0 && p.Workspace == uuid.Nil() && p.Role == "" &&
		len(p.OperatorRoles) == 0 && p.Via == "" && p.Workflow.ID == uuid.Nil() && p.Workflow.Owner == uuid.Nil() &&
		p.Workflow.Run == uuid.Nil() && len(p.Workflow.Chain) == 0 && p.Installation == uuid.Nil() &&
		len(p.Permissions) == 0
}

// claims are a token's: the registered claims (the subject is the principal's user), and the rest of the assertion.
// Every field of auth.Principal has one (TestEveryPrincipalFieldTravels), so none is quietly dropped on the way to a
// service.
type claims struct {
	jwt.Claims
	Kind       credential.Kind `json:"kind,omitempty"`
	Credential string          `json:"cid,omitempty"`
	Scopes     []string        `json:"scp,omitempty"`
	// CredentialIssuedAt and CredentialExpires are when the token was made and stops working (Unix seconds).
	CredentialIssuedAt int64 `json:"ciat,omitzero"`
	CredentialExpires  int64 `json:"cexp,omitzero"`
	// AuthTime is when the session signed in (OpenID Connect's auth_time, Unix seconds), and SignInMethod how.
	AuthTime     int64  `json:"auth_time,omitzero"`
	SignInMethod string `json:"sign_in_method,omitempty"`
	// SignInWorkspace is the workspace whose single sign-on, or recovery code, the session signed in through.
	SignInWorkspace string `json:"sign_in_workspace,omitempty"`
	// An OAuth access token's: its app, the grant, the resource it was issued for and the workspaces it reaches.
	App           string   `json:"app,omitempty"`
	Authorization string   `json:"authorization,omitempty"`
	Resource      string   `json:"resource,omitempty"`
	AllWorkspaces bool     `json:"all_workspaces,omitzero"`
	Workspaces    []string `json:"workspaces,omitempty"`
	// A principal's with no user: the one workspace it acts in as itself, and the role it acts with there.
	ActsIn     string `json:"acts_in,omitempty"`
	ActsAsRole string `json:"acts_as_role,omitempty"`
	// An installation token's: the installation it acts as, and its app's own permissions it holds.
	Installation string   `json:"installation,omitempty"`
	Permissions  []string `json:"permissions,omitempty"`
	// MaxTokenLifetime is its workspace's maximum token lifetime, in seconds.
	MaxTokenLifetime int64 `json:"max_token_lifetime,omitzero"`
	// A workflow's acting: the workflow, its owner, the run, and the chain of workflows that led to it.
	Workflow      string   `json:"workflow,omitempty"`
	WorkflowOwner string   `json:"workflow_owner,omitempty"`
	WorkflowRun   string   `json:"workflow_run,omitempty"`
	WorkflowChain []string `json:"workflow_chain,omitempty"`
	// An operator session's: the operator's roles on the install.
	OperatorRoles []string `json:"operator_roles,omitempty"`
	// Via is what the person acted through: the assistant, for its actions.
	Via string `json:"via,omitempty"`
	// The membership: the workspace, which is the tenant, and the role in it.
	Workspace string `json:"workspace,omitempty"`
	Role      string `json:"role,omitempty"`
	// Grants are a workspace's own role's, each permission's reach by its name: absent for a built-in role.
	Grants map[string]string `json:"grants,omitempty"`
	// TeamGrants are what the member's teams grant them, and Teams the teams whose records they reach at team level.
	TeamGrants map[string]string `json:"team_grants,omitempty"`
	Teams      []string          `json:"teams,omitempty"`
	ClientIP   string            `json:"ip,omitempty"`
}

func toClaims(a Assertion) claims {
	p := a.Principal
	c := claims{Kind: p.Kind, Scopes: p.Scopes, SignInMethod: p.SignInMethod, Resource: string(p.Resource),
		Via:           string(p.Via),
		AllWorkspaces: p.AllWorkspaces, Role: string(a.Membership.Role), ActsAsRole: string(p.Role),
		ActsIn:          idString(p.Workspace),
		Subject:         idString(p.User),
		Credential:      idString(p.CredentialID),
		SignInWorkspace: idString(p.SignInWorkspace),
		App:             idString(p.App),
		Authorization:   idString(p.Authorization),
		Installation:    idString(p.Installation),
		Workflow:        idString(p.Workflow.ID),
		WorkflowOwner:   idString(p.Workflow.Owner),
		WorkflowRun:     idString(p.Workflow.Run),
		Workspace:       idString(a.Membership.Workspace), Grants: a.Membership.Grants,
		TeamGrants: a.Membership.TeamGrants, Permissions: p.Permissions}
	for _, t := range a.Membership.Teams {
		c.Teams = append(c.Teams, t.String())
	}
	for _, w := range p.Workflow.Chain {
		c.WorkflowChain = append(c.WorkflowChain, w.String())
	}
	if !p.SignedInAt.IsZero() {
		c.AuthTime = p.SignedInAt.Unix()
	}
	if !p.CredentialCreatedAt.IsZero() {
		c.CredentialIssuedAt = p.CredentialCreatedAt.Unix()
	}
	if !p.CredentialExpiresAt.IsZero() {
		c.CredentialExpires = p.CredentialExpiresAt.Unix()
	}
	c.MaxTokenLifetime = int64(p.MaxTokenLifetime / time.Second)
	for _, w := range p.Workspaces {
		c.Workspaces = append(c.Workspaces, w.String())
	}
	for _, r := range p.OperatorRoles {
		c.OperatorRoles = append(c.OperatorRoles, string(r))
	}
	if a.ClientIP.IsValid() {
		c.ClientIP = a.ClientIP.String()
	}
	return c
}

func (c claims) assertion() (Assertion, error) {
	var a Assertion
	var err error
	p := &a.Principal
	p.Kind, p.Scopes, p.SignInMethod, p.Permissions = c.Kind, c.Scopes, c.SignInMethod, c.Permissions
	p.Resource, p.AllWorkspaces, p.Via = auth.Resource(c.Resource), c.AllWorkspaces, auth.Via(c.Via)
	for _, f := range []struct {
		s  string
		to *uuid.UUID
	}{{c.Subject, &p.User}, {c.Credential, &p.CredentialID}, {c.App, &p.App}, {c.Authorization, &p.Authorization},
		{c.ActsIn, &p.Workspace}, {c.SignInWorkspace, &p.SignInWorkspace}, {c.Workspace, &a.Membership.Workspace},
		{c.Workflow, &p.Workflow.ID}, {c.WorkflowOwner, &p.Workflow.Owner}, {c.WorkflowRun, &p.Workflow.Run},
		{c.Installation, &p.Installation}} {
		if *f.to, err = parseID(f.s); err != nil {
			return Assertion{}, err
		}
	}
	for _, w := range c.WorkflowChain {
		id, err := parseID(w)
		if err != nil || id == uuid.Nil() {
			return Assertion{}, errors.New("servicetoken: a workflow in a chain that isn't an ID")
		}
		p.Workflow.Chain = append(p.Workflow.Chain, id)
	}
	for _, w := range c.Workspaces {
		id, err := parseID(w)
		if err != nil || id == uuid.Nil() {
			return Assertion{}, errors.New("servicetoken: a workspace that isn't an ID")
		}
		p.Workspaces = append(p.Workspaces, id)
	}
	if c.AuthTime != 0 {
		p.SignedInAt = time.Unix(c.AuthTime, 0)
	}
	if c.CredentialIssuedAt != 0 {
		p.CredentialCreatedAt = time.Unix(c.CredentialIssuedAt, 0)
	}
	if c.CredentialExpires != 0 {
		p.CredentialExpiresAt = time.Unix(c.CredentialExpires, 0)
	}
	p.MaxTokenLifetime = time.Duration(c.MaxTokenLifetime) * time.Second
	a.Membership.Role, a.Membership.Grants = auth.Role(c.Role), c.Grants
	a.Membership.TeamGrants = c.TeamGrants
	for _, t := range c.Teams {
		id, err := parseID(t)
		if err != nil || id == uuid.Nil() {
			return Assertion{}, errors.New("servicetoken: a team that isn't an ID")
		}
		a.Membership.Teams = append(a.Membership.Teams, id)
	}
	p.Role = auth.Role(c.ActsAsRole)
	for _, r := range c.OperatorRoles {
		if !slices.Contains(auth.OperatorRoles, auth.OperatorRole(r)) {
			return Assertion{}, errors.New("servicetoken: an operator role that isn't one")
		}
		p.OperatorRoles = append(p.OperatorRoles, auth.OperatorRole(r))
	}
	if c.ClientIP != "" {
		if a.ClientIP, err = netip.ParseAddr(c.ClientIP); err != nil {
			return Assertion{}, errors.New("servicetoken: a client address that isn't one")
		}
	}
	return a, a.validate()
}

func idString(id uuid.UUID) string {
	if id == uuid.Nil() {
		return ""
	}
	return id.String()
}

func parseID(s string) (uuid.UUID, error) {
	if s == "" {
		return uuid.Nil(), nil
	}
	id, err := uuid.Parse(s)
	if err != nil || id.String() != s {
		return uuid.Nil(), errors.New("servicetoken: an ID that isn't one")
	}
	return id, nil
}

// Signer signs tokens.
type Signer struct {
	key    ed25519.PrivateKey
	kid    string
	signer jose.Signer
	now    func() time.Time
	issued *cache[string] // by audience and assertion: a token still worth handing out again
}

// NewSigner signs with the Ed25519 key whose seed this is.
func NewSigner(seed []byte) (*Signer, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("servicetoken: a seed is %d bytes", ed25519.SeedSize)
	}
	key := ed25519.NewKeyFromSeed(seed)
	kid := KeyID(publicOf(key))
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: jose.JSONWebKey{Key: key, KeyID: kid}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return nil, err
	}
	return &Signer{key: key, kid: kid, signer: signer, now: time.Now, issued: newCache[string](cacheSize)}, nil
}

// PublicKey is the key a verifier needs to trust this signer.
func (s *Signer) PublicKey() ed25519.PublicKey { return publicOf(s.key) }

// publicOf is key's public half.
func publicOf(key ed25519.PrivateKey) ed25519.PublicKey {
	pub, _ := key.Public().(ed25519.PublicKey) // always one: an ed25519.PrivateKey's public key is an ed25519.PublicKey
	return pub
}

// KeyID is the kid of a token signed with the private half of pub: the first 8 bytes of the public key's SHA-256,
// base64url. It names the key without revealing anything of it.
func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return base64.RawURLEncoding.EncodeToString(sum[:8])
}

// Sign returns a token for a call to the service named audience, asserting a. One signed for the same audience and
// assertion in the last TTL/2 is returned again: it proves exactly the same thing.
func (s *Signer) Sign(audience string, a Assertion) (string, error) {
	if audience == "" {
		return "", errors.New("servicetoken: a token needs its service's name")
	}
	if err := a.validate(); err != nil {
		return "", err
	}
	c := toClaims(a)
	fingerprint, err := json.Marshal(c, json.Deterministic(true)) // the same assertion, the same bytes: the cache key
	if err != nil {
		return "", err
	}
	key := audience + "\x00" + string(fingerprint)
	if token, ok := s.issued.get(key, s.now()); ok {
		return token, nil
	}
	now := s.now()
	c.Issuer, c.Audience, c.ID = Issuer, jwt.Audience{audience}, uuid.NewV7().String()
	c.IssuedAt, c.Expiry = jwt.NewNumericDate(now), jwt.NewNumericDate(now.Add(TTL))
	token, err := jwt.Signed(s.signer).Claims(c).Serialize()
	if err != nil {
		return "", err
	}
	s.issued.set(key, token, now.Add(reuse), now)
	return token, nil
}

// Verifier checks tokens, against every public key it trusts.
type Verifier struct {
	keys     map[string]ed25519.PublicKey // by KeyID
	now      func() time.Time
	verified *cache[verified] // tokens already checked, until they expire
}

type verified struct {
	audience  string
	assertion Assertion
}

// NewVerifier trusts tokens signed with the private half of any of keys.
func NewVerifier(keys ...ed25519.PublicKey) *Verifier {
	byID := make(map[string]ed25519.PublicKey, len(keys))
	for _, k := range keys {
		byID[KeyID(k)] = k
	}
	return &Verifier{keys: byID, now: time.Now, verified: newCache[verified](cacheSize)}
}

// Verify returns what a token asserts, or an error when it isn't a valid token for one of audiences, the services the
// caller is. A token already accepted is accepted again from memory until it expires: the same bytes, checked once.
func (v *Verifier) Verify(token string, audiences ...string) (Assertion, error) {
	now := v.now()
	if got, ok := v.verified.get(token, now); ok {
		if !slices.Contains(audiences, got.audience) {
			return Assertion{}, errors.New("servicetoken: the token is for another service")
		}
		return got.assertion.clone(), nil
	}
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		return Assertion{}, err
	}
	if len(parsed.Headers) != 1 {
		return Assertion{}, errors.New("servicetoken: a token has one signature")
	}
	key, ok := v.keys[parsed.Headers[0].KeyID]
	if !ok {
		return Assertion{}, errors.New("servicetoken: the token's key isn't trusted")
	}
	var c claims
	if err := parsed.Claims(key, &c); err != nil {
		return Assertion{}, err
	}
	switch {
	case c.Issuer != Issuer:
		return Assertion{}, errors.New("servicetoken: the token's issuer isn't the API")
	case len(c.Audience) != 1 || !slices.Contains(audiences, c.Audience[0]):
		return Assertion{}, errors.New("servicetoken: the token is for another service")
	case c.Expiry == nil || c.IssuedAt == nil || c.ID == "":
		return Assertion{}, errors.New("servicetoken: the token lacks its expiry, its issue time or its ID")
	case now.After(c.Expiry.Time().Add(leeway)):
		return Assertion{}, errors.New("servicetoken: the token has expired")
	case c.Expiry.Time().Sub(c.IssuedAt.Time()) > TTL:
		// Minted to live longer than any signer mints them.
		return Assertion{}, errors.New("servicetoken: the token's lifetime is longer than a token's")
	}
	a, err := c.assertion()
	if err != nil {
		return Assertion{}, err
	}
	v.verified.set(token, verified{audience: c.Audience[0], assertion: a.clone()}, c.Expiry.Time().Add(leeway), now)
	return a, nil
}

// clone is a with slices of its own: a cached assertion is never shared with a handler that might change it.
func (a Assertion) clone() Assertion {
	a.Principal.Scopes = slices.Clone(a.Principal.Scopes)
	a.Principal.Workspaces = slices.Clone(a.Principal.Workspaces)
	a.Principal.OperatorRoles = slices.Clone(a.Principal.OperatorRoles)
	return a
}

// Keys are a process's: the signer for the calls it makes, and the verifier for the calls it takes, which trusts the
// configured public keys and its own signer's, so a call it makes to itself, in process, verifies as any other.
type Keys struct {
	Signer   *Signer
	Verifier *Verifier
}

// Ephemeral returns keys of this process alone, made as it starts and never kept: for a process that makes no call to
// another and takes none from one, all of whose tokens stay inside it.
func Ephemeral() Keys {
	seed := make([]byte, ed25519.SeedSize)
	_, _ = rand.Read(seed) // never fails (crypto/rand)
	s, _ := NewSigner(seed)
	return Keys{Signer: s, Verifier: NewVerifier(s.PublicKey())}
}

// Need says which keys a process must be given outside local: Sign, when it calls a service in another process;
// Verify, when it takes calls from another (INTERNAL_PORT).
type Need struct{ Sign, Verify bool }

// Load reads the keys from SERVICE_TOKEN_SIGNING_KEY and SERVICE_TOKEN_PUBLIC_KEYS. It fails closed: outside local, a
// key the process needs and doesn't have stops it, and the development key is refused wherever it's given. Locally,
// an unset key is the development key, so local processes trust each other. A process that needs neither, the API
// with every service in it, signs with a key of its own (Ephemeral). Neither value is ever in an error.
func Load(getenv func(string) string, env config.Env, need Need) (Keys, error) {
	devPublic := publicOf(ed25519.NewKeyFromSeed(devSeed))
	var signer *Signer
	switch encoded := getenv(SigningKeySetting); {
	case encoded != "":
		seed, err := decode(SigningKeySetting, encoded, ed25519.SeedSize)
		if err != nil {
			return Keys{}, err
		}
		if env != config.EnvLocal && bytes.Equal(seed, devSeed) {
			return Keys{}, fmt.Errorf("%s is the development key, which only APP_ENV=local takes", SigningKeySetting)
		}
		if signer, err = NewSigner(seed); err != nil {
			return Keys{}, err
		}
	case env == config.EnvLocal:
		signer, _ = NewSigner(devSeed)
	case need.Sign:
		return Keys{}, fmt.Errorf("%s is not set in %s: it takes this process's signing key, a 32-byte Ed25519 "+
			"seed in base64 (harbinger service-token-key makes one), required where a service is called in another "+
			"process", SigningKeySetting, env)
	default:
		signer = Ephemeral().Signer
	}
	trusted := []ed25519.PublicKey{signer.PublicKey()}
	switch encoded := getenv(PublicKeysSetting); {
	case encoded != "":
		for one := range strings.SplitSeq(encoded, ",") {
			raw, err := decode(PublicKeysSetting, strings.TrimSpace(one), ed25519.PublicKeySize)
			if err != nil {
				return Keys{}, err
			}
			if env != config.EnvLocal && bytes.Equal(raw, devPublic) {
				return Keys{}, fmt.Errorf("%s has the development key, which only APP_ENV=local takes",
					PublicKeysSetting)
			}
			trusted = append(trusted, raw)
		}
	case env == config.EnvLocal:
		trusted = append(trusted, devPublic)
	case need.Verify:
		return Keys{}, fmt.Errorf("%s is not set in %s: it takes the public keys of every process that calls this "+
			"one, comma-separated, each 32 bytes in base64, required with INTERNAL_PORT", PublicKeysSetting, env)
	}
	return Keys{Signer: signer, Verifier: NewVerifier(trusted...)}, nil
}

// decode reads a key: canonical base64 (decoding alone would skip line breaks, so the development key spelled with
// one would pass), of size bytes. The error names the setting, never its value.
func decode(name, encoded string, size int) ([]byte, error) {
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.StdEncoding.EncodeToString(raw) != encoded {
		return nil, fmt.Errorf("%s is not canonical base64 (standard encoding, no whitespace or line breaks)", name)
	}
	if len(raw) != size {
		return nil, fmt.Errorf("%s takes keys of %d bytes", name, size)
	}
	return raw, nil
}

// NewKey makes a key pair, base64: the seed to set as SigningKeySetting, and the public key to add to every
// PublicKeysSetting that should trust it.
func NewKey() (seed, public string) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader) // never fails (crypto/rand)
	return base64.StdEncoding.EncodeToString(priv.Seed()), base64.StdEncoding.EncodeToString(pub)
}
