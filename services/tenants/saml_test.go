package tenants

import (
	"crypto/x509"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/beevik/etree"

	"github.com/flagon-io/harbinger/services/tenants/samltest"
)

// The service provider's checks over a provider's response, as SAML 2.0's core and profiles specify them (the
// assertion signed by the provider's certificate, issued by it, in response to this request, addressed and restricted
// to this workspace, current, one, unencrypted) and against the attacks published on SAML implementations: signature
// wrapping, comment injection, a response-only signature, another key, another workspace's assertion. No suite of the
// standard's own runs in CI, so these are its vectors, built and signed here as a provider builds and signs them.
func TestSAMLResponses(t *testing.T) {
	t.Parallel()
	s := &Service{oidc: newOIDC(nil)}
	s.WithSAMLURL("https://app.test/sso/saml")
	idp := samltest.New(t, "https://idp.test/"+uuid.NewV7().String())
	cfg := samlConfig{entityID: idp.EntityID, ssoURL: idp.SSOURL, certs: []*x509.Certificate{idp.Cert}}
	acme, globex := uuid.NewV7(), uuid.NewV7()

	start := func(workspace uuid.UUID) samltest.Request {
		t.Helper()
		u, id, err := s.samlRedirect(workspace, cfg, "the-state")
		if err != nil {
			t.Fatal(err)
		}
		r := idp.Read(u)
		if r.ID != id || r.RelayState != "the-state" || r.ACS != s.samlEntityID(workspace) ||
			r.Issuer != s.samlEntityID(workspace) {
			t.Fatalf("AuthnRequest %+v, want ID %s and the workspace's ACS and entity ID", r, id)
		}
		return r
	}

	// The provider's answer, signed, signs in the person it names.
	r := start(acme)
	proof, err := s.samlVerify(acme, cfg, r.ID, idp.Encode(idp.Answer(r, "mia-sub", "Mia@Acme.example")))
	if err != nil {
		t.Fatalf("a valid response: %v", err)
	}
	if proof.email != "mia@acme.example" || proof.subject != "mia-sub" || proof.issuer != idp.EntityID ||
		proof.assertionID == "" || !proof.expires.After(time.Now()) {
		t.Fatalf("proof: %+v", proof)
	}
	// The response signed as well as the assertion; the address as an emailAddress NameID alone.
	res := idp.Answer(r, "mia@acme.example", "")
	res.NameIDFormat, res.SignResponse = samltest.EmailFormat, true
	if proof, err := s.samlVerify(acme, cfg, r.ID, idp.Encode(res)); err != nil || proof.email != "mia@acme.example" {
		t.Fatalf("a response signed throughout, its NameID the address: %+v %v", proof, err)
	}

	other, otherCert := samltest.KeyPair(t)
	expiredKey, expiredCert := samltest.KeyPairFor(t, time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	for _, tc := range []struct {
		name   string
		change func(res *samltest.Response, r samltest.Request)
		want   string // a step, or "" for any
	}{
		{"unsigned", func(res *samltest.Response, _ samltest.Request) { res.SignAssertion = false }, "sso assertion:"},
		{"signed on the response alone", func(res *samltest.Response, _ samltest.Request) {
			res.SignAssertion, res.SignResponse = false, true
		}, "sso assertion:"},
		{"signed by another key, its certificate carried", func(res *samltest.Response, _ samltest.Request) {
			res.Key, res.Cert = other, otherCert
		}, "sso assertion:"},
		{"signed by another key, the provider's certificate carried", func(res *samltest.Response, _ samltest.Request) {
			res.Key = other
		}, "sso assertion:"},
		{"signed by an expired certificate", func(res *samltest.Response, _ samltest.Request) {
			res.Key, res.Cert = expiredKey, expiredCert
		}, "sso assertion:"},
		{"issued by another provider", func(res *samltest.Response, _ samltest.Request) {
			res.Issuer = "https://elsewhere.example"
		}, "sso assertion:"},
		{"the assertion issued by another provider", func(res *samltest.Response, _ samltest.Request) {
			res.AssertionIssuer = "https://elsewhere.example"
		}, "sso assertion:"},
		{"addressed to another workspace", func(res *samltest.Response, _ samltest.Request) {
			res.Destination = s.samlEntityID(globex)
		}, "sso assertion:"},
		{"addressed to no one", func(res *samltest.Response, _ samltest.Request) { res.Destination = "" },
			"sso assertion:"},
		{"for another recipient", func(res *samltest.Response, _ samltest.Request) {
			res.Recipient = s.samlEntityID(globex)
		}, "sso assertion:"},
		{"for another audience", func(res *samltest.Response, _ samltest.Request) {
			res.Audiences = []string{s.samlEntityID(globex)}
		}, "sso assertion:"},
		{"for no audience", func(res *samltest.Response, _ samltest.Request) { res.Audiences = nil }, "sso assertion:"},
		{"answering another request", func(res *samltest.Response, _ samltest.Request) {
			res.InResponseTo = "_another"
		}, "sso assertion:"},
		{"answering no request (the provider's own start)", func(res *samltest.Response, _ samltest.Request) {
			res.InResponseTo, res.SubjectInResponseTo = "", ""
		}, "sso assertion:"},
		{"its subject answering another request", func(res *samltest.Response, _ samltest.Request) {
			res.SubjectInResponseTo = "_another"
		}, "sso assertion:"},
		{"expired", func(res *samltest.Response, _ samltest.Request) {
			res.IssueInstant = time.Now().Add(-time.Hour)
			res.NotBefore, res.NotOnOrAfter = time.Now().Add(-time.Hour), time.Now().Add(-10*time.Minute)
		}, "sso assertion:"},
		{"not yet valid", func(res *samltest.Response, _ samltest.Request) {
			res.NotBefore = time.Now().Add(10 * time.Minute)
		}, "sso assertion:"},
		{"issued long ago", func(res *samltest.Response, _ samltest.Request) {
			res.IssueInstant = time.Now().Add(-time.Hour)
		}, "sso assertion:"},
		{"a refusal", func(res *samltest.Response, _ samltest.Request) { res.Status = samltest.StatusRequester },
			"sso provider:"},
		{"no address", func(res *samltest.Response, _ samltest.Request) { res.Email = "" }, "sso email:"},
		{"an address that isn't one", func(res *samltest.Response, _ samltest.Request) {
			res.Email = "Mia <mia@acme.example>"
		}, "sso email:"},
		{"no subject", func(res *samltest.Response, _ samltest.Request) { res.NameID = "" }, ""},
		{"changed after signing", func(res *samltest.Response, _ samltest.Request) {
			res.Tamper = func(doc *etree.Document) {
				doc.FindElement("//AttributeValue").SetText("alice@acme.example")
			}
		}, "sso assertion:"},
		{"two assertions", func(res *samltest.Response, _ samltest.Request) {
			res.Tamper = func(doc *etree.Document) {
				forged := doc.FindElement("//Assertion").Copy()
				forged.RemoveChild(forged.SelectElement("Signature"))
				forged.FindElement("//AttributeValue").SetText("alice@acme.example")
				forged.CreateAttr("ID", "_forged")
				doc.Root().AddChild(forged)
			}
		}, "sso assertion:"},
		{"an encrypted assertion beside it", func(res *samltest.Response, _ samltest.Request) {
			res.Tamper = func(doc *etree.Document) {
				doc.Root().CreateElement("saml:EncryptedAssertion")
			}
		}, ""},
		// Signature wrapping: the signed assertion kept somewhere its signature still verifies, a forged one where the
		// service provider reads.
		{"wrapped: a forged assertion first, the signed one after it", func(res *samltest.Response, _ samltest.Request) {
			res.Tamper = func(doc *etree.Document) {
				signed := doc.FindElement("//Assertion")
				forged := signed.Copy()
				forged.RemoveChild(forged.SelectElement("Signature"))
				forged.FindElement("//AttributeValue").SetText("alice@acme.example")
				forged.CreateAttr("ID", "_forged")
				doc.Root().InsertChildAt(signed.Index(), forged)
			}
		}, "sso assertion:"},
		{"wrapped: the signed assertion inside a forged one with its ID", func(res *samltest.Response, _ samltest.Request) {
			res.Tamper = func(doc *etree.Document) {
				signed := doc.FindElement("//Assertion")
				forged := signed.Copy()
				forged.FindElement("//AttributeValue").SetText("alice@acme.example")
				sig := forged.SelectElement("Signature")
				doc.Root().RemoveChild(signed)
				sig.AddChild(signed) // the original, as the signature's child
				doc.Root().AddChild(forged)
			}
		}, "sso assertion:"},
		{"wrapped: the signed assertion in Extensions, a forged one with its ID", func(res *samltest.Response, _ samltest.Request) {
			res.Tamper = func(doc *etree.Document) {
				signed := doc.FindElement("//Assertion")
				forged := signed.Copy()
				forged.RemoveChild(forged.SelectElement("Signature"))
				forged.FindElement("//AttributeValue").SetText("alice@acme.example")
				doc.Root().RemoveChild(signed)
				doc.Root().InsertChildAt(1, etree.NewElement("samlp:Extensions"))
				doc.Root().SelectElement("Extensions").AddChild(signed)
				doc.Root().AddChild(forged)
			}
		}, "sso assertion:"},
		{"wrapped: the signed response's assertion swapped", func(res *samltest.Response, _ samltest.Request) {
			res.SignAssertion, res.SignResponse = false, true
			res.Tamper = func(doc *etree.Document) {
				doc.FindElement("//AttributeValue").SetText("alice@acme.example")
			}
		}, "sso assertion:"},
	} {
		r := start(acme)
		res := idp.Answer(r, "mia-sub", "mia@acme.example")
		tc.change(res, r)
		proof, err := s.samlVerify(acme, cfg, r.ID, idp.Encode(res))
		var f *ssoError
		if err == nil || !errors.As(err, &f) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %+v %v, want refused %s", tc.name, proof, err, tc.want)
		}
	}

	// Comment injection: a comment in the signed address, which canonicalization leaves out of what's signed, must not
	// cut the address short to someone else's.
	r = start(acme)
	res = idp.Answer(r, "mia-sub", "alice@acme.example.evil.example")
	res.Tamper = func(doc *etree.Document) {
		v := doc.FindElement("//AttributeValue")
		v.SetText("alice@acme.example")
		v.CreateComment("")
		v.CreateText(".evil.example")
	}
	if proof, err := s.samlVerify(acme, cfg, r.ID, idp.Encode(res)); err == nil && proof.email != "alice@acme.example.evil.example" {
		t.Errorf("comment injection: read as %q", proof.email)
	}
	r = start(acme)
	res = idp.Answer(r, "alice-sub", "")
	res.NameID, res.NameIDFormat = "alice@acme.example.evil.example", samltest.EmailFormat
	res.Tamper = func(doc *etree.Document) {
		v := doc.FindElement("//NameID")
		v.SetText("alice@acme.example")
		v.CreateComment("")
		v.CreateText(".evil.example")
	}
	if proof, err := s.samlVerify(acme, cfg, r.ID, idp.Encode(res)); err == nil && proof.email != "alice@acme.example.evil.example" {
		t.Errorf("comment injection in the NameID: read as %q", proof.email)
	}

	// One workspace's assertion isn't another's, even with the same provider and certificate.
	r = start(acme)
	if _, err := s.samlVerify(globex, cfg, r.ID, idp.Encode(idp.Answer(r, "mia-sub", "mia@acme.example"))); err == nil {
		t.Error("Acme's assertion signed into Globex")
	}

	// Not a response at all.
	for _, encoded := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("<x/>")),
		strings.Repeat("A", samlResponseMax+4)} {
		if _, err := s.samlVerify(acme, cfg, r.ID, encoded); err == nil {
			t.Errorf("%.20q: taken", encoded)
		}
	}
}

// The certificates an owner enters: PEM or bare base64, at most three, never a key.
func TestSAMLCertificates(t *testing.T) {
	t.Parallel()
	_, a := samltest.KeyPair(t)
	_, b := samltest.KeyPair(t)
	bare := base64.StdEncoding.EncodeToString(a.Raw)
	for _, tc := range []struct {
		name, raw string
		want      int
	}{
		{"one in PEM", samltest.PEM(a), 1},
		{"two in PEM, rolling over", samltest.PEM(a) + "\n" + samltest.PEM(b), 2},
		{"bare base64, wrapped", bare[:64] + "\n" + bare[64:], 1},
		{"four", strings.Repeat(samltest.PEM(a), 4), 0},
		{"a key", "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n", 0},
		{"PEM and then something else", samltest.PEM(a) + "trailing", 0},
		{"nothing", "", 0},
		{"not a certificate", base64.StdEncoding.EncodeToString([]byte("hello")), 0},
	} {
		certs, problem := parseCertificates(tc.raw)
		if len(certs) != tc.want || (tc.want == 0) != (problem != "") {
			t.Errorf("%s: %d certificates, %q; want %d", tc.name, len(certs), problem, tc.want)
		}
	}
}
