package text

import "github.com/wheregrassdreams/tarn/editor/core/text/input"

// The root aliases retain the original text package API while input contracts
// are owned by the independent input subpackage.
type EventKind = input.EventKind
type Event = input.Event
type OperationKind = input.OperationKind
type CaretLinePlacement = input.CaretLinePlacement
type FoldOperation = input.FoldOperation
type Operation = input.Operation
type Key = input.Key
type KeyEvent = input.KeyEvent
type Modifiers = input.Modifiers

const (
	InsertText     = input.InsertText
	DeleteBackward = input.DeleteBackward
	DeleteForward  = input.DeleteForward
	MoveHorizontal = input.MoveHorizontal
	SetSelection   = input.SetSelection
	Undo           = input.Undo
	Redo           = input.Redo
)

const (
	OperationBeginCharacterFind  = input.OperationBeginCharacterFind
	OperationFindCharacter       = input.OperationFindCharacter
	OperationRepeatCharacterFind = input.OperationRepeatCharacterFind
	OperationBeginReplace        = input.OperationBeginReplace
	OperationMoveHorizontal      = input.OperationMoveHorizontal
	OperationPutRegister         = input.OperationPutRegister
	OperationReplaceCharacter    = input.OperationReplaceCharacter
	OperationBeginSearch         = input.OperationBeginSearch
	OperationSubmitSearch        = input.OperationSubmitSearch
	OperationCancelSearch        = input.OperationCancelSearch
	OperationRepeatSearch        = input.OperationRepeatSearch
	OperationScrollCaretLine     = input.OperationScrollCaretLine
	OperationFoldAtCaret         = input.OperationFoldAtCaret
	OperationFoldAll             = input.OperationFoldAll
	OperationRevealCaret         = input.OperationRevealCaret
)

const (
	CaretLineTop    = input.CaretLineTop
	CaretLineCenter = input.CaretLineCenter
	CaretLineBottom = input.CaretLineBottom
)

const (
	FoldToggle          = input.FoldToggle
	FoldClose           = input.FoldClose
	FoldOpen            = input.FoldOpen
	FoldToggleRecursive = input.FoldToggleRecursive
	FoldCloseRecursive  = input.FoldCloseRecursive
	FoldOpenRecursive   = input.FoldOpenRecursive
	FoldReveal          = input.FoldReveal
	FoldCloseAll        = input.FoldCloseAll
	FoldOpenAll         = input.FoldOpenAll
)

const (
	ModShift   = input.ModShift
	ModControl = input.ModControl
	ModAlt     = input.ModAlt
	ModMeta    = input.ModMeta
)

const (
	KeyUnknown      = input.KeyUnknown
	Key0            = input.Key0
	Key1            = input.Key1
	Key2            = input.Key2
	Key3            = input.Key3
	Key4            = input.Key4
	Key5            = input.Key5
	Key6            = input.Key6
	Key7            = input.Key7
	Key8            = input.Key8
	Key9            = input.Key9
	KeyA            = input.KeyA
	KeyB            = input.KeyB
	KeyC            = input.KeyC
	KeyD            = input.KeyD
	KeyE            = input.KeyE
	KeyF            = input.KeyF
	KeyG            = input.KeyG
	KeyH            = input.KeyH
	KeyI            = input.KeyI
	KeyJ            = input.KeyJ
	KeyK            = input.KeyK
	KeyL            = input.KeyL
	KeyM            = input.KeyM
	KeyN            = input.KeyN
	KeyO            = input.KeyO
	KeyP            = input.KeyP
	KeyQ            = input.KeyQ
	KeyR            = input.KeyR
	KeyS            = input.KeyS
	KeyT            = input.KeyT
	KeyU            = input.KeyU
	KeyV            = input.KeyV
	KeyW            = input.KeyW
	KeyX            = input.KeyX
	KeyY            = input.KeyY
	KeyZ            = input.KeyZ
	KeyBackquote    = input.KeyBackquote
	KeyBracketLeft  = input.KeyBracketLeft
	KeyBracketRight = input.KeyBracketRight
	KeyBackspace    = input.KeyBackspace
	KeyDelete       = input.KeyDelete
	KeyDown         = input.KeyDown
	KeyEnd          = input.KeyEnd
	KeyEnter        = input.KeyEnter
	KeyEqual        = input.KeyEqual
	KeyEscape       = input.KeyEscape
	KeyHome         = input.KeyHome
	KeyLeft         = input.KeyLeft
	KeyMinus        = input.KeyMinus
	KeyPageDown     = input.KeyPageDown
	KeyPageUp       = input.KeyPageUp
	KeyRight        = input.KeyRight
	KeyTab          = input.KeyTab
	KeyUp           = input.KeyUp
)
