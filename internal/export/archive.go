package export

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The archive's format: its name, and its version, which grows only when a reader written for the one before would
// misread it. Adding a part, a kind or a column isn't such a change; renaming or removing one, or changing what a
// field means, is.
const (
	Format  = "harbinger.workspace_export"
	Version = 1
)

// ManifestFile is the manifest's name in the archive: at its root, written last.
const ManifestFile = "manifest.json"

// Manifest describes an archive: what it is, whose, when, and every kind in it, with where its files are and how
// many rows each holds.
type Manifest struct {
	Format    string            `json:"format"`
	Version   int               `json:"version"`
	ID        typeid.ExportID   `json:"id"`
	Workspace ManifestWorkspace `json:"workspace"`
	// RequestedAt is when the export was asked for; CompletedAt, when the archive was finished, both in UTC.
	RequestedAt time.Time      `json:"requested_at"`
	CompletedAt time.Time      `json:"completed_at"`
	Parts       []ManifestPart `json:"parts"`
}

// ManifestWorkspace is the workspace an archive is of.
type ManifestWorkspace struct {
	ID   typeid.WorkspaceID `json:"id"`
	Slug string             `json:"slug"`
	Name string             `json:"name"`
}

// ManifestPart is one part of an archive, and its kinds.
type ManifestPart struct {
	Name  string         `json:"name"`
	Kinds []ManifestKind `json:"kinds"`
}

// ManifestKind is one kind in an archive: what it is, its columns, how many rows it holds, and its two files.
type ManifestKind struct {
	KindInfo
	Rows int64  `json:"rows"`
	JSON string `json:"json"`
	CSV  string `json:"csv"`
	// SHA256 is the JSON Lines file's SHA-256, in hex: what an import checks the file against before it reads a row.
	SHA256 string `json:"sha256"`
}

// Progress is how far an archive's build has come: kinds written of those there are, and rows so far.
type Progress struct {
	Kinds, Total int
	Rows         int64
}

// Options are how Build reads.
type Options struct {
	// PageSize is how many rows each page asks for: DefaultPage if unset.
	PageSize int
	// Between runs after each page: where a build waits for its database to be quiet (jobs.Pace), and reports how far
	// it's come. Its error stops the build.
	Between func(ctx context.Context, p Progress) error
	// TempDir is where each kind's CSV waits while its JSON is written: the system's if unset.
	TempDir string
}

// Build writes the workspace's archive to w, reading every part a page at a time, and returns its manifest, which
// head begins (its ID, workspace and RequestedAt): every kind of every part, in the order the parts are given and
// each lists its kinds, as <part>/<kind>.jsonl, one row a line, as the part gave it, and <part>/<kind>.csv, a header
// of its columns then a row each; then the manifest. A part that fails fails the build: an archive is whole or not
// made.
func Build(ctx context.Context, w io.Writer, workspace uuid.UUID, head Manifest, parts []Part, o Options) (Manifest,
	error) {
	if o.PageSize <= 0 {
		o.PageSize = DefaultPage
	}
	m := head
	m.Format, m.Version, m.Parts = Format, Version, make([]ManifestPart, 0, len(parts))
	seen := map[string]bool{}
	var kinds [][]KindInfo
	total := 0
	for _, p := range parts {
		if !name.MatchString(p.Name()) || seen[p.Name()] {
			return Manifest{}, fmt.Errorf("export: a part named %q, or two", p.Name())
		}
		seen[p.Name()] = true
		ks, err := p.Kinds(ctx, workspace)
		if err != nil {
			return Manifest{}, err
		}
		names := map[string]bool{}
		for _, k := range ks {
			if !name.MatchString(k.Name) || names[k.Name] || len(k.Columns) == 0 {
				return Manifest{}, fmt.Errorf("export: %s has a kind named %q, or two, or one without columns",
					p.Name(), k.Name)
			}
			names[k.Name] = true
		}
		kinds = append(kinds, ks)
		total += len(ks)
	}
	z := zip.NewWriter(w)
	progress := Progress{Total: total}
	for i, p := range parts {
		mp := ManifestPart{Name: p.Name(), Kinds: make([]ManifestKind, 0, len(kinds[i]))}
		for _, k := range kinds[i] {
			mk, err := writeKind(ctx, z, workspace, p, k, o, &progress)
			if err != nil {
				return Manifest{}, err
			}
			mp.Kinds = append(mp.Kinds, mk)
			progress.Kinds++
		}
		m.Parts = append(m.Parts, mp)
	}
	m.CompletedAt = time.Now().UTC().Truncate(time.Second)
	f, err := z.Create(ManifestFile)
	if err != nil {
		return Manifest{}, err
	}
	if err := json.MarshalWrite(f, m, jsontext.WithIndent("  ")); err != nil {
		return Manifest{}, err
	}
	if _, err := f.Write([]byte("\n")); err != nil {
		return Manifest{}, err
	}
	return m, z.Close()
}

// writeKind writes one kind's two files, the JSON as its pages come and the CSV after it, from a temporary file.
func writeKind(ctx context.Context, z *zip.Writer, workspace uuid.UUID, p Part, k KindInfo, o Options,
	progress *Progress) (ManifestKind, error) {
	mk := ManifestKind{KindInfo: k, JSON: p.Name() + "/" + k.Name + ".jsonl", CSV: p.Name() + "/" + k.Name + ".csv"}
	tmp, err := os.CreateTemp(o.TempDir, "harbinger-export-*.csv")
	if err != nil {
		return mk, err
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	buffered := bufio.NewWriter(tmp)
	c := csv.NewWriter(buffered)
	c.UseCRLF = true // RFC 4180's line ending, which every spreadsheet reads
	if err := c.Write(k.Columns); err != nil {
		return mk, err
	}
	zf, err := z.Create(mk.JSON)
	if err != nil {
		return mk, err
	}
	sum := sha256.New()
	f := io.MultiWriter(zf, sum)
	cursor := ""
	record := make([]string, len(k.Columns))
	for {
		page, err := p.Page(ctx, workspace, k.Name, cursor, o.PageSize)
		if err != nil {
			return mk, err
		}
		for _, row := range page.Rows {
			if row.Kind() != '{' {
				return mk, fmt.Errorf("export: a row of %s's %s isn't an object", p.Name(), k.Name)
			}
			if _, err := f.Write(append(row.Clone(), '\n')); err != nil {
				return mk, err
			}
			if err := cells(row, k.Columns, record); err != nil {
				return mk, fmt.Errorf("export: a row of %s's %s: %w", p.Name(), k.Name, err)
			}
			if err := c.Write(record); err != nil {
				return mk, err
			}
		}
		mk.Rows += int64(len(page.Rows))
		progress.Rows += int64(len(page.Rows))
		if o.Between != nil {
			if err := o.Between(ctx, *progress); err != nil {
				return mk, err
			}
		}
		if page.Cursor == "" {
			break
		}
		if page.Cursor == cursor {
			return mk, fmt.Errorf("export: %s's %s gave the same cursor twice", p.Name(), k.Name)
		}
		cursor = page.Cursor
	}
	mk.SHA256 = hex.EncodeToString(sum.Sum(nil))
	c.Flush()
	if err := errors.Join(c.Error(), buffered.Flush()); err != nil {
		return mk, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return mk, err
	}
	out, err := z.Create(mk.CSV)
	if err != nil {
		return mk, err
	}
	_, err = io.Copy(out, tmp)
	return mk, err
}

// formula is a cell a spreadsheet would read as a formula: one starting so is written after a ', so it's read as
// text (CSV injection). The JSON keeps every value as it is.
var formula = regexp.MustCompile(`^[=+\-@\t\r]`)

// cells fills record with row's columns: a string as it is, null as nothing, and anything else (a number, a boolean,
// an object or a list) as its JSON. A column the row doesn't have is empty.
func cells(row jsontext.Value, columns []string, record []string) error {
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(row, &fields); err != nil {
		return err
	}
	for i, col := range columns {
		v, ok := fields[col]
		switch {
		case !ok || v.Kind() == 'n':
			record[i] = ""
		case v.Kind() == '"':
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return err
			}
			if formula.MatchString(s) {
				s = "'" + s
			}
			record[i] = s
		default:
			record[i] = string(v)
		}
	}
	return nil
}
