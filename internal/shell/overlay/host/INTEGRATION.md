# OverlayHost integration

`internal/shell/overlay/host` is the window-level retained overlay layer. It
owns z-order, the modal backdrop, input blocking, focus entry/return, Escape
and outside-press dismissal, and anchor placement. Features only state an
`ID`, `Layer`, `Placement`, `Dismiss`/`Focus` policy and a panel factory.

This note records where the remaining ad-hoc overlays call from and the entry
each should become. It is deliberately not applied yet: `features/tabstrip`,
`tabs.go`, `tabs_preview.go` and the preview/viewer/palette/imagepage packages
are owned by other workstreams in this pass.

## Applied in the shell (Batch D)

The first window composes `App.overlays` in `internal/shell/render_overlays.go`.
The overlay pass runs inside the `overlayRev` Dynamic, so it does not bind the
layer itself: it asks for one handler pass (`requestOverlaySync`), and that pass
binds the host and reconciles its entries with the features' open state. A
layer made in the overlay scope would be disposed by the scope's next remake;
a handler pass lasts as long as the window.

Two features are host entries now:

| entry | layer | details |
| --- | --- | --- |
| settings | `LayerModal` | `FocusTrap`, `BackdropClear` + `BackdropDismiss` (the old dialog's clear backdrop that cancels), `SizeOf` follows the window. The panel is drawn by `settings.RenderPanel`; the drag, scroll and page state stay in the feature. |
| nav icon picker | `LayerPopover` | `PlacementAnchored` to the tree row with `AnchorShift` (slides up near the bottom rather than flipping above the row), `FocusFirst`, `Dismiss{Outside, Escape, AnchorLost}`. The card keeps the popover frame at rest and rebuilds its virtualized rows from its own revision. |

`requestOverlaySync` is also the one gate that replaced the stale
`if settings.IsOpen()` / picker checks in the overlay pass. `openSettings`,
`openNavIconPicker`, `openTypeIconPicker`, the assistant's settings opener and
`openWorkspaceSearch` all bump `overlayRev`; the host entries themselves are
opened and closed by the sync pass, not by the revision.

Tab preview and link preview still draw their own layers: `tabs.go` and the
preview packages are owned by other workstreams in this pass.

## Per-window ownership

One host per window, created beside the window's other hosts:

- first window: an `App` field, e.g. `overlays *overlayhost.Host`, created
  next to `a.workspace.workbench` (`internal/shell/view.go`,
  `initializeWorkbench`).
- auxiliary windows: a `windowSession` field, created once when the session
  is created (`internal/shell/session.go`, `openTabWindow`/`viewFor` owner).

Call sites:

| when | call |
| --- | --- |
| window view, after the page/workbench content is built | `host.Bind()` |
| `endWindowSession` (`internal/shell/session.go`) | `session.overlays.Close()` |
| app shutdown | `app.overlays.Close()` |
| replacing a page's transient surfaces | `host.CloseAll()` |

`Bind` is idempotent and must run in the window's view because it makes the
retained `ui.Overlay` layer. Put it after the content so the layer paints
above the page and above the `zlayers` document-chrome layer, and before the
workbench's next frame opens further ad-hoc overlays.

## Drag layer

The drag ghost is no longer a feature's own overlay. A window creates one
`draglayer.Layer` on top of this host with `NewDragSurface`:

```go
overlays := overlayhost.New()
drag := draglayer.New(overlayhost.NewDragSurface(overlays))
// window view: overlays.Bind(); drag.Render()
```

`DragSurface.ShowGhost` opens one `LayerDrag` entry spanning the window, so a
clipped strip cannot cut the ghost; `HideGhost` closes it. The layer poses the
ghost at paint time, hides the source, and animates the drop to a target rect.
See `internal/ui/drag/layer/INTEGRATION.md`. The tab-drag-image proposal below
is the predecessor of that layer and should be replaced by it in the tabstrip
pass.

## Tab drag image (highest-value fix)

Current call site: `internal/shell/features/tabstrip/view.go` `showDragGhost`
(`ui.Overlay` inside `ui.Show`, around line 99). The strip is a clipped band,
so a ghost built as its child can be cut at the band; the window host cannot.

Proposed entry:

```go
host.Open(host.Request{
    ID:    "tab-drag-image",
    Layer: contract.LayerDrag,
    Placement: contract.Placement{
        Kind:   contract.PlacementAtPoint,
        Offset: ui.Point{X: ghostX, Y: ghostY},
    },
    Size:    ui.Size{Width: ghostWidth, Height: ghostHeight},
    Focus:   contract.FocusNone,
    // No Outside/Escape/AnchorLost: the drag ends the entry, nothing else.
    Panel: func(panel ui.Element) {
        drawDragGhost(panel)     // the existing dragGhost body
        panel.IgnoreInput(true)  // a ghost is a picture, not a hit target
    },
})
```

`CloseEntry("tab-drag-image")` on drag end (release, cancel, window blur).
The strip then owns no `ui.Overlay` and no clipping workaround.

## Tab preview

Current call site: `internal/shell/tabs.go:100`
`ui.Overlay(func() { a.renderTabPreview() })`, with the card state and spring
in `tabs_preview.go`.

Proposed entry:

```go
host.Open(host.Request{
    ID:    "tab-preview",
    Layer: contract.LayerPopover,          // a hover card, not a modal
    Placement: contract.Placement{
        Kind:   contract.PlacementAtPoint,
        Offset: ui.Point{X: preview.at.X, Y: preview.at.Y},
    },
    Size:    ui.Size{Width: tabPreviewWidth, Height: tabPreviewHeight},
    Focus:   contract.FocusNone,
    Dismiss: contract.DismissPolicy{AnchorLost: true, Escape: false},
    Panel:   func(panel ui.Element) { a.renderTabPreviewInto(panel) },
})
```

`renderTabPreview` already reads the spring/animation state when it paints;
keep that as the panel's draw path so `ui.LivePose`/`Draw` repaints continue.
`OnClose` clears `a.tabs.preview`; the preview code calls
`CloseEntry("tab-preview")` when `shown` goes false.

## Other ad-hoc overlays, in migration order

1. **Navigation rail panel** — `internal/editor/navigationrail/panel.go`
   positions its panel beside a rail row. Entry layer `LayerPopover`,
   `PlacementAnchored` to the row, `FocusFirst`, `Dismiss{Outside, Escape}`.
2. **Nav icon picker** — `internal/shell/view.go` `renderNavIconPicker`
   (lines ~1205–1220) computes `bounds.X`/`top` by hand and passes a 1×1
   anchor. Entry layer `LayerPopover`, `PlacementAnchored` with the picker's
   `Size` and the picker row as `Anchor`.
3. **Link preview** — `internal/ui/preview/peek/view.go:287` (`ui.Show` +
   hand placement). Entry layer `LayerPopover`, `PlacementAnchored` to the
   hovered anchor, `FocusNone`, `Dismiss{AnchorLost, Outside}`.
4. **Image / table / mermaid / quick open** — `internal/shell/view.go`
   `renderOverlays` and `internal/ui/panes/hosting` (`Overlay`,
   `ModalOverlay`). Quick open and palette entries: `LayerFloatingPanel`,
   `PlacementCentered`, `FocusFirst`, `Dismiss{Outside, Escape}`. Image and
   mermaid previews: `LayerFloatingPanel`, `PlacementCentered` or anchored,
   `FocusFirst`/`FocusTrap`, `Dismiss{Outside, Escape, AnchorLost}`.
5. **Settings / document dialogs / migration** — same `renderOverlays`
   block. Entry layer `LayerModal`, `Modal: true`, `Backdrop: true`,
   `FocusTrap`, `Dismiss{Escape}` (outside is always refused for a modal by
   `overlay.Stack`).
6. **Toasts** — `internal/shell/view.go` / `ui.Context.AddToast`. Entry layer
   `LayerToast`, `FocusNone`, no backdrop, no dismiss gestures; the toast's
   own timer closes the entry. (MyGo's own toast host stays available for
   app-global notices; the host entry is for window-scoped ones.)

The old `hosting.Manager` remains the owner of pane content and of content
lifecycle (`Close`/`Bind`/focus callbacks) until each feature moves; the host
does not replace `Content`/`Handle` semantics, only the overlay layer.

## Layer order: note the doc discrepancy

`docs/mygo-v1-ui-architecture.md` §20.5 lists the order low to high as
`DragImage < Popover < FloatingPanel < Modal < Toast`. The framework this host
is built on already froze a different order: `internal/shell/contract` says
“LayerDrag is the drag ghost, above every other overlay”, and
`overlay.LayerOrder`, `CompareLayer` and `TestLayerOrder` assert
`Popover < FloatingPanel < Modal < Toast < Drag`. This host deliberately keeps
the framework order and does not redefine stacking; otherwise it would
duplicate `Stack`/`Contract` and break their tests. If the document's
drag-lowest order is authoritative, change `contract`, `overlay.LayerOrder`,
`CompareLayer` and the stack tests in one framework pass, and only then rely
on the new order here.

## Known MyGo 1.0 limits, documented not worked around

- **Anchor presses count as outside.** MyGo's public `OnPressOutside` gives
  no press target or coordinates, so the host cannot exclude
  `Placement.Anchor` the way a MyGo `Popover` layer does. A toggle button
  that re-opens on click will therefore re-open on the same press that
  dismissed its entry. Until MyGo exposes the press point or an anchored
  overlay root, features should dismiss from their own signal
  (`OnClose` writes it false) and open only on a genuine state change, or
  set `Dismiss.Outside=false` and close explicitly.
- **Assistive-technology isolation is not applied.** `Element.Modal()` marks
  the whole MyGo layer modal permanently, which would make this persistent
  host layer block the window after the entry closes. A modal entry therefore
  gets `RoleDialog` and a backdrop that blocks the pointer and traps Tab via
  `OnFocusLeave`, but the page is not hidden from the accessibility tree.
  Move modal entries to a dedicated MyGo layer if/when the shell adds one.
- The host does not restore focus when the press that closed an entry moved
  the focus to the page; only a close with the focus still inside the panel
  returns it to `ReturnFocus`/the anchor.
