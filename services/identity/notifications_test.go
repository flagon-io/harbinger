package identity_test

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
)

const notificationSettings = "/users/me/notification-settings"

// notificationSettings is a person's settings, as the API answers them.
func (a *api) notificationSettings(token string) identity.NotificationSettings {
	a.t.Helper()
	rec := a.do(token, http.MethodGet, notificationSettings, "")
	var s identity.NotificationSettings
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &s) != nil {
		a.t.Fatalf("their notification settings: %d %s", rec.Code, rec.Body)
	}
	return s
}

// patchNotifications sends a merge patch to path, under the settings.
func (a *api) patchNotifications(token, path, body string) (int, identity.NotificationSettings, string) {
	a.t.Helper()
	rec := a.doWith(http.Header{"Content-Type": {"application/merge-patch+json"}}, token, http.MethodPatch,
		notificationSettings+path, body)
	var s identity.NotificationSettings
	if rec.Code == http.StatusOK {
		_ = json.Unmarshal(rec.Body.Bytes(), &s)
	}
	return rec.Code, s, rec.Body.String()
}

// verifiedEmail adds an address to the person signed in with token, and proves it.
func (a *api) verifiedEmail(token, name string) identity.Email {
	a.t.Helper()
	email := address(name)
	rec, added := a.addEmail(token, email, nil)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("adding %s: %d %s", email, rec.Code, rec.Body)
	}
	rec, verified := a.verify(token, added.ID.String(), a.inbox.code(a.t, email))
	if rec.Code != http.StatusOK {
		a.t.Fatalf("verifying %s: %d %s", email, rec.Code, rec.Body)
	}
	return verified
}

func category(s identity.NotificationSettings, id string) identity.NotificationCategory {
	for _, c := range s.Categories {
		if c.ID == id {
			return c
		}
	}
	return identity.NotificationCategory{}
}

// Each of two people starts on their primary address, with every category on, security required; one choosing
// another verified address of theirs, and turning invitations off, changes nothing of the other's; nobody can choose
// an address that isn't theirs, or turn security off.
func TestNotificationSettings(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	work := a.verifiedEmail(ada.Token, "ada-work")
	bobs := a.verifiedEmail(bob.Token, "bob-work")

	s := a.notificationSettings(ada.Token)
	if s.EmailID != nil || s.Email != ada.User.Email || len(s.Workspaces) != 0 {
		t.Errorf("ada's defaults: %+v", s)
	}
	security, invitations := category(s, identityclient.CategorySecurity), category(s, identityclient.CategoryInvitations)
	if !security.Required || security.RequiredReason == nil || !security.Channels.Email ||
		invitations.Required || invitations.RequiredReason != nil || !invitations.Channels.Email {
		t.Errorf("ada's categories: %+v", s.Categories)
	}

	status, s, body := a.patchNotifications(ada.Token, "", `{"email_id":"`+work.ID.String()+`"}`)
	if status != http.StatusOK || s.EmailID == nil || *s.EmailID != work.ID || !strings.EqualFold(s.Email, work.Email) {
		t.Errorf("choosing her work address: %d %s", status, body)
	}
	status, s, body = a.patchNotifications(ada.Token, "/categories/invitations", `{"email":false}`)
	if status != http.StatusOK || category(s, identityclient.CategoryInvitations).Channels.Email {
		t.Errorf("turning invitations off: %d %s", status, body)
	}
	if b := a.notificationSettings(bob.Token); b.EmailID != nil || b.Email != bob.User.Email ||
		!category(b, identityclient.CategoryInvitations).Channels.Email {
		t.Errorf("bob's, after ada's changes: %+v", b)
	}

	for _, tc := range []struct{ name, path, body string }{
		{"another's address", "", `{"email_id":"` + bobs.ID.String() + `"}`},
		{"no address", "", `{"email_id":"` + uuid.NewV7().String() + `"}`},
		{"security off", "/categories/security", `{"email":false}`},
		{"a category as null", "/categories/invitations", `{"email":null}`},
	} {
		if status, _, body := a.patchNotifications(ada.Token, tc.path, tc.body); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", tc.name, status, body)
		}
	}
	if status, _, _ := a.patchNotifications(ada.Token, "/categories/newsletters", `{"email":false}`); status !=
		http.StatusNotFound {
		t.Errorf("a category there isn't: %d, want 404", status)
	}
	if s := a.notificationSettings(ada.Token); s.EmailID == nil || *s.EmailID != work.ID {
		t.Errorf("after the refusals: %+v, want her work address kept", s)
	}

	// Removing the address puts her back on her primary.
	if rec := a.do(ada.Token, http.MethodDelete, "/users/me/emails/"+work.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("removing her work address: %d %s", rec.Code, rec.Body)
	}
	if s := a.notificationSettings(ada.Token); s.EmailID != nil || s.Email != ada.User.Email {
		t.Errorf("after removing it: %+v, want her primary", s)
	}
	if status, s, _ := a.patchNotifications(ada.Token, "", `{"email_id":null}`); status != http.StatusOK ||
		s.EmailID != nil {
		t.Errorf("choosing her primary: %d %+v", status, s)
	}
	if rec := a.do("", http.MethodGet, notificationSettings, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d, want 401", rec.Code)
	}
}

// Another service's message reaches a person as their settings say: security mail always, at their primary address,
// whatever they set; an invitation at their default address, and not at all once they turn invitations off. One
// person's settings never move another's mail.
func TestMessagesFollowSettings(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	work := a.verifiedEmail(ada.Token, "ada-work")
	c := identityclient.New(rpc.InProcess("identity", a.svc.Internal(), servicetoken.Ephemeral()))
	tell := func(who session, category, subject string) {
		t.Helper()
		if err := c.Tell(t.Context(), identityclient.Message{User: typeid.UserID(who.User.ID.UUID()), Category: category,
			Subject: subject, Text: subject}); err != nil {
			t.Fatalf("telling %s: %v", who.User.Email, err)
		}
		a.svc.Outbox().Wait() // accepted, then sent: what was sent is read at once
	}
	if status, _, body := a.patchNotifications(ada.Token, "", `{"email_id":"`+work.ID.String()+`"}`); status != http.StatusOK {
		t.Fatalf("choosing her work address: %d %s", status, body)
	}

	tell(ada, identityclient.CategoryInvitations, "Invited, by default")
	if got := a.inbox.last(t, work.Email).Subject; got != "Invited, by default" {
		t.Errorf("an invitation went to %q, want her work address", got)
	}
	tell(ada, identityclient.CategorySecurity, "An app was authorized")
	if got := a.inbox.last(t, ada.User.Email).Subject; got != "An app was authorized" {
		t.Errorf("security mail: %q, want her primary address", got)
	}
	tell(bob, identityclient.CategoryInvitations, "Bob's invitation")
	if got := a.inbox.last(t, bob.User.Email).Subject; got != "Bob's invitation" {
		t.Errorf("bob's invitation: %q, want his primary", got)
	}

	if status, _, body := a.patchNotifications(ada.Token, "/categories/invitations", `{"email":false}`); status !=
		http.StatusOK {
		t.Fatalf("turning invitations off: %d %s", status, body)
	}
	sent := a.inbox.count(work.Email) + a.inbox.count(ada.User.Email)
	tell(ada, identityclient.CategoryInvitations, "Turned off")
	if now := a.inbox.count(work.Email) + a.inbox.count(ada.User.Email); now != sent {
		t.Errorf("an invitation after turning them off was sent")
	}
	tell(ada, identityclient.CategorySecurity, "Still told")
	if got := a.inbox.last(t, ada.User.Email).Subject; got != "Still told" {
		t.Errorf("security mail after turning invitations off: %q", got)
	}
	tell(bob, identityclient.CategoryInvitations, "Bob's second")
	if got := a.inbox.last(t, bob.User.Email).Subject; got != "Bob's second" {
		t.Errorf("bob's invitation after ada's change: %q", got)
	}
}
