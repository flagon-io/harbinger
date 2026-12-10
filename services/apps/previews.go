package apps

import (
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/scope"
)

// The previews' sample data: neutral, fixed, and nobody's.
const (
	sampleEmail = "alex@example.com"
	sampleApp   = "Acme Supply assistant"
)

var sampleAt = time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC)

// sampleNote is a note of kind to a workspace's owners and admins, from the samples.
func sampleNote(kind string) managerNote {
	n := managerNote{Kind: kind, App: sampleApp, AppID: uuid.MustParse("019b2b1e-7f3a-7c4d-9e1f-2a3b4c5d6e7f"),
		Workspace: "Acme Supply", Slug: "acme", By: "Alex Doe (" + sampleEmail + ")", At: sampleAt}
	switch kind {
	case noteInstalled, noteRequested:
		n.Scopes = []string{scope.MembersRead}
	case noteUpgrade:
		n.Scopes, n.By = []string{scope.MembersRead, scope.InvitationsRead}, ""
	}
	return n
}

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
		{ID: "app-workspace-left", Name: "App lost a workspace you left",
			Message:     to(departedEmail(mail.PreviewLayout, sampleApp, "Acme Supply", true, sampleAt)),
			Description: "Sent when a person leaves a workspace, or is removed from it, once for each app they'd authorized there."},
		{ID: "app-installed", Name: "App installed on a workspace",
			Message:     to(managerEmail(mail.PreviewLayout, sampleNote(noteInstalled))),
			Description: "Sent to a workspace's owners and admins when an app is installed on it."},
		{ID: "app-install-requested", Name: "App asked for",
			Message:     to(managerEmail(mail.PreviewLayout, sampleNote(noteRequested))),
			Description: "Sent to a workspace's owners and admins when a member asks for an app to be installed."},
		{ID: "app-upgrade-requested", Name: "Installed app asks for more",
			Message:     to(managerEmail(mail.PreviewLayout, sampleNote(noteUpgrade))),
			Description: "Sent to a workspace's owners and admins when a new version of an installed app asks for more than it was granted."},
		{ID: "app-client-secret-created", Name: "New client secret",
			Message:     to(managerEmail(mail.PreviewLayout, sampleNote(noteSecret))),
			Description: "Sent to a workspace's owners and admins when a client secret is made for an app it owns."},
		{ID: "app-signed-out", Name: "App signed out",
			Message:     to(reusedEmail(mail.PreviewLayout, sampleApp, sampleAt)),
			Description: "Sent when a replaced refresh token of an app is used again, and the app is signed out."},
	}
}
