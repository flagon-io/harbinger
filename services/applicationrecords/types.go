package applicationrecords

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/applicationrecords/internal/store"
)

// Fields are the snapshot's fields a jurisdiction may require of its records, by their names in the API. A record
// always has its jurisdiction, product.name, amount, applied_at, zone, applicator.name and recorded.at: these are the
// rest, each optional unless its jurisdiction requires it.
var Fields = []string{
	"product.item_id", "product.registration_number", "product.active_ingredient",
	"rate", "area", "target", "method",
	"weather.temperature", "weather.wind_speed", "weather.wind_direction", "weather.conditions",
	"applicator.user_id", "applicator.license_number",
	"customer.id", "customer.name",
	"place.id", "place.address", "place.point", "location",
	"visit_id", "job_id", "notes",
}

// Address is a place's address in its country's shape (docs/engineering/time-place-money.md#addresses): its country,
// its lines, and the administrative levels the country has.
type Address struct {
	Country    string   `json:"country" pattern:"^[A-Z]{2}$" doc:"ISO 3166-1 alpha-2." example:"US"`
	Lines      []string `json:"lines" minItems:"1" maxItems:"4" doc:"The street lines, first to last." example:"[\"1418 Larkspur Lane\"]"`
	Locality   string   `json:"locality,omitzero" maxLength:"200" doc:"The city or town." example:"Newark"`
	Region     string   `json:"region,omitzero" maxLength:"200" doc:"The state, province or region, as the country writes it." example:"DE"`
	PostalCode string   `json:"postal_code,omitzero" maxLength:"20" doc:"The postal code." example:"19711"`
}

// OneLine is the address on one line, as the report writes it.
func (a Address) OneLine() string {
	parts := append([]string{}, a.Lines...)
	tail := strings.TrimSpace(a.Region + " " + a.PostalCode)
	for _, p := range []string{a.Locality, tail} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

// Product is what was applied, as it stood.
type Product struct {
	ItemID             *typeid.ItemID `json:"item_id" required:"false" doc:"The catalog item, by reference, or null." example:"item_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name               string         `json:"name" minLength:"1" maxLength:"200" doc:"The product's name, as its label gives it." example:"Sample Concentrate 7.9"`
	RegistrationNumber string         `json:"registration_number" required:"false" maxLength:"100" doc:"Its registration number with the regulator, as its label gives it." example:"12345-678"`
	ActiveIngredient   string         `json:"active_ingredient" required:"false" maxLength:"500" doc:"Its active ingredients and their share, as its label gives them." example:"Ingredient A 7.9%"`
}

// Quantity is a decimal amount, written as given, and its unit.
type Quantity struct {
	Value string `json:"value" pattern:"^[0-9]{1,12}(\\.[0-9]{1,6})?$" doc:"A decimal, written as given and never rounded: up to 12 digits, and 6 after the point." example:"1.5"`
	Unit  string `json:"unit" minLength:"1" maxLength:"30" doc:"Its unit, as the label or the applicator writes it." example:"fl oz"`
}

// Temperature is the air's temperature.
type Temperature struct {
	Value string `json:"value" pattern:"^-?[0-9]{1,3}(\\.[0-9]{1,2})?$" doc:"A decimal, written as given." example:"62"`
	Unit  string `json:"unit" enum:"C,F" doc:"Celsius or Fahrenheit." example:"F"`
}

// WindSpeed is the wind's speed.
type WindSpeed struct {
	Value string `json:"value" pattern:"^[0-9]{1,3}(\\.[0-9]{1,2})?$" doc:"A decimal, written as given." example:"5"`
	Unit  string `json:"unit" enum:"mph,km/h,m/s,kn" doc:"Its unit." example:"mph"`
}

// Weather is the weather as the application was done.
type Weather struct {
	Temperature   *Temperature `json:"temperature" required:"false" doc:"The air's temperature, or null."`
	WindSpeed     *WindSpeed   `json:"wind_speed" required:"false" doc:"The wind's speed, or null."`
	WindDirection string       `json:"wind_direction" required:"false" maxLength:"20" doc:"Where the wind came from, as a compass point." example:"NW"`
	Conditions    string       `json:"conditions" required:"false" maxLength:"500" doc:"The sky and anything else of note." example:"Clear, dry"`
}

// Applicator is who applied it, as they stood.
type Applicator struct {
	UserID        *typeid.UserID `json:"user_id" required:"false" doc:"The member, by reference, or null." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name          string         `json:"name" minLength:"1" maxLength:"200" doc:"Their name, as it stood." example:"Sam Ortega"`
	LicenseNumber string         `json:"license_number" required:"false" maxLength:"100" doc:"Their applicator's license number, as it stood." example:"DE-48213"`
}

// Customer is who it was applied for, as they stood.
type Customer struct {
	ID   *typeid.CustomerID `json:"id" required:"false" doc:"The customer, by reference, or null." example:"customer_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name string             `json:"name" required:"false" maxLength:"200" doc:"Their name, as it stood." example:"Dana Whitfield"`
}

// Place is where it was applied, as it stood.
type Place struct {
	ID      *typeid.PlaceID `json:"id" required:"false" doc:"The place, by reference, or null." example:"place_01kc54x3swfmn9p7jcbnq7z2mv"`
	Address *Address        `json:"address" required:"false" doc:"Its address, or null."`
	Point   *Point          `json:"point" required:"false" doc:"Where it was applied, or null."`
}

// Record is an application record as the API shows it.
type Record struct {
	ID            typeid.ApplicationRecordID  `json:"id" doc:"The record's ID, the client's own when it made one." example:"apprecord_01kc54x3swfmn9p7jcbnq7z2mv"`
	CorrectsID    *typeid.ApplicationRecordID `json:"corrects_id" doc:"The record this one corrects, or null." example:"apprecord_01kc54x3swfmn9p7jcbnq7z2mv"`
	CorrectedByID *typeid.ApplicationRecordID `json:"corrected_by_id" doc:"The newest record correcting this one, or null while nothing does: a record with one is no longer the latest of its chain. A changes feed has it null: it was made with none." example:"apprecord_01kc54x3swfmn9p7jcbnq7z2mv"`
	Jurisdiction  string                      `json:"jurisdiction" doc:"The code of the jurisdiction it's kept under, as it was checked against when made." example:"US-DE"`
	Product       Product                     `json:"product"`
	Amount        Quantity                    `json:"amount" doc:"How much of the product was applied."`
	Rate          *Quantity                   `json:"rate" doc:"The rate it was applied at, or null."`
	Area          *Quantity                   `json:"area" doc:"The area treated, or null."`
	Target        string                      `json:"target" doc:"What it was applied against: the pest or condition." example:"As named on the label"`
	Method        string                      `json:"method" doc:"How it was applied." example:"Spray"`
	Weather       Weather                     `json:"weather"`
	AppliedAt     time.Time                   `json:"applied_at" doc:"When it was applied, in UTC." example:"2027-01-12T14:30:00Z"`
	Zone          string                      `json:"zone" doc:"The IANA zone it was applied in: applied_at's local time is there." example:"America/New_York"`
	Applicator    Applicator                  `json:"applicator"`
	Customer      Customer                    `json:"customer"`
	Place         Place                       `json:"place"`
	Location      string                      `json:"location" doc:"Where at the place it was applied, precisely enough to return to the spot, or empty." example:"Back perimeter, along the fence"`
	VisitID       *typeid.VisitID             `json:"visit_id" doc:"The visit it was applied at, by reference, or null." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	JobID         *typeid.JobID               `json:"job_id" doc:"The job it was applied at, by reference, or null." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	Notes         string                      `json:"notes" doc:"Anything else the applicator recorded." example:"Kept clear of the water feature."`
	Recorded      Recorded                    `json:"recorded" doc:"When and where the device recorded it."`
	ReceivedAt    time.Time                   `json:"received_at" doc:"When the server received it, in UTC." example:"2027-01-12T14:31:02Z"`
	CreatedBy     *typeid.UserID              `json:"created_by" doc:"Who sent it, or null for an app acting as the workspace." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Version       int32                       `json:"version" doc:"Always 1: a record is never changed." example:"1"`
}

func quantity(v, u *string) *Quantity {
	if v == nil || u == nil {
		return nil
	}
	return &Quantity{Value: *v, Unit: *u}
}

func toRecord(r store.ApplicationrecordsRecord, correctedBy uuid.UUID) Record {
	out := Record{
		ID: typeid.ApplicationRecordID(r.ID), Jurisdiction: r.Jurisdiction,
		Product: Product{Name: r.ProductName, RegistrationNumber: r.ProductRegistrationNumber,
			ActiveIngredient: r.ProductActiveIngredient},
		Amount: Quantity{Value: r.AmountValue, Unit: r.AmountUnit},
		Rate:   quantity(r.RateValue, r.RateUnit), Area: quantity(r.AreaValue, r.AreaUnit),
		Target: r.Target, Method: r.Method,
		Weather:   Weather{WindDirection: r.WindDirection, Conditions: r.WeatherConditions},
		AppliedAt: r.AppliedAt.UTC(), Zone: r.Zone,
		Applicator: Applicator{Name: r.ApplicatorName, LicenseNumber: r.ApplicatorLicense},
		Customer:   Customer{Name: r.CustomerName},
		Notes:      r.Notes, Location: r.Location,
		Recorded:   Recorded{At: r.RecordedAt.UTC(), Accuracy: r.RecordedAccuracyMeters},
		ReceivedAt: r.ReceivedAt.UTC(), Version: 1,
	}
	if r.CorrectsID != nil {
		out.CorrectsID = new(typeid.ApplicationRecordID(*r.CorrectsID))
	}
	if correctedBy != uuid.Nil() {
		out.CorrectedByID = new(typeid.ApplicationRecordID(correctedBy))
	}
	if r.ProductItemID != nil {
		out.Product.ItemID = new(typeid.ItemID(*r.ProductItemID))
	}
	if r.TemperatureValue != nil && r.TemperatureUnit != nil {
		out.Weather.Temperature = &Temperature{Value: *r.TemperatureValue, Unit: *r.TemperatureUnit}
	}
	if r.WindSpeedValue != nil && r.WindSpeedUnit != nil {
		out.Weather.WindSpeed = &WindSpeed{Value: *r.WindSpeedValue, Unit: *r.WindSpeedUnit}
	}
	if r.ApplicatorID != nil {
		out.Applicator.UserID = new(typeid.UserID(*r.ApplicatorID))
	}
	if r.CustomerID != nil {
		out.Customer.ID = new(typeid.CustomerID(*r.CustomerID))
	}
	if r.PlaceID != nil {
		out.Place.ID = new(typeid.PlaceID(*r.PlaceID))
	}
	if r.Address != nil {
		var a Address
		if json.Unmarshal(r.Address, &a) == nil { // written by this service: always an address
			out.Place.Address = &a
		}
	}
	if r.Longitude != nil && r.Latitude != nil {
		out.Place.Point = &Point{Longitude: *r.Longitude, Latitude: *r.Latitude}
	}
	if r.RecordedLongitude != nil && r.RecordedLatitude != nil {
		out.Recorded.Point = &Point{Longitude: *r.RecordedLongitude, Latitude: *r.RecordedLatitude}
	}
	if r.VisitID != nil {
		out.VisitID = new(typeid.VisitID(*r.VisitID))
	}
	if r.JobID != nil {
		out.JobID = new(typeid.JobID(*r.JobID))
	}
	if r.CreatedBy != nil {
		out.CreatedBy = new(typeid.UserID(*r.CreatedBy))
	}
	return out
}

// Jurisdiction is one of a workspace's jurisdictions as the API shows it.
type Jurisdiction struct {
	ID             typeid.JurisdictionID `json:"id" doc:"The jurisdiction's ID." example:"jurisdiction_01kc54x3swfmn9p7jcbnq7z2mv"`
	Code           string                `json:"code" doc:"What records name it by: a region's ISO 3166-2 code, or any code the workspace uses. Never changes." example:"US-DE"`
	Name           string                `json:"name" doc:"Its name, for people." example:"Delaware"`
	RequiredFields []string              `json:"required_fields" nullable:"false" doc:"The fields a record made here must have, beside those every record has." example:"[\"product.registration_number\",\"applicator.license_number\",\"weather.wind_speed\"]"`
	RetentionYears int32                 `json:"retention_years" doc:"How many years its records are kept." example:"3"`
	Version        int32                 `json:"version" doc:"One more on every change: send it as If-Match to change it only if it hasn't changed since." example:"1"`
	CreatedAt      time.Time             `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt      time.Time             `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt      *time.Time            `json:"deleted_at" doc:"When it was deleted, or null: a changes feed shows deleted jurisdictions as tombstones." example:"2027-01-12T14:50:00Z"`
}

func toJurisdiction(j store.ApplicationrecordsJurisdiction) Jurisdiction {
	out := Jurisdiction{ID: typeid.JurisdictionID(j.ID), Code: j.Code, Name: j.Name, RequiredFields: j.RequiredFields,
		RetentionYears: j.RetentionYears, Version: j.Version, CreatedAt: j.CreatedAt.UTC(), UpdatedAt: j.UpdatedAt.UTC()}
	if out.RequiredFields == nil {
		out.RequiredFields = []string{}
	}
	if j.DeletedAt != nil {
		out.DeletedAt = new(j.DeletedAt.UTC())
	}
	return out
}

func invalid(location, message string) error { return httpapi.Invalid(location, message) }

// etag is a version as ETag and If-Match write it.
func etag(version int32) string { return httpapi.VersionTag(version) }

// check is 412 when a write's If-Match names a version other than current.
func check(p httpapi.Precondition, current int32) error {
	want, ok, err := p.Expected()
	if err != nil {
		return err
	}
	if ok && want != current {
		return httpapi.PreconditionFailed()
	}
	return nil
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// clientID is a create's ID: the client's, which must be a UUIDv7's, or a new one.
func clientID(id *uuid.UUID, location string) (uuid.UUID, error) {
	if id == nil {
		return uuid.NewV7(), nil
	}
	if err := httpapi.CheckClientID(*id, location); err != nil {
		return uuid.Nil(), err
	}
	return *id, nil
}

// checkRequiredFields cleans a jurisdiction's required fields: each one of Fields, once, in Fields' order.
func checkRequiredFields(fields []string) ([]string, error) {
	out := []string{}
	for _, f := range fields {
		if !slices.Contains(Fields, f) {
			return nil, invalid("body.required_fields", "names "+strconv.Quote(f)+", which isn't one of the fields a "+
				"jurisdiction can require: "+strings.Join(Fields, ", "))
		}
	}
	for _, f := range Fields {
		if slices.Contains(fields, f) {
			out = append(out, f)
		}
	}
	return out, nil
}

// ChangesInput is a changes feed's input.
type ChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

// from is where the feed starts: after the cursor's record, or the start for none.
func (in ChangesInput) from(ctx context.Context) (httpapi.FeedKey, error) {
	var k httpapi.FeedKey
	_, err := in.After(ctx, &k)
	return k, err
}

func xactOf(k httpapi.FeedKey) string { return strconv.FormatUint(k.Xid, 10) }

func keyOf(xact string, id uuid.UUID) httpapi.FeedKey {
	x, _ := strconv.ParseUint(xact, 10, 64)
	return httpapi.FeedKey{Xid: x, ID: id}
}

// feed cuts a changes feed's rows to the page, as conv shows them, with the Link to ask next (httpapi.Feed).
func feed[R, T any](ctx context.Context, page httpapi.Page, rows []R, key func(R) httpapi.FeedKey,
	conv func(R) T) ([]T, string, error) {
	rows, link, err := httpapi.Feed(ctx, page, rows, func(r R) any { return key(r) })
	if err != nil {
		return nil, "", err
	}
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		out = append(out, conv(r))
	}
	return out, link, nil
}

// Recorded is when and where a person in the field did something, as their device recorded it, kept beside the
// server's time of arrival: the device's clock may be wrong, and it may have been offline for hours.
type Recorded struct {
	At       time.Time `json:"at" doc:"When it was done, by the device's clock, in UTC." example:"2027-01-12T14:31:00Z"`
	Point    *Point    `json:"point,omitempty" required:"false" doc:"Where the device was when it was done, if it could tell."`
	Accuracy *float64  `json:"accuracy_meters,omitempty" required:"false" minimum:"0" doc:"How far off point may be, in metres, as the device reported it." example:"12"`
}

// Point is a WGS 84 coordinate, its latitude and longitude named.
type Point struct {
	Latitude  float64 `json:"latitude" minimum:"-90" maximum:"90" doc:"Degrees north of the equator, WGS 84." example:"39.6837"`
	Longitude float64 `json:"longitude" minimum:"-180" maximum:"180" doc:"Degrees east of Greenwich, WGS 84." example:"-75.7497"`
}
