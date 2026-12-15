package files

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/fields"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	filesclient "github.com/flagon-io/harbinger/services/files/client"
	"github.com/flagon-io/harbinger/services/files/internal/store"
	objectsclient "github.com/flagon-io/harbinger/services/objects/client"
)

// Where a workspace's files are, and a record's.
const (
	filesPath       = "/workspaces/{" + httpapi.WorkspaceParam + "}/files"
	filePath        = filesPath + "/{fileId}"
	attachmentsPath = "/workspaces/{" + httpapi.WorkspaceParam + "}/objects/{objectId}/records/{recordId}/attachments"
)

// Register implements service.Service.
func (s *Service) Register(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: "Files",
		Description: "Files attached to any record: photos from a visit, documents, what a customer sends. Their " +
			"bytes go straight to private storage and are read by links that expire."})
	tags := []string{"Files"}
	read, write := auth.Workspace(scope.FilesRead), auth.Workspace(scope.FilesWrite)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-record-attachment", Method: http.MethodPost, Path: attachmentsPath, Tags: tags,
		Security: write, DefaultStatus: http.StatusCreated, Middlewares: httpapi.NoStore(),
		Extensions: httpapi.AnyMember(
			httpapi.NotTool("uploading takes the file's bytes, which a tool call doesn't carry")),
		Summary: "Upload a file to a record",
		Description: "Starts uploading a file and attaches it to the record: say its name, its type, its size in " +
			"bytes (64 MiB at most) and, if you have it, its SHA-256, and get the file, its version `uploading`, " +
			"and `upload`: a URL to `PUT` exactly those bytes to, with `upload.headers`, straight from the device, " +
			"within 15 minutes. Then complete the version (`POST .../files/{fileId}/versions/{versionId}/completions`). " +
			"A photo may say when it was taken (`captured_at`). The record is named by its object's key and its ID, " +
			"a TypeID of that object's records: an ID of another type is 422. Send `id` to give the file an ID you " +
			"made (a `file_` TypeID over a UUIDv7): the same create sent again answers 200 with a fresh `upload` " +
			"while the version is still uploading, which is how an interrupted upload starts over. Send an " +
			"`Idempotency-Key` to retry safely: a replay leaves `upload` out. While this install keeps no files, " +
			"it's 503.",
	}, idempotency.WithoutField("upload")), s.createAttachment)
	huma.Register(api, huma.Operation{
		OperationID: "list-record-attachments", Method: http.MethodGet, Path: attachmentsPath, Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "List a record's files",
		Description: "The files attached to a record, out of the trash, newest attached first, a page at a time: " +
			"each with its current version (ready to read) and any version still uploading or checking. Carries no " +
			"links: get one with `GET .../files/{fileId}/link`. Reads only; changes nothing.",
	}, s.listAttachments)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "attach-record-file", Method: http.MethodPut, Path: attachmentsPath + "/{fileId}", Tags: tags,
		Security: write, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Attach a file to a record",
		Description: "Attaches one of the workspace's files to another record too: whoever may read either record " +
			"sees it. Already attached, it's the same answer. Answers with the file.",
	}), s.attach)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "detach-record-file", Method: http.MethodDelete, Path: attachmentsPath + "/{fileId}",
		Tags: tags, Security: write, DefaultStatus: http.StatusNoContent, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Detach a file from a record",
		Description: "Detaches a file from a record. Detaching its last attachment puts the file in the trash, as " +
			"deleting it does. Idempotent: a file not attached, or not there, is 204 too.",
	}), s.detach)
	huma.Register(api, huma.Operation{
		OperationID: "list-file-changes", Method: http.MethodGet, Path: filesPath + "/changes", Tags: tags,
		Security: read, Extensions: httpapi.AnyMember(httpapi.NotTool(httpapi.ChangesFeed)),
		Summary: "List what changed in the files",
		Description: "Every file made, uploaded, attached, detached, renamed or deleted since the cursor, in the " +
			"order the changes happened, each once, as it is now: one deleted is its tombstone, with `deleted_at` " +
			"set. For keeping a copy, as a device offline does: start with no cursor, then follow `Link`, on every " +
			"page: an empty page means you're caught up. Reads only; changes nothing.",
	}, s.fileChanges)
	huma.Register(api, huma.Operation{
		OperationID: "get-file", Method: http.MethodGet, Path: filePath, Tags: tags, Security: read,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "Get a file",
		Description: "One of the workspace's files: its name, its versions, what it's attached to, and the " +
			"`version` to send in `If-Match`. Another workspace's, or one in the trash, is 404. Reads only; " +
			"changes nothing.",
	}, s.getFile)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-file", Method: http.MethodPatch, Path: filePath, Tags: tags, Security: write,
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary:    "Rename a file",
		Description: "Changes a file's name, as people see it: its bytes and its key stay as they are. Send " +
			"`If-Match` with the version you saw to be refused (412) if it changed since.",
	}), s.renameFile)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "delete-file", Method: http.MethodDelete, Path: filePath, Tags: tags, Security: write,
		DefaultStatus: http.StatusNoContent, Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Delete a file",
		Description: "Puts a file in the trash, with its versions and attachments: out of every record's files, " +
			"its tombstone in the changes feed, and its bytes deleted 30 days later. Idempotent: one already in " +
			"the trash, or never there, is 204 too. Send `If-Match` with the version you saw to be refused (412) " +
			"if it changed since.",
	}), s.deleteFile)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "complete-file-version", Method: http.MethodPost,
		Path: filePath + "/versions/{versionId}/completions", Tags: tags, Security: write,
		Extensions: httpapi.AnyMember(
			httpapi.NotTool("it follows an upload, which a tool call doesn't make")),
		Summary: "Complete an upload",
		Description: "Says a version's bytes are uploaded. The service checks what arrived, never taking the " +
			"upload's word for it: there, exactly the size declared, its first bytes those of its type (a picture " +
			"or a PDF must be what it says), and its SHA-256 the one declared, if one was. A version that passes " +
			"is `ready`, or `checking` while it's scanned; one that doesn't is `rejected`, with why, and its bytes " +
			"deleted: upload it again as a new file. Bytes not there yet are 422, and the upload can go on. " +
			"Idempotent: a version already completed answers as it is.",
	}), s.completeVersion)
	huma.Register(api, huma.Operation{
		OperationID: "get-file-link", Method: http.MethodGet, Path: filePath + "/link", Tags: tags, Security: read,
		Middlewares: httpapi.NoStore(), Extensions: httpapi.AnyMember(httpapi.Tool()),
		Summary: "Get a link to a file",
		Description: "A link to read a file's current version straight from private storage, good for 5 minutes " +
			"(`expires_at`), for whoever holds it: never store it. Raster images and PDFs open in the browser; " +
			"everything else downloads. A file with no version ready yet is 409.",
	}, s.fileLink)
}

// Attachment is a record a file is attached to.
type Attachment struct {
	Object     string    `json:"object" doc:"The record's object, as app.object." example:"fieldservice.job"`
	ID         string    `json:"id" doc:"The record's ID, a TypeID of its object's records." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
	AttachedAt time.Time `json:"attached_at" doc:"When it was attached, in UTC." example:"2026-12-10T14:02:11Z"`
}

// Version is one version of a file's bytes.
type Version struct {
	ID          typeid.FileVersionID `json:"id" doc:"The version's ID."`
	Number      int32                `json:"number" doc:"Its number, from 1." example:"1"`
	ContentType string               `json:"content_type" doc:"Its type: as declared, then as its bytes were found to be." example:"image/jpeg"`
	Size        int64                `json:"size" doc:"Its size, in bytes." example:"2481152"`
	SHA256      *string              `json:"sha256" nullable:"true" doc:"The SHA-256 of what arrived, in hex, once it's checked." example:"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	State       string               `json:"state" enum:"uploading,checking,ready,rejected" doc:"uploading until completed; checking while it's scanned; ready to read; or rejected." example:"ready"`
	Scan        string               `json:"scan" enum:"pending,clean,infected,skipped" doc:"What scanning found: skipped where the install scans nothing." example:"clean"`
	Rejected    *string              `json:"rejected_reason" nullable:"true" doc:"Why it was rejected, or null." example:"It isn't the size it was said to be."`
	CapturedAt  *time.Time           `json:"captured_at" nullable:"true" doc:"When a photo was taken, as the device said, in UTC, or null." example:"2026-12-10T13:58:40Z"`
	CreatedAt   time.Time            `json:"created_at" doc:"When its upload started, in UTC." example:"2026-12-10T14:02:11Z"`
}

// File is a file as the API shows it.
type File struct {
	ID          typeid.FileID  `json:"id" doc:"The file's ID."`
	Name        string         `json:"name" doc:"Its name, as people see it." example:"Furnace filter, before.jpg"`
	Current     *Version       `json:"current_version" required:"false" doc:"The version people read: null until the first is ready."`
	Pending     *Version       `json:"pending_version" required:"false" doc:"A newer version not ready yet (uploading, checking or rejected), or null."`
	Attachments []Attachment   `json:"attachments" nullable:"false" doc:"The records it's attached to, oldest first."`
	WriteOnce   bool           `json:"write_once" doc:"Whether it is kept as a record, as the app that made it made it (a signed quote, say): it can't be renamed, replaced, detached or deleted." example:"false"`
	Version     int32          `json:"version" doc:"How many times it's been written: 1 when made. Send it in If-Match." example:"2"`
	CreatedBy   *typeid.UserID `json:"created_by" nullable:"true" doc:"Who uploaded it, or null for a workspace's token."`
	CreatedAt   time.Time      `json:"created_at" doc:"When it was made, in UTC." example:"2026-12-10T14:02:11Z"`
	UpdatedAt   time.Time      `json:"updated_at" doc:"When it last changed, in UTC." example:"2026-12-10T14:02:30Z"`
}

// FileChange is one entry in the files' changes feed: a file as it is now, or, with deleted_at set, the tombstone of
// one deleted.
type FileChange struct {
	File
	DeletedAt *time.Time `json:"deleted_at" nullable:"true" doc:"When it went to the trash, in UTC, for a tombstone: drop your copy. Null otherwise." example:"2026-12-11T09:00:00Z"`
}

// Upload is where to put a version's bytes: shown once.
type Upload struct {
	URL       string            `json:"url" format:"uri" doc:"Where to PUT the bytes: it works for this one version until expires_at." example:"https://s3.example.com/harbinger-files/workspace_01kc54x3swfmn9p7jcbnq7z2mw/file_01kc54x3swfmn9p7jcbnq7z2mv/filever_01kc54x3swfmn9p7jcbnq7z2mx?X-Amz-Signature=madeUpForTheDocs"`
	Headers   map[string]string `json:"headers" doc:"The headers to send with the PUT, as they are." example:"{\"Content-Type\":\"image/jpeg\"}"`
	ExpiresAt time.Time         `json:"expires_at" doc:"When url stops working, in UTC." example:"2026-12-10T14:17:11Z"`
}

// InRecord is the path of a record's files: exported, so Huma reads its parameters.
type InRecord struct {
	httpapi.InWorkspace
	ObjectID string `path:"objectId" maxLength:"81" doc:"The record's object's key, as app.object." example:"fieldservice.job"`
	RecordID string `path:"recordId" maxLength:"90" doc:"The record's ID, a TypeID of its object's records." example:"job_01kc54x3swfmn9p7jcbnq7z2mv"`
}

// InFile is the path of one file.
type InFile struct {
	httpapi.InWorkspace
	FileID typeid.FileID `path:"fileId" doc:"The file's ID."`
}

type createAttachmentInput struct {
	InRecord
	Body struct {
		ID          *typeid.FileID `json:"id,omitempty" required:"false" doc:"The file's ID, if you made it: a file_ TypeID over a UUIDv7."`
		Name        string         `json:"name" minLength:"1" maxLength:"255" doc:"Its name, as people see it." example:"Furnace filter, before.jpg"`
		ContentType string         `json:"content_type" minLength:"3" maxLength:"255" pattern:"^[a-z0-9][a-z0-9!#$&^_.+-]*/[a-z0-9][a-z0-9!#$&^_.+-]*$" doc:"Its media type, lowercase, without parameters: application/octet-stream when it isn't known." example:"image/jpeg"`
		Size        int64          `json:"size" minimum:"1" maximum:"67108864" doc:"Its size, in bytes: 64 MiB at most." example:"2481152"`
		SHA256      string         `json:"sha256,omitempty" required:"false" pattern:"^[0-9a-f]{64}$" doc:"Its SHA-256, in hex, if you have it: completing refuses bytes that don't match." example:"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
		CapturedAt  *time.Time     `json:"captured_at,omitempty" required:"false" doc:"When a photo was taken, as the device says, RFC 3339." example:"2026-12-10T13:58:40Z"`
	}
}

type uploadOutput struct {
	Status       int
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries a URL that uploads." example:"no-store"`
	ETag         string `header:"ETag" doc:"The file's version, quoted."`
	Body         struct {
		File   File    `json:"file" doc:"The file, its version uploading."`
		Upload *Upload `json:"upload,omitempty" required:"false" doc:"Where to put its bytes: shown once, left out of a replay, and out of an answer for a version past uploading."`
	}
}

type fileOutput struct {
	ETag string `header:"ETag" doc:"The file's version, quoted."`
	Body File
}

// record is a record files are attached to, checked: its object's key, its ID bare, and its ID's prefix.
type record struct {
	object string
	id     uuid.UUID
	prefix string
}

// typeID is the record's ID as the API writes it.
func (r record) typeID() string { return typeid.Encode(r.prefix, r.id) }

// resolve checks the record a path names: an object the workspace has (else 404), and an ID of that object's records
// (else 422). One of the records service's own must be the workspace's, out of its trash (else 404); an app's record
// is its app's, which answers for it when it's read.
func (s *Service) resolve(ctx context.Context, in InRecord) (record, error) {
	t, ok := tenancy.FromContext(ctx)
	if !ok {
		return record{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	if !fields.ValidObjectKey(in.ObjectID) {
		return record{}, errNoRecord
	}
	if s.objects == nil {
		return record{}, httpapi.Unavailable("Files can't name records yet.")
	}
	sc, err := s.objects.Schema(ctx, t, in.ObjectID)
	if errors.Is(err, objectsclient.ErrNoObject) {
		return record{}, errNoRecord
	}
	if err != nil {
		return record{}, err
	}
	prefix, id, err := typeid.Split(in.RecordID)
	if err != nil || prefix != sc.Object.Prefix {
		return record{}, httpapi.Invalid("path.recordId", "must be a "+sc.Object.Prefix+"_ TypeID: an ID of "+
			in.ObjectID+"'s records")
	}
	r := record{object: in.ObjectID, id: id, prefix: prefix}
	if prefix == fields.Records && s.records != nil {
		gone, err := s.records.Missing(ctx, t, []fields.Ref{{Object: r.object, ID: r.id}})
		if err != nil {
			return record{}, err
		}
		if len(gone) > 0 {
			return record{}, errNoRecord
		}
	}
	return r, nil
}

var errNoRecord = huma.Error404NotFound("We couldn't find that record. It may have been deleted, or it's in " +
	"another workspace.")

// fileName is a name as people see it, trimmed, with no control characters or path separators.
func fileName(name, field string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, `/\`) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", httpapi.Invalid(field, "must be a name without slashes or control characters")
	}
	return name, nil
}

// objectKey is where a version's bytes are in the bucket: never a name a person chose.
func objectKey(workspace, file, version uuid.UUID) string {
	return typeid.WorkspaceID(workspace).String() + "/" + typeid.FileID(file).String() + "/" +
		typeid.FileVersionID(version).String()
}

func (s *Service) createAttachment(ctx context.Context, in *createAttachmentInput) (*uploadOutput, error) {
	if s.bucket == nil {
		return nil, errNoFiles
	}
	t, _ := tenancy.FromContext(ctx)
	r, err := s.resolve(ctx, in.InRecord)
	if err != nil {
		return nil, err
	}
	b := in.Body
	name, err := fileName(b.Name, "body.name")
	if err != nil {
		return nil, err
	}
	var declared []byte
	if b.SHA256 != "" {
		declared, _ = hex.DecodeString(b.SHA256) // the pattern holds it to 64 hex digits
	}
	digest, err := httpapi.CreateDigest(struct {
		Object, Record string
		Body           any
	}{r.object, r.typeID(), b})
	if err != nil {
		return nil, err
	}
	params := store.CreateFileParams{Name: name, CreateDigest: digest, CreatedBy: who(ctx)}
	if b.ID != nil {
		id := b.ID.UUID()
		if err := httpapi.CheckClientID(id, "body.id"); err != nil {
			return nil, err
		}
		params.ID = &id
	}
	out := &uploadOutput{Status: http.StatusCreated, CacheControl: "no-store"}
	var f File
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		made, err := q.CreateFile(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			have, err := q.FileDigest(ctx, *params.ID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(have, digest) {
				return httpapi.IDTaken()
			}
			if err != nil {
				return err
			}
			made, err = q.GetFile(ctx, *params.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return httpapi.IDTaken() // sent again after it was deleted
			}
			if err != nil {
				return err
			}
			out.Status = http.StatusOK
			f, err = show(ctx, q, made)
			return err
		}
		if err != nil {
			return err
		}
		v := uuid.NewV7()
		if _, err := q.CreateVersion(ctx, store.CreateVersionParams{ID: v, FileID: made.ID, Number: 1,
			Key: objectKey(t, made.ID, v), Size: b.Size, ContentType: b.ContentType, DeclaredSha256: declared,
			CapturedAt: utc(b.CapturedAt), UploadedBy: who(ctx)}); err != nil {
			return err
		}
		if _, err := q.Attach(ctx, store.AttachParams{FileID: made.ID, ObjectKey: r.object, RecordID: r.id,
			RecordPrefix: r.prefix, AttachedBy: who(ctx)}); err != nil {
			return err
		}
		if _, err := filesclient.FileAttached.Record(ctx, tx, s.events, typeid.FileID(made.ID),
			filesclient.Attachment{File: typeid.FileID(made.ID), Object: r.object, Record: r.typeID()}); err != nil {
			return err
		}
		if err := ensureSweep(ctx, tx, t); err != nil {
			return err
		}
		f, err = show(ctx, q, made)
		return err
	})
	if err != nil {
		return nil, err
	}
	out.ETag, out.Body.File = httpapi.VersionTag(f.Version), f
	if p := f.Pending; p != nil && p.State == stateUploading {
		up, err := s.bucket.PresignPut(ctx, objectKey(t, f.ID.UUID(), p.ID.UUID()), p.ContentType, p.Size, UploadTTL)
		if err != nil {
			return nil, err
		}
		out.Body.Upload = &Upload{URL: up.URL, Headers: up.Headers, ExpiresAt: up.ExpiresAt}
	}
	return out, nil
}

// utc is t in UTC, or nil.
func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

type listAttachmentsInput struct {
	InRecord
	httpapi.Page
}

type listAttachmentsOutput struct {
	Link string `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []File `nullable:"false"`
}

// attachedKey is where a page of a record's files starts: after this attachment's time, and file.
type attachedKey struct {
	At time.Time `json:"a"`
	ID uuid.UUID `json:"i"`
}

func (s *Service) listAttachments(ctx context.Context, in *listAttachmentsInput) (*listAttachmentsOutput, error) {
	r, err := s.resolve(ctx, in.InRecord)
	if err != nil {
		return nil, err
	}
	var after attachedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.RecordFilesParams{ObjectKey: r.object, RecordID: r.id, RowLimit: in.Fetch()}
	if ok {
		params.AfterAt, params.AfterID = &after.At, &after.ID
	}
	out := []File{}
	var link string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.RecordFiles(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Paginate(ctx, in.Page, rows, func(r store.RecordFilesRow) any {
			return attachedKey{At: r.AttachedAt, ID: r.ID}
		})
		if err != nil {
			return err
		}
		files := make([]store.FilesFile, 0, len(rows))
		for _, row := range rows {
			files = append(files, store.FilesFile{TenantID: row.TenantID, ID: row.ID, Name: row.Name,
				CurrentVersionID: row.CurrentVersionID, CreatedBy: row.CreatedBy, Version: row.Version,
				DeletedAt: row.DeletedAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, WriteOnce: row.WriteOnce})
		}
		out, err = showAll(ctx, q, files)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &listAttachmentsOutput{Link: link, Body: out}, nil
}

type attachInput struct {
	InRecord
	FileID typeid.FileID `path:"fileId" doc:"The file's ID."`
}

func (s *Service) attach(ctx context.Context, in *attachInput) (*fileOutput, error) {
	r, err := s.resolve(ctx, in.InRecord)
	if err != nil {
		return nil, err
	}
	id := in.FileID.UUID()
	var f File
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.LockFile(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		n, err := q.Attach(ctx, store.AttachParams{FileID: id, ObjectKey: r.object, RecordID: r.id,
			RecordPrefix: r.prefix, AttachedBy: who(ctx)})
		if err != nil {
			return err
		}
		if n > 0 {
			if row, err = q.TouchFile(ctx, store.TouchFileParams{ID: id, UpdatedBy: who(ctx)}); err != nil {
				return err
			}
			if _, err := filesclient.FileAttached.Record(ctx, tx, s.events, typeid.FileID(id),
				filesclient.Attachment{File: typeid.FileID(id), Object: r.object, Record: r.typeID()}); err != nil {
				return err
			}
		}
		f, err = show(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &fileOutput{ETag: httpapi.VersionTag(f.Version), Body: f}, nil
}

func (s *Service) detach(ctx context.Context, in *attachInput) (*struct{}, error) {
	r, err := s.resolve(ctx, in.InRecord)
	if err != nil {
		return nil, err
	}
	id := in.FileID.UUID()
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.LockFile(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // idempotent: not there, in the trash, or another workspace's, alike
		} else if err != nil {
			return err
		}
		n, err := q.Detach(ctx, store.DetachParams{FileID: id, ObjectKey: r.object, RecordID: r.id})
		if err != nil || n == 0 {
			return err
		}
		if row.WriteOnce {
			return errWriteOnce // rolled back, the attachment with it
		}
		if _, err := filesclient.FileDetached.Record(ctx, tx, s.events, typeid.FileID(id),
			filesclient.Attachment{File: typeid.FileID(id), Object: r.object, Record: r.typeID()}); err != nil {
			return err
		}
		left, err := q.CountAttachments(ctx, id)
		if err != nil {
			return err
		}
		if left == 0 {
			return s.trash(ctx, tx, q, id)
		}
		_, err = q.TouchFile(ctx, store.TouchFileParams{ID: id, UpdatedBy: who(ctx)})
		return err
	})
	return nil, err
}

// trash puts a file in the trash, in tx: its tombstone in the feed, and file.deleted.
func (s *Service) trash(ctx context.Context, tx pgx.Tx, q *store.Queries, id uuid.UUID) error {
	if _, err := q.TrashFile(ctx, store.TrashFileParams{ID: id, UpdatedBy: who(ctx)}); err != nil {
		return err
	}
	_, err := filesclient.FileDeleted.Record(ctx, tx, s.events, typeid.FileID(id),
		filesclient.Gone{File: typeid.FileID(id)})
	return err
}

func (s *Service) getFile(ctx context.Context, in *InFile) (*fileOutput, error) {
	var f File
	err := s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.GetFile(ctx, in.FileID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		f, err = show(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &fileOutput{ETag: httpapi.VersionTag(f.Version), Body: f}, nil
}

type renameFileInput struct {
	InFile
	httpapi.Precondition
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"255" doc:"Its new name, as people see it." example:"Furnace filter, after.jpg"`
	} `contentType:"application/merge-patch+json"`
}

// write runs fn in the tenant's transaction with the request's Idempotency-Key claimed, the file locked and its
// version checked against If-Match: a write-once file refuses it (409).
func (s *Service) write(ctx context.Context, pre httpapi.Precondition, id uuid.UUID,
	fn func(tx pgx.Tx, q *store.Queries) error) error {
	want, check, err := pre.Expected()
	if err != nil {
		return err
	}
	return s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		row, err := q.LockFile(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if check && row.Version != want {
			return httpapi.PreconditionFailed()
		}
		if row.WriteOnce {
			return errWriteOnce
		}
		return fn(tx, q)
	})
}

func (s *Service) renameFile(ctx context.Context, in *renameFileInput) (*fileOutput, error) {
	name, err := fileName(in.Body.Name, "body.name")
	if err != nil {
		return nil, err
	}
	var f File
	err = s.write(ctx, in.Precondition, in.FileID.UUID(), func(_ pgx.Tx, q *store.Queries) error {
		row, err := q.RenameFile(ctx, store.RenameFileParams{ID: in.FileID.UUID(), Name: name, UpdatedBy: who(ctx)})
		if err != nil {
			return err
		}
		f, err = show(ctx, q, row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &fileOutput{ETag: httpapi.VersionTag(f.Version), Body: f}, nil
}

type deleteFileInput struct {
	InFile
	httpapi.Precondition
}

func (s *Service) deleteFile(ctx context.Context, in *deleteFileInput) (*struct{}, error) {
	err := s.write(ctx, in.Precondition, in.FileID.UUID(), func(tx pgx.Tx, q *store.Queries) error {
		return s.trash(ctx, tx, q, in.FileID.UUID())
	})
	if errors.Is(err, errNotFound) {
		return nil, nil // idempotent: in the trash already, never there, or another workspace's, alike
	}
	return nil, err
}

type changesInput struct {
	httpapi.InWorkspace
	httpapi.Page
}

type changesOutput struct {
	Link string       `header:"Link" doc:"Where to ask next, as <url>; rel=\"next\": after this page, or, when it's empty, the same place again."`
	Body []FileChange `nullable:"false"`
}

func (s *Service) fileChanges(ctx context.Context, in *changesInput) (*changesOutput, error) {
	var after httpapi.FeedKey
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	params := store.FileChangesParams{RowLimit: in.Fetch()}
	if ok {
		params.AfterXid, params.AfterID = pgtype.Uint64{Uint64: after.Xid, Valid: true}, &after.ID
	}
	out := []FileChange{}
	var link string
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.FileChanges(ctx, params)
		if err != nil {
			return err
		}
		rows, link, err = httpapi.Feed(ctx, in.Page, rows, func(r store.FilesFile) any {
			return httpapi.FeedKey{Xid: r.ChangeXid.Uint64, ID: r.ID}
		})
		if err != nil {
			return err
		}
		shown, err := showAll(ctx, q, rows)
		if err != nil {
			return err
		}
		for i, f := range shown {
			out = append(out, FileChange{File: f, DeletedAt: rows[i].DeletedAt})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &changesOutput{Link: link, Body: out}, nil
}

// The states a version moves through, and what scanning found.
const (
	stateUploading = "uploading"
	stateChecking  = "checking"
	stateReady     = "ready"
	stateRejected  = "rejected"
	scanPending    = "pending"
	scanClean      = "clean"
	scanInfected   = "infected"
	scanSkipped    = "skipped"
)

// show is a file as the API shows it, its versions and attachments read in q.
func show(ctx context.Context, q *store.Queries, f store.FilesFile) (File, error) {
	out, err := showAll(ctx, q, []store.FilesFile{f})
	if err != nil {
		return File{}, err
	}
	return out[0], nil
}

// showAll is files as the API shows them, in order.
func showAll(ctx context.Context, q *store.Queries, files []store.FilesFile) ([]File, error) {
	ids := make([]uuid.UUID, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	out := make([]File, 0, len(files))
	if len(files) == 0 {
		return out, nil
	}
	versions, err := q.FileVersions(ctx, ids)
	if err != nil {
		return nil, err
	}
	attachments, err := q.FileAttachments(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		file := File{ID: typeid.FileID(f.ID), Name: f.Name, Attachments: []Attachment{}, Version: f.Version,
			WriteOnce: f.WriteOnce, CreatedAt: f.CreatedAt.UTC(), UpdatedAt: f.UpdatedAt.UTC()}
		if f.CreatedBy != nil {
			u := typeid.UserID(*f.CreatedBy)
			file.CreatedBy = &u
		}
		var current int32
		for _, v := range versions { // newest first
			if f.CurrentVersionID != nil && v.ID == *f.CurrentVersionID {
				file.Current, current = toVersion(v), v.Number
			}
		}
		for _, v := range versions {
			if v.FileID == f.ID && v.Number > current {
				file.Pending = toVersion(v)
				break
			}
		}
		for _, a := range attachments {
			if a.FileID == f.ID {
				file.Attachments = append(file.Attachments, Attachment{Object: a.ObjectKey,
					ID: typeid.Encode(a.RecordPrefix, a.RecordID), AttachedAt: a.AttachedAt.UTC()})
			}
		}
		out = append(out, file)
	}
	return out, nil
}

func toVersion(v store.FilesVersion) *Version {
	out := &Version{ID: typeid.FileVersionID(v.ID), Number: v.Number, ContentType: v.ContentType, Size: v.Size,
		State: v.State, Scan: v.Scan, Rejected: v.RejectedReason, CapturedAt: utc(v.CapturedAt),
		CreatedAt: v.CreatedAt.UTC()}
	if v.FoundType != nil && slices.Contains(inline, *v.FoundType) {
		out.ContentType = *v.FoundType
	}
	if len(v.Sha256) > 0 {
		h := hex.EncodeToString(v.Sha256)
		out.SHA256 = &h
	}
	return out
}
