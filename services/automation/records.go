package automation

import (
	"context"
	"crypto/sha256"
	"errors"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
	recordsclient "github.com/flagon-io/harbinger/services/records/client"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
)

// The actions on a workspace's records: a task made, a tag put on or taken off. Each calls its service through its
// client as the workspace itself, under an ID or an effect that's the same on every attempt, so an attempt repeated
// after a lost answer changes nothing.

// MaxDueInDays is the furthest a task a workflow makes can be due.
const MaxDueInDays = 3650

var recordInputs = []Input{
	{Key: "record_object", Label: "Record's object", Example: "customers.customer",
		Description: "The object of the record it's on, by its key: with record_id, or neither."},
	{Key: "record_id", Label: "Record", Example: "{{ data.customer_id }}",
		Description: "The record's ID, a TypeID of its object's records: usually a field of the event."},
}

// checkRecord says what's wrong with an action's record: given whole, or not at all.
func checkRecord(in map[string]string) map[string]string {
	if (in["record_object"] == "") != (in["record_id"] == "") {
		return map[string]string{"record_id": "is given with record_object, or neither is"}
	}
	return nil
}

// templated reports whether v is filled in from the event as a run renders it: checked then, not when it's saved.
func templated(v string) bool { return templatePattern.MatchString(v) }

// stepID is a UUIDv7 that's the same on every attempt at a step: the run's time, and the rest from its key. A thing
// an action makes under it is made once however often the action is tried.
func stepID(run typeid.WorkflowRunID, key string) uuid.UUID {
	sum := sha256.Sum256([]byte(key))
	r := run.UUID()
	var id uuid.UUID
	copy(id[:6], r[:6])
	copy(id[6:], sum[:10])
	id[6] = 0x70 | id[6]&0x0f
	id[8] = 0x80 | id[8]&0x3f
	return id
}

// refused is an error from a service saying it refused what was asked: the same input fails the same way again.
func refused(err error) bool {
	var task *tasksclient.RefusedError
	var record *recordsclient.RefusedError
	return errors.As(err, &task) || errors.As(err, &record)
}

var createTask = ActionKind{
	Name:  "create_task",
	Title: "Create a task",
	Description: "Makes a task, as the workspace, on a record or on none, for a member or for nobody, due some days " +
		"after the run. It's made once however often it's tried.",
	Inputs: append([]Input{
		{Key: "title", Label: "Title", Required: true, Example: "Call {{ data.customer_name }} about renewing",
			Description: "What's to be done: up to 200 characters, as rendered."},
		{Key: "description", Label: "Description", Example: "Renews on {{ data.renews_on }}.",
			Description: "More about it."},
		{Key: "assignee_id", Label: "Assignee", Example: "user_01kc54x3swfmn9p7jcbnq7z2mv",
			Description: "The member it's for, by their ID (a user_ TypeID), or a field of the event naming one."},
		{Key: "due_in_days", Label: "Due in days", Example: "2",
			Description: "How many days after the run it's due by, 0 to 3650: none for no due day."},
	}, recordInputs...),
	check: func(in map[string]string) map[string]string {
		out := checkRecord(in)
		if out == nil {
			out = map[string]string{}
		}
		if v := in["assignee_id"]; v != "" && !templated(v) {
			if _, err := typeid.Parse[typeid.UserID](v); err != nil {
				out["assignee_id"] = "is a member's ID: a user_ TypeID"
			}
		}
		if v := in["due_in_days"]; v != "" && !templated(v) {
			if n, err := strconv.Atoi(v); err != nil || n < 0 || n > MaxDueInDays {
				out["due_in_days"] = "is a whole number of days, 0 to 3650"
			}
		}
		return out
	},
	ready: func(s *Service) bool { return s.clients.Tasks != nil },
	do: func(ctx context.Context, s *Service, c call) (any, error) {
		req := tasksclient.CreateRequest{Workspace: c.Workspace, ID: typeid.TaskID(stepID(c.Run, c.Key)),
			Title: strings.TrimSpace(c.Input["title"]), Description: strings.TrimSpace(c.Input["description"])}
		if req.Title == "" {
			return nil, failed("the task's title rendered empty")
		}
		if len(req.Title) > 200 {
			req.Title = strings.ToValidUTF8(req.Title[:200], "")
		}
		if v := strings.TrimSpace(c.Input["assignee_id"]); v != "" {
			u, err := typeid.Parse[typeid.UserID](v)
			if err != nil {
				return nil, failed("the assignee rendered as %q, which isn't a member's ID", v)
			}
			req.Assignee = &u
		}
		if v := strings.TrimSpace(c.Input["due_in_days"]); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > MaxDueInDays {
				return nil, failed("due in days rendered as %q, which isn't 0 to 3650", v)
			}
			req.DueOn = s.now().UTC().AddDate(0, 0, n).Format(time.DateOnly)
		}
		if o, id := strings.TrimSpace(c.Input["record_object"]), strings.TrimSpace(c.Input["record_id"]); o != "" || id != "" {
			req.Record = &tasksclient.Record{Object: o, ID: id}
		}
		made, err := s.clients.Tasks.Create(ctx, req)
		switch {
		case refused(err):
			return nil, failed("%s", err.Error())
		case err != nil:
			return nil, passing("the tasks service couldn't be reached")
		}
		return map[string]any{"task_id": made.Task}, nil
	},
}

// tagAction puts a tag on a record (on), or takes it off.
func tagAction(on bool) ActionKind {
	k := ActionKind{
		Name:  "add_tag",
		Title: "Tag a record",
		Description: "Puts a tag on a record, as the workspace. A tag already on it stays as it was; an archived tag " +
			"fails the run.",
		Inputs: append([]Input{{Key: "tag_id", Label: "Tag", Required: true, Example: "tag_01kc5d0ksweqhgkcb9mqsmyq4v",
			Description: "The tag, by its ID (a tag_ TypeID)."}}, recordInputs...),
		check: func(in map[string]string) map[string]string {
			out := map[string]string{}
			if v := in["tag_id"]; !templated(v) {
				if _, err := typeid.Parse[typeid.TagID](v); err != nil {
					out["tag_id"] = "is a tag's ID: a tag_ TypeID"
				}
			}
			if in["record_id"] == "" {
				out["record_id"] = "is required"
			}
			if in["record_object"] == "" {
				out["record_object"] = "is required"
			}
			return out
		},
		ready: func(s *Service) bool { return s.clients.Tags != nil },
		do: func(ctx context.Context, s *Service, c call) (any, error) {
			tag, err := typeid.Parse[typeid.TagID](strings.TrimSpace(c.Input["tag_id"]))
			if err != nil {
				return nil, failed("the tag rendered as %q, which isn't a tag's ID", c.Input["tag_id"])
			}
			err = s.clients.Tags.SetTag(ctx, recordsclient.TagRequest{Workspace: c.Workspace, Tag: tag, On: on,
				Object: strings.TrimSpace(c.Input["record_object"]), Record: strings.TrimSpace(c.Input["record_id"])})
			switch {
			case refused(err):
				return nil, failed("%s", err.Error())
			case err != nil:
				return nil, passing("the records service couldn't be reached")
			}
			return nil, nil
		},
	}
	if !on {
		k.Name, k.Title = "remove_tag", "Untag a record"
		k.Description = "Takes a tag off a record, as the workspace. A tag that isn't on it is fine."
	}
	return k
}
