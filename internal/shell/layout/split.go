// The split tree computes pane geometry and navigation for the main area's
// split tree. It owns only the tree shape, ratios, minimum sizes and the
// rectangles derived from them: no rendering, no ui.Current and no app state.
//
// Leaves carry a workspace.PaneID, so the UI reuses the same pane identity as
// the persisted workspace. A leaf is a node whose First and Second are nil; a
// split has both children and an empty Pane.
package layout

import (
	"math"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/workspace"
)

// Direction is a split axis or a navigation direction.
//
// Row places First to the left of Second; Column places First above Second.
// Left, Right, Up and Down are navigation-only directions. Split accepts only
// Row and Column; Navigate accepts all six.
type Direction uint8

const (
	// Row is a horizontal split: First is left, Second is right.
	Row Direction = iota + 1
	// Column is a vertical split: First is above, Second is below.
	Column
	// Left moves focus toward smaller X coordinates.
	Left
	// Right moves focus toward larger X coordinates.
	Right
	// Up moves focus toward smaller Y coordinates.
	Up
	// Down moves focus toward larger Y coordinates.
	Down
)

const (
	minRatio = float32(0.05)
	maxRatio = float32(0.95)
	epsilon  = float32(1e-6)
)

// Node is one split-tree node. A leaf has Pane set and both children nil. A
// split has both children set, an empty Pane, and a Direction of Row or
// Column. Ratio is First's share of the space left after the gap. MinFirst and
// MinSecond are the minimum sizes, in the same unit as the layout rect, that
// First and Second must receive whenever that much space exists.
type Node struct {
	Pane      workspace.PaneID
	Direction Direction
	Ratio     float32
	First     *Node
	Second    *Node
	MinFirst  float32
	MinSecond float32
}

// IsLeaf reports whether n is a leaf. Nil is not a leaf.
func (n *Node) IsLeaf() bool {
	return n != nil && n.First == nil && n.Second == nil
}

// IsSplit reports whether n has both children. Nil is not a split.
func (n *Node) IsSplit() bool {
	return n != nil && n.First != nil && n.Second != nil
}

// Tree is a split tree. A nil Root is an empty tree.
type Tree struct {
	Root *Node
}

// Divider is one split boundary: the gap strip between First and Second.
//
// Rect is the gap in the same coordinates as Layout's pane rects, so a divider
// can never drift from the panes around it. It is zero-sized when gap is zero
// or the available span collapsed. Axis is the layout axis actually used (Row
// or Column), and Total is the content length along that axis excluding the
// gap, which is exactly the total Resize expects.
//
// Path is root-relative and stable while the tree shape is unchanged: "root"
// for the root split, "root/F" and "root/S" for its children's splits, and so
// on, so a host can track a divider across frames.
type Divider struct {
	Path  string
	Node  *Node
	Rect  ui.Rect
	Axis  Direction
	Total float32
}

// Layout returns one rect per leaf pane. It never mutates the tree.
//
// Children are separated by gap (clamped to the available span) and never
// overlap. Ratios are clamped to 0.05..0.95 unless the minimum sizes need a
// tighter bound. When the available space cannot satisfy both minimums, the
// children are shrunk in proportion to their minimums; zero-sized rects stay
// non-negative rather than escaping the parent.
func (t *Tree) Layout(rect ui.Rect, gap float32) map[workspace.PaneID]ui.Rect {
	out := make(map[workspace.PaneID]ui.Rect)
	if t == nil {
		return out
	}
	walk(t.Root, "root", cleanRect(rect), cleanGap(gap), out, nil)
	return out
}

// Dividers returns every split boundary in tree order: First before Second,
// depth first. It walks the tree with the same sizes, gap clamp and ratio
// clamp as Layout, so each Divider.Rect matches the space Layout leaves
// between the panes. A nil tree has no dividers.
func (t *Tree) Dividers(rect ui.Rect, gap float32) []Divider {
	if t == nil {
		return nil
	}
	var out []Divider
	walk(t.Root, "root", cleanRect(rect), cleanGap(gap), nil, &out)
	return out
}

// Resize moves divider by delta and clamps the resulting ratio. total is the
// divider's extent along its split axis (the space available to both children,
// excluding the gap). A non-positive or non-finite total leaves the tree
// unchanged. The clamp always honours MinFirst and MinSecond when total can
// contain both.
func (t *Tree) Resize(divider *Node, delta float32, total float32) {
	if divider == nil || !divider.IsSplit() {
		return
	}
	if !isFinite(total) || total <= 0 {
		return
	}
	if !isFinite(delta) {
		return
	}
	ratio := divider.Ratio + delta/total
	divider.Ratio = clampRatioForSpace(ratio, total, divider.MinFirst, divider.MinSecond)
}

// Close removes pane's leaf and promotes its sibling subtree into the
// parent's place. It returns false when the pane is absent or is the only
// leaf: a split area always keeps at least one pane.
func (t *Tree) Close(pane workspace.PaneID) bool {
	if t == nil || pane == "" {
		return false
	}
	return t.close(t.Root, pane, nil, nil, false, false)
}

// Leaves returns the pane ids in tree order: First before Second, depth first.
// Empty pane ids are skipped.
func (t *Tree) Leaves() []workspace.PaneID {
	var out []workspace.PaneID
	if t == nil {
		return out
	}
	collectLeaves(t.Root, &out)
	return out
}

// Find returns the leaf that holds pane, or nil when pane is absent.
func (t *Tree) Find(pane workspace.PaneID) *Node {
	if t == nil || pane == "" {
		return nil
	}
	return findLeaf(t.Root, pane)
}

// Split replaces pane's leaf with a split whose First keeps pane and whose
// Second is a new leaf for newPane. It returns false for an unknown or
// non-leaf target, an empty or already-used newPane, a non-split direction,
// or a nil tree. ratio is clamped to 0.05..0.95.
func (t *Tree) Split(pane workspace.PaneID, direction Direction, ratio float32, newPane workspace.PaneID) bool {
	if t == nil || t.Root == nil || pane == "" || newPane == "" || pane == newPane {
		return false
	}
	if direction != Row && direction != Column {
		return false
	}
	if t.Find(newPane) != nil {
		return false
	}
	root, ok := splitAt(t.Root, pane, direction, clampBaseRatio(ratio), newPane)
	if !ok {
		return false
	}
	t.Root = root
	return true
}

// Navigate returns the nearest pane in direction by rect centers, not by tree
// order. Panes that overlap the source on the perpendicular axis are preferred
// over diagonal panes; ties within that set use the cross-axis distance and
// then tree order. Row and Column are axis directions: they prefer right and
// down respectively, and fall back to the opposite side so a two-pane row or
// column navigates in both directions. Left, Right, Up and Down never fall
// back. It returns false when no pane lies in that direction.
//
// Navigation lays the tree out on a unit rect with no gap, because the tree
// does not retain screen geometry. Callers that need exact screen adjacency
// can compare Layout rects themselves.
func (t *Tree) Navigate(from workspace.PaneID, direction Direction) (workspace.PaneID, bool) {
	if t == nil || from == "" {
		return "", false
	}
	rects := t.Layout(ui.Rect{W: 1, H: 1}, 0)
	fromRect, ok := rects[from]
	if !ok {
		return "", false
	}
	order := make(map[workspace.PaneID]int, len(rects))
	for i, id := range t.Leaves() {
		order[id] = i
	}

	switch direction {
	case Left:
		return nearestPane(rects, order, from, fromRect, true, -1)
	case Right:
		return nearestPane(rects, order, from, fromRect, true, 1)
	case Up:
		return nearestPane(rects, order, from, fromRect, false, -1)
	case Down:
		return nearestPane(rects, order, from, fromRect, false, 1)
	case Row:
		if id, ok := nearestPane(rects, order, from, fromRect, true, 1); ok {
			return id, true
		}
		return nearestPane(rects, order, from, fromRect, true, -1)
	case Column:
		if id, ok := nearestPane(rects, order, from, fromRect, false, 1); ok {
			return id, true
		}
		return nearestPane(rects, order, from, fromRect, false, -1)
	default:
		return "", false
	}
}

// walk is the one tree walk behind Layout and Dividers: panes receives leaf
// rects, dividers receives the gap rects, and either sink may be nil. Passing
// both from one place keeps a divider's rect, gap and clamp identical to the
// pane rects around it.
func walk(node *Node, path string, rect ui.Rect, gap float32, panes map[workspace.PaneID]ui.Rect, dividers *[]Divider) {
	if node == nil {
		return
	}
	if !node.IsSplit() {
		if panes != nil && node.Pane != "" {
			panes[node.Pane] = rect
		}
		return
	}

	horizontal := node.Direction != Column && node.Direction != Up && node.Direction != Down
	span := rect.W
	if !horizontal {
		span = rect.H
	}
	if span < 0 {
		span = 0
	}
	gap = splitClamp(gap, 0, span)
	content := span - gap
	if content < 0 {
		content = 0
	}

	firstSize, secondSize := splitSizes(content, node.Ratio, node.MinFirst, node.MinSecond)
	firstRect, secondRect := rect, rect
	if horizontal {
		firstRect.W = firstSize
		secondRect.X = rect.X + firstSize + gap
		secondRect.W = secondSize
	} else {
		firstRect.H = firstSize
		secondRect.Y = rect.Y + firstSize + gap
		secondRect.H = secondSize
	}

	if dividers != nil {
		divider := Divider{Path: path, Node: node, Axis: Row, Total: content}
		if horizontal {
			divider.Rect = ui.Rect{X: rect.X + firstSize, Y: rect.Y, W: gap, H: rect.H}
		} else {
			divider.Axis = Column
			divider.Rect = ui.Rect{X: rect.X, Y: rect.Y + firstSize, W: rect.W, H: gap}
		}
		*dividers = append(*dividers, divider)
	}

	walk(node.First, path+"/F", cleanRect(firstRect), gap, panes, dividers)
	walk(node.Second, path+"/S", cleanRect(secondRect), gap, panes, dividers)
}

func splitSizes(content, ratio, minFirst, minSecond float32) (float32, float32) {
	if content <= 0 {
		return 0, 0
	}
	ratio = clampRatioForSpace(ratio, content, minFirst, minSecond)
	first := content * ratio
	first = splitClamp(first, 0, content)
	return first, content - first
}

// clampRatioForSpace clamps ratio to the base 0.05..0.95 range and then to
// whatever tighter range the minimum sizes demand. When both minimums cannot
// fit, it falls back to their proportion so a tiny rect still shrinks
// predictably instead of producing a negative or overflowing sibling.
func clampRatioForSpace(ratio, content, minFirst, minSecond float32) float32 {
	if !isFinite(ratio) {
		ratio = 0.5
	}
	if !isFinite(content) || content <= 0 {
		return clampRatio(ratio)
	}
	minFirst = cleanMin(minFirst)
	minSecond = cleanMin(minSecond)

	lower, upper := minRatio, maxRatio
	if minFirst > 0 {
		lower = max(lower, minFirst/content)
	}
	if minSecond > 0 {
		upper = min(upper, 1-minSecond/content)
	}
	if lower > upper {
		if minFirst+minSecond > 0 {
			return splitClamp(minFirst/(minFirst+minSecond), 0, 1)
		}
		return clampRatio(ratio)
	}
	return splitClamp(ratio, lower, upper)
}

func clampBaseRatio(ratio float32) float32 {
	if !isFinite(ratio) {
		return 0.5
	}
	return clampRatio(ratio)
}

func clampRatio(ratio float32) float32 {
	return splitClamp(ratio, minRatio, maxRatio)
}

func splitClamp(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func cleanMin(v float32) float32 {
	if !isFinite(v) || v < 0 {
		return 0
	}
	return v
}

func cleanGap(gap float32) float32 {
	if !isFinite(gap) || gap < 0 {
		return 0
	}
	return gap
}

// cleanRect makes every size non-negative and finite. Coordinates that are not
// finite become zero so downstream comparisons and rect math stay meaningful.
func cleanRect(rect ui.Rect) ui.Rect {
	if !isFinite(rect.X) {
		rect.X = 0
	}
	if !isFinite(rect.Y) {
		rect.Y = 0
	}
	if !isFinite(rect.W) || rect.W < 0 {
		rect.W = 0
	}
	if !isFinite(rect.H) || rect.H < 0 {
		rect.H = 0
	}
	return rect
}

func isFinite(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func collectLeaves(node *Node, out *[]workspace.PaneID) {
	if node == nil {
		return
	}
	if !node.IsSplit() {
		if node.Pane != "" {
			*out = append(*out, node.Pane)
		}
		return
	}
	collectLeaves(node.First, out)
	collectLeaves(node.Second, out)
}

func findLeaf(node *Node, pane workspace.PaneID) *Node {
	if node == nil {
		return nil
	}
	if !node.IsSplit() {
		if node.Pane == pane {
			return node
		}
		return nil
	}
	if found := findLeaf(node.First, pane); found != nil {
		return found
	}
	return findLeaf(node.Second, pane)
}

func splitAt(node *Node, pane workspace.PaneID, direction Direction, ratio float32, newPane workspace.PaneID) (*Node, bool) {
	if node == nil {
		return nil, false
	}
	if !node.IsSplit() {
		if node.Pane != pane {
			return nil, false
		}
		return &Node{
			Direction: direction,
			Ratio:     ratio,
			First:     node,
			Second:    &Node{Pane: newPane},
		}, true
	}
	if first, ok := splitAt(node.First, pane, direction, ratio, newPane); ok {
		node.First = first
		return node, true
	}
	if second, ok := splitAt(node.Second, pane, direction, ratio, newPane); ok {
		node.Second = second
		return node, true
	}
	return nil, false
}

// close walks the tree with enough ancestry to replace a parent with the
// sibling subtree. nodeIsFirst says whether node is First in parent;
// parentIsFirst says whether parent is First in grand.
func (t *Tree) close(node *Node, pane workspace.PaneID, parent, grand *Node, nodeIsFirst, parentIsFirst bool) bool {
	if node == nil {
		return false
	}
	if !node.IsSplit() {
		if node.Pane != pane || parent == nil {
			return false
		}
		sibling := parent.First
		if nodeIsFirst {
			sibling = parent.Second
		}
		if sibling == nil {
			return false
		}
		if grand == nil {
			t.Root = sibling
		} else if parentIsFirst {
			grand.First = sibling
		} else {
			grand.Second = sibling
		}
		return true
	}
	if t.close(node.First, pane, node, parent, true, nodeIsFirst) {
		return true
	}
	return t.close(node.Second, pane, node, parent, false, nodeIsFirst)
}

// nearestPane picks the nearest pane whose center is displaced by sign along
// the requested axis. Panes overlapping the source on the perpendicular axis
// win over diagonal panes; primary distance, cross-axis distance and tree
// order break ties so map iteration order never changes the result.
func nearestPane(rects map[workspace.PaneID]ui.Rect, order map[workspace.PaneID]int, from workspace.PaneID, fromRect ui.Rect, horizontal bool, sign float32) (workspace.PaneID, bool) {
	center := fromRect.Center()
	if id, ok := nearestPanePass(rects, order, from, center, fromRect, horizontal, sign, true); ok {
		return id, true
	}
	return nearestPanePass(rects, order, from, center, fromRect, horizontal, sign, false)
}

func nearestPanePass(rects map[workspace.PaneID]ui.Rect, order map[workspace.PaneID]int, from workspace.PaneID, center ui.Point, fromRect ui.Rect, horizontal bool, sign float32, requireOverlap bool) (workspace.PaneID, bool) {
	var best workspace.PaneID
	var bestPrimary, bestSecondary float32
	bestOrder := 0
	found := false

	for id, rect := range rects {
		if id == from {
			continue
		}
		if requireOverlap {
			if horizontal {
				if !spansOverlap(fromRect.Y, fromRect.H, rect.Y, rect.H) {
					continue
				}
			} else if !spansOverlap(fromRect.X, fromRect.W, rect.X, rect.W) {
				continue
			}
		}
		other := rect.Center()
		var primary, secondary float32
		if horizontal {
			primary = (other.X - center.X) * sign
			secondary = abs(other.Y - center.Y)
		} else {
			primary = (other.Y - center.Y) * sign
			secondary = abs(other.X - center.X)
		}
		if primary <= epsilon {
			continue
		}
		rank := order[id]
		if !found ||
			primary < bestPrimary-epsilon ||
			(abs(primary-bestPrimary) <= epsilon && secondary < bestSecondary-epsilon) ||
			(abs(primary-bestPrimary) <= epsilon && abs(secondary-bestSecondary) <= epsilon && rank < bestOrder) {
			best = id
			bestPrimary = primary
			bestSecondary = secondary
			bestOrder = rank
			found = true
		}
	}
	return best, found
}

// spansOverlap reports whether two positive spans share more than a boundary.
func spansOverlap(aStart, aSize, bStart, bSize float32) bool {
	if aSize <= 0 || bSize <= 0 {
		return false
	}
	return aStart < bStart+bSize-epsilon && bStart < aStart+aSize-epsilon
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
