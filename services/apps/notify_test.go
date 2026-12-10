package apps

import (
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/mail"
)

// Each email about an app's access is built on its own, from its app's name and the moment, leaving To to identity.
func TestEmails(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 3, 14, 9, 26, 0, 0, time.UTC)
	scopes := []string{"user:read", "workspaces:read"}
	for name, m := range map[string]mail.Message{
		"granted": grantedEmail(mail.PreviewLayout, "A coding agent", scopes, at),
		"grown":   grownEmail(mail.PreviewLayout, "A coding agent", scopes, at),
		"reused":  reusedEmail(mail.PreviewLayout, "A coding agent", at),
		"removed": removedEmail(mail.PreviewLayout, "A coding agent", "Acme Supply", at),
	} {
		if m.To != "" || m.Subject == "" || !strings.Contains(m.Text, `"A coding agent"`) ||
			!strings.Contains(m.Text, "Saturday 14 March 2026 at 09:26 UTC") {
			t.Errorf("%s: %+v", name, m)
		}
		if name == "removed" && !strings.Contains(m.Text, `"Acme Supply"`) {
			t.Errorf("removed doesn't name the workspace: %s", m.Text)
		}
		if (name == "granted" || name == "grown") && !strings.Contains(m.Text, "user:read, workspaces:read") {
			t.Errorf("%s doesn't list the scopes: %s", name, m.Text)
		}
		if !strings.Contains(m.HTML, "A coding agent") || !strings.Contains(m.HTML, "Saturday 14 March 2026") {
			t.Errorf("%s's HTML doesn't say what its text does", name)
		}
	}
}

// An app names itself, so its name is only ever text in an email's HTML.
func TestEmailsEscapeTheAppsName(t *testing.T) {
	t.Parallel()
	name := `<script>alert("x")</script><img src=x onerror=alert(1)>`
	at := time.Date(2026, 3, 14, 9, 26, 0, 0, time.UTC)
	for _, m := range []mail.Message{grantedEmail(mail.PreviewLayout, name, nil, at),
		grownEmail(mail.PreviewLayout, name, nil, at), reusedEmail(mail.PreviewLayout, name, at),
		removedEmail(mail.PreviewLayout, name, name, at)} {
		if strings.Contains(m.HTML, "<script>") || strings.Contains(m.HTML, "<img src=x") ||
			!strings.Contains(m.HTML, "&lt;script&gt;") {
			t.Errorf("%q: the app's name isn't escaped", m.Subject)
		}
	}
}
