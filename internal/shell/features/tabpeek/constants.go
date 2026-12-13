package tabpeek

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The card's eye-tuned numbers, pinned by tests. They are the same numbers the
// shell's preview carried before the extraction: the card is the note's page
// in a mat, not a tooltip, so none of them follows the theme's type scale.
const (
	// Dwell is how long the pointer must rest on a pill before the card
	// opens. It is the house hover-card dwell, the same as the wiki link's.
	Dwell = 700 * time.Millisecond
	// LeaveGrace is how long the card survives after the pointer leaves, so
	// crossing from a pill to the card itself cannot lose it.
	LeaveGrace = 220 * time.Millisecond
	// EnterDuration is the card's entrance: a 96 % scale and a fade over the
	// same 120 ms the house's short move uses.
	EnterDuration = 120 * time.Millisecond
	// ExitDuration is the card's exit: a plain fade, leaving no scale behind.
	ExitDuration = 110 * time.Millisecond
	// UnmuteAfter is how long the pointer must stay off the pill a click
	// settled before that pill may preview again.
	UnmuteAfter = 250 * time.Millisecond

	// CardWidth and CardHeight are the card's box. A narrow window narrows
	// the card; the page keeps its own scale and the mat crops instead.
	CardWidth  float32 = 285
	CardHeight float32 = 230
	// CardGap is the air between the pill and the card.
	CardGap float32 = 6
	// WindowMargin keeps the card off the window's edge.
	WindowMargin float32 = 8
	// CardInScale is where the entrance starts: 96 % of the box.
	CardInScale float32 = 0.96
	// CardZIndex puts the card above the page and the strip.
	CardZIndex = 40
)

// The mat and the page it mounts.
const (
	// MatInset is the photo mount's board on every side.
	MatInset float32 = 8
	// MatHairline is the line where the mount meets what is behind it.
	MatHairline float32 = 1
	// MatRadius is the mount's corner radius; MainRadius is the sheet's.
	MatRadius  float32 = 12
	MainRadius float32 = 4

	// CaptionBand is the line an image card's facts sit on, and PicturePad is
	// the mount's reveal around the picture.
	CaptionBand float32 = 24
	PicturePad  float32 = 6
)

// SnapshotLimit bounds the page canvases kept across tab changes. One card
// shows one; the rest are recent tabs a pointer can return to without a fresh
// capture.
const SnapshotLimit = 4

// The UI keys, shared with the shell's tests and the tooltip's suppression.
const (
	KeyCard    = "tab-preview"
	KeyPage    = "tab-preview-page"
	KeyPicture = "tab-preview-picture"
	KeyImage   = "tab-preview-image"
	KeyCaption = "tab-preview-caption"
)

// Theme colors. The mat is deliberately dark in both appearances: it is the
// frame around a sheet, and the sheet keeps the theme's own paper.
var mat = style.Hex("#0B0B0C")

// matBorder is the hairline where the mount meets what is behind it: white
// 10 % on dark, a quiet black 12 % in the light appearance.
func matBorder(dark bool) style.Color {
	if dark {
		return style.RGBA(255, 255, 255, 0.10)
	}
	return style.RGBA(0, 0, 0, 0.12)
}

// CardWidthAt keeps the card inside a narrow window. The type never shrinks
// for it: the page's scale floor and the mat's crop absorb the loss.
func CardWidthAt(windowW float32) float32 {
	return min(CardWidth, max(windowW-2*WindowMargin, 1))
}

// CardX keeps the card fully on screen: a pill near either end of the strip
// nudges the frame inward rather than letting it hang off the window.
func CardX(x, width, windowW float32) float32 {
	return min(max(x, WindowMargin), max(windowW-width-WindowMargin, WindowMargin))
}

// InnerSize is the page's window inside the mat, in DIPs, for a card of cardW.
func InnerSize(cardW float32) (w, h float32) {
	return max(cardW-2*(MatHairline+MatInset), 0),
		max(CardHeight-2*(MatHairline+MatInset), 0)
}

// Place returns the card's box at rest for a pill's rect: under the pill, and
// inside the window horizontally.
func Place(pill ui.Rect, windowW float32) ui.Rect {
	w := CardWidthAt(windowW)
	return ui.Rect{
		X: CardX(pill.X, w, windowW),
		Y: pill.Y + pill.H + CardGap,
		W: w,
		H: CardHeight,
	}
}
