package webhooks

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/webhooks/internal/store"
)

// The service's part of an import (internal/export): a workspace's webhooks come through, each with a signing secret
// of its own and switched off, since its receiver checks deliveries against the old workspace's secret; an owner
// rotates it, gives the receiver the new one, and turns it on. Deliveries and their attempts are a record of what the
// old workspace sent, and stay with it.

// withImports is kinds with their imports.
func (s *Service) withImports(kinds []export.Kind) []export.Kind {
	for i, k := range kinds {
		switch k.Name {
		case "webhooks":
			kinds[i].Import = export.ImportInfo{Imported: true, Fresh: []string{"id", "active", "created_by",
				"created_at", "updated_at"}, Note: "Each comes through switched off, with a new signing secret: " +
				"rotate it, give the receiver the new one, then turn the webhook on. A webhook the workspace has " +
				"to the same URL is updated, not added again."}
			kinds[i].Importer = &export.Importer{Source: webhookSource, Apply: s.importWebhook,
				Revert: revertWebhook}
		case "deliveries", "attempts":
			kinds[i].Import = export.ImportInfo{Note: "What a workspace sent is its own record: it isn't imported."}
		}
	}
	return kinds
}

// A webhook, as an import takes it.
type importedWebhook struct {
	ID          string   `json:"id"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	EventTypes  []string `json:"event_types"`
}

func webhookSource(row jsontext.Value) (string, error) {
	var in importedWebhook
	if err := json.Unmarshal(row, &in); err != nil {
		return "", err
	}
	return in.ID, nil
}

func refused(why string) export.Result { return export.Result{Outcome: export.Invalid, Message: why} }

func (s *Service) importWebhook(ctx context.Context, tx pgx.Tx, row export.Row) (export.Result, error) {
	var in importedWebhook
	if err := json.Unmarshal(row.Data, &in); err != nil {
		return refused("It isn't a webhook's row."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	u, err := checkURL("url", in.URL)
	if err != nil {
		return refused("Its URL isn't one a webhook is sent to: an https URL on the public internet, on port 443."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	types, err := s.checkEventTypes("event_types", in.EventTypes)
	if err != nil {
		return refused("It names an event type this installation doesn't send."), nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	description := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(description) > 200 {
		return refused("Its description is longer than 200 characters."), nil
	}
	q := store.New(tx)
	var have store.WebhooksEndpoint
	found := false
	if id, err := uuid.Parse(row.Target); err == nil {
		have, err = q.GetEndpoint(ctx, id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return export.Result{}, err
		}
		found = err == nil
	}
	// The webhook keeps its ID where it can, as a client that names what it adds does: one the workspace has already
	// is the same webhook, imported before or never gone.
	var keep *uuid.UUID
	if source, err := typeid.Parse[typeid.WebhookID](row.Source); !found && err == nil && typeid.IsV7(source) {
		id := source.UUID()
		have, err = q.GetEndpoint(ctx, id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return export.Result{}, err
		}
		if found = err == nil; !found {
			keep = &id
		}
	}
	if !found {
		have, err = q.EndpointByURL(ctx, u)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return export.Result{}, err
		}
		found = err == nil
	}
	if found {
		return s.updateImported(ctx, tx, row, have, description, types)
	}
	if err := q.LockEndpoints(ctx); err != nil {
		return export.Result{}, err
	}
	if n, err := q.CountEndpoints(ctx); err != nil {
		return export.Result{}, err
	} else if n >= MaxEndpoints {
		return export.Result{Outcome: export.Skip, Message: "The workspace has 20 webhooks, the most it may: " +
			"remove one, then import again."}, nil
	}
	note := "Switched off, with a new signing secret: rotate it, give the receiver the new one, then turn it on."
	if keep == nil {
		id := uuid.NewV7()
		keep = &id
	}
	res := export.Result{Outcome: export.Create, Target: keep.String(), Message: note}
	if row.DryRun {
		return res, nil
	}
	actor := row.Actor
	_, _, _, err = s.addEndpoint(ctx, tx, q, row.Workspace, row.Actor, store.CreateEndpointParams{ID: keep, Url: u,
		Description: description, Active: false, EventTypes: types, CreatedBy: &actor})
	return res, err
}

// updateImported brings a webhook the workspace has in line with an imported one: its description and event types.
// Whether it's on stays as the workspace has it.
func (s *Service) updateImported(ctx context.Context, tx pgx.Tx, row export.Row, have store.WebhooksEndpoint,
	description string, types []string) (export.Result, error) {
	diff := map[string]export.Diff{}
	if have.Description != description {
		diff["description"] = export.Diff{From: jsonOf(have.Description), To: jsonOf(description)}
	}
	if !slices.Equal(have.EventTypes, types) {
		diff["event_types"] = export.Diff{From: jsonOf(have.EventTypes), To: jsonOf(types)}
	}
	if len(diff) == 0 {
		return export.Result{Outcome: export.Unchanged, Target: have.ID.String()}, nil
	}
	res := export.Result{Outcome: export.Update, Target: have.ID.String(), Diff: diff,
		Before: jsonOf(importedWebhook{URL: have.Url, Description: have.Description, EventTypes: have.EventTypes})}
	if row.DryRun {
		return res, nil
	}
	return res, setWebhook(ctx, tx, row.Workspace, row.Actor, have.ID, description, types)
}

func setWebhook(ctx context.Context, tx pgx.Tx, workspace, actor, id uuid.UUID, description string,
	types []string) error {
	if types == nil {
		types = []string{}
	}
	if _, err := store.New(tx).UpdateEndpoint(ctx, store.UpdateEndpointParams{Description: &description,
		EventTypes: types, ID: id}); err != nil {
		return err
	}
	return securitylog.ForWorkspace(ctx, tx, workspace, securitylog.Event{Action: securitylog.WebhookUpdated,
		User: actor, Subjects: map[string]uuid.UUID{"webhook_id": id}})
}

func revertWebhook(ctx context.Context, tx pgx.Tx, c export.Change) error {
	id, err := uuid.Parse(c.Target)
	if err != nil {
		return err
	}
	q := store.New(tx)
	if c.Action == export.Create {
		n, err := q.DeleteEndpoint(ctx, store.DeleteEndpointParams{ID: id})
		if err != nil || n == 0 {
			return err
		}
		return securitylog.ForWorkspace(ctx, tx, c.Workspace, securitylog.Event{Action: securitylog.WebhookDeleted,
			User: c.Actor, Subjects: map[string]uuid.UUID{"webhook_id": id}})
	}
	var before importedWebhook
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return err
	}
	if _, err := q.GetEndpoint(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil // removed since: nothing to put back
	} else if err != nil {
		return err
	}
	return setWebhook(ctx, tx, c.Workspace, c.Actor, id, before.Description, before.EventTypes)
}

func jsonOf(v any) jsontext.Value {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // strings and lists of them: they encode
	}
	return raw
}
