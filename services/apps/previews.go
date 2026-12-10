package apps

import (
	"time"

	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The previews' sample data: neutral, fixed, and nobody's.
const (
	sampleEmail = "alex@example.com"
	sampleApp   = "Acme Supply assistant"
)

var sampleAt = time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC)

// EmailPreviews implements mail.Previewer: every email the service sends, built by the function that sends it. The
// service never learns an address: identity fills To when it sends one, so the previews fill a sample.
func (s *Service) EmailPreviews() []mail.Preview {
	to := func(m mail.Message) mail.Message { m.To = sampleEmail; return m }
	return []mail.Preview{
		{ID: "app-access-granted", Name: "App access granted",
			Message:     to(grantedEmail(mail.PreviewLayout, sampleApp, []string{scope.UserRead, scope.WorkspacesRead}, sampleAt)),
			Description: "Sent when a person first authorizes an app to act as them."},
		{ID: "app-access-grown", Name: "App access grew",
			Message: to(grownEmail(mail.PreviewLayout, sampleApp, []string{scope.UserRead, scope.WorkspacesRead, scope.WorkspacesWrite},
				sampleAt)),
			Description: "Sent when a person authorizes an app they'd already authorized to do more."},
		{ID: "app-workspace-removed", Name: "App removed from a workspace",
			Message:     to(removedEmail(mail.PreviewLayout, sampleApp, "Acme Supply", sampleAt)),
			Description: "Sent when a workspace's owner or admin takes the workspace from an app a member authorized."},
		{ID: "app-signed-out", Name: "App signed out",
			Message:     to(reusedEmail(mail.PreviewLayout, sampleApp, sampleAt)),
			Description: "Sent when a replaced refresh token of an app is used again, and the app is signed out."},
	}
}
