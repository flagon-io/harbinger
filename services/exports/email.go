package exports

import (
	"strconv"
	"time"

	"github.com/flagon-io/harbinger/internal/mail"
)

// ReadyEmail is what the email to the owner who asked for an export says once it's ready: plain values, so a
// preview builds it from sample data.
type ReadyEmail struct {
	Workspace string
	Slug      string
	Rows      int64
	Kinds     int
	Size      int64
	Expires   time.Time
}

// FailedEmail is what the email says when an export couldn't be made.
type FailedEmail struct {
	Workspace string
	Slug      string
	At        time.Time // when it was asked for
}

// settingsPage is where a workspace's exports are, in the app.
func settingsPage(slug string) string { return "/" + slug + "/settings/export" }

// readyMessage is the email telling the owner who asked that the workspace's export is ready, and until when. Never
// the link to the archive itself: the page makes one, for an owner signed in, each time it's downloaded. Its To is
// identity's to fill.
func readyMessage(l mail.Layout, e ReadyEmail) mail.Message {
	until := e.Expires.UTC().Format("Monday 2 January 2006 at 15:04 UTC")
	return l.Compose("", "Your export of "+e.Workspace+" is ready", mail.Email{
		Preheader: "Download it by " + until + ".",
		Blocks: []mail.Block{
			mail.Heading("Your export is ready"),
			mail.Paragraph("Everything the workspace " + e.Workspace + " holds is in one archive, ready to download " +
				"until " + until + ", when it's deleted. Each kind of record is in it twice, as JSON and as CSV, " +
				"with a manifest naming them."),
			mail.Details(mail.Row{Label: "Workspace", Value: e.Workspace},
				mail.Row{Label: "Kinds of record", Value: strconv.Itoa(e.Kinds)},
				mail.Row{Label: "Records", Value: strconv.FormatInt(e.Rows, 10)},
				mail.Row{Label: "Size", Value: size(e.Size)},
				mail.Row{Label: "Available until", Value: until}),
			mail.Button("Download the export", settingsPage(e.Slug)),
			mail.Note("Only the workspace's owners can download it, signed in. If you didn't ask for it, review the " +
				"workspace's security log: it names who did."),
		},
		Reason: "You got this email because you asked for an export of the workspace " + e.Workspace +
			" on Harbinger.",
	})
}

// failedMessage is the email telling the owner who asked that the export couldn't be made.
func failedMessage(l mail.Layout, e FailedEmail) mail.Message {
	return l.Compose("", "Your export of "+e.Workspace+" couldn't be made", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("Your export couldn't be made"),
			mail.Paragraph("The export of the workspace " + e.Workspace + " you asked for on " +
				e.At.UTC().Format("Monday 2 January 2006 at 15:04 UTC") + " failed, after trying more than once. " +
				"Nothing in the workspace changed. Ask for another; if it fails too, tell support."),
			mail.Button("Ask for another export", settingsPage(e.Slug)),
		},
		Reason: "You got this email because you asked for an export of the workspace " + e.Workspace +
			" on Harbinger.",
	})
}

// size is a number of bytes as people read it.
func size(n int64) string {
	switch {
	case n >= 1<<30:
		return strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64) + " GB"
	case n >= 1<<20:
		return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
	case n >= 1<<10:
		return strconv.FormatFloat(float64(n)/(1<<10), 'f', 1, 64) + " KB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

// EmailPreviews implements mail.Previewer: every email the service sends, built by the function that sends it.
func (s *Service) EmailPreviews() []mail.Preview {
	at := time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC)
	ready := readyMessage(mail.PreviewLayout, ReadyEmail{Workspace: "Acme Supply", Slug: "acme-supply", Rows: 18240,
		Kinds: 17, Size: 3_482_113, Expires: at.Add(Keep)})
	ready.To = "owner@example.com"
	failed := failedMessage(mail.PreviewLayout, FailedEmail{Workspace: "Acme Supply", Slug: "acme-supply", At: at})
	failed.To = "owner@example.com"
	return []mail.Preview{
		{ID: "export-ready", Name: "A workspace's export is ready", Message: ready,
			Description: "Sent to the owner who asked for an export of everything a workspace holds " +
				"(POST /workspaces/{workspaceId}/exports), once its archive is ready to download."},
		{ID: "export-failed", Name: "A workspace's export failed", Message: failed,
			Description: "Sent to the owner who asked, when the export couldn't be made after trying more than once."},
	}
}
