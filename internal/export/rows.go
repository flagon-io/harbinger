package export

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/httpapi"
)

// What every part's importers share: a row's ID, a refusal, and an update's changes.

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
