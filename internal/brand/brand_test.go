package brand

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Each icon is the sites' own, byte for byte, so a tab on the API looks like a tab on any of them.
func TestIconsAreTheSites(t *testing.T) {
	t.Parallel()
	for file, icon := range map[string][]byte{
		"icon.svg":       FaviconSVG,
		"favicon.ico":    FaviconICO,
		"apple-icon.png": AppleTouchIcon,
	} {
		site, err := os.ReadFile(filepath.Join("..", "..", "web", "www", "app", file)) //nolint:gosec // www's own files, named above
		if err != nil {
			t.Fatal(err)
		}
		if len(icon) == 0 || !bytes.Equal(site, icon) {
			t.Errorf("internal/brand's copy of www's %s differs: run make icons", file)
		}
	}
}
