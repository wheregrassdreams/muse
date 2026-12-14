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
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// Panel is what only the host can supply: every heading's display title, and
// the action row's state and verb. Titles are a function because projecting
// the whole document's heading text is only worth it while the panel is on
// screen; the host may cache them by revision.
type Panel struct {
	Titles      func() []string
	SidebarOpen bool
	OpenSidebar func()
	// Theme and Text override the rail's colors and labels; zero keeps the
	// historical defaults.
	Theme provider.Theme
	Text  provider.Text
	// Jump takes the heading's source offset, not an index into a revision:
	// the panel remembers the offsets it last drew and hands one back, so a
	// press cannot be lost to a stale revision or an unmeasured first frame.
	Jump func(offset int)
}

// panelState belongs to one rail. It holds the hover surface's clock: how long
// the pointer has rested (dwell), how long it has been away (grace), and the
// animated values that carry its box, its ink and the one floating rectangle
// that marks the active row.
//
// The values are made once, from the rail's window-owned setup timer, and kept
// here so every later build heads the same ones: mygo's Animated is made once
// per value, not once per frame, and a value made inside a build would stop
// with it. A target that is written moves the value on the window's frame
// clock; the panel's styles read them, so the surface moves without a rebuild.
// scrollState is the list's offset, made on first use: a ui.ScrollState
// holds signals in v1, so its zero value has nowhere to keep one.
func (p *panelState) scrollState() *ui.ScrollState {
	if p.Scroll == nil {
		p.Scroll = ui.NewScrollState()
	}
	return p.Scroll
}

type panelState struct {
	On bool
	// Open is the box's travel in DIP, panelTravel when open and 0 closed, on
	// the house spring. Veil is the surface's ink: it opens from the visible
	// floor to 1 and closes on its own track, so the last thing seen is the
	// surface dimming.
	Open *ui.Animated
	Veil *ui.Animated
	// HoverSince is when the pointer started resting on the rail, and
	// LeftSince when it left an open surface: the dwell and grace deadlines
	// are still real time, armed with Context.After (see armPanelWait).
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
	Scroll     *ui.ScrollState
	Rows       int
	Hover      bool
	HoverRow   int
	scrollOnce bool
	// WashX, WashY, WashW and WashH are the active row's mark in the list's
	// content space, on the house spring, so it scrolls with the rows.
	// WashPlaced keeps the first open from sliding in from the top of the list.
	WashX, WashY, WashW, WashH *ui.Animated
	WashPlaced                 bool
	// waitGen invalidates the dwell or grace timer a build armed: a later
	// run (or a change of surface) arms a new one, and the old one wakes
	// nothing.
	waitGen uint64
	// The signals the rail follows: onSig tells the surface is open (or
	// leaving), hoverSig whether the pointer rests on the panel, visible what
	// the Show draws, and rowSig the row under the pointer. They are made with
	// the rail's signals, without a window.
	onSig, hoverSig, visible *ui.Signal[bool]
	rowSig                   *ui.Signal[int]
}

// ensureSignals makes the panel's signals, once.
func (p *panelState) ensureSignals() {
	if p.onSig == nil {
		p.onSig = ui.NewSignal(false)
	}
	if p.hoverSig == nil {
		p.hoverSig = ui.NewSignal(false)
	}
	if p.visible == nil {
		p.visible = ui.NewSignal(false)
	}
	if p.rowSig == nil {
		p.rowSig = ui.NewSignal(-1)
	}
}

// hoverSigValue is whether the pointer rests on the panel, for the rail's
// panel clock.
func (p *panelState) hoverSigValue() bool {
	if p.hoverSig == nil {
		return false
	}
	return p.hoverSig.Get()
}

// setVisible tells the Show whether the surface is drawn this run.
func (p *panelState) setVisible(draw bool) {
	if p.visible != nil {
		p.visible.Set(draw)
	}
}

// reset forgets what the surface drew, so the next open seeds itself from the
// active row again.
func (p *panelState) reset() {
	p.On, p.Hover, p.Rect, p.HoverRow = false, false, ui.Rect{}, -1
	p.LeftSince, p.HoverSince = time.Time{}, time.Time{}
	p.Scroll, p.scrollOnce, p.Rows, p.WashPlaced = nil, false, 0, false
	if p.onSig != nil && p.onSig.Peek() {
		p.onSig.Set(false)
	}
	if p.hoverSig != nil && p.hoverSig.Peek() {
		p.hoverSig.Set(false)
	}
	if p.rowSig != nil && p.rowSig.Peek() != -1 {
		p.rowSig.Set(-1)
	}
	if p.WashX != nil {
		p.WashX.Jump(0)
		p.WashY.Jump(0)
		p.WashW.Jump(0)
		p.WashH.Jump(0)
	}
}

// panelTravel is the box spring's unit: the surface's own width in DIP. A
// spring on a 0..1 axis would settle the moment it was within the house's
// precision of its target, which is a fraction of a percent of the whole
// animation; travelling the real distance keeps "landed" a fraction of a DIP.
const panelTravel = PanelWidth

// ensureMotion makes the panel's animated values. It runs from the rail's
// setup timer, which has the window current and outlives the build that asked
// for it.
func (p *panelState) ensureMotion() {
	if p.Open != nil {
		return
	}
	p.Open = ui.NewAnimated(0, motion.HouseSpring)
	p.Veil = ui.NewAnimated(0, motion.FadeIn)
	p.WashX = ui.NewAnimated(0, motion.HouseSpring)
	p.WashY = ui.NewAnimated(0, motion.HouseSpring)
	p.WashW = ui.NewAnimated(0, motion.HouseSpring)
	p.WashH = ui.NewAnimated(0, motion.HouseSpring)
}

// ease is how far open the box is, 0 at the rail and 1 at its full size.
func (p *panelState) ease() float32 {
	if p.Open == nil {
		return 0
	}
	return max(0, min(1, p.Open.Peek()/panelTravel))
}

// openPeek is the box's travel with the zero state reading closed.
func openPeek(p *panelState) float32 {
	if p.Open == nil {
		return 0
	}
	return p.Open.Peek()
}

// wash is the active row's mark as it is drawn now.
func (p *panelState) wash() ui.Rect {
	if p.WashX == nil {
		return ui.Rect{}
	}
	return ui.Rect{X: p.WashX.Peek(), Y: p.WashY.Peek(), W: p.WashW.Peek(), H: p.WashH.Peek()}
}

// veil is the surface's ink as it is drawn now.
func (p *panelState) veil() float32 {
	if p.Veil == nil {
		return 0
	}
	return p.Veil.Peek()
}

// drawable reports whether the panel owes a drawing: it is open, or the box or
// the ink is still carrying it out of or back into the rail. It reads the open
// signal and both rests, so whatever reads it follows the surface's clock: the
// drawing that removes the panel comes when the last animated value lands, not
// from a polled clock.
func (p *panelState) drawable() bool {
	if p.onSig == nil || p.onSig.Get() {
		return p.Open != nil
	}
	if p.Open == nil {
		return false
	}
	return !p.Open.Settled() || !p.Veil.Settled()
}

// growAt is how far the surface has arrived at open value open: 0 at the seed
// box, 1 at the full box. A closing surface keeps its full box while its ink
// goes.
func (p *panelState) growAt(open float32) float32 {
	if !p.On {
		return 1
	}
	return max(0, min(1, open/panelTravel))
}

// boxAt is the surface's drawn box at open value open, with its right edge
// fixed on the rail column: it grows leftwards and outwards from the seed.
func (p *panelState) boxAt(open float32) ui.Rect {
	if p.Rect.W <= 0 || p.Rect.H <= 0 {
		return ui.Rect{}
	}
	scale := PanelOpenGrow + (1-PanelOpenGrow)*p.growAt(open)
	w, h := p.Rect.W*scale, p.Rect.H*scale
	return ui.Rect{X: p.Rect.X + p.Rect.W - w, Y: p.Rect.Y + (p.Rect.H-h)/2, W: w, H: h}
}

// advance runs the surface's clock. A rest on the rail is a dwell before it
// opens, so crossing the trail on the way to the scrollbar never flashes the
// list; leaving it is a grace before it closes, so a hand moving between the
// rail and the panel does not dismiss it. Both are real time, not frame counts,
// and a timer armed here builds the rail again when the deadline passes.
func (s *state) advancePanel(frame Frame, panel Panel, now time.Time) {
	p := &s.Panel
	surface := s.Hover >= 0 || p.hoverSigValue()
	if surface {
		p.LeftSince = time.Time{}
		// The dwell only starts for a panel that can open; without a list
		// source the rail is just the rail.
		if !p.On && p.HoverSince.IsZero() && panel.Titles != nil {
			p.HoverSince = now
		}
		if !p.On && !p.HoverSince.IsZero() && now.Sub(p.HoverSince) >= PanelDwell && panel.Titles != nil {
			if p.Open == nil {
				// The window-owned values are not ready yet; the timer that
				// makes them builds the rail again.
				s.requestMotion()
				return
			}
			p.On = true
			p.Anchor = s.openAnchor(frame)
			p.scrollOnce = true
			// The dwell is spent: a later close must not find it already
			// elapsed and reopen the surface on the next frame.
			p.HoverSince = time.Time{}
			// The surface is already visible when it opens, at the seed box's
			// floor; it never starts from nothing.
			if p.Veil.Peek() < PanelVeilFloor {
				p.Veil.Jump(PanelVeilFloor)
			}
			p.Veil.Animate(1, motion.FadeIn)
			// Announced last: the Show builds with the floor and the open
			// target already in hand.
			p.onSig.Set(true)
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
				p.Veil.Animate(0, motion.Fast)
				p.onSig.Set(false)
			}
		}
	}
	if p.Open != nil {
		target := float32(0)
		if p.On {
			target = panelTravel
		}
		p.Open.Set(target)
	}
	s.armPanelWait(now)
}

// armPanelWait arms one timer for the next dwell or grace deadline. The rail
// asks for no frames while it waits: the deadline is a clock, not a spring, and
// the timer wakes the rail exactly once to act on it. Every build cancels the
// timer it replaces, and a surface change arms a fresh deadline from the
// timestamps.
func (s *state) armPanelWait(now time.Time) {
	p := &s.Panel
	var wait time.Duration
	switch {
	case p.On && !p.LeftSince.IsZero():
		wait = PanelGrace - now.Sub(p.LeftSince)
	case !p.On && !p.HoverSince.IsZero():
		wait = PanelDwell - now.Sub(p.HoverSince)
	}
	p.waitGen++
	gen := p.waitGen
	if wait <= 0 {
		return
	}
	ctx := ui.Current()
	if ctx == nil {
		return
	}
	ctx.After(wait+time.Millisecond, func() {
		if gen != p.waitGen {
			return
		}
		s.wake()
	})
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

// drawPanel paints the open list. Its right edge is the rail column's right
// edge, the card's own anchor: the surface grows out of the trail, leftwards,
// and vertically from the tooth that opened it. The box and the ink are
// animated values read by the styles below, so the surface moves without the
// rail building again.
func (s *state) drawPanel(bounds ui.Rect, frame Frame, panel Panel, jump func(uint64, int)) {
	ctx := ui.Current()
	p := &s.Panel
	dark := ctx.Theme().Dark
	right := s.Rect.X + s.Rect.W
	width := min(PanelWidth, bounds.W-2*Inset-8)
	if width <= 0 {
		return
	}
	rows := len(frame.Items)
	listH := min(float32(rows)*PanelRowHeight,
		bounds.H-2*panel.Theme.FloatPanelInset()-2*PanelPad-2*PanelSeparatorGap-1-PanelRowHeight)
	listH = max(listH, PanelRowHeight)
	height := 2*PanelPad + listH + 2*PanelSeparatorGap + 1 + PanelRowHeight
	// The surface is centred on the rail itself, not on the tooth that opened
	// it: the rail is a fixed column, so a panel that moved with the pointer
	// would sit at a different height every time for the same list.
	mid := bounds.Y + bounds.H/2
	top := min(max(mid-height/2, bounds.Y+panel.Theme.FloatPanelInset()), bounds.Y+bounds.H-panel.Theme.FloatPanelInset()-height)
	left := right - width
	p.Rect = ui.Rect{X: left, Y: top, W: width, H: height}
	p.Rows = rows
	if p.scrollOnce {
		// The active row is the one the panel opened on: put it in the list's
		// middle, clamped to a list that either fits whole or must scroll. The
		// scroller keeps a programmatic offset as given, so the clamp is here.
		mid := float32(max(frame.Active, 0))*PanelRowHeight - (listH-PanelRowHeight)/2
		last := max(float32(rows)*PanelRowHeight-listH, 0)
		p.scrollState().ScrollTo(0, min(max(mid, 0), last))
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
	//
	// Every one of these reads an animated value: the styles follow the box and
	// the ink on each frame the window moves them, so the surface is not
	// rebuilt to animate.
	box := func() ui.Rect { return p.boxAt(p.Open.Get()) }
	boxStyle := []style.Attr{
		style.Position(style.Absolute),
		style.Left(func() style.Length { return style.Px(box().X) }),
		style.Top(func() style.Length { return style.Px(box().Y) }),
		style.Width(func() style.Length { return style.Px(box().W) }),
		style.Height(func() style.Length { return style.Px(box().H) }),
		style.Radius(panel.Theme.CardRadiusValue()),
		style.Background(func() style.Color { return withVeil(panel.Theme.Paper(dark), p.Veil.Get()) }),
		style.BorderWidth(1),
		style.BorderColor(func() style.Color { return withVeil(panel.Theme.PaperBorder(dark), p.Veil.Get()) }),
		style.Overflow(style.Clip),
	}
	if p.On {
		// The lift belongs to an open surface: a shadow is a wide, soft thing
		// painted outside its box, so any alpha it keeps while the box is on its
		// way out reads as a ghost that outlives the frame.
		boxStyle = append(boxStyle, style.Shadow(func() style.BoxShadow {
			return style.BoxShadow{
				X: 0, Y: 8, Blur: 24, Spread: -2,
				Color: style.RGBA(shade.R, shade.G, shade.B, float32(shade.A)*p.Veil.Get()),
			}
		}))
	}
	// The panel sits over the page, so it takes the press itself: a click meant
	// for a row must not place a caret in the document beneath.
	// Resolve on the press, not on the click. A click needs the press and the
	// release to land on the same element, and on the frame the surface opens
	// the box is measured while the rows are not: the press hit the box, the
	// release hits a row, and neither ever completes a click. The press's own
	// window position is what the row is read from.
	boxEl := ui.Box().Style(boxStyle...).OnPointer(func(ev ui.PointerEvent) {
		// The press is timed when it arrives, not when the surface was built:
		// the panel stays up across many frames now, so a captured build time
		// would make every second press look like the first one's echo.
		press := ui.Current().Now()
		if ev.Kind != ui.PointerPress || ev.Button != 0 || press.Sub(p.LastPress) <= PanelPressGap {
			return
		}
		p.LastPress = press
		s.pressPanel(frame, panel, jump, ev.Window.X, ev.Window.Y)
	}).OnHover(func(in bool) {
		if p.Hover == in {
			return
		}
		p.Hover = in
		p.hoverSig.Set(in)
	})
	boxEl.Children(func() {
		// The rows keep the height they will have when the surface is open and
		// are centred in the box as it grows, so the row the panel opened on is
		// the one visible first; the growing box clips the rest. The width, by
		// contrast, is laid out for real: a row truncates while it arrives
		// instead of sliding under a fixed edge.
		//
		// One width for every measure inside the surface: the box's rect is the
		// animated one, and reading a width from it is what made the wash
		// narrower than its rows.
		inner := max(width-2*PanelPad, 0)
		p.advanceWash(frame, inner)
		ui.Column().Style(
			style.Position(style.Absolute),
			style.Left(func() style.Length { return style.Px(box().W - width) }),
			style.Top(func() style.Length { return style.Px((box().H - height) / 2) }),
			style.Width(width), style.Height(height), style.Padding(PanelPad), style.GapY(0),
			style.Opacity(func() float32 { return p.Veil.Get() }),
		).Children(func() {
			drawPanelList(frame, panel, inner, listH, p, func(i int) {
				// Using the list must not dismiss it: the jump moves the
				// active heading, the wash travels there, and the surface
				// stays. Only the pointer leaving (or Escape) closes it.
				if jump != nil {
					jump(frame.Revision, frame.Items[i].Offset)
				}
			})
			ui.Box().Style(style.Height(PanelSeparatorGap)).Draw(func(*ui.Painter, ui.Rect) {})
			ui.Box().Style(style.Height(1), style.Background(panel.Theme.PaperBorder(dark)))
			ui.Box().Style(style.Height(PanelSeparatorGap)).Draw(func(*ui.Painter, ui.Rect) {})
			drawPanelAction(panel, func() {
				if panel.OpenSidebar != nil {
					panel.OpenSidebar()
				}
			})
		})
	})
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
	if !p.On || p.Rows == 0 || !p.Rect.Contains(ui.Point{X: gx, Y: gy}) {
		return false
	}
	top := p.Rect.Y + PanelPad
	bottom := p.Rect.Y + p.Rect.H - PanelPad - (2*PanelSeparatorGap + 1 + PanelRowHeight)
	if gy >= top && gy < bottom {
		row := int((gy - top + p.scrollState().Y()) / PanelRowHeight)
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
// Its target is the row's own rect in the list's content space, and y is the
// row's place in the list, so scrolling carries the rectangle with the text.
// The animated values' unit is DIP on all four edges.
func (p *panelState) advanceWash(frame Frame, inner float32) {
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
	if !p.WashPlaced {
		// The first open starts on the active row: an entrance from the top of
		// the list would read as a second animation nobody asked for.
		p.WashX.Jump(target.X)
		p.WashY.Jump(target.Y)
		p.WashW.Jump(target.W)
		p.WashH.Jump(target.H)
		p.WashPlaced = true
		return
	}
	p.WashX.Set(target.X)
	p.WashY.Set(target.Y)
	p.WashW.Set(target.W)
	p.WashH.Set(target.H)
}

// drawPanelList is the headings, top to bottom in document order, over the one
// floating rectangle that marks the active row. A row is a full row tall and
// carries no background of its own; the pointer's wash is a second, still
// rectangle under it, and the selection's is the one that travels.
func drawPanelList(frame Frame, panel Panel, width, height float32, p *panelState, selectRow func(int)) {
	ctx := ui.Current()
	dark := ctx.Theme().Dark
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
	scroller := ui.ScrollView().Style(style.Height(height), style.Width(width)).TrackScroll(p.scrollState()).Scrollbars(false)
	scroller.Children(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			// The wash is four animated edges read by its style, so the mark
			// travels to the active row without the list building again.
			ui.Box().Style(
				style.Position(style.Absolute),
				style.Left(func() style.Length { return style.Px(p.WashX.Get()) }),
				style.Top(func() style.Length { return style.Px(p.WashY.Get()) }),
				style.Width(func() style.Length { return style.Px(p.WashW.Get()) }),
				style.Height(func() style.Length { return style.Px(p.WashH.Get()) }),
				style.Radius(PanelRowRadius), style.Background(panel.Theme.RowSelected(dark))).IgnoreInput(true)
			// The pointer's row is a signal: the box is built while a row is
			// under the pointer and follows it as the pointer crosses rows,
			// without building the list again.
			ui.Show(func() bool {
				row := p.rowSig.Get()
				return row >= 0 && row < len(frame.Items) && row != frame.Active
			}, func() {
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(func() style.Length {
					return style.Px(float32(p.rowSig.Get()) * PanelRowHeight)
				}), style.Width(width), style.Height(PanelRowHeight), style.Radius(PanelRowRadius), style.Background(panel.Theme.RowHover(style.Palette.SurfaceHover))).IgnoreInput(true)
			})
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
	// The pointer's row is read from the scroller's own position: one frame
	// behind the hand, which is invisible, and it needs no per-row state.
	scroller = scroller.OnPointerMove(func(x, py float32) {
		row := -1
		if len(frame.Items) > 0 {
			row = min(max(int((py+p.scrollState().Y())/PanelRowHeight), 0), len(frame.Items)-1)
		}
		if row == p.HoverRow {
			return
		}
		p.HoverRow = row
		p.rowSig.Set(row)
	}).OnHover(func(in bool) {
		if !in && p.HoverRow != -1 {
			p.HoverRow = -1
			p.rowSig.Set(-1)
		}
	})
}

// drawPanelAction is the panel's own verb, not the rail's: show the outline
// where the app keeps it. When the sidebar already shows it, the row says so
// and does nothing instead of pretending a second copy exists.
func drawPanelAction(panel Panel, open func()) {
	// The action sits on the same text column as the titles: the row's own
	// inset, not the panel's padding alone, or it hangs off the left edge.
	row := ui.Row().Style(style.Height(PanelRowHeight), style.Align(style.Center), style.Padding(0, PanelTextInset))
	if panel.SidebarOpen || panel.OpenSidebar == nil {
		row.Label(panel.Text.EditorRailOutlineShown()).Disabled(true).Children(func() {
			ui.Text(panel.Text.EditorRailOutlineShown()).Style(style.FontSize(PanelRowSize), style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	row = row.Style(style.Cursor(style.CursorPointer))
	row.Label(panel.Text.EditorRailOpenSidebar()).Children(func() {
		ui.Text(panel.Text.EditorRailOpenSidebar()).Style(style.FontSize(PanelRowSize), style.TextColor(style.Palette.TextMuted))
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
