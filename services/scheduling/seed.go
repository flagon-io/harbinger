package scheduling

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/localtime"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/scheduling/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's schedule: its technicians as resources
// (seed.DemoResources), each open on seed.DemoCalendar, and the visits of the jobs that have one (seed.DemoJobs, as
// today makes them), each booked for its job, at the seed's fixed IDs. It writes in the workspace's tenant, its own
// tables only.
func (s *Service) Seeder(ws seed.Workspace, resources []seed.Resource, jobs func() []seed.Job) seed.Seeder {
	return seeder{s: s, ws: ws, resources: resources, jobs: jobs}
}

type seeder struct {
	s         *Service
	ws        seed.Workspace
	resources []seed.Resource
	jobs      func() []seed.Job
}

// jobObject is the object a job's visit is booked for, as Field service names it.
const jobObject = "fieldservice.job"

// Seed implements seed.Seeder. seed.Missing makes each resource and booking that doesn't exist yet, leaving one that
// does as it is, and a booking whose time another has taken meanwhile unmade; seed.Reset puts each back as written,
// out of the trash, where its time is still free.
func (sd seeder) Seed(ctx context.Context, mode seed.Mode, _ []seed.Account) error {
	reset := mode == seed.Reset
	loc, err := localtime.Location(seed.DemoZone)
	if err != nil {
		return err
	}
	err = database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, r := range sd.resources {
			user := r.Person.ID.UUID()
			if err := q.SeedResource(ctx, store.SeedResourceParams{ID: r.ID.UUID(), Name: r.Person.Name,
				UserID: &user, Calendar: []byte(seed.DemoCalendar)}); err != nil {
				return fmt.Errorf("%s: %w", r.ID, err)
			}
			if reset {
				if err := q.ResetResource(ctx, store.ResetResourceParams{ID: r.ID.UUID(), Name: r.Person.Name,
					UserID: &user, Calendar: []byte(seed.DemoCalendar)}); err != nil {
					return fmt.Errorf("%s: %w", r.ID, err)
				}
			}
		}
		for _, j := range sd.jobs() {
			if j.Technician < 0 {
				continue
			}
			start := localtime.Time{Local: j.Start, Zone: seed.DemoZone}
			startLocal, err := start.Wall()
			if err != nil {
				return fmt.Errorf("%s: %w", j.Visit, err)
			}
			startAt, _ := start.Instant()
			endAt := startAt.Add(time.Duration(j.Duration) * time.Second)
			endLocal := wall(endAt.In(loc))
			resource := sd.resources[j.Technician].ID.UUID()
			object, prefix, subject := jobObject, "job", j.ID.UUID()
			if err := q.SeedBooking(ctx, store.SeedBookingParams{ID: j.Visit.UUID(), ResourceID: resource,
				StartLocal: startLocal, EndLocal: endLocal, Zone: seed.DemoZone, StartAt: startAt, EndAt: endAt,
				Title: j.Summary, SubjectObject: &object, SubjectID: &subject, SubjectPrefix: &prefix}); err != nil {
				return fmt.Errorf("%s: %w", j.Visit, err)
			}
			if reset {
				if err := q.ResetBooking(ctx, store.ResetBookingParams{ID: j.Visit.UUID(), ResourceID: resource,
					StartLocal: startLocal, EndLocal: endLocal, Zone: seed.DemoZone, StartAt: startAt, EndAt: endAt,
					Title: j.Summary}); err != nil {
					return fmt.Errorf("%s: %w", j.Visit, err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seeding %s's schedule: %w", sd.ws.Slug, err)
	}
	return nil
}
