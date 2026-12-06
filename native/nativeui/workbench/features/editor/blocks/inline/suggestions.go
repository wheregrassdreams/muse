package inlineui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/text/input"
	"muse/theme"
	"muse/ui/scrollbar"
)

const SuggestionLimit = 8

// SuggestionIndicatorSize is the edge of the picker's leading tile, in DIP.
// The host asks the thumbnail store for a picture at this edge, so the tile
// does not upscale a smaller slot's bitmap.
const SuggestionIndicatorSize float32 = 24

// pickerMetrics is the small member of the picker family, in DIP. The large
// member (the workspace search pane) is measured in surface.go; the two share
// the card, row and selection language and differ in the numbers below.
//
// radii are concentric by construction: the row is the panel's radius minus
// its padding, so docs/picker-family.md's 12 / 6 / 6 holds in code rather than
// in three literals that can drift.
type pickerMetrics struct {
	panelRadius float32
	padding     float32
	border      float32

	rowH            float32
	rowRadius       float32
	rowPadX         float32
	indicatorSize   float32
	iconSize        float32
	iconStroke      float32
	indicatorGap    float32
	indicatorRadius float32

	titleSize   float32
	titleWeight int
	captionSize float32

	width       float32
	anchorGap   float32
	windowInset float32
	hintH       float32
	dividerGap  float32
	dividerH    float32

	shadowDark  float32
	shadowLight float32
}

var picker = pickerMetrics{
	panelRadius: theme.CardRadius,
	padding:     6,
	border:      theme.CardBorderWidth,

	rowH:            40,
	rowRadius:       6, // theme.CardRadius - padding; TestPickerGeometryIsTheFamilyNumbers holds it equal
	rowPadX:         8,
	indicatorSize:   SuggestionIndicatorSize,
	indicatorGap:    8,
	indicatorRadius: 6,
	iconSize:        14,
	iconStroke:      2.0, // recorded here; the registry owns the SVG's stroke

	titleSize:   13,
	titleWeight: 500,
	captionSize: 11,

	width:       340,
	anchorGap:   4,
	windowInset: theme.WindowEdgeInset + 4, // WindowEdgeInset 2 + the canvas inset 4
	hintH:       28,
	dividerGap:  4,
	dividerH:    1,

	shadowDark:  0.40,
	shadowLight: 0.12,
}

// pickerFadeIn is the surface's only motion: a plain fade, no scale. It
// appears beside the caret, where a grow would read as a bounce. Reduce Motion
// settles it at once.
const pickerFadeIn = 120 * time.Millisecond

// Suggestion is a detached row presented by the inline-link popup.
type Suggestion struct {
	Target string
	Title  string
	// Thumbnail is the row's picture when the host has one. A nil picture
	// keeps the type glyph in the indicator tile, so a loading or failed
	// thumbnail never shifts the row or empties the slot.
	Thumbnail *ui.Bitmap
}

// pickerRuntime is the state a rendered picker owns across frames: where its
// wheel scrolled it, the scroll-only indicator's window, and whether a
// keyboard move should be revealed. It is separate from the row data so a
// frame can still be read as a detached snapshot.
type pickerRuntime struct {
	scroll    ui.ScrollState
	indicator scrollbar.Indicator
	reveal    bool
}

// Frame is a detached read-only view of the popup, with no editor, parser,
// vault, or source-buffer references.
type Frame struct {
	open       bool
	query      string
	start      int
	end        int
	items      []Suggestion
	selected   int
	bounds     ui.Rect
	dismissed  bool
	dismissKey string
	opened     time.Time
	runtime    *pickerRuntime
}

type popupState struct {
	open       bool
	query      string
	start      int
	end        int
	items      []Suggestion
	selected   int
	bounds     ui.Rect
	dismissed  bool
	dismissKey string
	opened     time.Time
	runtime    *pickerRuntime
}

// Popup owns suggestion state and emits typed actions. Callers can only read a
// detached Frame, so popup transitions stay inside the inline component.
type Popup struct{ state popupState }

// Frame returns an immutable-by-convention snapshot that does not share the
// popup's item slice with the caller.
func (p *Popup) Frame() Frame {
	if p == nil {
		return Frame{}
	}
	return Frame{
		open: p.state.open, query: p.state.query, start: p.state.start, end: p.state.end,
		items: append([]Suggestion(nil), p.state.items...), selected: p.state.selected,
		bounds: p.state.bounds, dismissed: p.state.dismissed, dismissKey: p.state.dismissKey,
		opened: p.state.opened, runtime: p.state.runtime,
	}
}

func (f Frame) Open() bool              { return f.open }
func (f Frame) Query() string           { return f.query }
func (f Frame) SourceRange() (int, int) { return f.start, f.end }
func (f Frame) Items() []Suggestion     { return append([]Suggestion(nil), f.items...) }
func (f Frame) Selected() int           { return f.selected }

// Bounds is the window rectangle the host placed the panel in this frame.
func (f Frame) Bounds() ui.Rect { return f.bounds }

// CreateTarget is the note the empty panel offers to create, or "" when there
// is a candidate or the query is only whitespace. It is the query itself: the
// action row says exactly what pressing it will make.
func (f Frame) CreateTarget() string {
	if !f.open || len(f.items) > 0 {
		return ""
	}
	return strings.TrimSpace(f.query)
}

// RowCount is the number of rows the panel draws: the candidates, or the one
// create action when the query matched nothing. It is what Bounds measures,
// so the panel does not reserve or drop a row the surface will not draw.
func (f Frame) RowCount() int {
	if !f.open {
		return 0
	}
	if len(f.items) > 0 {
		return len(f.items)
	}
	if f.CreateTarget() != "" {
		return 1
	}
	return 0
}

// DismissedFor reports whether the same source anchor and query remain
// dismissed, allowing the host to skip another vault lookup.
func (p *Popup) DismissedFor(query string, start int) bool {
	return p != nil && p.state.dismissed && p.state.dismissKey == query && p.state.start == start
}

// RefreshDismissedAnchor updates the caret end while preserving dismissal.
func (p *Popup) RefreshDismissedAnchor(query string, start, end int) {
	if p == nil || !p.DismissedFor(query, start) {
		return
	}
	p.state.query, p.state.start, p.state.end = query, start, end
}

type ActionKind uint8

const (
	ActionNone ActionKind = iota
	ActionSelectionChanged
	ActionAccept
	// ActionCreate accepts the empty panel's create row: the host makes the
	// note the query names, then inserts the link.
	ActionCreate
	ActionDismiss
)

// Action is a typed request for the editor host. The UI package never edits
// source or calls back into an Editor instance.
type Action struct {
	Kind  ActionKind
	Index int
}

// Replace updates the detached popup rows while preserving a valid selection.
//
// An empty result with a non-empty query is not a close: it is the create
// state, one row that names the note the query would make. Only an empty
// query closes, because there is nothing to create.
func (p *Popup) Replace(query string, start, end int, items []Suggestion) {
	if p == nil {
		return
	}
	s := &p.state
	old := *s
	if old.dismissed && old.dismissKey == query && old.start == start {
		p.Close()
		s.query, s.start, s.end = query, start, end
		s.dismissed, s.dismissKey = old.dismissed, old.dismissKey
		return
	}
	if len(items) == 0 && strings.TrimSpace(query) == "" {
		p.Close()
		return
	}
	selected := 0
	if old.query == query && old.start == start && len(items) > 0 && old.selected >= 0 && old.selected < len(items) {
		selected = old.selected
	}
	runtime := old.runtime
	opened := old.opened
	if !old.open || runtime == nil {
		runtime = &pickerRuntime{}
		opened = time.Now()
	}
	*s = popupState{
		open: true, query: query, start: start, end: end,
		items: append([]Suggestion(nil), items...), selected: selected,
		opened: opened, runtime: runtime,
	}
	if old.dismissed && old.dismissKey == query {
		s.dismissed, s.dismissKey = true, query
	}
}

// Close hides the popup without discarding the current dismissal key.
func (p *Popup) Close() {
	if p == nil {
		return
	}
	s := &p.state
	s.open = false
	s.items = nil
	s.bounds = ui.Rect{}
	s.runtime = nil
	s.opened = time.Time{}
}

// Reset clears the popup and dismissal state for a new document/session.
func (p *Popup) Reset() {
	if p != nil {
		p.state = popupState{}
	}
}

// Dismiss hides the current query until the query or source location changes.
func (p *Popup) Dismiss() {
	if p == nil {
		return
	}
	s := &p.state
	s.dismissed = true
	s.dismissKey = s.query
	p.Close()
}

// HitTest maps a pointer into a suggestion row. The create row occupies the
// same first slot, so a press on it is reported as index 0; the host reads
// Frame.CreateTarget to know that index is an action, not a candidate.
func (p *Popup) HitTest(x, y float32) (int, bool) {
	if p == nil {
		return 0, false
	}
	s := p.state
	if !s.open || !s.bounds.Contains(x, y) {
		return 0, false
	}
	frame := Frame{open: s.open, query: s.query, items: s.items, bounds: s.bounds}
	rows := frame.RowCount()
	if rows == 0 {
		return 0, false
	}
	top := s.bounds.Y + picker.border + picker.padding
	height := listHeight(s.bounds.H)
	if height <= 0 || y < top || y >= top+height {
		return 0, false
	}
	// The rows move under a fixed viewport: a press resolves against the
	// content it actually shows, not against the top of the list's content.
	scrollY := float32(0)
	if s.runtime != nil {
		scrollY = s.runtime.scroll.Y
	}
	i := int((y - top + scrollY) / picker.rowH)
	if i < 0 || i >= rows {
		return 0, false
	}
	return i, true
}

// HandleKey applies popup-local navigation and returns actions for the host.
func (p *Popup) HandleKey(event input.KeyEvent) (Action, bool) {
	if p == nil {
		return Action{}, false
	}
	s := &p.state
	if !s.open || (len(s.items) == 0 && strings.TrimSpace(s.query) == "") {
		return Action{}, false
	}
	key := event.Key
	if event.Modifiers&input.ModCtrl != 0 {
		switch key {
		case input.KeyN:
			key = input.KeyDown
		case input.KeyP:
			key = input.KeyUp
		}
	}
	if len(s.items) == 0 {
		// The create row has nowhere to move; the arrows are still the
		// panel's while it is open, so the caret does not leave it.
		switch key {
		case input.KeyEnter, input.KeyTab:
			return Action{Kind: ActionCreate}, true
		case input.KeyEscape:
			p.Dismiss()
			return Action{Kind: ActionDismiss}, true
		case input.KeyUp, input.KeyDown:
			return Action{}, true
		default:
			return Action{}, false
		}
	}
	switch key {
	case input.KeyUp:
		s.selected = (s.selected + len(s.items) - 1) % len(s.items)
		return Action{Kind: ActionSelectionChanged, Index: s.selected}, true
	case input.KeyDown:
		s.selected = (s.selected + 1) % len(s.items)
		return Action{Kind: ActionSelectionChanged, Index: s.selected}, true
	case input.KeyEnter, input.KeyTab:
		return Action{Kind: ActionAccept, Index: s.selected}, true
	case input.KeyEscape:
		p.Dismiss()
		return Action{Kind: ActionDismiss}, true
	default:
		return Action{}, false
	}
}

// SetBounds updates only the child-owned popup placement.
func (p *Popup) SetBounds(bounds ui.Rect) {
	if p != nil {
		p.state.bounds = bounds
	}
}

// ApplyAction applies popup-local presentation actions emitted by Render.
// Accept, create and dismiss remain host requests and do not mutate source
// here.
func (p *Popup) ApplyAction(action Action) {
	if p == nil {
		return
	}
	switch action.Kind {
	case ActionSelectionChanged:
		if action.Index < 0 || action.Index >= len(p.state.items) {
			return
		}
		p.state.selected = action.Index
		if p.state.runtime != nil {
			p.state.runtime.reveal = true
		}
	}
}

// listHeight is the room the rows have inside a panel of the given height:
// the panel's padding, the hint footer and the hairline between them are
// fixed, and the list takes the rest, up to its content.
func listHeight(panelH float32) float32 {
	// The panel's hairline sits inside its box, so a 289 DIP panel gives
	// 2 less of content than its height alone says. Counting it here keeps a
	// list that exactly fills the panel from scrolling by the border's width.
	return panelH - 2*picker.border - 2*picker.padding - picker.hintH - dividerBlock()
}

func dividerBlock() float32 { return 2*picker.dividerGap + picker.dividerH }

// Bounds computes a popup rectangle from detached viewport/anchor geometry.
//
// The anchor is the token being completed, not the line: the panel sits
// outside the anchor's rectangle, 4 DIP below it, and flips above when the
// window has no room below. That is §24i: a popover never covers what opened
// it, because the anchor is the reader's place. The panel is centred on the
// anchor horizontally, then clamped into the window; horizontal centring is
// safe because the vertical gap is what keeps the rectangles apart.
//
// Edge framing yields to the anchor: a panel that would cross a window edge is
// clamped to that edge rather than centred on the axis, because centring moves
// it away from the token it describes. Only when neither side has room does
// the panel clamp into the window and overlap, and then it moves as far as it
// can while leaving at least half the anchor visible.
func Bounds(viewport, anchor ui.Rect, scrollY float32, rowCount int) ui.Rect {
	if rowCount <= 0 || viewport.W <= 0 || viewport.H <= 0 {
		return ui.Rect{}
	}
	width := min(picker.width, viewport.W-2*picker.windowInset)
	if width <= 0 {
		return ui.Rect{}
	}
	fixed := 2*picker.border + 2*picker.padding + dividerBlock() + picker.hintH
	contentH := float32(rowCount) * picker.rowH
	maxH := viewport.H - 2*picker.windowInset
	if maxH <= fixed {
		maxH = fixed + picker.rowH
	}
	height := fixed + min(contentH, maxH-fixed)
	if height > maxH {
		height = maxH
	}

	left := viewport.X + picker.windowInset
	right := viewport.X + viewport.W - picker.windowInset
	x := viewport.X + anchor.X + anchor.W/2 - width/2
	if width >= viewport.W-2*picker.windowInset {
		x = left
	} else {
		x = min(max(x, left), right-width)
	}

	top := viewport.Y + picker.windowInset
	bottom := viewport.Y + viewport.H - picker.windowInset
	anchorTop := viewport.Y + anchor.Y - scrollY
	anchorBottom := anchorTop + anchor.H
	below := anchorBottom + picker.anchorGap
	above := anchorTop - picker.anchorGap - height
	var y float32
	switch {
	case below+height <= bottom:
		y = below
	case above >= top:
		y = above
	default:
		// No side has room. Clamp to the window on the side away from the
		// anchor first, then keep at least half of the anchor visible.
		if anchorTop+anchor.H/2 > viewport.Y+viewport.H/2 {
			y = top
		} else {
			y = bottom - height
		}
		y = keepAnchorHalf(y, height, anchorTop, anchorBottom, top, bottom)
	}
	return ui.Rect{X: x, Y: y, W: width, H: height}
}

// keepAnchorHalf slides a clamped panel until the anchor keeps at least half
// its height uncovered, within the window. It is the fallback of §24i rule 3:
// overlap is allowed only when neither side fits, and the reader must still
// see where they are.
func keepAnchorHalf(y, height, anchorTop, anchorBottom, top, bottom float32) float32 {
	if y+height <= anchorTop || y >= anchorBottom {
		return y
	}
	half := (anchorBottom - anchorTop) / 2
	if y <= anchorTop {
		y = anchorTop + half - height
	} else {
		y = anchorTop + half
	}
	if bottom-height < top {
		return top
	}
	return min(max(y, top), bottom-height)
}
