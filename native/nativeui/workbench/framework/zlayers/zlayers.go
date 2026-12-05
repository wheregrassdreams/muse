// Package zlayers names the stacking order of a document window once, so a
// block's chrome and the page's chrome do not each pick a number.
//
// The ladder is one order, read bottom to top:
//
//	Content           the document's own ink and the metadata row that scrolls with it
//	BlockDecoration   a block's handles and folds: the table's row/column strips, a block's grip
//	BlockToolbar      a block's floating chrome: its action row, a cell's menu button, an inline math card
//	BlockScrollEdge   the fade that says a block's content continues sideways
//	PageScrollEdge    the page's own top edge, the last document layer: it softens everything under it
//	PageChrome        the page's floating header, above the edge it floats over
//	Overlays          menus, popovers, tooltips and the window's own overlays
//
// The values are spaced by 100 so a layer can be inserted between any two
// without renumbering the rest.
//
// A document's layers paint in two stacking contexts. The page's content and
// the elements that scroll with it are siblings in the content tree: those
// take Stack as their ZIndex. A block's chrome and the page's edge leave the
// page's clip, so they are built in one overlay child the window opens before
// its content (Begin): Build appends each rung to it, and ZIndex orders those
// children, which is the one place the ui package does order by z-index. That
// child is the window's first overlay, so every menu, popover and tooltip the
// ui package opens during the frame lands after it and paints above the whole
// document. Overlay projects a rung into that child, below the ui package's
// own overlays at the default 0.
package zlayers

import "github.com/egoist/mygo/ui"

// Layer is one rung of the document's ladder.
type Layer int

const (
	// Content is the document's own ink, and the rows that scroll with it.
	Content Layer = 1 + 100*iota
	// BlockDecoration is a block's handles and folds, under its floating
	// chrome: a table's row and column strips, a block's grip.
	BlockDecoration
	// BlockToolbar is a block's floating controls: the action row at its
	// corner, a cell's menu button, an inline math card.
	BlockToolbar
	// BlockScrollEdge is the fade at a block's cut edge.
	BlockScrollEdge
	// PageScrollEdge is the page's own scroll edge: the outermost layer of
	// the document's content, above every block's chrome.
	PageScrollEdge
	// PageChrome is the page's floating header, which sits over the scroll
	// edge it floats above.
	PageChrome
	// Overlays is menus, popovers, tooltips and the window's own overlays.
	Overlays
)

// Stack is the layer's z-index among the document's content siblings.
func (l Layer) Stack() int { return int(l) }

// Overlay is the layer's z-index in the window's overlay stack. Every
// document layer is below the overlays the ui package opens itself, which
// keep the default 0; Overlays itself is that default.
func (l Layer) Overlay() int { return -int(Overlays - l) }

// root is the window's document-chrome layer for the frame being built: one
// overlay child, opened before the window builds anything else, whose
// children the document's chrome appends to. Because it is the first overlay
// child, every menu, popover and tooltip the ui package opens during the
// frame lands after it and paints above the whole document. Nil outside a
// window build, where Build falls back to ui.Overlay.
var root ui.Element

// rungs holds this frame's box for each layer. There is one per layer, keyed
// by the layer itself, so a control keeps its id (and its focus, hover and
// animation state) when another block's chrome appears or disappears around
// it. A new map is made every frame; the keys, not the map, are what stay
// the same.
var rungs map[Layer]ui.Element

// Begin opens the window's document-chrome layer. The window calls it once,
// before its content builds, so the layer is the first overlay child: menus
// opened later paint above every rung of the ladder.
func Begin(c *ui.Context) {
	root, rungs = ui.Element{}, nil
	if c == nil {
		return
	}
	ui.Overlay(c, func() {
		root = ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough()
	})
}

// End closes the frame's layer. A layer left behind by a window that returned
// early cannot collect the next window's chrome.
func End() { root, rungs = ui.Element{}, nil }

// Build builds the elements of one rung. Inside a window it appends them to
// that rung's pass-through box, whose z-index orders it in the document-chrome
// layer, which is where the ui package's overlay root does order by z-index.
// Outside a window (a component's own test) it falls back to one ui.Overlay,
// exactly the call it replaces.
func Build(c *ui.Context, l Layer, build func()) {
	if c == nil || build == nil {
		return
	}
	if root == (ui.Element{}) {
		ui.Overlay(c, build)
		return
	}
	if box, ok := rungs[l]; ok {
		box.Children(build)
		return
	}
	if rungs == nil {
		rungs = map[Layer]ui.Element{}
	}
	var box ui.Element
	root.Children(func() {
		box = ui.Themed(c, c.Theme()).Key(l).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.Transparent).PassThrough().
			ZIndex(l.Overlay())
	})
	rungs[l] = box
	box.Children(build)
}
