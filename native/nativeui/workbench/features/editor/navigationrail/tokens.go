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
	// CardWidth is unchanged: the hover card is still the host's preview.
	CardWidth = float32(256)

	// ActiveTickStretch is how much longer the active tooth is than the field:
	// only the active tooth and the one under the pointer ever move, so length
	// is what says "this one", while the ink says how loudly.
	ActiveTickStretch = float32(2)
	// ActiveTickShorter is what makes the brightest tooth the short one:
	// rest 8 DIP, active 6 DIP, exactly the crop's reading. A hover adds
	// TickHoverLength back, so an active tick still stays shorter than an
	// inactive one at rest.
	ActiveTickShorter = float32(2)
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

	// tickFrame is the animation cadence while any tick spring is moving.
	tickFrame = 16 * time.Millisecond
)
