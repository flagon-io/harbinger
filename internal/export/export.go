// Package export is the seam everything a workspace holds leaves it through: one contract each service, and each app
// to come, answers for its own part, and the archive a workspace's export is written as (docs/engineering/
// import-and-export.md).
//
// A part is what one service holds of a workspace, as kinds of object (members, webhooks, usage), each a list read a
// page at a time. The contract is two internal endpoints, served on the service's internal handler (Mount) and called
// over HTTP through internal/rpc (Remote), in process or remote, like any other internal call:
//
//   - KindsPath lists the part's kinds for a workspace, each with what it is and its columns, the fields of each row
//     in the order a spreadsheet shows them.
//   - PagesPath reads a page of one kind's rows, as JSON, after a cursor of the part's own, with the next page's.
//
// A row is the object as the API shows it, with TypeIDs and times in UTC, and never a secret: no token, no password,
// no signing secret, no sealed key. Each part reads only its own tables, in the workspace's tenant
// (database.InTenant), so row-level security bounds what it can answer, as it bounds a request.
//
// The archive (Build) is a zip of every part's kinds, each as JSON Lines and as CSV, and a manifest naming them: a
// documented format with a version, so another system, or a script, reads it without guessing.
package export

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"uuid"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The contract's endpoints, on each part's internal handler.
const (
	// KindsPath lists a part's kinds: KindsRequest in; []KindInfo out, 200.
	KindsPath = "/export-kinds"
	// PagesPath reads a page of one kind: PageRequest in; Page out, 200, 404 for a kind the part doesn't have, or
	// 400 for a cursor it didn't give out or a limit out of range.
	PagesPath = "/export-pages"
)

// The limits of a page: how many rows one asks for, at most, and by default.
const (
	MaxPage     = 500
	DefaultPage = 100
)

// KindsRequest names the workspace whose kinds are asked for.
type KindsRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
}

// KindInfo is a kind of object, as the contract and the manifest describe it.
type KindInfo struct {
	// Name is its name, unique in its part, and its files' names: lowercase, plural, snake_case (team_members).
	Name string `json:"name"`
	// Description says what one row is, in a sentence.
	Description string `json:"description"`
	// Columns are each row's fields, in the order its CSV shows them.
	Columns []string `json:"columns"`
	// Import says whether an import takes the kind's rows back, and what of them it doesn't carry over.
	Import ImportInfo `json:"import"`
}

// PageRequest asks for a page of one kind's rows, after Cursor (none: the first page).
type PageRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Kind      string             `json:"kind"`
	Cursor    string             `json:"cursor,omitempty"`
	Limit     int                `json:"limit"`
}

// Page is a page of rows, each a JSON object, and the cursor of the next page: none on the last.
type Page struct {
	Rows   []jsontext.Value `json:"rows"`
	Cursor string           `json:"cursor,omitempty"`
}

// Kind is one kind of object a part exports, as the part serves it.
type Kind struct {
	KindInfo
	// Read reads up to limit of the workspace's rows after cursor (none: from the first), each a value json.Marshal
	// writes as an object, and the cursor after the last of them: none when there are no more. A cursor it didn't
	// give out is ErrCursor.
	Read func(ctx context.Context, workspace uuid.UUID, cursor string, limit int) (rows []any, next string, err error)
	// MaxPage, when set, caps the rows of a page below MaxPage: for rows large enough that a full page would be too
	// much to carry in one answer.
	MaxPage int
	// Importer takes the kind's rows back (MountImports): nil for a kind an import doesn't take, which Import.Note
	// says why.
	Importer *Importer
}

// ErrCursor is a cursor a part didn't give out.
var ErrCursor = errors.New("export: not a cursor this part gave out")

// name is a part's or a kind's name: lowercase letters, digits and underscores, starting with a letter.
var name = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Mount serves kinds on mux, a service's internal handler, as the contract's two endpoints. It panics on a kind
// without a name, a read or columns, or two of one name: the part's own mistakes, found as the service starts.
func Mount(mux *http.ServeMux, kinds ...Kind) {
	byName := map[string]Kind{}
	infos := make([]KindInfo, 0, len(kinds))
	for _, k := range kinds {
		if !name.MatchString(k.Name) || k.Read == nil || len(k.Columns) == 0 {
			panic("export: kind " + k.Name + " needs a name, its columns and a read")
		}
		if _, ok := byName[k.Name]; ok {
			panic("export: two kinds named " + k.Name)
		}
		byName[k.Name] = k
		infos = append(infos, k.KindInfo)
	}
	mux.HandleFunc("POST "+KindsPath, func(w http.ResponseWriter, r *http.Request) {
		var in KindsRequest
		if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		answer(w, r, infos)
	})
	mux.HandleFunc("POST "+PagesPath, func(w http.ResponseWriter, r *http.Request) {
		var in PageRequest
		if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 8<<10), &in); err != nil || in.Workspace.IsZero() ||
			in.Limit < 1 || in.Limit > MaxPage {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		k, ok := byName[in.Kind]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		limit := in.Limit
		if k.MaxPage > 0 {
			limit = min(limit, k.MaxPage)
		}
		page, err := read(r.Context(), k, in.Workspace.UUID(), in.Cursor, limit)
		switch {
		case errors.Is(err, ErrCursor):
			w.WriteHeader(http.StatusBadRequest)
			return
		case err != nil:
			slog.ErrorContext(r.Context(), "reading a page of an export", "kind", k.Name, "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		answer(w, r, page)
	})
}

// read is a page of k, each row encoded.
func read(ctx context.Context, k Kind, workspace uuid.UUID, cursor string, limit int) (Page, error) {
	rows, next, err := k.Read(ctx, workspace, cursor, limit)
	if err != nil {
		return Page{}, err
	}
	out := Page{Rows: make([]jsontext.Value, 0, len(rows)), Cursor: next}
	for _, row := range rows {
		raw, err := json.Marshal(row)
		if err != nil {
			return Page{}, fmt.Errorf("export: encoding a row of %s: %w", k.Name, err)
		}
		if jsontext.Value(raw).Kind() != '{' {
			return Page{}, fmt.Errorf("export: a row of %s isn't an object", k.Name)
		}
		out.Rows = append(out.Rows, raw)
	}
	return out, nil
}

func answer(w http.ResponseWriter, r *http.Request, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.MarshalWrite(w, v); err != nil {
		slog.ErrorContext(r.Context(), "answering an export call", "error", err.Error())
	}
}

// Part is one part of a workspace's export, wherever it's read: a service's, over its client (Remote), or the
// platform's own, read where the export is built (Local).
type Part interface {
	// Name is the part's name: its folder in the archive, a service's name for a service's part.
	Name() string
	// Kinds lists the part's kinds for the workspace.
	Kinds(ctx context.Context, workspace uuid.UUID) ([]KindInfo, error)
	// Page reads a page of one kind's rows.
	Page(ctx context.Context, workspace uuid.UUID, kind, cursor string, limit int) (Page, error)
	// Import applies, or plans, a page of one kind's rows (ImportPath).
	Import(ctx context.Context, in ImportRequest) (ImportAnswer, error)
	// Undo reverts what an import did to one kind (UndoPath).
	Undo(ctx context.Context, in UndoRequest) (UndoAnswer, error)
	// Discard forgets an import's dry run (DiscardPath).
	Discard(ctx context.Context, in DiscardRequest) error
}

// Remote is the part the service with this name serves, called through c: rpc.InProcess with its internal handler,
// or rpc.Remote with its <NAME>_URL.
func Remote(part string, c *rpc.Client) Part { return remote{name: part, rpc: c} }

type remote struct {
	name string
	rpc  *rpc.Client
}

func (p remote) Name() string { return p.name }

func (p remote) Kinds(ctx context.Context, workspace uuid.UUID) ([]KindInfo, error) {
	var out []KindInfo
	status, err := p.rpc.Post(ctx, KindsPath, KindsRequest{Workspace: typeid.WorkspaceID(workspace)}, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("export: %s's kinds: %d", p.name, status)
	}
	return out, nil
}

func (p remote) Page(ctx context.Context, workspace uuid.UUID, kind, cursor string, limit int) (Page, error) {
	var out Page
	status, err := p.rpc.Post(ctx, PagesPath, PageRequest{Workspace: typeid.WorkspaceID(workspace), Kind: kind,
		Cursor: cursor, Limit: limit}, &out)
	switch {
	case err != nil:
		return Page{}, err
	case status != http.StatusOK:
		return Page{}, fmt.Errorf("export: a page of %s's %s: %d", p.name, kind, status)
	}
	return out, nil
}

func (p remote) Import(ctx context.Context, in ImportRequest) (ImportAnswer, error) {
	var out ImportAnswer
	status, err := p.rpc.Post(ctx, ImportPath, in, &out)
	switch {
	case err != nil:
		return ImportAnswer{}, err
	case status != http.StatusOK:
		return ImportAnswer{}, fmt.Errorf("export: importing %s's %s: %d", p.name, in.Kind, status)
	case len(out.Results) != len(in.Rows):
		return ImportAnswer{}, fmt.Errorf("export: importing %s's %s: %d results for %d rows", p.name, in.Kind,
			len(out.Results), len(in.Rows))
	}
	return out, nil
}

func (p remote) Undo(ctx context.Context, in UndoRequest) (UndoAnswer, error) {
	var out UndoAnswer
	status, err := p.rpc.Post(ctx, UndoPath, in, &out)
	switch {
	case err != nil:
		return UndoAnswer{}, err
	case status != http.StatusOK:
		return UndoAnswer{}, fmt.Errorf("export: undoing %s's %s: %d", p.name, in.Kind, status)
	}
	return out, nil
}

func (p remote) Discard(ctx context.Context, in DiscardRequest) error {
	status, err := p.rpc.Post(ctx, DiscardPath, in, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return nil // a part that imports nothing keeps no plan
	case status != http.StatusNoContent:
		return fmt.Errorf("export: discarding %s's plan: %d", p.name, status)
	}
	return nil
}

// errNotImported is importing into a part that takes nothing back.
var errNotImported = errors.New("export: the part imports nothing")

// Local is a part read where the export is built, with no call between: the platform's own tables (the security
// log), which every service's database holds, never another service's.
func Local(part string, kinds ...Kind) Part { return local{name: part, kinds: kinds} }

type local struct {
	name  string
	kinds []Kind
}

func (p local) Name() string { return p.name }

func (p local) Kinds(context.Context, uuid.UUID) ([]KindInfo, error) {
	out := make([]KindInfo, 0, len(p.kinds))
	for _, k := range p.kinds {
		out = append(out, k.KindInfo)
	}
	return out, nil
}

func (p local) Page(ctx context.Context, workspace uuid.UUID, kind, cursor string, limit int) (Page, error) {
	for _, k := range p.kinds {
		if k.Name == kind {
			if k.MaxPage > 0 {
				limit = min(limit, k.MaxPage)
			}
			return read(ctx, k, workspace, cursor, limit)
		}
	}
	return Page{}, fmt.Errorf("export: %s has no kind %s", p.name, kind)
}

// A local part is the platform's own records (the security log): an import never writes them.
func (p local) Import(context.Context, ImportRequest) (ImportAnswer, error) {
	return ImportAnswer{}, errNotImported
}

func (p local) Undo(context.Context, UndoRequest) (UndoAnswer, error) {
	return UndoAnswer{}, errNotImported
}

func (p local) Discard(context.Context, DiscardRequest) error { return nil }

// Cursor writes a part's position as a cursor: key, a value of the part's own (the last row's ID), as JSON.
func Cursor(key any) string {
	raw, err := json.Marshal(key)
	if err != nil {
		panic(err) // a part's own key, of a type it chose: it encodes
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Rows is a page read with a keyset as a Read answers it: the rows, and when there were limit of them, so there may be
// more, the cursor after the last, by key's value of it.
func Rows[T any](rows []T, limit int, key func(T) any) ([]any, string) {
	out := make([]any, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
	}
	if len(rows) < limit || len(rows) == 0 {
		return out, ""
	}
	return out, Cursor(key(rows[len(rows)-1]))
}

// After reads cursor into key, reporting whether there was one: false for none, the first page; ErrCursor for one
// that isn't a cursor Cursor wrote of a key like key.
func After(cursor string, key any) (bool, error) {
	if cursor == "" {
		return false, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return false, ErrCursor
	}
	if err := json.Unmarshal(raw, key, json.RejectUnknownMembers(true)); err != nil {
		return false, ErrCursor
	}
	return true, nil
}
