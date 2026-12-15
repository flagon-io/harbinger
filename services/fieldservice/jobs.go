package fieldservice

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	customersclient "github.com/flagon-io/harbinger/services/customers/client"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

var tags = []string{"Field service"}

func (s *Service) registerJobs(api huma.API) {
	read, write := auth.Workspace(scope.JobsRead), auth.Workspace(scope.JobsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-job", Method: http.MethodPost, Path: jobs, Tags: tags, Security: write,
		Extensions:    httpapi.Permission("fieldservice.job:create", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a job",
		Description: "Creates a job: work to do for a customer (`customer_id`, from the Customers app) at one of its " +
			"places (`place_id`), with what it sells as `lines`, each a catalog item and a quantity, priced at the " +
			"item's price now and kept at it. It starts `new`, with no technician and no visit: book one with " +
			"`PUT /jobs/{jobId}/visit`, or let a route plan book it. The customer's name and the place's address and " +
			"point are copied onto the job. For route planning, it may carry `arrival_windows` (local times in the " +
			"place's zone), the `required_skills` a technician needs, a `priority`, `locked` to keep its technician " +
			"and time, and `pinned_resource_id` to keep its technician. Send `id` " +
			"to give it the ID you made (a `job_` TypeID over a UUIDv7): the same create sent again answers 200 with " +
			"it, changing nothing, and an ID taken by anything else is 409. Answers 201 with the job. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.createJob)
	huma.Register(api, huma.Operation{
		OperationID: "list-jobs", Method: http.MethodGet, Path: jobs, Tags: tags, Security: read,
		Extensions: httpapi.Permission("fieldservice.job:read", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Summary:    "List jobs",
		Description: "The workspace's jobs, newest first, a page at a time, each with its lines, technician and " +
			"visits. `status` keeps those in any of the statuses named, `customer_id` one customer's, `agreement_id` " +
			"those an agreement's occurrences made, `technician` those with a visit, not cancelled, that is one resource's, `id` " +
			"the jobs named, and `q` those whose summary or customer's name has it, case aside. A technician's day " +
			"(what's on Sam's route today) is their visits that day: `GET /visits`. Reads only; changes nothing.",
	}, s.listJobs)
	huma.Register(api, huma.Operation{
		OperationID: "get-job", Method: http.MethodGet, Path: jobs + "/{jobId}", Tags: tags, Security: read,
		Extensions: httpapi.Permission("fieldservice.job:read", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Summary:    "Get a job",
		Description: "One of the workspace's jobs, with its lines and totals, its technician and its visit, and the " +
			"`version` to send in `If-Match`. Any other, another workspace's included, is 404. Reads only; changes " +
			"nothing.",
	}, s.getJob)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-job", Method: http.MethodPatch, Path: jobs + "/{jobId}", Tags: tags, Security: write,
		Extensions: httpapi.Permission("fieldservice.job:edit", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Summary:    "Change a job",
		Description: "Changes only the fields sent, as a JSON merge patch: its `summary`, its `notes`, where it's " +
			"done (`place_id`, one of the customer's places, or another customer's with `customer_id`; the name, " +
			"address and point are copied again), or what route planning reads: `arrival_windows` and " +
			"`required_skills` (each replaced whole), `priority`, `locked` and `pinned_resource_id` (null for anyone). Its lines, visit and status have their own operations. Send `If-Match` with " +
			"the version you saw to be refused (412) if it changed since, and an `Idempotency-Key` to retry safely. " +
			"Answers with the job.",
	}), s.updateJob)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-job", Method: http.MethodDelete, Path: jobs + "/{jobId}", Tags: tags, Security: write,
		Extensions:    httpapi.Permission("fieldservice.job:delete", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete a job",
		Description: "Deletes a job, and cancels its visit under way, freeing the technician's time. To keep a record of work " +
			"that won't happen, cancel it instead (`POST /jobs/{jobId}/status-changes` with `cancelled`). " +
			"Idempotent: one already gone is 204 too. Send `If-Match` with the version you saw to be refused (412) " +
			"if it changed since.",
	}), s.deleteJob)
	huma.Register(api, huma.Operation{
		OperationID: "list-job-changes", Method: http.MethodGet, Path: jobs + "/changes", Tags: tags, Security: read,
		Extensions: httpapi.Permission("fieldservice.job:read",
			httpapi.Extensions(httpapi.App(App), httpapi.NotTool(httpapi.ChangesFeed))),
		Summary: "List what changed in the jobs",
		Description: "Every job made, changed or deleted since the cursor, in the order the changes happened, each " +
			"once, as it is now: one deleted is its tombstone, with `deleted_at` set. A change to a job's lines, " +
			"visit or status is a change to the job. For keeping a copy, as a technician's device offline does: " +
			"start with no cursor, then follow `Link`, on every page: an empty page means you're caught up. A visit " +
			"moved in Scheduling alone shows in its bookings' feed. Reads only; changes nothing.",
	}, s.jobChanges)
}

type jobInput struct {
	httpapi.InWorkspace
	JobID typeid.JobID `path:"jobId" doc:"The job's ID."`
}

type writeJobInput struct {
	httpapi.InWorkspace
	JobID typeid.JobID `path:"jobId" doc:"The job's ID."`
	httpapi.Precondition
}

type jobOutput struct {
	Status int
	ETag   string `header:"ETag" doc:"The job's version, quoted: send it in If-Match."`
	Body   Job
}

type createJobInput struct {
	httpapi.InWorkspace
	Body jobBody
}

type jobBody struct {
	ID         *typeid.JobID     `json:"id,omitempty" required:"false" doc:"The ID to give it, made by you: a job_ TypeID over a UUIDv7. One is made if it's left out."`
	Summary    string            `json:"summary" minLength:"1" maxLength:"200" doc:"What the job is, in a line, 1 to 200 characters." example:"Spring tune-up, upstairs unit"`
	Notes      string            `json:"notes,omitempty" required:"false" maxLength:"10000" doc:"Anything the technician should know." example:"Gate code 4471. Dog in the yard."`
	CustomerID typeid.CustomerID `json:"customer_id" doc:"Who the work is for: a customer_ TypeID, from the Customers app."`
	PlaceID    typeid.PlaceID    `json:"place_id" doc:"Where it's done: one of the customer's places, a place_ TypeID."`
	Lines      []lineBody        `json:"lines,omitempty" required:"false" maxItems:"100" doc:"What it sells, from the catalog, in order."`
	// What route planning reads.
	ArrivalWindows   []ArrivalWindow    `json:"arrival_windows,omitempty" required:"false" maxItems:"4" doc:"When the customer was told the technician would arrive, local times in the place's zone: none is any time."`
	RequiredSkills   []string           `json:"required_skills,omitempty" required:"false" maxItems:"20" doc:"The skills a technician needs for it: lowercase letters, digits, _ and -." example:"[\"ladder\"]"`
	Priority         string             `json:"priority,omitempty" required:"false" enum:"low,normal,high,urgent" doc:"How much it matters: normal unless it says." example:"high"`
	Locked           bool               `json:"locked,omitempty" required:"false" doc:"Keep its technician and time as they are: a route plan never moves it." example:"false"`
	PinnedResourceID *typeid.ResourceID `json:"pinned_resource_id,omitempty" required:"false" doc:"The technician it must go to, whatever the time: a resource_ TypeID."`
}

type lineBody struct {
	ID       *typeid.JobLineID `json:"id,omitempty" required:"false" doc:"The ID to give the line, made by you: a jobline_ TypeID over a UUIDv7."`
	ItemID   typeid.ItemID     `json:"item_id" doc:"The catalog item it sells: an active one."`
	Quantity string            `json:"quantity,omitempty" required:"false" pattern:"^[0-9]{1,18}(\\.[0-9]{1,12})?$" doc:"How many, in the item's unit, as an exact decimal string: 1 unless it says." example:"1.5"`
}

type updateJobInput struct {
	httpapi.InWorkspace
	JobID typeid.JobID `path:"jobId" doc:"The job's ID."`
	httpapi.Precondition
	Body struct {
		Summary          httpapi.Patch[string]          `json:"summary" required:"false" minLength:"1" maxLength:"200" doc:"What the job is." example:"Spring tune-up, both units"`
		Notes            httpapi.Patch[string]          `json:"notes" required:"false" maxLength:"10000" doc:"Anything the technician should know; null clears them." example:"Gate code 4471."`
		CustomerID       httpapi.Patch[string]          `json:"customer_id" required:"false" doc:"Another customer, a customer_ TypeID: send place_id, one of its places, with it." example:"customer_01kc54x3swfmn9p7jcbnq7z2mv"`
		PlaceID          httpapi.Patch[string]          `json:"place_id" required:"false" doc:"Another of the customer's places, a place_ TypeID." example:"place_01kc54x3swfmn9p7jcbnq7z2mv"`
		ArrivalWindows   httpapi.Patch[[]ArrivalWindow] `json:"arrival_windows" required:"false" maxItems:"4" doc:"When the customer was told the technician would arrive, replacing those it has; null or [] for any time."`
		RequiredSkills   httpapi.Patch[[]string]        `json:"required_skills" required:"false" maxItems:"20" doc:"The skills a technician needs for it, replacing those it has; null or [] for none." example:"[\"ladder\"]"`
		Priority         httpapi.Patch[string]          `json:"priority" required:"false" enum:"low,normal,high,urgent" doc:"How much it matters." example:"urgent"`
		Locked           httpapi.Patch[bool]            `json:"locked" required:"false" doc:"Keep its technician and time as they are." example:"true"`
		PinnedResourceID httpapi.Patch[string]          `json:"pinned_resource_id" required:"false" doc:"The technician it must go to, a resource_ TypeID; null for anyone." example:"resource_01kc54x3swfmn9p7jcbnq7z2mv"`
	} `contentType:"application/merge-patch+json"`
}

type listJobsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	Status     []string `query:"status" enum:"new,scheduled,in_progress,done,cancelled" doc:"Only jobs in these statuses, comma-separated." example:"scheduled"`
	CustomerID string   `query:"customer_id" doc:"Only this customer's jobs: a customer_ TypeID." example:"customer_01kc54x3swfmn9p7jcbnq7z2mv"`
	Agreement  string   `query:"agreement_id" doc:"Only the jobs this agreement's occurrences made: an agreement_ TypeID." example:"agreement_01kc54x3swfmn9p7jcbnq7z2mv"`
	Technician string   `query:"technician" doc:"Only the jobs assigned to this technician: a resource_ TypeID." example:"resource_01kc54x3swfmn9p7jcbnq7z2mv"`
	IDs        []string `query:"id" maxItems:"100" doc:"Only these jobs: job_ TypeIDs, comma-separated." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	Q          string   `query:"q" maxLength:"200" doc:"Only those whose summary or customer's name has this in it, case aside." example:"tune-up"`
}

type listJobsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Job  `nullable:"false"`
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type jobChangesOutput struct {
	Link string      `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": on every page, an empty one included."`
	Body []JobChange `nullable:"false"`
}

// site is where a job is done, as the Customers app has it now.
type site struct {
	customer customersclient.Customer
	place    customersclient.Place
}

// locate finds the place and its customer, checking that the place is the customer's (customer, when one's named).
func (s *Service) locate(ctx context.Context, customer *typeid.CustomerID, place typeid.PlaceID) (site, error) {
	ws, _ := tenancy.FromContext(ctx)
	places, err := s.customers.Places(ctx, ws, []uuid.UUID{place.UUID()}, nil)
	if err != nil {
		return site{}, err
	}
	var at site
	found := false
	for _, p := range places {
		if p.ID == place && !p.Deleted {
			at.place, found = p, true
		}
	}
	if !found {
		return site{}, httpapi.Invalid("body.place_id", "isn't one of the workspace's places")
	}
	if customer != nil && at.place.Customer != *customer {
		return site{}, httpapi.Invalid("body.place_id", "isn't one of the customer's places")
	}
	customers, err := s.customers.Lookup(ctx, ws, []uuid.UUID{at.place.Customer.UUID()})
	if err != nil {
		return site{}, err
	}
	c, ok := customers[at.place.Customer.UUID()]
	if !ok || c.Deleted {
		return site{}, httpapi.Invalid("body.customer_id", "isn't one of the workspace's customers")
	}
	at.customer = c
	return at, nil
}

func (at site) address() ([]byte, error) {
	a := at.place.Address
	lines := a.Lines
	if lines == nil {
		lines = []string{}
	}
	return json.Marshal(JobAddress{Country: a.Country, Lines: lines, DependentLocality: a.DependentLocality,
		Locality: a.Locality, Region: a.Region, PostalCode: a.PostalCode, SortingCode: a.SortingCode},
		json.Deterministic(true))
}

// price reads lines' items from the catalog, answering each line ready to add to job: the item's name and price as
// they are now. field names the lines, for an error.
func (s *Service) price(ctx context.Context, job uuid.UUID, lines []lineBody, field string) ([]store.AddLineParams,
	error) {
	ids := make([]typeid.ItemID, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.ItemID)
	}
	items, err := s.catalog.Items(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]store.AddLineParams, 0, len(lines))
	for i, l := range lines {
		at := fmt.Sprintf("%s[%d]", field, i)
		if field == "body" {
			at = field
		}
		item, ok := items[l.ItemID]
		if !ok || !item.Active {
			return nil, httpapi.Invalid(at+".item_id", "isn't an active item in the workspace's catalog")
		}
		quantity := "1"
		if l.Quantity != "" {
			if quantity, err = money.Normalize(l.Quantity); err != nil || quantity == "0" {
				return nil, httpapi.Invalid(at+".quantity", "must be a decimal greater than 0")
			}
		}
		p := store.AddLineParams{JobID: job, ItemID: item.ID.UUID(), Name: item.Name, Kind: item.Kind,
			Quantity: quantity, Unit: item.UnitPrice.Per, UnitPriceAmount: item.UnitPrice.Amount,
			UnitPriceCurrency: item.UnitPrice.Currency, TaxBehavior: item.TaxBehavior, TaxCode: item.TaxCode,
			Duration: item.Duration}
		if l.ID != nil {
			id := l.ID.UUID()
			if err := httpapi.CheckClientID(id, at+".id"); err != nil {
				return nil, err
			}
			p.ID = &id
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) createJob(ctx context.Context, in *createJobInput) (*jobOutput, error) {
	b := in.Body
	summary := strings.TrimSpace(b.Summary)
	if summary == "" {
		return nil, httpapi.Invalid("body.summary", "is required")
	}
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	params := store.CreateJobParams{Summary: summary, Notes: b.Notes, CustomerID: b.CustomerID.UUID(),
		PlaceID: b.PlaceID.UUID(), CreateDigest: digest, CreatedBy: who(ctx)}
	if b.ID != nil {
		id := b.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
		params.ID = &id
	}
	at, err := s.locate(ctx, &b.CustomerID, b.PlaceID)
	if err != nil {
		return nil, err
	}
	params.CustomerName, params.PlaceLabel = at.customer.Name, at.place.Label
	if params.Address, err = at.address(); err != nil {
		return nil, err
	}
	if at.place.Point != nil {
		params.Longitude, params.Latitude = &at.place.Point.Longitude, &at.place.Point.Latitude
	}
	w, err := checkWindows("body.arrival_windows", b.ArrivalWindows)
	if err != nil {
		return nil, err
	}
	params.ArrivalWindows, params.WindowFrom, params.WindowUntil = w.raw, w.from, w.until
	if params.RequiredSkills, err = checkSkills("body.required_skills", b.RequiredSkills); err != nil {
		return nil, err
	}
	params.Priority, params.Locked = PriorityNormal, b.Locked
	if b.Priority != "" {
		params.Priority = b.Priority
	}
	if b.PinnedResourceID != nil {
		params.PinnedResourceID = new(b.PinnedResourceID.UUID())
	}
	lines, err := s.price(ctx, uuid.UUID{}, b.Lines, "body.lines")
	if err != nil {
		return nil, err
	}
	v, status, err := s.insertJob(ctx, params, lines)
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, status, v)
}

// insertJob makes the job params says, with its lines, in the context's workspace: 201, or 200 for the same create
// sent again with its ID, which answers the job as it is.
func (s *Service) insertJob(ctx context.Context, params store.CreateJobParams, lines []store.AddLineParams) (view,
	int, error) {
	digest := params.CreateDigest
	status := http.StatusCreated
	var v view
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.CreateJob(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			// The ID is taken: by this create sent before, which answers with the job as it is, or by another.
			have, err := q.JobDigest(ctx, *params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(have, digest) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			if row, err = q.GetJob(ctx, *params.ID); errors.Is(err, pgx.ErrNoRows) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			status = http.StatusOK
			views, err := assemble(ctx, q, []store.FieldserviceJob{row})
			if err == nil {
				v = views[0]
			}
			return err
		}
		if err != nil {
			return err
		}
		for _, l := range lines {
			l.JobID = row.ID
			if _, err := q.AddLine(ctx, l); errors.Is(err, pgx.ErrNoRows) {
				return httpapi.Invalid("body.lines", "has a line ID that's already taken")
			} else if err != nil {
				return err
			}
		}
		if err := q.RecordStatus(ctx, store.RecordStatusParams{JobID: row.ID, ToStatus: StatusNew,
			ChangedBy: who(ctx)}); err != nil {
			return err
		}
		views, err := assemble(ctx, q, []store.FieldserviceJob{row})
		if err == nil {
			v = views[0]
		}
		return err
	})
	return v, status, err
}

// answer is the job, as an operation answers it.
func (s *Service) answer(ctx context.Context, status int, v view) (*jobOutput, error) {
	j, err := s.presentOne(ctx, v)
	if err != nil {
		return nil, err
	}
	return &jobOutput{Status: status, ETag: httpapi.VersionTag(j.Version), Body: j}, nil
}

// jobKey is where a page of jobs starts: before this creation time and ID.
type jobKey struct {
	Created time.Time `json:"c"`
	ID      uuid.UUID `json:"i"`
}

func (s *Service) listJobs(ctx context.Context, in *listJobsInput) (*listJobsOutput, error) {
	var after jobKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListJobsParams{Statuses: in.Status, Ids: []uuid.UUID{}, RowLimit: in.Fetch()}
	if params.Statuses == nil {
		params.Statuses = []string{}
	}
	if ok {
		params.AfterCreated, params.AfterID = &after.Created, &after.ID
	}
	if in.CustomerID != "" {
		id, err := typeid.Decode("customer", in.CustomerID)
		if err != nil {
			return nil, httpapi.Invalid("query.customer_id", "must be a customer_ TypeID")
		}
		params.CustomerID = &id
	}
	if in.Agreement != "" {
		id, err := typeid.Decode("agreement", in.Agreement)
		if err != nil {
			return nil, httpapi.Invalid("query.agreement_id", "must be an agreement_ TypeID")
		}
		params.AgreementID = &id
	}
	if in.Technician != "" {
		id, err := typeid.Decode("resource", in.Technician)
		if err != nil {
			return nil, httpapi.Invalid("query.technician", "must be a resource_ TypeID")
		}
		params.ResourceID = &id
	}
	for i, raw := range in.IDs {
		id, err := typeid.Decode("job", raw)
		if err != nil {
			return nil, httpapi.Invalid(fmt.Sprintf("query.id[%d]", i), "must be a job_ TypeID")
		}
		params.Ids = append(params.Ids, id)
	}
	if q := strings.TrimSpace(in.Q); q != "" {
		params.Query = &q
	}
	var views []view
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.ListJobs(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.FieldserviceJob) any {
			return jobKey{Created: r.CreatedAt, ID: r.ID}
		})
		if err != nil {
			return err
		}
		views, err = assemble(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := s.present(ctx, views)
	if err != nil {
		return nil, err
	}
	return &listJobsOutput{Link: link, Body: out}, nil
}

// load reads one job and its lines.
func (s *Service) load(ctx context.Context, q *store.Queries, id uuid.UUID) (view, error) {
	row, err := q.GetJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return view{}, errNotFound
	}
	if err != nil {
		return view{}, err
	}
	views, err := assemble(ctx, q, []store.FieldserviceJob{row})
	if err != nil {
		return view{}, err
	}
	return views[0], nil
}

func (s *Service) getJob(ctx context.Context, in *jobInput) (*jobOutput, error) {
	var v view
	err := s.run(ctx, func(q *store.Queries) (err error) {
		v, err = s.load(ctx, q, in.JobID.UUID())
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, http.StatusOK, v)
}

func (s *Service) updateJob(ctx context.Context, in *updateJobInput) (*jobOutput, error) {
	b := in.Body
	id := in.JobID.UUID()
	params := store.UpdateJobParams{ID: id, UpdatedBy: who(ctx)}
	if (b.Summary.Sent && b.Summary.Null) || (b.CustomerID.Sent && b.CustomerID.Null) ||
		(b.PlaceID.Sent && b.PlaceID.Null) {
		return nil, httpapi.Invalid("body", "summary, customer_id and place_id can't be cleared")
	}
	if b.Summary.Set() {
		summary := strings.TrimSpace(b.Summary.Value)
		if summary == "" {
			return nil, httpapi.Invalid("body.summary", "is required")
		}
		params.Summary = &summary
	}
	if b.Notes.Sent {
		notes := b.Notes.Value
		params.Notes = &notes
	}
	if b.CustomerID.Set() && !b.PlaceID.Set() {
		return nil, httpapi.Invalid("body.place_id", "is required with customer_id: one of that customer's places")
	}
	if b.PlaceID.Set() {
		place, err := typeid.Decode("place", b.PlaceID.Value)
		if err != nil {
			return nil, httpapi.Invalid("body.place_id", "must be a place_ TypeID")
		}
		var customer *typeid.CustomerID
		if b.CustomerID.Set() {
			c, err := typeid.Decode("customer", b.CustomerID.Value)
			if err != nil {
				return nil, httpapi.Invalid("body.customer_id", "must be a customer_ TypeID")
			}
			cid := typeid.CustomerID(c)
			customer = &cid
		}
		at, err := s.locate(ctx, customer, typeid.PlaceID(place))
		if err != nil {
			return nil, err
		}
		cid, name, label := at.customer.ID.UUID(), at.customer.Name, at.place.Label
		params.CustomerID, params.CustomerName, params.PlaceID, params.PlaceLabel = &cid, &name, &place, &label
		if params.Address, err = at.address(); err != nil {
			return nil, err
		}
		params.SetPoint = true
		if at.place.Point != nil {
			params.Longitude, params.Latitude = &at.place.Point.Longitude, &at.place.Point.Latitude
		}
	}
	if err := planningPatch(&params, b.ArrivalWindows, b.RequiredSkills, b.Priority, b.Locked,
		b.PinnedResourceID); err != nil {
		return nil, err
	}
	var v view
	err := s.write(ctx, id, in.Precondition, func(q *store.Queries, _ store.FieldserviceJob) error {
		if _, err := q.UpdateJob(ctx, params); err != nil {
			return err
		}
		var err error
		v, err = s.load(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, http.StatusOK, v)
}

func (s *Service) deleteJob(ctx context.Context, in *writeJobInput) (*struct{}, error) {
	id := in.JobID.UUID()
	// The visit is cancelled first, so a job is never gone with its technician's time still held.
	if err := s.releaseVisit(ctx, id, in.Precondition); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, nil // idempotent: already gone, never there, or another workspace's, alike
		}
		return nil, err
	}
	err := s.writeTx(ctx, id, in.Precondition, func(tx pgx.Tx, q *store.Queries, r store.FieldserviceJob) error {
		reason := "customer_asked"
		if err := s.endOpenVisit(ctx, tx, r, VisitCancelled, &reason, time.Now().UTC()); err != nil {
			return err
		}
		_, err := q.DeleteJob(ctx, store.DeleteJobParams{ID: id, UpdatedBy: who(ctx)})
		return err
	})
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	return nil, err
}

func (s *Service) jobChanges(ctx context.Context, in *changesInput) (*jobChangesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.JobChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	var views []view
	var link string
	err = s.run(ctx, func(q *store.Queries) error {
		rows, err := q.JobChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.FieldserviceJob) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		if err != nil {
			return err
		}
		views, err = assemble(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	jobs, err := s.present(ctx, views)
	if err != nil {
		return nil, err
	}
	out := make([]JobChange, 0, len(jobs))
	for i, j := range jobs {
		out = append(out, JobChange{Job: j, DeletedAt: views[i].row.DeletedAt})
	}
	return &jobChangesOutput{Link: link, Body: out}, nil
}

// planningPatch adds what a merge patch changes of what route planning reads to params.
func planningPatch(params *store.UpdateJobParams, arrival httpapi.Patch[[]ArrivalWindow],
	skills httpapi.Patch[[]string], priority httpapi.Patch[string], locked httpapi.Patch[bool],
	pin httpapi.Patch[string]) error {
	if (priority.Sent && priority.Null) || (locked.Sent && locked.Null) {
		return httpapi.Invalid("body", "priority and locked can't be cleared")
	}
	if arrival.Sent {
		w, err := checkWindows("body.arrival_windows", arrival.Value)
		if err != nil {
			return err
		}
		params.ArrivalWindows, params.WindowFrom, params.WindowUntil = w.raw, w.from, w.until
	}
	if skills.Sent {
		s, err := checkSkills("body.required_skills", skills.Value)
		if err != nil {
			return err
		}
		params.RequiredSkills = s
	}
	if priority.Set() {
		params.Priority = &priority.Value
	}
	if locked.Set() {
		params.Locked = &locked.Value
	}
	if pin.Sent {
		params.SetPin = true
		if pin.Set() {
			id, err := typeid.Decode("resource", pin.Value)
			if err != nil {
				return httpapi.Invalid("body.pinned_resource_id", "must be a resource_ TypeID")
			}
			params.PinnedResourceID = &id
		}
	}
	return nil
}
