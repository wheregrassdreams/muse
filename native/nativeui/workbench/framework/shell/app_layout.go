package shell

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/grip"
	appearance "muse/theme"
)

// macOS draws its traffic lights inside the title band, so the folded panel
// leaves room for them. Windows and Linux draw their buttons at the right edge
// instead, and reserving the same left inset there only produced an empty gap.
var (
	panelWindowControlInset = platformWindowControlInset()
	// With the panel folded the titlebar has to make room for both the native
	// traffic lights and the floating panel toggle. The old inset only counted
	// the lights, so the toggle and the tab row overlapped them.
	collapsedPanelToggleX = panelWindowControlInset + 12
	collapsedHeaderInset  = collapsedPanelToggleX + 26 + 8
)

func platformWindowControlInset() float32 {
	if runtime.GOOS == "darwin" {
		return 56
	}
	return 0
}

// titleBandHeight is the height of the strip's band when the tabs sit outside
// the card. macOS centres the strip between the window edge and the card, but
// Windows and Linux centre their caption buttons in TitleBarHeight, so the band
// must be that height for the strip and the buttons to share one axis.
func titleBandHeight() float32 {
	if runtime.GOOS == "darwin" {
		return TabsHeight + CanvasInset
	}
	return TabsHeight
}

const (
	// TabsHeight is the global document-tab strip above the editor area.
	TabsHeight float32 = 44
	// CanvasInset is the floating editor card's margin inside the canvas.
	CanvasInset float32 = 8
)

// Surface identifies the workbench surface currently hosted in the context
// panel. Feature policy remains with the provider of the surface renderer.
type Surface uint8

const (
	SurfaceFiles Surface = iota
	SurfaceOutline
	SurfaceSearch
	SurfaceAgent
)

type Frame struct {
	PanelOpen      bool
	PanelWidth     float32
	PanelMinWidth  float32
	PanelMaxWidth  float32
	PanelFoldAt    float32
	PanelOpenAt    float32
	PanelResizeTop float32
	FlatCanvas     bool
	// TabsOutside draws the tab strip as separate chrome above the editor
	// instead of keeping it on the editor surface/card.
	TabsOutside bool
	// HomeCanvas places the canvas content directly on the canvas instead of
	// the floating editor card. The collection home uses it; editors leave it
	// false (the zero value) so the card stays the default.
	HomeCanvas bool
	// CanvasFlight draws the canvas without its own paper while a collection
	// card unfolds into the note page: the card keeps its box and the room its
	// hairline took, but paints no fill, border or shadow, because the
	// expanding sheet is drawn over the window by the overlay pass.
	CanvasFlight bool
	// CanvasFlightProgress is how far that sheet has travelled, 0..1. The
	// strip's band takes the page's colour with it, so the sheet lands on a
	// band that is already paper instead of a band that snaps on arrival.
	CanvasFlightProgress float32
	WindowBlur           bool
	WindowOpacity        float32
	Surface              Surface
	Background           ui.Color
	Vibrant              bool
	HideMouseCursor      bool
	CursorUntil          time.Time
	Window               *mygo.Window
	PanelToggleLabel     string
	PanelToggleHint      string
	PanelToggleIcon      *ui.SVG
	ThemeMode            uint8
	AccentID             string
	// Font overrides the theme's widget family for this frame. The font lab
	// sets it; empty keeps the theme's own, so a normal launch is unchanged.
	Font string
}

type ActionKind uint8

const (
	PanelGeometryChanged ActionKind = iota + 1
	SelectSurface
	TogglePanel
	OpenSettings
)

type Action struct {
	Kind       ActionKind
	PanelOpen  bool
	PanelWidth float32
	Surface    Surface
}

// LayoutPorts are the complete shell-to-application boundary for composing a
// frame. The shell positions surfaces and owns the panel resize gesture; the
// root supplies surface renderers and applies resulting geometry actions.
type LayoutPorts struct {
	Frame              func() Frame
	RenderPanel        func(*ui.Context, Surface)
	RenderTabs         func(*ui.Context)
	RenderCanvas       func(*ui.Context, ui.Rect, bool)
	RenderEditorHeader func(*ui.Context)
	RenderInspector    func(*ui.Context)
	RenderOverlays     func(*ui.Context, ui.Rect)
	PanelWidth         func(float32)
	ObserveInput       func(ui.InputEvent)
	Dispatch           func(Action)
}

type Layout struct {
	// canvas and homeCanvas are the columns the canvas content is built in,
	// one per canvas kind. Their committed bounds are the content pane of the
	// frame: the window less the sidebar and the tab band. Ports receive that
	// rect instead of the window's, so a canvas can never be laid out against
	// the window by accident, and the first frame of a kind (no bounds yet)
	// falls back to the pane rather than to the window.
	canvas            ui.Handle
	homeCanvas        ui.Handle
	ports             LayoutPorts
	dragging          bool
	dragWidth         float32
	awaitingFinalEdge bool
	panelPrevTarget   float32
	panelPrevOpen     bool
	panelOpenKnown    bool
	panelTransition   bool
	panelDirect       bool
	gripHeld          bool
	dragOpen          bool
	themeMode         uint8
	accentID          string
	themeReady        bool
}

func NewLayout(ports LayoutPorts) *Layout { return &Layout{ports: ports} }

func (l *Layout) Render(c *ui.Context) {
	if l == nil || c == nil || l.ports.Frame == nil {
		return
	}
	frame := l.ports.Frame()
	l.applyTheme(c, frame)
	row := ui.Row(c).Fill()
	if frame.Vibrant || frame.WindowBlur || c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	switch {
	case frame.Background != (ui.Color{}):
		row.Background(frame.Background)
	case frame.Vibrant:
		// The caller explicitly requested a fully transparent shell surface.
	case frame.WindowBlur:
	// The sidebar shows the window background directly; the editor draws its
	// own surface above that layer.
	default:
		row.Background(WindowBackground(c.Theme().Dark))
	}
	if l.ports.ObserveInput != nil {
		row.ObserveInput(l.ports.ObserveInput)
	}
	if frame.HideMouseCursor {
		row.Cursor(ui.CursorNone)
		if remaining := frame.CursorUntil.Sub(c.Now()); remaining > 0 {
			c.After(remaining)
		}
	}
	// The pane is read before the canvas is built: its committed bounds are
	// the previous frame's, so a fresh window falls back to the frame's own
	// geometry instead of handing the canvas the window's rect.
	pane := l.contentPane(c, frame)
	row.Children(func() {
		panelWidth := l.renderPanel(c, frame)
		l.renderCanvas(c, frame, panelWidth, pane)
		if l.ports.RenderInspector != nil {
			l.ports.RenderInspector(c)
		}
	})
	l.renderPanelToggle(c, frame)
	if l.ports.RenderOverlays != nil {
		l.ports.RenderOverlays(c, pane)
	}
	// Features can call SetTheme while building their content; MyGo then resets
	// the root background to that theme's opaque background. Reapply the window
	// material last so transparent sidebars keep the configured backdrop.
	if frame.WindowBlur {
		c.Root().Background(WindowBackground(c.Theme().Dark).Alpha(windowOpacity(frame.WindowOpacity)))
	} else if frame.Vibrant || c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
}

func (l *Layout) renderPanel(c *ui.Context, frame Frame) float32 {
	target := float32(0)
	width := frame.PanelWidth
	if width <= 0 {
		width = 268
	}
	if frame.PanelOpen {
		target = width
	}
	if l.panelOpenKnown && l.panelPrevOpen != frame.PanelOpen {
		l.panelTransition = true
		l.panelDirect = false
	}
	anim := ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
	if !l.panelTransition && frame.PanelOpen && l.panelPrevTarget > 0.5 && l.panelPrevTarget != target {
		anim.Duration = 0
	}
	panel := ui.Column(c).Key("shell-context-panel").Shrink(0).FillHeight().Clip()
	if l.panelDirect && !l.panelTransition {
		panel.Jump("width", target)
	}
	visible := panel.AnimateTo("width", target, anim)
	if l.panelTransition && panel.Settled("width") {
		l.panelTransition = false
	}
	if l.panelDirect && !l.dragging {
		l.panelDirect = false
	}
	l.panelPrevTarget, l.panelPrevOpen, l.panelOpenKnown = target, frame.PanelOpen, true
	if l.ports.PanelWidth != nil {
		l.ports.PanelWidth(visible)
	}
	panelBackground := appearance.Canvas(c.Theme().Dark)
	if frame.WindowBlur {
		panelBackground = ui.Transparent
	}
	panel.Width(visible).Background(panelBackground)
	if visible > 0.5 {
		panel.Children(func() {
			ui.Column(c).Width(width).FillHeight().Opacity(min(visible/width, 1)).Children(func() {
				if l.ports.RenderPanel != nil {
					l.ports.RenderPanel(c, frame.Surface)
				}
			})
			// A flat editor fills the canvas, so the grip would sit on its paper;
			// the overview is flush too but keeps the card layout's grip at the
			// sidebar's edge, where it is the only resize affordance.
			if !frame.FlatCanvas || frame.HomeCanvas {
				l.resizeHandle(c, frame, width-12)
			}
		})
	}
	return visible
}

// HeaderInset is how far the content's header moves right while the panel is
// folded away, so its controls clear the window's traffic lights: none when
// the panel is open, its most when the panel is gone.
func HeaderInset(panelWidth, full float32) float32 {
	progress := 1 - clamp(panelWidth/positive(full, 156), 0, 1)
	return collapsedHeaderInset * progress
}

// contentPane is the rect the canvas content occupies this frame, in window
// coordinates: x starts after the sidebar, never at the window's edge while the
// panel is open. The bound column carries the real insets (the card's inset and
// border, the tab band); until it has been laid out once, the frame's own
// geometry stands in for it — still the pane, never the whole window.
func (l *Layout) contentPane(c *ui.Context, frame Frame) ui.Rect {
	width, height := float32(0), float32(0)
	if c != nil {
		if w, h := c.Size(); w > 0 && h > 0 {
			width, height = w, h
		}
	}
	canvas := &l.canvas
	if frame.HomeCanvas {
		canvas = &l.homeCanvas
	}
	pane := canvas.Bounds(c)
	if pane.W > 0 && pane.H > 0 {
		return pane
	}
	left := float32(0)
	if frame.PanelOpen {
		left = frame.PanelWidth
		if left <= 0 {
			left = 268
		}
	}
	if width <= 0 {
		width = 800
	}
	return ui.Rect{X: left, W: max(width-left, 0), H: height}
}

// CanvasPaper is the sheet the canvas shows in this frame, in window DIPs, and
// its corner radius: the editor card's paper in card mode, or the flat canvas'
// paper. content is the window less the open sidebar. The collection home's
// card transition measures the page it expands into with this, so the sheet
// and the page the shell paints are one geometry and the hand-off between them
// cannot show a seam.
func CanvasPaper(content ui.Rect, flat, tabsOutside bool) (ui.Rect, float32) {
	if flat {
		if tabsOutside {
			// The chrome strip is above the paper, not on it.
			return ui.Rect{X: content.X, Y: content.Y + TabsHeight, W: content.W, H: max(content.H-TabsHeight, 0)}, 0
		}
		return content, 0
	}
	top := content.Y + CanvasInset
	if tabsOutside {
		// The strip takes the canvas inset above the card; the card starts
		// under the title band and keeps the side and bottom insets.
		top = content.Y + titleBandHeight()
	}
	return ui.Rect{
		X: content.X + CanvasInset, Y: top,
		W: max(content.W-2*CanvasInset, 0), H: max(content.H-(top-content.Y)-CanvasInset, 0),
	}, 10
}

func (l *Layout) renderCanvas(c *ui.Context, frame Frame, panelWidth float32, pane ui.Rect) {
	if l.ports.RenderCanvas == nil {
		return
	}
	theme := c.Theme()
	// When the panel is folded away the canvas must leave room for the native
	// traffic lights; once it is open the sidebar itself owns that space.
	// Follow the panel's animated width instead of its target boolean so the
	// tab strip slides with the sidebar rather than jumping when it closes.
	trafficInset := HeaderInset(panelWidth, frame.PanelWidth)
	// The window controls sit over the strip's right end. macOS reports them on
	// the left (traffic lights, handled by HeaderInset); Windows and Linux draw
	// their own buttons at the right, which MyGo reports through TitleBar.
	windowControls := c.TitleBar().Right
	// The buttons already stand between the strip and the window edge, so the
	// strip needs only a hair of breathing room next to them. Their glyphs sit
	// centred in a 46 DIP cell, which leaves a transparent margin on each side:
	// the strip tucks under that margin so the tabs read as running up to the
	// controls instead of stopping a button-width short.
	stripRight := float32(8)
	if windowControls > 0 {
		stripRight = 0
		windowControls -= 6
	}
	// tabsRow draws the strip in a band of height whose content starts top
	// DIP below the canvas: the card's own strip starts under the canvas inset
	// and the card's border, so a band that has to match it passes both.
	tabsRow := func(background ui.Color, height, top, horizontal float32) {
		row := ui.Row(c).Height(height).Shrink(0).FillWidth().Padding(top, stripRight+windowControls, 0, horizontal).
			AlignItems(ui.Center)
		if background != (ui.Color{}) {
			row.Background(background)
		}
		row.DragWindow()
		row.Children(func() {
			if l.ports.RenderTabs != nil {
				l.ports.RenderTabs(c)
				ui.Spacer(c)
			}
		})
	}
	if frame.HomeCanvas {
		// The overview draws the editor's own strip line, so a click that swaps
		// an overview for a note never moves the tabs: in the flat style the bar
		// sits at the canvas top, a strip outside the card is the centred canvas
		// band, and a strip on the card starts below the 8 DIP inset and the
		// card's 1 DIP border. Centring a shorter band here instead stepped
		// every pill 5 DIP up and left on each such click.
		top, height, horizontal := float32(0), titleBandHeight(), trafficInset+4
		switch {
		case frame.FlatCanvas:
			height = TabsHeight
			if frame.TabsOutside {
				horizontal = trafficInset
			}
		case !frame.TabsOutside:
			top = CanvasInset + 1
			height = top + TabsHeight
			horizontal = trafficInset + top
		}
		ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() {
			tabsRow(ui.Color{}, height, top, horizontal)
			ui.Column(c).Grow(1).FillWidth().MinHeight(0).Bind(&l.homeCanvas).Children(func() {
				l.ports.RenderCanvas(c, pane, false)
			})
		})
		return
	}
	if frame.FlatCanvas {
		if !frame.TabsOutside {
			// Tabs on the editor paper: the whole canvas is one continuous
			// sheet. The tab row must live *inside* the paper column, not
			// above it, or the window background shows as a grey band.
			paper := appearance.Paper(theme.Dark)
			column := ui.Column(c).Key("shell-editor-canvas").Grow(1).FillHeight().MinWidth(0).Clip()
			if frame.CanvasFlight {
				// The sheet in the overlay is the page: the column keeps the
				// room but paints the canvas colour the overview had, and only
				// the strip's band takes the paper as the sheet arrives.
				column = column.Background(appearance.Canvas(theme.Dark))
			} else {
				column = column.Background(paper)
			}
			column.Children(func() {
				row := ui.Row(c).Height(TabsHeight).Shrink(0).Padding(0, stripRight+windowControls, 0, trafficInset+4)
				if frame.CanvasFlight {
					row = row.Background(appearance.Canvas(theme.Dark).Mix(paper, clamp(frame.CanvasFlightProgress, 0, 1)))
				}
				row.Children(func() {
					if l.ports.RenderTabs != nil {
						l.ports.RenderTabs(c)
						ui.Spacer(c)
					}
				})
				ui.Column(c).Grow(1).FillWidth().MinHeight(0).Bind(&l.canvas).Children(func() {
					l.ports.RenderCanvas(c, pane, true)
					l.resizeHandle(c, frame, 0)
				})
			})
			return
		}
		// Browser-like chrome strip above a flush editor. The active tab is
		// paper and sits on the strip's bottom edge, so it joins the editor;
		// history and document actions move into the editor's own header.
		ui.Column(c).Key("shell-editor-canvas").Grow(1).FillHeight().MinWidth(0).Children(func() {
			chrome := appearance.Chrome(theme.Dark)
			if frame.CanvasFlight {
				chrome = appearance.Canvas(theme.Dark).Mix(chrome, clamp(frame.CanvasFlightProgress, 0, 1))
			}
			tabsRow(chrome, TabsHeight, 0, trafficInset)
			paperColumn := ui.Column(c).Grow(1).FillWidth().MinHeight(0).Clip()
			if frame.CanvasFlight {
				// The header row is chrome above the sheet, so its band takes
				// the page's paper as the sheet arrives instead of changing on
				// the landing frame.
				paperColumn = paperColumn.Background(appearance.Canvas(theme.Dark).
					Mix(appearance.Paper(theme.Dark), clamp(frame.CanvasFlightProgress, 0, 1)))
			} else {
				paperColumn = paperColumn.Background(appearance.Paper(theme.Dark))
			}
			paperColumn.Children(func() {
				ui.Row(c).Height(TabsHeight).Shrink(0).FillWidth().Children(func() {
					if l.ports.RenderEditorHeader != nil {
						l.ports.RenderEditorHeader(c)
					}
				})
				ui.Column(c).Grow(1).FillWidth().MinHeight(0).Bind(&l.canvas).Children(func() {
					l.ports.RenderCanvas(c, pane, true)
					l.resizeHandle(c, frame, 0)
				})
			})
		})
		return
	}
	// Card chrome. Tabs can sit inside the card or on the canvas above it.
	ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() {
		cardTopInset := CanvasInset
		if frame.TabsOutside {
			// The strip takes the canvas inset above the card with it, so the
			// active tab is centred between the window's edge and the card
			// instead of sitting high with the whole inset hanging below it.
			tabsRow(ui.Color{}, titleBandHeight(), 0, trafficInset+4)
			cardTopInset = 0
		}
		ui.Row(c).Grow(1).FillHeight().MinWidth(0).Padding(cardTopInset, CanvasInset, CanvasInset, CanvasInset).Children(func() {
			card := ui.Column(c).Key("shell-editor-card").Fill().Radius(10).Clip()
			if frame.CanvasFlight {
				// The expanding sheet is the page while the flight runs: the
				// card keeps the 1 DIP its hairline occupied, so the strip
				// does not step, but paints nothing.
				card = card.Border(1, ui.Transparent)
			} else {
				card = appearance.DressCard(card, theme.Dark)
			}
			card.Children(func() {
				if !frame.TabsOutside {
					row := ui.Row(c).Height(TabsHeight).Shrink(0).Padding(0, stripRight+windowControls, 0, trafficInset).DragWindow()
					if frame.CanvasFlight {
						// The band sits on the sheet's future paper: start it
						// on the canvas colour the overview had and hand it
						// over to the page as the sheet arrives.
						row = row.Background(appearance.Canvas(theme.Dark).Mix(appearance.Paper(theme.Dark), clamp(frame.CanvasFlightProgress, 0, 1)))
					}
					row.Children(func() {
						if l.ports.RenderTabs != nil {
							l.ports.RenderTabs(c)
							ui.Spacer(c)
						}
					})
				}
				ui.Column(c).Grow(1).FillWidth().MinHeight(0).Bind(&l.canvas).Children(func() {
					l.ports.RenderCanvas(c, pane, false)
				})
			})
		})
	})
}

func (l *Layout) renderPanelToggle(c *ui.Context, frame Frame) {
	icon, label := frame.PanelToggleIcon, frame.PanelToggleLabel
	if label == "" || icon == nil {
		return
	}
	tooltip := frame.PanelToggleHint
	if tooltip == "" {
		tooltip = label
	}
	// One fixed x keeps the glyph still while the sidebar slides; it is
	// already clear of the traffic lights in both states.
	x := collapsedPanelToggleX
	// Keep the panel toggle on the titlebar centre line in every canvas mode.
	// It used to sit at 18 in card/home and at 9 in flat, so the icon shifted
	// down whenever the home overview or a card was shown.
	top := max(c.TitleBar().Height, 44)/2 - 13
	button := ui.ButtonBase(c).Key("shell-panel-toggle").Absolute().Left(x).Top(top).
		Size(26, 26).Padding(0).Radius(6).Label(label).Tooltip(tooltip)
	if button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	button.OnClick(func() {
		if l.ports.Dispatch != nil {
			l.ports.Dispatch(Action{Kind: TogglePanel, PanelOpen: !frame.PanelOpen, PanelWidth: frame.PanelWidth, Surface: frame.Surface})
		}
	})
	button.Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(c.Theme().TextMuted) })
}

func (l *Layout) applyTheme(c *ui.Context, frame Frame) {
	systemDark := c.Theme().Dark
	dark := frame.ThemeMode == 2 || frame.ThemeMode == 0 && systemDark
	if !l.themeReady || l.themeMode != frame.ThemeMode || l.accentID != frame.AccentID {
		l.themeReady, l.themeMode, l.accentID = true, frame.ThemeMode, frame.AccentID
		switch frame.ThemeMode {
		case 1:
			if mygo.App.IsReady() {
				mygo.Theme.SetSource(mygo.ThemeLight)
			}
		case 2:
			if mygo.App.IsReady() {
				mygo.Theme.SetSource(mygo.ThemeDark)
			}
		default:
			if mygo.App.IsReady() {
				mygo.Theme.SetSource(mygo.ThemeSystem)
			}
		}
	}
	t := *c.Theme()
	if dark {
		t.Dark = true
		t.Background, t.Surface = ui.Hex("#1f1f1f"), ui.Hex("#252525")
		t.SurfaceHover, t.SurfacePressed = ui.RGBA(255, 255, 255, 0.07), ui.RGBA(255, 255, 255, 0.12)
		t.Border, t.Text, t.TextMuted = ui.RGBA(255, 255, 255, 0.07), ui.Hex("#ededed"), appearance.TextMuted(true)
	} else {
		t.Dark = false
		t.Background, t.Surface = ui.Hex("#ffffff"), ui.Hex("#f3f3f6")
		t.SurfaceHover, t.SurfacePressed = ui.RGBA(0, 0, 0, 0.045), ui.RGBA(0, 0, 0, 0.08)
		t.Border, t.Text, t.TextMuted = ui.RGBA(0, 0, 0, 0.07), ui.Hex("#1d1d1f"), appearance.TextMuted(false)
	}
	p := appearance.From(appearance.Color(frame.AccentID), dark)
	t.Accent, t.AccentHover, t.AccentPressed = p.Accent, p.Hover, p.Pressed
	t.AccentText, t.Selection, t.Focus = p.OnAccent, p.Selection, p.Accent
	t.Radius, t.FontSize = 7, 13
	if frame.Font != "" {
		t.Font = frame.Font
	}
	c.SetTheme(&t)
}

// WindowBackground returns the tint used over the native window material and
// for the editor surface that sits above it.
func WindowBackground(dark bool) ui.Color {
	return appearance.Canvas(dark)
}

func windowOpacity(value float32) float32 {
	if value <= 0 {
		return 0.7
	}
	return clamp(value, 0, 1)
}

func positive(value, fallback float32) float32 {
	if value > 0 {
		return value
	}
	return fallback
}

func clamp(value, minValue, maxValue float32) float32 {
	return min(max(value, minValue), maxValue)
}

func (l *Layout) resizeHandle(c *ui.Context, frame Frame, left float32) {
	handle := ui.Box(c).Key("shell-panel-resize").Absolute().Left(left).
		Top(max(frame.PanelResizeTop, 0)).Bottom(0).Width(12).
		Cursor(ui.CursorResizeEW).Label("调整面板宽度").Column().AlignItems(ui.Center)
	// The grip is a hover, and a drag passing the divider is not one: the drag
	// the handle shows while it is held (held) is its own, not a hover.
	hovered := handle.Hovered()
	held := handle.Pressed() || handle.Dragging() || l.dragging
	if dx, _, dragged := handle.Dragged(); dragged {
		held = true
		if !l.dragging {
			l.dragging = true
			l.panelDirect = true
			l.dragWidth = 0
			l.dragOpen = frame.PanelOpen
			if frame.PanelOpen {
				l.dragWidth = frame.PanelWidth
			}
		}
		if l.awaitingFinalEdge {
			px, _, _ := handle.PointerPosition()
			if handle.Bounds().X+px >= frame.PanelWidth {
				l.awaitingFinalEdge = false
				l.dragWidth = frame.PanelWidth
				l.dragOpen = true
				l.panelTransition = false
				l.panelDirect = true
			}
			dx = 0
		}
		if !l.awaitingFinalEdge {
			l.dragWidth += dx
			minWidth, maxWidth := frame.PanelMinWidth, frame.PanelMaxWidth
			if minWidth <= 0 {
				minWidth = 224
			}
			if maxWidth < minWidth {
				maxWidth = 440
			}
			foldAt, openAt := frame.PanelFoldAt, frame.PanelOpenAt
			if foldAt <= 0 {
				foldAt = 120
			}
			if openAt <= 0 {
				openAt = 36
			}
			if l.dragOpen && l.dragWidth < foldAt {
				l.dragOpen, l.dragWidth = false, 0
			} else if !l.dragOpen && l.dragWidth >= openAt {
				l.dragOpen, l.awaitingFinalEdge, l.dragWidth = true, true, frame.PanelWidth
				l.panelTransition, l.panelDirect = true, false
			}
			if l.dragOpen {
				width := min(max(l.dragWidth, minWidth), maxWidth)
				if l.ports.Dispatch != nil {
					l.ports.Dispatch(Action{Kind: PanelGeometryChanged, PanelOpen: l.dragOpen, PanelWidth: width, Surface: frame.Surface})
				}
			} else if l.ports.Dispatch != nil {
				l.ports.Dispatch(Action{Kind: PanelGeometryChanged, PanelOpen: false, PanelWidth: frame.PanelWidth, Surface: frame.Surface})
			}
		}
	} else if l.dragging {
		l.dragging, l.awaitingFinalEdge = false, false
		l.dragWidth = 0
		l.dragOpen = false
		if !l.panelTransition {
			l.panelDirect = false
		}
	}
	if handle.DoubleClicked() && l.ports.Dispatch != nil {
		width := frame.PanelWidth
		if width <= 0 {
			width = 248
		}
		l.ports.Dispatch(Action{Kind: PanelGeometryChanged, PanelOpen: true, PanelWidth: width, Surface: frame.Surface})
	}
	handle.Children(func() {
		ui.Box(c).Grow(0.9)
		gripHeight, gripWidth, opacity := float32(8), float32(2), float32(0)
		color := c.Theme().TextMuted
		if held {
			gripHeight, gripWidth, opacity = 56, 4, grip.Alpha(grip.Held)
			color = c.Theme().Text
			if !l.dragOpen {
				// Pulling a folded panel out is louder than holding an open
				// one, so it keeps its own opacity rather than the ramp's.
				opacity = 0.95
			}
		} else if hovered {
			gripHeight, gripWidth, opacity = 40, 3, grip.Alpha(grip.Hover)
		}
		capsule := ui.Box(c).Key("shell-panel-grip").Label("侧栏把手").Radius(2).Background(color.Alpha(opacity))
		if held || l.gripHeld {
			motion := ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.16}}
			capsule.Width(capsule.AnimateTo("width", gripWidth, motion)).Height(capsule.AnimateTo("height", gripHeight, motion))
			if capsule.Settled("width") && capsule.Settled("height") {
				l.gripHeld = false
			}
		} else {
			capsule.Width(capsule.Jump("width", gripWidth)).Height(capsule.Jump("height", gripHeight))
		}
		if held {
			l.gripHeld = true
		}
		ui.Box(c).Grow(1.1)
	})
}
