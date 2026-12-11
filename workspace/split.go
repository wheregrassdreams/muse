package workspace

import "math"

// SplitLeaf replaces the leaf pane target with a split of that pane and
// newPane. The new split's First holds the target leaf unchanged and its Next
// holds newPane, so the caller decides which side receives focus. It returns
// false when target is absent, when target is not a leaf, when the layout is
// malformed, when axis is not Horizontal or Vertical, when ratio is outside
// (0, 1), or when newPane has an empty or already-used pane id.
//
// The input tree is never mutated: the result is a detached clone. On false
// the original layout value is returned so a rejected split cannot leave
// half-built nodes behind.
func SplitLeaf(layout LayoutNode, target PaneID, newPane Pane, axis Axis, ratio float64) (LayoutNode, bool) {
	if target == "" || newPane.ID == "" || newPane.ID == target {
		return layout, false
	}
	if axis != Horizontal && axis != Vertical {
		return layout, false
	}
	if !validSplitRatio(ratio) {
		return layout, false
	}
	panes, ok := layoutPaneIDs(layout)
	if !ok {
		return layout, false
	}
	if _, exists := panes[newPane.ID]; exists {
		return layout, false
	}
	if _, exists := panes[target]; !exists {
		return layout, false
	}
	next, ok := splitAt(layout, target, newPane, axis, ratio)
	if !ok {
		return layout, false
	}
	return next, true
}

func validSplitRatio(ratio float64) bool {
	return !math.IsNaN(ratio) && !math.IsInf(ratio, 0) && ratio > 0 && ratio < 1
}

// layoutPaneIDs collects the leaf ids of a structurally valid tree. It rejects
// empty ids, duplicate ids, malformed nodes, and splits with an invalid axis
// or ratio before the split walks the tree again.
func layoutPaneIDs(node LayoutNode) (map[PaneID]struct{}, bool) {
	panes := make(map[PaneID]struct{})
	if !collectPaneIDs(node, panes) {
		return nil, false
	}
	return panes, true
}

func collectPaneIDs(node LayoutNode, panes map[PaneID]struct{}) bool {
	if node.IsLeaf() {
		id := node.Pane.ID
		if id == "" {
			return false
		}
		if _, exists := panes[id]; exists {
			return false
		}
		panes[id] = struct{}{}
		return true
	}
	if !node.IsSplit() {
		return false
	}
	split := node.Split
	if (split.Axis != Horizontal && split.Axis != Vertical) || !validSplitRatio(split.Ratio) {
		return false
	}
	return collectPaneIDs(split.First, panes) && collectPaneIDs(split.Next, panes)
}

// splitAt clones node while replacing the target leaf with the new split. It
// reports false when the target is absent, which lets a caller distinguish a
// miss from a valid replacement.
func splitAt(node LayoutNode, target PaneID, newPane Pane, axis Axis, ratio float64) (LayoutNode, bool) {
	if node.IsLeaf() {
		pane := *node.Pane
		if pane.ID != target {
			return Leaf(pane), false
		}
		return Branch(axis, ratio, Leaf(pane), Leaf(newPane)), true
	}
	if !node.IsSplit() {
		return LayoutNode{}, false
	}
	split := node.Split
	if first, ok := splitAt(split.First, target, newPane, axis, ratio); ok {
		return Branch(split.Axis, split.Ratio, first, cloneNode(split.Next)), true
	}
	if next, ok := splitAt(split.Next, target, newPane, axis, ratio); ok {
		return Branch(split.Axis, split.Ratio, cloneNode(split.First), next), true
	}
	return LayoutNode{}, false
}
