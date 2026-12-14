// Package settings owns the preferences feature: the feature host, dialog-local
// navigation state, the view model with typed actions and rendering, and the
// native preference adapter. The App supplies current values and routes typed
// preference requests; it never hands this package its private state.
package settings

import (
	"errors"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	applicationagent "github.com/wheregrassdreams/tarn/agent"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/i18n"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// ---- Accent presets ----

// LocalizedAccentName projects the display label for an accent preset.
func LocalizedAccentName(id string) string {
	switch id {
	case "orange":
		return i18n.AccentOrange()
	case "yellow":
		return i18n.AccentYellow()
	case "green":
		return i18n.AccentGreen()
	case "blue":
		return i18n.AccentBlue()
	case "purple":
		return i18n.AccentPurple()
	case "pink":
		return i18n.AccentPink()
	default:
		return i18n.AccentRed()
	}
}

// ---- Host ----

// SnapshotPort supplies current preference and assistant-service values for
// projection. The feature retains only its local page, scroll, and dialog state.
type SnapshotPort func() ViewModel

// ActionPort routes a typed preference or assistant request to the root-owned
// application/service adapters.
type ActionPort func(Action)

type Ports struct {
	Snapshot SnapshotPort
	Dispatch ActionPort
	Native   *NativeAdapter
}

// Controller owns settings navigation and rendering while the root provides current
// values and routes preference/API requests through narrow typed ports.
type Controller struct {
	controller *controller
	ports      Ports
}

func NewController(ports Ports) *Controller {
	return &Controller{controller: newController(), ports: ports}
}

// NewNativeHost builds the settings feature with its application config and
// MyGo preference adapter. The adapter owns persisted settings; the window
// only holds the feature Host and routes typed user actions to it.
func NewNativeHost(ports NativePorts) *Controller {
	return NewController(Ports{Native: NewNativeAdapter(ports)})
}

func (h *Controller) OpenAt(section Section) {
	if h != nil {
		h.ensureController().OpenAt(section)
	}
}

func (h *Controller) Close() {
	if h != nil {
		h.ensureController().Close()
	}
}

func (h *Controller) IsOpen() bool {
	return h != nil && h.controller != nil && h.controller.IsOpen()
}

func (h *Controller) Section() Section {
	if h == nil || h.controller == nil {
		return AppearanceSection
	}
	return h.controller.Section()
}

func (h *Controller) SetSection(section Section) {
	if h != nil {
		h.ensureController().SetSection(section)
	}
}

func (h *Controller) SetScrollOffset(y float32) {
	if h != nil {
		h.ensureController().SetScrollOffset(y)
	}
}

func (h *Controller) ScrollOffset() float32 {
	if h == nil || h.controller == nil {
		return 0
	}
	return h.controller.ScrollOffset()
}

// Dispatch consumes local navigation and close actions; all preference and
// assistant requests are forwarded as typed actions to the composition root.
func (h *Controller) Dispatch(action Action) {
	if h == nil {
		return
	}
	controller := h.ensureController()
	controller.Apply(action)
	if action.Kind == SelectSection || action.Kind == Close {
		if action.Kind == SelectSection {
			controller.bump()
		}
		return
	}
	if h.ports.Native != nil {
		h.ports.Native.Dispatch(action)
	} else if h.ports.Dispatch != nil {
		h.ports.Dispatch(action)
	}
	// A preference the dialog's structure follows, as window blur revealing
	// its opacity, makes the content again from the snapshot the action just
	// changed; typing and dragging keep their element, its focus and its
	// value.
	if contentFollows(action.Kind) {
		controller.refresh(h.snapshot())
	}
}

func (h *Controller) snapshot() ViewModel {
	if h.ports.Native != nil {
		return h.ports.Native.ViewModel()
	}
	if h.ports.Snapshot != nil {
		return h.ports.Snapshot()
	}
	return ViewModel{}
}

func (h *Controller) RenderDialog() {
	if h == nil || h.controller == nil {
		return
	}
	h.controller.renderDialog(h.snapshot(), h.Dispatch)
}

// RenderPanel draws the dialog's surface into the window OverlayHost's panel.
// The host owns the layer, backdrop, placement, Escape and focus; the feature
// keeps its page, drag and scroll state, so the two paths draw the same look
// and differ only in who owns the transient layer.
func (h *Controller) RenderPanel(panel ui.Element, dispatch func(Action)) {
	if h == nil || h.controller == nil {
		return
	}
	h.controller.renderPanel(panel, h.snapshot(), dispatch)
}

// DialogSize is the dialog's desired size for a window. The shell asks the
// same function when it opens the host entry, so the panel and its drag
// bounds agree.
func DialogSize(window ui.Size) ui.Size {
	return ui.Size{Width: min(820, window.Width-64), Height: min(620, window.Height-64)}
}

// SidebarPreference reports the persisted leading-sidebar state.
func (h *Controller) SidebarPreference() (open bool, width float64) {
	if h == nil || h.ports.Native == nil {
		return true, 0
	}
	return h.ports.Native.SidebarPreference()
}

// SaveSidebar persists a completed sidebar gesture.
func (h *Controller) SaveSidebar(open bool, width float64) {
	if h == nil || h.ports.Native == nil {
		return
	}
	h.ports.Native.SaveSidebar(open, width)
}

// Runtime returns the current settings values used by shell/editor adapters.
// Values are copied so callers cannot mutate feature-owned settings state.
func (h *Controller) Runtime() RuntimeSettings {
	if h == nil || h.ports.Native == nil {
		return RuntimeSettings{}
	}
	return h.ports.Native.Runtime()
}

// Load reads application preferences once and applies locale/editor settings
// through the feature's injected platform ports.
func (h *Controller) Load() error {
	if h == nil || h.ports.Native == nil {
		return nil
	}
	return h.ports.Native.Load()
}

func (h *Controller) ensureController() *controller {
	if h.controller == nil {
		h.controller = newController()
	}
	return h.controller
}

// ---- Navigation and dialog state ----

// state owns the settings panel's transient navigation and window state.
// Persisted preferences are supplied as a ViewModel and remain application
// data rather than panel state.
type state struct {
	open      bool
	openSig   *ui.Signal[bool]
	section   Section
	drag      *ui.Signal[ui.Point]
	scroll    *ui.ScrollState
	offset    float32
	indicator scrollbar.Indicator
	// rev changes whenever the panel must be made again from the current
	// snapshot: a page switch, or a preference the dialog's structure follows.
	rev *ui.Signal[uint64]
}

// controller owns settings navigation and dialog-local presentation state.
// Persisted preferences remain application data supplied as a ViewModel.
type controller struct {
	state *state
	model ViewModel
}

func newController() *controller { return &controller{state: newState(AppearanceSection)} }

func newState(section Section) *state {
	return &state{
		section: section,
		openSig: ui.NewSignal(false),
		drag:    ui.NewSignal(ui.Point{}),
		scroll:  ui.NewScrollState(),
		rev:     ui.NewSignal(uint64(0)),
	}
}

// ensureSignals makes a state built as a literal usable: the retained view
// reads these even when the host opened the panel before the window existed.
func (s *state) ensureSignals() {
	if s.openSig == nil {
		s.openSig = ui.NewSignal(s.open)
	}
	if s.drag == nil {
		s.drag = ui.NewSignal(ui.Point{})
	}
	if s.scroll == nil {
		s.scroll = ui.NewScrollState()
	}
	if s.rev == nil {
		s.rev = ui.NewSignal(uint64(0))
	}
}

func (h *controller) ensureState() *state {
	if h.state == nil {
		h.state = newState(AppearanceSection)
	}
	h.state.ensureSignals()
	return h.state
}

// bump makes the open dialog's content again.
func (h *controller) bump() {
	if h == nil {
		return
	}
	s := h.ensureState()
	s.rev.Set(s.rev.Peek() + 1)
}

// refresh replaces the snapshot the open dialog draws from, and makes its
// content again so a preference that changed what shows appears.
func (h *controller) refresh(model ViewModel) {
	h.model = model
	h.bump()
}

// contentFollows reports whether an action changes what the dialog shows
// beyond the control the user touched: a preference that selects another
// option or reveals rows. Those make the panel's content again from the
// fresh snapshot. Typing in a field, dragging a slider and flipping a
// switch keep their element, its focus and its value, so they do not.
func contentFollows(kind ActionKind) bool {
	switch kind {
	case ThemeChanged, AccentChanged, LocaleChanged, WindowBlurChanged,
		KeymapChanged, VimBlockWalkChanged, ProviderChanged, FetchModels:
		return true
	}
	return false
}

func (h *controller) OpenAt(section Section) {
	s := h.ensureState()
	s.open = true
	s.section = section
	s.drag.Set(ui.Point{})
	s.openSig.Set(true)
	s.rev.Set(s.rev.Peek() + 1)
}

func (h *controller) Close() {
	s := h.ensureState()
	s.open = false
	s.openSig.Set(false)
}

func (h *controller) IsOpen() bool {
	if h == nil || h.state == nil || !h.state.open {
		return false
	}
	// A press outside the panel or Escape clears the signal the dialog
	// follows; the host-facing flag follows it back.
	if h.state.openSig != nil && !h.state.openSig.Peek() {
		h.state.open = false
		return false
	}
	return true
}

func (h *controller) Section() Section {
	if h.state == nil {
		return AppearanceSection
	}
	return h.state.section
}

func (h *controller) SetSection(section Section) {
	s := h.ensureState()
	if s.section == section {
		return
	}
	s.section = section
	s.rev.Set(s.rev.Peek() + 1)
}

func (h *controller) SetScrollOffset(y float32) {
	s := h.ensureState()
	s.offset = y
	s.scroll.ScrollTo(0, y)
}

func (h *controller) ScrollOffset() float32 {
	if h == nil || h.state == nil {
		return 0
	}
	// The bound container reports where it scrolled once it is laid out;
	// before that, the offset the host asked for is where it will open.
	if h.state.scroll != nil && h.state.scroll.MaxY() > 0 {
		return h.state.scroll.Y()
	}
	return h.state.offset
}

func (h *controller) Apply(action Action) {
	s := h.ensureState()
	switch action.Kind {
	case SelectSection:
		s.section = action.Section
	case Close:
		s.open = false
		s.openSig.Set(false)
	}
}

// RenderDialog owns the dialog's local drag and scroll behavior while the
// caller supplies current persisted settings and handles preference actions.
// The page content is made by a Dynamic bound to the panel's revision, so a
// page switch or a preference that reveals rows rebuilds it from the newest
// snapshot while the dialog stays open.
func (h *controller) renderDialog(model ViewModel, dispatch func(Action)) {
	c := ui.Current()
	if h == nil {
		return
	}
	s := h.ensureState()
	if !s.openSig.Peek() {
		s.open = false
		return
	}
	h.model = model
	size := c.Size()
	sz := size.Peek()
	dialog := DialogSize(sz)
	maxX := (sz.Width-dialog.Width)/2 - 12
	maxY := (sz.Height-dialog.Height)/2 - 12
	bounds := ui.Rect{X: -maxX, Y: -maxY, W: 2 * maxX, H: 2 * maxY}
	ui.DialogBase(s.openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Transparent))
		surface := append([]style.Attr{
			style.Width(func() float32 { return DialogSize(size.Get()).Width }),
			style.Height(func() float32 { return DialogSize(size.Get()).Height }),
		}, dialogSurface()...)
		panel.Style(surface...)
		panel.Draggable(s.drag, ui.DraggableOptions{Bounds: &bounds, Rigid: true})
		panel.Children(func() {
			ui.Dynamic(func() {
				s.rev.Get()
				body := render(h, h.model, dispatch)
				// The dialog is a surface of its own, dim included: its
				// pages scroll, and a wheel it cannot take stops at its
				// edge rather than moving the page behind it.
				wheelscope.Claim(backdrop, body, s.scroll)
			})
		})
	})
}

// renderPanel draws the same surface into a host-owned panel. The host sets
// the panel's rect, so the look here is only what the panel paints.
func (h *controller) renderPanel(panel ui.Element, model ViewModel, dispatch func(Action)) {
	if h == nil || !panel.Valid() {
		return
	}
	s := h.ensureState()
	if !s.openSig.Peek() {
		return
	}
	h.model = model
	sz := ui.Current().Size().Peek()
	dialog := DialogSize(sz)
	maxX := (sz.Width-dialog.Width)/2 - 12
	maxY := (sz.Height-dialog.Height)/2 - 12
	bounds := ui.Rect{X: -maxX, Y: -maxY, W: 2 * maxX, H: 2 * maxY}
	panel.Style(dialogSurface()...)
	panel.Draggable(s.drag, ui.DraggableOptions{Bounds: &bounds, Rigid: true})
	panel.Children(func() {
		ui.Dynamic(func() {
			s.rev.Get()
			body := render(h, h.model, dispatch)
			// The hosted dialog is its own surface: a wheel its pages cannot
			// take stops at the panel's edge rather than moving the page.
			wheelscope.Claim(panel, body, s.scroll)
		})
	})
}

// dialogSurface is the look both dialog paths paint: the host path styles the
// panel it is given, the DialogBase path its panel, with the same values.
func dialogSurface() []style.Attr {
	return []style.Attr{
		style.Radius(14), style.Overflow(style.Clip),
		style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 50, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)}),
	}
}

// ---- View model, typed actions, and rendering ----

// Settings rendering draws application and editor preferences. It accepts a
// snapshot and returns typed changes; persistence and applying preferences
// to running services remain application responsibilities.

type Section uint8

const (
	AppearanceSection Section = iota
	EditorSection
	AssistantSection
)

// The block-navigation setting's persisted spellings. They match the editor's
// and config's values so a choice survives a reload unchanged.
const (
	BlockWalkLines   = "lines"
	BlockWalkOneStop = "one-stop"
)

type ThemeMode uint8

const (
	ThemeSystem ThemeMode = iota
	ThemeLight
	ThemeDark
)

type Accent struct {
	ID    string
	Label string
	Color style.Color
}

type Appearance struct {
	Theme            ThemeMode
	Accents          []Accent
	AccentID         string
	Locale           string
	LocaleConfigured bool
	HeaderFade       bool
	FlatEditor       bool
	TabsInside       bool
	TabPreviewCard   bool
	WindowBlur       bool
	WindowOpacity    float64
	SmoothPageJumps  bool
	SmartTypography  bool
	FontSize         float64
	LineHeight       float64
}

type Editor struct {
	Keymap              string
	Wikilinks           bool
	HideMouseCursor     bool
	CursorFade          bool
	SmoothCursor        bool
	HeadingMarkerReveal bool
	// VimBlockWalk is how Vim crosses a block with no text. The two values are
	// competing strategies, not layers: lines walks the block's virtual lines,
	// one-stop takes it whole and slides the caret over the skipped distance.
	VimBlockWalk     string
	VimYankFlash     bool
	SearchMatchPulse bool
}

type Capabilities struct {
	Browse bool
	Edit   bool
	Manage bool
}

type Assistant struct {
	Enabled            bool
	Provider           string
	BaseURL            string
	APIKey             string
	Model              string
	SystemPrompt       string
	Capabilities       Capabilities
	AvailableModels    []string
	ModelsLoading      bool
	ModelsError        string
	SettingsPath       string
	CapabilitiesDetail string
}

type ViewModel struct {
	Appearance Appearance
	Editor     Editor
	Assistant  Assistant
}

type ActionKind uint8

const (
	SelectSection ActionKind = iota + 1
	ThemeChanged
	AccentChanged
	LocaleChanged
	HeaderFadeChanged
	FlatEditorChanged
	TabsInsideChanged
	TabPreviewCardChanged
	WindowBlurChanged
	WindowOpacityChanged
	SmoothPageJumpsChanged
	KeymapChanged
	WikilinksChanged
	SmartTypographyChanged
	FontSizeChanged
	LineHeightChanged
	HideMouseCursorChanged
	CursorFadeChanged
	SmoothCursorChanged
	HeadingMarkerRevealChanged
	VimBlockWalkChanged
	VimYankFlashChanged
	SearchMatchPulseChanged
	AssistantEnabledChanged
	ProviderChanged
	BaseURLChanged
	APIKeyChanged
	ModelChanged
	SystemPromptChanged
	CapabilityChanged
	FetchModels
	SaveAssistant
	Close
)

type Capability uint8

const (
	BrowseCapability Capability = iota + 1
	EditCapability
	ManageCapability
)

// Action carries values for exactly one ActionKind. Text and Enabled are
// used only by the corresponding field/toggle actions; Section/Theme/Capability
// carry their own closed enums.
type Action struct {
	Kind       ActionKind
	Section    Section
	Theme      ThemeMode
	Capability Capability
	AccentID   string
	Locale     string
	Text       string
	Number     float64
	Enabled    bool
}

// render draws the dialog's page list and its content, and returns the
// element that scrolls that content: the host claims the wheel on the dialog
// with it.
func render(controller *controller, model ViewModel, dispatch func(Action)) ui.Element {
	if controller == nil || controller.state == nil {
		return ui.Element{}
	}
	state := controller.state

	var body ui.Element
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		ui.Column().Style(style.Width(164), style.NoShrink(true), style.Padding(8, 8, 8, 10), style.Gap(3)).Children(func() {
			mainButton(i18n.SettingsAppearance(), AppearanceSection, state.section, dispatch)
			mainButton(i18n.SettingsEditor(), EditorSection, state.section, dispatch)
			mainButton(i18n.SettingsAI(), AssistantSection, state.section, dispatch)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Radius(12), style.Overflow(style.Clip), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
			title := mainTitle(state.section)
			ui.Row().Style(style.Height(42), style.NoShrink(true), style.Padding(0, 16), style.Align(style.Center), style.BorderColor(style.Palette.
				Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(title).Style(style.FontSize(14), style.FontWeight(650))
				ui.Spacer()
				ui.Button(i18n.CommonClose()).OnClick(func() { emit(dispatch, Action{Kind: Close}) })
			})
			content := func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(16), style.Gap(16)).Children(func() {
					switch state.section {
					case EditorSection:
						renderEditor(model.Editor, dispatch)
					case AssistantSection:
						renderAssistant(model.Assistant, dispatch)
					default:
						renderAppearance(model.Appearance, dispatch)
					}
				})
			}
			body = scrollui.MutedScroll(state.scroll, &state.indicator).Style(style.Grow(1))
			body.Children(content)
		})
	})
	return body
}

func mainTitle(section Section) string {
	switch section {
	case EditorSection:
		return i18n.SettingsEditor()
	case AssistantSection:
		return i18n.SettingsAI()
	default:
		return i18n.SettingsAppearance()
	}
}

func mainButton(label string, section, selected Section, dispatch func(Action)) {
	c := ui.Current()
	t := c.Theme()
	attrs := []style.Attr{style.Height(32), style.Padding(0, 10), style.Radius(7)}
	switch {
	case section == selected && t.Dark:
		attrs = append(attrs, style.Background(style.RGBA(255, 255, 255, 0.08)))
	case section == selected:
		attrs = append(attrs, style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
	default:
		attrs = append(attrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	b := ui.ButtonBase().Style(style.Of(attrs...)).Label(label)
	b.OnClick(func() { emit(dispatch, Action{Kind: SelectSection, Section: section}) }).Children(func() {
		ui.Text(label).Style(style.FontSize(12.5), style.TextColor(style.Palette.Text))
	})
}

func renderAppearance(model Appearance, dispatch func(Action)) {
	group(i18n.Language(), func() {
		row(i18n.SettingsLanguage(), i18n.SettingsLanguageDetail(), func() {
			languageOption(i18n.LanguageSystem(), "", !model.LocaleConfigured || model.Locale == "", dispatch)
			languageOption(i18n.LanguageChinese(), "zh-Hans", model.LocaleConfigured && model.Locale == "zh-Hans", dispatch)
			languageOption(i18n.LanguageEnglish(), "en", model.LocaleConfigured && model.Locale == "en", dispatch)
		})
	})
	group(i18n.ThemeTitle(), func() {
		row(i18n.ThemeTitle(), i18n.ThemeDescription(), func() {
			themeOption(ThemeLight, i18n.ThemeLight(), model.Theme, dispatch)
			themeOption(ThemeDark, i18n.ThemeDark(), model.Theme, dispatch)
			themeOption(ThemeSystem, i18n.ThemeSystem(), model.Theme, dispatch)
		})
		divider()
		row(i18n.AccentColor(), "", func() {
			for _, option := range model.Accents {
				option := option
				selected := option.ID == model.AccentID
				attrs := []style.Attr{style.Width(30), style.Height(30), style.Radius(15), style.Padding(3)}
				if selected {
					attrs = append(attrs, style.BorderWidth(2), style.BorderColor(style.Palette.Accent))
				} else {
					attrs = append(attrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
				}
				b := ui.ButtonBase().Style(style.Of(attrs...)).Label(i18n.AccentNamed(option.Label))
				b.OnClick(func() { emit(dispatch, Action{Kind: AccentChanged, AccentID: option.ID}) }).Children(func() {
					ui.Box().Style(style.Width(24), style.Height(24), style.Radius(12), style.Background(option.Color))
				})
			}
		})
		divider()
		toggle(i18n.MenuHeaderFade(), i18n.SettingsHeaderFadeDetail(), model.HeaderFade, func(value bool) {
			emit(dispatch, Action{Kind: HeaderFadeChanged, Enabled: value})
		})
		divider()
		toggle(i18n.SettingsFlatEditor(), i18n.SettingsFlatEditorDetail(), model.FlatEditor, func(value bool) {
			emit(dispatch, Action{Kind: FlatEditorChanged, Enabled: value})
		})
		divider()
		toggle(i18n.SettingsTabsInside(), i18n.SettingsTabsInsideDetail(), model.TabsInside, func(value bool) {
			emit(dispatch, Action{Kind: TabsInsideChanged, Enabled: value})
		})
		divider()
		toggle(i18n.SettingsTabPreviewCard(), i18n.SettingsTabPreviewCardDetail(), model.TabPreviewCard, func(value bool) {
			emit(dispatch, Action{Kind: TabPreviewCardChanged, Enabled: value})
		})
		divider()
		toggle(i18n.SettingsWindowBlur(), i18n.SettingsWindowBlurDetail(), model.WindowBlur, func(value bool) {
			emit(dispatch, Action{Kind: WindowBlurChanged, Enabled: value})
		})
		if model.WindowBlur {
			sliderRow(i18n.SettingsWindowOpacity(), i18n.SettingsWindowOpacityDetail(), model.WindowOpacity, 0.2, 1, "%.1f", func(value float64) {
				emit(dispatch, Action{Kind: WindowOpacityChanged, Number: value})
			})
		}
	})
	group(i18n.SettingsTypography(), func() {
		toggle(i18n.SettingsSmartTypography(), i18n.SettingsSmartTypographyDetail(), model.SmartTypography, func(value bool) {
			emit(dispatch, Action{Kind: SmartTypographyChanged, Enabled: value})
		})
		divider()
		sliderRow(i18n.SettingsFontSize(), i18n.SettingsFontSizeDetail(), model.FontSize, 12, 22, "%.0fpx", func(value float64) {
			emit(dispatch, Action{Kind: FontSizeChanged, Number: value})
		})
		divider()
		sliderRow(i18n.SettingsLineHeight(), i18n.SettingsLineHeightDetail(), model.LineHeight, 1.4, 2.2, "%.1f", func(value float64) {
			emit(dispatch, Action{Kind: LineHeightChanged, Number: value})
		})
	})
	group(i18n.SettingsNavigation(), func() {
		toggle(i18n.SettingsSmoothPageJumps(), i18n.SettingsSmoothPageJumpsDetail(), model.SmoothPageJumps, func(value bool) {
			emit(dispatch, Action{Kind: SmoothPageJumpsChanged, Enabled: value})
		})
	})
}

func languageOption(label, locale string, selected bool, dispatch func(Action)) {
	optionButton(label, selected, func() { emit(dispatch, Action{Kind: LocaleChanged, Locale: locale}) })
}

func themeOption(mode ThemeMode, label string, selected ThemeMode, dispatch func(Action)) {
	optionButton(label, mode == selected, func() { emit(dispatch, Action{Kind: ThemeChanged, Theme: mode}) })
}

func renderEditor(model Editor, dispatch func(Action)) {
	group(i18n.SettingsKeymap(), func() {
		row(i18n.SettingsKeymap(), i18n.SettingsKeymapDetail(), func() {
			for _, option := range []struct{ mode, label string }{
				{"default", i18n.KeymapDefault()}, {"helix", i18n.KeymapHelix()}, {"vim", i18n.KeymapVim()},
			} {
				option := option
				optionButtonWithLabel(option.label, i18n.SettingsKeymap()+"："+option.label, model.Keymap == option.mode, func() {
					emit(dispatch, Action{Kind: KeymapChanged, Text: option.mode})
				})
			}
		})
	})
	if model.Keymap == "vim" {
		group("Vim", func() {
			row(i18n.SettingsVimBlockWalk(), i18n.SettingsVimBlockWalkDetail(), func() {
				optionButton(i18n.SettingsVimBlockWalkLines(), model.VimBlockWalk == BlockWalkLines, func() {
					emit(dispatch, Action{Kind: VimBlockWalkChanged, Text: BlockWalkLines})
				})
				optionButton(i18n.SettingsVimBlockWalkOneStop(), model.VimBlockWalk == BlockWalkOneStop, func() {
					emit(dispatch, Action{Kind: VimBlockWalkChanged, Text: BlockWalkOneStop})
				})
			})
			divider()
			toggle(i18n.SettingsVimYankFlash(), i18n.SettingsVimYankFlashDetail(), model.VimYankFlash, func(value bool) {
				emit(dispatch, Action{Kind: VimYankFlashChanged, Enabled: value})
			})
		})
	}
	group(i18n.SettingsCursor(), func() {
		toggle(i18n.SettingsHideMouseCursor(), i18n.SettingsHideMouseCursorDetail(), model.HideMouseCursor, func(value bool) {
			emit(dispatch, Action{Kind: HideMouseCursorChanged, Enabled: value})
		})
		divider()
		toggle(i18n.SettingsCursorFade(), i18n.SettingsCursorFadeDetail(), model.CursorFade, func(value bool) {
			emit(dispatch, Action{Kind: CursorFadeChanged, Enabled: value})
		})
		if model.Keymap == "vim" || model.Keymap == "helix" {
			divider()
			toggle(i18n.SettingsSmoothCursor(), i18n.SettingsSmoothCursorDetail(), model.SmoothCursor, func(value bool) {
				emit(dispatch, Action{Kind: SmoothCursorChanged, Enabled: value})
			})
		}
	})
	group(i18n.SettingsSearch(), func() {
		toggle(i18n.SettingsSearchMatchPulse(), i18n.SettingsSearchMatchPulseDetail(), model.SearchMatchPulse, func(value bool) {
			emit(dispatch, Action{Kind: SearchMatchPulseChanged, Enabled: value})
		})
	})
	group(i18n.SettingsEditorGroup(), func() {
		toggle(i18n.SettingsHeadingMarkerReveal(), i18n.SettingsHeadingMarkerRevealDetail(), model.HeadingMarkerReveal, func(value bool) {
			emit(dispatch, Action{Kind: HeadingMarkerRevealChanged, Enabled: value})
		})
		divider()
		informationRow(i18n.SettingsSourceReveal(), i18n.SettingsSourceRevealDetail())
	})
	group(i18n.SettingsLinksGroup(), func() {
		toggle(i18n.SettingsWikilinks(), i18n.SettingsWikilinksDetail(), model.Wikilinks, func(value bool) {
			emit(dispatch, Action{Kind: WikilinksChanged, Enabled: value})
		})
	})
}

func renderAssistant(model Assistant, dispatch func(Action)) {
	group(i18n.AssistantGroup(), func() {
		toggle(i18n.AiAssistant(), i18n.AiAssistantDetail(), model.Enabled, func(value bool) {
			emit(dispatch, Action{Kind: AssistantEnabledChanged, Enabled: value})
		})
	})
	group(i18n.AiService(), func() {
		row(i18n.AiService(), "", func() {
			optionButton(i18n.AiGateway(), model.Provider == "magpie", func() { emit(dispatch, Action{Kind: ProviderChanged, Text: "magpie"}) })
			optionButton(i18n.AiCustom(), model.Provider != "magpie", func() { emit(dispatch, Action{Kind: ProviderChanged, Text: "custom"}) })
		})
		divider()
		textField(i18n.AiEndpoint(), i18n.AiURLDetail(), model.BaseURL, "https://api.openai.com/v1", false, BaseURLChanged, dispatch)
		divider()
		textField(i18n.AiApiKey(), i18n.AiKeyDetail(), model.APIKey, "sk-…", true, APIKeyChanged, dispatch)
		divider()
		textField(i18n.AiModel(), i18n.AiModelDetail(), model.Model, "gpt-4.1", false, ModelChanged, dispatch)
		divider()
		textAreaField(i18n.AiSystemPrompt(), i18n.AiSystemPromptDetail(), model.SystemPrompt, SystemPromptChanged, dispatch)
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 3)).Children(func() {
			label := i18n.AiFetchModels()
			if model.ModelsLoading {
				label = i18n.AiFetchModelsLoading()
			} else if len(model.AvailableModels) > 0 {
				label = i18n.AiRefreshModels()
			}
			ui.Button(label).OnClick(func() { emit(dispatch, Action{Kind: FetchModels}) })
			if len(model.AvailableModels) > 0 {
				ui.Text(i18n.AiAvailableModels(len(model.AvailableModels))).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
			if model.ModelsError != "" {
				ui.Text(model.ModelsError).Style(style.FontSize(10.5), style.TextColor(style.Palette.Danger))
			}
		})
		ui.Row().Style(style.Justify(style.End)).Children(func() {
			ui.Button(i18n.AiSaveModelSettings()).OnClick(func() { emit(dispatch, Action{Kind: SaveAssistant}) })
		})
	})
	group(i18n.AiAgentCapabilities(), func() {
		toggle(i18n.AiBrowseSearch(), i18n.AiBrowseSearchDetail(), model.Capabilities.Browse, func(value bool) {
			emit(dispatch, Action{Kind: CapabilityChanged, Capability: BrowseCapability, Enabled: value})
		})
		divider()
		toggle(i18n.AiEditDocuments(), i18n.AiEditDocumentsDetail(), model.Capabilities.Edit, func(value bool) {
			emit(dispatch, Action{Kind: CapabilityChanged, Capability: EditCapability, Enabled: value})
		})
		divider()
		toggle(i18n.AiManageFiles(), i18n.AiManageFilesDetail(), model.Capabilities.Manage, func(value bool) {
			emit(dispatch, Action{Kind: CapabilityChanged, Capability: ManageCapability, Enabled: value})
		})
	})
	if model.SettingsPath != "" {
		ui.Text(i18n.AiConfigLocation(model.SettingsPath)).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
	}
	if model.CapabilitiesDetail != "" {
		ui.Text(model.CapabilitiesDetail).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.Padding(0, 4))
	}
}

func textField(label, detail, value, placeholder string, password bool, kind ActionKind, dispatch func(Action)) {
	row(label, detail, func() {
		next := ui.NewSignal(value)
		ui.TextInput(next).Placeholder(placeholder).Password(password).OnChange(func() {
			emit(dispatch, Action{Kind: kind, Text: next.Get()})
		}).Style(style.Width(250))
	})
}

func textAreaField(label, detail, value string, kind ActionKind, dispatch func(Action)) {
	row(label, detail, func() {
		next := ui.NewSignal(value)
		ui.TextAreaBase(next).Lines(2, 5).Placeholder(i18n.AiSystemPromptPlaceholder()).OnChange(func() {
			emit(dispatch, Action{Kind: kind, Text: next.Get()})
		}).Style(style.Width(250))
	})
}

func group(title string, content func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(7)).Children(func() {
		if title != "" {
			ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Padding(0, 4))
		}
		ui.Column().Style(style.Width(style.Fill), style.Radius(12), style.Background(style.Palette.Surface), style.Padding(4, 16)).Children(content)
	})
}

func row(label, detail string, control func()) {
	ui.Row().Style(style.Width(style.Fill), style.Padding(11, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(label).Style(style.FontSize(13.5), style.TextColor(style.Palette.Text))
			if detail != "" {
				ui.Text(detail).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
		})
		ui.Row().Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Children(control)
	})
}

func toggle(label, detail string, checked bool, changed func(bool)) {
	ui.Row().Style(style.Width(style.Fill), style.Padding(11, 0), style.Gap(16), style.Align(style.Center)).Children(func() {
		on := ui.NewSignal(checked)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(label).Style(style.FontSize(13.5), style.TextColor(style.Palette.Text), style.Cursor(style.CursorPointer)).OnClick(func() {
				on.Set(!on.Peek())
				changed(on.Get())
			})
			if detail != "" {
				ui.Text(detail).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
		})
		ui.Switch(on, "").Label(i18n.SettingsToggleStateLabel(label)).Style(style.NoShrink(true)).OnChange(func() {
			changed(on.Get())
		})
	})
}

func sliderRow(label, detail string, value, minValue, maxValue float64, format string, changed func(float64)) {
	row(label, detail, func() {
		next := ui.NewSignal(value)
		ui.Textf(format, next).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(38))
		ui.Slider(next, minValue, maxValue).Style(style.Width(190)).Label(label).OnChange(func() {
			changed(next.Get())
		})
	})
}

func optionButton(label string, selected bool, onClick func()) {
	optionButtonWithLabel(label, label, selected, onClick)
}

func optionButtonWithLabel(label, accessibleLabel string, selected bool, onClick func()) {
	attrs := []style.Attr{style.Height(28), style.Padding(0, 9), style.Radius(6)}
	if selected {
		attrs = append(attrs, style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
	} else {
		attrs = append(attrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	b := ui.ButtonBase().Style(style.Of(attrs...)).Label(accessibleLabel)
	b.OnClick(onClick).Children(func() { ui.Text(label).Style(style.FontSize(11.5), style.TextColor(style.Palette.Text)) })
}

func informationRow(label, detail string) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(11, 0), style.Gap(3)).Children(func() {
		ui.Text(label).Style(style.FontSize(13.5), style.TextColor(style.Palette.Text))
		if detail != "" {
			ui.Text(detail).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
	})
}

func divider() {
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}

// ---- Native preference adapter ----

// AssistantSettingsPort is the narrow feature API used by settings to edit
// provider configuration and request model discovery.
type AssistantSettingsPort interface {
	Settings() config.AssistantSettings
	SetSettings(config.AssistantSettings)
	SaveSettings() error
	FetchModels()
	ModelCatalogSnapshot() applicationagent.ModelCatalogSnapshot
	SelectProvider(magpie bool) config.AssistantSettings
}

// NativePorts are capabilities supplied by the desktop composition root.
// Persisted preferences and editor settings are owned by NativeAdapter;
// toolkit-specific effects are kept behind these narrow callbacks.
type NativePorts struct {
	Configuration config.Repository
	Assistant     AssistantSettingsPort
	ApplyEditor   func(Editor)
	ApplyLayout   func(flat, tabsInside bool)
	ApplyTheme    func(ThemeMode)
	Notify        func(string)
	Invalidate    func()
	SettingsPath  string
}

// RuntimeSettings is the immutable appearance/editor configuration used by
// the shell and note editor while rendering.
type RuntimeSettings struct {
	Appearance Appearance
	Editor     Editor
	AIEnabled  bool
	// Font is the persisted type choice: which family and weight each slot
	// draws in. Zero values keep the shipped platform chains and weights.
	Font config.Font
}

// NativeAdapter owns the persisted settings workflow and its MyGo effects.
// It has no reference to nativeui.App or feature-private UI state.
type NativeAdapter struct {
	ports       NativePorts
	preferences config.Preferences
	editor      config.EditorSettings
	loaded      bool
	headerFade  bool
}

func NewNativeAdapter(ports NativePorts) *NativeAdapter {
	return &NativeAdapter{
		ports: ports, preferences: config.DefaultPreferences(), editor: config.DefaultEditorSettings(),
		headerFade: true,
	}
}

func (a *NativeAdapter) Load() error {
	if a == nil {
		return nil
	}
	preferences := config.DefaultPreferences()
	var preferencesErr error
	editor := config.DefaultEditorSettings()
	var editorErr error
	if a.ports.Configuration != nil {
		if loaded, err := a.ports.Configuration.LoadPreferences(); err != nil {
			preferencesErr = err
		} else {
			preferences = config.NormalizePreferences(loaded)
		}
		if loaded, err := a.ports.Configuration.LoadEditorSettings(); err != nil {
			editorErr = err
		} else {
			editor = config.NormalizeEditorSettings(loaded)
		}
	}
	a.preferences, a.editor, a.loaded = preferences, editor, true
	if preferences.LocaleConfigured {
		mygo.App.SetLocale(preferences.Locale)
	}
	if a.ports.ApplyTheme != nil {
		a.ports.ApplyTheme(themeFromConfig(preferences.Theme))
	}
	if a.ports.ApplyEditor != nil {
		a.ports.ApplyEditor(editorFromConfig(editor))
	}
	if a.ports.ApplyLayout != nil {
		a.ports.ApplyLayout(preferences.FlatEditor, preferences.TabsInside)
	}
	return errors.Join(preferencesErr, editorErr)
}

func (a *NativeAdapter) Runtime() RuntimeSettings {
	if a == nil {
		return RuntimeSettings{}
	}
	if !a.loaded {
		_ = a.Load()
	}
	editorSettings := editorFromConfig(a.editor)
	return RuntimeSettings{
		Appearance: Appearance{
			Theme: themeFromConfig(a.preferences.Theme), Accents: accents(),
			AccentID:   appearance.Normalize(a.preferences.Accent),
			HeaderFade: a.headerFade, FontSize: a.editor.FontSize, LineHeight: a.editor.LineHeight,
			FlatEditor: a.preferences.FlatEditor, TabsInside: a.preferences.TabsInside,
			TabPreviewCard: boolValueDefault(a.preferences.TabPreviewCard, true),
			WindowBlur:     a.preferences.WindowBlur, WindowOpacity: a.preferences.WindowOpacity,
			SmartTypography: boolValueDefault(a.editor.SmartTypography, true),
			Locale:          a.preferences.Locale, LocaleConfigured: a.preferences.LocaleConfigured,
			SmoothPageJumps: a.preferences.SmoothPageJumps,
		},
		Editor: editorSettings, AIEnabled: a.preferences.AIEnabled,
		Font: a.preferences.Font,
	}
}

// SidebarPreference reports the persisted leading-sidebar state: whether it
// was open and the width it kept. A zero width means the window has never
// chosen one and should fit the sidebar to itself.
func (a *NativeAdapter) SidebarPreference() (open bool, width float64) {
	if a == nil {
		return true, 0
	}
	if !a.loaded {
		_ = a.Load()
	}
	return a.preferences.SidebarOpen, a.preferences.SidebarWidth
}

// SaveSidebar persists a completed sidebar gesture. It is called once per
// gesture, not per drag move.
func (a *NativeAdapter) SaveSidebar(open bool, width float64) {
	if a == nil {
		return
	}
	if !a.loaded {
		_ = a.Load()
	}
	if a.preferences.SidebarOpen == open && a.preferences.SidebarWidth == width {
		return
	}
	a.preferences.SidebarOpen = open
	if width > 0 {
		a.preferences.SidebarWidth = width
	}
	a.persistPreferences()
}

func (a *NativeAdapter) ViewModel() ViewModel {
	runtime := a.Runtime()
	assistant := Assistant{}
	if a.ports.Assistant != nil {
		settings := a.ports.Assistant.Settings()
		catalog := a.ports.Assistant.ModelCatalogSnapshot()
		models := make([]string, 0, len(catalog.Models))
		for _, model := range catalog.Models {
			models = append(models, model.ID)
		}
		assistant = Assistant{
			Enabled: runtime.AIEnabled, Provider: settings.Provider, BaseURL: settings.BaseURL,
			APIKey: settings.APIKey, Model: settings.Model, SystemPrompt: settings.System,
			Capabilities:    Capabilities{Browse: settings.Tools.Browse, Edit: settings.Tools.Edit, Manage: settings.Tools.Manage},
			AvailableModels: models, ModelsLoading: catalog.Loading, ModelsError: catalog.Error,
			SettingsPath: a.ports.SettingsPath, CapabilitiesDetail: i18n.AiCapabilitiesDetail(),
		}
	}
	return ViewModel{Appearance: runtime.Appearance, Editor: runtime.Editor, Assistant: assistant}
}

func (a *NativeAdapter) Dispatch(action Action) {
	if a == nil {
		return
	}
	if !a.loaded {
		_ = a.Load()
	}
	switch action.Kind {
	case ThemeChanged:
		a.preferences.Theme = themeToConfig(action.Theme)
		a.persistPreferences()
		if a.ports.ApplyTheme != nil {
			a.ports.ApplyTheme(action.Theme)
		}
	case AccentChanged:
		a.preferences.Accent = appearance.Normalize(action.AccentID)
		a.persistPreferences()
		if a.ports.Invalidate != nil {
			// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
			a.ports.Invalidate()
		}
	case LocaleChanged:
		a.preferences.Locale, a.preferences.LocaleConfigured = action.Locale, true
		a.persistPreferences()
		mygo.App.SetLocale(action.Locale)
	case SmoothPageJumpsChanged:
		a.preferences.SmoothPageJumps = action.Enabled
		a.persistPreferences()
		a.applyEditor()
	case HeaderFadeChanged:
		// Header fade is a window presentation preference. It is persisted in
		// the settings feature and read by the shell at render time.
		a.headerFade = action.Enabled
		if a.ports.Invalidate != nil {
			a.ports.Invalidate()
		}
	case FlatEditorChanged:
		a.preferences.FlatEditor = action.Enabled
		a.persistPreferences()
		if a.ports.ApplyLayout != nil {
			a.ports.ApplyLayout(a.preferences.FlatEditor, a.preferences.TabsInside)
		}
	case TabsInsideChanged:
		a.preferences.TabsInside = action.Enabled
		a.persistPreferences()
		if a.ports.ApplyLayout != nil {
			a.ports.ApplyLayout(a.preferences.FlatEditor, a.preferences.TabsInside)
		}
	case TabPreviewCardChanged:
		a.preferences.TabPreviewCard = boolPtr(action.Enabled)
		a.persistPreferences()
	case WindowBlurChanged:
		a.preferences.WindowBlur = action.Enabled
		a.persistPreferences()
	case WindowOpacityChanged:
		a.preferences.WindowOpacity = config.NormalizePreferences(config.Preferences{WindowOpacity: action.Number}).WindowOpacity
		a.persistPreferences()
	case SmartTypographyChanged:
		a.editor.SmartTypography = boolPtr(action.Enabled)
		a.persistEditor()
	case KeymapChanged:
		a.editor.Keymap = action.Text
		a.persistEditor()
	case WikilinksChanged:
		a.editor.Wikilinks = boolPtr(action.Enabled)
		a.persistEditor()
	case HideMouseCursorChanged:
		a.editor.HideMouseCursor = boolPtr(action.Enabled)
		a.persistEditor()
	case CursorFadeChanged:
		a.editor.CursorFade = boolPtr(action.Enabled)
		a.persistEditor()
	case SmoothCursorChanged:
		a.editor.SmoothCursor = boolPtr(action.Enabled)
		a.persistEditor()
	case HeadingMarkerRevealChanged:
		a.editor.HeadingMarkerReveal = boolPtr(action.Enabled)
		a.persistEditor()
	case VimBlockWalkChanged:
		a.editor.VimBlockWalk = action.Text
		if a.editor.VimBlockWalk != config.VimBlockWalkOneStop {
			a.editor.VimBlockWalk = config.VimBlockWalkLines
		}
		a.persistEditor()
	case VimYankFlashChanged:
		a.editor.VimYankFlash = boolPtr(action.Enabled)
		a.persistEditor()
	case SearchMatchPulseChanged:
		a.editor.SearchMatchPulse = boolPtr(action.Enabled)
		a.persistEditor()
	case FontSizeChanged:
		// Type is a persisted editor preference, not window state: writing it
		// here is what lets the next launch read the same size back.
		a.editor.FontSize = action.Number
		a.persistEditor()
	case LineHeightChanged:
		a.editor.LineHeight = action.Number
		a.persistEditor()
	case AssistantEnabledChanged:
		a.preferences.AIEnabled = action.Enabled
		a.persistPreferences()
	case ProviderChanged, BaseURLChanged, APIKeyChanged, ModelChanged, SystemPromptChanged, CapabilityChanged:
		a.dispatchAssistant(action)
	case FetchModels:
		if a.ports.Assistant != nil {
			a.ports.Assistant.FetchModels()
		}
	case SaveAssistant:
		if a.ports.Assistant == nil {
			a.notify(i18n.CommonSaveFailed("assistant settings are unavailable"))
			return
		}
		if err := a.ports.Assistant.SaveSettings(); err != nil {
			a.notify(i18n.CommonSaveFailed(err.Error()))
		} else {
			a.notify(i18n.AiModelSettingsSaved())
		}
	}
	if a.ports.Invalidate != nil {
		a.ports.Invalidate()
	}
}

func (a *NativeAdapter) dispatchAssistant(action Action) {
	if a.ports.Assistant == nil {
		return
	}
	settings := a.ports.Assistant.Settings()
	switch action.Kind {
	case ProviderChanged:
		updated := a.ports.Assistant.SelectProvider(action.Text == config.AssistantProviderMagpie)
		if updated != settings {
			settings = updated
		}
	case BaseURLChanged:
		settings.BaseURL = action.Text
	case APIKeyChanged:
		settings.APIKey = action.Text
	case ModelChanged:
		settings.Model = action.Text
	case SystemPromptChanged:
		settings.System = action.Text
	case CapabilityChanged:
		switch action.Capability {
		case BrowseCapability:
			settings.Tools.Browse = action.Enabled
		case EditCapability:
			settings.Tools.Edit = action.Enabled
		case ManageCapability:
			settings.Tools.Manage = action.Enabled
		}
	}
	a.ports.Assistant.SetSettings(settings)
	if action.Kind == ProviderChanged || action.Kind == CapabilityChanged {
		if err := a.ports.Assistant.SaveSettings(); err != nil {
			a.notify(i18n.CommonSaveFailed(err.Error()))
		}
	}
}

func (a *NativeAdapter) persistPreferences() {
	if a.ports.Configuration == nil {
		return
	}
	if err := a.ports.Configuration.SavePreferences(config.NormalizePreferences(a.preferences)); err != nil {
		a.notify(i18n.CommonSettingSaveError(err.Error()))
	}
}

func (a *NativeAdapter) persistEditor() {
	if a.ports.Configuration != nil {
		if err := a.ports.Configuration.SaveEditorSettings(config.NormalizeEditorSettings(a.editor)); err != nil {
			a.notify(i18n.CommonSettingSaveError(err.Error()))
		}
	}
	if a.ports.ApplyEditor != nil {
		a.ports.ApplyEditor(editorFromConfig(a.editor))
	}
}

func (a *NativeAdapter) applyEditor() {
	if a.ports.ApplyEditor != nil {
		a.ports.ApplyEditor(a.Runtime().Editor)
	}
}

func (a *NativeAdapter) notify(message string) {
	if a.ports.Notify != nil && message != "" {
		a.ports.Notify(message)
	}
}

func accents() []Accent {
	items := make([]Accent, 0, len(appearance.Presets))
	for _, preset := range appearance.Presets {
		items = append(items, Accent{ID: preset.ID, Label: LocalizedAccentName(preset.ID), Color: preset.Color})
	}
	return items
}

func themeFromConfig(mode config.ThemeMode) ThemeMode {
	switch mode {
	case config.ThemeLight:
		return ThemeLight
	case config.ThemeDark:
		return ThemeDark
	default:
		return ThemeSystem
	}
}

func themeToConfig(mode ThemeMode) config.ThemeMode {
	switch mode {
	case ThemeLight:
		return config.ThemeLight
	case ThemeDark:
		return config.ThemeDark
	default:
		return config.ThemeSystem
	}
}

func editorFromConfig(settings config.EditorSettings) Editor {
	return Editor{
		Keymap:              settings.Keymap,
		Wikilinks:           boolValueDefault(settings.Wikilinks, true),
		HeadingMarkerReveal: boolValue(settings.HeadingMarkerReveal),
		VimBlockWalk:        blockWalkFromConfig(settings.VimBlockWalk),
		CursorFade:          boolValue(settings.CursorFade), SmoothCursor: boolValue(settings.SmoothCursor),
		HideMouseCursor: boolValue(settings.HideMouseCursor), SearchMatchPulse: boolValue(settings.SearchMatchPulse),
		VimYankFlash: boolValue(settings.VimYankFlash),
	}
}

func blockWalkFromConfig(value string) string {
	if value == config.VimBlockWalkOneStop {
		return BlockWalkOneStop
	}
	return BlockWalkLines
}

func boolValue(value *bool) bool { return value != nil && *value }

// boolValueDefault reads an optional preference whose unset value is not
// false. Smart typography shipped enabled, so an older or missing editor
// configuration must keep it on.
func boolValueDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}
func boolPtr(value bool) *bool { return &value }
