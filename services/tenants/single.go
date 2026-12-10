package tenants

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/config"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Single-workspace mode (WORKSPACE_MODE=single, docs/engineering/workspaces.md#single-workspace-mode): the install runs
// one workspace. The first person to sign up makes it and owns it; after that, making another is refused, and only an
// address with an invitation waiting may have an account made for it, which identity asks here before it makes one
// (SignUpChecksPath). The install's count of workspaces is its own table (workspace_tally), kept by triggers in every
// mode, since no transaction sees every workspace's row.

// WithWorkspaceMode returns the service running as many workspaces as mode says: one, or as many as people make.
func (s *Service) WithWorkspaceMode(mode config.WorkspaceMode) *Service {
	s.single = mode.Single()
	return s
}

// errOneWorkspace is making a workspace in single-workspace mode once the install has its one.
var errOneWorkspace = huma.Error403Forbidden("This Harbinger runs a single workspace, and it has one: ask its " +
	"owners to invite you.")

// claimOnlyWorkspace is the check making a workspace starts with in single-workspace mode, in its transaction: it
// holds the install's count until the transaction ends, and refuses once there's a workspace. Two at once take turns,
// so only the first makes one.
func claimOnlyWorkspace(ctx context.Context, q *store.Queries) error {
	if err := q.LockWorkspaceTally(ctx); err != nil {
		return err
	}
	total, err := q.WorkspaceTotal(ctx)
	if err != nil {
		return err
	}
	if total > 0 {
		return errOneWorkspace
	}
	return nil
}

// SignUpOpen says whether an account may be made for the address: always, but in single-workspace mode, where it may
// only while the install has no workspace yet (its first person makes it), or with an invitation to the address that
// still works, in any workspace. The invitations are read as the address's own would be, under row-level security,
// so nothing else of any workspace's is seen.
func (s *Service) SignUpOpen(ctx context.Context, email string) (bool, error) {
	if !s.single {
		return true, nil
	}
	email = strings.TrimSpace(email)
	open := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		total, err := q.WorkspaceTotal(ctx)
		if err != nil || total == 0 {
			open = err == nil
			return err
		}
		if err := q.LookUpInvitations(ctx, email); err != nil {
			return err
		}
		open, err = q.AddressInvited(ctx, email)
		return err
	})
	return open, err
}

// signUpChecksEndpoint answers identity's question, before it makes an account for an address: whether one may be made.
func (s *Service) signUpChecksEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.SignUpRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		strings.TrimSpace(in.Email) == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	open, err := s.SignUpOpen(r.Context(), in.Email)
	if err != nil {
		slog.ErrorContext(r.Context(), "asking whether an address may sign up", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, tenantsclient.SignUp{Open: open})
}
