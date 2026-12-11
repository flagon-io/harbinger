package applicationrecords_test

import (
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/applicationrecords"
)

type api struct {
	t    *testing.T
	pool *pgxpool.Pool
	mux  *http.ServeMux
}

func newAPI(t *testing.T) *api {
	t.Helper()
	pool := databasetest.Open(t, events.Migrations(applicationrecords.Name), migrate.Source{Schema: applicationrecords.Name,
		FS: applicationrecords.New(nil).Migrations()})
	mux := http.NewServeMux()
	applicationrecords.New(pool).Register(httpapi.New(mux, "", config.Sites{}))
	return &api{t: t, pool: pool, mux: mux}
}

func (a *api) do(tenant uuid.UUID, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	path = "/workspaces/" + typeid.WorkspaceID(tenant).String() + path
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	req = req.WithContext(tenancy.WithTenant(req.Context(), tenant))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

// jurisdiction adds a jurisdiction with code to tenant, requiring fields.
func (a *api) jurisdiction(tenant uuid.UUID, code string, fields ...string) applicationrecords.Jurisdiction {
	a.t.Helper()
	req, _ := json.Marshal(fields)
	if fields == nil {
		req = []byte("[]")
	}
	rec := a.do(tenant, http.MethodPost, "/jurisdictions", `{"code":"`+code+`","name":"Region `+code+
		`","required_fields":`+string(req)+`,"retention_years":3}`)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /jurisdictions: %d %s", rec.Code, rec.Body)
	}
	return decode[applicationrecords.Jurisdiction](a.t, rec)
}

// record is a whole record's body, applied at, under code, with the extra fields given.
func record(id, code, at, extra string) string {
	idPart := ""
	if id != "" {
		idPart = `"id":"` + id + `",`
	}
	if extra != "" {
		extra = "," + extra
	}
	return `{` + idPart + `"jurisdiction":"` + code + `",
		"product":{"name":"Sample Concentrate 7.9","registration_number":"12345-678","active_ingredient":"Ingredient A 7.9%"},
		"amount":{"value":"1.50","unit":"fl oz"},"rate":{"value":"0.75","unit":"fl oz/gal"},
		"area":{"value":"2400","unit":"sq ft"},"target":"As named on the label","method":"Spray",
		"weather":{"temperature":{"value":"-2.5","unit":"C"},"wind_speed":{"value":"5","unit":"mph"},"wind_direction":"nw","conditions":"Clear"},
		"applied_at":"` + at + `","zone":"America/New_York",
		"applicator":{"name":"Sam Ortega","license_number":"DE-48213"},
		"customer":{"name":"=Sample Customer"},
		"place":{"address":{"country":"US","lines":["1418  Larkspur Lane"],"locality":"Newark","region":"DE","postal_code":"19711"},
			"point":{"longitude":-75.75,"latitude":39.68}},
		"recorded":{"at":"2027-01-12T14:31:00Z","point":{"longitude":-75.7501,"latitude":39.6801},"accuracy_meters":8}` +
		extra + `}`
}

func newID() string { return typeid.ApplicationRecordID(uuid.NewV7()).String() }

func (a *api) create(tenant uuid.UUID, body string) applicationrecords.Record {
	a.t.Helper()
	rec := a.do(tenant, http.MethodPost, "/application-records", body)
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("POST /application-records: %d %s", rec.Code, rec.Body)
	}
	return decode[applicationrecords.Record](a.t, rec)
}

// A record made with the client's ID is made once: the same body again answers it unchanged (200), another body is
// 409, and another workspace never sees it, and may make its own with the same ID.
func TestCreateAndReplay(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.jurisdiction(owner, "US-DE")
	a.jurisdiction(other, "US-DE")
	id := newID()
	body := record(id, "us-de", "2027-01-12T09:30:00-05:00", "")
	made := a.create(owner, body)
	if made.ID.String() != id || made.Jurisdiction != "US-DE" || made.Version != 1 || made.CorrectsID != nil ||
		made.AppliedAt.Format("2006-01-02T15:04:05Z07:00") != "2027-01-12T14:30:00Z" ||
		made.Amount.Value != "1.50" || made.Weather.Temperature.Value != "-2.5" || made.Weather.WindDirection != "NW" ||
		made.Place.Address.Country != "US" || made.Place.Address.Lines[0] != "1418 Larkspur Lane" ||
		made.Recorded.Point == nil || *made.Recorded.Accuracy != 8 || made.ReceivedAt.IsZero() {
		t.Errorf("made %+v", made)
	}
	rec := a.do(owner, http.MethodPost, "/application-records", body)
	if again := decode[applicationrecords.Record](t, rec); rec.Code != http.StatusOK || again.ID != made.ID ||
		!again.ReceivedAt.Equal(made.ReceivedAt) || rec.Header().Get("ETag") != `"1"` {
		t.Errorf("the same record again: %d %s", rec.Code, rec.Body)
	}
	changed := strings.Replace(body, `"1.50"`, `"1.75"`, 1)
	if rec := a.do(owner, http.MethodPost, "/application-records", changed); rec.Code != http.StatusConflict {
		t.Errorf("another record with its ID: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(other, http.MethodGet, "/application-records/"+id, ""); rec.Code != http.StatusNotFound {
		t.Errorf("another workspace's record: %d", rec.Code)
	}
	// An ID is the workspace's alone: another workspace making one with it makes its own, never a conflict.
	if rec := a.do(other, http.MethodPost, "/application-records", changed); rec.Code != http.StatusCreated {
		t.Errorf("the same ID in another workspace: %d %s", rec.Code, rec.Body)
	}
	if got := decode[applicationrecords.Record](t, a.do(other, http.MethodGet, "/application-records/"+id, "")); got.Amount.Value != "1.75" {
		t.Errorf("another workspace's own record %+v", got)
	}
	rec = a.do(owner, http.MethodGet, "/application-records/"+id, "")
	if got := decode[applicationrecords.Record](t, rec); rec.Code != http.StatusOK || got.Amount.Value != "1.50" {
		t.Errorf("its own record: %d %s", rec.Code, rec.Body)
	}
	v4 := typeid.ApplicationRecordID(uuid.NewV4()).String()
	if rec := a.do(owner, http.MethodPost, "/application-records", record(v4, "US-DE", "2027-01-12T09:30:00-05:00", "")); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a client ID that isn't a UUIDv7's: %d", rec.Code)
	}
}

// A record is never changed or deleted, by the API (no such operation) or at the database, whoever asks.
func TestAppendOnly(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.jurisdiction(owner, "US-DE")
	made := a.create(owner, record("", "US-DE", "2027-01-12T09:30:00-05:00", ""))
	path := "/application-records/" + made.ID.String()
	for _, method := range []string{http.MethodPatch, http.MethodPut, http.MethodDelete} {
		if rec := a.do(owner, method, path, `{"notes":"x"}`); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, rec.Code)
		}
	}
	ctx := context.Background()
	for _, stmt := range []string{"UPDATE applicationrecords.records SET notes = 'changed'",
		"DELETE FROM applicationrecords.records"} {
		err := database.InTenant(ctx, a.pool, owner, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "appended to, never changed") {
			t.Errorf("%s: %v", stmt, err)
		}
	}
	owners, err := pgx.Connect(ctx, databasetest.OwnerURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owners.Close(ctx) }()
	if _, err := owners.Exec(ctx, "SET app.tenant_id = '"+owner.String()+"'"); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{"UPDATE applicationrecords.records SET notes = 'changed' WHERE id = $1",
		"DELETE FROM applicationrecords.records WHERE id = $1"} {
		if _, err := owners.Exec(ctx, stmt, made.ID.UUID()); err == nil ||
			!strings.Contains(err.Error(), "appended to, never changed") {
			t.Errorf("as the owner, %s: %v", stmt, err)
		}
	}
	// Another workspace sees nothing to change.
	err = database.InTenant(ctx, a.pool, other, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM applicationrecords.records")
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("another workspace deleted %d", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		t.Errorf("another workspace's delete: %v", err)
	}
	if got := decode[applicationrecords.Record](t, a.do(owner, http.MethodGet, path, "")); got.Notes != "" {
		t.Errorf("changed: %+v", got)
	}
}

// A correction is a new record naming the one it corrects: lists and reports show the latest of each chain, and a
// corrected record names its newest correction. A record of another workspace's can't be corrected.
func TestCorrectionChain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.jurisdiction(owner, "US-DE")
	a.jurisdiction(other, "US-DE")
	at := "2027-01-12T09:30:00-05:00"
	first := a.create(owner, record("", "US-DE", at, ""))
	second := a.create(owner, record("", "US-DE", at, `"corrects_id":"`+first.ID.String()+`","notes":"Amount corrected."`))
	third := a.create(owner, record("", "US-DE", at, `"corrects_id":"`+second.ID.String()+`","notes":"Rate corrected."`))
	if third.CorrectsID == nil || *third.CorrectsID != second.ID || third.CorrectedByID != nil {
		t.Errorf("third %+v", third)
	}
	latest := decode[[]applicationrecords.Record](t, a.do(owner, http.MethodGet, "/application-records", ""))
	if len(latest) != 1 || latest[0].ID != third.ID {
		t.Fatalf("latest %+v", latest)
	}
	all := decode[[]applicationrecords.Record](t, a.do(owner, http.MethodGet, "/application-records?include_corrected=true", ""))
	if len(all) != 3 || all[0].ID != third.ID || all[1].CorrectedByID == nil || *all[1].CorrectedByID != third.ID ||
		all[2].CorrectedByID == nil || *all[2].CorrectedByID != second.ID {
		t.Fatalf("all %+v", all)
	}
	got := decode[applicationrecords.Record](t, a.do(owner, http.MethodGet, "/application-records/"+first.ID.String(), ""))
	if got.CorrectedByID == nil || *got.CorrectedByID != second.ID {
		t.Errorf("first %+v", got)
	}
	rec := a.do(other, http.MethodPost, "/application-records", record("", "US-DE", at, `"corrects_id":"`+first.ID.String()+`"`))
	if errs := decode[httpapi.Error](t, rec); rec.Code != http.StatusUnprocessableEntity || len(errs.Errors["corrects_id"]) != 1 {
		t.Errorf("correcting another workspace's: %d %s", rec.Code, rec.Body)
	}
	if list := decode[[]applicationrecords.Record](t, a.do(other, http.MethodGet, "/application-records?include_corrected=true", "")); len(list) != 0 {
		t.Errorf("another workspace's list %+v", list)
	}
}

// A jurisdiction's required fields are checked as a record is made: 422 names each one missing. Another workspace's
// jurisdiction of the same code has rules of its own.
func TestRequiredFields(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.jurisdiction(owner, "US-DE", "weather.wind_speed", "product.registration_number", "visit_id")
	a.jurisdiction(other, "US-DE")
	bare := `{"jurisdiction":"US-DE","product":{"name":"Sample Concentrate"},"amount":{"value":"2","unit":"oz"},
		"applied_at":"2027-01-12T14:30:00Z","zone":"America/New_York","applicator":{"name":"Sam Ortega"},
		"recorded":{"at":"2027-01-12T14:31:00Z"}}`
	rec := a.do(owner, http.MethodPost, "/application-records", bare)
	errs := decode[httpapi.Error](t, rec)
	var fields []string
	for f := range errs.Errors {
		fields = append(fields, f)
	}
	slices.Sort(fields)
	if rec.Code != http.StatusUnprocessableEntity ||
		strings.Join(fields, ",") != "product.registration_number,visit_id,weather.wind_speed" {
		t.Errorf("missing fields: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(other, http.MethodPost, "/application-records", bare); rec.Code != http.StatusCreated {
		t.Errorf("another workspace's US-DE requires nothing: %d %s", rec.Code, rec.Body)
	}
	visit := typeid.VisitID(uuid.NewV7()).String()
	if rec := a.do(owner, http.MethodPost, "/application-records", record("", "US-DE", "2027-01-12T14:30:00Z",
		`"visit_id":"`+visit+`"`)); rec.Code != http.StatusCreated {
		t.Errorf("everything it requires: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(owner, http.MethodPost, "/application-records", strings.Replace(bare, "US-DE", "US-MD", 1))
	if errs := decode[httpapi.Error](t, rec); rec.Code != http.StatusUnprocessableEntity || len(errs.Errors["jurisdiction"]) != 1 {
		t.Errorf("a jurisdiction the workspace hasn't: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(owner, http.MethodPost, "/jurisdictions", `{"code":"US-MD","name":"Maryland","required_fields":["weather.humidity"],"retention_years":2}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a field a jurisdiction can't require: %d %s", rec.Code, rec.Body)
	}
}

// The report is a jurisdiction's records in a window, the latest of each chain alone, by when they were applied, as
// CSV under a fixed header; another workspace's records are never in it.
func TestReport(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.jurisdiction(owner, "US-DE")
	a.jurisdiction(owner, "US-MD")
	a.jurisdiction(other, "US-DE")
	later := a.create(owner, record("", "US-DE", "2027-02-01T10:00:00-05:00", ""))
	wrong := a.create(owner, record("", "US-DE", "2027-01-15T10:00:00-05:00", ""))
	fixed := a.create(owner, record("", "US-DE", "2027-01-15T10:00:00-05:00", `"corrects_id":"`+wrong.ID.String()+`","notes":"+Amount fixed"`))
	a.create(owner, record("", "US-DE", "2027-04-01T00:00:00Z", ""))      // after the window
	a.create(owner, record("", "US-MD", "2027-01-20T10:00:00-05:00", "")) // another jurisdiction
	a.create(other, record("", "US-DE", "2027-01-20T10:00:00-05:00", "")) // another workspace

	path := "/application-records/report.csv?jurisdiction=us-de&from=2027-01-01T00:00:00Z&until=2027-04-01T00:00:00Z"
	rec := a.do(owner, http.MethodGet, path, "", "Accept", "text/csv")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "application-records-US-DE-20270101-20270401.csv") {
		t.Fatalf("report: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	rows, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	header := "id,corrects_id,jurisdiction,applied_at,applied_local,zone,applicator_name,applicator_license_number," +
		"customer_name,address,longitude,latitude,product_name,product_registration_number,product_active_ingredient," +
		"amount,amount_unit,rate,rate_unit,area,area_unit,target,method,temperature,temperature_unit,wind_speed," +
		"wind_speed_unit,wind_direction,weather_conditions,notes,visit_id,recorded_at,received_at,location,job_id"
	if len(rows) != 3 || strings.Join(rows[0], ",") != header {
		t.Fatalf("report rows %q", rows)
	}
	col := func(row []string, name string) string { return row[slices.Index(rows[0], name)] }
	if col(rows[1], "id") != fixed.ID.String() || col(rows[1], "corrects_id") != wrong.ID.String() ||
		col(rows[2], "id") != later.ID.String() {
		t.Errorf("report's records %q", rows[1:])
	}
	if col(rows[1], "applied_at") != "2027-01-15T15:00:00Z" || col(rows[1], "applied_local") != "2027-01-15T10:00:00" ||
		col(rows[1], "address") != "1418 Larkspur Lane, Newark, DE 19711" || col(rows[1], "amount") != "1.50" ||
		col(rows[1], "temperature") != "-2.5" || col(rows[1], "customer_name") != "'=Sample Customer" ||
		col(rows[1], "notes") != "'+Amount fixed" || col(rows[1], "longitude") != "-75.75" {
		t.Errorf("report's row %q", rows[1])
	}
	if rec := a.do(owner, http.MethodGet, path, "", "Accept", "image/png"); rec.Code != http.StatusNotAcceptable {
		t.Errorf("Accept: image/png: %d", rec.Code)
	}
	if rec := a.do(owner, http.MethodGet, "/application-records/report.csv?jurisdiction=US-DE&from=2027-04-01T00:00:00Z&until=2027-01-01T00:00:00Z", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a window that ends before it starts: %d", rec.Code)
	}
	rec = a.do(other, http.MethodGet, path, "")
	rows, err = csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][0] == later.ID.String() {
		t.Errorf("another workspace's report: %d %q", rec.Code, rows)
	}
}

// A record may name the job it was applied at, beside a visit or instead of one, and where at the place it was
// applied; a jurisdiction may require either. The list narrows by job, applicator, product and when, and another
// workspace's records never show, nor does an ID of the wrong type pass.
func TestJobLocationAndFilters(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	a.jurisdiction(owner, "US-DE", "location", "job_id")
	a.jurisdiction(other, "US-DE")
	job := typeid.JobID(uuid.NewV7()).String()
	sam, ana := typeid.UserID(uuid.NewV7()).String(), typeid.UserID(uuid.NewV7()).String()
	item := typeid.ItemID(uuid.NewV7()).String()

	rec := a.do(owner, http.MethodPost, "/application-records", record("", "US-DE", "2027-01-12T14:30:00Z", ""))
	errs := decode[httpapi.Error](t, rec)
	if rec.Code != http.StatusUnprocessableEntity || len(errs.Errors["location"]) != 1 || len(errs.Errors["job_id"]) != 1 {
		t.Errorf("without the job and location it requires: %d %s", rec.Code, rec.Body)
	}
	// by is a record's body applied by the member user, of the catalog item if one is given.
	by := func(at, user, product, extra string) string {
		body := strings.Replace(record("", "US-DE", at, extra), `"license_number":"DE-48213"`,
			`"license_number":"DE-48213","user_id":"`+user+`"`, 1)
		if product != "" {
			body = strings.Replace(body, `"registration_number":"12345-678"`,
				`"registration_number":"12345-678","item_id":"`+product+`"`, 1)
		}
		return body
	}
	made := a.create(owner, by("2027-01-12T14:30:00Z", sam, item, `"job_id":"`+job+`","location":" Back perimeter "`))
	if made.JobID == nil || made.JobID.String() != job || made.Location != "Back perimeter" || made.VisitID != nil {
		t.Errorf("made %+v", made)
	}
	a.create(owner, by("2027-02-12T14:30:00Z", ana, "", `"job_id":"`+job+`","location":"Kitchen"`))
	a.create(other, by("2027-01-12T14:30:00Z", sam, "", `"job_id":"`+job+`"`))

	for query, want := range map[string]int{
		"job_id=" + job:                                           2,
		"applicator_id=" + sam:                                    1,
		"applicator_id=" + ana:                                    1,
		"product_item_id=" + item:                                 1,
		"applied_from=2027-02-01T00:00:00Z":                       1,
		"applied_until=2027-02-01T00:00:00Z&applicator_id=" + sam: 1,
		"applied_from=2027-01-13T00:00:00Z&applied_until=2027-02-01T00:00:00Z": 0,
	} {
		list := decode[[]applicationrecords.Record](t, a.do(owner, http.MethodGet, "/application-records?"+query, ""))
		if len(list) != want {
			t.Errorf("%s: %d records, want %d", query, len(list), want)
		}
	}
	if list := decode[[]applicationrecords.Record](t, a.do(other, http.MethodGet, "/application-records?job_id="+job,
		"")); len(list) != 1 || list[0].Applicator.Name != "Sam Ortega" || list[0].Location != "" {
		t.Errorf("another workspace's, by the same job ID: %+v", list)
	}
	for _, query := range []string{"job_id=" + sam, "applicator_id=" + job, "product_item_id=" + job, "visit_id=" + job} {
		if rec := a.do(owner, http.MethodGet, "/application-records?"+query, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", query, rec.Code)
		}
	}
	report := a.do(owner, http.MethodGet, "/application-records/report.csv?jurisdiction=US-DE"+
		"&from=2027-01-01T00:00:00Z&until=2027-02-01T00:00:00Z", "")
	rows, err := csv.NewReader(strings.NewReader(report.Body.String())).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][slices.Index(rows[0], "location")] != "Back perimeter" ||
		rows[1][slices.Index(rows[0], "job_id")] != job {
		t.Errorf("report %d %q", report.Code, rows)
	}
}

// follow asks for the page rec's Link names.
func (a *api) follow(tenant uuid.UUID, rec *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	a.t.Helper()
	link := rec.Header().Get("Link")
	target, _, ok := strings.Cut(strings.TrimPrefix(link, "<"), ">")
	prefix := "/workspaces/" + typeid.WorkspaceID(tenant).String()
	if !ok || !strings.HasPrefix(target, prefix) {
		a.t.Fatalf("Link %q: want the next page in the workspace", link)
	}
	return a.do(tenant, http.MethodGet, strings.TrimPrefix(target, prefix), "")
}

// eventually asks get again, 50ms apart for up to 5 seconds, until its page satisfies done, and answers the last
// response and its page. A feed holds back what's newer than the oldest transaction still running anywhere in the
// database, and other tests' transactions run beside this one's, so a row just written may take a moment to show.
func eventually[T any](t *testing.T, get func() *httptest.ResponseRecorder, done func([]T) bool) (*httptest.ResponseRecorder, []T) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		rec := get()
		page := decode[[]T](t, rec)
		if done(page) || time.Now().After(deadline) {
			return rec, page
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The changes feeds hand out every record once and every jurisdiction's change, deletes as tombstones, and always
// link where to ask next; another workspace's never show.
func TestChangesFeeds(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	j := a.jurisdiction(owner, "US-DE")
	a.jurisdiction(other, "US-DE")
	one := a.create(owner, record("", "US-DE", "2027-01-12T09:30:00-05:00", ""))
	two := a.create(owner, record("", "US-DE", "2027-01-12T09:30:00-05:00", `"corrects_id":"`+one.ID.String()+`"`))
	start := func() *httptest.ResponseRecorder {
		return a.do(owner, http.MethodGet, "/application-records/changes", "")
	}
	rec, feed := eventually(t, start, func(f []applicationrecords.Record) bool { return len(f) >= 2 })
	if len(feed) != 2 || feed[0].ID != one.ID || feed[1].ID != two.ID || rec.Header().Get("Link") == "" {
		t.Fatalf("records feed %d %+v", rec.Code, feed)
	}
	link := rec.Header().Get("Link")
	caught := a.follow(owner, rec)
	if empty := decode[[]applicationrecords.Record](t, caught); len(empty) != 0 || caught.Header().Get("Link") != link {
		t.Errorf("caught up %+v, link %q, want %q", empty, caught.Header().Get("Link"), link)
	}
	third := a.create(owner, record("", "US-DE", "2027-01-12T09:30:00-05:00", ""))
	_, next := eventually(t, func() *httptest.ResponseRecorder { return a.follow(owner, rec) },
		func(f []applicationrecords.Record) bool { return len(f) >= 1 })
	if len(next) != 1 || next[0].ID != third.ID {
		t.Errorf("after another %+v", next)
	}

	jpath := "/jurisdictions/" + j.ID.String()
	if rec := a.do(owner, http.MethodPatch, jpath, `{"retention_years":5}`, "If-Match", `"1"`); rec.Code != http.StatusOK {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	jrec, jfeed := eventually(t, func() *httptest.ResponseRecorder { return a.do(owner, http.MethodGet, "/jurisdictions/changes", "") },
		func(f []applicationrecords.Jurisdiction) bool { return len(f) >= 1 && f[0].Version >= 2 })
	if len(jfeed) != 1 || jfeed[0].Version != 2 || jfeed[0].RetentionYears != 5 {
		t.Fatalf("jurisdictions feed %+v", jfeed)
	}
	if rec := a.do(owner, http.MethodDelete, jpath, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	_, deleted := eventually(t, func() *httptest.ResponseRecorder { return a.follow(owner, jrec) },
		func(f []applicationrecords.Jurisdiction) bool { return len(f) >= 1 })
	if len(deleted) != 1 || deleted[0].DeletedAt == nil {
		t.Errorf("after the delete %+v", deleted)
	}
	for _, path := range []string{"/application-records/changes", "/jurisdictions/changes"} {
		rec := a.do(other, http.MethodGet, path, "")
		var n []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &n); err != nil || len(n) > 1 {
			t.Errorf("another workspace's %s: %s", path, rec.Body)
		}
	}
}

// Jurisdictions are mergeable: If-Match guards a change, a code is the workspace's once, a delete is soft and
// idempotent, a record can't name a deleted one, and another workspace's are 404.
func TestJurisdictions(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	owner, other := databasetest.NewTenant(), databasetest.NewTenant()
	id := typeid.JurisdictionID(uuid.NewV7()).String()
	body := `{"id":"` + id + `","code":"US-DE","name":"Delaware","required_fields":["notes","rate","notes"],"retention_years":3}`
	rec := a.do(owner, http.MethodPost, "/jurisdictions", body)
	made := decode[applicationrecords.Jurisdiction](t, rec)
	if rec.Code != http.StatusCreated || strings.Join(made.RequiredFields, ",") != "rate,notes" || made.Version != 1 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(owner, http.MethodPost, "/jurisdictions", body); rec.Code != http.StatusOK {
		t.Errorf("the same again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(owner, http.MethodPost, "/jurisdictions", strings.Replace(body, "Delaware", "Elsewhere", 1)); rec.Code != http.StatusConflict {
		t.Errorf("its ID with another body: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(owner, http.MethodPost, "/jurisdictions", `{"code":"us-de","name":"Again","retention_years":1}`); rec.Code != http.StatusConflict {
		t.Errorf("its code again: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(other, http.MethodPost, "/jurisdictions", `{"code":"US-DE","name":"Delaware","retention_years":7}`); rec.Code != http.StatusCreated {
		t.Errorf("the same code in another workspace: %d %s", rec.Code, rec.Body)
	}
	path := "/jurisdictions/" + id
	// Another workspace's is 404, and its delete, idempotent, is 204 and leaves it alone (the change below finds it).
	for method, want := range map[string]int{http.MethodGet: http.StatusNotFound, http.MethodPatch: http.StatusNotFound,
		http.MethodDelete: http.StatusNoContent} {
		if rec := a.do(other, method, path, `{"name":"Mine"}`); rec.Code != want {
			t.Errorf("another workspace's %s: %d, want %d", method, rec.Code, want)
		}
	}
	if rec := a.do(owner, http.MethodPatch, path, `{"name":"Stale"}`, "If-Match", `"4"`); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("a stale change: %d %s", rec.Code, rec.Body)
	}
	rec = a.do(owner, http.MethodPatch, path, `{"required_fields":null,"name":"State of Delaware"}`, "If-Match", `"1"`)
	if got := decode[applicationrecords.Jurisdiction](t, rec); rec.Code != http.StatusOK || len(got.RequiredFields) != 0 ||
		got.Name != "State of Delaware" || got.Version != 2 || rec.Header().Get("ETag") != `"2"` {
		t.Errorf("change: %d %s", rec.Code, rec.Body)
	}
	if list := decode[[]applicationrecords.Jurisdiction](t, a.do(owner, http.MethodGet, "/jurisdictions", "")); len(list) != 1 || list[0].Code != "US-DE" {
		t.Errorf("list %+v", list)
	}
	for range 2 {
		if rec := a.do(owner, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
			t.Errorf("delete: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := a.do(owner, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
		t.Errorf("a deleted jurisdiction: %d", rec.Code)
	}
	if rec := a.do(owner, http.MethodPost, "/application-records", record("", "US-DE", "2027-01-12T14:30:00Z", "")); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a record under a deleted jurisdiction: %d %s", rec.Code, rec.Body)
	}
	if list := decode[[]applicationrecords.Jurisdiction](t, a.do(other, http.MethodGet, "/jurisdictions", "")); len(list) != 1 || list[0].RetentionYears != 7 {
		t.Errorf("another workspace's list %+v", list)
	}
}
