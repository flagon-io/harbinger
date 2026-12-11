package messaging_test

import (
	"net/http"
	"testing"

	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/messaging"
)

// The demo's senders and templates are seeded once: seeding again, in either mode, leaves them, and what someone
// changed, as they are. A seeded reminder sends.
func TestSeeder(t *testing.T) {
	t.Parallel()
	a := newAPI(t, nil)
	ws := databasetest.NewTenant()
	sd := a.svc.Seeder(seed.Workspace{ID: typeid.WorkspaceID(ws), Slug: "seeded"}, seed.DemoSenders,
		seed.DemoTemplates)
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
	a.agree(ws, "+14155550123")
	m := a.send(ws, `{"channel":"sms","to":"+14155550123","template":"appointment_reminder",
		"variables":{"date":"Thursday","window":"9 and 11"},"time_zone":"America/New_York"}`)
	if m.State != messaging.StateDelivered {
		t.Errorf("a seeded reminder: %s %s", m.State, reason(m))
	}
}
