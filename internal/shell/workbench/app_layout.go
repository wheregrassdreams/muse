package shell

import (
	"math"

	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/features/chrome"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
)

// The panel toggle wears the tabs' 36 DIP block, centred on the title band's
// 24 DIP axis. Its open x is a column of the sidebar's own, not a number:
// a row's content ends sidebarRowContentInset from the sidebar's trailing
// edge, and the glyph — not the box — has to end on that column. The box is
// wider than its glyph, so panelToggleInset is what is left of the column
// once the box's own centring is taken out; change either size and the
// inset follows.
//
// Folded, the glyph — not the box — keeps panelToggleInkGutter past the
// traffic lights: the box's padding is a hit target, not a gap. The strip's
// first tab is measured from the glyph's trailing edge for the same reason.
//
// The folded gutter is not free: moving by ink alone would let the box slide
// over the lights. The clearing inequality is
//
//	lightsRight + gutter - pad >= lightsRight  =>  gutter >= pad
//
// and the gutter is then rounded up to the 4 DIP grid.
const (
	// The bar's controls wear the tabs' block: same height, same radius, so the
	// row reads as one set rather than a small square beside a row of pills.
	// The three sizes are the theme's window-toggle rank; the aliases keep the
	// layout algebra below — and the tests that pin it — reading in the
	// shell's own vocabulary while the values have their one owner in theme.
	panelToggleSize   = appearance.ToggleSize
	panelToggleRadius = appearance.ToggleRadius
	// panelToggleGlyph is the seam's anchor, not a small switch: at the panel's
	// trailing edge the icon has to hold the weight of the sidebar behind it.
	// (The size's own rationale is theme.ToggleGlyph's.)
	panelToggleGlyph = appearance.ToggleGlyph
	// panelTogglePad is the box's own air around the glyph. It belongs to the
	// hit target; no spacing may be measured from the box's edge instead.
	panelTogglePad = (panelToggleSize - panelToggleGlyph) / 2
	// panelToggleEdgeStep is how much nearer the divider the anchor sits than
	// the rows' content does: it is the seam's marker, and at the row's inset it
	// read as one more row item rather than as the edge of the panel.
	panelToggleEdgeStep = 4
	// tabsBarLeadingInset is the pad the strip already keeps before its first
	// pill, not a second gap. See sidebarRowContentInset.
	tabsBarLeadingInset float32 = 12
)

// sidebarRowContentInset is where a sidebar row's content ends, measured from
// the panel's trailing edge: the frame's correction + the band pad 4 + the
// row's own 8. It is a function, not a constant, so a change to FrameInsets
// moves the panel's anchor with the rows.
func sidebarRowContentInset() float32 {
	return appearance.FrameInsets().Right + 4 + 8
}

// panelToggleInset leaves room for the glyph's half of the box: the glyph's
// trailing edge, not the box's, lands on sidebarRowContentInset.
func panelToggleInset() float32 {
	return sidebarRowContentInset() - panelToggleEdgeStep - panelTogglePad
}

// PanelToggleInset is the gap between the panel edge and the toggle's box.
// It is exported for the title-band slot that now draws the toggle.
func PanelToggleInset() float32 { return panelToggleInset() }

// cardContentInset is how far the tab strip's row starts inside the window:
// CanvasInset 4 + the frame's correction + the card's outline 1. The strip's
// first pill is at glyphRight + tabsBarLeadingInset, so this pad cancels out of
// the row shift: row = glyph - cardContent.
func cardContentInset() float32 {
	return appearance.CanvasInset + appearance.FrameInsets().Left + appearance.CardBorderWidth
}

// macOS draws its traffic lights inside the title band, so the folded panel
// leaves room for them. Windows and Linux draw their buttons at the right edge
// instead, and reserving the same left inset there only produced an empty gap.
var (
	panelWindowControlInset = platformWindowControlInset()
	// panelToggleInkGutter is the folded gutter, lifted from the box's own pad
	// to the next grid step so the box clears the lights instead of covering
	// them. At 36/16 that is ceil4(10) = 12.
	// panelToggleInkGutter clears the window controls by a full pad, not by a
	// hair: the toggle wears a 36 DIP field, so at an ink gap of the lights'
	// own padding the field touches the green button on macOS 27, where the
	// lights sit a little larger than the layout's older numbers assumed.
	panelToggleInkGutter = gridCeil(panelTogglePad + 8)
	// panelToggleGutter is the air between the toggle and the strip's first
	// pill, measured past the ink: one grid gutter on top of the bar's own
	// leading pad, so the toggle's hover field does not end up against the pill.
	panelToggleGutter float32 = 8
	// The toggle's box and the strip both hang off the glyph's edge: the box
	// leads by panelTogglePad, the strip is measured from the same edge.
	collapsedPanelToggleX = panelWindowControlInset + panelToggleInkGutter - panelTogglePad
	// collapsedHeaderInset puts the first pill one more step past the ink: the
	// toggle's hover field is a 36 DIP box, so a pill at glyph+12 leaves the
	// field two DIP from it and the two read as crowded the moment the field
	// appears. The extra step is a gutter, not a gap, so the air survives a
	// change of box or glyph size.
)

// collapsedHeaderInset is the collapsed header's shift: the toggle's box, its
// pad, glyph and gutter, measured back from the card's content edge.
func collapsedHeaderInset() float32 {
	return collapsedPanelToggleX + panelTogglePad + panelToggleGlyph + panelToggleGutter - cardContentInset()
}

// gridCeil lifts v to the next 4 DIP multiple, the grid the chrome is laid on.
func gridCeil(v float32) float32 {
	const cell float32 = 4
	return float32(math.Ceil(float64(v/cell))) * cell
}

func platformWindowControlInset() float32 {
	if runtime.GOOS == "darwin" {
		// mygo's layoutTrafficLights pins the close button at x=12 and spaces
		// the three 14 DIP buttons 20 apart, so the zoom button's right edge is
		// 12 + 2*20 + 14 = 66. The old 56 counted the lights by eye and left the
		// toggle two DIP off them.
		return 66
	}
	return 0
}

// titleBandHeight is the height of the strip's band when the tabs sit outside
// the card. macOS centres the strip between the window edge and the card, but
// Windows and Linux centre their caption buttons in TitleBarHeight, so the band
// must be that height for the strip and the buttons to share one axis.
func titleBandHeight() float32 {
	// One band on every platform: the strip, the sidebar's top row and the
	// caption buttons share a single 44-DIP centre line, so the window is the
	// same shape on macOS and Windows and the card below keeps its own margin.
	return TabsHeight
}

const (
	// TabsHeight is the global document-tab strip above the editor area. It is
	// the chrome band, and the band's height lives in theme so the sidebar and
	// the shell's bands are built from one number.
	TabsHeight float32 = appearance.ChromeBand
	// CanvasInset is the floating editor card's margin inside the canvas. It
	// lives in theme because the completion picker clamps to the same two
	// numbers; a local copy is how those drift apart.
	CanvasInset float32 = appearance.CanvasInset
	// PaneSeam is the air between the panel and the page. It is a seam, so it
	// is wider than the window's own edge (FrameInsets): an enclosed gap reads
	// larger than the same gap on the window's rim, and halving the two sides
	// keeps the page's left edge from drifting as the panel changes.
	PaneSeam float32 = 8
	// cardSeat is the card row's half of the seam: the air between the panel
	// and the card's outline.
	cardSeat = PaneSeam / 2
	// CardPageInset is where an editor's page starts inside the canvas column:
	// the seat plus the card's own 1 DIP outline. The overview's page starts at
	// the column itself, so the two page columns differ by exactly this. That
	// is not a fudge to hide: the card is paper set into the canvas, and the
	// overview is the canvas. Both add the same 12 DIP chrome inset to their
	// page column, which is why the tab strip and the document header still
	// stand on one line; TestThePageColumnKeepsTheChromeOnOneLine pins both
	// facts.
	CardPageInset = cardSeat + appearance.CardBorderWidth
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

// PageKind is what the page area is this frame: an editor's page or the
// collection overview. It is decided once, by the application, from the same
// state that decides the content, and handed to the shell; the shell only
// dresses it. There is deliberately no second predicate for the chrome to
// drift away from: the shell reads Page for the layout, and passes that same
// value to the canvas renderer, which switches on it instead of re-reading
// home.visible, root or the image document.
type PageKind uint8

const (
	// PageEditor is a page of content a reader can type in or look at: a note,
	// the untitled blank note a window opens on when no vault exists, and an
	// image tab. The editor always owns paper; Flat chooses whether that paper
	// is the floating card or the flat sheet.
	PageEditor PageKind = iota
	// PageHome is the collection overview drawn on the window material. It is
	// the only cardless kind, and it is chosen only when the overview is the
	// content: a vault is open, no image document is showing, and the window is
	// on home.
	PageHome
)

// PageSurface is the whole page decision for one frame: its kind, and whether
// the flat style dresses it. One value is built by the application and read by
// both the chrome and the content, so they cannot disagree.
type PageSurface struct {
	Kind PageKind
	// Flat is a dressing, not a second kind: the page is still an editor's page
	// (or the overview) and keeps its content; only the paper becomes the
	// full-bleed flat sheet instead of the floating card.
	Flat bool
}

type Frame struct {
	PanelOpen      bool
	PanelWidth     float32
	PanelMinWidth  float32
	PanelMaxWidth  float32
	PanelFoldAt    float32
	PanelOpenAt    float32
	PanelResizeTop float32
	// Page is the one value the chrome and the content share. See PageSurface:
	// the shell must not derive a canvas kind of its own.
	Page PageSurface
	// TabsOutside draws the tab strip as separate chrome above the editor
	// instead of keeping it on the editor surface/card.
	TabsOutside      bool
	WindowBlur       bool
	WindowOpacity    float32
	Surface          Surface
	Background       style.Color
	Vibrant          bool
	HideMouseCursor  bool
	CursorUntil      time.Time
	Window           *mygo.Window
	PanelToggleLabel string
	PanelToggleHint  string
	PanelToggleIcon  *ui.SVG
	// InspectorTogglePlacement switches the right-hand control between the
	// window's title band and the page header. The shell draws only the title
	// band one; the header placement is handed to the editor header through
	// HeaderModel.InspectorToggle. The app owns the one switch, so neither
	// placement changes any layout maths below this line.
	InspectorTogglePlacement InspectorTogglePlacement
	InspectorToggleLabel     string
	InspectorToggleHint      string
	InspectorToggleIcon      *ui.SVG
	// InspectorWidth is the sheet card's own width, the properties feature's
	// SheetWidth. The shell composes the sheet's whole animated span from it
	// (the seam's half and the window's inset around the card), the way
	// PanelWidth is the sidebar's width and not the panel's whole column.
	InspectorWidth float32
	ThemeMode      uint8
	AccentID       string
	// Font overrides the theme's widget family for this frame. The font lab
	// sets it; empty keeps the theme's own, so a normal launch is unchanged.
	Font string
}

// InspectorTogglePlacement is where the right-hand inspector toggle lives.
// The two values are the two candidates the exploration compares; the app
// holds the one constant that chooses between them.
type InspectorTogglePlacement uint8

const (
	// InspectorToggleTitleBand puts the control at the title band's right end,
	// on the tab strip's own band and trailing inset, opposite the left toggle.
	InspectorToggleTitleBand InspectorTogglePlacement = iota + 1
	// InspectorTogglePageHeader puts it in the document header's right
	// cluster, immediately left of the info and overflow controls.
	InspectorTogglePageHeader
)

type ActionKind uint8

const (
	PanelGeometryChanged ActionKind = iota + 1
	SelectSurface
	TogglePanel
	OpenSettings
	ToggleInspector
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
	RenderPanel        func(Surface)
	RenderTabs         func()
	DrawEditorJoin     func(ui.Element, float32, style.Color, float32)
	RenderCanvas       func(ui.Rect, PageSurface)
	RenderEditorHeader func()
	RenderInspector    func()
	// InspectorOpen reports whether the optional right-hand pane is showing.
	// The canvas gives up the seam's half only while it is, so the page keeps
	// its full inset when there is no inspector to sit beside.
	InspectorOpen   func() bool
	ToggleInspector func()
	RenderOverlays  func(ui.Rect)
	// RenderChromeSlots receives the title-band geometry for this frame.
	// App passes brand/toggle slots; nil leaves the existing band untouched.
	RenderChromeSlots func(layout.Output)
	PanelWidth        func(float32)
	ObserveInput      func(ui.InputEvent)
	Dispatch          func(Action)
}

type Layout struct {
	// canvas and homeCanvas are the columns the canvas content is built in,
	// one per canvas kind. Their committed bounds are the content pane of the
	// frame: the window less the sidebar and the tab band. Ports receive that
	// rect instead of the window's, so a canvas can never be laid out against
	// the window by accident, and the first frame of a kind (no bounds yet)
	// falls back to the pane rather than to the window.
	canvas     *ui.Element
	homeCanvas *ui.Element
	ports      LayoutPorts
	// motion holds the animated values the frame keeps between builds (1.0
	// animates values, not elements): the sidebar's reveal width, the
	// inspector sheet's width and the resize grip's own size and ink.
	motion            *layoutMotion
	dragging          bool
	dragWidth         float32
	dragX             float32
	awaitingFinalEdge bool
	panelPrevTarget   float32
	panelPrevOpen     bool
	panelOpenKnown    bool
	panelTransition   bool
	panelDirect       bool
	dragOpen          bool
	themeMode         uint8
	accentID          string
	themeReady        bool
}

// layoutMotion is the state a retained workbench animates instead of keying
// animations on elements. The values are made once, in the window's first
// view, and retargeted as the frame's state says.
type layoutMotion struct {
	panel *ui.Animated
	sheet *ui.Animated
	// grip is the resize handle's hover and held look: the capsule's size and
	// ink follow them frame by frame during a drag. The sizes are animated
	// values so a hold springs the capsule open while a hover lands at once,
	// as the pre-1.0 element-keyed animation did.
	gripHover *ui.Signal[bool]
	gripHeld  *ui.Signal[bool]
	gripW     *ui.Animated
	gripH     *ui.Animated
}

func NewLayout(ports LayoutPorts) *Layout {
	return &Layout{ports: ports, canvas: &ui.Element{}, homeCanvas: &ui.Element{}}
}

// ensureMotion makes the animated values on the first view of the window and
// returns the same ones on every later build: 1.0 makes an animated value
// once, not on each element.
func (l *Layout) ensureMotion(panelTarget, sheetTarget float32) *layoutMotion {
	if l.motion == nil {
		l.motion = &layoutMotion{
			panel:     ui.NewAnimated(panelTarget, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}),
			sheet:     ui.NewAnimated(sheetTarget, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}),
			gripHover: ui.NewSignal(false),
			gripHeld:  ui.NewSignal(false),
			gripW:     ui.NewAnimated(gripRestWidth, gripSpring),
			gripH:     ui.NewAnimated(gripRestHeight, gripSpring),
		}
		// A transition ends when the reveal comes to rest: watching the
		// animated value is what a per-frame Settled poll used to do.
		ui.Watch(l.motion.panel.Settled, func(rest, _ bool) {
			if rest {
				l.panelTransition = false
			}
		})
	}
	return l.motion
}

func (l *Layout) Render() {
	c := ui.Current()
	if l == nil || c == nil || l.ports.Frame == nil {
		return
	}
	frame := l.ports.Frame()
	l.applyTheme(frame)
	row := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill))
	// The window's real scale is a property of its painter, so this is the
	// once-per-frame place that can hand it to the shared decode policy. A
	// change asks for one more frame: the next build asks for pictures at the
	// new density, and the page keeps drawing the last bitmaps meanwhile. An
	// unchanged scale costs one comparison and no frame.
	row.DrawOver(func(p *ui.Painter, _ ui.Rect) {
		if imagebitmap.SetDeviceScale(p.Scale()) {
			p.AnimationFrame()
		}
	})
	// The window's vibrancy belongs to the frame's material, not to something
	// the tree follows: it is read once for this build.
	vibrant := c.Vibrancy().Peek()
	if frame.Vibrant || frame.WindowBlur || vibrant {
		c.Root().Style(style.Background(style.Transparent))
	}
	switch {
	case frame.Background != (style.Color{}):
		row.Style(style.Background(frame.Background))
	case frame.Vibrant:
		// The caller explicitly requested a fully transparent shell surface.
	case frame.WindowBlur:
	// The sidebar shows the window background directly; the editor draws its
	// own surface above that layer.
	default:
		row.Style(style.Background(WindowBackground(currentTheme().Dark)))
	}
	if l.ports.ObserveInput != nil {
		row.ObserveInput(l.ports.ObserveInput)
	}
	if frame.HideMouseCursor {
		row.Style(style.Cursor(style.CursorNone))
		if remaining := frame.CursorUntil.Sub(c.Now()); remaining > 0 {
			// 1.0 runs fn later instead of asking for a frame: the repaint is
			// what the old c.After(d) bought, so the cursor returns when the
			// deadline passes.
			c.After(remaining, func() { c.Root().Repaint() })
		}
	}
	// The pane is read before the canvas is built: its committed bounds are
	// the previous frame's, so a fresh window falls back to the frame's own
	// geometry instead of handing the canvas the window's rect.
	pane := l.contentPane(frame)
	// The frame's rim geometry is read once per frame: every band and inset
	// below takes its distance from this value, so a change to the correction
	// or the band height moves all of them together.
	band := chrome.Window()
	// The toggle rides the panel's animated width, so the width the panel
	// reports this frame has to outlive the row that draws it. The sheet's
	// animated width is the same kind of value read the other way round: the
	// canvas's trailing insets and the title band's reserve need it before the
	// canvas builds, though the surface order puts the sheet itself last (see
	// inspectorSheet). 1.0 animates the values themselves, so they are made
	// once and retargeted here.
	inspectorOpen := l.ports.InspectorOpen != nil && l.ports.InspectorOpen()
	panelGoal := panelTarget(frame)
	sheetGoal, sheetSpan := l.sheetTarget(frame, band, inspectorOpen)
	motion := l.ensureMotion(panelGoal, sheetGoal)
	var panelWidth, sheetWidth float32
	row.Children(func() {
		panelWidth = l.renderPanel(frame, motion)
		sheetWidth = l.inspectorSheet(motion, sheetGoal)
		l.renderCanvas(frame, panelWidth, pane, inspectorProgress(sheetWidth, sheetSpan), band, sheetWidth, sheetSpan)
	})
	if l.ports.RenderChromeSlots != nil {
		l.ports.RenderChromeSlots(l.chromeLayout(frame, motion))
	}
	if l.ports.RenderChromeSlots == nil {
		l.renderPanelToggle(frame, motion, band)
	}
	l.renderInspectorToggleAtTitleBand(frame, band)
	if l.ports.RenderOverlays != nil {
		l.ports.RenderOverlays(pane)
	}
	// Features can call SetTheme while building their content; MyGo then resets
	// the root background to that theme's opaque background. Reapply the window
	// material last so transparent sidebars keep the configured backdrop.
	if frame.WindowBlur {
		c.Root().Style(style.Background(WindowBackground(currentTheme().Dark).Alpha(windowOpacity(frame.WindowOpacity))))
	} else if frame.Vibrant || vibrant {
		c.Root().Style(style.Background(style.Transparent))
	}
}

// currentTheme is the window's theme as this build sees it. The workbench
// styles its surfaces from the theme the frame's own theme mode applied
// (applyTheme), so the read is once on purpose rather than followed: the
// shell re-applies the theme itself when the frame asks for another.
func currentTheme() *ui.Theme {
	return ui.Untrack(func() *ui.Theme { return ui.Current().Theme() })
}

// currentFrame is the frame as the ports report it now. Handlers made in the
// retained view read it rather than the frame they were built with: a press
// can arrive long after the build that made the control.
func (l *Layout) currentFrame() Frame {
	if l.ports.Frame == nil {
		return Frame{}
	}
	return l.ports.Frame()
}

// panelTarget is where the sidebar's reveal width heads this build: folded at
// zero, or the configured width (268 when the frame carries none).
func panelTarget(frame Frame) float32 {
	return panelTargetFor(frame.PanelOpen, frame.PanelWidth)
}

// panelTargetFor is the width the reveal heads for a given open state: the
// toggle uses it to start the motion as it dispatches, without waiting for the
// next build.
func panelTargetFor(open bool, width float32) float32 {
	if !open {
		return 0
	}
	if width <= 0 {
		width = 268
	}
	return width
}

// revealPanel starts the sidebar's motion toward target now. A retained view
// does not rebuild on the action, so the control that dispatches it also moves
// the animated value.
func (l *Layout) revealPanel(target float32) {
	if l.motion == nil {
		return
	}
	l.panelTransition = true
	l.panelDirect = false
	l.motion.panel.Animate(target, panelRevealAnimation)
}

// revealInspector starts the sheet's motion toward what InspectorOpen now
// reports, for the same reason revealPanel exists.
func (l *Layout) revealInspector() {
	if l.motion == nil || l.ports.InspectorOpen == nil {
		return
	}
	target, _ := l.sheetTarget(l.currentFrame(), chrome.Window(), l.ports.InspectorOpen())
	l.motion.sheet.Animate(target, panelRevealAnimation)
}

// sheetTarget is where the inspector sheet's width heads, plus the span that
// width travels: the seam's half, the card and the canvas inset, closed at
// zero while the inspector is not open.
func (l *Layout) sheetTarget(frame Frame, band chrome.Frame, open bool) (target, span float32) {
	card := frame.InspectorWidth
	if card <= 0 {
		// The frame carries the card's width the way it carries the panel's;
		// a fixture that leaves it out stands in for the properties feature's
		// shipped sheet.
		card = 340
	}
	span = PaneSeam/2 + card + CanvasInset + band.Right
	if open {
		target = span
	}
	return target, span
}

// panelRevealAnimation is the panel's and the sheet's one motion: a 180 ms
// ease-out, or none when a drag has already put the width where it belongs.
var panelRevealAnimation = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}

func (l *Layout) renderPanel(frame Frame, motion *layoutMotion) float32 {
	width := frame.PanelWidth
	if width <= 0 {
		width = 268
	}
	target := panelTarget(frame)
	if l.panelOpenKnown && l.panelPrevOpen != frame.PanelOpen {
		l.panelTransition = true
		l.panelDirect = false
	}
	anim := panelRevealAnimation
	if !l.panelTransition && frame.PanelOpen && l.panelPrevTarget > 0.5 && l.panelPrevTarget != target {
		anim.Duration = 0
	}
	if l.panelDirect && !l.panelTransition {
		motion.panel.Jump(target)
	} else {
		motion.panel.Animate(target, anim)
	}
	if l.panelDirect && !l.dragging {
		l.panelDirect = false
	}
	l.panelPrevTarget, l.panelPrevOpen, l.panelOpenKnown = target, frame.PanelOpen, true
	visible := motion.panel.Peek()
	if l.ports.PanelWidth != nil {
		l.ports.PanelWidth(visible)
	}
	panelBackground := appearance.Canvas(currentTheme().Dark)
	if frame.WindowBlur {
		panelBackground = style.Transparent
	}
	// The reveal width is the animated value's, read frame by frame while it
	// moves: 1.0 binds the style, so nothing here rebuilds the panel.
	panel := ui.Column().Key("shell-context-panel").Style(
		style.NoShrink(true), style.Height(style.Fill), style.Overflow(style.Clip),
		style.Width(func() style.Length { return style.Px(motion.panel.Get()) }),
		style.Background(panelBackground),
	)
	panel.Children(func() {
		ui.Show(func() bool { return motion.panel.Get() > 0.5 }, func() {
			reveal := positive(width, 1)
			ui.Column().Style(
				style.Width(width), style.Height(style.Fill),
				style.Opacity(func() float32 { return min(motion.panel.Get()/reveal, 1) }),
			).Children(func() {
				if l.ports.RenderPanel != nil {
					l.ports.RenderPanel(frame.Surface)
				}
			})
			// A flat editor fills the canvas, so the grip would sit on its paper;
			// the overview is flush too but keeps the card layout's grip at the
			// sidebar's edge, where it is the only resize affordance.
			if !frame.Page.Flat || frame.Page.Kind == PageHome {
				l.resizeHandle(frame, width-12)
			}
		})
	})
	return visible
}

// HeaderInset is how far the content's header moves right while the panel is
// folded away, so its controls clear the window's traffic lights: none when
// the panel is open, its most when the panel is gone.
func HeaderInset(panelWidth, full float32) float32 {
	return collapsedHeaderInset() * (1 - panelProgress(panelWidth, full))
}

// panelProgress is how far the panel's animated width has travelled from
// folded (0) to open (1). The header inset and the toggle both read it, so
// neither invents an animation of its own.
func panelProgress(panelWidth, full float32) float32 {
	return clamp(panelWidth/positive(full, 156), 0, 1)
}

// panelToggleX interpolates the toggle between its folded dock and its open
// column with the panel's own animated progress. Both endpoints are x
// positions, so expanding and collapsing travel the same path; nothing here
// reads PanelOpen to choose a state.
func panelToggleX(panelWidth, full, dock float32) float32 {
	open := positive(full, 156) - panelToggleInset() - panelToggleSize
	return dock + (open-dock)*panelProgress(panelWidth, full)
}

// inspectorSheet advances the right sheet's open/close motion and reports the
// width the sheet occupies this build. The motion is the left panel's own
// (renderPanel): one 180 ms ease-out, so retargeting mid-flight continues from
// where the width is and a desktop asking for less motion lands on the target
// at once. 1.0 animates the value itself (layoutMotion): the sheet's column
// reads it and the canvas's trailing insets read it before the sheet builds.
func (l *Layout) inspectorSheet(motion *layoutMotion, target float32) float32 {
	motion.sheet.Animate(target, panelRevealAnimation)
	return motion.sheet.Peek()
}

// inspectorProgress is how far the sheet's animated width has travelled from
// closed (0) to open (1). The canvas's trailing insets and the title band's
// reserve both read it, so neither invents an animation of its own.
func inspectorProgress(sheetWidth, full float32) float32 {
	return clamp(sheetWidth/positive(full, 1), 0, 1)
}

// contentPane is the rect the canvas content occupies this frame, in window
// coordinates: x starts after the sidebar, never at the window's edge while the
// panel is open. The bound column carries the real insets (the card's inset and
// border, the tab band); until it has been laid out once, the frame's own
// geometry stands in for it — still the pane, never the whole window.
func (l *Layout) contentPane(frame Frame) ui.Rect {
	c := ui.Current()
	width, height := float32(0), float32(0)
	if c != nil {
		// The pane is a fallback for the frame the canvas has not been laid
		// out in yet: the size is read once here, not followed.
		if size := c.Size().Get(); size.Width > 0 && size.Height > 0 {
			width, height = size.Width, size.Height
		}
	}
	canvas := l.canvas
	if frame.Page.Kind == PageHome {
		canvas = l.homeCanvas
	}
	var pane ui.Rect
	if canvas != nil {
		pane = canvas.Bounds()
	}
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

// tabStripTrailingInset is the window's right edge to the tab strip row's
// trailing edge: the theme's rule fed the title bar's report of the window
// buttons. The title-band inspector toggle and the strip row read this one
// value, so "the same right inset as the strip's trailing edge" is not two
// numbers that can drift.
func tabStripTrailingInset() float32 {
	c := ui.Current()
	return appearance.StripTrailingInset(c.TitleBar().Peek().Right)
}

// canvasScaffold is the chrome one canvas frame shares: the strip row, and the
// row the inspector sheet sits on beside the mode's own body. It exists so a
// mode body states where the strip and the sheet go instead of recomposing the
// band spec, the fill and the sheet's placement at each call site.
type canvasScaffold struct {
	l            *Layout
	frame        Frame
	band         chrome.Frame
	pane         ui.Rect
	dark         bool
	rightInset   float32
	outerSeam    float32
	trafficInset float32
	stripRight   float32
	sheetWidth   float32
	sheetSpan    float32
}

// seamPadding is the canvas's share of the seam between the page and the
// inspector sheet: it follows the sheet's animated width frame by frame, the
// way the padding did when the view ran every frame.
func (s canvasScaffold) seamPadding() style.Attr {
	if s.l.motion == nil {
		return style.PaddingRight(s.outerSeam)
	}
	motion := s.l.motion
	return style.PaddingRight(func() float32 {
		return PaneSeam / 2 * inspectorProgress(motion.sheet.Get(), s.sheetSpan)
	})
}

// cardRightInset is the card canvas's trailing padding: the window's inset
// while the sheet is closed, half the seam while it is open, and the whole
// travel follows the sheet's animated width.
func (s canvasScaffold) cardRightInset() style.Attr {
	closed := CanvasInset + s.band.Right
	if s.l.motion == nil {
		return style.PaddingRight(s.rightInset)
	}
	motion := s.l.motion
	return style.PaddingRight(func() float32 {
		return closed + (PaneSeam/2-closed)*inspectorProgress(motion.sheet.Get(), s.sheetSpan)
	})
}

// stripSpec is the strip's band whichever constructor places it.
func (s canvasScaffold) stripSpec(background style.Color, horizontal float32) chrome.Spec {
	return chrome.Spec{
		Leading: horizontal, Trailing: s.stripRight,
		Background: background, Drag: true, Center: true,
	}
}

// fillStrip fills a band with the strip's rows.
func (s canvasScaffold) fillStrip(row ui.Element) {
	row.Style(style.Width(style.Fill)).Children(func() {
		if s.l.ports.RenderTabs != nil {
			s.l.ports.RenderTabs()
			ui.Spacer()
		}
	})
}

// stripRow draws the strip at an explicit top: 0 when another band or the card
// above supplied the distance, or the mode's own line.
func (s canvasScaffold) stripRow(background style.Color, top, horizontal float32) {
	spec := s.stripSpec(background, horizontal)
	spec.Top = top
	s.fillStrip(s.band.Row(spec))
}

// stripOnRim draws the strip as the first surface on the window's top edge.
func (s canvasScaffold) stripOnRim(background style.Color, horizontal float32) {
	s.fillStrip(s.band.Rim(s.stripSpec(background, horizontal)))
}

// underBand places the mode's own content and the inspector sheet on one row
// under the band: the band is the window's chrome, so the sheet starts on its
// floor and the top-right of the window stays chrome — draggable, with the
// toggle's own place — instead of the sheet declaring the band as its content.
// A pane that wants the top space asks the band for it, as the sidebar's
// identity row does.
//
// top is the content line the mode starts on — the card's own canvas inset
// while the tabs sit on it, zero once the band is the window's — and the sheet
// takes the same line, so the pane and the page stand level.
func (s canvasScaffold) underBand(top float32, buildBody func()) {
	ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Padding(top, 0, 0, 0)).Children(func() {
		buildBody()
		s.l.renderInspector(s.frame, s.band, s.sheetWidth, s.sheetSpan)
	})
}

func (l *Layout) renderCanvas(frame Frame, panelWidth float32, pane ui.Rect, sheetProgress float32, band chrome.Frame, sheetWidth, sheetSpan float32) {
	if l.ports.RenderCanvas == nil {
		return
	}
	// The page's trailing inset is the window's while the page is the last
	// surface, and the seam's half while the inspector sits beside it: the
	// inspector gives the other half, so the air between the two sheets is
	// PaneSeam and the window edge still gets its own correction outside the
	// inspector. Both endpoints ride the sheet's animated width
	// (inspectorProgress), so the page's edge slides with the sheet instead of
	// jumping when it opens or closes.
	rightInset := CanvasInset + band.Right + (PaneSeam/2-(CanvasInset+band.Right))*sheetProgress
	// The flat sheet and the overview are their own window-edge surfaces, so
	// the closed inset is none of their business: they give up only the seam's
	// half, and only while the sheet is there.
	outerSeam := PaneSeam / 2 * sheetProgress
	// When the panel is folded away the canvas must leave room for the native
	// traffic lights; once it is open the sidebar itself owns that space.
	// Follow the panel's animated width instead of its target boolean so the
	// tab strip slides with the sidebar rather than jumping when it closes.
	trafficInset := HeaderInset(panelWidth, frame.PanelWidth)
	// The strip's trailing air is the window's right edge: the caption
	// buttons' margin that MyGo reports through TitleBar (macOS has none; its
	// lights are on the left, handled by HeaderInset), plus the title-band
	// inspector toggle's own width while the toggle stands in the strip, so
	// the last pill keeps its 12 DIP off the toggle's field. The sheet no
	// longer narrows the strip: it sits under the band, so the strip keeps the
	// window's whole width above it.
	stripRight := tabStripTrailingInset()
	if frame.InspectorTogglePlacement == InspectorToggleTitleBand {
		stripRight += panelToggleSize
	}
	// The strip and the row the sheet sits on are the same in every mode, so
	// they live on the scaffold; a mode body says where they go, not how.
	scaffold := canvasScaffold{
		l: l, frame: frame, band: band, pane: pane,
		dark:       currentTheme().Dark,
		rightInset: rightInset, outerSeam: outerSeam, trafficInset: trafficInset,
		stripRight: stripRight, sheetWidth: sheetWidth, sheetSpan: sheetSpan,
	}
	switch {
	case frame.Page.Kind == PageHome:
		l.renderHomeCanvas(scaffold)
	case frame.Page.Flat:
		l.renderFlatCanvas(scaffold)
	default:
		l.renderCardCanvas(scaffold)
	}
}

// renderHomeCanvas builds one canvas mode's body on the frame's band. The mode decides
// where its strip and its own surface go; the scaffold owns the strip row and
// the sheet's row, so the three bodies never recompose them.
func (l *Layout) renderHomeCanvas(s canvasScaffold) {
	frame := s.frame
	pane := s.pane
	trafficInset := s.trafficInset
	tabsRow, tabsRowOnRim, underBand := s.stripRow, s.stripOnRim, s.underBand
	// The overview draws the editor's own strip line, so a click that swaps
	// an overview for a note never moves the tabs: in the flat style the bar
	// sits at the canvas top, a strip outside the card is the centred canvas
	// band, and a strip on the card starts below the 8 DIP inset and the
	// card's 1 DIP border. Centring a shorter band here instead stepped
	// every pill 5 DIP up and left on each such click.
	top, horizontal := float32(0), trafficInset+CanvasInset
	onRim := false
	switch {
	case frame.Page.Flat:
		// The flat sheet is the window's own material and reaches its
		// edge; its band starts at 0 like the rest of that page.
		if frame.TabsOutside {
			horizontal = trafficInset
		}
	case !frame.TabsOutside:
		top = CanvasInset + appearance.CardBorderWidth
		horizontal = trafficInset + top
	default:
		// The overview draws the editor's strip line, and on a framed
		// overview that line starts at the window's rim exactly as the
		// editor's does.
		onRim = true
	}
	home := ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0))
	home.Children(func() {
		if onRim {
			tabsRowOnRim(style.Color{}, horizontal)
		} else {
			tabsRow(style.Color{}, top, horizontal)
		}
		underBand(0, func() {
			ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), s.seamPadding()).
				Ref(l.homeCanvas).Children(func() {
				l.ports.RenderCanvas(pane, frame.Page)
			})
		})
	})
	return
}

// renderFlatCanvas builds one canvas mode's body on the frame's band. The mode decides
// where its strip and its own surface go; the scaffold owns the strip row and
// the sheet's row, so the three bodies never recompose them.
func (l *Layout) renderFlatCanvas(s canvasScaffold) {
	frame := s.frame
	pane := s.pane
	theme := currentTheme()
	band := s.band
	stripRight := s.stripRight
	trafficInset := s.trafficInset
	tabsRow, underBand := s.stripRow, s.underBand
	if !frame.TabsOutside {
		// Tabs on the editor paper: the whole canvas is one continuous
		// sheet. The tab row must live *inside* the paper column, not
		// above it, or the window background shows as a grey band.
		outer := ui.Column().Key("shell-editor-canvas").Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0))
		outer.Children(func() {
			underBand(0, func() {
				ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), s.seamPadding()).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip), style.Background(appearance.Paper(theme.Dark))).Children(func() {
						band.Row(chrome.Spec{Leading: trafficInset + CanvasInset, Trailing: stripRight}).Children(func() {
							if l.ports.RenderTabs != nil {
								l.ports.RenderTabs()
								ui.Spacer()
							}
						})
						ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Ref(l.canvas).Children(func() {
							l.ports.RenderCanvas(pane, frame.Page)
							l.resizeHandle(frame, 0)
						})
					})
				})
			})
		})
		return
	}
	// Browser-like chrome strip above a flush editor. The active tab is
	// paper and sits on the strip's bottom edge, so it joins the editor;
	// history and document actions move into the editor's own header.
	outer := ui.Column().Key("shell-editor-canvas").Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0))
	outer.Children(func() {
		tabsRow(appearance.Chrome(theme.Dark), 0, trafficInset)
		underBand(0, func() {
			paper := ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), s.seamPadding(), style.Overflow(style.Clip), style.Background(appearance.Paper(theme.Dark)))
			if l.ports.DrawEditorJoin != nil {
				l.ports.DrawEditorJoin(paper, 0, appearance.Paper(theme.Dark), 0)
			}
			paper.Children(func() {
				band.Row(chrome.Spec{}).Style(style.Width(style.Fill)).Children(func() {
					if l.ports.RenderEditorHeader != nil {
						l.ports.RenderEditorHeader()
					}
				})
				ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Ref(l.canvas).Children(func() {
					l.ports.RenderCanvas(pane, frame.Page)
					l.resizeHandle(frame, 0)
				})
			})
		})
	})
	return
}

// renderCardCanvas builds one canvas mode's body on the frame's band. The mode decides
// where its strip and its own surface go; the scaffold owns the strip row and
// the sheet's row, so the three bodies never recompose them.
func (l *Layout) renderCardCanvas(s canvasScaffold) {
	frame := s.frame
	pane := s.pane
	theme := currentTheme()
	band := s.band
	stripRight := s.stripRight
	trafficInset := s.trafficInset
	tabsRowOnRim, underBand := s.stripOnRim, s.underBand
	// Card chrome. Tabs can sit inside the card or on the canvas above it.
	ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
		cardTopInset := CanvasInset
		if frame.TabsOutside {
			// The strip takes the canvas inset above the card with it, so the
			// active tab is centred between the window's edge and the card
			// instead of sitting high with the whole inset hanging below it.
			// The strip sits on the canvas, not in the card, so it carries the
			// canvas inset too: the first pill then stands on the same column
			// as the document header's first control, which is measured from
			// the card's edge. Without it the two columns sit eight apart.
			// The band starts at the frame's rim, the same correction the other
			// three edges of the window carry, so the strip reads as sitting
			// inside the frame rather than against it.
			tabsRowOnRim(style.Color{}, trafficInset+CanvasInset)
			// The one deliberate zero: the card takes no top inset of its own
			// here. The band above already ends on the frame's floor, so the
			// card starts on that same line and the sidebar's identity row and
			// the document header meet as one seam across the window. This is
			// the layout the card's own inset exists for; a card that started
			// lower would draw its header a band below the sidebar's.
			cardTopInset = 0
		}
		// The seam between the panel and the page is its own measure, not the
		// sum of two unrelated insets: each side gives half of PaneSeam, so the
		// seam stays what it was defined as when either side's padding changes
		// for another reason. The card's outer edge takes the frame's
		// correction once, through the frame value, on the right and bottom.
		underBand(cardTopInset, func() {
			ui.Row().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0),
				style.PaddingTop(0), s.cardRightInset(), style.PaddingBottom(CanvasInset+band.Bottom), style.PaddingLeft(cardSeat)).Children(func() {
				// The card itself does not clip: the join paints on its
				// background, under the content, and a card that clipped would
				// paint its own outline over that join at the end. The content
				// keeps the same rounded box through an inner clip, inset by the
				// outline's width.
				card := appearance.DressCard(ui.Column().Key("shell-editor-card").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(appearance.CardRadius)), theme.Dark)
				// The join's open stroke and the card's outline are one line, so
				// both take PaperBorder. Only the top span is skipped; the join
				// strokes it with the tab's sides.
				card.Style(style.BorderColor(appearance.PaperBorder(theme.Dark)))
				if l.ports.DrawEditorJoin != nil {
					l.ports.DrawEditorJoin(card, appearance.CardBorderWidth, appearance.Paper(theme.Dark), appearance.CardRadius)
				}
				card.Children(func() {
					content := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip), style.Radius(appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth)))
					content.Children(func() {
						if !frame.TabsOutside {
							band.Row(chrome.Spec{Leading: trafficInset, Trailing: stripRight, Drag: true}).Children(func() {
								if l.ports.RenderTabs != nil {
									l.ports.RenderTabs()
									ui.Spacer()
								}
							})
						}
						ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Ref(l.canvas).Children(func() {
							l.ports.RenderCanvas(pane, frame.Page)
						})
					})
				})
			})
		})
	})
}

// renderInspector places the optional right-hand pane beside the page. It is
// a sheet of the same family as the editor card, not a wall against the
// window's edge: the canvas gives up half the seam, the inspector gives the
// other half, and the window's own inset stays outside both. The pane starts
// on the line the page starts on, never over the chrome band.
//
// The width is the sheet's animated one (inspectorSheet), the panel's mirror:
// the dressed sheet is one fixed-width column the width reveals, the panel's
// fixed-width content read the other way, and the opacity is the panel's own
// ratio of revealed width. The reveal runs from the window's trailing edge:
// the sheet's content stands on its animated leading edge, the only edge a
// child of the column can stand on, so the sheet arrives from the window's
// rim instead of uncovering in place.
//
// The column is built every frame, shut or not, as the sidebar's is: the width
// alone decides what shows, and the feature composes only while there is a
// width to show it in. The state that says "open" is not a second width: a
// frame that applied it before the motion had begun used to draw the feature
// bare beside the canvas, a full card at the window's edge for one frame
// before the slide started — the flash. The same rule keeps the card through
// a close: the feature is asked for its content until its sheet is gone,
// exactly as the sidebar is during the fold.
func (l *Layout) renderInspector(frame Frame, band chrome.Frame, sheetWidth, full float32) {
	if l.ports.RenderInspector == nil {
		return
	}
	motion := l.motion
	if motion == nil {
		return
	}
	// The column is always there, shut or not: the animated width alone decides
	// what shows, and the feature composes only while there is a width to show
	// it in. 1.0 binds the width and the opacity to the animated value, so the
	// reveal keeps moving without rebuilding the sheet.
	sheet := ui.Column().Key("shell-inspector").Style(
		style.NoShrink(true), style.Height(style.Fill), style.Overflow(style.Clip),
		style.Width(func() float32 { return max(motion.sheet.Get(), 0) }),
	)
	sheet.Children(func() {
		ui.Show(func() bool { return motion.sheet.Get() > 0.5 }, func() {
			ui.Column().Style(
				style.Width(full), style.Height(style.Fill),
				style.Padding(0, CanvasInset+band.Right, CanvasInset+band.Left, PaneSeam/2),
				style.Opacity(func() float32 { return min(motion.sheet.Get()/positive(full, 1), 1) }),
			).Children(func() {
				l.ports.RenderInspector()
			})
		})
	})
}

func (l *Layout) renderPanelToggle(frame Frame, motion *layoutMotion, band chrome.Frame) {
	icon, label := frame.PanelToggleIcon, frame.PanelToggleLabel
	if label == "" || icon == nil {
		return
	}
	tooltip := frame.PanelToggleHint
	if tooltip == "" {
		tooltip = label
	}
	// The x is a function of the sidebar's own trailing edge and the panel's
	// animated width, not a second animation or a branch on PanelOpen: both
	// directions travel the same path.
	// Keep the panel toggle on the titlebar centre line in every canvas mode.
	// It used to sit at 18 in card/home and at 9 in flat, so the icon shifted
	// down whenever the home overview or a card was shown.
	// The strip's own centre line, correction included, so the toggle shares the
	// tabs' axis rather than the raw title bar's: the 36 DIP block sits 6..42 in
	// the 2..46 band, its centre still 24.
	top := band.CentreTop(panelToggleSize)
	panelToggleButton("shell-panel-toggle", label, tooltip, icon, func() {
		live := l.currentFrame()
		l.revealPanel(panelTargetFor(!live.PanelOpen, live.PanelWidth))
		if l.ports.Dispatch != nil {
			l.ports.Dispatch(Action{Kind: TogglePanel, PanelOpen: !live.PanelOpen, PanelWidth: live.PanelWidth, Surface: live.Surface})
		}
	}, func(button ui.Element) {
		// The button is the hit box and the visual box; the icon only paints in
		// it, so the pointer target is exactly the square the user sees.
		button.Style(
			style.Position(style.Absolute), style.Top(top),
			style.Left(func() float32 {
				return panelToggleX(motion.panel.Get(), l.currentFrame().PanelWidth, collapsedPanelToggleX)
			}),
		)
	})
}

// InspectorToggleOptions is what the right-hand toggle needs from the app:
// its accessible name, the state-dependent tooltip, the mirrored mark, and the
// one action it performs. The control itself is the left toggle mirrored, so
// both placements draw through the same button.
type InspectorToggleOptions struct {
	Label   string
	Hint    string
	Icon    *ui.SVG
	OnClick func()
}

// RenderInspectorToggle draws the inspector toggle in the current row: the
// page header's right cluster calls it through its chrome slot. The title-band
// placement is positioned by the shell itself; both go through the same
// geometry and ink below.
func RenderInspectorToggle(o InspectorToggleOptions) ui.Element {
	return renderInspectorToggle(o, nil)
}

// renderInspectorToggle is the shared body. place, when set, runs before the
// children so an absolute placement sees the same button the row would.
func renderInspectorToggle(o InspectorToggleOptions, place func(ui.Element)) ui.Element {
	if o.Label == "" || o.Icon == nil {
		return ui.Element{}
	}
	tooltip := o.Hint
	if tooltip == "" {
		tooltip = o.Label
	}
	return panelToggleButton("shell-inspector-toggle", o.Label, tooltip, o.Icon, o.OnClick, place)
}

// renderInspectorToggleAtTitleBand is placement A: the band's right end, on
// the tab strip's trailing inset. The glyph is not moved to a column of its
// own; the box's trailing edge is the strip row's edge, so the control is the
// same 36 DIP block at the same 24 DIP axis as the left toggle, only on the
// other side of the window.
func (l *Layout) renderInspectorToggleAtTitleBand(frame Frame, band chrome.Frame) {
	if frame.InspectorTogglePlacement != InspectorToggleTitleBand {
		return
	}
	if frame.InspectorToggleLabel == "" || frame.InspectorToggleIcon == nil {
		return
	}
	// The title band's centre line, exactly the left toggle's: the 36 DIP block
	// sits in the 44 DIP band on the frame's rim, so its top is the band's inset
	// plus half the band minus half the block. The right edge is the strip
	// row's own trailing inset, which is 8 DIP on macOS and the caption
	// buttons' margin on Windows and Linux.
	top := band.CentreTop(panelToggleSize)
	right := tabStripTrailingInset()
	renderInspectorToggle(InspectorToggleOptions{
		Label: frame.InspectorToggleLabel,
		Hint:  frame.InspectorToggleHint,
		Icon:  frame.InspectorToggleIcon,
		OnClick: func() {
			if l.ports.Dispatch != nil {
				l.ports.Dispatch(Action{Kind: ToggleInspector})
			}
			l.revealInspector()
		},
	}, func(button ui.Element) {
		button.Style(style.Position(style.Absolute), style.Right(right), style.Top(top))
	})
}

// panelToggleButton is the one control the two toggles share: 36 DIP hit and
// visual box, r16, an 18 DIP glyph, and the theme's ControlInk ladder. The
// left toggle adds its travelling x; the right one is placed by its band or
// row. Sharing the body is what makes "mirrored" a fact rather than a claim.
func panelToggleButton(key, label, tooltip string, icon *ui.SVG, onClick func(), place func(ui.Element)) ui.Element {
	dark := currentTheme().Dark
	// The ink follows the pointer through an animated value of its own: 1.0
	// animates the value, and the icon's color is the binding that shows it.
	ink := ui.NewAnimated(0, grip.InkMotion)
	button := ui.ButtonBase().Key(key).Style(
		style.Width(panelToggleSize), style.Height(panelToggleSize), style.Padding(0), style.Radius(panelToggleRadius),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
	).Label(label).Tooltip(tooltip).OnHover(func(in bool) {
		if in {
			ink.Set(1)
		} else {
			ink.Set(0)
		}
	})
	if place != nil {
		place(button)
	}
	if onClick != nil {
		button.OnClick(onClick)
	}
	button.Children(func() {
		ui.Icon(icon).Style(
			style.Width(panelToggleGlyph), style.Height(panelToggleGlyph),
			style.TextColor(func() style.Color { return appearance.ControlInk(dark, ink.Get()) }),
		)
	})
	return button
}

func (l *Layout) applyTheme(frame Frame) {
	c := ui.Current()
	systemDark := currentTheme().Dark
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
	t := *currentTheme()
	if dark {
		t.Dark = true
		t.Background, t.Surface = style.Hex("#1f1f1f"), style.Hex("#252525")
		t.SurfaceHover, t.SurfacePressed = style.RGBA(255, 255, 255, 0.07), style.RGBA(255, 255, 255, 0.12)
		t.Border, t.Text, t.TextMuted = style.RGBA(255, 255, 255, 0.07), style.Hex("#ededed"), appearance.TextMuted(true)
	} else {
		t.Dark = false
		t.Background, t.Surface = style.Hex("#ffffff"), style.Hex("#f3f3f6")
		t.SurfaceHover, t.SurfacePressed = style.RGBA(0, 0, 0, 0.045), style.RGBA(0, 0, 0, 0.08)
		t.Border, t.Text, t.TextMuted = style.RGBA(0, 0, 0, 0.07), style.Hex("#1d1d1f"), appearance.TextMuted(false)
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
func WindowBackground(dark bool) style.Color {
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

const (
	gripRestWidth   float32 = 2
	gripRestHeight  float32 = 8
	gripHoverWidth  float32 = 3
	gripHoverHeight float32 = 40
	gripHeldWidth   float32 = 4
	gripHeldHeight  float32 = 56
)

// gripSpring is the hold's size motion: the capsule opens with a little bounce
// and settles back the same way, as the pre-1.0 element-keyed animation did.
var gripSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.16}}

// gripSize moves the capsule to a target: landed at once for a hover, sprung
// for a hold.
func (l *Layout) gripSize(width, height float32, spring bool) {
	m := l.motion
	if m == nil {
		return
	}
	if spring {
		m.gripW.Set(width)
		m.gripH.Set(height)
		return
	}
	m.gripW.Jump(width)
	m.gripH.Jump(height)
}

func (l *Layout) resizeHandle(frame Frame, left float32) {
	handle := ui.Box().Key("shell-panel-resize").Style(
		style.Position(style.Absolute), style.Left(left), style.Top(max(frame.PanelResizeTop, 0)),
		style.Bottom(0), style.Width(12), style.Cursor(style.CursorResizeEW),
		style.Direction(style.Vertical), style.Align(style.Center),
	).Label("调整面板宽度")
	m := l.motion
	if m != nil {
		// The grip's look follows the pointer and the press through signals:
		// 1.0 has no Hovered, Pressed or Dragged polls left.
		handle.OnHover(func(in bool) {
			m.gripHover.Set(in)
			if m.gripHeld.Peek() {
				return
			}
			if in {
				l.gripSize(gripHoverWidth, gripHoverHeight, false)
			} else {
				l.gripSize(gripRestWidth, gripRestHeight, false)
			}
		})
	}
	handle.OnPointer(func(ev ui.PointerEvent) { l.resizePointer(l.currentFrame(), ev) })
	handle.Children(func() {
		ui.Box().Style(style.Grow(0.9))
		held := func() bool { return m != nil && m.gripHeld.Get() }
		hovered := func() bool { return m != nil && m.gripHover.Get() }
		// The grip's ink: held is louder than a hover, and pulling a folded
		// panel out keeps its own opacity rather than the ramp's.
		gripInk := func() style.Color {
			color := style.Palette.TextMuted
			opacity := float32(0)
			switch {
			case held():
				color, opacity = style.Palette.Text, grip.Alpha(grip.Held)
				if !l.dragOpen {
					opacity = 0.95
				}
			case hovered():
				color, opacity = style.Palette.TextMuted, grip.Alpha(grip.Hover)
			}
			return color.Alpha(opacity)
		}
		ui.Box().Key("shell-panel-grip").Label("侧栏把手").Style(
			style.Radius(2),
			style.Width(func() float32 {
				if m == nil {
					return gripRestWidth
				}
				return m.gripW.Get()
			}),
			style.Height(func() float32 {
				if m == nil {
					return gripRestHeight
				}
				return m.gripH.Get()
			}),
			style.Background(func() style.Color { return gripInk() }),
		)
		ui.Box().Style(style.Grow(1.1))
	})
}

// resizePointer is the panel drag's state machine over the pointer's events:
// a press begins the drag, the moves widen or fold the panel and dispatch the
// geometry, and the release settles it. It replaced the per-frame Dragged
// poll of the pre-1.0 API.
func (l *Layout) resizePointer(frame Frame, ev ui.PointerEvent) {
	m := l.motion
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if ev.Clicks == 2 {
			if l.ports.Dispatch != nil {
				width := frame.PanelWidth
				if width <= 0 {
					width = 248
				}
				l.ports.Dispatch(Action{Kind: PanelGeometryChanged, PanelOpen: true, PanelWidth: width, Surface: frame.Surface})
			}
			return
		}
		if m != nil {
			m.gripHeld.Set(true)
		}
		l.gripSize(gripHeldWidth, gripHeldHeight, true)
		l.dragging = true
		l.dragWidth = 0
		l.dragOpen = frame.PanelOpen
		if frame.PanelOpen {
			l.dragWidth = frame.PanelWidth
		}
		l.dragX = ev.Window.X
	case ui.PointerMove:
		if !l.dragging {
			return
		}
		dx := ev.Window.X - l.dragX
		l.dragX = ev.Window.X
		l.panelDirect = true
		if l.awaitingFinalEdge {
			if ev.Window.X >= frame.PanelWidth {
				l.awaitingFinalEdge = false
				l.dragWidth = frame.PanelWidth
				l.dragOpen = true
				l.panelTransition = false
				l.panelDirect = true
				if m != nil {
					m.panel.Animate(frame.PanelWidth, panelRevealAnimation)
				}
			}
			return
		}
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
			if m != nil {
				m.panel.Jump(width)
			}
			if l.ports.Dispatch != nil {
				l.ports.Dispatch(Action{Kind: PanelGeometryChanged, PanelOpen: l.dragOpen, PanelWidth: width, Surface: frame.Surface})
			}
		} else {
			if m != nil {
				m.panel.Jump(0)
			}
			if l.ports.Dispatch != nil {
				l.ports.Dispatch(Action{Kind: PanelGeometryChanged, PanelOpen: false, PanelWidth: frame.PanelWidth, Surface: frame.Surface})
			}
		}
	case ui.PointerRelease, ui.PointerCancel:
		if m != nil {
			m.gripHeld.Set(false)
		}
		if m != nil && m.gripHover.Peek() {
			l.gripSize(gripHoverWidth, gripHoverHeight, false)
		} else {
			l.gripSize(gripRestWidth, gripRestHeight, true)
		}
		if l.dragging {
			l.dragging, l.awaitingFinalEdge = false, false
			l.dragWidth = 0
			l.dragOpen = false
			if !l.panelTransition {
				l.panelDirect = false
			}
		}
	}
}

// chromeLayout is the title-band geometry the framework slots use. It reads
// the frame and the animated panel/sheet widths, so slots follow a reveal
// without rebuilding the shell.
func (l *Layout) chromeLayout(frame Frame, motion *layoutMotion) layout.Output {
	c := ui.Current()
	if c == nil || motion == nil {
		return layout.Output{}
	}
	size := c.Size().Get()
	inspector := l.ports.InspectorOpen != nil && l.ports.InspectorOpen()
	return layout.Compute(layout.Input{
		WindowW: size.Width, WindowH: size.Height,
		Bar: c.TitleBar().Peek(), BandMin: appearance.ChromeBand,
		PanelOpen: frame.PanelOpen, PanelReveal: motion.panel.Peek(),
		LeadingSidebarWidth:  motion.panel.Peek(),
		TrailingSidebarWidth: motion.sheet.Peek(),
		TabsInside:           !frame.TabsOutside,
		TabHeight:            TabsHeight, TabGap: 8, CanvasInset: CanvasInset,
		InspectorOpen: inspector, InspectorToggleWidth: appearance.ToggleSize,
	})
}

// PanelToggleContent is the title-band slot's toggle button. The slot owns
// placement; this function only builds the control and its ink.
type PanelToggleContent struct {
	Label   string
	Tooltip string
	Icon    *ui.SVG
	OnClick func()
}

// RenderPanelToggleContent builds the left sidebar toggle without placing it.
func RenderPanelToggleContent(o PanelToggleContent) ui.Element {
	return panelToggleButton("shell-panel-toggle", o.Label, o.Tooltip, o.Icon, o.OnClick, nil)
}
