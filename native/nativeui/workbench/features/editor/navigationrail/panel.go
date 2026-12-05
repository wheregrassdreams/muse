package navigationrail

// The rail's hover surface grows from the single-heading card into the
// document's whole heading list. A rest opens it, the panel's right edge is
// the rail's own right edge, and the list highlights the same heading the
// active tooth marks: one value, read from Frame.Active, never a second guess.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/motion"
	appearance "muse/theme"
)

// Panel is what only the host can supply: every heading's display title, and
// the action row's state and verb. Titles are a function because projecting
// the whole document's heading text is only worth it while the panel is on
// screen; the host may cache them by revision.
type Panel struct {
	Titles      func() []string
	SidebarOpen bool
	OpenSidebar func()
}

// panelState belongs to one rail. It holds the hover surface's clock: how long
// the pointer has rested (dwell), how long it has been away (grace), and the
// spring that carries the surface between closed and open.
type panelState struct {
	On         bool
	Open       motion.Spring
	HoverSince time.Time
	LeftSince  time.Time
	Anchor     float32
	Rect       ui.Rect
	Scroll     ui.ScrollState
	Hover      bool
	scrollOnce bool
}

// panelTravel is the spring's unit: the surface's own width in DIP. A spring
// on a 0..1 axis would settle the moment it was within the house's 0.05 DIP of
// its target, which is five percent of the whole animation; travelling the
// real distance keeps "landed" a fifth of a pixel.
const panelTravel = PanelWidth

func (p *panelState) ease() float32 { return max(0, min(1, p.Open.Value/panelTravel)) }

// draws reports whether the panel owes a frame: it is open, or the spring is
// still carrying it out of or back into the rail.
func (p *panelState) draws() bool { return p.On || p.Open.Value > 0.001 }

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
		// source the rail is just the rail, and its card keeps the clock.
		if !p.On && p.HoverSince.IsZero() && panel.Titles != nil {
			p.HoverSince = now
		}
		if !p.On && !p.HoverSince.IsZero() && now.Sub(p.HoverSince) >= PanelDwell && panel.Titles != nil {
			p.On = true
			p.Anchor = s.openAnchor(frame)
			p.scrollOnce = true
		}
	} else {
		p.HoverSince = time.Time{}
		if p.On {
			if p.LeftSince.IsZero() {
				p.LeftSince = now
			} else if now.Sub(p.LeftSince) >= PanelGrace {
				p.On = false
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
	case retarget:
		// A surface that has been resting asks for no frames, so its spring's
		// clock is as old as the rest. Anchoring it on the retarget is what
		// makes the close start on this frame instead of integrating the whole
		// idle gap at once, which would cut the motion short.
		p.Open.At = now
	default:
		p.Open.Advance(now)
	}
	if !p.On && p.Open.Value < panelTravel*0.01 {
		p.Open.Value, p.Open.Velocity = 0, 0
		p.Hover, p.Rect, p.Scroll, p.scrollOnce = false, ui.Rect{}, ui.ScrollState{}, false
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

// panelWait is how long until the surface's next frame: the dwell or grace
// deadline, or the spring's cadence while it is moving.
func (s *state) panelWait(now time.Time) time.Duration {
	p := &s.Panel
	if !p.Open.Landed() {
		return tickFrame
	}
	switch {
	case p.On && !p.LeftSince.IsZero():
		return max(PanelGrace-now.Sub(p.LeftSince), 0) + time.Millisecond
	case !p.On && !p.HoverSince.IsZero():
		return max(PanelDwell-now.Sub(p.HoverSince), 0) + time.Millisecond
	}
	return 0
}

// drawPanel paints the open list. Its right edge is the rail column's right
// edge, the card's own anchor: the surface grows out of the trail, leftwards,
// and vertically from the tooth that opened it, and the content fades in
// behind the growth rather than switching on at the end.
func (s *state) drawPanel(ctx *ui.Context, bounds ui.Rect, frame Frame, panel Panel, jump func(uint64, int)) {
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
		bounds.H-2*panelMargin-2*PanelPadY-2*PanelSeparatorGap-1-PanelRowHeight)
	listH = max(listH, PanelRowHeight)
	height := 2*PanelPadY + listH + 2*PanelSeparatorGap + 1 + PanelRowHeight
	top := min(max(p.Anchor-height/2, bounds.Y+panelMargin), bounds.Y+bounds.H-panelMargin-height)
	left := right - width
	p.Rect = ui.Rect{X: left, Y: top, W: width, H: height}
	if p.scrollOnce {
		// The active row is the one the panel opened on: put it in the list's
		// middle, clamped to a list that either fits whole or must scroll. The
		// scroller keeps a programmatic offset as given, so the clamp is here.
		mid := float32(max(frame.Active, 0))*PanelRowHeight - (listH-PanelRowHeight)/2
		last := max(float32(rows)*PanelRowHeight-listH, 0)
		p.Scroll.Y = min(max(mid, 0), last)
		p.scrollOnce = false
	}
	shade := ui.RGBA(0, 0, 0, 0.12)
	if dark {
		shade = ui.RGBA(0, 0, 0, 0.4)
	}
	// Width and height travel on the same spring: the box keeps its centre on
	// the tooth that opened it, grows leftwards out of the rail, and is clipped
	// to itself while it is smaller than its content.
	w, h := width*ease, height*ease
	boxTop := top + (height-h)/2
	box := ui.Box(ctx).Absolute().Left(right-w).Top(boxTop).Width(w).Height(h).
		Radius(PanelRadius).Background(appearance.Paper(dark)).
		Border(1, appearance.PaperBorder(dark)).
		Shadow(0, 8, 24, -2, shade).Clip()
	box.Children(func() {
		// The rows keep the height they will have when the surface is open and
		// are centred in the box as it grows, so the row the panel opened on is
		// the one visible first; the growing box clips the rest. The width, by
		// contrast, is laid out for real: a row truncates while it arrives
		// instead of sliding under a fixed edge.
		ui.Column(ctx).Absolute().Left(0).Top((h-height)/2).Width(w).Height(height).
			Padding(PanelPadY, PanelPadX).GapY(0).Opacity(min(1, ease*1.25)).Children(func() {
			drawPanelList(ctx, frame, panel, listH, &p.Scroll, func(i int) {
				if jump != nil {
					jump(frame.Revision, frame.Items[i].Offset)
				}
				p.On, p.LeftSince, p.scrollOnce = false, ctx.Now(), false
				ctx.Invalidate()
			})
			ui.Box(ctx).Height(PanelSeparatorGap).Draw(func(*ui.Painter, ui.Rect) {})
			ui.Box(ctx).Height(1).Background(appearance.PaperBorder(dark))
			ui.Box(ctx).Height(PanelSeparatorGap).Draw(func(*ui.Painter, ui.Rect) {})
			drawPanelAction(ctx, panel, func() {
				if panel.OpenSidebar != nil {
					panel.OpenSidebar()
				}
				p.On, p.LeftSince, p.scrollOnce = false, ctx.Now(), false
				ctx.Invalidate()
			})
		})
	})
	_, _, over := box.PointerPosition()
	p.Hover = over
}

// drawPanelList is the headings, top to bottom in document order. A row is a
// full row tall, indented by level, and it highlights the frame's active
// heading with the app's one selection token: the same index the active tooth
// reads, not a hover index.
func drawPanelList(ctx *ui.Context, frame Frame, panel Panel, height float32, scroll *ui.ScrollState, selectRow func(int)) {
	theme := ctx.Theme()
	dark := theme.Dark
	titles := panel.titles()
	ui.List(ctx, nil, len(frame.Items), func(i int) {
		item := frame.Items[i]
		depth := float32(max(item.Level-1, 0))
		row := ui.Row(ctx).Height(PanelRowHeight).
			Padding(0, PanelPadX, 0, PanelPadX+depth*PanelIndentStep).
			AlignItems(ui.Center).Label(panelRowText(titles, i, item)).Cursor(ui.CursorPointer)
		// One wash, and it is the frame's active heading: a hover tint on top
		// of the selection would be a second "this one" the rail does not have.
		if i == frame.Active {
			row = row.Background(appearance.RowSelected(dark)).Radius(PanelRowRadius)
		}
		row.Children(func() {
			label := ui.Text(ctx, panelRowText(titles, i, item)).SingleLine().Ellipsis("…")
			// Every title carries weight here: the panel is a map of the page's
			// own headings, and a map drawn in book weight reads as an index of
			// footnotes. Depth is said by indent and ink, and the active row is
			// one step heavier than the rest.
			// The weight is a semantic, not a state: every row is a heading
			// and says so with the same 500. The active row is told apart by
			// its wash alone, so nothing about the text moves when the
			// selection travels.
			label.FontSize(PanelRowSize).FontWeight(500).TextColor(theme.Text)
			if item.Level > 2 {
				label = label.TextColor(theme.TextMuted)
			}
		})
		row.OnClick(func() { selectRow(i) })
	}).Height(height).TrackScroll(scroll).Scrollbars(false)
}

// drawPanelAction is the panel's own verb, not the rail's: show the outline
// where the app keeps it. When the sidebar already shows it, the row says so
// and does nothing instead of pretending a second copy exists.
func drawPanelAction(ctx *ui.Context, panel Panel, open func()) {
	theme := ctx.Theme()
	row := ui.Row(ctx).Height(PanelRowHeight).Padding(0, PanelPadX, 0, PanelPadX).AlignItems(ui.Center)
	if panel.SidebarOpen || panel.OpenSidebar == nil {
		row.Label(locales.EditorRailOutlineShown()).Disabled(true).Children(func() {
			ui.Text(ctx, locales.EditorRailOutlineShown()).FontSize(PanelRowSize).TextColor(theme.TextMuted)
		})
		return
	}
	row.Label(locales.EditorRailOpenSidebar()).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(ctx, locales.EditorRailOpenSidebar()).FontSize(PanelRowSize).TextColor(theme.TextMuted)
	})
	row.OnClick(open)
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
