// Package client is the tasks service's client: the events it records, which followers decode, its log, as a
// follower reads it, and making a task as a workspace, over HTTP (internal/rpc), in process or remote.
package client

import (
	"context"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// TaskObject is a task's object key, as a record's life names it.
const TaskObject = "tasks.task"

// EventNamespaces are the namespaces tasks' events are named in: task, theirs alone.
var EventNamespaces = []string{"task"}

// Record is the record a task is on, as an event carries it: its object's key and its ID, a TypeID of its records.
type Record struct {
	Object string `json:"object"`
	ID     string `json:"id"`
}

// Task is a task as its events carry it: its ID, its title, the record it's on (nil for none), its assignee (nil for
// nobody), and notify, the members to tell, the one who acted never among them.
type Task struct {
	Task     typeid.TaskID   `json:"task_id"`
	Title    string          `json:"title"`
	Record   *Record         `json:"record"`
	Assignee *typeid.UserID  `json:"assignee_id"`
	Notify   []typeid.UserID `json:"notify"`
}

// TaskCreated is a task made.
var TaskCreated = events.Type[Task]{Name: "task.created", Version: 1, Subject: "task", Visibility: events.Public,
	Scope: scope.TasksRead,
	Description: "A task was made, on a record or on none. It carries its title, its record and its assignee; " +
		"task.assigned follows when it was made for someone."}

// TaskAssigned is a task given to a member: notify is them, unless they gave it to themselves.
var TaskAssigned = events.Type[Task]{Name: "task.assigned", Version: 1, Subject: "task", Visibility: events.Public,
	Scope:       scope.TasksRead,
	Description: "A task was given to a member, when it was made or since. Its notify is them, unless they acted."}

// TaskCompleted is a task done or set aside: notify is its maker, unless they did it.
var TaskCompleted = events.Type[Task]{Name: "task.completed", Version: 1, Subject: "task", Visibility: events.Public,
	Scope:       scope.TasksRead,
	Description: "A task was closed: done, or won't do. Its notify is whoever made it, unless they closed it."}

// TaskReopened is a closed task opened again.
var TaskReopened = events.Type[Task]{Name: "task.reopened", Version: 1, Subject: "task", Visibility: events.Public,
	Scope:       scope.TasksRead,
	Description: "A closed task was opened again. Its notify is its assignee, unless they reopened it."}

// EventTypes are every type of event tasks records.
func EventTypes() []events.Declaration {
	return []events.Declaration{TaskCreated.Declared(), TaskAssigned.Declared(), TaskCompleted.Declared(),
		TaskReopened.Declared()}
}

// Client calls the tasks service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// TASKS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Events is tasks' log, as a follower reads it, through this client.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "tasks") }

// CreatePath is the endpoint making a task as the workspace itself, for a service acting for it (a workflow's run):
// CreateRequest in; Created out, 201 for a task made, 200 for the same create sent again. 422 is a request no task
// can be made from, 409 an ID another task holds: either fails the same way every time.
const CreatePath = "/tasks"

// CreateRequest is a task to make in a workspace: its ID, made by the caller (a task_ TypeID over a UUIDv7), so the
// same create sent again makes nothing more; its title; and, optionally, its description, its assignee, the day it's
// due by and the record it's on.
type CreateRequest struct {
	Workspace   typeid.WorkspaceID `json:"workspace_id"`
	ID          typeid.TaskID      `json:"id"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Assignee    *typeid.UserID     `json:"assignee_id"`
	DueOn       string             `json:"due_on"`
	Record      *Record            `json:"record"`
}

// Created is the task a create made, or found made already.
type Created struct {
	Task typeid.TaskID `json:"task_id"`
}

// RefusedError is a create refused for what it asked, not for the service being out of reach: sent again, it fails the
// same way.
type RefusedError struct{ Status int }

func (e *RefusedError) Error() string {
	return fmt.Sprintf("tasks: the task was refused: %d %s", e.Status, http.StatusText(e.Status))
}

// Create makes the task as the workspace itself: no person made it.
func (c *Client) Create(ctx context.Context, in CreateRequest) (Created, error) {
	var out Created
	status, err := c.rpc.Post(ctx, CreatePath, in, &out)
	switch {
	case err != nil:
		return out, err
	case status == http.StatusOK || status == http.StatusCreated:
		return out, nil
	case status >= 400 && status < 500 && status != http.StatusTooManyRequests:
		return out, &RefusedError{Status: status}
	}
	return out, fmt.Errorf("tasks: create: %d", status)
}
