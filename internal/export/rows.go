package export

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// What every part's exports and imports share: a page of rows by ID, a row's ID and the object it becomes, a
// refusal, and an update's changes.

// ByID is a Read's page of a kind whose rows are read in the order of their IDs: read, in the workspace's
// transaction, reads up to limit rows after the cursor's ID (nil for the first page), id is a row's, and out is the
// row as the export holds it.
func ByID[T any](ctx context.Context, db database.Beginner, workspace uuid.UUID, cursor string, limit int,
	read func(tx pgx.Tx, after *uuid.UUID, limit int32) ([]T, error), id func(T) uuid.UUID,
	out func(T) (any, error)) ([]any, string, error) {
	var after *uuid.UUID
	var key uuid.UUID
	if ok, err := After(cursor, &key); err != nil {
		return nil, "", err
	} else if ok {
		after = &key
	}
	var rows []T
	if err := database.InTenant(ctx, db, workspace, func(tx pgx.Tx) (err error) {
		rows, err = read(tx, after, int32(limit)) //nolint:gosec // a page's size, at most MaxPage
		return err
	}); err != nil {
		return nil, "", err
	}
	page, next := Rows(rows, limit, func(r T) any { return id(r) })
	for i, r := range rows { // page holds rows', in its order
		v, err := out(r)
		if err != nil {
			return nil, "", err
		}
		page[i] = v
	}
	return page, next, nil
}

// TargetID is the ID a row's object has, or is to have, in the workspace: the one an earlier import made of the
// row (its Target, a TypeID), or else the row's own, source, when it's a UUIDv7's, as every ID made here is; a new
// one otherwise. Keeping the row's ID keeps whatever names it, in the archive's other rows and outside it.
func TargetID(row Row, source uuid.UUID) (uuid.UUID, error) {
	if row.Target != "" {
		_, id, err := typeid.Split(row.Target)
		return id, err
	}
	if typeid.IsV7(source) {
		return source, nil
	}
	return uuid.NewV7(), nil
}

// Gone is a Revert's err, but nil for no rows: an object gone since, or in the trash, has nothing to put back.
func Gone(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

// SourceField is an Importer's Source that reads a row's ID from its field, a string.
func SourceField(field string) func(jsontext.Value) (string, error) {
	return func(row jsontext.Value) (string, error) {
		var fields map[string]jsontext.Value
		if err := json.Unmarshal(row, &fields); err != nil {
			return "", err
		}
		var id string
		if err := json.Unmarshal(fields[field], &id); err != nil {
			return "", err
		}
		if id == "" {
			return "", errors.New("export: a row without its " + field)
		}
		return id, nil
	}
}

// Value is v as JSON, as a Diff or a Result's Before holds it: map keys in order, so equal values encode alike.
func Value(v any) jsontext.Value {
	raw, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		panic(err) // a row's own values, read from JSON: they encode
	}
	return raw
}

// Refused is a row the kind doesn't take, saying why, as an owner reads it.
func Refused(why string) Result { return Result{Outcome: Invalid, Message: why} }

// RefusedFor is a row refused by the checks the API makes of the same write, when err is the 422 they answer (an
// httpapi.Error naming its fields): saying what's wrong with each field, as the API would. Any other error is the
// import's, returned as it is.
func RefusedFor(err error) (Result, error) {
	apiErr, ok := errors.AsType[*httpapi.Error](err)
	if !ok || len(apiErr.Errors) == 0 {
		return Result{}, err
	}
	var sentences []string // each a sentence naming its field: "The name is required."
	for _, problems := range apiErr.Errors {
		sentences = append(sentences, problems...)
	}
	slices.Sort(sentences)
	return Refused(strings.Join(sentences, " ")), nil
}

// Diffs is an update's changes, by column, as Result's Diff holds them.
type Diffs map[string]Diff

// Add notes column's change, from what the object has to what the row makes it, when they differ.
func (d Diffs) Add(column string, from, to any) {
	f, t := Value(from), Value(to)
	if !bytes.Equal(f, t) {
		d[column] = Diff{From: f, To: t}
	}
}
