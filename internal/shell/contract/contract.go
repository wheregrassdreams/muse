// Package contract holds the smallest interfaces the shell framework and its
// components share. It deliberately contains no feature, no app state and no
// layout policy: components receive a rect, readers and a dispatch function,
// and hosts own geometry, focus, layers and dismissal.
package contract

import "github.com/egoist/mygo/ui"

// ComponentFrame is the geometry a component receives. Rect is the box it may paint
// in; Width follows the box when the host resizes it, so a component that
// truncates text does not read the window or the sidebar state.
type ComponentFrame struct {
	Rect  ui.Rect
	Width ui.Reader[float32]
}

// Action is an intent a component emits. Hosts and the app decide what it
// means; components never mutate layout or other components.
type Action any

// Dispatch delivers an action to the app.
type Dispatch func(Action)

// SlotID names a title-bar slot in logs and tests.
type SlotID string

// SlotSize is the space a slot asks for. A flex slot takes the remaining
// room between its Min and Max; fixed slots take exactly Fixed.
type SlotSize struct {
	Fixed float32
	Min   float32
	Max   float32
	Flex  bool
}

// Slot is one title-bar item. View only paints inside rect: the host decides
// where the rect is, which system controls it must avoid and whether the slot
// is visible at all.
type Slot struct {
	ID   SlotID
	Size SlotSize
	View func(rect ui.Rect)
}

// OverlayLayer is the stacking order the OverlayStack owns. Components never
// set z-index; they choose a layer.
type OverlayLayer uint8

const (
	// LayerPopover is a context menu, dropdown, picker or tooltip.
	LayerPopover OverlayLayer = iota + 1
	// LayerFloatingPanel is search, quick open or the command palette.
	LayerFloatingPanel
	// LayerModal is a dialog or sheet with a backdrop and focus trap.
	LayerModal
	// LayerToast is a transient message that takes no focus.
	LayerToast
	// LayerDrag is the drag ghost, above every other overlay.
	LayerDrag
)

// PlacementKind says how an overlay is positioned.
type PlacementKind uint8

const (
	// PlacementAnchored is below/above/left/right of an anchor element.
	PlacementAnchored PlacementKind = iota + 1
	// PlacementCentered is centered in the window's content area.
	PlacementCentered
	// PlacementAtPoint is a context menu at a pointer position.
	PlacementAtPoint
	// PlacementWindowEdge is a sheet attached to a window edge.
	PlacementWindowEdge
)

// Side is the preferred side of an anchor.
type Side uint8

const (
	SideBelow Side = iota + 1
	SideAbove
	SideRight
	SideLeft
)

// Align is the cross-axis alignment against the anchor.
type Align uint8

const (
	AlignStart Align = iota + 1
	AlignCenter
	AlignEnd
)

// Placement asks the overlay host where to put a panel. The host may flip or
// shift it to stay inside the window and clear of system controls.
type Placement struct {
	Kind   PlacementKind
	Anchor *ui.Element
	Side   Side
	Align  Align
	Offset ui.Point
	Margin float32
}

// FocusPolicy says how an overlay takes and returns focus.
type FocusPolicy uint8

const (
	// FocusNone leaves focus where it is (tooltip, toast).
	FocusNone FocusPolicy = iota
	// FocusFirst moves focus to the first focusable item and returns it on
	// close (menu, popover).
	FocusFirst
	// FocusTrap keeps Tab inside the panel and returns focus on close
	// (dialog, sheet).
	FocusTrap
)

// DismissPolicy says which user actions close an overlay. The host owns the
// listeners; the component only declares the policy.
type DismissPolicy struct {
	Outside    bool
	Escape     bool
	AnchorLost bool
}

// OverlayRequest is one entry on the overlay stack. Content paints the panel;
// the host owns placement, backdrop, focus and dismissal.
type OverlayRequest struct {
	ID        string
	Layer     OverlayLayer
	Placement Placement
	Modal     bool
	Backdrop  bool
	Focus     FocusPolicy
	Dismiss   DismissPolicy
	Content   func()
}
