// Package client is the files service's client, for every service that shows or follows what's attached to its
// records: a record's files, over HTTP (internal/rpc), in process or remote; and the events files records, each
// carrying IDs, never a file's name or bytes (docs/engineering/records-life.md#events).
package client

import (
	"context"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// RecordFilesPath is the endpoint answering a record's files: RecordFilesRequest in; RecordFiles out, 200.
const RecordFilesPath = "/record-files"

// MaxRecordFiles is the most files one answer lists, newest attached first.
const MaxRecordFiles = 200

// RecordFilesRequest names the workspace and the record: its object's key and its ID, a TypeID.
type RecordFilesRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Object    string             `json:"object"`
	Record    string             `json:"record_id"`
}

// File is one of a record's files, as another service reads it: what it is, never a link to its bytes.
type File struct {
	ID          typeid.FileID `json:"id"`
	Name        string        `json:"name"`
	ContentType string        `json:"content_type"`
	Size        int64         `json:"size"`
	Ready       bool          `json:"ready"`
	AttachedAt  time.Time     `json:"attached_at"`
}

// RecordFiles are a record's files, out of the trash.
type RecordFiles struct {
	Files []File `json:"files"`
}

// Client is the client.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// FILES_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// RecordFiles returns the files attached to a record of workspace, newest attached first, at most MaxRecordFiles.
func (c *Client) RecordFiles(ctx context.Context, workspace uuid.UUID, object, record string) ([]File, error) {
	var out RecordFiles
	status, err := c.rpc.Post(ctx, RecordFilesPath, RecordFilesRequest{Workspace: typeid.WorkspaceID(workspace),
		Object: object, Record: record}, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("files: a record's files: %d", status)
	}
	return out.Files, nil
}

// Events is files' log, as a follower reads it, through this client: in process, or remote over FILES_URL.
func (c *Client) Events() events.Source { return events.Remote(c.rpc, "files") }

// EventNamespaces are the namespaces files' events are named in: file, theirs alone.
var EventNamespaces = []string{"file"}

// Attachment is a file attached to a record, or detached from it: the record by its object's key and its ID, and the
// file field's key, "" for the record's files.
type Attachment struct {
	File   typeid.FileID `json:"file_id"`
	Object string        `json:"object"`
	Record string        `json:"record_id"`
	Field  string        `json:"field_key"`
}

// Gone is a file put in the trash, or purged from it.
type Gone struct {
	File typeid.FileID `json:"file_id"`
}

// Version is one of a file's versions, checked: its type, as its bytes say, and its size.
type Version struct {
	File        typeid.FileID        `json:"file_id"`
	Version     typeid.FileVersionID `json:"version_id"`
	ContentType string               `json:"content_type"`
	Size        int64                `json:"size"`
}

// The events files records, each in the transaction of the change it describes.
var (
	FileAttached = events.Type[Attachment]{Name: "file.attached", Version: 1, Subject: "file",
		Visibility: events.Public, Scope: scope.FilesRead,
		Description: "A file was attached to a record. It carries the file, the record and the field, never the " +
			"file's name."}
	FileDetached = events.Type[Attachment]{Name: "file.detached", Version: 1, Subject: "file",
		Visibility: events.Public, Scope: scope.FilesRead,
		Description: "A file was detached from a record. Detaching its last attachment puts it in the trash."}
	FileDeleted = events.Type[Gone]{Name: "file.deleted", Version: 1, Subject: "file",
		Visibility: events.Public, Scope: scope.FilesRead,
		Description: "A file went to the trash, with its versions and attachments: purged 30 days later."}
	FilePurged = events.Type[Gone]{Name: "file.purged", Version: 1, Subject: "file",
		Visibility: events.Public, Scope: scope.FilesRead,
		Description: "A file in the trash was purged: its bytes and its rows are gone for good."}
	FileVersionReady = events.Type[Version]{Name: "file.version.ready", Version: 1, Subject: "file",
		Visibility: events.Public, Scope: scope.FilesRead,
		Description: "A file's version was checked and is ready: its type, as its bytes say, and its size."}
	FileVersionRejected = events.Type[Version]{Name: "file.version.rejected", Version: 1, Subject: "file",
		Visibility: events.Public, Scope: scope.FilesRead,
		Description: "A file's version was rejected when it was checked: not what it was said to be, or found " +
			"infected. Its bytes are deleted."}
)

// EventTypes are every type of event files records.
func EventTypes() []events.Declaration {
	return []events.Declaration{FileAttached.Declared(), FileDetached.Declared(), FileDeleted.Declared(),
		FilePurged.Declared(), FileVersionReady.Declared(), FileVersionRejected.Declared()}
}
