package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/brand"
)

// The icons a browser asks any host for, at the paths it asks: the favicon, as an ICO (what a browser fetches on its
// own) and as an SVG that follows the browser's theme, and the home screen's icon for iOS, at its path and its
// -precomposed twin. The sites' own files (internal/brand), so a tab on the API, its root or its OpenAPI document,
// looks like a tab on any of them.
var icons = map[string]struct {
	contentType string
	body        []byte
}{
	"/favicon.ico":                      {"image/x-icon", brand.FaviconICO},
	"/favicon.svg":                      {"image/svg+xml", brand.FaviconSVG},
	"/apple-touch-icon.png":             {"image/png", brand.AppleTouchIcon},
	"/apple-touch-icon-precomposed.png": {"image/png", brand.AppleTouchIcon},
}

// CacheIcon is an icon's Cache-Control: anyone may keep it for a day, then revalidate it by its ETag. A day, not
// forever, since a deploy can change the mark at the same path.
const CacheIcon = "public, max-age=86400"

// registerIcons serves the icons on mux. They're outside the API's operations, so the edge and its rate limit never
// see them, and isIcon keeps them out of the access log.
func registerIcons(mux *http.ServeMux) {
	for path, icon := range icons {
		sum := sha256.Sum256(icon.body)
		etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", icon.contentType)
			w.Header().Set("Cache-Control", CacheIcon)
			w.Header().Set("ETag", etag)
			// Answers a matching If-None-Match with 304, and HEAD and Range as they're meant to be.
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(icon.body))
		})
	}
}

// isIcon reports whether path is an icon's, which the access log leaves out: a browser asks for them by itself,
// alongside whatever it was sent to fetch, so their lines would say nothing about what callers do.
func isIcon(path string) bool {
	_, ok := icons[path]
	return ok
}
