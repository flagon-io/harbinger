package export_test

import (
	"encoding/json/jsontext"
	"errors"
	"testing"
	"uuid"

	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// A row's ID is its field's, and a row without one is no row of the kind's.
func TestSourceField(t *testing.T) {
	t.Parallel()
	source := export.SourceField("id")
	if id, err := source(jsontext.Value(`{"id":"note_01kc54x3swfmn9p7jcbnq7z2mv","title":"x"}`)); err != nil ||
		id != "note_01kc54x3swfmn9p7jcbnq7z2mv" {
		t.Errorf("a row's ID: %q %v", id, err)
	}
	for _, row := range []string{`{"title":"x"}`, `{"id":""}`, `{"id":3}`, `[]`} {
		if id, err := source(jsontext.Value(row)); err == nil {
			t.Errorf("%s: %q, want an error", row, id)
		}
	}
}

// An update's changes are the columns whose values differ, as JSON, whatever order a map's keys come in.
func TestDiffs(t *testing.T) {
	t.Parallel()
	d := export.Diffs{}
	d.Add("name", "Design", "Product design")
	d.Add("tags", []string{"a"}, []string{"a"})
	d.Add("fields", map[string]any{"a": 1, "b": 2}, map[string]any{"b": 2, "a": 1})
	d.Add("title", nil, new("Lead"))
	if len(d) != 2 || string(d["name"].From) != `"Design"` || string(d["name"].To) != `"Product design"` ||
		string(d["title"].From) != "null" || string(d["title"].To) != `"Lead"` {
		t.Errorf("diffs: %v, want name and title", d)
	}
}

// A row refused by the API's own checks says why as the API would, field by field; any other error is the import's.
func TestRefusedFor(t *testing.T) {
	t.Parallel()
	res, err := export.RefusedFor(httpapi.Invalid("body.name", "is required"))
	if err != nil || res.Outcome != export.Invalid || res.Message != "The name is required." {
		t.Errorf("refused: %+v %v", res, err)
	}
	broken := errors.New("the database is gone")
	if _, err := export.RefusedFor(broken); !errors.Is(err, broken) {
		t.Errorf("another error: %v, want it as it is", err)
	}
}

// A row becomes the object an import made of it before; else it keeps its own ID, when that's a UUIDv7's, as every ID
// made here is; else it gets a new one.
func TestTargetID(t *testing.T) {
	t.Parallel()
	own, made := uuid.NewV7(), uuid.NewV7()
	if id, err := export.TargetID(export.Row{Target: typeid.NoteID(made).String()}, own); err != nil || id != made {
		t.Errorf("imported before: %v %v, want %v", id, err, made)
	}
	if id, err := export.TargetID(export.Row{}, own); err != nil || id != own {
		t.Errorf("first imported: %v %v, want its own %v", id, err, own)
	}
	v4 := uuid.NewV4()
	if id, err := export.TargetID(export.Row{}, v4); err != nil || id == v4 || !typeid.IsV7(id) {
		t.Errorf("a UUIDv4's: %v %v, want a new UUIDv7", id, err)
	}
}
