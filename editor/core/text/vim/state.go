package vim

import (
	"strconv"
	"strings"
	"time"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

// RegisterKind describes the register payload owner. The text engine owns text
// and line registers; block/table register payloads stay in host extensions.
type RegisterKind uint8

const (
	RegisterNone RegisterKind = iota
	RegisterText
	RegisterBlock
	RegisterTable
)

// SequenceState is a detached view of count and pending operator state.
type SequenceState struct {
	Count         int
	OperatorCount int
	Pending       string
	Linewise      bool
}

// ViewState is a detached snapshot for status labels, prompts and host input
// routing. It contains no renderer or block/table geometry.
type ViewState struct {
	Keymap               string
	Mode                 Mode
	Pending              string
	Count                int
	OperatorCount        int
	Linewise             bool
	Searching            bool
	SearchDirection      int
	SearchQuery          string
	SearchStartCaret     text.Offset
	SearchStartAnchor    text.Offset
	SearchStartInclusive bool
	SearchStartLinewise  bool
	LastSearch           string
	LastSearchDirection  int
	AwaitingCharacter    int
	AwaitingTill         bool
	AwaitingReplacement  bool
	CharacterCount       int
	PrefixStartedAt      time.Time
	Register             string
	RegisterValid        bool
	RegisterLine         bool
	RegisterKind         RegisterKind
	VimTextVisualActive  bool
	FindCharacter        string
	FindDirection        int
	FindTill             bool
	FindValid            bool
}

func (v *Keymap) View() ViewState {
	if v == nil {
		return ViewState{Keymap: "vim", Mode: Normal}
	}
	characterCount := 0
	if v.pending == "find" || v.pending == "replace" {
		characterCount = v.pendingCount
	}
	return ViewState{
		Keymap: "vim", Mode: v.mode, Pending: v.pending, Count: v.count,
		OperatorCount: v.opCount, Linewise: v.linewise, Searching: v.pending == "search",
		SearchDirection: v.searchDir, SearchQuery: v.searchQuery,
		SearchStartCaret: v.searchOrigin, SearchStartAnchor: v.searchAnchor,
		SearchStartInclusive: v.searchInclusive, SearchStartLinewise: v.searchLinewise,
		LastSearch: v.searchPattern, LastSearchDirection: v.lastSearchDir,
		AwaitingCharacter: v.awaitingCharacter, AwaitingTill: v.awaitingTill,
		AwaitingReplacement: v.pending == "replace", CharacterCount: characterCount,
		PrefixStartedAt: v.pendingStartedAt, Register: v.register,
		RegisterValid: v.HasRegister(), RegisterLine: v.registerLine,
		RegisterKind: v.registerKind, VimTextVisualActive: v.textVisualActive,
		FindCharacter: v.lastFind, FindDirection: v.lastFindDir,
		FindTill: v.lastFindTill, FindValid: v.lastFind != "",
	}
}

func (v *Keymap) KeymapName() string { return "vim" }

func (v *Keymap) AcceptsText() bool { return v == nil || v.mode == Insert }

func (v *Keymap) ModeLabel() string { return v.View().ModeLabel() }

func (s ViewState) ModeLabel() string {
	if s.Keymap == "" || s.Keymap == "default" {
		return ""
	}
	mode := s.Mode.String()
	if mode != "" {
		mode = strings.ToUpper(mode[:1]) + mode[1:]
	}
	label := s.Keymap + " " + mode
	if s.OperatorCount > 0 {
		label += " " + strconv.Itoa(s.OperatorCount)
	}
	label += s.Pending
	if s.Count > 0 {
		label += strconv.Itoa(s.Count)
	}
	return label
}

func (v *Keymap) SetMode(mode Mode) {
	if v == nil || mode > LineVisual {
		return
	}
	v.mode = mode
	v.textVisualActive = mode == Visual
}

func (v *Keymap) SetTextVisualActive(active bool) {
	if v != nil {
		v.textVisualActive = active
	}
}

func (v *Keymap) SetPending(prefix string, started time.Time) {
	if v == nil {
		return
	}
	v.pending, v.pendingStartedAt = prefix, started
}

func (v *Keymap) ClearPending() {
	if v != nil {
		v.pending, v.pendingCount = "", 0
		v.pendingStartedAt = time.Time{}
	}
}

func (v *Keymap) Pending() string {
	if v == nil {
		return ""
	}
	return v.pending
}

func (v *Keymap) Sequence() SequenceState {
	if v == nil {
		return SequenceState{}
	}
	return SequenceState{Count: v.count, OperatorCount: v.opCount, Pending: v.pending, Linewise: v.linewise}
}

func (v *Keymap) FeedCountDigit(digit rune) bool {
	if v == nil || digit < '0' || digit > '9' || digit == '0' && v.count == 0 {
		return false
	}
	v.count = min(9999, v.count*10+int(digit-'0'))
	v.countExplicit = true
	return true
}

func (v *Keymap) ConsumeCounts() (motion, operator int) {
	if v == nil {
		return 1, 1
	}
	motion, operator = max(1, v.count), max(1, v.opCount)
	v.count, v.countExplicit = 0, false
	return motion, operator
}

func (v *Keymap) BeginOperator(operator string, count int) {
	if v == nil {
		return
	}
	v.pending, v.opCount = operator, max(1, count)
}

func (v *Keymap) SetOperatorCount(count int) {
	if v != nil {
		v.opCount = count
	}
}

func (v *Keymap) SetCount(count int) {
	if v != nil {
		v.count = max(0, count)
		v.countExplicit = count > 0
	}
}

func (v *Keymap) Linewise() bool { return v != nil && v.linewise }

func (v *Keymap) SetLinewise(linewise bool) {
	if v != nil {
		v.linewise = linewise
	}
}

func (v *Keymap) ResetSequence() {
	if v == nil {
		return
	}
	v.count, v.opCount, v.pendingCount = 0, 0, 0
	v.countExplicit, v.lastCountExplicit = false, false
	v.pending, v.linewise = "", false
	v.pendingStartedAt = time.Time{}
}

func (v *Keymap) SetSearching(direction int, query string, caret, anchor text.Offset, inclusive, linewise bool) {
	if v == nil {
		return
	}
	v.mode, v.pending, v.searchDir, v.searchQuery = Normal, "search", direction, query
	v.searchOrigin, v.searchAnchor = caret, anchor
	v.searchInclusive, v.searchLinewise = inclusive, linewise
}

func (v *Keymap) UpdateSearchQuery(query string) {
	if v != nil && v.pending == "search" {
		v.searchQuery = query
	}
}

func (v *Keymap) EndSearch() {
	if v == nil {
		return
	}
	v.pending, v.searchQuery = "", ""
	v.pendingStartedAt = time.Time{}
	v.mode = Normal
}

func (v *Keymap) SetLastSearch(query string, direction int) {
	if v != nil {
		v.searchPattern, v.lastSearchDir = query, direction
	}
}

func (v *Keymap) SetAwaitingCharacter(direction int, till bool, count int) {
	if v == nil {
		return
	}
	v.pending, v.awaitingCharacter, v.awaitingTill = "find", direction, till
	v.pendingCount = max(1, count)
}

func (v *Keymap) ClearAwaitingCharacter() {
	if v == nil {
		return
	}
	if v.pending == "find" {
		v.pending = ""
	}
	v.awaitingCharacter, v.awaitingTill, v.pendingCount = 0, false, 0
	v.pendingStartedAt = time.Time{}
}

func (v *Keymap) SetAwaitingReplacement(count int) {
	if v != nil {
		v.pending, v.pendingCount = "replace", max(1, count)
	}
}

func (v *Keymap) ClearAwaitingReplacement() {
	if v == nil {
		return
	}
	if v.pending == "replace" {
		v.pending = ""
	}
	v.pendingCount = 0
	v.pendingStartedAt = time.Time{}
}

func (v *Keymap) SetLastFind(character string, direction int, till bool) {
	if v != nil {
		v.lastFind, v.lastFindDir, v.lastFindTill = character, direction, till
	}
}

func (v *Keymap) ClearLastFind() {
	if v != nil {
		v.lastFind, v.lastFindDir, v.lastFindTill = "", 0, false
	}
}

func (v *Keymap) SetTextRegister(value string, linewise bool) {
	if v != nil {
		v.register, v.registerLine, v.registerValid = value, linewise, true
		v.registerKind = RegisterText
	}
}

func (v *Keymap) SetHostRegister(kind RegisterKind) {
	if v == nil || kind != RegisterBlock && kind != RegisterTable {
		return
	}
	v.register, v.registerLine, v.registerValid = "", false, false
	v.registerKind = kind
}

func (v *Keymap) ClearRegister() {
	if v == nil {
		return
	}
	v.register, v.registerLine, v.registerValid = "", false, false
	v.registerKind = RegisterNone
}
