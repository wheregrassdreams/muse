package workbench

// The window's title band is one retained host (ChromeHost in
// docs/mygo-v1-ui-architecture.md 20.6). This file is the workbench's half of
// the hand-off: the readers a bare layout can resolve for itself, the one
// place the app's declared band widths live, the two toggle slots, and the
// seat the host draws in. Geometry is never recomposed here: every rect comes
// from layout.Compute through chrome.Host, so the band, the toggles and the
// strip cannot disagree with layout.Output.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	chromehost "github.com/wheregrassdreams/tarn/internal/shell/chrome"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// chromeTrailingAir is the window's own breathing room after the inspector
// toggle's box: the strip's trailing inset on a frame with no caption buttons.
func chromeTrailingAir() float32 { return appearance.StripTrailingInset(0) }

// chromeToggleInset is the gap between the panel's trailing edge and the
// toggle's box. The glyph, not the box, ends on the sidebar rows' content
// column, so the box's own pad and the seam's step are taken out of the
// column. It is the one inset both the slot and the host read: the old pair of
// helpers (one per drawing path) is gone.
func chromeToggleInset() float32 {
	return sidebarRowContentInset() - panelToggleEdgeStep - panelTogglePad
}

// ChromeToggleInset is chromeToggleInset for the app that composes the host.
func ChromeToggleInset() float32 { return chromeToggleInset() }

// ChromeLeadingAppWidth is the room the folded panel's leading slot keeps: the
// toggle's box and one inset on each side of it. The slot right-aligns inside
// whichever leading zone layout gave it, so this is the folded zone's width
// and the open one comes from the panel edge.
func ChromeLeadingAppWidth() float32 { return panelToggleSize + 2*chromeToggleInset() }

// ChromeTrailingAppWidth is the room the title-band inspector toggle keeps.
// The header placement draws no band control, so it reserves none.
func ChromeTrailingAppWidth(placement InspectorTogglePlacement) float32 {
	if placement != InspectorToggleTitleBand {
		return 0
	}
	return panelToggleSize + chromeTrailingAir()
}

// ChromeSidebarWidth is one sidebar's animated width as the band reads it. It
// resolves the host's reader on every read, so a host composed before the
// window's first frame (when the sidebar holds no animated value yet) still
// follows the reveal instead of pinning the width it was born with.
func ChromeSidebarWidth(h *sidebarhost.Host, side sidebarhost.Side) ui.Reader[float32] {
	return chromeSidebarWidth{h: h, side: side}
}

type chromeSidebarWidth struct {
	h    *sidebarhost.Host
	side sidebarhost.Side
}

func (r chromeSidebarWidth) Get() float32 {
	if r.h == nil {
		return 0
	}
	return r.h.Width(r.side).Get()
}

func (r chromeSidebarWidth) Peek() float32 {
	if r.h == nil {
		return 0
	}
	return r.h.Width(r.side).Peek()
}

// ChromePanelOpen reports whether the band's leading zone is the panel's this
// frame. It follows the reveal, not the target: a reveal in flight means the
// edge is somewhere between the two homes and the band must treat it as the
// panel's, whichever way it is travelling. At rest it is the host's open flag.
func ChromePanelOpen(h *sidebarhost.Host) ui.Reader[bool] {
	return chromePanelOpen{h: h}
}

type chromePanelOpen struct{ h *sidebarhost.Host }

func (r chromePanelOpen) Get() bool {
	if r.h == nil {
		return false
	}
	return r.h.State(sidebarhost.Leading).Open || r.h.Width(sidebarhost.Leading).Get() > 0
}

func (r chromePanelOpen) Peek() bool {
	if r.h == nil {
		return false
	}
	return r.h.State(sidebarhost.Leading).Open || r.h.Width(sidebarhost.Leading).Peek() > 0
}

// ChromeInspectorOpen reports whether the trailing sidebar (the properties
// inspector) is the window's right column this frame. Like the panel's flag it
// follows the reveal, so a sheet in flight keeps its band reserve until it has
// landed. The host is the one owner: the feature's open state reaches the
// shell through the host, not a second reader.
func ChromeInspectorOpen(h *sidebarhost.Host) ui.Reader[bool] {
	return chromeInspectorOpen{h: h}
}

type chromeInspectorOpen struct{ h *sidebarhost.Host }

func (r chromeInspectorOpen) Get() bool {
	if r.h == nil {
		return false
	}
	return r.h.State(sidebarhost.Trailing).Open || r.h.Width(sidebarhost.Trailing).Get() > 0
}

func (r chromeInspectorOpen) Peek() bool {
	if r.h == nil {
		return false
	}
	return r.h.State(sidebarhost.Trailing).Open || r.h.Width(sidebarhost.Trailing).Peek() > 0
}

// ChromePanelReveal is the panel edge the band is laid out from. While the
// panel moves, the reveal is used; it is held at the native controls' clear
// zone so a narrow reveal cannot leave the leading zone empty (which would
// drop the toggle for the last frames of a fold and the first of an open).
// window and bar are the host's own readers: the clear zone is layout's, not
// a number recomposed here.
func ChromePanelReveal(h *sidebarhost.Host, window ui.Reader[ui.Size], bar ui.Reader[ui.TitleBar]) ui.Reader[float32] {
	return chromePanelReveal{h: h, window: window, bar: bar}
}

type chromePanelReveal struct {
	h      *sidebarhost.Host
	window ui.Reader[ui.Size]
	bar    ui.Reader[ui.TitleBar]
}

func (r chromePanelReveal) Get() float32 {
	if r.h == nil {
		return 0
	}
	return r.edge(r.h.Width(sidebarhost.Leading).Get())
}

func (r chromePanelReveal) Peek() float32 {
	if r.h == nil {
		return 0
	}
	return r.edge(r.h.Width(sidebarhost.Leading).Peek())
}

func (r chromePanelReveal) edge(reveal float32) float32 {
	if reveal <= 0 {
		return 0
	}
	var leading float32
	if r.window != nil && r.bar != nil {
		leading = layout.SystemLeading(r.bar.Get(), r.window.Get().Width)
	}
	return max(reveal, leading+1)
}

// ChromeWindow and ChromeBar are the window's size and title bar as the band
// reads them, exported for the app that composes the host. A host is made
// before the window's first frame, so the window's readers are resolved on the
// first band run and kept: a later read outside a view (a test asking for
// Geometry) still answers, and every read inside one follows the same signals.
func ChromeWindow() ui.Reader[ui.Size]  { return &chromeWindow{} }
func ChromeBar() ui.Reader[ui.TitleBar] { return &chromeBar{} }

type chromeWindow struct{ size ui.Reader[ui.Size] }

func (r *chromeWindow) reader() ui.Reader[ui.Size] {
	if r.size == nil {
		if c := ui.Current(); c != nil {
			r.size = c.Size()
		}
	}
	return r.size
}

func (r *chromeWindow) Get() ui.Size {
	if reader := r.reader(); reader != nil {
		return reader.Get()
	}
	return ui.Size{}
}

func (r *chromeWindow) Peek() ui.Size {
	if reader := r.reader(); reader != nil {
		return reader.Peek()
	}
	return ui.Size{}
}

type chromeBar struct{ bar ui.Reader[ui.TitleBar] }

func (r *chromeBar) reader() ui.Reader[ui.TitleBar] {
	if r.bar == nil {
		if c := ui.Current(); c != nil {
			r.bar = c.TitleBar()
		}
	}
	return r.bar
}

func (r *chromeBar) Get() ui.TitleBar {
	if reader := r.reader(); reader != nil {
		return reader.Get()
	}
	return ui.TitleBar{}
}

func (r *chromeBar) Peek() ui.TitleBar {
	if reader := r.reader(); reader != nil {
		return reader.Peek()
	}
	return ui.TitleBar{}
}

// chromeFunc adapts a function to a reader. Get runs it, so whatever it reads
// is tracked by the band that asked; Peek is the same function (the app's
// state is not a signal here).
type chromeFunc[T any] struct{ fn func() T }

func (r chromeFunc[T]) Get() T {
	if r.fn == nil {
		var zero T
		return zero
	}
	return r.fn()
}

func (r chromeFunc[T]) Peek() T { return r.Get() }

// newComposerChrome is the host a bare layout resolves for itself: the readers
// are the layout's own sidebar, window, bar and ports. A window's application
// makes its host over the same inputs in newWorkbench, which is the shipped
// path; this one keeps a fixture or a test composition whole.
func newComposerChrome(l *Composer) *chromehost.Host {
	// The frame states where the app puts the right toggle: a zero frame
	// declares no band slot, and reserves none.
	placement := l.bandFrame().InspectorTogglePlacement
	window, bar := ChromeWindow(), ChromeBar()
	return chromehost.New(chromehost.Inputs{
		Window: window, Bar: bar,
		PanelOpen:            ChromePanelOpen(l.sidebar),
		PanelReveal:          ChromePanelReveal(l.sidebar, window, bar),
		LeadingSidebarWidth:  ChromeSidebarWidth(l.sidebar, sidebarhost.Leading),
		TrailingSidebarWidth: ChromeSidebarWidth(l.sidebar, sidebarhost.Trailing),
		TabsInside: chromeFunc[bool]{fn: func() bool {
			return !l.bandFrame().TabsOutside
		}},
		InspectorOpen:        ChromeInspectorOpen(l.sidebar),
		BandMin:              appearance.ChromeBand,
		TabHeight:            appearance.ChromeBand,
		TabGap:               8,
		CanvasInset:          appearance.CanvasInset,
		LeadingAppWidth:      ChromeLeadingAppWidth(),
		TrailingAppWidth:     ChromeTrailingAppWidth(placement),
		InspectorToggleWidth: appearance.ToggleSize,
		ToggleInset:          chromeToggleInset(),
	})
}

// SetChrome attaches the application's host and registers the band's content
// on it. The slots are the workbench's: the panel toggle on the leading side,
// the inspector toggle on the trailing side. A window calls this once, before
// its first Render.
func (l *Composer) SetChrome(c *chromehost.Host) {
	if l == nil || c == nil {
		return
	}
	l.chrome = c
	l.wireChrome()
}

// Chrome is the host the band, the toggles and the strip are placed by.
func (l *Composer) Chrome() *chromehost.Host {
	if l == nil {
		return nil
	}
	return l.chrome
}

// wireChrome installs the band's content on the host: the two toggle slots and
// the strip renderer, positioned in the rect the host hands it.
func (l *Composer) wireChrome() {
	if l.chrome == nil {
		return
	}
	l.chrome.SetSlots(l.chromeSlots())
	if render := l.ports.RenderTabs; render != nil {
		l.chrome.SetTabs(func(r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			// The strip lives in its own window at the rect layout gave it;
			// the clip keeps a strip wider than the band from painting over
			// the caption buttons.
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(r.X), s.Top(r.Y),
				s.Width(r.W), s.Height(r.H), s.Overflow(s.Clip),
			).Children(func() { render() })
		})
	}
}

// chromeSlots is the band's content: one slot per toggle, and no other. Both
// views place their control inside the rect the host allocated; a slot that
// does not fit is skipped by the host, not moved by the slot.
func (l *Composer) chromeSlots() (leading, trailing []contract.Slot) {
	leading = []contract.Slot{{
		ID: "panel-toggle", Size: contract.SlotSize{Flex: true},
		View: l.renderPanelToggleSlot,
	}}
	trailing = []contract.Slot{{
		ID:   "inspector-toggle",
		Size: contract.SlotSize{Fixed: panelToggleSize + chromeTrailingAir()},
		View: l.renderInspectorToggleSlot,
	}}
	return leading, trailing
}

// renderPanelToggleSlot draws the left toggle inside the leading zone layout
// allocated: the box right-aligns against the panel's edge (the zone's right
// edge) and never crosses the native controls. The folded zone is the same
// rule with a fixed width, so the control keeps one home and one path in every
// state; nothing branches on the open flag.
func (l *Composer) renderPanelToggleSlot(r ui.Rect) {
	frame := l.bandFrame()
	label, icon := frame.PanelToggleLabel, frame.PanelToggleIcon
	if label == "" || icon == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	// The icon and tooltip are the host's open flag read as a binding: a fold
	// or an open turns the control in the band's own retained subtree, without
	// the sidebar body, the canvas or the view being remade.
	open := l.sidebar != nil && l.sidebar.OpenReader(sidebarhost.Leading).Get()
	hint := frame.PanelToggleHint
	if open {
		if frame.PanelToggleIconOpen != nil {
			icon = frame.PanelToggleIconOpen
		}
		if frame.PanelToggleHintOpen != "" {
			hint = frame.PanelToggleHintOpen
		}
	}
	tooltip := hint
	if tooltip == "" {
		tooltip = label
	}
	inset := chromeToggleInset()
	x := r.X + r.W - panelToggleSize - inset
	if x < r.X+inset {
		x = r.X + inset
	}
	panelToggleButton("shell-panel-toggle", label, tooltip, icon, func() {
		l.TogglePanel()
	}, func(button ui.Element) {
		button.Style(
			s.Position(s.Absolute), s.Left(x),
			s.Top(r.Y+max((r.H-panelToggleSize)/2, 0)),
		)
	})
}

// renderInspectorToggleSlot draws the right toggle inside the trailing zone.
// Its box trails the window's air inside the zone, so the control sits the
// same 8 DIP off whatever the native controls report. The header placement
// owns a different surface and draws nothing here.
func (l *Composer) renderInspectorToggleSlot(r ui.Rect) {
	frame := l.bandFrame()
	if l.inspectorPlacement() != InspectorToggleTitleBand {
		return
	}
	if frame.InspectorToggleLabel == "" || frame.InspectorToggleIcon == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	x := r.X + r.W - panelToggleSize - chromeTrailingAir()
	if x < r.X {
		x = r.X
	}
	renderInspectorToggle(InspectorToggleOptions{
		Label: frame.InspectorToggleLabel,
		Hint:  frame.InspectorToggleHint,
		Icon:  frame.InspectorToggleIcon,
		OnClick: func() {
			if l.ports.Dispatch != nil {
				l.ports.Dispatch(Action{Kind: ToggleInspector})
			}
		},
	}, func(button ui.Element) {
		button.Style(
			s.Position(s.Absolute), s.Left(x),
			s.Top(r.Y+max((r.H-panelToggleSize)/2, 0)),
		)
	})
}

// renderChromeBand seats the host's band on the window's rim. The host places
// its band in window coordinates from the window's top edge; the frame's
// optical correction is the one offset it does not own (layout.Input has no
// frame inset), so the seat is where that correction is stated, once. The band
// is drawn after the content: it is chrome above every surface, and its drag
// regions must win over the card's top row in the page-header dock.
func (l *Composer) renderChromeBand(out layout.Output) {
	if l.chrome == nil || out.BandHeight <= 0 {
		return
	}
	tabsInBand := out.TabsVisible
	ui.Column().Style(
		s.Position(s.Absolute), s.Left(0), s.Top(appearance.FrameInsets().Top),
		s.Width(s.Fill), s.Height(out.BandHeight),
	).Children(func() {
		if tabsInBand {
			// The band owns its surface, its drag regions, the slots and the
			// strip: one retained subtree.
			l.chrome.Render()
			return
		}
		// Docked in the page header, the strip is the card's own row: the
		// band contributes only the two toggles, so nothing is painted or
		// hit-tested over the card.
		l.chrome.RenderSlots()
	})
}
