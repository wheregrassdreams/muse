// Package config owns persisted user settings and their file format.
package config

import (
	"encoding/json"
)

// ThemeMode is the user's persisted theme selection.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

// Preferences contains application-wide settings that are persisted together.
// Runtime state and UI callbacks belong to the application/presentation layers.
type Preferences struct {
	Theme           ThemeMode `json:"theme,omitempty"`
	Accent          string    `json:"accent,omitempty"`
	WindowBlur      bool      `json:"windowBlur"`
	WindowOpacity   float64   `json:"windowOpacity"`
	AIEnabled       bool      `json:"aiEnabled,omitempty"`
	SmoothPageJumps bool      `json:"smoothPageJumps,omitempty"`
	// FlatEditor makes the editor fill the canvas instead of floating as a
	// card. TabsInside keeps the tab strip on the editor surface; turning it
	// off gives the classic chrome strip above the editor.
	FlatEditor bool `json:"flatEditor"`
	TabsInside bool `json:"tabsInside"`
	// SidebarWidth and SidebarOpen are the leading sidebar's live state: the
	// width it keeps when open, and whether it is open. They are the default a
	// new window opens with, and they are written once per completed gesture.
	// A width of zero means "never chosen": the window fits the sidebar to
	// itself. The decoded value is clamped by the sidebar host, not trusted.
	SidebarWidth float64 `json:"sidebarWidth,omitempty"`
	SidebarOpen  bool    `json:"sidebarOpen"`
	// TabPreviewCard shows a tab's note as a page miniature on hover. Nil
	// keeps it on; an explicit false leaves the pill's tooltip as the only
	// hover affordance, so the two channels never show together.
	TabPreviewCard   *bool  `json:"tabPreviewCard,omitempty"`
	Locale           string `json:"locale,omitempty"`
	LocaleConfigured bool   `json:"localeConfigured,omitempty"`
	// Font holds the app-wide type choices (the style lab writes them). Zero
	// values mean "not chosen": the shipped platform chains and weights apply.
	Font Font `json:"font"`
}

// FontChoice is one type slot's persisted choice. An empty Family keeps that
// slot's platform font chain; a zero Weight keeps the shared typography's.
type FontChoice struct {
	Family string `json:"family,omitempty"`
	Weight int    `json:"weight,omitempty"`
}

// Font is what each kind of text is drawn in. The slots mirror the reading
// surfaces: the note body, the heading scale, code and inline code, and the
// window chrome. The defaults are the zero values, so a profile that never
// chose a face reads exactly like a build before the setting existed.
type Font struct {
	Document FontChoice `json:"document"`
	Heading  FontChoice `json:"heading"`
	Code     FontChoice `json:"code"`
	Chrome   FontChoice `json:"chrome"`
}

// DefaultFont is the shipped type: nothing overridden.
func DefaultFont() Font { return Font{} }

// IsZero reports that no slot carries a choice.
func (f Font) IsZero() bool { return f == Font{} }

// NormalizeFont repairs weights that the writers never produce. Zero keeps
// the typography's default; anything else must sit in the range a face
// actually ships (the lab's cycle runs 300 to 800, headings step to 900).
func NormalizeFont(f Font) Font {
	f.Document.Weight = normalizeFontWeight(f.Document.Weight)
	f.Heading.Weight = normalizeFontWeight(f.Heading.Weight)
	f.Code.Weight = normalizeFontWeight(f.Code.Weight)
	f.Chrome.Weight = normalizeFontWeight(f.Chrome.Weight)
	return f
}

func normalizeFontWeight(w int) int {
	if w <= 0 || w > 900 {
		return 0
	}
	return w
}

// EditorSettings contains persisted editor options. Pointer booleans preserve
// the distinction between an omitted legacy setting and an explicit false.
type EditorSettings struct {
	Keymap              string `json:"keymap"`
	SmartTypography     *bool  `json:"smartTypography,omitempty"`
	HeadingMarkerReveal *bool  `json:"headingMarkerReveal,omitempty"`
	// VimVirtualImageRows is the retired boolean this setting grew from. It is
	// read once to migrate an old profile: unset or true means virtual lines,
	// an explicit false means the single-stop walk.
	VimVirtualImageRows *bool  `json:"vimVirtualImageRows,omitempty"`
	VimBlockWalk        string `json:"vimBlockWalk,omitempty"`
	CursorFade          *bool  `json:"cursorFade,omitempty"`
	SmoothCursor        *bool  `json:"smoothCursor,omitempty"`
	HideMouseCursor     *bool  `json:"hideMouseCursor,omitempty"`
	SearchMatchPulse    *bool  `json:"searchMatchPulse,omitempty"`
	VimYankFlash        *bool  `json:"vimYankFlash,omitempty"`
	// Wikilinks is the shape of the links Muse writes, as Obsidian's "Use
	// [[Wikilinks]]": unset keeps the vault's own links, false writes Markdown.
	Wikilinks *bool `json:"wikilinks,omitempty"`
	// FontSize and LineHeight are the body type the Settings panel edits.
	// Zero means the field was never written, so it reads as the shipped
	// default rather than as a document with no size or no leading.
	FontSize   float64 `json:"fontSize,omitempty"`
	LineHeight float64 `json:"lineHeight,omitempty"`
}

// The shipped body type: 15 DIP on a 1.5 line, the same defaults the editor's
// own Options apply when a caller leaves them zero.
const (
	DefaultFontSize   = 15.0
	DefaultLineHeight = 1.5
)

// VimBlockWalk spellings. They are the setting's persisted values and the
// names the settings panel asks for.
const (
	VimBlockWalkLines   = "lines"
	VimBlockWalkOneStop = "one-stop"
)

// AssistantTools controls which tool groups the assistant may invoke. These
// capabilities are persisted separately from transient chat/session state.
type AssistantTools struct {
	Browse bool `json:"browse"`
	Edit   bool `json:"edit"`
	Manage bool `json:"manage"`
}

// AssistantSettings is the user-owned provider and model configuration.
// Conversation messages, approvals, streaming and view state are runtime data.
type AssistantSettings struct {
	Provider string         `json:"provider,omitempty"`
	BaseURL  string         `json:"baseUrl"`
	APIKey   string         `json:"apiKey"`
	Model    string         `json:"model"`
	System   string         `json:"system,omitempty"`
	Tools    AssistantTools `json:"tools"`
}

const (
	AssistantProviderCustom = ""
	AssistantProviderMagpie = "magpie"
	AssistantMagpieBaseURL  = "http://127.0.0.1:3425/v1"
)

func DefaultAssistantTools() AssistantTools {
	return AssistantTools{Browse: true, Edit: true, Manage: true}
}

func (s AssistantSettings) UsesMagpie() bool { return s.Provider == AssistantProviderMagpie }

func DefaultPreferences() Preferences {
	return Preferences{Theme: ThemeSystem, WindowBlur: true, WindowOpacity: 0.7, TabsInside: true, SidebarOpen: true}
}

func DefaultEditorSettings() EditorSettings {
	return EditorSettings{
		Keymap: "default", VimBlockWalk: VimBlockWalkLines,
		FontSize: DefaultFontSize, LineHeight: DefaultLineHeight,
	}
}

func DefaultAssistantSettings() AssistantSettings {
	return AssistantSettings{Tools: DefaultAssistantTools()}
}

func NormalizePreferences(p Preferences) Preferences {
	if p.Theme != ThemeLight && p.Theme != ThemeDark && p.Theme != ThemeSystem {
		p.Theme = ThemeSystem
	}
	if p.WindowOpacity < 0.2 || p.WindowOpacity > 1 {
		p.WindowOpacity = 0.7
	}
	// A corrupt or oversized sidebar width is repaired here as well as in the
	// host: the file is written by hand and by older builds.
	if p.SidebarWidth < 0 || p.SidebarWidth != p.SidebarWidth {
		p.SidebarWidth = 0
	}
	p.Font = NormalizeFont(p.Font)
	return p
}

func NormalizeEditorSettings(settings EditorSettings) EditorSettings {
	if settings.Keymap != "vim" && settings.Keymap != "helix" {
		settings.Keymap = "default"
	}
	if settings.VimBlockWalk != VimBlockWalkLines && settings.VimBlockWalk != VimBlockWalkOneStop {
		// Migrate the retired boolean once: virtual rows on (or unset) is the
		// new lines walk; its explicit off is the closest single-stop walk.
		settings.VimBlockWalk = VimBlockWalkLines
		if settings.VimVirtualImageRows != nil && !*settings.VimVirtualImageRows {
			settings.VimBlockWalk = VimBlockWalkOneStop
		}
	}
	// The old key is not written again: keeping it would leave two settings
	// that disagree the next time one of them is changed.
	settings.VimVirtualImageRows = nil
	// An older profile predates the type fields, and a fresh struct has zero
	// values: both mean the reader never chose, so the default type applies.
	// The numbers are written on the next save, never as zero.
	if settings.FontSize <= 0 {
		settings.FontSize = DefaultFontSize
	}
	if settings.LineHeight <= 0 {
		settings.LineHeight = DefaultLineHeight
	}
	return settings
}

func DecodePreferences(data []byte) (Preferences, error) {
	p := DefaultPreferences()
	if err := json.Unmarshal(data, &p); err != nil {
		return DefaultPreferences(), err
	}
	return NormalizePreferences(p), nil
}

func EncodePreferences(p Preferences) ([]byte, error) {
	return json.MarshalIndent(NormalizePreferences(p), "", "  ")
}

func DecodeEditorSettings(data []byte) (EditorSettings, error) {
	var settings EditorSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return EditorSettings{}, err
	}
	return NormalizeEditorSettings(settings), nil
}

func EncodeEditorSettings(settings EditorSettings) ([]byte, error) {
	return json.MarshalIndent(NormalizeEditorSettings(settings), "", "  ")
}

func DecodeAssistantSettings(data []byte) (AssistantSettings, error) {
	var settings AssistantSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return DefaultAssistantSettings(), err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		settings.Tools = DefaultAssistantTools()
		return settings, nil
	}
	if _, exists := raw["tools"]; !exists {
		settings.Tools = DefaultAssistantTools()
	}
	return settings, nil
}

func EncodeAssistantSettings(settings AssistantSettings) ([]byte, error) {
	return json.MarshalIndent(settings, "", "  ")
}
