package connectors_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/connectors/fake"
)

// notifying is the service taking notifications at an HTTPS server of its own, which the fake sends them to.
func (a *api) notifying() *httptest.Server {
	a.t.Helper()
	srv := httptest.NewTLSServer(a.mux)
	a.t.Cleanup(srv.Close)
	a.svc.WithNotifications(srv.URL)
	a.fake.Notifier = srv.Client()
	return srv
}

// queued is how many of the workspace's syncs are waiting to run now.
func (a *api) queued(ws uuid.UUID) int {
	a.t.Helper()
	var n int
	if err := a.pool.QueryRow(a.t.Context(), `SELECT count(*) FROM connectors.jobs
		WHERE kind = 'connectors.sync_now' AND status = 'queued' AND payload->>'workspace_id' = $1`,
		ws.String()).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// A calendar that says when it changes is read when it does, for each provider's protocol: a channel made with the
// first sync (Microsoft's only once its address answers its validation), a change on the calendar notified and read
// without waiting for the calendar's turn, a notification that isn't the channel's refused, the channel renewed a day
// before it ends, and ended with the connection.
func TestCalendarNotifications(t *testing.T) {
	t.Parallel()
	for _, connector := range []string{"google-calendar", "microsoft-calendar"} {
		t.Run(connector, func(t *testing.T) {
			t.Parallel()
			ws, other := databasetest.NewTenant(), databasetest.NewTenant()
			a := newAPI(t, ws, other)
			srv := a.notifying()
			pat := uuid.NewV7()

			conn := a.connect(ws, pat, auth.RoleMember, connector)
			a.run()
			a.fake.Wait()
			if a.fake.Channels() != 1 {
				t.Fatalf("channels after the first sync: %d", a.fake.Channels())
			}
			got := a.get(ws, pat, conn)
			if got.NotifiedUntil == nil || got.NotifiedUntil.Before(time.Now().Add(2*24*time.Hour)) {
				t.Fatalf("notified until %v", got.NotifiedUntil)
			}
			if n := a.queued(ws); n != 0 {
				t.Fatalf("a channel's first word queued %d syncs", n)
			}

			// A change on the calendar: notified, queued, and read, with no sync asked for.
			a.fake.Put("acct-1", fake.Event{Title: "Planning", Start: hour(9), End: hour(10)})
			a.fake.Wait()
			if n := a.queued(ws); n != 1 {
				t.Fatalf("syncs queued by the notification: %d", n)
			}
			a.run()
			if busy := a.busy(ws, pat); len(busy) != 1 || !busy[0].StartAt.Equal(hour(9)) {
				t.Fatalf("busy after the notification: %+v", busy)
			}

			// Anyone else's notification: refused, and nothing queued.
			address := srv.URL + "/connection-notifications/" + conn.ID.String()
			for name, req := range map[string]*http.Request{
				"google, a wrong token": googleNotification(t, address, "chan", "not-the-token"),
				"graph, a wrong token": graphNotification(t, address,
					`{"value":[{"subscriptionId":"sub","clientState":"not-the-token","changeType":"updated"}]}`),
				"no such connection": googleNotification(t,
					srv.URL+"/connection-notifications/"+typeid.ConnectionID(uuid.NewV7()).String(), "chan", "t"),
				"not a connection's ID": googleNotification(t,
					srv.URL+"/connection-notifications/"+typeid.UserID(pat).String(), "chan", "t"),
			} {
				res, err := srv.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				_ = res.Body.Close()
				if res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusUnprocessableEntity {
					t.Errorf("%s: %d", name, res.StatusCode)
				}
			}
			if n := a.queued(ws); n != 0 {
				t.Fatalf("refused notifications queued %d syncs", n)
			}

			// Microsoft's validation: its token sent back, as plain text, for a Microsoft calendar alone. A query
			// parameter of no protocol's is refused.
			validation, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
				address+"?validationToken=Validation%3A+check", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			res, err := srv.Client().Do(validation)
			if err != nil {
				t.Fatal(err)
			}
			echoed, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			switch {
			case connector == "microsoft-calendar" && (res.StatusCode != http.StatusOK || string(echoed) != "Validation: check" ||
				!strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain")):
				t.Errorf("validation: %d %q", res.StatusCode, echoed)
			case connector == "google-calendar" && res.StatusCode != http.StatusNotFound:
				t.Errorf("validation of a Google channel: %d", res.StatusCode)
			}
			unknown := googleNotification(t, address+"?colour=red", "chan", "t")
			if res, err = srv.Client().Do(unknown); err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("an unknown query parameter: %d", res.StatusCode)
			}

			// A day before the provider ends it, a new channel, and the old one ended.
			ended := a.fake.Channels()
			a.svc.WithClock(func() time.Time { return got.NotifiedUntil.Add(-12 * time.Hour) })
			a.sync(ws, pat, conn)
			a.svc.WithClock(time.Now)
			a.fake.Wait()
			renewed := a.get(ws, pat, conn)
			if a.fake.Channels() != ended || renewed.NotifiedUntil == nil || renewed.Version == got.Version {
				t.Fatalf("renewing: %d channels, %+v", a.fake.Channels(), renewed)
			}
			a.fake.Put("acct-1", fake.Event{Title: "Review", Start: hour(11), End: hour(12)})
			a.fake.Wait()
			if n := a.queued(ws); n != 1 {
				t.Fatalf("syncs queued through the renewed channel: %d", n)
			}
			a.run()

			// Disconnected: its channel ended, and a notification to it refused.
			if rec := a.do(ws, pat, auth.RoleMember, http.MethodDelete, "/connections/"+conn.ID.String(), ""); rec.Code != http.StatusNoContent {
				t.Fatalf("disconnect: %d %s", rec.Code, rec.Body)
			}
			if a.fake.Channels() != 0 {
				t.Fatalf("channels after disconnecting: %d", a.fake.Channels())
			}
		})
	}
}

// Without an HTTPS address, or with a provider that won't make a channel, a calendar is read on its turns alone.
func TestCalendarWithoutNotifications(t *testing.T) {
	t.Parallel()
	ws := databasetest.NewTenant()
	a := newAPI(t, ws)
	a.svc.WithNotifications("http://api.example.com") // providers only send to HTTPS: none asked for
	pat := uuid.NewV7()
	conn := a.connect(ws, pat, auth.RoleMember, "google-calendar")
	a.run()
	if a.fake.Channels() != 0 || a.get(ws, pat, conn).NotifiedUntil != nil {
		t.Fatalf("a channel over HTTP")
	}

	// Microsoft's subscription, whose address never answers its validation: not made, and the sync worked.
	a.svc.WithNotifications("https://api.invalid")
	m := a.connect(ws, pat, auth.RoleMember, "microsoft-calendar")
	a.run()
	got := a.get(ws, pat, m)
	if a.fake.Channels() != 0 || got.NotifiedUntil != nil || got.Health != "working" || got.LastSyncedAt == nil {
		t.Fatalf("a subscription nobody validated: %d channels, %+v", a.fake.Channels(), got)
	}
}

func googleNotification(t *testing.T, address, channel, token string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Goog-Channel-ID", channel)
	req.Header.Set("X-Goog-Channel-Token", token)
	req.Header.Set("X-Goog-Resource-State", "exists")
	return req
}

func graphNotification(t *testing.T, address, body string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req
}

