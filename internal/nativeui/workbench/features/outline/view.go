// Package outline renders caller-provided heading rows, tracks its active row
// and scrolling, and translates a selection into a typed action. Heading
// extraction and editor navigation remain with the caller.
package outline

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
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

	// tickFrame is the animation cadence while a tick spring is moving.
	tickFrame = 16 * time.Millisecond
)

// Heading is a presentation row projected from the document's heading data.
// Offset is an opaque source position returned with SelectHeading.
type Heading struct {
	Level  int
	Text   string
	Offset int
}

// Snapshot contains the immutable heading projection and active source
// position supplied by the editor feature.
type Snapshot struct {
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

// tickMotion is one tick's three axes. They share the house spring (the same
// primitive as the tab preview and the editor's heading rail), so length,
// height and ink all start moving on the frame the pointer arrives and keep
// their velocity if the pointer crosses to another tick.
type tickMotion struct {
	length motion.Spring
	height motion.Spring
	ink    motion.Spring
}

func newTickMotion(style tickStyle, now time.Time) tickMotion {
	return tickMotion{
		length: motion.Spring{Value: style.Length, Target: style.Length, At: now},
		height: motion.Spring{Value: style.Height, Target: style.Height, At: now},
		ink:    motion.Spring{Value: style.Ink, Target: style.Ink, At: now},
	}
}

// advance moves the three springs toward style and reports whether any of them
// is still travelling. When the desktop asks for less motion they snap
// instead; either way they can never start from zero, because every target is
// a non-zero ink and the initial value is the inactive ink.
func (t *tickMotion) advance(style tickStyle, now time.Time, still bool) bool {
	t.length.Target = style.Length
	t.height.Target = style.Height
	t.ink.Target = style.Ink
	if still {
		t.length.Value, t.length.Velocity, t.length.At = style.Length, 0, now
		t.height.Value, t.height.Velocity, t.height.At = style.Height, 0, now
		t.ink.Value, t.ink.Velocity, t.ink.At = style.Ink, 0, now
		return false
	}
	t.length.Advance(now)
	t.height.Advance(now)
	t.ink.Advance(now)
	return !t.length.Landed() || !t.height.Landed() || !t.ink.Landed()
}

type state struct {
	activeRow int
	scroll    ui.ScrollState
	indicator scrollbar.Indicator
	ticks     []tickMotion
}

func (s *state) ensureTicks(count int, now time.Time) {
	if len(s.ticks) > count {
		s.ticks = s.ticks[:count]
	}
	for len(s.ticks) < count {
		// A row that appears with the projection opens settled: an entrance
		// animation would make the rail flash, and the tick must never be
		// seen coming from nothing.
		s.ticks = append(s.ticks, newTickMotion(tickStyleFor(len(s.ticks) == s.activeRow, false), now))
	}
}

// Handle keeps the outline's active row and toolkit scrolling private to the
// panel. The application supplies a fresh heading projection for each view.
type Handle struct{ state state }

func NewHandle() *Handle { return &Handle{state: state{activeRow: -1}} }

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
	h.state.activeRow = active
}

// Render draws the supplied immutable heading projection and owns the local
// selection and scrolling state. Selecting a heading returns its source offset
// to the application through the typed action callback.
func (h *Handle) Render(c *ui.Context, model ViewModel, dispatch func(Action)) {
	if h == nil {
		return
	}
	render(c, &h.state, model, dispatch)
}

// RenderSnapshot synchronizes the outline's active row with the editor caret,
// then renders the supplied immutable snapshot. The caller routes the typed
// selection action back to the editor navigation API.
func (h *Handle) RenderSnapshot(c *ui.Context, snapshot Snapshot, dispatch func(Action)) {
	if h == nil {
		return
	}
	h.SyncActiveHeading(snapshot.Headings, snapshot.Caret)
	h.Render(c, ViewModel{Headings: snapshot.Headings}, dispatch)
}

func render(c *ui.Context, s *state, model ViewModel, dispatch func(Action)) {
	if s == nil {
		fallback := state{activeRow: -1}
		s = &fallback
	}
	t := c.Theme()
	if len(model.Headings) == 0 {
		ui.Column(c).Fill().Center().Padding(20).Children(func() {
			ui.Text(c, i18n.DocumentNoHeading()).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}

	now := c.Now()
	still := c.Preferences().ReduceMotion
	s.ensureTicks(len(model.Headings), now)

	showScrollbar := s.indicator.Visible(now, s.scroll.X, s.scroll.Y)
	if showScrollbar {
		c.After(s.indicator.Remaining(now))
	}
	moving := false
	list := ui.List(c, nil, len(model.Headings), func(i int) {
		heading := model.Headings[i]
		isSelected := i == s.activeRow
		depth := float32(max(heading.Level-1, 0))
		// The row is still the click target, not the 14 × 2.5 DIP tick: the
		// mark is small, but the hand gets the whole readable row, as before.
		row := ui.Row(c).Height(RowHeight).
			Padding(0, 8, 0, TickInset+TickLength+TickGap+depth*TickDepthStep).
			AlignItems(ui.Center).Label(heading.Text).Tooltip(heading.Text).
			Cursor(ui.CursorPointer)
		hovered := row.Hovered()
		if s.ticks[i].advance(tickStyleFor(isSelected, hovered), now, still) {
			moving = true
		}
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			tick := &s.ticks[i]
			mark := tickRect(r, heading.Level, tick.length.Value, tick.height.Value)
			p.Fill(mark, t.Text.Alpha(tick.ink.Value), tick.height.Value/2)
		})
		row.Children(func() {
			label := ui.Text(c, heading.Text).SingleLine().Ellipsis("…")
			switch {
			case heading.Level == 1:
				label.FontSize(12.5).FontWeight(600).TextColor(t.Text)
			case heading.Level == 2:
				label.FontSize(12).FontWeight(500).TextColor(t.Text)
			default:
				label.FontSize(11.5).TextColor(t.TextMuted)
			}
		})
		row.OnClick(func() {
			s.activeRow = i
			if dispatch != nil {
				dispatch(Action{Kind: SelectHeading, Offset: heading.Offset})
			}
		})
	}).Grow(1).Padding(0, 8).Gap(0).TrackScroll(&s.scroll).Scrollbars(showScrollbar)
	// The outline sits in the sidebar panel, which is the window material when
	// the shell is translucent: the rows dissolve rather than take a tint.
	list = overflowfade.AttachEdge(c, list, &s.scroll, overflowfade.ScrollEdge{
		Treatment: overflowfade.Dissolve,
		Reach:     overflowfade.SmallReach,
	})
	if moving {
		c.After(tickFrame)
	}
}
