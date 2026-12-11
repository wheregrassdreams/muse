package editor

import (
	inlineblock "github.com/wheregrassdreams/muse-editor/markdown/inline"
	"github.com/wheregrassdreams/muse-editor/markdown/paragraph"
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	"github.com/wheregrassdreams/muse-editor/text/input"
	"github.com/wheregrassdreams/muse-editor/text/layout"
	textvim "github.com/wheregrassdreams/muse-editor/text/vim"
	editormenu "github.com/wheregrassdreams/tarn/internal/editor/menu"
	"sort"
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

// editOperator is the semantic verb of a modal edit: delete, change or yank.
// Keymaps and table menus parse their own spelling once; the editor core only
// sees this value.
type editOperator uint8

const (
	operatorDelete editOperator = iota + 1
	operatorChange
	operatorYank
)

func (o editOperator) String() string {
	switch o {
	case operatorDelete:
		return "d"
	case operatorChange:
		return "c"
	case operatorYank:
		return "y"
	default:
		return ""
	}
}

func editOperatorOf(name string) (editOperator, bool) {
	switch name {
	case "d":
		return operatorDelete, true
	case "c":
		return operatorChange, true
	case "y":
		return operatorYank, true
	default:
		return 0, false
	}
}

// ToggleHighlight applies the source-level highlight plan selected from the
// current parser range. Delimiter recognition stays in the inline domain;
// this adapter owns only the live Editor transaction and selection update.
func (e *Editor) ToggleHighlight() {
	e.layoutIfNeeded()
	a, z := e.selection()
	if unit := e.unitAt(e.Caret()); unit != nil && unit.id >= 0 && unit.isText() {
		inlines := e.p.Parser().Inlines(unit.id)
		best := inlineblock.HighlightMark{From: -1}
		for _, mark := range inlineblock.AllHighlightRanges(e.Source(), inlines, 0, len(inlines)) {
			if mark.Open && mark.From <= a && z <= mark.To &&
				(best.From < 0 || mark.To-mark.From < best.To-best.From) {
				best = mark
			}
		}
		if best.From >= 0 {
			e.begin(stepEdit)
			e.replace(best.To-2, best.To, "")
			e.replace(best.From, best.From+2, "")
			e.commit(max(a-2, best.From), max(min(z, best.To-2)-2, best.From))
			return
		}
	}
	e.wrapInline("==", "==")
}

// ReplaceSystemAll applies application-managed source through the Session's
// system-patch primitive. The Session owns source offsets, selection mapping,
// and history folding; this adapter refreshes the derived editor projection.
func (e *Editor) ReplaceSystemAll(source string) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if e.editBatch != nil {
		e.commit(e.Caret(), e.Caret())
	}
	patch, ok := e.Session.PlanSystemPatch(source)
	if !ok {
		return
	}
	metadata := e.Session.CaptureHistory()
	if _, err := e.Session.ApplySystemPatch(patch, metadata, metadata); err != nil {
		panic(err)
	}
	e.pending, e.pendingMulti = nil, false
	e.parsed.clear()
	e.sync()
	e.changed()
	e.invalidate()
}

// ApplyOperation executes a keymap-neutral editor intent through the shared
// session contract used by both keymaps and native UI adapters.
func (e *Editor) ApplyOperation(op input.Operation) bool {
	return e.Session.ApplyOperation(op)
}

// applyOperation owns the editor-specific effects of a semantic operation.
// Source, selection and undo state remain canonical in Session.
func (e *Editor) applyOperation(op input.Operation) bool {
	count := max(1, op.Count)
	switch op.Kind {
	case input.OperationBeginCharacterFind:
		e.vimController().SetAwaitingCharacter(op.Direction, op.Till, count)
		return true
	case input.OperationFindCharacter:
		return e.findCharacter(op.Character, op.Direction, op.Till, count)
	case input.OperationRepeatCharacterFind:
		return e.repeatCharacterFind(op.Reverse, count)
	case input.OperationBeginReplace:
		e.vimController().SetAwaitingReplacement(count)
		return true
	case input.OperationReplaceCharacter:
		e.modalReplace(count, op.Character)
		return true
	case input.OperationMoveHorizontal:
		e.moveHorizontalOperation(op.Direction, op.Extend, op.WithinLine)
		return true
	case input.OperationPutRegister:
		return e.putRegister(op.Before, count)
	case input.OperationBeginSearch:
		e.modalStartSearch(op.Direction)
		return true
	case input.OperationSubmitSearch:
		e.modalSubmitSearch()
		return true
	case input.OperationCancelSearch:
		e.modalCancelSearch()
		return true
	case input.OperationRepeatSearch:
		e.modalRepeatSearch(op.Reverse, count)
		return true
	case input.OperationScrollCaretLine:
		return e.scrollCaretLine(op.Placement)
	case input.OperationFoldAtCaret:
		return e.foldAtCaret(op.Fold)
	case input.OperationFoldAll:
		return e.foldAll(op.Fold)
	case input.OperationRevealCaret:
		e.revealFoldsAtCaret()
		return true
	default:
		return false
	}
}

// moveHorizontalOperation applies a horizontal caret movement. WithinLine
// gives consumers such as Vim the usual h/l boundary behavior while keeping
// cross-block movement available to other editor consumers.
func (e *Editor) moveHorizontalOperation(direction int, extend, withinLine bool) {
	if direction == 0 {
		return
	}
	if withinLine && e.horizontalLineBoundary(direction) {
		return
	}
	e.nativeHorizontal(direction, extend)
}

func (e *Editor) horizontalLineBoundary(direction int) bool {
	if e.tableSelection != nil || e.tableBridge != nil {
		return false
	}
	start, end := e.sourceLineRange(e.Caret())
	if direction > 0 {
		return e.Caret() >= end && !e.vimFoldedSoftBreakAt(end)
	}
	if e.Caret() <= start {
		return start == 0 || !e.vimFoldedSoftBreakAt(start-1)
	}
	return false
}

// NavigateToOffset moves the caret to an in-document target and schedules a
// page jump with the requested alignment. Long jumps may animate when the
// SmoothPageJumps preference is enabled; ordinary caret reveal stays instant.
func (e *Editor) NavigateToOffset(off int, align layout.PageJumpAlignment) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.clearTableSelectionSession()
	e.dropPhantom()
	off = e.clampToBody(max(0, min(off, len(e.Source()))))
	// Expand against the requested source offset before normalizing. A folded
	// virtual layout can normalize hidden text to its visible heading edge.
	e.expandFoldsAt(off)
	off = e.normalize(off, 1)
	e.setSessionSelection(off, off)
	e.scrollTo, e.hasScrollTo = off, true
	e.pageJump, e.pageJumpFrame = true, e.frame
	e.pageJumpAlign = align
	e.scrollCenter = align == layout.PageJumpCenter
	e.scrollPlacement = 0
	e.wantReveal = false
	e.hasGoal = false
	e.invalidate()
}

// NavigateToRange selects a search or reference range and brings it into
// view through the same page-jump semantics as NavigateToOffset.
func (e *Editor) NavigateToRange(start, end int) {
	e.Select(start, end)
	e.paintMu.Lock()
	e.scrollTo, e.hasScrollTo = e.clampToBody(max(0, min(start, len(e.Source())))), true
	e.pageJump, e.pageJumpAlign = true, layout.PageJumpNearest
	e.scrollCenter, e.scrollPlacement = false, 0
	e.wantReveal = false
	e.paintMu.Unlock()
	e.invalidate()
}

func (e *Editor) scrollCaretLine(placement input.CaretLinePlacement) bool {
	if placement < input.CaretLineTop || placement > input.CaretLineBottom {
		return false
	}
	e.cancelPageJump()
	e.pageJump = false
	e.scrollTo, e.hasScrollTo = e.Caret(), true
	e.scrollPlacement = placement
	e.wantReveal = false
	e.invalidate()
	return true
}

func (e *Editor) foldModels() ([]paragraph.FoldSection, []int) {
	sections := e.foldSections()
	models := make([]paragraph.FoldSection, len(sections))
	folded := make([]int, 0, len(e.folded))
	for i, section := range sections {
		models[i] = section.model
		if e.folded[section.model.HeadingStart] {
			folded = append(folded, section.model.HeadingStart)
		}
	}
	sort.Ints(folded)
	return models, folded
}

func (e *Editor) applyFoldResult(result paragraph.FoldResult) {
	if !result.Changed {
		return
	}
	e.folded = make(map[int]bool, len(result.Folded))
	for _, start := range result.Folded {
		e.folded[start] = true
	}
	if len(e.folded) == 0 {
		e.folded = nil
	}
	if result.MoveCaret {
		e.setCaret(result.Caret, false)
	}
	e.foldRevision++
	e.unitStamp.clear()
	e.unitList = nil
	e.leavesLaid = false
	e.invalidate()
}

func (e *Editor) foldAtCaret(operation paragraph.FoldOperation) bool {
	sections, folded := e.foldModels()
	focus := e.selectionFocus()
	target, hasTarget := paragraph.FoldSectionAtOffset(sections, focus)
	result := paragraph.ApplyFoldAtOffset(sections, folded, operation, focus, focus)
	if !result.Handled {
		return false
	}
	e.applyFoldResult(result)
	clearSelection := operation == paragraph.FoldCloseRecursive || operation == paragraph.FoldOpenRecursive || operation == paragraph.FoldToggleRecursive
	if operation == paragraph.FoldClose {
		clearSelection = true
	} else if operation == paragraph.FoldToggle && hasTarget {
		for _, start := range result.Folded {
			if start == target.HeadingStart {
				clearSelection = true
				break
			}
		}
	}
	if result.Changed && clearSelection {
		e.clearTableSelection()
	}
	return true
}

func (e *Editor) foldAll(operation paragraph.FoldOperation) bool {
	sections, folded := e.foldModels()
	result := paragraph.ApplyFoldAll(sections, folded, operation)
	if !result.Handled {
		return false
	}
	e.applyFoldResult(result)
	return true
}

func (e *Editor) revealFoldsAtCaret() {
	if e.expandFoldsAt(e.selectionFocus()) {
		e.invalidate()
	}
}

func (e *Editor) findCharacter(char string, dir int, till bool, count int) bool {
	character := textvim.FirstGrapheme(char)
	e.vimController().SetLastFind(character, dir, till)
	sequence := e.vimController().Sequence()
	at, ok := e.modalFind(character, dir, till, count)
	if !ok {
		if sequence.Pending != "" {
			e.vimController().ClearPending()
			e.vimController().SetOperatorCount(0)
		}
		return true
	}
	if op, ok := editOperatorOf(sequence.Pending); ok {
		a, z := e.Caret(), e.nextGraphemeBoundary(e.Caret())
		if at < e.Caret() {
			a, z = at, e.nextGraphemeBoundary(e.Caret())
		} else {
			z = e.nextGraphemeBoundary(at)
		}
		if till && at > e.Caret() {
			z = at
		}
		e.vimController().ClearPending()
		e.vimController().SetOperatorCount(0)
		e.modalApply(op, a, z)
	} else {
		mode := e.vimController().Mode()
		e.nativeSetCaret(at, mode == helix.ModeVisual || mode == helix.ModeSelect)
	}
	return true
}

func (e *Editor) repeatCharacterFind(reverse bool, count int) bool {
	state := e.VimViewState()
	sequence := e.vimController().Sequence()
	if !state.FindValid {
		return true
	}
	dir := state.FindDirection
	if reverse {
		dir = -dir
	}
	at, ok := e.modalFind(state.FindCharacter, dir, state.FindTill, count)
	if !ok {
		if sequence.Pending != "" {
			e.vimController().ClearPending()
			e.vimController().SetOperatorCount(0)
		}
		return true
	}
	if op, ok := editOperatorOf(sequence.Pending); ok {
		a, z := e.Caret(), e.nextGraphemeBoundary(e.Caret())
		if dir > 0 {
			if state.FindTill {
				z = at
			} else {
				z = e.nextGraphemeBoundary(at)
			}
		} else {
			a = at
		}
		e.vimController().ClearPending()
		e.vimController().SetOperatorCount(0)
		e.modalApply(op, a, z)
	} else {
		mode := e.vimController().Mode()
		e.nativeSetCaret(at, mode == helix.ModeVisual || mode == helix.ModeSelect)
	}
	return true
}
