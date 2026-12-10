package tenants

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/entitlements"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Complimentary grants (docs/engineering/operators.md#complimentary-capacity): capacity an install's operators give a
// workspace without payment, from the console or the command line (harbinger complimentary), each with a reason, who
// granted it, and an end it lapses at, or none. A workspace has at most one standing grant; making one ends the one
// before. The workspace keeps its standing grant's kind and end beside its plan (SetComplimentary), so it's entitled
// to the grant until its end by the clock alone (standingGrant); the lapse job (lapseKind), queued for the end, then
// ends the grant and moves the plan as taking a grant back does.

const (
	// lapseKind is the job kind ending a grant at its end.
	lapseKind = "tenants.complimentary_lapse"
	// reasonLimit is the longest reason a grant takes, in characters.
	reasonLimit = 500
)

// lapsePayload is a lapse's payload: IDs alone.
type lapsePayload struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Grant     uuid.UUID `json:"grant_id"`
}

// ComplimentaryGrant is a grant as operators see it.
type ComplimentaryGrant struct {
	ID          typeid.ComplimentaryGrantID `json:"id" doc:"The grant's ID."`
	Kind        entitlements.Grant          `json:"kind" enum:"pay_as_you_go,unlimited" doc:"What it gives: Pay as you go's capacity, or unlimited." example:"unlimited"`
	Reason      string                      `json:"reason" doc:"Why, in the operator's words: never shown to the workspace." example:"Design partner, through June"`
	StartsAt    time.Time                   `json:"starts_at" doc:"When it started, in UTC." example:"2026-12-08T09:30:00Z"`
	EndsAt      *time.Time                  `json:"ends_at" nullable:"true" doc:"When it lapses on its own, in UTC, or null: never." example:"2027-06-30T00:00:00Z"`
	EndedAt     *time.Time                  `json:"ended_at" nullable:"true" doc:"When it stopped standing, in UTC: ended, replaced or lapsed; null while it stands." example:"2027-06-30T00:00:00Z"`
	GrantedByID *typeid.UserID              `json:"granted_by_id" nullable:"true" doc:"The operator who granted it, or null: the command line."`
	Standing    bool                        `json:"standing" doc:"Whether it stands now: not ended, and not past its end." example:"true"`
	CreatedAt   time.Time                   `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
}

func grantOf(g store.TenantsComplimentaryGrant) ComplimentaryGrant {
	out := ComplimentaryGrant{ID: typeid.ComplimentaryGrantID(g.ID), Kind: entitlements.Grant(g.Kind),
		Reason: g.Reason, StartsAt: g.StartsAt.UTC(), EndsAt: utc(g.EndsAt), EndedAt: utc(g.EndedAt),
		CreatedAt: g.CreatedAt.UTC()}
	if g.GrantedBy != nil {
		id := typeid.UserID(*g.GrantedBy)
		out.GrantedByID = &id
	}
	out.Standing = out.EndedAt == nil && (out.EndsAt == nil || out.EndsAt.After(time.Now()))
	return out
}

// Grant is what an operator grants: the kind, why, and until when (nil: no end).
type Grant struct {
	Kind   entitlements.Grant
	Reason string
	Until  *time.Time
	// By is the operator, or the nil UUID for the command line.
	By uuid.UUID
}

func (g Grant) check() error {
	if g.Kind != entitlements.GrantPayAsYouGo && g.Kind != entitlements.GrantUnlimited {
		return fmt.Errorf("no grant %q: pay_as_you_go or unlimited", g.Kind)
	}
	if r := strings.TrimSpace(g.Reason); r == "" || len([]rune(r)) > reasonLimit {
		return errors.New("a reason is required, at most 500 characters")
	}
	if g.Until != nil && !g.Until.After(time.Now()) {
		return errors.New("the end is in the past")
	}
	return nil
}

// event is e with who acted: the operator, or no one for the command line.
func (g Grant) event(e securitylog.Event) securitylog.Event {
	if g.By != uuid.Nil() {
		e.Operator = g.By
	}
	return e
}

// GrantComplimentary gives the workspace g, ending its standing grant if it has one: in its security log and the
// operator log. The grant as made.
func (s *Service) GrantComplimentary(ctx context.Context, workspace uuid.UUID, g Grant) (ComplimentaryGrant, error) {
	if err := g.check(); err != nil {
		return ComplimentaryGrant{}, err
	}
	var out store.TenantsComplimentaryGrant
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		var err error
		if out, err = startGrant(ctx, tx, q, g); err != nil {
			return err
		}
		subjects := map[string]uuid.UUID{"workspace_id": workspace, "complimentary_grant_id": out.ID}
		if err := record(ctx, tx, workspace, g.event(securitylog.Event{Action: securitylog.ComplimentaryGranted,
			Subjects: subjects})); err != nil {
			return err
		}
		return s.operatorRecord(ctx, tx, g.By, securitylog.OperatorComplimentaryGranted, subjects, g.Reason)
	})
	return grantOf(out), err
}

// stamp is t as a nullable timestamptz: nil is null.
func stamp(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// seedGrant makes kind the seeded workspace's grant, without an end, unless it's its standing grant already.
func seedGrant(ctx context.Context, tx pgx.Tx, q *store.Queries, kind entitlements.Grant) error {
	w, err := q.CurrentWorkspace(ctx)
	if err != nil {
		return err
	}
	if g := standingGrant(w.Complimentary, utc(w.ComplimentaryEndsAt)); g != nil && *g == string(kind) {
		return nil
	}
	_, err = startGrant(ctx, tx, q, Grant{Kind: kind, Reason: "Seeded"})
	return err
}

// startGrant ends the transaction's workspace's standing grant, if any, and makes g its grant, queuing its lapse.
func startGrant(ctx context.Context, tx pgx.Tx, q *store.Queries, g Grant) (store.TenantsComplimentaryGrant, error) {
	if err := q.EndOpenGrant(ctx); err != nil {
		return store.TenantsComplimentaryGrant{}, err
	}
	var by *uuid.UUID
	if g.By != uuid.Nil() {
		by = &g.By
	}
	row, err := q.CreateGrant(ctx, store.CreateGrantParams{Kind: string(g.Kind), Reason: strings.TrimSpace(g.Reason),
		GrantedBy: by, EndsAt: stamp(g.Until)})
	if err != nil {
		return row, err
	}
	kind := string(g.Kind)
	if _, err := q.SetComplimentary(ctx, store.SetComplimentaryParams{Complimentary: &kind,
		ComplimentaryEndsAt: stamp(g.Until)}); err != nil {
		return row, err
	}
	return row, queueLapse(ctx, tx, row)
}

// queueLapse queues the grant's lapse for its end, if it has one: keyed by the grant and the end, so a changed end
// queues its own, and the old one finds nothing to do.
func queueLapse(ctx context.Context, tx pgx.Tx, g store.TenantsComplimentaryGrant) error {
	if !g.EndsAt.Valid {
		return nil
	}
	_, err := queue.Enqueue(ctx, tx, lapseKind, lapsePayload{Workspace: g.TenantID, Grant: g.ID},
		jobs.Key(g.ID.String()+":"+strconv.FormatInt(g.EndsAt.Time.Unix(), 10)), jobs.RunAt(g.EndsAt.Time))
	if errors.Is(err, jobs.ErrDuplicate) {
		return nil
	}
	return err
}

// ChangeComplimentary changes when the workspace's grant lapses (until nil: never), or, with an end that's come,
// ends it now: in its security log and the operator log. A grant that isn't the workspace's, or has ended, is
// errNoGrant.
func (s *Service) ChangeComplimentary(ctx context.Context, workspace, grant uuid.UUID, until *time.Time,
	reason string, by uuid.UUID) (ComplimentaryGrant, error) {
	if r := strings.TrimSpace(reason); r == "" || len([]rune(r)) > reasonLimit {
		return ComplimentaryGrant{}, errors.New("a reason is required, at most 500 characters")
	}
	g := Grant{Reason: reason, By: by}
	var out store.TenantsComplimentaryGrant
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		row, err := q.Grant(ctx, grant)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.EndedAt.Valid || !grantOf(row).Standing)) {
			return errNoGrant
		}
		if err != nil {
			return err
		}
		subjects := map[string]uuid.UUID{"workspace_id": workspace, "complimentary_grant_id": grant}
		if until != nil && !until.After(time.Now()) {
			if out, err = s.endGrant(ctx, tx, q, workspace, grant, time.Now()); err != nil {
				return err
			}
			if err := record(ctx, tx, workspace, g.event(securitylog.Event{Action: securitylog.ComplimentaryRemoved,
				Subjects: subjects})); err != nil {
				return err
			}
			return s.operatorRecord(ctx, tx, by, securitylog.OperatorComplimentaryEnded, subjects, reason)
		}
		if out, err = q.SetGrantEnd(ctx, store.SetGrantEndParams{ID: grant, EndsAt: stamp(until)}); err != nil {
			return err
		}
		if _, err := q.SetComplimentary(ctx, store.SetComplimentaryParams{Complimentary: &out.Kind,
			ComplimentaryEndsAt: stamp(until)}); err != nil {
			return err
		}
		if err := queueLapse(ctx, tx, out); err != nil {
			return err
		}
		if err := record(ctx, tx, workspace, g.event(securitylog.Event{Action: securitylog.ComplimentaryChanged,
			Subjects: subjects})); err != nil {
			return err
		}
		return s.operatorRecord(ctx, tx, by, securitylog.OperatorComplimentaryChanged, subjects, reason)
	})
	return grantOf(out), err
}

// EndComplimentary ends the workspace's standing grant now, if it has one: the command line's `none`, in the
// workspace's security log and the operator log. Whether it had one.
func (s *Service) EndComplimentary(ctx context.Context, workspace uuid.UUID, reason string) (bool, error) {
	if strings.TrimSpace(reason) == "" {
		return false, errors.New("a reason is required")
	}
	ended := false
	err := database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		if _, err := q.CurrentWorkspace(ctx); err != nil {
			return err
		}
		g, err := q.StandingGrant(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := s.endGrant(ctx, tx, q, workspace, g.ID, time.Now()); err != nil {
			return err
		}
		ended = true
		subjects := map[string]uuid.UUID{"workspace_id": workspace, "complimentary_grant_id": g.ID}
		if err := record(ctx, tx, workspace, securitylog.Event{Action: securitylog.ComplimentaryRemoved,
			Subjects: subjects}); err != nil {
			return err
		}
		return s.operatorRecord(ctx, tx, uuid.Nil(), securitylog.OperatorComplimentaryEnded, subjects, reason)
	})
	return ended, err
}

// endGrant ends the transaction's workspace's grant at at, takes its kind off the workspace, and, where it's on Free,
// moves it as taking a grant back does: where one of its owners owns another on Free already, to Pay as you go
// pending, so no one is left owning two.
func (s *Service) endGrant(ctx context.Context, tx pgx.Tx, q *store.Queries, workspace, grant uuid.UUID,
	at time.Time) (store.TenantsComplimentaryGrant, error) {
	row, err := q.EndGrant(ctx, store.EndGrantParams{ID: grant, EndedAt: stamp(&at)})
	if err != nil {
		return row, err
	}
	w, err := q.SetComplimentary(ctx, store.SetComplimentaryParams{})
	if err != nil {
		return row, err
	}
	if w.Plan != string(entitlements.Free) {
		return row, nil
	}
	open, err := freeOpenToOwners(ctx, q, workspace)
	if err != nil || open {
		return row, err
	}
	if _, err := q.SetPlan(ctx, store.SetPlanParams{Plan: string(entitlements.PayAsYouGo),
		PlanStatus: string(entitlements.Pending)}); err != nil {
		return row, err
	}
	return row, record(ctx, tx, workspace, securitylog.Event{Action: securitylog.PlanChanged})
}

// lapse is the lapse job's handler: the grant ended at its end, once that's come, unless it's ended already or its end
// moved. Run twice, the second finds nothing to do.
func (s *Service) lapse(ctx context.Context, j jobs.Job) error {
	var p lapsePayload
	if err := j.Decode(&p); err != nil {
		return jobs.ErrStop // not a payload this kind ever wrote
	}
	return database.InTenant(ctx, s.pool, p.Workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockMembers(ctx); err != nil {
			return err
		}
		g, err := q.Grant(ctx, p.Grant)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // its workspace deleted
		}
		if err != nil {
			return err
		}
		if g.EndedAt.Valid || !g.EndsAt.Valid || g.EndsAt.Time.After(time.Now()) {
			return nil
		}
		if _, err := s.endGrant(ctx, tx, q, p.Workspace, g.ID, g.EndsAt.Time); err != nil {
			return err
		}
		return record(ctx, tx, p.Workspace, securitylog.Event{Action: securitylog.ComplimentaryLapsed,
			Subjects: map[string]uuid.UUID{"workspace_id": p.Workspace, "complimentary_grant_id": g.ID}})
	})
}

// Lapse runs a grant's lapse at once, as its job does once its end has come.
func (s *Service) Lapse(ctx context.Context, workspace, grant uuid.UUID) error {
	raw, err := json.Marshal(lapsePayload{Workspace: workspace, Grant: grant})
	if err != nil {
		return err
	}
	return s.lapse(ctx, jobs.Job{Payload: raw})
}

// operatorRecord writes a grant action to the operator log, with its reason: by the operator by, or, the nil UUID,
// the command line.
func (s *Service) operatorRecord(ctx context.Context, tx pgx.Tx, by uuid.UUID, action string,
	subjects map[string]uuid.UUID, reason string) error {
	return securitylog.ForOperator(ctx, tx, securitylog.OperatorEvent{Operator: by, Action: action,
		Subjects: subjects, Reason: strings.TrimSpace(reason)})
}

var (
	errNoGrant    = huma.Error404NotFound("There's no such standing grant of this workspace's.")
	errNotBilling = huma.Error422UnprocessableEntity("This install doesn't bill: every workspace is unlimited already.")
)

type grantsInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type grantsOutput struct {
	Link string               `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []ComplimentaryGrant `nullable:"false"`
}

type createGrantInput struct {
	httpapi.InWorkspace
	Body struct {
		Kind   entitlements.Grant `json:"kind" enum:"pay_as_you_go,unlimited" doc:"What it gives: Pay as you go's capacity, or unlimited." example:"unlimited"`
		Reason string             `json:"reason" minLength:"1" maxLength:"500" doc:"Why, in the operator's words: the operator log keeps it, and the workspace never sees it." example:"Design partner, through June"`
		EndsAt *time.Time         `json:"ends_at,omitempty" required:"false" nullable:"true" doc:"When it lapses on its own, in UTC; absent or null: never." example:"2027-06-30T00:00:00Z"`
	}
}

type grantOutput struct {
	Body ComplimentaryGrant
}

type changeGrantInput struct {
	httpapi.InWorkspace
	GrantID typeid.ComplimentaryGrantID `path:"grantId" doc:"The grant's ID."`
	Body    struct {
		EndsAt httpapi.Patch[time.Time] `json:"ends_at" required:"false" doc:"When it lapses, in UTC; null for never. Now or past ends it now." example:"2027-06-30T00:00:00Z"`
		Reason string                   `json:"reason" minLength:"1" maxLength:"500" doc:"Why, in the operator's words: the operator log keeps it." example:"Extended to the end of the quarter"`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) registerComplimentary(api huma.API) {
	tags := []string{"Operators"}
	noStore := httpapi.NoStore()
	billing := auth.Operator(auth.OperatorBilling)
	path := "/operator/workspaces/{workspaceId}/complimentary-grants"
	huma.Register(api, huma.Operation{
		OperationID: "list-operator-complimentary-grants", Security: billing,
		Method: http.MethodGet, Path: path, Tags: tags, Middlewares: noStore,
		Summary: "List a workspace's complimentary grants",
		Description: "Every grant of capacity without payment the workspace has had, the newest first: standing, " +
			"lapsed or ended, with why and who. For billing.",
	}, s.listGrants)
	huma.Register(api, huma.Operation{
		OperationID: "create-operator-complimentary-grant", Security: billing,
		Method: http.MethodPost, Path: path, Tags: tags, Middlewares: noStore, DefaultStatus: http.StatusCreated,
		Summary: "Grant a workspace capacity without payment",
		Description: "Gives the workspace Pay as you go's capacity or unlimited without payment, with a reason, until " +
			"an end or with none, ending the grant it has: while it stands, nothing is billed. At its end it lapses on " +
			"its own. In the operator log and the workspace's security log; its owners see what it is and until " +
			"when, never why. Where the install doesn't bill it's 422: every workspace is unlimited already. Takes " +
			"the operator's confirmation. For billing.",
	}, s.createGrant)
	huma.Register(api, huma.Operation{
		OperationID: "update-operator-complimentary-grant", Security: billing,
		Method: http.MethodPatch, Path: path + "/{grantId}", Tags: tags, Middlewares: noStore,
		Summary: "Change or end a workspace's complimentary grant",
		Description: "Changes when the workspace's standing grant lapses (`ends_at`, null for never), or, with an " +
			"end now or past, ends it at once, moving the workspace as its plan says. Every change takes a reason. A " +
			"grant that's ended, or another workspace's, is 404. Takes the operator's confirmation. For billing.",
	}, s.changeGrant)
}

func (s *Service) listGrants(ctx context.Context, in *grantsInput) (*grantsOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.GrantsParams{RowLimit: in.Fetch()}
	if ok {
		params.After = &after
	}
	var rows []store.TenantsComplimentaryGrant
	err = database.InTenant(ctx, s.pool, in.WorkspaceID.UUID(), func(tx pgx.Tx) error {
		if _, err := store.New(tx).CurrentWorkspace(ctx); err != nil {
			return err
		}
		rows, err = store.New(tx).Grants(ctx, params)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.TenantsComplimentaryGrant) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]ComplimentaryGrant, 0, len(rows))
	for _, r := range rows {
		out = append(out, grantOf(r))
	}
	err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
		Action: securitylog.OperatorWorkspaceViewed, Subjects: map[string]uuid.UUID{"workspace_id": in.WorkspaceID.UUID()}})
	if err != nil {
		return nil, err
	}
	return &grantsOutput{Link: link, Body: out}, nil
}

func (s *Service) createGrant(ctx context.Context, in *createGrantInput) (*grantOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if !s.billing {
		return nil, errNotBilling
	}
	g := Grant{Kind: in.Body.Kind, Reason: in.Body.Reason, Until: in.Body.EndsAt, By: op.User}
	if err := g.check(); err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	out, err := s.GrantComplimentary(ctx, in.WorkspaceID.UUID(), g)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &grantOutput{Body: out}, nil
}

func (s *Service) changeGrant(ctx context.Context, in *changeGrantInput) (*grantOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if !in.Body.EndsAt.Sent {
		return nil, huma.Error422UnprocessableEntity("Say when it ends: ends_at, or null for never.")
	}
	var until *time.Time
	if !in.Body.EndsAt.Null {
		t := in.Body.EndsAt.Value
		until = &t
	}
	if strings.TrimSpace(in.Body.Reason) == "" {
		return nil, huma.Error422UnprocessableEntity("Say why: the operator log keeps it.")
	}
	out, err := s.ChangeComplimentary(ctx, in.WorkspaceID.UUID(), in.GrantID.UUID(), until, in.Body.Reason, op.User)
	if err != nil {
		return nil, err
	}
	return &grantOutput{Body: out}, nil
}
