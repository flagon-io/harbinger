package example_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/services/example"
)

// The field level (docs/engineering/permissions.md#the-field-level), on the reference service: a restricted field is
// read and changed only by whoever holds its own permissions. An owner holds every one; an admin every one not kept
// for owners; a member none; a workspace's own role what it's granted by name. Without read the field is absent from
// every answer, not null, and can't be filtered or sorted on; a write setting it without edit is 422 on that field, and
// a write leaving it out leaves it as it was. The other workspace's notes, the same, are never reached.
func TestRestrictedFields(t *testing.T) {
	t.Parallel()
	l := newLists(t)
	note := l.create(l.carol, "one", `"code": "A", "secret": "s3cret", "pay": 100`)
	if string(note.CustomFields["secret"]) != `"s3cret"` || string(note.CustomFields["pay"]) != "100" {
		t.Fatalf("the owner's answer: %v", note.CustomFields)
	}
	l.create(l.bob, "one", `"code": "A"`)
	path := "/notes/" + note.ID.String()

	// What each sees, in a note, in a list and in a QUERY's.
	for _, tc := range []struct {
		who  uuid.UUID
		name string
		want []string
	}{
		{l.carol, "owner", []string{"code", "pay", "secret"}},
		{l.dave, "admin", []string{"code", "secret"}},
		{l.erin, "a role granted the secret's read", []string{"code", "secret"}},
		{l.alice, "member", []string{"code"}},
	} {
		var one example.Note
		decode(t, l.send(tc.who, http.MethodGet, path, ""), &one)
		var listed, queried []example.Note
		decode(t, l.send(tc.who, http.MethodGet, "/notes", ""), &listed)
		decode(t, l.send(tc.who, httpapiQuery, "/notes", `{}`), &queried)
		for door, n := range map[string][]example.Note{"get": {one}, "list": listed, "query": queried} {
			if len(n) != 1 {
				t.Fatalf("%s's %s: %d notes", tc.name, door, len(n))
			}
			if got := sortedKeys(n[0].CustomFields); !slices.Equal(got, tc.want) {
				t.Errorf("%s's %s: %v, want %v", tc.name, door, got, tc.want)
			}
		}
	}

	// A write setting a field without its edit is 422 on that field: one it can't read isn't the object's.
	for _, tc := range []struct {
		who       uuid.UUID
		body, key string
		msg       string
	}{
		{l.alice, `{"custom_fields": {"secret": "guess"}}`, "secret", "isn't a field of this object"},
		{l.dave, `{"custom_fields": {"pay": 1}}`, "pay", "isn't a field of this object"},
		{l.erin, `{"custom_fields": {"secret": "guess"}}`, "secret", "is restricted: your role can't change it"},
	} {
		rec := l.send(tc.who, http.MethodPatch, path, tc.body, "Content-Type", "application/merge-patch+json")
		var e struct {
			Errors map[string][]string `json:"errors"`
		}
		decode(t, rec, &e)
		got := e.Errors["custom_fields."+tc.key]
		if rec.Code != http.StatusUnprocessableEntity || len(got) != 1 || !strings.Contains(got[0], tc.msg) {
			t.Errorf("%s: %d %s", tc.body, rec.Code, rec.Body)
		}
	}
	rec := l.send(l.alice, http.MethodPost, "/notes", `{"body": "two", "custom_fields": {"secret": "x"}}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a member's create setting the secret: %d %s", rec.Code, rec.Body)
	}

	// Left out, it's left as it was; changed by who may, the change holds.
	rec = l.send(l.alice, http.MethodPatch, path, `{"body": "edited", "custom_fields": {"code": "B"}}`,
		"Content-Type", "application/merge-patch+json")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "s3cret") {
		t.Errorf("a member's change: %d %s", rec.Code, rec.Body)
	}
	rec = l.send(l.dave, http.MethodPatch, path, `{"custom_fields": {"secret": "t0p"}}`,
		"Content-Type", "application/merge-patch+json")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "t0p") {
		t.Errorf("an admin's change: %d %s", rec.Code, rec.Body)
	}
	var after example.Note
	decode(t, l.send(l.carol, http.MethodGet, path, ""), &after)
	if after.Body != "edited" || string(after.CustomFields["secret"]) != `"t0p"` ||
		string(after.CustomFields["pay"]) != "100" {
		t.Errorf("after: %+v", after)
	}

	// Filtered and sorted on by who may read it, refused to who may not.
	for _, tc := range []struct {
		who    uuid.UUID
		path   string
		status int
	}{
		{l.carol, "/notes?pay=100", http.StatusOK},
		{l.dave, "/notes?secret=t0p", http.StatusOK},
		{l.erin, "/notes?sort=secret", http.StatusOK},
		{l.dave, "/notes?pay=100", http.StatusUnprocessableEntity},
		{l.dave, "/notes?sort=pay", http.StatusUnprocessableEntity},
		{l.alice, "/notes?secret=t0p", http.StatusUnprocessableEntity},
	} {
		rec := l.send(tc.who, http.MethodGet, tc.path, "")
		if rec.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", tc.path, rec.Code, rec.Body, tc.status)
		}
		if tc.status == http.StatusOK && !strings.Contains(rec.Body.String(), note.ID.String()) {
			t.Errorf("%s: %s, want the note", tc.path, rec.Body)
		}
	}
}

// sortedKeys is m's keys, in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
