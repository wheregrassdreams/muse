package layout

import "github.com/egoist/mygo/ui"

// DefaultSeam is the shipped air between the page and the panel or inspector.
// ComputePage treats Seam literally, including zero, so a caller that wants the
// shipped number passes this value; the constant is the one owner of the
// number, not a hidden default in the geometry.
const DefaultSeam float32 = 8

// DefaultInspectorCard is the inspector's card width used when PageInput names
// none. The properties feature normally states its own width; this stand-in is
// for a caller that composes the trailing host before the window's first
// frame, and for fixtures that leave the width out.
const DefaultInspectorCard float32 = 340

// PageFlags selects the page's dress and where its tab strip lives.
type PageFlags struct {
	// TabsInside moves the tab strip out of the window band and into the
	// page's own header row. It is layout.Input.TabsInside for the same frame:
	// the page layer never derives it from another signal.
	TabsInside bool

	// Flat selects the flush paper dress instead of the floating card. The
	// paper reaches the pane's leading, top and bottom edges; only the
	// inspector's half of the seam is given up on the trailing edge.
	Flat bool

	// Home selects the collection overview: the canvas is the page, with no
	// card and no paper. TabsInside still decides whether the overview draws
	// its own strip row; Flat only changes where that row starts, as it does
	// in the shipped home canvas (zero for flat, the canvas inset plus the
	// card outline otherwise).
	Home bool
}

// PageInput is one page state. It is deliberately separate from Input: Input
// is the window layer (title band, sidebar columns and the PaneArea they
// leave), PageInput is the page layer inside that pane. Every number arrives
// here, including the window frame's own trailing and bottom optical
// corrections; ComputePage reads no theme, no ui.Current and no feature
// state.
//
// Pane is the page's available box. It is normally Output.PaneArea, whose
// origin is the band's floor. A caller whose page starts at another vertical
// origin -- when the tab strip is the page's first row and the window band
// contributes only its toggles, the page starts at the window's top -- passes
// that box instead. PageOutput rects use Pane's origin and never escape it.
// The top correction of the frame belongs to the band's seat, not to the
// page, so PageOutput does not add it.
//
// The fields stay flat on purpose. The card, flat and home dresses share the
// same independent numbers, and the production side builds exactly one
// PageInput (Composer); grouping Inset/Seam/Border/TabsHeight into a nested
// struct would only give that same set a second name at the call site.
type PageInput struct {
	Pane  ui.Rect
	Flags PageFlags

	// Inset is the surface's margin inside the pane: theme.CanvasInset. Flat
	// paper and the overview do not take it on three sides. Zero and negative
	// values mean no inset.
	Inset float32
	// Seam is the air between the page and the panel or inspector:
	// PaneSeam. The page gives up half of it on each side; the neighbour owns
	// the other half. Zero and negative values mean no seam.
	Seam float32
	// Border is the floating card's outline width: theme.CardBorderWidth.
	// Zero and negative values mean no outline.
	Border float32
	// TabsHeight is the height of the page-docked strip row, normally the
	// chrome band. It is read only while Flags.TabsInside is set. Zero and
	// negative values mean no row.
	TabsHeight float32

	// InspectorCard is the inspector's own card width, not its trailing
	// column. Zero or negative means DefaultInspectorCard.
	InspectorCard float32
	// InspectorReveal is the trailing host's animated column width this
	// frame, from 0 to InspectorColumn. Values outside that range are clamped
	// by the progress they produce.
	InspectorReveal float32
	// FrameTrailing and FrameBottom are the window frame's optical
	// corrections on the edges the page reaches (theme.FrameInsets.Right and
	// Bottom). Zero and negative values mean no correction.
	FrameTrailing float32
	FrameBottom   float32
}

// PageOutput is the page geometry of one frame. An empty rect means the box is
// not shown (no pane area, no card, no in-page strip).
type PageOutput struct {
	// Canvas is the mode's outer surface: the floating card's border box in
	// card mode, the paper box in flat mode, and the overview box in home
	// mode. It is the rect a page-bounds observer reports for the surface the
	// mode paints.
	Canvas ui.Rect

	// Card is the floating card's border box. It equals Canvas in card mode
	// and is zero in flat and home modes.
	Card ui.Rect

	// Page is the content column after the surface's own chrome: the card
	// outline and, when the tabs are docked in the page, the strip row.
	Page ui.Rect

	// TabsRow is the page's docked strip row. It is zero while the window
	// band owns the tabs, and is clipped by the page's remaining height.
	TabsRow ui.Rect

	// InspectorColumn is the inspector's full open trailing column width:
	// the page's half of the seam, the inspector card, and the window's
	// trailing inset. It does not depend on Pane or on the reveal.
	InspectorColumn float32

	// InspectorProgress is InspectorReveal divided by InspectorColumn,
	// clamped to 0..1. A non-positive full width is treated as 1.
	InspectorProgress float32

	// PageTrailing is the page's animated trailing inset: the whole
	// ring on the right while the inspector is closed, half the seam once it
	// is fully open. Flat paper and the overview start at zero because they
	// reach the window's rim themselves.
	PageTrailing float32
}

// InspectorColumnWidth is the trailing column's open width: half the seam the
// page gives up, the inspector's card, the window inset outside it, and the
// frame's trailing correction. A zero or negative card means
// DefaultInspectorCard. It is the same number the trailing sidebar host uses
// for its rest width and the canvas uses to know how much it gives up.
func InspectorColumnWidth(card, inset, seam, frameTrailing float32) float32 {
	if card <= 0 {
		card = DefaultInspectorCard
	}
	return max(seam, 0)/2 + card + max(inset, 0) + max(frameTrailing, 0)
}

// InspectorProgress is how far the trailing column has travelled from closed
// (0) to open (1). A non-positive full width is treated as 1, matching the
// shipped shell's stand-in when a fixture leaves the column out; values
// outside the range clamp.
func InspectorProgress(sheetWidth, full float32) float32 {
	if full <= 0 {
		full = 1
	}
	return clamp(sheetWidth/full, 0, 1)
}

// ComputePage lays out the page inside in.Pane. It is the page-layer
// counterpart of Compute: Compute places the window's band, sidebars and
// PaneArea, and ComputePage only derives the canvas, card, page and page-header
// rects from that pane. It reads no theme and no global, never panics on zero
// or negative sizes, and never returns a negative width or height. It does not
// replace any workbench geometry: the window output is unchanged and callers
// migrate to it explicitly.
func ComputePage(in PageInput) PageOutput {
	pane := normalizePagePane(in.Pane)
	inset := max(in.Inset, 0)
	seam := max(in.Seam, 0)
	border := max(in.Border, 0)
	tabsHeight := max(in.TabsHeight, 0)
	seat := seam / 2

	column := InspectorColumnWidth(in.InspectorCard, inset, seam, in.FrameTrailing)
	progress := InspectorProgress(in.InspectorReveal, column)
	out := PageOutput{
		InspectorColumn:   column,
		InspectorProgress: progress,
	}

	// The card keeps the window's whole trailing ring while the inspector is
	// closed and gives it up to half the seam once the sheet is open. Flat
	// paper and the overview reach the pane's own trailing edge, so they only
	// give up half the seam.
	var closedTrailing float32
	if !in.Flags.Flat && !in.Flags.Home {
		closedTrailing = inset + max(in.FrameTrailing, 0)
	}
	out.PageTrailing = closedTrailing + (seat-closedTrailing)*progress

	if pane.W <= 0 || pane.H <= 0 {
		return out
	}

	canvasW := max(pane.W-out.PageTrailing, 0)
	switch {
	case in.Flags.Home:
		out.Canvas = pageRect(pane.X, pane.Y, canvasW, pane.H)
		top := float32(0)
		if in.Flags.TabsInside {
			if !in.Flags.Flat {
				top = min(inset+border, pane.H)
			}
			out.TabsRow, out.Page = pageHeaderAndBody(pane.X, pane.Y+top, canvasW, pane.H-top, tabsHeight)
		} else {
			out.Page = out.Canvas
		}

	case in.Flags.Flat:
		out.Canvas = pageRect(pane.X, pane.Y, canvasW, pane.H)
		if in.Flags.TabsInside {
			out.TabsRow, out.Page = pageHeaderAndBody(pane.X, pane.Y, canvasW, pane.H, tabsHeight)
		} else {
			out.Page = out.Canvas
		}

	default:
		top := float32(0)
		if in.Flags.TabsInside {
			top = inset
		}
		cardW := max(pane.W-seat-out.PageTrailing, 0)
		cardH := max(pane.H-top-inset-max(in.FrameBottom, 0), 0)
		out.Card = pageRect(pane.X+seat, pane.Y+top, cardW, cardH)
		out.Canvas = out.Card
		if !out.Card.Empty() {
			contentW := max(out.Card.W-2*border, 0)
			contentH := max(out.Card.H-2*border, 0)
			contentX := out.Card.X + border
			contentY := out.Card.Y + border
			if in.Flags.TabsInside {
				out.TabsRow, out.Page = pageHeaderAndBody(
					contentX, contentY, contentW, contentH, tabsHeight,
				)
			} else {
				out.Page = pageRect(contentX, contentY, contentW, contentH)
			}
		}
	}
	return out
}

// pageHeaderAndBody splits the available box into the strip row and the page
// column under it. The row is clipped by the available height; the body takes
// the rest. A box with no width or height yields zero rects.
func pageHeaderAndBody(x, y, w, h, header float32) (ui.Rect, ui.Rect) {
	if w <= 0 || h <= 0 {
		return ui.Rect{}, ui.Rect{}
	}
	header = min(max(header, 0), h)
	return pageRect(x, y, w, header), pageRect(x, y+header, w, h-header)
}

// pageRect returns a rect with a positive size, or the zero rect when the box
// has no area.
func pageRect(x, y, w, h float32) ui.Rect {
	if w <= 0 || h <= 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: x, Y: y, W: w, H: h}
}

// normalizePagePane clamps a pane so every derived rect starts inside it. A
// pane with no width or no height is the zero rect.
func normalizePagePane(r ui.Rect) ui.Rect {
	if r.W <= 0 || r.H <= 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: max(r.X, 0), Y: max(r.Y, 0), W: r.W, H: r.H}
}
