package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/storage"
)

// mapTilesPrefix is the folder in the bucket the maps' files go in: MAP_TILES_URL is its public address.
const mapTilesPrefix = "maps/"

// mapFile is one of the maps' files: where it is on disk, its key in the bucket, and its type.
type mapFile struct {
	path, key, contentType string
	size                   int64
}

// mapFiles are the files in dir as the maps' folder holds them: basemap.pmtiles, and the fonts' ranges under fonts/
// with their license, each keyed under maps/ by its path in dir. Anything else in dir is an error, so a stray file is
// never published.
func mapFiles(dir string) ([]mapFile, error) {
	var files []mapFile
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { //nolint:gosec // the operator's own folder
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		var kind string
		switch {
		case rel == "basemap.pmtiles":
			kind = "application/vnd.pmtiles"
		case strings.HasPrefix(rel, "fonts/") && path.Ext(rel) == ".pbf" && strings.Count(rel, "/") == 2:
			kind = "application/x-protobuf"
		case strings.HasPrefix(rel, "fonts/") && path.Base(rel) == "OFL.txt":
			kind = "text/plain; charset=utf-8"
		default:
			return fmt.Errorf("%s isn't one of the maps' files: basemap.pmtiles, and fonts/<stack>/<range>.pbf", rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, mapFile{path: p, key: mapTilesPrefix + rel, contentType: kind, size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !hasKey(files, "basemap.pmtiles") {
		return nil, fmt.Errorf("%s has no basemap.pmtiles: build it first (scripts/map-tiles.sh)", dir)
	}
	return files, nil
}

func hasKey(files []mapFile, rel string) bool {
	for _, f := range files {
		if f.key == mapTilesPrefix+rel {
			return true
		}
	}
	return false
}

// runMapTiles is `harbinger map-tiles upload <dir>`: puts the maps' files that scripts/map-tiles.sh built into the
// bucket this process is configured with (AWS_* and STORAGE_PUBLIC_URL, as the API reads them; locally, compose.yml's
// RustFS), under maps/, and publishes each, so the app reads them at MAP_TILES_URL. Uploading again replaces them.
func runMapTiles(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	if len(args) != 2 || args[0] != "upload" {
		return errors.New("usage: harbinger map-tiles upload <dir>")
	}
	files, err := mapFiles(args[1])
	if err != nil {
		return err
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	bucket, err := storage.FromEnv(getenv, env)
	if err != nil {
		return err
	}
	return uploadMapFiles(ctx, bucket.WithTimeout(10*time.Minute), files, out)
}

// uploadMapFiles puts and publishes each file, eight at a time, the archive first: the fonts are many and small.
func uploadMapFiles(ctx context.Context, bucket *storage.Bucket, files []mapFile, out io.Writer) error {
	put := func(f mapFile) error {
		r, err := os.Open(f.path)
		if err != nil {
			return err
		}
		defer func() { _ = r.Close() }()
		if err := bucket.Put(ctx, f.key, f.contentType, r, f.size); err != nil {
			return fmt.Errorf("%s: %w", f.key, err)
		}
		if err := bucket.Publish(ctx, f.key); err != nil {
			return fmt.Errorf("%s: %w", f.key, err)
		}
		return nil
	}
	var rest []mapFile
	for _, f := range files {
		if f.key == mapTilesPrefix+"basemap.pmtiles" {
			if err := put(f); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(out, "%s: %.1f MB\n", f.key, float64(f.size)/1e6)
		} else {
			rest = append(rest, f)
		}
	}
	work := make(chan mapFile)
	errs := make(chan error, len(rest))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for f := range work {
				if err := put(f); err != nil {
					errs <- err
				}
			}
		})
	}
	for _, f := range rest {
		work <- f
	}
	close(work)
	wg.Wait()
	close(errs)
	if err := errors.Join(collect(errs)...); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "%sfonts/: %d files\n", mapTilesPrefix, len(rest))
	_, _ = fmt.Fprintf(out, "MAP_TILES_URL is %s\n", strings.TrimSuffix(bucket.URL(mapTilesPrefix), "/"))
	return nil
}

func collect(errs <-chan error) []error {
	var all []error
	for err := range errs {
		all = append(all, err)
	}
	return all
}
