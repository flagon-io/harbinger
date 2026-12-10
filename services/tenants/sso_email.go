package tenants

import (
	"time"

	"github.com/flagon-io/harbinger/internal/mail"
)

// RecoveryEmail is what the email to a workspace's owners about a recovery code used says: plain values, so a preview
// builds it from sample data.
type RecoveryEmail struct {
	Workspace string
	Slug      string
	By        string // who used it (describe)
	At        time.Time
}

// recoveryMessage is the email telling a workspace's owner that an owner used a recovery code to reach it without its
// single sign-on. Its To is identity's to fill.
func recoveryMessage(l mail.Layout, e RecoveryEmail) mail.Message {
	return l.Compose("", "A recovery code was used in "+e.Workspace, mail.Email{
		Blocks: []mail.Block{
			mail.Heading("A recovery code was used"),
			mail.Paragraph("An owner of the workspace " + e.Workspace + " used one of their recovery codes to reach it " +
				"without its single sign-on, for the next hour: what an owner does when the identity provider fails " +
				"them."),
			mail.Details(mail.Row{Label: "Workspace", Value: e.Workspace}, mail.Row{Label: "By", Value: e.By},
				mail.Row{Label: "When", Value: when(e.At)}),
			mail.Paragraph("If you expected this, there's nothing more to do. If not, review the workspace's single " +
				"sign-on and its security log, and ask whoever used it why."),
			mail.Button("Review single sign-on", "/"+e.Slug+"/settings/security"),
		},
		Reason: ownerReason(e.Workspace),
	})
}
