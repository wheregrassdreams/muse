package inlineui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/text/input"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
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

	width     float32
	anchorGap float32
	// windowInset is the air the popup keeps to the window's own edge, read
	// from the frame's one owner rather than written here: the correction has
	// a single value and every surface inherits it.
	windowInset float32
	hintH       float32
	dividerGap  float32
	dividerH    float32

	shadowDark  float32
	shadowLight float32
}

var picker = func() pickerMetrics {
	th := provider.Theme{}
	return pickerMetrics{
		panelRadius:     th.CardRadiusValue(),
		padding:         6,
		border:          th.CardBorderWidthValue(),
		rowH:            40,
		rowRadius:       6, // panelRadius - padding; TestPickerGeometryIsTheFamilyNumbers holds it equal
		rowPadX:         8,
		indicatorSize:   SuggestionIndicatorSize,
		indicatorGap:    8,
		indicatorRadius: 6,
		iconSize:        14,
		iconStroke:      2.0, // recorded here; the registry owns the SVG's stroke
		titleSize:       13,
		titleWeight:     500,
		captionSize:     11,
		width:           340,
		anchorGap:       4,
		windowInset:     th.WindowInset(), // the frame's correction + the canvas inset
		hintH:           28,
		dividerGap:      4,
		dividerH:        1,
		shadowDark:      0.40,
		shadowLight:     0.12,
	}
}()

// pickerMetricsFor resolves the picker geometry against a Theme provider.
func pickerMetricsFor(th provider.Theme) pickerMetrics {
	m := picker
	m.panelRadius = th.CardRadiusValue()
	m.rowRadius = max(m.panelRadius-m.padding, 0)
	m.border = th.CardBorderWidthValue()
	m.windowInset = th.WindowInset()
	return m
}

// Suggestion is a detached row presented by the inline-link popup.
type Suggestion struct {
	// Target is the row's stable identity: the vault-relative path the vault
	// resolves, with a note's extension omitted.
	Target string
	// Insert is the text the accepted link writes. The host chooses it in the
	// document's own terms — the vault writes the shortest target that still
	// names the file — so the popup never has to know the vault. An empty
	// Insert writes Target, which keeps a host that supplies only targets
	// working.
	Insert string
	Title  string
	// Thumbnail is the row's picture when the host has one. A nil picture
	// keeps the type glyph in the indicator tile, so a loading or failed
	// thumbnail never shifts the row or empties the slot.
	Thumbnail *ui.Bitmap
}

// pickerRuntime is the state a rendered picker owns across frames: where its
// wheel scrolled it, the scroll-only indicator's window, whether a keyboard
// move should be revealed, and the panel's one entrance value. It is separate
// from the row data so a frame can still be read as a detached snapshot.
type pickerRuntime struct {
	scroll    *ui.ScrollState
	indicator scrollbar.Indicator
	reveal    bool
	// fade is the panel's entrance: 0 at the opening frame, 1 at rest, made
	// once when the panel opens and never by a frame that only draws it.
	fade *ui.Animated
	// window is the window fade belongs to. A value paints only in the
	// window that made it, so a runtime drawn in another window (a test
	// snapshot, a rebuilt window) makes a fresh one.
	window *ui.Context
}

// newPickerRuntime is the per-open state: a ScrollState is a signal pair in
// v1, so its zero value has nowhere to keep an offset.
func newPickerRuntime() *pickerRuntime {
	r := &pickerRuntime{scroll: ui.NewScrollState()}
	r.ensureFade(0)
	return r
}

// ensureFade returns the panel's entrance, making it on first use. It must run
// while a window is current: the value belongs to the window's frame clock.
// The panel is also exercised by package tests with no window, where there is
// no fade and the surface draws at rest. elapsed is how long the panel has
// been open; a build that arrives after the entrance is over (a late frame, a
// test snapshot) shows the panel whole instead of replaying it.
//
// The token is Fast rather than Fade: the picker is an opacity change that has
// always settled at once under Reduce Motion, and Fade's NonMotion would keep
// it running. The 120 ms duration is the same; the easing is the house
// ease-out instead of the old linear ramp.
func (r *pickerRuntime) ensureFade(elapsed time.Duration) *ui.Animated {
	if r == nil {
		return nil
	}
	c := currentContext()
	if c == nil {
		return nil
	}
	if r.fade != nil && r.window == c {
		return r.fade
	}
	r.window = c
	r.fade = ui.NewAnimated(0, motion.Fast)
	if elapsed >= motion.Fast.Duration {
		r.fade.Jump(1)
	} else {
		r.fade.Set(1)
	}
	return r.fade
}

// currentContext is ui.Current with a nil answer outside a window, where the
// picker is also driven by tests.
func currentContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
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
	// pointerClaims is copied from the popup so a frame can decide whether a
	// hovered row may move the selection. It never changes the rows.
	pointerClaims bool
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
	theme      provider.Theme
	// pointerClaims says the pointer may take the selection on the next frame.
	// A key press parks it; the pointer's next move unparks it. See view.go's
	// suggestionRow for the whole rule.
	pointerClaims bool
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
		opened: p.state.opened, runtime: p.state.runtime, pointerClaims: p.state.pointerClaims,
	}
}

func (f Frame) Open() bool              { return f.open }
func (f Frame) Query() string           { return f.query }
func (f Frame) SourceRange() (int, int) { return f.start, f.end }
func (f Frame) Items() []Suggestion     { return append([]Suggestion(nil), f.items...) }
func (f Frame) Selected() int           { return f.selected }

// PointerClaims reports whether a hovered row may move the selection this
// frame. It is false from the keyboard's move until the pointer moves again.
func (f Frame) PointerClaims() bool { return f.pointerClaims }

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
	// ActionPointerMoved reports that the pointer actually moved. It is not
	// navigation by itself: it lets the pointer claim the selection again
	// after a key press parked it.
	ActionPointerMoved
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
	// A replacement is another frame of the same open panel, not a new one:
	// typing while the pointer rests on a row must not let that row steal the
	// keyboard's selection.
	claims := old.pointerClaims
	if !old.open || runtime == nil {
		runtime = newPickerRuntime()
		opened = time.Now()
		claims = true
	}
	*s = popupState{
		open: true, query: query, start: start, end: end,
		items: append([]Suggestion(nil), items...), selected: selected,
		opened: opened, runtime: runtime, pointerClaims: claims,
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
	if !s.open || !s.bounds.Contains(ui.Point{X: x, Y: y}) {
		return 0, false
	}
	frame := Frame{open: s.open, query: s.query, items: s.items, bounds: s.bounds}
	rows := frame.RowCount()
	if rows == 0 {
		return 0, false
	}
	m := pickerMetricsFor(s.theme)
	top := s.bounds.Y + m.border + m.padding
	height := listHeightM(m, s.bounds.H, rows)
	if height <= 0 || y < top || y >= top+height {
		return 0, false
	}
	// The rows move under a fixed viewport: a press resolves against the
	// content it actually shows, not against the top of the list's content.
	scrollY := float32(0)
	if s.runtime != nil && s.runtime.scroll != nil {
		scrollY = s.runtime.scroll.Y()
	}
	i := int((y - top + scrollY) / m.rowH)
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
		// The keyboard owns the selection until the pointer moves again: a
		// stationary pointer is where it was before this key, not a request.
		s.pointerClaims = false
		return Action{Kind: ActionSelectionChanged, Index: s.selected}, true
	case input.KeyDown:
		s.selected = (s.selected + 1) % len(s.items)
		s.pointerClaims = false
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

// SetTheme stores the host theme used by pointer hit testing.
func (p *Popup) SetTheme(th provider.Theme) {
	if p != nil {
		p.state.theme = th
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
	case ActionPointerMoved:
		p.state.pointerClaims = true
	}
}

// fixedHeightWithHint is what the panel spends before its rows: the hairline
// inset on both sides, the padding, the divider block and the key hint.
func fixedHeightWithHint() float32 { return fixedHeightWithHintM(picker) }

func fixedHeightWithHintM(m pickerMetrics) float32 {
	// The panel's hairline sits inside its box, so counting it here keeps a
	// list that exactly fills the panel from scrolling by the border's width.
	return 2*m.border + 2*m.padding + dividerBlockM(m) + m.hintH
}

// fixedHeightBare is the same panel without its footer: the padding and the
// hairline. It is the minimum a panel can spend and still draw a row.
func fixedHeightBare() float32 { return fixedHeightBareM(picker) }

func fixedHeightBareM(m pickerMetrics) float32 { return 2*m.border + 2*m.padding }

// minPanelHeight is the smallest panel that is still a picker: padding, the
// hairline and one full row. The footer is optional at that size.
func minPanelHeight() float32 { return minPanelHeightM(picker) }

func minPanelHeightM(m pickerMetrics) float32 { return fixedHeightBareM(m) + m.rowH }

func dividerBlock() float32 { return dividerBlockM(picker) }

func dividerBlockM(m pickerMetrics) float32 { return 2*m.dividerGap + m.dividerH }

// hintVisible reports whether the panel draws its key hint. The footer belongs
// to a panel at its natural height; a capped panel spends its DIPs on rows
// instead, so the footer is dropped rather than the anchor being covered. It
// comes back as soon as the whole list fits.
func hintVisible(panelH float32, rows int) bool { return hintVisibleM(picker, panelH, rows) }

func hintVisibleM(m pickerMetrics, panelH float32, rows int) bool {
	return panelH >= fixedHeightWithHintM(m)+float32(rows)*m.rowH
}

// listHeight is the room the rows have inside a panel of the given height:
// the padding and the hairline are fixed; the footer and its divider are
// counted only when the panel is tall enough to keep them.
func listHeight(panelH float32, rows int) float32 { return listHeightM(picker, panelH, rows) }

func listHeightM(m pickerMetrics, panelH float32, rows int) float32 {
	if hintVisibleM(m, panelH, rows) {
		return panelH - fixedHeightWithHintM(m)
	}
	return max(panelH-fixedHeightBareM(m), 0)
}

// snappedHeight rounds a capped panel height down to a whole number of rows.
// The cap is free space, not a row multiple, so taking it literally slices the
// last visible row with the panel's own edge — the family rule for a scrolled
// list is whole rows (or a deliberate fade), never half a row
// (docs/picker-family.md, "首行/末行的端点").
//
//	rows   = floor((space − fixed) / rowH)      fixed = 2·border + 2·padding
//	height = fixed + rows·rowH                  rows ≥ 1, rows ≤ the list's own
//
// The remainder (space − height) is left to the page: growing the panel to
// fill it would only move the half row to the far edge. A space that cannot
// hold one whole row returns 0; Bounds then keeps its documented degenerate
// behaviour rather than inventing a shape that fits nothing.
func snappedHeight(space float32, rows int) float32 { return snappedHeightM(picker, space, rows) }

func snappedHeightM(m pickerMetrics, space float32, rows int) float32 {
	fixed := fixedHeightBareM(m)
	whole := int((space - fixed) / m.rowH)
	if whole < 1 {
		return 0
	}
	if whole > rows {
		whole = rows
	}
	return fixed + float32(whole)*m.rowH
}

// Anchor is what a floating surface needs from the text it belongs to.
//
// Token is the run that opened the surface — here "[[query" — and the panel
// aligns its leading edge to the token's leading edge (§24l). Line is the line
// box the token sits on: the panel is placed outside the line, not merely
// outside the token, so the line being typed stays visible even when a caret
// box is shorter than its line.
//
// A zero Line means the token is the whole anchor, which is all a caret-only
// caller has.
type Anchor struct {
	Token ui.Rect
	Line  ui.Rect
}

// Bounds computes a popup rectangle from detached viewport/anchor geometry.
//
// Horizontal (§24l): the panel's leading edge is the token's leading edge, not
// the token's centre. That is where the reader's eye already is. A panel that
// would cross the window's right edge is clamped there; it never jumps to the
// other side, so the edge keeps tracking the caret.
//
// Vertical (§24i, §24l): the panel sits outside the anchor's line box, 4 DIP
// from it, below by preference and above when below cannot hold it. The list
// shrinks before the line is ever covered: the height is capped to the space
// on the chosen side and the rows scroll inside the capped panel. The cap is
// then snapped down to a whole number of rows (see snappedHeight), so the far
// edge lands on a row boundary instead of slicing the last visible row. A cap
// also drops the key-hint footer — see hintVisible.
//
// Only when neither side can hold a minimum panel (padding + hairline + one
// row) does the panel leave the window on its far edge; the line stays fully
// visible and the window clips the overflow. When the line itself is taller
// than the window there is no space to protect, and the panel clamps.
func Bounds(viewport ui.Rect, anchor Anchor, scrollY float32, rowCount int) ui.Rect {
	return boundsWith(viewport, anchor, scrollY, rowCount, picker)
}

// BoundsWith computes popup bounds using the host's Theme provider.
func BoundsWith(viewport ui.Rect, anchor Anchor, scrollY float32, rowCount int, th provider.Theme) ui.Rect {
	return boundsWith(viewport, anchor, scrollY, rowCount, pickerMetricsFor(th))
}

func boundsWith(viewport ui.Rect, anchor Anchor, scrollY float32, rowCount int, m pickerMetrics) ui.Rect {
	if rowCount <= 0 || viewport.W <= 0 || viewport.H <= 0 {
		return ui.Rect{}
	}
	token, line := anchor.Token, anchor.Line
	if line.W <= 0 || line.H <= 0 {
		line = token
	}
	width := min(m.width, viewport.W-2*m.windowInset)
	if width <= 0 {
		return ui.Rect{}
	}

	innerLeft := viewport.X + m.windowInset
	innerRight := viewport.X + viewport.W - m.windowInset
	x := min(max(viewport.X+token.X, innerLeft), innerRight-width)

	innerTop := viewport.Y + m.windowInset
	innerBottom := viewport.Y + viewport.H - m.windowInset
	if innerBottom <= innerTop {
		return ui.Rect{}
	}
	lineTop := viewport.Y + min(token.Y, line.Y) - scrollY
	lineBottom := viewport.Y + max(token.Y+token.H, line.Y+line.H) - scrollY
	below := lineBottom + m.anchorGap
	above := lineTop - m.anchorGap

	contentH := float32(rowCount) * m.rowH
	full := fixedHeightWithHintM(m) + contentH
	// A panel that cannot keep its footer needs only the rows: the note is
	// dropped, so the height falls back to padding + list rather than leaving
	// blank space where the footer was.
	bare := fixedHeightBareM(m) + contentH
	height := min(full, innerBottom-innerTop)
	belowSpace := innerBottom - below
	aboveSpace := above - innerTop
	// Below is the preferred side. When the full panel does not fit below it
	// flips only if above holds more; a flip that buys nothing is a jump the
	// reader did not ask for.
	useBelow := belowSpace >= full || belowSpace >= aboveSpace
	room := aboveSpace
	if useBelow {
		room = belowSpace
	}
	height = min(height, room)
	if height < full {
		// The cap is this side's free space, which is not a row multiple.
		// Land the far edge on a row boundary so the last visible row stays
		// whole. The near edge does not move (below: the panel's top; above:
		// its bottom), so snapping pulls the far edge inward — the row at the
		// trigger side is whole in both directions. The footer is not kept:
		// snappedHeight measures from the bare panel, so every DIP of the cap
		// goes to a row (hintVisible stays false). A cap that cannot hold one
		// whole row keeps the old partial cap and falls into the degenerate
		// branch below.
		if snapped := snappedHeightM(m, min(room, innerBottom-innerTop), rowCount); snapped > 0 {
			height = snapped
		} else {
			height = min(height, bare)
		}
	}
	y := below
	if !useBelow {
		y = above - height
	}
	if height < minPanelHeightM(m) {
		// Neither side can hold even one row clear of the line. Keep the near
		// edge outside the line and let the window clip the far one: covering
		// the line being typed is the one outcome §24l forbids. (A line taller
		// than the window leaves nothing to protect; the panel then clamps.)
		height = max(height, min(full, minPanelHeightM(m)))
		y = below
		if !useBelow {
			y = above - height
		}
		if room <= 0 {
			// The line already fills the window's height, so there is no clear
			// band left to protect; keep the panel on-screen rather than off
			// it. This is the one case where the guarantee is vacuous.
			y = min(max(y, innerTop), max(innerBottom-height, innerTop))
		}
	}
	return ui.Rect{X: x, Y: y, W: width, H: height}
}
