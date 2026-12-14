package workbench

import (
	chromehost "github.com/wheregrassdreams/tarn/internal/shell/chrome"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	"github.com/wheregrassdreams/tarn/internal/ui/band"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
)

// The panel toggle wears the tabs' 36 DIP block, centred on the title band's
// 24 DIP axis. Its open inset is a column of the sidebar's own, not a number:
// a row's content ends sidebarRowContentInset from the sidebar's trailing
// edge, and the glyph — not the box — has to end on that column. The inset
// that leaves is chromeToggleInset (chrome_host.go), which both the band slot
// and the app's declared slot width read; the folded dock is the band's own
// leading zone, so no second number describes it.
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

// Surface identifies the workbench surface currently hosted in the context
// panel. Feature policy remains with the provider of the surface renderer.
type Surface uint8

const (
	SurfaceFiles Surface = iota
	SurfaceOutline
	SurfaceSearch
	SurfaceAgent
)

// Mode is what the main area is this frame: an editor's page or the
// collection overview. It is decided once, by the application, from the same
// state that decides the content, and handed to the shell; the shell only
// dresses it. There is deliberately no second predicate for the chrome to
// drift away from: the shell reads Main for the layout, and passes that same
// value to the canvas renderer, which switches on it instead of re-reading
// home.visible, root or the image document.
type Mode uint8

const (
	// Document is a page of content a reader can type in or look at: a note,
	// the untitled blank note a window opens on when no vault exists, and an
	// image tab. The editor always owns paper; Flat chooses whether that paper
	// is the floating card or the flat sheet.
	Document Mode = iota
	// Overview is the collection overview drawn on the window material. It is
	// the only cardless kind, and it is chosen only when the overview is the
	// content: a vault is open, no image document is showing, and the window is
	// on home.
	Overview
)

// MainSurface is the whole main-area decision for one frame: its kind, and whether
// the flat style dresses it. One value is built by the application and read by
// both the chrome and the content, so they cannot disagree.
type MainSurface struct {
	Kind Mode
	// Flat is a dressing, not a second kind: the surface is still an editor's page
	// (or the overview) and keeps its content; only the paper becomes the
	// full-bleed flat sheet instead of the floating card.
	Flat bool
}

type Frame struct {
	// Main is the one value the chrome and the content share. See MainSurface:
	// the shell must not derive a canvas kind of its own.
	Main MainSurface
	// TabsOutside draws the tab strip as separate chrome above the editor
	// instead of keeping it on the editor surface/card.
	TabsOutside      bool
	WindowBlur       bool
	WindowOpacity    float32
	Background       style.Color
	Vibrant          bool
	HideMouseCursor  bool
	CursorUntil      time.Time
	Window           *mygo.Window
	PanelToggleLabel string
	PanelToggleHint  string
	PanelToggleIcon  *ui.SVG
	// PanelToggleHintOpen and PanelToggleIconOpen are the open state's halves.
	// The band's slot reads the sidebar host's open flag and swaps them, so the
	// control turns with the host without the view rebuilding; when they are
	// nil the closed pair is used for both states.
	PanelToggleHintOpen string
	PanelToggleIconOpen *ui.SVG
	// InspectorTogglePlacement switches the right-hand control between the
	// window's title band and the main header. The shell draws only the title
	// band one; the header placement is handed to the editor header through
	// HeaderModel.InspectorToggle. The app owns the one switch, so neither
	// placement changes any layout maths below this line.
	InspectorTogglePlacement InspectorTogglePlacement
	InspectorToggleLabel     string
	InspectorToggleHint      string
	InspectorToggleIcon      *ui.SVG
	// InspectorWidth is the sheet card's own width, the properties feature's
	// SheetWidth. The shell composes the sheet's whole animated span from it
	// (the seam's half and the window's inset around the card).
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
	// InspectorToggleMainHeader puts it in the document header's right
	// cluster, immediately left of the info and overflow controls.
	InspectorToggleMainHeader
)

type ActionKind uint8

const (
	PanelGeometryChanged ActionKind = iota + 1
	SelectSurface
	OpenSettings
	ToggleInspector
)

type Action struct {
	Kind       ActionKind
	PanelOpen  bool
	PanelWidth float32
	Surface    Surface
}

// ComposerPorts are the complete shell-to-application boundary for composing a
// frame. The shell positions surfaces and owns the panel resize gesture; the
// root supplies surface renderers and applies resulting geometry actions.
type ComposerPorts struct {
	Frame          func() Frame
	RenderPanel    func(Surface)
	RenderTabs     func()
	DrawEditorJoin func(ui.Element, float32, style.Color, float32)
	RenderCanvas   func(ui.Rect, MainSurface)
	// ContentBounds reports the content column the features were built in after
	// layout: the canvas inside the card's tabs and seams. It is the rect the
	// application keeps as its content/pane bookkeeping, distinct from the
	// content pane the renderers receive (layout.Output.PaneArea).
	ContentBounds   func(ui.Rect)
	RenderInspector func()
	// InspectorOpen reports whether the optional right-hand pane is showing.
	// The canvas gives up the seam's half only while it is, so the content keeps
	// its full inset when there is no inspector to sit beside.
	InspectorOpen   func() bool
	ToggleInspector func()
	// InspectorPlacement is where the app puts the right toggle this frame.
	// It is read live because an experiment can move the control at run time;
	// nil reads the frame's own field.
	InspectorPlacement func() InspectorTogglePlacement
	RenderOverlays     func(ui.Rect)
	// Chrome is the window's retained title-band host. A composition that
	// already made one passes it in; a bare composer resolves its own in
	// NewComposer.
	Chrome *chromehost.Host
	// Sidebar configures the window's one sidebar host. Its OnChange is set
	// here, so a completed gesture reaches Dispatch exactly once.
	Sidebar      sidebarhost.Config
	ObserveInput func(ui.InputEvent)
	Dispatch     func(Action)
}

type Composer struct {
	ports ComposerPorts
	// sidebar owns this window's open/width/reveal/surface and the divider
	// drag. The composer only computes rects from the widths it reports.
	sidebar *sidebarhost.Host
	// chrome is the window's retained title band: the one place the band's
	// geometry, the toggle slots and the strip rect come from.
	chrome *chromehost.Host
	// frame is the frame the last view run built. The band's readers and slot
	// bodies read this snapshot rather than calling the app's Frame again from
	// a reveal frame: the band follows the widths, not the whole frame, and a
	// reader must not have side effects on the application.
	frame Frame
	// themeMode and accentID are the theme the shell last applied, so a frame
	// that asks for the same one does not reset the root again.
	themeMode  uint8
	accentID   string
	themeReady bool
	// inspectorOpen and inspectorSynced are the application's last reported
	// inspector state. The host owns the trailing column; this only applies an
	// external edge (the feature opened or closed), never reasserts an
	// unchanged value over a gesture the host already handled.
	inspectorOpen   bool
	inspectorSynced bool
}

func NewComposer(ports ComposerPorts) *Composer {
	cfg := ports.Sidebar
	if cfg.Leading == (sidebarhost.Limits{}) && cfg.Trailing == (sidebarhost.Limits{}) &&
		cfg.Default == (sidebarhost.Persisted{}) {
		// A composer that configures no sidebar has no panel: the application
		// always passes its window's config, and a bare Composer is the frame
		// without features (the canvas, the band, the inspector).
		cfg.Default = sidebarhost.Persisted{Open: false, Width: 248}
	}
	notify := cfg.OnChange
	cfg.OnChange = func(side sidebarhost.Side, state sidebarhost.State) {
		// Only the leading sidebar is persisted by the application; a trailing
		// gesture is the inspector's own and must not overwrite that
		// preference.
		if side != sidebarhost.Leading {
			return
		}
		if notify != nil {
			notify(side, state)
		}
		if ports.Dispatch == nil {
			return
		}
		// One change per gesture: the drag's moves never reach here.
		ports.Dispatch(Action{
			Kind: PanelGeometryChanged, PanelOpen: state.Open, PanelWidth: state.Width,
		})
	}
	l := &Composer{ports: ports}
	l.sidebar = sidebarhost.New(cfg)
	return l
}

func (l *Composer) Render() {
	c := ui.Current()
	if l == nil || c == nil || l.ports.Frame == nil {
		return
	}
	frame := l.ports.Frame()
	l.frame = frame
	if l.chrome == nil {
		// No application host was attached: a bare fixture resolves the same
		// readers for itself. A window's app calls SetChrome before its first
		// Render, so this is the test and bare-composition path.
		l.SetChrome(newComposerChrome(l))
	}
	l.applyTheme(frame)
	row := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill))
	// The window's real scale is a property of its painter, so this is the
	// once-per-frame place that can hand it to the shared decode policy. A
	// change asks for one more frame: the next build asks for pictures at the
	// new density, and the content keeps drawing the last bitmaps meanwhile. An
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
	// The sidebar fits the window on the first build and creates its animated
	// reveal there: NewAnimated belongs to the window whose view is running,
	// so this is the one place that may make it. Everything below reads the
	// host's widths; nothing keeps a second target of its own.
	windowW := c.Size().Get().Width
	l.sidebar.Fit(windowW)
	// The frame's rim geometry is read once per frame: every band and inset
	// below takes its distance from this value, so a change to the correction
	// or the band height moves all of them together.
	frameBand := band.Window()
	// The inspector is the trailing sidebar. Its host owns open, width and the
	// reveal; the application's feature state only says whether it is open, and
	// the column's width is layout's content-layer InspectorColumn: the card, the
	// content's half of the seam and the window insets it sits in. The host call
	// is idempotent, so a settled state costs a comparison and starts no
	// motion.
	inspectorSpan := layout.InspectorColumnWidth(
		frame.InspectorWidth, appearance.CanvasInset, layout.DefaultSeam, frameBand.Right)
	l.sidebar.SetRestWidth(sidebarhost.Trailing, inspectorSpan)
	l.followInspectorOpen()
	// The band's geometry is the host's, and it is read here without tracking:
	// the content this frame places must not be remade per reveal frame. The
	// host's own Render follows the readers that move the band, so the toggles
	// and the strip still track a resize or a fold; only this composition
	// reads the numbers once. The sidebar and inspector are placed from it.
	out := ui.Untrack(func() layout.Output { return l.chrome.Geometry() })
	// The canvas and the overlays each compose in their own scope
	// (followPane): they hand the features the pane of the frame they build
	// in, so a resize moves those rects on its own frame and a canvas that
	// appears or gives up the inspector's column is never a frame behind.
	row.Children(func() {
		l.renderSidebar(frame, out)
		l.renderCanvas(frame, frameBand, out)
		l.renderInspector(frameBand, out)
	})
	// One retained band: the background, the drag regions, both toggles and the
	// strip. It is drawn after the content because it is chrome above every
	// surface; with the tabs in the band the content starts on its floor, and
	// with them docked in the main header it contributes only the toggles.
	l.renderChromeBand(out)
	if l.ports.RenderOverlays != nil {
		l.followPane(out, func(live layout.Output) {
			l.ports.RenderOverlays(l.contentPane(live))
		})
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

// followInspectorOpen applies the application's inspector edge to the trailing
// host. The port is read as a binding, not once in the view body: the composer
// body runs when the window is made, so a feature that opens or closes the pane
// later has to reach the host on its own. Everything downstream — the sheet's
// column, the canvas's half of the seam and the band's reserve — follows the
// host's reveal, so this is the only place the edge is applied. A port that
// reads no signal (the application keeps plain state and drives its own toggles
// through the host) leaves this a once-run effect, which is harmless: SetOpen
// is idempotent and an unchanged edge starts no motion.
func (l *Composer) followInspectorOpen() {
	if l == nil || l.sidebar == nil || l.ports.InspectorOpen == nil {
		return
	}
	ui.Watch(l.ports.InspectorOpen, func(open bool, _ bool) {
		if l.inspectorSynced && open == l.inspectorOpen {
			return
		}
		l.inspectorOpen, l.inspectorSynced = open, true
		l.sidebar.SetOpen(sidebarhost.Trailing, open)
	})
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
func (l *Composer) currentFrame() Frame {
	if l.ports.Frame == nil {
		return Frame{}
	}
	return l.ports.Frame()
}

// bandFrame is the frame the band reads: the last view run's snapshot, so a
// reveal frame re-places the toggles without asking the app for a new frame.
func (l *Composer) bandFrame() Frame {
	if l == nil {
		return Frame{}
	}
	return l.frame
}

// inspectorPlacement is where the app puts the right toggle now: the live port
// when the composition supplies one, else the frame snapshot the band read.
func (l *Composer) inspectorPlacement() InspectorTogglePlacement {
	if l == nil {
		return 0
	}
	if l.ports.InspectorPlacement != nil {
		return l.ports.InspectorPlacement()
	}
	return l.bandFrame().InspectorTogglePlacement
}

// TogglePanel flips this window's leading sidebar, starting its reveal from
// where it is now. The host owns the state; the application only persists the
// change it reports.
func (l *Composer) TogglePanel() {
	if l == nil || l.sidebar == nil {
		return
	}
	l.sidebar.Toggle(sidebarhost.Leading)
}

// SidebarHost is the window's sidebar model, for the application's chrome
// slots and for tests that ask it for a state instead of a frame's copy.
func (l *Composer) SidebarHost() *sidebarhost.Host {
	if l == nil {
		return nil
	}
	return l.sidebar
}

// renderSidebar draws the leading sidebar through the host: the host owns the
// animated width, the surface and the divider, the workbench supplies the
// background the sidebar sits on and asks the host which renderer to run.
func (l *Composer) renderSidebar(frame Frame, out layout.Output) {
	if l.sidebar == nil {
		return
	}
	background := appearance.Canvas(currentTheme().Dark)
	if frame.WindowBlur {
		background = style.Transparent
	}
	surface := SurfaceFiles
	if current, ok := l.sidebar.Surface(sidebarhost.Leading).(Surface); ok {
		surface = current
	}
	l.sidebar.Render(sidebarhost.Leading, out, func(contract.Frame) {
		ui.Column().Style(
			style.Width(style.Fill), style.Height(style.Fill), style.Background(background),
		).Children(func() {
			if l.ports.RenderPanel != nil {
				l.ports.RenderPanel(surface)
			}
		})
	})
}

// renderInspector draws the optional right-hand pane as the trailing sidebar:
// the host owns its open flag, width, reveal and divider, exactly as it owns
// the leading panel's. The card keeps the properties feature's own width and
// insets; the host's column reveals it from the window's rim, so a close as
// well as an open keeps composing the feature until its sheet is gone.
func (l *Composer) renderInspector(frameBand band.Frame, out layout.Output) {
	if l.sidebar == nil || l.ports.RenderInspector == nil {
		return
	}
	floor := appearance.FrameInsets().Top + out.BandHeight
	l.sidebar.Render(sidebarhost.Trailing, out, func(f contract.Frame) {
		ui.Column().Style(
			style.Width(func() float32 { return f.Width.Get() }),
			style.Height(style.Fill),
			style.Padding(floor, appearance.CanvasInset+frameBand.Right, appearance.CanvasInset+frameBand.Bottom, layout.DefaultSeam/2),
		).Children(func() {
			l.ports.RenderInspector()
		})
	})
}

// inspectorReveal is the trailing sidebar's animated width as the canvas's
// padding binding reads it. The host owns the value; the composer keeps none.
func (l *Composer) inspectorReveal() ui.Reader[float32] {
	if l == nil || l.sidebar == nil {
		return fixedReader[float32]{}
	}
	return l.sidebar.Width(sidebarhost.Trailing)
}

// fixedReader is a reader with one value: the bare-composition fallback.
type fixedReader[T any] struct{ value T }

func (r fixedReader[T]) Get() T  { return r.value }
func (r fixedReader[T]) Peek() T { return r.value }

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
// main header's right cluster calls it through its chrome slot. The title-band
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

func (l *Composer) applyTheme(frame Frame) {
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

func clamp(value, minValue, maxValue float32) float32 {
	return min(max(value, minValue), maxValue)
}
