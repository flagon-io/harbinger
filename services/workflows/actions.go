package workflows

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/credential"
	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/mcp"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Actions are the things a run can do. Each is an operation of the API, called through its edge as the workflow
// itself (docs/engineering/workflows.md#who-a-workflow-is): the same operations, scopes, roles and tenancy a person's
// call meets, its role no more than the workflow's owner's, and what it changes recorded as the workflow's. Or a URL,
// through the guarded fetcher. An action that can't be taken here isn't offered, and a workflow can't name it.

// Dispatcher serves a request through the API's router, edge included, as a workflow acting
// (auth.Principal.AsWorkflow): the API's handler (internal/server's Handler.AsWorkflow). Nil in a process without the
// API, where a run's operations can't be called.
type Dispatcher interface {
	AsWorkflow(ctx context.Context, p auth.Principal, r *http.Request) (mcp.Response, error)
}

// WithDispatcher returns the service taking its actions' operations through d: the API's handler.
func (s *Service) WithDispatcher(d Dispatcher) *Service {
	s.dispatch = d
	return s
}

// operate calls an operation as the workflow acting in c, through the API's edge: method on path, under the
// workspace, with body as JSON (nil for none), under the step's key as Idempotency-Key. It answers the operation's
// body on a 2xx; a status that may pass is tried again, and any other refusal fails the run with the operation's
// own message, as a person would read it.
func (s *Service) operate(ctx context.Context, c call, scope, method, path string, body any) ([]byte, error) {
	if s.dispatch == nil {
		return nil, failed("this install's API isn't in this process, so the action can't be taken")
	}
	// A server always reads a body, an empty one included.
	var rd io.Reader = http.NoBody
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, failed("the action's input couldn't be written as JSON")
		}
		rd = bytes.NewReader(raw)
	}
	r, err := http.NewRequestWithContext(ctx, method, "/workspaces/"+c.Workspace.String()+path, rd)
	if err != nil {
		return nil, failed("the action's input names something that can't be asked for")
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Idempotency-Key", c.Key)
	r.Header.Set("User-Agent", UserAgent)
	res, err := s.dispatch.AsWorkflow(ctx, c.principal(scope), r)
	if err != nil {
		return nil, failed("the workflow can't act: %s", err.Error())
	}
	switch {
	case res.Status >= 200 && res.Status < 300:
		return res.Body, nil
	case retryableStatus(res.Status):
		return nil, passing("the API answered %d", res.Status)
	}
	return nil, failed("%s", refusal(res))
}

// refusal is what an operation said refusing a call: its message, and each field's, as the API's errors have them.
func refusal(res mcp.Response) string {
	var e struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	_ = json.Unmarshal(res.Body, &e)
	var msg strings.Builder
	msg.WriteString(cmp.Or(e.Message, http.StatusText(res.Status)))
	for _, field := range slices.Sorted(maps.Keys(e.Errors)) {
		msg.WriteString(" " + field + ": " + strings.Join(e.Errors[field], "; ") + ".")
	}
	return strconv.Itoa(res.Status) + ": " + msg.String()
}

// Input is one of an action's inputs, as the builder's form shows it.
type Input struct {
	Key         string `json:"key" doc:"The input's key, in an action's input." example:"url"`
	Label       string `json:"label" doc:"What a form calls it." example:"URL"`
	Description string `json:"description" doc:"What it's for, and what it takes." example:"An https URL on port 443: the event is posted to it as JSON."`
	Required    bool   `json:"required" doc:"Whether every action of the kind gives it." example:"true"`
	Example     string `json:"example" doc:"A value it could take." example:"https://hooks.example.com/visits"`
}

// call is one attempt at an action: its run's workspace, the workflow, its owner, the run, the chain of workflows that
// led to it (its causation, then itself), its idempotency key (the same on every attempt), its input as rendered, and
// the run's document.
type call struct {
	Workspace typeid.WorkspaceID
	Workflow  typeid.WorkflowID
	Owner     uuid.UUID
	Run       typeid.WorkflowRunID
	Chain     []uuid.UUID
	Key       string
	Input     map[string]string
	Document  Document
}

// principal is the workflow acting in c, for an operation needing scope: a principal with no user, as a workspace's
// own token is, its credential the workflow itself, with that scope alone, and an admin's role at most, which the
// edge lowers to its owner's.
func (c call) principal(scope string) auth.Principal {
	return auth.Principal{Kind: credential.WorkspaceAccessToken, CredentialID: c.Workflow.UUID(),
		Workspace: c.Workspace.UUID(), Role: auth.RoleAdmin, Scopes: []string{scope},
		Workflow: auth.WorkflowActor{ID: c.Workflow.UUID(), Owner: c.Owner, Run: c.Run.UUID(), Chain: c.Chain}}
}

// ActionKind is an action a workflow can take.
type ActionKind struct {
	Name        string
	Title       string
	Description string
	Inputs      []Input
	// check reports what's wrong with an action's input beyond its keys, by key, before it's saved.
	check func(in map[string]string) map[string]string
	// do takes the action once, answering its output, or an error: stepError says whether to try again.
	do func(ctx context.Context, s *Service, c call) (any, error)
	// ready says whether the action can be taken here: the API, for an operation, is in this process.
	ready func(s *Service) bool
}

// operations says whether the API's operations can be called here: what every action but a URL's needs.
func operations(s *Service) bool { return s.dispatch != nil }

// stepError is an action that failed: retry when another attempt may pass (a network error, a timeout, a service
// that couldn't answer just now), never when it won't (the input refused).
type stepError struct {
	msg   string
	retry bool
}

func (e stepError) Error() string { return e.msg }

// failed is an action that failed for good: trying again would fail the same way.
func failed(format string, args ...any) error {
	return stepError{msg: fmt.Sprintf(format, args...)}
}

// passing is an action that failed on what may pass: tried again, on the run's schedule.
func passing(format string, args ...any) error {
	return stepError{msg: fmt.Sprintf(format, args...), retry: true}
}

// retryable says whether err is one another attempt may get past: an action's own say, or any other error, which is
// the network's or a service's, not the input's.
func retryable(err error) bool {
	if se, ok := errors.AsType[stepError](err); ok {
		return se.retry
	}
	return true
}

// retryableStatus says whether a status from a service or a URL may pass on another attempt: a timeout, too many
// requests, and a server's error.
func retryableStatus(status int) bool {
	return slices.Contains([]int{http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout}, status)
}

// catalog is every action, ready here or not, by name.
func catalog() []ActionKind {
	all := []ActionKind{callWebhook, createTask, tagAction(true), tagAction(false), sendMessage}
	slices.SortFunc(all, func(a, b ActionKind) int { return strings.Compare(a.Name, b.Name) })
	return all
}

// actions are the actions ready here, by name.
func (s *Service) actions() map[string]ActionKind {
	out := map[string]ActionKind{}
	for _, a := range catalog() {
		if a.ready == nil || a.ready(s) {
			out[a.Name] = a
		}
	}
	return out
}

// UserAgent is the User-Agent every call to a URL is sent with.
const UserAgent = "Harbinger-Workflows/1"

// callWebhook posts the run's event to a URL, as JSON, through the guarded fetcher.
var callWebhook = ActionKind{
	Name:  "call_webhook",
	Title: "Call a webhook",
	Description: "Posts the event to a URL as JSON, with the workflow and the run, and the step's own " +
		"Idempotency-Key, the same on every attempt. An answer of 2xx succeeds; a timeout, 408, 425, 429 or 5xx is " +
		"tried again; anything else fails the run.",
	Inputs: []Input{{Key: "url", Label: "URL", Required: true, Example: "https://hooks.example.com/visits",
		Description: "An https URL on port 443, on a public address: the event is posted to it as JSON."}},
	check: func(in map[string]string) map[string]string {
		u, err := url.Parse(in["url"])
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
			return map[string]string{"url": "is an https URL on port 443"}
		}
		return nil
	},
	do: func(ctx context.Context, s *Service, c call) (any, error) {
		body, err := json.Marshal(map[string]any{"workflow_id": c.Workflow, "run_id": c.Run,
			"workspace_id": c.Workspace, "event": c.Document}, json.Deterministic(true))
		if err != nil {
			return nil, failed("the event couldn't be written as JSON")
		}
		header := http.Header{"Content-Type": {"application/json"}, "User-Agent": {UserAgent},
			"Idempotency-Key": {c.Key}}
		res, err := s.send.Post(ctx, c.Input["url"], header, body)
		switch {
		case errors.Is(err, fetch.ErrRefused):
			return nil, failed("the URL was refused: it isn't https on port 443, or isn't on a public address")
		case err != nil:
			return nil, passing("the URL couldn't be reached")
		case res.Status >= 200 && res.Status < 300:
			return map[string]any{"status": res.Status}, nil
		case retryableStatus(res.Status):
			return nil, passing("the URL answered %d", res.Status)
		}
		return nil, failed("the URL answered %s", strconv.Itoa(res.Status))
	},
}
