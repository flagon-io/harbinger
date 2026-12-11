package places

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/services/places/internal/store"
)

// The validations an address may have.
const (
	unvalidated      = "unvalidated"
	validated        = "validated"
	needsReview      = "needs_review"
	customerAsserted = "customer_asserted"
	overridden       = "overridden"
)

var queue = jobs.NewQueue(Name)

const (
	// geocodeKind places one address: geocodes it (unless the request's seed did), keeps the answer as an observation,
	// chooses its point, works out its zone and jurisdictions, and its validation. Keyed by the address, so a retried
	// or duplicated job places it once.
	geocodeKind = "places.geocode"
	// upkeepKind is a workspace's daily upkeep: what licenses make us delete, deleted; and a slice of the oldest place
	// references and of the addresses no provider has confirmed, placed again.
	upkeepKind = "places.upkeep"
)

// The rolling refreshes' windows and slices: each day takes the oldest of each kind, so the whole table cycles within
// its window and the load stays flat.
const (
	refreshRefsAfter = 365 * 24 * time.Hour
	recheckAfter     = 30 * 24 * time.Hour
	slice            = 100
)

// Background implements service.Background: its job runner, paced to its database.
func (s *Service) Background(ctx context.Context) error {
	return s.runner(jobs.NewPacer(s.pool)).Run(ctx)
}

func (s *Service) runner(pacer *jobs.Pacer) *jobs.Runner {
	r := jobs.NewRunner(queue, s.pool, pacer, slog.Default())
	// A geocoder's rate limit is the queue's to keep: a few at once, never a stampede.
	r.Register(jobs.Kind{Name: geocodeKind, Handler: s.geocodeJob, Concurrency: 4},
		jobs.Kind{Name: upkeepKind, Handler: s.upkeepJob, Lease: 2 * time.Minute})
	return r
}

// RunDue runs the queue's due jobs once, for tests and the seed.
func (s *Service) RunDue(ctx context.Context) (int, error) { return s.runner(nil).RunDue(ctx, 100) }

type geocodeJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Address   uuid.UUID `json:"address_id"`
	// Seeded is an address the request already geocoded: the job works out the rest without asking again.
	Seeded bool `json:"seeded"`
}

type upkeepJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
}

// enqueueGeocode queues the address's placing in tx, unless it's queued already; with no geocoder, there's nothing to
// do in the background.
func (s *Service) enqueueGeocode(ctx context.Context, tx jobs.DB, tenant, id uuid.UUID, seeded bool) error {
	if s.geocoder == nil {
		return nil
	}
	_, err := queue.Enqueue(ctx, tx, geocodeKind, geocodeJob{Workspace: tenant, Address: id, Seeded: seeded},
		jobs.Key(id.String()))
	if errors.Is(err, jobs.ErrDuplicate) {
		return nil
	}
	return err
}

// ensureUpkeep makes the workspace's daily upkeep, if it hasn't one: with its first address.
func ensureUpkeep(ctx context.Context, tx jobs.DB, tenant uuid.UUID) error {
	return queue.Ensure(ctx, tx, upkeepKind, tenant.String(), upkeepJob{Workspace: tenant}, 24*time.Hour)
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// checkEntered checks a normalized address, saying what's wrong at field.
func checkEntered(a geo.Address, field string) error {
	switch {
	case !countryCode.MatchString(a.Country):
		return httpapi.Invalid(field+".country", "must be a country's two-letter code, such as US")
	case len(a.Lines) == 0:
		return httpapi.Invalid(field+".lines", "needs at least one line")
	case len(a.Lines) > 5:
		return httpapi.Invalid(field+".lines", "has more than 5 lines")
	}
	for _, l := range a.Lines {
		if len([]rune(l)) > 200 {
			return httpapi.Invalid(field+".lines", "has a line longer than 200 characters")
		}
	}
	for name, v := range map[string]string{"unit": a.Unit, "dependent_locality": a.DependentLocality,
		"locality": a.Locality, "region": a.Region} {
		if len([]rune(v)) > 100 {
			return httpapi.Invalid(field+"."+name, "is longer than 100 characters")
		}
	}
	for name, v := range map[string]string{"postal_code": a.PostalCode, "sorting_code": a.SortingCode} {
		if len([]rune(v)) > 20 {
			return httpapi.Invalid(field+"."+name, "is longer than 20 characters")
		}
	}
	return nil
}

// enteredOf is the address as it was first entered.
func enteredOf(r store.PlacesAddress) geo.Address {
	s := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	return geo.Address{Country: r.Country, Lines: r.Lines, Unit: s(r.Unit), DependentLocality: s(r.DependentLocality),
		Locality: s(r.Locality), Region: s(r.Region), PostalCode: s(r.PostalCode), SortingCode: s(r.SortingCode)}
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// outcome is what asking the geocoder for an address came to.
type outcome struct {
	geocode *geo.Geocode
	// noMatch is a geocoder that doesn't know the address.
	noMatch bool
}

// seed is the seed geocode, on a request's path, bounded by seedTimeout: no geocoder, a slow one or a failing one
// leaves the address to the job, never failing the request.
func (s *Service) seed(ctx context.Context, a geo.Address) (outcome, bool) {
	if s.geocoder == nil {
		return outcome{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, s.seedTimeout)
	defer cancel()
	g, err := s.geocoder.Geocode(ctx, a)
	switch {
	case errors.Is(err, geo.ErrNoMatch):
		return outcome{noMatch: true}, true
	case err != nil:
		slog.WarnContext(ctx, "an address's seed geocode failed: the job places it", "error", err.Error())
		return outcome{}, false
	}
	return outcome{geocode: &g}, true
}

// errIDTaken is a client-made ID another address in the workspace already has.
var errIDTaken = httpapi.IDTaken()

// resolve finds the workspace's address by a's match key, or adds it with id (a client's, or nil for a new one): its
// seed geocode made first, outside the transaction, then the row, its observation, its placing and its job written
// in one. created is whether it was added. Claims the request's Idempotency-Key, where it has one.
func (s *Service) resolve(ctx context.Context, tenant uuid.UUID, id *uuid.UUID, a geo.Address, by *uuid.UUID) (
	store.PlacesAddress, bool, error) {
	a = geo.Normalize(a)
	key := geo.MatchKey(a)
	existing := func(q *store.Queries) (store.PlacesAddress, error) {
		row, err := q.AddressByMatchKey(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) && id != nil {
			// Not by its key: the ID must be another address's, which the client can't have.
			return row, errIDTaken
		}
		return row, err
	}
	var found store.PlacesAddress
	err := database.InTenant(ctx, s.pool, tenant, func(tx pgx.Tx) (err error) {
		found, err = store.New(tx).AddressByMatchKey(ctx, key)
		return err
	})
	if err == nil {
		return found, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return store.PlacesAddress{}, false, err
	}
	seeded, tried := s.seed(ctx, a)
	newID := uuid.NewV7()
	if id != nil {
		newID = *id
	}
	var row store.PlacesAddress
	created := true
	err = database.InTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		var err error
		row, err = q.CreateAddress(ctx, store.CreateAddressParams{ID: newID, MatchKey: key, Country: a.Country,
			Lines: a.Lines, Unit: orNil(a.Unit), DependentLocality: orNil(a.DependentLocality),
			Locality: orNil(a.Locality), Region: orNil(a.Region), PostalCode: orNil(a.PostalCode),
			SortingCode: orNil(a.SortingCode), CreatedBy: by})
		if errors.Is(err, pgx.ErrNoRows) {
			// Someone added it meanwhile, or the ID is taken.
			created = false
			row, err = existing(q)
			return err
		}
		if err != nil {
			return err
		}
		if tried {
			if row, err = s.observe(ctx, q, row, seeded, by); err != nil {
				return err
			}
		}
		if err := s.enqueueGeocode(ctx, tx, tenant, row.ID, tried); err != nil {
			return err
		}
		return ensureUpkeep(ctx, tx, tenant)
	})
	return row, created, err
}

// observe keeps what the geocoder answered for the address as an observation (unless it's the same as the last one
// from that source), then places the address again from all of them.
func (s *Service) observe(ctx context.Context, q *store.Queries, row store.PlacesAddress, o outcome, by *uuid.UUID) (
	store.PlacesAddress, error) {
	now := s.now().UTC()
	p := placement{validation: row.Validation, validated: true, by: by}
	if g := o.geocode; g != nil {
		obs, err := q.GeocodesOf(ctx, row.ID)
		if err != nil {
			return row, err
		}
		if !repeats(obs, *g) {
			if _, err := q.AddGeocode(ctx, observation(row.ID, *g, now, by)); err != nil {
				return row, err
			}
		}
		p.geocode = g
		p.validation = verdict(enteredOf(row), g, row.Validation)
	} else if o.noMatch {
		p.validation, p.dropRef = noMatchVerdict(row), true
	}
	return s.place(ctx, q, row, p)
}

// repeats says whether g is what its source last answered, so a retried job doesn't keep it twice.
func repeats(obs []store.PlacesGeocode, g geo.Geocode) bool {
	for _, o := range obs { // newest first
		if o.Source != g.Source {
			continue
		}
		return o.Latitude == g.Point.Latitude && o.Longitude == g.Point.Longitude && o.Precision == string(g.Precision) &&
			deref(o.PlaceRef) == g.PlaceRef
	}
	return false
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func observation(address uuid.UUID, g geo.Geocode, now time.Time, by *uuid.UUID) store.AddGeocodeParams {
	p := store.AddGeocodeParams{AddressID: address, Source: g.Source, Latitude: g.Point.Latitude,
		Longitude: g.Point.Longitude, Precision: string(g.Precision), PlaceRef: orNil(g.PlaceRef),
		Keepable: g.Keep.Keepable(), FetchedAt: now, CreatedBy: by}
	if u := g.Keep.Until(now); u != nil {
		p.KeepUntil = pgtype.Timestamptz{Time: *u, Valid: true}
	}
	if g.Standard != nil {
		p.Standardized, _ = json.Marshal(g.Standard, json.Deterministic(true))
	}
	return p
}

// verdict is the address's validation once a provider has answered: confirmed when the point can be routed to and its
// postal code agrees with the one entered; to review when the point is too coarse, or the provider changed the postal
// code. A person's override stands.
func verdict(a geo.Address, g *geo.Geocode, current string) string {
	if current == overridden {
		return current
	}
	if !g.Precision.Routable() {
		return needsReview
	}
	if g.Standard != nil && !samePostalCode(a.PostalCode, g.Standard.PostalCode) {
		return needsReview
	}
	return validated
}

// noMatchVerdict is the address's validation when no provider knows it: asserted, once a person has pinned it; as it
// was otherwise.
func noMatchVerdict(row store.PlacesAddress) string {
	if row.Source != nil && *row.Source == geo.PersonPin && row.Validation != overridden {
		return customerAsserted
	}
	return row.Validation
}

// samePostalCode compares two postal codes as written, case and spaces aside, a longer one agreeing with its prefix
// (a US ZIP+4 with its ZIP); either missing agrees.
func samePostalCode(a, b string) bool {
	norm := func(s string) string {
		return strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "-", ""))
	}
	a, b = norm(a), norm(b)
	if a == "" || b == "" {
		return true
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// placement is what to change as an address is placed again.
type placement struct {
	// geocode is a provider's new answer: its reference and standardized form are kept, under its license.
	geocode *geo.Geocode
	// validation is the address's validation now; validated says it was checked now.
	validation string
	validated  bool
	// jurisdiction is the areas at the point, from a reverse geocode.
	jurisdiction *geo.Jurisdiction
	// dropRef is a provider that no longer knows the address: its reference goes.
	dropRef bool
	by      *uuid.UUID
}

// choose is the observation the address's point comes from, by rule: a person's pin, then a provider's point we may
// keep and build on, the most precise, then the newest. Points a license lets us keep only for a while are never
// the stored point. obs are newest first.
func choose(obs []store.PlacesGeocode) *store.PlacesGeocode {
	var best *store.PlacesGeocode
	rank := func(o store.PlacesGeocode) int {
		if o.Source == geo.PersonPin {
			return -1
		}
		return geo.Precision(o.Precision).Rank()
	}
	for i := range obs {
		o := obs[i]
		if !o.Keepable {
			continue
		}
		if best == nil || rank(o) < rank(*best) {
			best = &obs[i]
		}
	}
	return best
}

// place writes the address's point, zone, reference, standardized form and validation from its observations and p.
func (s *Service) place(ctx context.Context, q *store.Queries, row store.PlacesAddress, p placement) (
	store.PlacesAddress, error) {
	now := s.now().UTC()
	obs, err := q.GeocodesOf(ctx, row.ID)
	if err != nil {
		return row, err
	}
	params := store.SavePlacementParams{ID: row.ID, PlaceRef: row.PlaceRef, PlaceRefSource: row.PlaceRefSource,
		PlaceCheckedAt: row.PlaceCheckedAt, Standardized: row.Standardized, StandardizedSource: row.StandardizedSource,
		StandardizedUntil: row.StandardizedUntil, Validation: row.Validation, ValidatedAt: row.ValidatedAt,
		Jurisdiction: row.Jurisdiction, UpdatedBy: p.by}
	if best := choose(obs); best != nil {
		params.Latitude, params.Longitude = &best.Latitude, &best.Longitude
		params.Precision, params.Source = &best.Precision, &best.Source
		params.GeocodedAt = pgtype.Timestamptz{Time: best.FetchedAt, Valid: true}
		if z, err := geo.Zone(geo.Point{Latitude: best.Latitude, Longitude: best.Longitude}); err == nil {
			params.Zone = &z
		}
		if row.Latitude == nil || *row.Latitude != best.Latitude || *row.Longitude != best.Longitude {
			// A point that moved has its jurisdictions worked out again.
			params.Jurisdiction = nil
		}
	} else {
		params.Jurisdiction = nil
	}
	if g := p.geocode; g != nil {
		if g.PlaceRef != "" {
			params.PlaceRef, params.PlaceRefSource = &g.PlaceRef, &g.Source
			params.PlaceCheckedAt = pgtype.Timestamptz{Time: now, Valid: true}
		}
		if g.Standard != nil {
			params.Standardized, _ = json.Marshal(g.Standard, json.Deterministic(true))
			params.StandardizedSource = &g.Source
			params.StandardizedUntil = pgtype.Timestamptz{}
			if u := g.Keep.Until(now); u != nil {
				params.StandardizedUntil = pgtype.Timestamptz{Time: *u, Valid: true}
			}
		}
	}
	if p.dropRef && params.PlaceRef != nil {
		params.PlaceRef, params.PlaceRefSource = nil, nil
		params.PlaceCheckedAt = pgtype.Timestamptz{Time: now, Valid: true}
	}
	if params.StandardizedUntil.Valid && !params.StandardizedUntil.Time.After(now) {
		// Past its license: deleted, and the address as entered stands.
		params.Standardized, params.StandardizedSource, params.StandardizedUntil = nil, nil, pgtype.Timestamptz{}
	}
	if p.jurisdiction != nil {
		params.Jurisdiction, _ = json.Marshal(p.jurisdiction, json.Deterministic(true))
	}
	if p.validation != "" {
		params.Validation = p.validation
	}
	if p.validated {
		params.ValidatedAt = pgtype.Timestamptz{Time: now, Valid: true}
	}
	if unchanged(row, params) {
		return row, nil
	}
	return q.SavePlacement(ctx, params)
}

// unchanged says whether params would write the row as it is, so a job that learned nothing bumps no version.
func unchanged(r store.PlacesAddress, p store.SavePlacementParams) bool {
	eqF := func(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	eqS := func(a, b *string) bool { return deref(a) == deref(b) && (a == nil) == (b == nil) }
	eqT := func(a, b pgtype.Timestamptz) bool { return a.Valid == b.Valid && (!a.Valid || a.Time.Equal(b.Time)) }
	return eqF(r.Latitude, p.Latitude) && eqF(r.Longitude, p.Longitude) && eqS(r.Precision, p.Precision) &&
		eqS(r.Source, p.Source) && eqS(r.PlaceRef, p.PlaceRef) && eqS(r.Zone, p.Zone) &&
		sameJSON(r.Standardized, p.Standardized) && sameJSON(r.Jurisdiction, p.Jurisdiction) &&
		r.Validation == p.Validation && eqT(r.ValidatedAt, p.ValidatedAt) && eqT(r.PlaceCheckedAt, p.PlaceCheckedAt) &&
		eqT(r.GeocodedAt, p.GeocodedAt) && eqT(r.StandardizedUntil, p.StandardizedUntil)
}

// sameJSON compares two JSON documents as values: Postgres's jsonb writes them back its own way.
func sameJSON(a, b []byte) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	x, y := jsontext.Value(bytes.Clone(a)), jsontext.Value(bytes.Clone(b))
	if x.Canonicalize() != nil || y.Canonicalize() != nil {
		return bytes.Equal(a, b)
	}
	return bytes.Equal(x, y)
}

func (s *Service) geocodeJob(ctx context.Context, j jobs.Job) error {
	var p geocodeJob
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	return s.Geocode(tenancy.WithTenant(ctx, p.Workspace), p.Address, p.Seeded)
}

// Geocode places the context's workspace's address: asks the geocoder for it (unless seeded, its seed already
// asked), keeps the answer, chooses its point, and works out the jurisdictions at that point. A geocoder that doesn't
// answer is an error, for the job to retry later.
func (s *Service) Geocode(ctx context.Context, id uuid.UUID, seeded bool) error {
	if s.geocoder == nil {
		return nil
	}
	var row store.PlacesAddress
	err := s.read(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetAddress(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var o outcome
	if !seeded {
		g, err := s.geocoder.Geocode(ctx, enteredOf(row))
		switch {
		case errors.Is(err, geo.ErrNoMatch):
			o.noMatch = true
		case err != nil:
			return err
		default:
			o.geocode = &g
		}
		err = s.inTenant(ctx, func(tx pgx.Tx) error {
			q := store.New(tx)
			locked, err := q.LockAddress(ctx, id)
			if err != nil {
				return err
			}
			row, err = s.observe(ctx, q, locked, o, nil)
			return err
		})
		if err != nil {
			return err
		}
	}
	if row.Latitude == nil {
		return nil
	}
	r, err := s.geocoder.Reverse(ctx, geo.Point{Latitude: *row.Latitude, Longitude: *row.Longitude})
	if errors.Is(err, geo.ErrNoMatch) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		locked, err := q.LockAddress(ctx, id)
		if err != nil {
			return err
		}
		if locked.Latitude == nil || *locked.Latitude != *row.Latitude || *locked.Longitude != *row.Longitude {
			return nil // moved meanwhile: its own job works it out
		}
		_, err = s.place(ctx, q, locked, placement{jurisdiction: &r.Jurisdiction})
		return err
	})
}

func (s *Service) upkeepJob(ctx context.Context, j jobs.Job) error {
	var p upkeepJob
	if err := j.Decode(&p); err != nil {
		return jobs.Fail(err)
	}
	return s.Upkeep(tenancy.WithTenant(ctx, p.Workspace))
}

// Upkeep is the context's workspace's daily upkeep: observations past their license deleted and their addresses
// placed again without them; standardized forms past theirs dropped; and the oldest slice of place references (a
// year old) and of addresses no provider has confirmed (rechecked monthly) queued to be placed again.
func (s *Service) Upkeep(ctx context.Context) error {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return errors.New("places: upkeep without a workspace")
	}
	now := s.now().UTC()
	for {
		var n int
		err := s.inTenant(ctx, func(tx pgx.Tx) error {
			q := store.New(tx)
			expired, err := q.ExpiredGeocodes(ctx, store.ExpiredGeocodesParams{Now: now, RowLimit: slice})
			if err != nil {
				return err
			}
			n = len(expired)
			var addresses []uuid.UUID
			for _, o := range expired {
				if err := q.DeleteGeocode(ctx, o.ID); err != nil {
					return err
				}
				if !slices.Contains(addresses, o.AddressID) {
					addresses = append(addresses, o.AddressID)
				}
			}
			stale, err := q.ExpiredStandardized(ctx, store.ExpiredStandardizedParams{Now: now, RowLimit: slice})
			if err != nil {
				return err
			}
			n += len(stale)
			for _, id := range stale {
				if !slices.Contains(addresses, id) {
					addresses = append(addresses, id)
				}
			}
			for _, id := range addresses {
				row, err := q.LockAddress(ctx, id)
				if err != nil {
					return err
				}
				if _, err := s.place(ctx, q, row, placement{}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if n < slice {
			break
		}
		if err := jobs.Pace(ctx); err != nil {
			return err
		}
	}
	if s.geocoder == nil {
		return nil
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		refs, err := q.StalePlaceRefs(ctx, store.StalePlaceRefsParams{Before: now.Add(-refreshRefsAfter), RowLimit: slice})
		if err != nil {
			return err
		}
		rechecks, err := q.Rechecks(ctx, store.RechecksParams{Before: now.Add(-recheckAfter), RowLimit: slice})
		if err != nil {
			return err
		}
		for _, id := range append(refs, rechecks...) {
			if err := s.enqueueGeocode(ctx, tx, tenant, id, false); err != nil {
				return err
			}
		}
		return nil
	})
}
