package client

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"net/http"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The endpoints for the assistant (services/ai): the official catalog, its recommendation for the interview's answers,
// and a workspace's setup plan, read, and saved as a person. The catalog, the answers, the recommendation and the plan
// travel as the service writes them (services/apps' Catalog, Answers, Recommendation and SetupPlan), raw: the
// assistant hands them to the model as they are.
const (
	// CatalogPath is the official catalog: nothing in; the catalog out, 200.
	CatalogPath = "/catalog"
	// RecommendationsPath is the catalog's recommendation: the answers in; the recommendation out, 200, or 422,
	// with a message, for an answer the catalog doesn't offer.
	RecommendationsPath = "/recommendations"
	// SetupPlanLookupsPath is a workspace's plan: SetupPlanLookup in; the plan out, 200, or 404 for none.
	SetupPlanLookupsPath = "/setup-plan-lookups"
	// SetupPlansPath saves a workspace's plan as a person, by the role the service finds them in: SetupPlanSave in;
	// the plan out, 200; 403 for a person who isn't an owner or admin; 404 for one not in the workspace; 422, with a
	// message, for a plan the catalog can't have.
	SetupPlansPath = "/setup-plans"
)

// SetupPlanLookup names the workspace.
type SetupPlanLookup struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// SetupPlanSave is a plan to save, and who's saving it where.
type SetupPlanSave struct {
	User      typeid.UserID      `json:"user_id"`
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Plan      jsontext.Value     `json:"plan"`
}

// RefusedError is a call the service refused: 403 for a role that may not, 422 for answers or a plan the catalog can't
// have.
type RefusedError struct{ Status int }

func (e *RefusedError) Error() string { return fmt.Sprintf("apps: refused (%d)", e.Status) }

// ErrNoPlan is a workspace without a setup plan.
var ErrNoPlan = errors.New("apps: no setup plan")

// Catalog returns the official catalog.
func (c *Client) Catalog(ctx context.Context) (jsontext.Value, error) {
	var out jsontext.Value
	status, err := c.rpc.Post(ctx, CatalogPath, struct{}{}, &out)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("apps: catalog: %d", status)
	}
	return out, err
}

// Recommend returns the catalog's recommendation for the answers, or *RefusedError for answers it doesn't offer.
func (c *Client) Recommend(ctx context.Context, answers jsontext.Value) (jsontext.Value, error) {
	return c.refusable(ctx, RecommendationsPath, answers)
}

// SetupPlan returns the workspace's setup plan, or ErrNoPlan.
func (c *Client) SetupPlan(ctx context.Context, workspace uuid.UUID) (jsontext.Value, error) {
	var out jsontext.Value
	status, err := c.rpc.Post(ctx, SetupPlanLookupsPath, SetupPlanLookup{Workspace: typeid.WorkspaceID(workspace)}, &out)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusNotFound:
		return nil, ErrNoPlan
	case status != http.StatusOK:
		return nil, fmt.Errorf("apps: setup plan: %d", status)
	}
	return out, nil
}

// SaveSetupPlan saves the workspace's plan as user: auth.ErrNoWorkspace when they're not in it, *RefusedError when
// their role may not or the plan isn't one the catalog can have.
func (c *Client) SaveSetupPlan(ctx context.Context, user, workspace uuid.UUID, plan jsontext.Value) (jsontext.Value, error) {
	out, err := c.refusable(ctx, SetupPlansPath, SetupPlanSave{User: typeid.UserID(user),
		Workspace: typeid.WorkspaceID(workspace), Plan: plan})
	var refused *RefusedError
	if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		return nil, auth.ErrNoWorkspace
	}
	return out, err
}

// refusable posts in to path, and answers what came back, or *RefusedError.
func (c *Client) refusable(ctx context.Context, path string, in any) (jsontext.Value, error) {
	var out jsontext.Value
	status, err := c.rpc.Post(ctx, path, in, &out)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusOK:
		return out, nil
	case status == http.StatusForbidden, status == http.StatusNotFound, status == http.StatusUnprocessableEntity:
		return nil, &RefusedError{Status: status}
	}
	return nil, fmt.Errorf("apps: %s: %d", path, status)
}
