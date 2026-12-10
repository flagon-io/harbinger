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
	sampleToken      = uuid.MustParse("019b0a4e-0000-7000-8000-0000000000b2")
	sampleMade       = time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC)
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
	// An email to a workspace's owners goes through identity, which fills its To: the previews fill a sample.
	domain := func(until time.Time) mail.Message {
		m := domainMessage(mail.PreviewLayout, DomainEmail{Workspace: sampleWorkspace, Slug: "acme-supply",
			Domain: "acme.example", Until: until})
		m.To = "owner@example.com"
		return m
	}
	token := func(expires *time.Time, revoked bool) mail.Message {
		m := accessTokenMessage(mail.PreviewLayout, AccessTokenEmail{Workspace: sampleWorkspace,
			Slug: "acme-supply", TokenID: sampleToken, Name: "Nightly sync", Scopes: []string{"members:read"},
			ExpiresAt: expires, By: sampleInviter + " (alex@example.com)", At: sampleMade, Revoked: revoked})
		m.To = "owner@example.com"
		return m
	}
	recovery := func() mail.Message {
		m := recoveryMessage(mail.PreviewLayout, RecoveryEmail{Workspace: sampleWorkspace, Slug: "acme-supply",
			By: sampleInviter + " (alex@example.com)", At: sampleMade})
		m.To = "owner@example.com"
		return m
	}
	joining := func(enabled bool) mail.Message {
		m := joiningMessage(mail.PreviewLayout, JoiningEmail{Workspace: sampleWorkspace, Slug: "acme-supply",
			Domain: "acme.example", By: sampleInviter + " (alex@example.com)", At: sampleMade, Enabled: enabled})
		m.To = "owner@example.com"
		return m
	}
	expires := sampleMade.Add(90 * 24 * time.Hour)
	return []mail.Preview{
		{ID: "domain-failing", Name: "A verified domain's record is gone", Message: domain(sampleExpires),
			Description: "Sent to a workspace's owners when a check first doesn't find a verified domain's record: " +
				"it stops being verified 72 hours later if it's still gone."},
		{ID: "domain-unverified", Name: "A domain is no longer verified", Message: domain(time.Time{}),
			Description: "Sent to a workspace's owners when a verified domain stops being verified: its record gone " +
				"for 72 hours, or another workspace proving the domain while it was gone."},
		{ID: "domain-joining-enabled", Name: "A domain opened to joining", Message: joining(true),
			Description: "Sent to each of a workspace's owners when one of them lets anyone with a verified address " +
				"at one of its verified domains join it without an invitation " +
				"(PATCH /workspaces/{workspaceId}/domains/{domainId})."},
		{ID: "domain-joining-disabled", Name: "A domain closed to joining", Message: joining(false),
			Description: "Sent to each of a workspace's owners when one of them stops it."},
		{ID: "access-token-made", Name: "Workspace access token made", Message: token(&expires, false),
			Description: "Sent to each of a workspace's owners, whoever made it among them, when one of its access " +
				"tokens is made (POST /workspaces/{workspaceId}/access-tokens)."},
		{ID: "access-token-made-never-expires", Name: "Workspace access token made, never expiring",
			Message:     token(nil, false),
			Description: "The same, for a token made with no expiration: it warns that one that never expires is a risk."},
		{ID: "access-token-revoked", Name: "Workspace access token revoked", Message: token(&expires, true),
			Description: "Sent to each of a workspace's owners when one of its access tokens is revoked " +
				"(DELETE /workspaces/{workspaceId}/access-tokens/{accessTokenId})."},
		{ID: "sso-recovery-code-used", Name: "A recovery code was used", Message: recovery(),
			Description: "Sent to each of a workspace's owners when an owner uses one of their recovery codes to reach " +
				"a workspace that requires single sign-on without it (POST /sso-recovery-sessions)."},
		{ID: "invitation", Name: "Invitation", Message: invitation(sampleInviter, auth.RoleMember),
			Description: "Sent to the person invited to a workspace, by address or by account, and again each time " +
				"it's resent (POST /workspaces/{workspaceId}/invitations)."},
		{ID: "invitation-unnamed-inviter", Name: "Invitation from someone unnamed",
			Message:     invitation("", auth.RoleAdmin),
			Description: "The same, when the person who invited them hasn't given a name: it says someone did."},
	}
}
