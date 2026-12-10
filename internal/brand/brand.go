// Package brand holds the icons the API serves, the same files the sites serve: written by make icons
// (web/ui/scripts/icons.ts) from the mark, never by hand, and checked by make generate-check.
package brand

import _ "embed"

var (
	// FaviconSVG is the favicon, following the browser's theme: the sites' app/icon.svg.
	//go:embed favicon.svg
	FaviconSVG []byte
	// FaviconICO is the favicon for what reads no SVG, at 16, 32 and 48 pixels: the sites' app/favicon.ico.
	//go:embed favicon.ico
	FaviconICO []byte
	// AppleTouchIcon is the home screen's icon for iOS, 180 pixels square: the sites' app/apple-icon.png.
	//go:embed apple-touch-icon.png
	AppleTouchIcon []byte
)
