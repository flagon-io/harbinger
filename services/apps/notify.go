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
)

// Teller emails a person at their primary address, which apps never learns: identity's client, through its internal
// endpoint (services/identity/client), wired in cmd/harbinger. The message's To is left empty, for identity to fill.
type Teller interface {
	Tell(ctx context.Context, user uuid.UUID, m mail.Message) error
}

// WithPeople returns the service asking members whether a person belongs to a workspace they pick (the tenants
// client), and telling people what happens to their grants through teller (the identity client).
func (s *Service) WithPeople(members auth.Workspaces, teller Teller) *Service {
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
			m = grantedEmail(c.Name, scopes, now)
		case securitylog.AuthorizationExpanded:
			m = grownEmail(c.Name, scopes, now)
		default:
			m = reusedEmail(c.Name, now)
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
const notYou = "If it wasn't you, revoke the app's access in your account's settings, and change your password: " +
	"someone else may be able to sign in as you.\n"

// grantedEmail tells a person the app named name was granted scopes at at, for the first time. Its To is identity's
// to fill.
func grantedEmail(name string, scopes []string, at time.Time) mail.Message {
	return mail.Message{Subject: "An app can now act as you in Harbinger", Text: "\"" + name + "\" was granted " +
		"access to your Harbinger account on " + when(at) + ".\n\nIt can: " + strings.Join(scopes, ", ") + ".\n\n" +
		"If this was you, there's nothing more to do.\n\n" + notYou}
}

// grownEmail tells a person the app named name was granted more at at, now holding scopes.
func grownEmail(name string, scopes []string, at time.Time) mail.Message {
	return mail.Message{Subject: "An app's access to your Harbinger account grew", Text: "\"" + name + "\" was " +
		"granted more access to your Harbinger account on " + when(at) + ".\n\nIt can now: " +
		strings.Join(scopes, ", ") + ".\n\nIf this was you, there's nothing more to do.\n\n" + notYou}
}

// reusedEmail tells a person a replaced refresh token of the app named name was used again at at, and the app was
// signed out.
func reusedEmail(name string, at time.Time) mail.Message {
	return mail.Message{Subject: "An app was signed out of your Harbinger account", Text: "A sign-in of \"" + name +
		"\" to your Harbinger account was used again on " + when(at) + " after it had been replaced, which can mean " +
		"someone copied it. We've signed the app out where it was used: it will ask you to authorize it again.\n\n" +
		"If you didn't expect this, " + strings.TrimPrefix(notYou, "If it wasn't you, ")}
}
