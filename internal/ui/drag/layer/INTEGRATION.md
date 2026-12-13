# DragLayer integration

`internal/ui/drag/layer` (package `draglayer`) owns one window's drag visual:
the carried source's opacity, the ghost on the `OverlayHost` drag layer, and
the settle to a drop target. It is not wired into `features/tabstrip` or
`features/sidebar` yet; this note is the hand-off for that pass.

## The API in one screen

```go
overlays := overlayhost.New()          // the window's existing host
drag := draglayer.New(overlayhost.NewDragSurface(overlays))
// in the window view, after the page and overlays.Bind():
drag.Render()

// source, from its drag handler
drag.Begin(func(ghost ui.Element) { drawPill(ghost, tab) }, pill.Bounds(), carried)
// move, from the surface's OnDragMove
drag.Move(at)
// release: the drop target's rect
drag.Drop(targetRow.Bounds())
// escape, outside window, refused drop, window blur
drag.Cancel()
```

Readers: `Active() *ui.Signal[bool]`, `Carried() *ui.Signal[dnd.Carried]`,
`Pointer() *ui.Signal[ui.Point]`; `GhostRect()` is the shown rect.
`SourceOpacity() *ui.Animated` goes to `ui.LiveOpacity` on the carried source.
`DragMotion{Lift, Ghost, Settle}` overrides the house tokens from
`DefaultMotion()`.

## What the surface must do

`host.NewDragSurface(host)` implements it: one `contract.LayerDrag` entry over
the whole window, pass-through and `IgnoreInput(true)`. The window-sized panel
is what keeps a clipped tab band from cutting the ghost.

The layer hides the source (`CarriedOpacity` is 0) because MyGo paints its own
copy of a `Drag` source above every overlay. A dimmed source would show the
copy as a second, translucent ghost on top of the framework ghost. Opacity
still changes only the source's paint, so nothing lays out or jumps.

## Tab strip

Current drag code to replace in the integration pass:

- `internal/shell/features/tabstrip/view.go` `showDragGhost`/`dragGhost`
  (a `ui.Overlay` inside `ui.Show`) — delete; the layer draws it.
- `Strip.ghostX`/`ghostY`, `ghostLocal`, `moveGhost` — the layer's `Move` owns
  the pointer pose. `beginDrag`/`endDrag` keep the gap and drop index; they no
  longer draw a ghost.
- `installDrag` (`bar.OnDragMove`) — call `layer.Move(at)` before the strip's
  own gap arithmetic; keep the arithmetic for the target index.
- `installZone` (`Drop`) — call `layer.Drop(gapRect)`, where `gapRect` is the
  rect of the row the strip would show at the gap (`dragGapX` already gives
  the x; the row's `Bounds` gives y/height). The gap row is already in the
  layout at that rect, so it appears there, not from x=0. Call
  `layer.Cancel()` from `OnDragMissed` and from a release the strip refuses.
- Source: the pill's `handle.OnDragging(true)` calls
  `layer.Begin(drawPill, handle.Bounds(), dnd.Carried{…, From: dnd.FromTabs})`.
  Do **not** call `Cancel` in `OnDragging(false)`: the toolkit fires it before
  the zone's `OnDrop`, so cancelling there would end the drop's settle. The
  strip already keeps `lastDrop` for exactly this ordering; the layer keeps the
  ghost alive until `Drop`/`Cancel`.
- Opacity: bind `ui.LiveOpacity` only on the held pill. Binding the shared
  `SourceOpacity()` to every pill would hide all of them. A per-pill
  `ui.LiveOpacity(func() float32 { if held { return layer.SourceOpacity().Get() }; return 1 })`
  or an attribute added only to the held row is the shape. Remove the old
  "held row opacity 0" rule once the layer hides the source.

The strip's `dnd.DragSession`, `SpringLoad`, zones and `MoveTab` intent do not
change; the layer carries the same `dnd.Carried` and only paints it.

## Sidebar

The tree rows already carry `dnd.Carried` via `dnd.Carries`. In the integration
pass, each row source calls `layer.Begin(drawRowGhost, row.Bounds(), carried)`
from `OnDragging(true)`; the tree branch's `OnDragMove` calls `layer.Move(at)`;
its zone's `DropAt` decision supplies the target row's `Bounds()` to
`layer.Drop`, or `layer.Cancel` when the zone refuses. `SpringLoad` (resting on
a folder to open it) and the `DragSession` that restores the row stay with the
sidebar. The layer replaces only the toolkit's pointer copy that a file/folder
row shows today; OS file drags are untouched.

## Not part of this layer

- Which item is carried and which zone takes it: `dnd.Item`/`dnd.Zone`.
- The target row's layout, insertion index, gap: the surface's `LayoutAnimator`
  / `Reflow`.
- Escape: the toolkit cancels its drag; the surface calls `Cancel` when it
  learns the drag ended without a drop.
