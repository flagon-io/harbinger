package activity

import (
	"context"
	"encoding/json/v2"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/recordref"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/activity/internal/store"
)

// TimelineItem is one thing on a record's timeline: a comment, or an entry another app's event put there.
type TimelineItem struct {
	ID         string         `json:"id" doc:"The comment's ID, or the entry's." example:"entry_01kc5d0ksweqhgkcb9mqsmyq4v"`
	Kind       string         `json:"kind" enum:"comment,entry" doc:"Whether it's a comment or an entry." example:"entry"`
	OccurredAt time.Time      `json:"occurred_at" doc:"When it happened, in UTC: a comment's writing, an entry's event." example:"2026-12-10T09:30:00Z"`
	ActorID    *typeid.UserID `json:"actor_id" nullable:"true" doc:"Who did it, or null for a workflow, a workspace's own token or the platform."`
	Workflow   *WorkflowActor `json:"workflow,omitempty" required:"false" doc:"The workflow that did it, for an entry a workflow's action made."`
	Comment    *Comment       `json:"comment,omitempty" required:"false" doc:"The comment, for a comment."`
	Entry      *Entry         `json:"entry,omitempty" required:"false" doc:"The entry, for an entry."`
}

// WorkflowActor is a workflow that did what an entry records, the run it did it in, and the member who owns it, whose
// role bounded what it could do.
type WorkflowActor struct {
	ID      typeid.WorkflowID    `json:"id" doc:"The workflow." example:"workflow_01kc5d0ksweqhgkcb9mqsmyq4v"`
	RunID   typeid.WorkflowRunID `json:"run_id" doc:"The run it acted in." example:"workflowrun_01kc5d0ksweqhgkcb9mqsmyq4v"`
	OwnerID typeid.UserID        `json:"owner_id" doc:"The member who owns the workflow." example:"user_01kc54x3swfmn9p7jcbnq7z2mv"`
}

// Entry is what an event put on a record's timeline.
type Entry struct {
	Type string    `json:"type" doc:"The event's type." example:"task.completed"`
	Data EntryData `json:"data" doc:"What it concerns."`
}

// EntryData is what an entry concerns: for a task's, the task.
type EntryData struct {
	TaskID     *typeid.TaskID `json:"task_id,omitempty" required:"false" doc:"The task, for a task's entry."`
	Title      string         `json:"title,omitempty" required:"false" doc:"The task's title when it happened." example:"Call about the side gate"`
	AssigneeID *typeid.UserID `json:"assignee_id,omitempty" required:"false" doc:"Whom the task was for, when it happened."`
}

type timelineInput struct {
	recordref.InRecord
	httpapi.Page
	Kind string `query:"kind" doc:"What to show: comments, entries, or both, comma-separated; both when left out." example:"comments,entries"`
}

type timelineOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []TimelineItem `nullable:"false"`
}

func (s *Service) timeline(ctx context.Context, in *timelineInput) (*timelineOutput, error) {
	t, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	params := store.TimelineParams{WithComments: in.Kind == "", WithEntries: in.Kind == ""}
	for k := range strings.SplitSeq(in.Kind, ",") {
		switch strings.TrimSpace(k) {
		case "comments":
			params.WithComments = true
		case "entries":
			params.WithEntries = true
		case "":
		default:
			return nil, invalid("query.kind", "is comments, entries, or both, comma-separated")
		}
	}
	ref, name, err := s.record(ctx, t, in.InRecord)
	if err != nil {
		return nil, err
	}
	var after timeKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params.ObjectKey, params.RecordID, params.RowLimit = ref.Object, ref.ID, in.Fetch()
	if ok {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	var out []TimelineItem
	var link string
	err = s.inTenant(ctx, t, func(_ pgx.Tx, q *store.Queries) error {
		rows, err := q.Timeline(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.TimelineRow) any {
			return timeKey{At: r.OccurredAt, ID: r.ID}
		})
		if err != nil {
			return err
		}
		var commentIDs, entryIDs []uuid.UUID
		for _, r := range rows {
			if r.Kind == "comment" {
				commentIDs = append(commentIDs, r.ID)
			} else {
				entryIDs = append(entryIDs, r.ID)
			}
		}
		comments := map[uuid.UUID]Comment{}
		if len(commentIDs) > 0 {
			got, err := q.CommentsByID(ctx, commentIDs)
			if err != nil {
				return err
			}
			for _, c := range s.show(got, map[recordref.Ref]string{ref: name}) {
				comments[c.ID.UUID()] = c
			}
		}
		entries := map[uuid.UUID]store.ActivityEntry{}
		if len(entryIDs) > 0 {
			got, err := q.EntriesByID(ctx, entryIDs)
			if err != nil {
				return err
			}
			for _, e := range got {
				entries[e.ID] = e
			}
		}
		out = make([]TimelineItem, 0, len(rows))
		for _, r := range rows {
			item := TimelineItem{Kind: r.Kind, OccurredAt: r.OccurredAt.UTC()}
			if r.Kind == "comment" {
				c, ok := comments[r.ID]
				if !ok {
					continue
				}
				item.ID, item.ActorID, item.Comment = c.ID.String(), c.AuthorID, &c
			} else {
				e, ok := entries[r.ID]
				if !ok {
					continue
				}
				var data entryData
				if err := json.Unmarshal(e.Data, &data); err != nil {
					return err
				}
				entry := Entry{Type: e.Type, Data: EntryData{Title: data.Title}}
				if data.TaskID != nil {
					task := typeid.TaskID(*data.TaskID)
					entry.Data.TaskID = &task
				}
				entry.Data.AssigneeID = userID(data.AssigneeID)
				item.ID, item.ActorID, item.Entry = typeid.EntryID(e.ID).String(), userID(e.ActorID), &entry
				if e.ActorWorkflowID != nil && e.ActorWorkflowRunID != nil && e.ActorWorkflowOwnerID != nil {
					item.Workflow = &WorkflowActor{ID: typeid.WorkflowID(*e.ActorWorkflowID),
						RunID: typeid.WorkflowRunID(*e.ActorWorkflowRunID), OwnerID: typeid.UserID(*e.ActorWorkflowOwnerID)}
				}
			}
			out = append(out, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &timelineOutput{Link: link, Body: out}, nil
}

// entryData is an entry's data as stored: IDs bare, so what's shown is typed when it's read.
type entryData struct {
	TaskID     *uuid.UUID `json:"task_id,omitempty"`
	Title      string     `json:"title,omitempty"`
	AssigneeID *uuid.UUID `json:"assignee_id,omitempty"`
}
