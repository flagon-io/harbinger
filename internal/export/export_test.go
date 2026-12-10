package export_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/export"
	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// note is a row of the test's part.
type note struct {
	ID    typeid.NoteID `json:"id"`
	Title string        `json:"title"`
	Tags  []string      `json:"tags"`
	Pages *int          `json:"pages"`
}

// notes is a part of n notes in each workspace it's asked about, read in pages by their position, with a kind of no
// rows beside it; and how many pages each read, and for which workspace.
type notes struct {
	n     int
	reads []uuid.UUID
}

func (s *notes) kinds() []export.Kind {
	return []export.Kind{
		{Name: "notes", Description: "A note.", Columns: []string{"id", "title", "tags",
			"pages", "missing"}, MaxPage: 3,
			Read: func(_ context.Context, workspace uuid.UUID, cursor string, limit int) ([]any, string, error) {
				s.reads = append(s.reads, workspace)
				var after int
				if ok, err := export.After(cursor, &after); err != nil {
					return nil, "", err
				} else if !ok {
					after = -1
				}
				var page []note
				for i := after + 1; i < s.n && len(page) < limit; i++ {
					pages := i
					title := "Note " + string(rune('A'+i))
					if i == 1 {
						title = `=HYPERLINK("x"), "and a quote"`
					}
					page = append(page, note{ID: typeid.NoteID(uuid.NewV7()), Title: title, Tags: []string{"t"},
						Pages: &pages})
				}
				last := after + len(page)
				rows, _ := export.Rows(page, limit, func(note) any { return last })
				next := ""
				if len(page) == limit {
					next = export.Cursor(last)
				}
				return rows, next, nil
			}},
		{Name: "empty", Description: "Nothing.", Columns: []string{"id"},
			Read: func(context.Context, uuid.UUID, string, int) ([]any, string, error) { return nil, "", nil }},
	}
}

// part serves s's kinds on an internal handler, called through the in-process transport as a service's would be.
func part(s *notes) export.Part {
	mux := http.NewServeMux()
	export.Mount(mux, s.kinds()...)
	return export.Remote("notes", rpc.InProcess("notes", mux, servicetoken.Ephemeral()))
}

// A part served over the contract answers its kinds and its pages, each capped by the kind's own limit, and refuses
// a kind it doesn't have and a cursor it didn't give out.
func TestTheContract(t *testing.T) {
	t.Parallel()
	s := &notes{n: 7}
	p := part(s)
	ws := uuid.NewV7()
	kinds, err := p.Kinds(t.Context(), ws)
	if err != nil || len(kinds) != 2 || kinds[0].Name != "notes" || len(kinds[0].Columns) != 5 {
		t.Fatalf("kinds: %+v %v", kinds, err)
	}
	page, err := p.Page(t.Context(), ws, "notes", "", 100)
	if err != nil || len(page.Rows) != 3 || page.Cursor == "" {
		t.Fatalf("the first page, capped at 3: %d rows, cursor %q, %v", len(page.Rows), page.Cursor, err)
	}
	if _, err := p.Page(t.Context(), ws, "nothing", "", 10); err == nil {
		t.Error("a kind it doesn't have: no error")
	}
	if _, err := p.Page(t.Context(), ws, "notes", "not-a-cursor", 10); err == nil {
		t.Error("a cursor it didn't give: no error")
	}
	if _, err := p.Page(t.Context(), ws, "notes", "", export.MaxPage+1); err == nil {
		t.Error("past the most a page may ask: no error")
	}
}

// The archive holds each kind as JSON Lines and as CSV, every page of it, read for the workspace asked about alone,
// and a manifest naming each with its rows. A cell that would be a formula is read as text, and the JSON keeps it.
func TestBuild(t *testing.T) {
	t.Parallel()
	s := &notes{n: 7}
	ws := uuid.NewV7()
	other := &notes{n: 1}
	local := export.Local("platform", other.kinds()[0])
	var progress []export.Progress
	var buf bytes.Buffer
	requested := time.Now().UTC().Truncate(time.Second)
	head := export.Manifest{ID: typeid.ExportID(uuid.NewV7()), RequestedAt: requested,
		Workspace: export.ManifestWorkspace{ID: typeid.WorkspaceID(ws), Slug: "acme", Name: "Acme"}}
	m, err := export.Build(t.Context(), &buf, ws, head, []export.Part{part(s), local}, export.Options{PageSize: 2,
		TempDir: t.TempDir(), Between: func(_ context.Context, p export.Progress) error {
			progress = append(progress, p)
			return nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	if m.Format != export.Format || m.Version != export.Version || m.ID != head.ID || len(m.Parts) != 2 ||
		m.Parts[0].Kinds[0].Rows != 7 || m.Parts[0].Kinds[1].Rows != 0 || m.Parts[1].Kinds[0].Rows != 1 ||
		m.CompletedAt.Before(requested) {
		t.Fatalf("the manifest: %+v", m)
	}
	for _, w := range s.reads {
		if w != ws {
			t.Fatalf("read for %s, want only %s", w, ws)
		}
	}
	if last := progress[len(progress)-1]; last.Rows != 8 || last.Total != 3 || len(s.reads) != 4 {
		t.Errorf("progress: %+v, after %d reads of 2 rows each", progress, len(s.reads))
	}

	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		_ = r.Close()
		files[f.Name] = string(b)
	}
	for _, name := range []string{"notes/notes.jsonl", "notes/notes.csv", "notes/empty.jsonl", "notes/empty.csv",
		"platform/notes.jsonl", "platform/notes.csv", export.ManifestFile} {
		if _, ok := files[name]; !ok {
			t.Errorf("no %s in %v", name, len(files))
		}
	}
	var written export.Manifest
	if err := json.Unmarshal([]byte(files[export.ManifestFile]), &written); err != nil || written.ID != m.ID ||
		written.Parts[0].Kinds[0].JSON != "notes/notes.jsonl" {
		t.Errorf("the manifest written: %+v %v", written, err)
	}
	lines := strings.Split(strings.TrimSuffix(files["notes/notes.jsonl"], "\n"), "\n")
	var second note
	if len(lines) != 7 || json.Unmarshal([]byte(lines[1]), &second) != nil ||
		second.Title != `=HYPERLINK("x"), "and a quote"` {
		t.Errorf("the JSON: %d lines, the second %+v", len(lines), second)
	}
	records, err := csv.NewReader(strings.NewReader(files["notes/notes.csv"])).ReadAll()
	if err != nil || len(records) != 8 {
		t.Fatalf("the CSV: %d records, %v", len(records), err)
	}
	if got := strings.Join(records[0], ","); got != "id,title,tags,pages,missing" {
		t.Errorf("its header: %s", got)
	}
	if r := records[2]; r[1] != `'=HYPERLINK("x"), "and a quote"` || r[2] != `["t"]` || r[3] != "1" || r[4] != "" ||
		!strings.HasPrefix(r[0], "note_") {
		t.Errorf("its second row: %q", r)
	}
	if !strings.Contains(files["notes/notes.csv"], "\r\n") {
		t.Error("the CSV's lines don't end in CRLF")
	}
	if files["notes/empty.jsonl"] != "" || files["notes/empty.csv"] != "id\r\n" {
		t.Errorf("an empty kind: %q, %q", files["notes/empty.jsonl"], files["notes/empty.csv"])
	}
}
