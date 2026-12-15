package applicationrecords

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/applicationrecords/internal/store"
)

const jurisdictionsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/jurisdictions"

// requiredFieldsDoc lists what a jurisdiction can require, for its operations' descriptions.
var requiredFieldsDoc = "`" + strings.Join(Fields, "`, `") + "`"

func (s *Service) registerJurisdictions(api huma.API) {
	tags := []string{"Jurisdictions"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-jurisdiction", Method: http.MethodPost, Path: jurisdictionsPath, Tags: tags,
		Extensions: httpapi.Permission("applicationrecords.jurisdiction:create", httpapi.Tool()),
		Security:   write, DefaultStatus: http.StatusCreated,
		Summary: "Create a jurisdiction",
		Description: "Adds a jurisdiction to the workspace: the `code` its application records name it by (such as " +
			"US-DE), its `name`, the fields a record made there must have (`required_fields`, any of " +
			requiredFieldsDoc + ") and how many years its records are kept (`retention_years`). Changes nothing " +
			"else: records already made keep the rules they were checked against. A code the workspace already has " +
			"is 409. Send `id`, a jurisdiction ID the client made, to make it safely from a queue: the same ID and " +
			"body again answers the jurisdiction (200), another body is 409. An `Idempotency-Key` works too.",
	}), s.createJurisdiction)
	huma.Register(api, huma.Operation{
		OperationID: "list-jurisdictions", Method: http.MethodGet, Path: jurisdictionsPath, Tags: tags,
		Extensions: httpapi.Permission("applicationrecords.jurisdiction:read", httpapi.Tool()),
		Security:   read, Summary: "List jurisdictions",
		Description: "Reads the workspace's jurisdictions, deleted ones left out, by code, a page at a time: each " +
			"one's code, name, required fields and retention. Changes nothing.",
	}, s.listJurisdictions)
	huma.Register(api, huma.Operation{
		OperationID: "jurisdiction-changes", Method: http.MethodGet, Path: jurisdictionsPath + "/changes",
		Extensions: httpapi.Permission("applicationrecords.jurisdiction:read", httpapi.NotTool(httpapi.ChangesFeed)),
		Tags:       tags, Security: read, Summary: "Jurisdictions changed since a cursor",
		Description: "Reads every jurisdiction made, changed or deleted after the cursor, in the order the changes " +
			"were made, deleted ones as tombstones (`deleted_at` set): what an offline client keeps its copy " +
			"current with. Its `Link` always names where to ask next; an empty page means caught up. Changes nothing.",
	}, s.jurisdictionChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-jurisdiction", Method: http.MethodGet, Path: jurisdictionsPath + "/{jurisdictionId}",
		Extensions: httpapi.Permission("applicationrecords.jurisdiction:read", httpapi.Tool()),
		Tags:       tags, Security: read, Summary: "Get a jurisdiction",
		Description: "Reads one of the workspace's jurisdictions, with its version as its ETag. A deleted one, or " +
			"another workspace's, is 404. Changes nothing.",
	}, s.getJurisdiction)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-jurisdiction", Method: http.MethodPatch, Path: jurisdictionsPath + "/{jurisdictionId}",
		Extensions: httpapi.Permission("applicationrecords.jurisdiction:edit", httpapi.Tool()),
		Tags:       tags, Security: write, Summary: "Change a jurisdiction",
		Description: "Changes what's sent of a jurisdiction (a merge patch): its `name`, its `required_fields` " +
			"(replaced whole) and its `retention_years`. Its code never changes, since records name it by its " +
			"code. Records already made keep the rules they were checked against; the next ones are checked against " +
			"these. Send If-Match with the version it was made against: 412 when it's changed since.",
	}), s.updateJurisdiction)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-jurisdiction", Method: http.MethodDelete, Path: jurisdictionsPath + "/{jurisdictionId}",
		Extensions: httpapi.Permission("applicationrecords.jurisdiction:delete", httpapi.Tool()),
		Tags:       tags, Security: write, DefaultStatus: http.StatusNoContent, Summary: "Delete a jurisdiction",
		Description: "Deletes a jurisdiction: no record can name its code after, until another takes it. Records " +
			"already made under it are kept as they are, and still reported. It stays as a tombstone in the " +
			"changes feed. Idempotent: one already gone is 204 too. Send If-Match with its version: 412 when it's " +
			"changed since.",
	}), s.deleteJurisdiction)
}

// JurisdictionInput names a jurisdiction in a workspace: the input of its operations.
type JurisdictionInput struct {
	httpapi.InWorkspace
	JurisdictionID typeid.JurisdictionID `path:"jurisdictionId" doc:"The jurisdiction's ID."`
}

type jurisdictionOutput struct {
	// Status is 200, or 201 for a create, and 200 for a create's replay.
	Status   int
	Location string `header:"Location" doc:"The jurisdiction's path."`
	ETag     string `header:"ETag" doc:"The jurisdiction's version, quoted: what If-Match names."`
	Body     Jurisdiction
}

var errNoJurisdiction = huma.Error404NotFound("There's no such jurisdiction.")

func jurisdictionPath(tenant, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(tenant).String() + "/jurisdictions/" +
		typeid.JurisdictionID(id).String()
}

func (s *Service) jurisdictionOut(ctx context.Context, status int, j store.ApplicationrecordsJurisdiction) *jurisdictionOutput {
	tenant, _ := tenancy.FromContext(ctx)
	return &jurisdictionOutput{Status: status, Location: jurisdictionPath(tenant, j.ID), ETag: etag(j.Version),
		Body: toJurisdiction(j)}
}

type createJurisdictionInput struct {
	httpapi.InWorkspace
	Body struct {
		ID             *typeid.JurisdictionID `json:"id,omitempty" required:"false" doc:"An ID the client made (a UUIDv7's), to make the jurisdiction safely from a queue." example:"jurisdiction_01kc54x3swfmn9p7jcbnq7z2mv"`
		Code           string                 `json:"code" minLength:"1" maxLength:"20" pattern:"^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$" doc:"What records name it by: a region's ISO 3166-2 code, or any code the workspace uses, in capitals. Never changes." example:"US-DE"`
		Name           string                 `json:"name" minLength:"1" maxLength:"200" doc:"Its name, for people." example:"Delaware"`
		RequiredFields []string               `json:"required_fields,omitempty" required:"false" maxItems:"50" doc:"The fields a record made here must have, beside those every record has: none unless it says." example:"[\"product.registration_number\",\"applicator.license_number\",\"weather.wind_speed\"]"`
		RetentionYears int32                  `json:"retention_years" minimum:"1" maximum:"100" doc:"How many years its records are kept." example:"3"`
	}
}

func (s *Service) createJurisdiction(ctx context.Context, in *createJurisdictionInput) (*jurisdictionOutput, error) {
	b := in.Body
	var raw *uuid.UUID
	if b.ID != nil {
		raw = new(b.ID.UUID())
	}
	id, err := clientID(raw, "body.id")
	if err != nil {
		return nil, err
	}
	// The create's fingerprint: the same body again is the same create, whatever has changed since.
	digest, err := httpapi.CreateDigest(b)
	if err != nil {
		return nil, err
	}
	fields, err := checkRequiredFields(b.RequiredFields)
	if err != nil {
		return nil, err
	}
	params := store.InsertJurisdictionParams{ID: id, Code: strings.ToUpper(b.Code), Name: strings.TrimSpace(b.Name),
		RequiredFields: fields, RetentionYears: b.RetentionYears, CreateDigest: digest}
	if params.Name == "" {
		return nil, invalid("body.name", "is required")
	}
	var j store.ApplicationrecordsJurisdiction
	status := http.StatusCreated
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		n, err := q.InsertJurisdiction(ctx, params)
		if isUnique(err) {
			return huma.Error409Conflict("The workspace has a jurisdiction with the code " + params.Code + " already.")
		}
		if err != nil {
			return err
		}
		if j, err = q.GetJurisdiction(ctx, id); err != nil {
			return err
		}
		if n == 0 {
			// The client's ID again: the jurisdiction it made, as it is now, if this create is what made it.
			if !bytes.Equal(j.CreateDigest, digest) {
				return httpapi.IDTaken()
			}
			status = http.StatusOK
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.jurisdictionOut(ctx, status, j), nil
}

type listJurisdictionsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type listJurisdictionsOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []Jurisdiction `nullable:"false"`
}

func (s *Service) listJurisdictions(ctx context.Context, in *listJurisdictionsInput) (*listJurisdictionsOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.ListJurisdictionsParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.ApplicationrecordsJurisdiction
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.ListJurisdictions(ctx, params)
		return err
	}); err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(j store.ApplicationrecordsJurisdiction) any {
		return j.Code
	})
	if err != nil {
		return nil, err
	}
	out := make([]Jurisdiction, 0, len(rows))
	for _, j := range rows {
		out = append(out, toJurisdiction(j))
	}
	return &listJurisdictionsOutput{Link: link, Body: out}, nil
}

type jurisdictionChangesOutput struct {
	Link string         `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": always given, since a feed is never done."`
	Body []Jurisdiction `nullable:"false"`
}

func (s *Service) jurisdictionChanges(ctx context.Context, in *ChangesInput) (*jurisdictionChangesOutput, error) {
	from, err := in.from(ctx)
	if err != nil {
		return nil, err
	}
	var rows []store.ApplicationrecordsJurisdiction
	if err := s.run(ctx, func(q *store.Queries) (err error) {
		rows, err = q.JurisdictionChanges(ctx, store.JurisdictionChangesParams{Xact: xactOf(from), ID: from.ID,
			RowLimit: in.Fetch()})
		return err
	}); err != nil {
		return nil, err
	}
	out, link, err := feed(ctx, in.Page, rows, func(j store.ApplicationrecordsJurisdiction) httpapi.FeedKey {
		return keyOf(j.ChangedXact, j.ID)
	}, toJurisdiction)
	if err != nil {
		return nil, err
	}
	return &jurisdictionChangesOutput{Link: link, Body: out}, nil
}

func (s *Service) getJurisdiction(ctx context.Context, in *JurisdictionInput) (*jurisdictionOutput, error) {
	var j store.ApplicationrecordsJurisdiction
	err := s.run(ctx, func(q *store.Queries) (err error) {
		j, err = q.GetJurisdiction(ctx, in.JurisdictionID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && j.DeletedAt != nil) {
		return nil, errNoJurisdiction
	}
	if err != nil {
		return nil, err
	}
	return s.jurisdictionOut(ctx, http.StatusOK, j), nil
}

type updateJurisdictionInput struct {
	JurisdictionInput
	httpapi.Precondition
	Body struct {
		Name           httpapi.Patch[string]   `json:"name" required:"false" minLength:"1" maxLength:"200" doc:"Its name, for people." example:"Delaware"`
		RequiredFields httpapi.Patch[[]string] `json:"required_fields" required:"false" maxItems:"50" doc:"The fields a record made here must have, replaced whole; null for none." example:"[\"product.registration_number\",\"applicator.license_number\"]"`
		RetentionYears httpapi.Patch[int32]    `json:"retention_years" required:"false" minimum:"1" maximum:"100" doc:"How many years its records are kept." example:"5"`
	} `contentType:"application/merge-patch+json"`
}

// lockJurisdiction locks a jurisdiction for a write, checking If-Match: 404 for none (or deleted), 412 for a stale one.
func lockJurisdiction(ctx context.Context, q *store.Queries, id uuid.UUID, m httpapi.Precondition) (store.ApplicationrecordsJurisdiction, error) {
	j, err := q.LockJurisdiction(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, errNoJurisdiction
	}
	if err != nil {
		return j, err
	}
	return j, check(m, j.Version)
}

func (s *Service) updateJurisdiction(ctx context.Context, in *updateJurisdictionInput) (*jurisdictionOutput, error) {
	if _, _, err := in.Expected(); err != nil {
		return nil, err
	}
	b := in.Body
	if b.Name.Sent && (b.Name.Null || strings.TrimSpace(b.Name.Value) == "") {
		return nil, invalid("body.name", "is required")
	}
	if b.RetentionYears.Sent && b.RetentionYears.Null {
		return nil, invalid("body.retention_years", "is required")
	}
	var fields []string
	if b.RequiredFields.Set() {
		var err error
		if fields, err = checkRequiredFields(b.RequiredFields.Value); err != nil {
			return nil, err
		}
	}
	var j store.ApplicationrecordsJurisdiction
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := lockJurisdiction(ctx, q, in.JurisdictionID.UUID(), in.Precondition)
		if err != nil {
			return err
		}
		p := store.UpdateJurisdictionParams{ID: cur.ID, Code: cur.Code, Name: cur.Name,
			RequiredFields: cur.RequiredFields, RetentionYears: cur.RetentionYears}
		if b.Name.Set() {
			p.Name = strings.TrimSpace(b.Name.Value)
		}
		if b.RequiredFields.Sent {
			p.RequiredFields = []string{}
			if b.RequiredFields.Set() {
				p.RequiredFields = fields
			}
		}
		if b.RetentionYears.Set() {
			p.RetentionYears = b.RetentionYears.Value
		}
		j, err = q.UpdateJurisdiction(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.jurisdictionOut(ctx, http.StatusOK, j), nil
}

type deleteJurisdictionInput struct {
	JurisdictionInput
	httpapi.Precondition
}

func (s *Service) deleteJurisdiction(ctx context.Context, in *deleteJurisdictionInput) (*struct{}, error) {
	if _, _, err := in.Expected(); err != nil {
		return nil, err
	}
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		cur, err := lockJurisdiction(ctx, q, in.JurisdictionID.UUID(), in.Precondition)
		if errors.Is(err, errNoJurisdiction) {
			return nil // gone already, or never was: what was asked for is so
		}
		if err != nil {
			return err
		}
		_, err = q.DeleteJurisdiction(ctx, cur.ID)
		return err
	})
	return nil, err
}
