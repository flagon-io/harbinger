package tenants

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// A workspace's settings: its name, its slug, and deleting it. A session alone: no app renames or deletes a
// workspace as someone, whatever it was granted.
func (s *Service) registerSettings(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "update-workspace", Extensions: httpapi.AnyMember(), Security: auth.SessionOnly(),
		Method: http.MethodPatch, Path: "/workspaces/{workspaceId}", Tags: tags,
		Summary: "Change a workspace's name or slug",
		Description: "Changes what's sent, as a JSON merge patch: `name` (owners and admins), 1 to 100 characters, " +
			"`slug` (owners), by the rules a new workspace's follows (422 if it's taken), and " +
			"`max_token_lifetime_days` (owners). For 90 days, the old " +
			"slug still finds the workspace for its members (`GET /workspaces?slug=`), so their links keep working; " +
			"no other workspace may take it meanwhile, and this one may take it back. " +
			"`max_token_lifetime_days`, 1 to 366, or null for none, is the workspace's maximum token lifetime: a " +
			"token made to work longer, or forever, is 403 in this workspace, whether it's the workspace's own " +
			"access token, a member's personal access token or an app's, and keeps working everywhere else. It " +
			"revokes nothing: a token that keeps to it, or a shorter policy later, works again. An app's tokens are " +
			"held by how long ago the person last authorized it. Answers with the workspace.",
	}, s.updateWorkspace)
	huma.Register(api, httpapi.RecentSignIn(api, huma.Operation{
		OperationID: "delete-workspace", Extensions: httpapi.Permission("workspace:administer"), Security: auth.SessionOnly(),
		Method: http.MethodDelete, Path: "/workspaces/{workspaceId}", Tags: tags,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete a workspace",
		Description: "Deletes the workspace, for its owners, with its slug typed out in `confirm` (422 if it isn't " +
			"the slug). Its memberships, invitations and old slugs go at once, and the slug is free; nobody reaches " +
			"anything else of it from that moment, and every service's data for it is purged. Where the installation " +
			"bills, its payment method and its customer at the payment provider are deleted first, so nothing of it is " +
			"charged again. A workspace with a legal hold in force isn't deleted: 409, until every hold is released. " +
			"It can't be undone.",
	}), s.deleteWorkspace)
}

type updateWorkspaceInput struct {
	httpapi.InWorkspace
	Body struct {
		Name                 httpapi.Patch[string] `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"Its new name, 1 to 100 characters." example:"Acme Supply"`
		Slug                 httpapi.Patch[string] `json:"slug" required:"false" minLength:"3" maxLength:"40" pattern:"^[a-z0-9][a-z0-9-]*[a-z0-9]$" patternDescription:"lowercase letters, digits and hyphens, starting and ending with a letter or digit" doc:"Its new address: 3 to 40 lowercase letters, digits and single hyphens." example:"acme-supply"`
		MaxTokenLifetimeDays httpapi.Patch[int]    `json:"max_token_lifetime_days" required:"false" minimum:"1" maximum:"366" doc:"Its maximum token lifetime, in days, 1 to 366, or null for none." example:"90"`
	} `contentType:"application/merge-patch+json"`
}

type deleteWorkspaceInput struct {
	httpapi.InWorkspace
	Confirm string `query:"confirm" required:"true" maxLength:"40" doc:"The workspace's slug, typed out: what it takes to delete it." example:"acme"`
}

func (s *Service) updateWorkspace(ctx context.Context, in *updateWorkspaceInput) (*workspaceOutput, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return nil, errSignIn
	}
	var params store.UpdateWorkspaceParams
	if in.Body.Name.Sent {
		name := strings.TrimSpace(in.Body.Name.Value)
		if in.Body.Name.Null || name == "" {
			return nil, invalid("body.name", "is required: 1 to 100 characters")
		}
		if !can(m.Role, renameWorkspace) {
			return nil, errForbidden("rename it")
		}
		params.Name = &name
	}
	if in.Body.Slug.Sent {
		slug := in.Body.Slug.Value
		if in.Body.Slug.Null {
			return nil, invalid("body.slug", "is required")
		}
		if !can(m.Role, administer) {
			return nil, errForbidden("change its slug")
		}
		if strings.Contains(slug, "--") || slices.Contains(reserved, slug) {
			return nil, slugTaken()
		}
		params.Slug = &slug
	}
	var lifetimeDays *int32
	if in.Body.MaxTokenLifetimeDays.Sent {
		if !can(m.Role, administer) {
			return nil, errForbidden("set its maximum token lifetime")
		}
		if days := in.Body.MaxTokenLifetimeDays; !days.Null {
			if days.Value < 1 || days.Value > MaxTokenLifetimeDays {
				return nil, invalid("body.max_token_lifetime_days", "must be 1 to 366 days, or null for none")
			}
			n := int32(days.Value)
			lifetimeDays = &n
		}
	}
	var before, after store.TenantsWorkspace
	err := database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		q := store.New(tx)
		if before, err = q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		if params.Slug != nil {
			// One of its own old slugs, taken back: no longer held from it.
			if err := q.ReleaseOwnSlugs(ctx, []string{*params.Slug}); err != nil {
				return err
			}
		}
		if in.Body.MaxTokenLifetimeDays.Sent {
			if err := q.SetMaxTokenLifetime(ctx, lifetimeDays); err != nil {
				return err
			}
		}
		if after, err = q.UpdateWorkspace(ctx, params); err != nil {
			return err
		}
		if lifetime(after.MaxTokenLifetime) != lifetime(before.MaxTokenLifetime) {
			if err := record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.TokenLifetimeChanged,
				User: user}); err != nil {
				return err
			}
		}
		if after.Slug != before.Slug {
			if err := q.KeepSlug(ctx, store.KeepSlugParams{OldSlug: before.Slug,
				CurrentSlug: after.Slug}); err != nil {
				return err
			}
			if err := q.HoldSlug(ctx, before.Slug); err != nil {
				return err
			}
			if err := record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.SlugChanged,
				User: user}); err != nil {
				return err
			}
		}
		if after.Name != before.Name || after.Slug != before.Slug {
			if err := s.workspaceEvent(ctx, tx, tenantsclient.WorkspaceUpdated, after); err != nil {
				return err
			}
		}
		if after.Name != before.Name {
			return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WorkspaceRenamed, User: user})
		}
		return nil
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "workspaces_slug_key" {
		return nil, slugTaken()
	}
	if err != nil {
		return nil, err
	}
	return &workspaceOutput{Body: Workspace{ID: typeid.WorkspaceID(after.ID), Slug: after.Slug, Name: after.Name, Role: m.Role,
		CreatedAt: after.CreatedAt.UTC(), Plan: s.planOf(after.Plan, after.PlanStatus, after.Complimentary,
			utc(after.ComplimentaryEndsAt)),
		SSORequired: after.SsoRequired, MaxTokenLifetimeDays: lifetimeDaysOf(after.MaxTokenLifetime),
		SampleData: after.SampleData}}, nil
}

func (s *Service) deleteWorkspace(ctx context.Context, in *deleteWorkspaceInput) (*struct{}, error) {
	user, ok := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !ok || !inWorkspace {
		return nil, errSignIn
	}
	if !can(m.Role, administer) {
		return nil, errForbidden("delete it")
	}
	if s.payments == nil {
		return nil, errors.New("tenants: no billing client to tell of a deletion (WithPayments)")
	}
	err := database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		confirmed := func() error {
			w, err := q.CurrentWorkspace(ctx)
			if err == nil && in.Confirm != w.Slug {
				return invalid("confirm", "isn't the workspace's slug: type it out to delete it")
			}
			return err
		}
		if err := confirmed(); err != nil {
			return err
		}
		// A legal hold in force keeps the workspace, before billing is told anything: placing one waits for this
		// transaction, which holds the holds' lock to the end.
		if err := refuseHeld(ctx, q); err != nil {
			return err
		}
		// Billing is told before the deletion commits, so a failure to tell it keeps the workspace, to be deleted
		// again: billing's change is the one that stands should this transaction fail after it, and a workspace with
		// nothing to bill is the safe way to be wrong. And before the members' lock: billing holds its account's lock
		// while it moves a plan here, which takes the members' lock, so waiting on billing while holding that one
		// could wait forever.
		if err := s.payments.Forget(ctx, m.Workspace); err != nil {
			return err
		}
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		if err := confirmed(); err != nil { // its slug may have changed meanwhile
			return err
		}
		if err := q.ReleaseOwnSlugs(ctx, nil); err != nil { // its old slugs are free, as its slug is
			return err
		}
		if _, err := q.DeleteWorkspace(ctx); err != nil {
			return err
		}
		if err := s.workspaceDeleted(ctx, tx, m.Workspace, tenantsclient.DeletedByOwner); err != nil {
			return err
		}
		// The workspace's log outlives it, but no one can read it any more: the deleting owner's own log says it too.
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.WorkspaceDeleted, User: user,
			Subjects: map[string]uuid.UUID{"workspace_id": m.Workspace}}, user)
	})
	if isHeld(err) {
		return nil, errHeld
	}
	if err != nil {
		return nil, err
	}
	return nil, nil
}
