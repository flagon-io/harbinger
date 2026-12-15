package applicationrecords

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/applicationrecords/internal/store"
)

const recordsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/application-records"

func (s *Service) registerRecords(api huma.API) {
	tags := []string{"Application records"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-application-record", Method: http.MethodPost, Path: recordsPath, Tags: tags,
		Extensions: httpapi.Permission("applicationrecords.application_record:create", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusCreated,
		Summary: "Record an application",
		Description: "Appends an application record to the workspace: a snapshot of a regulated product applied at " +
			"a place (the product, the amount, rate and area, the target and method, the weather, when and in what " +
			"zone, the applicator and their license, the customer, the place and where at it, and the visit or job " +
			"it was applied at), with when and where " +
			"the device recorded it. Nothing else is read or changed: what it names by ID is kept as a reference, " +
			"never looked up. The record is never changed or deleted after. To correct one, record a new one with " +
			"`corrects_id` naming it: it stays, marked corrected, and the new one is the latest of its chain. " +
			"`jurisdiction` names one of the workspace's jurisdictions by code: a code it doesn't have is 422, and " +
			"so is a record missing a field that jurisdiction requires, naming each one missing. Send `id`, made by " +
			"the client, so a queue replayed later records it once: the same ID and body again answers the record " +
			"(200), another body is 409. An `Idempotency-Key` works too.",
	}), s.createRecord)
	huma.Register(api, huma.Operation{
		OperationID: "list-application-records", Method: http.MethodGet, Path: recordsPath, Tags: tags,
		Extensions: httpapi.Permission("applicationrecords.application_record:read", httpapi.Tool()),
		Security:   read, Summary: "List application records",
		Description: "Reads the workspace's application records, newest first, a page at a time: the latest of " +
			"each chain of corrections, or every record with `include_corrected=true` (a corrected one names its " +
			"newest correction in `corrected_by_id`), narrowed if it says to a jurisdiction's code, a visit " +
			"(`visit_id`), a job (`job_id`), who applied them (`applicator_id`), what was applied (" +
			"`product_item_id`, its catalog item) and when (`applied_from` and `applied_until`, instants, " +
			"half-open). Changes nothing.",
	}, s.listRecords)
	huma.Register(api, huma.Operation{
		OperationID: "application-record-changes", Method: http.MethodGet, Path: recordsPath + "/changes",
		Extensions: httpapi.Permission("applicationrecords.application_record:read",
			httpapi.NotTool(httpapi.ChangesFeed)),
		Tags: tags, Security: read, Summary: "Application records made since a cursor",
		Description: "Reads every application record made after the cursor, in the order they were made: what an " +
			"offline client keeps its copy current with. Records are never changed or deleted, so each appears " +
			"once, with `corrected_by_id` null; a correction appears as a new record whose `corrects_id` names the " +
			"one it corrects. Its `Link` always names where to ask next; an empty page means caught up. Changes " +
			"nothing.",
	}, s.recordChanges)
	huma.Register(api, huma.Operation{
		OperationID: "application-records-report", Method: http.MethodGet, Path: recordsPath + "/report.csv",
		Extensions: httpapi.Permission("applicationrecords.application_record:export",
			httpapi.NotTool("a file to download, for a person to keep")),
		Tags: tags, Security: read, Summary: "Report a jurisdiction's application records",
		Description: "Reads the workspace's application records under one jurisdiction (`jurisdiction`, its code) " +
			"applied from `from` until `until` (instants, half-open), the latest of each chain of corrections " +
			"alone, and answers them as CSV (text/csv), one row each by when they were applied, after a header row. " +
			"Its columns, always in this order: " + strings.Join(reportColumns, ", ") + ". Times are UTC (RFC " +
			"3339) but `applied_local`, the local time in `zone`; a value absent is empty; `address` is on one " +
			"line. A text a person wrote that starts as a spreadsheet formula would (=, +, -, @) is written after " +
			"an apostrophe. Up to 50000 rows: a window with more is 422. Changes nothing.",
		Responses: map[string]*huma.Response{"200": {
			Description: "The records, as CSV with a header row.",
			Content: map[string]*huma.MediaType{"text/csv": {
				Schema:  &huma.Schema{Type: huma.TypeString},
				Example: strings.Join(reportColumns, ",") + "\r\n",
			}},
		}},
	}, s.report)
	huma.Register(api, huma.Operation{
		OperationID: "get-application-record", Method: http.MethodGet, Path: recordsPath + "/{applicationRecordId}",
		Extensions: httpapi.Permission("applicationrecords.application_record:read", httpapi.Tool()),
		Tags:       tags, Security: read, Summary: "Get an application record",
		Description: "Reads one of the workspace's application records, as it was recorded, with the newest record " +
			"correcting it, if one does (`corrected_by_id`). Another workspace's is 404. Changes nothing.",
	}, s.getRecord)
}

// RecordInput names an application record in a workspace: the input of its operations.
type RecordInput struct {
	httpapi.InWorkspace
	RecordID typeid.ApplicationRecordID `path:"applicationRecordId" doc:"The application record's ID."`
}

type recordOutput struct {
	// Status is 201 for a create, and 200 for a create's replay or a read.
	Status   int
	Location string `header:"Location" doc:"The application record's path."`
	ETag     string `header:"ETag" doc:"The record's version, quoted: always \"1\", since it never changes."`
	Body     Record
}

var errNoRecord = huma.Error404NotFound("There's no such application record.")

func recordPath(tenant, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/application-records/" +
		typeid.ApplicationRecordID(id).String()
}

// CreateRecord is an application record as a client sends it.
type CreateRecord struct {
	ID           *typeid.ApplicationRecordID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), so a replayed queue records it once." example:"apprecord_01kc54x3swfmn9p7jcbnq7z2mv"`
	CorrectsID   *typeid.ApplicationRecordID `json:"corrects_id,omitempty" required:"false" doc:"The workspace's record this one corrects, if it's a correction." example:"apprecord_01kc54x3swfmn9p7jcbnq7z2mv"`
	Jurisdiction string                      `json:"jurisdiction" minLength:"1" maxLength:"20" doc:"The code of the workspace's jurisdiction it's kept under: its required fields are checked." example:"US-DE"`
	Product      Product                     `json:"product"`
	Amount       Quantity                    `json:"amount" doc:"How much of the product was applied."`
	Rate         *Quantity                   `json:"rate,omitempty" required:"false" doc:"The rate it was applied at."`
	Area         *Quantity                   `json:"area,omitempty" required:"false" doc:"The area treated."`
	Target       string                      `json:"target,omitempty" required:"false" maxLength:"500" doc:"What it was applied against: the pest or condition." example:"As named on the label"`
	Method       string                      `json:"method,omitempty" required:"false" maxLength:"200" doc:"How it was applied." example:"Spray"`
	Weather      *Weather                    `json:"weather,omitempty" required:"false" doc:"The weather as it was applied."`
	AppliedAt    time.Time                   `json:"applied_at" doc:"When it was applied: an instant, with its offset." example:"2027-01-12T09:30:00-05:00"`
	Zone         string                      `json:"zone" minLength:"1" maxLength:"64" doc:"The IANA zone it was applied in." example:"America/New_York"`
	Applicator   Applicator                  `json:"applicator"`
	Customer     *Customer                   `json:"customer,omitempty" required:"false" doc:"Who it was applied for."`
	Place        *Place                      `json:"place,omitempty" required:"false" doc:"Where it was applied."`
	Location     string                      `json:"location,omitempty" required:"false" maxLength:"500" doc:"Where at the place it was applied, precisely enough to return to the spot." example:"Back perimeter, along the fence"`
	VisitID      *typeid.VisitID             `json:"visit_id,omitempty" required:"false" doc:"The visit it was applied at, by reference." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	JobID        *typeid.JobID               `json:"job_id,omitempty" required:"false" doc:"The job it was applied at, by reference: beside visit_id or instead of it." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	Notes        string                      `json:"notes,omitempty" required:"false" maxLength:"5000" doc:"Anything else to keep." example:"Kept clear of the water feature."`
	Recorded     Recorded                    `json:"recorded" doc:"When and where the device recorded it."`
}

type createRecordInput struct {
	httpapi.InWorkspace
	Body CreateRecord
}

func trimmed(s string) string { return strings.TrimSpace(s) }

// recordParams checks a create's body and makes it a row, with the fields it has, by their names in the API.
func recordParams(b CreateRecord) (store.InsertRecordParams, map[string]bool, error) {
	var raw *uuid.UUID
	if b.ID != nil {
		raw = new(b.ID.UUID())
	}
	id, err := clientID(raw, "body.id")
	if err != nil {
		return store.InsertRecordParams{}, nil, err
	}
	if _, err := time.LoadLocation(b.Zone); err != nil || b.Zone == "Local" || b.Zone == "" {
		return store.InsertRecordParams{}, nil, invalid("body.zone", "is an IANA zone, such as America/New_York")
	}
	p := store.InsertRecordParams{
		ID: id, Jurisdiction: strings.ToUpper(trimmed(b.Jurisdiction)),
		ProductName: trimmed(b.Product.Name), ProductRegistrationNumber: trimmed(b.Product.RegistrationNumber),
		ProductActiveIngredient: trimmed(b.Product.ActiveIngredient),
		AmountValue:             b.Amount.Value, AmountUnit: trimmed(b.Amount.Unit),
		Target: trimmed(b.Target), Method: trimmed(b.Method),
		AppliedAt: b.AppliedAt.UTC(), Zone: b.Zone,
		ApplicatorName: trimmed(b.Applicator.Name), ApplicatorLicense: trimmed(b.Applicator.LicenseNumber),
		Notes: strings.TrimSpace(b.Notes), Location: trimmed(b.Location), RecordedAt: b.Recorded.At.UTC(),
		RecordedAccuracyMeters: b.Recorded.Accuracy,
	}
	for loc, v := range map[string]string{"body.product.name": p.ProductName, "body.amount.unit": p.AmountUnit,
		"body.applicator.name": p.ApplicatorName} {
		if v == "" {
			return p, nil, invalid(loc, "is required")
		}
	}
	if b.CorrectsID != nil {
		p.CorrectsID = new(b.CorrectsID.UUID())
		if *p.CorrectsID == id {
			return p, nil, invalid("body.corrects_id", "names another record: a record can't correct itself")
		}
	}
	if b.Product.ItemID != nil {
		p.ProductItemID = new(b.Product.ItemID.UUID())
	}
	if b.Rate != nil {
		p.RateValue, p.RateUnit = &b.Rate.Value, new(trimmed(b.Rate.Unit))
	}
	if b.Area != nil {
		p.AreaValue, p.AreaUnit = &b.Area.Value, new(trimmed(b.Area.Unit))
	}
	if w := b.Weather; w != nil {
		if w.Temperature != nil {
			p.TemperatureValue, p.TemperatureUnit = &w.Temperature.Value, &w.Temperature.Unit
		}
		if w.WindSpeed != nil {
			p.WindSpeedValue, p.WindSpeedUnit = &w.WindSpeed.Value, &w.WindSpeed.Unit
		}
		p.WindDirection, p.WeatherConditions = strings.ToUpper(trimmed(w.WindDirection)), trimmed(w.Conditions)
	}
	if b.Applicator.UserID != nil {
		p.ApplicatorID = new(b.Applicator.UserID.UUID())
	}
	if c := b.Customer; c != nil {
		if c.ID != nil {
			p.CustomerID = new(c.ID.UUID())
		}
		p.CustomerName = trimmed(c.Name)
	}
	if pl := b.Place; pl != nil {
		if pl.ID != nil {
			p.PlaceID = new(pl.ID.UUID())
		}
		if a := pl.Address; a != nil {
			a.Country = strings.ToUpper(trimmed(a.Country))
			for i := range a.Lines {
				a.Lines[i] = strings.Join(strings.Fields(a.Lines[i]), " ")
			}
			if len(a.Lines) == 0 || a.Lines[0] == "" {
				return p, nil, invalid("body.place.address.lines", "has the street line first")
			}
			p.Address, _ = json.Marshal(a)
		}
		if pl.Point != nil {
			p.Longitude, p.Latitude = &pl.Point.Longitude, &pl.Point.Latitude
		}
	}
	if b.VisitID != nil {
		p.VisitID = new(b.VisitID.UUID())
	}
	if b.JobID != nil {
		p.JobID = new(b.JobID.UUID())
	}
	if b.Recorded.Point != nil {
		p.RecordedLongitude, p.RecordedLatitude = &b.Recorded.Point.Longitude, &b.Recorded.Point.Latitude
	}
	has := map[string]bool{
		"product.item_id": p.ProductItemID != nil, "product.registration_number": p.ProductRegistrationNumber != "",
		"product.active_ingredient": p.ProductActiveIngredient != "",
		"rate":                      p.RateValue != nil, "area": p.AreaValue != nil,
		"target": p.Target != "", "method": p.Method != "",
		"weather.temperature": p.TemperatureValue != nil, "weather.wind_speed": p.WindSpeedValue != nil,
		"weather.wind_direction": p.WindDirection != "", "weather.conditions": p.WeatherConditions != "",
		"applicator.user_id": p.ApplicatorID != nil, "applicator.license_number": p.ApplicatorLicense != "",
		"customer.id": p.CustomerID != nil, "customer.name": p.CustomerName != "",
		"place.id": p.PlaceID != nil, "place.address": p.Address != nil, "place.point": p.Longitude != nil,
		"location": p.Location != "", "visit_id": p.VisitID != nil, "job_id": p.JobID != nil, "notes": p.Notes != "",
	}
	return p, has, nil
}

// missing is 422 naming each field the jurisdiction requires that the record doesn't have.
func missing(j store.ApplicationrecordsJurisdiction, has map[string]bool) error {
	var details []error
	for _, f := range j.RequiredFields {
		if !has[f] {
			details = append(details, &huma.ErrorDetail{Location: "body." + f, Message: "is required in " + j.Code})
		}
	}
	if len(details) == 0 {
		return nil
	}
	return huma.Error422UnprocessableEntity("The record is missing what "+j.Name+" ("+j.Code+") requires.",
		details...)
}

func (s *Service) createRecord(ctx context.Context, in *createRecordInput) (*recordOutput, error) {
	// The create's fingerprint, before anything in it is cleaned: the same body again is the same create.
	digest, err := httpapi.CreateDigest(in.Body)
	if err != nil {
		return nil, err
	}
	params, has, err := recordParams(in.Body)
	if err != nil {
		return nil, err
	}
	params.CreatedBy, params.CreateDigest = actor(ctx), digest
	var row store.GetRecordRow
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		// The client's ID again: what it recorded, as it was, whatever has happened since.
		prior, err := q.GetRecord(ctx, params.ID)
		if err == nil {
			if !bytes.Equal(prior.ApplicationrecordsRecord.CreateDigest, digest) {
				return httpapi.IDTaken()
			}
			row, status = prior, http.StatusOK
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		j, err := q.JurisdictionByCode(ctx, params.Jurisdiction)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.jurisdiction", "names none of the workspace's jurisdictions: add "+
				params.Jurisdiction+" first")
		}
		if err != nil {
			return err
		}
		if err := missing(j, has); err != nil {
			return err
		}
		if params.CorrectsID != nil {
			ok, err := q.RecordExists(ctx, *params.CorrectsID)
			if err != nil {
				return err
			}
			if !ok {
				return invalid("body.corrects_id", "names none of the workspace's application records")
			}
		}
		n, err := q.InsertRecord(ctx, params)
		if err != nil {
			return err
		}
		if n == 0 {
			// Another create of this ID in the workspace committed first.
			return httpapi.IDTaken()
		}
		row, err = q.GetRecord(ctx, params.ID)
		if err != nil {
			return err
		}
		return s.recordMade(ctx, tx, row.ApplicationrecordsRecord)
	})
	if err != nil {
		return nil, err
	}
	tenant, _ := tenancy.FromContext(ctx)
	return &recordOutput{Status: status, Location: recordPath(tenant, row.ApplicationrecordsRecord.ID), ETag: etag(1),
		Body: toRecord(row.ApplicationrecordsRecord, row.CorrectedBy)}, nil
}

type listRecordsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Jurisdiction     string    `query:"jurisdiction" maxLength:"20" doc:"Only those kept under the jurisdiction with this code." example:"US-DE"`
	VisitID          string    `query:"visit_id" doc:"Only those applied at this visit." example:"visit_01kc54x3swfmn9p7jcbnq7z2mv"`
	JobID            string    `query:"job_id" doc:"Only those applied at this job." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	ApplicatorID     string    `query:"applicator_id" doc:"Only those this member applied." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
	ProductItemID    string    `query:"product_item_id" doc:"Only those of this catalog item." example:"item_01kc54x3swfmn9p7jcbnq7z2mv"`
	AppliedFrom      time.Time `query:"applied_from" doc:"Only those applied at or after this instant." example:"2027-01-01T00:00:00Z"`
	AppliedUntil     time.Time `query:"applied_until" doc:"Only those applied before this instant." example:"2027-02-01T00:00:00Z"`
	IncludeCorrected bool      `query:"include_corrected" doc:"Corrected records too, each naming its newest correction: the latest of each chain alone unless it says." example:"true"`
}

// filterID is a list's filter by a TypeID of T, or none when it's empty: one of another type is 422.
func filterID[T interface{ UUID() uuid.UUID }](raw, location, what string, parse func(string) (T, error)) (
	*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := parse(raw)
	if err != nil {
		return nil, invalid(location, "is "+what+"'s ID")
	}
	return new(id.UUID()), nil
}

type listRecordsOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Record `nullable:"false"`
}

func (s *Service) listRecords(ctx context.Context, in *listRecordsInput) (*listRecordsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListRecordsParams{IncludeCorrected: in.IncludeCorrected, RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	if j := strings.ToUpper(trimmed(in.Jurisdiction)); j != "" {
		params.Jurisdiction = &j
	}
	if params.VisitID, err = filterID(in.VisitID, "query.visit_id", "a visit", typeid.Parse[typeid.VisitID]); err != nil {
		return nil, err
	}
	if params.JobID, err = filterID(in.JobID, "query.job_id", "a job", typeid.Parse[typeid.JobID]); err != nil {
		return nil, err
	}
	if params.ApplicatorID, err = filterID(in.ApplicatorID, "query.applicator_id", "a member",
		typeid.Parse[typeid.UserID]); err != nil {
		return nil, err
	}
	if params.ProductItemID, err = filterID(in.ProductItemID, "query.product_item_id", "a catalog item",
		typeid.Parse[typeid.ItemID]); err != nil {
		return nil, err
	}
	if !in.AppliedFrom.IsZero() {
		params.AppliedFrom = new(in.AppliedFrom.UTC())
	}
	if !in.AppliedUntil.IsZero() {
		params.AppliedUntil = new(in.AppliedUntil.UTC())
	}
	var rows []store.ListRecordsRow
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListRecords(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.ListRecordsRow) any {
		return r.ApplicationrecordsRecord.ID
	})
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRecord(r.ApplicationrecordsRecord, r.CorrectedBy))
	}
	return &listRecordsOutput{Link: link, Body: out}, nil
}

type recordChangesOutput struct {
	Link string   `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Record `nullable:"false"`
}

func (s *Service) recordChanges(ctx context.Context, in *ChangesInput) (*recordChangesOutput, error) {
	from, err := in.from(ctx)
	if err != nil {
		return nil, err
	}
	var rows []store.ApplicationrecordsRecord
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.RecordChanges(ctx, store.RecordChangesParams{Xact: xactOf(from), ID: from.ID,
			RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := feed(ctx, in.Page, rows,
		func(r store.ApplicationrecordsRecord) httpapi.FeedKey { return keyOf(r.ChangedXact, r.ID) },
		func(r store.ApplicationrecordsRecord) Record { return toRecord(r, uuid.Nil()) })
	if err != nil {
		return nil, err
	}
	return &recordChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getRecord(ctx context.Context, in *RecordInput) (*recordOutput, error) {
	var row store.GetRecordRow
	err := s.run(ctx, func(q *store.Queries) (err error) {
		row, err = q.GetRecord(ctx, in.RecordID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoRecord
	}
	if err != nil {
		return nil, err
	}
	tenant, _ := tenancy.FromContext(ctx)
	return &recordOutput{Status: http.StatusOK, Location: recordPath(tenant, row.ApplicationrecordsRecord.ID),
		ETag: etag(1), Body: toRecord(row.ApplicationrecordsRecord, row.CorrectedBy)}, nil
}
