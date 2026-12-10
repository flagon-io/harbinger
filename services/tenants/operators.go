package tenants

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/securitylog"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/tenants/internal/store"
)

// Workspaces as the install's operators see them (docs/engineering/operators.md#a-workspace): found through the
// directory (tenants.workspace_directory), the one place that reads across workspaces, holding only what finds one;
// and read one at a time, in the workspace as its tenant, which the edge makes it for an operator session alone. Every
// read writes the operator log.

// OperatorWorkspaceResult is a workspace the operator search found.
type OperatorWorkspaceResult struct {
	ID        typeid.WorkspaceID `json:"id" doc:"The workspace's ID."`
	Name      string             `json:"name" doc:"Its name." example:"Acme"`
	Slug      string             `json:"slug" doc:"Its address." example:"acme"`
	CreatedAt time.Time          `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
}

// OperatorWorkspaceOwner is one of a workspace's owners.
type OperatorWorkspaceOwner struct {
	UserID typeid.UserID `json:"user_id" doc:"Their account's ID."`
	Name   *string       `json:"name" nullable:"true" doc:"Their name, once they've given one." example:"Ada Lovelace"`
}

// OperatorWorkspaceDomain is one of a workspace's domains.
type OperatorWorkspaceDomain struct {
	Domain     string     `json:"domain" doc:"The domain." example:"example.com"`
	VerifiedAt *time.Time `json:"verified_at" nullable:"true" doc:"When it was verified, in UTC, or null: it isn't." example:"2026-12-08T09:30:00Z"`
}

// OperatorWorkspace is a workspace as an operator sees it: never its content, its members' addresses or a secret.
type OperatorWorkspace struct {
	ID        typeid.WorkspaceID        `json:"id" doc:"The workspace's ID."`
	Name      string                    `json:"name" doc:"Its name." example:"Acme"`
	Slug      string                    `json:"slug" doc:"Its address." example:"acme"`
	CreatedAt time.Time                 `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-08T09:30:00Z"`
	Plan      *WorkspacePlan            `json:"plan,omitempty" required:"false" doc:"Its plan, with any operator's grant over it; absent where the installation doesn't bill."`
	Members   int64                     `json:"members" doc:"How many members it has." example:"12"`
	Owners    []OperatorWorkspaceOwner  `json:"owners" nullable:"false" doc:"Its owners."`
	Domains   []OperatorWorkspaceDomain `json:"domains" nullable:"false" doc:"Its domains, verified or not, by name."`
}

type searchWorkspacesInput struct {
	httpapi.Page
	Q string `query:"q" minLength:"1" maxLength:"253" required:"true" doc:"A workspace's ID, its slug or a verified domain of its, exactly, or the start of its name." example:"acme"`
}

type searchWorkspacesOutput struct {
	Link string                    `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []OperatorWorkspaceResult `nullable:"false"`
}

type operatorWorkspaceOutput struct {
	Body OperatorWorkspace
}

func (s *Service) registerOperators(api huma.API) {
	tags := []string{"Operators"}
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "list-operator-workspaces", Security: auth.Operator(auth.OperatorSupport, auth.OperatorBilling),
		Method: http.MethodGet, Path: "/operator/workspaces", Tags: tags,
		Middlewares: noStore,
		Summary:     "Find a workspace",
		Description: "The workspaces with this ID, slug or verified domain, or whose name starts with it, however " +
			"it's cased, by ID. The operator log keeps that a search was made and what it found, never what was " +
			"typed. For support and billing.",
	}, s.searchWorkspaces)
	huma.Register(api, huma.Operation{
		OperationID: "get-operator-workspace", Security: auth.Operator(auth.OperatorSupport, auth.OperatorBilling),
		Method: http.MethodGet, Path: "/operator/workspaces/{workspaceId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "Get a workspace",
		Description: "A workspace as an operator sees it: its name and address, its plan where the installation " +
			"bills, how many members it has, its owners and its domains. Never its content. In the operator log. For " +
			"support and billing.",
	}, s.getOperatorWorkspace)
}

// operatorFrom is the operator ctx acts for, by their operator session.
func operatorFrom(ctx context.Context) (auth.Principal, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok || p.Kind != credential.OperatorSession || p.User == uuid.Nil() {
		return auth.Principal{}, errSignIn
	}
	return p, nil
}

func (s *Service) searchWorkspaces(ctx context.Context, in *searchWorkspacesInput) (*searchWorkspacesOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	var after uuid.UUID
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	query := strings.TrimSpace(in.Q)
	params := store.SearchDirectoryParams{Query: query, RowLimit: in.Fetch()}
	var id typeid.WorkspaceID
	if id.UnmarshalText([]byte(query)) == nil {
		w := id.UUID()
		params.ID = &w
	}
	if ok {
		params.After = &after
	}
	rows, err := store.New(s.pool).SearchDirectory(ctx, params)
	if err != nil {
		return nil, err
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(r store.SearchDirectoryRow) any { return r.ID })
	if err != nil {
		return nil, err
	}
	out := make([]OperatorWorkspaceResult, 0, len(rows))
	for _, r := range rows {
		out = append(out, OperatorWorkspaceResult{ID: typeid.WorkspaceID(r.ID), Name: r.Name, Slug: r.Slug,
			CreatedAt: r.CreatedAt.UTC()})
	}
	if len(out) == 0 {
		err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
			Action: securitylog.OperatorSearched})
	}
	for _, w := range out {
		if err != nil {
			break
		}
		err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
			Action: securitylog.OperatorSearched, Subjects: map[string]uuid.UUID{"workspace_id": w.ID.UUID()}})
	}
	if err != nil {
		return nil, err
	}
	return &searchWorkspacesOutput{Link: link, Body: out}, nil
}

func (s *Service) getOperatorWorkspace(ctx context.Context, in *workspaceInput) (*operatorWorkspaceOutput, error) {
	op, err := operatorFrom(ctx)
	if err != nil {
		return nil, err
	}
	workspace := in.WorkspaceID.UUID()
	var (
		row     store.OperatorWorkspaceRow
		owners  []uuid.UUID
		domains []store.VerifiedDomainsRow
	)
	err = database.InTenant(ctx, s.pool, workspace, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if row, err = q.OperatorWorkspace(ctx); err != nil {
			return err
		}
		if owners, err = q.Owners(ctx); err != nil {
			return err
		}
		domains, err = q.VerifiedDomains(ctx)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	people, err := s.peopleByID(ctx, owners)
	if err != nil {
		return nil, err
	}
	w := OperatorWorkspace{ID: in.WorkspaceID, Name: row.Name, Slug: row.Slug, CreatedAt: row.CreatedAt.UTC(),
		Plan: s.planOf(row.Plan, row.PlanStatus, row.Complimentary, utc(row.ComplimentaryEndsAt)), Members: row.Members,
		Owners:  make([]OperatorWorkspaceOwner, 0, len(owners)),
		Domains: make([]OperatorWorkspaceDomain, 0, len(domains))}
	for _, o := range owners {
		w.Owners = append(w.Owners, OperatorWorkspaceOwner{UserID: typeid.UserID(o), Name: people[o].Name})
	}
	for _, d := range domains {
		var verified *time.Time
		if d.VerifiedAt.Valid {
			t := d.VerifiedAt.Time.UTC()
			verified = &t
		}
		w.Domains = append(w.Domains, OperatorWorkspaceDomain{Domain: d.Domain, VerifiedAt: verified})
	}
	err = securitylog.ForOperator(ctx, s.pool, securitylog.OperatorEvent{Operator: op.User,
		Action: securitylog.OperatorWorkspaceViewed, Subjects: map[string]uuid.UUID{"workspace_id": workspace}})
	if err != nil {
		return nil, err
	}
	return &operatorWorkspaceOutput{Body: w}, nil
}
