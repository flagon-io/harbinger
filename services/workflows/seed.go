package workflows

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/workflows/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's workflows (seed.DemoWorkflows), at the seed's fixed
// IDs, each owned by the member the seed names, its definition checked as saving one checks it: an event type it may
// follow (WithProducers), and actions from the catalog with the inputs each takes. It writes in the workspace's
// tenant, its own tables only, its triggers indexed as saving does.
func (s *Service) Seeder(ws seed.Workspace, workflows []seed.Workflow) seed.Seeder {
	return seeder{s: s, ws: ws, workflows: workflows}
}

type seeder struct {
	s         *Service
	ws        seed.Workspace
	workflows []seed.Workflow
}

// Seed implements seed.Seeder. seed.Missing makes each workflow that doesn't exist yet and leaves one that does as it
// is; seed.Reset puts each back as written, active and out of the trash, a new version of what it does if that
// changed.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	// Every action the catalog has, whether or not this process can take it: the seed runs without the API's handler,
	// and the server that runs the workflows has it.
	actions := map[string]ActionKind{}
	for _, a := range catalog() {
		actions[a.Name] = a
	}
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, w := range sd.workflows {
			var d Definition
			if err := json.Unmarshal([]byte(w.Definition), &d); err != nil {
				return fmt.Errorf("%s: %w", w.ID, err)
			}
			if d.Conditions == nil {
				d.Conditions = []Condition{}
			}
			if errs := d.check("definition", sd.s.triggerTypes(), actions); len(errs) > 0 {
				return fmt.Errorf("%s: %w", w.ID, errors.Join(errs...))
			}
			def, err := json.Marshal(d, json.Deterministic(true))
			if err != nil {
				return err
			}
			id, owner := w.ID.UUID(), w.Owner.ID.UUID()
			reset := mode == seed.Reset
			if have, err := q.GetWorkflow(ctx, id); err == nil && have.Name == w.Name &&
				have.Description == w.Description && have.Status == statusActive && have.DeletedAt == nil &&
				have.OwnerID == owner && sameJSON(have.Definition, def) {
				reset = false // as written
			}
			if err := q.SeedWorkflow(ctx, store.SeedWorkflowParams{ID: id, Name: w.Name, Description: w.Description,
				Definition: def, OwnerID: owner, Reset: reset}); err != nil {
				return fmt.Errorf("%s: %w", w.ID, err)
			}
			row, err := q.GetWorkflow(ctx, id)
			if err != nil {
				return err
			}
			if err := q.InsertWorkflowVersion(ctx, store.InsertWorkflowVersionParams{WorkflowID: id,
				Version: row.DefinitionVersion, Definition: row.Definition, CreatedBy: &owner}); err != nil {
				return err
			}
			if err := indexTriggers(ctx, q, row); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's workflows: %w", sd.ws.Slug, err)
	}
	return nil
}
