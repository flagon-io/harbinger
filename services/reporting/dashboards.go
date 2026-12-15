package reporting

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/reporting/internal/store"
)

const dashboardsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/dashboards"

// MaxCards is the most cards a dashboard holds.
const MaxCards = 24

// The ranges a card covers, each ending today.
var ranges = map[string]func(today time.Time) time.Time{
	"today":        func(t time.Time) time.Time { return t },
	"last_7_days":  func(t time.Time) time.Time { return t.AddDate(0, 0, -6) },
	"last_30_days": func(t time.Time) time.Time { return t.AddDate(0, 0, -29) },
	"last_90_days": func(t time.Time) time.Time { return t.AddDate(0, 0, -89) },
	"this_month":   func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC) },
	"this_year":    func(t time.Time) time.Time { return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC) },
}

// Card is one of a dashboard's cards: a report's measure over a range, optionally broken down.
type Card struct {
	Report  string  `json:"report" minLength:"1" maxLength:"50" doc:"The report's key." example:"production"`
	Measure string  `json:"measure" minLength:"1" maxLength:"50" doc:"The measure shown, one of the report's." example:"revenue"`
	GroupBy *string `json:"group_by" required:"false" doc:"What its small chart breaks the measure down by, one of the report's groupings: none for the number alone." example:"day"`
	Range   string  `json:"range" enum:"today,last_7_days,last_30_days,last_90_days,this_month,this_year" doc:"The days it covers, ending today." example:"last_30_days"`
}

// defaultCards are a new workspace's default dashboard: the numbers a recurring-service business checks each morning.
func defaultCards() []Card {
	day, month := "day", "month"
	return []Card{
		{Report: "production", Measure: "completed_visits", GroupBy: &day, Range: "last_7_days"},
		{Report: "production", Measure: "revenue", GroupBy: &day, Range: "last_30_days"},
		{Report: "completion", Measure: "completion_rate", GroupBy: &day, Range: "last_30_days"},
		{Report: "agreements", Measure: "active", Range: "today"},
		{Report: "agreements", Measure: "recurring_revenue", GroupBy: &month, Range: "this_year"},
		{Report: "customers", Measure: "churn_rate", GroupBy: &month, Range: "last_90_days"},
	}
}

// Dashboard is a dashboard as the API shows it.
type Dashboard struct {
	ID        typeid.DashboardID `json:"id" doc:"The dashboard's ID." example:"dash_01kc54x3swfmn9p7jcbnq7z2mv"`
	Name      string             `json:"name" doc:"What it's called." example:"Morning numbers"`
	IsDefault bool               `json:"is_default" doc:"Whether it's the workspace's default, which every member sees and its owners and admins change." example:"false"`
	OwnerID   *typeid.UserID     `json:"owner_id" doc:"The member whose own it is: null for the default." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	Cards     []Card             `json:"cards" nullable:"false" doc:"Its cards, in order."`
	Version   int64              `json:"version" doc:"Its version, one more on every write: its ETag." example:"1"`
	CreatedAt time.Time          `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T09:30:00Z"`
	UpdatedAt time.Time          `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T09:30:00Z"`
	DeletedAt *time.Time         `json:"deleted_at" doc:"When it was deleted, in UTC: only ever set in the changes feed." example:"2026-12-11T09:30:00Z"`
}

func toDashboard(d store.ReportingDashboard) Dashboard {
	out := Dashboard{ID: typeid.DashboardID(d.ID), Name: d.Name, IsDefault: d.IsDefault, Cards: []Card{},
		Version: d.Version, CreatedAt: d.CreatedAt.UTC(), UpdatedAt: d.UpdatedAt.UTC()}
	if d.OwnerID != nil {
		out.OwnerID = new(typeid.UserID(*d.OwnerID))
	}
	if d.DeletedAt != nil {
		out.DeletedAt = new(d.DeletedAt.UTC())
	}
	_ = json.Unmarshal(d.Cards, &out.Cards) // written only as cards
	if out.Cards == nil {
		out.Cards = []Card{}
	}
	return out
}

func (s *Service) registerDashboards(api huma.API) {
	tags := []string{"Dashboards"}
	huma.Register(api, huma.Operation{
		OperationID: "list-dashboards", Method: http.MethodGet, Path: dashboardsPath, Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "List dashboards",
		Description: "The dashboards you see: the workspace's default first, made the first time it's asked for, " +
			"then your own, oldest first.",
	}, s.listDashboards)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-dashboard", Method: http.MethodPost, Path: dashboardsPath, Tags: tags, Security: write,
		Extensions: httpapi.AnyMember(httpapi.Tool()), DefaultStatus: http.StatusCreated,
		Summary: "Create a dashboard",
		Description: "Makes a dashboard of your own, with its cards. Send `id`, a dashboard ID the client made, to " +
			"make it safely from a queue: the same ID and body again answers the dashboard it made (200), never a " +
			"second; another body under that ID is 409. An `Idempotency-Key` works too.",
	}), s.createDashboard)
	huma.Register(api, huma.Operation{
		OperationID: "dashboard-changes", Method: http.MethodGet, Path: dashboardsPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "Dashboards changed since a cursor",
		Description: "Every dashboard you see made, changed or deleted after the cursor, in the order the changes " +
			"were made, deleted ones as tombstones (`deleted_at` set). `Link` always names where to ask next.",
	}, s.dashboardChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-dashboard", Method: http.MethodGet, Path: dashboardsPath + "/{dashboardId}", Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:     "Get a dashboard",
		Description: "The workspace's default or one of your own. Another member's, or another workspace's, is 404.",
	}, s.getDashboard)
	huma.Register(api, huma.Operation{
		OperationID: "update-dashboard", Method: http.MethodPatch, Path: dashboardsPath + "/{dashboardId}",
		Tags: tags, Security: write, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Update a dashboard",
		Description: "Renames a dashboard or replaces its cards, as a merge patch: what's left out is left alone. " +
			"Send its version as `If-Match` to refuse the change (412) if it changed since. The default is changed " +
			"by the workspace's owners and admins alone (403 for anyone else).",
	}, s.updateDashboard)
	huma.Register(api, huma.Operation{
		OperationID: "delete-dashboard", Method: http.MethodDelete, Path: dashboardsPath + "/{dashboardId}",
		Tags: tags, Security: write, DefaultStatus: http.StatusNoContent, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Delete a dashboard",
		Description: "Deletes one of your own dashboards, kept as a tombstone in the changes feed. The default " +
			"can't be deleted (409). Idempotent: one already gone is 204.",
	}, s.deleteDashboard)
	huma.Register(api, huma.Operation{
		OperationID: "dashboard-card-values", Method: http.MethodGet,
		Path: dashboardsPath + "/{dashboardId}/card-values", Tags: tags, Security: read,
		Extensions: httpapi.Permission("reports:read", httpapi.Tool()),
		Summary:    "Get a dashboard's numbers",
		Description: "Each of a dashboard's cards answered, in its order: the measure over its range, and, broken " +
			"down as it says, its series. A card whose report can't be asked here says so (`available` false), " +
			"its value 0.",
	}, s.cardValues)
}

// DashboardInput names a dashboard.
type DashboardInput struct {
	httpapi.InWorkspace
	DashboardID typeid.DashboardID `path:"dashboardId" doc:"The dashboard's ID."`
}

type dashboardOutput struct {
	ETag string `header:"ETag" doc:"The dashboard's version, quoted: what If-Match names."`
	Body Dashboard
}

type createdDashboardOutput struct {
	// Status is 200 for a replay of a create the client made before, which changes nothing.
	Status   int
	Location string `header:"Location" doc:"The dashboard's path."`
	ETag     string `header:"ETag" doc:"The dashboard's version, quoted: what If-Match names."`
	Body     Dashboard
}

type dashboardsOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Dashboard `nullable:"false"`
}

func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

var errNoDashboard = huma.Error404NotFound("There's no such dashboard.")

// visible is whether the caller sees d: the default, or their own.
func visible(ctx context.Context, d store.ReportingDashboard) bool {
	if d.IsDefault {
		return true
	}
	m := member(ctx)
	return m != nil && d.OwnerID != nil && *d.OwnerID == *m
}

// ensureDefault makes the workspace's default dashboard if it has none: once, whoever asks first.
func ensureDefault(ctx context.Context, q *store.Queries) error {
	if _, err := q.DefaultDashboard(ctx); !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	cards, err := json.Marshal(defaultCards())
	if err != nil {
		return err
	}
	_, err = q.InsertDashboard(ctx, store.InsertDashboardParams{ID: uuid.NewV7(), Name: "Overview", IsDefault: true,
		Cards: cards})
	return err
}

type listDashboardsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

func (s *Service) listDashboards(ctx context.Context, in *listDashboardsInput) (*dashboardsOutput, error) {
	owner := member(ctx)
	if owner == nil {
		owner = new(uuid.Nil())
	}
	var rows []store.ReportingDashboard
	err := s.run(ctx, func(q *store.Queries) (err error) {
		if err := ensureDefault(ctx, q); err != nil {
			return err
		}
		rows, err = q.ListDashboards(ctx, owner)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Dashboard, 0, len(rows))
	for _, d := range rows {
		out = append(out, toDashboard(d))
	}
	out, link, err := page(ctx, in.Page, out, func(_ int, d Dashboard) string { return d.ID.String() })
	if err != nil {
		return nil, err
	}
	return &dashboardsOutput{Link: link, Body: out}, nil
}

// checkCards is 422 for a card naming a report, measure, grouping or range that isn't one.
func checkCards(cards []Card) error {
	if len(cards) > MaxCards {
		return invalid("body.cards", "holds at most "+strconv.Itoa(MaxCards)+" cards")
	}
	for i, c := range cards {
		at := "body.cards[" + strconv.Itoa(i) + "]"
		d, ok := definition(c.Report)
		if !ok {
			return invalid(at+".report", "is one of the reports' keys")
		}
		if _, ok := d.measure(c.Measure); !ok {
			return invalid(at+".measure", "is one of the report's measures")
		}
		if c.GroupBy != nil && !d.allows(*c.GroupBy) {
			return invalid(at+".group_by", "is one of the report's group_bys, or null")
		}
		if _, ok := ranges[c.Range]; !ok {
			return invalid(at+".range", "is one of today, last_7_days, last_30_days, last_90_days, this_month "+
				"or this_year")
		}
	}
	return nil
}

type createDashboardInput struct {
	httpapi.InWorkspace
	Body struct {
		ID    *typeid.DashboardID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to make it safely from a queue." example:"dash_01kc54x3swfmn9p7jcbnq7z2mv"`
		Name  string              `json:"name" minLength:"1" maxLength:"100" doc:"What it's called." example:"Morning numbers"`
		Cards []Card              `json:"cards" nullable:"false" maxItems:"24" doc:"Its cards, in order."`
	}
}

func (s *Service) createDashboard(ctx context.Context, in *createDashboardInput) (*createdDashboardOutput, error) {
	owner := member(ctx)
	if owner == nil {
		return nil, huma.Error403Forbidden("A dashboard is a member's own: make it signed in as one.")
	}
	if err := checkCards(in.Body.Cards); err != nil {
		return nil, err
	}
	id := uuid.NewV7()
	if in.Body.ID != nil {
		id = in.Body.ID.UUID()
	}
	cards, err := json.Marshal(in.Body.Cards, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(append(append(append([]byte(in.Body.Name), 0), cards...), owner[:]...))
	digest := sum[:]
	var d store.ReportingDashboard
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		n, err := q.InsertDashboard(ctx, store.InsertDashboardParams{ID: id, Name: in.Body.Name, OwnerID: owner,
			Cards: cards, CreateDigest: digest})
		if err != nil {
			return err
		}
		d, err = q.GetDashboard(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.IDTaken()
		}
		if err != nil {
			return err
		}
		if n == 0 {
			// The client's ID again: what it made, if this is what made it.
			if !bytes.Equal(d.CreateDigest, digest) {
				return httpapi.IDTaken()
			}
			status = http.StatusOK
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	tenant, _ := tenancy.FromContext(ctx)
	return &createdDashboardOutput{Status: status, ETag: etag(d.Version), Body: toDashboard(d),
		Location: "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/dashboards/" + typeid.DashboardID(d.ID).String()}, nil
}

func (s *Service) getDashboard(ctx context.Context, in *DashboardInput) (*dashboardOutput, error) {
	var d store.ReportingDashboard
	err := s.run(ctx, func(q *store.Queries) (err error) {
		d, err = q.GetDashboard(ctx, in.DashboardID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (d.DeletedAt != nil || !visible(ctx, d)) {
		return nil, errNoDashboard
	}
	if err != nil {
		return nil, err
	}
	return &dashboardOutput{ETag: etag(d.Version), Body: toDashboard(d)}, nil
}

type updateDashboardInput struct {
	DashboardInput
	offline.IfMatch
	Body struct {
		Name  httpapi.Patch[string] `json:"name" required:"false" minLength:"1" maxLength:"100" doc:"What it's called." example:"Morning numbers"`
		Cards *[]Card               `json:"cards,omitempty" required:"false" maxItems:"24" doc:"Its cards, in order, replacing what it has."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateDashboard(ctx context.Context, in *updateDashboardInput) (*dashboardOutput, error) {
	if in.Body.Name.Sent && in.Body.Name.Null {
		return nil, invalid("body.name", "is required")
	}
	if in.Body.Cards != nil {
		if err := checkCards(*in.Body.Cards); err != nil {
			return nil, err
		}
	}
	var d store.ReportingDashboard
	err := s.run(ctx, func(q *store.Queries) error {
		cur, err := q.LockDashboard(ctx, in.DashboardID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !visible(ctx, cur) {
			return errNoDashboard
		}
		if err != nil {
			return err
		}
		if cur.IsDefault && !manages(ctx) {
			return huma.Error403Forbidden("The workspace's default dashboard is changed by its owners and admins.")
		}
		if err := in.Check(cur.Version); err != nil {
			return err
		}
		name, cards := cur.Name, cur.Cards
		if in.Body.Name.Set() {
			name = in.Body.Name.Value
		}
		if in.Body.Cards != nil {
			if cards, err = json.Marshal(*in.Body.Cards, json.Deterministic(true)); err != nil {
				return err
			}
		}
		d, err = q.UpdateDashboard(ctx, store.UpdateDashboardParams{ID: cur.ID, Name: name, Cards: cards})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &dashboardOutput{ETag: etag(d.Version), Body: toDashboard(d)}, nil
}

func (s *Service) deleteDashboard(ctx context.Context, in *DashboardInput) (*struct{}, error) {
	err := s.run(ctx, func(q *store.Queries) error {
		cur, err := q.LockDashboard(ctx, in.DashboardID.UUID())
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !visible(ctx, cur) {
			return nil // gone already, never there, or not the caller's to see: 204 alike
		}
		if err != nil {
			return err
		}
		if cur.IsDefault {
			return huma.Error409Conflict("The workspace's default dashboard can't be deleted: change its cards " +
				"instead.")
		}
		return q.DeleteDashboard(ctx, cur.ID)
	})
	return nil, err
}

type dashboardChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type dashboardChangesOutput struct {
	Link string      `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Dashboard `nullable:"false"`
}

func (s *Service) dashboardChanges(ctx context.Context, in *dashboardChangesInput) (*dashboardChangesOutput, error) {
	var from offline.Cursor
	if _, err := in.After(ctx, &from); err != nil {
		return nil, err
	}
	owner := member(ctx)
	if owner == nil {
		owner = new(uuid.Nil())
	}
	var rows []store.ReportingDashboard
	err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.DashboardChanges(ctx, store.DashboardChangesParams{Xact: strconv.FormatUint(from.Xact, 10),
			AfterID: from.ID, OwnerID: owner, RowLimit: in.Fetch()})
		return err
	})
	if err != nil {
		return nil, err
	}
	out, link, err := offline.Feed(ctx, in.Page, from, rows, func(d store.ReportingDashboard) offline.Cursor {
		x, _ := strconv.ParseUint(d.ChangedXact, 10, 64)
		return offline.Cursor{Xact: x, ID: d.ID}
	}, toDashboard)
	if err != nil {
		return nil, err
	}
	return &dashboardChangesOutput{Link: link, Body: out}, nil
}

// CardValue is one card's numbers.
type CardValue struct {
	Report    string  `json:"report" doc:"The report's key." example:"production"`
	Measure   string  `json:"measure" doc:"The measure's key." example:"revenue"`
	Label     string  `json:"label" doc:"The measure's label." example:"Revenue"`
	Unit      string  `json:"unit" enum:"count,money,ratio,seconds,quantity" doc:"How its numbers read." example:"money"`
	Currency  string  `json:"currency" doc:"The currency money is in, in its minor units." example:"USD"`
	From      string  `json:"from" format:"date" doc:"The range's first day." example:"2026-11-11"`
	To        string  `json:"to" format:"date" doc:"The range's last day: today." example:"2026-12-10"`
	Value     float64 `json:"value" doc:"The measure over the range." example:"1245000"`
	Series    []Point `json:"series" nullable:"false" doc:"The measure broken down as the card says: empty for none."`
	Version   string  `json:"version" doc:"The report definition's version that computed it." example:"production/1"`
	Available bool    `json:"available" doc:"Whether its report can be asked here." example:"true"`
}

// Point is one group of a card's series.
type Point struct {
	Key   string  `json:"key" doc:"The group." example:"2026-12-08"`
	Label string  `json:"label" doc:"The group in words." example:"2026-12-08"`
	Value float64 `json:"value" doc:"The measure in the group." example:"45000"`
}

type cardValuesInput struct {
	DashboardInput
	httpapi.Page
}

type cardValuesOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one: never, for a page of 25 or more, as a dashboard holds at most 24 cards."`
	Body []CardValue `nullable:"false"`
}

func (s *Service) cardValues(ctx context.Context, in *cardValuesInput) (*cardValuesOutput, error) {
	got, err := s.getDashboard(ctx, &in.DashboardInput)
	if err != nil {
		return nil, err
	}
	today := dateOf(s.now().UTC())
	out := make([]CardValue, 0, len(got.Body.Cards))
	for _, c := range got.Body.Cards {
		d, _ := definition(c.Report)
		m, _ := d.measure(c.Measure)
		from := ranges[c.Range](today)
		v := CardValue{Report: c.Report, Measure: c.Measure, Label: m.Label, Unit: m.Unit,
			From: from.Format(time.DateOnly), To: today.Format(time.DateOnly), Series: []Point{}, Version: d.Version,
			Available: s.available(d).Available}
		if v.Available {
			ask := &ReportInput{InWorkspace: in.InWorkspace, ReportKey: c.Report, From: v.From, To: v.To}
			if c.GroupBy != nil {
				ask.GroupBy = *c.GroupBy
			}
			r, err := s.report(ctx, ask)
			if err != nil {
				return nil, err
			}
			v.Currency, v.Value = r.Currency, r.Totals[c.Measure]
			if c.GroupBy != nil {
				for _, row := range r.Rows {
					v.Series = append(v.Series, Point{Key: row.Key, Label: row.Label, Value: row.Values[c.Measure]})
				}
			}
		}
		out = append(out, v)
	}
	out, link, err := page(ctx, in.Page, out, func(i int, _ CardValue) string { return strconv.Itoa(i) })
	if err != nil {
		return nil, err
	}
	return &cardValuesOutput{Link: link, Body: out}, nil
}
