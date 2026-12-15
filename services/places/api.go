package places

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/places/internal/store"
)

const (
	workspace   = "/workspaces/{" + httpapi.WorkspaceParam + "}"
	addresses   = workspace + "/addresses"
	address     = addresses + "/{addressId}"
	suggestions = workspace + "/address-suggestions"
	searches    = workspace + "/address-searches"
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Addresses",
		Description: "The workspace's addresses: one place each, by its match key, with the point kept for it, its " +
			"precision and source, the time zone there, and suggestions while typing one."})
	tags := []string{"Addresses"}
	reg := func(op huma.Operation) huma.Operation {
		op.Tags, op.Security = tags, auth.User(scope.AddressesWrite)
		if op.Method == http.MethodGet || op.OperationID == "search-addresses" {
			op.Security = auth.User(scope.AddressesRead)
		}
		tool := httpapi.Tool()
		if strings.HasSuffix(op.Path, "/changes") {
			tool = httpapi.NotTool(httpapi.ChangesFeed)
		}
		op.Extensions = httpapi.Extensions(op.Extensions, tool)
		return op
	}
	writes := func(op huma.Operation) huma.Operation { return s.keys.Accept(api, reg(op)) }

	huma.Register(api, reg(huma.Operation{
		OperationID: "get-address-suggestions", Method: http.MethodGet, Path: suggestions,
		Extensions: httpapi.Permission("places.address:read"),
		Summary:    "Suggest addresses",
		Description: "Addresses matching what someone has typed so far (`q`), from the workspace's geocoder, for the " +
			"first step of capturing an address: each with its parts in its country's shape, best first, at most " +
			"`limit`, and the `attribution` the geocoder's data asks shown beside them. `country` keeps one " +
			"country's; `near_latitude` and `near_longitude` rank those near a point first. Nothing is kept: a " +
			"suggestion becomes an address only when it's added (`POST .../addresses`). Never blocks typing an address " +
			"in full: with no geocoder, or none matching, the list is empty. A geocoder that doesn't answer is 503. " +
			"Changes nothing.",
	}), s.suggest)
	huma.Register(api, writes(huma.Operation{
		OperationID: "create-address", Method: http.MethodPost, Path: addresses, DefaultStatus: http.StatusCreated,
		Extensions: httpapi.Permission("places.address:create"),
		Summary:    "Add an address",
		Description: "Finds the workspace's address by the entered address's match key (its country, lines and unit, " +
			"written one way), or adds it (201): one address per place, which every customer's place or site there " +
			"shares. A new one is geocoded once, in the request, for the point a person confirms a pin on " +
			"(`location`, with its `precision` and `source`, and `pin_radius_metres`, how far a pin may move from it); " +
			"validation, the jurisdictions and anything the geocoder couldn't do in time follow in the background. " +
			"One already there is answered as it is (200). Send `id`, an address TypeID you made (UUIDv7), to add it " +
			"offline: the address answered is the place's, whose ID may be another's already. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.createAddress)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-addresses", Method: http.MethodGet, Path: addresses,
		Extensions: httpapi.Permission("places.address:read"),
		Summary:    "List addresses",
		Description: "The workspace's addresses, oldest first, a page at a time, the next page's URL in `Link`. With " +
			"`near_latitude`, `near_longitude` and `within_metres`, only those whose stored point is that close. " +
			"Changes nothing.",
	}), s.listAddresses)
	huma.Register(api, reg(huma.Operation{
		OperationID: "search-addresses", Method: http.MethodPost, Path: searches,
		Extensions: httpapi.Permission("places.address:read"),
		Summary:    "Find the addresses in an area",
		Description: "The workspace's addresses whose stored point is inside `within`, a GeoJSON Polygon or " +
			"MultiPolygon ([longitude, latitude] positions, rings closed), oldest first, a page at a time: a " +
			"territory's or a service area's places. Points too coarse to route to are included: each says its " +
			"`precision`. Changes nothing.",
	}), s.searchAddresses)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-address-changes", Method: http.MethodGet, Path: addresses + "/changes",
		Extensions: httpapi.Permission("places.address:read"),
		Summary:    "List changes to addresses",
		Description: "The changes feed, for keeping a copy in step: every address added or placed since `cursor`, at " +
			"its current version, in the order written. Follow `Link`; an empty page means you're caught up, and its " +
			"`Link` is where to ask again. Changes nothing.",
	}), s.addressChanges)
	huma.Register(api, reg(huma.Operation{
		OperationID: "get-address", Method: http.MethodGet, Path: address,
		Extensions:  httpapi.Permission("places.address:read"),
		Summary:     "Get an address",
		Description: "One of the workspace's addresses, its version in `ETag`. Another workspace's is 404. Changes nothing.",
	}), s.getAddress)
	huma.Register(api, writes(huma.Operation{
		OperationID: "update-address", Method: http.MethodPatch, Path: address,
		Extensions: httpapi.Permission("places.address:edit"),
		Summary:    "Pin or confirm an address",
		Description: "A person's word on where the address is, or what it is. `pin` is a point a person placed: " +
			"it becomes the address's own point (`source` `person_pin`) where nothing else places it (no point, or " +
			"one too coarse to hold a pin), or anywhere with `on_site`, a person there confirming it; otherwise it's " +
			"422, and the pin belongs to the use's entrance instead. An address no geocoder knows becomes " +
			"`customer_asserted` with it. `validation` `overridden` keeps the address as entered over the geocoder's " +
			"form when it was `needs_review`. Send `If-Match` to refuse (412) if it changed since. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.updateAddress)
	huma.Register(api, reg(huma.Operation{
		OperationID: "list-address-geocodes", Method: http.MethodGet, Path: address + "/geocodes",
		Extensions: httpapi.Permission("places.address:read"),
		Summary:    "List what placed an address",
		Description: "Each source's answer for the address, newest first, a page at a time: its point, precision, " +
			"reference and standardized form, whether its license lets it be the stored point, and until when it may " +
			"be kept. Changes nothing.",
	}), s.listGeocodes)
}

// Entered is an address as a person entered it: the country leads, then lines, the unit, and the administrative
// levels the country has.
type Entered struct {
	Country           string   `json:"country" pattern:"^[A-Za-z]{2}$" doc:"The country, ISO 3166-1 alpha-2: it decides which other parts there are." example:"US"`
	Lines             []string `json:"lines" minItems:"1" maxItems:"5" doc:"The street lines, in order: at least one." example:"[\"1000 N King St\"]"`
	Unit              *string  `json:"unit,omitempty" required:"false" nullable:"true" maxLength:"100" doc:"The apartment, suite or floor: two units of a building are two addresses." example:"Suite 200"`
	DependentLocality *string  `json:"dependent_locality,omitempty" required:"false" nullable:"true" maxLength:"100" doc:"A neighbourhood or district, where the country uses one." example:"Trolley Square"`
	Locality          *string  `json:"locality,omitempty" required:"false" nullable:"true" maxLength:"100" doc:"The town or city mail is delivered from." example:"Wilmington"`
	Region            *string  `json:"region,omitempty" required:"false" nullable:"true" maxLength:"100" doc:"The state, province or region." example:"DE"`
	PostalCode        *string  `json:"postal_code,omitempty" required:"false" nullable:"true" maxLength:"20" doc:"The postal code: a mail route, never an area." example:"19801"`
	SortingCode       *string  `json:"sorting_code,omitempty" required:"false" nullable:"true" maxLength:"20" doc:"A sorting code, where the country uses one." example:"CEDEX 7"`
}

func (e Entered) geo() geo.Address {
	s := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	return geo.Address{Country: e.Country, Lines: e.Lines, Unit: s(e.Unit), DependentLocality: s(e.DependentLocality),
		Locality: s(e.Locality), Region: s(e.Region), PostalCode: s(e.PostalCode), SortingCode: s(e.SortingCode)}
}

func enteredFrom(a geo.Address) Entered {
	return Entered{Country: a.Country, Lines: a.Lines, Unit: orNil(a.Unit), DependentLocality: orNil(a.DependentLocality),
		Locality: orNil(a.Locality), Region: orNil(a.Region), PostalCode: orNil(a.PostalCode),
		SortingCode: orNil(a.SortingCode)}
}

// Point is a point on the map: WGS 84 decimal degrees, named, to six decimals.
type Point struct {
	Latitude  float64 `json:"latitude" minimum:"-90" maximum:"90" doc:"Degrees north of the equator, south negative." example:"39.745277"`
	Longitude float64 `json:"longitude" minimum:"-180" maximum:"180" doc:"Degrees east of Greenwich, west negative." example:"-75.546780"`
}

// Location is an address's stored point and what it is.
type Location struct {
	Point      Point     `json:"point" doc:"Where it is."`
	Precision  string    `json:"precision" enum:"rooftop,parcel,street,locality,postal_code" doc:"How closely the point picks out the address: street or finer may be routed to." example:"parcel"`
	Source     string    `json:"source" doc:"Where it came from: a geocoder's key, person_pin for a pin a person placed, or sample." example:"nominatim"`
	GeocodedAt time.Time `json:"geocoded_at" doc:"When the point was found, in UTC." example:"2026-12-10T09:30:00Z"`
}

// Standardized is a geocoder's form of the address, kept only as long as its license allows.
type Standardized struct {
	Address Entered    `json:"address" doc:"The geocoder's form of the address."`
	Source  string     `json:"source" doc:"The geocoder's key." example:"nominatim"`
	Until   *time.Time `json:"until" nullable:"true" doc:"When it's deleted under the geocoder's license, or null for kept." example:"2027-01-09T09:30:00Z"`
}

// Jurisdiction is the administrative areas whose boundaries contain an address's point: apart from its postal
// locality, never derived from it.
type Jurisdiction struct {
	Country      string `json:"country,omitzero" doc:"The country, ISO 3166-1 alpha-2." example:"US"`
	Region       string `json:"region,omitzero" doc:"The state, province or region." example:"DE"`
	County       string `json:"county,omitzero" doc:"The county, or the country's like of it." example:"New Castle County"`
	Municipality string `json:"municipality,omitzero" doc:"The city, town or village whose limits contain it." example:"Wilmington"`
}

// Address is an address as the API shows it.
type Address struct {
	ID typeid.AddressID `json:"id" doc:"The address's ID."`
	Entered
	Location        *Location      `json:"location" doc:"The stored point: from a source whose license lets us keep and build on it, a person's pin first. Null until one places it."`
	PinRadiusMetres float64        `json:"pin_radius_metres" doc:"How far a pin may move from the point, in metres, by its precision: 0 for anywhere, the person placing it." example:"100"`
	Zone            *string        `json:"zone" nullable:"true" doc:"The IANA time zone at the point, or null with none." example:"America/New_York"`
	Validation      string         `json:"validation" enum:"unvalidated,validated,needs_review,customer_asserted,overridden" doc:"What's known of it: validated by a geocoder; needs_review when it changed or couldn't confirm parts; customer_asserted when no geocoder knows it and a person placed it; overridden when a person kept theirs." example:"validated"`
	Deliverability  *string        `json:"deliverability" nullable:"true" enum:"confirmed,unit_unknown,unit_missing,not_confirmed" doc:"A validator's verdict on whether mail reaches it, or null with none." example:"confirmed"`
	ValidatedAt     *time.Time     `json:"validated_at" nullable:"true" doc:"When a geocoder last checked it, in UTC." example:"2026-12-10T09:30:00Z"`
	PlaceRef        *string        `json:"place_ref" nullable:"true" doc:"The geocoder's own reference to the place, kept for good and refreshed yearly." example:"W627708099"`
	PlaceCheckedAt  *time.Time     `json:"place_checked_at" nullable:"true" doc:"When the reference was last confirmed, in UTC." example:"2026-12-10T09:30:00Z"`
	Standardized    *Standardized  `json:"standardized" doc:"The geocoder's form of the address, beside what was entered, never over it; null with none, or once its license ends."`
	Jurisdiction    *Jurisdiction  `json:"jurisdiction" doc:"The administrative areas containing the point, by their boundaries, or null until worked out."`
	Version         int32          `json:"version" doc:"Bumped by each change; also the ETag, for If-Match." example:"1"`
	CreatedAt       time.Time      `json:"created_at" doc:"When it was added, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt       time.Time      `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	CreatedBy       *typeid.UserID `json:"created_by" nullable:"true" doc:"Who added it, or null when no person did."`
}

func ts(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return new(t.Time.UTC())
}

func toAddress(r store.PlacesAddress) Address {
	out := Address{ID: typeid.AddressID(r.ID), Entered: enteredFrom(enteredOf(r)), Zone: r.Zone, Validation: r.Validation,
		Deliverability: r.Deliverability, ValidatedAt: ts(r.ValidatedAt), PlaceRef: r.PlaceRef,
		PlaceCheckedAt: ts(r.PlaceCheckedAt), Version: r.Version, CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC()}
	if r.CreatedBy != nil {
		out.CreatedBy = new(typeid.UserID(*r.CreatedBy))
	}
	if r.Latitude != nil && r.Longitude != nil && r.Precision != nil && r.Source != nil {
		l := &Location{Point: Point{Latitude: *r.Latitude, Longitude: *r.Longitude}, Precision: *r.Precision,
			Source: *r.Source}
		if r.GeocodedAt.Valid {
			l.GeocodedAt = r.GeocodedAt.Time.UTC()
		}
		out.Location = l
		out.PinRadiusMetres = geo.PinRadius(geo.Precision(*r.Precision))
	}
	if len(r.Standardized) > 0 && r.StandardizedSource != nil {
		var a geo.Address
		if json.Unmarshal(r.Standardized, &a) == nil {
			out.Standardized = &Standardized{Address: enteredFrom(a), Source: *r.StandardizedSource,
				Until: ts(r.StandardizedUntil)}
		}
	}
	if len(r.Jurisdiction) > 0 {
		var j Jurisdiction
		if json.Unmarshal(r.Jurisdiction, &j) == nil {
			out.Jurisdiction = &j
		}
	}
	return out
}

func workspacePath(tenant uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String()
}

var errNoAddress = huma.Error404NotFound("There's no such address.")

// nearPoint is a point from a query's near_latitude and near_longitude, nil when neither is sent.
func nearPoint(lat, lng string) (*geo.Point, error) {
	if lat == "" && lng == "" {
		return nil, nil
	}
	y, err1 := strconv.ParseFloat(lat, 64)
	x, err2 := strconv.ParseFloat(lng, 64)
	p := geo.Point{Latitude: y, Longitude: x}
	if err1 != nil || err2 != nil || !p.Valid() {
		return nil, httpapi.Invalid("query.near_latitude", "near_latitude and near_longitude go together: a latitude "+
			"from -90 to 90 and a longitude from -180 to 180")
	}
	return &p, nil
}

// Suggestions.

type suggestInput struct {
	httpapi.InWorkspace
	Q             string `query:"q" minLength:"3" maxLength:"200" doc:"What's been typed so far." example:"1000 N King"`
	Country       string `query:"country" pattern:"^([A-Za-z]{2})?$" doc:"Only this country's, ISO 3166-1 alpha-2." example:"US"`
	NearLatitude  string `query:"near_latitude" doc:"Rank those near this latitude first, with near_longitude: -90 to 90." example:"39.74"`
	NearLongitude string `query:"near_longitude" doc:"Rank those near this longitude first, with near_latitude: -180 to 180." example:"-75.55"`
	Limit         int    `query:"limit" minimum:"1" maximum:"10" default:"5" doc:"How many, at most." example:"5"`
}

// Suggestion is one address suggested while someone types.
type Suggestion struct {
	Address  Entered `json:"address" doc:"The suggested address, in its country's shape: the first step of capturing it."`
	PlaceRef *string `json:"place_ref" nullable:"true" doc:"The geocoder's reference to it, where it gives one." example:"W627708099"`
	Source   string  `json:"source" doc:"The geocoder's key." example:"nominatim"`
}

// Suggestions are the addresses suggested for what's been typed, and the attribution shown beside them.
type Suggestions struct {
	Suggestions []Suggestion `json:"suggestions" nullable:"false" doc:"The addresses matching, best first: none with no geocoder, or none matching."`
	Attribution string       `json:"attribution" doc:"What the geocoder's data asks shown beside its suggestions, or empty with none." example:"© OpenStreetMap contributors"`
}

type suggestOutput struct {
	Body Suggestions
}

func (s *Service) suggest(ctx context.Context, in *suggestInput) (*suggestOutput, error) {
	out := &suggestOutput{Body: Suggestions{Suggestions: []Suggestion{}}}
	if s.geocoder == nil {
		return out, nil
	}
	out.Body.Attribution = s.geocoder.Attribution()
	q := geo.SuggestQuery{Text: strings.TrimSpace(in.Q), Country: strings.ToUpper(in.Country), Limit: in.Limit}
	near, err := nearPoint(in.NearLatitude, in.NearLongitude)
	if err != nil {
		return nil, err
	}
	q.Near = near
	found, err := s.geocoder.Suggest(ctx, q)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, huma.Error503ServiceUnavailable("The geocoder isn't answering: type the address in full.")
	}
	for _, f := range found {
		out.Body.Suggestions = append(out.Body.Suggestions, Suggestion{Address: enteredFrom(geo.Normalize(f.Address)),
			PlaceRef: orNil(f.PlaceRef), Source: f.Source})
	}
	return out, nil
}

// Addresses.

type createAddressInput struct {
	httpapi.InWorkspace
	Body struct {
		ID *typeid.AddressID `json:"id,omitempty" required:"false" doc:"An ID you made for the address (UUIDv7), to add it offline and retry safely."`
		Entered
	}
}

type addressOutput struct {
	Status   int
	Location string `header:"Location" doc:"The address's path."`
	ETag     string `header:"ETag" doc:"The address's version, for If-Match."`
	Body     Address
}

func (s *Service) createAddress(ctx context.Context, in *createAddressInput) (*addressOutput, error) {
	tenant, ok := tenancy.FromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("Sign in to continue.")
	}
	var id *uuid.UUID
	if in.Body.ID != nil {
		if err := httpapi.CheckClientID(in.Body.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = new(in.Body.ID.UUID())
	}
	a := geo.Normalize(in.Body.geo())
	if err := checkEntered(a, "body"); err != nil {
		return nil, err
	}
	row, created, err := s.resolve(ctx, tenant, id, a, actor(ctx))
	if err != nil {
		return nil, err
	}
	out := toAddress(row)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return &addressOutput{Status: status, Location: workspacePath(tenant) + "/addresses/" + out.ID.String(),
		ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

type listAddressesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	NearLatitude  string  `query:"near_latitude" doc:"Only those near this latitude, -90 to 90, with near_longitude and within_metres." example:"39.7459"`
	NearLongitude string  `query:"near_longitude" doc:"Only those near this longitude, -180 to 180, with near_latitude and within_metres." example:"-75.5466"`
	WithinMetres  float64 `query:"within_metres" minimum:"0" maximum:"100000" doc:"How near, in metres, up to 100 km." example:"5000"`
}

type listAddressesOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Address `nullable:"false"`
}

func (s *Service) listAddresses(ctx context.Context, in *listAddressesInput) (*listAddressesOutput, error) {
	var test func(geo.Point) bool
	var box *geo.Box
	at, err := nearPoint(in.NearLatitude, in.NearLongitude)
	if err != nil {
		return nil, err
	}
	switch {
	case at == nil && in.WithinMetres == 0:
	case at != nil && in.WithinMetres > 0:
		b := geo.Around(*at, in.WithinMetres)
		box = &b
		test = func(p geo.Point) bool { return geo.Distance(*at, p) <= in.WithinMetres }
	default:
		return nil, httpapi.Invalid("query.within_metres", "near_latitude, near_longitude and within_metres go together")
	}
	rows, link, err := s.page(ctx, in.Page, box, test)
	if err != nil {
		return nil, err
	}
	return &listAddressesOutput{Link: link, Body: rows}, nil
}

// Geometry is a GeoJSON geometry (RFC 7946): an area is a Polygon or a MultiPolygon.
type Geometry struct {
	Type        string `json:"type" enum:"Polygon,MultiPolygon" doc:"Polygon, or MultiPolygon for several." example:"Polygon"`
	Coordinates any    `json:"coordinates" doc:"A Polygon's rings, or a MultiPolygon's polygons of rings: each ring [longitude, latitude] positions, closed, the outer ring first and any holes after." example:"[[[-75.6,39.7],[-75.5,39.7],[-75.5,39.8],[-75.6,39.8],[-75.6,39.7]]]"`
}

type searchAddressesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Body struct {
		Within Geometry `json:"within" doc:"The area: a GeoJSON Polygon or MultiPolygon."`
	}
}

func (s *Service) searchAddresses(ctx context.Context, in *searchAddressesInput) (*listAddressesOutput, error) {
	raw, err := json.Marshal(in.Body.Within)
	if err != nil {
		return nil, err
	}
	area, err := geo.ParseArea(raw)
	if err != nil {
		return nil, httpapi.Invalid("body.within", err.Error())
	}
	b := area.Bounds()
	rows, link, err := s.page(ctx, in.Page, &b, area.Contains)
	if err != nil {
		return nil, err
	}
	return &listAddressesOutput{Link: link, Body: rows}, nil
}

// page is a page of the workspace's addresses by ID, those with a point in box and passing test where they're given:
// the index answers the box, a page at a time, and the exact test cuts it, reading on until the page is full.
func (s *Service) page(ctx context.Context, p httpapi.Page, box *geo.Box, test func(geo.Point) bool) ([]Address,
	string, error) {
	var after uuid.UUID
	ok, err := p.After(ctx, &after)
	if err != nil {
		return nil, "", err
	}
	var kept []store.PlacesAddress
	err = s.read(ctx, func(q *store.Queries) error {
		params := store.ListAddressesParams{RowLimit: p.Fetch()}
		if ok {
			params.After = &after
		}
		if box != nil {
			params.MinLatitude, params.MaxLatitude = &box.MinLatitude, &box.MaxLatitude
			params.MinLongitude, params.MaxLongitude = &box.MinLongitude, &box.MaxLongitude
		}
		for {
			rows, err := q.ListAddresses(ctx, params)
			if err != nil {
				return err
			}
			for _, r := range rows {
				if test == nil || (r.Latitude != nil && test(geo.Point{Latitude: *r.Latitude, Longitude: *r.Longitude})) {
					kept = append(kept, r)
				}
			}
			if len(rows) < int(params.RowLimit) || len(kept) >= int(p.Fetch()) {
				return nil
			}
			params.After = &rows[len(rows)-1].ID
		}
	})
	if err != nil {
		return nil, "", err
	}
	if len(kept) > int(p.Fetch()) {
		kept = kept[:p.Fetch()]
	}
	kept, link, err := httpapi.Paginate(ctx, p, kept, func(r store.PlacesAddress) any { return r.ID })
	if err != nil {
		return nil, "", err
	}
	out := make([]Address, 0, len(kept))
	for _, r := range kept {
		out = append(out, toAddress(r))
	}
	return out, link, nil
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type changesOutput struct {
	Link string    `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": the next page, or, once caught up, the same place again later."`
	Body []Address `nullable:"false"`
}

func (s *Service) addressChanges(ctx context.Context, in *changesInput) (*changesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.AddressChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var rows []store.PlacesAddress
	err = s.read(ctx, func(q *store.Queries) (err error) {
		rows, err = q.AddressChanges(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Feed(ctx, in.Page, rows, func(r store.PlacesAddress) any {
		return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Address, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAddress(r))
	}
	return &changesOutput{Link: link, Body: out}, nil
}

type addressInput struct {
	httpapi.InWorkspace
	AddressID typeid.AddressID `path:"addressId" doc:"The address's ID."`
}

func (s *Service) getAddress(ctx context.Context, in *addressInput) (*addressOutput, error) {
	var row store.PlacesAddress
	err := s.read(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetAddress(ctx, in.AddressID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoAddress
	}
	if err != nil {
		return nil, err
	}
	out := toAddress(row)
	return &addressOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

type updateAddressInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	AddressID typeid.AddressID `path:"addressId" doc:"The address's ID."`
	Body      struct {
		Pin        *Point `json:"pin,omitempty" required:"false" doc:"A point a person placed for the address."`
		OnSite     bool   `json:"on_site,omitempty" required:"false" doc:"The pin is a person's there, confirming where it is: it's the address's point whatever placed it before." example:"false"`
		Validation string `json:"validation,omitempty" required:"false" enum:"overridden" doc:"overridden: keep the address as entered over the geocoder's form, when it needs review." example:"overridden"`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateAddress(ctx context.Context, in *updateAddressInput) (*addressOutput, error) {
	expected, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	var row store.PlacesAddress
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		locked, err := q.LockAddress(ctx, in.AddressID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoAddress
		}
		if err != nil {
			return err
		}
		if check && locked.Version != expected {
			return httpapi.PreconditionFailed()
		}
		row = locked
		p := placement{by: actor(ctx)}
		if b.Validation == overridden {
			if locked.Validation != needsReview && locked.Validation != overridden {
				return httpapi.Invalid("body.validation", "only an address that needs review can be overridden")
			}
			p.validation = overridden
		}
		if b.Pin != nil {
			pin := geo.Point{Latitude: b.Pin.Latitude, Longitude: b.Pin.Longitude}.Rounded()
			if !pin.Valid() {
				return httpapi.Invalid("body.pin", "must be a point on the earth")
			}
			coarse := locked.Precision == nil || geo.PinRadius(geo.Precision(*locked.Precision)) == 0
			if !coarse && !b.OnSite {
				return httpapi.Invalid("body.pin", "the address has a point already: pin the entrance of its use, "+
					"or confirm the pin on site")
			}
			if _, err := q.AddGeocode(ctx, observation(locked.ID, geo.Geocode{Point: pin, Precision: geo.Rooftop,
				Source: geo.PersonPin, Keep: geo.Forever}, s.now().UTC(), actor(ctx))); err != nil {
				return err
			}
			if locked.Validation == unvalidated || locked.Validation == needsReview && coarse {
				p.validation = customerAsserted
			}
		}
		if p.validation == "" && b.Pin == nil {
			return nil
		}
		row, err = s.place(ctx, q, locked, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := toAddress(row)
	return &addressOutput{Status: http.StatusOK, ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}

// Geocode is one source's answer for an address.
type Geocode struct {
	Point        Point      `json:"point" doc:"Where it placed the address."`
	Precision    string     `json:"precision" enum:"rooftop,parcel,street,locality,postal_code" doc:"How closely." example:"parcel"`
	Source       string     `json:"source" doc:"A geocoder's key, or person_pin." example:"nominatim"`
	PlaceRef     *string    `json:"place_ref" nullable:"true" doc:"Its reference to the place." example:"W627708099"`
	Standardized *Entered   `json:"standardized" doc:"Its form of the address."`
	Keepable     bool       `json:"keepable" doc:"Whether its license lets it be the stored point, kept and built on." example:"true"`
	KeepUntil    *time.Time `json:"keep_until" nullable:"true" doc:"When its license makes us delete it, or null for kept." example:"2027-01-09T09:30:00Z"`
	FetchedAt    time.Time  `json:"fetched_at" doc:"When it answered, in UTC." example:"2026-12-10T09:30:00Z"`
}

type listGeocodesInput struct {
	httpapi.InWorkspace
	httpapi.Page
	AddressID typeid.AddressID `path:"addressId" doc:"The address's ID."`
}

type geocodesOutput struct {
	Link string    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Geocode `nullable:"false"`
}

func (s *Service) listGeocodes(ctx context.Context, in *listGeocodesInput) (*geocodesOutput, error) {
	params := store.ListGeocodesParams{AddressID: in.AddressID.UUID(), RowLimit: in.Fetch()}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	if ok {
		params.After = &after
	}
	var obs []store.PlacesGeocode
	err = s.read(ctx, func(q *store.Queries) error {
		if _, err := q.GetAddress(ctx, in.AddressID.UUID()); err != nil {
			return err
		}
		var err error
		obs, err = q.ListGeocodes(ctx, params)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoAddress
	}
	if err != nil {
		return nil, err
	}
	obs, link, err := httpapi.Paginate(ctx, in.Page, obs, func(o store.PlacesGeocode) any { return o.ID })
	if err != nil {
		return nil, err
	}
	out := &geocodesOutput{Link: link, Body: make([]Geocode, 0, len(obs))}
	for _, o := range obs {
		g := Geocode{Point: Point{Latitude: o.Latitude, Longitude: o.Longitude}, Precision: o.Precision, Source: o.Source,
			PlaceRef: o.PlaceRef, Keepable: o.Keepable, KeepUntil: ts(o.KeepUntil), FetchedAt: o.FetchedAt.UTC()}
		if len(o.Standardized) > 0 {
			var a geo.Address
			if json.Unmarshal(o.Standardized, &a) == nil {
				g.Standardized = new(enteredFrom(a))
			}
		}
		out.Body = append(out.Body, g)
	}
	return out, nil
}
