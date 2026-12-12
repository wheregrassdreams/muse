package navigationrail

// The rail's hover surface grows from the single-heading card into the
// document's whole heading list. A rest opens it, the panel's right edge is
// the rail's own right edge, and the list highlights the same heading the
// active tooth marks: one value, read from Frame.Active, never a second guess.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Panel is what only the host can supply: every heading's display title, and
// the action row's state and verb. Titles are a function because projecting
// the whole document's heading text is only worth it while the panel is on
// screen; the host may cache them by revision.
type Panel struct {
	Titles      func() []string
	SidebarOpen bool
	OpenSidebar func()
	// Jump takes the heading's source offset, not an index into a revision:
	// the panel remembers the offsets it last drew and hands one back, so a
	// press cannot be lost to a stale revision or an unmeasured first frame.
	Jump func(offset int)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// panelState belongs to one rail. It holds the hover surface's clock: how long
// the pointer has rested (dwell), how long it has been away (grace), the spring
// that carries its box, the tween that carries its ink, and the one floating
// rectangle that marks the active row.
type panelState struct {
	On         bool
	Open       motion.Spring
	Fade       motion.Tween
	Veil       float32
	HoverSince time.Time
	LeftSince  time.Time
	// WasDown is the press edge, and LastPress is the guard behind it: the
	// toolkit can report one press on more than one frame (a click and its
	// release, or two frames of one press), and one press must resolve one row
	// once — twice opens the outline twice and jumps twice.
	WasDown   bool
	LastPress time.Time
	// Offsets are the heading offsets the panel drew, in list order: the press
	// resolves against these rather than against the frame that happens to be
	// in hand when the click arrives.
	Offsets    []int
	Anchor     float32
	Rect       ui.Rect
	Box        ui.Rect
	Scroll     ui.ScrollState
	Rows       int
	Hover      bool
	HoverRow   int
	scrollOnce bool
	// Wash is the active row's mark in the list's content space, so it scrolls
	// with the rows; WashPlaced keeps the first open from sliding in from the
	// top of the list.
	Wash       motion.RectSpring
	WashPlaced bool
}

// panelTravel is the box spring's unit: the surface's own width in DIP. A
// spring on a 0..1 axis would settle the moment it was within the house's
// 0.05 DIP of its target, which is five percent of the whole animation;
// travelling the real distance keeps "landed" a fifth of a pixel.
const panelTravel = PanelWidth

func (p *panelState) ease() float32 { return max(0, min(1, p.Open.Value/panelTravel)) }

// draws reports whether the panel owes a frame: it is open, or the box or the
// ink is still carrying it out of or back into the rail.
func (p *panelState) draws(now time.Time) bool {
	return p.On || p.Open.Value > panelTravel*0.01 || !p.Fade.Done(now)
}

// advance runs the surface's clock. A rest on the rail is a dwell before it
// opens, so crossing the trail on the way to the scrollbar never flashes the
// list; leaving it is a grace before it closes, so a hand moving between the
// rail and the panel does not dismiss it. Both are real time, not frame counts.
func (s *state) advancePanel(frame Frame, panel Panel, now time.Time, still bool, railHover bool) {
	p := &s.Panel
	surface := railHover || p.Hover
	if surface {
		p.LeftSince = time.Time{}
		// The dwell only starts for a panel that can open; without a list
		// source the rail is just the rail.
		if !p.On && p.HoverSince.IsZero() && panel.Titles != nil {
			p.HoverSince = now
		}
		if !p.On && !p.HoverSince.IsZero() && now.Sub(p.HoverSince) >= PanelDwell && panel.Titles != nil {
			p.On = true
			p.Anchor = s.openAnchor(frame)
			p.scrollOnce = true
			// The dwell is spent: a later close must not find it already
			// elapsed and reopen the surface on the next frame.
			p.HoverSince = time.Time{}
			// The surface is already visible when it opens, at the seed box's
			// floor; it never starts from nothing.
			if p.Veil < PanelVeilFloor {
				p.Veil = PanelVeilFloor
			}
			p.Fade = motion.Tween{From: p.Veil, To: 1, Start: now, Duration: PanelFadeIn, Curve: ui.EaseOut}
		}
	} else {
		p.HoverSince = time.Time{}
		if p.On {
			if p.LeftSince.IsZero() {
				p.LeftSince = now
			} else if now.Sub(p.LeftSince) >= PanelGrace {
				p.On = false
				// The ink leaves on its own track, over the box's own travel,
				// so the last thing seen is the surface dimming.
				p.Fade = motion.Tween{From: p.Veil, To: 0, Start: now, Duration: PanelFadeOut, Curve: ui.EaseOut}
			}
		}
	}
	target := float32(0)
	if p.On {
		target = panelTravel
	}
	retarget := p.Open.Target != target
	p.Open.Target = target
	switch {
	case still:
		p.Open.Value, p.Open.Velocity, p.Open.At = target, 0, now
		p.Veil = 0
		if p.On {
			p.Veil = 1
		}
	case retarget:
		// A surface that has been resting asks for no frames, so its spring's
		// clock is as old as the rest. Anchoring it on the retarget is what
		// makes the close start on this frame instead of integrating the whole
		// idle gap at once, which would cut the motion short.
		p.Open.At = now
	default:
		p.Open.Advance(now)
	}
	if !still {
		p.Veil = max(0, min(1, p.Fade.At(now)))
	}
	if !p.On && p.Open.Value < panelTravel*0.01 && p.Veil < 0.01 {
		p.Open.Value, p.Open.Velocity = 0, 0
		p.Hover, p.Rect, p.Box, p.Veil, p.HoverRow = false, ui.Rect{}, ui.Rect{}, 0, -1
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		p.Scroll, p.scrollOnce, p.Rows, p.Wash, p.WashPlaced = ui.ScrollState{}, false, 0, motion.RectSpring{}, false
	}
}

// openAnchor is the tooth the panel grows from: the one under the pointer,
// else the active one, else the middle of the column.
func (s *state) openAnchor(frame Frame) float32 {
	i := s.Hover
	if i < 0 || i >= len(s.Ys) {
		i = frame.Active
	}
	if i < 0 || i >= len(s.Ys) {
		return s.Rect.Y + s.Rect.H/2
	}
	return s.Rect.Y + s.Ys[i]
}

// panelWait is how long until the surface's next frame for a reason other
// than motion: the dwell or grace deadline. While the box spring or the ink
// tween is moving, moving is true and the next frame comes from the display
// instead of a clock.
func (s *state) panelWait(now time.Time) (wait time.Duration, moving bool) {
	p := &s.Panel
	if s.Anim || !p.Open.Landed() || !p.Fade.Done(now) {
		return 0, true
	}
	switch {
	case p.On && !p.LeftSince.IsZero():
		return max(PanelGrace-now.Sub(p.LeftSince), 0) + time.Millisecond, false
	case !p.On && !p.HoverSince.IsZero():
		return max(PanelDwell-now.Sub(p.HoverSince), 0) + time.Millisecond, false
	}
	return 0, false
}

// drawPanel paints the open list. Its right edge is the rail column's right
// edge, the card's own anchor: the surface grows out of the trail, leftwards,
// and vertically from the tooth that opened it.
func (s *state) drawPanel(bounds ui.Rect, frame Frame, panel Panel, jump func(uint64, int), now time.Time) {
	ctx := ui.Current()
	p := &s.Panel
	ease := p.ease()
	theme := ctx.Theme()
	dark := theme.Dark
	right := s.Rect.X + s.Rect.W
	width := min(PanelWidth, bounds.W-2*Inset-8)
	if width <= 0 {
		return
	}
	rows := len(frame.Items)
	listH := min(float32(rows)*PanelRowHeight,
		bounds.H-2*appearance.FloatPanelInset-2*PanelPad-2*PanelSeparatorGap-1-PanelRowHeight)
	listH = max(listH, PanelRowHeight)
	height := 2*PanelPad + listH + 2*PanelSeparatorGap + 1 + PanelRowHeight
	// The surface is centred on the rail itself, not on the tooth that opened
	// it: the rail is a fixed column, so a panel that moved with the pointer
	// would sit at a different height every time for the same list.
	mid := bounds.Y + bounds.H/2
	top := min(max(mid-height/2, bounds.Y+appearance.FloatPanelInset), bounds.Y+bounds.H-appearance.FloatPanelInset-height)
	left := right - width
	p.Rect = ui.Rect{X: left, Y: top, W: width, H: height}
	p.Rows = rows
	if p.scrollOnce {
		// The active row is the one the panel opened on: put it in the list's
		// middle, clamped to a list that either fits whole or must scroll. The
		// scroller keeps a programmatic offset as given, so the clamp is here.
		mid := float32(max(frame.Active, 0))*PanelRowHeight - (listH-PanelRowHeight)/2
		last := max(float32(rows)*PanelRowHeight-listH, 0)
		p.Scroll.Y = min(max(mid, 0), last)
		p.scrollOnce = false
	}
	shade := style.RGBA(0, 0, 0, 0.12)
	if dark {
		shade = style.RGBA(0, 0, 0, 0.4)
	}
	// The surface arrives by being uncovered from the rail, with the box's
	// right edge fixed on the column: the rect grows leftwards and outwards
	// while the content keeps its final size and stays pinned to that edge, so
	// no row re-measures while it opens and nothing about the text scales.
	grow := ease
	if !p.On {
		grow = 1
	}
	scale := PanelOpenGrow + (1-PanelOpenGrow)*grow
	boxW, boxH := width*scale, height*scale
	boxLeft := right - boxW
	boxTop := top + (height-boxH)/2
	p.Box = ui.Rect{X: boxLeft, Y: boxTop, W: boxW, H: boxH}
	// One width for every measure inside the surface: the box's rect is the
	// animated one, and reading a width from it is what made the wash narrower
	// than its rows.
	inner := max(width-2*PanelPad, 0)
	p.advanceWash(frame, inner, now)

	// Paper, hairline and shadow all carry the same veil: they are one surface,
	// so they must leave together. A shadow that faded on its own curve left a
	// soft ghost behind the frame for a beat.
	// TODO(mygo 1.0): .Left(boxLeft) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(boxTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(boxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(boxH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(withVeil(appearance.Paper(dark), p.Veil)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(withVeil(appearance.PaperBorder(dark), p.Veil)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(style.Position(style.Absolute), style.Left(boxLeft), style.Top(boxTop), style.Width(boxW), style.Height(boxH), style.Radius(PanelRadius), style.Background(withVeil(appearance.Paper(dark), p.Veil)), style.BorderWidth(1), style.BorderColor(withVeil(appearance.PaperBorder(dark), p.Veil)), style.Overflow(style.Clip))
	if p.On {
		// The lift belongs to an open surface: a shadow is a wide, soft thing
		// painted outside its box, so any alpha it keeps while the box is on its
		// way out reads as a ghost that outlives the frame.
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		box = box.Shadow(0, 8, 24, -2, style.RGBA(shade.R, shade.G, shade.B, float32(shade.A)*p.Veil))
	}
	// The panel sits over the page, so it takes the press itself: a click meant
	// for a row must not place a caret in the document beneath.
	// Resolve on the press, not on the click. A click needs the press and the
	// release to land on the same element, and on the frame the surface opens
	// the box is measured while the rows are not: the press hit the box, the
	// release hits a row, and neither ever completes a click. The press itself
	// is read by position, which the box always has.
	// TODO(mygo 1.0): PressedInside() is gone: run the code in .OnPressInside(func() { … })
	down := box.PressedInside()
	if down && !p.WasDown && now.Sub(p.LastPress) > PanelPressGap {
		p.LastPress = now
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
		if px, py, ok := box.PointerPosition(); ok {
			b := box.Bounds()
			s.pressPanel(frame, panel, jump, b.X+px, b.Y+py)
		}
	}
	p.WasDown = down
	box.Children(func() {
		// The rows keep the height they will have when the surface is open and
		// are centred in the box as it grows, so the row the panel opened on is
		// the one visible first; the growing box clips the rest. The width, by
		// contrast, is laid out for real: a row truncates while it arrives
		// instead of sliding under a fixed edge.
		// TODO(mygo 1.0): .Left(boxW - width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top((boxH - height) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(p.Veil) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Position(style.Absolute), style.Left(boxW-width), style.Top((boxH-height)/2), style.Width(width), style.Height(height), style.Padding(PanelPad), style.GapY(0), style.Opacity(p.Veil)).Children(func() {
			drawPanelList(frame, panel, inner, listH, p, func(i int) {
				// Using the list must not dismiss it: the jump moves the
				// active heading, the wash travels there, and the surface
				// stays. Only the pointer leaving (or Escape) closes it.
				if jump != nil {
					jump(frame.Revision, frame.Items[i].Offset)
				}
			})
			ui.Box().Style(style.Height(PanelSeparatorGap)).Draw(func(*ui.Painter, ui.Rect) {})
			ui.Box().Style(style.Height(1), style.Background(appearance.PaperBorder(dark)))
			ui.Box().Style(style.Height(PanelSeparatorGap)).Draw(func(*ui.Painter, ui.Rect) {})
			drawPanelAction(panel, func() {
				if panel.OpenSidebar != nil {
					panel.OpenSidebar()
				}
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				ctx.Invalidate()
			})
		})
	})
	_, _, over := box.PointerPosition()
	p.Hover = over
}

// withVeil dims a colour by the surface's ink, so the frame and the content
// leave together on a close.
func withVeil(c style.Color, veil float32) style.Color {
	return c.Alpha(veil)
}

// pressPanel turns a press inside the open panel into a row jump or the action
// row. It uses the press's own position, so a hand that rested while the panel
// opened does not need a first click to teach the pointer where it is.
func (s *state) pressPanel(frame Frame, panel Panel, jump func(uint64, int), gx, gy float32) bool {
	p := &s.Panel
	if !p.On || p.Rows == 0 || !p.Rect.Contains(gx, gy) {
		return false
	}
	top := p.Rect.Y + PanelPad
	bottom := p.Rect.Y + p.Rect.H - PanelPad - (2*PanelSeparatorGap + 1 + PanelRowHeight)
	if gy >= top && gy < bottom {
		row := int((gy - top + p.Scroll.Y) / PanelRowHeight)
		if row >= 0 && row < len(p.Offsets) {
			if panel.Jump != nil {
				panel.Jump(p.Offsets[row])
			} else if jump != nil && row < len(frame.Items) {
				jump(frame.Revision, frame.Items[row].Offset)
			}
			return true
		}
	}
	if gy >= p.Rect.Y+p.Rect.H-PanelPad-PanelRowHeight {
		if !panel.SidebarOpen && panel.OpenSidebar != nil {
			panel.OpenSidebar()
		}
		return true
	}
	// The insets and the separator are the panel's too.
	return true
}

// advanceWash moves the one floating selection rectangle to the active row.
// Its target is the row's own rect in the list's content space: x and width
// change with the heading's level, so a deep row ends at that row's left edge,
// and y is the row's place in the list, so scrolling carries the rectangle
// with the text. The spring's unit is DIP on all four edges.
func (p *panelState) advanceWash(frame Frame, inner float32, now time.Time) {
	active := max(frame.Active, 0)
	if active >= len(frame.Items) {
		return
	}
	// One width for every row: a wash that narrowed with the indent read as a
	// column of unequal bars, and the eye compared the bars instead of reading
	// the list. Depth moves the text inside the wash now.
	target := ui.Rect{
		X: 0, Y: float32(active) * PanelRowHeight,
		W: inner, H: PanelRowHeight,
	}
	switch {
	case !p.WashPlaced:
		// The first open starts on the active row: an entrance from the top of
		// the list would read as a second animation nobody asked for.
		p.Wash = motion.RectSpring{Value: target, Target: target, At: now}
		p.WashPlaced = true
	case p.Wash.Target != target:
		// An idle panel asks for no frames, so anchor the clock on the move.
		p.Wash.Target, p.Wash.At = target, now
	default:
		p.Wash.Advance(now)
	}
}

// drawPanelList is the headings, top to bottom in document order, over the one
// floating rectangle that marks the active row. A row is a full row tall and
// carries no background of its own; the pointer's wash is a second, still
// rectangle under it, and the selection's is the one that travels.
func drawPanelList(frame Frame, panel Panel, width, height float32, p *panelState, selectRow func(int)) {
	ctx := ui.Current()
	theme := ctx.Theme()
	dark := theme.Dark
	titles := panel.titles()
	// The offsets are remembered as the list is drawn: a press arriving on a
	// later frame resolves against what the person is actually looking at.
	p.Offsets = p.Offsets[:0]
	for i := range frame.Items {
		p.Offsets = append(p.Offsets, frame.Items[i].Offset)
	}
	// §24k's one stated exception: this pane claims no wheel. It sits on the
	// page's right edge and draws the page's own outline, so a wheel it cannot
	// scroll is left to the page, which is what a reader expects there. Every
	// other floating surface goes through wheelscope.Claim and swallows what
	// it cannot scroll; this one deliberately does not, so a claim missing
	// here is a choice, not an omission.
	scroller := ui.ScrollView().Style(style.Height(height), style.Width(width)).TrackScroll(&p.Scroll).Scrollbars(false)
	scroller.Children(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			wash := p.Wash.Value
			// TODO(mygo 1.0): .Left(wash.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(wash.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(wash.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(wash.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Position(style.Absolute), style.Left(wash.X), style.Top(wash.Y), style.Width(wash.W), style.Height(wash.H), style.Radius(PanelRowRadius), style.Background(appearance.RowSelected(dark))).IgnoreInput(true)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if row := p.HoverRow; row >= 0 && row < len(frame.Items) && row != frame.Active {
				// TODO(mygo 1.0): .Top(float32(row) * PanelRowHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(float32(row)*PanelRowHeight), style.Width(width), style.Height(PanelRowHeight), style.Radius(PanelRowRadius), style.Background(appearance.RowHover(style.Palette.
					SurfaceHover))).IgnoreInput(true)
			}
			for i := range frame.Items {
				item := frame.Items[i]
				depth := float32(max(item.Level-1, 0)) * PanelIndentStep
				// TODO(mygo 1.0): .Padding(PanelPad + PanelTextInset + depth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.Row().Style(style.Height(PanelRowHeight), style.Padding(0, PanelPad, 0, PanelPad+PanelTextInset+depth), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(panelRowText(titles, i, item))
				row.Children(func() {
					// The wash is the whole selection signal: the type is the
					// same on every row, and only the heading's level decides
					// its ink. Nothing about the text changes when the wash
					// moves.
					ink := style.Palette.Text
					if item.Level > 2 {
						ink = style.Palette.TextMuted
					}
					ui.Text(panelRowText(titles, i, item)).Style(style.SingleLine(true), style.Ellipsis("…"), style.FontSize(PanelRowSize), style.FontWeight(style.Weight(
						PanelRowWeight)), style.TextColor(ink))
				})
				// The press is resolved once, by position, in drawPanel: a row
				// that also answered its own click made one press jump twice.
			}
		})
	})
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	_, py, over := scroller.PointerPosition()
	if over && len(frame.Items) > 0 {
		// The pointer's row is read from the scroller's own position: one frame
		// behind the hand, which is invisible, and it needs no per-row state.
		p.HoverRow = min(max(int((py+p.Scroll.Y)/PanelRowHeight), 0), len(frame.Items)-1)
	} else {
		p.HoverRow = -1
	}
}

// drawPanelAction is the panel's own verb, not the rail's: show the outline
// where the app keeps it. When the sidebar already shows it, the row says so
// and does nothing instead of pretending a second copy exists.
func drawPanelAction(panel Panel, open func()) {
	// The action sits on the same text column as the titles: the row's own
	// inset, not the panel's padding alone, or it hangs off the left edge.
	row := ui.Row().Style(style.Height(PanelRowHeight), style.Align(style.Center), style.Padding(0, PanelTextInset))
	if panel.SidebarOpen || panel.OpenSidebar == nil {
		row.Label(i18n.EditorRailOutlineShown()).Disabled(true).Children(func() {
			ui.Text(i18n.EditorRailOutlineShown()).Style(style.FontSize(PanelRowSize), style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	row.Label(i18n.EditorRailOpenSidebar()).Cursor(style.CursorPointer).Children(func() {
		ui.Text(i18n.EditorRailOpenSidebar()).Style(style.FontSize(PanelRowSize), style.TextColor(style.Palette.TextMuted))
	})
}

func (p *Panel) titles() []string {
	if p == nil || p.Titles == nil {
		return nil
	}
	return p.Titles()
}

// panelRowText is the row's title, or the heading's level when the host has no
// title for it (an empty heading, or a test without a projection).
func panelRowText(titles []string, i int, item Item) string {
	if i < len(titles) && titles[i] != "" {
		return titles[i]
	}
	return fmt.Sprintf("H%d", item.Level)
}
