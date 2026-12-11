package events

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// Source is a producer's log as a follower reads it, whatever carries it: the producer's client, over its feed, or
// the log itself in a test.
type Source interface {
	// Name is the producer's, as the envelope's source names it.
	Name() string
	// Read returns up to limit events the filter wants after from, waiting up to wait for one: ErrGone when from is
	// behind the horizon.
	Read(ctx context.Context, from Position, f Filter, limit int, wait time.Duration) (Batch, error)
}

// FeedPath is a producer's internal endpoint serving its log (Log.Feed): FeedRequest in; FeedAnswer out, 200, or 410
// when the request's position is behind the horizon. A read waits for an event up to the request's wait, as a long
// poll, answering as soon as there's one.
const FeedPath = "/events"

// FeedRequest is a read of a producer's log.
type FeedRequest struct {
	After      Position `json:"after"`
	Types      []string `json:"types"`
	Partition  int      `json:"partition"`
	Partitions int      `json:"partitions"`
	Limit      int      `json:"limit"`
	WaitMS     int64    `json:"wait_ms"`
}

// FeedAnswer is what the read found.
type FeedAnswer struct {
	Events  []Event  `json:"events"`
	Through Position `json:"through"`
	Head    Position `json:"head"`
	Horizon Position `json:"horizon"`
}

// maxFeedRequest is the largest feed request read, in bytes.
const maxFeedRequest = 64 << 10

// Feed serves the log at FeedPath, on the producer's internal handler, from any replica.
func (l *Log) Feed(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxFeedRequest))
	var in FeedRequest
	if err != nil || json.Unmarshal(body, &in) != nil || in.After < 0 || in.Partitions < 0 || in.Partition < 0 ||
		(in.Partitions > 1 && in.Partition >= in.Partitions) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	b, err := l.Read(r.Context(), in.After, Filter{Types: in.Types, Partition: in.Partition,
		Partitions: in.Partitions}, in.Limit, time.Duration(in.WaitMS)*time.Millisecond)
	switch {
	case errors.Is(err, ErrGone):
		w.WriteHeader(http.StatusGone)
		return
	case err != nil:
		l.log.ErrorContext(r.Context(), "reading the log", "producer", l.schema, "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out := FeedAnswer(b)
	if out.Events == nil {
		out.Events = []Event{}
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.MarshalWrite(w, out); err != nil {
		l.log.ErrorContext(r.Context(), "answering a read of the log", "producer", l.schema, "error", err.Error())
	}
}

// Remote is the log of the producer named source through its client's rpc: what a producer's client package hands
// followers (tenantsclient.Events).
func Remote(c *rpc.Client, source string) Source { return remote{c: c, source: source} }

type remote struct {
	c      *rpc.Client
	source string
}

func (s remote) Name() string { return s.source }

func (s remote) Read(ctx context.Context, from Position, f Filter, limit int, wait time.Duration) (Batch, error) {
	wait = min(max(wait, 0), MaxWait)
	// A long poll outlives the client's usual attempt: its wait, and time to answer.
	ctx = rpc.WithAttemptTimeout(ctx, wait+rpc.AttemptTimeout)
	var out FeedAnswer
	status, err := s.c.Post(ctx, FeedPath, FeedRequest{After: from, Types: f.Types, Partition: f.Partition,
		Partitions: f.Partitions, Limit: limit, WaitMS: wait.Milliseconds()}, &out)
	switch {
	case err != nil:
		return Batch{}, err
	case status == http.StatusGone:
		return Batch{}, ErrGone
	case status != http.StatusOK:
		return Batch{}, fmt.Errorf("events: reading %s's log: %d", s.source, status)
	}
	return Batch(out), nil
}

// envelope is an event on the wire, the same in every transport: snake_case, UTC times, TypeIDs
// (docs/engineering/events.md#the-envelope).
type envelope struct {
	ID             typeid.EventID      `json:"id"`
	Type           string              `json:"type"`
	Version        int                 `json:"version"`
	Source         string              `json:"source"`
	Position       Position            `json:"position"`
	Workspace      *typeid.WorkspaceID `json:"workspace_id"`
	Actor          wireActor           `json:"actor"`
	Subject        string              `json:"subject"`
	SubjectVersion int64               `json:"subject_version"`
	Subjects       map[string]string   `json:"subjects"`
	OccurredAt     time.Time           `json:"occurred_at"`
	RequestID      string              `json:"request_id,omitzero"`
	Traceparent    string              `json:"traceparent,omitzero"`
	Data           jsontext.Value      `json:"data"`
}

type wireActor struct {
	Kind  ActorKind `json:"kind"`
	ID    string    `json:"id,omitzero"`
	User  string    `json:"user_id,omitzero"`
	Run   string    `json:"run_id,omitzero"`
	Chain []string  `json:"chain,omitempty"`
}

// MarshalJSON is the event as its envelope.
func (e Event) MarshalJSON() ([]byte, error) {
	out := envelope{ID: typeid.EventID(e.ID), Type: e.Type, Version: e.Version, Source: e.Source,
		Position: e.Position, Subject: e.Subject, SubjectVersion: e.SubjectVersion, Subjects: map[string]string{},
		OccurredAt: e.OccurredAt.UTC(), RequestID: e.RequestID, Traceparent: e.Traceparent, Data: e.Data,
		Actor: wireActor{Kind: e.Actor.Kind}}
	if e.Workspace != uuid.Nil() {
		w := typeid.WorkspaceID(e.Workspace)
		out.Workspace = &w
	}
	if prefix, ok := actorPrefixes[e.Actor.Kind]; ok && e.Actor.ID != uuid.Nil() {
		out.Actor.ID = typeid.Encode(prefix, e.Actor.ID)
	}
	if e.Actor.User != uuid.Nil() {
		out.Actor.User = typeid.Encode("user", e.Actor.User)
	}
	if e.Actor.Run != uuid.Nil() {
		out.Actor.Run = typeid.WorkflowRunID(e.Actor.Run).String()
	}
	for _, w := range e.Actor.Chain {
		out.Actor.Chain = append(out.Actor.Chain, typeid.WorkflowID(w).String())
	}
	for name, id := range e.Subjects {
		out.Subjects[name] = typeid.Encode(strings.TrimSuffix(name, "_id"), id)
	}
	if out.Data == nil {
		out.Data = jsontext.Value("{}")
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads an event from its envelope.
func (e *Event) UnmarshalJSON(b []byte) error {
	var in envelope
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	_, subjectID, ok := strings.Cut(in.Subject, "/")
	if !ok {
		return fmt.Errorf("events: subject %q isn't kind/ID", in.Subject)
	}
	_, sid, err := typeid.Split(subjectID)
	if err != nil {
		return fmt.Errorf("events: subject %q: %w", in.Subject, err)
	}
	*e = Event{ID: in.ID.UUID(), Type: in.Type, Version: in.Version, Source: in.Source, Position: in.Position,
		Subject: in.Subject, SubjectID: sid, SubjectVersion: in.SubjectVersion, Subjects: map[string]uuid.UUID{},
		OccurredAt: in.OccurredAt.UTC(), RequestID: in.RequestID, Traceparent: in.Traceparent, Data: in.Data,
		Actor: Actor{Kind: in.Actor.Kind}}
	if in.Workspace != nil {
		e.Workspace = in.Workspace.UUID()
	}
	if in.Actor.ID != "" {
		if _, e.Actor.ID, err = typeid.Split(in.Actor.ID); err != nil {
			return fmt.Errorf("events: actor: %w", err)
		}
	}
	if in.Actor.User != "" {
		if e.Actor.User, err = typeid.Decode("user", in.Actor.User); err != nil {
			return fmt.Errorf("events: actor's user: %w", err)
		}
	}
	if in.Actor.Run != "" {
		run, err := typeid.Parse[typeid.WorkflowRunID](in.Actor.Run)
		if err != nil {
			return fmt.Errorf("events: actor's run: %w", err)
		}
		e.Actor.Run = run.UUID()
	}
	for _, w := range in.Actor.Chain {
		id, err := typeid.Parse[typeid.WorkflowID](w)
		if err != nil {
			return fmt.Errorf("events: actor's chain: %w", err)
		}
		e.Actor.Chain = append(e.Actor.Chain, id.UUID())
	}
	for name, id := range in.Subjects {
		u, err := typeid.Decode(strings.TrimSuffix(name, "_id"), id)
		if err != nil {
			return fmt.Errorf("events: subject %s: %w", name, err)
		}
		e.Subjects[name] = u
	}
	return nil
}
