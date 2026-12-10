package main

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/identity"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// tenantsEvents relays tenants' events and reads them from after, through tenants' client, keeping those in
// workspaces.
func tenantsEvents(t *testing.T, a *platformAPI, after events.Position, workspaces ...uuid.UUID) []events.Event {
	t.Helper()
	if err := a.p.tenants.EventLog().Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	src := a.p.tenantsClient.Events()
	var out []events.Event
	for {
		b, err := src.Read(t.Context(), after, events.Filter{}, events.ReadLimit, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range b.Events {
			for _, w := range workspaces {
				if e.Workspace == w {
					out = append(out, e)
				}
			}
		}
		if b.Through >= b.Head {
			return out
		}
		after = b.Through
	}
}

// tenantsHead is where tenants' log stands now.
func tenantsHead(t *testing.T, a *platformAPI) events.Position {
	t.Helper()
	if err := a.p.tenants.EventLog().Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	b, err := a.p.tenantsClient.Events().Read(t.Context(), 0, events.Filter{Types: []string{"none.of.these"}}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	return b.Head
}

// Tenants records its workspaces' and memberships' events with the changes, each in its workspace, by who made the
// change, and a follower reads them through tenants' client, in process or with tenants in a process of its own.
func TestTenantsRecordsWorkspaceAndMembershipEvents(t *testing.T) {
	t.Parallel()
	for name, remote := range map[string][]string{"in process": nil, "tenants apart": {"tenants"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newPlatformAPIWith(t, remote)
			acme, globex := workspace("Acme"), workspace("Globex")
			ps := a.seedPeople(t, map[string][]seed.Membership{
				"Alice": {{Workspace: acme, Role: auth.RoleOwner}},
				"Bob":   {{Workspace: globex, Role: auth.RoleOwner}},
				"Eve":   nil,
			})
			alice, bob, eve := ps["Alice"], ps["Bob"], ps["Eve"]
			start := tenantsHead(t, a)

			status, made := a.create(alice.Token, "Initech", "")
			if status != http.StatusCreated {
				t.Fatalf("making a workspace: %d", status)
			}
			for _, w := range []seed.Workspace{acme, globex} {
				owner := alice
				if w.ID == globex.ID {
					owner = bob
				}
				_, inv := a.invite(owner.Token, w, `{"email":"`+eve.Email+`","role":"member"}`)
				if rec := a.do(eve.Token, http.MethodPost, "/invitations/"+inv.ID.String()+"/acceptances", ""); rec.Code != 201 {
					t.Fatalf("Eve accepting %s's invitation: %d %s", w.Name, rec.Code, rec.Body)
				}
			}
			member := "/workspaces/" + acme.ID.String() + "/members/" + eve.ID.String()
			if rec := a.do(alice.Token, http.MethodPatch, member, `{"role":"admin"}`); rec.Code != 200 {
				t.Fatalf("making Eve an admin: %d %s", rec.Code, rec.Body)
			}
			if rec := a.do(alice.Token, http.MethodPatch, "/workspaces/"+acme.ID.String(), `{"name":"Acme Corp"}`); rec.Code != 200 {
				t.Fatalf("renaming Acme: %d %s", rec.Code, rec.Body)
			}
			if rec := a.do(alice.Token, http.MethodDelete, member, ""); rec.Code != 204 {
				t.Fatalf("removing Eve: %d %s", rec.Code, rec.Body)
			}

			got := tenantsEvents(t, a, start, acme.ID.UUID(), globex.ID.UUID(), made.ID.UUID())
			byWorkspace := map[uuid.UUID][]events.Event{}
			for _, e := range got {
				byWorkspace[e.Workspace] = append(byWorkspace[e.Workspace], e)
			}
			type want struct {
				typ, subject string
				version      int64
				actor        uuid.UUID
				data         string
			}
			expect := map[string]struct {
				id   uuid.UUID
				want []want
			}{
				"Initech": {made.ID.UUID(), []want{
					{"workspace.created", "workspace/" + made.ID.String(), 1, alice.ID.UUID(), `"name":"Initech"`},
					{"workspace.member.added", "member/" + alice.ID.String(), 1, alice.ID.UUID(), `"via":"created"`},
				}},
				"Acme": {acme.ID.UUID(), []want{
					{"workspace.member.added", "member/" + eve.ID.String(), 1, eve.ID.UUID(), `"via":"invitation"`},
					{"workspace.member.role_changed", "member/" + eve.ID.String(), 2, alice.ID.UUID(),
						`"previous_role":"member"`},
					{"workspace.updated", "workspace/" + acme.ID.String(), 1, alice.ID.UUID(), `"name":"Acme Corp"`},
					{"workspace.member.removed", "member/" + eve.ID.String(), 3, alice.ID.UUID(), `"reason":"removed"`},
				}},
				"Globex": {globex.ID.UUID(), []want{
					{"workspace.member.added", "member/" + eve.ID.String(), 1, eve.ID.UUID(), `"via":"invitation"`},
				}},
			}
			for name, x := range expect {
				list := byWorkspace[x.id]
				if len(list) != len(x.want) {
					t.Errorf("%s: %d events, want %d: %+v", name, len(list), len(x.want), list)
					continue
				}
				for i, w := range x.want {
					e := list[i]
					if e.Type != w.typ || e.Subject != w.subject || e.SubjectVersion != w.version ||
						e.Actor.ID != w.actor || e.Source != "tenants" || !strings.Contains(string(e.Data), w.data) {
						t.Errorf("%s's event %d: %s %s v%d by %s %s, want %+v", name, i, e.Type, e.Subject,
							e.SubjectVersion, e.Actor.ID, e.Data, w)
					}
				}
			}
			// Each type decodes as its client declares it.
			removed, err := events.Decode(tenantsclient.WorkspaceMemberRemoved, byWorkspace[acme.ID.UUID()][3])
			if err != nil || removed.User != eve.ID || removed.Role != "admin" {
				t.Errorf("decoding the removal: %+v (%v), want Eve, an admin", removed, err)
			}
		})
	}
}

// Every hosted service's events are sound: declared once, in their producer's namespaces, documented, and public ones
// with a scope in the catalog; the process won't start otherwise.
func TestEveryServicesEventsRegister(t *testing.T) {
	t.Parallel()
	a := newPlatformAPIWith(t, nil)
	r, err := registerEvents(a.p.services())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Types()) == 0 {
		t.Error("no events registered")
	}
}

// Every type of event a service records conforms: declared once in its namespaces (registerEvents), described, in a
// version, about a kind of subject, and typed, its payload a struct whose every field is named for JSON in snake_case,
// a type of its own all the way down: never any, an interface or a map of them, which no follower could rely on.
func TestEveryEventConforms(t *testing.T) {
	t.Parallel()
	r, err := registerEvents(newPlatform(nil, nil, identity.PwnedPasswords{}).services())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range r.Types() {
		switch {
		case strings.TrimSpace(d.Description) == "" || !strings.HasSuffix(d.Description, "."):
			t.Errorf("%s v%d isn't described in a sentence", d.Name, d.Version)
		case d.Version < 1 || d.Subject == "" || d.Payload == nil:
			t.Errorf("%s: version %d, subject %q, payload %v", d.Name, d.Version, d.Subject, d.Payload)
		default:
			for _, problem := range untyped(d.Payload, d.Payload.Name(), map[reflect.Type]bool{}) {
				t.Errorf("%s v%d: %s", d.Name, d.Version, problem)
			}
		}
	}
}

// untyped is what of a payload's type isn't a type of its own, or a field not named for JSON in snake_case, as the
// API's are (snake, openapi_test.go).
func untyped(typ reflect.Type, path string, seen map[reflect.Type]bool) []string {
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Array {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Interface:
		return []string{path + " is an interface"}
	case reflect.Map:
		if typ.Key().Kind() != reflect.String {
			return []string{path + " is a map not keyed by strings"}
		}
		return untyped(typ.Elem(), path+"[]", seen)
	case reflect.Struct:
	default:
		return nil
	}
	if seen[typ] || typ.PkgPath() == "time" || strings.HasSuffix(typ.PkgPath(), "internal/typeid") {
		return nil
	}
	seen[typ] = true
	var out []string
	for f := range typ.Fields() {
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" {
			out = append(out, untyped(f.Type, path, seen)...)
			continue
		}
		if !snake.MatchString(name) {
			out = append(out, path+"."+f.Name+" isn't named for JSON in snake_case")
		}
		out = append(out, untyped(f.Type, path+"."+name, seen)...)
	}
	return out
}
