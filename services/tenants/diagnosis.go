package tenants

import (
	"context"
	"encoding/json/v2"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// A single sign-on test's diagnosis (docs/engineering/single-sign-on.md#test-before-requiring): every check a sign-in
// makes, in the order it makes them, each passed, failed or not reached, with a plain reason and, for the one that
// failed, what to fix. A check counts as passed only once the code has made it: whatever comes after a failure is
// "skipped", never assumed. The words are ours alone: nothing the provider sent, no secret and no part of a token or an
// assertion is ever in them, so the last test can be kept on the connection and shown to its owners and admins.

// The checks, by ID: what the API answers as each check's `check`.
const (
	checkDiscovery   = "discovery"
	checkCertificate = "certificate"
	checkExchange    = "exchange"
	checkSignature   = "signature"
	checkIssuer      = "issuer"
	checkStatus      = "status"
	checkDestination = "destination"
	checkRequest     = "request"
	checkAudience    = "audience"
	checkClock       = "clock"
	checkSubject     = "subject"
	checkEmail       = "email"
	checkReplay      = "replay"
	checkDomain      = "domain"
	checkAccount     = "account"
)

// The statuses a check ends with.
const (
	checkPassed  = "passed"
	checkFailed  = "failed"
	checkSkipped = "skipped"
)

// checksOf are a protocol's checks, in the order a sign-in makes them.
func checksOf(protocol string) []string {
	if protocol == protocolSAML {
		return []string{checkCertificate, checkSignature, checkIssuer, checkStatus, checkDestination, checkRequest,
			checkAudience, checkClock, checkSubject, checkEmail, checkReplay, checkDomain, checkAccount}
	}
	return []string{checkDiscovery, checkExchange, checkSignature, checkIssuer, checkAudience, checkClock,
		checkRequest, checkSubject, checkEmail, checkDomain, checkAccount}
}

// checkText is a check's title, and what it means that it passed, by protocol.
func checkText(protocol, check string) (title, passed string) {
	saml := protocol == protocolSAML
	switch check {
	case checkDiscovery:
		return "Discovery document", "The issuer's discovery document was fetched, names this issuer, and lists https " +
			"endpoints and PKCE."
	case checkCertificate:
		return "Signing certificate", "The certificate you entered is readable and current."
	case checkExchange:
		return "Code exchange", "The provider's token endpoint took the code, the client's credentials and the " +
			"redirect URI, and answered an ID token."
	case checkSignature:
		if saml {
			return "Signature", "The assertion is signed itself, by the certificate you entered."
		}
		return "Signature", "The ID token is signed by one of the provider's published keys."
	case checkIssuer:
		if saml {
			return "Entity ID", "The response and its assertion were issued by the provider's entity ID you entered."
		}
		return "Issuer", "The ID token was issued by the issuer you entered."
	case checkStatus:
		return "Provider's answer", "The provider answered that the sign-in succeeded."
	case checkDestination:
		return "ACS URL", "The response was addressed to this workspace's ACS URL."
	case checkRequest:
		if saml {
			return "This sign-in", "The response answers the request this sign-in sent."
		}
		return "This sign-in", "The ID token carries this sign-in's nonce."
	case checkAudience:
		if saml {
			return "Audience", "The assertion is restricted to this workspace's entity ID."
		}
		return "Audience", "The ID token is for the client ID you entered."
	case checkClock:
		return "Clock", "The provider's clock and Harbinger's agree: the token was issued just now and hasn't expired."
	case checkSubject:
		if saml {
			return "Subject", "The assertion names who signed in (its NameID)."
		}
		return "Subject", "The ID token names who signed in (its sub claim)."
	case checkEmail:
		if saml {
			return "Address", "The assertion carries an email address."
		}
		return "Address", "The ID token carries an email address the provider has verified."
	case checkReplay:
		return "Used once", "The assertion hadn't been used before."
	case checkDomain:
		return "Verified domain", "The address is at one of the workspace's verified domains."
	case checkAccount:
		return "Your account", "The address is yours: the provider signed you in."
	}
	return check, ""
}

// notReached is what a check that wasn't made says.
const notReached = "Not checked: an earlier step failed."

// diagnosis collects the checks a sign-in has passed, in order. Its methods do nothing on nil: a sign-in that isn't a
// test keeps none.
type diagnosis struct{ passed []string }

func (d *diagnosis) pass(checks ...string) {
	if d != nil {
		d.passed = append(d.passed, checks...)
	}
}

// list is the checks passed, in order: none for nil.
func (d *diagnosis) list() []string {
	if d == nil {
		return nil
	}
	return d.passed
}

// ssoError is a check of the sign-in failing, in words an owner testing it can act on: what failed, why, and what to
// fix, never what the provider sent.
type ssoError struct{ check, message, fix string }

func (f *ssoError) Error() string { return "sso " + f.check + ": " + f.message }

func (f *ssoError) wire() *tenantsclient.SSOFailure {
	return &tenantsclient.SSOFailure{Step: f.check, Message: f.message, Fix: f.fix}
}

// failFix is a check failing, with why and what to fix.
func failFix(check, message, fix string) error {
	return &ssoError{check: check, message: message, fix: fix}
}

// SSOCheck is one check of a single sign-on test.
type SSOCheck struct {
	Check   string `json:"check" enum:"discovery,certificate,exchange,signature,issuer,status,destination,request,audience,clock,subject,email,replay,domain,account" doc:"Which check: OpenID Connect's discovery, exchange, signature, issuer, audience, clock, request, subject, email, domain and account; SAML's certificate, signature, issuer, status, destination, request, audience, clock, subject, email, replay, domain and account; in that order." example:"audience"`
	Title   string `json:"title" doc:"The check, in a few words." example:"Audience"`
	Status  string `json:"status" enum:"passed,failed,skipped" doc:"passed; failed; or skipped, not made because an earlier check failed." example:"failed"`
	Message string `json:"message" doc:"What it found, in plain words: never what the provider sent." example:"The assertion is restricted to another audience."`
	Fix     string `json:"fix" doc:"What to change, for the check that failed; empty otherwise." example:"Set the provider's audience (its SP entity ID) to https://app.useharbinger.com/sso/saml/workspace_01kc54x3swfmn9p7jcbnq7z2mw."`
}

// SSOTestResult is a connection's last test, step by step.
type SSOTestResult struct {
	At      time.Time     `json:"at" doc:"When it ran, in UTC." example:"2026-12-08T09:30:00Z"`
	By      typeid.UserID `json:"by" doc:"The owner who ran it, by user ID."`
	Passed  bool          `json:"passed" doc:"Whether every check passed: the settings it tested are tested." example:"false"`
	Pending bool          `json:"pending" doc:"Whether it tested settings waiting for a test (pending), rather than those in use." example:"false"`
	Checks  []SSOCheck    `json:"checks" nullable:"false" doc:"Every check, in the order a sign-in makes them."`
}

// lastTest is a test as it's kept on the connection (last_test): the checks by ID, the words of the one that failed.
type lastTest struct {
	At       time.Time    `json:"at"`
	By       uuid.UUID    `json:"by"`
	Protocol string       `json:"protocol"`
	Pending  bool         `json:"pending"`
	Passed   bool         `json:"passed"`
	Checks   []keptResult `json:"checks"`
}

type keptResult struct {
	Check   string `json:"check"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Fix     string `json:"fix,omitempty"`
}

// diagnose is a test's every check: those passed, the one that failed (failure nil when none did), and the rest
// skipped. Once none failed, every check passed.
func diagnose(protocol string, passed []string, failure *ssoError) []keptResult {
	out := make([]keptResult, 0, len(checksOf(protocol)))
	for _, c := range checksOf(protocol) {
		switch {
		case failure != nil && failure.check == c:
			out = append(out, keptResult{Check: c, Status: checkFailed, Message: failure.message, Fix: failure.fix})
		case failure == nil || slices.Contains(passed, c):
			out = append(out, keptResult{Check: c, Status: checkPassed})
		default:
			out = append(out, keptResult{Check: c, Status: checkSkipped})
		}
	}
	return out
}

// shownTest is a kept test as the API answers it, or nil for none (or one it can't read).
func shownTest(raw []byte) *SSOTestResult {
	if len(raw) == 0 {
		return nil
	}
	var t lastTest
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil
	}
	out := &SSOTestResult{At: t.At.UTC(), By: typeid.UserID(t.By), Passed: t.Passed, Pending: t.Pending,
		Checks: make([]SSOCheck, 0, len(t.Checks))}
	for _, c := range t.Checks {
		title, passed := checkText(t.Protocol, c.Check)
		shown := SSOCheck{Check: c.Check, Title: title, Status: c.Status, Message: c.Message, Fix: c.Fix}
		switch c.Status {
		case checkPassed:
			shown.Message = passed
		case checkSkipped:
			shown.Message = notReached
		}
		out.Checks = append(out.Checks, shown)
	}
	return out
}

// keptTest is a test as last_test keeps it.
func keptTest(protocol string, pending bool, tester uuid.UUID, passed []string, failure *ssoError) ([]byte, error) {
	return json.Marshal(lastTest{At: time.Now().UTC(), By: tester, Protocol: protocol, Pending: pending,
		Passed: failure == nil, Checks: diagnose(protocol, passed, failure)})
}

// failedTest keeps an owner's test that failed on the settings it tested, while they're still those: version is when
// they were saved (updated_at). A test that can't be kept is logged by the caller, never in the owner's way.
func (s *Service) failedTest(ctx context.Context, workspace uuid.UUID, row store.TenantsSsoConnection,
	version time.Time, tester uuid.UUID, passed []string, failure *ssoError) error {
	c := settings(row, true)
	raw, err := keptTest(c.protocol, row.PendingIssuer != nil, tester, passed, failure)
	if err != nil {
		return err
	}
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		_, err := store.New(tx).SetSSOLastTest(ctx, store.SetSSOLastTestParams{LastTest: raw, ID: row.ID,
			Version: version})
		return err
	})
}

// testFailure is a failure the wire carries, as a check failing: its step a check's ID, or account's when it's
// anything else.
func testFailure(f *tenantsclient.SSOFailure) *ssoError {
	if f == nil {
		return nil
	}
	check := f.Step
	if !slices.Contains(checksOf(protocolSAML), check) && !slices.Contains(checksOf(protocolOIDC), check) {
		check = checkAccount
	}
	return &ssoError{check: check, message: f.Message, fix: f.Fix}
}
