package tenants

import (
	"time"

	"github.com/flagon-io/harbinger/internal/mail"
)

// JoiningEmail is what the email to a workspace's owners about joining at one of its verified domains says: plain
// values, so a preview builds it from sample data.
type JoiningEmail struct {
	Workspace, Slug, Domain string
	By                      string // who changed it (describe)
	At                      time.Time
	// Enabled is whether people at the domain may join now.
	Enabled bool
}

// joiningMessage is the email telling a workspace's owner that one of them opened a verified domain to joining, or
// closed it. Its To is identity's to fill.
func joiningMessage(l mail.Layout, e JoiningEmail) mail.Message {
	details := mail.Details(mail.Row{Label: "Workspace", Value: e.Workspace}, mail.Row{Label: "Domain", Value: e.Domain},
		mail.Row{Label: "By", Value: e.By}, mail.Row{Label: "When", Value: when(e.At)})
	button := mail.Button("See your domains", "/"+e.Slug+"/settings/domains")
	if !e.Enabled {
		return l.Compose("", "People at "+e.Domain+" no longer join "+e.Workspace+" on their own", mail.Email{
			Blocks: []mail.Block{
				mail.Heading("Joining at " + e.Domain + " is off"),
				mail.Paragraph("An owner of " + e.Workspace + " stopped letting people with a verified address at " +
					e.Domain + " join it without an invitation. Whoever joined that way is still a member."),
				details,
				button,
			},
			Reason: ownerReason(e.Workspace),
		})
	}
	return l.Compose("", "People at "+e.Domain+" can now join "+e.Workspace, mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Anyone at " + e.Domain + " can join"),
			mail.Paragraph("An owner of " + e.Workspace + " let anyone with a verified address at " + e.Domain +
				", or a name under it, join it as a member without an invitation."),
			details,
			mail.Paragraph("If you expected this, there's nothing more to do. If not, turn it off on your domains, " +
				"and review the workspace's members and its security log."),
			button,
		},
		Reason: ownerReason(e.Workspace),
	})
}
