package apps

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// What a workspace's owners and admins hear of the apps that reach it (docs/engineering/apps.md#the-security-log): an
// app installed on it, a request for one or for more than an installed app was granted, and a new client secret for
// an app it owns. Each is security mail, sent through identity to each of them once what it tells of has committed:
// it stands whether or not the email goes, and a miss is logged. So no admin, nor anyone who got into an owner's or
// admin's account, can let an app in, or take one of its secrets, unnoticed.

// managerNote is what an email to a workspace's owners and admins says: plain values, so a preview builds it from
// sample data.
type managerNote struct {
	// Kind is which: noteInstalled, noteRequested, noteUpgrade or noteSecret.
	Kind string
	// App is the app's name, and AppID its ID, for a secret's link.
	App   string
	AppID uuid.UUID
	// Workspace is the workspace's name, and Slug its address, for the link to its page.
	Workspace, Slug string
	// By is who did it, as describe names them: empty for the app itself, publishing a version that asks for more.
	By string
	// Scopes are what the app asks of the workspace, or holds there once installed.
	Scopes []string
	At     time.Time
}

// The kinds of note.
const (
	noteInstalled = "installed"
	noteRequested = "requested"
	noteUpgrade   = "upgrade"
	noteSecret    = "secret"
)

// managerEmail is the email to a workspace's owners and admins saying what n says. Its To is identity's to fill.
func managerEmail(l mail.Layout, n managerNote) mail.Message {
	const reason = "You got this email because you're an owner or admin of a Harbinger workspace, and it's about " +
		"an app that reaches it."
	base := "/" + url.PathEscape(n.Slug) + "/settings"
	rows := []mail.Row{{Label: "App", Value: n.App}, {Label: "Workspace", Value: n.Workspace}}
	if n.By != "" {
		rows = append(rows, mail.Row{Label: "By", Value: n.By})
	}
	if len(n.Scopes) > 0 {
		label := "Asks for"
		if n.Kind == noteInstalled {
			label = "It can"
		}
		rows = append(rows, mail.Row{Label: label, Value: strings.Join(n.Scopes, ", ")})
	}
	rows = append(rows, mail.Row{Label: "When", Value: when(n.At)})
	var subject, heading, what, next, button, href string
	switch n.Kind {
	case noteInstalled:
		subject, heading = "An app was installed on "+n.Workspace, "An app was installed"
		what = "\"" + n.App + "\" was installed on \"" + n.Workspace + "\". It can act in the workspace as " +
			"itself, within what was accepted."
		next = "If this wasn't expected, uninstall it, and ask who installed it why."
		button, href = "Review installed apps", base+"/installed-apps"
	case noteRequested:
		subject, heading = "Someone asked for an app on "+n.Workspace, "An app was asked for"
		what = "A member asked for \"" + n.App + "\" to be installed on \"" + n.Workspace + "\". It waits for an " +
			"owner or admin to approve or decline it."
		next = "Nothing is installed until one of you approves it."
		button, href = "Review the request", base+"/installed-apps"
	case noteUpgrade:
		subject, heading = "An installed app asks "+n.Workspace+" for more", "An app asks for more"
		what = "A new version of \"" + n.App + "\" asks \"" + n.Workspace + "\" for more than it was granted. " +
			"Until an owner or admin accepts it, the app keeps what it has."
		next = "Review what it asks for, then accept or decline it."
		button, href = "Review the request", base+"/installed-apps"
	default: // noteSecret
		subject, heading = "A new client secret for "+n.App, "A new client secret"
		what = "A client secret was made for \"" + n.App + "\", an app \"" + n.Workspace + "\" owns. Whoever " +
			"holds it can sign in as the app."
		next = "If this wasn't expected, revoke it in the app's settings."
		button, href = "Review the app", base+"/apps/"+typeid.AppID(n.AppID).String()
	}
	return l.Compose("", subject, mail.Email{
		Blocks: []mail.Block{
			mail.Heading(heading),
			mail.Paragraph(what),
			mail.Details(rows...),
			mail.Paragraph(next),
			mail.Button(button, href),
		},
		Reason: reason,
	})
}

// tellManagers emails each of the workspace's owners and admins the note, its workspace's name and address filled
// from tenants' roster, and by, when it isn't zero, named as identity knows them. Sent once what it tells of has
// committed; a miss is logged.
func (s *Service) tellManagers(ctx context.Context, workspace, by uuid.UUID, n managerNote) {
	if s.teller == nil || s.members == nil {
		return
	}
	err := func() error {
		roster, err := s.members.Roster(ctx, workspace)
		if err != nil {
			return err
		}
		n.Workspace, n.Slug, n.At = roster.Name, roster.Slug, time.Now()
		if by != uuid.Nil() {
			people, err := s.teller.People(ctx, []uuid.UUID{by})
			if err != nil {
				return err
			}
			n.By = describe(people[by])
		}
		m := managerEmail(s.layout, n)
		for _, manager := range roster.Managers {
			if err := s.teller.Tell(ctx, manager.UUID(), m); err != nil {
				slog.ErrorContext(ctx, "telling a workspace's owners and admins of an app", "note", n.Kind,
					"error", err.Error())
			}
		}
		return nil
	}()
	if err != nil {
		slog.ErrorContext(ctx, "telling a workspace's owners and admins of an app", "note", n.Kind,
			"error", err.Error())
	}
}

// describe is a person as an email to their workspace's owners and admins names them: their name and address, or the
// address alone; "Someone" when identity knows nothing of them.
func describe(p Person) string {
	switch {
	case p.Name != nil && p.Email != "":
		return *p.Name + " (" + p.Email + ")"
	case p.Email != "":
		return p.Email
	}
	return "Someone"
}
