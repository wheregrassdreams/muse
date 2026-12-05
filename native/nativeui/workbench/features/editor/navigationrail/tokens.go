package navigationrail

import "time"

// The rail is a comb, not a list. Its attachment is an 80 × 216 crop at 2×
// (40 × 108 DIP): three horizontal ticks on 10 DIP centres, 2 DIP thick,
// the outer two about 8 DIP long and the bright middle one about 6 DIP.
// The inactive tick is #2d2d2d on #171717, 9.5 % of the way from the page to
// white; the middle one reads about 78 % toward white. Everything below is
// that reading, expressed in DIP and in fractions of the ink the host
// supplies.
const (
	// Width is the rail's column. The strip stays 28 DIP wide so the mark
	// never changes the editor's measure.
	Width = float32(28)
	// Inset is the gap from the page's right edge to the strip. The tick's
	// right edge therefore sits 12 DIP in from the page, as in the crop.
	Inset = float32(12)

	// TickLength is the resting tick. The reference is 8 DIP; the old mark
	// was 16, which is a list item, not a comb tooth.
	TickLength = float32(8)
	// TickHeight is the mark's thickness. Its ends are fully rounded, so the
	// corner radius is always half of this.
	TickHeight = float32(2)
	// Pitch is the distance between ticks while the rail has room. The
	// reference's 20 px at 2× is 10 DIP, tighter than the old 14 DIP row.
	Pitch = float32(10)
	// CardWidth and CardHeight are the retired hover card's box. The panel
	// grows from that box rather than from nothing, so the first frame of the
	// surface is already an object beside the trail.
	CardWidth  = float32(256)
	CardHeight = float32(66)

	// ActiveTickStretch is how much longer the active tooth is than the field:
	// only the active tooth and the one under the pointer ever move, so length
	// is what says "this one", while the ink says how loudly. The crop's bright
	// middle tick is short, but a short active tooth sat under the pointer's
	// own enlargement; the shipped reading makes the active tooth the long one
	// at rest and lets the hover add its two DIP on top.
	ActiveTickStretch = float32(2)
	// TickHoverLength and TickHoverHeight are the whole hover enlargement:
	// two DIP more length and half a DIP more thickness. Neighbours keep
	// their own rects; right alignment means the growth goes left.
	TickHoverLength = float32(2)

	// The hover card: the page's surface, its own hairline, the card family's
	// corner, and type one step under the page's so the card reads as a
	// whisper beside the rail rather than a second document.
	CardRadius      = float32(12)
	CardTitleSize   = float32(13)
	CardExcerptSize = float32(12)
	TickHoverHeight = float32(0.5)

	// The four inks are fractions of the host's colour for that state, not
	// raw colours: Frame.MarkerColor, HoverColor and ActiveColor name the
	// ink, and these tokens name how little of it may show. Keeping the
	// fractions here means the rail's quiet is one table, not four call
	// sites.
	//
	// InactiveInk lands on 9.5–10 % of the way from the page to white in
	// dark and 12–13 % toward black in light: visible only as a pressure on
	// the page, never as a line.
	InactiveInk = float32(0.27)
	// HoverInk is the pointer's small lift, still far under the active tick.
	HoverInk = float32(0.40)
	// ActiveInk is 78 % of the page's heading ink (about 74 % toward white
	// on dark paper, the crop's average tooth): clearly brighter than its
	// neighbours, still under the heading text it marks.
	ActiveInk = float32(0.78)
	// ActiveHoverInk is one step more for the active tick under the pointer,
	// not a new level.
	ActiveHoverInk = float32(0.88)

	// The list panel is the card grown up: the same surface, hairline and
	// radius, wide enough for a heading and its indent. It appears only after
	// a rest and leaves only after a grace, so crossing the trail on the way to
	// the scrollbar never opens it and crossing between the rail and the panel
	// never dismisses it.
	PanelWidth = float32(300)
	// PanelOpenGrow is the fraction of the full rect the surface starts at: a
	// few percent, enough to read as arriving rather than appearing, small
	// enough that the list behind it is already legible on the first frame.
	PanelOpenGrow  = float32(0.94)
	PanelRadius    = CardRadius
	PanelRowHeight = float32(32)
	// PanelPad is the one inset on every side of the panel's content: the top
	// padding's value, so the first row sits as far from the panel's top as it
	// does from its side, and the wash reads as a row inside a box.
	PanelPad       = float32(6)
	PanelRowRadius = float32(6)
	// PanelRowSize is the page's meta size: the panel is a map of the page,
	// not a second copy of it. Every title carries PanelRowWeight — the weight
	// is a semantic (these are headings), not a state: the active row is told
	// apart by the travelling wash alone, with no weight or ink change, so the
	// text never moves while the rectangle does.
	PanelRowSize   = float32(13.5)
	PanelRowWeight = 600
	// PanelTextInset is the room between the wash's left edge and the title: a
	// row whose text starts on the rectangle's edge reads as pressed into it.
	PanelTextInset = float32(10)
	// PanelIndentStep is one level's step: a nudge, like the teeth's, not a
	// tree's full indent.
	PanelIndentStep = float32(10)
	// PanelSeparatorGap is the air on each side of the 1 DIP hairline that
	// holds the action row apart from the list.
	PanelSeparatorGap = float32(6)
	// panelMargin keeps the surface off the window's edge.
	panelMargin = float32(6)

	// PanelDwell is how long the pointer must rest on the rail before the list
	// opens: short enough to feel immediate when the reader stops, long enough
	// that crossing the trail to the scrollbar does not flash it.
	PanelDwell = 240 * time.Millisecond
	// PanelGrace is how long a surface survives after the pointer leaves it:
	// the hand travelling between the rail and the panel, or across the page's
	// edge, is not a dismissal.
	PanelGrace = 140 * time.Millisecond
	// PanelPressGap is how close two press reports must be to count as one:
	// the toolkit can deliver a single click over more than one frame.
	PanelPressGap = 250 * time.Millisecond

	// PanelVeilFloor is the ink the surface already has on its first frame:
	// the seed box is visible, so nothing appears out of nothing. The fade is
	// its own track — in fast, out over the box's own travel.
	PanelVeilFloor = float32(0.55)
	PanelFadeIn    = 140 * time.Millisecond
	PanelFadeOut   = 120 * time.Millisecond

	// tickFrame is the animation cadence while any tick spring is moving.
	tickFrame = 16 * time.Millisecond
)
