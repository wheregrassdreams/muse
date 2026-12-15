package input

// EventKind names source-editing intents independently of a UI toolkit.
type EventKind uint8

const (
	InsertText EventKind = iota + 1
	DeleteBackward
	DeleteForward
	MoveHorizontal
	SetSelection
	Undo
	Redo
)

// Event carries a keymap-neutral editing intent. Coordinates are UTF-8 byte
// offsets into the current source snapshot.
type Event struct {
	Kind      EventKind
	Text      string
	Direction int
	Extend    bool
	Anchor    int
	Head      int
	Inclusive bool
	Linewise  bool
}

// OperationKind names keymap-neutral editor operations. The host decides how
// to realize operations that require viewport, block, clipboard, or platform
// state.
type OperationKind string

const (
	OperationBeginCharacterFind  OperationKind = "begin-character-find"
	OperationFindCharacter       OperationKind = "find-character"
	OperationRepeatCharacterFind OperationKind = "repeat-character-find"
	OperationBeginReplace        OperationKind = "begin-replace"
	OperationMoveHorizontal      OperationKind = "move-horizontal"
	OperationPutRegister         OperationKind = "put-register"
	OperationReplaceCharacter    OperationKind = "replace-character"
	OperationBeginSearch         OperationKind = "begin-search"
	OperationSubmitSearch        OperationKind = "submit-search"
	OperationCancelSearch        OperationKind = "cancel-search"
	OperationRepeatSearch        OperationKind = "repeat-search"
	OperationScrollCaretLine     OperationKind = "scroll-caret-line"
	OperationFoldAtCaret         OperationKind = "fold-at-caret"
	OperationFoldAll             OperationKind = "fold-all"
	OperationRevealCaret         OperationKind = "reveal-caret"
)

type CaretLinePlacement uint8

const (
	CaretLineTop CaretLinePlacement = iota + 1
	CaretLineCenter
	CaretLineBottom
)

// FoldOperation is a neutral folding command. A parser/block adapter maps it
// to its own fold-section state machine.
type FoldOperation uint8

const (
	FoldToggle FoldOperation = iota + 1
	FoldClose
	FoldOpen
	FoldToggleRecursive
	FoldCloseRecursive
	FoldOpenRecursive
	FoldReveal
	FoldCloseAll
	FoldOpenAll
)

// Operation is a keymap-neutral editor intent. Fields unused by Kind are
// ignored. It contains no input-device or presentation types.
type Operation struct {
	Kind       OperationKind
	Count      int
	Direction  int
	Character  string
	Till       bool
	Reverse    bool
	WithinLine bool
	Extend     bool
	Before     bool
	Placement  CaretLinePlacement
	Fold       FoldOperation
}
