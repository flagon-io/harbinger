// Package client is the activity service's client: the events it records, which followers decode, and its log, as a
// follower reads it, over HTTP (internal/rpc), in process or remote.
package client

import (
	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// EventNamespaces are the namespaces activity's events are named in: comment, theirs alone.
var EventNamespaces = []string{"comment"}

// Record is the record a comment is on, as an event carries it: its object's key and its ID, a TypeID of its records.
type Record struct {
	Object string `json:"object"`
	ID     string `json:"id"`
}

// Comment is a comment as its events carry it: IDs, never its body, which a follower that keeps a copy reads through
// the API. Mentions are the members and teams its latest revision names; notify, the members to tell of it, its author
// never among them.
type Comment struct {
	Comment  typeid.CommentID  `json:"comment_id"`
	Record   Record            `json:"record"`
	Thread   *typeid.CommentID `json:"thread_id"`
	Mentions []string          `json:"mentions"`
	Notify   []typeid.UserID   `json:"notify"`
}

// CommentCreated is a comment written on a record, or a reply: notify is whom it mentions, and, for a reply, whoever
// wrote the thread's first comment.
var CommentCreated = events.Type[Comment]{Name: "comment.created", Version: 1, Subject: "comment",
	Visibility: events.Public, Scope: scope.CommentsRead,
	Description: "A comment was written on a record, or a reply in a thread. It carries the record, the thread, the " +
		"members and teams it mentions, and notify: those to tell, its author never among them. Never its body."}

// CommentEdited is a comment's new revision: notify is whom it mentions now and didn't before.
var CommentEdited = events.Type[Comment]{Name: "comment.edited", Version: 1, Subject: "comment",
	Visibility: events.Public, Scope: scope.CommentsRead,
	Description: "A comment was edited: a new revision. Its notify is whom it mentions now and didn't before."}

// CommentDeleted is a comment deleted: its body and revisions are gone.
var CommentDeleted = events.Type[Comment]{Name: "comment.deleted", Version: 1, Subject: "comment",
	Visibility: events.Public, Scope: scope.CommentsRead,
	Description: "A comment was deleted: it stays in its thread as deleted, its body and its revisions cleared."}

// EventTypes are every type of event activity records.
func EventTypes() []events.Declaration {
	return []events.Declaration{CommentCreated.Declared(), CommentEdited.Declared(), CommentDeleted.Declared()}
}

// Client calls the activity service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// ACTIVITY_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Events is activity's log, as a follower reads it, through this client.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "activity") }
