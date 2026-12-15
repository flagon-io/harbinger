package tenants

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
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
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/retention"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Legal holds (docs/engineering/compliance.md#retention-and-legal-hold): a workspace's owners keep what a hold covers
// past its retention, the kinds of kept data it names or, naming none, everything, until they release it. Retention
// asks for a workspace's holds before every batch it removes (internal/retention), here for the security log and
// through the client (Holds) for every other service's, and removes nothing a hold covers. A hold is never deleted:
// released, it stays, saying who released it and when. The workspace itself isn't deleted while a hold is in force (the
// database refuses it), by its owner or with an account.
//
// Placing and releasing take a session, never a token: no app places or lifts a hold. Releasing asks for a recent
// sign-in, since what the hold kept may go at retention's next turn.

func (s *Service) registerLegalHolds(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Legal holds",
		Description: "What a workspace's owners keep past its retention, for a matter or a request, until they " +
			"release it."})
	tags := []string{"Legal holds"}
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-legal-hold", Extensions: httpapi.Permission("legal-holds:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/legal-holds", Tags: tags,
		DefaultStatus: http.StatusCreated,
		Summary:       "Place a legal hold",
		Description: "Keeps what the hold covers past its retention until it's released: each of `kinds` " +
			"(`security_log`, `webhook_deliveries`, `usage_events`), or, with none, everything the workspace keeps. " +
			"Nothing it covers is removed while it's in force, and the workspace can't be deleted. Owners alone, " +
			"from a session. It's in the workspace's security log. `Location` is its path. Send an " +
			"`Idempotency-Key` to retry safely.",
	}), s.placeLegalHold)
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace-legal-holds", Security: auth.User(scope.LegalHoldsRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/legal-holds", Tags: tags,
		Summary: "List a workspace's legal holds",
		Description: "The workspace's legal holds, the newest first: in force and released, or `state` narrows it " +
			"to one. Owners alone. A page at a time: `limit` of them (25 unless it says, 100 at most), and, when " +
			"there are more, the next page's URL in `Link` (rel=\"next\").",
		Extensions: httpapi.Permission("legal-holds:see", httpapi.Tool()),
	}, s.listLegalHolds)
	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-legal-hold", Security: auth.User(scope.LegalHoldsRead),
		Method: http.MethodGet, Path: "/workspaces/{workspaceId}/legal-holds/{legalHoldId}", Tags: tags,
		Summary:     "Get a legal hold",
		Description: "One of the workspace's legal holds, in force or released, by its ID. Owners alone.",
		Extensions:  httpapi.Permission("legal-holds:see", httpapi.Tool()),
	}, s.getLegalHold)
	huma.Register(api, httpapi.RecentSignIn(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-workspace-legal-hold-release", Extensions: httpapi.Permission("legal-holds:manage"), Security: auth.SessionOnly(),
		Method: http.MethodPost, Path: "/workspaces/{workspaceId}/legal-holds/{legalHoldId}/releases", Tags: tags,
		Summary: "Release a legal hold",
		Description: "Ends the hold: what it kept goes at retention's next turn, unless another hold covers it, and " +
			"it can't be undone. The hold stays, released, saying by whom and when. A hold released already is " +
			"answered as it is. Owners alone, from a session. It's in the workspace's security log. Send an " +
			"`Idempotency-Key` to retry safely.",
	})), s.releaseLegalHold)
}

// LegalHold is one of a workspace's legal holds, as the API shows it.
type LegalHold struct {
	ID         typeid.LegalHoldID `json:"id" doc:"The hold's ID."`
	Name       string             `json:"name" doc:"What it's for: a matter, a request." example:"Supplier dispute, 2026"`
	Reason     string             `json:"reason" doc:"Why it was placed, in its owner's words." example:"Counsel asked us to keep everything until the dispute is settled."`
	Kinds      []string           `json:"kinds" nullable:"false" doc:"What it keeps: these kinds of kept data, or, empty, everything the workspace keeps." example:"[\"security_log\"]"`
	InForce    bool               `json:"in_force" doc:"Whether it's in force: false once it's released." example:"true"`
	PlacedBy   typeid.UserID      `json:"placed_by" doc:"Who placed it: their user ID."`
	PlacedAt   time.Time          `json:"placed_at" doc:"When it was placed, in UTC." example:"2026-12-10T09:30:00Z"`
	ReleasedBy *typeid.UserID     `json:"released_by" nullable:"true" doc:"Who released it, or null: it's in force."`
	ReleasedAt *time.Time         `json:"released_at" nullable:"true" doc:"When it was released, in UTC, or null: it's in force." example:"2027-03-01T17:00:00Z"`
}

// LegalHoldPath is the path of an operation on one of a workspace's legal holds.
type LegalHoldPath struct {
	httpapi.InWorkspace
	LegalHoldID typeid.LegalHoldID `path:"legalHoldId" doc:"The hold's ID."`
}

type placeLegalHoldInput struct {
	httpapi.InWorkspace
	Body struct {
		Name   string   `json:"name" minLength:"1" maxLength:"100" doc:"What it's for, 1 to 100 characters: a matter, a request." example:"Supplier dispute, 2026"`
		Reason string   `json:"reason" minLength:"1" maxLength:"1000" doc:"Why it's placed, 1 to 1,000 characters." example:"Counsel asked us to keep everything until the dispute is settled."`
		Kinds  []string `json:"kinds,omitempty" required:"false" maxItems:"20" uniqueItems:"true" doc:"What it keeps: kinds of kept data (security_log, webhook_deliveries, usage_events). None, or empty, keeps everything the workspace keeps." example:"[\"security_log\"]"`
	}
}

type listLegalHoldsInput struct {
	httpapi.InWorkspace
	httpapi.Page
	State string `query:"state" enum:"in_force,released" doc:"Only those in force, or only those released; both unless it says." example:"in_force"`
}

type legalHoldOutput struct {
	Location string `header:"Location" doc:"The hold's path."`
	Body     LegalHold
}

type legalHoldsOutput struct {
	Link string      `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []LegalHold `nullable:"false"`
}

var (
	errNoLegalHold = huma.Error404NotFound("There's no such legal hold.")
	// errHeld is a workspace deletion a legal hold refuses: 409.
	errHeld = huma.Error409Conflict("The workspace has a legal hold in force, so it can't be deleted: release " +
		"every hold first.")
)

// holdsManager is the caller of a legal hold operation, with their membership: refused unless their role manages
// the workspace's legal holds.
func holdsManager(ctx context.Context) (uuid.UUID, auth.Membership, error) {
	user, m, err := inWorkspace(ctx)
	if err != nil {
		return user, m, err
	}
	if !can(m.Role, manageLegalHolds) {
		return user, m, errForbidden("see or change its legal holds: ask one of its owners")
	}
	return user, m, nil
}

// refuseHeld takes the transaction's workspace's holds' lock, to the transaction's end, and is errHeld when one is in
// force: what deleting the workspace asks first, so no hold is placed between the asking and the deletion.
func refuseHeld(ctx context.Context, q *store.Queries) error {
	if err := q.LockLegalHolds(ctx); err != nil {
		return err
	}
	holds, err := holdsIn(ctx, q)
	if err == nil && len(holds) > 0 {
		return errHeld
	}
	return err
}

// isHeld reports whether err is the database refusing to delete a workspace with a hold in force.
func isHeld(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.ConstraintName == "workspaces_legal_hold"
}

func (s *Service) placeLegalHold(ctx context.Context, in *placeLegalHoldInput) (*legalHoldOutput, error) {
	user, m, err := holdsManager(ctx)
	if err != nil {
		return nil, err
	}
	name, reason := strings.TrimSpace(in.Body.Name), strings.TrimSpace(in.Body.Reason)
	if name == "" {
		return nil, invalid("body.name", "is required: 1 to 100 characters")
	}
	if reason == "" {
		return nil, invalid("body.reason", "is required: 1 to 1,000 characters")
	}
	kinds := []string{}
	for i, k := range in.Body.Kinds {
		if !retention.Holdable(k) {
			return nil, invalid("body.kinds["+strconv.Itoa(i)+"]", "isn't a kind of kept data a hold keeps: "+
				strings.Join(holdableKinds(), ", "))
		}
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	var h store.TenantsLegalHold
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if err := q.LockLegalHolds(ctx); err != nil {
			return err
		}
		if h, err = q.PlaceLegalHold(ctx, store.PlaceLegalHoldParams{Name: name, Reason: reason, Kinds: kinds,
			PlacedBy: user}); err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.LegalHoldPlaced, User: user,
			Subjects: map[string]uuid.UUID{"legal_hold_id": h.ID}})
	})
	if err != nil {
		return nil, err
	}
	return &legalHoldOutput{Location: legalHoldPath(m.Workspace, h.ID), Body: toLegalHold(h)}, nil
}

func (s *Service) listLegalHolds(ctx context.Context, in *listLegalHoldsInput) (*legalHoldsOutput, error) {
	_, m, err := holdsManager(ctx)
	if err != nil {
		return nil, err
	}
	params := store.LegalHoldsParams{RowLimit: in.Fetch()}
	if in.State != "" {
		inForce := in.State == "in_force"
		params.InForce = &inForce
	}
	var after uuid.UUID
	if ok, err := in.After(ctx, &after); err != nil {
		return nil, err
	} else if ok {
		params.After = &after
	}
	var rows []store.TenantsLegalHold
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).LegalHolds(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TenantsLegalHold) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]LegalHold, 0, len(rows))
	for _, r := range rows {
		out = append(out, toLegalHold(r))
	}
	return &legalHoldsOutput{Link: link, Body: out}, nil
}

func (s *Service) getLegalHold(ctx context.Context, in *LegalHoldPath) (*legalHoldOutput, error) {
	_, m, err := holdsManager(ctx)
	if err != nil {
		return nil, err
	}
	var h store.TenantsLegalHold
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		h, err = store.New(tx).LegalHold(ctx, in.LegalHoldID.UUID())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoLegalHold
	}
	if err != nil {
		return nil, err
	}
	return &legalHoldOutput{Location: legalHoldPath(m.Workspace, h.ID), Body: toLegalHold(h)}, nil
}

// releaseLegalHold releases one of the workspace's holds in force; one released already is answered as it is, and
// only a release that happens is logged.
func (s *Service) releaseLegalHold(ctx context.Context, in *LegalHoldPath) (*legalHoldOutput, error) {
	user, m, err := holdsManager(ctx)
	if err != nil {
		return nil, err
	}
	id := in.LegalHoldID.UUID()
	var h store.TenantsLegalHold
	err = database.InTenant(ctx, s.pool, m.Workspace, func(tx pgx.Tx) (err error) {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		if err := q.LockLegalHolds(ctx); err != nil {
			return err
		}
		h, err = q.ReleaseLegalHold(ctx, store.ReleaseLegalHoldParams{ID: id, ReleasedBy: &user})
		if errors.Is(err, pgx.ErrNoRows) { // released already, or none
			h, err = q.LegalHold(ctx, id)
			return err
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, m.Workspace, securitylog.Event{Action: securitylog.LegalHoldReleased, User: user,
			Subjects: map[string]uuid.UUID{"legal_hold_id": id}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoLegalHold
	}
	if err != nil {
		return nil, err
	}
	return &legalHoldOutput{Location: legalHoldPath(m.Workspace, h.ID), Body: toLegalHold(h)}, nil
}

func legalHoldPath(workspace, id uuid.UUID) string {
	return "/workspaces/" + typeid.WorkspaceID(workspace).String() + "/legal-holds/" + typeid.LegalHoldID(id).String()
}

func toLegalHold(h store.TenantsLegalHold) LegalHold {
	out := LegalHold{ID: typeid.LegalHoldID(h.ID), Name: h.Name, Reason: h.Reason, Kinds: h.Kinds,
		InForce: !h.ReleasedAt.Valid, PlacedBy: typeid.UserID(h.PlacedBy),
		PlacedAt: h.PlacedAt.UTC()}
	if out.Kinds == nil {
		out.Kinds = []string{}
	}
	if h.ReleasedBy != nil {
		by := typeid.UserID(*h.ReleasedBy)
		out.ReleasedBy = &by
	}
	if h.ReleasedAt.Valid {
		at := h.ReleasedAt.Time.UTC()
		out.ReleasedAt = &at
	}
	return out
}

// holdableKinds is every kind a hold may name.
func holdableKinds() []string {
	var out []string
	for _, p := range retention.Policies() {
		if p.Holdable {
			out = append(out, p.Kind)
		}
	}
	return out
}

// Holds is the workspace's legal holds in force (retention.Holds): what its own retention asks for, and every other
// service's through the client.
func (s *Service) Holds(ctx context.Context, workspace uuid.UUID) ([]retention.Hold, error) {
	var holds []retention.Hold
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) (err error) {
		holds, err = holdsIn(ctx, store.New(tx))
		return err
	})
	return holds, err
}

// holdsIn is the transaction's workspace's holds in force.
func holdsIn(ctx context.Context, q *store.Queries) ([]retention.Hold, error) {
	rows, err := q.LegalHoldsInForce(ctx)
	if err != nil {
		return nil, err
	}
	holds := make([]retention.Hold, 0, len(rows))
	for _, r := range rows {
		holds = append(holds, retention.Hold{ID: r.ID, Kinds: r.Kinds})
	}
	return holds, nil
}

// legalHoldsEndpoint is a workspace's legal holds in force, for another service's retention: none for a workspace
// that's gone, which had none (the database refuses to delete a workspace with one).
func (s *Service) legalHoldsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in tenantsclient.LegalHoldsRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil ||
		in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	holds, err := s.Holds(r.Context(), in.Workspace.UUID())
	if err != nil {
		slog.ErrorContext(r.Context(), "finding a workspace's legal holds", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out := tenantsclient.LegalHolds{Holds: []tenantsclient.LegalHold{}}
	for _, h := range holds {
		kinds := h.Kinds
		if kinds == nil {
			kinds = []string{}
		}
		out.Holds = append(out.Holds, tenantsclient.LegalHold{ID: typeid.LegalHoldID(h.ID), Kinds: kinds})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, out)
}
