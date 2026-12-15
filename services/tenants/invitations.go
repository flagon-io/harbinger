package tenants

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// WithMail returns the service sending invitations with sender. Without it, and a layout, inviting fails.
func (s *Service) WithMail(sender mail.Sender) *Service {
	s.mail = sender
	return s
}

// WithLayout returns the service composing its emails on l: their links, to the invitation's page on www at
// /invitations/{invitationId}, and their wordmark, in its environment.
func (s *Service) WithLayout(l mail.Layout) *Service {
	s.layout, s.hasLayout = l, true
	return s
}

func (s *Service) registerInvitations(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-invitations", Security: auth.Workspace(scope.InvitationsRead),
		Extensions: httpapi.Permission("invitations:see", httpapi.Extensions(httpapi.AppPage("members/invitations"), httpapi.Briefing(), httpapi.Tool())),
		Method:     http.MethodGet, Path: "/workspaces/{workspaceId}/invitations", Tags: tags,
		Summary: "List a workspace's invitations",
		Description: "The invitations waiting for an answer, newest first, expired ones included (`expires_at` " +
			"says), for owners and admins, and the workspace's own access token. Accepted, declined and revoked " +
			"ones are gone. A page at a time: `limit` " +
			"of them (25 unless it says, 100 at most), and, when there are more, the next page's URL in `Link` " +
			"(rel=\"next\").",
	}, s.listInvitations)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-invitation", Security: auth.User(scope.InvitationsWrite),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/invitations", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Invite someone",
		Description: "Invites an address (`email`) or an account (`user_id`) to the workspace with a `role`, and " +
			"emails them a link to it. Owners and admins invite admins and members; only owners invite owners. It " +
			"works for seven days, and only for someone signed in as the account, or with the address verified. " +
			"Inviting an address answers the same whether or not it has an account. One invitation to a workspace " +
			"per address or account: another is 422, so resend the one there is; an account that's a member is " +
			"422 too. A workspace may send 50 invitations a day, resends included: past that, 429 with " +
			"`Retry-After`. An address gets at most 5 a day from every workspace together; past that it's invited, " +
			"answered the same, and not emailed, unless it's at a domain the workspace has verified. Send an `Idempotency-Key` to retry safely.",
		Extensions: httpapi.Permission("invitations:manage", httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}), s.createInvitation)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-invitation-send", Security: auth.User(scope.InvitationsWrite),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/invitations/{invitationId}/sends", Tags: tags,
		DefaultStatus: http.StatusOK,
		Summary:       "Resend an invitation",
		Description: "Emails an invitation again, expired or not, and starts its seven days over. Counts against " +
			"the workspace's 50 a day. Answers with the invitation. Send an `Idempotency-Key` to retry safely.",
		Extensions: httpapi.Permission("invitations:manage", httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}), s.resendInvitation)
	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace-invitation", Security: auth.User(scope.InvitationsWrite),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}/invitations/{invitationId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke an invitation",
		Description:   "Withdraws an invitation: its link no longer works. Owners and admins; only owners revoke an owner's.",
		Extensions:    httpapi.Permission("invitations:manage", httpapi.NotTool("changes who or what may reach the workspace: a person decides it")),
	}, s.revokeInvitation)
}

// Invitation is an invitation to a workspace, as its owners and admins see it.
type Invitation struct {
	ID            typeid.InvitationID `json:"id" doc:"The invitation's ID."`
	Email         *string             `json:"email" nullable:"true" doc:"The address invited, or null for an account." example:"ada@example.com"`
	UserID        *typeid.UserID      `json:"user_id" nullable:"true" doc:"The account invited, or null for an address."`
	InviteeName   *string             `json:"invitee_name" nullable:"true" doc:"The invited account's name, when it has one; null for an address." example:"Ada Lovelace"`
	Role          auth.Role           `json:"role" enum:"owner,admin,member" doc:"The role they'll have." example:"member"`
	InvitedBy     typeid.UserID       `json:"invited_by" doc:"Who invited them: a user ID."`
	InvitedByName *string             `json:"invited_by_name" nullable:"true" doc:"Their name, when they have one." example:"Grace Hopper"`
	CreatedAt     time.Time           `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	SentAt        time.Time           `json:"sent_at" doc:"When it was last emailed, in UTC." example:"2026-12-08T09:30:00Z"`
	ExpiresAt     time.Time           `json:"expires_at" doc:"When it stops working, seven days after it was last sent, in UTC." example:"2026-12-15T09:30:00Z"`
}

type listInvitationsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listInvitationsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Invitation `nullable:"false"`
}

type createInvitationInput struct {
	httpapi.InWorkspace
	Body struct {
		Email  string        `json:"email,omitempty" required:"false" format:"email" maxLength:"254" doc:"The address to invite. Give this or user_id." example:"ada@example.com"`
		UserID typeid.UserID `json:"user_id,omitempty" required:"false" doc:"The account to invite. Give this or email."`
		Role   auth.Role     `json:"role" enum:"owner,admin,member" doc:"The role they'll have." example:"member"`
	}
}

// InvitationPath is the path of an operation on one of a workspace's invitations.
type InvitationPath struct {
	httpapi.InWorkspace
	InvitationID typeid.InvitationID `path:"invitationId" doc:"The invitation's ID."`
}

type invitationOutput struct {
	Location string `header:"Location" doc:"The invitation's path."`
	Body     Invitation
}

var errNoInvitation = huma.Error404NotFound("There's no such invitation.")

// reader is the caller listing invitations, a person or the workspace itself by its access token, with their
// membership, refused unless their role manages members.
func reader(ctx context.Context) (auth.Membership, error) {
	_, ok := auth.PrincipalFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return m, errSignIn
	}
	if !can(m.Role, manageMembers) {
		return m, errForbidden("manage invitations")
	}
	return m, nil
}

// manager is the person behind an invitation operation that names who did it, with their membership, refused unless
// their role manages members. The workspace acting as itself is nobody to name: its operations don't take it.
func manager(ctx context.Context) (uuid.UUID, auth.Membership, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return user, m, errSignIn
	}
	if !can(m.Role, manageMembers) {
		return user, m, errForbidden("manage invitations")
	}
	return user, m, nil
}

func (s *Service) listInvitations(ctx context.Context, in *listInvitationsInput) (*listInvitationsOutput, error) {
	m, err := reader(ctx)
	if err != nil {
		return nil, err
	}
	params := store.InvitationsParams{RowLimit: in.Fetch()}
	var after uuid.UUID
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	var rows []store.TenantsInvitation
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).Invitations(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TenantsInvitation) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out, err := s.toInvitations(ctx, rows...)
	if err != nil {
		return nil, err
	}
	return &listInvitationsOutput{Link: link, Body: out}, nil
}

func (s *Service) createInvitation(ctx context.Context, in *createInvitationInput) (*invitationOutput, error) {
	user, m, err := manager(ctx)
	if err != nil {
		return nil, err
	}
	role := in.Body.Role
	if !validRole(role) || !canManage(m.Role, role, role) {
		return nil, errForbidden("invite someone as " + string(role))
	}
	params := store.CreateInvitationParams{Role: string(role), InvitedBy: user}
	email := strings.TrimSpace(in.Body.Email)
	switch {
	case (email == "") == in.Body.UserID.IsZero():
		return nil, invalid("body.email", "give an address or a user_id, not both")
	case email != "":
		params.Email = &email
	default:
		id := in.Body.UserID.UUID()
		if people, err := s.peopleByID(ctx, []uuid.UUID{id}); err != nil {
			return nil, err
		} else if _, ok := people[id]; !ok {
			return nil, invalid("body.user_id", "isn't anyone's")
		}
		params.UserID = &id
	}
	if !s.hasLayout || s.mail == nil {
		return nil, errors.New("tenants: no mail to send invitations with (WithMail and WithLayout)")
	}
	if err := s.charge(ctx, invitationsByWorkspace, m.Workspace.String()); err != nil {
		return nil, err
	}
	var inv store.TenantsInvitation
	var w store.TenantsWorkspace
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// Members and invitations count together toward a members limit: invitations take turns with them.
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		if params.UserID != nil {
			if _, err := q.Member(ctx, *params.UserID); err == nil {
				return invalid("body.user_id", "is a member already")
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if w, err = q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		if err := s.checkHeadcount(ctx, q, w, true); err != nil {
			return err
		}
		if inv, err = q.CreateInvitation(ctx, params); err != nil {
			return err
		}
		if err := s.enqueueInvitation(ctx, tx, inv); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.InvitationCreated, User: user,
			Subjects: map[string]uuid.UUID{"invitation_id": inv.ID}})
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && strings.HasPrefix(pgErr.ConstraintName, "invitations_tenant_id_") {
		field := "body.email"
		if params.UserID != nil {
			field = "body.user_id"
		}
		return nil, invalid(field, "has an invitation already: resend it")
	}
	if err != nil {
		return nil, err
	}
	out, err := s.toInvitations(ctx, inv)
	if err != nil {
		return nil, err
	}
	return &invitationOutput{Location: "/workspaces/" + typeid.WorkspaceID(m.Workspace).String() + "/invitations/" + typeid.InvitationID(inv.ID).String(),
		Body: out[0]}, nil
}

func (s *Service) resendInvitation(ctx context.Context, in *InvitationPath) (*invitationOutput, error) {
	user, m, err := manager(ctx)
	if err != nil {
		return nil, err
	}
	id := in.InvitationID.UUID()
	if err := s.charge(ctx, invitationsByWorkspace, m.Workspace.String()); err != nil {
		return nil, err
	}
	var inv store.TenantsInvitation
	err = s.onInvitation(ctx, m, id, func(tx pgx.Tx, q *store.Queries) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		if inv, err = q.ResendInvitation(ctx, id); err != nil {
			return err
		}
		// Its email again: the one waiting, if any, is replaced.
		if err := s.enqueueInvitation(ctx, tx, inv); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.InvitationSent, User: user,
			Subjects: map[string]uuid.UUID{"invitation_id": inv.ID}})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.toInvitations(ctx, inv)
	if err != nil {
		return nil, err
	}
	return &invitationOutput{Body: out[0]}, nil
}

func (s *Service) revokeInvitation(ctx context.Context, in *InvitationPath) (*struct{}, error) {
	user, m, err := manager(ctx)
	if err != nil {
		return nil, err
	}
	id := in.InvitationID.UUID()
	err = s.onInvitation(ctx, m, id, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := q.DeleteInvitation(ctx, id); err != nil {
			return err
		}
		// Its email, if it's still waiting, goes with it.
		if _, err := s.box.Drop(ctx, tx, invitationEmail, invitationKey(id)); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.InvitationRevoked, User: user,
			Subjects: map[string]uuid.UUID{"invitation_id": id}})
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// onInvitation runs fn in the workspace on its invitation with this ID, locked: 404 when it has none, and 403 when it
// invites an owner and the caller's role doesn't manage owners.
func (s *Service) onInvitation(ctx context.Context, m auth.Membership, id uuid.UUID,
	fn func(pgx.Tx, *store.Queries) error) error {
	return database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		inv, err := q.Invitation(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoInvitation
		}
		if err != nil {
			return err
		}
		if role := auth.Role(inv.Role); !canManage(m.Role, role, role) {
			return errForbidden("manage an owner's invitation")
		}
		return fn(tx, q)
	})
}

// send emails an invitation, unless its address has had its fill today (invitationsToAddress), which no answer
// reveals. One to an address goes to that address. One to an account goes through identity (client.Tell), as an
// invitation: to the address its person gets notifications at, unless they've turned invitations off, and counted
// against their primary address's limit. It's the invitation's email's delivery from the outbox (outbox.go), which
// retries an error on its schedule; past the address's limit is done, with nothing sent.
func (s *Service) send(ctx context.Context, w store.TenantsWorkspace, inv store.TenantsInvitation) error {
	ids := []uuid.UUID{inv.InvitedBy}
	if inv.UserID != nil {
		ids = append(ids, *inv.UserID)
	}
	people, err := s.peopleByID(ctx, ids)
	if err != nil {
		return err
	}
	counted := ""
	if inv.Email != nil {
		counted = *inv.Email
	} else if p, ok := people[*inv.UserID]; ok {
		counted = p.Email
	}
	if counted == "" {
		return nil
	}
	// An address at a domain the workspace has verified is its own to write to: no limit on it. Anyone else's
	// gets at most 5 a day.
	own, err := s.atVerifiedDomain(ctx, w.ID, counted)
	if err != nil {
		return fmt.Errorf("finding an invitation's domain: %w", err)
	}
	if limited := !own && s.charge(ctx, invitationsToAddress, strings.ToLower(counted)) != nil; limited {
		return nil // past the address's limit: nothing more is sent today
	}
	inviter := ""
	if name := people[inv.InvitedBy].Name; name != nil {
		inviter = *name
	}
	e := InvitationEmail{InvitationID: inv.ID, Workspace: w.Name, Role: auth.Role(inv.Role), Inviter: inviter,
		ExpiresAt: inv.ExpiresAt}
	if inv.Email != nil {
		e.To = *inv.Email
		return s.mail.Send(ctx, invitationMessage(s.layout, e))
	}
	m := invitationMessage(s.layout, e) // its To is identity's to fill
	return s.people.Tell(ctx, client.Message{User: typeid.UserID(*inv.UserID), Category: client.CategoryInvitations,
		Subject: m.Subject, Text: m.Text, HTML: m.HTML})
}

// InvitationEmail is what the email inviting someone says: plain values, so a preview builds it from sample data.
type InvitationEmail struct {
	To           string
	InvitationID uuid.UUID
	Workspace    string
	Role         auth.Role
	Inviter      string // their name, or "" when identity has none
	ExpiresAt    time.Time
}

// invitationMessage is the email inviting someone: who invited them, to what, as what, until when, and the button to
// the invitation's page, where they accept or decline.
func invitationMessage(l mail.Layout, e InvitationEmail) mail.Message {
	who := "Someone"
	if e.Inviter != "" {
		who = e.Inviter
	}
	article := "a"
	if e.Role == auth.RoleAdmin || e.Role == auth.RoleOwner {
		article = "an"
	}
	subject := who + " invited you to " + e.Workspace + " on Harbinger"
	return l.Compose(e.To, subject, mail.Email{
		Preheader: "Join " + e.Workspace + " as " + article + " " + string(e.Role) + ".",
		Blocks: []mail.Block{
			mail.Heading("Join " + e.Workspace),
			mail.Paragraph(who + " invited you to join the workspace " + e.Workspace + " on Harbinger, as " +
				article + " " + string(e.Role) + "."),
			mail.Details(mail.Row{Label: "Workspace", Value: e.Workspace}, mail.Row{Label: "Role",
				Value: string(e.Role)}, mail.Row{Label: "Works until",
				Value: e.ExpiresAt.UTC().Format("Monday 2 January 2006, 15:04 UTC")}),
			mail.Button("See the invitation", "/invitations/"+typeid.InvitationID(e.InvitationID).String()),
			mail.Paragraph("To accept it, sign in with this address, or sign up with it if you don't have an " +
				"account yet."),
			mail.Note("If you weren't expecting it, you can ignore this email: nobody joins a workspace without " +
				"accepting."),
		},
		Reason: "You got this email because someone invited this address to a workspace on Harbinger.",
	})
}

// toInvitations shows invitations as the API does, with the names identity has for the people they name.
func (s *Service) toInvitations(ctx context.Context, rows ...store.TenantsInvitation) ([]Invitation, error) {
	var ids []uuid.UUID
	for _, r := range rows {
		ids = append(ids, r.InvitedBy)
		if r.UserID != nil {
			ids = append(ids, *r.UserID)
		}
	}
	people, err := s.peopleByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Invitation, 0, len(rows))
	for _, r := range rows {
		inv := Invitation{ID: typeid.InvitationID(r.ID), Email: r.Email, Role: auth.Role(r.Role), InvitedBy: typeid.UserID(r.InvitedBy),
			InvitedByName: people[r.InvitedBy].Name, CreatedAt: r.CreatedAt.UTC(), SentAt: r.SentAt.UTC(),
			ExpiresAt: r.ExpiresAt.UTC()}
		if r.UserID != nil {
			inv.UserID, inv.InviteeName = (*typeid.UserID)(r.UserID), people[*r.UserID].Name
		}
		out = append(out, inv)
	}
	return out, nil
}

// invalid is 422 naming one field.
func invalid(field, message string) error {
	return huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
		Location: field, Message: message})
}
