package records

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/access"
	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	"github.com/flagon-io/harbinger/services/records/internal/store"
)

// What an app working offline needs: records it can make with its own IDs, versions to write against, a feed of
// what changed since it last looked, and a way to send its queue of writes at once.

const (
	changesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/objects/{objectId}/record-changes"
	batchesPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/record-batches"
	// MaxBatch is the most writes one batch takes.
	MaxBatch = 100
)

func (s *Service) registerSync(api huma.API, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-object-record-changes", Method: http.MethodGet, Path: changesPath, Tags: tags,
		Extensions: httpapi.Permission("records.record:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Security:   auth.Workspace(scope.RecordsRead),
		Summary:    "List changed records",
		Description: "A custom object's records changed after `since`, in the order their changes became visible, " +
			"each as it is now: what a client keeping a copy reads to catch up. A record in the trash comes as a " +
			"tombstone, its `deleted_at` set. Each record's `change` is its place in the feed: keep the highest seen, " +
			"and send it as `since` next time. Dated fields are as of today. A page at a time, as every list.",
	}, s.listChanges)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-record-batch", Method: http.MethodPost, Path: batchesPath, Tags: tags,
		Extensions: httpapi.Permission("records.record:edit", httpapi.Tool()),
		Security:   auth.Workspace(scope.RecordsWrite),
		Summary:    "Write records in a batch",
		Description: "Runs up to 100 writes in order, each as its own operation would (`create`, `update`, " +
			"`delete` or `restore`), and answers with each one's result: its status, and its record or its error, " +
			"fields named within the write. One failing leaves the others as they were; they commit together. " +
			"For a client sending the queue it kept offline: creates with the client's IDs, changes with `if_match`. " +
			"Send an `Idempotency-Key` to retry the batch safely.",
	}), s.createBatch)
}

type listChangesInput struct {
	InObject
	Since int64 `query:"since" minimum:"0" doc:"The highest change the client has seen: 0, or none, for every record from the start." example:"118"`
	httpapi.Page
}

type changesOutput struct {
	Link string   `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Record `nullable:"false"`
}

func (s *Service) listChanges(ctx context.Context, in *listChangesInput) (*changesOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.schema(ctx, t, in.ObjectID)
	if err != nil {
		return nil, err
	}
	since := in.Since
	if _, err := in.After(ctx, &since); err != nil {
		return nil, err
	}
	day := s.now().UTC().Format(time.DateOnly)
	var out []Record
	var link string
	err = s.inTenant(ctx, t, func(tx pgx.Tx, q *store.Queries) error {
		rows, err := q.RecordChanges(ctx, store.RecordChangesParams{Object: in.ObjectID, Since: since,
			RowLimit: in.Fetch()})
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.RecordsRecord) any { return r.Change })
		if err != nil {
			return err
		}
		out, err = s.show(ctx, tx, sc, rows, day, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &changesOutput{Link: link, Body: out}, nil
}

// BatchWrite is one write of a batch.
type BatchWrite struct {
	Action     string           `json:"action" enum:"create,update,delete,restore" doc:"What it does, as the operation of the same name would." example:"update"`
	Object     string           `json:"object" maxLength:"81" doc:"The object's key." example:"custom.project"`
	ID         *typeid.RecordID `json:"id,omitzero" doc:"The record's ID: a create's is the client's own (a UUIDv7), or the server makes one; every other action's is required."`
	IfMatch    int32            `json:"if_match,omitzero" minimum:"1" doc:"The record's version as the client last saw it: changed since, the write is 412." example:"3"`
	Fields     fields.Values    `json:"fields,omitzero" doc:"A create's values, or an update's merge patch of them."`
	AsOf       string           `json:"as_of,omitzero" format:"date" doc:"The day an update's dated fields change from: today unless given." example:"2027-01-04"`
	RecordedAt *time.Time       `json:"recorded_at,omitzero" doc:"When the client made the write." example:"2026-12-10T14:01:55Z"`
}

// BatchResult is how one write of a batch went.
type BatchResult struct {
	Status int            `json:"status" doc:"Its HTTP status, as its own operation would answer." example:"200"`
	Record *Record        `json:"record" doc:"The record as it is after the write: null for a delete, or when it failed."`
	Error  *httpapi.Error `json:"error" doc:"Why it failed, fields named within the write: null when it didn't."`
}

type createBatchInput struct {
	httpapi.InWorkspace
	Body struct {
		Writes []BatchWrite `json:"writes" minItems:"1" maxItems:"100" doc:"The writes, run in order."`
	}
}

type createBatchOutput struct {
	Body struct {
		Results []BatchResult `json:"results" nullable:"false" doc:"Each write's result, in the writes' order."`
	}
}

// createBatch runs a batch's writes in one transaction, each in a savepoint of it: one failing rolls back alone, and
// the request's idempotency key, claimed once, commits with them.
func (s *Service) createBatch(ctx context.Context, in *createBatchInput) (*createBatchOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]BatchResult, len(in.Body.Writes))
	err = database.InTenant(ctx, s.pool, t, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		batch := *s
		batch.pool = tx
		for i, w := range in.Body.Writes {
			res, err := batch.batchWrite(ctx, t, w)
			var refused *httpapi.Error
			if errors.As(err, &refused) && refused.GetStatus() < http.StatusInternalServerError {
				res = BatchResult{Status: refused.GetStatus(), Error: refused}
			} else if err != nil {
				return err
			}
			results[i] = res
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := &createBatchOutput{}
	out.Body.Results = results
	return out, nil
}

var errNeedsID = huma.NewError(http.StatusUnprocessableEntity, "validation failed",
	&huma.ErrorDetail{Location: "body.id", Message: "is required"})

func (s *Service) batchWrite(ctx context.Context, t uuid.UUID, w BatchWrite) (BatchResult, error) {
	op := write{object: w.Object, ifMatch: w.IfMatch, fields: w.Fields, asOf: w.AsOf, recordedAt: w.RecordedAt,
		batched: true}
	if w.ID != nil {
		op.id = w.ID.UUID()
	} else if w.Action != "create" {
		return BatchResult{}, errNeedsID
	}
	// The batch is records.record:edit, the edge's; each write needs its own operation's permission too, and one
	// refused is that write's 403.
	if err := access.Require(ctx, map[string]string{"create": recordsclient.CreateRecords,
		"update": recordsclient.EditRecords, "delete": recordsclient.DeleteRecords,
		"restore": recordsclient.DeleteRecords}[w.Action]); err != nil {
		return BatchResult{}, err
	}
	switch w.Action {
	case "create":
		r, created, err := s.create(ctx, t, op)
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		return BatchResult{Status: status, Record: &r}, err
	case "update":
		r, err := s.update(ctx, t, op)
		return BatchResult{Status: http.StatusOK, Record: &r}, err
	case "delete":
		return BatchResult{Status: http.StatusNoContent}, s.trash(ctx, t, op)
	default:
		r, err := s.restore(ctx, t, op)
		return BatchResult{Status: http.StatusCreated, Record: &r}, err
	}
}
