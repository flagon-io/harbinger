package messaging_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/messaging"
)

// The demo's senders, templates and messages are seeded once: seeding again, in either mode, leaves them, and what
// someone changed, as they are. The messages are as sending left them, delivered or failed, in their workspace alone.
// A seeded reminder sends.
func TestSeeder(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws, other := databasetest.NewTenant(), databasetest.NewTenant()
	today := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	want := seed.DemoMessages(today, seed.DemoJobs(today))
	sd := a.svc.Seeder(seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"}, seed.DemoSenders,
		seed.DemoTemplates, func() []seed.Message { return want })
	for _, mode := range []seed.Mode{seed.Missing, seed.Reset, seed.Missing} {
		if err := sd.Seed(t.Context(), mode, nil); err != nil {
			t.Fatalf("seeding (%s): %v", mode, err)
		}
	}
	senders := decode[[]messaging.Sender](t, a.do(ws, http.MethodGet, "/message-senders", ""))
	templates := decode[[]messaging.Template](t, a.do(ws, http.MethodGet, "/message-templates", ""))
	if len(senders) != len(seed.DemoSenders) || !senders[0].IsDefault || !senders[1].IsDefault ||
		len(templates) != len(seed.DemoTemplates) {
		t.Fatalf("seeded %d senders, %d templates", len(senders), len(templates))
	}
	got := decode[[]messaging.Message](t, a.do(ws, http.MethodGet, "/messages?limit=100", ""))
	if len(got) != len(want) {
		t.Fatalf("%d messages, want %d", len(got), len(want))
	}
	states := map[string]int{}
	for _, m := range got {
		states[m.State]++
		if m.SentAt == nil || m.SentAt.After(today) {
			t.Errorf("%s: sent at %v", m.ID, m.SentAt)
		}
	}
	if states[messaging.StateFailed] == 0 || states[messaging.StateDelivered]+states[messaging.StateFailed] != len(want) {
		t.Errorf("states %v", states)
	}
	if got := decode[[]messaging.Message](t, a.do(other, http.MethodGet, "/messages", "")); len(got) != 0 {
		t.Errorf("another workspace sees %d messages", len(got))
	}
	a.agree(ws, "+14155550123")
	m := a.send(ws, `{"channel":"sms","to":"+14155550123","template":"appointment_reminder",
		"variables":{"date":"Thursday","window":"9 and 11"},"time_zone":"America/New_York"}`)
	if m.State != messaging.StateDelivered {
		t.Errorf("a seeded reminder: %s %s", m.State, reason(m))
	}
}
