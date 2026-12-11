// Package typeset sets a document of our document model (services/documents/client) as a PDF: Typst, a typesetter
// run as a process of its own for each document, with the layout here (layout.typ) and the document as data it
// reads, never as markup. Every PDF is archival and accessible at once (PDF/A-2a and PDF/UA-1: tagged, its fonts
// embedded, its title and language declared, every image described), and deterministic: the same document, dated
// the same, set by the same pin (Pin), is the same bytes.
//
// The typesetter is a directory (DOCUMENTS_TYPESETTER): Typst's binary, its fonts under fonts/, and a PIN file naming
// both, as scripts/typesetter.sh makes it. Each run is bounded: one at a time per slot, a deadline, its memory capped
// on Linux, an environment holding nothing of the API's, no fonts but the pinned ones, no file but its own directory,
// and no packages, so nothing is ever fetched.
package typeset

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/language"

	"github.com/flagon-io/harbinger/internal/config"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
)

// Setting is the typesetter's directory, or none.
const Setting = "DOCUMENTS_TYPESETTER"

// ImagePath is where the API's image keeps the typesetter (.docker/api.Dockerfile).
const ImagePath = "/usr/share/harbinger/typesetter"

// LocalPath is where scripts/typesetter.sh puts it by default, from the repository's root: the local default, and
// what the tests find.
const LocalPath = "bin/typesetter"

// Pin is the typesetter and fonts every document is set with: scripts/typesetter.sh writes it to the directory's PIN
// file, and a directory pinned otherwise isn't used, so a machine never sets other bytes than another.
const Pin = "typst 0.15.1, Go Noto Kurrent v7.0"

// LayoutVersion is layout.typ's version: a change to how documents look is a new one.
const LayoutVersion = "2026-12-11"

// Renderer is what a document records it was set by: the pin, and the layout.
const Renderer = Pin + ", layout " + LayoutVersion

// Standard is the PDF profiles every document meets.
const Standard = "a-2a,ua-1"

//go:embed layout.typ
var layout []byte

// Config is where the typesetter is, or that there's none.
type Config struct {
	// Dir is its directory; empty is none.
	Dir string
}

// On says whether a typesetter is configured.
func (c Config) On() bool { return c.Dir != "" }

// LoadConfig reads DOCUMENTS_TYPESETTER. It fails closed: outside local it must say which, none included, so an
// install never keeps no documents because nobody set it. Locally, unset is LocalPath, which make dev fills, or none
// where nothing has filled it.
func LoadConfig(getenv func(string) string, env config.Env) (Config, error) {
	value, err := config.LocalDefault(getenv, env, Setting, LocalPath)
	if err != nil {
		return Config{}, err
	}
	if value == "none" || (value == LocalPath && getenv(Setting) == "" && !filled(LocalPath)) {
		return Config{}, nil
	}
	return Config{Dir: value}, nil
}

// filled says whether dir holds a typesetter: its PIN file is there.
func filled(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "PIN"))
	return err == nil
}

// Open opens the typesetter c configures, or nil for none. A directory that isn't one, or is pinned otherwise, is an
// error naming the setting, so the API doesn't start setting documents other machines wouldn't.
func (c Config) Open(slots int) (*Typesetter, error) {
	if !c.On() {
		return nil, nil
	}
	t, err := Open(c.Dir, slots)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Setting, err)
	}
	return t, nil
}

// Typesetter sets documents.
type Typesetter struct {
	bin, fonts string
	slots      chan struct{}
}

// Open opens the typesetter in dir, setting at most slots documents at once.
func Open(dir string, slots int) (*Typesetter, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	pin, err := os.ReadFile(filepath.Join(abs, "PIN")) //nolint:gosec // the install's own setting names the directory
	if err != nil {
		return nil, fmt.Errorf("no typesetter in %s (run scripts/typesetter.sh): %w", dir, err)
	}
	if got := strings.TrimSpace(string(pin)); got != Pin {
		return nil, fmt.Errorf("the typesetter in %s is %q, not %q (run scripts/typesetter.sh)", dir, got, Pin)
	}
	name := "typst"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	t := &Typesetter{bin: filepath.Join(abs, name), fonts: filepath.Join(abs, "fonts"),
		slots: make(chan struct{}, max(slots, 1))}
	for _, p := range []string{t.bin, t.fonts} {
		if _, err := os.Stat(p); err != nil {
			return nil, fmt.Errorf("the typesetter in %s is incomplete: %w", dir, err)
		}
	}
	return t, nil
}

// The ways a document isn't set.
var (
	// ErrUnsettable is text the fonts have no glyph for: PDF/A refuses to draw what it can't show.
	ErrUnsettable = errors.New("typeset: the document has text its fonts can't set")
	// ErrInvalid is a document the model doesn't hold (Check says why).
	ErrInvalid = errors.New("typeset: the document isn't one the model holds")
)

// The bounds of one run.
const (
	// runTimeout is how long one document may take to set: a few hundred milliseconds is usual.
	runTimeout = 30 * time.Second
	// maxMemory is the most address space a run may take, on Linux, where it's capped.
	maxMemory = 2 << 30
	// maxPDF is the largest PDF read back.
	maxPDF = 64 << 20
)

// input is what layout.typ reads, document.json: the document, with its language split as Typst takes it and each
// image a file beside it.
type input struct {
	Title  string       `json:"title"`
	Lang   string       `json:"lang"`
	Region *string      `json:"region"`
	Paper  string       `json:"paper"`
	Footer string       `json:"footer"`
	Blocks []inputBlock `json:"blocks"`
}

// inputBlock is a block as the layout reads it: an image's PNG is a file, at Path.
type inputBlock struct {
	Kind    string                   `json:"kind"`
	Level   int                      `json:"level,omitzero"`
	Text    string                   `json:"text,omitzero"`
	Style   string                   `json:"style,omitzero"`
	Facts   []documentsclient.Fact   `json:"facts,omitzero"`
	Columns []documentsclient.Column `json:"columns,omitzero"`
	Rows    [][]string               `json:"rows,omitzero"`
	Foot    [][]string               `json:"foot,omitzero"`
	Path    string                   `json:"path,omitzero"`
	Alt     string                   `json:"alt,omitzero"`
	Width   int                      `json:"width,omitzero"`
}

// Render sets d as a PDF. d is checked first (Check).
func (t *Typesetter) Render(ctx context.Context, d documentsclient.Document) ([]byte, error) {
	if err := Check(d); err != nil {
		return nil, err
	}
	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	dir, err := os.MkdirTemp("", "harbinger-typeset-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	in, err := t.prepare(dir, d)
	if err != nil {
		return nil, err
	}
	doc, err := json.Marshal(in, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "document.json"), doc, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "main.typ"), layout, 0o600); err != nil {
		return nil, err
	}
	return t.run(ctx, dir, d.Date)
}

// prepare writes d's images into dir, and returns what the layout reads.
func (t *Typesetter) prepare(dir string, d documentsclient.Document) (input, error) {
	tag := language.MustParse(d.Language)
	base, _, region := tag.Raw()
	in := input{Title: d.Title, Lang: base.String(), Paper: d.Paper, Footer: d.Footer,
		Blocks: make([]inputBlock, 0, len(d.Blocks))}
	if r := region.String(); r != "ZZ" && region.IsCountry() {
		in.Region = &r
	}
	for i, b := range d.Blocks {
		out := inputBlock{Kind: b.Kind, Level: b.Level, Text: b.Text, Style: b.Style, Facts: b.Facts,
			Columns: b.Columns, Rows: b.Rows, Foot: b.Foot}
		if b.Image != nil {
			name := "image-" + strconv.Itoa(i) + ".png"
			if err := os.WriteFile(filepath.Join(dir, name), b.Image.PNG, 0o600); err != nil {
				return input{}, err
			}
			out.Path, out.Alt, out.Width = name, b.Image.Alt, b.Image.Width
		}
		in.Blocks = append(in.Blocks, out)
	}
	return in, nil
}

// run runs Typst on dir's main.typ, dated date, and returns the PDF it writes.
func (t *Typesetter) run(ctx context.Context, dir string, date time.Time) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	none := filepath.Join(dir, "packages")
	// The binary is the install's own setting's; every argument is ours, the document's text in none of them.
	cmd := exec.CommandContext(ctx, t.bin, "compile", //nolint:gosec // see above
		"--root", dir,
		"--font-path", t.fonts, "--ignore-system-fonts", "--ignore-embedded-fonts",
		"--package-path", none, "--package-cache-path", none,
		"--creation-timestamp", strconv.FormatInt(date.Unix(), 10),
		"--pdf-standard", Standard,
		"--jobs", "1",
		"--diagnostic-format", "short",
		filepath.Join(dir, "main.typ"), "-")
	cmd.Dir = dir
	cmd.Env = environment(dir)
	var stdout, stderr limited
	stdout.max, stderr.max = maxPDF, 64<<10
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("typeset: starting the typesetter: %w", err)
	}
	limit(cmd.Process.Pid, maxMemory)
	err := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("typeset: the typesetter took too long: %w", ctx.Err())
	case err != nil && strings.Contains(stderr.String(), "could not be displayed with font"):
		return nil, ErrUnsettable
	case err != nil:
		// Its diagnostics quote the document, so they're never logged or returned: only that it failed.
		return nil, fmt.Errorf("typeset: the typesetter failed: %w", err)
	case stdout.over:
		return nil, errors.New("typeset: the PDF is too large")
	case !bytes.HasPrefix(stdout.Bytes(), []byte("%PDF-")):
		return nil, errors.New("typeset: the typesetter wrote no PDF")
	}
	return stdout.Bytes(), nil
}

// environment is the typesetter's environment: nothing of the API's (its secrets least of all), only its own
// directory as home, and on Windows what a process needs to start at all.
func environment(dir string) []string {
	env := []string{"HOME=" + dir, "XDG_CACHE_HOME=" + dir, "XDG_DATA_HOME=" + dir}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"SYSTEMROOT", "SystemRoot", "TEMP", "TMP"} {
			if v, ok := os.LookupEnv(name); ok {
				env = append(env, name+"="+v)
			}
		}
		env = append(env, "LOCALAPPDATA="+dir, "APPDATA="+dir)
	}
	return env
}

// limited is a buffer that keeps at most max bytes, and says whether more came.
type limited struct {
	bytes.Buffer
	max  int
	over bool
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.Len(); len(p) > room {
		l.over = true
		if room > 0 {
			l.Buffer.Write(p[:room])
		}
		return len(p), nil
	}
	return l.Buffer.Write(p)
}
