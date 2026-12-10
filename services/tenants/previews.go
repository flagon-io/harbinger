package tenants

import (
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/mail"
)

// The previews' sample data: neutral, fixed, and nobody's.
var (
	sampleInvitation = uuid.MustParse("019b0a4e-0000-7000-8000-0000000000b1")
	sampleExpires    = time.Date(2026, time.March, 21, 9, 30, 0, 0, time.UTC)
)

const (
	sampleInvitee   = "sam@example.com"
	sampleWorkspace = "Acme Supply"
	sampleInviter   = "Alex Rivera"
)

// EmailPreviews implements mail.Previewer: every email the service sends, built by the function that sends it.
func (s *Service) EmailPreviews() []mail.Preview {
	invitation := func(inviter string, role auth.Role) mail.Message {
		return invitationMessage(mail.PreviewLayout, InvitationEmail{To: sampleInvitee,
			InvitationID: sampleInvitation, Workspace: sampleWorkspace, Role: role, Inviter: inviter,
			ExpiresAt: sampleExpires})
	}
	domain := func(until time.Time) mail.Message {
		return domainMessage(mail.PreviewLayout, DomainEmail{To: sampleInvitee, Workspace: sampleWorkspace,
			Slug: "acme-supply", Domain: "acme.example", Until: until})
	}
	return []mail.Preview{
		{ID: "domain-failing", Name: "A verified domain's record is gone", Message: domain(sampleExpires),
			Description: "Sent to a workspace's owners when a check first doesn't find a verified domain's record: " +
				"it stops being verified 72 hours later if it's still gone."},
		{ID: "domain-unverified", Name: "A domain is no longer verified", Message: domain(time.Time{}),
			Description: "Sent to a workspace's owners when a verified domain stops being verified: its record gone " +
				"for 72 hours, or another workspace proving the domain while it was gone."},
		{ID: "invitation", Name: "Invitation", Message: invitation(sampleInviter, auth.RoleMember),
			Description: "Sent to the person invited to a workspace, by address or by account, and again each time " +
				"it's resent (POST /workspaces/{workspaceId}/invitations)."},
		{ID: "invitation-unnamed-inviter", Name: "Invitation from someone unnamed",
			Message:     invitation("", auth.RoleAdmin),
			Description: "The same, when the person who invited them hasn't given a name: it says someone did."},
	}
}
