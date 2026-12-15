package apps

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/services/apps/internal/store"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// Teller emails a person at their primary address, which apps never learns, and says who people are, to show a
// workspace's owners and admins which members granted an app: identity's client, through its internal endpoints
// (services/identity/client), wired in cmd/harbinger. A message's To is left empty, for identity to fill.
type Teller interface {
	Tell(ctx context.Context, user uuid.UUID, m mail.Message) error
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Person is someone as identity shows them to the members of a workspace they share: their name (nil until they give
// one), their primary address and their avatar's URL, or nil.
type Person struct {
	Name      *string
	Email     string
	AvatarURL *string
}

// Members is what apps asks tenants: whether a person belongs to a workspace, a workspace's name, members, and owners
// and admins, the workspaces a person is in, and workspaces' names alone. The tenants client, wired in cmd/harbinger.
type Members interface {
	auth.Workspaces
	Roster(ctx context.Context, workspace uuid.UUID) (tenantsclient.Roster, error)
	UserWorkspaces(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error)
	WorkspaceNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// WithPeople returns the service asking members whether a person belongs to a workspace they pick, and who a
// workspace's members are (the tenants client), and telling people what happens to their grants through teller (the
// identity client).
func (s *Service) WithPeople(members Members, teller Teller) *Service {
	s.members, s.teller = members, teller
	return s
}

// errNoPeople is a decision with nothing to ask whether its person belongs to the workspaces they picked: fail
// closed.
var errNoPeople = errors.New("apps: no membership check is wired (WithPeople)")

// checkMemberships refuses a pick of a workspace the person isn't in, as the workspaces offered by consent are only
// theirs: 422, naming it, before anything is recorded.
func (s *Service) checkMemberships(ctx context.Context, user uuid.UUID, picked []uuid.UUID) error {
	if len(picked) > 0 && s.members == nil {
		return errNoPeople
	}
	for i, w := range picked {
		_, err := s.members.Membership(ctx, user, w)
		if errors.Is(err, auth.ErrNoWorkspace) {
			return invalid("body.workspaces["+strconv.Itoa(i)+"]", "isn't a workspace of yours")
		} else if err != nil {
			return err
		}
	}
	return nil
}

// tell emails the person what an app's access became. Sent once it's recorded, and the decision stands whether or
// not it goes, as a new personal access token's email does: a miss is logged.
func (s *Service) tell(ctx context.Context, user, client uuid.UUID, action string, scopes []string) {
	if s.teller == nil {
		return
	}
	c, err := store.New(s.pool).ClientByID(ctx, client)
	if err == nil {
		now := time.Now()
		var m mail.Message
		switch action {
		case securitylog.AuthorizationCreated:
			m = grantedEmail(s.layout, c.Name, scopes, now)
		case securitylog.AuthorizationExpanded:
			m = grownEmail(s.layout, c.Name, scopes, now)
		default:
			m = reusedEmail(s.layout, c.Name, now)
		}
		err = s.teller.Tell(ctx, user, m)
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling of an app's access", "action", action, "error", err.Error())
	}
}

// when is the moment an email names, in UTC.
func when(at time.Time) string { return at.UTC().Format("Monday 2 January 2006 at 15:04 UTC") }

// notYou is what an email about an app's access asks of a person who didn't give it.
const notYou = "revoke the app's access in your account's settings, and change your password: someone else may be " +
	"able to sign in as you."

// appReason is the footer of an email about an app's access.
const appReason = "You got this email because it's about an app's access to your Harbinger account."

// grantedEmail tells a person the app named name was granted scopes at at, for the first time. Its To is identity's
// to fill.
func grantedEmail(l mail.Layout, name string, scopes []string, at time.Time) mail.Message {
	return l.Compose("", "An app can now act as you in Harbinger", accessEmail("An app can now act as you",
		"\""+name+"\" was granted access to your Harbinger account.", name, "It can", scopes, at))
}

// grownEmail tells a person the app named name was granted more at at, now holding scopes.
func grownEmail(l mail.Layout, name string, scopes []string, at time.Time) mail.Message {
	return l.Compose("", "An app's access to your Harbinger account grew", accessEmail("An app's access grew",
		"\""+name+"\" was granted more access to your Harbinger account.", name, "It can now", scopes, at))
}

// accessEmail is an email saying an app was granted access: what it is, when, and what it can do.
func accessEmail(heading, what, name, can string, scopes []string, at time.Time) mail.Email {
	return mail.Email{
		Blocks: []mail.Block{
			mail.Heading(heading),
			mail.Paragraph(what),
			mail.Details(mail.Row{Label: "App", Value: name}, mail.Row{Label: can, Value: strings.Join(scopes, ", ")},
				mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If this was you, there's nothing more to do."),
			mail.Paragraph("If it wasn't you, " + notYou),
			mail.Button("Review your apps", "/settings/applications"),
		},
		Reason: appReason,
	}
}

// removedEmail tells a person that an owner or admin of the workspace named workspace took it from what the app named
// name can reach as them, at at.
func removedEmail(l mail.Layout, name, workspace string, at time.Time) mail.Message {
	return l.Compose("", "An app lost access to one of your workspaces", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("An app lost access to a workspace"),
			mail.Paragraph("An owner or admin of \"" + workspace + "\" removed that workspace from what \"" + name +
				"\" can reach as you. Whatever else you authorized it to do stays as it was."),
			mail.Details(mail.Row{Label: "App", Value: name}, mail.Row{Label: "Workspace", Value: workspace},
				mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If you need the app in that workspace, ask its owners and admins why it was removed."),
			mail.Button("Review your apps", "/settings/applications"),
		},
		Reason: appReason,
	})
}

// departedEmail tells a person that the app named name no longer reaches the workspace named workspace as them, since
// they're no longer in it, at at: they left it (left), or were removed from it.
func departedEmail(l mail.Layout, name, workspace string, left bool, at time.Time) mail.Message {
	why := "You were removed from \"" + workspace + "\", so \"" + name + "\" can no longer reach it as you."
	if left {
		why = "You left \"" + workspace + "\", so \"" + name + "\" can no longer reach it as you."
	}
	return l.Compose("", "An app no longer reaches a workspace you were in", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("An app lost access to a workspace"),
			mail.Paragraph(why + " Whatever else you authorized it to do stays as it was, and if you join the " +
				"workspace again, the app won't reach it until you authorize it there."),
			mail.Details(mail.Row{Label: "App", Value: name}, mail.Row{Label: "Workspace", Value: workspace},
				mail.Row{Label: "When", Value: when(at)}),
			mail.Button("Review your apps", "/settings/applications"),
		},
		Reason: appReason,
	})
}

// reusedEmail tells a person a replaced refresh token of the app named name was used again at at, and the app was
// signed out.
func reusedEmail(l mail.Layout, name string, at time.Time) mail.Message {
	return l.Compose("", "An app was signed out of your Harbinger account", mail.Email{
		Blocks: []mail.Block{
			mail.Heading("An app was signed out"),
			mail.Paragraph("A sign-in of \"" + name + "\" to your Harbinger account was used again after it had " +
				"been replaced, which can mean someone copied it. We've signed the app out where it was used: it " +
				"will ask you to authorize it again."),
			mail.Details(mail.Row{Label: "App", Value: name}, mail.Row{Label: "When", Value: when(at)}),
			mail.Paragraph("If you didn't expect this, " + notYou),
			mail.Button("Review your apps", "/settings/applications"),
		},
		Reason: appReason,
	})
}
