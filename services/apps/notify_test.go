package apps

import (
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/mail"
)

// Each email about an app's access is built on its own, from its app's name and the moment, leaving To to identity.
func TestEmails(t *testing.T) {
	at := time.Date(2026, 3, 14, 9, 26, 0, 0, time.UTC)
	scopes := []string{"user:read", "workspaces:read"}
	for name, m := range map[string]mail.Message{
		"granted": grantedEmail("A coding agent", scopes, at),
		"grown":   grownEmail("A coding agent", scopes, at),
		"reused":  reusedEmail("A coding agent", at),
	} {
		if m.To != "" || m.Subject == "" || !strings.Contains(m.Text, `"A coding agent"`) ||
			!strings.Contains(m.Text, "Saturday 14 March 2026 at 09:26 UTC") {
			t.Errorf("%s: %+v", name, m)
		}
		if name != "reused" && !strings.Contains(m.Text, "user:read, workspaces:read") {
			t.Errorf("%s doesn't list the scopes: %s", name, m.Text)
		}
	}
}
