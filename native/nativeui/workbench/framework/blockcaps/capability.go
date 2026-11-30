// Package blockcaps is the vocabulary a block uses to say what can be asked
// of it: whether it drags, selects, copies, expands, hosts a hover card, lets
// Vim stand on it, or shows its source.
//
// It is deliberately UI-free. A capability describes a fact or a policy; it
// never draws, moves, or edits. The editor adapts its leaves to these
// interfaces, and the renderer and input layer still do the work.
package blockcaps

import "time"

// Name is one capability, as a bit. A Capabilities value is a bitmask plus
// the values themselves, so asking "does this block drag?" is one &.
type Name uint16

const (
	CapDraggable Name = 1 << iota
	CapSelectable
	CapExpandable
	CapHoverCard
	CapCaretHost
	CapCopySource
	CapSourceView
	CapClickable
)

// capabilityCount is how many names the bitmask has room for. It is also the
// size of the value array, so a Capabilities copy stays a few words.
const capabilityCount = 8

// String is the word the UI and tests use for a capability.
func (n Name) String() string {
	switch n {
	case CapDraggable:
		return "draggable"
	case CapSelectable:
		return "selectable"
	case CapExpandable:
		return "expandable"
	case CapHoverCard:
		return "hover-card"
	case CapCaretHost:
		return "caret-host"
	case CapCopySource:
		return "copy-source"
	case CapSourceView:
		return "source-view"
	case CapClickable:
		return "clickable"
	}
	return "unknown"
}

// one reports whether n is exactly one bit: a capability cannot be a set.
func (n Name) one() bool { return n != 0 && n&(n-1) == 0 }

// Range is a source range. It is the framework's own type so the package
// does not import the editor or the syntax tree.
type Range struct {
	Start, End int
}

// Len is how many bytes the range covers.
func (r Range) Len() int { return max(r.End-r.Start, 0) }

// Empty reports whether the range covers nothing.
func (r Range) Empty() bool { return r.End <= r.Start }

// Contains reports whether off is inside the range, ends included: a caret at
// either side of a construct still belongs to it.
func (r Range) Contains(off int) bool { return off >= r.Start && off <= r.End }

// Payload is what a drag carries. Kind names the thing moved, not the block
// kind that supplied it, so a target need not know about block kinds.
type Payload struct {
	Kind   string
	Source Range
	Text   string
}

// Flavour is one representation a copy can put on the clipboard. MIME is the
// transfer format's own spelling ("text/markdown", …); the adapter maps it to
// the clipboard layer so the framework does not import it.
type Flavour struct {
	MIME string
	Data []byte
}

// The MIME spellings the editor produces today. They are the same strings the
// clipboard package uses.
const (
	MIMEText     = "text/plain"
	MIMEMarkdown = "text/markdown"
	MIMEHTML     = "text/html"
)

// CardKind is which preview a hover card draws. The renderer switches on this;
// the capability only says that a card exists and when it opens.
type CardKind uint8

const (
	CardNone CardKind = iota
	CardNote
	CardMath
	CardImage
)

// CardTarget is the construct the UI is asking about. One block can host more
// than one kind of card — a paragraph hosts a note link and an inline formula —
// so the question is always "which card, at this construct?".
type CardTarget uint8

const (
	TargetNoteLink CardTarget = iota + 1
	TargetMath
	TargetImage
)

// CardSpec is one card rule: what it draws, what opens it, and the source it
// is anchored to. Dwell is the renderer's delay; zero means the trigger state
// alone decides, which is what a caret trigger wants.
type CardSpec struct {
	Kind    CardKind
	Trigger HoverTrigger
	Dwell   time.Duration
	Target  string
	Source  Range
}

// Capability is the one method every capability has. The typed interfaces
// below carry the behaviour; this carries only the name, so the registry and
// the bitmask have something to key on.
type Capability interface {
	Name() Name
}

// Draggable is a block a move can carry. The payload is data, not a callback:
// the drag layer decides what to do with it.
type Draggable interface {
	Capability
	DragPayload() Payload
}

// Selectable is a block the UI may take as one unit of source.
type Selectable interface {
	Capability
	SelectRange() Range
}

// Expandable is a block with a collapsed and an expanded form. The policy says
// what opens it; the state says whether it is open now. ToggleExpand is the
// block's own control — a click, a key — and reports whether it changed
// anything. ExpandLayout says whether the expanded form's lines are rows that
// keep their width or prose that wraps.
type Expandable interface {
	Capability
	ExpandState() ExpandState
	ExpandPolicy() ExpandPolicy
	ExpandLayout() ExpandLayout
	ToggleExpand() bool
}

// HoverCard is a block that hosts a preview of one of its constructs. A block
// that hosts none simply does not implement it.
type HoverCard interface {
	Capability
	CardFor(target CardTarget, at Range) (CardSpec, bool)
}

// CaretHost is a block that lets Vim stand on lines of its own when it holds
// no text to stand in. Lines is how many stops it offers.
type CaretHost interface {
	Capability
	Lines() int
}

// CopySource is a block that can say what a copy of it puts on the clipboard.
// The flavours are the whole answer: the caller does not know the block kind.
type CopySource interface {
	Capability
	Flavours() []Flavour
}

// SourceView is a block whose Markdown can be shown in place of its drawing.
type SourceView interface {
	Capability
	SourceRange() Range
}

// ClickAction is what a press on the block means, when the block has an
// opinion. ClickDefault is not "nothing happens": it is the caret entering,
// which is what a click does when no one says otherwise.
type ClickAction uint8

const (
	ClickDefault ClickAction = iota // no opinion: the caret enters
	ClickSelect                     // select the block, and reveal it
	ClickOpen                       // navigate, as a link does
	ClickToggle                     // expand or collapse
	ClickCustom                     // the block handles the press itself
)

// String is the word the input layer's tests use.
func (a ClickAction) String() string {
	switch a {
	case ClickSelect:
		return "select"
	case ClickOpen:
		return "open"
	case ClickToggle:
		return "toggle"
	case ClickCustom:
		return "custom"
	}
	return "default"
}

// ClickContext is what the input layer knows when it asks what a press means.
// It is data, not an event: the layer still performs the action.
type ClickContext struct {
	Offset int   // where in the block the press landed, when there is one
	Source Range // the block's own source range
}

// Clickable is a block that has an opinion about a press. A block without it —
// or one returning ClickDefault — falls back to the caret.
type Clickable interface {
	Capability
	Click(ctx ClickContext) ClickAction
}
