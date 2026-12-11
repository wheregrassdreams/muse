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
)

// commandSpec is the one description of a command: how it is labelled in a
// menu, which accelerator it advertises, and what it runs.
type commandSpec struct {
	id          commandID
	label       func() string
	mods        ui.Modifiers
	key         ui.Key
	hasShortcut bool
	run         func(*Editor)
}

var commandSpecs []commandSpec

func init() {
	commandSpecs = []commandSpec{
		{id: commandCopy, run: func(e *Editor) { e.Copy() }},
		{id: commandCut, run: func(e *Editor) { e.Cut() }},
		{id: commandPaste, run: func(e *Editor) { e.Paste(false) }},
		{id: commandPastePlain, run: func(e *Editor) { e.Paste(true) }},
		{id: commandSelectAll, run: func(e *Editor) { e.SelectAll() }},
		{id: commandUndo, run: func(e *Editor) { e.Undo() }},
		{id: commandRedo, run: func(e *Editor) { e.Redo() }},
		{id: commandDelete, run: func(e *Editor) { e.deleteSelection() }},
		{id: commandBold, label: i18n.FormatBold, mods: ui.Cmd, key: ui.KeyB, hasShortcut: true, run: func(e *Editor) { e.ToggleBold() }},
		{id: commandItalic, label: i18n.FormatItalic, mods: ui.Cmd, key: ui.KeyI, hasShortcut: true, run: func(e *Editor) { e.ToggleItalic() }},
		{id: commandUnderline, label: i18n.FormatUnderline, mods: ui.Cmd, key: ui.KeyU, hasShortcut: true, run: func(e *Editor) { e.ToggleUnderline() }},
		{id: commandStrike, label: i18n.FormatStrike, mods: ui.Cmd | ui.Shift, key: ui.KeyX, hasShortcut: true, run: func(e *Editor) { e.ToggleStrike() }},
		{id: commandCode, label: i18n.FormatInlineCode, mods: ui.Cmd, key: ui.KeyE, hasShortcut: true, run: func(e *Editor) { e.ToggleCode() }},
		{id: commandHighlight, label: i18n.FormatHighlight, mods: ui.Cmd | ui.Shift, key: ui.KeyH, hasShortcut: true, run: func(e *Editor) { e.ToggleHighlight() }},
		{id: commandLink, label: i18n.FormatLink, mods: ui.Cmd, key: ui.KeyK, hasShortcut: true, run: func(e *Editor) { e.InsertLink() }},
		{id: commandToggleQuote, run: func(e *Editor) { e.ToggleQuote() }},
		{id: commandOrderedList, run: func(e *Editor) { e.ToggleList("1.") }},
		{id: commandUnorderedList, run: func(e *Editor) { e.ToggleList("-") }},
		{id: commandTaskList, run: func(e *Editor) { e.ToggleList("- [ ]") }},
		{id: commandInsertCodeBlock, run: func(e *Editor) { e.InsertCodeBlock() }},
		{id: commandInsertMathBlock, run: func(e *Editor) { e.InsertMathBlock() }},
		{id: commandInsertTable, run: func(e *Editor) { e.InsertTable(3, 3) }},
		{id: commandInsertRule, run: func(e *Editor) { e.InsertRule() }},
	}
}

// formatCommands is the format submenu, in display order.
var formatCommands = []commandID{
	commandBold, commandItalic, commandUnderline, commandStrike,
	commandCode, commandHighlight, commandLink,
}

func commandSpecFor(id commandID) (commandSpec, bool) {
	for _, spec := range commandSpecs {
		if spec.id == id {
			return spec, true
		}
	}
	return commandSpec{}, false
}

// Execute runs one command. Enablement is the command's own question; callers
// do not re-derive it.
func (e *Editor) Execute(id commandID) bool {
	spec, ok := commandSpecFor(id)
	if !ok || spec.run == nil {
		return false
	}
	spec.run(e)
	return true
}
