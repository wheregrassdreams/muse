package workspace

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	componenticons "muse/nativeui/workbench/framework/components/icons"
	"muse/theme"
)

// surfaceMetrics is the search panel's frame, in DIP. The values are the
// AnyType reference's, measured at 2x and rounded to the even numbers this
// app's rows already use; docs/search-anytype-surface.md records each one
// beside the reference measurement.
type surfaceMetrics struct {
	paneW, paneH, paneRadius float32

	fieldH   float32
	stripH   float32
	sectionH float32
	rowH     float32
	footerH  float32

	rowInset  float32
	rowRadius float32
	rowPad    float32
	rowGap    float32

	slotSize   float32
	slotRadius float32
	glyphSize  float32

	chipH      float32
	chipRadius float32
	modeH      float32
	modeRadius float32
	vaultH     float32
	keycapH    float32
}

// SlotSize is a result row's media slot, in DIP. The host decodes a row's
// picture for this edge: the slot is the row's icon slot, not a card, so the
// thumbnail is cropped square to it rather than given a frame of its own.
const SlotSize float32 = 40

// maxScopeChips is how many folder scopes the strip shows. The reference's
// fixed seven fit; our labels are folder names, so the four with the most
// hits keep the strip inside the pane.
const maxScopeChips = 4

var surface = surfaceMetrics{
	paneW: 686, paneH: 640, paneRadius: 16,

	fieldH:   56,
	stripH:   44,
	sectionH: 36,
	rowH:     56,
	footerH:  40,

	rowInset:  10,
	rowRadius: 10,
	rowPad:    12,
	rowGap:    12,

	slotSize:   SlotSize,
	slotRadius: 10,
	glyphSize:  20,

	chipH:      28,
	chipRadius: 7,
	modeH:      22,
	modeRadius: 6,
	vaultH:     24,
	keycapH:    20,
}

const (
	// The pane arrives; it does not appear. The first frame is already a
	// visible surface, a fifth smaller than it will be, and the last frame is
	// the full pane. The close is the same route backwards, and its fade runs
	// to zero so the surface does not cut out at partial opacity.
	surfaceOpenDuration  = 180 * time.Millisecond
	surfaceCloseDuration = 170 * time.Millisecond
	surfaceOpenScale     = 0.98
	surfaceOpenOpacity   = 0.72
	surfaceBackdropDark  = 0.14
	surfaceBackdropLight = 0.06
)

// surfacePose maps the pane's visibility, 0 for the near edge and 1 for its
// resting place, to the scale and opacity it is painted at. The open starts
// at a visible alpha and a 0.98 scale, never at zero: the surface is already
// there in the first frame, arriving. The close is the reverse route, but its
// opacity ends at zero so it can leave.
func surfacePose(p float32, closing bool) (scale, opacity float32) {
	p = clamp01(p)
	if closing {
		e := easeOutCubic(1 - p)
		return 1 - (1-surfaceOpenScale)*e, 1 - e
	}
	e := easeOutCubic(p)
	return surfaceOpenScale + (1-surfaceOpenScale)*e, surfaceOpenOpacity + (1-surfaceOpenOpacity)*e
}

func easeOutCubic(p float32) float32 {
	inv := 1 - clamp01(p)
	return 1 - inv*inv*inv
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// paneFill is the surface the panel is cut from. The reference's panel reads
// as paper above the window, not as a second window, so it takes theme.Paper
// with the card's hairline and two shadows (§1 of the visual language).
func paneFill(dark bool) ui.Color { return theme.Paper(dark) }

func paneBorder(dark bool) ui.Color { return theme.PaperBorder(dark) }

// keycap draws one key: a small rounded rectangle with the glyph inside. The
// fill is the control surface token, not a new shade; the label uses the
// quiet ink the rest of the footer uses.
func keycap(c *ui.Context, label string, fill, ink ui.Color) {
	ui.Row(c).Height(surface.keycapH).MinWidth(surface.keycapH).Radius(4).
		Background(fill).Padding(0, 6).Justify(ui.Center).AlignItems(ui.Center).Shrink(0).
		Children(func() {
			ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(ink).SingleLine()
		})
}

// footerKeys draws the app's real shortcuts, as keycaps followed by their
// label. The reference's own shortcuts (Tab/→ refine, ⇧⌥ filters, ⌘L copy
// link) are deliberately absent: this app does not have them.
func footerKeys(c *ui.Context, t *ui.Theme) {
	label := func(text string) {
		ui.Text(c, text).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
	}
	group := func(keys func(), text string) {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(3).AlignItems(ui.Center).Children(keys)
			label(text)
		})
	}
	group(func() {
		keycap(c, "↑", t.Surface, t.TextMuted)
		keycap(c, "↓", t.Surface, t.TextMuted)
	}, locales.SearchKeyNavigate())
	group(func() {
		keycap(c, "Ctrl N/P", t.Surface, t.TextMuted)
	}, locales.SearchKeySelect())
	group(func() {
		keycap(c, "↵", t.Surface, t.TextMuted)
	}, locales.SearchKeyOpen())
	group(func() {
		keycap(c, "Esc", t.Surface, t.TextMuted)
	}, locales.SearchKeyClose())
}

// typeGlyph is the row's mark when no thumbnail is available: the file type
// the result actually is. Search only indexes Markdown today, so the note
// glyph is the common case; the image and file marks keep the slot honest if
// a wider corpus arrives.
func typeGlyph(path string) *ui.SVG {
	switch {
	case IsImagePath(path):
		return componenticons.Image()
	case isMarkdownPath(path):
		return componenticons.Note()
	default:
		return componenticons.File()
	}
}

func typeCaption(path string) string {
	switch {
	case IsImagePath(path):
		return locales.SearchTypeImage()
	case isMarkdownPath(path):
		return "Markdown"
	default:
		return locales.SearchTypeFile()
	}
}

func isMarkdownPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdx", ".mdown", ".mkd":
		return true
	}
	return false
}

// IsImagePath reports whether a path is a picture the row may show in its
// media slot. The host uses it to decide whether to ask the thumbnail store;
// a picture without a ready thumbnail keeps the Image glyph.
func IsImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".heic", ".avif", ".tif", ".tiff":
		return true
	}
	return false
}

// scopeOf is the first folder a result sits in, "" for the vault root. It is
// the only result dimension the surface owns: the engine ranks and returns
// Markdown notes, and the reference's object types are not in the hit model.
func scopeOf(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	path = strings.TrimPrefix(path, "./")
	if i := strings.IndexByte(path, '/'); i > 0 {
		return path[:i]
	}
	return ""
}

func scopeLabel(scope string) string {
	if scope == "" {
		return locales.SearchFilterAll()
	}
	return scope
}
