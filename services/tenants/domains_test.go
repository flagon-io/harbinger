package tenants_test

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/services/tenants"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// dns stands in for DNS: the TXT records published at each name, and a name whose server doesn't answer.
type dns struct {
	mu      sync.Mutex
	records map[string][]string
	down    map[string]bool
}

func newDNS() *dns { return &dns{records: map[string][]string{}, down: map[string]bool{}} }

func (d *dns) LookupTXT(_ context.Context, name string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down[name] {
		return nil, &net.DNSError{Err: "server misbehaving", Name: name, IsTemporary: true}
	}
	if v, ok := d.records[name]; ok {
		return v, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (d *dns) publish(r tenants.DNSRecord) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.records[r.Name] = append(d.records[r.Name], r.Value)
}

func (d *dns) unpublish(r tenants.DNSRecord) {
	d.mu.Lock()
	defer d.mu.Unlock()
	kept := d.records[r.Name][:0]
	for _, v := range d.records[r.Name] {
		if v != r.Value {
			kept = append(kept, v)
		}
	}
	d.records[r.Name] = kept
}

func (d *dns) setDown(name string, down bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down[name] = down
}

// domainName is a domain no other test run uses: the test database is shared, and a domain is verified only once.
func domainName(prefix string) string {
	return prefix + "-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"
}

func (a *api) addDomain(user uuid.UUID, w tenants.Workspace, domain string) (int, tenants.Domain) {
	a.t.Helper()
	rec := a.do(user, http.MethodPost, "/workspaces/"+w.ID.String()+"/domains", `{"domain":"`+domain+`"}`)
	var d tenants.Domain
	if rec.Code == http.StatusCreated {
		decode(a.t, rec, &d)
		if rec.Header().Get("Location") != "/workspaces/"+w.ID.String()+"/domains/"+d.ID.String() {
			a.t.Errorf("Location: %q", rec.Header().Get("Location"))
		}
	}
	return rec.Code, d
}

func (a *api) verify(user uuid.UUID, w tenants.Workspace, d tenants.Domain) (int, tenants.Domain) {
	a.t.Helper()
	rec := a.do(user, http.MethodPost, "/workspaces/"+w.ID.String()+"/domains/"+d.ID.String()+"/verifications", "")
	var out tenants.Domain
	if rec.Code == http.StatusOK {
		decode(a.t, rec, &out)
	}
	return rec.Code, out
}

func (a *api) domains(user uuid.UUID, w tenants.Workspace) (int, []tenants.Domain) {
	a.t.Helper()
	rec := a.do(user, http.MethodGet, "/workspaces/"+w.ID.String()+"/domains", "")
	var list []tenants.Domain
	if rec.Code == http.StatusOK {
		decode(a.t, rec, &list)
	}
	return rec.Code, list
}

// join adds someone to a workspace with a role, as accepting an invitation would.
func (a *api) join(w tenants.Workspace, user uuid.UUID, role string) {
	a.t.Helper()
	err := database.InTenant(a.t.Context(), a.db, w.ID.UUID(), func(tx pgx.Tx) error {
		return store.New(tx).AddMember(a.t.Context(), store.AddMemberParams{UserID: user, Role: role})
	})
	if err != nil {
		a.t.Fatal(err)
	}
}

// An owner adds a domain, publishes its record, and verifies it; nothing of it reaches another workspace, and a
// domain is verified by one workspace at a time, free for another once it's removed, or its workspace deleted.
func TestVerifyingDomains(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	records := newDNS()
	a.svc.WithResolver(records)
	alice, bob, admin, member := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	acme := a.create(alice, "Acme", slug("acme"))
	globex := a.create(bob, "Globex", slug("globex"))
	a.join(acme, admin, "admin")
	a.join(acme, member, "member")
	name := domainName("acme")

	code, d := a.addDomain(alice, acme, " "+strings.ToUpper(name)+". ")
	if code != 201 || d.Domain != name || d.VerifiedAt != nil || d.Record.Type != "TXT" ||
		d.Record.Name != "_harbinger-challenge."+name || len(d.Record.Value) != 32 {
		t.Fatalf("adding %s: %d %+v", name, code, d)
	}
	for _, bad := range []string{"nope", "1.2.3.4", "-acme.example", "acme..example", "acme.example-", "a_b.example",
		"bü cher.example", strings.Repeat("a", 64) + ".example", name, strings.ToUpper(name) + "."} {
		if code, _ := a.addDomain(alice, acme, bad); code != 422 {
			t.Errorf("adding %q: %d, want 422", bad, code)
		}
	}
	// Admins see the domains; only owners change them; members neither.
	if code, list := a.domains(admin, acme); code != 200 || len(list) != 1 || list[0].ID != d.ID {
		t.Errorf("an admin listing: %d %+v", code, list)
	}
	if code, _ := a.addDomain(admin, acme, domainName("admin")); code != 403 {
		t.Errorf("an admin adding: %d, want 403", code)
	}
	if code, _ := a.verify(admin, acme, d); code != 403 {
		t.Errorf("an admin verifying: %d, want 403", code)
	}
	if code, _ := a.domains(member, acme); code != 403 {
		t.Errorf("a member listing: %d, want 403", code)
	}

	// Another workspace's owner reaches none of it, through Acme's paths or their own.
	base := "/workspaces/" + acme.ID.String() + "/domains"
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, base}, {http.MethodPost, base + "/" + d.ID.String() + "/verifications"},
		{http.MethodDelete, base + "/" + d.ID.String()},
		{http.MethodPost, "/workspaces/" + globex.ID.String() + "/domains/" + d.ID.String() + "/verifications"},
		{http.MethodDelete, "/workspaces/" + globex.ID.String() + "/domains/" + d.ID.String()},
	} {
		if rec := a.do(bob, tc.method, tc.path, ""); rec.Code != 404 {
			t.Errorf("Bob, %s %s: %d, want 404", tc.method, tc.path, rec.Code)
		}
	}
	if code, list := a.domains(bob, globex); code != 200 || len(list) != 0 {
		t.Errorf("Globex's domains: %d %+v, want none", code, list)
	}

	// Not published, published wrong, DNS down: not verified. Published: verified, and verifying again answers alike.
	if code, _ := a.verify(alice, acme, d); code != 422 {
		t.Errorf("verifying with no record: %d, want 422", code)
	}
	records.publish(tenants.DNSRecord{Name: d.Record.Name, Value: "someone-elses-value"})
	if code, _ := a.verify(alice, acme, d); code != 422 {
		t.Errorf("verifying with another value: %d, want 422", code)
	}
	records.setDown(d.Record.Name, true)
	if code, _ := a.verify(alice, acme, d); code != 503 {
		t.Errorf("verifying with DNS down: %d, want 503", code)
	}
	records.setDown(d.Record.Name, false)
	records.publish(d.Record)
	code, verified := a.verify(alice, acme, d)
	if code != 200 || verified.VerifiedAt == nil || verified.ID != d.ID {
		t.Fatalf("verifying: %d %+v", code, verified)
	}
	if code, again := a.verify(alice, acme, d); code != 200 || !again.VerifiedAt.Equal(*verified.VerifiedAt) {
		t.Errorf("verifying again: %d %+v", code, again)
	}

	// Globex may add it, but not verify it while Acme has, even with its own record published.
	code, theirs := a.addDomain(bob, globex, name)
	if code != 201 || theirs.Record.Value == d.Record.Value {
		t.Fatalf("Globex adding it: %d %+v", code, theirs)
	}
	if code, _ := a.verify(bob, globex, theirs); code != 422 {
		t.Errorf("Globex verifying it without its own record, Acme's published: %d, want 422", code)
	}
	records.publish(theirs.Record)
	if rec := a.do(bob, http.MethodPost, "/workspaces/"+globex.ID.String()+"/domains/"+theirs.ID.String()+"/verifications", ""); rec.Code != 409 ||
		!strings.Contains(rec.Body.String(), "Another workspace has verified") {
		t.Errorf("Globex verifying Acme's verified domain: %d %s, want 409", rec.Code, rec.Body)
	}

	// Acme removes it: Globex may verify it. Globex's workspace deleted: free again, for Acme.
	if rec := a.do(alice, http.MethodDelete, base+"/"+d.ID.String(), ""); rec.Code != 204 {
		t.Fatalf("removing: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(alice, http.MethodDelete, base+"/"+d.ID.String(), ""); rec.Code != 404 {
		t.Errorf("removing it again: %d, want 404", rec.Code)
	}
	if code, list := a.domains(alice, acme); code != 200 || len(list) != 0 {
		t.Errorf("Acme's domains after removing it: %d %+v", code, list)
	}
	if code, v := a.verify(bob, globex, theirs); code != 200 || v.VerifiedAt == nil {
		t.Fatalf("Globex verifying it once Acme removed it: %d %+v", code, v)
	}
	err := database.InTenant(t.Context(), a.db, globex.ID.UUID(), func(tx pgx.Tx) error {
		_, err := store.New(tx).DeleteWorkspace(t.Context())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, again := a.addDomain(alice, acme, name)
	records.publish(again.Record)
	if code, v := a.verify(alice, acme, again); code != 200 || v.VerifiedAt == nil {
		t.Errorf("Acme verifying it once Globex is deleted: %d %+v", code, v)
	}
}

// Postgres itself keeps a workspace's domains to it, fails a query with no workspace set, and keeps one verification a
// domain whatever the code does.
func TestDomainsAreTheirWorkspaces(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	acme := a.create(uuid.NewV7(), "Acme", slug("acme")).ID.UUID()
	globex := a.create(uuid.NewV7(), "Globex", slug("globex")).ID.UUID()
	name := domainName("shared")
	add := func(w uuid.UUID, token string) (d store.TenantsDomain) {
		t.Helper()
		err := database.InTenant(t.Context(), a.db, w, func(tx pgx.Tx) (err error) {
			d, err = store.New(tx).CreateDomain(t.Context(), store.CreateDomainParams{Domain: name, Token: token})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	ours := add(acme, strings.Repeat("a", 32))
	theirs := add(globex, strings.Repeat("b", 32))

	count := func(w uuid.UUID) (n int, err error) {
		err = database.InTenant(t.Context(), a.db, w, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM tenants.domains WHERE domain = $1`, name).Scan(&n)
		})
		return n, err
	}
	for _, w := range []uuid.UUID{acme, globex} {
		if n, err := count(w); err != nil || n != 1 {
			t.Errorf("%s sees %d of the domain's rows (%v), want its own 1", w, n, err)
		}
	}
	err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `SELECT count(*) FROM tenants.domains`)
		return err
	})
	if err == nil {
		t.Error("a query with no workspace set succeeded, want an error")
	}
	// Globex can't verify, or remove, Acme's row from its own tenant.
	err = database.InTenant(t.Context(), a.db, globex, func(tx pgx.Tx) error {
		if _, err := store.New(tx).VerifyDomain(t.Context(), ours.ID); err == nil {
			t.Error("Globex verified Acme's row")
		}
		if n, err := store.New(tx).DeleteDomain(t.Context(), ours.ID); err != nil || n != 0 {
			t.Errorf("Globex deleted %d of Acme's rows (%v)", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	verify := func(w, id uuid.UUID) error {
		return database.InTenant(t.Context(), a.db, w, func(tx pgx.Tx) error {
			_, err := store.New(tx).VerifyDomain(t.Context(), id)
			return err
		})
	}
	if err := verify(acme, ours.ID); err != nil {
		t.Fatal(err)
	}
	if err := verify(globex, theirs.ID); err == nil || !strings.Contains(err.Error(), "claimed_domains_pkey") {
		t.Errorf("a second workspace verifying the domain: %v, want claimed_domains_pkey's violation", err)
	}
}
