package tenants

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	appsclient "github.com/flagon-io/harbinger/services/apps/client"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// A person's place in their workspaces when they delete their account, or export it: identity asks, through tenants'
// client (ClosurePlansPath, ClosuresPath, PersonExportsPath), and never reads tenants' tables.
//
// Deleting an account takes its person out of every workspace. One they're the only member of is deleted with it, as
// its owner deleting it would. One where someone else stays to own it, they leave. One they're the only owner of, with
// other members, stops the deletion before anything changes: they hand it on (making another member an owner) or
// delete it first, so no workspace is ever left with members and no owner.

// errClosureBlocked is a deletion a workspace stops: 409.
var errClosureBlocked = errors.New("tenants: a workspace stops the account's deletion")

// errClosureChanged is a workspace that changed between the plan and acting on it (someone joined the one being
// deleted): the deletion stops there, to be asked again.
var errClosureChanged = errors.New("tenants: a workspace changed while the account was being deleted")

func (s *Service) closurePlansEndpoint(w http.ResponseWriter, r *http.Request) {
	user, ok := personRequest(w, r)
	if !ok {
		return
	}
	plan, err := s.closurePlan(r.Context(), user)
	if err != nil {
		slog.ErrorContext(r.Context(), "planning an account's deletion", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Service) closuresEndpoint(w http.ResponseWriter, r *http.Request) {
	user, ok := personRequest(w, r)
	if !ok {
		return
	}
	switch err := s.close(r.Context(), user); {
	case errors.Is(err, errClosureBlocked), errors.Is(err, errClosureChanged):
		w.WriteHeader(http.StatusConflict)
	case err != nil:
		slog.ErrorContext(r.Context(), "taking a person out of their workspaces", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Service) personExportsEndpoint(w http.ResponseWriter, r *http.Request) {
	user, ok := personRequest(w, r)
	if !ok {
		return
	}
	export, err := s.personExport(r.Context(), user)
	if err != nil {
		slog.ErrorContext(r.Context(), "exporting a person's workspaces", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, export)
}

// personRequest reads the person an endpoint is about, answering 400 for none.
func personRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	var in tenantsclient.Person
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.User.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return uuid.Nil(), false
	}
	return in.User.UUID(), true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}

// memberships is every workspace user belongs to, read as them.
func (s *Service) memberships(ctx context.Context, user uuid.UUID) ([]store.PersonMembershipsRow, error) {
	var rows []store.PersonMembershipsRow
	err := database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).PersonMemberships(ctx, user)
		return err
	})
	return rows, err
}

// closurePlan is what deleting user's account would do to each of their workspaces.
func (s *Service) closurePlan(ctx context.Context, user uuid.UUID) (tenantsclient.ClosurePlan, error) {
	rows, err := s.memberships(ctx, user)
	if err != nil {
		return tenantsclient.ClosurePlan{}, err
	}
	plan := tenantsclient.ClosurePlan{Workspaces: make([]tenantsclient.WorkspaceOutcome, 0, len(rows))}
	for _, m := range rows {
		var outcome string
		var members int64
		err := database.InTenant(ctx, s.pool, m.ID, func(tx pgx.Tx) (err error) {
			outcome, members, err = closureOutcome(ctx, store.New(tx), user)
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue // they left it, or it was deleted, meanwhile
		}
		if err != nil {
			return tenantsclient.ClosurePlan{}, err
		}
		plan.Workspaces = append(plan.Workspaces, tenantsclient.WorkspaceOutcome{Workspace: typeid.WorkspaceID(m.ID), Slug: m.Slug,
			Name: m.Name, Role: m.Role, Members: members, Outcome: outcome})
	}
	return plan, nil
}

// closureOutcome is what deleting user's account does to the transaction's workspace, and how many members it has:
// pgx.ErrNoRows when they're not in it.
func closureOutcome(ctx context.Context, q *store.Queries, user uuid.UUID) (string, int64, error) {
	m, err := q.Member(ctx, user)
	if err != nil {
		return "", 0, err
	}
	count, err := q.Headcount(ctx)
	if err != nil {
		return "", 0, err
	}
	if count.Members <= 1 {
		holds, err := holdsIn(ctx, q)
		if err != nil {
			return "", 0, err
		}
		if len(holds) > 0 {
			return tenantsclient.OutcomeHeld, count.Members, nil
		}
		return tenantsclient.OutcomeDeleted, count.Members, nil
	}
	if auth.Role(m.Role) == auth.RoleOwner {
		owners, err := q.OwnerCount(ctx)
		if err != nil {
			return "", 0, err
		}
		if owners <= 1 {
			return tenantsclient.OutcomeBlocks, count.Members, nil
		}
	}
	return tenantsclient.OutcomeLeft, count.Members, nil
}

// close takes user out of every workspace, as their plan says, and deletes the invitations to their account:
// errClosureBlocked, before anything changes, when a workspace stops it. Each workspace is its own transaction, so a
// failure part way leaves those done done, and asking again finishes the rest.
func (s *Service) close(ctx context.Context, user uuid.UUID) error {
	plan, err := s.closurePlan(ctx, user)
	if err != nil {
		return err
	}
	if plan.Blocked() {
		return errClosureBlocked
	}
	if s.apps == nil {
		return errors.New("tenants: no apps client to tell of a departure (WithApps)")
	}
	for _, w := range plan.Workspaces {
		if w.Outcome == tenantsclient.OutcomeDeleted {
			err = s.deleteWithAccount(ctx, w.Workspace.UUID(), user)
		} else {
			err = s.leaveWithAccount(ctx, w.Workspace.UUID(), user)
		}
		if err != nil {
			return err
		}
	}
	return database.AsUser(ctx, s.pool, user, func(tx pgx.Tx) error {
		_, err := store.New(tx).DeleteInvitationsToUser(ctx, user)
		return err
	})
}

// deleteWithAccount deletes a workspace whose only member is user, as its owner deleting it would: billing is told
// first, then its memberships, invitations and old slugs go. Someone joining it meanwhile stops it
// (errClosureChanged).
func (s *Service) deleteWithAccount(ctx context.Context, workspace, user uuid.UUID) error {
	if s.payments == nil {
		return errors.New("tenants: no billing client to tell of a deletion (WithPayments)")
	}
	return database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		// A legal hold placed since the plan keeps it, before billing is told anything (settings.go).
		if err := refuseHeld(ctx, q); errors.Is(err, errHeld) {
			return errClosureChanged
		} else if err != nil {
			return err
		}
		// Billing first, before the members' lock, as deleting a workspace does (settings.go).
		if err := s.payments.Forget(ctx, workspace); err != nil {
			return err
		}
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		outcome, _, err := closureOutcome(ctx, q, user)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // gone already
		}
		if err != nil {
			return err
		}
		if outcome != tenantsclient.OutcomeDeleted {
			return errClosureChanged
		}
		if err := q.ReleaseOwnSlugs(ctx, nil); err != nil {
			return err
		}
		if _, err := q.DeleteWorkspace(ctx); err != nil {
			return err
		}
		if err := s.workspaceDeleted(ctx, tx, workspace, tenantsclient.DeletedAccountClosed); err != nil {
			return err
		}
		return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.WorkspaceDeleted, User: user,
			Subjects: map[string]uuid.UUID{"workspace_id": workspace}}, user)
	})
}

// leaveWithAccount takes user out of a workspace someone else stays to own, as leaving it would: apps are told, so no
// grant of theirs reaches it again. Becoming its only owner meanwhile stops it (errClosureChanged).
func (s *Service) leaveWithAccount(ctx context.Context, workspace, user uuid.UUID) error {
	err := s.changeMembers(ctx, workspace, func(tx pgx.Tx, q *store.Queries) error {
		outcome, _, err := closureOutcome(ctx, q, user)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // gone already
		}
		if err != nil {
			return err
		}
		if outcome != tenantsclient.OutcomeLeft {
			return errClosureChanged
		}
		current, err := q.Member(ctx, user)
		if err != nil {
			return err
		}
		if _, err := q.RemoveMember(ctx, user); err != nil {
			return err
		}
		if err := s.memberRemoved(ctx, tx, user, current.Role, tenantsclient.ReasonAccountClosed); err != nil {
			return err
		}
		// Before the removal commits, as removing a member does (members.go).
		if err := s.apps.Depart(ctx, appsclient.Departure{User: typeid.UserID(user), Workspace: typeid.WorkspaceID(workspace), By: typeid.UserID(user)}); err != nil {
			return err
		}
		return record(ctx, tx, workspace, securitylog.Event{Action: securitylog.MemberLeft, User: user,
			Subjects: map[string]uuid.UUID{"member_id": user}}, user)
	})
	if errors.Is(err, errLastOwner) {
		return errClosureChanged
	}
	return err
}

// personExport is what tenants holds of user: their memberships, and the invitations waiting for them.
func (s *Service) personExport(ctx context.Context, user uuid.UUID) (tenantsclient.PersonExport, error) {
	rows, err := s.memberships(ctx, user)
	if err != nil {
		return tenantsclient.PersonExport{}, err
	}
	out := tenantsclient.PersonExport{Memberships: make([]tenantsclient.ExportedMembership, 0, len(rows)),
		Invitations: []tenantsclient.ExportedInvitation{}}
	for _, m := range rows {
		out.Memberships = append(out.Memberships, tenantsclient.ExportedMembership{Workspace: typeid.WorkspaceID(m.ID), Slug: m.Slug,
			Name: m.Name, Role: m.Role, JoinedAt: m.JoinedAt.UTC()})
	}
	invitations, _, err := s.invitationsTo(ctx, user, store.InviteeInvitationsParams{RowLimit: maxExported})
	if err != nil {
		return tenantsclient.PersonExport{}, err
	}
	for _, i := range invitations {
		out.Invitations = append(out.Invitations, tenantsclient.ExportedInvitation{ID: typeid.InvitationID(i.ID), Workspace: typeid.WorkspaceID(i.TenantID),
			WorkspaceName: i.WorkspaceName, Role: i.Role, Email: i.Email, InvitedBy: typeid.UserID(i.InvitedBy),
			CreatedAt: i.CreatedAt.UTC(), ExpiresAt: i.ExpiresAt.UTC()})
	}
	return out, nil
}

// maxExported is the most invitations an export lists: far more than a person is ever sent at once.
const maxExported = 1000
