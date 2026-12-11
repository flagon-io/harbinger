package applicationrecords

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/applicationrecords/internal/store"
)

// reportColumns are the report's columns, in their fixed order: a column is added only at the end, and never moved or
// renamed, so whatever reads a report keeps reading the next.
var reportColumns = []string{
	"id", "corrects_id", "jurisdiction", "applied_at", "applied_local", "zone",
	"applicator_name", "applicator_license_number", "customer_name", "address", "longitude", "latitude",
	"product_name", "product_registration_number", "product_active_ingredient",
	"amount", "amount_unit", "rate", "rate_unit", "area", "area_unit", "target", "method",
	"temperature", "temperature_unit", "wind_speed", "wind_speed_unit", "wind_direction", "weather_conditions",
	"notes", "visit_id", "recorded_at", "received_at", "location", "job_id",
}

// maxReportRows is the most rows a report answers: a window with more is 422.
const maxReportRows = 50000

// reportBatch is how many rows the report reads at a time.
const reportBatch = 1000

type reportInput struct {
	httpapi.InWorkspace
	Jurisdiction string    `query:"jurisdiction" required:"true" minLength:"1" maxLength:"20" doc:"The code of the jurisdiction whose records to report." example:"US-DE"`
	From         time.Time `query:"from" required:"true" doc:"The window's start: records applied at or after it." example:"2027-01-01T00:00:00Z"`
	Until        time.Time `query:"until" required:"true" doc:"The window's end: records applied before it." example:"2027-04-01T00:00:00Z"`
}

type reportOutput struct {
	ContentType        string `header:"Content-Type" doc:"text/csv, as UTF-8."`
	ContentDisposition string `header:"Content-Disposition" doc:"The report as a file to save, named for its jurisdiction and window."`
	Body               []byte
}

func (s *Service) report(ctx context.Context, in *reportInput) (*reportOutput, error) {
	code := strings.ToUpper(trimmed(in.Jurisdiction))
	if !in.Until.After(in.From) {
		return nil, invalid("query.until", "is after from")
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true // RFC 4180's line ends
	if err := w.Write(reportColumns); err != nil {
		return nil, err
	}
	params := store.ReportRecordsParams{Jurisdiction: code, FromAt: in.From, UntilAt: in.Until, RowLimit: reportBatch}
	// One transaction, so the report is one moment's records, read a batch at a time.
	err := s.run(ctx, func(q *store.Queries) error {
		rows := 0
		for {
			page, err := q.ReportRecords(ctx, params)
			if err != nil {
				return err
			}
			for _, r := range page {
				rows++
				if rows > maxReportRows {
					return invalid("query.until", "makes a window of more than "+strconv.Itoa(maxReportRows)+
						" records: report a shorter one")
				}
				if err := w.Write(reportRow(r)); err != nil {
					return err
				}
			}
			if len(page) < reportBatch {
				return nil
			}
			last := page[len(page)-1]
			params.AfterAt, params.AfterID = &last.AppliedAt, &last.ID
		}
	})
	if err != nil {
		return nil, err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	name := "application-records-" + code + "-" + in.From.UTC().Format("20060102") + "-" +
		in.Until.UTC().Format("20060102") + ".csv"
	return &reportOutput{ContentType: "text/csv; charset=utf-8",
		ContentDisposition: `attachment; filename="` + name + `"`, Body: buf.Bytes()}, nil
}

// reportRow is a record as the report's row, in reportColumns' order.
func reportRow(r store.ApplicationrecordsRecord) []string {
	opt := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	float := func(f *float64) string {
		if f == nil {
			return ""
		}
		return strconv.FormatFloat(*f, 'f', -1, 64)
	}
	id := func(u *uuid.UUID, f func(uuid.UUID) string) string {
		if u == nil {
			return ""
		}
		return f(*u)
	}
	local := r.AppliedAt
	if loc, err := time.LoadLocation(r.Zone); err == nil {
		local = r.AppliedAt.In(loc)
	}
	address := ""
	if r.Address != nil {
		var a Address
		if json.Unmarshal(r.Address, &a) == nil {
			address = a.OneLine()
		}
	}
	return []string{
		typeid.ApplicationRecordID(r.ID).String(),
		id(r.CorrectsID, func(u uuid.UUID) string { return typeid.ApplicationRecordID(u).String() }),
		r.Jurisdiction, r.AppliedAt.UTC().Format(time.RFC3339), local.Format("2006-01-02T15:04:05"), r.Zone,
		text(r.ApplicatorName), text(r.ApplicatorLicense), text(r.CustomerName), text(address),
		float(r.Longitude), float(r.Latitude),
		text(r.ProductName), text(r.ProductRegistrationNumber), text(r.ProductActiveIngredient),
		r.AmountValue, text(r.AmountUnit), opt(r.RateValue), text(opt(r.RateUnit)), opt(r.AreaValue),
		text(opt(r.AreaUnit)), text(r.Target), text(r.Method),
		opt(r.TemperatureValue), opt(r.TemperatureUnit), opt(r.WindSpeedValue), opt(r.WindSpeedUnit),
		text(r.WindDirection), text(r.WeatherConditions), text(r.Notes),
		id(r.VisitID, func(u uuid.UUID) string { return typeid.VisitID(u).String() }),
		r.RecordedAt.UTC().Format(time.RFC3339), r.ReceivedAt.UTC().Format(time.RFC3339),
		text(r.Location), id(r.JobID, func(u uuid.UUID) string { return typeid.JobID(u).String() }),
	}
}

// text is a value a person wrote, made safe to open in a spreadsheet: one that starts as a formula would is written
// after an apostrophe, so it's read as text and never run.
func text(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
