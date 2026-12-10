package tenants

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// The invited person's side, outside any workspace, since they aren't in it yet: their invitations, by their account
// or an address they've verified, and answering one. A session alone: no app joins a workspace as someone.
func (s *Service) registerInvitee(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-invitations", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/invitations", Tags: tags,
		Summary: "List your invitations",
		Description: "The invitations waiting for you, newest first: to your account, or to an address you've " +
			"verified. Expired ones aren't listed. A page at a time: `limit` of them (25 unless it says, 100 at " +
			"most), and, when there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listMyInvitations)
	huma.Register(api, huma.Operation{
		OperationID: "get-invitation", Security: auth.SessionOnly(),
		Method: http.MethodGet, Path: "/invitations/{invitationId}", Tags: tags,
		Summary: "Get an invitation to you",
		Description: "One invitation to you: the workspace, who invited you, as what, and until when (expired ones " +
			"too, `expires_at` says). One to anyone else is 404, whether or not it exists: sign in as the account " +
			"invited, or with the address verified.",
	}, s.getMyInvitation)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-invitation-acceptance", Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/invitations/{invitationId}/acceptances", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Accept an invitation",
		Description: "Makes you a member of the invitation's workspace, with its role, and answers with the " +
			"workspace; `Location` is its path. Someone already in it keeps the role they have. An expired " +
			"invitation is 422; one to anyone else, 404. Send an `Idempotency-Key` to retry safely.",
	}), s.acceptInvitation)
	huma.Register(api, huma.Operation{
		OperationID: "delete-invitation", Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/invitations/{invitationId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Decline an invitation",
		Description:   "Declines an invitation to you: it's gone, and its link no longer works. One to anyone else is 404.",
	}, s.declineInvitation)
}

// MyInvitation is an invitation as the person invited sees it.
type MyInvitation struct {
	ID             typeid.InvitationID `json:"id" doc:"The invitation's ID."`
	WorkspaceID    typeid.WorkspaceID  `json:"workspace_id" doc:"The workspace's ID."`
	WorkspaceName  string              `json:"workspace_name" doc:"The workspace's name." example:"Acme Supply"`
	WorkspaceSlug  string              `json:"workspace_slug" doc:"The workspace's slug: its address, once you're in it." example:"acme"`
	Role           auth.Role           `json:"role" enum:"owner,admin,member" doc:"The role you'd have." example:"member"`
	Email          *string             `json:"email" nullable:"true" doc:"The address it was sent to, or null: it's to your account." example:"ada@example.com"`
	InvitedByName  *string             `json:"invited_by_name" nullable:"true" doc:"Who invited you, by name, when they have one." example:"Grace Hopper"`
	InvitedByEmail *string             `json:"invited_by_email" nullable:"true" doc:"Their primary address, so you know who it's from." example:"grace@example.com"`
	ExpiresAt      time.Time           `json:"expires_at" doc:"When it stops working, in UTC." example:"2026-12-15T09:30:00Z"`
}

type listMyInvitationsInput struct{ httpapi.Page }

type listMyInvitationsOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []MyInvitation `nullable:"false"`
}

type myInvitationInput struct {
	InvitationID typeid.InvitationID `path:"invitationId" doc:"The invitation's ID."`
}

type myInvitationOutput struct{ Body MyInvitation }

var errExpired = huma.Error422UnprocessableEntity("This invitation has expired: ask whoever sent it to send it again.")

func (s *Service) listMyInvitations(ctx context.Context, in *listMyInvitationsInput) (*listMyInvitationsOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	params := store.InviteeInvitationsParams{RowLimit: in.Fetch()}
	var after uuid.UUID
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	rows, _, err := s.invitationsTo(ctx, user, params)
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.InviteeInvitationsRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(r store.InviteeInvitationsRow) bool { return time.Now().After(r.ExpiresAt) })
	out, err := s.toMyInvitations(ctx, rows...)
	if err != nil {
		return nil, err
	}
	return &listMyInvitationsOutput{Link: link, Body: out}, nil
}

func (s *Service) getMyInvitation(ctx context.Context, in *myInvitationInput) (*myInvitationOutput, error) {
	row, _, err := s.myInvitation(ctx, in.InvitationID)
	if err != nil {
		return nil, err
	}
	out, err := s.toMyInvitations(ctx, row)
	if err != nil {
		return nil, err
	}
	return &myInvitationOutput{Body: out[0]}, nil
}

func (s *Service) acceptInvitation(ctx context.Context, in *myInvitationInput) (*workspaceOutput, error) {
	user, _ := auth.UserFrom(ctx)
	row, emails, err := s.myInvitation(ctx, in.InvitationID)
	if err != nil {
		return nil, err
	}
	if time.Now().After(row.ExpiresAt) {
		return nil, errExpired
	}
	var w store.TenantsWorkspace
	var role string
	joined := false
	// In the invitation's workspace, found from the invitation the caller could see as themselves: the one way into a
	// workspace's tenant without being its member already.
	err = database.InTenant(ctx, s.pool, row.TenantID, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		inv, err := q.Invitation(ctx, row.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoInvitation // revoked, or answered, meanwhile
		}
		if err != nil {
			return err
		}
		if !invites(inv, user, emails) {
			return errNoInvitation
		}
		if m, err := q.Member(ctx, user); err == nil {
			role = m.Role // in it already: their role stands
		} else if errors.Is(err, pgx.ErrNoRows) {
			role, joined = inv.Role, true
			current, err := q.CurrentWorkspace(ctx)
			if err != nil {
				return err
			}
			// The invitation was counted when it was sent: joining counts only the members.
			if err := s.checkHeadcount(ctx, q, current, false); err != nil {
				return err
			}
			if auth.Role(inv.Role) == auth.RoleOwner {
				if err := s.checkNewOwner(ctx, q, current, user); err != nil {
					return err
				}
			}
			if err := q.AddMember(ctx, store.AddMemberParams{UserID: user, Role: inv.Role}); err != nil {
				return err
			}
			if err := s.memberAdded(ctx, tx, user, inv.Role, tenantsclient.ViaInvitation); err != nil {
				return err
			}
		} else {
			return err
		}
		if _, err := q.DeleteInvitation(ctx, inv.ID); err != nil {
			return err
		}
		if w, err = q.CurrentWorkspace(ctx); err != nil || !joined {
			return err
		}
		subjects := map[string]uuid.UUID{"invitation_id": row.ID, "member_id": user}
		if err := record(ctx, tx, row.TenantID, securitylog.Event{Action: securitylog.InvitationAccepted,
			User: user, Subjects: subjects}, user); err != nil {
			return err
		}
		return record(ctx, tx, row.TenantID, securitylog.Event{Action: securitylog.MemberAdded, User: user,
			Subjects: subjects})
	})
	if err != nil {
		return nil, err
	}
	return &workspaceOutput{Location: "/workspaces/" + typeid.WorkspaceID(w.ID).String(), Body: Workspace{ID: typeid.WorkspaceID(w.ID),
		Slug: w.Slug, Name: w.Name, Role: auth.Role(role), CreatedAt: w.CreatedAt.UTC(),
		Plan: s.planOf(w.Plan, w.PlanStatus, w.Complimentary,
			utc(w.ComplimentaryEndsAt)), SSORequired: w.SsoRequired,
		MaxTokenLifetimeDays: lifetimeDaysOf(w.MaxTokenLifetime), SampleData: w.SampleData}}, nil
}

func (s *Service) declineInvitation(ctx context.Context, in *myInvitationInput) (*struct{}, error) {
	user, _ := auth.UserFrom(ctx)
	row, emails, err := s.myInvitation(ctx, in.InvitationID)
	if err != nil {
		return nil, err
	}
	err = s.asInvitee(ctx, user, emails, func(tx pgx.Tx, q *store.Queries) error {
		if deleted, err := q.DeleteInvitation(ctx, row.ID); err != nil {
			return err
		} else if deleted == 0 {
			return errNoInvitation
		}
		return record(ctx, tx, row.TenantID, securitylog.Event{Action: securitylog.InvitationDeclined, User: user,
			Subjects: map[string]uuid.UUID{"invitation_id": row.ID}}, user)
	})
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// myInvitation is the invitation with this ID to the signed-in person, and their verified addresses: 404 for one to
// anyone else, as for none.
func (s *Service) myInvitation(ctx context.Context, id typeid.InvitationID) (store.InviteeInvitationsRow, []string, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return store.InviteeInvitationsRow{}, nil, errSignIn
	}
	parsed := id.UUID()
	rows, emails, err := s.invitationsTo(ctx, user, store.InviteeInvitationsParams{ID: &parsed, RowLimit: 1})
	if err != nil {
		return store.InviteeInvitationsRow{}, nil, err
	}
	if len(rows) == 0 {
		return store.InviteeInvitationsRow{}, nil, errNoInvitation
	}
	return rows[0], emails, nil
}

// invitationsTo reads the invitations to user, by their account or their verified addresses, as them.
func (s *Service) invitationsTo(ctx context.Context, user uuid.UUID, params store.InviteeInvitationsParams) (
	[]store.InviteeInvitationsRow, []string, error) {
	emails, err := s.verifiedEmails(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	params.UserID, params.Emails = user, emails
	var rows []store.InviteeInvitationsRow
	err = s.asInvitee(ctx, user, emails, func(_ pgx.Tx, q *store.Queries) (err error) {
		rows, err = q.InviteeInvitations(ctx, params)
		return err
	})
	return rows, emails, err
}

// asInvitee runs fn as user, seeing the invitations to them and to emails, their verified addresses.
func (s *Service) asInvitee(ctx context.Context, user uuid.UUID, emails []string,
	fn func(pgx.Tx, *store.Queries) error) error {
	return database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.SetUserEmails(ctx, emails); err != nil {
			return err
		}
		return fn(tx, q)
	})
}

// verifiedEmails asks identity for the addresses user has proven, lowercased.
func (s *Service) verifiedEmails(ctx context.Context, user uuid.UUID) ([]string, error) {
	if s.people == nil {
		return nil, errors.New("tenants: no identity client (WithPeople)")
	}
	emails, err := s.people.VerifiedEmails(ctx, user)
	if emails == nil {
		emails = []string{}
	}
	return emails, err
}

// invites reports whether inv is to user: their account, or one of their verified addresses.
func invites(inv store.TenantsInvitation, user uuid.UUID, emails []string) bool {
	if inv.UserID != nil {
		return *inv.UserID == user
	}
	return inv.Email != nil && slices.Contains(emails, strings.ToLower(*inv.Email))
}

// toMyInvitations shows invitations to their invitee, with who invited them.
func (s *Service) toMyInvitations(ctx context.Context, rows ...store.InviteeInvitationsRow) ([]MyInvitation, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.InvitedBy
	}
	people, err := s.peopleByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]MyInvitation, 0, len(rows))
	for _, r := range rows {
		inviter := people[r.InvitedBy]
		mi := MyInvitation{ID: typeid.InvitationID(r.ID), WorkspaceID: typeid.WorkspaceID(r.TenantID), WorkspaceName: r.WorkspaceName,
			WorkspaceSlug: r.WorkspaceSlug, Role: auth.Role(r.Role), Email: r.Email, InvitedByName: inviter.Name,
			ExpiresAt: r.ExpiresAt.UTC()}
		if inviter.Email != "" {
			mi.InvitedByEmail = &inviter.Email
		}
		out = append(out, mi)
	}
	return out, nil
}
