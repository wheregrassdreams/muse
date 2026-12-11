package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
)

// commandID names one user-visible editor command. A command is the single
// action behind its shortcut, native menu item and in-editor menu entry; the
// adapters differ, the action does not.
type commandID uint8

const (
	commandCopy commandID = iota
	commandCut
	commandPaste
	commandPastePlain
	commandSelectAll
	commandUndo
	commandRedo
	commandDelete
	commandBold
	commandItalic
	commandUnderline
	commandStrike
	commandCode
	commandHighlight
	commandLink
	commandToggleQuote
	commandOrderedList
	commandUnorderedList
	commandTaskList
	commandInsertCodeBlock
	commandInsertMathBlock
	commandInsertTable
	commandInsertRule
	commandHeading
	commandHeadingUp
	commandHeadingDown
)

// commandSpec is the one description of a command: how it is labelled in a
// menu, which accelerator it advertises, and what it runs.
type commandSpec struct {
	id          commandID
	label       func() string
	mods        ui.Modifiers
	key         ui.Key
	hasShortcut bool
	enabled     func(*Editor) bool
	run         func(*Editor, command)
}

// command is one invocation of a command. Most commands need no arguments;
// heading and shift commands carry the level or direction their adapter
// resolved.
type command struct {
	id        commandID
	level     int
	direction int
}

var commandSpecs []commandSpec

func init() {
	commandSpecs = []commandSpec{
		{id: commandCopy, label: i18n.CommonCopyAction, mods: ui.Cmd, key: ui.KeyC, hasShortcut: true, enabled: hasTextSelection, run: func(e *Editor, _ command) { e.Copy() }},
		{id: commandCut, label: i18n.CommonCutAction, mods: ui.Cmd, key: ui.KeyX, hasShortcut: true, enabled: hasTextSelection, run: func(e *Editor, _ command) { e.Cut() }},
		{id: commandPaste, label: i18n.CommonPasteAction, mods: ui.Cmd, key: ui.KeyV, hasShortcut: true, run: func(e *Editor, _ command) { e.Paste(false) }},
		{id: commandPastePlain, label: i18n.CommonPastePlainText, mods: ui.Cmd | ui.Shift, key: ui.KeyV, hasShortcut: true, run: func(e *Editor, _ command) { e.Paste(true) }},
		{id: commandSelectAll, run: func(e *Editor, _ command) { e.SelectAll() }},
		{id: commandUndo, run: func(e *Editor, _ command) { e.Undo() }},
		{id: commandRedo, run: func(e *Editor, _ command) { e.Redo() }},
		{id: commandDelete, run: func(e *Editor, _ command) { e.deleteSelection() }},
		{id: commandBold, label: i18n.FormatBold, mods: ui.Cmd, key: ui.KeyB, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleBold() }},
		{id: commandItalic, label: i18n.FormatItalic, mods: ui.Cmd, key: ui.KeyI, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleItalic() }},
		{id: commandUnderline, label: i18n.FormatUnderline, mods: ui.Cmd, key: ui.KeyU, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleUnderline() }},
		{id: commandStrike, label: i18n.FormatStrike, mods: ui.Cmd | ui.Shift, key: ui.KeyX, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleStrike() }},
		{id: commandCode, label: i18n.FormatInlineCode, mods: ui.Cmd, key: ui.KeyE, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleCode() }},
		{id: commandHighlight, label: i18n.FormatHighlight, mods: ui.Cmd | ui.Shift, key: ui.KeyH, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleHighlight() }},
		{id: commandLink, label: i18n.FormatLink, mods: ui.Cmd, key: ui.KeyK, hasShortcut: true, run: func(e *Editor, _ command) { e.InsertLink() }},
		{id: commandToggleQuote, label: i18n.ParagraphQuote, mods: ui.Cmd | ui.Shift, key: ui.KeyQ, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleQuote() }},
		{id: commandOrderedList, label: i18n.ParagraphOrderedList, mods: ui.Cmd | ui.Shift, key: ui.KeyBracketLeft, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleList("1.") }},
		{id: commandUnorderedList, label: i18n.ParagraphUnorderedList, mods: ui.Cmd | ui.Shift, key: ui.KeyBracketRight, hasShortcut: true, run: func(e *Editor, _ command) { e.ToggleList("-") }},
		{id: commandTaskList, label: i18n.ParagraphTaskList, run: func(e *Editor, _ command) { e.ToggleList("- [ ]") }},
		{id: commandInsertCodeBlock, label: i18n.ParagraphCodeBlock, mods: ui.Cmd | ui.Shift, key: ui.KeyK, hasShortcut: true, run: func(e *Editor, _ command) { e.InsertCodeBlock() }},
		{id: commandInsertMathBlock, label: i18n.ParagraphMathBlock, mods: ui.Cmd | ui.Shift, key: ui.KeyM, hasShortcut: true, run: func(e *Editor, _ command) { e.InsertMathBlock() }},
		{id: commandInsertTable, label: i18n.ParagraphTable, mods: ui.Cmd | ui.Alt, key: ui.KeyT, hasShortcut: true, run: func(e *Editor, _ command) { e.InsertTable(3, 3) }},
		{id: commandInsertRule, label: i18n.ParagraphRule, run: func(e *Editor, _ command) { e.InsertRule() }},
		{id: commandHeading, run: func(e *Editor, c command) { e.SetHeading(c.level) }},
		{id: commandHeadingUp, run: func(e *Editor, _ command) { e.ShiftHeading(1) }},
		{id: commandHeadingDown, run: func(e *Editor, _ command) { e.ShiftHeading(-1) }},
	}
}

func hasTextSelection(e *Editor) bool {
	a, z := e.selection()
	return a != z
}

// editCommands is the clipboard group at the top of the context menu.
var editCommands = []commandID{commandCut, commandCopy, commandPaste, commandPastePlain}

// commandEnabled answers enablement once for every surface. A command without
// a predicate is always available.
func (e *Editor) commandEnabled(id commandID) bool {
	spec, ok := commandSpecFor(id)
	if !ok {
		return false
	}
	return spec.enabled == nil || spec.enabled(e)
}

// formatCommands is the format submenu, in display order.
var formatCommands = []commandID{
	commandBold, commandItalic, commandUnderline, commandStrike,
	commandCode, commandHighlight, commandLink,
}

// paragraphGroups is the paragraph submenu after the heading block, split by
// the separators the menu shows.
var paragraphGroups = [][]commandID{
	{commandToggleQuote, commandOrderedList, commandUnorderedList, commandTaskList},
	{commandInsertCodeBlock, commandInsertMathBlock, commandInsertTable, commandInsertRule},
}

func commandSpecFor(id commandID) (commandSpec, bool) {
	for _, spec := range commandSpecs {
		if spec.id == id {
			return spec, true
		}
	}
	return commandSpec{}, false
}

// Execute runs one argument-less command. Enablement is the command's own
// question; callers do not re-derive it.
func (e *Editor) Execute(id commandID) bool {
	return e.execute(command{id: id})
}

func (e *Editor) execute(cmd command) bool {
	spec, ok := commandSpecFor(cmd.id)
	if !ok || spec.run == nil {
		return false
	}
	spec.run(e, cmd)
	return true
}
