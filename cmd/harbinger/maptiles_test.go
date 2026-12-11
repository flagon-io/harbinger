package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/storagetest"
)

// writeMapDir lays out a built maps folder: the archive, a font's two ranges and its license, and returns it.
func writeMapDir(t *testing.T, extra ...string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"basemap.pmtiles":                     "PMTiles\x03 not really the rest of one",
		"fonts/Noto Sans Regular/0-255.pbf":   "glyphs 0",
		"fonts/Noto Sans Regular/256-511.pbf": "glyphs 256",
		"fonts/OFL.txt":                       "SIL Open Font License",
	}
	for _, name := range extra {
		files[name] = "stray"
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestMapFiles(t *testing.T) {
	t.Parallel()
	files, err := mapFiles(writeMapDir(t))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.key] = f.contentType
	}
	want := map[string]string{
		"maps/basemap.pmtiles":                     "application/vnd.pmtiles",
		"maps/fonts/Noto Sans Regular/0-255.pbf":   "application/x-protobuf",
		"maps/fonts/Noto Sans Regular/256-511.pbf": "application/x-protobuf",
		"maps/fonts/OFL.txt":                       "text/plain; charset=utf-8",
	}
	if len(got) != len(want) {
		t.Fatalf("the files: %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}

	// A stray file is never published; a folder without the archive has nothing to show.
	if _, err := mapFiles(writeMapDir(t, "secrets.env")); err == nil || !strings.Contains(err.Error(), "secrets.env") {
		t.Errorf("a stray file: %v", err)
	}
	empty := t.TempDir()
	if _, err := mapFiles(empty); err == nil || !strings.Contains(err.Error(), "no basemap.pmtiles") {
		t.Errorf("no archive: %v", err)
	}
}

// The files go into a real bucket under maps/, each with its type, and the archive reads back by range, as the app
// reads it.
func TestUploadMapFiles(t *testing.T) {
	t.Parallel()
	bucket := storagetest.Open(t).WithTimeout(time.Minute)
	files, err := mapFiles(writeMapDir(t))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := uploadMapFiles(t.Context(), bucket, files, &out); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		obj, err := bucket.Stat(t.Context(), f.key)
		if err != nil || obj.Size != f.size || obj.ContentType != f.contentType {
			t.Errorf("%s: %+v %v", f.key, obj, err)
		}
	}
	head, err := bucket.Head(t.Context(), "maps/basemap.pmtiles", 7)
	if err != nil || string(head) != "PMTiles" {
		t.Errorf("the archive's first bytes: %q %v", head, err)
	}
	for _, line := range []string{"maps/basemap.pmtiles:", "maps/fonts/: 3 files", "MAP_TILES_URL is http"} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("the output doesn't say %q:\n%s", line, out.String())
		}
	}
	if strings.Contains(out.String(), storagetest.Config().SecretAccessKey) {
		t.Error("the output quotes the secret")
	}
}
