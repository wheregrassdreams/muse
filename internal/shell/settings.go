// Settings: accent labels, the feature host, dialog-local navigation state,
// the view model with typed actions and rendering, and the native preference
// adapter. The package overview lives in app.go.
package shell

import (
	"errors"

	"github.com/egoist/mygo"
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
// MyGo preference adapter. The adapter owns persisted settings; the workbench
// only holds the feature Host and routes typed user actions to it.
func NewNativeHost(ports NativePorts) *Controller {
	return NewController(Ports{Native: NewNativeAdapter(ports)})
}

func (h *Controller) OpenAt(page Page) {
	if h != nil {
		h.ensureController().OpenAt(page)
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

func (h *Controller) Page() Page {
	if h == nil || h.controller == nil {
		return AppearancePage
	}
	return h.controller.Page()
}

func (h *Controller) SetPage(page Page) {
	if h != nil {
		h.ensureController().SetPage(page)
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
	h.ensureController().Apply(action)
	if action.Kind == SelectPage || action.Kind == Close {
		return
	}
	if h.ports.Native != nil {
		h.ports.Native.Dispatch(action)
		return
	}
	if h.ports.Dispatch != nil {
		h.ports.Dispatch(action)
	}
}

func (h *Controller) RenderDialog(c *ui.Context) {
	if h == nil || h.controller == nil {
		return
	}
	model := ViewModel{}
	if h.ports.Native != nil {
		model = h.ports.Native.ViewModel()
	} else if h.ports.Snapshot != nil {
		model = h.ports.Snapshot()
	}
	h.controller.renderDialog(c, model, h.Dispatch)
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
	page      Page
	drag      ui.Point
	scroll    ui.ScrollState
	indicator scrollbar.Indicator
}

// controller owns settings navigation and dialog-local presentation state.
// Persisted preferences remain application data supplied as a ViewModel.
type controller struct{ state *state }

func newController() *controller { return &controller{state: &state{page: AppearancePage}} }

func (h *controller) ensureState() *state {
	if h.state == nil {
		h.state = &state{page: AppearancePage}
	}
	return h.state
}

func (h *controller) OpenAt(page Page) {
	s := h.ensureState()
	s.open = true
	s.page = page
	s.drag = ui.Point{}
}

func (h *controller) Close() { h.ensureState().open = false }
func (h *controller) IsOpen() bool {
	return h.state != nil && h.state.open
}
func (h *controller) Page() Page {
	if h.state == nil {
		return AppearancePage
	}
	return h.state.page
}
func (h *controller) SetPage(page Page)         { h.ensureState().page = page }
func (h *controller) SetScrollOffset(y float32) { h.ensureState().scroll.Y = y }
func (h *controller) ScrollOffset() float32 {
	if h.state == nil {
		return 0
	}
	return h.state.scroll.Y
}

func (h *controller) Apply(action Action) {
	s := h.ensureState()
	switch action.Kind {
	case SelectPage:
		s.page = action.Page
	case Close:
		s.open = false
	}
}

// RenderDialog owns the dialog's local drag and scroll behavior while the
// caller supplies current persisted settings and handles preference actions.
func (h *controller) renderDialog(c *ui.Context, model ViewModel, dispatch func(Action)) {
	if h == nil || h.state == nil || !h.state.open {
		return
	}
	w, height := c.Size()
	panelW := min(820, w-64)
	panelH := min(620, height-64)
	maxX := (w-panelW)/2 - 12
	maxY := (height-panelH)/2 - 12
	bounds := ui.Rect{X: -maxX, Y: -maxY, W: 2 * maxX, H: 2 * maxY}
	var body ui.Element
	ui.DialogBase(c, &h.state.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Transparent)
		panel.Width(panelW).Height(panelH).Radius(14).Clip().
			Background(c.Theme().Surface).Border(1, c.Theme().Border).
			Shadow(0, 18, 50, 0, ui.RGBA(0, 0, 0, 0.28)).
			Draggable(&h.state.drag, ui.DraggableOptions{Bounds: &bounds, Rigid: true}).
			Children(func() { body = render(c, h, model, dispatch) })
		// The dialog is a surface of its own, dim included: its pages scroll,
		// and a wheel it cannot take stops at its edge rather than moving the
		// page behind it.
		wheelscope.Claim(backdrop, body, &h.state.scroll)
	})
}

// ---- View model, typed actions, and rendering ----

// Settings rendering draws application and editor preferences. It accepts a
// snapshot and returns typed changes; persistence and applying preferences
// to running services remain application responsibilities.

type Page uint8

const (
	AppearancePage Page = iota
	EditorPage
	AssistantPage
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
	Color ui.Color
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
	SelectPage ActionKind = iota + 1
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
// used only by the corresponding field/toggle actions; Page/Theme/Capability
// carry their own closed enums.
type Action struct {
	Kind       ActionKind
	Page       Page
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
func render(c *ui.Context, controller *controller, model ViewModel, dispatch func(Action)) ui.Element {
	if controller == nil || controller.state == nil {
		return ui.Element{}
	}
	state := controller.state
	t := c.Theme()
	var body ui.Element
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(164).Shrink(0).Padding(8, 8, 8, 10).Gap(3).Children(func() {
			pageButton(c, i18n.SettingsAppearance(), AppearancePage, state.page, dispatch)
			pageButton(c, i18n.SettingsEditor(), EditorPage, state.page, dispatch)
			pageButton(c, i18n.SettingsAI(), AssistantPage, state.page, dispatch)
		})
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Radius(12).Clip().Background(t.Background).Border(1, t.Border).Children(func() {
			title := pageTitle(state.page)
			ui.Row(c).Height(42).Shrink(0).Padding(0, 16).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(650)
				ui.Spacer(c)
				ui.Button(c, i18n.CommonClose()).OnClick(func() { emit(dispatch, Action{Kind: Close}) })
			})
			content := func() {
				ui.Column(c).FillWidth().Padding(16).Gap(16).Children(func() {
					switch state.page {
					case EditorPage:
						renderEditor(c, model.Editor, dispatch)
					case AssistantPage:
						renderAssistant(c, model.Assistant, dispatch)
					default:
						renderAppearance(c, model.Appearance, dispatch)
					}
				})
			}
			body = scrollui.MutedScroll(c, &state.scroll, &state.indicator).Grow(1)
			body.Children(content)
		})
	})
	return body
}

func pageTitle(page Page) string {
	switch page {
	case EditorPage:
		return i18n.SettingsEditor()
	case AssistantPage:
		return i18n.SettingsAI()
	default:
		return i18n.SettingsAppearance()
	}
}

func pageButton(c *ui.Context, label string, page, selected Page, dispatch func(Action)) {
	t := c.Theme()
	b := ui.ButtonBase(c).Height(32).Padding(0, 10).Radius(7).Label(label)
	switch {
	case page == selected:
		if t.Dark {
			b.Background(ui.RGBA(255, 255, 255, 0.08))
		} else {
			b.Background(t.Background).Border(1, t.Border)
		}
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: SelectPage, Page: page}) }).Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(t.Text)
	})
}

func renderAppearance(c *ui.Context, model Appearance, dispatch func(Action)) {
	group(c, i18n.Language(), func() {
		row(c, i18n.SettingsLanguage(), i18n.SettingsLanguageDetail(), func() {
			languageOption(c, i18n.LanguageSystem(), "", !model.LocaleConfigured || model.Locale == "", dispatch)
			languageOption(c, i18n.LanguageChinese(), "zh-Hans", model.LocaleConfigured && model.Locale == "zh-Hans", dispatch)
			languageOption(c, i18n.LanguageEnglish(), "en", model.LocaleConfigured && model.Locale == "en", dispatch)
		})
	})
	group(c, i18n.ThemeTitle(), func() {
		row(c, i18n.ThemeTitle(), i18n.ThemeDescription(), func() {
			themeOption(c, ThemeLight, i18n.ThemeLight(), model.Theme, dispatch)
			themeOption(c, ThemeDark, i18n.ThemeDark(), model.Theme, dispatch)
			themeOption(c, ThemeSystem, i18n.ThemeSystem(), model.Theme, dispatch)
		})
		divider(c)
		row(c, i18n.AccentColor(), "", func() {
			for _, option := range model.Accents {
				option := option
				selected := option.ID == model.AccentID
				b := ui.ButtonBase(c).Size(30, 30).Radius(15).Padding(3).Label(i18n.AccentNamed(option.Label))
				if selected {
					b.Border(2, c.Theme().Accent)
				} else if b.Hovered() {
					b.Background(c.Theme().SurfaceHover)
				}
				b.OnClick(func() { emit(dispatch, Action{Kind: AccentChanged, AccentID: option.ID}) }).Children(func() {
					ui.Box(c).Size(24, 24).Radius(12).Background(option.Color)
				})
			}
		})
		divider(c)
		toggle(c, i18n.MenuHeaderFade(), i18n.SettingsHeaderFadeDetail(), model.HeaderFade, func(value bool) {
			emit(dispatch, Action{Kind: HeaderFadeChanged, Enabled: value})
		})
		divider(c)
		toggle(c, i18n.SettingsFlatEditor(), i18n.SettingsFlatEditorDetail(), model.FlatEditor, func(value bool) {
			emit(dispatch, Action{Kind: FlatEditorChanged, Enabled: value})
		})
		divider(c)
		toggle(c, i18n.SettingsTabsInside(), i18n.SettingsTabsInsideDetail(), model.TabsInside, func(value bool) {
			emit(dispatch, Action{Kind: TabsInsideChanged, Enabled: value})
		})
		divider(c)
		toggle(c, i18n.SettingsTabPreviewCard(), i18n.SettingsTabPreviewCardDetail(), model.TabPreviewCard, func(value bool) {
			emit(dispatch, Action{Kind: TabPreviewCardChanged, Enabled: value})
		})
		divider(c)
		toggle(c, i18n.SettingsWindowBlur(), i18n.SettingsWindowBlurDetail(), model.WindowBlur, func(value bool) {
			emit(dispatch, Action{Kind: WindowBlurChanged, Enabled: value})
		})
		if model.WindowBlur {
			sliderRow(c, i18n.SettingsWindowOpacity(), i18n.SettingsWindowOpacityDetail(), model.WindowOpacity, 0.2, 1, "%.1f", func(value float64) {
				emit(dispatch, Action{Kind: WindowOpacityChanged, Number: value})
			})
		}
	})
	group(c, i18n.SettingsTypography(), func() {
		toggle(c, i18n.SettingsSmartTypography(), i18n.SettingsSmartTypographyDetail(), model.SmartTypography, func(value bool) {
			emit(dispatch, Action{Kind: SmartTypographyChanged, Enabled: value})
		})
		divider(c)
		sliderRow(c, i18n.SettingsFontSize(), i18n.SettingsFontSizeDetail(), model.FontSize, 12, 22, "%.0fpx", func(value float64) {
			emit(dispatch, Action{Kind: FontSizeChanged, Number: value})
		})
		divider(c)
		sliderRow(c, i18n.SettingsLineHeight(), i18n.SettingsLineHeightDetail(), model.LineHeight, 1.4, 2.2, "%.1f", func(value float64) {
			emit(dispatch, Action{Kind: LineHeightChanged, Number: value})
		})
	})
	group(c, i18n.SettingsNavigation(), func() {
		toggle(c, i18n.SettingsSmoothPageJumps(), i18n.SettingsSmoothPageJumpsDetail(), model.SmoothPageJumps, func(value bool) {
			emit(dispatch, Action{Kind: SmoothPageJumpsChanged, Enabled: value})
		})
	})
}

func languageOption(c *ui.Context, label, locale string, selected bool, dispatch func(Action)) {
	optionButton(c, label, selected, func() { emit(dispatch, Action{Kind: LocaleChanged, Locale: locale}) })
}

func themeOption(c *ui.Context, mode ThemeMode, label string, selected ThemeMode, dispatch func(Action)) {
	optionButton(c, label, mode == selected, func() { emit(dispatch, Action{Kind: ThemeChanged, Theme: mode}) })
}

func renderEditor(c *ui.Context, model Editor, dispatch func(Action)) {
	group(c, i18n.SettingsKeymap(), func() {
		row(c, i18n.SettingsKeymap(), i18n.SettingsKeymapDetail(), func() {
			for _, option := range []struct{ mode, label string }{
				{"default", i18n.KeymapDefault()}, {"helix", i18n.KeymapHelix()}, {"vim", i18n.KeymapVim()},
			} {
				option := option
				optionButtonWithLabel(c, option.label, i18n.SettingsKeymap()+"："+option.label, model.Keymap == option.mode, func() {
					emit(dispatch, Action{Kind: KeymapChanged, Text: option.mode})
				})
			}
		})
	})
	if model.Keymap == "vim" {
		group(c, "Vim", func() {
			row(c, i18n.SettingsVimBlockWalk(), i18n.SettingsVimBlockWalkDetail(), func() {
				optionButton(c, i18n.SettingsVimBlockWalkLines(), model.VimBlockWalk == BlockWalkLines, func() {
					emit(dispatch, Action{Kind: VimBlockWalkChanged, Text: BlockWalkLines})
				})
				optionButton(c, i18n.SettingsVimBlockWalkOneStop(), model.VimBlockWalk == BlockWalkOneStop, func() {
					emit(dispatch, Action{Kind: VimBlockWalkChanged, Text: BlockWalkOneStop})
				})
			})
			divider(c)
			toggle(c, i18n.SettingsVimYankFlash(), i18n.SettingsVimYankFlashDetail(), model.VimYankFlash, func(value bool) {
				emit(dispatch, Action{Kind: VimYankFlashChanged, Enabled: value})
			})
		})
	}
	group(c, i18n.SettingsCursor(), func() {
		toggle(c, i18n.SettingsHideMouseCursor(), i18n.SettingsHideMouseCursorDetail(), model.HideMouseCursor, func(value bool) {
			emit(dispatch, Action{Kind: HideMouseCursorChanged, Enabled: value})
		})
		divider(c)
		toggle(c, i18n.SettingsCursorFade(), i18n.SettingsCursorFadeDetail(), model.CursorFade, func(value bool) {
			emit(dispatch, Action{Kind: CursorFadeChanged, Enabled: value})
		})
		if model.Keymap == "vim" || model.Keymap == "helix" {
			divider(c)
			toggle(c, i18n.SettingsSmoothCursor(), i18n.SettingsSmoothCursorDetail(), model.SmoothCursor, func(value bool) {
				emit(dispatch, Action{Kind: SmoothCursorChanged, Enabled: value})
			})
		}
	})
	group(c, i18n.SettingsSearch(), func() {
		toggle(c, i18n.SettingsSearchMatchPulse(), i18n.SettingsSearchMatchPulseDetail(), model.SearchMatchPulse, func(value bool) {
			emit(dispatch, Action{Kind: SearchMatchPulseChanged, Enabled: value})
		})
	})
	group(c, i18n.SettingsEditorGroup(), func() {
		toggle(c, i18n.SettingsHeadingMarkerReveal(), i18n.SettingsHeadingMarkerRevealDetail(), model.HeadingMarkerReveal, func(value bool) {
			emit(dispatch, Action{Kind: HeadingMarkerRevealChanged, Enabled: value})
		})
		divider(c)
		informationRow(c, i18n.SettingsSourceReveal(), i18n.SettingsSourceRevealDetail())
	})
	group(c, i18n.SettingsLinksGroup(), func() {
		toggle(c, i18n.SettingsWikilinks(), i18n.SettingsWikilinksDetail(), model.Wikilinks, func(value bool) {
			emit(dispatch, Action{Kind: WikilinksChanged, Enabled: value})
		})
	})
}

func renderAssistant(c *ui.Context, model Assistant, dispatch func(Action)) {
	group(c, i18n.AssistantGroup(), func() {
		toggle(c, i18n.AiAssistant(), i18n.AiAssistantDetail(), model.Enabled, func(value bool) {
			emit(dispatch, Action{Kind: AssistantEnabledChanged, Enabled: value})
		})
	})
	group(c, i18n.AiService(), func() {
		row(c, i18n.AiService(), "", func() {
			optionButton(c, i18n.AiGateway(), model.Provider == "magpie", func() { emit(dispatch, Action{Kind: ProviderChanged, Text: "magpie"}) })
			optionButton(c, i18n.AiCustom(), model.Provider != "magpie", func() { emit(dispatch, Action{Kind: ProviderChanged, Text: "custom"}) })
		})
		divider(c)
		textField(c, i18n.AiEndpoint(), i18n.AiURLDetail(), model.BaseURL, "https://api.openai.com/v1", false, BaseURLChanged, dispatch)
		divider(c)
		textField(c, i18n.AiApiKey(), i18n.AiKeyDetail(), model.APIKey, "sk-…", true, APIKeyChanged, dispatch)
		divider(c)
		textField(c, i18n.AiModel(), i18n.AiModelDetail(), model.Model, "gpt-4.1", false, ModelChanged, dispatch)
		divider(c)
		textAreaField(c, i18n.AiSystemPrompt(), i18n.AiSystemPromptDetail(), model.SystemPrompt, SystemPromptChanged, dispatch)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 3).Children(func() {
			label := i18n.AiFetchModels()
			if model.ModelsLoading {
				label = i18n.AiFetchModelsLoading()
			} else if len(model.AvailableModels) > 0 {
				label = i18n.AiRefreshModels()
			}
			ui.Button(c, label).OnClick(func() { emit(dispatch, Action{Kind: FetchModels}) })
			if len(model.AvailableModels) > 0 {
				ui.Text(c, i18n.AiAvailableModels(len(model.AvailableModels))).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			if model.ModelsError != "" {
				ui.Text(c, model.ModelsError).FontSize(10.5).TextColor(c.Theme().Danger).Wrap()
			}
		})
		ui.Row(c).Justify(ui.End).Children(func() {
			ui.Button(c, i18n.AiSaveModelSettings()).OnClick(func() { emit(dispatch, Action{Kind: SaveAssistant}) })
		})
	})
	group(c, i18n.AiAgentCapabilities(), func() {
		toggle(c, i18n.AiBrowseSearch(), i18n.AiBrowseSearchDetail(), model.Capabilities.Browse, func(value bool) {
			emit(dispatch, Action{Kind: CapabilityChanged, Capability: BrowseCapability, Enabled: value})
		})
		divider(c)
		toggle(c, i18n.AiEditDocuments(), i18n.AiEditDocumentsDetail(), model.Capabilities.Edit, func(value bool) {
			emit(dispatch, Action{Kind: CapabilityChanged, Capability: EditCapability, Enabled: value})
		})
		divider(c)
		toggle(c, i18n.AiManageFiles(), i18n.AiManageFilesDetail(), model.Capabilities.Manage, func(value bool) {
			emit(dispatch, Action{Kind: CapabilityChanged, Capability: ManageCapability, Enabled: value})
		})
	})
	if model.SettingsPath != "" {
		ui.Text(c, i18n.AiConfigLocation(model.SettingsPath)).FontSize(10.5).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…")
	}
	if model.CapabilitiesDetail != "" {
		ui.Text(c, model.CapabilitiesDetail).FontSize(11.5).TextColor(c.Theme().TextMuted).Padding(0, 4).Wrap()
	}
}

func textField(c *ui.Context, label, detail, value, placeholder string, password bool, kind ActionKind, dispatch func(Action)) {
	row(c, label, detail, func() {
		next := value
		field := ui.TextInput(c, &next).Width(250).Placeholder(placeholder)
		if password {
			field.Password()
		}
		if next != value {
			emit(dispatch, Action{Kind: kind, Text: next})
		}
	})
}

func textAreaField(c *ui.Context, label, detail, value string, kind ActionKind, dispatch func(Action)) {
	row(c, label, detail, func() {
		next := value
		ui.TextAreaBase(c, &next).Width(250).Lines(2, 5).Placeholder(i18n.AiSystemPromptPlaceholder())
		if next != value {
			emit(dispatch, Action{Kind: kind, Text: next})
		}
	})
}

func group(c *ui.Context, title string, content func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(t.TextMuted).Padding(0, 4)
		}
		ui.Column(c).FillWidth().Radius(12).Background(t.Surface).Padding(4, 16).Children(content)
	})
}

func row(c *ui.Context, label, detail string, control func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(11, 0).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(13.5).TextColor(t.Text)
			if detail != "" {
				ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted).Wrap()
			}
		})
		ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(control)
	})
}

func toggle(c *ui.Context, label, detail string, checked bool, changed func(bool)) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(11, 0).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(13.5).TextColor(t.Text).Cursor(ui.CursorPointer).OnClick(func() { changed(!checked) })
			if detail != "" {
				ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted).Wrap()
			}
		})
		value := checked
		if ui.Switch(c, &value).Label(i18n.SettingsToggleStateLabel(label)).Changed() {
			changed(value)
		}
	})
}

func sliderRow(c *ui.Context, label, detail string, value, minValue, maxValue float64, format string, changed func(float64)) {
	row(c, label, detail, func() {
		next := value
		ui.Textf(c, format, value).FontSize(12).TextColor(c.Theme().TextMuted).Width(38)
		ui.Slider(c, &next, minValue, maxValue).Width(190).Label(label)
		if next != value {
			changed(next)
		}
	})
}

func optionButton(c *ui.Context, label string, selected bool, onClick func()) {
	optionButtonWithLabel(c, label, label, selected, onClick)
}

func optionButtonWithLabel(c *ui.Context, label, accessibleLabel string, selected bool, onClick func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Height(28).Padding(0, 9).Radius(6).Label(accessibleLabel)
	if selected {
		b.Background(t.Background).Border(1, t.Border)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.OnClick(onClick).Children(func() { ui.Text(c, label).FontSize(11.5).TextColor(t.Text) })
}

func informationRow(c *ui.Context, label, detail string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(11, 0).Gap(3).Children(func() {
		ui.Text(c, label).FontSize(13.5).TextColor(t.Text)
		if detail != "" {
			ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted).Wrap()
		}
	})
}

func divider(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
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
