package editor

import (
	"fmt"
	inlineblock "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/paragraph"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	"github.com/wheregrassdreams/tarn/editor/core/text/input"
	"github.com/wheregrassdreams/tarn/editor/core/text/layout"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	textvim "github.com/wheregrassdreams/tarn/editor/core/text/vim"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	editormenu "github.com/wheregrassdreams/tarn/internal/editor/menu"
	"sort"
	"time"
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

// stepKind classifies transactions at the editor boundary. The actual
// transaction, undo stack, coalescing decision and source selection all belong
// to Session.
type stepKind uint8

const (
	stepEdit stepKind = iota
	stepTyping
	stepDelete
)

func historyGroup(kind stepKind) editormodel.HistoryGroup {
	switch kind {
	case stepTyping:
		return editormodel.HistoryGroupTyping
	case stepDelete:
		return editormodel.HistoryGroupDelete
	default:
		return editormodel.HistoryGroupExplicit
	}
}

func (e *Editor) begin(kind stepKind) { e.beginWithMerge(kind, false) }

func (e *Editor) beginMergePrevious(kind stepKind) { e.beginWithMerge(kind, true) }

func (e *Editor) beginWithMerge(kind stepKind, mergePrevious bool) {
	if e.editBatch != nil {
		return
	}
	if kind == stepEdit && !mergePrevious {
		e.breakCoalescing()
	}
	batch, err := e.Session.BeginTransaction(editormodel.TransactionOptions{
		Group: historyGroup(kind), At: time.Now(), MergePrevious: mergePrevious,
		BeforeMetadata: e.Session.CaptureHistory(),
	})
	if err != nil {
		panic(fmt.Errorf("begin editor transaction: %w", err))
	}
	e.editBatch = batch
}

// replace applies an edit immediately through the Session-owned batch so
// commands can continue reading their intermediate source without keeping a
// second component-owned source buffer.
func (e *Editor) replace(from, to int, text string) {
	source := e.Source()
	from = max(0, min(from, len(source)))
	to = max(from, min(to, len(source)))
	old := source[from:to]
	if old == text {
		return
	}
	e.clearTableVirtualEdit()
	e.feedbackState.CancelYankFlash()
	e.imageAlignments.Shift(from, to, len(text))
	if e.editBatch == nil {
		e.begin(stepEdit)
	}
	e.inlineMath.AdjustAfterEdit(from, to, len(text))
	if _, err := e.Session.ApplyEdit(e.editBatch, editormodel.TextEdit{
		Range: editormodel.TextRange{Start: from, End: to}, Text: text,
	}); err != nil {
		e.abortEditBatch()
		panic(fmt.Errorf("apply editor source edit [%d,%d): %w", from, to, err))
	}
	e.resetFolds()
	e.moveTypedBreaks(from, to, text)
	e.parsed.clear()
	after := e.Source()
	e.noteEdit(from, to, old, text, after)
	if e.pending == nil {
		e.pending = &pendingEdit{from: from, to: to, text: text}
	} else {
		e.pendingMulti = true
	}
	shift := func(p int) int {
		switch {
		case p >= to:
			return p + len(text) - (to - from)
		case p > from:
			return from + len(text)
		}
		return p
	}
	for i := range e.highlights {
		e.highlights[i].Start, e.highlights[i].End = shift(e.highlights[i].Start), shift(e.highlights[i].End)
	}
	for i := range e.vimHighlights {
		e.vimHighlights[i].Start, e.vimHighlights[i].End = shift(e.vimHighlights[i].Start), shift(e.vimHighlights[i].End)
	}
	for i := range e.sourceRevealRanges {
		e.sourceRevealRanges[i].Start, e.sourceRevealRanges[i].End = shift(e.sourceRevealRanges[i].Start), shift(e.sourceRevealRanges[i].End)
	}
}

func (e *Editor) commit(anchor, caret int) {
	e.clearVimImageRow()
	e.resetTableNavigation()
	e.tableSelection = nil
	e.tableHandleDrag = nil
	e.tableBridge = nil
	e.tableDocumentRegion = nil
	selection := e.Session.Selection()
	selection.Anchor, selection.Head = anchor, caret
	selection.Inclusive, selection.Linewise = false, false
	// A structural delete can remove the entire document while the command's
	// legacy caret target still refers to the old source. Clamp before parsing
	// or committing so an empty-document selection remains valid.
	sourceLength := len(e.Source())
	selection.Anchor = max(0, min(selection.Anchor, sourceLength))
	selection.Head = max(0, min(selection.Head, sourceLength))
	if e.phantom != nil && !e.parsed.is(e.Session.Revision()) {
		if !(caret == e.phantom.at && e.phantomStays) {
			e.phantom = nil
		}
	}
	e.phantomStays = false
	e.parsed.clear()
	e.sync()
	selection.Anchor = e.normalize(selection.Anchor, -1)
	selection.Head = e.normalize(selection.Head, 1)
	if anchor == caret {
		selection.Anchor = selection.Head
	}
	e.wantReveal = true
	e.hasGoal = false
	e.clearComposition()
	// An edit is an interaction with the caret even when its selection ends
	// where it began, so the caret settles into a fresh rest.
	e.restartCaretStill(e.vimClock())
	if e.editBatch != nil {
		batch := e.editBatch
		e.editBatch = nil
		result, err := e.Session.CommitTransaction(batch, selection)
		if err != nil {
			// CommitTransaction aborts and unlocks the batch when final selection
			// validation fails. Do not try to abort that closed batch a second
			// time; the Session remains the sole batch lifecycle owner.
			e.pending, e.pendingMulti = nil, false
			e.parsed.clear()
			panic(fmt.Errorf("commit editor transaction: %w", err))
		}
		if result.Changed {
			e.changed()
		}
	} else {
		_ = e.Session.SetSelection(e.Session.Selection())
	}
}

func (e *Editor) abortEditBatch() {
	if e.editBatch == nil {
		return
	}
	batch := e.editBatch
	e.editBatch = nil
	if err := e.Session.AbortTransaction(batch); err != nil {
		panic(fmt.Errorf("abort editor transaction: %w", err))
	}
	e.pending, e.pendingMulti = nil, false
	e.parsed.clear()
}

func (e *Editor) mergeLastStep() {
	// The corresponding batch was opened with MergePrevious. This marker is
	// retained at the old call site to make the structural merge explicit.
}

func (e *Editor) breakCoalescing() { e.Session.CloseHistoryGroup() }

func (e *Editor) changed() {
	e.changePending.Store(true)
	// Some public operations (notably Undo and Redo) can commit without an
	// outer event/paint lock. Take and release the lock in that case so the
	// custom Unlock still delivers the callback outside the critical section.
	if e.paintMu.TryLock() {
		e.paintMu.Unlock()
	}
}

func (e *Editor) Undo() bool {
	e.vimController().SetTextVisualActive(false)
	if e.editBatch != nil {
		e.commit(e.Caret(), e.Caret())
	}
	e.inlineMath.Clear()
	result, err := e.Session.Undo()
	if err != nil || !result.Changed {
		return false
	}
	e.parsed.clear()
	e.pending, e.pendingMulti = nil, false
	e.sync()
	e.restoreTableSelectionMode()
	e.changed()
	e.invalidate()
	return true
}

func (e *Editor) Redo() bool {
	e.vimController().SetTextVisualActive(false)
	if e.editBatch != nil {
		e.commit(e.Caret(), e.Caret())
	}
	e.inlineMath.Clear()
	result, err := e.Session.Redo()
	if err != nil || !result.Changed {
		return false
	}
	e.parsed.clear()
	e.pending, e.pendingMulti = nil, false
	e.sync()
	e.restoreTableSelectionMode()
	e.changed()
	e.invalidate()
	return true
}

func (e *Editor) restoreTableSelectionMode() {
	if e.Keymap() != "vim" || e.tableSelection == nil {
		return
	}
	switch e.tableSelectionMode {
	case helix.ModeVisual:
		e.vimController().SetMode(helix.ModeVisual)
		e.vimController().SetTextVisualActive(true)
		e.vimController().SetLinewise(true)
		e.setSessionLinewise(true)
	case helix.ModeBlockVisual:
		e.vimController().SetMode(helix.ModeBlockVisual)
		e.vimController().SetTextVisualActive(false)
		e.vimController().SetLinewise(false)
		e.setSessionLinewise(false)
	}
}

func (e *Editor) CanUndo() bool { return e.Session.CanUndo() }
func (e *Editor) CanRedo() bool { return e.Session.CanRedo() }

// productionHistorySnapshot contains only feature-owned state that must move
// with a Session-owned source transaction. It deliberately excludes source,
// text selection, revision, and undo stacks.
type productionHistorySnapshot struct {
	phantom   *phantom
	breaks    []int
	block     *blockHistoryState
	table     tablemodel.Snapshot
	tableMode helix.Mode
}

func (s *productionHistorySnapshot) Clone() editormodel.HistorySnapshot {
	if s == nil {
		return nil
	}
	clone := *s
	clone.phantom = clonePhantom(s.phantom)
	clone.breaks = append([]int(nil), s.breaks...)
	clone.block = cloneBlockHistory(s.block)
	clone.table = cloneTableSnapshot(s.table)
	return &clone
}

func (e *Editor) CaptureHistory() editormodel.HistorySnapshot {
	// Session calls this while applying a transaction under its write lock.
	// Capture only editor-owned table navigation state here; reading Selection
	// or the Vim keymap would re-enter Session and deadlock.
	table := tablemodel.Snapshot{
		Selection:      tableSelectionSnapshot(e.tableSelection),
		DocumentRegion: tableSelectionSnapshot(e.tableDocumentRegion),
		Bridge:         cloneTableBridge(e.tableBridge),
		VirtualEdit:    tableVirtualSnapshot(e.tableVirtualEdit),
	}
	return &productionHistorySnapshot{
		phantom:   clonePhantom(e.phantom),
		breaks:    e.typedBreaks.Snapshot(),
		block:     cloneBlockHistory(e.blockHistoryState()),
		table:     table,
		tableMode: e.tableSelectionMode,
	}
}

func (e *Editor) RestoreHistory(snapshot editormodel.HistorySnapshot) {
	state, ok := snapshot.(*productionHistorySnapshot)
	if !ok || state == nil {
		return
	}
	e.phantom = clonePhantom(state.phantom)
	e.typedBreaks.Restore(state.breaks)
	_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
	e.clearTableVirtualEdit()
	e.clearTableSelectionSession()
	e.tableVirtualEdit = tableVirtualFromSnapshot(state.table.VirtualEdit)
	e.tableSelectionMode = state.tableMode
	if state.table.Selection != nil {
		e.tableSelection = tableSelectionFromSnapshot(state.table.Selection)
	}
	if state.table.Bridge != nil {
		e.tableBridge = cloneTableBridge(state.table.Bridge)
	}
	if state.table.DocumentRegion != nil {
		e.tableDocumentRegion = tableSelectionFromSnapshot(state.table.DocumentRegion)
	}
	e.restoreBlockHistory(cloneBlockHistory(state.block))
	e.parsed.clear()
	e.wantReveal = true
	e.hasGoal = false
	e.invalidate()
}

func clonePhantom(p *phantom) *phantom {
	if p == nil {
		return nil
	}
	clone := *p
	clone.conts = append([]cont(nil), p.conts...)
	return &clone
}

func cloneBlockHistory(s *blockHistoryState) *blockHistoryState {
	if s == nil || s.selection == nil {
		return nil
	}
	clone := *s
	block := *s.selection
	block.ranges = append([]Range(nil), s.selection.ranges...)
	clone.selection = &block
	return &clone
}

func cloneTableSnapshot(s tablemodel.Snapshot) tablemodel.Snapshot {
	if s.VirtualEdit != nil {
		virtual := *s.VirtualEdit
		s.VirtualEdit = &virtual
	}
	if s.Selection != nil {
		selection := *s.Selection
		s.Selection = &selection
	}
	if s.DocumentRegion != nil {
		selection := *s.DocumentRegion
		s.DocumentRegion = &selection
	}
	if s.Bridge != nil {
		bridge := *s.Bridge
		s.Bridge = &bridge
	}
	return s
}
