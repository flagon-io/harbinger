package exports

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/exports/internal/store"
)

// An import's phases run as jobs on the service's queue: a check and an apply read the archive from the bucket onto
// the machine's disk, check it whole against its manifest, then send each kind's rows a page at a time to the part
// that takes them, recording each page's results and how far it has come in one transaction, so a phase run again
// (its machine stopped, or a part failed) picks up at the page it stopped on. Whatever it sends again changes nothing
// twice: each part's ledger answers a row it has seen as it did the first time.

const (
	importCheckKind  = "imports.check"
	importApplyKind  = "imports.apply"
	importUndoKind   = "imports.undo"
	importExpireKind = "imports.expire"
	// importAttempts is how many times a phase is tried before the import fails.
	importAttempts = 5
	// importPage, and importPageBytes, bound each call's rows: well inside what an internal call carries and answers
	// in its time.
	importPage      = 25
	importPageBytes = 512 << 10
	// maxLine is the longest row an archive's JSON Lines file may hold.
	maxLine = 4 << 20
)

// importJob is an import's job's payload: IDs alone.
type importJob struct {
	Workspace uuid.UUID `json:"workspace_id"`
	Import    uuid.UUID `json:"import_id"`
}

// errArchive is an archive the import can't take, saying why, as an owner reads it: the import fails at once.
type errArchive struct{ why string }

func (e errArchive) Error() string { return e.why }

func (s *Service) checkImport(ctx context.Context, j jobs.Job) error {
	return s.runPhase(ctx, j, phaseCheck, "checking", "checked")
}

func (s *Service) applyImport(ctx context.Context, j jobs.Job) error {
	return s.runPhase(ctx, j, phaseApply, "applying", "applied")
}

// runPhase runs an import's check or apply, from where it stands.
func (s *Service) runPhase(ctx context.Context, j jobs.Job, phase, running, done string) error {
	var p importJob
	if err := j.Decode(&p); err != nil || p.Workspace == uuid.Nil() || p.Import == uuid.Nil() {
		return jobs.ErrStop
	}
	var i store.ExportsImport
	if err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		i, err = q.GetImport(ctx, p.Import)
		return err
	}); errors.Is(err, pgx.ErrNoRows) {
		return jobs.ErrStop
	} else if err != nil {
		return err
	}
	if i.State != running {
		return nil // discarded, or finished already
	}
	err := s.phase(ctx, p, i, phase, done)
	if a, ok := errors.AsType[errArchive](err); ok {
		s.failImport(ctx, p, a.why)
		return jobs.Fail(err)
	}
	if err != nil {
		slog.ErrorContext(ctx, "running an import", "import_id", typeid.ImportID(p.Import).String(), "phase", phase,
			"attempt", j.Attempt, "error", err.Error())
		if j.Last() && ctx.Err() == nil {
			s.failImport(ctx, p, "It stopped partway and couldn't go on: "+map[string]string{
				phaseCheck: "check it again.", phaseApply: "undo it, then import again."}[phase])
			return jobs.Fail(err)
		}
	}
	return err
}

func (s *Service) failImport(ctx context.Context, p importJob, why string) {
	if err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		_, err := q.FailImport(ctx, store.FailImportParams{Error: &why, ID: p.Import})
		return err
	}); err != nil {
		slog.ErrorContext(ctx, "failing an import", "error", err.Error())
	}
}

// entry is one kind of the archive, in its order, and whether the workspace takes it.
type entry struct {
	part     export.Part // nil: no part of the workspace takes it
	kind     export.ManifestKind
	partName string
	imported bool
	note     string
}

func (s *Service) phase(ctx context.Context, p importJob, i store.ExportsImport, phase, done string) error {
	if s.bucket == nil {
		return errors.New("exports: no bucket to read the archive from")
	}
	f, err := os.CreateTemp(s.tempDir, "harbinger-import-*.zip")
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}()
	size, err := s.bucket.Get(ctx, i.ObjectKey, f)
	if errors.Is(err, storage.ErrNoObject) {
		return errArchive{"Its archive is gone: start another import."}
	}
	if err != nil {
		return err
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return errArchive{"It isn't a zip archive: upload the archive an export made, as it was downloaded."}
	}
	m, err := readManifest(z)
	if err != nil {
		return err
	}
	entries, err := s.entries(ctx, p.Workspace, m)
	if err != nil {
		return err
	}
	ws, src, exp := m.Workspace.ID.UUID(), m.Workspace.Name, m.ID.UUID()
	completed := m.CompletedAt.UTC()
	if err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		if err := q.SetSource(ctx, store.SetSourceParams{SourceWorkspaceID: &ws, SourceWorkspaceName: &src,
			SourceExportID: &exp, ExportedAt: &completed, ID: i.ID}); err != nil {
			return err
		}
		for n, e := range entries {
			if err := q.AddImportKind(ctx, store.AddImportKindParams{ImportID: i.ID, Phase: phase,
				Position: int32(n), Part: e.partName, Kind: e.kind.Name, Description: e.kind.Description, //nolint:gosec // a count of kinds
				Imported: e.imported, Note: e.note, Rows: e.kind.Rows}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for n := int(i.Position); n < len(entries); n++ {
		start := int64(0)
		if n == int(i.Position) {
			start = i.Line
		}
		if err := s.importKind(ctx, p, i, phase, z, int32(n), entries[n], start); err != nil { //nolint:gosec // a count of kinds
			return err
		}
	}
	return s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		_, err := q.FinishPhase(ctx, store.FinishPhaseParams{State: done, ID: i.ID, FromState: i.State})
		return err
	})
}

// readManifest reads an archive's manifest, and checks every kind's JSON Lines file against it: there, with its
// checksum and its count of rows. An archive that isn't whole is refused before a row is read.
func readManifest(z *zip.Reader) (export.Manifest, error) {
	var m export.Manifest
	f, err := z.Open(export.ManifestFile)
	if err != nil {
		return m, errArchive{"It isn't an export's archive: its manifest (manifest.json) is missing."}
	}
	err = json.UnmarshalRead(io.LimitReader(f, 16<<20), &m)
	_ = f.Close()
	if err != nil || m.Format != export.Format {
		return m, errArchive{"It isn't an export's archive: its manifest isn't one."}
	}
	if m.Version < 1 || m.Version > export.Version {
		return m, errArchive{fmt.Sprintf("Its format is version %d, which this installation doesn't read yet: "+
			"it reads up to version %d.", m.Version, export.Version)}
	}
	for _, part := range m.Parts {
		for _, k := range part.Kinds {
			if err := checkFile(z, k); err != nil {
				return m, err
			}
		}
	}
	return m, nil
}

func checkFile(z *zip.Reader, k export.ManifestKind) error {
	broken := errArchive{"Its " + k.JSON + " isn't the file its export made: download the export again."}
	f, err := z.Open(k.JSON)
	if err != nil {
		return broken
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	lines := int64(0)
	r := bufio.NewReaderSize(io.TeeReader(f, sum), 64<<10)
	for {
		line, err := r.ReadSlice('\n')
		if len(line) > 0 {
			lines++
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			// A row longer than the buffer: read on to its end.
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = r.ReadSlice('\n')
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return broken
			}
			if errors.Is(err, io.EOF) {
				break
			}
			continue
		}
		if err != nil {
			return broken
		}
	}
	if hex.EncodeToString(sum.Sum(nil)) != k.SHA256 || lines != k.Rows {
		return broken
	}
	return nil
}

// entries are the archive's kinds in its order, each with the part of the workspace that takes it, if one does, and
// what it says of it now: whether the workspace takes it is the workspace's to say, never the archive's.
func (s *Service) entries(ctx context.Context, workspace uuid.UUID, m export.Manifest) ([]entry, error) {
	type known struct {
		part export.Part
		info export.KindInfo
	}
	here := map[string]known{}
	for _, p := range s.allParts() {
		kinds, err := p.Kinds(ctx, workspace)
		if err != nil {
			return nil, err
		}
		for _, k := range kinds {
			here[p.Name()+"/"+k.Name] = known{part: p, info: k}
		}
	}
	var out []entry
	for _, part := range m.Parts {
		for _, k := range part.Kinds {
			e := entry{kind: k, partName: part.Name,
				note: "This installation doesn't hold this kind of object, so it isn't imported."}
			if h, ok := here[part.Name+"/"+k.Name]; ok {
				e.part, e.imported, e.note = h.part, h.info.Import.Imported, h.info.Import.Note
			}
			out = append(out, e)
		}
	}
	return out, nil
}

// importKind sends one kind's rows after the first start of them (those a run before sent), a page at a time,
// recording each page's results, then moves the import on to the next kind.
func (s *Service) importKind(ctx context.Context, p importJob, i store.ExportsImport, phase string, z *zip.Reader,
	position int32, e entry, start int64) error {
	if e.imported && e.kind.Rows > 0 {
		if err := s.sendRows(ctx, p, i, phase, z, position, e, start); err != nil {
			return err
		}
	}
	return s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		return q.AdvanceImport(ctx, store.AdvanceImportParams{Position: position + 1, Line: 0, ID: i.ID})
	})
}

func (s *Service) sendRows(ctx context.Context, p importJob, i store.ExportsImport, phase string, z *zip.Reader,
	position int32, e entry, start int64) error {
	f, err := z.Open(e.kind.JSON)
	if err != nil {
		return errArchive{"Its " + e.kind.JSON + " is missing."}
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReaderSize(f, 64<<10)
	var rows []jsontext.Value
	size := 0
	// read is how many lines have been read: the page waiting is the last len(rows) of them.
	read := int64(0)
	send := func() error {
		if len(rows) == 0 {
			return nil
		}
		ans, err := e.part.Import(ctx, export.ImportRequest{Workspace: typeid.WorkspaceID(p.Workspace),
			Kind: e.kind.Name, Batch: typeid.ImportID(i.ID), Actor: typeid.UserID(i.RequestedBy),
			DryRun: phase == phaseCheck, Rows: rows})
		if err != nil {
			return err
		}
		if err := s.record(ctx, p, i, phase, position, read-int64(len(rows)), ans, read); err != nil {
			return err
		}
		rows, size = rows[:0], 0
		return jobs.Pace(ctx) // background work yields to requests
	}
	for {
		raw, err := readLine(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if read < start {
			read++ // sent by a run before
			continue
		}
		if !jsontext.Value(raw).IsValid() || jsontext.Value(raw).Kind() != '{' {
			return errArchive{fmt.Sprintf("Line %d of its %s isn't a row.", read+1, e.kind.JSON)}
		}
		if len(rows) == importPage || (len(rows) > 0 && size+len(raw) > importPageBytes) {
			if err := send(); err != nil {
				return err
			}
		}
		rows, size = append(rows, jsontext.Value(raw)), size+len(raw)
		read++
	}
	return send()
}

// readLine is the next line of r, without its newline, copied: io.EOF after the last.
func readLine(r *bufio.Reader) ([]byte, error) {
	var buf bytes.Buffer
	for {
		chunk, err := r.ReadSlice('\n')
		buf.Write(chunk)
		if buf.Len() > maxLine {
			return nil, errArchive{"A row of it is longer than an import takes (4 MiB)."}
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if buf.Len() == 0 {
				return nil, io.EOF
			}
			return bytes.TrimRight(buf.Bytes(), "\r\n"), nil
		}
		if err != nil {
			return nil, err
		}
		return bytes.TrimRight(buf.Bytes(), "\r\n"), nil
	}
}

// record writes a page's results, its kind's counts and how far the phase has come, in one transaction: a page is
// recorded whole, or sent again.
func (s *Service) record(ctx context.Context, p importJob, i store.ExportsImport, phase string, position int32,
	first int64, ans export.ImportAnswer, next int64) error {
	counts := store.CountOutcomesParams{ImportID: i.ID, Phase: phase, Position: position}
	return s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		for n, r := range ans.Results {
			switch r.Outcome {
			case export.Create:
				counts.Creates++
			case export.Update:
				counts.Updates++
			case export.Unchanged:
				counts.Unchanged++
				continue
			case export.Skip:
				counts.Skips++
			default:
				counts.Invalid++
			}
			params := store.AddImportResultParams{ImportID: i.ID, Phase: phase, Position: position,
				Line: first + int64(n), SourceID: r.Source, Outcome: string(r.Outcome)}
			if !slices.Contains([]export.Outcome{export.Create, export.Update, export.Skip, export.Invalid},
				r.Outcome) {
				params.Outcome = string(export.Invalid)
			}
			if r.Source == "" {
				params.SourceID = "-"
			}
			if r.Target != "" {
				target := r.Target
				params.TargetID = &target
			}
			if len(r.Diff) > 0 {
				raw, err := json.Marshal(r.Diff)
				if err != nil {
					return err
				}
				params.Diff = raw
			}
			if r.Message != "" {
				msg := r.Message
				params.Message = &msg
			}
			if err := q.AddImportResult(ctx, params); err != nil {
				return err
			}
		}
		if err := q.CountOutcomes(ctx, counts); err != nil {
			return err
		}
		return q.AdvanceImport(ctx, store.AdvanceImportParams{Position: position, Line: next, ID: i.ID})
	})
}

// undoImport reverts an import's changes, the last kind first, through each part's ledger.
func (s *Service) undoImport(ctx context.Context, j jobs.Job) error {
	var p importJob
	if err := j.Decode(&p); err != nil || p.Workspace == uuid.Nil() || p.Import == uuid.Nil() {
		return jobs.ErrStop
	}
	var i store.ExportsImport
	var kinds []store.ExportsImportKind
	if err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		if i, err = q.GetImport(ctx, p.Import); err != nil {
			return err
		}
		kinds, err = q.ImportKinds(ctx, store.ImportKindsParams{ImportID: i.ID, Phase: phaseApply})
		return err
	}); errors.Is(err, pgx.ErrNoRows) {
		return jobs.ErrStop
	} else if err != nil {
		return err
	}
	if i.State != "undoing" {
		return nil
	}
	parts := map[string]export.Part{}
	for _, part := range s.parts {
		parts[part.Name()] = part
	}
	for _, k := range slices.Backward(kinds) {

		part, ok := parts[k.Part]
		if !k.Imported || !ok {
			continue
		}
		if _, err := part.Undo(ctx, export.UndoRequest{Workspace: typeid.WorkspaceID(p.Workspace), Kind: k.Kind,
			Batch: typeid.ImportID(i.ID), Actor: typeid.UserID(i.RequestedBy)}); err != nil {
			if j.Last() && ctx.Err() == nil {
				s.failImport(ctx, p, "It couldn't be undone all the way: undo it again.")
				return jobs.Fail(err)
			}
			return err
		}
	}
	return s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		_, err := q.FinishUndo(ctx, i.ID)
		return err
	})
}

// expireImport deletes an import's archive once it's past its time, discarding the import if it wasn't applied. An
// import running then is looked at again later.
func (s *Service) expireImport(ctx context.Context, j jobs.Job) error {
	var p importJob
	if err := j.Decode(&p); err != nil || p.Workspace == uuid.Nil() || p.Import == uuid.Nil() {
		return jobs.ErrStop
	}
	var i store.ExportsImport
	if err := s.inTenant(ctx, p.Workspace, func(_ pgx.Tx, q *store.Queries) (err error) {
		i, err = q.GetImport(ctx, p.Import)
		return err
	}); errors.Is(err, pgx.ErrNoRows) {
		return jobs.ErrStop
	} else if err != nil {
		return err
	}
	switch i.State {
	case "checking", "applying", "undoing":
		return jobs.Again(time.Hour)
	}
	if err := s.discard(ctx, p.Workspace, i); err != nil && !errors.Is(err, errNotDiscardable) {
		return err
	}
	if s.bucket == nil {
		return errors.New("exports: no bucket to delete the archive from")
	}
	if err := s.bucket.Delete(ctx, i.ObjectKey); err != nil && !errors.Is(err, storage.ErrNoObject) {
		return err
	}
	return nil
}
