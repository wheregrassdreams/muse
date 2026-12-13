// Package outline renders caller-provided heading rows, tracks its active row
// and scrolling, and translates a selection into a typed action. Heading
// extraction and editor navigation remain with the caller.
package outline

import (
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// The rail is a short horizontal tick beside each heading's title. The title
// stays the row's content and keeps the type it had; the quieting lives in the
// mark, its ink and its length, not in a smaller row.
//
// The attachment is an 80 DIP crop of the rail, so it proves the tick's size,
// ink and a 20 px (10 DIP at 2×) pitch in a tick-only column. It does not
// establish a pitch for labelled rows: a 12 DIP row cannot hold a 12.5 DIP
// line. We keep the old readable 26 DIP row and put one tick on each line,
// which is the reading the reference can actually support.
const (
	// TickLength is the inactive mark's length. It is the length of the old
	// inactive marker (a 2.5 × 14 DIP bar) turned on its side: the tick keeps
	// the same footprint it had, only quieter and horizontal.
	TickLength = float32(14)
	// TickHeight is the resting thickness; the rounded ends take half of it.
	TickHeight = float32(2.5)
	// RowHeight is the old 26 DIP heading row. It is the rhythm of the
	// labelled rail: one tick per line, centred on that line. The tick's own
	// compactness is its 2.5 DIP height and 14 DIP length, not a shorter row.
	RowHeight = float32(26)
	// TickInset is the tick slot's inset inside a row. With the list's 8 DIP
	// padding and the right-aligned 14 DIP slot, the resting tick spans
	// x = 14..28, exactly where the old marker's left edge sat.
	TickInset = float32(6)
	// TickGap separates the tick's right edge from the title.
	TickGap = float32(6)
	// TickDepthStep is how far a nested heading's tick moves right. Depth is
	// an offset, never a different mark: the length and height stay the same.
	TickDepthStep = float32(6)

	// Ink is a fraction of the page's text ink, not a fixed grey, so the rail
	// follows the appearance the page is drawn in.
	//
	// InactiveInk is the reference's barely-there tick: #2d2d2d on #171717
	// is 9.5 % of the way from the page to white, and 9 % of the text ink
	// lands on the same value in both appearances.
	InactiveInk = float32(0.09)
	// HoverInk is a small lift, still a whisper: 34 % of the page's ink.
	HoverInk = float32(0.34)
	// ActiveInk is clearly brighter than the field but under the label ink
	// so the current section never becomes a second headline.
	ActiveInk = float32(0.62)
	// ActiveHoverInk is the active tick under the pointer: one step more,
	// not a new level.
	ActiveHoverInk = float32(0.70)

	// Hover adds two DIP of length and half a DIP of height; the active mark
	// adds four DIP of length. Both are small steps, not a size change.
	TickHoverLength = float32(2)
	TickHoverHeight = float32(0.5)
	// TickActiveLengthDelta is the one token to flip the active mark's
	// direction: +4 makes it longer than the inactive tick, -4 makes it
	// shorter like the attachment's bright middle tick. Everything else —
	// ink, hover, right edge — stays the same.
	TickActiveLengthDelta = float32(-4)
)

// Heading is a presentation row projected from the document's heading data.
// Offset is an opaque source position returned with SelectHeading.
type Heading struct {
	Level  int
	Text   string
	Offset int
}

// OutlineSnapshot contains the immutable heading projection and active source
// position supplied by the editor feature.
type OutlineSnapshot struct {
	Headings []Heading
	Caret    int
}

// ViewModel contains the immutable heading projection supplied by the caller.
type ViewModel struct{ Headings []Heading }

type ActionKind uint8

const (
	SelectHeading ActionKind = iota + 1
)

// Action requests selection/navigation to a heading. The application decides
// how to interpret Offset and how to move/focus the editor.
type Action struct {
	Kind   ActionKind
	Offset int
}

// tickStyle is one tick's geometry and ink before the spring interpolates.
type tickStyle struct {
	Length float32
	Height float32
	Ink    float32
}

// tickStyleFor returns the resting or hovered tick's target. Active is the
// section the editor's caret is in; hovered is the tick under the pointer.
func tickStyleFor(active, hovered bool) tickStyle {
	style := tickStyle{Length: TickLength, Height: TickHeight, Ink: InactiveInk}
	if active {
		style.Length += TickActiveLengthDelta
		style.Ink = ActiveInk
	}
	if hovered {
		style.Length += TickHoverLength
		style.Height += TickHoverHeight
		if active {
			style.Ink = ActiveHoverInk
		} else {
			style.Ink = HoverInk
		}
	}
	return style
}

// tickRect places one tick inside a row. The tick is right-aligned in a fixed
// 14 DIP slot, so a longer active or hovered mark grows toward the left and
// never pushes the title. Depth moves the whole slot right; the mark's size is
// still the state's, not the depth's.
func tickRect(row ui.Rect, level int, length, height float32) ui.Rect {
	depth := max(level-1, 0)
	right := row.X + TickInset + float32(depth)*TickDepthStep + TickLength
	// A pathological depth must still keep the mark inside its column: the
	// slot stops at the trailing edge before it can push the tick out.
	if edge := row.X + row.W; right > edge {
		right = edge
	}
	x := max(right-length, row.X)
	return ui.Rect{
		X: x,
		Y: row.Y + (row.H-height)/2,
		W: length,
		H: height,
	}
}

// tickMotion is one tick's three axes as animated values. They share the house
// spring (the same primitive as the tab preview and the editor's heading
// rail), so length, height and ink all start moving on the frame the pointer
// arrives and keep their velocity if the pointer crosses to another tick. The
// window moves them; the Draw below reads them and the row's Watch keeps the
// row painting while they travel, so nothing advances a spring by hand.
type tickMotion struct {
	length *ui.Animated
	height *ui.Animated
	ink    *ui.Animated
}

func newTickMotion(style tickStyle) tickMotion {
	return tickMotion{
		length: ui.NewAnimated(style.Length, motion.HouseSpring),
		height: ui.NewAnimated(style.Height, motion.HouseSpring),
		ink:    ui.NewAnimated(style.Ink, motion.HouseSpring),
	}
}

// target heads the three axes for style. A target that names the same style is
// left alone, so a frame that only repaints retargets nothing.
func (t *tickMotion) target(style tickStyle) {
	t.length.Set(style.Length)
	t.height.Set(style.Height)
	t.ink.Set(style.Ink)
}

// shown is the tick as it is drawn this frame.
func (t *tickMotion) shown() tickStyle {
	return tickStyle{
		Length: t.length.Peek(),
		Height: t.height.Peek(),
		Ink:    t.ink.Peek(),
	}
}

// tickFrame is what a row's Watch reads: the style the tick is headed for, from
// the active row and the pointer, and the three values it shows now, so the
// Watch runs again on every frame the values move and repaints the row. It is
// comparable, so an unchanged frame wakes nothing.
type tickFrame struct {
	style               tickStyle
	length, height, ink float32
}

type state struct {
	activeRow int
	// active is the row the caret's section shows; the ticks read it in their
	// drawings and effects so a click or a caret move repaints them without
	// rebuilding the rows.
	active    *ui.Signal[int]
	scroll    *ui.ScrollState
	indicator scrollbar.Indicator
	ticks     []tickMotion
}

// ensure makes a zero state usable, as NewHandle makes one.
func (s *state) ensure() {
	if s.active == nil {
		s.active = ui.NewSignal(s.activeRow)
	}
	if s.scroll == nil {
		s.scroll = ui.NewScrollState()
	}
}

func (s *state) ensureTicks(count int) {
	if len(s.ticks) > count {
		s.ticks = s.ticks[:count]
	}
	for len(s.ticks) < count {
		// A row that appears with the projection opens settled: an entrance
		// animation would make the rail flash, and the tick must never be
		// seen coming from nothing. The animated values are made while the
		// view builds and kept here, so later frames reuse them.
		s.ticks = append(s.ticks, newTickMotion(tickStyleFor(len(s.ticks) == s.activeRow, false)))
	}
}

// Handle keeps the outline's active row and toolkit scrolling private to the
// panel. The application supplies a fresh heading projection for each view.
type Handle struct{ state state }

func NewHandle() *Handle {
	state := state{activeRow: -1}
	state.ensure()
	return &Handle{state: state}
}

// SyncActiveHeading updates the displayed selection from the active editor
// caret. Heading extraction remains with the editor session.
func (h *Handle) SyncActiveHeading(headings []Heading, caret int) {
	if h == nil {
		return
	}
	active := -1
	for i, heading := range headings {
		if heading.Offset <= caret {
			active = i
		}
	}
	h.state.ensure()
	h.state.activeRow = active
	h.state.active.Set(active)
}

// Render draws the supplied immutable heading projection and owns the local
// selection and scrolling state. Selecting a heading returns its source offset
// to the application through the typed action callback.
func (h *Handle) Render(model ViewModel, dispatch func(Action)) {
	if h == nil {
		return
	}
	render(&h.state, model, dispatch)
}

// RenderSnapshot synchronizes the outline's active row with the editor caret,
// then renders the supplied immutable snapshot. The caller routes the typed
// selection action back to the editor navigation API.
func (h *Handle) RenderSnapshot(snapshot OutlineSnapshot, dispatch func(Action)) {
	if h == nil {
		return
	}
	h.SyncActiveHeading(snapshot.Headings, snapshot.Caret)
	h.Render(ViewModel{Headings: snapshot.Headings}, dispatch)
}

func render(s *state, model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	if s == nil {
		s = &state{activeRow: -1}
	}
	s.ensure()
	scroll := s.scroll

	if len(model.Headings) == 0 {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Padding(20)).Children(func() {
			ui.Text(i18n.DocumentNoHeading()).Style(mygostyle.FontSize(12), mygostyle.TextColor(mygostyle.Palette.TextMuted))
		})
		return
	}

	s.ensureTicks(len(model.Headings))
	tickIndex := make(map[int]int, len(model.Headings))
	for i, heading := range model.Headings {
		tickIndex[heading.Offset] = i
	}

	// The bar follows the same scroll-only policy as the other panes: it shows
	// while the offset moves and through the indicator's decay window, then the
	// timer hides it again.
	showScrollbar := ui.NewSignal(false)
	var scrollTimer uint64
	ui.Watch(func() ui.Point {
		return ui.Point{X: scroll.X(), Y: scroll.Y()}
	}, func(p, _ ui.Point) {
		now := c.Now()
		visible := s.indicator.Visible(now, p.X, p.Y)
		showScrollbar.Set(visible)
		if visible {
			scrollTimer++
			timer := scrollTimer
			c.After(s.indicator.Remaining(now), func() {
				if timer == scrollTimer {
					showScrollbar.Set(false)
				}
			})
		}
	})

	list := ui.List(model.Headings, func(heading Heading) int { return heading.Offset }, func(heading Heading, _ ui.ListRow) {
		i := tickIndex[heading.Offset]
		depth := float32(max(heading.Level-1, 0))
		// The row is still the click target, not the 14 × 2.5 DIP tick: the
		// mark is small, but the hand gets the whole readable row, as before.
		row := ui.Row().Style(
			mygostyle.Height(RowHeight),
			mygostyle.Padding(0, 8, 0, TickInset+TickLength+TickGap+depth*TickDepthStep),
			mygostyle.Align(mygostyle.Center),
			mygostyle.Cursor(mygostyle.CursorPointer),
			mygostyle.Hover(mygostyle.Background(mygostyle.Palette.SurfaceHover)),
		).Label(heading.Text).Tooltip(heading.Text)

		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		tick := &s.ticks[i]
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			style := tick.shown()
			mark := tickRect(r, heading.Level, style.Length, style.Height)
			p.Fill(mark, mygostyle.Palette.Text.Alpha(style.Ink), style.Height/2)
		})
		// The tick is one Watch: the active row and the pointer choose the
		// style it heads for, and reading the three values it shows keeps the
		// row painting on every frame they travel. It writes the targets, so it
		// is a Watch rather than an Effect, and repaints rather than rebuilds:
		// a hover or a caret move changes what the mark draws, not what the row
		// holds.
		ui.Watch(func() tickFrame {
			return tickFrame{
				style:  tickStyleFor(s.active.Get() == i, hovered.Get()),
				length: tick.length.Get(),
				height: tick.height.Get(),
				ink:    tick.ink.Get(),
			}
		}, func(frame, _ tickFrame) {
			tick.target(frame.style)
			row.Repaint()
		})
		row.Children(func() {
			label := ui.Text(heading.Text).Style(mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
			switch {
			case heading.Level == 1:
				label.Style(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(mygostyle.Palette.Text))
			case heading.Level == 2:
				label.Style(mygostyle.FontSize(12), mygostyle.FontWeight(500), mygostyle.TextColor(mygostyle.Palette.Text))
			default:
				label.Style(mygostyle.FontSize(11.5), mygostyle.TextColor(mygostyle.Palette.TextMuted))
			}
		})
		row.OnClick(func() {
			s.activeRow = i
			s.active.Set(i)
			if dispatch != nil {
				dispatch(Action{Kind: SelectHeading, Offset: heading.Offset})
			}
		})
	}).Style(mygostyle.Grow(1), mygostyle.Padding(0, 8), mygostyle.Gap(0)).TrackScroll(scroll)
	ui.Effect(func() { list.Scrollbars(showScrollbar.Get()) })
	// The outline sits in the sidebar panel, which is the window material when
	// the shell is translucent: the rows dissolve rather than take a tint.
	edgefade.AttachEdge(list, scroll, edgefade.ScrollEdge{
		Treatment: edgefade.Dissolve,
		Reach:     edgefade.SmallReach,
	})
}
