package securitylog

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The operator log's actions (docs/engineering/operators.md#the-operator-log): what operators did, and what they read,
// since a read is where abuse of access usually starts.
const (
	OperatorSearched             = "operator.search"
	OperatorPersonViewed         = "operator.person.viewed"
	OperatorAddressRevealed      = "operator.address.revealed"
	OperatorWorkspaceViewed      = "operator.workspace.viewed"
	OperatorAIUsageViewed        = "operator.workspace.ai_usage_viewed"
	OperatorAICostsListed        = "operator.ai_costs.listed"
	OperatorSessionsRevoked      = "operator.person.sessions_revoked"
	OperatorPersonLocked         = "operator.person.locked"
	OperatorPersonUnlocked       = "operator.person.unlocked"
	OperatorEmailResent          = "operator.person.email_resent"
	OperatorComplimentaryGranted = "operator.workspace.complimentary_granted"
	OperatorComplimentaryChanged = "operator.workspace.complimentary_changed"
	OperatorComplimentaryEnded   = "operator.workspace.complimentary_ended"
	OperatorLogRead              = "operator.operator_log.read"
	OperatorRateLimited          = "operator.rate_limited"
)

// OperatorEvent is one entry of the operator log: who, what, to what, and why. Never what was searched for or shown.
type OperatorEvent struct {
	// Operator is who: their account, or zero for the command line.
	Operator uuid.UUID
	Action   string
	// Subjects are what it was done to, by name (user_id, workspace_id), each with an ID prefix (subjectPrefixes).
	Subjects map[string]uuid.UUID
	// ReasonKind is the reason's kind, from the operation's list (customer_request, incident), and Reason the
	// operator's words: kept here, and nowhere a customer reads.
	ReasonKind, Reason string
}

// ForOperator records e in the operator log, through db: a transaction already open, so it's written with the change
// it records or not at all, or a pool, in its own.
func ForOperator(ctx context.Context, db database.Beginner, e OperatorEvent) error {
	raw, err := subjectsJSON(e.Subjects)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO securitylog.operator_events (operator_id, action, subjects, reason_kind,
			reason, request_id, client_network) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			nilIfZero(e.Operator), e.Action, raw, e.ReasonKind, e.Reason, server.RequestID(ctx), clientNetwork(ctx))
		return err
	})
}

// OperatorEventBody is one entry of the operator log, as the console shows it.
type OperatorEventBody struct {
	ID         typeid.SecurityEventID `json:"id" doc:"The entry's ID."`
	OperatorID *typeid.UserID         `json:"operator_id" nullable:"true" doc:"The operator who acted, or null: the install's command line."`
	Operator   *string                `json:"operator" nullable:"true" doc:"The operator's name, or their primary address while they've given none; null for the command line, or an account that's gone." example:"Ada Lovelace"`
	Action     string                 `json:"action" doc:"What they did or read, as operator.<thing>.<what>." example:"operator.person.viewed"`
	Subjects   []Subject              `json:"subjects" nullable:"false" doc:"What it was done to, by type; [] for nothing named."`
	ReasonKind string                 `json:"reason_kind" doc:"The reason's kind; empty for none." example:"customer_request"`
	Reason     string                 `json:"reason" doc:"The operator's words for why; empty for none." example:"Ticket 4512: can't sign in"`
	RequestID  string                 `json:"request_id" doc:"The Request-Id of the request that did it; empty for none." example:"01JF3Q7W5Y4K8P2M6N9R0T1V3X"`
	CreatedAt  time.Time              `json:"created_at" doc:"When, in UTC." example:"2026-12-08T09:30:00Z"`
}

type listOperatorEventsInput struct {
	Filter
	OperatorID typeid.UserID `query:"operator_id" doc:"Only this operator's entries. An operator who isn't an admin reads their own alone, and must name themselves or no one." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
}

type operatorEventsOutput struct {
	Link string              `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []OperatorEventBody `nullable:"false"`
}

func (r *Reader) registerOperators(api huma.API, filters string) {
	huma.Register(api, huma.Operation{
		OperationID: "list-operator-events", Security: auth.Operator(),
		Method: http.MethodGet, Path: "/operator/operator-events", Tags: []string{"Operators"},
		Middlewares: httpapi.NoStore(),
		Summary:     "List the operator log",
		Description: "What the install's operators did and read, newest first: who, what, the IDs it was done to, " +
			"and why. An admin reads everyone's; any other operator their own alone (`operator_id` naming " +
			"someone else is 403). Reading it is itself in the log. " + filters,
	}, r.listOperatorEvents)
}

var errOthersLog = huma.Error403Forbidden("Only admins can read another operator's entries.")

func (r *Reader) listOperatorEvents(ctx context.Context, in *listOperatorEventsInput) (*operatorEventsOutput, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	var only *uuid.UUID
	if !in.OperatorID.IsZero() {
		id := in.OperatorID.UUID()
		only = &id
	}
	if !p.Operates(auth.OperatorAdmin) {
		if only != nil && *only != p.User {
			return nil, errOthersLog
		}
		only = &p.User
	}
	f := in.Filter
	if !f.Since.IsZero() && !f.Until.IsZero() && !f.Since.Before(f.Until) {
		return nil, huma.Error422UnprocessableEntity("The given data was invalid.", &huma.ErrorDetail{
			Location: "query.until", Message: "must be after since"})
	}
	var after *uuid.UUID
	var key uuid.UUID
	if ok, err := f.After(ctx, &key); err != nil {
		return nil, err
	} else if ok {
		after = &key
	}
	rows, err := queryOperatorEvents(ctx, r.db, f, only, after)
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, f.Page, rows, func(e operatorRow) any { return e.ID })
	if err != nil {
		return nil, err
	}
	people, err := r.namedOperators(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]OperatorEventBody, 0, len(rows))
	for _, e := range rows {
		out = append(out, toOperatorBody(e, people))
	}
	subjects := map[string]uuid.UUID{}
	if only != nil {
		subjects["user_id"] = *only
	}
	if err := ForOperator(ctx, r.db, OperatorEvent{Operator: p.User, Action: OperatorLogRead,
		Subjects: subjects}); err != nil {
		return nil, err
	}
	return &operatorEventsOutput{Link: link, Body: out}, nil
}

type operatorRow struct {
	ID                 uuid.UUID
	Operator           *uuid.UUID
	Action             string
	Subjects           map[string]string
	ReasonKind, Reason string
	RequestID          string
	CreatedAt          time.Time
}

func queryOperatorEvents(ctx context.Context, db database.Beginner, f Filter, only, after *uuid.UUID) ([]operatorRow,
	error) {
	var action *string
	if f.Action != "" {
		action = &f.Action
	}
	var since, until *time.Time
	if !f.Since.IsZero() {
		since = &f.Since
	}
	if !f.Until.IsZero() {
		until = &f.Until
	}
	var out []operatorRow
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, operator_id, action, subjects, reason_kind, reason, request_id,
			created_at
			FROM securitylog.operator_events
			WHERE ($1::text IS NULL OR action = $1 OR starts_with(action, $1 || '.'))
			  AND ($2::timestamptz IS NULL OR created_at >= $2)
			  AND ($3::timestamptz IS NULL OR created_at < $3)
			  AND ($4::uuid IS NULL OR id < $4)
			  AND ($5::uuid IS NULL OR operator_id = $5)
			ORDER BY id DESC
			LIMIT $6`, action, since, until, after, only, f.Fetch())
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (operatorRow, error) {
			var e operatorRow
			var subjects []byte
			if err := r.Scan(&e.ID, &e.Operator, &e.Action, &subjects, &e.ReasonKind, &e.Reason, &e.RequestID,
				&e.CreatedAt); err != nil {
				return e, err
			}
			return e, json.Unmarshal(subjects, &e.Subjects)
		})
		return err
	})
	return out, err
}

// namedOperators finds the operators a page names.
func (r *Reader) namedOperators(ctx context.Context, rows []operatorRow) (map[uuid.UUID]Person, error) {
	var ids []uuid.UUID
	for _, e := range rows {
		if e.Operator != nil && !slices.Contains(ids, *e.Operator) {
			ids = append(ids, *e.Operator)
		}
	}
	if len(ids) == 0 {
		return map[uuid.UUID]Person{}, nil
	}
	if r.people == nil {
		return nil, errNoPeople
	}
	return r.people.People(ctx, ids)
}

func toOperatorBody(e operatorRow, people map[uuid.UUID]Person) OperatorEventBody {
	b := OperatorEventBody{ID: typeid.SecurityEventID(e.ID), Action: e.Action, Subjects: []Subject{},
		ReasonKind: e.ReasonKind, Reason: e.Reason, RequestID: e.RequestID, CreatedAt: e.CreatedAt.UTC()}
	if e.Operator != nil {
		b.OperatorID = (*typeid.UserID)(e.Operator)
		if p, ok := people[*e.Operator]; ok {
			b.Operator = displayName(p)
		}
	}
	b.Subjects = subjectsOf(e.Subjects, nil)
	return b
}
