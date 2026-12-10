package connectors_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/services/connectors"
	"github.com/flagon-io/harbinger/services/connectors/fake"
)

// importer stands in for Contacts' client: it keeps what it's handed.
type importer struct {
	mu  sync.Mutex
	got []connectors.ImportedContact
}

func (i *importer) ImportContacts(_ context.Context, _, _ uuid.UUID,
	cs []connectors.ImportedContact) (connectors.ImportResult, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.got = append(i.got, cs...)
	return connectors.ImportResult{Created: len(cs) - 1, Matched: 1}, nil
}

// The test provider: listed only when on, labeled, connected with no account, and everything from it marked as test
// data; beside a real connection, which disconnecting it leaves alone.
func TestTestProvider(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	owner, pat := uuid.NewV7(), uuid.NewV7()

	slugs := func() map[string]connectors.Connector {
		rec := a.do(ws, pat, auth.RoleMember, http.MethodGet, "/connectors", "")
		var list []connectors.Connector
		decode(t, rec, &list)
		out := map[string]connectors.Connector{}
		for _, c := range list {
			out[c.Slug] = c
		}
		return out
	}
	if _, listed := slugs()["test-calendar"]; listed {
		t.Fatal("a test connector is listed with test providers off")
	}
	a.svc.WithTestProviders(true)
	got := slugs()
	if c := got["test-calendar"]; !c.Test || !c.Available || c.Unavailable != nil || c.Provider != "test" || got["google-calendar"].Test {
		t.Fatalf("catalog: %+v", got)
	}

	genuine := a.connect(ws, pat, auth.RoleMember, "google-calendar")
	test := a.connect(ws, pat, auth.RoleMember, "test-calendar")
	a.run()
	var fromTest int
	for _, b := range a.busy(ws, pat) {
		if b.ConnectionID == test.ID {
			fromTest++
			if !b.Test {
				t.Fatalf("a test busy time isn't marked: %+v", b)
			}
		}
	}
	if fromTest == 0 {
		t.Fatal("the test calendar's made-up events weren't read")
	}
	rec := a.do(ws, pat, auth.RoleMember, http.MethodPost, "/connections/"+test.ID.String()+"/tests", "")
	var result connectors.ConnectionTest
	decode(t, rec, &result)
	if !result.Passed {
		t.Fatalf("test provider's test: %s", rec.Body)
	}
	version := http.Header{"If-Match": {`"` + strconv.FormatInt(a.get(ws, pat, test).Version, 10) + `"`}}
	if rec := a.do(ws, pat, auth.RoleMember, http.MethodDelete, "/connections/"+test.ID.String(), "", version); rec.Code != http.StatusNoContent {
		t.Fatalf("disconnecting the test: %d %s", rec.Code, rec.Body)
	}
	if got := a.get(ws, pat, genuine); got.Health != "working" {
		t.Fatalf("the real connection after the test one went: %+v", got)
	}

	// Contacts from it: previewed, marked as test data, the empty and the duplicate skipped, then imported.
	imp := &importer{}
	a.svc.WithContacts(imp)
	contacts := a.connect(ws, owner, auth.RoleOwner, "test-contacts")
	rec = a.do(ws, pat, auth.RoleMember, http.MethodPost, "/connections/"+contacts.ID.String()+"/contact-imports", `{"dry_run":true}`)
	if rec.Code != http.StatusNotFound { // the workspace's connections are its owners' and admins' to see
		t.Fatalf("a member importing: %d", rec.Code)
	}
	rec = a.do(ws, owner, auth.RoleOwner, http.MethodPost, "/connections/"+contacts.ID.String()+"/contact-imports", `{"dry_run":true}`)
	var preview connectors.ContactImport
	decode(t, rec, &preview)
	if rec.Code != http.StatusOK || !preview.DryRun || !preview.Test || preview.Read != 12 || preview.Importable != 10 ||
		preview.SkippedEmpty != 1 || preview.SkippedDuplicates != 1 || len(preview.Sample) != 10 || len(imp.got) != 0 {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(ws, owner, auth.RoleOwner, http.MethodPost, "/connections/"+contacts.ID.String()+"/contact-imports", `{"dry_run":false}`)
	var done connectors.ContactImport
	decode(t, rec, &done)
	if rec.Code != http.StatusOK || done.DryRun || done.Created != 9 || done.Matched != 1 || len(imp.got) != 10 ||
		!imp.got[0].Test || imp.got[0].Source != "test-contacts" {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
}

// Access is refreshed before it expires; a grant ended at the provider asks the person to connect again, in words,
// and connecting again renews the same connection.
func TestRefreshAndReconnect(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	a.fake.TokenLifetime = time.Minute // inside the refresh margin: every use refreshes
	pat := uuid.NewV7()
	conn := a.connect(ws, pat, auth.RoleMember, "google-calendar")
	a.run()
	refreshes := func() int {
		n := 0
		for _, r := range a.fake.Requests {
			if r == "POST /google/token" {
				n++
			}
		}
		return n
	}
	before := refreshes()
	a.sync(ws, pat, conn)
	if refreshes() <= before {
		t.Fatal("an access token about to expire wasn't refreshed")
	}

	a.fake.RevokeAccount("acct-1")
	a.sync(ws, pat, conn)
	got := a.get(ws, pat, conn)
	if got.Health != "reconnect" || got.LastError == nil || !strings.Contains(*got.LastError, "Connect it again") {
		t.Fatalf("after revoking: %+v", got)
	}
	rec := a.do(ws, pat, auth.RoleMember, http.MethodPost, "/connections/"+conn.ID.String()+"/tests", "")
	var test connectors.ConnectionTest
	decode(t, rec, &test)
	if test.Passed || len(test.Steps) == 0 || test.Steps[0].Status != "passed" || test.Steps[1].Status != "failed" ||
		test.Steps[1].Fix == "" {
		t.Fatalf("test after revoking: %s", rec.Body)
	}

	a.fake = reapprove(a.fake)
	again := a.connectAgain(ws, pat, conn)
	if again.ID != conn.ID || again.Health != "working" {
		t.Fatalf("connected again: %+v", again)
	}
}

// reapprove is the fake with the account's grants working again, as a fresh consent makes them.
func reapprove(f *fake.Fake) *fake.Fake {
	f.Unrevoke("acct-1")
	return f
}

func (a *api) connectAgain(ws, user uuid.UUID, c connectors.Connection) connectors.Connection {
	a.t.Helper()
	return a.connectBody(ws, user, auth.RoleMember,
		`{"connector":"`+c.Connector+`","connection_id":"`+c.ID.String()+`"}`)
}

// The changes feed: every change to a connection, a tombstone included, after a cursor, for a client keeping its own
// copy; members see their own, and another workspace's never.
func TestConnectionChanges(t *testing.T) {
	t.Parallel()
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	a := newAPI(t, ws, other)
	pat, sam := uuid.NewV7(), uuid.NewV7()
	mine := a.connect(ws, pat, auth.RoleMember, "google-calendar")
	a.connect(ws, sam, auth.RoleMember, "microsoft-calendar")
	a.connect(other, pat, auth.RoleMember, "google-calendar")

	feed := func(user uuid.UUID, role auth.Role, cursor string) ([]connectors.Connection, string) {
		rec := a.do(ws, user, role, http.MethodGet, "/connections/changes?cursor="+cursor, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("feed: %d %s", rec.Code, rec.Body)
		}
		var out []connectors.Connection
		decode(t, rec, &out)
		link := rec.Header().Get("Link")
		start, end := strings.Index(link, "<"), strings.Index(link, ">")
		if start < 0 || end < start || !strings.HasSuffix(link, `rel="next"`) {
			t.Fatalf("a feed's page names where to ask next: %q", link)
		}
		next, err := url.Parse(link[start+1 : end])
		if err != nil {
			t.Fatal(err)
		}
		return out, next.Query().Get("cursor")
	}
	// settled is the feed once it has n changes: a change shows once every transaction older than it has ended, on the
	// whole database server, so another's open transaction can hold it back a moment.
	settled := func(user uuid.UUID, role auth.Role, cursor string, n int) ([]connectors.Connection, string) {
		deadline := time.Now().Add(10 * time.Second)
		for {
			out, next := feed(user, role, cursor)
			if len(out) >= n || time.Now().After(deadline) {
				return out, next
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	// An owner's feed is the workspace's integrations and their own accounts: never a member's own.
	boss := uuid.NewV7()
	integration := a.connect(ws, boss, auth.RoleOwner, "google-contacts")
	all, _ := settled(boss, auth.RoleOwner, "", 1)
	if len(all) != 1 || all[0].ID != integration.ID {
		t.Fatalf("an owner's feed: %+v", all)
	}
	if rec := a.do(ws, boss, auth.RoleOwner, http.MethodGet, "/connections/"+mine.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("an owner reading a member's own account: %d", rec.Code)
	}
	if rec := a.do(ws, boss, auth.RoleOwner, http.MethodGet, "/connections", ""); !strings.Contains(rec.Body.String(), integration.ID.String()) ||
		strings.Contains(rec.Body.String(), mine.ID.String()) {
		t.Fatalf("an owner's list: %s", rec.Body)
	}
	own, cursor := settled(pat, auth.RoleMember, "", 1)
	if len(own) != 1 || own[0].ID != mine.ID {
		t.Fatalf("a member's feed: %+v", own)
	}
	if rest, next := feed(pat, auth.RoleMember, cursor); len(rest) != 0 || next != cursor {
		t.Fatalf("nothing new: %+v %s", rest, next)
	}
	rec := a.do(ws, pat, auth.RoleMember, http.MethodGet, "/connections/"+mine.ID.String(), "")
	if want := `"` + strconv.FormatInt(a.get(ws, pat, mine).Version, 10) + `"`; rec.Header().Get("ETag") != want {
		t.Fatalf("a connection's ETag is its version: %q, want %s", rec.Header().Get("ETag"), want)
	}
	version := http.Header{"If-Match": {`"` + strconv.FormatInt(a.get(ws, pat, mine).Version, 10) + `"`}}
	if rec := a.do(ws, pat, auth.RoleMember, http.MethodDelete, "/connections/"+mine.ID.String(), "", version); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	gone, _ := settled(pat, auth.RoleMember, cursor, 1)
	if len(gone) != 1 || gone[0].DeletedAt == nil || gone[0].Health != "disconnected" {
		t.Fatalf("the tombstone: %+v", gone)
	}
	if rec := a.do(ws, pat, auth.RoleMember, http.MethodGet, "/connections/changes?cursor=nonsense", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a bad cursor: %d", rec.Code)
	}
}
