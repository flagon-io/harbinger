// Package client is the files service's client, for every service that shows or follows what's attached to its
// records: a record's files, over HTTP (internal/rpc), in process or remote; and the events files records, each
// carrying IDs, never a file's name or bytes (docs/engineering/records-life.md#events).
package client

import (
	"context"
	"errors"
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

// KeepPath is the endpoint keeping a file a service made, write-once: Keep in; Kept out, 200.
const KeepPath = "/file-keeps"

// MaxKeep is the largest file a service keeps through the client, in bytes: what one call carries comfortably.
const MaxKeep = 8 << 20

// Record is a record a kept file is attached to: its object's key and its ID, a TypeID.
type Record struct {
	Object string `json:"object"`
	ID     string `json:"record_id"`
}

// Keep is a file a service keeps as a record: write-once, never renamed, replaced, detached or put in the trash. Its
// ID is the caller's, made once and sent again on a retry: the same keep again is the same file, and another at that
// ID is ErrTaken. It's attached to each of Records, the caller's own.
type Keep struct {
	Workspace   typeid.WorkspaceID `json:"workspace_id"`
	ID          typeid.FileID      `json:"id"`
	Name        string             `json:"name"`
	ContentType string             `json:"content_type"`
	Bytes       []byte             `json:"bytes"`
	Records     []Record           `json:"records"`
}

// Kept is a kept file: its ID, its one version, and the SHA-256 of its bytes, in hex, as files computed it.
type Kept struct {
	ID      typeid.FileID        `json:"id"`
	Version typeid.FileVersionID `json:"version_id"`
	SHA256  string               `json:"sha256"`
	Size    int64                `json:"size"`
}

// The answers to Keep that trying again at once won't change.
var (
	// ErrUnavailable is an install keeping no files: it has no bucket. Trying again later may find one.
	ErrUnavailable = errors.New("files: this install keeps no files")
	// ErrTaken is a keep at an ID that holds another file: other bytes, another name, or other records.
	ErrTaken = errors.New("files: that file ID holds another file")
)

// keepTimeout is how long one attempt at keeping a file may take: it puts the bytes in the bucket.
const keepTimeout = 30 * time.Second

// Keep keeps k's bytes as a write-once file in its workspace, attached to its records.
func (c *Client) Keep(ctx context.Context, k Keep) (Kept, error) {
	var out Kept
	status, err := c.rpc.Post(rpc.WithAttemptTimeout(ctx, keepTimeout), KeepPath, k, &out)
	switch {
	case err != nil:
		return out, err
	case status == http.StatusServiceUnavailable:
		return out, ErrUnavailable
	case status == http.StatusConflict:
		return out, ErrTaken
	case status != http.StatusOK:
		return out, fmt.Errorf("files: keeping a file: %d", status)
	}
	return out, nil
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
