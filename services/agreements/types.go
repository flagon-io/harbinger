package agreements

import (
	"encoding/json/v2"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

// An agreement's statuses.
const (
	statusActive    = "active"
	statusPaused    = "paused"
	statusCancelled = "cancelled"
)

// dateLayout is a date's wire form.
const dateLayout = "2006-01-02"

// AgreementAddress is a place's address as an agreement copies it, in its country's shape
// (docs/engineering/time-place-money.md#addresses): its country, its lines, and the administrative levels the country
// has.
type AgreementAddress struct {
	Country    string   `json:"country" pattern:"^[A-Z]{2}$" doc:"ISO 3166-1 alpha-2." example:"US"`
	Lines      []string `json:"lines" minItems:"1" maxItems:"4" doc:"The street lines, first to last." example:"[\"1418 Larkspur Lane\"]"`
	Locality   string   `json:"locality,omitzero" maxLength:"200" doc:"The city or town." example:"Newark"`
	Region     string   `json:"region,omitzero" maxLength:"200" doc:"The state, province or region, as the country writes it." example:"DE"`
	PostalCode string   `json:"postal_code,omitzero" maxLength:"20" doc:"The postal code." example:"19711"`
}

// OneLine is the address on one line, for lists and searches.
func (a AgreementAddress) OneLine() string {
	parts := append([]string{}, a.Lines...)
	tail := strings.TrimSpace(a.Region + " " + a.PostalCode)
	for _, p := range []string{a.Locality, tail} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

// LocalTime is a wall-clock time in an IANA zone: a planned thing's time.
type LocalTime struct {
	Local string `json:"local" doc:"The wall-clock time, with no offset." example:"2027-01-12T09:00:00"`
	Zone  string `json:"zone" doc:"Its IANA zone." example:"America/New_York"`
}

// Amount is an amount of money in its currency's minor units.
type Amount struct {
	Amount   int64  `json:"amount" minimum:"0" doc:"In the currency's minor unit: 4500 is $45.00." example:"4500"`
	Currency string `json:"currency" pattern:"^[A-Z]{3}$" doc:"ISO 4217." example:"USD"`
}

// Price is what an agreement costs: an amount per visit, or per period.
type Price struct {
	Amount   int64  `json:"amount" minimum:"0" doc:"In the currency's minor unit: 4500 is $45.00." example:"4500"`
	Currency string `json:"currency" pattern:"^[A-Z]{3}$" doc:"ISO 4217." example:"USD"`
	Per      string `json:"per" enum:"visit,P1M,P3M,P6M,P1Y" doc:"What it's the price of: each visit, or a calendar period (a month, a quarter, half a year, a year) however many visits it has." example:"visit"`
}

// AgreementCustomer is who an agreement is for.
type AgreementCustomer struct {
	ID   *typeid.CustomerID `json:"id" required:"false" doc:"The customer, Customers', or null when the agreement names its customer only by name." example:"customer_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name string             `json:"name" minLength:"1" maxLength:"200" doc:"The customer's name, as it stood when the agreement was made or last changed." example:"Dana Whitfield"`
}

// Provided is what an agreement provides at each visit.
type Provided struct {
	Name            string `json:"name" minLength:"1" maxLength:"200" doc:"The service, as Catalog names it." example:"Quarterly exterior service"`
	DurationSeconds int32  `json:"duration_seconds" minimum:"60" maximum:"86400" doc:"How long a visit takes, in seconds." example:"2700"`
}

// Initial is an agreement's first visit, apart from its recurrence.
type Initial struct {
	At    LocalTime `json:"at" doc:"When it's planned for."`
	Price Amount    `json:"price" doc:"What it costs."`
}

// Agreement is a service agreement as the API shows it.
type Agreement struct {
	ID           typeid.AgreementID `json:"id" doc:"The agreement's ID." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	Customer     AgreementCustomer  `json:"customer"`
	PlaceID      *typeid.PlaceID    `json:"place_id" doc:"The place served, Customers', or null when the agreement names it only by its address." example:"place_01kc54x3swfmn9p7jcbnq7z2mv"`
	Address      AgreementAddress   `json:"address" doc:"Where the visits are, as it stood when the agreement was made or last changed."`
	Point        *offline.Point     `json:"point" doc:"The address's point, or null until it's known."`
	Service      Provided           `json:"service"`
	Recurrence   recurrence.Rule    `json:"recurrence" doc:"How often: an RFC 5545 rule anchored at a local time."`
	Initial      *Initial           `json:"initial" doc:"The first visit, apart from the recurrence, or null."`
	Price        Price              `json:"price"`
	StartsOn     string             `json:"starts_on" format:"date" doc:"The first day it covers." example:"2027-01-04"`
	EndsOn       *string            `json:"ends_on" format:"date" doc:"The last day it covers, or null to run until cancelled." example:"2027-12-31"`
	HorizonDays  int32              `json:"horizon_days" doc:"How far ahead its visits are made, in days." example:"90"`
	Status       string             `json:"status" enum:"active,paused,cancelled" doc:"Active makes visits; paused makes none until resumed (or until paused_until); cancelled is for good." example:"active"`
	StatusReason *string            `json:"status_reason" doc:"Why it was paused or cancelled, or null." example:"Away for the winter"`
	PausedUntil  *string            `json:"paused_until" format:"date" doc:"A pause's last day: it resumes on its own the day after. Null when it waits to be resumed." example:"2027-03-01"`
	Notes        string             `json:"notes" doc:"Anything the people doing the visits should know." example:"Side gate code with the customer."`
	Version      int64              `json:"version" doc:"One more on every change: send it as If-Match to change it only if it hasn't changed since." example:"1"`
	CreatedAt    time.Time          `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt    time.Time          `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt    *time.Time         `json:"deleted_at" doc:"When it was deleted, or null: a changes feed shows deleted agreements as tombstones." example:"2027-01-12T14:50:00Z"`
}

func datePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(dateLayout)
	return &s
}

func toAgreement(a store.AgreementsAgreement) Agreement {
	out := Agreement{
		ID:       typeid.AgreementID(a.ID),
		Customer: AgreementCustomer{Name: a.CustomerName},
		Service:  Provided{Name: a.ServiceName, DurationSeconds: a.VisitDurationSeconds},
		Price:    Price{Amount: a.PriceAmount, Currency: a.Currency, Per: a.PricePer},
		StartsOn: a.StartsOn.Format(dateLayout), EndsOn: datePtr(a.EndsOn), HorizonDays: a.HorizonDays,
		Status: a.Status, StatusReason: a.StatusReason, PausedUntil: datePtr(a.PausedUntil), Notes: a.Notes,
		Version: a.Version, CreatedAt: a.CreatedAt.UTC(), UpdatedAt: a.UpdatedAt.UTC(),
	}
	if a.CustomerID != nil {
		id := typeid.CustomerID(*a.CustomerID)
		out.Customer.ID = &id
	}
	if a.PlaceID != nil {
		id := typeid.PlaceID(*a.PlaceID)
		out.PlaceID = &id
	}
	_ = json.Unmarshal(a.Address, &out.Address)       // written by this service: always an address
	_ = json.Unmarshal(a.Recurrence, &out.Recurrence) // and always a rule
	if out.Recurrence.Exclusions == nil {
		out.Recurrence.Exclusions = []string{}
	}
	if out.Recurrence.Additions == nil {
		out.Recurrence.Additions = []string{}
	}
	if a.Longitude != nil && a.Latitude != nil {
		out.Point = &offline.Point{Longitude: *a.Longitude, Latitude: *a.Latitude}
	}
	if a.InitialLocal != nil {
		out.Initial = &Initial{At: LocalTime{Local: a.InitialLocal.Format(recurrence.LocalLayout), Zone: a.Zone},
			Price: Amount{Currency: a.Currency}}
		if a.InitialAmount != nil {
			out.Initial.Price.Amount = *a.InitialAmount
		}
	}
	if a.DeletedAt != nil {
		t := a.DeletedAt.UTC()
		out.DeletedAt = &t
	}
	return out
}

// Visit is one visit an agreement made.
type Visit struct {
	ID              typeid.VisitID     `json:"id" doc:"The visit's ID." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	AgreementID     typeid.AgreementID `json:"agreement_id" doc:"The agreement that made it." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	Occurrence      string             `json:"occurrence" doc:"The occurrence of the agreement's recurrence it is, by its original local time, whatever it's moved to since." example:"2027-01-12T09:00:00"`
	Kind            string             `json:"kind" enum:"initial,recurring" doc:"The agreement's first visit, or one of its recurrence's." example:"recurring"`
	Scheduled       LocalTime          `json:"scheduled" doc:"When it's planned for, where it is."`
	ScheduledAt     time.Time          `json:"scheduled_at" doc:"The same, as an instant in UTC." example:"2027-01-12T14:00:00Z"`
	DurationSeconds int32              `json:"duration_seconds" doc:"How long it takes, in seconds." example:"2700"`
	ServiceName     string             `json:"service_name" doc:"What's done, as it stood when the visit was made." example:"Quarterly exterior service"`
	CustomerName    string             `json:"customer_name" doc:"Who it's for, as it stood when the visit was made." example:"Dana Whitfield"`
	Address         AgreementAddress   `json:"address" doc:"Where it is, as it stood when the visit was made."`
	Point           *offline.Point     `json:"point" doc:"The address's point, or null until it's known."`
	Price           *Amount            `json:"price" doc:"What the visit costs, or null when the agreement is priced by period."`
	Status          string             `json:"status" enum:"scheduled,in_progress,completed,skipped,cancelled" doc:"Where it's got to." example:"scheduled"`
	TechnicianID    *typeid.UserID     `json:"technician_id" doc:"The member who's to do it, or null while nobody is." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	RoutePosition   *int32             `json:"route_position" doc:"Its place in its technician's day, from 1, or null." example:"3"`
	StartedAt       *time.Time         `json:"started_at" doc:"When it was started, by the device's clock, or null." example:"2027-01-12T14:50:00Z"`
	CompletedAt     *time.Time         `json:"completed_at" doc:"When it was completed, by the device's clock, or null." example:"2027-01-12T14:50:00Z"`
	Version         int64              `json:"version" doc:"One more on every change: send it as If-Match." example:"1"`
	CreatedAt       time.Time          `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt       time.Time          `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt       *time.Time         `json:"deleted_at" doc:"When it was taken back, or null." example:"2027-01-12T14:50:00Z"`
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func toVisit(v store.AgreementsVisit) Visit {
	out := Visit{
		ID: typeid.VisitID(v.ID), AgreementID: typeid.AgreementID(v.AgreementID),
		Occurrence: v.Occurrence.Format(recurrence.LocalLayout), Kind: v.Kind,
		Scheduled:   LocalTime{Local: v.ScheduledLocal.Format(recurrence.LocalLayout), Zone: v.Zone},
		ScheduledAt: v.ScheduledAt.UTC(), DurationSeconds: v.DurationSeconds, ServiceName: v.ServiceName,
		CustomerName: v.CustomerName, Status: v.Status, RoutePosition: v.RoutePosition,
		StartedAt: utcPtr(v.StartedAt), CompletedAt: utcPtr(v.CompletedAt), Version: v.Version,
		CreatedAt: v.CreatedAt.UTC(), UpdatedAt: v.UpdatedAt.UTC(), DeletedAt: utcPtr(v.DeletedAt),
	}
	_ = json.Unmarshal(v.Address, &out.Address)
	if v.Longitude != nil && v.Latitude != nil {
		out.Point = &offline.Point{Longitude: *v.Longitude, Latitude: *v.Latitude}
	}
	if v.PriceAmount != nil {
		out.Price = &Amount{Amount: *v.PriceAmount, Currency: v.Currency}
	}
	if v.TechnicianID != nil {
		id := typeid.UserID(*v.TechnicianID)
		out.TechnicianID = &id
	}
	return out
}

// VisitEvent is something recorded at a visit.
type VisitEvent struct {
	ID         typeid.VisitEventID `json:"id" doc:"The event's ID, the client's own when it made one." example:"visitevent_01kc54x3swfmn9p7jcbnq7z2mv"`
	VisitID    typeid.VisitID      `json:"visit_id" doc:"The visit." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	Kind       string              `json:"kind" enum:"started,completed,skipped,note" doc:"What was recorded." example:"completed"`
	Recorded   offline.Recorded    `json:"recorded" doc:"When and where, by the device."`
	ReceivedAt time.Time           `json:"received_at" doc:"When the server got it, in UTC." example:"2026-12-10T15:42:11Z"`
	ActorID    *typeid.UserID      `json:"actor_id" doc:"Who recorded it." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Note       string              `json:"note" doc:"What they wrote." example:"Treated the perimeter; no activity inside."`
	SignedBy   string              `json:"signed_by,omitzero" doc:"A completion's signer's name, as they gave it." example:"Dana Whitfield"`
	Signature  string              `json:"signature,omitzero" doc:"A completion's signature, as an image's data URL." example:"data:image/png;base64,iVBORw0KGgo="`
}

// eventData is what a kind adds to an event, kept in its data.
type eventData struct {
	SignedBy  string `json:"signed_by,omitzero"`
	Signature string `json:"signature,omitzero"`
}

func toEvent(e store.AgreementsVisitEvent) VisitEvent {
	out := VisitEvent{ID: typeid.VisitEventID(e.ID), VisitID: typeid.VisitID(e.VisitID), Kind: e.Kind,
		Recorded:   offline.Recorded{At: e.RecordedAt.UTC(), Accuracy: e.AccuracyMeters},
		ReceivedAt: e.ReceivedAt.UTC(), Note: e.Note}
	if e.Longitude != nil && e.Latitude != nil {
		out.Recorded.Point = &offline.Point{Longitude: *e.Longitude, Latitude: *e.Latitude}
	}
	if e.ActorID != nil {
		id := typeid.UserID(*e.ActorID)
		out.ActorID = &id
	}
	var d eventData
	_ = json.Unmarshal(e.Data, &d)
	out.SignedBy, out.Signature = d.SignedBy, d.Signature
	return out
}

// HistoryEntry is something that happened to an agreement.
type HistoryEntry struct {
	Kind    string         `json:"kind" enum:"created,changed,paused,resumed,cancelled" doc:"What happened." example:"paused"`
	Reason  *string        `json:"reason" doc:"Why, when someone said." example:"Away for the winter"`
	ActorID *typeid.UserID `json:"actor_id" doc:"Who did it, or null when it happened on its own." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	At      time.Time      `json:"at" doc:"When, in UTC." example:"2026-12-10T09:30:00Z"`
}

func toHistory(h store.AgreementsHistory) HistoryEntry {
	out := HistoryEntry{Kind: h.Kind, Reason: h.Reason, At: h.At.UTC()}
	if h.ActorID != nil {
		id := typeid.UserID(*h.ActorID)
		out.ActorID = &id
	}
	return out
}

// wall is t's wall-clock time as a timestamp column keeps it: its fields, in UTC, so nothing converts it.
func wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

// today is the date it is now in zone, as a date column keeps it.
func today(now time.Time, zone string) time.Time {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	n := now.In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// midnight is the instant date starts in zone.
func midnight(date time.Time, loc *time.Location) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
}
