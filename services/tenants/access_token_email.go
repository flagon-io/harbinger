package tenants

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// tellOwnersOfToken emails each of the workspace's owners, whoever acted among them, that one of its access tokens was
// made, or revoked: who did it, the token's name, its scopes and expiry, and where to review it. So an admin, or
// someone who got into an owner's or admin's account, can't leave a token behind unnoticed. Never the token. Sent
// through identity (POST /messages), which alone knows the owners' addresses, once what it tells of is done: it
// stands whether or not the email goes, and a miss is logged.
func (s *Service) tellOwnersOfToken(ctx context.Context, workspace, by uuid.UUID,
	t store.TenantsWorkspaceAccessToken, revoked bool) {
	var (
		owners []uuid.UUID
		w      store.TenantsWorkspace
	)
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if owners, err = q.Owners(ctx); err != nil {
			return err
		}
		w, err = q.CurrentWorkspace(ctx)
		return err
	})
	var people map[uuid.UUID]client.Person
	if err == nil {
		people, err = s.peopleByID(ctx, []uuid.UUID{by})
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling owners of a workspace access token", "error", err.Error())
		return
	}
	e := AccessTokenEmail{Workspace: w.Name, Slug: w.Slug, TokenID: t.ID, Name: t.Name, Scopes: t.Scopes,
		By: describe(people[by]), At: time.Now(), Revoked: revoked}
	if t.ExpiresAt.Valid {
		e.ExpiresAt = &t.ExpiresAt.Time
	}
	m := accessTokenMessage(s.layout, e)
	for _, owner := range owners {
		// Security mail: a credential that acts as the workspace was made or revoked, so it's always sent, to the
		// owner's primary address, whatever their settings say.
		err := s.people.Tell(ctx, client.Message{User: typeid.UserID(owner), Category: client.CategorySecurity, Subject: m.Subject,
			Text: m.Text, HTML: m.HTML})
		if err != nil {
			slog.ErrorContext(ctx, "telling an owner of a workspace access token", "error", err.Error())
		}
	}
}

// describe is a person as an email to their workspace's owners names them: their name and address, or the address
// alone; "Someone" when identity knows nothing of them.
func describe(p client.Person) string {
	switch {
	case p.Name != nil && p.Email != "":
		return *p.Name + " (" + p.Email + ")"
	case p.Email != "":
		return p.Email
	}
	return "Someone"
}

// AccessTokenEmail is what the email to a workspace's owners about one of its access tokens says: plain values, so a
// preview builds it from sample data.
type AccessTokenEmail struct {
	Workspace string
	Slug      string
	TokenID   uuid.UUID
	Name      string
	Scopes    []string
	ExpiresAt *time.Time // nil: it never expires
	By        string     // who made or revoked it (describe)
	At        time.Time
	Revoked   bool
}

// accessTokenMessage is the email telling a workspace's owner that one of its access tokens was made, or revoked. Its
// To is identity's to fill.
func accessTokenMessage(l mail.Layout, e AccessTokenEmail) mail.Message {
	expires := "Never: it works until it's revoked"
	if e.ExpiresAt != nil {
		expires = e.ExpiresAt.UTC().Format("Monday 2 January 2006, 15:04 UTC")
	}
	rows := []mail.Row{{Label: "Workspace", Value: e.Workspace}, {Label: "Name", Value: e.Name},
		{Label: "It can", Value: strings.Join(e.Scopes, ", ")}, {Label: "Expires", Value: expires},
		{Label: "By", Value: e.By}, {Label: "When", Value: when(e.At)}}
	tokens := "/" + e.Slug + "/settings/access-tokens"
	if e.Revoked {
		return l.Compose("", "A workspace access token was revoked in "+e.Workspace, mail.Email{
			Blocks: []mail.Block{
				mail.Heading("A workspace access token was revoked"),
				mail.Paragraph("The access token \"" + e.Name + "\" of the workspace " + e.Workspace + " was revoked: " +
					"it no longer works, and anything using it stops."),
				mail.Details(rows...),
				mail.Paragraph("If you expected this, there's nothing more to do. If not, review the workspace's " +
					"access tokens and its security log, and ask whoever revoked it why."),
				mail.Button("Review the workspace's access tokens", tokens),
			},
			Reason: ownerReason(e.Workspace),
		})
	}
	until := "until it expires or is revoked"
	if e.ExpiresAt == nil {
		until = "until it's revoked"
	}
	blocks := []mail.Block{
		mail.Heading("A workspace access token was made"),
		mail.Paragraph("An access token named \"" + e.Name + "\" was made in the workspace " + e.Workspace + ". It acts " +
			"as the workspace itself, whoever leaves, " + until + "."),
		mail.Details(rows...),
	}
	if e.ExpiresAt == nil {
		blocks = append(blocks, mail.Paragraph("This token never expires. A token that never expires is a risk: "+
			"anyone who gets hold of it can use it for as long as nobody revokes it. Consider revoking it and making "+
			"one with an expiration date."))
	}
	blocks = append(blocks,
		mail.Paragraph("If you expected this, there's nothing more to do."),
		mail.Paragraph("If not, revoke it now from the workspace's access tokens, and review its security log."),
		mail.Button("Review the token", tokens+"/"+typeid.WorkspaceAccessTokenID(e.TokenID).String()),
	)
	return l.Compose("", "A workspace access token was made in "+e.Workspace, mail.Email{
		Blocks: blocks, Reason: ownerReason(e.Workspace)})
}

// ownerReason is the footer of an email to a workspace's owners.
func ownerReason(workspace string) string {
	return "You got this email because you're an owner of the workspace " + workspace + " on Harbinger."
}

// when is a moment as security emails write it, in UTC.
func when(at time.Time) string { return at.UTC().Format("Monday 2 January 2006 at 15:04 UTC") }
