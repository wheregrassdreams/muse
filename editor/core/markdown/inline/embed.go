package inline

import (
	"path/filepath"
	"strings"
)

// imageExtensions is the one set of names the app draws as pictures: every
// format the image loader decodes (PNG, JPEG, GIF, WebP, BMP, and SVG through
// the canvas rasterizer) plus the ones the vault already treats as image
// documents though no decoder is registered yet (TIFF, ICO, AVIF, HEIC, HEIF).
// The parser and the drop writers share this list, so an embed always draws
// the picture a drop named.
var imageExtensions = []string{
	".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp",
	".tif", ".tiff", ".ico", ".avif", ".heic", ".heif",
	".svg",
}

// IsImageName reports whether a wiki-embed target has an image extension.
// Resolution and loading are owned by the host; this package only classifies
// the source target.
func IsImageName(target string) bool {
	ext := strings.ToLower(filepath.Ext(target))
	for _, candidate := range imageExtensions {
		if ext == candidate {
			return true
		}
	}
	return false
}

// ImageExtensions returns the extensions IsImageName accepts, each with its
// leading dot, so hosts can filter file pickers by the same list.
func ImageExtensions() []string { return append([]string(nil), imageExtensions...) }
