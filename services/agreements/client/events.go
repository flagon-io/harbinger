package client

import (
	"time"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces agreements' events are named in: agreement, theirs alone.
var EventNamespaces = []string{"agreement"}

// Agreement is an agreement as its events carry it: as it stands after the change, never a diff, so a follower keeps
// the newest by the event's subject version and a replay changes nothing.
type Agreement struct {
	ID           typeid.AgreementID `json:"id"`
	CustomerID   *typeid.CustomerID `json:"customer_id"`
	CustomerName string             `json:"customer_name"`
	ServiceName  string             `json:"service_name"`
	Status       string             `json:"status"`
	StatusReason *string            `json:"status_reason"`
	// PriceAmount is per PricePer (visit, P1M, P3M, P6M or P1Y), in Currency's minor units.
	PriceAmount int64  `json:"price_amount"`
	Currency    string `json:"currency"`
	PricePer    string `json:"price_per"`
	// AnnualAmount is a year of the agreement at its price, from its start: a period's price times the periods in a
	// year, or a visit's times the visits its recurrence makes in its first year. The one definition of what it's
	// worth a year, which recurring revenue is read from.
	AnnualAmount int64      `json:"annual_amount"`
	StartsOn     string     `json:"starts_on"`
	EndsOn       *string    `json:"ends_on"`
	Zone         string     `json:"zone"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DeletedAt    *time.Time `json:"deleted_at"`
}

// Visit is a visit as its events carry it, as it stands after the change.
type Visit struct {
	ID          typeid.VisitID     `json:"id"`
	AgreementID typeid.AgreementID `json:"agreement_id"`
	Kind        string             `json:"kind"`
	ServiceName string             `json:"service_name"`
	// CustomerID is the agreement's customer, when it names Customers' record.
	CustomerID   *typeid.CustomerID `json:"customer_id"`
	CustomerName string             `json:"customer_name"`
	Status       string             `json:"status"`
	// StatusReason is why it was skipped: the skip's note.
	StatusReason *string `json:"status_reason"`
	// ScheduledLocal is its planned local start in Zone (2006-01-02T15:04:05), and ScheduledAt that instant.
	ScheduledLocal  string         `json:"scheduled_local"`
	Zone            string         `json:"zone"`
	ScheduledAt     time.Time      `json:"scheduled_at"`
	DurationSeconds int32          `json:"duration_seconds"`
	TechnicianID    *typeid.UserID `json:"technician_id"`
	RoutePosition   *int32         `json:"route_position"`
	JobID           *typeid.JobID  `json:"job_id"`
	// PriceAmount is what the visit is worth, in Currency's minor units: none for a visit an agreement priced by the
	// period.
	PriceAmount *int64     `json:"price_amount"`
	Currency    string     `json:"currency"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

// The events agreements records, each in the transaction of the change it describes: one for every agreement and
// visit that transaction wrote.
var (
	AgreementChanged = events.Type[Agreement]{Name: "agreement.changed", Version: 1, Subject: "agreement",
		Visibility: events.Public, Scope: scope.AgreementsRead,
		Description: "An agreement was made, changed, paused, resumed, cancelled or deleted. It carries the " +
			"agreement as it now stands, deleted_at set once it's deleted."}
	AgreementVisitChanged = events.Type[Visit]{Name: "agreement.visit.changed", Version: 1, Subject: "visit",
		Visibility: events.Public, Scope: scope.AgreementsRead,
		Description: "One of an agreement's visits was made, moved, assigned, started, completed, skipped, " +
			"cancelled or taken back. It carries the visit as it now stands, deleted_at set once it's taken back."}
)

// EventTypes are every type of event agreements records.
func EventTypes() []events.Declaration {
	return []events.Declaration{AgreementChanged.Declared(), AgreementVisitChanged.Declared()}
}

// Events is agreements' log, as a follower reads it, through this client: in process, or remote over AGREEMENTS_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "agreements") }
