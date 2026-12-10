package tenants

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/beevik/etree"
	saml2 "github.com/russellhaering/gosaml2"
	"github.com/russellhaering/gosaml2/types"
	dsig "github.com/russellhaering/goxmldsig"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The service provider's side of single sign-on by SAML 2.0 (docs/engineering/single-sign-on.md#saml): the
// AuthnRequest sent by the HTTP-Redirect binding, and the provider's Response, posted back by the HTTP-POST binding,
// and its checks. gosaml2 parses the response and verifies its XML signatures (goxmldsig) against the certificates the
// workspace's owners entered, never one the response carries; the checks that decide whether it signs anyone in are
// ours, below, and the replay check is the database's (sso.go).
//
// Each workspace is a service provider of its own: its entity ID, which is also where the provider posts the response
// (its assertion consumer service), is the app's /sso/saml/<workspace ID>, so an assertion made for one workspace is
// never another's audience, nor addressed to it.

const (
	// samlResponseMax is the most of a posted SAMLResponse, base64, taken: a provider's response is a few kilobytes,
	// tens with many attributes.
	samlResponseMax = 256 << 10
	// samlCertificatesMax is how many certificates a connection may trust at once: one, and the next while a provider
	// rolls its certificate over.
	samlCertificatesMax = 3
)

// samlNamespace and dsigNamespace are the XML namespaces of an assertion and of a signature.
const (
	samlNamespace  = "urn:oasis:names:tc:SAML:2.0:assertion"
	dsigNamespace  = "http://www.w3.org/2000/09/xmldsig#"
	nameIDEmail    = "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress"
	samlStatusDone = "urn:oasis:names:tc:SAML:2.0:status:Success"
)

// emailAttributes are the attribute names an address arrives under, by provider custom, compared without case: the
// plain names, the claim URI some providers use, and the LDAP mail attribute's OID.
var emailAttributes = []string{"email", "emailaddress", "mail", "e-mail",
	"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress", "urn:oid:0.9.2342.19200300.100.1.3"}

// samlConfig is a SAML connection's settings as a sign-in uses them: the provider's entity ID, its single sign-on URL
// and the certificates its signatures verify with.
type samlConfig struct {
	entityID string
	ssoURL   string
	certs    []*x509.Certificate
}

// samlProof is what a response proves once every check has passed: who the provider says signed in, and until when
// the assertion that says so could be presented, for the replay check.
type samlProof struct {
	issuer, subject, email, assertionID string
	expires                             time.Time
}

// WithSAMLURL returns the service with base as where its SAML service providers are: the app's /sso/saml, under which
// each workspace's entity ID and assertion consumer service is its ID.
func (s *Service) WithSAMLURL(base string) *Service {
	s.samlURL = strings.TrimSuffix(base, "/")
	return s
}

// samlEntityID is a workspace's service provider: its entity ID, and where the provider posts the response.
func (s *Service) samlEntityID(workspace uuid.UUID) string {
	if s.samlURL == "" {
		return ""
	}
	return s.samlURL + "/" + typeid.WorkspaceID(workspace).String()
}

// parseCertificates reads the certificates a provider signs with, as its metadata or its settings page gives them:
// PEM blocks, or one certificate's base64 alone. It answers what's wrong, or "" for nothing.
func parseCertificates(raw string) ([]*x509.Certificate, string) {
	raw = strings.TrimSpace(raw)
	var ders [][]byte
	if strings.Contains(raw, "-----BEGIN") {
		rest := []byte(raw)
		for {
			var block *pem.Block
			block, rest = pem.Decode(rest)
			if block == nil {
				break
			}
			if block.Type != "CERTIFICATE" {
				return nil, "holds something other than a certificate: enter the provider's signing certificate, never a key"
			}
			ders = append(ders, block.Bytes)
		}
		if strings.TrimSpace(string(rest)) != "" {
			return nil, "isn't PEM throughout: enter the certificate as the provider gives it"
		}
	} else if der, err := base64.StdEncoding.DecodeString(strings.Map(dropSpace, raw)); err == nil && len(der) > 0 {
		ders = append(ders, der)
	}
	if len(ders) == 0 {
		return nil, "isn't a certificate: enter the provider's signing certificate, in PEM"
	}
	if len(ders) > samlCertificatesMax {
		return nil, "holds more than three certificates: enter the one the provider signs with, and the next while it " +
			"rolls over"
	}
	certs := make([]*x509.Certificate, 0, len(ders))
	for _, der := range ders {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, "isn't a certificate Harbinger can read: enter the provider's signing certificate, in PEM"
		}
		switch cert.PublicKey.(type) {
		case *rsa.PublicKey, *ecdsa.PublicKey:
		default:
			return nil, "has a key SAML signatures aren't made with: RSA or ECDSA"
		}
		certs = append(certs, cert)
	}
	return certs, ""
}

func dropSpace(r rune) rune {
	if unicode.IsSpace(r) {
		return -1
	}
	return r
}

// entityIDProblem says what's wrong with a provider's entity ID, or "" for nothing: an identifier as its metadata
// gives it, a URL or a URN, with no spaces or control characters.
func entityIDProblem(id string) string {
	if id == "" || len(id) > 2048 || strings.IndexFunc(id, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) >= 0 {
		return "isn't an entity ID: enter the provider's, as its metadata gives it, such as https://idp.example.com/saml"
	}
	return ""
}

// samlProvider is the workspace's service provider for c, its clock at now.
func (s *Service) samlProvider(workspace uuid.UUID, c samlConfig, now time.Time) *saml2.SAMLServiceProvider {
	entityID := s.samlEntityID(workspace)
	return &saml2.SAMLServiceProvider{
		IdentityProviderSSOURL:      c.ssoURL,
		IdentityProviderIssuer:      c.entityID,
		ServiceProviderIssuer:       entityID,
		AssertionConsumerServiceURL: entityID,
		AudienceURI:                 entityID,
		IDPCertificateStore:         &dsig.MemoryX509CertificateStore{Roots: c.certs},
		Clock:                       dsig.NewFakeClockAt(now),
		MaximumDecompressedBodySize: samlResponseMax,
	}
}

// samlRedirect is where to send the browser to sign in at the provider: its single sign-on URL with a new
// AuthnRequest (the HTTP-Redirect binding) and relayState, the sign-in's state, and the request's ID, which the response
// must answer.
func (s *Service) samlRedirect(workspace uuid.UUID, c samlConfig, relayState string) (
	redirectURL, requestID string, err error,
) {
	sp := s.samlProvider(workspace, c, s.oidc.now())
	doc, err := sp.BuildAuthRequestDocumentNoSig()
	if err != nil {
		return "", "", err
	}
	id := doc.Root().SelectAttrValue("ID", "")
	if id == "" {
		return "", "", errors.New("tenants: an AuthnRequest without an ID")
	}
	u, err := sp.BuildAuthURLRedirect(relayState, doc)
	return u, id, err
}

// samlVerify checks the provider's response to the request with this ID: signed by one of c's certificates, the
// assertion itself signed (a signature on the response alone isn't enough); issued by the provider; a success, in
// response to this request, addressed to this workspace (Destination, Recipient) and meant for it (Audience); current
// (NotBefore, NotOnOrAfter, a minute's leeway); one assertion, unencrypted; and naming someone with an address. It
// answers what that proves.
func (s *Service) samlVerify(workspace uuid.UUID, c samlConfig, requestID, encoded string) (samlProof, error) {
	if len(encoded) > samlResponseMax {
		return samlProof{}, fail("assertion", "The provider's response is too large.")
	}
	now := s.oidc.now()
	sp := s.samlProvider(workspace, c, now)
	resp, err := sp.ValidateEncodedResponse(encoded)
	if err != nil {
		return samlProof{}, samlFailure(err)
	}
	if resp.InResponseTo != requestID {
		return samlProof{}, fail("assertion", "The response doesn't answer this sign-in's request: sign-ins the "+
			"provider starts on its own aren't taken.")
	}
	if resp.Destination == "" {
		return samlProof{}, fail("assertion", "The response doesn't say where it's for (Destination).")
	}
	if len(resp.Assertions) != 1 || len(resp.EncryptedAssertions) != 0 {
		return samlProof{}, fail("assertion", "The response must hold exactly one assertion, unencrypted.")
	}
	a := resp.Assertions[0]
	if !assertionSigned(encoded, a.ID) {
		return samlProof{}, fail("assertion", "The assertion isn't signed itself: set the provider to sign "+
			"assertions, not only the response.")
	}
	sub := a.Subject
	confirm := sub.SubjectConfirmation.SubjectConfirmationData // gosaml2 has checked both are there
	switch {
	case confirm.InResponseTo != requestID:
		return samlProof{}, fail("assertion", "The assertion doesn't answer this sign-in's request.")
	case a.Conditions == nil || !audienceIs(a.Conditions.AudienceRestrictions, sp.AudienceURI):
		return samlProof{}, fail("assertion", "The assertion isn't for this workspace: set the provider's audience "+
			"(its SP entity ID) to "+sp.AudienceURI+".")
	case !current(a.Conditions.NotBefore, a.Conditions.NotOnOrAfter, now):
		return samlProof{}, fail("assertion", "The assertion isn't current: is the provider's clock right?")
	case a.IssueInstant.IsZero() || a.IssueInstant.After(now.Add(tokenLeeway)) ||
		a.IssueInstant.Before(now.Add(-tokenRecent)):
		return samlProof{}, fail("assertion", "The assertion wasn't issued just now: is the provider's clock right?")
	case a.ID == "" || len(a.ID) > 256:
		return samlProof{}, fail("assertion", "The assertion has no ID.")
	case sub.NameID == nil || strings.TrimSpace(sub.NameID.Value) == "" || len(sub.NameID.Value) > 255:
		return samlProof{}, fail("assertion", "The assertion names no subject (NameID).")
	}
	email := assertionEmail(a)
	if email == "" {
		return samlProof{}, fail("email", "The assertion carries no address: send it as the email attribute, or "+
			"as the NameID in the emailAddress format.")
	}
	expires := now.Add(tokenRecent)
	for _, at := range []string{confirm.NotOnOrAfter, a.Conditions.NotOnOrAfter} {
		if t, err := time.Parse(time.RFC3339, at); err == nil && t.Before(expires) {
			expires = t
		}
	}
	return samlProof{issuer: c.entityID, subject: strings.TrimSpace(sub.NameID.Value), email: email,
		assertionID: a.ID, expires: expires.Add(tokenLeeway)}, nil
}

// samlFailure says why gosaml2 refused a response, in words an owner testing it can act on: never what the response
// said, which anyone can write.
func samlFailure(err error) error {
	if invalid, ok := errors.AsType[saml2.ErrInvalidValue](err); ok {
		switch invalid.Key {
		case saml2.DestinationAttr:
			return fail("assertion", "The response is addressed elsewhere (Destination): set the provider's ACS URL "+
				"to "+invalid.Expected+".")
		case saml2.RecipientAttr:
			return fail("assertion", "The assertion is for another recipient: set the provider's ACS URL to "+
				invalid.Expected+".")
		case saml2.IssuerTag:
			return fail("assertion", "The response was issued by another provider: check the entity ID.")
		case saml2.StatusCodeTag:
			return fail("provider", "The provider refused the sign-in.")
		case saml2.NotOnOrAfterAttr:
			return fail("assertion", "The assertion has expired: is the server's clock right?")
		case saml2.SubjectConfirmationTag:
			return fail("assertion", "The assertion isn't a bearer assertion.")
		}
		return fail("assertion", "The response isn't one Harbinger takes ("+invalid.Key+").")
	}
	if missing, ok := errors.AsType[saml2.ErrMissingElement](err); ok {
		return fail("assertion", "The response lacks its "+missing.Tag+".")
	}
	if errors.Is(err, dsig.ErrMissingSignature) {
		return fail("assertion", "The response isn't signed.")
	}
	if _, ok := errors.AsType[base64.CorruptInputError](err); ok {
		return fail("assertion", "The response isn't base64.")
	}
	return fail("assertion", "The response's signature doesn't verify against the provider's certificate, or it "+
		"isn't a SAML response.")
}

// assertionSigned reports whether the response's assertion, the one with this ID among the Response's own children,
// carries a signature of its own. gosaml2 has verified every signature that's there, so one being there means it's
// the provider's.
func assertionSigned(encoded, id string) bool {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(raw); err != nil || doc.Root() == nil {
		return false
	}
	var found *etree.Element
	for _, el := range doc.Root().ChildElements() {
		if el.Tag == "Assertion" && el.NamespaceURI() == samlNamespace {
			if found != nil {
				return false
			}
			found = el
		}
	}
	if found == nil || found.SelectAttrValue("ID", "") != id {
		return false
	}
	for _, el := range found.ChildElements() {
		if el.Tag == "Signature" && el.NamespaceURI() == dsigNamespace {
			ref := el.FindElement("./SignedInfo/Reference")
			return ref != nil && ref.SelectAttrValue("URI", "") == "#"+id
		}
	}
	return false
}

// audienceIs reports whether the conditions restrict the assertion to audience: at least one restriction, and each
// naming it.
func audienceIs(restrictions []types.AudienceRestriction, audience string) bool {
	if len(restrictions) == 0 {
		return false
	}
	for _, r := range restrictions {
		found := false
		for _, a := range r.Audiences {
			if strings.TrimSpace(a.Value) == audience {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// current reports whether now is within the conditions' window, either end optional, a minute's leeway each side.
func current(notBefore, notOnOrAfter string, now time.Time) bool {
	if notBefore != "" {
		t, err := time.Parse(time.RFC3339, notBefore)
		if err != nil || now.Add(tokenLeeway).Before(t) {
			return false
		}
	}
	if notOnOrAfter != "" {
		t, err := time.Parse(time.RFC3339, notOnOrAfter)
		if err != nil || !now.Before(t.Add(tokenLeeway)) {
			return false
		}
	}
	return true
}

// assertionEmail is the address the assertion names: an email attribute's, or else the NameID's in the emailAddress
// format; "" for none that's an address.
func assertionEmail(a types.Assertion) string {
	if a.AttributeStatement != nil {
		for _, at := range a.AttributeStatement.Attributes {
			for _, name := range emailAttributes {
				if (strings.EqualFold(at.Name, name) || strings.EqualFold(at.FriendlyName, name)) && len(at.Values) > 0 {
					if e := address(at.Values[0].Value); e != "" {
						return e
					}
				}
			}
		}
	}
	if id := a.Subject.NameID; id != nil && id.Format == nameIDEmail {
		return address(id.Value)
	}
	return ""
}

// address is v if it's a bare email address, lowercased; "" otherwise.
func address(v string) string {
	v = strings.TrimSpace(v)
	parsed, err := mail.ParseAddress(v)
	if err != nil || parsed.Address != v || len(v) > 254 {
		return ""
	}
	return strings.ToLower(v)
}
