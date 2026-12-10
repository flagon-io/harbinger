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
		"granted":  grantedEmail(mail.PreviewLayout, "A coding agent", scopes, at),
		"grown":    grownEmail(mail.PreviewLayout, "A coding agent", scopes, at),
		"reused":   reusedEmail(mail.PreviewLayout, "A coding agent", at),
		"removed":  removedEmail(mail.PreviewLayout, "A coding agent", "Acme Supply", at),
		"left":     departedEmail(mail.PreviewLayout, "A coding agent", "Acme Supply", true, at),
		"departed": departedEmail(mail.PreviewLayout, "A coding agent", "Acme Supply", false, at),
	} {
		if m.To != "" || m.Subject == "" || !strings.Contains(m.Text, `"A coding agent"`) ||
			!strings.Contains(m.Text, "Saturday 14 March 2026 at 09:26 UTC") {
			t.Errorf("%s: %+v", name, m)
		}
		if (name == "removed" || name == "left" || name == "departed") && !strings.Contains(m.Text, `"Acme Supply"`) {
			t.Errorf("%s doesn't name the workspace: %s", name, m.Text)
		}
		if name == "left" && !strings.Contains(m.Text, "You left") ||
			name == "departed" && !strings.Contains(m.Text, "You were removed from") {
			t.Errorf("%s doesn't say how they went: %s", name, m.Text)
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
		removedEmail(mail.PreviewLayout, name, name, at), departedEmail(mail.PreviewLayout, name, name, false, at),
		managerEmail(mail.PreviewLayout, managerNote{Kind: noteSecret, App: name, Workspace: name, At: at})} {
		if strings.Contains(m.HTML, "<script>") || strings.Contains(m.HTML, "<img src=x") ||
			!strings.Contains(m.HTML, "&lt;script&gt;") {
			t.Errorf("%q: the app's name isn't escaped", m.Subject)
		}
	}
}

// What a workspace's owners and admins are told of an app: its name, the workspace's, who did it when someone did,
// what it asks for, and a link to the workspace's page about it.
func TestManagerEmails(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]struct{ subject, link string }{
		noteInstalled: {"An app was installed on Acme Supply", "/acme/settings/installed-apps"},
		noteRequested: {"Someone asked for an app on Acme Supply", "/acme/settings/installed-apps"},
		noteUpgrade:   {"An installed app asks Acme Supply for more", "/acme/settings/installed-apps"},
		noteSecret:    {"A new client secret for " + sampleApp, "/acme/settings/apps/app_"},
	} {
		n := sampleNote(kind)
		m := managerEmail(mail.PreviewLayout, n)
		if m.To != "" || m.Subject != want.subject || !strings.Contains(m.Text, `"`+sampleApp+`"`) ||
			!strings.Contains(m.Text, want.link) || !strings.Contains(m.Text, "Saturday 14 March 2026 at 09:30 UTC") {
			t.Errorf("%s: %+v", kind, m)
		}
		if strings.Contains(m.Text, sampleEmail) != (n.By != "") {
			t.Errorf("%s: names who did it, though nobody did, or doesn't though someone did: %s", kind, m.Text)
		}
		if len(n.Scopes) > 0 && !strings.Contains(m.Text, strings.Join(n.Scopes, ", ")) {
			t.Errorf("%s doesn't list the scopes: %s", kind, m.Text)
		}
	}
}
