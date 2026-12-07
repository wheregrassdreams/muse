package theme

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// Insets are the frame's optical corrections, one per edge. The correction
// belongs to the frame — a rounded, shadowed edge needs it, a square flush one
// does not — never to a particular edge: a platform answers for all four at
// once, and an experiment that collapses the ring moves them together.
type Insets struct {
	Top, Right, Bottom, Left float32
}

// frameInsets is the correction each edge carries. The default belongs to the
// frame, not to any edge: macOS and Linux draw a rounded, shadowed frame that
// needs the correction; Windows clips a square edge under DWM, with no corner
// radius and no shadow, so none of the four carries it there. Four numbers
// rather than a rule about particular edges, so collapsing the ring is one
// move and trimming one edge is one number.
var frameInsets = defaultFrameInsets()

func defaultFrameInsets() Insets {
	if runtime.GOOS == "windows" {
		return Insets{}
	}
	return Insets{Top: 2, Right: 2, Bottom: 2, Left: 2}
}

// FrameInsets returns the correction each edge carries. Read it through this
// function, never by writing the number: the value is the frame's, not the
// surface's, and there is one of it.
func FrameInsets() Insets { return frameInsets }

// SetFrameInset moves every edge together: tests use it to prove that every
// surface follows one correction, and an experiment that collapses the ring
// states it once. A window never calls it while running; the platform's own
// answer comes from defaultFrameInsets, so macOS keeps its 2 without a call.
func SetFrameInset(v float32) { frameInsets = Insets{Top: v, Right: v, Bottom: v, Left: v} }

// SetFrameInsets moves the edges independently, for an experiment that trims
// one edge and leaves the rest.
func SetFrameInsets(i Insets) { frameInsets = i }

// EdgeInset is the correction a surface that clamps to the window on all four
// sides keeps: the largest of them, so an asymmetric frame never lets a
// floating surface sit under its own edge.
func (i Insets) EdgeInset() float32 { return max(i.Top, i.Right, i.Bottom, i.Left) }

// CanvasInset is the margin a surface set into the window keeps inside the
// frame, on top of FrameInset. The editor card is the surface it was named for;
// the completion picker clamps to the window with the same two numbers, so it
// lives here rather than in the shell.
const CanvasInset float32 = 4

// FloatPanelInset is the margin a floating panel keeps from the edge it is
// clamped to. The trail's list panel and the editor's floating toolbars stand
// the same distance off the window's edge, so the number lives here rather
// than in one feature.
const FloatPanelInset float32 = 4

// ChromeBand is the height of a panel's first row. The sidebar's identity
// row, the document header, the tab strip and the window's title band are all
// one band tall, and when the tab strip sits outside the card the sidebar and
// the card start their first row on the same line — the two panels then read
// as one horizontal seam across the window instead of as two separate
// columns. That seam is deliberate; this number is what holds it.
const ChromeBand float32 = 44

// ChromeInset is the chrome grid's horizontal inset: the room a chrome row
// keeps from the pane's edge. The document header and the window's title band
// read it, and the tab strip keeps the same value as its barPadding, so their
// first and last controls stand on one vertical line. A page's own chrome (the
// image page's zoom row) reads it for the controls it puts on that grid; the
// metadata line it shares with a note reads PageGutter instead.
const ChromeInset float32 = 12

// Chrome controls come in two ranks. The small control is the chrome's icon
// button: the document header's info and overflow buttons, the overview's
// grid/list mode buttons. The window toggle is the pair that stands alone on
// the title band — the left panel toggle and the right inspector toggle — and
// it is deliberately a rank up: a toggle beside nothing has to carry its own
// weight, while a control in a header row reads as one of a set. Both ranks
// centre their glyph in the box, so a glyph size is an optical size, not a
// second layout number.
const (
	// ControlSize is the small chrome-control square, ControlRadius its
	// corner and ControlGlyph the line icon centred in it. The square keeps
	// air around the mark: the glyph does not fill the box, the box is the
	// hit target and the glyph is the picture inside it.
	ControlSize float32 = 28
	// ControlRadius is the small chrome-control's corner.
	ControlRadius float32 = 7
	// ControlGlyph is the edge of the line icon inside a ControlSize square.
	ControlGlyph float32 = 15
	// ToggleSize is the window toggle's block and ToggleRadius its corner:
	// the tab pill's own 36 DIP rank, so a toggle on the title band reads as
	// one set with the strip's pills rather than as a small square beside a
	// row of them.
	ToggleSize float32 = 36
	// ToggleRadius is the window toggle's corner.
	ToggleRadius float32 = 16
	// ToggleGlyph is the seam's anchor, not a small switch: at the panel's
	// trailing edge the icon has to hold the weight of the sidebar behind it.
	// 18 is one and a half times a 12–13 px label's cap height — the size at
	// which a line icon reads level with the text beside it — where 16 read
	// as a small switch and 20 as a button that had been scaled up on
	// purpose. The glyph size is not on the 4 DIP grid because it is an
	// optical size; the box and the paddings are.
	ToggleGlyph float32 = 18
)

// ControlInk is a chrome control's icon ladder: the glyph's ink from rest
// (80% of the text ink) to lit (full). Rest is brighter than a row icon's —
// a chrome control marks the chrome, not an item — and lit takes the glyph to
// the text's own weight, because the hover field alone left the mark dim: the
// pointer lit a patch rather than the control. lit is 0..1; callers may pass
// an animated fraction, and values outside the range clamp.
func ControlInk(dark bool, lit float32) ui.Color {
	base := SidebarText(dark)
	return base.Alpha(0.80).Mix(base, lit)
}

// ConcentricRadius is the concentric-corner rule: a rounded surface inset
// inside a rounded surface keeps inner = outer − inset. Corners that share a
// centre read as one surface cut twice — the card's content clip inside the
// card's outline, the picker's selected row inside the card's padding — while
// two independent radii read as two unrelated boxes. The rule has one owner:
// this function, so a site states what it is nested in instead of carrying a
// second radius that can drift.
func ConcentricRadius(outer, inset float32) float32 { return outer - inset }

// StripTrailingInset is the window's right edge to the tab strip row's
// trailing edge. macOS has no right-hand window buttons, so the strip keeps
// its own 8 DIP of breathing room; Windows and Linux report their caption
// buttons through the title bar, and the row tucks under their transparent
// 6 DIP cell margin. titleBarRight is that report, 0 where there are none.
//
// Clamped: a degenerate report at or under the 6 DIP margin must not pull
// the strip past the window's edge into negative air.
func StripTrailingInset(titleBarRight float32) float32 {
	if titleBarRight > 0 {
		return max(titleBarRight-6, 0)
	}
	return 8
}

// PageColumn is the widest a page's text column grows, and PageGutter is the
// least room the page keeps beside it. A note's metadata line, its title and
// its body share the column; any other page drawn in the same pane (the image
// document) centres its metadata line on the same column, so the two pages
// keep one left edge under the chrome. The editor takes both from here rather
// than repeating them in its options.
const (
	PageColumn float32 = 696
	PageGutter float32 = 40
)

// Chrome surfaces for the redesigned shell. Feature packages use these
// semantic colors instead of hard-coded hex values so light and dark mode
// stay in step. The neutral greys deliberately avoid the warm/beige cast the
// first pass picked up from the prototype's wallpaper.
// canvasShift and paperShift are the two surfaces a style pass judges
// separately: the window's own base behind everything, and the page the text
// sits on. Zero leaves both exactly as they are.
var canvasShift, paperShift float32

// SetCanvasShift moves the window's base toward white (positive) or black
// (negative). The page and the chrome band are untouched: they are their own
// layers, and moving them with the base would flatten the window.
func SetCanvasShift(v float32) { canvasShift = clampShift(v) }

// SetPaperShift moves the page the editor draws on, independently of the
// window behind it.
func SetPaperShift(v float32) { paperShift = clampShift(v) }

func clampShift(v float32) float32 {
	if v < -0.6 {
		return -0.6
	}
	if v > 0.6 {
		return 0.6
	}
	return v
}

// shifted applies one move to one surface colour.
func shifted(c ui.Color, shift float32) ui.Color {
	if shift == 0 {
		return c
	}
	target, t := ui.RGB(0, 0, 0), -shift
	if shift > 0 {
		target, t = ui.RGB(255, 255, 255), shift
	}
	return c.Mix(target, t).Alpha(float32(c.A) / 255)
}

func Canvas(dark bool) ui.Color {
	if dark {
		// The window's base reads as a dark room, not a black one. Only the base
		// lifts: the paper above it is already a layer of its own, and brightening
		// that would wash the page the content sits on.
		return shifted(ui.Hex("#1e1e1e"), canvasShift)
	}
	return shifted(ui.Hex("#e5e5e5"), canvasShift)
}

// Chrome is the separate tab-strip surface used above a flush editor. It is
// deliberately distinct from Canvas so the strip reads as a bar, not as the
// window's base background left exposed.
func Chrome(dark bool) ui.Color {
	if dark {
		return ui.Hex("#141414")
	}
	return ui.Hex("#d9d9d9")
}

func Paper(dark bool) ui.Color {
	if dark {
		return shifted(ui.Hex("#202020"), paperShift)
	}
	return shifted(ui.Hex("#fbfbfb"), paperShift)
}

// Slot is the recessed surface a block sits in when it holds something other
// than running text: a picture's container. Light sinks a step below Paper; in
// dark the same step would read as a hole, so the surface lifts above it
// instead and the block still reads as set into the page.
func Slot(dark bool) ui.Color {
	if dark {
		return ui.Hex("#262626")
	}
	return ui.Hex("#f1f1ef")
}

// The drop-zone overlay's material: what a drag target wears while a drag is
// over it (dnd.DropOverlay paints it from these). Monochrome on purpose — the
// ink is the theme's own white or black, so the overlay sits on any surface
// without spending the accent, which selection and the drag indicator own.
const (
	// DropZoneFillAlpha is the fill's strength: quiet enough that a row's own
	// label reads through it, strong enough that the zone lifts off the
	// surface behind it.
	DropZoneFillAlpha float32 = 0.07
	// DropZoneLineAlpha is the dashed border's strength. It reads over the
	// tab strip's hover wash and over plain sidebar rows alike, so it leans
	// much stronger than the fill while staying the same monochrome ink.
	DropZoneLineAlpha float32 = 0.40
	// DropZoneLineWidth is the border's width: between a hairline and the
	// tree's 2-DIP insertion line, so it reads as a zone's boundary rather
	// than as one more row mark.
	DropZoneLineWidth float32 = 1.5
)

// DressCard dresses an element as one of the app's floating cards: the paper
// the editor's page sits on, the quiet outline, and the two shadows that lift
// it off the window's base. The overview's small cards are the same card at a
// smaller size, so they wear the same dress — a reader can tell the small one
// is the big one's indicator only if both are cut from the same paper. It is
// also the LIFT step of the page card's shadow ladder: the depth a page card
// earns when the pointer raises it (DressPageCard, LiftScale).
func DressCard(el ui.Element, dark bool) ui.Element {
	el = el.Background(Paper(dark)).Border(CardBorderWidth, CardBorder(dark))
	if dark {
		return el.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.24)).
			Shadow(0, 8, 20, -8, ui.RGBA(0, 0, 0, 0.42))
	}
	return el.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.05)).
		Shadow(0, 8, 20, -6, ui.RGBA(0, 0, 0, 0.11))
}

// DressPageCard is the resting step of the page card's shadow ladder: the
// paper, the outline and the contact hairline only. A grid of cards each
// wearing the full floating stack reads as a board of heavy sheets; a page
// card wears this at rest and earns DressCard's stack when the pointer lifts
// it, so the depth it gains on hover is a step up, not one it already had.
func DressPageCard(el ui.Element, dark bool) ui.Element {
	el = el.Background(Paper(dark)).Border(CardBorderWidth, CardBorder(dark))
	if dark {
		return el.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.24))
	}
	return el.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.05))
}

// The card pose tokens: what lift and press mean, so a raised card reads the
// same in every surface that lifts one.
const (
	// LiftScale is how much a lifted card grows. Two percent: enough that the
	// sheet comes forward, little enough that a grid of them never wobbles.
	LiftScale float32 = 1.02
	// LiftRise is how far a lifted card travels up, in DIP. Lift is a raise,
	// not a departure; the shadow step carries most of the depth.
	LiftRise float32 = 2
	// PressDepth is how far a held press squeezes a card into the page, as a
	// fraction of its size — the tab pill's own depth, shared so a press
	// squeezes by the same measure everywhere.
	PressDepth float32 = 0.03
)

// CardRadius is the floating card's own corner. The join clips its page-level
// flare to this shape, so a first tab cannot overhang the card's rounded page.
const CardRadius float32 = 12

// CardBorderWidth is the outline's width, in DIP. The joined tab's tongue has
// to start at the page's first pixel, which is this far inside the card's box.
const CardBorderWidth float32 = 1

// CardBorder is the outline of a floating card. It is quieter than PaperBorder:
// a card sits on a shadow, and a strong hairline draws the box the shadow is
// there to soften.
func CardBorder(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.05)
	}
	return ui.RGBA(0, 0, 0, 0.05)
}

func PaperBorder(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.09)
	}
	return ui.RGBA(0, 0, 0, 0.07)
}

// SidebarSelected is the tint of a selected surface: a tab's pill, a chip, the
// tree row being renamed. It is the raw tint; a row that is merely selected
// fades it (RowSelected), because at full strength the row reads as a block of
// its own beside the hover wash.
func SidebarSelected(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(0, 0, 0, 0.075)
}

// RowSelected is the fill behind a selected row, in every list: the sidebar's
// tree, quick open, the command palette, the backlinks and the search results.
// One token, so "selected" is the same shade wherever a reader meets a list;
// a list that painted a colour of its own made selection a fourth semantic.
func RowSelected(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.042)
	}
	return ui.RGBA(0, 0, 0, 0.032)
}

// RowHover is the hover wash of a row: the surface's own hover fill, faded so
// hover stays quieter than RowSelected. A tab or a button takes that fill
// whole; a row is a tint, not a control.
func RowHover(hover ui.Color) ui.Color {
	return hover.Alpha(rowHoverFade)
}

const (
	// rowSelectedFade keeps a selected row quiet: 42% of the surface tint is
	// 3.2% black light and 4.2% white dark over the window's base. On the dark
	// canvas a 5.5% wash read as a lit panel rather than a row.
	rowSelectedFade float32 = 0.42
	// rowHoverFade is how much of the surface hover a row keeps: 45% lands at
	// 2.0% light and 3.2% dark, a step under a selected row.
	rowHoverFade float32 = 0.45
)

// SidebarIcon is the primary ink of a row's icon. In light appearance it used
// to be black 42% — 2.9:1 on the band — which left the secondary tokens lighter
// than it could go and the icons themselves hard to read. 68% is 6.5:1, and it
// keeps the hierarchy: quiet ink sits below it.
// TabIconQuiet is an unselected tab's icon on a glass bar. The shipped bar can
// let it fall to SidebarIconQuiet because the chosen tab is a sheet of paper; a
// glass pane marks itself with its edge, so the rest of the strip has to stay
// readable and the glyph keeps the title company.
func TabIconQuiet(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.60)
	}
	return ui.RGBA(0, 0, 0, 0.66)
}

// SidebarActionIcon is the ink of the sidebar's own actions — search, new
// note. They are a step above a list row's icon: the row's mark labels an item,
// an action is something the reader can do, and the two drawing at one weight
// made the header read as two more rows.
func SidebarActionIcon(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.60)
	}
	return ui.RGBA(0, 0, 0, 0.66)
}

// SidebarIconActive is the icon of the row the list is on. It steps up from
// SidebarIcon but stays under the label: an icon that matches the text turns
// the glyph into a second headline instead of the row's mark.
func SidebarIconActive(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.74)
	}
	return ui.RGBA(0, 0, 0, 0.76)
}

func SidebarIcon(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.54)
	}
	return ui.RGBA(0, 0, 0, 0.62)
}

// SidebarIconQuiet is the ink of secondary glyphs a reader still needs: a
// folder's disclosure chevron and count, and the footer's quiet controls.
// These values are measured to keep 4.5:1 against Canvas in each appearance.
// Do not chain another Alpha onto them: that is what took the count to 4.4:1.
func SidebarIconQuiet(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.52)
	}
	return ui.RGBA(0, 0, 0, 0.58)
}

// SidebarTextQuiet is a row's label when it is not the current one. It is a
// step below SidebarText and still clears the text floor: a list reads by which
// row is lit, not by every row shouting the same.
func SidebarTextQuiet(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.80)
	}
	return ui.RGBA(0, 0, 0, 0.74)
}

func SidebarText(dark bool) ui.Color {
	if dark {
		return ui.Hex("#ffffff")
	}
	return ui.Hex("#0f0f0f")
}

// TextMuted is the muted body ink: a path, a count, a hint. It is text, so it
// clears 4.5:1 on the window's base in both appearances, and it is never a
// glyph — icons have their own ladder (SidebarIcon / SidebarIconQuiet), which
// is why the footer's settings mark moved off it. In dark it stays a rank under
// the primary icon; #a9a9a9 was brighter than that icon, a second primary.
func TextMuted(dark bool) ui.Color {
	if dark {
		return ui.Hex("#9c9c9c")
	}
	return ui.Hex("#65656f")
}

// Eyebrow is the ink of a small label. It is text, so it clears 4.5:1 on the
// band it labels: 42% black was 2.9:1 and unreadable at 10.5 DIP, and 56% is
// 4.6:1 while staying a rank under the quiet icon ink.
func Eyebrow(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.50)
	}
	return ui.RGBA(0, 0, 0, 0.56)
}

func Divider(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.09)
	}
	return ui.RGBA(0, 0, 0, 0.09)
}
