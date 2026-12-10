package export

import (
	"context"
	"embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The import side of the contract: a part that imports a kind takes its rows back, a page at a time, as they were
// exported, and answers what became of each, or in a dry run what would. Three more internal endpoints, beside
// the export's (MountImports):
//
//   - ImportPath applies a page of one kind's rows to a workspace, or in a dry run says what applying them would do,
//     writing nothing of the workspace's.
//   - UndoPath reverts everything one import did to one kind, newest first.
//   - DiscardPath forgets one import's dry run.
//
// Every row is idempotent, by its kind and its ID in the archive: the part's ledger (LedgerMigrations, in its own
// schema) maps each imported row to the object it became, so a row imported again finds it, and the same page sent
// again by the same import answers as it did the first time. An import is resumable for that: whatever it sends again
// changes nothing twice.

// The import's endpoints, on each part's internal handler.
const (
	// ImportPath applies, or plans, a page of rows: ImportRequest in; ImportAnswer out, 200, 404 for a kind the part
	// doesn't import, 400 for a request that isn't one.
	ImportPath = "/import-rows"
	// UndoPath reverts what an import did to a kind: UndoRequest in; UndoAnswer out, 200.
	UndoPath = "/import-undos"
	// DiscardPath forgets an import's dry run: DiscardRequest in; 204.
	DiscardPath = "/import-discards"
)

// MaxImportPage is the most rows one ImportPath call carries.
const MaxImportPage = 100

// ImportInfo says whether a kind is imported, and how, as KindInfo carries it.
type ImportInfo struct {
	// Imported says whether the part takes the kind's rows back.
	Imported bool `json:"imported"`
	// Note says what an import doesn't carry over of a row, or, for a kind that isn't imported, why, and what to do
	// instead: in a sentence or two, as an owner reads it.
	Note string `json:"note,omitempty"`
	// Fresh are the columns an import never carries over: those the workspace makes afresh (an ID, when it was
	// made). Every other column of an imported row comes through as it was.
	Fresh []string `json:"fresh,omitempty"`
}

// Outcome is what became, or would become, of one row.
type Outcome string

// The outcomes.
const (
	// Create: the row became a new object.
	Create Outcome = "create"
	// Update: the row's object was there, and the row changed it (Diff).
	Update Outcome = "update"
	// Unchanged: the row's object was there, as the row has it.
	Unchanged Outcome = "unchanged"
	// Skip: the row isn't imported, for the reason its message gives (someone who isn't a member).
	Skip Outcome = "skip"
	// Invalid: the row isn't one the kind takes (Message says why).
	Invalid Outcome = "invalid"
)

// ImportRequest is a page of one kind's rows, for an import (Batch) to apply, or to plan (DryRun).
type ImportRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Kind      string             `json:"kind"`
	Batch     typeid.ImportID    `json:"import_id"`
	// Actor is who imports: who the changes are made by, in the workspace's security log.
	Actor  typeid.UserID    `json:"actor_id"`
	DryRun bool             `json:"dry_run"`
	Rows   []jsontext.Value `json:"rows"`
}

// ImportAnswer is each row's result, in the order the rows came.
type ImportAnswer struct {
	Results []RowResult `json:"results"`
}

// RowResult is what became, or would become, of one row.
type RowResult struct {
	// Source is the row's ID in its archive.
	Source  string  `json:"source_id"`
	Outcome Outcome `json:"outcome"`
	// Target is the object it became, or is, as the part names it: "" when there's none (skipped, invalid).
	Target string `json:"target_id,omitempty"`
	// Diff is what an update changes, by column.
	Diff map[string]Diff `json:"diff,omitempty"`
	// Message says why a row is skipped or invalid, or what an owner does next with what it became.
	Message string `json:"message,omitempty"`
}

// Diff is one column's change: what the object has, and what the row makes it.
type Diff struct {
	From jsontext.Value `json:"from"`
	To   jsontext.Value `json:"to"`
}

// UndoRequest asks to revert what an import did to one kind.
type UndoRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Kind      string             `json:"kind"`
	Batch     typeid.ImportID    `json:"import_id"`
	Actor     typeid.UserID      `json:"actor_id"`
}

// UndoAnswer is how many of the import's changes were reverted.
type UndoAnswer struct {
	Reverted int `json:"reverted"`
}

// DiscardRequest asks to forget an import's dry run.
type DiscardRequest struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	Batch     typeid.ImportID    `json:"import_id"`
}

// Importer is how a kind takes its rows back.
type Importer struct {
	// Source is a row's ID in its archive: what makes importing it again find its object. An error makes the row
	// invalid.
	Source func(row jsontext.Value) (string, error)
	// Apply applies the row in tx, the workspace's transaction, or with row.DryRun says what applying it would do,
	// writing nothing; either way, by the same checks. A row the kind refuses is a Result of Invalid or Skip, never an
	// error: an error fails the whole page, to be sent again. A Create or an Update names its object (Target), and
	// an Update what it replaced (Before), for Revert.
	Apply func(ctx context.Context, tx pgx.Tx, row Row) (Result, error)
	// Revert undoes one change in tx, the workspace's transaction: deletes what a create made, or puts back what an
	// update replaced. One whose object is gone since is nothing to revert.
	Revert func(ctx context.Context, tx pgx.Tx, change Change) error
}

// Row is one row to import.
type Row struct {
	Workspace, Actor uuid.UUID
	// Source is the row's ID in its archive, and Data the row.
	Source string
	Data   jsontext.Value
	DryRun bool
	// Target is the object an earlier import made of this row: "" when none has.
	Target string
	// Resolve finds the object a row of another kind of the part's became, or in a dry run will: a reference (a team
	// member's team), by that row's ID in the archive.
	Resolve func(kind, source string) (target string, ok bool, err error)
}

// Result is what became of a row, as Apply answers it.
type Result struct {
	Outcome Outcome
	Target  string
	Diff    map[string]Diff
	Message string
	// Before is what an update replaced, as Revert reads it back.
	Before jsontext.Value
}

// Change is one change an import made, for Revert.
type Change struct {
	Workspace, Actor uuid.UUID
	Action           Outcome // Create or Update
	Target           string
	Before           jsontext.Value
}

//go:embed migrations/*.sql
var migrations embed.FS

// LedgerMigrations is the import ledger's tables in schema, a service's that imports: applied before the service's
// own migrations, recorded apart from them, as internal/jobs' queue is.
func LedgerMigrations(schema string) migrate.Source {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above: it's there
	}
	return migrate.Source{Schema: schema, FS: sub, Component: "imports"}
}

// MountImports serves the import endpoints of kinds that have an Importer on mux, a service's internal handler, with
// its ledger in schema, through db. It panics on two kinds of one name, as Mount does.
func MountImports(mux *http.ServeMux, db database.Beginner, schema string, kinds ...Kind) {
	l := ledger{db: db, schema: schema, kinds: map[string]Kind{}}
	for _, k := range kinds {
		if _, ok := l.kinds[k.Name]; ok {
			panic("export: two kinds named " + k.Name)
		}
		if k.Importer != nil {
			if !k.Import.Imported || k.Importer.Source == nil || k.Importer.Apply == nil || k.Importer.Revert == nil {
				panic("export: kind " + k.Name + "'s importer needs Import.Imported, a source, an apply and a revert")
			}
			l.kinds[k.Name] = k
		}
	}
	mux.HandleFunc("POST "+ImportPath, func(w http.ResponseWriter, r *http.Request) {
		var in ImportRequest
		if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<20), &in); err != nil || in.Workspace.IsZero() ||
			in.Batch.IsZero() || in.Actor.IsZero() || len(in.Rows) > MaxImportPage {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		k, ok := l.kinds[in.Kind]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out, err := l.apply(r.Context(), k, in)
		if err != nil {
			slog.ErrorContext(r.Context(), "importing a page", "kind", k.Name, "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		answer(w, r, out)
	})
	mux.HandleFunc("POST "+UndoPath, func(w http.ResponseWriter, r *http.Request) {
		var in UndoRequest
		if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() ||
			in.Batch.IsZero() || in.Actor.IsZero() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		k, ok := l.kinds[in.Kind]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		n, err := l.undo(r.Context(), k, in)
		if err != nil {
			slog.ErrorContext(r.Context(), "undoing an import", "kind", k.Name, "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		answer(w, r, UndoAnswer{Reverted: n})
	})
	mux.HandleFunc("POST "+DiscardPath, func(w http.ResponseWriter, r *http.Request) {
		var in DiscardRequest
		if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 4<<10), &in); err != nil || in.Workspace.IsZero() ||
			in.Batch.IsZero() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		if err := database.InTenant(ctx, db, in.Workspace.UUID(), func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM `+schema+`.import_plans WHERE batch_id = $1`, in.Batch.UUID())
			return err
		}); err != nil {
			slog.ErrorContext(r.Context(), "discarding an import's plan", "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// ledger is a part's import ledger, and the kinds it imports.
type ledger struct {
	db     database.Beginner
	schema string
	kinds  map[string]Kind
}

// apply applies, or plans, a page in one transaction of the workspace's: each row in a savepoint of its own, so a row
// refused leaves nothing of itself behind, and a dry run's every row is rolled back once it's answered, whatever its
// importer did. A dry run keeps only its plan: the objects its creates would make, for its later rows' references.
func (l ledger) apply(ctx context.Context, k Kind, in ImportRequest) (ImportAnswer, error) {
	out := ImportAnswer{Results: make([]RowResult, 0, len(in.Rows))}
	ws, batch := in.Workspace.UUID(), in.Batch.UUID()
	err := database.InTenant(ctx, l.db, ws, func(tx pgx.Tx) error {
		if !in.DryRun {
			// The apply begins: the dry run's plan is no longer what references resolve to.
			if _, err := tx.Exec(ctx, `DELETE FROM `+l.schema+`.import_plans WHERE batch_id = $1`, batch); err != nil {
				return err
			}
		}
		for _, data := range in.Rows {
			res, err := l.row(ctx, tx, k, in, ws, batch, data)
			if err != nil {
				return err
			}
			out.Results = append(out.Results, res)
		}
		return nil
	})
	return out, err
}

// row is one row of a page, in tx.
func (l ledger) row(ctx context.Context, tx pgx.Tx, k Kind, in ImportRequest, ws, batch uuid.UUID,
	data jsontext.Value) (RowResult, error) {
	source, err := k.Importer.Source(data)
	if err != nil || source == "" || len(source) > 200 {
		return RowResult{Outcome: Invalid, Message: "It has no ID this kind's rows are known by."}, nil //nolint:nilerr // a row refused is its outcome, not the import's error
	}
	if !in.DryRun {
		// The same row sent again by the same import: its first answer.
		var recorded []byte
		err := tx.QueryRow(ctx, `SELECT result FROM `+l.schema+`.import_changes
			WHERE batch_id = $1 AND kind = $2 AND source_id = $3`, batch, k.Name, source).Scan(&recorded)
		if err == nil {
			var res RowResult
			if err := json.Unmarshal(recorded, &res); err != nil {
				return RowResult{}, err
			}
			return res, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return RowResult{}, err
		}
	}
	var target string
	if err := tx.QueryRow(ctx, `SELECT target_id FROM `+l.schema+`.import_map WHERE kind = $1 AND source_id = $2`,
		k.Name, source).Scan(&target); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return RowResult{}, err
	}
	row := Row{Workspace: ws, Actor: in.Actor.UUID(), Source: source, Data: data, DryRun: in.DryRun, Target: target,
		Resolve: func(kind, source string) (string, bool, error) {
			return l.resolve(ctx, tx, batch, in.DryRun, kind, source)
		}}
	sp, err := tx.Begin(ctx) // a savepoint
	if err != nil {
		return RowResult{}, err
	}
	res, err := k.Importer.Apply(ctx, sp, row)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && len(pgErr.Code) == 5 && pgErr.Code[:2] == "23" {
		// A constraint the row breaks that its importer didn't check for first: refused, as any other refusal.
		res, err = Result{Outcome: Invalid, Message: "It conflicts with what the workspace holds."}, nil
	}
	if err != nil || in.DryRun || res.Outcome == Invalid || res.Outcome == Skip {
		if rbErr := sp.Rollback(ctx); rbErr != nil && err == nil {
			err = rbErr
		}
	} else if err := sp.Commit(ctx); err != nil {
		return RowResult{}, err
	}
	if err != nil {
		return RowResult{}, err
	}
	out := RowResult{Source: source, Outcome: res.Outcome, Target: res.Target, Diff: res.Diff, Message: res.Message}
	switch {
	case res.Outcome != Create && res.Outcome != Update && res.Outcome != Unchanged:
		return out, nil
	case res.Target == "":
		return RowResult{}, fmt.Errorf("export: %s's importer answered %s's row %s without naming its object",
			l.schema, k.Name, res.Outcome)
	case in.DryRun:
		// What the row would be, made or found, for the rest of the dry run's references to it.
		_, err := tx.Exec(ctx, `INSERT INTO `+l.schema+`.import_plans (batch_id, kind, source_id, target_id)
			VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, batch_id, kind, source_id)
			DO UPDATE SET target_id = excluded.target_id`, batch, k.Name, source, res.Target)
		return out, err
	case res.Outcome == Unchanged:
		// Found as it is: mapped, so references to it resolve, and so importing it again finds it at once.
		_, err := tx.Exec(ctx, `INSERT INTO `+l.schema+`.import_map (kind, source_id, target_id, batch_id)
			VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, kind, source_id) DO NOTHING`,
			k.Name, source, res.Target, batch)
		return out, err
	}
	result, err := json.Marshal(out)
	if err != nil {
		return RowResult{}, err
	}
	var before []byte
	if res.Outcome == Update {
		before = res.Before
	}
	if _, err := tx.Exec(ctx, `INSERT INTO `+l.schema+`.import_changes
		(batch_id, kind, source_id, target_id, action, before, result) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		batch, k.Name, source, res.Target, string(res.Outcome), before, result); err != nil {
		return RowResult{}, err
	}
	// The row's object, for whatever imports it again: made by this import, or found by it (an update of one the
	// workspace had), each mapped once.
	_, err = tx.Exec(ctx, `INSERT INTO `+l.schema+`.import_map (kind, source_id, target_id, batch_id)
		VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, kind, source_id) DO UPDATE SET target_id = excluded.target_id`,
		k.Name, source, res.Target, batch)
	return out, err
}

// resolve finds what a row of kind became: by any import (the map), or, in a dry run, by this one's plan.
func (l ledger) resolve(ctx context.Context, tx pgx.Tx, batch uuid.UUID, dryRun bool, kind, source string) (string,
	bool, error) {
	var target string
	err := tx.QueryRow(ctx, `SELECT target_id FROM `+l.schema+`.import_map WHERE kind = $1 AND source_id = $2`,
		kind, source).Scan(&target)
	if err == nil {
		return target, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	if !dryRun {
		return "", false, nil
	}
	err = tx.QueryRow(ctx, `SELECT target_id FROM `+l.schema+`.import_plans
		WHERE batch_id = $1 AND kind = $2 AND source_id = $3`, batch, kind, source).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return target, err == nil, err
}

// undo reverts an import's changes to a kind, newest first, in one transaction of the workspace's, and forgets the
// objects it made: all of them, or none. Undoing again reverts nothing more.
func (l ledger) undo(ctx context.Context, k Kind, in UndoRequest) (int, error) {
	ws, batch := in.Workspace.UUID(), in.Batch.UUID()
	n := 0
	err := database.InTenant(ctx, l.db, ws, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT source_id, target_id, action, before FROM `+l.schema+`.import_changes
			WHERE batch_id = $1 AND kind = $2 AND reverted_at IS NULL ORDER BY seq DESC`, batch, k.Name)
		if err != nil {
			return err
		}
		type change struct {
			source string
			Change
		}
		var changes []change
		for rows.Next() {
			var c change
			var action string
			var before []byte
			if err := rows.Scan(&c.source, &c.Target, &action, &before); err != nil {
				rows.Close()
				return err
			}
			c.Workspace, c.Actor, c.Action, c.Before = ws, in.Actor.UUID(), Outcome(action), before
			changes = append(changes, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, c := range changes {
			if err := k.Importer.Revert(ctx, tx, c.Change); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE `+l.schema+`.import_changes SET reverted_at = now()
			WHERE batch_id = $1 AND kind = $2 AND reverted_at IS NULL`, batch, k.Name); err != nil {
			return err
		}
		// The objects it made are gone: a row imported again makes them afresh.
		if _, err := tx.Exec(ctx, `DELETE FROM `+l.schema+`.import_map m USING `+l.schema+`.import_changes c
			WHERE c.batch_id = $1 AND c.kind = $2 AND c.action = 'create'
			  AND m.kind = c.kind AND m.source_id = c.source_id AND m.target_id = c.target_id`,
			batch, k.Name); err != nil {
			return err
		}
		n = len(changes)
		return nil
	})
	return n, err
}
