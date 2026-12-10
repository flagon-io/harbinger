package securitylog

import (
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// An entry as the API shows it: who acted named where they can be, a member it was done to named the same way, every
// other subject by its ID alone, in order of type, and nothing named for an account that's gone or for no one.
func TestEntriesNameWhoTheyCan(t *testing.T) {
	t.Parallel()
	alice, dan, gone, app := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	name := "Alice"
	people := map[uuid.UUID]Person{alice: {Name: &name, Email: "alice@example.test"}, dan: {Email: "dan@example.test"}}
	at := time.Date(2026, 12, 8, 9, 30, 0, 0, time.FixedZone("x", 3600))

	b := toBody(row{ID: uuid.NewV7(), Action: MemberRoleChanged, User: &alice, CreatedAt: at,
		Subjects: map[string]string{"member_id": dan.String(), "invitation_id": gone.String()}}, people, nil)
	if b.Actor.Name == nil || *b.Actor.Name != "Alice" || b.Actor.AppID != nil || !b.CreatedAt.Equal(at) ||
		b.CreatedAt.Location() != time.UTC {
		t.Errorf("the actor: %+v at %v", b.Actor, b.CreatedAt)
	}
	if len(b.Subjects) != 2 || b.Subjects[0].Type != "invitation" || b.Subjects[0].Name != nil ||
		b.Subjects[1].Type != "member" || b.Subjects[1].Name == nil || *b.Subjects[1].Name != "dan@example.test" {
		t.Errorf("the subjects: %+v", b.Subjects)
	}

	for _, tc := range []struct {
		what      string
		user, app *uuid.UUID
	}{{"no one", nil, nil}, {"an app alone", nil, &app}, {"a person whose account is gone", &gone, nil}} {
		b := toBody(row{ID: uuid.NewV7(), Action: PlanChanged, User: tc.user, App: tc.app,
			Subjects: map[string]string{"member_id": gone.String()}}, people, nil)
		if b.Actor.Name != nil || b.Actor.AvatarURL != nil || (tc.app == nil) != (b.Actor.AppID == nil) ||
			(tc.user == nil) != (b.Actor.UserID == nil) || b.Subjects[0].Name != nil {
			t.Errorf("%s: %+v %+v", tc.what, b.Actor, b.Subjects)
		}
	}
}

// A workspace access token that acted is named by its ID and, where the log's workspace knows it, its name: never as
// a person.
func TestEntriesNameTheTokenThatActed(t *testing.T) {
	t.Parallel()
	token, revoked := uuid.NewV7(), uuid.NewV7()
	tokens := map[uuid.UUID]string{token: "Nightly sync"}
	b := toBody(row{ID: uuid.NewV7(), Action: MemberRemoved, Token: &token, Subjects: map[string]string{}}, nil, tokens)
	if b.Actor.WorkspaceAccessTokenID == nil || *b.Actor.WorkspaceAccessTokenID != typeid.WorkspaceAccessTokenID(token) ||
		b.Actor.Name == nil || *b.Actor.Name != "Nightly sync" || b.Actor.UserID != nil || b.Actor.AppID != nil {
		t.Errorf("a named token: %+v", b.Actor)
	}
	b = toBody(row{ID: uuid.NewV7(), Action: MemberRemoved, Token: &revoked, Subjects: map[string]string{}}, nil, nil)
	if b.Actor.WorkspaceAccessTokenID == nil || b.Actor.Name != nil {
		t.Errorf("a token its log can't name: %+v", b.Actor)
	}
}

// An entry's details are shown as written, and an entry with none shows {}, never null.
func TestEntriesShowTheirDetails(t *testing.T) {
	t.Parallel()
	b := toBody(row{ID: uuid.NewV7(), Action: InstallationUpgraded, Subjects: map[string]string{},
		Details: map[string]any{"previous_version": "1", "version": "2"}}, nil, nil)
	if b.Details["previous_version"] != "1" || b.Details["version"] != "2" {
		t.Errorf("an upgrade's details: %v", b.Details)
	}
	if b := toBody(row{ID: uuid.NewV7(), Action: MemberRemoved}, nil, nil); b.Details == nil {
		t.Error("an entry with no details: nil, want {}")
	}
}

// A subject's ID is any type's, so its pattern is typeid's for any ID; and each subject's prefix is a registered one.
func TestSubjectIDsAreTypeIDs(t *testing.T) {
	t.Parallel()
	f, _ := reflect.TypeFor[Subject]().FieldByName("ID")
	if got := f.Tag.Get("pattern"); got != typeid.AnyPattern {
		t.Errorf("Subject.ID's pattern %q, want typeid.AnyPattern %q", got, typeid.AnyPattern)
	}
	var registered []string
	for _, ty := range typeid.Types {
		registered = append(registered, ty.Prefix)
	}
	for name, prefix := range subjectPrefixes {
		if !slices.Contains(registered, prefix) {
			t.Errorf("subject %s has prefix %s, which typeid doesn't register", name, prefix)
		}
	}
	id := uuid.NewV7()
	if got := SubjectID("member_id", id.String()); got != typeid.UserID(id).String() {
		t.Errorf("a member's ID: %s, want %s", got, typeid.UserID(id))
	}
	if got := SubjectID("member_id", "not-a-uuid"); got != "" {
		t.Errorf("a stored value that isn't a UUID: %q", got)
	}
}
