package agreements

import (
	"bytes"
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
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/offline"
	"github.com/flagon-io/harbinger/internal/recurrence"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/agreements/internal/store"
)

const agreementsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/agreements"

var (
	read  = auth.User(scope.AgreementsRead)
	write = auth.User(scope.AgreementsWrite)
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags,
		&huma.Tag{Name: "Agreements", Description: "Recurring service for a customer at a place, at a price."},
		&huma.Tag{Name: "Visits", Description: "The visits agreements make, and what's recorded at each."})
	tags := []string{"Agreements"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-agreement", Method: http.MethodPost, Path: agreementsPath, Tags: tags, Security: write, Extensions: httpapi.Tool(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Create an agreement",
		Description: "Makes a service agreement, and its visits out to its horizon. Send `id`, an agreement ID the " +
			"client made, to make it safely from a queue: the same ID again answers the agreement it made, never a " +
			"second. An `Idempotency-Key` works too.",
	}), s.createAgreement)
	huma.Register(api, huma.Operation{
		OperationID: "list-agreements", Method: http.MethodGet, Path: agreementsPath, Tags: tags, Security: read, Extensions: httpapi.Tool(),
		Summary: "List agreements",
		Description: "The workspace's agreements, newest first, a page at a time, narrowed to a customer, a status " +
			"or a search of the customer, the service and the address.",
	}, s.listAgreements)
	huma.Register(api, huma.Operation{
		OperationID: "agreement-changes", Method: http.MethodGet, Path: agreementsPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.NotTool(httpapi.ChangesFeed),
		Summary: "Agreements changed since a cursor",
		Description: "Every agreement made, changed or deleted after the cursor, in the order the changes were " +
			"made, deleted ones as tombstones: what an offline client keeps its copy current with. Changes nothing. " +
			"The Link header always names the next page: follow it now while pages come back full, and later to " +
			"catch up; an empty page means caught up.",
	}, s.agreementChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-agreement", Method: http.MethodGet, Path: agreementsPath + "/{agreementId}", Tags: tags,
		Security: read, Extensions: httpapi.Tool(), Summary: "Get an agreement",
		Description: "One of the workspace's agreements. Another workspace's is 404.",
	}, s.getAgreement)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-agreement", Method: http.MethodPatch, Path: agreementsPath + "/{agreementId}",
		Tags: tags, Security: write, Extensions: httpapi.Tool(), Summary: "Change an agreement",
		Description: "Changes what's sent of an agreement (a merge patch). A change to its recurrence, service, " +
			"place or price takes back the visits nobody is assigned yet and makes them again as it now says. Send " +
			"If-Match with the version it was made against: 412 when it's changed since.",
	}), s.updateAgreement)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "change-agreement-status", Method: http.MethodPost,
		Path: agreementsPath + "/{agreementId}/status-changes", Tags: tags, Security: write, Extensions: httpapi.Tool(),
		Summary: "Pause, resume or cancel an agreement",
		Description: "Moves an agreement to `status`, keeping `reason` in its history. `paused` (from active, with " +
			"a reason, and `until`, the day it resumes on its own, if it says) cancels its visits not yet done and " +
			"makes none while paused. `active` (from paused) resumes it: its cancelled visits still to come are " +
			"scheduled again and its visits made out to its horizon. `cancelled` (with a reason) ends it for good, " +
			"cancelling its visits not yet done. A move it can't make (resuming a cancelled agreement, pausing a " +
			"paused one) is 409. Send If-Match with its version: 412 when it's changed since.",
	}), s.changeStatus)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-agreement", Method: http.MethodDelete, Path: agreementsPath + "/{agreementId}",
		Tags: tags, Security: write, Extensions: httpapi.Tool(), DefaultStatus: http.StatusNoContent, Summary: "Delete an agreement",
		Description: "Deletes an agreement made in error, and its visits not yet done: it stays as a tombstone in " +
			"the changes feed. Cancel one that ended instead, which keeps its history. Idempotent.",
	}), s.deleteAgreement)
	huma.Register(api, huma.Operation{
		OperationID: "agreement-history", Method: http.MethodGet, Path: agreementsPath + "/{agreementId}/events",
		Tags: tags, Security: read, Extensions: httpapi.Tool(), Summary: "An agreement's history",
		Description: "What happened to an agreement, newest first: made, changed, paused, resumed and cancelled, " +
			"with who and why.",
	}, s.agreementHistory)
	huma.Register(api, huma.Operation{
		OperationID: "agreement-visits", Method: http.MethodGet, Path: agreementsPath + "/{agreementId}/visits",
		Tags: tags, Security: read, Extensions: httpapi.Tool(), Summary: "An agreement's visits",
		Description: "The visits an agreement has made, past and to come, by when they're planned for.",
	}, s.agreementVisits)
	s.registerVisits(api)
}

// AgreementInput names an agreement in a workspace: the input of its operations.
type AgreementInput struct {
	httpapi.InWorkspace
	AgreementID typeid.AgreementID `path:"agreementId" doc:"The agreement's ID."`
}

type agreementOutput struct {
	Location string `header:"Location" doc:"The agreement's path."`
	ETag     string `header:"ETag" doc:"The agreement's version, quoted: what If-Match names."`
	Body     Agreement
}

type createdAgreementOutput struct {
	// Status is 200 for a replay of a create the client made before, which changes nothing.
	Status   int
	Location string `header:"Location" doc:"The agreement's path."`
	ETag     string `header:"ETag" doc:"The agreement's version, quoted: what If-Match names."`
	Body     Agreement
}

// etag is a version as ETag and If-Match write it.
func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

type createAgreementBody struct {
	ID          *typeid.AgreementID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to make the agreement safely from a queue." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	Customer    AgreementCustomer   `json:"customer"`
	PlaceID     *typeid.PlaceID     `json:"place_id,omitempty" required:"false" doc:"The place served, Customers'." example:"place_01kc54x3swfmn9p7jcbnq7z2mv"`
	Address     AgreementAddress    `json:"address"`
	Point       *offline.Point      `json:"point,omitempty" required:"false" doc:"The address's point, when it's known."`
	Service     Provided            `json:"service"`
	Recurrence  recurrence.Rule     `json:"recurrence"`
	Initial     *Initial            `json:"initial,omitempty" required:"false"`
	Price       Price               `json:"price"`
	StartsOn    string              `json:"starts_on,omitempty" required:"false" format:"date" doc:"The first day it covers: the recurrence's first day unless it says." example:"2027-01-04"`
	EndsOn      *string             `json:"ends_on,omitempty" required:"false" format:"date" doc:"The last day it covers: none to run until cancelled." example:"2027-12-31"`
	HorizonDays int32               `json:"horizon_days,omitempty" required:"false" minimum:"7" maximum:"400" doc:"How far ahead its visits are made, in days: 90 unless it says." example:"90"`
	Notes       string              `json:"notes,omitempty" required:"false" maxLength:"5000" doc:"Anything the people doing the visits should know." example:"Dog in the back yard."`
}

type createAgreementInput struct {
	httpapi.InWorkspace
	Body createAgreementBody
}

func invalid(location, message string) error {
	return huma.Error422UnprocessableEntity("The given data was invalid.",
		&huma.ErrorDetail{Location: location, Message: message})
}

func parseDate(location, s string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return time.Time{}, invalid(location, "is a date, such as 2027-01-04")
	}
	return t, nil
}

func checkRule(r *recurrence.Rule) error {
	if r.Exclusions == nil {
		r.Exclusions = []string{}
	}
	if r.Additions == nil {
		r.Additions = []string{}
	}
	if err := r.Check(); err != nil {
		return invalid("body.recurrence", strings.TrimPrefix(err.Error(), "recurrence: invalid rule: "))
	}
	return nil
}

func checkAddress(a *AgreementAddress) error {
	a.Country = strings.ToUpper(strings.TrimSpace(a.Country))
	for i := range a.Lines {
		a.Lines[i] = strings.Join(strings.Fields(a.Lines[i]), " ")
	}
	if len(a.Lines) == 0 || a.Lines[0] == "" {
		return invalid("body.address.lines", "has the street line first")
	}
	return nil
}

func (s *Service) createAgreement(ctx context.Context, in *createAgreementInput) (*createdAgreementOutput, error) {
	tenant, _ := tenancy.FromContext(ctx)
	b := in.Body
	if err := checkRule(&b.Recurrence); err != nil {
		return nil, err
	}
	if err := checkAddress(&b.Address); err != nil {
		return nil, err
	}
	loc, _ := b.Recurrence.Location()
	anchor, _ := recurrence.ParseLocal(b.Recurrence.Starts, loc)
	starts := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, time.UTC)
	if b.StartsOn != "" {
		t, err := parseDate("body.starts_on", b.StartsOn)
		if err != nil {
			return nil, err
		}
		starts = t
	}
	var ends *time.Time
	if b.EndsOn != nil {
		t, err := parseDate("body.ends_on", *b.EndsOn)
		if err != nil {
			return nil, err
		}
		if t.Before(starts) {
			return nil, invalid("body.ends_on", "is on or after starts_on")
		}
		ends = &t
	}
	if b.HorizonDays == 0 {
		b.HorizonDays = 90
	}
	address, _ := json.Marshal(b.Address)
	rule, _ := json.Marshal(b.Recurrence)
	params := store.InsertAgreementParams{
		CustomerName: strings.TrimSpace(b.Customer.Name), Address: address, ServiceName: strings.TrimSpace(b.Service.Name),
		VisitDurationSeconds: b.Service.DurationSeconds, Recurrence: rule, Zone: b.Recurrence.Zone,
		PriceAmount: b.Price.Amount, Currency: b.Price.Currency, PricePer: b.Price.Per, StartsOn: starts, EndsOn: ends,
		HorizonDays: b.HorizonDays, Notes: b.Notes, CreatedBy: actor(ctx),
	}
	id := uuid.NewV7()
	if b.ID != nil {
		if err := httpapi.CheckClientID(b.ID.UUID(), "body.id"); err != nil {
			return nil, err
		}
		id = b.ID.UUID()
	}
	params.ID = id
	if b.Customer.ID != nil {
		params.CustomerID = new(b.Customer.ID.UUID())
	}
	if b.PlaceID != nil {
		params.PlaceID = new(b.PlaceID.UUID())
	}
	if b.Point != nil {
		params.Longitude, params.Latitude = &b.Point.Longitude, &b.Point.Latitude
	}
	if b.Initial != nil {
		if b.Initial.At.Zone != b.Recurrence.Zone {
			return nil, invalid("body.initial.at.zone", "is the recurrence's zone")
		}
		at, err := recurrence.ParseLocal(b.Initial.At.Local, loc)
		if err != nil {
			return nil, invalid("body.initial.at.local", "is a local time, such as 2027-01-04T09:00:00")
		}
		if b.Initial.Price.Currency != b.Price.Currency {
			return nil, invalid("body.initial.price.currency", "is the agreement's currency")
		}
		w := wall(at)
		params.InitialLocal, params.InitialAmount = &w, &b.Initial.Price.Amount
	}
	var a store.AgreementsAgreement
	status := http.StatusCreated
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		_, err := q.InsertAgreement(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The client's ID again: the agreement it made, as it is now, if this is what made it.
			a, err = q.GetAgreement(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !sameAgreement(a, params) {
				return httpapi.IDTaken()
			}
			status = http.StatusOK
			return err
		}
		if isUnique(err) {
			return httpapi.IDTaken()
		}
		if err != nil {
			return err
		}
		if a, err = q.GetAgreement(ctx, id); err != nil {
			return err
		}
		if err := q.AddHistory(ctx, store.AddHistoryParams{AgreementID: id, Kind: "created", ActorID: actor(ctx)}); err != nil {
			return err
		}
		if _, err := s.makeVisits(ctx, q, a); err != nil {
			return err
		}
		return scheduleRoll(ctx, tx, tenant)
	})
	if err != nil {
		return nil, err
	}
	return &createdAgreementOutput{Status: status, Location: agreementPath(tenant, a.ID), ETag: etag(a.Version),
		Body: toAgreement(a)}, nil
}

// sameAgreement says whether a create's params are what made a: its customer, service, recurrence, price and start.
func sameAgreement(a store.AgreementsAgreement, p store.InsertAgreementParams) bool {
	var have, want recurrence.Rule
	if json.Unmarshal(a.Recurrence, &have) != nil || json.Unmarshal(p.Recurrence, &want) != nil {
		return false
	}
	h, _ := json.Marshal(have)
	w, _ := json.Marshal(want)
	return a.CustomerName == p.CustomerName && a.ServiceName == p.ServiceName && bytes.Equal(h, w) &&
		a.PriceAmount == p.PriceAmount && a.Currency == p.Currency && a.PricePer == p.PricePer &&
		a.StartsOn.Equal(p.StartsOn)
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func agreementPath(tenant, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/agreements/" + typeid.AgreementID(id).String()
}

var errNotFound = huma.Error404NotFound("There's no such agreement.")

type listAgreementsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	CustomerID string `query:"customer_id" doc:"Only this customer's." example:"customer_01kc54x3swfmn9p7jcbnq7z2mv"`
	Status     string `query:"status" enum:"active,paused,cancelled" doc:"Only those with this status."`
	Q          string `query:"q" maxLength:"200" doc:"Only those whose customer, service or address has this text." example:"Larkspur"`
}

type listAgreementsOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Agreement `nullable:"false"`
}

func (s *Service) listAgreements(ctx context.Context, in *listAgreementsInput) (*listAgreementsOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListAgreementsParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	if in.CustomerID != "" {
		id, err := typeid.Parse[typeid.CustomerID](in.CustomerID)
		if err != nil {
			return nil, invalid("query.customer_id", "is a customer's ID")
		}
		params.CustomerID = new(id.UUID())
	}
	if in.Status != "" {
		params.Status = &in.Status
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Q = &q
	}
	var rows []store.AgreementsAgreement
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListAgreements(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(a store.AgreementsAgreement) any { return a.ID })
	if err != nil {
		return nil, err
	}
	out := make([]Agreement, 0, len(rows))
	for _, a := range rows {
		out = append(out, toAgreement(a))
	}
	return &listAgreementsOutput{Link: link, Body: out}, nil
}

// ChangesInput is a changes feed's input.
type ChangesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

// from is where the feed starts: after the cursor's record, or the start for none.
func (in ChangesInput) from(ctx context.Context) (offline.Cursor, error) {
	var c offline.Cursor
	_, err := in.After(ctx, &c)
	return c, err
}

type agreementChangesOutput struct {
	Link string      `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Agreement `nullable:"false"`
}

func xactOf(c offline.Cursor) string { return strconv.FormatUint(c.Xact, 10) }

func cursorOf(xact string, id uuid.UUID) offline.Cursor {
	x, _ := strconv.ParseUint(xact, 10, 64)
	return offline.Cursor{Xact: x, ID: id}
}

func (s *Service) agreementChanges(ctx context.Context, in *ChangesInput) (*agreementChangesOutput, error) {
	from, err := in.from(ctx)
	if err != nil {
		return nil, err
	}
	var rows []store.AgreementsAgreement
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.AgreementChanges(ctx, store.AgreementChangesParams{Xact: xactOf(from), ID: from.ID,
			RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := offline.Feed(ctx, in.Page, from, rows,
		func(a store.AgreementsAgreement) offline.Cursor { return cursorOf(a.ChangedXact, a.ID) }, toAgreement)
	if err != nil {
		return nil, err
	}
	return &agreementChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getAgreement(ctx context.Context, in *AgreementInput) (*agreementOutput, error) {
	var a store.AgreementsAgreement
	err := s.run(ctx, func(q *store.Queries) (err error) {
		a, err = q.GetAgreement(ctx, in.AgreementID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && a.DeletedAt != nil) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &agreementOutput{ETag: etag(a.Version), Body: toAgreement(a)}, nil
}

type updateAgreementInput struct {
	AgreementInput
	offline.IfMatch
	Body struct {
		Customer    *AgreementCustomer    `json:"customer" required:"false"`
		Address     *AgreementAddress     `json:"address" required:"false"`
		Point       *offline.Point        `json:"point" required:"false"`
		Service     *Provided             `json:"service" required:"false"`
		Recurrence  *recurrence.Rule      `json:"recurrence" required:"false"`
		Price       *Price                `json:"price" required:"false"`
		EndsOn      httpapi.Patch[string] `json:"ends_on" required:"false" format:"date" doc:"The last day it covers; null to run until cancelled." example:"2027-12-31"`
		HorizonDays httpapi.Patch[int32]  `json:"horizon_days" required:"false" minimum:"7" maximum:"400" doc:"How far ahead its visits are made, in days." example:"120"`
		Notes       httpapi.Patch[string] `json:"notes" required:"false" maxLength:"5000" doc:"Anything the people doing the visits should know." example:"Dog in the back yard."`
	} `contentType:"application/merge-patch+json"`
}

// lockForWrite locks the agreement for a write, checking If-Match: 404 for none (or deleted), 412 for a stale one.
func lockForWrite(ctx context.Context, q *store.Queries, id uuid.UUID, m offline.IfMatch) (store.AgreementsAgreement, error) {
	a, err := q.LockAgreement(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errNotFound
	}
	if err != nil {
		return a, err
	}
	return a, m.Check(a.Version)
}

func (s *Service) updateAgreement(ctx context.Context, in *updateAgreementInput) (*agreementOutput, error) {
	if _, _, err := in.Version(); err != nil {
		return nil, err
	}
	b := in.Body
	var a store.AgreementsAgreement
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := lockForWrite(ctx, q, in.AgreementID.UUID(), in.IfMatch)
		if err != nil {
			return err
		}
		p := paramsOf(cur)
		remake := false
		if b.Customer != nil {
			p.CustomerName = strings.TrimSpace(b.Customer.Name)
		}
		if b.Address != nil {
			if err := checkAddress(b.Address); err != nil {
				return err
			}
			p.Address, _ = json.Marshal(b.Address)
			remake = true
		}
		if b.Point != nil {
			p.Longitude, p.Latitude = &b.Point.Longitude, &b.Point.Latitude
			remake = true
		}
		if b.Service != nil {
			p.ServiceName, p.VisitDurationSeconds = strings.TrimSpace(b.Service.Name), b.Service.DurationSeconds
			remake = true
		}
		if b.Recurrence != nil {
			r := *b.Recurrence
			if err := checkRule(&r); err != nil {
				return err
			}
			p.Recurrence, _ = json.Marshal(r)
			p.Zone = r.Zone
			remake = true
		}
		if b.Price != nil {
			p.PriceAmount, p.Currency, p.PricePer = b.Price.Amount, b.Price.Currency, b.Price.Per
			remake = true
		}
		if b.EndsOn.Sent {
			p.EndsOn = nil
			if b.EndsOn.Set() {
				t, err := parseDate("body.ends_on", b.EndsOn.Value)
				if err != nil {
					return err
				}
				if t.Before(cur.StartsOn) {
					return invalid("body.ends_on", "is on or after starts_on")
				}
				p.EndsOn = &t
			}
			remake = true
		}
		if b.HorizonDays.Set() {
			p.HorizonDays = b.HorizonDays.Value
		}
		if b.Notes.Set() {
			p.Notes = b.Notes.Value
		}
		if a, err = q.UpdateAgreement(ctx, p); err != nil {
			return err
		}
		if err := q.AddHistory(ctx, store.AddHistoryParams{AgreementID: a.ID, Kind: "changed", ActorID: actor(ctx)}); err != nil {
			return err
		}
		if remake {
			if _, err := q.TakeBackFutureVisits(ctx, store.TakeBackFutureVisitsParams{AgreementID: a.ID,
				FromAt: s.now()}); err != nil {
				return err
			}
		}
		_, err = s.makeVisits(ctx, q, a)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &agreementOutput{ETag: etag(a.Version), Body: toAgreement(a)}, nil
}

// paramsOf is an update leaving a as it is.
func paramsOf(a store.AgreementsAgreement) store.UpdateAgreementParams {
	return store.UpdateAgreementParams{ID: a.ID, CustomerName: a.CustomerName, Address: a.Address,
		Longitude: a.Longitude, Latitude: a.Latitude, ServiceID: a.ServiceID, ServiceName: a.ServiceName,
		VisitDurationSeconds: a.VisitDurationSeconds, Recurrence: a.Recurrence, Zone: a.Zone,
		PriceAmount: a.PriceAmount, Currency: a.Currency, PricePer: a.PricePer, EndsOn: a.EndsOn,
		HorizonDays: a.HorizonDays, Notes: a.Notes, Status: a.Status, StatusReason: a.StatusReason,
		PausedUntil: a.PausedUntil}
}

// setStatus moves a to status, with why, recording it in its history as kind.
func (s *Service) setStatus(ctx context.Context, q *store.Queries, a store.AgreementsAgreement, status string,
	reason *string, until *time.Time, kind string, by *uuid.UUID,
) (store.AgreementsAgreement, error) {
	p := paramsOf(a)
	p.Status, p.StatusReason, p.PausedUntil = status, reason, until
	a, err := q.UpdateAgreement(ctx, p)
	if err != nil {
		return a, err
	}
	return a, q.AddHistory(ctx, store.AddHistoryParams{AgreementID: a.ID, Kind: kind, Reason: reason, ActorID: by})
}

type statusInput struct {
	AgreementInput
	offline.IfMatch
	Body struct {
		Status string  `json:"status" enum:"paused,active,cancelled" doc:"What to move it to: paused, active (resume) or cancelled." example:"paused"`
		Reason string  `json:"reason,omitempty" required:"false" maxLength:"1000" doc:"Why: kept in its history. Required to pause or cancel." example:"Away for the winter"`
		Until  *string `json:"until,omitempty" required:"false" format:"date" doc:"A pause's last day: it resumes on its own the day after. None to wait to be resumed." example:"2027-03-01"`
	}
}

func (s *Service) changeStatus(ctx context.Context, in *statusInput) (*agreementOutput, error) {
	b := in.Body
	reason := strings.TrimSpace(b.Reason)
	if b.Status != statusActive && reason == "" {
		return nil, invalid("body.reason", "says why")
	}
	if b.Until != nil && b.Status != statusPaused {
		return nil, invalid("body.until", "comes with a pause")
	}
	var until *time.Time
	if b.Until != nil {
		t, err := parseDate("body.until", *b.Until)
		if err != nil {
			return nil, err
		}
		until = &t
	}
	return s.transition(ctx, in.AgreementInput, in.IfMatch, func(q *store.Queries, a store.AgreementsAgreement) (store.AgreementsAgreement, error) {
		var err error
		switch b.Status {
		case statusPaused:
			if a.Status != statusActive {
				return a, huma.Error409Conflict("Only an active agreement can be paused: this one is " + a.Status + ".")
			}
			if until != nil && until.Before(today(s.now(), a.Zone)) {
				return a, invalid("body.until", "is today or later")
			}
			if a, err = s.setStatus(ctx, q, a, statusPaused, &reason, until, "paused", actor(ctx)); err != nil {
				return a, err
			}
			_, err = q.CancelFutureVisits(ctx, store.CancelFutureVisitsParams{AgreementID: a.ID, FromAt: s.now()})
		case statusActive:
			if a.Status != statusPaused {
				return a, huma.Error409Conflict("Only a paused agreement can be resumed: this one is " + a.Status + ".")
			}
			var why *string
			if reason != "" {
				why = &reason
			}
			if a, err = s.setStatus(ctx, q, a, statusActive, why, nil, "resumed", actor(ctx)); err != nil {
				return a, err
			}
			if _, err = q.RestoreVisits(ctx, store.RestoreVisitsParams{AgreementID: a.ID, FromAt: s.now()}); err != nil {
				return a, err
			}
			_, err = s.makeVisits(ctx, q, a)
		default:
			if a.Status == statusCancelled {
				return a, huma.Error409Conflict("It's cancelled already.")
			}
			if a, err = s.setStatus(ctx, q, a, statusCancelled, &reason, nil, "cancelled", actor(ctx)); err != nil {
				return a, err
			}
			_, err = q.CancelFutureVisits(ctx, store.CancelFutureVisitsParams{AgreementID: a.ID, FromAt: s.now()})
		}
		return a, err
	})
}

type deleteInput struct {
	AgreementInput
	offline.IfMatch
}

func (s *Service) transition(ctx context.Context, in AgreementInput, m offline.IfMatch,
	fn func(*store.Queries, store.AgreementsAgreement) (store.AgreementsAgreement, error),
) (*agreementOutput, error) {
	if _, _, err := m.Version(); err != nil {
		return nil, err
	}
	var a store.AgreementsAgreement
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := lockForWrite(ctx, q, in.AgreementID.UUID(), m)
		if err != nil {
			return err
		}
		a, err = fn(q, cur)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &agreementOutput{ETag: etag(a.Version), Body: toAgreement(a)}, nil
}

func (s *Service) deleteAgreement(ctx context.Context, in *deleteInput) (*struct{}, error) {
	if _, _, err := in.Version(); err != nil {
		return nil, err
	}
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := lockForWrite(ctx, q, in.AgreementID.UUID(), in.IfMatch)
		if errors.Is(err, errNotFound) {
			return nil // gone already, or never was: what was asked for is so
		}
		if err != nil {
			return err
		}
		if _, err := q.TakeBackFutureVisits(ctx, store.TakeBackFutureVisitsParams{AgreementID: cur.ID,
			FromAt: s.now()}); err != nil {
			return err
		}
		if _, err := q.CancelFutureVisits(ctx, store.CancelFutureVisitsParams{AgreementID: cur.ID,
			FromAt: s.now()}); err != nil {
			return err
		}
		_, err = q.DeleteAgreement(ctx, cur.ID)
		return err
	})
	return nil, err
}

type pagedAgreementInput struct {
	AgreementInput
	httpapi.Page
}

type historyOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []HistoryEntry `nullable:"false"`
}

// liveAgreement is 404 for an agreement that isn't there, or was deleted.
func liveAgreement(ctx context.Context, q *store.Queries, id uuid.UUID) error {
	a, err := q.GetAgreement(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && a.DeletedAt != nil) {
		return errNotFound
	}
	return err
}

func (s *Service) agreementHistory(ctx context.Context, in *pagedAgreementInput) (*historyOutput, error) {
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.HistoryParams{AgreementID: in.AgreementID.UUID(), RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.AgreementsHistory
	if err := s.run(ctx, func(q *store.Queries) error {
		if err := liveAgreement(ctx, q, params.AgreementID); err != nil {
			return err
		}
		rows, err = q.History(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(h store.AgreementsHistory) any { return h.ID })
	if err != nil {
		return nil, err
	}
	out := make([]HistoryEntry, 0, len(rows))
	for _, h := range rows {
		out = append(out, toHistory(h))
	}
	return &historyOutput{Link: link, Body: out}, nil
}

type visitsOutput struct {
	Link string  `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Visit `nullable:"false"`
}

func (s *Service) agreementVisits(ctx context.Context, in *pagedAgreementInput) (*visitsOutput, error) {
	var after visitKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.AgreementVisitsParams{AgreementID: in.AgreementID.UUID(), RowLimit: in.Fetch()}
	if ok {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	var rows []store.AgreementsVisit
	if err := s.run(ctx, func(q *store.Queries) error {
		if err := liveAgreement(ctx, q, params.AgreementID); err != nil {
			return err
		}
		rows, err = q.AgreementVisits(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(v store.AgreementsVisit) any {
		return visitKey{At: v.ScheduledAt, ID: v.ID}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Visit, 0, len(rows))
	for _, v := range rows {
		out = append(out, toVisit(v))
	}
	return &visitsOutput{Link: link, Body: out}, nil
}

// makeVisits makes a's visits from now out to its horizon (and its initial visit), as it now says: nothing for an
// agreement that isn't active, and nothing twice. It returns how many it made.
func (s *Service) makeVisits(ctx context.Context, q *store.Queries, a store.AgreementsAgreement) (int, error) {
	if a.Status != statusActive || a.DeletedAt != nil {
		return 0, nil
	}
	var rule recurrence.Rule
	if err := json.Unmarshal(a.Recurrence, &rule); err != nil {
		return 0, err
	}
	loc, err := rule.Location()
	if err != nil {
		return 0, err
	}
	now := s.now()
	from := midnight(a.StartsOn, loc)
	if now.After(from) {
		from = now
	}
	to := now.Add(time.Duration(a.HorizonDays) * 24 * time.Hour)
	if a.EndsOn != nil {
		if end := midnight(a.EndsOn.AddDate(0, 0, 1), loc); end.Before(to) {
			to = end
		}
	}
	made := 0
	add := func(occ recurrence.Occurrence, kind string, price *int64) error {
		n, err := q.InsertVisit(ctx, store.InsertVisitParams{
			AgreementID: a.ID, Occurrence: wall(occ.Local), Kind: kind, ScheduledLocal: wall(occ.Local), Zone: a.Zone,
			ScheduledAt: occ.At, DurationSeconds: a.VisitDurationSeconds, ServiceName: a.ServiceName,
			CustomerName: a.CustomerName, Address: a.Address, Longitude: a.Longitude, Latitude: a.Latitude,
			PriceAmount: price, Currency: a.Currency,
		})
		made += int(n)
		return err
	}
	if a.InitialLocal != nil {
		local := time.Date(a.InitialLocal.Year(), a.InitialLocal.Month(), a.InitialLocal.Day(), a.InitialLocal.Hour(),
			a.InitialLocal.Minute(), a.InitialLocal.Second(), 0, loc)
		if !local.Before(now) && local.Before(to) {
			if err := add(recurrence.Occurrence{Local: local, At: local.UTC()}, "initial", a.InitialAmount); err != nil {
				return made, err
			}
		}
	}
	if !from.Before(to) {
		return made, nil
	}
	occs, err := rule.Between(from, to)
	if err != nil {
		return made, err
	}
	var per *int64
	if a.PricePer == "visit" {
		per = &a.PriceAmount
	}
	for _, o := range occs {
		if a.InitialLocal != nil && wall(o.Local).Equal(*a.InitialLocal) {
			continue // the initial visit is this occurrence
		}
		if err := add(o, "recurring", per); err != nil {
			return made, err
		}
	}
	return made, nil
}
