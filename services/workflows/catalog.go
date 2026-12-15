package workflows

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/httpapi"
)

// What a workspace's workflows can use: the event types that can trigger them, and the actions they can take, each
// listed only where it works, so the builder's form offers nothing a save would refuse.

// TriggerType is an event type a workflow can follow.
type TriggerType struct {
	Name        string `json:"name" doc:"The type's name: what a trigger's event_types names." example:"task.completed"`
	Description string `json:"description" doc:"When it happens." example:"A task was closed: done, or won't do."`
	Subject     string `json:"subject" doc:"The kind of thing it's about: one record of that kind is what a date trigger times." example:"task"`
}

// ActionType is an action a workflow can take.
type ActionType struct {
	Name        string  `json:"name" doc:"The action's name: what an action's type names." example:"call_webhook"`
	Title       string  `json:"title" doc:"What a form calls it." example:"Call a webhook"`
	Description string  `json:"description" doc:"What it does, and when it's tried again." example:"Posts the event to a URL as JSON."`
	Inputs      []Input `json:"inputs" nullable:"false" doc:"What it takes, each a template over the event's fields."`
}

type catalogInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type triggersOutput struct {
	Link string        `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []TriggerType `nullable:"false"`
}

type actionsOutput struct {
	Link string       `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []ActionType `nullable:"false"`
}

func (s *Service) registerCatalog(api huma.API) {
	tags := []string{"Workflows"}
	huma.Register(api, huma.Operation{
		OperationID: "list-workflow-triggers", Method: http.MethodGet,
		Path: "/workspaces/{" + httpapi.WorkspaceParam + "}/workflow-triggers", Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()), Summary: "List the event types a workflow can follow",
		Description: "Every public event type a service records, which a workflow's trigger can name, by name, a " +
			"page at a time.",
	}, s.listTriggers)
	huma.Register(api, huma.Operation{
		OperationID: "list-workflow-actions", Method: http.MethodGet,
		Path: "/workspaces/{" + httpapi.WorkspaceParam + "}/workflow-actions", Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()), Summary: "List the actions a workflow can take",
		Description: "Every action a workflow's run can take here, by name, with the inputs each takes, a page at a " +
			"time. An action whose service this install doesn't reach isn't listed.",
	}, s.listActions)
}

func (s *Service) listTriggers(ctx context.Context, in *catalogInput) (*triggersOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []TriggerType
	for _, t := range s.public() {
		if (!ok || t.Name > after) && len(rows) < int(in.Fetch()) {
			rows = append(rows, TriggerType{Name: t.Name, Description: strings.TrimSpace(t.Description),
				Subject: t.Subject})
		}
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(t TriggerType) any { return t.Name })
	if err != nil {
		return nil, err
	}
	return &triggersOutput{Link: link, Body: rows}, nil
}

func (s *Service) listActions(ctx context.Context, in *catalogInput) (*actionsOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	ready := s.actions()
	var rows []ActionType
	for _, a := range catalog() {
		if _, here := ready[a.Name]; !here || ok && a.Name <= after || len(rows) >= int(in.Fetch()) {
			continue
		}
		inputs := a.Inputs
		if inputs == nil {
			inputs = []Input{}
		}
		rows = append(rows, ActionType{Name: a.Name, Title: a.Title, Description: a.Description, Inputs: inputs})
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(a ActionType) any { return a.Name })
	if err != nil {
		return nil, err
	}
	return &actionsOutput{Link: link, Body: rows}, nil
}
