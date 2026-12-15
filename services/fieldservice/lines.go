package fieldservice

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/money"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/fieldservice/internal/store"
)

func (s *Service) registerLines(api huma.API) {
	write := auth.Workspace(scope.JobsWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "add-job-line", Method: http.MethodPost, Path: jobs + "/{jobId}/lines", Tags: tags,
		Extensions: httpapi.Permission("fieldservice.job:edit", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Security:   write,
		Summary:    "Add a line to a job",
		Description: "Adds what the job sells: a catalog item (`item_id`, an active one) and a `quantity` in its " +
			"unit, 1 unless it says, at the item's price now, kept at it if the catalog's price changes later. The " +
			"line goes last. A done or cancelled job is 409. Send `id` to give the line the ID you made (a " +
			"`jobline_` TypeID over a UUIDv7): adding it again changes nothing. Send `If-Match` with the job's " +
			"version to be refused (412) if it changed since, and an `Idempotency-Key` to retry safely. Answers with " +
			"the job.",
	}), s.addLine)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-job-line", Method: http.MethodPatch, Path: jobs + "/{jobId}/lines/{lineId}",
		Extensions: httpapi.Permission("fieldservice.job:edit", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Tags:       tags, Security: write,
		Summary: "Change a job line's quantity",
		Description: "Sets how many of the line's item the job sells; its price stays the one it was added at. A " +
			"done or cancelled job is 409. Send `If-Match` with the job's version to be refused (412) if it changed " +
			"since, and an `Idempotency-Key` to retry safely. Answers with the job.",
	}), s.updateLine)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "remove-job-line", Method: http.MethodDelete, Path: jobs + "/{jobId}/lines/{lineId}",
		Extensions: httpapi.Permission("fieldservice.job:edit", httpapi.Extensions(httpapi.App(App), httpapi.Tool())),
		Tags:       tags, Security: write, DefaultStatus: http.StatusNoContent,
		Summary: "Remove a line from a job",
		Description: "Takes the line off the job. A done or cancelled job is 409. Idempotent: a line already gone " +
			"is 204 too. Send `If-Match` with the job's version to be refused (412) if it changed since.",
	}), s.removeLine)
}

type addLineInput struct {
	httpapi.InWorkspace
	JobID typeid.JobID `path:"jobId" doc:"The job's ID."`
	httpapi.Precondition
	Body lineBody
}

type lineInput struct {
	httpapi.InWorkspace
	JobID  typeid.JobID     `path:"jobId" doc:"The job's ID."`
	LineID typeid.JobLineID `path:"lineId" doc:"The line's ID."`
	httpapi.Precondition
}

type updateLineInput struct {
	httpapi.InWorkspace
	JobID  typeid.JobID     `path:"jobId" doc:"The job's ID."`
	LineID typeid.JobLineID `path:"lineId" doc:"The line's ID."`
	httpapi.Precondition
	Body struct {
		Quantity string `json:"quantity" pattern:"^[0-9]{1,18}(\\.[0-9]{1,12})?$" doc:"How many, in the item's unit, as an exact decimal string greater than 0." example:"2"`
	} `contentType:"application/merge-patch+json"`
}

var errNoLine = huma.Error404NotFound("We couldn't find that line on the job.")

func (s *Service) addLine(ctx context.Context, in *addLineInput) (*jobOutput, error) {
	id := in.JobID.UUID()
	lines, err := s.price(ctx, id, []lineBody{in.Body}, "body")
	if err != nil {
		return nil, err
	}
	var v view
	err = s.write(ctx, id, in.Precondition, func(q *store.Queries, r store.FieldserviceJob) error {
		if closed(r.Status) {
			return errClosed
		}
		_, err := q.AddLine(ctx, lines[0])
		if errors.Is(err, pgx.ErrNoRows) && lines[0].ID != nil {
			// The ID is taken: by this line, added before, which changes nothing, or by another.
			have, err := q.JobLines(ctx, []uuid.UUID{id})
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(have, func(l store.JobLinesRow) bool { return l.ID == *lines[0].ID }) {
				return httpapi.IDTaken()
			}
		} else if err != nil {
			return err
		} else if err := q.TouchJob(ctx, store.TouchJobParams{UpdatedBy: who(ctx), ID: id}); err != nil {
			return err
		}
		v, err = s.load(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, http.StatusOK, v)
}

func (s *Service) updateLine(ctx context.Context, in *updateLineInput) (*jobOutput, error) {
	id := in.JobID.UUID()
	quantity, err := money.Normalize(in.Body.Quantity)
	if err != nil || quantity == "0" {
		return nil, httpapi.Invalid("body.quantity", "must be a decimal greater than 0")
	}
	var v view
	err = s.write(ctx, id, in.Precondition, func(q *store.Queries, r store.FieldserviceJob) error {
		if closed(r.Status) {
			return errClosed
		}
		n, err := q.SetLineQuantity(ctx, store.SetLineQuantityParams{Quantity: quantity, ID: in.LineID.UUID(),
			JobID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNoLine
		}
		if err := q.TouchJob(ctx, store.TouchJobParams{UpdatedBy: who(ctx), ID: id}); err != nil {
			return err
		}
		v, err = s.load(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.answer(ctx, http.StatusOK, v)
}

func (s *Service) removeLine(ctx context.Context, in *lineInput) (*struct{}, error) {
	id := in.JobID.UUID()
	err := s.write(ctx, id, in.Precondition, func(q *store.Queries, r store.FieldserviceJob) error {
		if closed(r.Status) {
			return errClosed
		}
		n, err := q.RemoveLine(ctx, store.RemoveLineParams{ID: in.LineID.UUID(), JobID: id})
		if err != nil || n == 0 {
			return err
		}
		return q.TouchJob(ctx, store.TouchJobParams{UpdatedBy: who(ctx), ID: id})
	})
	return nil, err
}
