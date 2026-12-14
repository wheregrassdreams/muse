package tabs

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// homeKey names the Home pill in the strip's memory: it is not a tab, but
// choosing it is an activation the strip has to reveal too.
const homeKey = "\x00home"

// The drag's own addresses: the gap it opens in the strip, and the ghost that
// follows the hand. The host reads neither; they are stable so a test, an
// inspector or a screen reader can name what the drag shows.
const (
	dragGapKey   = "tab-drag-gap"
	dragGhostKey = "tab-drag-ghost"
)

const (
	barHeight float32 = 44
	// barPadding is the chrome grid's inset: the tab strip and the document
	// header above the paper share it, so the first pill and the header's
	// first control stand on one vertical line.
	barPadding float32 = 12
	barGap     float32 = 4

	// tabEdgeReach is the strip's cut edge.
	tabEdgeReach float32 = 12
	// revealMargin is the air kept between a revealed tab and the strip edge.
	revealMargin float32 = 12

	tabHeight        float32 = 36
	tabRadius        float32 = 16
	joinedTopRadius  float32 = 12
	tabJoinRadius    float32 = 8
	tabPadX          float32 = 12
	tabGap           float32 = 4
	tabInnerGap      float32 = 8
	tabIcon          float32 = 14
	tabMinWidth      float32 = 64
	hoverTabMinWidth float32 = 88
	tabMaxWidth      float32 = 176
	tabClose         float32 = 16
	tabPadEnd        float32 = (tabHeight - tabClose) / 2
	hoverTabPadEnd   float32 = 12
	tabFadeReach     float32 = 20
	tabDot           float32 = 4

	controlSize float32 = 24
	navSize     float32 = 26

	minDrag     float32 = 18
	minTrailing float32 = 8
)

func tabMinWidthFor() float32 { return tabMinWidth }
func tabPadEndFor() float32   { return tabPadEnd }

// homeLabel names the Home button. The locale catalog has no key for it yet.
const homeLabel = "Home"

// slotKind tells a tab row from the gap a drag opens.
type slotKind uint8

const (
	slotTab slotKind = iota
	slotGap
)

// slotKey is one row's stable identity: the tab's id, or the single gap.
type slotKey struct {
	kind slotKind
	id   string
}

// slot is one child of the pills row: a tab, a dragged tab held out of flow,
// or the gap where it would land. It carries only what changes the row's
// identity: its key, its measured width and the gap's own flags. The tab's
// mutable fields and the held state are read reactively by the row, and its
// place in the flow is the row's order in this list, not a value in the item.
// So choosing another tab, reordering, or lifting one and putting it back
// repaints or moves rows instead of remaking them — no row restarts its enter
// or position transition, which is what made the neighbours shake.
type slot struct {
	key   slotKey
	width float32
	gap   bool
	ghost bool
}

// rows returns the tabs the strip shows, as the signal holds them.
func (s *Strip) rows() []StripTab { return s.tabs.Peek() }

// widths gives every tab its natural width.
func (s *Strip) widths() []float32 {
	return allocateTabs(s.rows(), s.ctx)
}

// allocateTabs gives every tab its natural width. The strip scrolls when the
// sum exceeds the viewport instead of shrinking or clipping titles away.
func allocateTabs(tabs []StripTab, c *ui.Context) []float32 {
	widths := make([]float32, len(tabs))
	for i, tab := range tabs {
		w := measureText(tab.Title, c) + tabPadX + tabPadEndFor() + tabIcon + 2*tabInnerGap + tabClose
		widths[i] = min(max(w, tabMinWidthFor()), tabMaxWidth)
	}
	return widths
}

// measureText sizes a title the way the pill paints it.
func measureText(text string, fallback *ui.Context) float32 {
	if text == "" {
		return 0
	}
	c := currentContext()
	if c == nil {
		c = fallback
	}
	if c == nil {
		return 0
	}
	layout := c.ShapeText(text, sty.Of(sty.FontSize(13), sty.FontWeight(400)), 0)
	return layout.Width
}

// currentContext is ui.Current with a nil answer outside a window body, where
// a signal change may recompute the row list.
func currentContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

// slots builds the pills row's children: the tabs left in the flow, a gap at
// the place a held pill would land, and the held pill itself, absolute and out
// of flow.
func (s *Strip) slots() []slot {
	tabs := s.tabs.Get()
	widths := allocateTabs(tabs, s.ctx)
	dragging := s.dragShown.Get() && (s.dragging.Get() || s.freeze.Get())
	held := s.dragID.Get()
	rawGap := s.gapAt.Get()
	insert := rawGap
	if insert < 0 {
		for i, tab := range tabs {
			if tab.ID == held {
				insert = i
				break
			}
		}
	}
	out := make([]slot, 0, len(tabs)+1)
	placed := 0
	gapAdded := false
	for i, tab := range tabs {
		if dragging && tab.ID == held {
			continue
		}
		if dragging && !gapAdded && placed == insert {
			out = append(out, slot{key: slotKey{kind: slotGap}, width: s.gapWidth(tabs, widths, held), gap: true, ghost: dragging && rawGap < 0})
			gapAdded = true
		}
		out = append(out, slot{key: slotKey{kind: slotTab, id: tab.ID}, width: widths[i]})
		placed++
	}
	if dragging {
		if !gapAdded {
			out = append(out, slot{key: slotKey{kind: slotGap}, width: s.gapWidth(tabs, widths, held), gap: true, ghost: rawGap < 0})
		}
		for i, tab := range tabs {
			if tab.ID == held {
				out = append(out, slot{key: slotKey{kind: slotTab, id: tab.ID}, width: widths[i]})
				break
			}
		}
	}
	return out
}

// gapWidth is the room the held pill would take where it lands.
func (s *Strip) gapWidth(tabs []StripTab, widths []float32, held string) float32 {
	for i, tab := range tabs {
		if tab.ID == held {
			return widths[i]
		}
	}
	return 0
}

// ghostWidth is the width the drag's ghost takes: the pill's own width, so
// the copy in the hand is the pill the hand picked up.
func (s *Strip) ghostWidth(id string) float32 {
	tabs := s.tabs.Peek()
	w := s.gapWidth(tabs, allocateTabs(tabs, s.ctx), id)
	if w <= 0 {
		return tabMinWidthFor()
	}
	return w
}

// dragGapX is the x the gap stands at inside the pills row, in content
// coordinates.
func (s *Strip) dragGapX() float32 {
	tabs := s.tabs.Peek()
	widths := allocateTabs(tabs, s.ctx)
	held := s.dragID.Peek()
	insert := s.gapAt.Get()
	x := float32(0)
	placed := 0
	for i, tab := range tabs {
		if tab.ID == held {
			continue
		}
		if placed > 0 {
			x += tabGap
		}
		if placed == insert {
			return x
		}
		x += widths[i]
		placed++
	}
	if placed > 0 {
		x += tabGap
	}
	return x
}

// gapXReactive is dragGapX bound to the signals that move it.
func (s *Strip) gapXReactive() float32 {
	_ = s.dragging.Get()
	_ = s.dragID.Get()
	_ = s.gapAt.Get()
	return s.dragGapX()
}

// contentLead is the air the strip's first item keeps inside the scrolling
// content.
func (s *Strip) contentLead() float32 {
	if s.opts.Mode == ModeFlat && s.chrome.Get().ShowHistory {
		return 0
	}
	return barPadding
}

// homeRoom is the room the Home pill takes in the strip.
func (s *Strip) homeRoom() float32 {
	if s.opts.Mode != ModeFlat && s.chrome.Get().ShowHome {
		return tabHeight + barGap
	}
	return 0
}

// barRightPadding is the bar's trailing air: none when the host reserved room
// outside it.
func (s *Strip) barRightPadding() float32 {
	if s.rightInset.Get() > 0 {
		return 0
	}
	return barPadding
}

// tail is the window-drag band at the bar's end, which scrolls with the
// content.
func (s *Strip) tail() float32 {
	tail := s.barRightPadding()
	if s.opts.Mode != ModeFlat {
		tail += minDrag
	}
	return tail
}

// pillsWidth is the width of the pills' row at rest: the tabs, or the tabs
// left in the flow plus the gap while one is held.
func (s *Strip) pillsWidth() float32 {
	widths := allocateTabs(s.tabs.Get(), s.ctx)
	n := len(widths)
	if n == 0 {
		return 0
	}
	total := float32(0)
	for _, w := range widths {
		total += w
	}
	return total + float32(n-1)*tabGap
}

// contentWidth is the width of the scrolling content, which the overflow
// edges and the reveal read. It reads the tabs and the chrome through Get, so
// the bound width of the strip's content follows them: a tab added or closed
// after the first build re-measures the scroll's range instead of keeping the
// width of the frame that first laid it out. The plus is tabHeight wide, the
// button the bar actually shows.
func (s *Strip) contentWidth() float32 {
	return s.contentLead() + s.homeRoom() + s.pillsWidth() + barGap + tabHeight + s.tail()
}

// revealTarget is the scroll offset that shows the active tab whole, with a
// margin at the strip's edge.
func (s *Strip) revealTarget(active string, roomWidth float32) (float32, bool) {
	scroll := s.scroll
	if scroll == nil || active == "" || roomWidth <= 0 {
		return 0, false
	}
	left, width := float32(0), float32(0)
	if active == homeKey {
		if s.homeRoom() <= 0 {
			return 0, false
		}
		left = s.contentLead()
		width = tabHeight
	} else {
		tabs := s.rows()
		widths := allocateTabs(tabs, s.ctx)
		index := -1
		for i, tab := range tabs {
			if tab.ID == active {
				index = i
				break
			}
		}
		if index < 0 {
			return 0, false
		}
		left = s.contentLead() + s.homeRoom()
		for i := 0; i < index; i++ {
			left += widths[i] + tabGap
		}
		width = widths[index]
	}
	target := scrollOffset(scroll.X(), roomWidth, left, width, revealMargin)
	// The end of the scroll is derived from the content the strip holds now,
	// not from MaxX as the last frame wrote it: a tab added after that frame
	// is in the target already, and the scroll clamps to the range the new
	// layout gives it.
	target = max(0, min(target, max(0, s.contentWidth()-roomWidth)))
	if target == scroll.X() {
		return 0, false
	}
	return target, true
}

// scrollOffset is where the strip must scroll to show the item at left with
// the given width whole, margin away from either edge.
func scrollOffset(x, viewport, left, width, margin float32) float32 {
	if width+2*margin >= viewport {
		return left
	}
	switch {
	case left-margin < x:
		return left - margin
	case left+width+margin > x+viewport:
		return left + width + margin - viewport
	}
	return x
}

// restPlaces is the x each pill rests at, one tabGap apart.
func restPlaces(widths []float32) []float32 {
	xs := make([]float32, len(widths))
	x := float32(0)
	for i, w := range widths {
		xs[i] = x
		x += w + tabGap
	}
	return xs
}

// reorderEdgeBias is how far inside a pill's near edge the hand takes its
// place.
const reorderEdgeBias float32 = 0.12

// dropIndex is where the dragged pill would land: which of the strip's other
// pills the pointer has entered. forward says which way the hand is going.
func dropIndex(local float32, widths, rest []float32, dragged int, forward bool) int {
	index := 0
	for i, w := range widths {
		if i == dragged {
			continue
		}
		at := rest[i] + reorderEdgeBias*w
		if !forward {
			at = rest[i] + w - reorderEdgeBias*w
		}
		if local < at {
			break
		}
		index++
	}
	return index
}

// moveTabTo is the strip's own copy of the move the host applies: the frame a
// drop lands in draws the new order without waiting for the next one.
func moveTabTo(tabs []StripTab, id string, index int) []StripTab {
	from := -1
	for i, tab := range tabs {
		if tab.ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return tabs
	}
	rest := make([]StripTab, 0, len(tabs)-1)
	rest = append(rest, tabs[:from]...)
	rest = append(rest, tabs[from+1:]...)
	index = max(0, min(index, len(rest)))
	moved := make([]StripTab, 0, len(tabs))
	moved = append(moved, rest[:index]...)
	moved = append(moved, tabs[from])
	moved = append(moved, rest[index:]...)
	return moved
}

// pillIndex is a tab's place among the strip's tabs.
func pillIndex(tabs []StripTab, id string) int {
	for i, tab := range tabs {
		if tab.ID == id {
			return i
		}
	}
	return -1
}

// heldTab is the tab a drag carries.
func heldTab(s *Strip, id string) StripTab {
	tab, _ := s.tabByID(id)
	return tab
}
