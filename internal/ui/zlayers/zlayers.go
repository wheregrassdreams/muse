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
//	PageRail          the page's heading rail: above the page's own edge, below its floating header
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
//
// The page is a viewport, so the window layer is not enough: OpenPage gives
// one page rect its own clipped box, and Build puts every rung of that page
// inside it. The page's own scroll edge is the top rung of the document's
// content; the page's heading rail is the rung above it, and the page's
// floating header is built in its own page box above both. A block rung
// therefore cannot paint over the page's top edge, into the tab strip, or
// over the header, whatever its number, and the rail cannot either: it is
// clipped by the page card and hides under the header's band.
package zlayers

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Layer is one rung of the document's ladder.
)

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
	// PageRail is the page's heading-navigation rail. It belongs to the page,
	// not to the window: it sits above the page's own scroll edge, which it
	// is drawn beside, and below the page's floating header, so the header's
	// band hides the column where they cross. Since it is built in the page's
	// clip box, the rail and its panel shadow are cut at the page card.
	PageRail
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

// pageKey names one page viewport for the clip box its chrome lives in. The
// rect and radius are the page's own: a second pane, or a resized page, is a
// different viewport and gets its own box.
type pageKey struct {
	rect   ui.Rect
	radius float32
}

// rungKey names one rung inside one page viewport.
type rungKey struct {
	page  pageKey
	layer Layer
}

// pageBase is where a page viewport's box sits in the window layer, under the
// page's own header box and the overlays the ui package opens. Inside the box
// the ladder's numbers order the rungs as usual.
var pageBase = PageScrollEdge.Overlay() - 100

var (
	pageRoot  ui.Element
	pageKeyAt pageKey
	pageBoxes map[pageKey]ui.Element
	pageRungs map[rungKey]ui.Element
)

// Begin opens the window's document-chrome layer. The window calls it once,
// before its content builds, so the layer is the first overlay child: menus
// opened later paint above every rung of the ladder.
func Begin() {
	c := ui.Current()
	root, rungs = ui.Element{}, nil
	pageRoot, pageKeyAt = ui.Element{}, pageKey{}
	pageBoxes, pageRungs = nil, nil
	if c == nil {
		return
	}
	ui.Overlay(func() {
		root = ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).PassThrough(true)
	})
}

// End closes the frame's layer. A layer left behind by a window that returned
// early cannot collect the next window's chrome.
func End() {
	root, rungs = ui.Element{}, nil
	pageRoot, pageKeyAt = ui.Element{}, pageKey{}
	pageBoxes, pageRungs = nil, nil
}

// OpenPage gives the page viewport page its own clip box in the window layer.
// Everything the document's blocks contribute is built inside it (Build), so
// nothing can paint past page's rect — not a handle above the page's top
// edge, not a toolbar in the tab strip. radius is the page card's corner
// radius; the clip rounds every corner by it, as the card's own clip does.
//
// The box is full-window and clips by inset, so children keep using window
// coordinates. A page with no rect (the first frame, before layout) opens
// nothing: Build falls back to the window layer for that frame.
func OpenPage(page ui.Rect, radius float32) {
	c := ui.Current()
	pageRoot, pageKeyAt = ui.Element{}, pageKey{}
	if c == nil || root == (ui.Element{}) || page.W <= 0 || page.H <= 0 {
		return
	}
	key := pageKey{rect: page, radius: radius}
	pageKeyAt = key
	if box, ok := pageBoxes[key]; ok {
		pageRoot = box
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	var box ui.Element
	root.Children(func() {
		// TODO(mygo 1.0): .Width(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): ClipInset is an attribute now: s.ClipInset(s.Inset{Top, Right, Bottom, Left})
		box = ui.Box().Key(key).
			Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(w), s.Height(h), s.ZIndex(pageBase)).ClipInset(page.Y, w-(page.X+page.W), h-(page.Y+page.H), page.X, radius).
			PassThrough(true)
	})
	if pageBoxes == nil {
		pageBoxes = map[pageKey]ui.Element{}
	}
	pageBoxes[key] = box
	pageRoot = box
}

// ClosePage ends the page viewport opened last. The window layer stays open
// for the page's header, which is its own clipped box above it.
func ClosePage() { pageRoot, pageKeyAt = ui.Element{}, pageKey{} }

// Build builds the elements of one rung. Inside a window it appends them to
// that rung's pass-through box, whose z-index orders it in the document-chrome
// layer, which is where the ui package's overlay root does order by z-index.
// Outside a window (a component's own test) it falls back to one ui.Overlay,
// exactly the call it replaces.
func Build(l Layer, build func()) {
	c := ui.Current()
	if c == nil || build == nil {
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if root == (ui.Element{}) {
		ui.Overlay(build)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if pageRoot != (ui.Element{}) {
		key := rungKey{page: pageKeyAt, layer: l}
		if box, ok := pageRungs[key]; ok {
			box.Children(build)
			return
		}
		var box ui.Element
		pageRoot.Children(func() {
			// TODO(mygo 1.0): .ZIndex(l.Overlay()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.ZIndex(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			box = ui.Themed(c.Theme()).Key(l).
				Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(s.Transparent), s.ZIndex(l.Overlay())).PassThrough(true)

		})
		if pageRungs == nil {
			pageRungs = map[rungKey]ui.Element{}
		}
		pageRungs[key] = box
		box.Children(build)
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
		// TODO(mygo 1.0): .ZIndex(l.Overlay()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.ZIndex(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		box = ui.Themed(c.Theme()).Key(l).
			Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(s.Transparent), s.ZIndex(l.Overlay())).PassThrough(true)

	})
	rungs[l] = box
	box.Children(build)
}
