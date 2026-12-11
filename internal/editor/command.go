package editor

import editormenu "github.com/wheregrassdreams/tarn/internal/editor/menu"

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
	id      commandID
	enabled func(*Editor) bool
	run     func(*Editor, command)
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
		{id: commandCopy, enabled: hasTextSelection, run: func(e *Editor, _ command) { e.Copy() }},
		{id: commandCut, enabled: hasTextSelection, run: func(e *Editor, _ command) { e.Cut() }},
		{id: commandPaste, run: func(e *Editor, _ command) { e.Paste(false) }},
		{id: commandPastePlain, run: func(e *Editor, _ command) { e.Paste(true) }},
		{id: commandSelectAll, run: func(e *Editor, _ command) { e.SelectAll() }},
		{id: commandUndo, run: func(e *Editor, _ command) { e.Undo() }},
		{id: commandRedo, run: func(e *Editor, _ command) { e.Redo() }},
		{id: commandDelete, run: func(e *Editor, _ command) { e.deleteSelection() }},
		{id: commandBold, run: func(e *Editor, _ command) { e.ToggleBold() }},
		{id: commandItalic, run: func(e *Editor, _ command) { e.ToggleItalic() }},
		{id: commandUnderline, run: func(e *Editor, _ command) { e.ToggleUnderline() }},
		{id: commandStrike, run: func(e *Editor, _ command) { e.ToggleStrike() }},
		{id: commandCode, run: func(e *Editor, _ command) { e.ToggleCode() }},
		{id: commandHighlight, run: func(e *Editor, _ command) { e.ToggleHighlight() }},
		{id: commandLink, run: func(e *Editor, _ command) { e.InsertLink() }},
		{id: commandToggleQuote, run: func(e *Editor, _ command) { e.ToggleQuote() }},
		{id: commandOrderedList, run: func(e *Editor, _ command) { e.ToggleList("1.") }},
		{id: commandUnorderedList, run: func(e *Editor, _ command) { e.ToggleList("-") }},
		{id: commandTaskList, run: func(e *Editor, _ command) { e.ToggleList("- [ ]") }},
		{id: commandInsertCodeBlock, run: func(e *Editor, _ command) { e.InsertCodeBlock() }},
		{id: commandInsertMathBlock, run: func(e *Editor, _ command) { e.InsertMathBlock() }},
		{id: commandInsertTable, run: func(e *Editor, _ command) { e.InsertTable(3, 3) }},
		{id: commandInsertRule, run: func(e *Editor, _ command) { e.InsertRule() }},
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

// formatCommands is the format submenu, in display order.

// paragraphGroups is the paragraph submenu after the heading block, split by
// the separators the menu shows.

// commandEnabled answers enablement once for every surface. A command without
// a predicate is always available.
func (e *Editor) commandEnabled(id commandID) bool {
	spec, ok := commandSpecFor(id)
	if !ok {
		return false
	}
	return spec.enabled == nil || spec.enabled(e)
}

// menuCommands is the bridge between the shared menu model and the editor's
// command actions. Both the context menu and the platform menu call RunCommand,
// so a menu row cannot point at a different action in either surface.
var menuCommands map[editormenu.ID]commandID

func init() {
	menuCommands = map[editormenu.ID]commandID{
		editormenu.Copy: commandCopy, editormenu.Cut: commandCut,
		editormenu.Paste: commandPaste, editormenu.PastePlain: commandPastePlain,
		editormenu.Bold: commandBold, editormenu.Italic: commandItalic,
		editormenu.Underline: commandUnderline, editormenu.Strike: commandStrike,
		editormenu.Code: commandCode, editormenu.Highlight: commandHighlight,
		editormenu.Link:  commandLink,
		editormenu.Quote: commandToggleQuote, editormenu.OrderedList: commandOrderedList,
		editormenu.UnorderedList: commandUnorderedList, editormenu.TaskList: commandTaskList,
		editormenu.CodeBlock: commandInsertCodeBlock, editormenu.MathBlock: commandInsertMathBlock,
		editormenu.Table: commandInsertTable, editormenu.Rule: commandInsertRule,
		editormenu.Heading1: commandHeading, editormenu.Heading2: commandHeading,
		editormenu.Heading3: commandHeading, editormenu.Heading4: commandHeading,
		editormenu.Heading5: commandHeading, editormenu.Heading6: commandHeading,
		editormenu.Body: commandHeading,
	}
}

// RunCommand runs a menu row. It is the single entry point shared by the
// in-editor menu, the platform native menu and future command surfaces.
func (e *Editor) RunCommand(id editormenu.ID, level int) bool {
	cid, ok := menuCommands[id]
	if !ok {
		return false
	}
	return e.execute(command{id: cid, level: level})
}

// CommandEnabled reports whether a menu row is currently available.
func (e *Editor) CommandEnabled(id editormenu.ID) bool {
	cid, ok := menuCommands[id]
	if !ok {
		return false
	}
	return e.commandEnabled(cid)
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
