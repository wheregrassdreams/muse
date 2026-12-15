// Package vim provides an extensible Vim-style keymap for text.Session.
// It implements common motions and operators, basic visual modes, unnamed
// register operations, literal forward/backward search, basic text objects,
// character replacement, simple dot-repeat recipes, and undo/redo. It is not
// a complete Vim implementation; see the text engine README for coverage and
// known limitations.
package vim

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/editor/core/text"
	"github.com/wheregrassdreams/tarn/editor/core/text/commands"
)

type Mode uint8

const (
	Normal Mode = iota
	Insert
	Visual
	LineVisual
)

func (m Mode) String() string {
	switch m {
	case Insert:
		return "insert"
	case Visual:
		return "visual"
	case LineVisual:
		return "line-visual"
	default:
		return "normal"
	}
}

type Handler func(text.KeyEvent, text.State) (text.Intent, bool)

type changeRecipe struct {
	kind         string
	operator     string
	motion       string
	object       string
	count        int
	linewise     bool
	around       bool
	fromDelta    int
	toDelta      int
	text         string
	after        bool
	insertEvents []string
}

// Keymap is a stateful modal interpreter. It translates input into text
// intents and owns only Vim-local mode, count, pending operator, and register
// state. The document remains owned by text.Session.
type Keymap struct {
	mode              Mode
	pending           string
	opCount           int
	count             int
	linewise          bool
	countExplicit     bool
	lastCountExplicit bool
	custom            map[Mode]map[string]Handler
	search            SearchProvider
	clipboard         Clipboard
	selectedRegister  rune
	register          string
	registerLine      bool
	registerValid     bool
	pendingOp         string
	pendingCount      int
	objectAround      bool
	searchDir         int
	searchQuery       string
	searchPattern     string
	searchOrigin      text.Offset
	searchAnchor      text.Offset
	searchInclusive   bool
	searchLinewise    bool
	lastSearchDir     int
	searchPos         text.Offset
	awaitingCharacter int
	awaitingTill      bool
	registerKind      RegisterKind
	lastChange        changeRecipe
	inserted          string
	insertEvents      []string
	insertAfter       bool
	insertCanRepeat   bool
	activeInsert      *changeRecipe
	insertChanged     bool
	goalColumn        int
	lastFind          string
	lastFindDir       int
	lastFindTill      bool
	pendingStartedAt  time.Time
	textVisualActive  bool
}

func New() *Keymap {
	return &Keymap{mode: Normal, custom: make(map[Mode]map[string]Handler), goalColumn: -1, search: literalSmartCaseSearch{}}
}

func (v *Keymap) SetSearchProvider(provider SearchProvider) {
	if provider == nil {
		v.search = literalSmartCaseSearch{}
		return
	}
	v.search = provider
}

func (v *Keymap) SetClipboard(clipboard Clipboard) { v.clipboard = clipboard }

func (v *Keymap) enterInsert(after bool, base *changeRecipe) {
	v.mode = Insert
	v.insertChanged = false
	v.insertAfter = after
	v.inserted = ""
	v.insertEvents = nil
	v.insertCanRepeat = true
	v.activeInsert = nil
	if base != nil && (base.kind == "range" || base.kind == "operator") {
		copy := *base
		v.activeInsert = &copy
	}
}

func (v *Keymap) Mode() string      { return v.mode.String() }
func (v *Keymap) CurrentMode() Mode { return v.mode }
func (v *Keymap) RegisterValue() (string, bool) {
	return v.register, v.registerLine
}
func (v *Keymap) HasRegister() bool {
	return v.registerValid || v.registerKind == RegisterBlock || v.registerKind == RegisterTable
}
func (v *Keymap) SearchActive() bool  { return v.pending == "search" }
func (v *Keymap) SearchQuery() string { return v.searchQuery }
func (v *Keymap) Reset() {
	v.mode = Normal
	v.pending = ""
	v.count, v.opCount = 0, 0
	v.countExplicit, v.lastCountExplicit = false, false
	v.insertChanged = false
	v.inserted, v.insertAfter, v.insertCanRepeat = "", false, false
	v.activeInsert = nil
	v.goalColumn = -1
	v.pendingOp = ""
	v.pendingCount = 0
	v.pendingStartedAt = time.Time{}
	v.objectAround = false
	v.searchDir = 0
	v.searchQuery = ""
	v.searchPattern = ""
	v.searchPos = 0
	v.selectedRegister = 0
	v.lastFind, v.lastFindDir, v.lastFindTill = "", 0, false
	v.register, v.registerLine, v.registerValid = "", false, false
	v.registerKind = RegisterNone
	v.linewise, v.textVisualActive = false, false
	v.searchAnchor, v.searchOrigin = 0, 0
	v.searchInclusive, v.searchLinewise, v.awaitingTill = false, false, false
	v.awaitingCharacter, v.lastSearchDir = 0, 0
	v.lastChange = changeRecipe{}
}

func (v *Keymap) Register(mode Mode, key string, handler Handler) error {
	if key == "" || handler == nil {
		return fmt.Errorf("vim: key and handler are required")
	}
	if v.custom[mode] == nil {
		v.custom[mode] = make(map[string]Handler)
	}
	v.custom[mode][key] = handler
	return nil
}

// SelectionRange returns the Vim-inclusive character range or whole-line
// range currently represented by visual mode. The raw text.Session selection
// stays directional and half-open.
func (v *Keymap) SelectionRange(state text.State) (text.Range, bool, bool) {
	if v.mode != Visual && v.mode != LineVisual {
		return text.Range{}, false, false
	}
	sel := state.Selection()
	src := state.View()
	if v.mode == LineVisual {
		first := lineStart(src, minOffset(sel.Anchor, sel.Head))
		last := lineStart(src, maxOffset(sel.Anchor, sel.Head))
		end := lineBounds(src, last).contentEnd
		if end < text.Offset(src.Len()) && byteAt(src, end) == '\n' {
			end++
		}
		return text.Range{From: first, To: end}, true, true
	}
	lo, hi := minOffset(sel.Anchor, sel.Head), maxOffset(sel.Anchor, sel.Head)
	if hi < text.Offset(src.Len()) {
		hi = nextRune(src, hi)
	}
	return text.Range{From: lo, To: hi}, true, false
}

func (v *Keymap) Handle(event text.KeyEvent, state text.State) (text.Intent, bool) {
	return v.HandleAt(event, state, time.Now())
}

// HandleAt interprets a key event at a caller-supplied time. Hosts and tests
// can keep prefix expiration deterministic without importing UI timers.
func (v *Keymap) HandleAt(event text.KeyEvent, state text.State, now time.Time) (text.Intent, bool) {
	key := event.Key
	if event.Text != "" {
		key = event.Text
	}
	if v.pending == "z" && !v.pendingStartedAt.IsZero() && now.Sub(v.pendingStartedAt) > 900*time.Millisecond {
		v.pending, v.pendingCount = "", 0
		v.pendingStartedAt = time.Time{}
	}
	if handlers := v.custom[v.mode]; handlers != nil {
		if h := handlers[key]; h != nil {
			return h(event, state)
		}
	}
	if v.mode == Insert {
		if key == "Escape" || key == "Esc" {
			if v.insertCanRepeat && len(v.insertEvents) > 0 {
				if v.activeInsert != nil {
					recipe := *v.activeInsert
					recipe.text = v.inserted
					recipe.insertEvents = append([]string(nil), v.insertEvents...)
					v.lastChange = recipe
				} else {
					v.lastChange = changeRecipe{kind: "insert", text: v.inserted, after: v.insertAfter, insertEvents: append([]string(nil), v.insertEvents...)}
				}
			}
			v.mode, v.pending = Normal, ""
			v.goalColumn = -1
			count := 0
			if v.insertChanged {
				count = 1
			}
			v.insertChanged = false
			return text.Intent{Name: "vim.exit-insert", Count: count}, true
		}
		switch key {
		case "Enter":
			v.insertChanged = true
			v.inserted += "\n"
			v.insertEvents = append(v.insertEvents, "\n")
			return text.Intent{Name: commands.Insert, Text: "\n"}, true
		case "Tab":
			v.insertChanged = true
			v.inserted += "\t"
			v.insertEvents = append(v.insertEvents, "\t")
			return text.Intent{Name: commands.Insert, Text: "\t"}, true
		case "Backspace":
			v.insertChanged = true
			v.insertEvents = append(v.insertEvents, "Backspace")
			return text.Intent{Name: commands.Backspace}, true
		case "Delete":
			v.insertChanged = true
			v.insertEvents = append(v.insertEvents, "Delete")
			return text.Intent{Name: commands.Delete}, true
		}
		if event.Text != "" {
			v.insertChanged = true
			v.inserted += event.Text
			v.insertEvents = append(v.insertEvents, event.Text)
			return text.Intent{Name: commands.Insert, Text: event.Text}, true
		}
		return text.Intent{}, false
	}

	if key == "Escape" || key == "Esc" {
		v.count, v.opCount, v.pending, v.pendingOp = 0, 0, "", ""
		v.countExplicit = false
		v.pendingCount = 0
		v.pendingStartedAt = time.Time{}
		v.awaitingCharacter, v.awaitingTill = 0, false
		v.goalColumn = -1
		if v.mode == Visual || v.mode == LineVisual {
			v.mode = Normal
			v.textVisualActive = false
			return text.Intent{Name: "vim.collapse-selection"}, true
		}
		return text.Intent{}, true
	}
	if event.Modifiers&text.ModControl != 0 && (key == "r" || key == "R") {
		return text.Intent{Name: commands.Redo}, true
	}
	if event.Modifiers&(text.ModAlt|text.ModControl|text.ModMeta) != 0 {
		return text.Intent{}, false
	}
	if event.Key == "Enter" && event.Text == "" {
		return v.handleNormalKey("Enter", state, now)
	}
	if event.Key == "Backspace" || event.Key == "Delete" {
		return v.handleNormalKey(event.Key, state, now)
	}
	if event.Key == "ArrowLeft" || event.Key == "ArrowRight" || event.Key == "ArrowUp" || event.Key == "ArrowDown" {
		return v.handleNormalKey(event.Key, state, now)
	}
	if event.Text == "" {
		return text.Intent{}, false
	}
	return v.handleNormalKey(event.Text, state, now)
}

func (v *Keymap) handleNormalKey(key string, state text.State, now time.Time) (text.Intent, bool) {
	if v.mode == Visual || v.mode == LineVisual {
		return v.handleVisualKey(key, state)
	}
	if v.pending == "g" {
		n := max(1, v.pendingCount)
		v.pending = ""
		v.pendingCount = 0
		v.pendingStartedAt = time.Time{}
		if key == "g" {
			v.goalColumn = -1
			return moveIntent("vim.move-caret", lineStartAtNumber(state.View(), n-1)), true
		}
		if key == "j" || key == "k" {
			name := "vim.move-display-line-down"
			if key == "k" {
				name = "vim.move-display-line-up"
			}
			return text.Intent{Name: name, Count: n}, true
		}
		return text.Intent{}, true
	}
	if v.pending == "z" {
		n := max(1, v.pendingCount)
		v.pending, v.pendingCount = "", 0
		v.pendingStartedAt = time.Time{}
		return interpretZCommand(key, n)
	}
	if v.pending == "register-name" {
		v.pending = ""
		if isSingleGrapheme(key) && key == "+" {
			v.selectedRegister = '+'
		}
		return text.Intent{}, true
	}
	if v.pending == "search" {
		switch key {
		case "Escape", "Esc":
			v.pending, v.searchQuery = "", ""
			v.pendingStartedAt = time.Time{}
			return text.Intent{}, true
		case "Enter":
			query := v.searchQuery
			dir := v.searchDir
			v.pending, v.searchQuery = "", ""
			v.pendingStartedAt = time.Time{}
			if query == "" {
				query = v.searchPattern
			} else {
				v.searchPattern = query
			}
			v.lastSearchDir = dir
			if query == "" {
				return text.Intent{}, true
			}
			if found, ok := v.findSearch(state.View(), query, state.Selection().Head, dir, true); ok {
				v.searchPos = found.From
			} else {
				v.searchPos = state.Selection().Head
			}
			return moveIntent("vim.move-caret", v.searchPos), true
		case "Backspace":
			v.searchQuery = TrimLastGrapheme(v.searchQuery)
			return text.Intent{}, true
		}
		if key != "" && utf8.ValidString(key) {
			v.searchQuery += key
		}
		return text.Intent{}, true
	}
	if v.pending == "replace" {
		opN := max(1, v.pendingCount)
		v.pending, v.pendingCount = "", 0
		v.pendingStartedAt = time.Time{}
		if !isSingleGrapheme(key) {
			return text.Intent{}, true
		}
		pos := state.Selection().Head
		r := currentRuneRange(state.View(), pos, opN)
		if r.Empty() {
			return text.Intent{}, true
		}
		replacement := strings.Repeat(key, opN)
		v.lastChange = changeRecipe{kind: "range", fromDelta: int(r.From - pos), toDelta: int(r.To - pos), text: replacement}
		return text.Intent{Name: "vim.replace-range", Text: replacement, Range: r, HasRange: true}, true
	}
	if v.pending == "text-object" {
		op, around := v.pendingOp, v.objectAround
		opN := max(1, v.pendingCount)
		v.pending, v.pendingOp, v.pendingCount = "", "", 0
		r, ok := textObjectRange(state.View(), state.Selection().Head, key, around, opN)
		if !ok {
			return text.Intent{}, true
		}
		recipe := changeRecipe{kind: "operator", operator: op, motion: "object", object: key, count: opN, around: around}
		return v.operatorActionRecipe(op, r, state, false, recipe), true
	}
	if v.pending == "operator-find" {
		op, opN := v.pendingOp, max(1, v.pendingCount)
		dir, till := v.lastFindDir, v.lastFindTill
		v.pending, v.pendingOp, v.pendingCount = "", "", 0
		v.pendingStartedAt = time.Time{}
		v.awaitingCharacter, v.awaitingTill = 0, false
		if key == "Escape" || !isSingleGrapheme(key) {
			return text.Intent{}, true
		}
		pos := state.Selection().Head
		found := findRune(state.View(), pos, key, dir, till, opN)
		if found == pos {
			return text.Intent{}, true
		}
		v.lastFind = key
		end := found
		if dir > 0 {
			end = nextRune(state.View(), end)
			motion := "f"
			if till {
				motion = "t"
			}
			return v.operatorActionRecipe(op, text.Range{From: pos, To: end}, state, false,
				changeRecipe{kind: "operator", operator: op, motion: motion, count: opN}), true
		}
		start := found
		motion := "F"
		if till {
			motion = "T"
		}
		return v.operatorActionRecipe(op, text.Range{From: start, To: nextRune(state.View(), pos)}, state, false,
			changeRecipe{kind: "operator", operator: op, motion: motion, count: opN}), true
	}
	if v.pending == "find" {
		if key == "Escape" {
			v.pending = ""
			return text.Intent{}, true
		}
		if !isSingleGrapheme(key) {
			return text.Intent{}, true
		}
		dir, till := v.lastFindDir, v.lastFindTill
		count := max(1, v.pendingCount)
		v.pending, v.pendingCount = "", 0
		v.pendingStartedAt = time.Time{}
		v.awaitingCharacter, v.awaitingTill = 0, false
		v.lastFind = key
		return moveIntent("vim.find", findRune(state.View(), state.Selection().Head, key, dir, till, count)), true
	}
	if v.pending == "d" || v.pending == "c" || v.pending == "y" {
		op := v.pending
		opN := max(1, v.opCount)
		if v.count > 0 {
			opN *= v.count
		}
		if key == "i" || key == "a" {
			v.pending, v.pendingOp, v.pendingCount = "text-object", op, opN
			v.objectAround = key == "a"
			v.opCount, v.count = 0, 0
			return text.Intent{}, true
		}
		if key == "f" || key == "F" || key == "t" || key == "T" {
			v.pending, v.pendingOp, v.pendingCount = "operator-find", op, opN
			v.pendingStartedAt = now
			v.lastFindDir, v.lastFindTill = 1, key == "t"
			if key == "F" || key == "T" {
				v.lastFindDir = -1
			}
			if key == "T" {
				v.lastFindTill = true
			}
			v.awaitingCharacter, v.awaitingTill = v.lastFindDir, v.lastFindTill
			v.opCount, v.count = 0, 0
			return text.Intent{}, true
		}
		v.pending, v.opCount, v.count = "", 0, 0
		if key == op {
			r := LinewiseOperatorRange(state.View(), state.Selection().Head, opN, op)
			recipe := changeRecipe{kind: "operator", operator: op, motion: "line", count: opN, linewise: true}
			return v.operatorActionRecipe(op, r, state, true, recipe), true
		}
		if key == "w" || key == "W" || key == "b" || key == "B" || key == "e" || key == "E" || key == "$" || key == "0" || key == "^" || key == "h" || key == "l" {
			r, linewise := operatorRange(state.View(), state.Selection().Head, key, opN)
			recipe := changeRecipe{kind: "operator", operator: op, motion: key, count: opN, linewise: linewise}
			return v.operatorActionRecipe(op, r, state, linewise, recipe), true
		}
		if key == "j" || key == "k" {
			dir := 1
			if key == "k" {
				dir = -1
			}
			target := vertical(state.View(), state.Selection().Head, dir*opN, &v.goalColumn)
			r := linewiseBetween(state.View(), state.Selection().Head, target)
			recipe := changeRecipe{kind: "operator", operator: op, motion: key, count: opN, linewise: true}
			return v.operatorActionRecipe(op, r, state, true, recipe), true
		}
		return text.Intent{}, true
	}
	if isDigit(key) && (key != "0" || v.count > 0) {
		v.count = min(9999, v.count*10+int(key[0]-'0'))
		v.countExplicit = true
		return text.Intent{}, true
	}
	n := max(1, v.takeCount())
	pos := state.Selection().Head
	src := state.View()
	switch key {
	case "i":
		v.enterInsert(false, nil)
		return text.Intent{}, true
	case "a":
		v.enterInsert(true, nil)
		return moveIntent("vim.append", text.Cursor(pos).Head), true
	case "I":
		v.enterInsert(false, nil)
		return moveIntent("vim.insert-line-first", lineFirstNonBlank(src, pos)), true
	case "A":
		v.enterInsert(true, nil)
		return moveIntent("vim.insert-line-end", lineBounds(src, lineStart(src, pos)).contentEnd), true
	case "o":
		v.enterInsert(false, nil)
		return moveIntent("vim.open-line-below", lineBounds(src, lineStart(src, pos)).contentEnd), true
	case "O":
		v.enterInsert(false, nil)
		return moveIntent("vim.open-line-above", lineStart(src, pos)), true
	case "v":
		v.mode, v.goalColumn = Visual, -1
		v.textVisualActive = true
		return text.Intent{Name: "vim.start-selection"}, true
	case "V":
		v.mode, v.goalColumn = LineVisual, -1
		v.textVisualActive = false
		to := pos
		if n > 1 {
			to = vertical(src, pos, n-1, &v.goalColumn)
		}
		return moveIntent("vim.start-line-selection", to), true
	case "d", "c", "y":
		v.pending, v.opCount = key, n
		return text.Intent{}, true
	case "x":
		r := currentRuneRange(src, pos, n)
		recipe := changeRecipe{kind: "operator", operator: "d", motion: "x", count: n}
		return v.operatorActionRecipe("d", r, state, false, recipe), true
	case "X":
		start := pos
		for i := 0; i < n && start > lineStart(src, pos); i++ {
			start = previousRune(src, start)
		}
		recipe := changeRecipe{kind: "operator", operator: "d", motion: "X", count: n}
		return v.operatorActionRecipe("d", text.Range{From: start, To: pos}, state, false, recipe), true
	case "D":
		recipe := changeRecipe{kind: "operator", operator: "d", motion: "$", count: 1}
		return v.operatorActionRecipe("d", text.Range{From: pos, To: lineBounds(src, lineStart(src, pos)).contentEnd}, state, false, recipe), true
	case "C":
		recipe := changeRecipe{kind: "operator", operator: "c", motion: "$", count: 1}
		return v.operatorActionRecipe("c", text.Range{From: pos, To: lineBounds(src, lineStart(src, pos)).contentEnd}, state, false, recipe), true
	case "u":
		return text.Intent{Name: commands.Undo}, true
	case "p", "P":
		if v.selectedRegister == '+' {
			v.selectedRegister = 0
			if v.clipboard == nil {
				return text.Intent{}, true
			}
			name := "vim.paste-after"
			if key == "P" {
				name = "vim.paste-before"
			}
			return text.Intent{Name: name, Text: v.clipboard.ReadText(), Count: n, HasRange: true, Range: text.Range{From: pos, To: pos}}, true
		}
		if v.registerKind == RegisterBlock {
			name := IntentPasteBlockAfter
			if key == "P" {
				name = IntentPasteBlockBefore
			}
			return text.Intent{Name: name, Count: n}, true
		}
		if v.registerKind == RegisterTable {
			name := IntentPasteTableAfter
			if key == "P" {
				name = IntentPasteTableBefore
			}
			return text.Intent{Name: name, Count: n}, true
		}
		if !v.registerValid {
			return text.Intent{}, true
		}
		name := "vim.paste-after"
		if key == "P" {
			name = "vim.paste-before"
		}
		return text.Intent{Name: name, Text: v.register, Count: n, Register: runeForLine(v.registerLine), HasRange: true, Range: text.Range{From: pos, To: pos}}, true
	case "h", "ArrowLeft":
		v.goalColumn = -1
		return moveIntent("vim.move-horizontal", horizontal(src, pos, -n)), true
	case "l", "ArrowRight":
		v.goalColumn = -1
		return moveIntent("vim.move-horizontal", horizontal(src, pos, n)), true
	case "j", "ArrowDown":
		return moveIntent("vim.move-vertical", vertical(src, pos, n, &v.goalColumn)), true
	case "k", "ArrowUp":
		return moveIntent("vim.move-vertical", vertical(src, pos, -n, &v.goalColumn)), true
	case "w", "W":
		v.goalColumn = -1
		return moveIntent("vim.move-caret", wordForward(src, pos, n, key == "W")), true
	case "b", "B":
		v.goalColumn = -1
		return moveIntent("vim.move-caret", wordBackward(src, pos, n, key == "B")), true
	case "e", "E":
		v.goalColumn = -1
		return moveIntent("vim.move-caret", wordEnd(src, pos, n, key == "E")), true
	case "0", "Home":
		v.goalColumn = -1
		return moveIntent("vim.move-caret", lineStart(src, pos)), true
	case "^":
		v.goalColumn = -1
		return moveIntent("vim.move-caret", lineFirstNonBlank(src, pos)), true
	case "$", "End":
		v.goalColumn = -1
		return moveIntent("vim.move-caret", lineLastChar(src, pos)), true
	case "g":
		v.pending = "g"
		v.pendingCount = n
		v.pendingStartedAt = now
		return text.Intent{}, true
	case "G":
		v.goalColumn = -1
		if v.lastCountExplicit {
			return moveIntent("vim.move-caret", lineFirstNonBlank(src, lineStartAtNumber(src, n-1))), true
		}
		return moveIntent("vim.move-caret", documentLastChar(src)), true
	case "z":
		v.pending = "z"
		v.pendingCount = n
		v.pendingStartedAt = now
		return text.Intent{}, true
	case "f", "F", "t", "T":
		v.pending = "find"
		v.pendingCount = n
		v.pendingStartedAt = now
		v.lastFindDir = 1
		if key == "F" || key == "T" {
			v.lastFindDir = -1
		}
		v.lastFindTill = key == "t" || key == "T"
		v.awaitingCharacter, v.awaitingTill = v.lastFindDir, v.lastFindTill
		return text.Intent{}, true
	case "/", "?":
		v.pending = "search"
		v.pendingStartedAt = now
		v.searchQuery = ""
		v.searchOrigin = pos
		v.searchAnchor = state.Selection().Anchor
		v.searchInclusive, v.searchLinewise = false, false
		v.searchDir = 1
		if key == "?" {
			v.searchDir = -1
		}
		return text.Intent{}, true
	case "n", "N":
		if v.searchPattern == "" {
			return text.Intent{}, true
		}
		dir := v.searchDir
		if key == "N" {
			dir = -dir
		}
		if found, ok := v.findSearch(src, v.searchPattern, pos, dir, true); ok {
			v.searchPos = found.From
		} else {
			v.searchPos = pos
		}
		return moveIntent("vim.move-caret", v.searchPos), true
	case "r":
		v.pending, v.pendingCount = "replace", n
		v.pendingStartedAt = now
		return text.Intent{}, true
	case ".":
		return v.repeatLastChange(pos, state)
	case `"`:
		v.pending = "register-name"
		return text.Intent{}, true
	case ";", ",":
		if v.lastFind == "" {
			return text.Intent{}, true
		}
		dir, till := v.lastFindDir, v.lastFindTill
		if key == "," {
			dir = -dir
		}
		return moveIntent("vim.find", findRune(src, pos, v.lastFind, dir, till, n)), true
	case "Enter":
		return moveIntent("vim.move-caret", nextLineStart(src, pos)), true
	default:
		return text.Intent{}, false
	}
}

func (v *Keymap) handleVisualKey(key string, state text.State) (text.Intent, bool) {
	if v.pending == "g" {
		v.pending = ""
		if key == "g" {
			return extendIntent(0), true
		}
		return text.Intent{}, true
	}
	if v.pending == "visual-text-object" {
		around := v.objectAround
		v.pending = ""
		r, ok := textObjectRange(state.View(), state.Selection().Head, key, around, 1)
		if !ok {
			return text.Intent{}, true
		}
		return text.Intent{Name: "vim.select-range", Range: r, HasRange: true}, true
	}
	if isDigit(key) && (key != "0" || v.count > 0) {
		v.count = min(9999, v.count*10+int(key[0]-'0'))
		return text.Intent{}, true
	}
	n := max(1, v.takeCount())
	src := state.View()
	sel := state.Selection()
	pos := sel.Head
	switch key {
	case "i", "a":
		v.pending = "visual-text-object"
		v.objectAround = key == "a"
		return text.Intent{}, true
	case "v":
		v.mode = Normal
		return text.Intent{Name: "vim.collapse-selection"}, true
	case "V":
		if v.mode == LineVisual {
			v.mode = Normal
			return text.Intent{Name: "vim.collapse-selection"}, true
		}
		v.mode = LineVisual
		return text.Intent{}, true
	case "d", "x", "c", "y":
		r, _, linewise := v.SelectionRange(state)
		op := key
		if key == "x" {
			op = "d"
		}
		intent := v.operatorAction(op, r, state, linewise)
		if op == "d" || op == "y" {
			v.mode = Normal
		}
		return intent, true
	case "h", "ArrowLeft":
		return extendIntent(horizontal(src, pos, -n)), true
	case "l", "ArrowRight":
		return extendIntent(horizontal(src, pos, n)), true
	case "j", "ArrowDown":
		return extendIntent(vertical(src, pos, n, &v.goalColumn)), true
	case "k", "ArrowUp":
		return extendIntent(vertical(src, pos, -n, &v.goalColumn)), true
	case "w", "W":
		return extendIntent(wordForward(src, pos, n, key == "W")), true
	case "b", "B":
		return extendIntent(wordBackward(src, pos, n, key == "B")), true
	case "e", "E":
		return extendIntent(wordEnd(src, pos, n, key == "E")), true
	case "0", "Home":
		return extendIntent(lineStart(src, pos)), true
	case "^":
		return extendIntent(lineFirstNonBlank(src, pos)), true
	case "$", "End":
		return extendIntent(lineLastChar(src, pos)), true
	case "g":
		v.pending = "g"
		return text.Intent{}, true
	case "G":
		return extendIntent(documentLastChar(src)), true
	case "Escape":
		v.mode = Normal
		return text.Intent{Name: "vim.collapse-selection"}, true
	default:
		return text.Intent{}, false
	}
}

func (v *Keymap) operatorIntent(op string, r text.Range, state text.State, linewise bool) text.Intent {
	if r.From > r.To {
		r = text.NewRange(r.From, r.To)
	}
	if r.Empty() {
		if op == "y" {
			v.storeRegister("", linewise)
			return text.Intent{Name: "vim.collapse-selection"}
		}
		return text.Intent{}
	}
	src := state.View()
	selected := src.Slice(r)
	if op == "y" {
		v.storeRegister(selected, linewise)
		return text.Intent{Name: "vim.collapse-selection"}
	}
	if op == "d" || op == "c" {
		v.storeRegister(selected, linewise)
		pos := state.Selection().Head
		v.lastChange = changeRecipe{kind: "range", fromDelta: int(r.From - pos), toDelta: int(r.To - pos)}
		name := "vim.delete-range"
		if op == "c" {
			name = "vim.change-range"
		}
		return text.Intent{Name: name, Text: selected, Range: r, HasRange: true, Count: boolInt(linewise)}
	}
	return text.Intent{}
}

func (v *Keymap) storeRegister(value string, linewise bool) {
	v.register, v.registerLine, v.registerValid = value, linewise, true
	v.registerKind = RegisterText
	if v.selectedRegister == '+' {
		if v.clipboard != nil {
			v.clipboard.WriteText(value)
		}
		v.selectedRegister = 0
	}
}

func (v *Keymap) operatorAction(op string, r text.Range, state text.State, linewise bool) text.Intent {
	pos := state.Selection().Head
	recipe := changeRecipe{kind: "range", fromDelta: int(r.From - pos), toDelta: int(r.To - pos)}
	return v.operatorActionRecipe(op, r, state, linewise, recipe)
}

func (v *Keymap) operatorActionRecipe(op string, r text.Range, state text.State, linewise bool, recipe changeRecipe) text.Intent {
	if op == "d" && linewise {
		r = includePreviousLineBreakForFinalDelete(state.View(), r)
		if recipe.kind == "range" {
			pos := state.Selection().Head
			recipe.fromDelta, recipe.toDelta = int(r.From-pos), int(r.To-pos)
		}
	}
	intent := v.operatorIntent(op, r, state, linewise)
	if op == "d" || op == "c" {
		v.lastChange = recipe
	}
	if op == "c" {
		var insertRecipe *changeRecipe
		if !r.Empty() {
			insertRecipe = &v.lastChange
		}
		v.enterInsert(false, insertRecipe)
	}
	return intent
}

func (v *Keymap) takeCount() int {
	n := v.count
	v.lastCountExplicit = v.countExplicit
	v.count = 0
	v.countExplicit = false
	return n
}

func (v *Keymap) repeatLastChange(pos text.Offset, state text.State) (text.Intent, bool) {
	src := state.View()
	switch v.lastChange.kind {
	case "insert":
		at := pos
		if v.lastChange.after && at < text.Offset(src.Len()) {
			at = src.NextGrapheme(at)
		}
		r, replacement := replayInsertEvents(src, text.Range{From: at, To: at}, at, v.lastChange.insertEvents)
		return text.Intent{Name: "vim.repeat-range", Text: replacement, Range: r, HasRange: true}, true
	case "range":
		from := clampOffsetLength(int(pos)+v.lastChange.fromDelta, src.Len())
		to := clampOffsetLength(int(pos)+v.lastChange.toDelta, src.Len())
		if to < from {
			from, to = to, from
		}
		return text.Intent{Name: "vim.repeat-range", Text: v.lastChange.text, Range: text.Range{From: from, To: to}, HasRange: true}, true
	case "operator":
		r, linewise, ok := recipeRange(src, pos, v.lastChange)
		if !ok {
			return text.Intent{}, true
		}
		if v.lastChange.operator == "c" && len(v.lastChange.insertEvents) > 0 {
			at := r.From
			r, replacement := replayInsertEvents(src, r, at, v.lastChange.insertEvents)
			return text.Intent{Name: "vim.repeat-range", Text: replacement, Range: r, HasRange: true}, true
		}
		v.lastChange.fromDelta = int(r.From - pos)
		v.lastChange.toDelta = int(r.To - pos)
		return text.Intent{Name: "vim.repeat-range", Text: v.lastChange.text, Range: r, HasRange: true, Count: boolInt(linewise)}, true
	default:
		return text.Intent{}, true
	}
}

// replayInsertEvents applies an insert-mode recipe to a small source window.
// The initial range models a change operator; Backspace/Delete are replayed
// against grapheme boundaries and may reach into the surrounding source.
func replayInsertEvents(source text.View, initial text.Range, cursor text.Offset, events []string) (text.Range, string) {
	leftDeletes, rightDeletes := 0, 0
	for _, event := range events {
		switch event {
		case "Backspace":
			leftDeletes++
		case "Delete":
			rightDeletes++
		}
	}
	from, to := initial.From, initial.To
	for i := 0; i < leftDeletes && from > 0; i++ {
		from = source.PreviousGrapheme(from)
	}
	for i := 0; i < rightDeletes && to < text.Offset(source.Len()); i++ {
		to = source.NextGrapheme(to)
	}
	original := source.Slice(text.Range{From: from, To: to})
	localFrom := int(initial.From - from)
	localTo := int(initial.To - from)
	localCursor := int(cursor - from)
	if localFrom < 0 {
		localFrom = 0
	}
	if localTo > len(original) {
		localTo = len(original)
	}
	if localFrom > localTo {
		localFrom = localTo
	}
	buffer, err := text.NewBuffer(original)
	if err != nil {
		return text.Range{From: from, To: to}, original
	}
	if localFrom != localTo {
		if _, err := buffer.Replace(text.Range{From: text.Offset(localFrom), To: text.Offset(localTo)}, ""); err == nil {
			localCursor = localFrom
		}
	}
	for _, event := range events {
		view := buffer.View()
		var r text.Range
		switch event {
		case "Backspace":
			if localCursor == 0 {
				continue
			}
			r = text.Range{From: view.PreviousGrapheme(text.Offset(localCursor)), To: text.Offset(localCursor)}
			localCursor = int(r.From)
			_, _ = buffer.Replace(r, "")
		case "Delete":
			if localCursor >= view.Len() {
				continue
			}
			r = text.Range{From: text.Offset(localCursor), To: view.NextGrapheme(text.Offset(localCursor))}
			_, _ = buffer.Replace(r, "")
		default:
			if event == "" {
				continue
			}
			r = text.Range{From: text.Offset(localCursor), To: text.Offset(localCursor)}
			if _, err := buffer.Replace(r, event); err == nil {
				localCursor += len(event)
			}
		}
	}
	return text.Range{From: from, To: to}, buffer.View().String()
}

func recipeRange(src text.View, pos text.Offset, recipe changeRecipe) (text.Range, bool, bool) {
	n := max(1, recipe.count)
	switch recipe.motion {
	case "line":
		return LinewiseOperatorRange(src, pos, n, recipe.operator), true, true
	case "object":
		r, ok := textObjectRange(src, pos, recipe.object, recipe.around, n)
		return r, false, ok
	case "x":
		return currentRuneRange(src, pos, n), false, true
	case "X":
		start := pos
		for i := 0; i < n && start > lineStart(src, pos); i++ {
			start = previousRune(src, start)
		}
		return text.Range{From: start, To: pos}, false, true
	case "j", "k":
		dir := n
		if recipe.motion == "k" {
			dir = -dir
		}
		goal := -1
		target := vertical(src, pos, dir, &goal)
		r := linewiseBetween(src, pos, target)
		if recipe.operator == "d" {
			r = includePreviousLineBreakForFinalDelete(src, r)
		}
		return r, true, true
	default:
		r, linewise := operatorRange(src, pos, recipe.motion, n)
		return r, linewise, !r.Empty()
	}
}

func includePreviousLineBreakForFinalDelete(src text.View, r text.Range) text.Range {
	if r.To == text.Offset(src.Len()) && r.From > 0 && byteAt(src, r.From-1) == '\n' {
		r.From--
	}
	return r
}

func clampOffsetLength(offset, length int) text.Offset {
	if offset < 0 {
		return 0
	}
	if offset > length {
		return text.Offset(length)
	}
	return text.Offset(offset)
}

// RegisterCommands installs the default text commands used by this keymap.
// A consumer may register additional intent handlers alongside these.
func RegisterCommands(registry *text.Commands) error {
	if err := commands.RegisterStandard(registry); err != nil {
		return err
	}
	custom := []text.Command{
		text.CommandFunc{ID: "vim.move-caret", Do: setCaret},
		text.CommandFunc{ID: "vim.move-horizontal", Do: setCaret},
		text.CommandFunc{ID: "vim.move-vertical", Do: setCaret},
		text.CommandFunc{ID: "vim.find", Do: setCaret},
		text.CommandFunc{ID: "vim.extend-caret", Do: extendCaret},
		text.CommandFunc{ID: "vim.start-selection", Do: startSelection},
		text.CommandFunc{ID: "vim.start-line-selection", Do: startLineSelection},
		text.CommandFunc{ID: "vim.collapse-selection", Do: collapseSelection},
		text.CommandFunc{ID: "vim.delete-range", Do: deleteRange},
		text.CommandFunc{ID: "vim.change-range", Do: deleteRange},
		text.CommandFunc{ID: "vim.replace-range", Do: replaceRange},
		text.CommandFunc{ID: "vim.repeat-range", Do: repeatRange},
		text.CommandFunc{ID: "vim.insert-text", Do: insertText},
		text.CommandFunc{ID: "vim.select-range", Do: selectRange},
		text.CommandFunc{ID: "vim.paste-after", Do: func(s *text.Session, in text.Intent) error { return paste(s, in, false) }},
		text.CommandFunc{ID: "vim.paste-before", Do: func(s *text.Session, in text.Intent) error { return paste(s, in, true) }},
		text.CommandFunc{ID: "vim.append", Do: appendAt},
		text.CommandFunc{ID: "vim.insert-line-first", Do: insertAt},
		text.CommandFunc{ID: "vim.insert-line-end", Do: insertAt},
		text.CommandFunc{ID: "vim.open-line-below", Do: openLineBelow},
		text.CommandFunc{ID: "vim.open-line-above", Do: openLineAbove},
		text.CommandFunc{ID: "vim.exit-insert", Do: exitInsert},
	}
	for _, c := range custom {
		if err := registry.Register(c); err != nil {
			return err
		}
	}
	return nil
}

func setCaret(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	return s.SetSelection(text.Cursor(in.Range.From))
}

func extendCaret(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	sel := s.Snapshot().Selection()
	return s.SetSelection(text.NewSelection(sel.Anchor, in.Range.From))
}

func startSelection(s *text.Session, _ text.Intent) error {
	state := s.Snapshot()
	return s.SetSelection(text.Cursor(state.Selection().Head))
}

func startLineSelection(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	state := s.Snapshot()
	return s.SetSelection(text.NewSelection(state.Selection().Head, in.Range.From))
}

func collapseSelection(s *text.Session, _ text.Intent) error {
	state := s.Snapshot()
	return s.SetSelection(text.Cursor(state.Selection().Head))
}

func deleteRange(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	state := s.Snapshot()
	r := in.Range
	tx := state.Transaction()
	tx.Replace(r, "")
	tx.SetSelection(text.Cursor(r.From))
	tx.Group = "vim-operator"
	_, err := s.Apply(tx)
	return err
}

func replaceRange(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	state := s.Snapshot()
	tx := state.Transaction()
	tx.Replace(in.Range, in.Text)
	tx.SetSelection(text.Cursor(in.Range.From))
	tx.Group = "vim-replace"
	_, err := s.Apply(tx)
	return err
}

func repeatRange(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	state := s.Snapshot()
	r := in.Range
	position := r.From + text.Offset(len(in.Text))
	tx := state.Transaction()
	tx.Replace(r, in.Text)
	tx.Group = "vim-repeat"
	result, err := s.Apply(tx)
	if err != nil {
		return err
	}
	if in.Text != "" {
		position = result.State.View().PreviousGrapheme(position)
	}
	return s.SetSelection(text.Cursor(result.State.View().NormalizeGraphemeOffset(position)))
}

func insertText(s *text.Session, in text.Intent) error {
	if in.Text == "" || !utf8.ValidString(in.Text) {
		return nil
	}
	state := s.Snapshot()
	position := state.Selection().Head
	if in.Register == 'a' && position < text.Offset(state.Len()) {
		position = nextRune(state.View(), position)
	}
	tx := state.Transaction()
	tx.Replace(text.Range{From: position, To: position}, in.Text)
	tx.Group = "vim-repeat"
	_, err := s.Apply(tx)
	return err
}

func selectRange(s *text.Session, in text.Intent) error {
	if !in.HasRange || in.Range.Empty() {
		return nil
	}
	state := s.Snapshot()
	return s.SetSelection(text.NewSelection(in.Range.From, previousRune(state.View(), in.Range.To)))
}

func paste(s *text.Session, in text.Intent, before bool) error {
	if !in.HasRange || (in.Text == "" && in.Register != 'l') {
		return nil
	}
	state := s.Snapshot()
	at := in.Range.From
	if in.Register == 'l' {
		start := lineStart(state.View(), at)
		if before {
			at = start
		} else {
			end := lineBounds(state.View(), start).contentEnd
			if end < text.Offset(state.Len()) {
				end++
			}
			at = end
		}
		if in.Count > 0 {
			in.Text = strings.Repeat(in.Text, in.Count)
		}
		if in.Text == "" {
			in.Text = "\n"
		} else if at < text.Offset(state.Len()) {
			if !strings.HasSuffix(in.Text, "\n") {
				in.Text += "\n"
			}
		} else if at > 0 && byteBefore(state.View(), at) != '\n' {
			in.Text = "\n" + in.Text
		}
	} else {
		src := state.View()
		end := lineBounds(src, lineStart(src, at)).contentEnd
		if !before && at < end {
			at = nextRune(src, at)
		}
		if in.Count > 1 {
			in.Text = strings.Repeat(in.Text, in.Count)
		}
	}
	tx := state.Transaction()
	tx.Replace(text.Range{From: at, To: at}, in.Text)
	tx.SetSelection(text.Cursor(at + text.Offset(len(in.Text))))
	_, err := s.Apply(tx)
	return err
}

func appendAt(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	state := s.Snapshot()
	at := in.Range.From
	end := lineBounds(state.View(), lineStart(state.View(), at)).contentEnd
	if at < end {
		at = nextRune(state.View(), at)
	}
	return s.SetSelection(text.Cursor(at))
}

func insertAt(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	return s.SetSelection(text.Cursor(in.Range.From))
}

func openLineBelow(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	state := s.Snapshot()
	at := in.Range.From
	tx := state.Transaction()
	tx.Replace(text.Range{From: at, To: at}, "\n")
	tx.SetSelection(text.Cursor(at + 1))
	_, err := s.Apply(tx)
	return err
}

func openLineAbove(s *text.Session, in text.Intent) error {
	if !in.HasRange {
		return nil
	}
	state := s.Snapshot()
	at := in.Range.From
	tx := state.Transaction()
	tx.Replace(text.Range{From: at, To: at}, "\n")
	tx.SetSelection(text.Cursor(at))
	_, err := s.Apply(tx)
	return err
}

func exitInsert(s *text.Session, in text.Intent) error {
	state := s.Snapshot()
	pos := state.Selection().Head
	if in.Count != 0 && pos > lineStart(state.View(), pos) {
		pos = previousRune(state.View(), pos)
	}
	return s.SetSelection(text.Cursor(pos))
}

func moveIntent(name string, at text.Offset) text.Intent {
	return text.Intent{Name: name, Range: text.Range{From: at, To: at}, HasRange: true}
}

func extendIntent(at text.Offset) text.Intent {
	return text.Intent{Name: "vim.extend-caret", Range: text.Range{From: at, To: at}, HasRange: true}
}

func operatorRange(src text.View, pos text.Offset, motion string, count int) (text.Range, bool) {
	count = max(1, count)
	line := lineStart(src, pos)
	contentEnd := lineBounds(src, line).contentEnd
	switch motion {
	case "h":
		start := horizontal(src, pos, -count)
		return text.Range{From: start, To: pos}, false
	case "l":
		end := pos
		for i := 0; i < count && end < contentEnd; i++ {
			end = nextRune(src, end)
		}
		return text.Range{From: pos, To: end}, false
	case "w", "W":
		return text.Range{From: pos, To: wordForward(src, pos, count, motion == "W")}, false
	case "b", "B":
		return text.Range{From: wordBackward(src, pos, count, motion == "B"), To: pos}, false
	case "e", "E":
		end := wordEnd(src, pos, count, motion == "E")
		if end < text.Offset(src.Len()) {
			end = nextRune(src, end)
		}
		return text.Range{From: pos, To: end}, false
	case "0":
		return text.Range{From: line, To: pos}, false
	case "^":
		return text.Range{From: lineFirstNonBlank(src, pos), To: pos}, false
	case "$":
		return text.Range{From: pos, To: contentEnd}, false
	}
	return text.Range{}, false
}

func lineRange(src text.View, pos text.Offset, count int) text.Range {
	from := lineStart(src, pos)
	end := from
	for i := 0; i < max(1, count); i++ {
		contentEnd := lineBounds(src, end).contentEnd
		end = contentEnd
		if end < text.Offset(src.Len()) && byteAt(src, end) == '\n' {
			end++
		}
	}
	return text.Range{From: from, To: end}
}

func linewiseBetween(src text.View, a, b text.Offset) text.Range {
	lo := lineStart(src, minOffset(a, b))
	hi := lineStart(src, maxOffset(a, b))
	end := lineBounds(src, hi).contentEnd
	if end < text.Offset(src.Len()) && byteAt(src, end) == '\n' {
		end++
	}
	return text.Range{From: lo, To: end}
}

func textObjectRange(src text.View, pos text.Offset, object string, around bool, count int) (text.Range, bool) {
	if pos < 0 || pos >= text.Offset(src.Len()) {
		return text.Range{}, false
	}
	ch := runeAt(src, pos)
	if object == "w" || object == "W" {
		class := wordClass(ch, object == "W")
		if class == 0 {
			class = 0 // whitespace is a valid inner word object
		}
		from, to := pos, nextRune(src, pos)
		for from > 0 {
			prev := previousRune(src, from)
			if wordClass(runeAt(src, prev), object == "W") != class {
				break
			}
			from = prev
		}
		for to < text.Offset(src.Len()) && wordClass(runeAt(src, to), object == "W") == class {
			to = nextRune(src, to)
		}
		for i := 1; i < max(1, count); i++ {
			if to >= text.Offset(src.Len()) {
				break
			}
			next := to
			for next < text.Offset(src.Len()) && unicode.IsSpace(runeAt(src, next)) {
				next = nextRune(src, next)
			}
			if next >= text.Offset(src.Len()) {
				break
			}
			c := wordClass(runeAt(src, next), object == "W")
			if c != class {
				break
			}
			to = nextRune(src, next)
			for to < text.Offset(src.Len()) && wordClass(runeAt(src, to), object == "W") == c {
				to = nextRune(src, to)
			}
		}
		if around {
			end := to
			for end < text.Offset(src.Len()) && unicode.IsSpace(runeAt(src, end)) {
				end = nextRune(src, end)
			}
			if end > to {
				to = end
			} else {
				start := from
				for start > 0 {
					prev := previousRune(src, start)
					if !unicode.IsSpace(runeAt(src, prev)) {
						break
					}
					start = prev
				}
				from = start
			}
		}
		return text.Range{From: from, To: to}, true
	}

	var open, close rune
	switch object {
	case "\"", "'", "`":
		open, close = []rune(object)[0], []rune(object)[0]
	case "(", ")":
		open, close = '(', ')'
	case "[", "]":
		open, close = '[', ']'
	case "{", "}":
		open, close = '{', '}'
	default:
		return text.Range{}, false
	}
	left, right := text.Offset(-1), text.Offset(-1)
	if open == close {
		for p := pos; p >= 0; p = previousRune(src, p) {
			if runeAt(src, p) == open {
				left = p
				break
			}
		}
		if left >= 0 {
			for p := nextRune(src, left); p < text.Offset(src.Len()); p = nextRune(src, p) {
				if runeAt(src, p) == close {
					right = p
					break
				}
			}
		}
	} else {
		depth := 0
		for p := pos; p >= 0; p = previousRune(src, p) {
			r := runeAt(src, p)
			if r == close {
				depth++
			}
			if r == open {
				if depth == 0 {
					left = p
					break
				}
				depth--
			}
		}
		if left >= 0 {
			depth = 0
			for p := left; p < text.Offset(src.Len()); p = nextRune(src, p) {
				r := runeAt(src, p)
				if r == open {
					depth++
				}
				if r == close {
					depth--
					if depth == 0 {
						right = p
						break
					}
				}
			}
		}
	}
	if left < 0 || right < left {
		return text.Range{}, false
	}
	from, to := nextRune(src, left), right
	if around {
		from, to = left, nextRune(src, right)
	}
	return text.Range{From: from, To: to}, true
}

func (v *Keymap) findSearch(src text.View, query string, from text.Offset, direction int, wrap bool) (text.Range, bool) {
	provider := v.search
	if provider == nil {
		provider = literalSmartCaseSearch{}
	}
	return provider.Find(src, query, from, direction, wrap)
}

func currentRuneRange(src text.View, pos text.Offset, count int) text.Range {
	end := pos
	for i := 0; i < max(1, count); i++ {
		lineEnd := lineBounds(src, lineStart(src, end)).contentEnd
		if end >= lineEnd {
			break
		}
		end = nextRune(src, end)
	}
	return text.Range{From: pos, To: end}
}

type bounds struct{ start, contentEnd, nextStart text.Offset }

func lineBounds(src text.View, start text.Offset) bounds {
	if start < 0 {
		start = 0
	}
	if start > text.Offset(src.Len()) {
		start = text.Offset(src.Len())
	}
	if i := src.IndexByte('\n', start); i >= 0 {
		return bounds{start: start, contentEnd: i, nextStart: i + 1}
	}
	return bounds{start: start, contentEnd: text.Offset(src.Len()), nextStart: text.Offset(src.Len())}
}

func lineStart(src text.View, pos text.Offset) text.Offset {
	pos = clampOffset(src, pos)
	if i := src.LastIndexByte('\n', pos); i >= 0 {
		return text.Offset(i + 1)
	}
	return 0
}

func lineFirstNonBlank(src text.View, pos text.Offset) text.Offset {
	start := lineStart(src, pos)
	end := lineBounds(src, start).contentEnd
	for start < end {
		r, n, ok := src.RuneAt(start)
		if !ok {
			break
		}
		if !unicode.IsSpace(r) {
			break
		}
		start += text.Offset(n)
	}
	return start
}

func lineLastChar(src text.View, pos text.Offset) text.Offset {
	end := lineBounds(src, lineStart(src, pos)).contentEnd
	if end == lineStart(src, pos) {
		return end
	}
	return previousRune(src, end)
}

func documentLastChar(src text.View) text.Offset {
	if src.Empty() {
		return 0
	}
	pos := text.Offset(src.Len())
	if byteAt(src, pos-1) == '\n' {
		pos--
	}
	if pos == 0 {
		return 0
	}
	return previousRune(src, pos)
}

func nextLineStart(src text.View, pos text.Offset) text.Offset {
	line := lineStart(src, pos)
	end := lineBounds(src, line).nextStart
	return end
}

func horizontal(src text.View, pos text.Offset, count int) text.Offset {
	start := lineStart(src, pos)
	b := lineBounds(src, start)
	last := lineLastChar(src, pos)
	for count > 0 && pos < last {
		pos = nextRune(src, pos)
		count--
	}
	for count < 0 && pos > start {
		pos = previousRune(src, pos)
		count++
	}
	if pos > b.contentEnd {
		pos = b.contentEnd
	}
	return pos
}

func vertical(src text.View, pos text.Offset, lines int, goal *int) text.Offset {
	if *goal < 0 {
		*goal = runeColumn(src, pos)
	}
	for lines > 0 {
		start := lineBounds(src, lineStart(src, pos)).nextStart
		if start == lineStart(src, pos) {
			break
		}
		pos = atRuneColumn(src, start, *goal)
		lines--
	}
	for lines < 0 {
		start := lineStart(src, pos)
		if start == 0 {
			break
		}
		prev := previousRune(src, start-1)
		pos = atRuneColumn(src, lineStart(src, prev), *goal)
		lines++
	}
	return pos
}

func runeColumn(src text.View, pos text.Offset) int {
	start := lineStart(src, pos)
	return src.RuneCount(text.Range{From: start, To: pos})
}

func atRuneColumn(src text.View, start text.Offset, col int) text.Offset {
	end := lineBounds(src, start).contentEnd
	pos := start
	for i := 0; i < col && pos < end; i++ {
		pos = nextRune(src, pos)
	}
	return pos
}

func wordForward(src text.View, pos text.Offset, count int, big bool) text.Offset {
	for n := 0; n < count && pos < text.Offset(src.Len()); n++ {
		class := wordClass(runeAt(src, pos), big)
		if class != 0 {
			for pos < text.Offset(src.Len()) && wordClass(runeAt(src, pos), big) == class {
				pos = nextRune(src, pos)
			}
		}
		for pos < text.Offset(src.Len()) && wordClass(runeAt(src, pos), big) == 0 {
			pos = nextRune(src, pos)
		}
	}
	return pos
}

func wordBackward(src text.View, pos text.Offset, count int, big bool) text.Offset {
	for n := 0; n < count && pos > 0; n++ {
		pos = previousRune(src, pos)
		for pos > 0 && wordClass(runeAt(src, pos), big) == 0 {
			pos = previousRune(src, pos)
		}
		class := wordClass(runeAt(src, pos), big)
		for pos > 0 {
			prev := previousRune(src, pos)
			if wordClass(runeAt(src, prev), big) != class {
				break
			}
			pos = prev
		}
	}
	return pos
}

func wordEnd(src text.View, pos text.Offset, count int, big bool) text.Offset {
	if pos >= text.Offset(src.Len()) {
		return pos
	}
	for n := 0; n < count; n++ {
		class := wordClass(runeAt(src, pos), big)
		if class == 0 {
			for pos < text.Offset(src.Len()) && wordClass(runeAt(src, pos), big) == 0 {
				pos = nextRune(src, pos)
			}
			if pos >= text.Offset(src.Len()) {
				return text.Offset(src.Len())
			}
			class = wordClass(runeAt(src, pos), big)
		}
		for pos < text.Offset(src.Len()) {
			next := nextRune(src, pos)
			if next >= text.Offset(src.Len()) || wordClass(runeAt(src, next), big) != class {
				break
			}
			pos = next
		}
		if n+1 < count {
			pos = nextRune(src, pos)
			for pos < text.Offset(src.Len()) && wordClass(runeAt(src, pos), big) == 0 {
				pos = nextRune(src, pos)
			}
		}
	}
	return pos
}

func wordClass(r rune, big bool) int {
	if unicode.IsSpace(r) {
		return 0
	}
	if big {
		return 1
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
		return 1
	}
	return 2
}

func findRune(src text.View, pos text.Offset, target string, dir int, till bool, count int) text.Offset {
	for i := 0; i < count; i++ {
		line := lineStart(src, pos)
		b := lineBounds(src, line)
		found := text.Offset(-1)
		if dir >= 0 {
			for p := nextRune(src, pos); p < b.contentEnd; p = nextRune(src, p) {
				if src.Slice(text.Range{From: p, To: nextRune(src, p)}) == target {
					found = p
					break
				}
			}
		} else {
			for p := previousRune(src, pos); p >= line && p < pos; p = previousRune(src, p) {
				if src.Slice(text.Range{From: p, To: nextRune(src, p)}) == target {
					found = p
					break
				}
			}
		}
		if found < 0 {
			return pos
		}
		pos = found
		if till {
			if dir >= 0 {
				pos = previousRune(src, found)
			} else {
				pos = nextRune(src, found)
			}
		}
	}
	return pos
}

func runeAt(src text.View, pos text.Offset) rune {
	if pos < 0 || pos >= text.Offset(src.Len()) {
		return 0
	}
	r, _, _ := src.RuneAt(pos)
	return r
}

func isSingleGrapheme(value string) bool {
	if value == "" {
		return false
	}
	view := text.MustBuffer(value).View()
	return view.GraphemeCount(text.Range{From: 0, To: text.Offset(view.Len())}) == 1
}

func previousRune(src text.View, pos text.Offset) text.Offset {
	return src.PreviousGrapheme(pos)
}

func nextRune(src text.View, pos text.Offset) text.Offset {
	return src.NextGrapheme(pos)
}

func clampOffset(src text.View, pos text.Offset) text.Offset {
	if pos < 0 {
		return 0
	}
	if pos > text.Offset(src.Len()) {
		return text.Offset(src.Len())
	}
	return pos
}

func byteAt(src text.View, pos text.Offset) byte {
	b, _ := src.ByteAt(pos)
	return b
}

func byteBefore(src text.View, pos text.Offset) byte {
	if pos <= 0 {
		return 0
	}
	return byteAt(src, pos-1)
}

func minOffset(a, b text.Offset) text.Offset {
	if a < b {
		return a
	}
	return b
}
func maxOffset(a, b text.Offset) text.Offset {
	if a > b {
		return a
	}
	return b
}
func isDigit(s string) bool { return len(s) == 1 && s[0] >= '0' && s[0] <= '9' }
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
func runeForLine(line bool) rune {
	if line {
		return 'l'
	}
	return 0
}
