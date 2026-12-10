package ai

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/ai/internal/store"
)

// The service's part of a workspace's export and import (internal/export): the workspace's AI policy, whether its
// members have the assistant. An import sets it as the owner who imports, and the security log records it as the
// same change made by hand.

// Components implements service.Components: its import ledger's tables, in its schema.
func (s *Service) Components() []migrate.Source {
	return []migrate.Source{export.LedgerMigrations(Name)}
}

// Internal is the service's internal handler, for the calls of other services: its part of a workspace's export
// and import, by the contract every part keeps.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	kinds := s.exportKinds()
	export.Mount(mux, kinds...)
	export.MountImports(mux, s.pool, Name, kinds...)
	return mux
}

// ExportedPolicy is the workspace's AI policy, as its export holds it.
type ExportedPolicy struct {
	AssistantEnabled bool          `json:"assistant_enabled"`
	UpdatedBy        typeid.UserID `json:"updated_by"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// exportKinds are the service's kinds.
func (s *Service) exportKinds() []export.Kind {
	return []export.Kind{{
		Name: "policies", Description: "The workspace's AI policy: whether its members " +
			"have the assistant. None while its owners never set one, and the assistant is on.",
		Columns: []string{"assistant_enabled", "updated_by", "updated_at"},
		Import: export.ImportInfo{Imported: true, Fresh: []string{"updated_by", "updated_at"},
			Note: "Whether the assistant is on comes through, set by the owner who imports."},
		Read:     s.exportPolicy,
		Importer: &export.Importer{Source: policySource, Apply: importPolicy, Revert: revertPolicy},
	}}
}

func (s *Service) exportPolicy(ctx context.Context, workspace uuid.UUID, cursor string, _ int) ([]any, string,
	error) {
	if cursor != "" {
		return nil, "", export.ErrCursor // its one row, if any, comes on the first page
	}
	var p store.AiPolicy
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		p, err = store.New(tx).GetPolicy(ctx)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	return []any{ExportedPolicy{AssistantEnabled: p.AssistantEnabled, UpdatedBy: typeid.UserID(p.UpdatedBy),
		UpdatedAt: p.UpdatedAt.UTC()}}, "", nil
}

// policySource is a policy's source ID: a workspace has one, so it's always the same.
func policySource(jsontext.Value) (string, error) { return "policy", nil }

// importedPolicy is a policy, as an import takes it and as its undo restores it: nil, the default, for none.
type importedPolicy struct {
	AssistantEnabled *bool `json:"assistant_enabled"`
}

func importPolicy(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedPolicy
	if err := json.Unmarshal(row.Data, &in); err != nil || in.AssistantEnabled == nil {
		return export.Result{Outcome: export.Invalid, Message: "It isn't an AI policy's row."}, nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	q := store.New(tx)
	var before importedPolicy
	have, err := q.GetPolicy(ctx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return export.Result{}, err
	default:
		before.AssistantEnabled = &have.AssistantEnabled
	}
	target := typeid.WorkspaceID(row.Workspace).String()
	// No policy is the default, on: a policy that's on changes nothing a member sees.
	if enabled(before) == *in.AssistantEnabled {
		return export.Result{Outcome: export.Unchanged, Target: target}, nil
	}
	raw, err := json.Marshal(before)
	if err != nil {
		return export.Result{}, err
	}
	res := export.Result{Outcome: export.Update, Target: target, Before: raw,
		Diff: map[string]export.Diff{"assistant_enabled": {From: boolValue(enabled(before)),
			To: boolValue(*in.AssistantEnabled)}}}
	if row.DryRun {
		return res, nil
	}
	return res, setPolicy(ctx, tx, row.Workspace, row.Actor, in.AssistantEnabled)
}

func revertPolicy(ctx context.Context, tx pgx.Tx, c export.Change) error {
	var before importedPolicy
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	return setPolicy(ctx, tx, c.Workspace, c.Actor, before.AssistantEnabled)
}

// setPolicy sets the transaction's workspace's policy, or removes it for the default (nil), as actor, and records it.
func setPolicy(ctx context.Context, tx pgx.Tx, workspace, actor uuid.UUID, assistant *bool) error {
	q := store.New(tx)
	on := true
	if assistant == nil {
		if err := q.DeletePolicy(ctx); err != nil {
			return err
		}
	} else {
		if _, err := q.SetPolicy(ctx, store.SetPolicyParams{AssistantEnabled: *assistant, UpdatedBy: actor}); err != nil {
			return err
		}
		on = *assistant
	}
	action := securitylog.AssistantTurnedOff
	if on {
		action = securitylog.AssistantTurnedOn
	}
	return securitylog.ForWorkspace(ctx, tx, workspace, securitylog.Event{Action: action, User: actor})
}

func enabled(p importedPolicy) bool { return p.AssistantEnabled == nil || *p.AssistantEnabled }

func boolValue(b bool) jsontext.Value {
	if b {
		return jsontext.Value("true")
	}
	return jsontext.Value("false")
}
