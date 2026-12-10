package objects

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/objects/internal/store"
)

// seededObject is the custom object every seeded workspace has, so there's one to open, add fields to and keep
// records of from the start.
const seededObject = "custom.project"

// Seeder returns the seed.Seeder that gives each seeded workspace its seeded object.
func (s *Service) Seeder() seed.Seeder { return seeder{s: s} }

type seeder struct{ s *Service }

// Seed implements seed.Seeder: each workspace accounts belong to gets custom.project, as an owner making it would,
// in a revision of its own. One the workspace has already, archived or changed, is left as it is, in either mode: its
// configuration is the workspace's history, which seeding never rewrites.
func (sd seeder) Seed(ctx context.Context, _ seed.Mode, accounts []seed.Account) error {
	seen := map[uuid.UUID]bool{}
	for _, a := range accounts {
		for _, m := range a.Memberships {
			ws := m.Workspace.ID.UUID()
			if seen[ws] {
				continue
			}
			seen[ws] = true
			if err := sd.s.inTenant(ctx, ws, func(tx pgx.Tx, q *store.Queries) error {
				// The head's lock first, so two seedings at once take turns and the second finds the object.
				if err := q.EnsureHead(ctx); err != nil {
					return err
				}
				if _, err := q.LockHead(ctx); err != nil {
					return err
				}
				if _, found, err := sd.s.object(ctx, q, seededObject); err != nil || found {
					return err
				}
				_, err := sd.s.apply(ctx, tx, SourceChange, "Seeded", nil, projectChanges(), false)
				return err
			}); err != nil {
				return fmt.Errorf("seeding %s in %s: %w", seededObject, m.Workspace.Slug, err)
			}
		}
	}
	return nil
}

// projectChanges make the seeded object: a project, numbered, with a name, a stage, a dated budget and a start.
func projectChanges() []Change {
	spec := &ObjectSpec{Label: "Project", PluralLabel: "Projects", Description: "Work done for a customer, start to finish.",
		DisplayField: "name", Numbering: &fields.Numbering{Format: "PRJ-{n:4}"}}
	fs := []fields.Field{
		{Key: "name", Label: "Name", Type: fields.Text, Required: true},
		{Key: "stage", Label: "Stage", Type: fields.Select, Settings: fields.Settings{Options: []fields.Option{
			{Key: "planned", Label: "Planned"}, {Key: "active", Label: "Active"}, {Key: "done", Label: "Done"}}}},
		{Key: "budget", Label: "Budget", Type: fields.Money, EffectiveDated: true,
			Settings: fields.Settings{Currency: "USD"}},
		{Key: "starts", Label: "Starts", Type: fields.Date},
	}
	changes := []Change{{Action: ActionCreate, Kind: KindObject, Key: seededObject, Object: spec}}
	for i := range fs {
		changes = append(changes, Change{Action: ActionCreate, Kind: KindField, Key: seededObject + "." + fs[i].Key,
			Field: &fs[i]})
	}
	return changes
}
