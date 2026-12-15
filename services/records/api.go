package records

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
	"github.com/flagon-io/harbinger/services/records/internal/store"
)

const (
	recordsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/objects/{objectId}/records"
	recordPath  = recordsPath + "/{recordId}"
	periodsPath = recordPath + "/fields/{fieldId}/periods"
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Records",
		Description: "The records of a workspace's custom objects."})
	tags := []string{"Records"}
	read, write := auth.Workspace(scope.RecordsRead), auth.Workspace(scope.RecordsWrite)
	huma.Register(api, huma.Operation{
		OperationID: "list-object-records", Method: http.MethodGet, Path: recordsPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("records.record:read", httpapi.Tool()),
		Summary:    "List records",
		Description: "A custom object's records out of the trash, newest first, their dated fields as of `as_of` " +
			"(today unless it says). A page at a time: `limit` of them (25 unless it says, 100 at most), and, when " +
			"there are more, the next page's URL in `Link` (rel=\"next\").",
	}, s.listRecords)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-object-record", Method: http.MethodPost, Path: recordsPath, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("records.record:create", httpapi.Tool()),
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a record",
		Description: "Makes a record of a custom object, its values checked against the object's fields: every " +
			"required one given, none unknown or archived, references to records of the workspace out of the trash. " +
			"A dated field's value holds from the beginning. A client may give the record's `id`, a UUIDv7 it made " +
			"(offline, say): sending the create again with that ID answers with the record, 200, making nothing. " +
			"Send an `Idempotency-Key` to retry safely.",
	}), s.createRecord)
	huma.Register(api, huma.Operation{
		OperationID: "get-object-record", Method: http.MethodGet, Path: recordPath, Tags: tags, Security: read,
		Extensions: httpapi.Permission("records.record:read", httpapi.Tool()),
		Summary:    "Get a record",
		Description: "One of a custom object's records, in the trash or not, its dated fields as of `as_of` " +
			"(today unless it says) as believed at `known_at` (now unless it says).",
	}, s.getRecord)
	huma.Register(api, huma.Operation{
		OperationID: "update-object-record", Method: http.MethodPatch, Path: recordPath, Tags: tags, Security: write,
		Extensions: httpapi.Permission("records.record:edit", httpapi.Tool()),
		Summary:    "Update a record",
		Description: "Changes a record's values, as a merge patch of `fields`: a key with null clears it, one left " +
			"out is left alone. A dated field changes from `as_of` (today unless it says) to the end of the period " +
			"holding it. Send `If-Match` with its `version` as last seen to refuse a change to a record changed since (412).",
	}, s.updateRecord)
	huma.Register(api, huma.Operation{
		OperationID: "delete-object-record", Method: http.MethodDelete, Path: recordPath, Tags: tags,
		Extensions: httpapi.Permission("records.record:delete", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusNoContent,
		Summary: "Delete a record",
		Description: "Moves a record to the trash: out of lists and references' checks, restorable, keeping its " +
			"number and its unique values. A record in the trash already, or never there, is 204 too.",
	}, s.deleteRecord)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-object-record-restoration", Method: http.MethodPost, Path: recordPath + "/restorations",
		Extensions: httpapi.Permission("records.record:delete", httpapi.Tool()),
		Tags:       tags, Security: write, DefaultStatus: http.StatusCreated,
		Summary:     "Restore a record",
		Description: "Brings a record back from the trash. One that isn't in it is 409.",
	}), s.restoreRecord)
	huma.Register(api, huma.Operation{
		OperationID: "list-object-record-field-periods", Method: http.MethodGet, Path: periodsPath, Tags: tags,
		Extensions: httpapi.Permission("records.record:read", httpapi.Tool()),
		Security:   read,
		Summary:    "List a dated field's periods",
		Description: "A dated field's values by period, in order, as believed at `known_at` (now unless it says): " +
			"each from its first day until the next's. A page at a time, as every list.",
	}, s.listPeriods)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-object-record-field-period", Method: http.MethodPost, Path: periodsPath, Tags: tags,
		Extensions: httpapi.Permission("records.record:edit", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusCreated,
		Summary: "Change a dated field",
		Description: "An `update` changes the value from `valid_from` (past, today or future) to the end of the " +
			"period holding it; a `correction` replaces it over exactly `valid_from` to `valid_to`, as though it " +
			"always was. The past is never rewritten in place: what was believed stays readable with `known_at`.",
	}), s.createPeriod)
	s.registerSync(api, tags)
	s.registerTags(api)
}

// Record is a record as the API shows it.
type Record struct {
	ID         typeid.RecordID `json:"id" doc:"Its ID."`
	Object     string          `json:"object" doc:"Its object's key." example:"custom.project"`
	Number     *string         `json:"number" doc:"Its number, when its object numbers records." example:"PRJ-2027-00042"`
	Fields     fields.Values   `json:"fields" doc:"Its values by field key, each in its type's form."`
	Version    int32           `json:"version" doc:"Its version, from 1, up one with each change." example:"3"`
	AsOf       string          `json:"as_of" doc:"The day its dated fields are as of." example:"2026-12-10"`
	CreatedAt  time.Time       `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	UpdatedAt  time.Time       `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T14:02:11Z"`
	CreatedBy  *typeid.UserID  `json:"created_by" doc:"Who made it: null for a workspace's token."`
	UpdatedBy  *typeid.UserID  `json:"updated_by" doc:"Who changed it last: null for a workspace's token."`
	DeletedAt  *time.Time      `json:"deleted_at" doc:"When it went to the trash: null when it isn't there." example:"2026-12-11T10:00:00Z"`
	Change     int64           `json:"change" doc:"Its place in its object's feed of changes (GET .../record-changes): what a client syncing it reads from next." example:"118"`
	RecordedAt *time.Time      `json:"recorded_at" doc:"When the client that last changed it says it did, for one that worked offline: null when it didn't say. The server's times are the source of truth." example:"2026-12-10T14:01:55Z"`
}

func user(u *uuid.UUID) *typeid.UserID {
	if u == nil {
		return nil
	}
	id := typeid.UserID(*u)
	return &id
}

// toRecord is r as the API shows it, its values on the wire: values, from fields.Store.Read.
func toRecord(r store.RecordsRecord, values fields.Values, asOf string) Record {
	out := Record{ID: typeid.RecordID(r.ID), Object: r.Object, Number: r.Number, Fields: values,
		Version: r.Version, AsOf: asOf, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
		CreatedBy: user(r.CreatedBy), UpdatedBy: user(r.UpdatedBy), Change: r.Change}
	if r.ClientRecordedAt != nil {
		at := r.ClientRecordedAt.UTC()
		out.RecordedAt = &at
	}
	if out.Fields == nil {
		out.Fields = fields.Values{}
	}
	if r.DeletedAt != nil {
		at := r.DeletedAt.UTC()
		out.DeletedAt = &at
	}
	return out
}

// show is rows as the API shows them, their dated fields as of asOf as believed at knownAt, and without the restricted
// fields the caller may not read (fields.Project).
func (s *Service) show(ctx context.Context, tx pgx.Tx, sc objectsclient.Schema, rows []store.RecordsRecord, asOf string,
	knownAt *time.Time) ([]Record, error) {
	stored := make(map[uuid.UUID]fields.Values, len(rows))
	for _, r := range rows {
		v, err := fields.Stored(r.Fields)
		if err != nil {
			return nil, err
		}
		stored[r.ID] = v
	}
	wire, err := s.values.Read(ctx, tx, sc.Object.Key, sc.Object.Custom, stored, asOf, knownAt, sc.Prefix)
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRecord(r, fields.Project(ctx, sc.Object, wire[r.ID]), asOf))
	}
	return out, nil
}

// finish keeps r's directory row in step with it, in tx, and returns it as the API shows it as of asOf: what every
// write ends with.
func (s *Service) finish(ctx context.Context, tx pgx.Tx, q *store.Queries, sc objectsclient.Schema, r store.RecordsRecord,
	asOf string, _ *time.Time) (Record, error) {
	stored, err := fields.Stored(r.Fields)
	if err != nil {
		return Record{}, err
	}
	today := s.now().UTC().Format(time.DateOnly)
	dated, err := s.values.AsOf(ctx, tx, sc.Object.Key, []uuid.UUID{r.ID}, today, nil)
	if err != nil {
		return Record{}, err
	}
	maps.Copy(stored, dated[r.ID])
	if err := q.PutDirectory(ctx, store.PutDirectoryParams{Object: r.Object, ID: r.ID,
		DisplayName: displayName(sc.Object, stored), Deleted: r.DeletedAt != nil, SubjectVersion: r.Version}); err != nil {
		return Record{}, err
	}
	shown, err := s.show(ctx, tx, sc, []store.RecordsRecord{r}, asOf, nil)
	if err != nil {
		return Record{}, err
	}
	return shown[0], nil
}

// InObject is the path of an operation on one of the workspace's objects: exported, so Huma reads its parameters.
type InObject struct {
	httpapi.InWorkspace
	ObjectID string `path:"objectId" maxLength:"81" doc:"The object's key." example:"custom.project"`
}

// InRecord is the path of an operation on one record.
type InRecord struct {
	InObject
	RecordID typeid.RecordID `path:"recordId" doc:"The record's ID."`
}

// AsOfParams are a read's dates: the day dated fields are as of, and when they were believed.
type AsOfParams struct {
	AsOf    string    `query:"as_of" format:"date" doc:"The day its dated fields are as of: today unless given." example:"2027-01-04"`
	KnownAt time.Time `query:"known_at" doc:"What was believed at this instant: now unless given." example:"2026-12-10T14:02:11Z"`
}

func (in AsOfParams) day(now time.Time) string {
	if in.AsOf != "" {
		return in.AsOf
	}
	return now.UTC().Format(time.DateOnly)
}

func (in AsOfParams) known() *time.Time {
	if in.KnownAt.IsZero() {
		return nil
	}
	return &in.KnownAt
}

func recordLocation(t uuid.UUID, object string, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(t).String() + "/objects/" + object + "/records/" +
		typeid.RecordID(id).String()
}

type listRecordsInput struct {
	InObject
	AsOfParams
	httpapi.Page
}

type listRecordsOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Record `nullable:"false"`
}

func (s *Service) listRecords(ctx context.Context, in *listRecordsInput) (*listRecordsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.schema(ctx, t, in.ObjectID)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.RecordsParams{Object: in.ObjectID, RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	day := in.day(s.now())
	var out []Record
	var link string
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		rows, err := q.Records(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.RecordsRecord) any { return r.ID })
		if err != nil {
			return err
		}
		out, err = s.show(ctx, tx, sc, rows, day, in.known())
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listRecordsOutput{Link: link, Body: out}, nil
}

type createRecordInput struct {
	InObject
	Body struct {
		ID         *typeid.RecordID `json:"id,omitzero" doc:"Its ID, made by the client (a UUIDv7 with the rec prefix), for an app that makes records offline: a create sent again with the same ID answers with the record it made, 200."`
		Fields     fields.Values    `json:"fields" doc:"Its values by field key, each in its type's form (GET /field-types)."`
		RecordedAt *time.Time       `json:"recorded_at,omitzero" doc:"When the client made it, for an app that worked offline: kept beside the server's own time, which is the source of truth." example:"2026-12-10T14:02:11Z"`
	}
}

type writtenOutput struct {
	Status   int
	Location string `header:"Location" doc:"The record's path."`
	Body     Record
}

func (s *Service) createRecord(ctx context.Context, in *createRecordInput) (*writtenOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	op := write{object: in.ObjectID, fields: in.Body.Fields, recordedAt: in.Body.RecordedAt}
	if in.Body.ID != nil {
		op.id = in.Body.ID.UUID()
	}
	out, created, err := s.create(ctx, t, op)
	if err != nil {
		return nil, err
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return &writtenOutput{Status: status, Location: recordLocation(t, in.ObjectID, out.ID.UUID()),
		Body: out}, nil
}

// write is one write to a record: a create, a change or a delete, from a request or a batch.
type write struct {
	object string
	// id is the record's: on a create, the client's, or the zero UUID for the server to make one.
	id uuid.UUID
	// ifMatch is the version the client last saw, 0 for any.
	ifMatch    int32
	fields     fields.Values
	asOf       string
	recordedAt *time.Time
	// batched is a write of a batch, which claims the request's idempotency key once for all of them.
	batched bool
}

// isV7 reports whether u is a UUIDv7 of the RFC 9562 variant.
func isV7(u uuid.UUID) bool { return u[6]>>4 == 7 && u[8]>>6 == 2 }

var errIDNotV7 = httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
	&huma.ErrorDetail{Location: "body.id", Message: "must be a UUIDv7, so records sort by when they were made"})

// create makes a record of op, and reports whether it did: a create with the ID of one the workspace has already is
// answered with that record, unchanged.
func (s *Service) create(ctx context.Context, t uuid.UUID, op write) (Record, bool, error) {
	sc, err := s.schema(ctx, t, op.object)
	if err != nil {
		return Record{}, false, err
	}
	if err := writable(sc); err != nil {
		return Record{}, false, err
	}
	id := op.id
	if id == uuid.Nil() {
		id = uuid.NewV7()
	} else if !isV7(id) {
		return Record{}, false, errIDNotV7
	}
	by := actor(ctx)
	now := s.now()
	today := now.UTC().Format(time.DateOnly)
	if op.id != uuid.Nil() {
		if out, ok, err := s.existing(ctx, t, sc, id, today); ok || err != nil {
			return out, false, err
		}
	}
	defs := sc.Object.Custom
	var number *string
	series := ""
	if n := sc.Object.Numbering; n != nil {
		series = fields.NumberSeries(op.object, n.Format, now)
		if !n.Gapless {
			// Its own short transaction, before the record's: creates never wait on each other, and a record rolled
			// back leaves a gap.
			err := s.inTenant(ctx, t, func(tx pgx.Tx, _ *store.Queries) error {
				next, err := s.counters.Next(ctx, tx, series)
				formatted := fields.FormatNumber(n.Format, next, now)
				number = &formatted
				return err
			})
			if err != nil {
				return Record{}, false, err
			}
		}
	}
	var out Record
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if !op.batched {
			if err := idempotency.Claim(ctx, tx); err != nil {
				return err
			}
		}
		if n := sc.Object.Numbering; n != nil && n.Gapless {
			// In the record's own transaction: a rollback returns the number with everything else, and the counter's
			// lock serializes the object's creates in the workspace.
			next, err := s.counters.Next(ctx, tx, series)
			if err != nil {
				return err
			}
			formatted := fields.FormatNumber(n.Format, next, now)
			number = &formatted
		}
		env := fields.Env{Prefix: sc.Prefix, Check: checker{q: q, people: s.people, tenant: t}}
		row, err := s.values.Write(ctx, tx, env, op.object, id, defs, "fields", op.fields, nil, today, by)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(row, json.Deterministic(true))
		if err != nil {
			return err
		}
		change, err := s.change(ctx, tx, op.object)
		if err != nil {
			return err
		}
		r, err := q.CreateRecord(ctx, store.CreateRecordParams{ID: id, Object: op.object, Number: number, Fields: raw,
			Change: change, CreatedBy: by, ClientRecordedAt: op.recordedAt})
		if err != nil {
			return err
		}
		out, err = s.finish(ctx, tx, q, sc, r, today, nil)
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "records_pkey" {
		// The same ID, created meanwhile by a create sent twice at once: the record it made is the answer.
		if out, ok, err := s.existing(ctx, t, sc, id, today); ok || err != nil {
			return out, false, err
		}
		return Record{}, false, huma.Error409Conflict("The ID is another record's.")
	}
	if err != nil {
		return Record{}, false, problems(err)
	}
	return out, true, nil
}

// existing is the workspace's record of sc's object with id, if there's one: a create sent again. A record of another
// object with the ID is a conflict: an ID names one record.
func (s *Service) existing(ctx context.Context, t uuid.UUID, sc objectsclient.Schema, id uuid.UUID, asOf string) (
	Record, bool, error) {
	var out Record
	var found bool
	err := s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		r, err := q.RecordByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if r.Object != sc.Object.Key {
			return huma.Error409Conflict("The ID is another record's.")
		}
		shown, err := s.show(ctx, tx, sc, []store.RecordsRecord{r}, asOf, nil)
		if err == nil {
			out, found = shown[0], true
		}
		return err
	})
	return out, found, err
}

// change is the object's next place in its feed of changes, its counter's lock held until tx ends.
func (s *Service) change(ctx context.Context, tx pgx.Tx, object string) (int64, error) {
	return s.counters.Next(ctx, tx, "changes/"+object)
}

// ifMatch is the record's version an If-Match header names ("3", quoted or not), 0 for none or *. Anything else,
// a GET's ETag among them (a hash of the body it answered), is 412: it can't match a version.
func ifMatch(header string) (int32, error) {
	header = strings.TrimSpace(header)
	if header == "" || header == "*" {
		return 0, nil
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(header, "W/"), `"`), 10, 32)
	if err != nil || v < 1 {
		return 0, errStale
	}
	return int32(v), nil
}

var errStale = huma.Error412PreconditionFailed("The record has changed since: get it again, and apply the change to " +
	"what it is now.")

// actor is who's acting: a person, or nil for a workspace's token.
func actor(ctx context.Context) *uuid.UUID {
	if u, ok := auth.UserFrom(ctx); ok {
		return &u
	}
	return nil
}

func fieldOf(defs []fields.Field, key string) (fields.Field, bool) {
	i := slices.IndexFunc(defs, func(f fields.Field) bool { return f.Key == key })
	if i < 0 {
		return fields.Field{}, false
	}
	return defs[i], true
}

type getRecordInput struct {
	InRecord
	AsOfParams
}

type recordOutput struct {
	Location string `header:"Location" doc:"The record's path."`
	Body     Record
}

func (s *Service) getRecord(ctx context.Context, in *getRecordInput) (*recordOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.schema(ctx, t, in.ObjectID)
	if err != nil {
		return nil, err
	}
	day := in.day(s.now())
	var out Record
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		r, err := q.Record(ctx, store.RecordParams{Object: in.ObjectID, ID: in.RecordID.UUID()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRecord
		}
		if err != nil {
			return err
		}
		shown, err := s.show(ctx, tx, sc, []store.RecordsRecord{r}, day, in.known())
		if err != nil {
			return err
		}
		out = shown[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &recordOutput{Body: out}, nil
}

type updateRecordInput struct {
	InRecord
	IfMatch string `header:"If-Match" doc:"The record's version as last seen (its version field, quoted): a record changed since is 412." example:"\"3\""`
	AsOf    string `query:"as_of" format:"date" doc:"The day a dated field's new value holds from: today unless given." example:"2027-01-04"`
	Body    struct {
		Fields     fields.Values `json:"fields" doc:"The values to change, by field key: null clears one, one left out is left alone."`
		RecordedAt *time.Time    `json:"recorded_at,omitzero" doc:"When the client made the change, for an app that worked offline." example:"2026-12-10T14:02:11Z"`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) updateRecord(ctx context.Context, in *updateRecordInput) (*recordOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	v, err := ifMatch(in.IfMatch)
	if err != nil {
		return nil, err
	}
	out, err := s.update(ctx, t, write{object: in.ObjectID, id: in.RecordID.UUID(), ifMatch: v, fields: in.Body.Fields,
		asOf: in.AsOf, recordedAt: in.Body.RecordedAt})
	if err != nil {
		return nil, err
	}
	return &recordOutput{Body: out}, nil
}

// update changes the record op names, with its row locked.
func (s *Service) update(ctx context.Context, t uuid.UUID, op write) (Record, error) {
	sc, err := s.schema(ctx, t, op.object)
	if err != nil {
		return Record{}, err
	}
	if err := writable(sc); err != nil {
		return Record{}, err
	}
	by := actor(ctx)
	day := op.asOf
	if day == "" {
		day = s.now().UTC().Format(time.DateOnly)
	}
	var out Record
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		r, err := q.LockRecord(ctx, store.LockRecordParams{Object: op.object, ID: op.id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRecord
		}
		if err != nil {
			return err
		}
		if op.ifMatch != 0 && op.ifMatch != r.Version {
			return errStale
		}
		if r.DeletedAt != nil {
			return huma.Error409Conflict("The record is in the trash: restore it to change it.")
		}
		before, err := fields.Stored(r.Fields)
		if err != nil {
			return err
		}
		env := fields.Env{Prefix: sc.Prefix, Check: checker{q: q, people: s.people, tenant: t}}
		row, err := s.values.Write(ctx, tx, env, op.object, r.ID, sc.Object.Custom, "fields", op.fields, before, day, by)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(row, json.Deterministic(true))
		if err != nil {
			return err
		}
		change, err := s.change(ctx, tx, op.object)
		if err != nil {
			return err
		}
		if r, err = q.UpdateRecord(ctx, store.UpdateRecordParams{Object: op.object, ID: r.ID, Fields: raw,
			Change: change, UpdatedBy: by, ClientRecordedAt: op.recordedAt}); err != nil {
			return err
		}
		out, err = s.finish(ctx, tx, q, sc, r, day, nil)
		return err
	})
	if err != nil {
		return Record{}, problems(err)
	}
	return out, nil
}

type deleteRecordInput struct {
	InRecord
	IfMatch string `header:"If-Match" doc:"The record's version as last seen (its version field, quoted): a record changed since is 412." example:"\"3\""`
}

func (s *Service) deleteRecord(ctx context.Context, in *deleteRecordInput) (*struct{}, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	v, err := ifMatch(in.IfMatch)
	if err != nil {
		return nil, err
	}
	return nil, s.trash(ctx, t, write{object: in.ObjectID, id: in.RecordID.UUID(), ifMatch: v})
}

// trash moves the record op names to the trash: a tombstone in the feed of changes. One in the trash already, or
// never there, is left as it is: what was asked for is so.
func (s *Service) trash(ctx context.Context, t uuid.UUID, op write) error {
	sc, err := s.schema(ctx, t, op.object)
	if err != nil {
		return err
	}
	if err := writable(sc); err != nil {
		return err
	}
	return s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		r, err := q.LockRecord(ctx, store.LockRecordParams{Object: op.object, ID: op.id})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if r.DeletedAt != nil {
			return nil
		}
		if op.ifMatch != 0 && op.ifMatch != r.Version {
			return errStale
		}
		change, err := s.change(ctx, tx, op.object)
		if err != nil {
			return err
		}
		r, err = q.TrashRecord(ctx, store.TrashRecordParams{Object: op.object, ID: op.id, Change: change,
			UpdatedBy: actor(ctx), ClientRecordedAt: op.recordedAt})
		if err != nil {
			return err
		}
		_, err = s.finish(ctx, tx, q, sc, r, s.now().UTC().Format(time.DateOnly), nil)
		return err
	})
}

func (s *Service) restoreRecord(ctx context.Context, in *InRecord) (*recordOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.restore(ctx, t, write{object: in.ObjectID, id: in.RecordID.UUID()})
	if err != nil {
		return nil, err
	}
	return &recordOutput{Location: recordLocation(t, in.ObjectID, out.ID.UUID()), Body: out}, nil
}

// restore brings the record op names back from the trash.
func (s *Service) restore(ctx context.Context, t uuid.UUID, op write) (Record, error) {
	sc, err := s.schema(ctx, t, op.object)
	if err != nil {
		return Record{}, err
	}
	if err := writable(sc); err != nil {
		return Record{}, err
	}
	day := s.now().UTC().Format(time.DateOnly)
	var out Record
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if !op.batched {
			if err := idempotency.Claim(ctx, tx); err != nil {
				return err
			}
		}
		r, err := q.LockRecord(ctx, store.LockRecordParams{Object: op.object, ID: op.id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRecord
		}
		if err != nil {
			return err
		}
		if op.ifMatch != 0 && op.ifMatch != r.Version {
			return errStale
		}
		if r.DeletedAt == nil {
			return huma.Error409Conflict("The record isn't in the trash.")
		}
		change, err := s.change(ctx, tx, op.object)
		if err != nil {
			return err
		}
		r, err = q.RestoreRecord(ctx, store.RestoreRecordParams{Object: op.object, ID: op.id, Change: change,
			UpdatedBy: actor(ctx), ClientRecordedAt: op.recordedAt})
		if err != nil {
			return err
		}
		out, err = s.finish(ctx, tx, q, sc, r, day, nil)
		return err
	})
	return out, err
}

// Period is one period of a dated field's value, as the API shows it.
type Period struct {
	ValidFrom    *string        `json:"valid_from" doc:"Its first day: null from the beginning." example:"2027-01-01"`
	ValidTo      *string        `json:"valid_to" doc:"The day after its last: null for until further notice." example:"2027-07-01"`
	Value        jsontext.Value `json:"value" doc:"Its value in the field's type's form: null for none." example:"{\"amount\":\"12000.00\",\"currency\":\"USD\"}"`
	Kind         string         `json:"kind" doc:"What made it: an update or a correction." example:"update"`
	RecordedAt   time.Time      `json:"recorded_at" doc:"When it was recorded, in UTC." example:"2026-12-10T14:02:11Z"`
	SupersededAt *time.Time     `json:"superseded_at" doc:"When it stopped being believed: null while it still is." example:"2026-12-12T09:00:00Z"`
}

func day(d string) *string {
	if d == "" {
		return nil
	}
	return &d
}

// InPeriods is the path of an operation on a record's dated field.
type InPeriods struct {
	InRecord
	FieldID string `path:"fieldId" maxLength:"40" doc:"The dated field's key." example:"budget"`
}

type listPeriodsInput struct {
	InPeriods
	KnownAt time.Time `query:"known_at" doc:"What was believed at this instant: now unless given." example:"2026-12-10T14:02:11Z"`
	httpapi.Page
}

type periodsOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Period `nullable:"false"`
}

// datedField is the dated field of the request's object, or 404: so is a restricted one the caller may not read.
func datedField(ctx context.Context, sc objectsclient.Schema, key string) (fields.Field, error) {
	f, ok := fieldOf(sc.Object.Custom, key)
	if !ok || !f.EffectiveDated || !fields.CanRead(ctx, sc.Object.Key, f) {
		return fields.Field{}, errNoField
	}
	return f, nil
}

func toPeriods(sc objectsclient.Schema, f fields.Field, ps []fields.Period) []Period {
	out := make([]Period, 0, len(ps))
	for _, p := range ps {
		v := jsontext.Value("null")
		if len(p.Value) > 0 {
			v = fields.Wire(f, p.Value, sc.Prefix)
		}
		out = append(out, Period{ValidFrom: day(p.From), ValidTo: day(p.To), Value: v, Kind: p.Kind,
			RecordedAt: p.RecordedAt.UTC(), SupersededAt: p.SupersededAt})
	}
	return out
}

func (s *Service) listPeriods(ctx context.Context, in *listPeriodsInput) (*periodsOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.schema(ctx, t, in.ObjectID)
	if err != nil {
		return nil, err
	}
	f, err := datedField(ctx, sc, in.FieldID)
	if err != nil {
		return nil, err
	}
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var known *time.Time
	if !in.KnownAt.IsZero() {
		known = &in.KnownAt
	}
	var ps []fields.Period
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := q.Record(ctx, store.RecordParams{Object: in.ObjectID, ID: in.RecordID.UUID()}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNoRecord
			}
			return err
		}
		ps, err = s.values.Periods(ctx, tx, in.ObjectID, in.RecordID.UUID(), in.FieldID, known)
		return err
	})
	if err != nil {
		return nil, err
	}
	if ok {
		// Periods believed at one instant never overlap, so each starts on a day of its own; "" is the first's.
		i := slices.IndexFunc(ps, func(p fields.Period) bool { return p.From == after })
		ps = ps[i+1:]
	}
	ps = ps[:min(len(ps), int(in.Fetch()))]
	ps, link, err := httpapi.Paginate(ctx, in.Page, ps, func(p fields.Period) any { return p.From })
	if err != nil {
		return nil, err
	}
	return &periodsOutput{Link: link, Body: toPeriods(sc, f, ps)}, nil
}

type createPeriodInput struct {
	InPeriods
	IfMatch string `header:"If-Match" doc:"The record's version as last seen (its version field, quoted): a record changed since is 412." example:"\"3\""`
	Body    struct {
		Kind      string         `json:"kind" enum:"update,correction" doc:"An update from valid_from, or a correction over valid_from to valid_to." example:"update"`
		ValidFrom string         `json:"valid_from" format:"date" doc:"The first day it holds." example:"2027-01-01"`
		ValidTo   string         `json:"valid_to,omitzero" format:"date" doc:"A correction's end, the day after its last: the end of the period holding valid_from unless given." example:"2027-07-01"`
		Value     jsontext.Value `json:"value" doc:"The value, in the field's type's form: null for none." example:"{\"amount\":\"12000.00\",\"currency\":\"USD\"}"`
	}
}

type createPeriodOutput struct {
	Body []Period `nullable:"false"`
}

func (s *Service) createPeriod(ctx context.Context, in *createPeriodInput) (*createPeriodOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.schema(ctx, t, in.ObjectID)
	if err != nil {
		return nil, err
	}
	if err := writable(sc); err != nil {
		return nil, err
	}
	f, err := datedField(ctx, sc, in.FieldID)
	if err != nil {
		return nil, err
	}
	if !fields.CanEdit(ctx, sc.Object.Key, f) {
		return nil, httpapi.NewError(http.StatusUnprocessableEntity, "validation failed",
			&huma.ErrorDetail{Location: "path.fieldId", Message: "is restricted: your role can't change it"})
	}
	v, err := ifMatch(in.IfMatch)
	if err != nil {
		return nil, err
	}
	by := actor(ctx)
	var ps []fields.Period
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		r, err := q.LockRecord(ctx, store.LockRecordParams{Object: in.ObjectID, ID: in.RecordID.UUID()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoRecord
		}
		if err != nil {
			return err
		}
		if v != 0 && v != r.Version {
			return errStale
		}
		if r.DeletedAt != nil {
			return huma.Error409Conflict("The record is in the trash: restore it to change it.")
		}
		value := in.Body.Value
		if len(value) == 0 {
			value = jsontext.Value("null")
		}
		env := fields.Env{Prefix: sc.Prefix, Check: checker{q: q, people: s.people, tenant: t}}
		values, err := fields.Validate(ctx, env, sc.Object.Custom, "", fields.Values{f.Key: value}, nil, false)
		if err != nil {
			if problems, ok := errors.AsType[fields.Problems](err); ok {
				for i := range problems {
					problems[i].Path = "value" + problems[i].Path[len(f.Key):]
				}
				return problems
			}
			return err
		}
		v := values[f.Key]
		if v.Kind() == 'n' {
			v = nil
		}
		if err := s.values.Change(ctx, tx, in.ObjectID, r.ID, f.Key, fields.Change{Kind: in.Body.Kind,
			From: in.Body.ValidFrom, To: in.Body.ValidTo, Value: v}, by); err != nil {
			return err
		}
		change, err := s.change(ctx, tx, in.ObjectID)
		if err != nil {
			return err
		}
		if r, err = q.TouchRecord(ctx, store.TouchRecordParams{Object: in.ObjectID, ID: r.ID, Change: change,
			UpdatedBy: by}); err != nil {
			return err
		}
		ps, err = s.values.Periods(ctx, tx, in.ObjectID, r.ID, f.Key, nil)
		return err
	})
	if err != nil {
		return nil, problems(err)
	}
	return &createPeriodOutput{Body: toPeriods(sc, f, ps)}, nil
}
