package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/tasks/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's tasks (seed.DemoTasks, as today makes them), at the
// seed's fixed IDs, each made by its maker for its assignee, on its customer or job or on none, and recording the
// events making one does, so whoever it's for is told. It writes in the workspace's tenant, its own tables only.
func (s *Service) Seeder(ws seed.Workspace, tasks func() []seed.Task) seed.Seeder {
	return seeder{s: s, ws: ws, tasks: tasks}
}

type seeder struct {
	s     *Service
	ws    seed.Workspace
	tasks func() []seed.Task
}

// Seed implements seed.Seeder. seed.Missing makes each task that doesn't exist yet and leaves one that does as it
// is; seed.Reset puts each back as written, out of the trash, open or done as the seed has it, recording what that
// changed.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	for _, t := range sd.tasks() {
		if err := sd.seed(ctx, mode, t); err != nil {
			return fmt.Errorf("seeding %s's tasks: %s: %w", sd.ws.Slug, t.ID, err)
		}
	}
	return nil
}

func (sd seeder) seed(ctx context.Context, mode seed.Mode, t seed.Task) error {
	maker, owner := t.CreatedBy.ID.UUID(), t.Assignee.ID.UUID()
	ctx = auth.WithUser(ctx, maker)
	p := store.CreateTaskParams{ID: t.ID.UUID(), Title: t.Title, Description: t.Description, Status: statusTodo,
		OwnerID: &owner, CreatedBy: &maker}
	if t.DueOn != "" {
		day, err := time.Parse(time.DateOnly, t.DueOn)
		if err != nil {
			return err
		}
		p.DueOn = pgtype.Date{Time: day, Valid: true}
	}
	p.DueKey = dueKey(p.DueOn, nil)
	if t.Object != "" {
		p.ObjectKey, p.RecordID = &t.Object, &t.Record
	}
	if t.Done {
		// Done the day it was due, at the end of the working day.
		at := p.DueOn.Time.Add(22 * time.Hour)
		p.Status, p.CompletedAt, p.CompletedBy = statusDone, &at, &owner
	}
	return database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		made, err := q.CreateTask(ctx, p)
		if err == nil {
			return sd.s.recordEvents(ctx, tx, store.TasksTask{}, made, true)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if mode != seed.Reset {
			return nil // there already, and seed.Missing leaves it be
		}
		restored, err := q.RestoreSeededTask(ctx, p.ID)
		if err != nil {
			return err
		}
		before, err := q.LockTask(ctx, p.ID)
		if err != nil {
			return err
		}
		if restored == 0 && sameTask(before, p) {
			return nil // as written
		}
		after, err := q.SaveTask(ctx, store.SaveTaskParams{ID: p.ID, Title: p.Title, Description: p.Description,
			Status: p.Status, OwnerID: p.OwnerID, DueOn: p.DueOn, DueKey: p.DueKey, CompletedAt: p.CompletedAt,
			CompletedBy: p.CompletedBy, UpdatedBy: &maker})
		if err != nil {
			return err
		}
		return sd.s.recordEvents(ctx, tx, before, after, false)
	})
}
