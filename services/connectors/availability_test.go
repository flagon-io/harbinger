package connectors_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/connectors"
)

// A connector whose provider's OAuth app the server hasn't been given is listed all the same, as not available, with
// why and the settings that make it available, never their values; connecting it is a 422 saying the same, and a
// connection made before its app went says so when tested. One whose app is set is available.
func TestAvailability(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	pat := uuid.NewV7()

	list := func(workspace uuid.UUID) (map[string]connectors.Connector, string) {
		t.Helper()
		rec := a.do(workspace, pat, auth.RoleMember, http.MethodGet, "/connectors?limit=100", "")
		body := rec.Body.String()
		var cs []connectors.Connector
		decode(t, rec, &cs)
		out := map[string]connectors.Connector{}
		for _, c := range cs {
			out[c.Slug] = c
		}
		return out, body
	}

	// Both providers' apps set: everything is available.
	got, _ := list(ws)
	for _, slug := range []string{"google-calendar", "google-contacts", "microsoft-calendar", "microsoft-contacts"} {
		if c := got[slug]; !c.Available || c.Unavailable != nil {
			t.Fatalf("%s with its app set: %+v", slug, c)
		}
	}
	before := a.connect(ws, pat, auth.RoleMember, "microsoft-calendar")

	// Microsoft's app unset: its connectors are still listed, not available, saying why and what to set.
	a.svc.WithProviders(connectors.NewMicrosoft(config.OAuthApp{}, connectors.MicrosoftURLs{}))
	got, body := list(ws)
	built := 0
	for _, c := range got {
		if !c.Planned {
			built++
		}
	}
	if built != 4 {
		t.Fatalf("an unavailable connector isn't listed: %+v", got)
	}
	for _, slug := range []string{"google-calendar", "google-contacts"} {
		if c := got[slug]; !c.Available || c.Unavailable != nil {
			t.Fatalf("%s beside an unset provider: %+v", slug, c)
		}
	}
	want := []string{"MICROSOFT_OAUTH_CLIENT_ID", "MICROSOFT_OAUTH_CLIENT_SECRET"}
	for _, slug := range []string{"microsoft-calendar", "microsoft-contacts"} {
		c := got[slug]
		if c.Available || c.Unavailable == nil || c.Unavailable.Reason != "Not set up on this Harbinger yet" ||
			!slices.Equal(c.Unavailable.Settings, want) || !strings.Contains(c.Unavailable.Note, want[0]) {
			t.Fatalf("%s with its app unset: %+v %+v", slug, c, c.Unavailable)
		}
	}
	if !strings.Contains(body, `"unavailable":null`) || strings.Contains(body, "secret-under-test") ||
		strings.Contains(body, "client-under-test") {
		t.Fatalf("the catalog's answer: %s", body)
	}

	rec := a.do(ws, pat, auth.RoleMember, http.MethodPost, "/connection-requests", `{"connector":"microsoft-calendar"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "not set up on this Harbinger yet") ||
		!strings.Contains(rec.Body.String(), "MICROSOFT_OAUTH_CLIENT_SECRET") {
		t.Fatalf("connecting an unavailable connector: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(ws, pat, auth.RoleMember, http.MethodPost, "/connection-requests",
		`{"connector":"google-calendar"}`); rec.Code != http.StatusCreated {
		t.Fatalf("connecting an available one beside it: %d %s", rec.Code, rec.Body)
	}

	rec = a.do(ws, pat, auth.RoleMember, http.MethodPost, "/connections/"+before.ID.String()+"/tests", "")
	var result connectors.ConnectionTest
	decode(t, rec, &result)
	if result.Passed || result.Steps[0].Status != "failed" ||
		!strings.Contains(result.Steps[0].Message, "Not set up on this Harbinger yet") ||
		!strings.Contains(result.Steps[0].Fix, "MICROSOFT_OAUTH_CLIENT_ID") {
		t.Fatalf("testing a connection whose app went: %+v", result)
	}

	// Whose a connection is to be follows the registry: a calendar is a member's own, never the workspace's.
	if c := got["google-calendar"]; !slices.Equal(c.Owners, []string{"member"}) || !slices.Equal(c.Capabilities, []string{"calendar"}) {
		t.Fatalf("a calendar's owners and capabilities: %+v", c)
	}
	rec = a.do(ws, pat, auth.RoleOwner, http.MethodPost, "/connection-requests",
		`{"connector":"google-calendar","owner":"workspace"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"owner":["The owner must be member."]`) {
		t.Fatalf("a calendar asked for as the workspace's: %d %s", rec.Code, rec.Body)
	}

	// The other workspace reads the same server's answer.
	if got, _ := list(other); got["microsoft-calendar"].Available || !got["google-calendar"].Available {
		t.Fatalf("the other workspace's catalog: %+v", got)
	}
}

// A planned connector is listed in its category, the workspace's, "Coming soon", with no settings that would make it
// available, and connecting it is refused, saying why.
func TestPlannedConnectors(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	pat := uuid.NewV7()
	rec := a.do(ws, pat, auth.RoleMember, http.MethodGet, "/connectors?limit=100", "")
	var cs []connectors.Connector
	decode(t, rec, &cs)
	var stripe *connectors.Connector
	for i, c := range cs {
		if c.Category == "" {
			t.Errorf("%s has no category", c.Slug)
		}
		if c.Slug == "stripe" {
			stripe = &cs[i]
		}
	}
	if stripe == nil || !stripe.Planned || stripe.Available || stripe.Category != "payments" ||
		stripe.Unavailable == nil || stripe.Unavailable.Reason != "Coming soon" || len(stripe.Unavailable.Settings) != 0 ||
		!slices.Equal(stripe.Owners, []string{"workspace"}) || stripe.Provider != "none" {
		t.Fatalf("stripe: %+v", stripe)
	}
	rec = a.do(ws, pat, auth.RoleOwner, http.MethodPost, "/connection-requests",
		`{"connector":"stripe","owner":"workspace"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "isn't built yet") {
		t.Fatalf("connecting a planned connector: %d %s", rec.Code, rec.Body)
	}
}
