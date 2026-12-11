package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// apiProbe sends a directory sync test's requests to the API in process, as they'd reach it at its public URL.
type apiProbe struct{ a *platformAPI }

func (p apiProbe) Do(r *http.Request) (*http.Response, error) {
	req := httptest.NewRequestWithContext(r.Context(), r.Method, r.URL.RequestURI(), nil)
	req.Header = r.Header.Clone()
	rec := httptest.NewRecorder()
	p.a.h.ServeHTTP(rec, req)
	return rec.Result(), nil
}

// unreachable is a probe whose every request fails, as a public URL that reaches nothing.
type unreachable struct{}

func (unreachable) Do(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection refused")
}

// elsewhere is a probe answering every request 404, as a public URL that reaches something other than the API.
type elsewhere struct{}

func (elsewhere) Do(*http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusNotFound)
	return rec.Result(), nil
}

type scimTestResult struct {
	Passed bool `json:"passed"`
	Steps  []struct {
		Step       string `json:"step"`
		Status     string `json:"status"`
		HTTPStatus *int   `json:"http_status"`
		Message    string `json:"message"`
		Fix        string `json:"fix"`
	} `json:"steps"`
}

func (r scimTestResult) statuses() string {
	var out []string
	for _, s := range r.Steps {
		out = append(out, s.Step+":"+s.Status)
	}
	return strings.Join(out, " ")
}

type scimActivity struct {
	ID           string  `json:"id"`
	Operation    string  `json:"operation"`
	ResourceType string  `json:"resource_type"`
	Status       int     `json:"status"`
	Outcome      string  `json:"outcome"`
	TokenID      *string `json:"token_id"`
	Test         bool    `json:"test"`
}

func scimActivityOf(t *testing.T, a *platformAPI, token string, w seed.Workspace) []scimActivity {
	t.Helper()
	rec := a.from(newClient(), token, http.MethodGet, "/workspaces/"+w.ID.String()+"/scim-requests?limit=100", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("listing %s's directory sync requests: %d %s", w.Name, rec.Code, rec.Body)
	}
	var list []scimActivity
	decodeJSON(t, rec, &list)
	return list
}

// A workspace's directory sync test calls its own SCIM endpoint, as its provider would, with a credential that only
// reads, and says step by step how it went; its recent activity keeps what each request did and how it ended, never
// what it carried, for its owners and admins alone, the newest 50 from the last 30 days. Another workspace sees none.
func TestDirectorySyncTestAndActivity(t *testing.T) {
	t.Parallel()
	a, _, records := samlSetup(t)
	a.p.tenants.WithSCIMProbe(apiProbe{a})
	domain := "acme-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedAt(t, domain, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Ada":   {{Workspace: acme, Role: auth.RoleAdmin}},
		"Mia":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, ada, mia, bob := ps["Alice"], ps["Ada"], ps["Mia"], ps["Bob"]
	acmeTests := "/workspaces/" + acme.ID.String() + "/scim-tests"
	test := func(token string) scimTestResult {
		t.Helper()
		rec := a.from(newClient(), token, http.MethodPost, acmeTests, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("testing: %d %s", rec.Code, rec.Body)
		}
		var r scimTestResult
		decodeJSON(t, rec, &r)
		return r
	}

	// Without a verified domain, the endpoint answers, but no one could be provisioned.
	r := test(alice.Token)
	if r.Passed || r.statuses() != "service_provider_config:passed schemas:passed users:passed domain:failed" ||
		r.Steps[3].Fix == "" {
		t.Fatalf("testing without a verified domain: %+v", r)
	}
	verifyDomain(t, a, records, alice.Token, acme, domain)
	r = test(ada.Token)
	if !r.Passed || r.statuses() != "service_provider_config:passed schemas:passed users:passed domain:passed" ||
		r.Steps[2].HTTPStatus == nil || *r.Steps[2].HTTPStatus != http.StatusOK {
		t.Fatalf("Ada testing: %+v", r)
	}
	for _, tc := range []struct {
		who, token, method, path string
		want                     int
	}{
		{"Mia testing", mia.Token, http.MethodPost, acmeTests, http.StatusForbidden},
		{"Mia reading the activity", mia.Token, http.MethodGet, "/workspaces/" + acme.ID.String() + "/scim-requests",
			http.StatusForbidden},
		{"Bob testing Acme's", bob.Token, http.MethodPost, acmeTests, http.StatusNotFound},
		{"Bob reading Acme's activity", bob.Token, http.MethodGet, "/workspaces/" + acme.ID.String() +
			"/scim-requests", http.StatusNotFound},
	} {
		if rec := a.from(newClient(), tc.token, tc.method, tc.path, ""); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", tc.who, rec.Code, rec.Body, tc.want)
		}
	}

	// The tests' requests are in the activity, as the test's; Globex has none. Its credential is gone after.
	list := scimActivityOf(t, a, alice.Token, acme)
	if len(list) != 6 || list[0].Operation != "list" || list[0].ResourceType != "User" || !list[0].Test ||
		list[0].TokenID != nil || list[2].Operation != "get" || list[2].ResourceType != "ServiceProviderConfig" ||
		list[1].ResourceType != "Schema" || list[0].Outcome != "succeeded" || !strings.HasPrefix(list[0].ID,
		"scimreq_") {
		t.Fatalf("Acme's activity: %+v", list)
	}
	if got := scimActivityOf(t, a, bob.Token, globex); len(got) != 0 {
		t.Errorf("Globex's activity: %+v", got)
	}
	var left int
	if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), "SELECT count(*) FROM tenants.scim_test_credentials").Scan(&left)
	}); err != nil || left != 0 {
		t.Errorf("test credentials left: %d %v", left, err)
	}

	// A provider's requests are kept with their token: what they did, never what they carried.
	rec := a.from(newClient(), alice.Token, http.MethodPost, "/workspaces/"+acme.ID.String()+"/scim-tokens",
		`{"name":"Provider"}`)
	var tok struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	decodeJSON(t, rec, &tok)
	nora := "nora-" + uuid.NewV7().String()[24:] + "@" + domain
	rec = scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser(nora, nora))
	var made scimResource
	decodeJSON(t, rec, &made)
	scimDo(a, tok.Token, acme, http.MethodPatch, "/Users/"+made.ID, `{"schemas":["urn:ietf:params:scim:api:`+
		`messages:2.0:PatchOp"],"Operations":[{"op":"replace","path":"name.givenName","value":"Nor"}]}`)
	scimDo(a, tok.Token, acme, http.MethodPatch, "/Users/"+made.ID, `{"schemas":["urn:ietf:params:scim:api:`+
		`messages:2.0:PatchOp"],"Operations":[{"op":"replace","path":"active","value":false}]}`)
	scimDo(a, tok.Token, acme, http.MethodPut, "/Users/"+made.ID, scimUser(nora, nora))
	scimDo(a, tok.Token, acme, http.MethodGet, "/Users/"+made.ID, "")
	scimDo(a, tok.Token, acme, http.MethodPost, "/Users", scimUser("x", "x@elsewhere.example"))
	scimDo(a, tok.Token, acme, http.MethodDelete, "/Users/"+made.ID, "")
	scimDo(a, "hbd_not-a-token", acme, http.MethodGet, "/Users", "")
	list = scimActivityOf(t, a, ada.Token, acme)
	var got []string
	for _, r := range list[:7] {
		if r.TokenID == nil || *r.TokenID != tok.ID || r.Test {
			t.Errorf("a provider's request: %+v", r)
		}
		got = append(got, r.Operation+":"+r.ResourceType+":"+r.Outcome)
	}
	if want := "delete:User:succeeded create:User:refused get:User:succeeded replace:User:succeeded " +
		"deactivate:User:succeeded patch:User:succeeded create:User:succeeded"; strings.Join(got, " ") != want {
		t.Errorf("the provider's requests: %s, want %s", strings.Join(got, " "), want)
	}
	body := a.from(newClient(), alice.Token, http.MethodGet, "/workspaces/"+acme.ID.String()+"/scim-requests",
		"").Body.String()
	for _, leak := range []string{nora, "Nor", made.ID, "elsewhere.example"} {
		if strings.Contains(body, leak) {
			t.Errorf("the activity answers %q", leak)
		}
	}

	// Past 30 days, and past 50, they're let go of.
	count := func(where string) int {
		t.Helper()
		var n int
		if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), "SELECT count(*) FROM tenants.scim_requests WHERE "+where).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := database.InTenant(t.Context(), a.db, acme.ID.UUID(), func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO tenants.scim_requests (id, received_at, operation, resource_type,
			status, duration_ms, test) VALUES (uuidv7(INTERVAL '-31 days'), now() - INTERVAL '31 days', 'list',
			'User', 200, 1, true)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	scimDo(a, tok.Token, acme, http.MethodGet, "/Users?count=1", "")
	if old, all := count("received_at < now() - interval '30 days'"), count("true"); old != 0 || all != 14 {
		t.Errorf("after a request: %d older than 30 days, %d in all, want 0 and 14", old, all)
	}
	for range 50 {
		scimDo(a, tok.Token, acme, http.MethodGet, "/Users?count=1", "")
	}
	if list := scimActivityOf(t, a, alice.Token, acme); len(list) != 50 {
		t.Errorf("the activity: %d requests, want 50", len(list))
	}
	if kept := count("true"); kept != 50 {
		t.Errorf("kept: %d, want 50", kept)
	}
	if got := scimActivityOf(t, a, bob.Token, globex); len(got) != 0 {
		t.Errorf("Globex's activity: %+v", got)
	}
}

// writing is apiProbe, trying first to make a user with the test's credential, as a test never does.
type writing struct {
	apiProbe
	status *int
}

func (p writing) Do(r *http.Request) (*http.Response, error) {
	if *p.status == 0 {
		req := httptest.NewRequestWithContext(r.Context(), http.MethodPost, strings.TrimSuffix(r.URL.Path,
			"/ServiceProviderConfig")+"/Users", strings.NewReader(scimUser("x", "x@example.test")))
		req.Header = r.Header.Clone()
		req.Header.Set("Content-Type", "application/scim+json")
		rec := httptest.NewRecorder()
		p.a.h.ServeHTTP(rec, req)
		*p.status = rec.Code
	}
	return p.apiProbe.Do(r)
}

// A directory sync test that can't reach the endpoint, or reaches something else, fails at its first step, saying
// what to fix; its credential only reads; past ten an hour, a workspace's tests are refused.
func TestDirectorySyncTestFailing(t *testing.T) {
	t.Parallel()
	a, _, _ := samlSetup(t)
	acme := workspace("Acme")
	ps := a.seedAt(t, "acme-"+strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "")+".example",
		map[string][]seed.Membership{"Alice": {{Workspace: acme, Role: auth.RoleOwner}}})
	path := "/workspaces/" + acme.ID.String() + "/scim-tests"
	for _, tc := range []struct {
		name  string
		probe tenants.Doer
	}{{"unreachable", unreachable{}}, {"another server", elsewhere{}}} {
		a.p.tenants.WithSCIMProbe(tc.probe)
		rec := a.from(newClient(), ps["Alice"].Token, http.MethodPost, path, "")
		var r scimTestResult
		decodeJSON(t, rec, &r)
		if rec.Code != http.StatusOK || r.Passed || r.statuses() !=
			"service_provider_config:failed schemas:skipped users:skipped domain:skipped" || r.Steps[0].Fix == "" {
			t.Errorf("%s: %d %+v", tc.name, rec.Code, r)
		}
	}
	var wrote int
	a.p.tenants.WithSCIMProbe(writing{apiProbe{a}, &wrote})
	if rec := a.from(newClient(), ps["Alice"].Token, http.MethodPost, path, ""); rec.Code != http.StatusOK ||
		wrote != http.StatusForbidden {
		t.Errorf("writing with a test's credential: %d, want 403", wrote)
	}
	if list := scimActivityOf(t, a, ps["Alice"].Token, acme); len(list) != 4 || list[3].Operation != "create" ||
		list[3].Outcome != "refused" || !list[3].Test {
		t.Errorf("the activity: %+v", list)
	}
	for range 7 {
		a.from(newClient(), ps["Alice"].Token, http.MethodPost, path, "")
	}
	if rec := a.from(newClient(), ps["Alice"].Token, http.MethodPost, path, ""); rec.Code !=
		http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("the 11th test in an hour: %d %s, want 429", rec.Code, rec.Body)
	}
}

// dns is published that can stop answering, as a name server can.
type dns struct {
	mu      sync.Mutex
	records published
	down    bool
}

func (d *dns) LookupTXT(ctx context.Context, name string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down {
		return nil, &net.DNSError{Err: "i/o timeout", Name: name, IsTimeout: true}
	}
	return d.records.LookupTXT(ctx, name)
}

// Checking a verified domain now looks its record up and says what it found: found ends any failing, missing counts
// nothing and says how many other records are there, DNS not answering says so. Owners and admins check; another
// workspace's domain is 404; past ten an hour for a domain, it's refused.
func TestCheckingADomainNow(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	d := &dns{records: published{}}
	a.p.tenants.WithResolver(d)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Ada":   {{Workspace: acme, Role: auth.RoleAdmin}},
		"Mia":   {{Workspace: acme, Role: auth.RoleMember}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	alice, ada, mia, bob := ps["Alice"], ps["Ada"], ps["Mia"], ps["Bob"]
	name := "acme-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
	domains := "/workspaces/" + acme.ID.String() + "/domains"
	rec := a.from(newClient(), alice.Token, http.MethodPost, domains, `{"domain":"`+name+`"}`)
	var dom tenants.Domain
	decodeJSON(t, rec, &dom)
	checks := domains + "/" + dom.ID.String() + "/checks"
	if rec := a.from(newClient(), alice.Token, http.MethodPost, checks, ""); rec.Code !=
		http.StatusUnprocessableEntity {
		t.Errorf("checking a domain not verified: %d %s, want 422", rec.Code, rec.Body)
	}
	d.mu.Lock()
	d.records[dom.Record.Name] = []string{dom.Record.Value}
	d.mu.Unlock()
	if rec := a.from(newClient(), alice.Token, http.MethodPost, domains+"/"+dom.ID.String()+"/verifications",
		""); rec.Code != http.StatusOK {
		t.Fatalf("verifying: %d %s", rec.Code, rec.Body)
	}
	check := func(who person, want string, records int) tenants.DomainCheck {
		t.Helper()
		rec := a.from(newClient(), who.Token, http.MethodPost, checks, "")
		var c tenants.DomainCheck
		if rec.Code != http.StatusOK {
			t.Fatalf("checking: %d %s", rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &c)
		if c.Result != want || c.Records != records || c.Message == "" || c.Domain.ID != dom.ID ||
			c.CheckedAt.IsZero() {
			t.Errorf("checking: %+v, want %s with %d records", c, want, records)
		}
		if strings.Contains(rec.Body.String(), "someone-elses") {
			t.Errorf("checking answers another record's value: %s", rec.Body)
		}
		return c
	}
	if c := check(alice, "found", 1); c.Fix != "" || c.Domain.VerifiedAt == nil {
		t.Errorf("found: %+v", c)
	}
	d.mu.Lock()
	d.records[dom.Record.Name] = []string{"someone-elses"}
	d.mu.Unlock()
	if c := check(ada, "missing", 1); c.Fix == "" || c.Domain.FailingSince != nil || c.Domain.VerifiedAt == nil ||
		!strings.Contains(c.Message, "1 TXT record is") {
		t.Errorf("missing: %+v", c)
	}
	d.mu.Lock()
	delete(d.records, dom.Record.Name)
	d.mu.Unlock()
	if c := check(alice, "missing", 0); !strings.Contains(c.Message, "no TXT record") {
		t.Errorf("none: %+v", c)
	}
	d.mu.Lock()
	d.down = true
	d.mu.Unlock()
	if c := check(alice, "dns_unavailable", 0); c.Fix == "" {
		t.Errorf("DNS down: %+v", c)
	}
	for _, tc := range []struct {
		who  string
		p    person
		want int
	}{{"Mia", mia, http.StatusForbidden}, {"Bob", bob, http.StatusNotFound}} {
		if rec := a.from(newClient(), tc.p.Token, http.MethodPost, checks, ""); rec.Code != tc.want {
			t.Errorf("%s checking: %d %s, want %d", tc.who, rec.Code, rec.Body, tc.want)
		}
	}
	for range 6 {
		a.from(newClient(), alice.Token, http.MethodPost, checks, "")
	}
	rec = a.from(newClient(), alice.Token, http.MethodPost, checks, "")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("the 11th check in an hour: %d %s, want 429", rec.Code, rec.Body)
	}
}
