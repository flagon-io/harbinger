// Package samltest is a SAML 2.0 identity provider for tests: it reads the AuthnRequest a sign-in redirects to it and
// answers a Response signed as a provider signs one (exclusive canonicalization, RSA-SHA256, the assertion signed and,
// optionally, the response too), with each field there to change, and the document there to tamper with after signing,
// for the attacks the service provider's checks must refuse.
package samltest

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"io"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
)

// The namespaces and values a response uses.
const (
	ProtocolNS      = "urn:oasis:names:tc:SAML:2.0:protocol"
	AssertionNS     = "urn:oasis:names:tc:SAML:2.0:assertion"
	EmailFormat     = "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress"
	PersistentID    = "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent"
	StatusSuccess   = "urn:oasis:names:tc:SAML:2.0:status:Success"
	StatusRequester = "urn:oasis:names:tc:SAML:2.0:status:Requester"
	bearer          = "urn:oasis:names:tc:SAML:2.0:cm:bearer"
	emailClaim      = "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress"
)

// IDP is an identity provider: its entity ID, its single sign-on URL, and the key and certificate it signs with.
type IDP struct {
	t        testing.TB
	EntityID string
	SSOURL   string
	Key      *rsa.PrivateKey
	Cert     *x509.Certificate
}

// New is a provider with a key and a self-signed certificate of its own, current for a year.
func New(tb testing.TB, entityID string) *IDP {
	tb.Helper()
	key, cert := KeyPair(tb)
	return &IDP{t: tb, EntityID: entityID, SSOURL: entityID + "/sso", Key: key, Cert: cert}
}

// KeyPair is an RSA key and a self-signed certificate for it, current from an hour ago for a year.
func KeyPair(tb testing.TB) (*rsa.PrivateKey, *x509.Certificate) {
	tb.Helper()
	return KeyPairFor(tb, time.Now().Add(-time.Hour), time.Now().Add(365*24*time.Hour))
}

// KeyPairFor is an RSA key and a self-signed certificate for it, current from notBefore to notAfter.
func KeyPairFor(tb testing.TB, notBefore, notAfter time.Time) (*rsa.PrivateKey, *x509.Certificate) {
	tb.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		tb.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		tb.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Test identity provider"},
		NotBefore: notBefore, NotAfter: notAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		tb.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		tb.Fatal(err)
	}
	return key, cert
}

// PEM is a certificate in PEM, as a provider's settings page gives it.
func PEM(cert *x509.Certificate) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
}

// CertificatePEM is the provider's certificate in PEM.
func (i *IDP) CertificatePEM() string { return PEM(i.Cert) }

// Request is an AuthnRequest as the provider received it, by the HTTP-Redirect binding.
type Request struct {
	ID, Issuer, ACS, RelayState string
}

// Read reads the AuthnRequest a sign-in sent the browser to the provider with: redirectURL must be at its single
// sign-on URL.
func (i *IDP) Read(redirectURL string) Request {
	i.t.Helper()
	u, err := url.Parse(redirectURL)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != i.SSOURL {
		i.t.Fatalf("redirect %q isn't to the provider's single sign-on URL", redirectURL)
	}
	q := u.Query()
	if q.Get("SAMLRequest") == "" || q.Get("RelayState") == "" || q.Get("Signature") != "" {
		i.t.Fatalf("redirect %q: missing or unexpected parameters", redirectURL)
	}
	deflated, err := base64.StdEncoding.DecodeString(q.Get("SAMLRequest"))
	if err != nil {
		i.t.Fatalf("SAMLRequest isn't base64: %v", err)
	}
	raw, err := io.ReadAll(flate.NewReader(bytes.NewReader(deflated)))
	if err != nil {
		i.t.Fatalf("SAMLRequest isn't deflated: %v", err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(raw); err != nil || doc.Root() == nil || doc.Root().Tag != "AuthnRequest" {
		i.t.Fatalf("SAMLRequest isn't an AuthnRequest: %s", raw)
	}
	root := doc.Root()
	r := Request{ID: root.SelectAttrValue("ID", ""), ACS: root.SelectAttrValue("AssertionConsumerServiceURL", ""),
		RelayState: q.Get("RelayState")}
	if iss := root.SelectElement("Issuer"); iss != nil {
		r.Issuer = iss.Text()
	}
	if r.ID == "" || r.ACS == "" || r.Issuer == "" || root.SelectAttrValue("Destination", "") != i.SSOURL {
		i.t.Fatalf("AuthnRequest lacks its ID, its ACS, its issuer or its destination: %s", raw)
	}
	return r
}

// Response is what the provider answers, every field there to change before it's built.
type Response struct {
	Issuer, Destination, InResponseTo, Status string
	// AssertionIssuer is the assertion's own Issuer, the response's when "".
	AssertionIssuer                       string
	AssertionID                           string
	SubjectInResponseTo, Recipient        string
	Audiences                             []string
	NameID, NameIDFormat, Email           string
	IssueInstant, NotBefore, NotOnOrAfter time.Time
	// SignAssertion and SignResponse say what's signed; Key and Cert what with (the provider's when nil).
	SignAssertion, SignResponse bool
	Key                         *rsa.PrivateKey
	Cert                        *x509.Certificate
	// Tamper, when set, changes the document after it's signed.
	Tamper func(doc *etree.Document)
}

// Answer is the response to r, from a person with this NameID and address, as the provider would send it: success,
// for r's ACS and issuer, current, its assertion signed.
func (i *IDP) Answer(r Request, nameID, email string) *Response {
	now := time.Now().UTC()
	return &Response{Issuer: i.EntityID, Destination: r.ACS, InResponseTo: r.ID, Status: StatusSuccess,
		AssertionID: newID(), SubjectInResponseTo: r.ID, Recipient: r.ACS, Audiences: []string{r.Issuer},
		NameID: nameID, NameIDFormat: PersistentID, Email: email, IssueInstant: now,
		NotBefore: now.Add(-30 * time.Second), NotOnOrAfter: now.Add(5 * time.Minute), SignAssertion: true}
}

// Encode is the response built, signed and tampered with as it says, in base64: the SAMLResponse form field.
func (i *IDP) Encode(res *Response) string {
	i.t.Helper()
	doc := i.Build(res)
	raw, err := doc.WriteToBytes()
	if err != nil {
		i.t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// Build is the response's document, built, signed and tampered with as it says.
func (i *IDP) Build(res *Response) *etree.Document {
	i.t.Helper()
	key, cert := res.Key, res.Cert
	if key == nil {
		key = i.Key
	}
	if cert == nil {
		cert = i.Cert
	}
	signer, err := dsig.NewSigningContext(key, [][]byte{cert.Raw})
	if err != nil {
		i.t.Fatal(err)
	}
	signer.Canonicalizer = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	if err := signer.SetSignatureMethod(dsig.RSASHA256SignatureMethod); err != nil {
		i.t.Fatal(err)
	}
	instant := res.IssueInstant.UTC().Format(time.RFC3339)

	resp := etree.NewElement("samlp:Response")
	resp.CreateAttr("xmlns:samlp", ProtocolNS)
	resp.CreateAttr("xmlns:saml", AssertionNS)
	resp.CreateAttr("ID", newID())
	resp.CreateAttr("Version", "2.0")
	resp.CreateAttr("IssueInstant", instant)
	if res.Destination != "" {
		resp.CreateAttr("Destination", res.Destination)
	}
	if res.InResponseTo != "" {
		resp.CreateAttr("InResponseTo", res.InResponseTo)
	}
	resp.CreateElement("saml:Issuer").SetText(res.Issuer)
	resp.CreateElement("samlp:Status").CreateElement("samlp:StatusCode").CreateAttr("Value", res.Status)

	a := i.assertion(res, instant)
	if res.SignAssertion {
		a = sign(i.t, signer, a)
	}
	resp.AddChild(a)
	if res.SignResponse {
		resp = sign(i.t, signer, resp)
	}
	doc := etree.NewDocument()
	doc.SetRoot(resp)
	if res.Tamper != nil {
		res.Tamper(doc)
	}
	return doc
}

func (i *IDP) assertion(res *Response, instant string) *etree.Element {
	a := etree.NewElement("saml:Assertion")
	a.CreateAttr("xmlns:saml", AssertionNS)
	a.CreateAttr("ID", res.AssertionID)
	a.CreateAttr("Version", "2.0")
	a.CreateAttr("IssueInstant", instant)
	issuer := res.AssertionIssuer
	if issuer == "" {
		issuer = res.Issuer
	}
	a.CreateElement("saml:Issuer").SetText(issuer)
	sub := a.CreateElement("saml:Subject")
	nameID := sub.CreateElement("saml:NameID")
	nameID.CreateAttr("Format", res.NameIDFormat)
	nameID.SetText(res.NameID)
	confirm := sub.CreateElement("saml:SubjectConfirmation")
	confirm.CreateAttr("Method", bearer)
	data := confirm.CreateElement("saml:SubjectConfirmationData")
	if res.SubjectInResponseTo != "" {
		data.CreateAttr("InResponseTo", res.SubjectInResponseTo)
	}
	data.CreateAttr("NotOnOrAfter", res.NotOnOrAfter.UTC().Format(time.RFC3339))
	data.CreateAttr("Recipient", res.Recipient)
	cond := a.CreateElement("saml:Conditions")
	cond.CreateAttr("NotBefore", res.NotBefore.UTC().Format(time.RFC3339))
	cond.CreateAttr("NotOnOrAfter", res.NotOnOrAfter.UTC().Format(time.RFC3339))
	if len(res.Audiences) > 0 {
		r := cond.CreateElement("saml:AudienceRestriction")
		for _, aud := range res.Audiences {
			r.CreateElement("saml:Audience").SetText(aud)
		}
	}
	authn := a.CreateElement("saml:AuthnStatement")
	authn.CreateAttr("AuthnInstant", instant)
	authn.CreateAttr("SessionIndex", newID())
	authn.CreateElement("saml:AuthnContext").CreateElement("saml:AuthnContextClassRef").
		SetText("urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport")
	if res.Email != "" {
		attr := a.CreateElement("saml:AttributeStatement").CreateElement("saml:Attribute")
		attr.CreateAttr("Name", emailClaim)
		attr.CreateAttr("NameFormat", "urn:oasis:names:tc:SAML:2.0:attrname-format:uri")
		attr.CreateElement("saml:AttributeValue").SetText(res.Email)
	}
	return a
}

// sign signs el enveloped, its Signature placed after its Issuer, where the schema puts it.
func sign(tb testing.TB, signer *dsig.SigningContext, el *etree.Element) *etree.Element {
	tb.Helper()
	sig, err := signer.ConstructSignature(el, true)
	if err != nil {
		tb.Fatal(err)
	}
	signed := el.Copy()
	signed.InsertChildAt(1, sig)
	return signed
}

func newID() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return "_" + strings.ToLower(base64.RawURLEncoding.EncodeToString(b))
}
