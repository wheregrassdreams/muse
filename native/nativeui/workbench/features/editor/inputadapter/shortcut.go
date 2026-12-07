package inputadapter

import (
	"strings"

	"github.com/wheregrassdreams/muse-editor/text"
)

// ShortcutCommand identifies a reusable rich-editor action. Hosts register
// these IDs with their own command implementation.
type ShortcutCommand uint8

const (
	ShortcutNone ShortcutCommand = iota
	ShortcutToggleTask
	ShortcutInsertCodeBlock
	ShortcutInsertTable
	ShortcutToggleStrike
	ShortcutUndo
	ShortcutRedo
	ShortcutSelectAll
	ShortcutCopy
	ShortcutCut
	ShortcutPaste
	ShortcutToggleBold
	ShortcutToggleItalic
	ShortcutToggleUnderline
	ShortcutToggleCode
	ShortcutToggleHighlight
	ShortcutInsertLink
	ShortcutSelectWord
	ShortcutSetHeading
	ShortcutShiftHeadingUp
	ShortcutShiftHeadingDown
	ShortcutToggleQuote
	ShortcutToggleOrderedList
	ShortcutToggleUnorderedList
	ShortcutInsertMathBlock
	ShortcutInsertTableRow
)

// String returns the stable command name the composition root uses for the
// display-only registry mirror.
func (c ShortcutCommand) String() string {
	switch c {
	case ShortcutToggleTask:
		return "toggle-task"
	case ShortcutInsertCodeBlock:
		return "insert-code-block"
	case ShortcutInsertTable:
		return "insert-table"
	case ShortcutToggleStrike:
		return "toggle-strike"
	case ShortcutUndo:
		return "undo"
	case ShortcutRedo:
		return "redo"
	case ShortcutSelectAll:
		return "select-all"
	case ShortcutCopy:
		return "copy"
	case ShortcutCut:
		return "cut"
	case ShortcutPaste:
		return "paste"
	case ShortcutToggleBold:
		return "toggle-bold"
	case ShortcutToggleItalic:
		return "toggle-italic"
	case ShortcutToggleUnderline:
		return "toggle-underline"
	case ShortcutToggleCode:
		return "toggle-code"
	case ShortcutToggleHighlight:
		return "toggle-highlight"
	case ShortcutInsertLink:
		return "insert-link"
	case ShortcutSelectWord:
		return "select-word"
	case ShortcutSetHeading:
		return "set-heading"
	case ShortcutShiftHeadingUp:
		return "heading-up"
	case ShortcutShiftHeadingDown:
		return "heading-down"
	case ShortcutToggleQuote:
		return "toggle-quote"
	case ShortcutToggleOrderedList:
		return "ordered-list"
	case ShortcutToggleUnorderedList:
		return "unordered-list"
	case ShortcutInsertMathBlock:
		return "insert-math-block"
	case ShortcutInsertTableRow:
		return "insert-table-row"
	}
	return "none"
}

// ShortcutSpec is one row of the editor's own shortcut table. The editor
// keeps the single declaration of what a key does; the composition root
// mirrors the table into the display registry without taking execution away
// from the editor. Chord is written in the keys package's syntax.
type ShortcutSpec struct {
	Chord   string
	Command ShortcutCommand
	// MacOnly and OtherOS restrict a row to one platform family.
	MacOnly bool
	OtherOS bool
	// AltFirst keeps the option-prefixed rows ahead of the command rows, as
	// the hand-written switch always matched them first.
	AltFirst bool
}

// Shortcuts is the editor's exhaustive shortcut declaration. Shortcut walks it
// in order, so the table and the dispatch can never disagree.
func Shortcuts() []ShortcutSpec {
	return []ShortcutSpec{
		// Option-first rows: these matched before any command row.
		{Chord: "Alt+X", Command: ShortcutToggleTask, AltFirst: true},
		{Chord: "Alt+C", Command: ShortcutInsertCodeBlock, AltFirst: true},
		{Chord: "Alt+T", Command: ShortcutInsertTable, AltFirst: true},
		{Chord: "Alt+Shift+5", Command: ShortcutToggleStrike, AltFirst: true},

		// Command rows.
		{Chord: "CmdOrCtrl+Z", Command: ShortcutUndo},
		{Chord: "CmdOrCtrl+Shift+Z", Command: ShortcutRedo},
		{Chord: "CmdOrCtrl+Y", Command: ShortcutRedo, OtherOS: true},
		{Chord: "CmdOrCtrl+A", Command: ShortcutSelectAll},
		{Chord: "CmdOrCtrl+C", Command: ShortcutCopy},
		{Chord: "CmdOrCtrl+X", Command: ShortcutCut},
		{Chord: "CmdOrCtrl+V", Command: ShortcutPaste},
		{Chord: "CmdOrCtrl+Shift+V", Command: ShortcutPaste},
		{Chord: "CmdOrCtrl+B", Command: ShortcutToggleBold},
		{Chord: "CmdOrCtrl+I", Command: ShortcutToggleItalic},
		{Chord: "CmdOrCtrl+U", Command: ShortcutToggleUnderline},
		{Chord: "CmdOrCtrl+E", Command: ShortcutToggleCode},
		{Chord: "CmdOrCtrl+Shift+`", Command: ShortcutToggleCode},
		{Chord: "CmdOrCtrl+Shift+X", Command: ShortcutToggleStrike},
		{Chord: "CmdOrCtrl+Shift+H", Command: ShortcutToggleHighlight},
		{Chord: "CmdOrCtrl+K", Command: ShortcutInsertLink},
		{Chord: "CmdOrCtrl+D", Command: ShortcutSelectWord},
		{Chord: "CmdOrCtrl+0", Command: ShortcutSetHeading},
		{Chord: "CmdOrCtrl+1", Command: ShortcutSetHeading},
		{Chord: "CmdOrCtrl+2", Command: ShortcutSetHeading},
		{Chord: "CmdOrCtrl+3", Command: ShortcutSetHeading},
		{Chord: "CmdOrCtrl+4", Command: ShortcutSetHeading},
		{Chord: "CmdOrCtrl+5", Command: ShortcutSetHeading},
		{Chord: "CmdOrCtrl+6", Command: ShortcutSetHeading},
		{Chord: "CmdOrCtrl+=", Command: ShortcutShiftHeadingUp},
		{Chord: "CmdOrCtrl+-", Command: ShortcutShiftHeadingDown},
		{Chord: "CmdOrCtrl+Shift+Q", Command: ShortcutToggleQuote},
		{Chord: "CmdOrCtrl+Shift+[", Command: ShortcutToggleOrderedList},
		{Chord: "CmdOrCtrl+Shift+]", Command: ShortcutToggleUnorderedList},
		{Chord: "CmdOrCtrl+Shift+K", Command: ShortcutInsertCodeBlock},
		{Chord: "CmdOrCtrl+Shift+M", Command: ShortcutInsertMathBlock},
		{Chord: "CmdOrCtrl+Enter", Command: ShortcutInsertTableRow, MacOnly: true},
		{Chord: "Ctrl+Enter", Command: ShortcutInsertTableRow, OtherOS: true},
	}
}

// Shortcut resolves standard editor shortcuts without performing an edit.
func Shortcut(event text.KeyEvent, isMac bool) ShortcutCommand {
	key := normalizeShortcutKey(event.Key)
	mods := event.Modifiers
	shift := mods&text.ModShift != 0
	alt := mods&text.ModAlt != 0
	command := mods&text.ModMeta != 0 || !isMac && mods&text.ModControl != 0
	for _, spec := range Shortcuts() {
		if matchesShortcut(spec, key, command, alt, shift, isMac) {
			return spec.Command
		}
	}
	return ShortcutNone
}

func normalizeShortcutKey(key string) string {
	if len(key) == 1 && key[0] >= 'a' && key[0] <= 'z' {
		return strings.ToUpper(key)
	}
	return key
}

func matchesShortcut(spec ShortcutSpec, key string, command, alt, shift, isMac bool) bool {
	if spec.MacOnly && !isMac || spec.OtherOS && isMac {
		return false
	}
	if spec.AltFirst {
		// The option rows deliberately ignored the command modifier: that is
		// the behavior the switch always had, and changing it here would move
		// keys the editor owns.
		return alt && key == chordKey(spec.Chord) && shift == strings.Contains(spec.Chord, "Shift")
	}
	if alt || !command {
		return false
	}
	if key != chordKey(spec.Chord) {
		return false
	}
	return shift == strings.Contains(spec.Chord, "Shift")
}

// chordKey returns the final key token of a chord written in keys syntax.
func chordKey(chord string) string {
	if i := strings.LastIndex(chord, "+"); i >= 0 {
		return chord[i+1:]
	}
	return chord
}
