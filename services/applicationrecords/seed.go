package applicationrecords

import (
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/services/applicationrecords/internal/store"
)

// Seeder returns the seed.Seeder that makes a seeded workspace's jurisdictions (seed.DemoJurisdictions) and the
// records of what its technicians applied (seed.DemoApplications, from its jobs, asked for when it seeds), at the
// seed's fixed IDs. It writes in the workspace's tenant, its own tables only.
//
// Records are appended, never changed, whatever the mode: one already there is left as it was, and a seeding again
// adds only what's missing. A jurisdiction whose code the workspace already has, made by anyone, is left as it is.
func (s *Service) Seeder(ws seed.Workspace, jurisdictions []seed.Jurisdiction,
	applications func() []seed.Application) seed.Seeder {
	return seeder{s: s, ws: ws, jurisdictions: jurisdictions, applications: applications}
}

type seeder struct {
	s             *Service
	ws            seed.Workspace
	jurisdictions []seed.Jurisdiction
	applications  func() []seed.Application
}

// digest is a seeded row's create fingerprint: its own ID's, since no client sent it.
func digest(id [16]byte) []byte {
	sum := sha256.Sum256(append([]byte("seed:"), id[:]...))
	return sum[:]
}

// Seed implements seed.Seeder.
func (sd seeder) Seed(ctx context.Context, _ seed.Mode, _ []seed.Account) error {
	err := database.InTenant(ctx, sd.s.pool, sd.ws.ID.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		for _, j := range sd.jurisdictions {
			_, err := q.JurisdictionByCode(ctx, j.Code)
			if err == nil {
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if _, err := q.InsertJurisdiction(ctx, store.InsertJurisdictionParams{ID: j.ID.UUID(), Code: j.Code,
				Name: j.Name, RequiredFields: j.RequiredFields, RetentionYears: j.RetentionYears,
				CreateDigest: digest(j.ID.UUID())}); err != nil {
				return fmt.Errorf("%s: %w", j.Code, err)
			}
		}
		for _, a := range sd.applications() {
			if _, err := q.InsertRecord(ctx, recordOf(a)); err != nil {
				return fmt.Errorf("%s: %w", a.ID, err)
			}
		}
		// Each seeded record is told of once, as one made through the API is, so what follows them counts them;
		// those seeded before application records had events too.
		return sd.s.publishUnpublished(ctx, tx)
	})
	if err != nil {
		return fmt.Errorf("seeding %s's application records: %w", sd.ws.Slug, err)
	}
	return nil
}

// recordOf is a seeded application as the row it's appended as: a snapshot of its job's customer and place, its
// product and its technician.
func recordOf(a seed.Application) store.InsertRecordParams {
	pl := a.Job.Customer.Place
	address, _ := json.Marshal(Address{Country: pl.Country, Lines: pl.Lines, Locality: pl.Locality, Region: pl.Region,
		PostalCode: pl.PostalCode})
	str := func(s string) *string { return &s }
	return store.InsertRecordParams{
		ID: a.ID.UUID(), Jurisdiction: a.Jurisdiction,
		ProductItemID: new(a.Product.ID.UUID()), ProductName: a.Product.Name,
		ProductRegistrationNumber: a.Product.RegistrationNumber, ProductActiveIngredient: a.Product.ActiveIngredient,
		AmountValue: a.Amount, AmountUnit: a.AmountUnit, RateValue: str(a.Rate), RateUnit: str(a.RateUnit),
		Target: a.Target, Method: a.Method,
		TemperatureValue: str(a.TemperatureF), TemperatureUnit: str("F"),
		WindSpeedValue: str(a.WindMPH), WindSpeedUnit: str("mph"), WindDirection: a.WindFrom,
		WeatherConditions: "Clear", AppliedAt: a.AppliedAt, Zone: seed.DemoZone,
		ApplicatorID: new(a.Applicator.ID.UUID()), ApplicatorName: a.Applicator.Name, ApplicatorLicense: a.License,
		CustomerID: new(a.Job.Customer.ID.UUID()), CustomerName: a.Job.Customer.Name,
		PlaceID: new(pl.ID.UUID()), Address: address, Longitude: new(pl.Point.Longitude), Latitude: new(pl.Point.Latitude),
		JobID: new(a.Job.ID.UUID()), Location: a.Location,
		RecordedAt: a.AppliedAt, RecordedLongitude: new(pl.Point.Longitude), RecordedLatitude: new(pl.Point.Latitude),
		CreatedBy: new(a.Applicator.ID.UUID()), CreateDigest: digest(a.ID.UUID()),
	}
}
