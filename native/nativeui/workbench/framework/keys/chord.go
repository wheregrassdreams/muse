// Package keys is the workbench's single source of truth for keyboard
// bindings and for the shortcuts it presents.
//
// A Binding says which chords run an action, in which scope, and who executes
// it. Every surface that shows a shortcut — the native menu, the command
// palette, tooltips and the context menu — asks this package for the display
// string of a binding ID; no surface writes a chord literal of its own. The
// package depends on the toolkit and the standard library only: the editor
// table is mirrored into it by the composition root, never the other way
// round.
package keys

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ID is a stable, dot-separated binding identifier ("file.save",
// "editor.format.bold", "quickopen.next"). Menus, tooltips, tests and the
// palette address bindings by it.
type ID string

// Scope is the focus tier a binding belongs to. The router never reimplements
// the toolkit's focus chain: each scope's bindings are declared on that
// scope's element, and the chain decides the winner.
type Scope string

const (
	// ScopeModal belongs to dialogs and sheets.
	ScopeModal Scope = "modal"
	// ScopePalette is the command palette.
	ScopePalette Scope = "palette"
	// ScopeQuickOpen is the Quick Open overlay.
	ScopeQuickOpen Scope = "quickopen"
	// ScopePreview is a full-window preview (image, diagram).
	ScopePreview Scope = "preview"
	// ScopePanel is a focused side panel (files, search, outline, assistant).
	ScopePanel Scope = "panel"
	// ScopeEditor is the body editor. Its bindings are display-only here.
	ScopeEditor Scope = "editor"
	// ScopeTabs is the tab strip.
	ScopeTabs Scope = "tabs"
	// ScopeGlobal is the window-level application scope.
	ScopeGlobal Scope = "global"
)

// Owner says who executes a binding.
type Owner uint8

const (
	// OwnerExecutor is executed by the router (window level) or by the
	// element the binding is declared on (focus subtree).
	OwnerExecutor Owner = iota
	// OwnerEditor is executed by the editor's HandleInput. The registry
	// mirrors it for display only; the router never registers it.
	OwnerEditor
	// OwnerDisplay is executed by the surface that already owns the key
	// (a full-window preview, for instance). The registry describes it for
	// display; the router never executes it.
	OwnerDisplay
)

// Repeat is a binding's key-repeat policy.
type Repeat uint8

const (
	// RepeatReject runs once per press; auto-repeat is consumed, not run.
	RepeatReject Repeat = iota
	// RepeatAllow runs on every auto-repeat, for navigation.
	RepeatAllow
)

// Mods is a chord's modifier set. ModPrimary is the platform's shortcut
// modifier (Command on macOS, Control elsewhere); ModControl is the physical
// Control key, which is different on macOS.
type Mods uint8

const (
	ModShift Mods = 1 << iota
	ModControl
	ModAlt
	ModPrimary
)

// Platform is a display and matching platform.
type Platform string

const (
	Darwin  Platform = "darwin"
	Windows Platform = "windows"
	Linux   Platform = "linux"
)

// PlatformFromGOOS maps a GOOS name onto a Platform.
func PlatformFromGOOS(goos string) Platform {
	switch goos {
	case "darwin":
		return Darwin
	case "windows":
		return Windows
	default:
		return Linux
	}
}

// FromRuntime reports the platform this process runs on.
func FromRuntime() Platform { return PlatformFromGOOS(runtime.GOOS) }

func (p Platform) isDarwin() bool { return p == Darwin }

// PlatformMask says which platforms a chord exists on.
type PlatformMask uint8

const (
	// MaskDarwin means the chord exists on macOS.
	MaskDarwin PlatformMask = 1 << iota
	// MaskOther means the chord exists on Windows and Linux.
	MaskOther
	// MaskAll is the default: every platform.
	MaskAll = MaskDarwin | MaskOther
)

// Matches reports whether the chord exists on p. A zero mask means all.
func (m PlatformMask) Matches(p Platform) bool {
	if m == 0 || m == MaskAll {
		return true
	}
	if p.isDarwin() {
		return m&MaskDarwin != 0
	}
	return m&MaskOther != 0
}

// Key is a canonical logical key name ("A", "BracketLeft", "PageUp", "F5").
type Key string

// Chord is one key combination in a binding. Hidden marks an alias that runs
// but never appears in a hint, menu accelerator, tooltip or cheat sheet.
type Chord struct {
	Mods      Mods
	Key       Key
	Platforms PlatformMask
	Hidden    bool
}

var namedKeys = map[string]Key{
	"escape": "Escape", "esc": "Escape",
	"enter": "Enter", "return": "Enter",
	"tab": "Tab", "space": "Space", "backspace": "Backspace",
	"delete": "Delete", "del": "Delete", "insert": "Insert", "ins": "Insert",
	"home": "Home", "end": "End",
	"pageup": "PageUp", "pagedown": "PageDown",
	"up": "Up", "down": "Down", "left": "Left", "right": "Right",
	"bracketleft": "[", "bracketright": "]",
	"comma": ",", "period": ".", "slash": "/", "backslash": `\`,
	"semicolon": ";", "quote": "'", "backquote": "`",
	"equal": "=", "minus": "-", "plus": "+",
	"contextmenu": "ContextMenu",
}

// namedKeyAliases are the canonical names accepted for punctuation keys, so a
// caller may write either "[" or "BracketLeft".
var namedKeyAliases = map[Key]string{
	"[": "BracketLeft", "]": "BracketRight",
	",": "Comma", ".": "Period", "/": "Slash", `\`: "Backslash",
	";": "Semicolon", "'": "Quote", "`": "Backquote",
	"=": "Equal", "-": "Minus", "+": "Plus",
}

func init() {
	for i := 1; i <= 24; i++ {
		name := fmt.Sprintf("F%d", i)
		namedKeys[strings.ToLower(name)] = Key(name)
	}
}

// Parse parses a chord such as "CmdOrCtrl+Shift+L", "Ctrl+Tab", "Alt+Up",
// "F5" or "CmdOrCtrl++". Cmd and Super are rejected: they name the physical
// Super key in the toolkit and are never what the application means.
func Parse(s string) (Chord, error) {
	var chord Chord
	parts := splitChord(s)
	if len(parts) == 0 {
		return chord, fmt.Errorf("keys: empty chord")
	}
	chord.Platforms = MaskAll
	for i, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			return chord, fmt.Errorf("keys: invalid chord %q", s)
		}
		last := i == len(parts)-1
		if mod, ok := parseModifier(part); ok && !last {
			chord.Mods |= mod
			continue
		}
		if !last {
			return chord, fmt.Errorf("keys: unknown modifier %q in %q", part, s)
		}
		key, ok := normalizeKey(part)
		if !ok {
			return chord, fmt.Errorf("keys: unknown key %q in %q", part, s)
		}
		chord.Key = key
	}
	if chord.Key == "" {
		return chord, fmt.Errorf("keys: chord %q has no key", s)
	}
	return chord, nil
}

// MustParse parses a chord and panics on a malformed one. It is for the
// composition root, where a bad literal is a programming error.
func MustParse(s string) Chord {
	chord, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return chord
}

func splitChord(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if strings.HasSuffix(s, "++") {
		return append(strings.Split(s[:len(s)-2], "+"), "+")
	}
	if s == "+" {
		return []string{"+"}
	}
	return strings.Split(s, "+")
}

func parseModifier(part string) (Mods, bool) {
	switch strings.ToLower(strings.TrimSpace(part)) {
	case "cmdorctrl", "commandorcontrol", "primary":
		return ModPrimary, true
	case "ctrl", "control":
		return ModControl, true
	case "alt", "option", "opt":
		return ModAlt, true
	case "shift":
		return ModShift, true
	}
	return 0, false
}

func normalizeKey(raw string) (Key, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if len(raw) == 1 {
		c := raw[0]
		switch {
		case c >= 'a' && c <= 'z':
			return Key(strings.ToUpper(raw)), true
		case c >= 'A' && c <= 'Z':
			return Key(raw), true
		case c >= '0' && c <= '9':
			return Key(raw), true
		}
		if _, ok := namedKeyAliases[Key(raw)]; ok {
			return Key(raw), true
		}
	}
	if key, ok := namedKeys[strings.ToLower(raw)]; ok {
		return key, true
	}
	return "", false
}

// CanonicalKey returns the punctuation alias name for a key, or the key
// itself for a named or alphanumeric one.
func (k Key) Canonical() string {
	if name, ok := namedKeyAliases[k]; ok {
		return name
	}
	return string(k)
}

// Display formats the chord for the platform: ⌘⇧L on macOS and
// Ctrl+Shift+L elsewhere. It never returns a literal Cmd on Windows/Linux.
func (c Chord) Display(p Platform) string {
	key := c.displayKey(p)
	if !p.isDarwin() {
		var parts []string
		if c.Mods&ModPrimary != 0 {
			parts = append(parts, "Ctrl")
		}
		if c.Mods&ModControl != 0 {
			parts = append(parts, "Ctrl")
		}
		if c.Mods&ModAlt != 0 {
			parts = append(parts, "Alt")
		}
		if c.Mods&ModShift != 0 {
			parts = append(parts, "Shift")
		}
		return strings.Join(append(parts, key), "+")
	}
	var b strings.Builder
	// Menu glyph order: the platform command, then Control, Option and
	// Shift. ⌘⇧L is the form macOS users read in every app's menus.
	if c.Mods&ModPrimary != 0 {
		b.WriteString("⌘")
	}
	if c.Mods&ModControl != 0 {
		b.WriteString("⌃")
	}
	if c.Mods&ModAlt != 0 {
		b.WriteString("⌥")
	}
	if c.Mods&ModShift != 0 {
		b.WriteString("⇧")
	}
	b.WriteString(key)
	return b.String()
}

func (c Chord) displayKey(p Platform) string {
	key := string(c.Key)
	if p.isDarwin() {
		switch c.Key {
		case "Escape":
			return "esc"
		case "Enter":
			return "↩"
		case "Tab":
			return "⇥"
		case "Space":
			return "space"
		case "Backspace":
			return "⌫"
		case "Delete":
			return "⌦"
		case "Up":
			return "↑"
		case "Down":
			return "↓"
		case "Left":
			return "←"
		case "Right":
			return "→"
		case "PageUp":
			return "⇞"
		case "PageDown":
			return "⇟"
		case "Home":
			return "↖"
		case "End":
			return "↘"
		}
		return key
	}
	switch c.Key {
	case "Escape":
		return "Esc"
	case "Space":
		return "Space"
	}
	return key
}

// Accelerator formats the chord in the toolkit's menu accelerator grammar:
// "CmdOrCtrl+Shift+L", "Ctrl+Tab", "CmdOrCtrl++". The order is the canonical
// one MyGo parses.
func (c Chord) Accelerator() string {
	var parts []string
	if c.Mods&ModPrimary != 0 {
		parts = append(parts, "CmdOrCtrl")
	}
	if c.Mods&ModControl != 0 {
		parts = append(parts, "Ctrl")
	}
	if c.Mods&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if c.Mods&ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if c.Key == "+" {
		if len(parts) == 0 {
			return "+"
		}
		return strings.Join(parts, "+") + "++"
	}
	return strings.Join(append(parts, acceleratorKey(c.Key)), "+")
}

func acceleratorKey(key Key) string {
	switch key {
	case "Escape", "Enter", "Tab", "Space", "Backspace", "Delete", "Insert",
		"Home", "End", "PageUp", "PageDown", "Up", "Down", "Left", "Right",
		"ContextMenu":
		return string(key)
	}
	if name := key.Canonical(); name != string(key) {
		return string(key)
	}
	if len(key) == 1 {
		return string(key)
	}
	return string(key)
}

// UI maps the chord onto the toolkit's modifier and key values. This is the
// package's only boundary with ui.
func (c Chord) UI() (ui.Modifiers, ui.Key) {
	var mods ui.Modifiers
	if c.Mods&ModPrimary != 0 {
		mods |= ui.Cmd
	}
	if c.Mods&ModControl != 0 {
		mods |= ui.Ctrl
	}
	if c.Mods&ModAlt != 0 {
		mods |= ui.Alt
	}
	if c.Mods&ModShift != 0 {
		mods |= ui.Shift
	}
	return mods, uiKey(c.Key)
}

func uiKey(key Key) ui.Key {
	switch key {
	case "Escape":
		return ui.KeyEscape
	case "Enter":
		return ui.KeyEnter
	case "Tab":
		return ui.KeyTab
	case "Space":
		return ui.KeySpace
	case "Backspace":
		return ui.KeyBackspace
	case "Delete":
		return ui.KeyDelete
	case "Insert":
		return ui.KeyInsert
	case "Home":
		return ui.KeyHome
	case "End":
		return ui.KeyEnd
	case "PageUp":
		return ui.KeyPageUp
	case "PageDown":
		return ui.KeyPageDown
	case "Left":
		return ui.KeyLeft
	case "Right":
		return ui.KeyRight
	case "Up":
		return ui.KeyUp
	case "Down":
		return ui.KeyDown
	case "[":
		return ui.KeyBracketLeft
	case "]":
		return ui.KeyBracketRight
	case ",":
		return ui.KeyComma
	case ".":
		return ui.KeyPeriod
	case "/":
		return ui.KeySlash
	case `\`:
		return ui.KeyBackslash
	case ";":
		return ui.KeySemicolon
	case "'":
		return ui.KeyQuote
	case "`":
		return ui.KeyBackquote
	case "=":
		return ui.KeyEqual
	case "-":
		return ui.KeyMinus
	case "ContextMenu":
		return ui.KeyContextMenu
	}
	if len(key) == 1 {
		switch {
		case key >= "A" && key <= "Z":
			return ui.KeyA + ui.Key(key[0]-'A')
		case key >= "0" && key <= "9":
			return ui.Key0 + ui.Key(key[0]-'0')
		}
	}
	if strings.HasPrefix(string(key), "F") {
		var n int
		if _, err := fmt.Sscanf(string(key), "F%d", &n); err == nil && n >= 1 && n <= 12 {
			return ui.KeyF1 + ui.Key(n-1)
		}
	}
	return ui.KeyUnknown
}

// Matches reports whether the chord exists on p.
func (c Chord) Matches(p Platform) bool { return c.Platforms.Matches(p) }
