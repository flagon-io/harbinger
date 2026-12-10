package main

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tenants"
)

// published stands in for DNS: the TXT records at each name.
type published map[string][]string

func (p published) LookupTXT(_ context.Context, name string) ([]string, error) {
	if v, ok := p[name]; ok {
		return v, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

// An address at a domain the workspace has verified, or under it, gets every invitation it sends, past the 5 a day
// any other address gets; another workspace's verification changes nothing for this one. A workspace whose domain is
// taken over, its record gone, has its owners told.
func TestInvitingAtAVerifiedDomain(t *testing.T) {
	t.Parallel()
	a := newPlatformAPI(t)
	records := published{}
	a.p.tenants.WithResolver(records)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
	})
	domain := "acme-" + strings.ReplaceAll(uuid.NewV7().String()[24:], "-", "") + ".example"

	verify := func(owner person, w seed.Workspace) {
		t.Helper()
		rec := a.do(owner.Token, http.MethodPost, "/workspaces/"+w.ID.String()+"/domains", `{"domain":"`+domain+`"}`)
		var d tenants.Domain
		if rec.Code != http.StatusCreated {
			t.Fatalf("adding %s: %d %s", domain, rec.Code, rec.Body)
		}
		decodeJSON(t, rec, &d)
		records[d.Record.Name] = append(records[d.Record.Name], d.Record.Value)
		if rec := a.do(owner.Token, http.MethodPost, "/workspaces/"+w.ID.String()+"/domains/"+d.ID.String()+"/verifications",
			""); rec.Code != http.StatusOK {
			t.Fatalf("verifying %s: %d %s", domain, rec.Code, rec.Body)
		}
	}
	verify(ps["Alice"], acme)

	sendSeven := func(owner person, w seed.Workspace, to string) int {
		t.Helper()
		code, inv := a.invite(owner.Token, w, `{"email":"`+to+`","role":"member"}`)
		if code != http.StatusCreated {
			t.Fatalf("inviting %s: %d", to, code)
		}
		for i := range 6 {
			if rec := a.do(owner.Token, http.MethodPost, "/workspaces/"+w.ID.String()+"/invitations/"+inv.ID.String()+"/sends",
				""); rec.Code != http.StatusOK {
				t.Fatalf("resend %d: %d %s", i+1, rec.Code, rec.Body)
			}
		}
		return len(a.inbox.to(to))
	}
	if got := sendSeven(ps["Alice"], acme, "ada@"+strings.ToUpper(domain)); got != 7 {
		t.Errorf("Acme, to its own verified domain: %d emails of 7 sent", got)
	}
	// Globex hasn't verified it: its invitations to an address there are limited as any other's.
	if got := sendSeven(ps["Bob"], globex, "grace@"+domain); got != 5 {
		t.Errorf("Globex, to Acme's verified domain: %d emails of 7 sent, want 5", got)
	}
	// A verified domain covers its subdomains.
	if got := sendSeven(ps["Alice"], acme, "lin@mail."+domain); got != 7 {
		t.Errorf("Acme, to a subdomain of its verified domain: %d emails of 7 sent", got)
	}

	// Alice sends Acme's notifications to another of her addresses: word of its domain is security mail, which
	// follows no route.
	work := a.verifiedAddress(ps["Alice"], "alice-acme-work")
	if rec := a.do(ps["Alice"].Token, http.MethodPut, "/users/me/notification-settings/workspaces/"+acme.ID.String(),
		`{"email_id":"`+work.ID.String()+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("routing Acme's notifications: %d %s", rec.Code, rec.Body)
	}
	routed, primary := len(a.inbox.to(work.Email)), len(a.inbox.to(ps["Alice"].Email))

	// Its record gone, Globex proves the domain and takes it over: Acme's owner is told, at her primary address.
	delete(records, "_harbinger-challenge."+domain)
	verify(ps["Bob"], globex)
	sent := a.inbox.to(ps["Alice"].Email)[primary:]
	if len(sent) != 1 || !strings.Contains(sent[0].Subject, domain+" is no longer verified for Acme") ||
		!strings.Contains(sent[0].Text, "/"+acme.Slug+"/settings/domains") {
		t.Errorf("Acme's owner, told of losing it: %+v", sent)
	}
	if got := a.inbox.to(work.Email); len(got) != routed {
		t.Errorf("Acme's owner's routed address got word of the domain: %+v", got[routed:])
	}
}
