package editor

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	textengine "github.com/wheregrassdreams/muse-editor/text"
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	"github.com/wheregrassdreams/muse-editor/text/input"
	"github.com/wheregrassdreams/muse-editor/text/navigation"
	textvim "github.com/wheregrassdreams/muse-editor/text/vim"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/editor/inputadapter"
)

// modalKeymap is the keymap-state surface the editor's UI policy uses. Vim
// runs on the session engine's keymap; Helix still runs on the host
// controller. Callers ask for one interface and never select a backend.
type modalKeymap interface {
	Mode() helix.Mode
	View() helix.ViewState
	AcceptsText() bool
	SetMode(helix.Mode)
	SetTextVisualActive(bool)
	SetLinewise(bool)
	SetPending(string, time.Time)
	ClearPending()
	ResetSequence()
	Sequence() helix.Sequence
	SetCount(int)
	SetOperatorCount(int)
	SetSearching(direction int, query string, caret, anchor int, inclusive, linewise bool)
	UpdateSearchQuery(string)
	EndSearch()
	SetLastSearch(string, int)
	SetAwaitingCharacter(direction int, till bool, count int)
	ClearAwaitingCharacter()
	SetAwaitingReplacement(int)
	ClearAwaitingReplacement()
	SetLastFind(character string, direction int, till bool)
	SetTextRegister(value string, linewise bool)
	SetBlockRegister(rows []string)
	SetTableRegister()
	ClearRegister()
}

func (e *Editor) legacyVimController() *helix.Controller {
	if e.vimState == nil {
		e.vimState = helix.New()
		e.vimState.SetKeymap(e.keymapName)
	}
	return e.vimState
}

// vimController selects the backend once per call: Vim grammar and state live
// in the session engine, Helix remains on the host controller until it has an
// engine of its own.
func (e *Editor) vimController() modalKeymap {
	if e.keymapName == "vim" {
		return engineKeymap{e}
	}
	return hostKeymap{e.legacyVimController()}
}

func engineMode(mode helix.Mode) textvim.Mode {
	switch mode {
	case helix.ModeInsert:
		return textvim.Insert
	case helix.ModeVisual, helix.ModeSelect, helix.ModeBlockVisual:
		return textvim.Visual
	default:
		return textvim.Normal
	}
}

func hostMode(mode textvim.Mode) helix.Mode {
	switch mode {
	case textvim.Insert:
		return helix.ModeInsert
	case textvim.Visual:
		return helix.ModeVisual
	case textvim.LineVisual:
		return helix.ModeVisual
	default:
		return helix.ModeNormal
	}
}

// engineKeymap is the Vim backend: all grammar, counts, registers and search
// state belong to Session's keymap.
type engineKeymap struct{ e *Editor }

func (m engineKeymap) Mode() helix.Mode {
	if m.e.vimModeOverride != "" {
		return m.e.vimModeOverride
	}
	return hostMode(m.e.Session.VimKeymap().CurrentMode())
}

func (m engineKeymap) View() helix.ViewState {
	e := m.e
	state := e.Session.VimKeymap().View()
	pending := state.Pending
	if state.Searching {
		pending = ""
	}
	registerKind := helix.RegisterNone
	switch state.RegisterKind {
	case textvim.RegisterText:
		registerKind = helix.RegisterText
	case textvim.RegisterBlock:
		registerKind = helix.RegisterBlock
	case textvim.RegisterTable:
		registerKind = helix.RegisterTable
	}
	return helix.ViewState{
		Keymap: state.Keymap, Mode: m.Mode(), Pending: pending,
		Count: state.Count, OperatorCount: state.OperatorCount, Linewise: state.Linewise,
		Searching: state.Searching, SearchDirection: state.SearchDirection, SearchQuery: state.SearchQuery,
		SearchStartCaret: int(state.SearchStartCaret), SearchStartAnchor: int(state.SearchStartAnchor),
		SearchStartInclusive: state.SearchStartInclusive, SearchStartLinewise: state.SearchStartLinewise,
		LastSearch: state.LastSearch, LastSearchDirection: state.LastSearchDirection,
		AwaitingCharacter: state.AwaitingCharacter, AwaitingTill: state.AwaitingTill,
		AwaitingReplacement: state.AwaitingReplacement, CharacterCount: state.CharacterCount,
		PrefixStartedAt: state.PrefixStartedAt, Register: state.Register, RegisterValid: state.RegisterValid,
		RegisterLine: state.RegisterLine, RegisterBlock: append([]string(nil), e.modal.registerBlock...),
		RegisterKind: registerKind, VimTextVisualActive: state.VimTextVisualActive,
		FindCharacter: state.FindCharacter, FindDirection: state.FindDirection,
		FindTill: state.FindTill, FindValid: state.FindValid,
	}
}

func (m engineKeymap) AcceptsText() bool { return m.e.Session.VimKeymap().AcceptsText() }

func (m engineKeymap) SetMode(mode helix.Mode) {
	e := m.e
	e.vimModeOverride = ""
	if mode == helix.ModeSelect || mode == helix.ModeBlockVisual {
		e.vimModeOverride = mode
		e.Session.VimKeymap().SetMode(textvim.Normal)
		return
	}
	e.Session.VimKeymap().SetMode(engineMode(mode))
}

func (m engineKeymap) SetTextVisualActive(active bool) {
	m.e.Session.VimKeymap().SetTextVisualActive(active)
}
func (m engineKeymap) SetLinewise(linewise bool) {
	m.e.Session.VimKeymap().SetLinewise(linewise)
}
func (m engineKeymap) SetPending(prefix string, started time.Time) {
	m.e.Session.VimKeymap().SetPending(prefix, started)
}
func (m engineKeymap) ClearPending()  { m.e.Session.VimKeymap().ClearPending() }
func (m engineKeymap) ResetSequence() { m.e.Session.VimKeymap().ResetSequence() }

func (m engineKeymap) Sequence() helix.Sequence {
	s := m.e.Session.VimKeymap().Sequence()
	return helix.Sequence{Count: s.Count, OperatorCount: s.OperatorCount, Pending: s.Pending, Linewise: s.Linewise}
}

func (m engineKeymap) SetCount(count int)         { m.e.Session.VimKeymap().SetCount(count) }
func (m engineKeymap) SetOperatorCount(count int) { m.e.Session.VimKeymap().SetOperatorCount(count) }

func (m engineKeymap) SetSearching(direction int, query string, caret, anchor int, inclusive, linewise bool) {
	m.e.Session.VimKeymap().SetSearching(direction, query, textengine.Offset(caret), textengine.Offset(anchor), inclusive, linewise)
}
func (m engineKeymap) UpdateSearchQuery(query string) {
	m.e.Session.VimKeymap().UpdateSearchQuery(query)
}
func (m engineKeymap) EndSearch() { m.e.Session.VimKeymap().EndSearch() }
func (m engineKeymap) SetLastSearch(query string, direction int) {
	m.e.Session.VimKeymap().SetLastSearch(query, direction)
}
func (m engineKeymap) SetAwaitingCharacter(direction int, till bool, count int) {
	m.e.Session.VimKeymap().SetAwaitingCharacter(direction, till, count)
}
func (m engineKeymap) ClearAwaitingCharacter() { m.e.Session.VimKeymap().ClearAwaitingCharacter() }
func (m engineKeymap) SetAwaitingReplacement(count int) {
	m.e.Session.VimKeymap().SetAwaitingReplacement(count)
}
func (m engineKeymap) ClearAwaitingReplacement() { m.e.Session.VimKeymap().ClearAwaitingReplacement() }
func (m engineKeymap) SetLastFind(character string, direction int, till bool) {
	m.e.Session.VimKeymap().SetLastFind(character, direction, till)
}
func (m engineKeymap) SetTextRegister(value string, linewise bool) {
	m.e.Session.VimKeymap().SetTextRegister(value, linewise)
}
func (m engineKeymap) SetBlockRegister(rows []string) {
	m.e.modal.registerBlock = append([]string(nil), rows...)
	m.e.Session.VimKeymap().SetHostRegister(textvim.RegisterBlock)
}
func (m engineKeymap) SetTableRegister() {
	m.e.modal.registerBlock = nil
	m.e.Session.VimKeymap().SetHostRegister(textvim.RegisterTable)
}
func (m engineKeymap) ClearRegister() {
	m.e.modal.registerBlock = nil
	m.e.Session.VimKeymap().ClearRegister()
}

// hostKeymap is the legacy Helix backend. It is a straight delegation: the
// controller already owns its own grammar and state.
type hostKeymap struct{ c *helix.Controller }

func (m hostKeymap) Mode() helix.Mode                 { return m.c.Mode() }
func (m hostKeymap) View() helix.ViewState            { return m.c.View() }
func (m hostKeymap) AcceptsText() bool                { return m.c.AcceptsText() }
func (m hostKeymap) SetMode(mode helix.Mode)          { m.c.SetMode(mode) }
func (m hostKeymap) SetTextVisualActive(a bool)       { m.c.SetTextVisualActive(a) }
func (m hostKeymap) SetLinewise(v bool)               { m.c.SetLinewise(v) }
func (m hostKeymap) SetPending(p string, t time.Time) { m.c.SetPending(p, t) }
func (m hostKeymap) ClearPending()                    { m.c.ClearPending() }
func (m hostKeymap) ResetSequence()                   { m.c.ResetSequence() }
func (m hostKeymap) Sequence() helix.Sequence         { return m.c.Sequence() }
func (m hostKeymap) SetCount(n int)                   { m.c.SetCount(n) }
func (m hostKeymap) SetOperatorCount(n int)           { m.c.SetOperatorCount(n) }
func (m hostKeymap) SetSearching(direction int, query string, caret, anchor int, inclusive, linewise bool) {
	m.c.SetSearching(direction, query, caret, anchor, inclusive, linewise)
}
func (m hostKeymap) UpdateSearchQuery(query string) { m.c.UpdateSearchQuery(query) }
func (m hostKeymap) EndSearch()                     { m.c.EndSearch() }
func (m hostKeymap) SetLastSearch(query string, direction int) {
	m.c.SetLastSearch(query, direction)
}
func (m hostKeymap) SetAwaitingCharacter(direction int, till bool, count int) {
	m.c.SetAwaitingCharacter(direction, till, count)
}
func (m hostKeymap) ClearAwaitingCharacter()      { m.c.ClearAwaitingCharacter() }
func (m hostKeymap) SetAwaitingReplacement(n int) { m.c.SetAwaitingReplacement(n) }
func (m hostKeymap) ClearAwaitingReplacement()    { m.c.ClearAwaitingReplacement() }
func (m hostKeymap) SetLastFind(character string, direction int, till bool) {
	m.c.SetLastFind(character, direction, till)
}
func (m hostKeymap) SetTextRegister(value string, linewise bool) {
	m.c.SetTextRegister(value, linewise)
}
func (m hostKeymap) SetBlockRegister(rows []string) { m.c.SetBlockRegister(rows) }
func (m hostKeymap) SetTableRegister()              { m.c.SetTableRegister() }
func (m hostKeymap) ClearRegister()                 { m.c.ClearRegister() }

// VimViewState returns a detached snapshot for UI labels and prompts.
func (e *Editor) VimViewState() helix.ViewState {
	return e.vimController().View()
}

func (e *Editor) DispatchVimCommand(command helix.Command) {
	visual := e.vimController().Mode() == helix.ModeVisual || e.vimController().Mode() == helix.ModeSelect || e.vimController().Mode() == helix.ModeBlockVisual
	switch command.Kind {
	case helix.CommandFirstLine:
		// The first line the reader can see is the body's first line; gg must
		// not put the caret inside a frontmatter the page has hidden.
		off := e.firstStop()
		for line := 1; line < max(1, command.Count); line++ {
			_, end := e.modalLine(off)
			if end >= len(e.Source()) {
				break
			}
			off = end + 1
		}
		e.nativeSetCaret(off, visual)
		// gg is an explicit return to the first line: reveal the top even
		// when the caret was already resting there.
		e.armFirstLineReveal()
	case helix.CommandVertical:
		for range max(1, command.Count) {
			e.nativeVertical(command.Direction, visual)
		}
	}
}

func (e *Editor) SetKeymap(s string) {
	if s != "vim" && s != "helix" {
		s = "default"
	}
	if e.keymapName == s {
		return
	}
	e.feedbackState.CancelCursor()
	e.smoothCursorNavigation = false
	e.clearVimImageRow()
	e.clearVimSearchHighlights()
	e.feedbackState.CancelYankFlash()
	e.finishBlockInput()
	e.keymapName = s
	e.vimModeOverride = ""
	if s == "vim" {
		e.Session.ResetVim()
		e.vimState = nil
	} else {
		controller := helix.New()
		controller.SetKeymap(s)
		e.vimState = controller
	}
	e.modal = modalState{}
	e.block, e.blockInput = nil, nil
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.breakCoalescing()
	e.invalidate()
}
func (e *Editor) Keymap() string {
	return e.keymapName
}
func (e *Editor) ModeLabel() string {
	return e.VimViewState().ModeLabel()
}

// ModalAcceptsText must guard all native composition/replacement entry points.
func (e *Editor) ModalAcceptsText() bool { return e.vimController().AcceptsText() }

type editorVimCommandLineHost struct{ editor *Editor }

func (h editorVimCommandLineHost) VimViewState() helix.ViewState {
	return h.editor.VimViewState()
}

func (h editorVimCommandLineHost) CommandLineInset() float32 { return h.editor.colX }

func (h editorVimCommandLineHost) SetSearchInputFocused(focused bool) {
	h.editor.modal.searchInputFocused = focused
}

func (h editorVimCommandLineHost) UpdateSearchQuery(query string) {
	h.editor.vimController().UpdateSearchQuery(query)
	h.editor.modalRefreshSearchPreview()
}

func (h editorVimCommandLineHost) SubmitSearch() {
	h.editor.ApplyOperation(input.Operation{Kind: input.OperationSubmitSearch})
}

func (h editorVimCommandLineHost) CancelSearch() {
	h.editor.ApplyOperation(input.Operation{Kind: input.OperationCancelSearch})
}

func (e *Editor) modalCommandLineView(c *ui.Context) {
	inputadapter.ModalCommandLineView(c, editorVimCommandLineHost{editor: e})
}
func (e *Editor) modalKeyEvent(event input.KeyEvent) bool {
	k, m := event.Key, event.Modifiers
	if e.Keymap() == "default" || m&input.ModCommand != 0 {
		return false
	}
	if e.vimController().View().Searching {
		switch k {
		case input.KeyEscape:
			e.ApplyOperation(input.Operation{Kind: input.OperationCancelSearch})
			return true
		case input.KeyEnter:
			e.ApplyOperation(input.Operation{Kind: input.OperationSubmitSearch})
			return true
		case input.KeyBackspace:
			e.modalSearchBackspace()
			return true
		default:
			if m&(input.ModAlt|input.ModCtrl) != 0 {
				return true
			}
		}
	}
	if k == input.KeyR && m == input.ModCtrl {
		e.Redo()
		e.modalSetMode(helix.ModeNormal)
		e.vimController().SetLinewise(false)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		e.setSessionAnchor(e.Caret())
		return true
	}
	if k == input.KeyV && m == input.ModCtrl {
		e.setSessionHead(e.selectionFocus())
		if t, row, col, ok := e.tableRegionAtCaret(); ok {
			e.tableBridge = nil
			_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
			e.modalSetMode(helix.ModeBlockVisual)
			e.tableSelectionMode = helix.ModeBlockVisual
			e.vimController().SetLinewise(false)
			e.vimController().ClearPending()
			e.vimController().SetCount(0)
			e.setSessionAnchor(e.Caret())
			e.block = nil
			_, _ = e.tableUI().Dispatch(tableui.Action{
				Kind: tableui.SelectCell, LineStart: t.lineStart,
				Anchor: tablemodel.Cell{Row: row, Col: col}, Focus: tablemodel.Cell{Row: row, Col: col},
			})
			e.setSessionInclusive(false)
			e.setSessionLinewise(false)
			e.invalidate()
			return true
		}
		e.tableBridge = nil
		_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
		e.modalSetMode(helix.ModeBlockVisual)
		e.block = nil
		e.startBlockSelection()
		e.vimController().SetLinewise(false)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		e.vimController().ClearPending()
		e.vimController().SetCount(0)
		e.setSessionAnchor(e.Caret())
		e.tableSelection = nil
		e.invalidate()
		return true
	}
	if k == input.KeyEscape {
		wasInsert := e.Keymap() == "vim" && e.vimController().Mode() == helix.ModeInsert
		if e.Keymap() == "vim" {
			intent, handled := e.Session.HandleVimKey(textengine.KeyEvent{Key: "Escape"})
			if handled && intent.Name != "" {
				if intent.Name == "vim.exit-insert" {
					// Let the keymap finalize its insert recipe, but keep caret
					// normalization in the host so it uses grapheme boundaries.
					intent.Count = 0
				}
				_, _ = e.Session.ExecuteVimIntent(intent)
			}
		}
		e.vimController().SetTextVisualActive(false)
		if e.vimHighlightsActive {
			e.clearVimSearchHighlights()
		}
		if e.editBatch != nil {
			e.commit(e.Caret(), e.Caret())
		}
		focus := e.selectionFocus()
		if wasInsert {
			inserted := e.previousGraphemeBoundary(focus)
			if focus > lineStartAt(e.Source(), focus) {
				focus = e.normalize(inserted, -1)
			}
		}
		e.setSessionHead(focus)
		if state, ok := e.vimImageRowState(); ok && e.Caret() != state.LineStart {
			e.clearVimImageRow()
		}
		_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
		e.clearComposition()
		e.modalSetMode(helix.ModeNormal)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		e.vimController().ClearPending()
		e.vimController().ClearAwaitingCharacter()
		e.vimController().ClearAwaitingReplacement()
		e.vimController().ResetSequence()
		e.vimController().SetCount(0)
		e.vimController().SetOperatorCount(0)
		e.vimController().SetLinewise(false)
		e.clearTableSelectionSession()
		e.modal.blockInsert = nil
		e.block = nil
		e.blockInput = nil
		e.setSessionAnchor(e.Caret())
		e.breakCoalescing()
		return true
	}
	if e.blockInput != nil {
		switch k {
		case input.KeyBackspace:
			e.editBlockInputDelete(true)
			return true
		case input.KeyDelete:
			e.editBlockInputDelete(false)
			return true
		case input.KeyEnter:
			e.typeBlockInput("\n")
			return true
		case input.KeyTab:
			e.typeBlockInput("\t")
			return true
		}
		e.finishBlockInput()
	}
	if e.Keymap() == "vim" && e.vimController().Mode() == helix.ModeInsert {
		key := ""
		switch k {
		case input.KeyBackspace:
			key = "Backspace"
		case input.KeyDelete:
			key = "Delete"
		case input.KeyEnter:
			key = "Enter"
		case input.KeyTab:
			key = "Tab"
		}
		if key != "" {
			// Record the complete insert recipe in the engine. The host still
			// performs Enter/Tab/backspace semantics that depend on Markdown or
			// MyGo's structured rows.
			_, _ = e.Session.HandleVimKey(textengine.KeyEvent{Key: key})
			return false
		}
	}
	if e.ModalAcceptsText() {
		return false
	}
	if m&(input.ModAlt|input.ModCtrl) != 0 {
		return true
	}
	switch k {
	case input.KeyBackspace, input.KeyDelete, input.KeyEnter, input.KeyTab:
		return true
	}
	// Let printable keys reach the text callback (preserves case and keyboard layout).
	switch k {
	case input.KeyLeft:
		return e.modalText("h")
	case input.KeyRight:
		return e.modalText("l")
	case input.KeyUp:
		return e.modalText("k")
	case input.KeyDown:
		return e.modalText("j")
	}
	return false
}
func (e *Editor) modalLine(at int) (int, int) {
	return e.sourceLineRange(at)
}

func (e *Editor) modalHorizontal(direction int, extend bool) {
	wasNavigating := e.tableNavigating
	e.tableNavigating = true
	defer func() { e.tableNavigating = wasNavigating }()
	if e.moveTableCellRegion(0, direction) {
		return
	}
	if e.Keymap() == "vim" {
		e.ApplyOperation(input.Operation{
			Kind: input.OperationMoveHorizontal, Direction: direction,
			Extend: extend, WithinLine: true,
		})
		e.promoteVisualTextToCellRegion()
		return
	}
	e.nativeHorizontal(direction, extend)
	e.promoteVisualTextToCellRegion()
}

func (e *Editor) modalEmptyLineAt(off int) bool {
	u := e.unitAt(off)
	return u != nil && (u.kind == kBlank || u.kind == kPhantom)
}

func (e *Editor) modalApply(op editOperator, a, z int) {
	if a > z {
		a, z = z, a
	}
	registerLinewise := e.vimController().Sequence().Linewise || e.Session.Selection().Linewise
	e.setVimTextRegister(e.Source()[a:z], registerLinewise)
	e.vimController().SetLinewise(false)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.setSessionSelection(a, z)
	if op == operatorYank {
		e.Copy()
		e.startVimYankFlash([]Range{{Start: a, End: z}})
		e.setSessionSelection(a, a)
		return
	}
	e.begin(stepEdit)
	e.replace(a, z, "")
	e.commit(a, a)
	if op == operatorChange {
		e.modalSetMode(helix.ModeInsert)
	}
}

func (e *Editor) setVimTextRegister(text string, linewise bool) {
	e.modal.registerTable = nil
	e.vimController().SetTextRegister(text, linewise)
}

func (e *Editor) setVimBlockRegister(rows []string) {
	e.modal.registerTable = nil
	e.vimController().SetBlockRegister(rows)
}

func (e *Editor) setVimTableRegister(reg *tablemodel.Register) {
	e.modal.registerTable = reg
	if reg != nil {
		e.vimController().SetTableRegister()
	} else {
		e.vimController().ClearRegister()
	}
}

func (e *Editor) putRegister(before bool, count int) bool {
	m := &e.modal
	register := e.vimController().View()
	if register.RegisterKind == helix.RegisterBlock && len(register.RegisterBlock) > 0 {
		e.pasteBlockRegister(register.RegisterBlock, before, count)
		return true
	}
	if m.registerTable != nil {
		for i := 0; i < count; i++ {
			if !e.pasteTableRegister(before) {
				return i > 0
			}
		}
		return true
	}
	if register.RegisterValid || register.Register != "" {
		at := e.Caret()
		value := strings.Repeat(register.Register, count)
		if register.RegisterLine {
			value = textvim.LinewiseRegisterPayload(register.Register, count)
			if before {
				at, _ = e.modalLine(at)
				value += "\n"
			} else {
				_, at = e.modalLine(at)
				if at < len(e.Source()) {
					at++
					value += "\n"
				} else {
					value = "\n" + value
				}
			}
		} else {
			_, lineEnd := e.modalLine(at)
			if at < lineEnd {
				at = e.nextGraphemeBoundary(at)
			}
		}
		e.begin(stepEdit)
		e.replace(at, at, value)
		e.commit(at, at)
		return true
	}
	e.setSessionAnchor(e.Caret())
	e.Paste(false)
	return true
}

func (e *Editor) modalStartSearch(dir int) {
	e.clearVimSearchHighlights()
	e.modalSetMode(helix.ModeNormal)
	e.vimController().SetSearching(dir, "", e.Caret(), e.Session.Selection().Anchor, e.Session.Selection().Inclusive, e.Session.Selection().Linewise)
	e.vimController().SetMode(helix.ModeNormal)
	e.breakCoalescing()
	e.invalidate()
}

func (e *Editor) modalCancelSearch() {
	state := e.vimController().View()
	e.vimController().EndSearch()
	e.modalSetMode(helix.ModeNormal)
	e.setSessionSelection(state.SearchStartAnchor, state.SearchStartCaret)
	e.setSessionSelectionMode(state.SearchStartInclusive, state.SearchStartLinewise)
	e.clearVimSearchHighlights()
	e.breakCoalescing()
	e.Focus()
	e.invalidate()
}

func (e *Editor) modalSearchBackspace() {
	if text := e.compositionText(); text != "" {
		e.setComposition(textvim.TrimLastGrapheme(text), ui.TextInputRange{Start: e.compositionSelection().Start, End: e.compositionSelection().End})
		e.invalidate()
		return
	}
	q := e.vimController().View().SearchQuery
	if q == "" {
		return
	}
	query := textvim.TrimLastGrapheme(q)
	e.vimController().UpdateSearchQuery(query)
	e.modalRefreshSearchPreview()
	e.invalidate()
}

func (e *Editor) modalSubmitSearch() {
	state := e.vimController().View()
	query := state.SearchQuery
	if query != "" {
		e.vimController().SetLastSearch(query, state.SearchDirection)
	} else {
		query = state.LastSearch
		if query != "" {
			e.vimController().SetLastSearch(query, state.SearchDirection)
		}
	}
	matchAt, matchFound := -1, false
	if query != "" {
		if at, ok := e.modalSearch(query, state.SearchDirection, 1, state.SearchStartCaret); ok {
			matchAt, matchFound = at, true
			e.nativeSetCaret(at, false)
			e.setSessionSelectionMode(false, false)
			e.modalSetMode(helix.ModeNormal)
		} else {
			e.setSessionSelection(state.SearchStartAnchor, state.SearchStartCaret)
			e.setSessionSelectionMode(state.SearchStartInclusive, state.SearchStartLinewise)
		}
		e.modalApplySearchHighlights(query, matchAt, matchFound)
	}
	e.vimController().EndSearch()
	e.modalSetMode(helix.ModeNormal)
	e.Focus()
	e.invalidate()
}

func (e *Editor) modalRepeatSearch(reverse bool, count int) {
	searchState := e.vimController().View()
	dir := searchState.LastSearchDirection
	if reverse {
		dir = -dir
	}
	if searchState.LastSearch == "" || dir == 0 {
		return
	}
	if at, ok := e.modalSearch(searchState.LastSearch, dir, count, e.Caret()); ok {
		e.nativeSetCaret(at, false)
		e.setSessionSelectionMode(false, false)
		e.modalSetMode(helix.ModeNormal)
		e.vimController().SetMode(helix.ModeNormal)
		e.modalApplySearchHighlights(searchState.LastSearch, at, true)
	}
}

func (e *Editor) modalSearchRanges(query string) []Range {
	matches := e.modalTextSearch().SearchRanges(query)
	out := make([]Range, len(matches))
	for i, match := range matches {
		out[i] = Range{Start: match.Start, End: match.End}
	}
	return out
}

func (e *Editor) modalTextSearch() navigation.TextSearch {
	// A hidden frontmatter is masked, not filtered: a match after it keeps its
	// real offset, and nothing can match inside it.
	return navigation.NewTextSearchWithBoundaries(e.searchSource(), e.graphemeEdges())
}

func (e *Editor) modalApplySearchHighlights(query string, at int, found bool) {
	ranges := e.modalSearchRanges(query)
	current := -1
	if found {
		for i, r := range ranges {
			if r.Start == at {
				current = i
				break
			}
		}
	}
	e.setVimSearchHighlights(ranges, current)
}

func (e *Editor) modalRefreshSearchPreview() {
	state := e.vimController().View()
	if !state.Searching {
		return
	}
	query := state.SearchQuery
	at, found := e.modalSearch(query, state.SearchDirection, 1, state.SearchStartCaret)
	e.modalApplySearchHighlights(query, at, found)
}

func (e *Editor) modalSearch(query string, dir, count, from int) (int, bool) {
	return e.modalTextSearch().Search(query, from, navigation.Direction(dir), count)
}

func (e *Editor) modalFind(char string, dir int, till bool, count int) (int, bool) {
	direction := navigation.Backward
	if dir > 0 {
		direction = navigation.Forward
	}
	return e.modalTextSearch().Find(char, e.Caret(), direction, till, count)
}

func (e *Editor) modalReplace(count int, replacement string) {
	replacement = textvim.FirstGrapheme(replacement)
	if replacement == "" {
		e.vimController().ClearPending()
		return
	}
	start := e.Caret()
	_, lineEnd := e.modalLine(start)
	if _, _, virtual := e.vimVirtualImageLineRange(); virtual {
		e.vimController().ClearPending()
		return
	}
	mode := e.vimController().Mode()
	visual := mode == helix.ModeVisual || mode == helix.ModeSelect
	if visual {
		start, _ = e.selection()
		_, lineEnd = e.modalLine(start)
	}
	end := start
	limit := max(1, count)
	if visual {
		_, end = e.selection()
		if e.Session.Selection().Inclusive && end < len(e.Source()) {
			end = e.nextGraphemeBoundary(end)
		}
		limit = 0
	}
	for i := 0; i < limit && end < lineEnd; i++ {
		next := e.nextGraphemeBoundary(end)
		if next <= end || next > lineEnd {
			break
		}
		// Keep table cell separators intact: replacing one would change the
		// document structure rather than replace a cell's text.
		if e.Source()[end:next] == "|" {
			break
		}
		end = next
	}
	if end == start {
		e.vimController().ClearPending()
		return
	}
	e.modalReplaceRange(start, end, replacement)
}

func (e *Editor) modalReplaceRange(start, end int, replacement string) {
	replacement = textvim.FirstGrapheme(replacement)
	if replacement == "" || start < 0 || end <= start || end > len(e.Source()) {
		e.vimController().ClearPending()
		return
	}
	lineStart, lineEnd := e.modalLine(start)
	if start < lineStart || end > lineEnd {
		e.vimController().ClearPending()
		return
	}
	if strings.Contains(e.Source()[start:end], "\n") || strings.Contains(e.Source()[start:end], "|") || replacement == "\n" || replacement == "|" {
		e.vimController().ClearPending()
		return
	}
	count := 0
	for p := start; p < end; p = e.nextGraphemeBoundary(p) {
		count++
	}
	value := strings.Repeat(replacement, count)
	e.begin(stepEdit)
	e.replace(start, end, value)
	e.commit(start, start+len(value)-len(replacement))
	e.modalSetMode(helix.ModeNormal)
	e.vimController().SetLinewise(false)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.setSessionAnchor(e.Caret())
	e.vimController().ClearPending()
}
