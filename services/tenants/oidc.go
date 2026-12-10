package tenants

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/flagon-io/harbinger/internal/fetch"
)

// The provider's side of single sign-on by OpenID Connect (docs/engineering/single-sign-on.md#signing-in): its
// discovery document, the code exchange at its token endpoint, and the ID token's checks, which are ours. go-jose
// parses the token and the provider's keys; nothing here trusts a value the token or the provider says about itself
// that we didn't ask for.
//
// Every URL is fetched through Fetcher, internal/fetch's guard deployed: https only, public addresses only, no
// redirects, size and time limits. A test hands in its own provider (WithFetcher).

// Fetcher is how tenants reaches an identity provider: internal/fetch's guarded fetcher, or a test's fake provider.
type Fetcher interface {
	Get(ctx context.Context, rawURL string) (*fetch.Response, error)
	Post(ctx context.Context, rawURL string, header http.Header, body []byte) (*fetch.Response, error)
}

const (
	// providerDocument and providerTimeout bound a fetch from a provider: its discovery document, its keys and its
	// token endpoint's answer.
	providerDocument = 256 << 10
	providerTimeout  = 5 * time.Second
	// discoveryFresh is how long a provider's discovery document is kept before it's fetched again.
	discoveryFresh = 10 * time.Minute
	// keysRefetch is how often, at most, a provider's keys are fetched again for a key ID not among them.
	keysRefetch = time.Minute
	// tokenLeeway is the clock skew an ID token's times are allowed, and tokenRecent how long ago it may have been
	// issued.
	tokenLeeway = time.Minute
	tokenRecent = 10 * time.Minute
)

// signingAlgorithms are the ID token signatures accepted: asymmetric only, never none, never a shared secret (HS*),
// which would make anyone holding the client secret a signer.
var signingAlgorithms = []jose.SignatureAlgorithm{jose.RS256, jose.RS384, jose.RS512, jose.PS256, jose.PS384,
	jose.PS512, jose.ES256, jose.ES384, jose.ES512, jose.EdDSA}

// provider is an issuer's discovery document, as much of it as the sign-in uses.
type provider struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	CodeChallengeMethods  []string `json:"code_challenge_methods_supported"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
	TokenAuthAlgorithms   []string `json:"token_endpoint_auth_signing_alg_values_supported"`
}

// oidc is the provider side, with what it keeps between sign-ins: discovery documents by issuer, keys by JWKS URL.
type oidc struct {
	fetch Fetcher
	now   func() time.Time

	mu   sync.Mutex
	docs map[string]cachedProvider
	keys map[string]*keySet
}

type cachedProvider struct {
	doc provider
	at  time.Time
}

type keySet struct {
	set jose.JSONWebKeySet
	at  time.Time
}

func newOIDC(f Fetcher) *oidc {
	return &oidc{fetch: f, now: time.Now, docs: map[string]cachedProvider{}, keys: map[string]*keySet{}}
}

// discover fetches the issuer's discovery document (/.well-known/openid-configuration), or answers it from the last
// fetch within discoveryFresh. Its issuer must be exactly the one asked for, and every endpoint https.
func (o *oidc) discover(ctx context.Context, issuer string) (provider, error) {
	o.mu.Lock()
	cached, ok := o.docs[issuer]
	o.mu.Unlock()
	if ok && o.now().Sub(cached.at) < discoveryFresh {
		return cached.doc, nil
	}
	res, err := o.fetch.Get(ctx, strings.TrimSuffix(issuer, "/")+"/.well-known/openid-configuration")
	switch {
	case errors.Is(err, fetch.ErrRefused):
		return provider{}, failFix(checkDiscovery, "The issuer's address isn't one Harbinger may fetch.", "Enter an https "+
			"issuer URL on a public address that answers without redirects.")
	case err != nil:
		return provider{}, failFix(checkDiscovery, "The issuer's discovery document couldn't be fetched: the provider "+
			"didn't answer in time, or its answer was too large.", "Check the issuer URL, and that the provider is up.")
	case res.Status != http.StatusOK:
		return provider{}, failFix(checkDiscovery, "The issuer's discovery document wasn't there: "+
			http.StatusText(res.Status)+".", "Check the issuer URL: its /.well-known/openid-configuration must answer.")
	}
	var doc provider
	if err := json.Unmarshal(res.Body, &doc); err != nil {
		return provider{}, failFix(checkDiscovery, "The issuer's discovery document isn't JSON.", "Check the issuer URL.")
	}
	if doc.Issuer != issuer {
		return provider{}, failFix(checkDiscovery, "The discovery document names another issuer.", "Enter the issuer URL "+
			"exactly as the provider gives it, trailing slash and all.")
	}
	for _, u := range []string{doc.AuthorizationEndpoint, doc.TokenEndpoint, doc.JWKSURI} {
		if !httpsURL(u) {
			return provider{}, failFix(checkDiscovery, "The discovery document lacks an https authorization endpoint, "+
				"token endpoint or key set.", "Check the provider's settings for this client.")
		}
	}
	if len(doc.CodeChallengeMethods) > 0 && !slices.Contains(doc.CodeChallengeMethods, "S256") {
		return provider{}, failFix(checkDiscovery, "The provider doesn't support PKCE with S256, which Harbinger "+
			"requires.", "Turn on PKCE (S256) for this client at the provider.")
	}
	o.mu.Lock()
	o.docs[issuer] = cachedProvider{doc: doc, at: o.now()}
	o.mu.Unlock()
	return doc, nil
}

// httpsURL reports whether raw is an absolute https URL without credentials or a fragment.
func httpsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == ""
}

// credentials are how the client proves itself at the token endpoint: its secret, or a key of its own
// (private_key_jwt), signing an assertion with it.
type credentials struct {
	method string
	secret string
	key    *rsa.PrivateKey
	keyID  string
}

const (
	// clientSecret and privateKeyJWT are a connection's ways of proving itself (client_auth).
	clientSecret  = "client_secret"
	privateKeyJWT = "private_key_jwt"
	// assertionType is RFC 7523's client assertion type, and assertionLifetime how long one is good for.
	assertionType     = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"
	assertionLifetime = time.Minute
)

// exchange trades the code for the provider's ID token at its token endpoint, the client proving itself with its
// secret (HTTP Basic, or in the form where the provider takes only that) or its key (a client assertion it signs,
// RFC 7523), and the PKCE verifier proving the code is this sign-in's.
func (o *oidc) exchange(ctx context.Context, doc provider, clientID string, cred credentials, code, verifier,
	redirectURI string) (string, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"code_verifier": {verifier}}
	header := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}, "Accept": {"application/json"}}
	switch {
	case cred.method == privateKeyJWT:
		if len(doc.TokenAuthMethods) > 0 && !slices.Contains(doc.TokenAuthMethods, privateKeyJWT) {
			return "", failFix(checkExchange, "The provider's discovery document doesn't list private_key_jwt among "+
				"the ways a client may prove itself.", "Use a client secret instead.")
		}
		if len(doc.TokenAuthAlgorithms) > 0 && !slices.Contains(doc.TokenAuthAlgorithms, string(jose.RS256)) {
			return "", failFix(checkExchange, "The provider doesn't take client assertions signed with RS256, the "+
				"algorithm Harbinger's key signs with.", "Use a client secret instead.")
		}
		assertion, err := o.assertion(clientID, doc.TokenEndpoint, cred)
		if err != nil {
			return "", err
		}
		form.Set("client_id", clientID)
		form.Set("client_assertion_type", assertionType)
		form.Set("client_assertion", assertion)
	case len(doc.TokenAuthMethods) > 0 && !slices.Contains(doc.TokenAuthMethods, "client_secret_basic") &&
		slices.Contains(doc.TokenAuthMethods, "client_secret_post"):
		form.Set("client_id", clientID)
		form.Set("client_secret", cred.secret)
	default:
		// RFC 6749 2.3.1: each form-encoded before they're joined.
		pair := url.QueryEscape(clientID) + ":" + url.QueryEscape(cred.secret)
		header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(pair)))
	}
	res, err := o.fetch.Post(ctx, doc.TokenEndpoint, header, []byte(form.Encode()))
	if err != nil {
		return "", failFix(checkExchange, "The provider's token endpoint couldn't be reached.", "Check that "+
			"the provider is up, and try again.")
	}
	var answer struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	_ = json.Unmarshal(res.Body, &answer)
	if res.Status != http.StatusOK {
		msg := "The provider refused the code exchange"
		if code := oauthError(answer.Error); code != "" {
			msg += " (" + code + ")"
		}
		check := "the client ID and secret"
		if cred.method == privateKeyJWT {
			check = "the client ID, and that the provider has the connection's public key (its JWKS URL)"
		}
		return "", failFix(checkExchange, msg+".", "Register the redirect URI "+redirectURI+" at the provider, "+
			"and check "+check+".")
	}
	if answer.IDToken == "" {
		return "", failFix(checkExchange, "The provider's answer had no ID token.", "Allow the openid scope for "+
			"this client at the provider.")
	}
	return answer.IDToken, nil
}

// assertion is the client's proof of itself by its key (RFC 7523, as OpenID Connect's private_key_jwt has it): a JWT
// it issues about itself (iss and sub its client ID), for the token endpoint (aud), good once (jti) and for a minute.
func (o *oidc) assertion(clientID, tokenEndpoint string, cred credentials) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: cred.key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", cred.keyID))
	if err != nil {
		return "", err
	}
	now := o.now()
	jti := make([]byte, 16)
	_, _ = rand.Read(jti) // crypto/rand never fails: it crashes the program instead
	return jwt.Signed(signer).Claims(jwt.Claims{Issuer: clientID, Subject: clientID,
		Audience: jwt.Audience{tokenEndpoint}, ID: base64.RawURLEncoding.EncodeToString(jti),
		IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now),
		Expiry: jwt.NewNumericDate(now.Add(assertionLifetime))}).Serialize()
}

// oauthError is an OAuth error code as the provider sent it, if it's one's shape (letters and underscores): what's
// safe to show and log. Anything else, nothing.
func oauthError(code string) string {
	if code == "" || len(code) > 64 || strings.Trim(code, "abcdefghijklmnopqrstuvwxyz_") != "" {
		return ""
	}
	return code
}

// idClaims are the ID token's claims the sign-in reads.
type idClaims struct {
	jwt.Claims
	Nonce         string         `json:"nonce"`
	AuthorizedBy  string         `json:"azp"`
	Email         string         `json:"email"`
	EmailVerified jsontext.Value `json:"email_verified"`
}

// verified reads email_verified, which some providers send as a string.
func (c idClaims) verified() bool {
	var b bool
	if json.Unmarshal(c.EmailVerified, &b) == nil {
		return b
	}
	var s string
	return json.Unmarshal(c.EmailVerified, &s) == nil && s == "true"
}

// verify checks the ID token: signed by one of the provider's keys, with the algorithm that key is for; issued by
// exactly the issuer, for this client (aud, and azp where present); current (exp, iat, with a minute's leeway); and for
// this sign-in (its nonce). It answers what it proves.
func (o *oidc) verify(ctx context.Context, doc provider, issuer, clientID, nonce, raw string, d *diagnosis) (
	idClaims, error) {
	tok, err := jwt.ParseSigned(raw, signingAlgorithms)
	if err != nil || len(tok.Headers) != 1 {
		return idClaims{}, failFix(checkSignature, "The ID token isn't a signed JWT with an asymmetric "+
			"algorithm.", "Have the provider sign ID tokens with RS256 or ES256, never a shared secret.")
	}
	h := tok.Headers[0]
	key, err := o.key(ctx, doc.JWKSURI, h.KeyID)
	if err != nil {
		return idClaims{}, err
	}
	if !keyFor(key, jose.SignatureAlgorithm(h.Algorithm)) {
		return idClaims{}, failFix(checkSignature, "The ID token's algorithm isn't the one its key is for.",
			"Check the provider's signing keys.")
	}
	var c idClaims
	if err := tok.Claims(key.Key, &c); err != nil {
		return idClaims{}, failFix(checkSignature, "The ID token's signature doesn't verify against the "+
			"provider's published keys.", "Check the issuer URL: the token was signed by a key it doesn't publish.")
	}
	d.pass(checkSignature)
	if c.Issuer != issuer {
		return idClaims{}, failFix(checkIssuer, "The ID token was issued by another issuer.", "Enter the issuer "+
			"URL exactly as the provider names itself in its tokens.")
	}
	d.pass(checkIssuer)
	switch {
	case !c.Audience.Contains(clientID):
		return idClaims{}, failFix(checkAudience, "The ID token is for another client.", "Check the client ID: "+
			"enter the one the provider registered for Harbinger.")
	case c.AuthorizedBy != "" && c.AuthorizedBy != clientID:
		return idClaims{}, failFix(checkAudience, "The ID token was authorized for another client (azp).",
			"Check the client ID: enter the one the provider registered for Harbinger.")
	case len(c.Audience) > 1 && c.AuthorizedBy == "":
		return idClaims{}, failFix(checkAudience, "The ID token is for several clients and doesn't say which "+
			"it's for (azp).", "Have the provider issue tokens for this client alone, or with its azp claim.")
	}
	d.pass(checkAudience)
	now := o.now()
	switch {
	case c.Expiry == nil || !now.Before(c.Expiry.Time().Add(tokenLeeway)):
		return idClaims{}, failFix(checkClock, "The ID token had expired when it arrived.", "Check the "+
			"provider's clock, and that its tokens live longer than a minute.")
	case c.IssuedAt == nil || c.IssuedAt.Time().After(now.Add(tokenLeeway)) ||
		c.IssuedAt.Time().Before(now.Add(-tokenRecent)):
		return idClaims{}, failFix(checkClock, "The ID token wasn't issued just now: the provider's clock and "+
			"Harbinger's are more than a minute apart.", "Set the provider's clock right (by NTP).")
	}
	d.pass(checkClock)
	if subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(nonce)) != 1 {
		return idClaims{}, failFix(checkRequest, "The ID token's nonce isn't this sign-in's.", "Start the test "+
			"again from Harbinger, not from the provider.")
	}
	d.pass(checkRequest)
	if c.Subject == "" || len(c.Subject) > 255 {
		return idClaims{}, failFix(checkSubject, "The ID token names no subject.", "Check the provider's "+
			"settings for this client.")
	}
	d.pass(checkSubject)
	return c, nil
}

// keyFor reports whether key is a public signing key for alg: its type the algorithm's, its alg the same where it says
// one, and its use signing where it says one.
func keyFor(key jose.JSONWebKey, alg jose.SignatureAlgorithm) bool {
	if (key.Algorithm != "" && key.Algorithm != string(alg)) || (key.Use != "" && key.Use != "sig") ||
		!key.IsPublic() {
		return false
	}
	switch key.Key.(type) {
	case *rsa.PublicKey:
		return strings.HasPrefix(string(alg), "RS") || strings.HasPrefix(string(alg), "PS")
	case *ecdsa.PublicKey:
		return strings.HasPrefix(string(alg), "ES")
	case ed25519.PublicKey:
		return alg == jose.EdDSA
	}
	return false
}

// key is the provider's key with this ID, from the keys last fetched, fetched again when it isn't among them, at most
// once every keysRefetch. A token naming no key is taken only from a set of one.
func (o *oidc) key(ctx context.Context, jwksURI, kid string) (jose.JSONWebKey, error) {
	o.mu.Lock()
	cached := o.keys[jwksURI]
	o.mu.Unlock()
	if cached != nil {
		if k, ok := find(cached.set, kid); ok {
			return k, nil
		}
		if o.now().Sub(cached.at) < keysRefetch {
			return jose.JSONWebKey{}, failFix(checkSignature, "The ID token names a key the provider doesn't "+
				"publish.", "Check the issuer URL, or test again in a minute if the provider has just rotated "+
				"its keys.")
		}
	}
	res, err := o.fetch.Get(ctx, jwksURI)
	if err != nil || res.Status != http.StatusOK {
		return jose.JSONWebKey{}, failFix(checkSignature, "The provider's keys couldn't be fetched.",
			"Check that the provider is up, and that its jwks_uri answers.")
	}
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(res.Body, &set); err != nil {
		return jose.JSONWebKey{}, failFix(checkSignature, "The provider's keys aren't a JSON Web Key Set.",
			"Check the provider's jwks_uri.")
	}
	o.mu.Lock()
	o.keys[jwksURI] = &keySet{set: set, at: o.now()}
	o.mu.Unlock()
	k, ok := find(set, kid)
	if !ok {
		return jose.JSONWebKey{}, failFix(checkSignature, "The ID token names a key the provider doesn't "+
			"publish.", "Check the issuer URL.")
	}
	return k, nil
}

func find(set jose.JSONWebKeySet, kid string) (jose.JSONWebKey, bool) {
	if kid == "" {
		if len(set.Keys) == 1 {
			return set.Keys[0], true
		}
		return jose.JSONWebKey{}, false
	}
	for _, k := range set.Keys {
		if k.KeyID == kid {
			return k, true
		}
	}
	return jose.JSONWebKey{}, false
}
