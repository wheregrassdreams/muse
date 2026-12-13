# LayoutAnimator integration

`internal/ui/motion/layout` (package `layout`) owns one keyed list's reorder,
insert, delete and gap animation. It is not wired into `features/tabstrip` or
`features/sidebar` yet; this note is the hand-off for that pass.

## The API in one screen

```go
anim := layout.New(layout.Options{})            // Vertical by default
anim := layout.New(layout.Options{
    Motion: motion.Reorder,                     // default
    Gap:    motion.Grow,                        // default
    Axis:   layout.Horizontal,                  // tabs; Vertical for the tree
})

// when the settled layout changes (view build, effect, or drop handler)
anim.Set([]layout.Item{
    {ID: tab.ID, Rect: ui.Rect{X: x, Y: y, W: w, H: h}},
    // ...
})

// when making each row
row.Style(ui.LivePose(anim.Pose(id))).
    Style(ui.LiveOpacity(anim.Opacity(id)))

// readers
anim.Keys()        // active ids, in Set order
anim.Exiting()     // []Exit{ID, Rect} still fading out
anim.Place(id)     // current animated rect
anim.Gap(id)       // signed main-axis distance still to travel
anim.Moving()      // anything entering, leaving or gliding
anim.Settle()      // land everything now, drop exits
```

`Set` takes the *settled* rect, not the shown one: the caller lays the row out
where the list says it belongs, and `LivePose` supplies the offset from there.
`Place` is the current shown rect for measurements and tests.

## Why signals, not `ui.Animated`

`ui.NewAnimated` registers its frame loop with the component that made it. A
retained animator is created in a long-lived view but `Set` is commonly called
from an intermediate `ui.Dynamic` or `ui.For` body, whose owner is disposed
when it remakes — the values would stop ticking. The animator therefore owns
one `ui.OnFrame` loop for the whole list and one pose/opacity signal per key,
which rows follow at paint through `ui.LivePose`/`ui.LiveOpacity`. Geometry and
easing still come from `internal/ui/motion` (`motion.Tween` for duration tokens,
the house spring for spring tokens); nothing here writes its own easing or
timer.

A consequence for the integration: read `Pose`/`Opacity` when the row is
built, and keep the returned signal pointers for that row's lifetime. An id
that leaves keeps its signals with its `Exiting` entry; when the entry is
pruned, the already-mounted row is already at opacity 0.

## Tab strip (`internal/shell/features/tabstrip`)

The strip already computes everything the animator wants in
`geometry.go::slots()`: the tabs left in the flow, the gap slot at the drop
index, and the held pill. Current code to replace in the integration pass:

- `pillRow`'s `ui.Animate(&ui.Transition{Position: true, ...})` and the
  `Enter`/`Exit` collapse styles — the animator's `Pose`/`Opacity` take their
  place. Keep `For(s.slots, key, ...)`; feed `Set` from the same retained
  build so a width reallocation (window resize, other tabs opening) retargets
  rows rather than remaking them.
- Compute each tab's settled x by accumulating `sl.width` in `slots()` order
  and add a `layout.Item` per tab key. Include the `slotGap` entry under a
  stable key (`"gap"`), so the gap itself glides when the drag changes index;
  `Gap(tabID)` gives the neighbour the distance it still has to travel while
  the gap opens and closes.
- Drop skip: while a pill is held, keep it out of the flow as now, and call
  `Set` with the remaining tabs plus the gap at the drop index. On drop, `Set`
  again with the final order; the dropped tab is already a stable id, so it
  glides from the ghost's place to its slot. Do not call `Settle` mid-drag;
  `Settle` is for hiding the strip or a measurement at rest.
- Don't depend on `DragLayer`/`OverlayHost` here: the animator only moves
  rows.

## Sidebar tree (`internal/shell/features/sidebar`)

`TreeReflow` (`dnd.Reflow`) is the old manual role this package replaces; the
tree currently threads `TreeReflow`/`now` through `treeRows`/`renderTreeRuns`
without animating the row itself.

- Create `layout.New(layout.Options{Axis: layout.Vertical})` in the sidebar
  host, beside the existing `reflow` field, so the tree rows keep their
  animation between frames.
- `renderTreeRuns` knows each row's visible order and its full-width row
  height/pitch; feed `Set` the rows' settled `ui.Rect`s (indent affects the
  painted content, not the row's band, so one rect per visible path is
  enough). `Pose` the row wrapper; nested folder scope boxes follow the
  wrapper's layout, so hit testing keeps its existing shape.
- Expansion/collapse and a drop that moves a folder are ordinary inserts,
  deletes and moves: keys are `TreeRow.Path`, so the same path glides and a
  newly visible child fades in. While a drag is in flight the old code
  deliberately did not slide rows (a moving hit box sweeps under the pointer);
  keep that by calling `Settle` when the drag begins and resuming `Set` on
  release.
- Remove `TreeReflow`, `motion.Frame(reflow.Moving())` and the `now`
  plumbing once the animator is in place; `Moving()` is the retained form.

## Rules the animator keeps

- One geometry, `ui.Rect` in and out; no second layout engine.
- No per-frame list rebuild: animation frames only set paint-time signals.
- Reduced motion jumps (`Preferences.ReduceMotion`), including enters and
  exits.
- Exits are pruned when they finish, so a list that keeps churning keys does
  not grow.
