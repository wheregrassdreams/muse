package vaulthome

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
)

// GridState keeps the collection grid between frames: the layout it last
// computed and where each card last showed, so a scroll recomputes nothing and
// a reflow slides the cards to their new places instead of jumping there.
type GridState struct {
	// handle is the grid's own box, kept with Element.Ref: in 1.0 an element
	// lasts as long as it is mounted, so this is the box itself rather than a
	// frame-local handle.
	handle ui.Element
	width  float32
	// cardW is the width the last frame gave a card: the column width, or zero
	// while the grid had no width to lay out at. It is a diagnostic for the
	// host and its tests, which must not infer a card's size from the window.
	cardW float32
	// motion is where each card that has shown already shows, as an offset
	// from the slot the layout gives it. The layout owns the slot; the animated
	// offset slides the card between slots, including across columns, which a
	// position transition cannot do.
	motion map[string]*gridCardMotion
	// pendingMotions are cards with no offset yet. They are made in a timer
	// callback, not in the view: an animated value made while the grid's
	// Dynamic builds belongs to that build and is disposed with the next one,
	// which would freeze a card mid-slide.
	pendingMotions  map[string]gridPoint
	motionScheduled bool
	// pending is the width the page measured last, while the grid still
	// lays out at width: a resize only moves the columns once it settles.
	pending      float32
	pendingSince time.Time
	// scrollAt is where the page's scroll stood when it was last seen, when,
	// and whether any movement started the quiet tail: while the tail runs,
	// the cards give up their hover lift (see Scrolling).
	scrollY    float32
	scrollSeen bool
	scrollAt   time.Time
	scrolling  bool
	// layout is the masonry of the collection, kept across frames and keyed
	// by the view's revision and the settled width.
	layout gridLayoutState
	// tick asks the grid's binding to build again for a frame the layout
	// still owes: a width that is being measured, a resize that is settling,
	// or a large layout's next slice. A card's own slide needs no rebuild:
	// its animated offset moves at paint. 1.0 views run once, so a c.After
	// callback bumps this signal instead of asking the window to rebuild the
	// view.
	tick *ui.Signal[uint64]
}

// gridResizeSettle is how long a width has to stay put before the grid takes
// it. Dragging a window's edge crosses a width every frame; the columns can
// keep the one they have until the drag stops, which is what makes a resize
// read as something that does not happen instantly. Scrolling and a card's
// own slide are not delayed by this.
const gridResizeSettle = 200 * time.Millisecond

// CardWidth reports the width the last frame gave a card, zero while the grid
// had no width to lay out at.
func (s *GridState) CardWidth() float32 {
	if s == nil {
		return 0
	}
	return s.cardW
}

// tickSignal returns the grid's rebuild signal, making it on first use. The view
// reads it in the grid's binding so that the frames the layout still owes are
// built; requestFrame schedules one.
func (s *GridState) tickSignal() *ui.Signal[uint64] {
	if s == nil {
		return nil
	}
	if s.tick == nil {
		s.tick = ui.NewSignal(uint64(0))
	}
	return s.tick
}

// requestFrame asks the grid's binding to build again after d, as c.After
// alone no longer rebuilds a 1.0 view.
func (s *GridState) requestFrame(c *ui.Context, d time.Duration) {
	tick := s.tickSignal()
	if tick == nil || c == nil {
		return
	}
	c.After(d, func() { tick.Set(tick.Peek() + 1) })
}

// settleWidth returns the width to lay the grid out at. The first width is
// taken at once, as is one the grid already has; another waits until it has
// been the measured width for gridResizeSettle.
func (s *GridState) settleWidth(width float32, now time.Time) float32 {
	if s.width == 0 || absDiff(width, s.width) < 0.5 {
		s.width, s.pending, s.pendingSince = width, 0, time.Time{}
		return s.width
	}
	if absDiff(width, s.pending) >= 0.5 {
		s.pending, s.pendingSince = width, now
	}
	if !s.pendingSince.IsZero() && now.Sub(s.pendingSince) >= gridResizeSettle {
		s.width, s.pending, s.pendingSince = width, 0, time.Time{}
	}
	return s.width
}

func absDiff(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}

// gridScrollQuiet is how long the page has to stand still before its cards
// may lift under the pointer again.
const gridScrollQuiet = 200 * time.Millisecond

// Scrolling reports whether the page's scroll moved recently: within the
// last frame or inside the quiet tail a wheel glide leaves. While it did,
// the cards keep their rest pose — a card that lifts as it slides under a
// still pointer starts its raise animation over nearly every frame, and
// every animated frame of a posed card re-paints the card's whole text
// (the lift pose is on the card, so nothing under it is cache-stable),
// which is what made a scroll over the grid judder. A card that does not
// lift while the page moves loses nothing a reader would see: the raise
// asks for a pointer at rest, and scroll is exactly when the pointer's
// hover is not a statement of intent. When the page stands still the lift
// comes back and the pointer's next entry raises the card as ever.
func (s *GridState) Scrolling(scroll *ui.ScrollState, now time.Time) bool {
	if s == nil {
		return false
	}
	y := float32(0)
	if scroll != nil {
		y = scroll.Y()
	}
	if !s.scrollSeen {
		s.scrollY, s.scrollSeen = y, true
		return false
	}
	if absDiff(y, s.scrollY) >= 0.5 {
		s.scrollY, s.scrollAt, s.scrolling = y, now, true
		return true
	}
	if s.scrolling && now.Sub(s.scrollAt) > gridScrollQuiet {
		s.scrolling = false
	}
	return s.scrolling
}

// gridPoint is where a card's column puts it, in the grid's space.
type gridPoint struct{ x, y float32 }

const (
	// gridCardWidth is the width a card aims for; the grid keeps them between
	// the least and the join floor, adding or dropping columns rather than
	// growing them out of the range.
	gridCardWidth    = 180
	gridCardMinWidth = 150
	// gridCardJoinWidth is the least width a NEW column's cards may have: a
	// column joins only above it. It sits above the target on purpose —
	// joining late lets the narrower band's cards stretch a little past the
	// target instead of greeting the new column with skinny ones, which is
	// what the old cap did: every band began at (n−1)/n of the cap, and the
	// step into four columns landed at 173. One constant to retune if 184
	// still reads small.
	gridCardJoinWidth = float32(184)
	// gridCardStretchCap is the widest a card may stretch before the band's
	// spare width stops going into the cards and goes to the page's side
	// padding instead: the join floor's late bands once topped out near 250,
	// and a sheet that wide reads as a poster, not a card. A band whose cards
	// sit at the cap keeps its count until the next column's cards would
	// reach the join floor; the width between is the padding's.
	gridCardStretchCap = float32(212)
	// gridCardMaxWidth is the width a card may not exceed while its band
	// still has a wider neighbour to hand over to — the pure rule's cap, kept
	// for the reference layout. The live grid's hysteresis can stretch a band
	// past it by the join floor's design (see gridCardJoinWidth).
	gridCardMaxWidth = 230
	gridColsMax      = 6
	// cardA4 is a card's width over its height: the proportions of a page of
	// A4, which is the tallest a card gets.
	cardA4 = 0.7071

	// gridCheckpointEvery is how many cards pass between two saved sets of
	// column heights. A scroll finds the nearest checkpoint above the window
	// and lays the masonry out from there, so its cost is a few hundred
	// placements rather than the whole collection's.
	gridCheckpointEvery = 256
	// gridLayoutChunk is how many cards one frame places while a large
	// layout is being built. A few thousand placements keep a slice well
	// inside a frame; the frames after it place the next slice.
	gridLayoutChunk = 2048
	// gridUnmeasuredCards bounds the flexible-column frame drawn before the
	// page has measured its width: only that many cards are distributed, so
	// a huge collection never builds ten thousand sheets for one frame the
	// next one replaces. The measured grid follows on the next frame.
	gridUnmeasuredCards = 160
)

// gridCols returns the column count a width lays out at: a column joins when
// the new column's cards would reach the join floor, and a column leaves when
// its cards fall under the same floor — the same threshold both ways, so the
// shrink keeps the stretch the join bought: a band gives its column back
// while its cards are still near the floor, not after they have been squeezed
// to the least. Only the full-width sheet's own seam sits at the least, both
// ways (see the join floor's n == 1 case).
func gridCols(width float32) int {
	if width <= 0 {
		return 1
	}
	cardW := func(n int) float32 { return (width - float32(n-1)*gridGap) / float32(n) }
	n := 1
	for n < gridColsMax && cardW(n+1) >= joinFloorFor(n) {
		n++
	}
	for n > 2 && cardW(n) < gridCardJoinWidth {
		n--
	}
	// Two columns sit on the sheet's seam: they leave at the least, the same
	// width one column hands over at.
	if n == 2 && cardW(2) < gridCardMinWidth {
		n = 1
	}
	return n
}

// joinFloorFor is the card width a hand-over demands: one full-width sheet
// hands over to two at the least, not at the floor — a single column has no
// row to shrink, and a 384 DIP sheet beside a 150 DIP pair would read as two
// different layouts. Every wider band trades at the floor.
func joinFloorFor(n int) float32 {
	if n == 1 {
		return gridCardMinWidth
	}
	return gridCardJoinWidth
}

// gridColsFor is the live grid's column count at width. The count rule is
// direction-symmetric (see gridCols), so this is the pure rule; what keeps a
// live drag from reflowing is the settle, which takes a width only after it
// has been quiet — the count never changes mid-drag at all.
func (s *GridState) gridColsFor(width float32) int {
	return gridCols(width)
}

// gridCardWidthFor is the width of one card in a grid of cols columns,
// clamped to the stretch cap: a band wider than cols·cap + its gaps has
// reached its cards' ceiling, and the spare goes to the side padding (see
// gridSidePad) rather than into poster-wide cards.
func gridCardWidthFor(width float32, cols int) float32 {
	w := (width - float32(cols-1)*gridGap) / float32(cols)
	if w > gridCardStretchCap {
		w = gridCardStretchCap
	}
	if w < 1 {
		w = 1
	}
	return w
}

// gridSidePad is the air each side of the grid keeps when the band's cards
// sit at the stretch cap and the width still has spare: the leftover is
// split evenly, minus one gap for the spacer's own seam with the first
// column. Below a gap of spare there is nothing worth splitting, and the
// row simply holds the slack on its right.
func gridSidePad(width, cardW float32, cols int) float32 {
	total := float32(cols)*cardW + float32(cols-1)*gridGap
	pad := (width - total) / 2
	if pad < gridGap {
		return 0
	}
	return pad - gridGap
}

// gridSlot is where a card goes: its column's place and its own height.
type gridSlot struct {
	col  int
	x, y float32
	h    float32
}

// gridLayout places cards in width, the room the page has before its margins
// grow by gridPad: each joins the shortest column, as a masonry keeps them,
// and every column is a card wide minus the gaps. It is the definition the
// cached, checkpointed walk in gridLayoutState must reproduce exactly.
func gridLayout(cards []Card, width float32) (slots []gridSlot, cardW float32, cols int) {
	cols = gridCols(width)
	cardW = gridCardWidthFor(width, cols)
	heights := make([]float32, cols)
	slots = make([]gridSlot, len(cards))
	for i := range cards {
		h := cardHeight(cards[i], cardW)
		col := 0
		for j := 1; j < cols; j++ {
			if heights[j] < heights[col] {
				col = j
			}
		}
		slots[i] = gridSlot{
			col: col,
			x:   float32(col) * (cardW + gridGap),
			y:   heights[col],
			h:   h,
		}
		heights[col] += h + gridGap
	}
	return slots, cardW, cols
}

// cardHeight is how tall a card is: at least a sheet's own height, taller as
// its note reads, and no taller than a page. A short note keeps the paper's
// proportions and shows its blank space, as Craft's cards do.
//
// The height comes from the same preview metrics model the card draws with:
// the note's blocks are estimated at the card's content width, and the
// estimate is clamped to the sheet's proportions. The preview then draws
// inside exactly this height, so the masonry's room and the rendered
// preview cannot ask for different cards.
func cardHeight(card Card, width float32) float32 {
	// The preview card measures itself, paper included: the window inset,
	// the reading padding, its chrome and its blocks, stopped at the tallest
	// a sheet's viewport may be.
	h := peek.EstimateHeight(cardPreview(card, width))
	return min(max(h, width*1.15), width/cardA4)
}

// gridLayoutState is one collection's masonry at one revision and width. It
// is built in slices, keeps the column heights every gridCheckpointEvery
// cards, and lays out only the band a scroll can show when it is asked for
// slots: a scroll costs a checkpoint's worth of placements, not the
// collection's length.
type gridLayoutState struct {
	revision uint64
	width    float32
	cardW    float32
	cols     int
	total    int
	// placed is how many cards the build has reached; done says all of them.
	placed int
	done   bool
	// heights is the running bottom of each column; last is the bottom of
	// the last card placed in it, without the trailing gap.
	heights []float32
	last    []float32
	// summed is the height of every placed card, for the estimate the rest
	// of the page reserves while the build is still running.
	summed float32

	// checkpoints keep the column heights at every gridCheckpointEvery
	// cards, as a flat cols-wide table.
	cpPlaced []int
	cpMax    []float32
	cpHeight []float32

	// band is the last window of slots, its first card's index, the heights
	// scratch the window walks, and the per-column groups of slot indexes.
	// All are reused between frames.
	band       []gridSlot
	bandStart  int
	bandHeight []float32
	rows       [][]int

	// cardHeights caches each card's estimated height for this layout's
	// width. The estimate walks the note's blocks, so the same card must not
	// be measured again for every walk, checkpoint and window that asks for
	// its slot.
	cardHeights []float32
	heightSet   []bool
}

// layoutFor returns the grid's layout at revision and width, starting a new
// one when either changed — or when the column count changed, which the
// hysteresis can decide without the settled width moving.
func (s *GridState) layoutFor(revision uint64, width float32, cards []Card) *gridLayoutState {
	cols := s.gridColsFor(width)
	l := &s.layout
	if l.width != width || l.revision != revision || l.total != len(cards) || l.cols != cols {
		l.reset(revision, width, cols, cards)
	}
	return l
}

// reset starts an empty layout at the count colsFor chose. The first slice
// is placed by advance.
func (l *gridLayoutState) reset(revision uint64, width float32, cols int, cards []Card) {
	l.revision, l.width, l.total = revision, width, len(cards)
	l.cols = cols
	l.cardW = gridCardWidthFor(width, l.cols)
	l.placed, l.done, l.summed = 0, len(cards) == 0, 0
	if cap(l.heights) < l.cols {
		l.heights = make([]float32, l.cols)
	} else {
		l.heights = l.heights[:l.cols]
	}
	if cap(l.last) < l.cols {
		l.last = make([]float32, l.cols)
	} else {
		l.last = l.last[:l.cols]
	}
	for i := range l.heights {
		l.heights[i], l.last[i] = 0, 0
	}
	l.cpPlaced = l.cpPlaced[:0]
	l.cpMax = l.cpMax[:0]
	l.cpHeight = l.cpHeight[:0]
	if cap(l.bandHeight) < l.cols {
		l.bandHeight = make([]float32, l.cols)
	} else {
		l.bandHeight = l.bandHeight[:l.cols]
	}
	l.checkpoint()
	l.band = l.band[:0]
	l.bandStart = 0
	if cap(l.rows) < l.cols {
		l.rows = make([][]int, l.cols)
	} else {
		l.rows = l.rows[:l.cols]
	}
	for i := range l.rows {
		l.rows[i] = l.rows[i][:0]
	}
	if cap(l.cardHeights) < len(cards) {
		l.cardHeights = make([]float32, len(cards))
		l.heightSet = make([]bool, len(cards))
	} else {
		l.cardHeights = l.cardHeights[:len(cards)]
		l.heightSet = l.heightSet[:len(cards)]
		clear(l.heightSet)
	}
}

// advance places up to limit cards of the layout. It returns whether the
// whole collection is placed.
func (l *gridLayoutState) advance(cards []Card, limit int) bool {
	if l.done {
		return true
	}
	if limit <= 0 {
		limit = gridLayoutChunk
	}
	end := min(l.placed+limit, l.total)
	for l.placed < end {
		slot := l.slotAt(cards, l.placed, l.heights)
		l.last[slot.col] = slot.y + slot.h
		l.summed += slot.h
		l.placed++
		if l.placed%gridCheckpointEvery == 0 {
			l.checkpoint()
		}
	}
	if l.placed == l.total {
		l.done = true
		if l.cpPlaced[len(l.cpPlaced)-1] != l.placed {
			l.checkpoint()
		}
	}
	return l.done
}

// materialize is the whole layout, for tests: the comparison the windowed
// walk is held to. The frame path only ever asks for a window.
func (l *gridLayoutState) materialize(cards []Card) []gridSlot {
	out := make([]gridSlot, 0, l.placed)
	for cp := range l.cpPlaced {
		start := l.cpPlaced[cp]
		end := l.placed
		if cp+1 < len(l.cpPlaced) {
			end = l.cpPlaced[cp+1]
		}
		out = append(out, l.walk(cards, l.cpHeights(cp), start, end)...)
	}
	return out
}

// cpHeights returns the saved heights of checkpoint cp in the shared scratch.
func (l *gridLayoutState) cpHeights(cp int) []float32 {
	heights := l.bandHeight[:l.cols]
	copy(heights, l.cpHeight[cp*l.cols:(cp+1)*l.cols])
	return heights
}

// checkpoint saves the running column heights, and the tallest of them, which
// is how far the collection has come.
func (l *gridLayoutState) checkpoint() {
	m := l.heights[0]
	for _, h := range l.heights[1:] {
		if h > m {
			m = h
		}
	}
	l.cpPlaced = append(l.cpPlaced, l.placed)
	l.cpMax = append(l.cpMax, m)
	l.cpHeight = append(l.cpHeight, l.heights...)
}

// checkpointFor returns the last checkpoint whose tallest column ends at or
// above top: every card before it lies above top, so the walk may start there.
func (l *gridLayoutState) checkpointFor(top float32) int {
	lo, hi := 0, len(l.cpPlaced)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if l.cpMax[mid] <= top {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// slotAt places card i at the shortest column of heights: the one greedy step
// every walk, checkpoint and window share, so all three are the same layout.
func (l *gridLayoutState) slotAt(cards []Card, i int, heights []float32) gridSlot {
	h := l.heightAt(cards, i)
	col := 0
	for j := 1; j < l.cols; j++ {
		if heights[j] < heights[col] {
			col = j
		}
	}
	y := heights[col]
	slot := gridSlot{col: col, x: float32(col) * (l.cardW + gridGap), y: y, h: h}
	heights[col] = y + h + gridGap
	return slot
}

// heightAt is cardHeight for this layout, measured once per card and width.
func (l *gridLayoutState) heightAt(cards []Card, i int) float32 {
	if i < len(l.heightSet) && l.heightSet[i] {
		return l.cardHeights[i]
	}
	h := cardHeight(cards[i], l.cardW)
	if i < len(l.heightSet) {
		l.cardHeights[i], l.heightSet[i] = h, true
	}
	return h
}

// walk places cards start to end from heights and returns the slots. It is
// the same greedy step as gridLayout, so a window built from a checkpoint is
// exactly the corresponding run of the whole layout.
func (l *gridLayoutState) walk(cards []Card, heights []float32, start, end int) []gridSlot {
	out := make([]gridSlot, 0, end-start)
	for i := start; i < end; i++ {
		out = append(out, l.slotAt(cards, i, heights))
	}
	return out
}

// window returns the slots of the cards a window at top..bottom can show,
// laying out from the nearest checkpoint at or before top. It also records
// the first card's index and groups the slots by column for the renderer.
// The slots slice is reused between frames.
func (l *gridLayoutState) window(cards []Card, top, bottom float32) []gridSlot {
	cp := l.checkpointFor(top)
	heights := l.cpHeights(cp)
	start := l.cpPlaced[cp]
	l.band = l.band[:0]
	l.bandStart = start
	for i := start; i < l.placed; i++ {
		// The shortest column is the next card's top: once that is below
		// the window, every card after it starts below it too.
		if shortestHeight(heights) > bottom {
			break
		}
		l.band = append(l.band, l.slotAt(cards, i, heights))
	}
	for i := range l.rows {
		l.rows[i] = l.rows[i][:0]
	}
	for k, slot := range l.band {
		l.rows[slot.col] = append(l.rows[slot.col], k)
	}
	return l.band
}

func shortestHeight(heights []float32) float32 {
	m := heights[0]
	for _, h := range heights[1:] {
		if h < m {
			m = h
		}
	}
	return m
}

// remaining estimates how much more each column grows while the build is
// still running: the cards left, spread over the columns, at the average
// height placed so far. It only reserves room for the not-yet-placed cards;
// the finished layout replaces it with their exact bottoms.
func (l *gridLayoutState) remaining() float32 {
	if l.done || l.placed == 0 || l.cols == 0 {
		return 0
	}
	avg := l.summed / float32(l.placed)
	return float32(l.total-l.placed) / float32(l.cols) * (avg + gridGap)
}

// columnEnd is where a column's stack ends: the bottom of its last card when
// the layout is done, and that plus the estimated remainder while it builds.
func (l *gridLayoutState) columnEnd(col int) float32 {
	if l.done || l.total == 0 {
		return l.last[col]
	}
	return l.last[col] + l.remaining()
}

// gridCardMotion is a card's offset from the slot the layout gives it: the
// card shows at its slot plus this offset. A card changing columns keeps its
// element in the new column and makes up the difference in the offset, which
// is why the offset can be non-zero while the slot is already the new one.
type gridCardMotion struct {
	ax, ay *ui.Animated
	slot   gridPoint
}

// newGridCardMotion makes a card's offset, resting at its slot. It must run
// while a window is current; grid cards are made in the grid's own timer, so
// the value belongs to no component build.
func newGridCardMotion(slot gridPoint) *gridCardMotion {
	m := &gridCardMotion{
		ax:   ui.NewAnimated(0, motion.Move),
		ay:   ui.NewAnimated(0, motion.Move),
		slot: slot,
	}
	// First place: the card is already in its slot rather than sliding in
	// from the grid's origin.
	m.ax.Jump(0)
	m.ay.Jump(0)
	return m
}

// retarget heads the card for the slot the layout now gives it, from where
// it shows: the offset jumps by the slot's move and eases back to zero, so a
// column change or a resize slides the card instead of cutting it there.
func (m *gridCardMotion) retarget(slot gridPoint) {
	if m == nil || m.slot == slot {
		return
	}
	m.ax.Jump(m.slot.x + m.ax.Peek() - slot.x)
	m.ay.Jump(m.slot.y + m.ay.Peek() - slot.y)
	m.ax.Set(0)
	m.ay.Set(0)
	m.slot = slot
}

// offset is how far the card shows from its slot, which is what culling
// reads: a card on its way in from an old column is still in the band.
func (m *gridCardMotion) offset() gridPoint {
	if m == nil {
		return gridPoint{}
	}
	return gridPoint{x: m.ax.Peek(), y: m.ay.Peek()}
}

// motionFor returns where the card shows relative to its slot, retargeting it
// when the layout moved it, and schedules the value when the card has none
// yet. Cards are made lazily: a large collection pays for the cards near the
// window, not for all of them.
func (s *GridState) motionFor(c *ui.Context, key string, slot gridPoint) *gridCardMotion {
	if m := s.motion[key]; m != nil {
		m.retarget(slot)
		return m
	}
	if s.pendingMotions == nil {
		s.pendingMotions = make(map[string]gridPoint)
	}
	s.pendingMotions[key] = slot
	s.scheduleMotions(c)
	return nil
}

// scheduleMotions makes the offsets the binding asked for in a timer
// callback. The callback runs outside the build's reactive owner, so the
// values outlive the Dynamic rebuilds that would otherwise dispose them.
func (s *GridState) scheduleMotions(c *ui.Context) {
	if s.motionScheduled || len(s.pendingMotions) == 0 || c == nil {
		return
	}
	s.motionScheduled = true
	c.After(0, func() {
		s.motionScheduled = false
		if len(s.pendingMotions) == 0 || currentContext() == nil {
			return
		}
		if s.motion == nil {
			s.motion = make(map[string]*gridCardMotion)
		}
		for key, slot := range s.pendingMotions {
			if s.motion[key] == nil {
				s.motion[key] = newGridCardMotion(slot)
			}
		}
		clear(s.pendingMotions)
		if tick := s.tickSignal(); tick != nil {
			tick.Set(tick.Peek() + 1)
		}
	})
}

// currentContext is ui.Current with a nil answer outside a window, where a
// timer that outlived its window may still run.
func currentContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
