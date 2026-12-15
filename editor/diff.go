package editor

import (
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
)

// DiffLayout is how a diff shows its two texts.
type DiffLayout uint8

const (
	// DiffSplit shows the old text on the left and the new on the right,
	// their lines aligned. It is the zero value.
	DiffSplit DiffLayout = iota
	// DiffUnified shows the new text with the old text's deleted lines
	// above where they were.
	DiffUnified
)

func (l DiffLayout) mygo() uieditor.DiffLayout {
	if l == DiffUnified {
		return uieditor.DiffUnified
	}
	return uieditor.DiffSplit
}

// DiffInline is how a diff highlights what changed within changed lines.
type DiffInline uint8

const (
	// DiffInlineWordAlt highlights words, joining those one character
	// apart. It is the zero value.
	DiffInlineWordAlt DiffInline = iota
	// DiffInlineWord highlights each changed word.
	DiffInlineWord
	// DiffInlineWordLine highlights from the first changed word to the
	// last.
	DiffInlineWordLine
	// DiffInlineChar highlights changed characters.
	DiffInlineChar
	// DiffInlineNone highlights nothing within lines.
	DiffInlineNone
)

func (i DiffInline) mygo() uieditor.DiffInline {
	switch i {
	case DiffInlineWord:
		return uieditor.DiffInlineWord
	case DiffInlineWordLine:
		return uieditor.DiffInlineWordLine
	case DiffInlineChar:
		return uieditor.DiffInlineChar
	case DiffInlineNone:
		return uieditor.DiffInlineNone
	default:
		return uieditor.DiffInlineWordAlt
	}
}

// DiffIndicators is how a diff marks changed lines.
type DiffIndicators uint8

const (
	// DiffIndicatorsBars draws a bar at the gutter's edge, striped for
	// deletions. It is the zero value.
	DiffIndicatorsBars DiffIndicators = iota
	// DiffIndicatorsClassic shows + and - before the lines.
	DiffIndicatorsClassic
	// DiffIndicatorsNone marks lines by their background alone.
	DiffIndicatorsNone
)

func (i DiffIndicators) mygo() uieditor.DiffIndicators {
	switch i {
	case DiffIndicatorsClassic:
		return uieditor.DiffClassic
	case DiffIndicatorsNone:
		return uieditor.DiffNoIndicators
	default:
		return uieditor.DiffBars
	}
}

// DiffOptions configures a Diff. The zero value uses MyGo's defaults:
// side-by-side layout, word-level inline highlights, gutter bars, three
// context lines, and the window's code theme and default monospaced font.
type DiffOptions struct {
	// Layout chooses side-by-side or unified presentation.
	Layout DiffLayout
	// Editable lets the new text be edited where it shows; the diff
	// updates as it is typed.
	Editable bool
	// Inline chooses how changed words or characters are highlighted.
	Inline DiffInline
	// Indicators chooses how changed lines are marked.
	Indicators DiffIndicators
	// ContextLines is how many unchanged lines show around changes: 0
	// keeps MyGo's default of three and a negative value shows none.
	ContextLines int
	// ExpansionLines is how many collapsed unchanged lines a separator
	// expands at a click (100 when 0); ExpandUnchanged shows all of them.
	ExpansionLines  int
	ExpandUnchanged bool
	// Connectors widens the divider of a split view into a column joining
	// each change on the old side to its place on the new one.
	Connectors bool
	// NoBackground leaves changed lines without their tint, and
	// NoLineNumbers hides the gutter's numbers.
	NoBackground  bool
	NoLineNumbers bool
	// Wrap wraps long lines rather than scrolling them sideways.
	Wrap bool
	// SplitPercent is the percentage of a split view's width the old side
	// takes (50 when 0); dragging the divider updates it.
	SplitPercent float32
	// Theme and Font override MyGo's code theme and font when set; nil and
	// the zero Font keep MyGo's defaults.
	Theme *uieditor.Theme
	Font  uieditor.Font
}

// Diff is a retained comparison of two texts, backed by MyGo's DiffView.
// Its state lives across frames: View may be called on every render and
// edits made in an Editable new side, the expanded unchanged lines and the
// scroll position stay with the Diff until SetTexts or Close.
type Diff struct {
	state  *uieditor.DiffState
	closed bool
}

// NewDiff returns a diff comparing old and new configured by opts. The
// zero DiffOptions value is valid. Call Close when the diff is discarded.
func NewDiff(old, new string, opts DiffOptions) *Diff {
	return &Diff{
		state: &uieditor.DiffState{
			Old:             uieditor.NewBuffer(old),
			New:             uieditor.NewBuffer(new),
			Layout:          opts.Layout.mygo(),
			Editable:        opts.Editable,
			Inline:          opts.Inline.mygo(),
			Indicators:      opts.Indicators.mygo(),
			ContextLines:    opts.ContextLines,
			ExpansionLines:  opts.ExpansionLines,
			ExpandUnchanged: opts.ExpandUnchanged,
			Connectors:      opts.Connectors,
			NoBackground:    opts.NoBackground,
			NoLineNumbers:   opts.NoLineNumbers,
			Wrap:            opts.Wrap,
			SplitPercent:    opts.SplitPercent,
			Theme:           opts.Theme,
			Font:            opts.Font,
		},
	}
}

// View returns the diff as a MyGo element. A nil or closed Diff returns the
// zero element.
func (d *Diff) View() ui.Element {
	if d == nil || d.closed || d.state == nil {
		return ui.Element{}
	}
	return uieditor.DiffView(d.state)
}

// SetTexts replaces both compared texts, discarding the previous edit and
// undo state, as opening another proposal or revision does. A nil or closed
// Diff does nothing.
func (d *Diff) SetTexts(old, new string) {
	if d == nil || d.closed || d.state == nil {
		return
	}
	d.state.Old = uieditor.NewBuffer(old)
	d.state.New = uieditor.NewBuffer(new)
	d.state.Refresh()
}

// Texts returns the current old and new texts, including any edits made in
// an Editable new side. A nil or closed Diff returns two empty strings.
func (d *Diff) Texts() (old, new string) {
	if d == nil || d.closed || d.state == nil {
		return "", ""
	}
	if d.state.Old != nil {
		old = d.state.Old.String()
	}
	if d.state.New != nil {
		new = d.state.New.String()
	}
	return old, new
}

// Close releases the diff's references to its state and texts. It is safe
// to call more than once and safe on a nil Diff.
func (d *Diff) Close() {
	if d == nil || d.closed {
		return
	}
	d.closed = true
	d.state = nil
}
