package activity

import (
	"context"
	"encoding/json/v2"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/services/activity/internal/store"
	tasksclient "github.com/flagon-io/harbinger/services/tasks/client"
)

// EventFollower implements service.Consumer: the tasks service's events about a record go on its timeline, as
// entries, once each however often they're applied.
func (s *Service) EventFollower() *events.Follower {
	s.followerOnce.Do(func() {
		var subs []events.Subscription
		if s.tasks != nil {
			subs = append(subs, events.Subscription{Name: Name + ".timeline.tasks", Source: s.tasks,
				Types: tasksclient.EventTypes(), Handle: s.taskEntry})
		}
		s.follower = events.NewFollower(s.pool, Name, subs...)
	})
	return s.follower
}

// taskEntry puts e, a task's event, on its record's timeline, in tx, the subscription's; a task on no record, or on
// an object the directory doesn't know, puts nothing anywhere.
func (s *Service) taskEntry(ctx context.Context, tx pgx.Tx, e events.Event) error {
	if e.Workspace == uuid.Nil() {
		return nil
	}
	var task tasksclient.Task
	if err := json.Unmarshal(e.Data, &task); err != nil {
		return events.Permanent(err)
	}
	if task.Record == nil {
		return nil
	}
	ref, known := s.parse(task.Record.Object, task.Record.ID)
	if !known {
		return nil // an object no longer known: nowhere to put it
	}
	data := entryData{Title: task.Title}
	id := task.Task.UUID()
	data.TaskID = &id
	if task.Assignee != nil {
		a := task.Assignee.UUID()
		data.AssigneeID = &a
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return events.Permanent(err)
	}
	params := store.AddEntryParams{ID: uuid.NewV7(), EventID: e.ID, Type: e.Type, ActorID: actor(e.Actor),
		ObjectKey: ref.Object, RecordID: ref.ID, Data: raw, OccurredAt: e.OccurredAt}
	if e.Actor.Kind == events.ActorWorkflow {
		params.ActorWorkflowID, params.ActorWorkflowRunID, params.ActorWorkflowOwnerID = &e.Actor.ID, &e.Actor.Run,
			&e.Actor.User
	}
	return store.New(tx).AddEntry(ctx, params)
}

// parse is the record object and id name, and whether the directory knows it.
func (s *Service) parse(object, id string) (recordref.Ref, bool) {
	ref, err := s.directory.Parse(object, id)
	return ref, err == nil
}

// actor is the person who did what an event records: its user, or the person an app acted for; nil for anyone else,
// a workflow included, which acted itself: its owner is beside it, not the actor.
func actor(a events.Actor) *uuid.UUID {
	switch {
	case a.Kind == events.ActorWorkflow:
		return nil
	case a.Kind == events.ActorUser && a.ID != uuid.Nil():
		return &a.ID
	case a.User != uuid.Nil():
		return &a.User
	}
	return nil
}
