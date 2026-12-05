// Package tabs renders the document tab bar that the shell places above the
// editor canvas. It is a pure view: it draws a ViewModel and reports the
// user's intents as Actions, leaving navigation and document handling to the
// application shell.
package tabs

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	icons "muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/dnd"
	"muse/nativeui/workbench/framework/overflowfade"
	"muse/stylelab"
	"muse/theme"
)

// Mode selects the layout the bar serves.
type Mode uint8

const (
	// Card is the floating-card layout: the bar sits on the canvas above the
	// editor card, with an optional Home button at the left.
	Card Mode = iota
	// Flat is the flush editor layout: back and forward move into the bar at
	// the left, information and more at the right.
	Flat
	// Strip is the browser-like chrome strip above a flush editor: tabs only,
	// history and document actions live in the editor's own header.
	Strip
)

// Style selects the tab surface treatment. The tabs package only paints the
// pills; the shell owns the surrounding paper or chrome.
type Style uint8

const (
	// Inline is a tab strip on the editor paper: the active tab is a quiet
	// grey pill.
	Inline Style = iota
	// Floating is a tab strip on the canvas: the active tab is paper.
	Floating
	// Chrome is a strip above a flush editor: tabs are flush with the paper
	// below, with rounded top corners only.
	Chrome
)

// Tab is one open document. Path is the note the tab shows, vault-relative,
// so a tab dragged out of the strip carries the note itself: dropping it on a
// folder moves the document, as dragging a card does.
type Tab struct {
	ID     string
	Title  string
	Active bool
	Dirty  bool
	Path   string
}

// MenuItem is one entry of the flat bar's more menu.
type MenuItem struct {
	ID      string
	Label   string
	Enabled bool
}

// ViewModel is what the shell passes each frame. It holds presentation state
// only; hooks and document storage stay outside this package.
type ViewModel struct {
	Mode  Mode
	Style Style
	Tabs  []Tab
	// HomeActive marks the Home button as the current location, while a
	// collection home is shown instead of a tab.
	HomeActive bool
	// ShowHome draws the Home button in card mode.
	ShowHome bool
	// ShowHistory draws the flat bar's back and forward buttons.
	ShowHistory bool
	CanBack     bool
	CanForward  bool
	// ShowInfo and ShowMore draw the flat bar's trailing buttons.
	ShowInfo  bool
	ShowMore  bool
	MoreItems []MenuItem
	// Scroll keeps the horizontal strip's scrolling in the host's state.
	Scroll *ui.ScrollState
	// Motion keeps the strip's own animation memory: the tabs growing in or
	// shrinking out, and the scroll tween that reveals an activated tab. The
	// host keeps it beside the reorder state, which it already threads
	// through every frame; unset draws the strip still.
	Motion *Motion
	// Surface is the colour behind the strip, which the overflow edges fade
	// into. Unset falls back to the theme background.
	Surface ui.Color
	// Join is the chosen tab of the frame, which the view fills while drawing
	// the strip and the editor's own background paints from before its
	// children. Unset leaves the joined style without a tongue.
	Join *Join
	// Drag is the strip's reorder in flight, owned by the host so the gap
	// survives between frames. Unset leaves reordering off.
	Drag *DragState
	// RightInset is space the host already reserved outside the bar, such as a
	// window's own caption buttons on the right. When set the bar gives up its
	// trailing padding so the strip ends flush against that inset instead of
	// leaving a second gap.
	RightInset float32
	// Press is the pill's press feedback: the tab it names is squeezed
	// horizontally by ScaleX while the pointer holds it.
	Press *Press
	// Hover is filled by the view with the pill under the pointer, in window
	// coordinates. The host owns the dwell and the card; the view only reports.
	Hover *Hover
	// Pressed is filled by the view with the pill holding a press.
	Pressed *Pressed
	// HideTooltip drops the pills' tooltips while the host's own hover card is
	// up: an open card is already the answer a tooltip would give, and the
	// two must not stack.
	HideTooltip bool
}

// Press is one pill's press feedback: ScaleX is its horizontal scale, 1 at
// rest, below 1 while held and just over 1 as it settles.
type Press struct {
	ID     string
	ScaleX float32
}

// Pressed is filled by the view with the pill the pointer is holding down.
type Pressed struct {
	TabID string
	Valid bool
}

// Hover is the pill the pointer rests on this frame.
type Hover struct {
	TabID, Title, Path string
	Rect               ui.Rect
	Valid              bool
}

// DragState is one reorder of the strip: which tab is out of the flow and
// where it would come back. The view fills it while the strip renders.
type DragState struct {
	// Drag is the pill in flight. The framework ends it when the press does,
	// so the strip takes the pill back by itself.
	Drag dnd.Session
	// Index is where a drop would put it, among the tabs left in the flow.
	Index int
	// Over reports whether the pointer is over the strip this frame.
	Over bool
	// LastX, HasLast and Forward carry the hand's direction of travel between
	// frames: entering a pill from its left and from its right are two
	// different triggers, and a jittering pointer must not swap them.
	LastX   float32
	HasLast bool
	Forward bool
	// Reflow slides the pills that the gap pushes aside.
	Reflow dnd.Reflow
	// Motion is the strip's animation memory, per window. It rides with the
	// reorder state because the host already keeps one of these for the strip
	// and hands it over every frame.
	Motion Motion
}

// ActionKind names a user intent.
type ActionKind uint8

const (
	Activate ActionKind = iota + 1
	Close
	New
	Home
	Back
	Forward
	Info
	More
	// OpenPath opens a note dropped on the strip as a tab; Path is set.
	OpenPath
	// MoveTab reorders the strip: TabID moves to Index.
	MoveTab
	// CloseOthers closes every tab but TabID.
	CloseOthers
	// CopyPath puts the tab's document path on the clipboard; Path is set.
	CopyPath
	// CopyLink puts a link to the tab's document on the clipboard.
	CopyLink
	// Reveal expands the tree to where the tab's document sits.
	Reveal
	// OpenInNewWindow opens the note a pill was dragged out of the window
	// with in a window of its own; Path is set and the tab stays.
	OpenInNewWindow
)

// Action is one user intent. TabID is set for Activate, Close and
// OpenInNewWindow; ItemID for More; Path for OpenPath and OpenInNewWindow.
type Action struct {
	Kind   ActionKind
	TabID  string
	ItemID string
	Path   string
	Index  int
	// Label is the tab's shown title, for the text of a copied link.
	Label string
}

const (
	barHeight float32 = theme.ChromeBand
	// barPadding is the chrome grid's inset: the tab strip and the document
	// header above the paper share it, so the first pill and the header's
	// first control stand on one vertical line, clear of the card's corner.
	barPadding float32 = 12
	barGap     float32 = 4

	// tabEdgeReach is the strip's cut edge: narrow, because a pill is close to
	// the ink it cuts and the strip is only a bar high.
	tabEdgeReach float32 = 12

	// The pill fills about three quarters of the bar and rounds to nearly a
	// capsule: 14 on a 32-DIP pill leaves only a short straight run on each
	// side, which is what makes the strip read as pills rather than as a cut
	// strip. The two top corners of a Chrome tab carry the same number.
	// Every number here is a multiple of the style grid's 4 DIP, so the tab
	// band, the pill and the card below share the same lines: the band is 44
	// (11 cells), the pill 36 (9), and the 4 left over sits above and below it.
	tabHeight   float32 = 36
	tabRadius   float32 = 16
	tabPadX     float32 = 12
	tabGap      float32 = 4
	tabInnerGap float32 = 8
	tabIcon     float32 = 14
	tabMinWidth float32 = 64
	// hoverTabMinWidth is the hover variant's floor: the close no longer takes
	// a slot, so a short title would otherwise make a pill that reads as a
	// squeezed label rather than as a target.
	hoverTabMinWidth float32 = 88
	tabMaxWidth      float32 = 176
	// tabClose is the close slot's box, not the × in it: the hover fill is the
	// box, so the slot sets how big that fill reads. The box stays wider than
	// the glyph by a comfortable margin.
	tabClose float32 = 16
	// tabPadEnd is the pill's trailing padding. The close slot is a box of its
	// own, so the distance from it to the pill's edge has to match the one
	// above and below it, or the × drifts off centre in a pill whose corners
	// are already near a capsule.
	tabPadEnd float32 = (tabHeight - tabClose) / 2
	// hoverTabPadEnd is the hover variant's trailing padding: the label's own
	// air, now that the close floats instead of taking a slot.
	hoverTabPadEnd float32 = 12
	// tabFadeReach is how much of the title's trailing end dissolves while
	// the close is over it: the same trick a scroll edge uses, so the label
	// sinks into the pill instead of stopping at it.
	tabFadeReach float32 = 20
	tabDot       float32 = 4

	// Every control in the strip shares the tab's block: same height, same
	// radius, so a hover reads the same whether it lands on a pill, on new tab
	// or on an arrow. Only the width differs.
	controlSize float32 = tabHeight
	navSize     float32 = tabHeight

	// minDrag keeps a strip the window can be dragged by at the bar's end;
	// minTrailing keeps the flat bar's trailing buttons off the strip.
	minDrag     float32 = 18
	minTrailing float32 = 8
)

// tabMinWidthFor is the pill's floor under the selected close treatment.
func tabMinWidthFor() float32 {
	if stylelab.TabClose() == stylelab.Hover {
		return hoverTabMinWidth
	}
	return tabMinWidth
}

// tabPadEndFor is the pill's trailing padding under the selected close
// treatment: the resident close takes a slot, while the hover close floats
// over the label's own trailing air.
func tabPadEndFor() float32 {
	if stylelab.TabClose() == stylelab.Hover {
		return hoverTabPadEnd
	}
	return tabPadEnd
}

// homeLabel names the Home button. The locale catalog has no key for it yet.
const homeLabel = "Home"

// Render draws the tab bar. The bar is transparent and exactly 44 high; the
// shell paints the canvas or strip behind it.
func Render(c *ui.Context, model ViewModel, dispatch func(Action)) {
	if c == nil {
		return
	}
	dark := c.Theme().Dark
	if model.Join != nil {
		*model.Join = Join{}
	}

	// The widths the strip settles at, and the ones it shows this frame: a tab
	// just added grows from nothing, and one just closed shrinks out.
	widths := allocateTabs(c, model.Tabs)
	shown := make([]acting, len(widths))
	for i, w := range widths {
		shown[i] = acting{width: w, ink: 1}
	}
	var leaving []exit
	if model.Motion != nil {
		dragging := model.Drag != nil && model.Drag.Drag.Active()
		shown, leaving = model.Motion.settle(c, model.Tabs, widths, dragging)
	}
	items := layoutPills(model.Tabs, widths, shown, leaving)
	// A ghost still needs the strip's row, but the last tab closing leaves
	// none: the empty bar draws the Home pill and the plus flush, as before.
	showTabs := len(model.Tabs) > 0
	leftWidth := float32(0)
	if model.Mode == Flat && model.ShowHistory {
		leftWidth += 2 * navSize
	}
	stripWidth := float32(0)
	if len(items) > 0 {
		for _, item := range items {
			stripWidth += item.shown
		}
		stripWidth += float32(len(items)-1) * tabGap
	}
	// The Home pill scrolls with the tabs: it is the first item of the
	// content, so scrolling away from the start takes it out of view and
	// gives the tabs its room. It is not a tab, so the strip's places and
	// its reordering never count it.
	homeRoom := float32(0)
	if model.Mode != Flat && model.ShowHome {
		homeRoom = tabHeight + barGap
	}
	// The plus is the strip's last item, measured like a tab: the scroll has
	// to reach it, not stop at the last pill before it. The bar's own padding
	// follows it, so the end of the strip never rests on the window's edge.
	barRightPadding := barPadding
	if model.RightInset > 0 {
		barRightPadding = 0
	}
	contentWidth := homeRoom + stripWidth + barGap + controlSize + barRightPadding

	// The strip follows whatever became active into view: a note opened off
	// the end, a tab chosen from a shortcut, the Home pill it had scrolled
	// away from. A tab that already shows whole keeps the strip still.
	if model.Motion != nil {
		model.Motion.reveal(c, model, widths, homeRoom)
	}

	// Reordering: the dragged pill leaves the flow, so the strip shows by
	// itself where it would land.
	dragged, gapWidth := -1, float32(0)
	if model.Drag != nil {
		if carried, ok := model.Drag.Drag.Carried(); ok && carried.Tab != "" {
			for i, tab := range model.Tabs {
				if tab.ID == carried.Tab {
					dragged, gapWidth = i, widths[i]
					break
				}
			}
		}
	}
	insertAt := -1
	dragFlow := map[int]float32(nil)
	dragGapX := float32(-1)

	bar := ui.Row(c).Height(barHeight).FillWidth().Shrink(0).
		Padding(0, barRightPadding, 0, barPadding).Gap(barGap).AlignItems(ui.Center)
	// Empty parts of the tab strip (above/below tabs and after the plus) drag
	// the window. The tab and button children keep their own hit targets.
	bar.DragWindow()
	// Where the dragged pill would land. The gap of the last frame is part of
	// how the strip shows, but not of the frame the pointer is judged in: a
	// boundary that moved with the gap would have to be crossed twice, which
	// is what made the way back a whole pill long.
	if dragged >= 0 {
		// Where the pills start in the bar: after the history buttons, and
		// after the Home pill, which takes its room whether it sits in the
		// bar or at the start of the scrolling content.
		stripLeft := barPadding + leftWidth + homeRoom
		if model.Mode == Flat && model.ShowHistory {
			stripLeft += 2 * barGap
		}
		// The last place holds even while the pointer is off the strip: a
		// drag carried past the bar's end must keep the place it reached.
		prev := dragged
		if model.Drag.Index >= 0 {
			prev = model.Drag.Index
		}
		if prev > len(model.Tabs)-1 {
			prev = dragged
		}
		xs, gapX := flowLayout(model.Tabs, widths, dragged, prev, gapWidth)
		dragFlow = xs
		dragGapX = gapX
		// Off the strip the place holds where it was: a pointer carried past
		// the bar's end must not send the pill back to the front.
		insertAt = prev
		if insertAt < 0 || insertAt > len(model.Tabs)-1 {
			insertAt = 0
		}
		if px, _, over := bar.PointerPosition(); over {
			// The strip scrolls: the pointer is in the viewport, and the pills
			// are in the content it shows. Nothing to scroll adds nothing.
			local := px - stripLeft
			if model.Scroll != nil {
				local += model.Scroll.X
			}
			// The trigger is read from the direction of travel: entering a
			// pill from its left or from its right are two different places.
			// A move under half a DIP keeps the last direction, so a hand
			// resting on a pill cannot flip the place between frames.
			forward := model.Drag.Forward
			if !model.Drag.HasLast || local-model.Drag.LastX > 0.5 {
				forward = true
			} else if local-model.Drag.LastX < -0.5 {
				forward = false
			}
			model.Drag.LastX, model.Drag.HasLast, model.Drag.Forward = local, true, forward
			insertAt = dropIndex(local, widths, restPlaces(widths), dragged, forward)
		}
	}
	// The strip takes what is dragged onto it: a note from an overview opens
	// as a tab, a pill from the strip reorders.
	movedID, movedTo := "", 0
	over := dnd.Takes(bar, dnd.Zone{
		Accepts: []dnd.Kind{dnd.Note, dnd.File},
		// A tab with no note has nothing to open here; it can still reorder.
		Refuse: func(carried dnd.Carried) bool {
			return carried.From != "tabs" && carried.ID == ""
		},
		Drop: func(carried dnd.Carried) {
			if carried.From == "tabs" && insertAt >= 0 {
				emit(dispatch, Action{Kind: MoveTab, TabID: carried.Tab, Index: insertAt})
				movedID, movedTo = carried.Tab, insertAt
				return
			}
			emit(dispatch, Action{Kind: OpenPath, Path: carried.ID})
		},
	})
	if movedID != "" {
		// Draw the order the drop just asked for, in the frame the pointer let
		// go. The pills already show it — the gap stood where they landed — so
		// animating from the old order would move them a second time.
		model.Tabs = moveTabTo(model.Tabs, movedID, movedTo)
		widths = allocateTabs(c, model.Tabs)
		dragged, dragFlow, dragGapX, insertAt = -1, nil, -1, -1
	}
	if model.Drag != nil {
		model.Drag.Index = insertAt
		model.Drag.Over = over
	}
	if over && dragged < 0 {
		bar.Background(c.Theme().SurfaceHover.Alpha(0.5))
	}
	bar.Children(func() {
		if model.Mode == Flat && model.ShowHistory {
			navButton(c, icons.ChevronLeft(), locales.ToolbarBack(), model.CanBack, dispatch, Back)
			navButton(c, icons.Chevron(), locales.ToolbarForward(), model.CanForward, dispatch, Forward)
		}
		if showTabs {
			// The strip keeps the room its pills still show in: a tab sliding
			// in from a wider layout must not be cut off at the edge, which is
			// what closing one did while the box shrank first.
			var extra float32
			// The viewport takes the bar's flexible room, so its right edge is
			// the bar's — inside the window — and not c.Size()'s, which is the
			// window's and reaches past a bar the shell insets for the traffic
			// lights. That is what left the end of the strip out of reach. The
			// Home pill is the first item, so scrolling away from the start
			// takes it away with the tabs.
			viewport := ui.Box(c).Grow(1).MinWidth(0).Height(tabHeight).Shrink(0)
			viewport.HandleInput(func(ev ui.InputEvent) bool {
				return scrollStrip(ev, model.Scroll, model.Motion, c)
			})
			viewport.Children(func() {
				scroll := ui.ScrollHorizontal(c).FillWidth().Height(tabHeight).Scrollbars(false)
				if model.Scroll != nil {
					scroll = scroll.TrackScroll(model.Scroll)
				}
				scroll.Children(func() {
					content := ui.Row(c).Height(tabHeight).Shrink(0).Gap(barGap).AlignItems(ui.Center)
					content.Children(func() {
						if homeRoom > 0 {
							homeButton(c, model.HomeActive, model.Style, dark, dispatch)
						}
						pills := ui.Row(c).Height(tabHeight).Shrink(0).Gap(tabGap).AlignItems(ui.Center)
						pills.Children(func() {
							extra = stripPills(c, model, widths, shown, leaving, stripWidth, dragged, dragFlow, dragGapX, gapWidth, dark, viewport, dispatch)
						})
						pills.Width(stripWidth + extra)
						plusButton(c, dispatch)
					})
					// Exactly as wide as what it holds, the plus and the
					// padding after it included: the scroll can go neither
					// past the content nor short of its end.
					content.Width(contentWidth + extra)
				})
				// The side the strip can still go to dissolves: the pills give
				// up their own alpha instead of the bar taking a shadow, so no
				// ink is laid over the window material the strip floats on.
				// The container's own width is what the bar left it, measured
				// last frame.
				if model.Scroll != nil {
					room := model.Scroll.Bounds(c)
					if room.H <= 0 {
						// The container has not committed a frame yet; ask
						// for the one that measures it.
						c.After(16 * time.Millisecond)
					} else {
						overflow := contentWidth+extra-model.Scroll.X > room.W+0.5
						left, right := overflowfade.Cut(model.Scroll.X, model.Scroll.MaxX, overflow)
						scroll = overflowfade.ScrollEdge{
							Edges:     overflowfade.Edges{Left: left, Right: right},
							Treatment: overflowfade.Dissolve,
							Reach:     tabEdgeReach,
						}.Apply(scroll, room)
					}
				}
			})
		} else {
			// No tabs: the Home pill is the bar's own first child, and the
			// plus follows it in the bar rather than in a strip.
			if homeRoom > 0 {
				homeButton(c, model.HomeActive, model.Style, dark, dispatch)
			}
			plusButton(c, dispatch)
		}
		if model.Mode == Flat {
			ui.Box(c).Width(minTrailing).Shrink(0)
			if model.ShowInfo {
				iconButton(c, icons.Info(), locales.DocumentInfo(), dispatch, Info)
			}
			if model.ShowMore {
				moreButton(c, model.MoreItems, dispatch)
			}
			return
		}
		ui.Box(c).Width(minDrag).Shrink(0).DragWindow()
	})
	// Closing the frame ends a drag no pill reported, so the strip takes the
	// pill back by itself.
	if model.Drag != nil {
		model.Drag.Drag.Settle()
	}
	// A tween, a tab growing in and a tab shrinking out all need the frames
	// that carry them on.
	if model.Motion != nil && model.Motion.moving(c) {
		c.After(16 * time.Millisecond)
	}
}

// flowLayout gives each pill its place while a drag is in flight. The strip
// shows the pills that stay, one gap between each pair, and the gap of the
// dragged pill in place of it: the same number of items and the same gaps as
// before the drag, so no pill is pushed past where the strip can hold it.
//
// The dragged pill is not in this sequence at all. Its element stays in the
// strip — a press ends with the element — but out of the flow, so it takes no
// width and no gap of its own.
func flowLayout(tabs []Tab, widths []float32, dragged, insertAt int, gap float32) (map[int]float32, float32) {
	xs := make(map[int]float32, len(tabs))
	x, placed, gapX := float32(0), 0, float32(-1)
	place := func(w float32) float32 {
		at := x
		x += w
		return at
	}
	for i := range tabs {
		if i == dragged {
			continue
		}
		// A gap between every two items, the gap standing for the pill
		// included: without it, every pill after the gap sits one gap to the
		// left of the place it will land in.
		if placed > 0 {
			x += tabGap
		}
		if placed == insertAt {
			gapX = place(gap)
			x += tabGap
		}
		xs[i] = place(widths[i])
		placed++
	}
	if gapX < 0 {
		// Past the last pill: the gap closes the strip.
		if placed > 0 {
			x += tabGap
		}
		gapX = place(gap)
	}
	return xs, gapX
}

// pillItem is one child of the strip's row this frame: a tab, or the ghost of
// one that closed and is still shrinking out.
type pillItem struct {
	tab   Tab
	index int // its place among the model's tabs, -1 for a ghost
	full  float32
	shown float32
	ink   float32
}

// layoutPills puts the strip's children in the order they stand: a ghost where
// the tab it came from closed, among the tabs that stay.
func layoutPills(tabs []Tab, widths []float32, shown []acting, leaving []exit) []pillItem {
	items := make([]pillItem, 0, len(tabs)+len(leaving))
	at := make([][]exit, len(tabs)+1)
	for _, g := range leaving {
		i := min(max(g.at, 0), len(tabs))
		at[i] = append(at[i], g)
	}
	for i := 0; i <= len(tabs); i++ {
		for _, g := range at[i] {
			items = append(items, pillItem{tab: g.tab, index: -1, full: g.full, shown: g.width, ink: 1})
		}
		if i == len(tabs) {
			break
		}
		items = append(items, pillItem{
			tab: tabs[i], index: i, full: widths[i],
			shown: shown[i].width, ink: shown[i].ink,
		})
	}
	return items
}

// joinedTarget is the chosen pill of the frame and the box that clips it.
// Both are read again when the editor paints the tongue, after the frame's
// layout, so the join is never one frame behind the strip.
type joinedTarget struct {
	pill, clip ui.Element
	// inset is the press squeeze: the fill is drawn that far inside the pill
	// while the pointer holds it, so the tongue follows the paint, not the box.
	inset float32
	valid bool
}

// Join is the chosen tab of the frame, in window coordinates, for the editor's
// own surface to grow a tongue under it. The host owns it and hands it to the
// view every frame; the view fills it while drawing the strip, and the editor's
// background paints it before its children.
//
// It is not an overlay: a layer over the card would also cover whatever the
// page drew in its first few DIP. Painted from the surface's own Draw, the
// tongue shows after the bar and the surface's outline, and under the content.
type Join struct {
	Pill, Clip, Room ui.Element
	// Inset is the press squeeze: the fill is drawn that far inside the pill,
	// so the tongue follows the paint, not the box.
	Inset float32
	// Surface and Border are the bar's and the page outline's colour for
	// the frame. The page's own surface is handed to Paint by the editor,
	// so the join cannot drift from what the card actually paints.
	Surface, Border ui.Color
	Valid           bool
}

// Paint grows the tongue on surface, whose first pixel sits pageInset DIP
// below its border box. page is the colour that surface actually paints
// (the card's own Paper in the current appearance), passed by the editor.
// The callback runs after the surface's background and outline and before
// its children.
func (j *Join) Paint(surface ui.Element, pageInset float32, page ui.Color) {
	if j == nil || !j.Valid {
		return
	}
	// Take the state now: another window may reset and refill the host's join
	// before this surface paints.
	join := *j
	surface.Draw(func(p *ui.Painter, r ui.Rect) { join.draw(p, r, pageInset, page) })
}

// draw paints the tongue: the page's surface from the pill's bottom edge to
// the page's first pixel, where the paper flares out and the bar fills the
// two coves beside it.
func (j *Join) draw(p *ui.Painter, surface ui.Rect, pageInset float32, pageColor ui.Color) {
	pill := j.Pill.Bounds()
	clip := j.Clip.Bounds()
	room := j.Room.Bounds()
	if pill.W <= 0 || surface.W <= 0 {
		return
	}
	// The surface sits on the bar's floor, so its top is that floor: what the
	// pill leaves under itself is the centring gap, (barHeight-pillHeight)/2,
	// read from the boxes rather than written down. The page starts one
	// outline further in, at the surface's first pixel.
	top := pill.Y + pill.H
	page := surface.Y + pageInset
	if page <= top {
		return
	}
	x0, x1 := pill.X+j.Inset, pill.X+pill.W-j.Inset
	if x1 <= x0 {
		return
	}
	left, right := x0, x1
	// A tab scrolling out of the strip leaves no flare behind it.
	x0 = max(x0, clip.X, room.X)
	x1 = min(x1, clip.X+clip.W, room.X+room.W)
	if x1-x0 <= 0 {
		return
	}
	const eps = 0.01
	showLeft, showRight := x0 <= left+eps, x1 >= right-eps
	r := min(tabGap, page-top)
	margin := tabGap
	sx0, sx1 := x0-r, x1+r
	if showLeft {
		sx0 = x0 - r - margin
	} else {
		sx0 = x0
	}
	if showRight {
		sx1 = x1 + r + margin
	} else {
		sx1 = x1
	}
	pillTop := pill.Y
	// The card's top outline is part of the join's stroke, so mask its own
	// top border across the stroke's span. This is paper, not a bar patch:
	// the bar already paints every cove pixel above this one-DIP row.
	if pageInset > 0 {
		p.Fill(ui.Rect{X: sx0, Y: surface.Y, W: sx1 - sx0, H: pageInset}, pageColor, 0)
	}
	// One closed path is the paper: the pill's width down to the page line,
	// flaring r DIP outward on each visible side.
	const k = 0.5522847498
	var q ui.Path
	q.MoveTo(x0, top)
	q.LineTo(x1, top)
	if showRight {
		q.LineTo(x1, page-r)
		q.CubeTo(x1, page-r+k*r, x1+r-k*r, page, x1+r, page)
	} else {
		q.LineTo(x1, page)
	}
	if showLeft {
		q.LineTo(x0-r, page)
		q.CubeTo(x0-r+k*r, page, x0, page-r+k*r, x0, page-r)
	} else {
		q.LineTo(x0, page)
	}
	q.LineTo(x0, top)
	q.Close()
	p.FillPath(&q, pageColor)
	// One open path is the outline: the page's top edge, the flare, the tab's
	// side, its rounded top, the other side and flare, and the page's top edge
	// again. Its ink and width are the card's, and butt caps meet the card's
	// own border exactly at the mask's ends.
	by := surface.Y + pageInset/2
	var st ui.Path
	if showLeft {
		st.MoveTo(sx0, by)
		st.LineTo(x0-r, by)
		st.CubeTo(x0-r+k*r, by, x0, by-r+k*r, x0, by-r)
	} else {
		st.MoveTo(x0, by)
	}
	st.LineTo(x0, pillTop+tabRadius)
	st.CubeTo(x0, pillTop+tabRadius-k*tabRadius, x0+tabRadius-k*tabRadius, pillTop, x0+tabRadius, pillTop)
	st.LineTo(x1-tabRadius, pillTop)
	st.CubeTo(x1-tabRadius+k*tabRadius, pillTop, x1, pillTop+tabRadius-k*tabRadius, x1, pillTop+tabRadius)
	st.LineTo(x1, by-r)
	if showRight {
		st.CubeTo(x1, by-r+k*r, x1+r-k*r, by, x1+r, by)
		st.LineTo(sx1, by)
	} else {
		st.LineTo(x1, by)
	}
	st.Cap(ui.ButtCap)
	p.StrokePath(&st, theme.CardBorderWidth, j.Border)
}

// stripPills lays the strip's pills out in its own coordinates: the pills that
// stay take their place in the flow the gap opened, the lifted one stays out of
// the flow, and the gap is painted where a drop would put it.
//
// It returns how far past the strip's own width a pill still shows, so the
// strip can hold the room until the motion ends.
func stripPills(c *ui.Context, model ViewModel, widths []float32, shown []acting, leaving []exit, stripWidth float32, dragged int, flow map[int]float32, gapX, gapWidth float32, dark bool, viewport ui.Element, dispatch func(Action)) (extra float32) {
	now := c.Now()
	natural := float32(0)
	others := len(model.Tabs) > 1
	// The chosen pill this frame, with the box that clips it: the joined
	// style draws its bridge from those two boxes as they are laid out in
	// this frame, not from last frame's.
	var joined *joinedTarget
	for _, item := range layoutPills(model.Tabs, widths, shown, leaving) {
		tab := item.tab
		if item.index >= 0 && item.index == dragged {
			// Out of the flow, so the strip keeps its width and no gap stands
			// where the pill was. It stays in the tree: a press ends with the
			// element that carries it.
			//
			// It shows where the gap is, because that is where it lands:
			// releasing must not move it a second time.
			if model.Drag != nil && gapX >= 0 {
				model.Drag.Reflow.Settle(tab.ID, gapX)
			}
			ui.Box(c).Absolute().Top(0).Left(0).Width(0).Height(tabHeight).Clip().
				Opacity(0).IgnoreInput(true).Children(func() {
				tabView(c, model, tab, item.full, others, dark, model.Drag, 1, true, nil, dispatch)
			})
			continue
		}
		target := natural
		if x, ok := flow[item.index]; ok && item.index >= 0 {
			target = x
		}
		dx := target - natural
		if model.Drag != nil && item.index >= 0 {
			dx += model.Drag.Reflow.Slide(now, tab.ID, target)
		}
		if past := natural + dx + item.shown - stripWidth; past > extra {
			extra = past
		}
		switch {
		case item.index < 0:
			// The ghost of a closed tab: it narrows from where it stood, so
			// the tabs after it slide left instead of jumping, and it takes
			// neither the pointer nor a tooltip on its way out.
			ghost := ui.Box(c).Width(item.shown).Height(tabHeight).Shrink(0).Clip().
				IgnoreInput(true)
			ghost.Children(func() {
				tabView(c, model, tab, item.full, false, dark, nil, 1, false, nil, dispatch)
			})
		case item.shown < item.full:
			// Growing in: the box opens while the pill inside keeps its full
			// width, clipped, so the label is uncovered rather than re-wrapped
			// narrower and narrower.
			grow := ui.Box(c).Translate(dx, 0).Width(item.shown).Height(tabHeight).Shrink(0).Clip()
			candidate := &joinedTarget{clip: grow}
			grow.Children(func() {
				tabView(c, model, tab, item.full, others, dark, model.Drag, item.ink, false, candidate, dispatch)
			})
			if candidate.valid {
				joined = candidate
			}
		default:
			box := ui.Box(c).Translate(dx, 0).Shrink(0)
			candidate := &joinedTarget{clip: box}
			box.Children(func() {
				tabView(c, model, tab, item.full, others, dark, model.Drag, item.ink, false, candidate, dispatch)
			})
			if candidate.valid {
				joined = candidate
			}
		}
		natural += item.shown + tabGap
	}
	// The gap is painted, not laid out: it marks where the pill would land
	// without moving the strip's own width.
	if dragged >= 0 && gapX >= 0 {
		ui.Box(c).Absolute().Left(gapX).Top(0).
			Width(gapWidth).Height(tabHeight).Shrink(0).Radius(tabRadius).
			Background(theme.SidebarSelected(dark).Alpha(0.55))
	}
	// The joined style hands the chosen pill to the editor's own background,
	// which grows a tongue upward from its first pixel before its children
	// paint. It belongs there rather than in this bar: a bar sibling paints
	// before the card, and an overlay would paint over the page's content.
	if stylelab.TabStyle() == stylelab.Joined && dragged < 0 && joined != nil && model.Join != nil {
		j := model.Join
		j.Pill, j.Clip, j.Room = joined.pill, joined.clip, viewport
		j.Inset = joined.inset
		j.Surface = model.Surface
		j.Border = theme.PaperBorder(dark)
		if j.Surface.A == 0 {
			j.Surface = theme.Canvas(dark)
		}
		j.Valid = true
	}
	if model.Drag != nil && model.Drag.Reflow.Moving() {
		c.After(16 * time.Millisecond)
	}
	return extra
}

// moveTabTo is the strip's own copy of the move the host will apply: the
// frame a drop lands in draws the new order without waiting for the next one.
func moveTabTo(tabs []Tab, id string, index int) []Tab {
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
	rest := make([]Tab, 0, len(tabs)-1)
	rest = append(rest, tabs[:from]...)
	rest = append(rest, tabs[from+1:]...)
	index = max(0, min(index, len(rest)))
	moved := make([]Tab, 0, len(tabs))
	moved = append(moved, rest[:index]...)
	moved = append(moved, tabs[from])
	moved = append(moved, rest[index:]...)
	return moved
}

// allocateTabs gives every tab its natural width. The strip scrolls when the
// sum exceeds the viewport instead of shrinking or clipping titles away.
func allocateTabs(c *ui.Context, tabs []Tab) []float32 {
	widths := make([]float32, len(tabs))
	// One read for the strip: the treatment does not change between tabs in a
	// frame, and the formula below must use the same one for every pill.
	hover := stylelab.TabClose() == stylelab.Hover
	for i, tab := range tabs {
		// The unsaved marker shares the close slot, so a dirty pill is exactly
		// as wide as a clean one.
		w := measureText(c, tab.Title) + tabPadX + tabPadEndFor() + tabIcon
		if hover {
			// The close is not part of the pill: it lies over the title's
			// trailing end while the pill is hovered, so a resting tab pays no
			// width for a control that is not there.
			w += tabInnerGap
		} else {
			w += 2*tabInnerGap + tabClose
		}
		widths[i] = min(max(w, tabMinWidthFor()), tabMaxWidth)
	}
	return widths
}

// scrollStrip turns the wheel over the strip into horizontal scrolling. The
// strip has no vertical room to give, and a mouse wheel has only DY, so a
// plain notch moves the strip the way it can move. While the strip can still
// go somewhere it takes the event, which keeps the document behind it still.
func scrollStrip(ev ui.InputEvent, scroll *ui.ScrollState, motion *Motion, c *ui.Context) bool {
	// With nowhere to go the wheel stays the page's: a strip that fits must
	// not swallow the gesture that scrolls the note behind it.
	if ev.Kind != ui.InputScroll || scroll == nil || scroll.MaxX <= 0 {
		return false
	}
	dx := ev.DX
	switch {
	case ev.Precise && dx == 0:
		// A trackpad's vertical gesture is the page's, not the strip's.
		return false
	case dx == 0:
		dx = ev.DY
	}
	if dx == 0 {
		return false
	}
	// The hand takes over from the reveal tween: the strip goes where the
	// wheel sent it, not where the last activation wanted it.
	if motion != nil {
		motion.stop(c)
	}
	scroll.X = max(0, min(scroll.X+dx, scroll.MaxX))
	return true
}

// measureText sizes a title the way tabView paints it, so the strip allocates
// exactly the width the label needs.
func measureText(c *ui.Context, text string) float32 {
	if text == "" {
		return 0
	}
	w, _ := c.MeasureText(0, ui.Span{Text: text, Size: 13, Weight: 400})
	return w
}

// pillTooltip names a note the two ways the app does: by its title, which the
// pill shows, and by its file's name, which is all the tree has. A note's
// title lives in the document and its name on disk, so ATTRIBUTION opens a tab
// reading "Fixture image attribution"; the tooltip is where the two meet.
func pillTooltip(tab Tab) string {
	name := strings.TrimSuffix(filepath.Base(tab.Path), filepath.Ext(tab.Path))
	if tab.Path == "" || name == "" || name == tab.Title {
		return tab.Title
	}
	return tab.Title + " · " + name
}

// liftedPaper is the paper a lifted pill is cut from. In the dark appearance
// paper alone is within a couple of levels of the canvas, so the surface takes
// the selected tint to read as raised; in the light one paper already stands
// clear of it.
func liftedPaper(dark bool) ui.Color {
	if dark {
		return theme.SidebarSelected(true).Over(theme.Paper(true))
	}
	return theme.Paper(false)
}

// ink is how visible the pill's content is: 1 at rest, and on the way in only
// part of it, so the label and the close button arrive behind the width.
// lifted marks the pill the hand is carrying out of the strip: it keeps a
// surface of its own whatever its active state, since a flat inactive pill is
// deliberately transparent and would leave bare ink flying over the bar.
func tabView(c *ui.Context, model ViewModel, tab Tab, width float32, others bool, dark bool, drag *DragState, ink float32, lifted bool, target *joinedTarget, dispatch func(Action)) {
	height := float32(tabHeight)
	radius := []float32{tabRadius}
	switch model.Style {
	case Chrome:
		height = 34
		radius = []float32{tabRadius, tabRadius, 0, 0}
	}
	b := ui.ButtonBase(c).Key("tab-pill-" + tab.ID).Width(width).Height(height).Shrink(0).Padding(0).
		Radius(radius...).Label(tab.Title)
	// A drag carries the pill's picture already: a tooltip under the pointer
	// would name what the hand is holding. The host's hover card is the same
	// case: once it is open it already names the note.
	if (drag == nil || !drag.Drag.Active()) && !model.HideTooltip {
		b = b.Tooltip(pillTooltip(tab))
	}
	// The pill carries the note it shows and its own id: dropping it on a
	// folder moves the document, dropping it back on the strip reorders it.
	carried := dnd.Item{Kind: dnd.Note, ID: tab.Path, Tab: tab.ID, Label: tab.Title}
	b = dnd.Carries(b, carried, "tabs")
	if drag != nil {
		drag.Drag.Track(b, carried)
	}
	// A pill let go past the window's edge asks for a window of its own. The
	// release point is in window coordinates even outside it; the strip keeps
	// the tab, so the note may be open in both windows.
	if at, missed := b.DragMissed(); missed {
		windowWidth, windowHeight := c.Size()
		if decision := DecideRelease(tab, at, ui.Rect{W: windowWidth, H: windowHeight}); decision.Kind == ReleaseOpenElsewhere {
			emit(dispatch, Action{Kind: OpenInNewWindow, TabID: decision.TabID, Path: decision.Path})
		}
	}
	// What a drag passes over is not hovered (ui.Hovered): a pill that lit as
	// the pointer crossed it would read as a place to drop the tab into, where
	// the strip really shows the gap it would land at.
	hovered := b.Hovered()
	// The joined paint belongs to the styles that sit on the bar: on the
	// paper itself (Inline) the quiet grey pill is the chosen one in every
	// paint, so the page surface would change what the layout means.
	joined := tab.Active && !lifted && model.Style != Inline && stylelab.TabStyle() == stylelab.Joined
	if stylelab.Enabled() {
		// The overlay audits real edges, so the pill registers the box it is
		// actually drawn at this frame rather than a token.
		stylelab.RegisterBox(stylelab.Box{Group: stylelab.GroupTabs, Name: "pill " + tab.ID, Rect: b.Bounds()})
	}
	// A press narrows the pill's paint, never its box: the strip's layout is
	// the same whether a tab is being pressed or resting, so no neighbour
	// moves while the finger is down.
	pressedInset := float32(0)
	if model.Press != nil && model.Press.ID == tab.ID && model.Press.ScaleX > 0 && model.Press.ScaleX < 1 {
		pressedInset = width * (1 - model.Press.ScaleX) / 2
	}
	if joined && target != nil {
		// The bridge reads these boxes again when it paints, after this
		// frame's layout, so it never joins the page one frame behind, and it
		// squeezes with the fill while the pill is held.
		target.pill, target.inset, target.valid = b, pressedInset, true
	}
	if model.Pressed != nil && b.Pressed() {
		model.Pressed.TabID, model.Pressed.Valid = tab.ID, true
	}
	if model.Hover != nil && hovered {
		model.Hover.TabID, model.Hover.Title, model.Hover.Path = tab.ID, tab.Title, tab.Path
		model.Hover.Rect, model.Hover.Valid = b.Bounds(), true
	}
	var bg ui.Color
	switch {
	case lifted:
		// The pill in the hand is an object, not a state: it takes the
		// surface the chosen tab would have in this style, so the drag
		// reads as the pill itself in both appearances.
		switch model.Style {
		case Inline:
			bg = theme.SidebarSelected(dark).Over(theme.Paper(dark))
		case Chrome:
			bg = theme.SidebarSelected(dark).Over(theme.Chrome(dark))
		default:
			bg = liftedPaper(dark)
		}
	case tab.Active && model.Style == Inline:
		bg = theme.SidebarSelected(dark).Over(theme.Paper(dark))
	case tab.Active && joined:
		// The page's own surface, so the tab and the card below are one piece.
		bg = theme.Paper(dark)
	case tab.Active && stylelab.TabStyle() == stylelab.Tinted:
		// Dia tints the chosen tab with the page's own colour; we take the
		// window accent, which is the colour the reader already reads as "this
		// one". A wash, not a fill: the title stays the brightest thing.
		bg = c.Theme().Accent.Alpha(0.22)
	case tab.Active && stylelab.TabStyle() == stylelab.Glass:
		// The Dia-style chosen tab: a translucent wash over the strip, a
		// hairline that reads thinner than a pixel, and a soft lift. It is a
		// pane of glass on the bar rather than a sheet of paper on it.
		if dark {
			bg = ui.RGBA(255, 255, 255, 0.10)
		} else {
			bg = ui.RGBA(0, 0, 0, 0.05)
		}
	case tab.Active:
		bg = theme.Paper(dark)
	case model.Style == Chrome:
		bg = theme.SidebarSelected(dark).Over(theme.Chrome(dark))
	case hovered:
		bg = c.Theme().SurfaceHover
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: Activate, TabID: tab.ID}) })
	b.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.CommonClose()).Chosen() {
			emit(dispatch, Action{Kind: Close, TabID: tab.ID})
		}
		if m.Item(locales.TabsCloseOthers()).Disabled(!others).Chosen() {
			emit(dispatch, Action{Kind: CloseOthers, TabID: tab.ID})
		}
		if m.Item(locales.CommonRevealInSidebar()).Disabled(tab.Path == "").Chosen() {
			emit(dispatch, Action{Kind: Reveal, TabID: tab.ID, Path: tab.Path})
		}
		if m.Item(locales.CommonCopyLink()).Disabled(tab.Path == "").Chosen() {
			emit(dispatch, Action{Kind: CopyLink, TabID: tab.ID, Path: tab.Path, Label: tab.Title})
		}
		if m.Item(locales.DocumentCopyPathMenu()).Disabled(tab.Path == "").Chosen() {
			emit(dispatch, Action{Kind: CopyPath, TabID: tab.ID, Path: tab.Path})
		}
	})
	b.Children(func() {
		fill := bg != (ui.Color{})
		if fill {
			// The fill is a layer of the pill's own, never a child in its
			// row: an in-flow box would take a slot and push the icon and
			// the close slot. Absolute keeps it out of the layout, so a
			// press can narrow the paint alone.
			layer := ui.Box(c).Key("tab-pill-bg-" + tab.ID).Absolute().
				Left(pressedInset).Right(pressedInset).Top(0)
			if joined {
				// The page's surface, run down to the card's top edge with square
				// bottom corners: the tab and the page are one piece, and a
				// rounded bottom would draw the seam this style removes. The
				// outline and the lift stay on the three edges that still meet the
				// bar; the fourth edge is left open, because a bottom border would
				// draw the line the bridge is there to remove.
				border := theme.PaperBorder(dark)
				if joined {
					// The join draws the tab's outline as one open stroke with
					// the page's; a second border here would double it.
					border = ui.Color{}
				}
				layer = layer.Bottom(-4).Radius(12, 12, 0, 0).Background(bg).
					BorderWidth(1, 1, 0, 1).BorderColor(border).
					Shadow(0, 2, 10, -2, ui.RGBA(0, 0, 0, 0.28))
			} else {
				layer = layer.Bottom(0).Radius(radius...).Background(bg)
			}
			if tab.Active && stylelab.TabStyle() == stylelab.Tinted {
				layer = layer.Border(1, c.Theme().Accent.Alpha(0.35)).
					Shadow(0, 2, 10, -2, ui.RGBA(0, 0, 0, 0.28))
			}
			if tab.Active && stylelab.TabStyle() == stylelab.Glass {
				// A hairline and a shadow do the thickness an opaque fill would:
				// the border is a fraction of a DIP of ink, the shadow lifts the
				// pane off the bar without drawing an edge. Softness is a wide,
				// weak shadow and a border that barely carries ink.
				if dark {
					layer = layer.Border(1, ui.RGBA(255, 255, 255, 0.06)).
						Shadow(0, 2, 10, -2, ui.RGBA(0, 0, 0, 0.30))
				} else {
					layer = layer.Border(1, ui.RGBA(0, 0, 0, 0.04)).
						Shadow(0, 2, 10, -2, ui.RGBA(0, 0, 0, 0.07))
				}
			}
			if lifted {
				// A pill in the hand wears the card's own outline and lift: the
				// filled box alone would still read as a patch of the bar.
				layer = theme.DressCard(layer, dark).Background(bg)
			}
			layer.IgnoreInput(true)
		}
		content := ui.Row(c).Fill().Padding(0, tabPadEndFor(), 0, tabPadX).Gap(tabInnerGap).AlignItems(ui.Center)
		if fill {
			// Absolute children paint and take the pointer above the flow,
			// so the fill would cover the content and win the close slot's
			// hits: the row takes the order back over the fill.
			content.ZIndex(1)
		}
		if ink < 1 {
			content.Opacity(max(ink, 0))
		}
		content.Children(func() {
			// The note glyph is a marker, not a second title: it sits a step
			// under the label's ink in both states, so a row of tabs reads as
			// text with a cue rather than as icon-and-text pairs.
			iconTint := theme.SidebarIconQuiet(dark)
			if tab.Active {
				iconTint = theme.SidebarIcon(dark)
			} else if stylelab.TabStyle() == stylelab.Glass || stylelab.TabStyle() == stylelab.Tinted || stylelab.TabStyle() == stylelab.Joined {
				iconTint = theme.TabIconQuiet(dark)
			}
			ui.Icon(c, icons.Note()).Size(tabIcon, tabIcon).Shrink(0).TextColor(iconTint)
			title := ui.Text(c, tab.Title).FontSize(13).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			// Selection is the pill, not a heavier glyph: the title keeps one
			// weight throughout and only its colour follows the state.
			switch {
			case tab.Active, hovered:
				title.TextColor(theme.SidebarText(dark))
			case stylelab.TabStyle() == stylelab.Glass, stylelab.TabStyle() == stylelab.Tinted, stylelab.TabStyle() == stylelab.Joined:
				// On a glass bar the dim step sits too far from the chosen tab:
				// Dia keeps an unselected title readable and lets the pane do
				// the marking. Half a step up, not a whole one.
				title.TextColor(theme.SidebarTextQuiet(dark))
			default:
				title.TextColor(theme.SidebarIcon(dark))
			}
			if stylelab.TabClose() == stylelab.Hover {
				// The trailing end dissolves instead of being cut, the way a
				// scroll edge hands its content to the surface behind it. Only
				// the last DIPs go: the close or the unsaved dot is what needs
				// the quiet field, and the rest of the title keeps its ink.
				titleWidth := width - tabPadX - tabPadEndFor() - tabIcon - tabInnerGap
				if hovered || tab.Dirty {
					title = overflowfade.ScrollEdge{
						Edges:     overflowfade.Edges{Right: true},
						Treatment: overflowfade.Dissolve,
						Reach:     tabFadeReach,
					}.Apply(title, ui.Rect{W: titleWidth, H: height})
				}
				switch {
				case hovered:
					// The close lies over the dissolved end: it takes no room,
					// so nothing shifts, and the label does not lose a
					// character.
					hoverCloseButton(c, tab, dark, height, dispatch)
				case tab.Dirty:
					dirtyMark(c, dark, height)
				}
				return
			}
			closeButton(c, tab, dark, tab.Active || hovered, hovered, dispatch)
		})
	})
}

// closeButton is the tab's close slot. A tab with unsaved changes shows a dot
// in the same 12-DIP box and swaps in the × while the pill is hovered, so the
// marker never moves the title or changes the pill's width. The slot keeps the
// close label either way: it always closes the tab.
func closeButton(c *ui.Context, tab Tab, dark bool, visible, hovered bool, dispatch func(Action)) {
	b := ui.ButtonBase(c).Size(tabClose, tabClose).Shrink(0).Padding(0).Radius(tabClose / 2).
		Label(closeLabel(tab.Title)).Tooltip(locales.CommonClose())
	if !visible {
		b.Opacity(0).IgnoreInput(true)
	}
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: Close, TabID: tab.ID}) })
	// The × belongs to the hover and to clean tabs; a dirty tab rests on its
	// dot. An inactive tab keeps the plain × it shows when hovered, since its
	// resting slot (and the dot in it) is out of sight.
	showClose := !tab.Dirty || hovered
	b.Children(func() {
		// The close mark is the quietest ink on the pill: a tab is closed on
		// purpose, so the target does not advertise itself. It lifts one step
		// on its own hover, which is the moment it is about to be hit.
		tint := theme.SidebarIconQuiet(dark)
		if b.Hovered() {
			tint = theme.SidebarIcon(dark)
		}
		if showClose {
			ui.Icon(c, icons.Close()).Size(11, 11).TextColor(tint)
			return
		}
		ui.Box(c).Size(tabDot, tabDot).Radius(tabDot / 2).Background(tint)
	})
}

// hoverCloseButton is the hover variant's close target. It exists only while
// the pill is hovered, and it lies over the title rather than beside it: the
// label's end has already dissolved into the pill, so the × lands on that
// quiet field and no neighbour moves when it appears.
func hoverCloseButton(c *ui.Context, tab Tab, dark bool, height float32, dispatch func(Action)) {
	// The target sits the same distance from the pill's right edge as from its
	// top and bottom, so it reads as held by the pill rather than pushed
	// against one side.
	inset := (height - tabClose) / 2
	b := ui.ButtonBase(c).Size(tabClose, tabClose).Padding(0).Radius(tabClose / 2).
		Absolute().Right(inset).Top(inset).
		Label(closeLabel(tab.Title)).Tooltip(locales.CommonClose())
	b.ZIndex(2)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: Close, TabID: tab.ID}) })
	b.Children(func() {
		tint := theme.SidebarIconQuiet(dark)
		if b.Hovered() {
			tint = theme.SidebarIcon(dark)
		}
		ui.Icon(c, icons.Close()).Size(11, 11).TextColor(tint)
	})
}

// dirtyMark is the unsaved marker on a tab at rest in the hover variant. It is
// the only thing a resting pill spends room on, and only when there is
// something to say; the close takes its place while the pointer is in the
// pill.
func dirtyMark(c *ui.Context, dark bool, height float32) {
	// The dot keeps the ×'s centre, so the two never look like different
	// targets in the same place.
	inset := (height - tabDot) / 2
	ui.Box(c).Size(tabDot, tabDot).Radius(tabDot / 2).
		Background(theme.SidebarIconQuiet(dark)).
		Absolute().Right(inset).Top(inset).ZIndex(2)
}

// closeLabel keeps each close button addressable by its tab's title.
func closeLabel(title string) string {
	if title == "" {
		return locales.CommonClose()
	}
	return locales.CommonClose() + " " + title
}

// homeButton is the Home location. It is drawn as one more pill of the strip,
// with the same height, corner and fill rules as a tab: the fill means "this
// is where you are", and a tab can never be active at the same time, so only
// one of them is ever filled.
func homeButton(c *ui.Context, active bool, style Style, dark bool, dispatch func(Action)) {
	b := ui.ButtonBase(c).Size(tabHeight, tabHeight).Shrink(0).Padding(0).Radius(tabRadius).
		Label(homeLabel).Tooltip(homeLabel)
	tint := theme.SidebarIcon(dark)
	switch {
	case active && style == Inline:
		// On the paper the pill is the quiet grey one, as a tab's is there.
		b.Background(theme.SidebarSelected(dark).Over(theme.Paper(dark)))
		tint = theme.SidebarText(dark)
	case active:
		b.Background(theme.Paper(dark))
		tint = theme.SidebarText(dark)
	case b.Hovered():
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: Home}) })
	b.Children(func() { ui.Icon(c, icons.Home()).Size(14, 14).TextColor(tint) })
}

func navButton(c *ui.Context, icon *ui.SVG, label string, enabled bool, dispatch func(Action), kind ActionKind) {
	tint := theme.SidebarIcon(c.Theme().Dark)
	if !enabled {
		tint = tint.Alpha(0.35)
	}
	b := ui.ButtonBase(c).Size(navSize, navSize).Shrink(0).Padding(0).Radius(7).
		Label(label).Tooltip(label)
	if enabled {
		if b.Hovered() {
			b.Background(c.Theme().SurfaceHover)
		}
		b.OnClick(func() { emit(dispatch, Action{Kind: kind}) })
	}
	b.Children(func() { ui.Icon(c, icon).Size(14, 14).TextColor(tint) })
}

func plusButton(c *ui.Context, dispatch func(Action)) {
	label := locales.DocumentNew()
	// The new-tab control is the same block as a tab: same height, same radius,
	// so the strip's last item is a pill-shaped target rather than a small
	// square sitting in a row of them.
	b := ui.ButtonBase(c).Size(tabHeight, tabHeight).Shrink(0).Padding(0).Radius(tabRadius).
		Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: New}) })
	b.Children(func() {
		ui.Icon(c, icons.Plus()).Size(14, 14).TextColor(theme.SidebarIcon(c.Theme().Dark))
	})
}

func iconButton(c *ui.Context, icon *ui.SVG, label string, dispatch func(Action), kind ActionKind) {
	b := ui.ButtonBase(c).Size(controlSize, controlSize).Shrink(0).Padding(0).Radius(7).
		Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.OnClick(func() { emit(dispatch, Action{Kind: kind}) })
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(theme.SidebarIcon(c.Theme().Dark))
	})
}

func moreButton(c *ui.Context, items []MenuItem, dispatch func(Action)) {
	label := locales.DocumentMore()
	b := ui.ButtonBase(c).Size(controlSize, controlSize).Shrink(0).Padding(0).Radius(7).
		Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icons.More()).Size(14, 14).TextColor(theme.SidebarIcon(c.Theme().Dark))
	})
	b.Menu(func(menu *ui.Menu) {
		for _, item := range items {
			it := menu.Item(item.Label).ID(item.ID)
			if !item.Enabled {
				it.Disabled(true)
			}
			if it.Chosen() {
				emit(dispatch, Action{Kind: More, ItemID: item.ID})
			}
		}
	})
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
