package blockcaps

// ExpandState is whether a block with an expanded form is showing it.
type ExpandState uint8

const (
	ExpandCollapsed ExpandState = iota
	ExpandExpanded
)

// ExpandLayout is how an expanded block lays out its lines. A table's source
// is one row per line and a picture's Markdown is one line: wrapping either
// turns rows into prose, so it keeps the lines and scrolls. A code fence's
// source wraps today, and saying so here is what keeps the two behaviours
// from being confused for one.
type ExpandLayout uint8

const (
	ExpandWrap ExpandLayout = iota
	ExpandKeepLines
)

// String is the word the tests use.
func (l ExpandLayout) String() string {
	if l == ExpandKeepLines {
		return "keep-lines"
	}
	return "wrap"
}

// ExpandPolicy is what opens a block's expanded form. It is one enum for every
// surface: "expand on click" and "expand when the Vim caret enters" differ in
// this value, not in a boolean on the block.
type ExpandPolicy uint8

const (
	// ExpandNever has no ambient trigger. Something inside the block opens it
	// explicitly (a control calling ToggleExpand, a key), which is a click's
	// shape: the table's source view is this case.
	ExpandNever ExpandPolicy = iota
	// ExpandAlways is open regardless of the frame. ToggleExpand is a no-op.
	ExpandAlways
	// ExpandOnCaretEnter is open while the caret is inside the block: the
	// picture's own Markdown line, entered by Vim or by its source action.
	ExpandOnCaretEnter
	// ExpandOnHover is open while the pointer is on the block.
	ExpandOnHover
	// ExpandOnSelection is open while any selection touches the block.
	ExpandOnSelection
	// ExpandOnModifier is open while the trigger modifier is held.
	ExpandOnModifier
)

// String is the word the settings and tests use.
func (p ExpandPolicy) String() string {
	switch p {
	case ExpandAlways:
		return "always"
	case ExpandOnCaretEnter:
		return "caret-enter"
	case ExpandOnHover:
		return "hover"
	case ExpandOnSelection:
		return "selection"
	case ExpandOnModifier:
		return "modifier"
	}
	return "never"
}

// Triggers is one frame's ambient state, as the surface reports it. The editor
// fills it from live state; the policy is the only thing that reads it.
type Triggers struct {
	CaretInside bool
	Hover       bool
	Selection   bool
	Modifier    bool
	Focus       bool
}

// Expanded resolves a policy against one frame. open is the block's explicit
// toggle state; only ExpandNever reads it, because the other policies own the
// block's state rather than being toggled.
func (p ExpandPolicy) Expanded(open bool, t Triggers) bool {
	switch p {
	case ExpandAlways:
		return true
	case ExpandOnCaretEnter:
		return t.CaretInside
	case ExpandOnHover:
		return t.Hover
	case ExpandOnSelection:
		return t.Selection
	case ExpandOnModifier:
		return t.Modifier
	}
	return open
}

// HoverTrigger is what makes a card appear. A note preview waits for the
// pointer; a formula's result appears when the caret is inside it. Same card
// mechanism, different trigger.
type HoverTrigger uint8

const (
	// TriggerHover is the pointer resting on the anchor.
	TriggerHover HoverTrigger = iota
	// TriggerCaretInside is the caret entering the anchor's source range.
	TriggerCaretInside
	// TriggerFocus is the anchor's block taking focus.
	TriggerFocus
	// TriggerModifier is the pointer on the anchor with the modifier held.
	TriggerModifier
)

// String is the word the UI and tests use.
func (t HoverTrigger) String() string {
	switch t {
	case TriggerCaretInside:
		return "caret-inside"
	case TriggerFocus:
		return "focus"
	case TriggerModifier:
		return "modifier"
	}
	return "hover"
}

// Holds reports whether the frame's state opens a card with this trigger. The
// renderer still owns dwell, dismissal, and what the card draws.
func (t HoverTrigger) Holds(triggers Triggers) bool {
	switch t {
	case TriggerCaretInside:
		return triggers.CaretInside
	case TriggerFocus:
		return triggers.Focus
	case TriggerModifier:
		return triggers.Hover && triggers.Modifier
	}
	return triggers.Hover
}
