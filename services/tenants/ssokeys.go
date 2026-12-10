package tenants

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// A connection's own key, for providers that take private_key_jwt (docs/engineering/single-sign-on.md#the-clients-key):
// the client proves itself at the token endpoint with an assertion it signs, so no client secret is kept. Each
// connection has its own RSA key, made the first time it's set to prove itself that way and kept from then on: its
// private half sealed (internal/secretbox, the workspace's and the connection's IDs and the key's purpose as
// associated data), opened only to sign an assertion; its public half published at the connection's JWKS address,
// GET /sso-connections/{ssoConnectionId}/keys, for the provider to fetch, or to copy into it.

// signingKeyBits is the size of a connection's RSA key.
const signingKeyBits = 2048

// keyPurpose is associated data a connection's sealed key carries besides its IDs, so it can't be opened as its
// client secret, nor the other way round.
var keyPurpose = []byte("private_key_jwt")

// WithPublicURL returns the service giving each connection's JWKS address under api, the API's public URL.
func (s *Service) WithPublicURL(api string) *Service {
	s.publicURL = strings.TrimSuffix(api, "/")
	return s
}

// jwksURI is the connection's JWKS address.
func (s *Service) jwksURI(connection uuid.UUID) string {
	return s.publicURL + "/sso-connections/" + typeid.SSOConnectionID(connection).String() + "/keys"
}

// signingKey is a connection's new key: its private half sealed, its public half (PKIX) and its key ID, the public
// key's RFC 7638 thumbprint.
type signingKey struct {
	sealed, public []byte
	id             string
}

func (s *Service) newSigningKey(workspace, connection uuid.UUID) (signingKey, error) {
	if s.secrets == nil {
		return signingKey{}, errNoSecretBox
	}
	key, err := rsa.GenerateKey(rand.Reader, signingKeyBits)
	if err != nil {
		return signingKey{}, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return signingKey{}, err
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return signingKey{}, err
	}
	thumb, err := (&jose.JSONWebKey{Key: &key.PublicKey}).Thumbprint(crypto.SHA256)
	if err != nil {
		return signingKey{}, err
	}
	return signingKey{sealed: s.secrets.Seal(private, append(sealContext(workspace, connection), keyPurpose)...),
		public: public, id: base64.RawURLEncoding.EncodeToString(thumb)}, nil
}

// openSigningKey opens the connection's key, to sign an assertion with.
func (s *Service) openSigningKey(workspace uuid.UUID, row store.TenantsSsoConnection) (*rsa.PrivateKey, string, error) {
	if s.secrets == nil {
		return nil, "", errNoSecretBox
	}
	if row.SigningKey == nil || row.SigningKeyID == nil {
		return nil, "", errors.New("tenants: the connection has no key")
	}
	der, err := s.secrets.Open(row.SigningKey, append(sealContext(workspace, row.ID), keyPurpose)...)
	if err != nil {
		return nil, "", err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, "", err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, "", errors.New("tenants: the connection's key isn't RSA")
	}
	return key, *row.SigningKeyID, nil
}

// JWK is a public key as RFC 7517 writes it: an RSA key that signs with RS256.
type JWK struct {
	KeyType   string `json:"kty" enum:"RSA" doc:"The key's type." example:"RSA"`
	Use       string `json:"use" enum:"sig" doc:"What it's for: signing." example:"sig"`
	Algorithm string `json:"alg" enum:"RS256" doc:"The algorithm it signs with." example:"RS256"`
	KeyID     string `json:"kid" doc:"Its ID: the key's RFC 7638 thumbprint, as each assertion's header names it." example:"NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs"`
	Modulus   string `json:"n" doc:"Its modulus, base64url." example:"0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"`
	Exponent  string `json:"e" doc:"Its exponent, base64url." example:"AQAB"`
}

type ssoKeysInput struct {
	Connection typeid.SSOConnectionID `path:"ssoConnectionId" doc:"The connection's ID, from its JWKS URL."`
}

type ssoKeysOutput struct {
	CacheControl string `header:"Cache-Control" doc:"Public, for five minutes."`
	Body         struct {
		Keys []JWK `json:"keys" nullable:"false" doc:"The connection's public key: one."`
	}
}

func (s *Service) registerSSOKeys(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "get-sso-connection-keys", Method: http.MethodGet,
		Path: "/sso-connections/{ssoConnectionId}/keys", Tags: tags,
		Summary: "Get a single sign-on connection's public key",
		Description: "The JSON Web Key Set of a workspace's connection that proves itself to its identity provider " +
			"by its own key (`private_key_jwt`) rather than a client secret: the public half of its key, which signs " +
			"the client assertions sent to the provider's token endpoint. Public, for the provider to fetch; it says " +
			"nothing of the workspace. 404 for a connection that proves itself by a secret, as for none.",
	}, s.getSSOKeys)
}

var errNoKeys = huma.Error404NotFound("There's no such key set.")

func (s *Service) getSSOKeys(ctx context.Context, in *ssoKeysInput) (*ssoKeysOutput, error) {
	var row store.SSOPublicKeyRow
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if err := q.LookUpSSOKeys(ctx, in.Connection.UUID()); err != nil {
			return err
		}
		row, err = q.SSOPublicKey(ctx, in.Connection.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoKeys
	}
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKIXPublicKey(row.SigningPublicKey)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok || row.SigningKeyID == nil {
		return nil, errors.New("tenants: a connection's public key isn't RSA")
	}
	out := &ssoKeysOutput{CacheControl: "public, max-age=300"}
	out.Body.Keys = []JWK{{KeyType: "RSA", Use: "sig", Algorithm: string(jose.RS256), KeyID: *row.SigningKeyID,
		Modulus:  base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		Exponent: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}
	return out, nil
}
