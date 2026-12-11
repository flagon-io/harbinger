package automation

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/flagon-io/harbinger/internal/fetch"
	"github.com/flagon-io/harbinger/internal/typeid"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
)

// Actions are the things a run can do. Each calls another service only through its client, over HTTP, in process or
// remote, never as Go and never its tables (docs/engineering/architecture.md#how-services-talk-to-each-other), or a
// URL through the guarded fetcher. An action whose service isn't wired here isn't offered, and a workflow can't name it.

// Clients are the services actions call, each through its client: nil for one this process doesn't reach.
type Clients struct {
	// Tasks makes a task as the workspace: the tasks service's client.
	Tasks interface {
		Create(ctx context.Context, in tasksclient.CreateRequest) (tasksclient.Created, error)
	}
	// Tags puts a tag on a record, or takes it off, as the workspace: the records service's client.
	Tags interface {
		SetTag(ctx context.Context, in recordsclient.TagRequest) error
	}
	// Messages sends a message as the workspace: the messaging service's client.
	Messages interface {
		SendAs(ctx context.Context, workspace typeid.WorkspaceID, in messagingclient.Send) (messagingclient.Sent, bool, error)
	}
}

// Input is one of an action's inputs, as the builder's form shows it.
type Input struct {
	Key         string `json:"key" doc:"The input's key, in an action's input." example:"url"`
	Label       string `json:"label" doc:"What a form calls it." example:"URL"`
	Description string `json:"description" doc:"What it's for, and what it takes." example:"An https URL on port 443: the event is posted to it as JSON."`
	Required    bool   `json:"required" doc:"Whether every action of the kind gives it." example:"true"`
	Example     string `json:"example" doc:"A value it could take." example:"https://hooks.example.com/visits"`
}

// call is one attempt at an action: its run's workspace, the run and the step, its idempotency key (the same on every
// attempt), its input as rendered, and the run's document.
type call struct {
	Workspace typeid.WorkspaceID
	Workflow  typeid.WorkflowID
	Run       typeid.WorkflowRunID
	Key       string
	Input     map[string]string
	Document  Document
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
	// ready says whether the action can be taken here: its service's client is wired.
	ready func(s *Service) bool
}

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
