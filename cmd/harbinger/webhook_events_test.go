package main

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/webhooks"
)

// Tenants' events reach the webhooks subscribed to them: webhooks follows tenants' log through tenants' client, and
// a member joining one workspace is a delivery to that workspace's webhook alone.
func TestWebhooksDeliverTenantsEvents(t *testing.T) {
	t.Parallel()
	a := newPlatformAPIWith(t, nil)
	acme, globex := workspace("Acme"), workspace("Globex")
	ps := a.seedPeople(t, map[string][]seed.Membership{
		"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
		"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
		"Eve":   nil,
	})
	alice, bob, eve := ps["Alice"], ps["Bob"], ps["Eve"]
	hook := func(owner person, w seed.Workspace) string {
		t.Helper()
		rec := a.do(owner.Token, http.MethodPost, "/workspaces/"+w.ID.String()+"/webhooks",
			`{"url":"https://hooks.example.com/`+w.Slug+`","event_types":["workspace.member.added"]}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("adding %s's webhook: %d %s", w.Name, rec.Code, rec.Body)
		}
		var made webhooks.Webhook
		if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
			t.Fatal(err)
		}
		return "/workspaces/" + w.ID.String() + "/webhooks/" + made.ID.String() + "/deliveries"
	}
	acmeHook, globexHook := hook(alice, acme), hook(bob, globex)

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{}, 2)
	go func() { _ = a.p.tenants.EventLog().Run(ctx); done <- struct{}{} }()
	go func() { _ = a.p.webhooks.EventFollower().Run(ctx); done <- struct{}{} }()
	defer func() {
		cancel()
		<-done
		<-done
	}()

	_, inv := a.invite(alice.Token, acme, `{"email":"`+eve.Email+`","role":"member"}`)
	if rec := a.do(eve.Token, http.MethodPost, "/invitations/"+inv.ID.String()+"/acceptances", ""); rec.Code != 201 {
		t.Fatalf("Eve accepting: %d %s", rec.Code, rec.Body)
	}
	joined := func(owner person, path string) []webhooks.Delivery {
		t.Helper()
		rec := a.do(owner.Token, http.MethodGet, path, "")
		var ds []webhooks.Delivery
		if err := json.Unmarshal(rec.Body.Bytes(), &ds); err != nil {
			t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
		}
		return slices.DeleteFunc(ds, func(d webhooks.Delivery) bool {
			return d.EventType != "workspace.member.added" || !strings.Contains(d.RequestBody, eve.ID.String())
		})
	}
	// A subscription waits up to its claim interval for another test's follower to let go of it.
	deadline := time.Now().Add(30 * time.Second)
	for len(joined(alice, acmeHook)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("Eve joining Acme never reached its webhook")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := joined(alice, acmeHook); len(got) != 1 || !strings.Contains(got[0].RequestBody, `"via":"invitation"`) {
		t.Errorf("Acme's webhook got %+v, want Eve's joining once", got)
	}
	if got := joined(bob, globexHook); len(got) != 0 {
		t.Errorf("Globex's webhook got Acme's event: %+v", got)
	}
}
