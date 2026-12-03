# The home card's sheet unfolding into the note page

A design note for the transition that opens a note from a collection home. It is
implemented in `native/nativeui/workbench/framework/paperflight` (timeline and
geometry), `native/nativeui/home_reveal.go` (the app's state and the overlay),
`native/theme/chrome.go` (`CardShadows`) and the `CanvasFlight` frame in
`native/nativeui/workbench/framework/shell/app_layout.go`.

## Intent

Clicking a card was a cut: the overview vanished and the note page was simply
there. The card is already a piece of the note's paper, so the transition reads
that sheet **unfolding into the page** — the clicked rect travels to the
editor's paper, the overview recedes around it, and the note's ink settles onto
the page once it has arrived. The two views are connected by one surface
instead of being crossfaded.

The transition is **purely visual**. `homeVisible`, the tab, focus, history,
autosave and restore are all final on the click, as before. No interaction
waits for it, and nothing about the opened document depends on the animation
finishing.

## Timeline

| t | What moves |
| --- | --- |
| **0 ms** | The click has already opened the tab and hidden the overview. The sheet starts exactly on the clicked card's rect (radius 14 on a grid card, 12 on a list row) at alpha 0, so the card still shows whole. The tab strip is already the note's. |
| **60 ms** | The sheet is opaque paper (the 70 ms `EaseOut` fade is all but done); the card's preview dissolved under it instead of vanishing on the click. The overview is about 60 % faded. Every sheet edge is strictly between the card and the page. |
| **180 ms** | The sheet is almost the page: its corner radii are almost the target's, and in flat mode its hairline and shadows have begun to thin out. The overview is gone; whatever surrounds the sheet is the canvas. |
| **210 ms** | The sheet lands exactly on the shell's page. The canvas stops painting bare and the real card paper (border, shadow, band) takes over **on the same rect**, so the hand-off frame is pixel-identical. |
| **300 ms** | The note's content finished fading in (from 210 ms, `EaseOut`) and settled from 0.994 to 1 (a thousandth smaller, `EaseInOut`). The transition's state is gone: the frame is the ordinary note page. |

The continuous windows are `SheetFadeDuration` 0–70 ms and `HomeFadeDuration`
0–150 ms. The whole move is **300 ms**: `FlightDuration` 210 ms +
`LandingDuration` 90 ms. It is sampled from the clock (`c.Now()`), never
stepped, so a missed frame moves the sheet further instead of lengthening the
move.

## Geometry

`content` is the window less the sidebar's **visible** width — the shell's
content pane, never the window. From it the shell derives the page it paints
(`shell.CanvasPaper`), and the transition trims the page to the part the tab
strip and the document header do not own:

| Canvas | Page (`CanvasPaper`) | Sheet target | Corner radii there |
| --- | --- | --- | --- |
| Editor card, strip inside the card | `content` inset `CanvasInset` (8), radius 10 | paper moved below the 44 DIP strip and its 1 DIP hairline | 0, 0, 10, 10 |
| Editor card, strip on the canvas | same | the whole card paper | 10, 10, 10, 10 |
| Flat, strip on the page | `content` | `content` below the 44 DIP strip | 0, 0, 0, 0 |
| Flat, chrome strip above the page | `content` below the 44 DIP chrome strip | that paper below the 44 DIP document header | 0, 0, 0, 0 |

With `p = EaseInOut(elapsed / 210 ms)`, each edge moves independently:

```
sheet.X = anchor.X + (target.X - anchor.X) · p      (same for Y, W, H)
radiusᵢ = anchor.Radius + (target.Radiusᵢ - anchor.Radius) · p
```

The anchor is captured from the card's `ui.Handle` at click time — the rect the
frame that drew the card committed in window DIPs, with the radius the sheet
showed (`vaulthome.Action.Anchor` / `AnchorRadius`). It is never the pointer,
the title's text box or the window.

The target is recomputed **every frame** from `c.Size()` and the sidebar's
visible width, so a resize or a sidebar slide mid-flight retargets the sheet; it
always lands on the page the canvas was actually laid out in. The overlay
recomputes the rect once more after the shell has settled the panel's width for
the frame, so the landing rect cannot lag the page by one frame.

## Layers

Bottom to top:

1. **The shell's canvas, bare.** While `Frame.CanvasFlight` is set it paints no
   card paper, border or shadow (the card keeps the 1 DIP its hairline took, so
   the strip does not step). The strip's band and, in flat mode, the paper
   column are tinted from the canvas colour to the page's with
   `CanvasFlightProgress`; at the landing frame they are already the page's
   colour.
2. **The note's content**, laid out at its final rect from the first flight
   frame (so focus, caret restore and typing work during it), painted at
   opacity 0 until the landing.
3. **The transition overlay**: the receding overview first, drawn from the same
   live view model and `GridState` the click came from (`IgnoreInput`, so the
   tab strip, sidebar and the note itself stay interactive), then the sheet —
   `theme.Paper`, a 1 DIP `CardBorder`, `theme.CardShadows`, the interpolated
   radii and alpha, in an absolute box below every modal.
4. The normal note page, from the landing frame on.

## Tokens

- Paper `theme.Paper`, hairline `theme.CardBorder`, the two shadows in
  `theme.CardShadows` — the same material as `theme.DressCard`, so the sheet,
  the overview card and the editor card are one paper. Dark mode follows the
  theme throughout; no colour is hard-coded.
- Radius follows size, as the house rule says: 14 for grid cards, 12 for list
  rows, 10 for the editor card, 0 for the flush page. The sheet interpolates
  between them per corner.
- In flat mode the sheet fades its hairline and shadows to nothing over the
  last 18 % of the travel (`sheetEdgeAt`), because a flush page casts and
  draws neither; in card mode they stay, because the page it lands on has them.

## Interruption and fallback

The state is *derived* every frame before anything is built, and the app's
`homeReveal` is dropped whenever the frame no longer belongs to it:

- `homeVisible` (Home pill, collection row, closing the last tab), a different
  document (`documentPath()` no longer the opened one: another tab, the
  sidebar, the palette, history), or `ReduceMotion` became true → the sheet is
  retired before that frame is drawn. The view is simply the new state. No
  overlay, no lost click, no ghost frame.
- A second press on the same card before the frame that hides the overview
  keeps the sheet already flying rather than restarting it.
- A resize or sidebar change mid-flight retargets (above); the flight still
  finishes on the new page.
- No geometry (an unmeasured card, a zero-sized pane, a window too small for a
  page) or `Preferences.ReduceMotion` at the click: `beginHomeReveal` returns
  and the switch is instant. `paperflight.At` also refuses to run without an
  anchor or target, so a stale flight can never draw.

Opening a note that is already the shown one, or any navigation that does not
change the document, leaves no transition; a note opened from the tree or a tab
during a flight is the instant switch.

## Input

The transition never takes input. Both overlay elements are `IgnoreInput`, so
the tab strip, the sidebar, the note itself and the window's shortcuts are
live from the first frame; the note is already focused, so typing works during
the flight. The receding overview is inert: its cards cannot be pressed while
the sheet is in the air (there is no second card open to aim at), and once the
click's frame has run the overview is no longer the view anyway. Any of those
other surfaces choosing something else retires the flight on the next frame.

## Known limits

- The sheet has no top hairline at its landing rect (it stops under the tab
  band, where the page has no hairline). The card's own hairline reappears one
  pixel above it on the hand-off frame; at 1 DIP this is invisible in normal
  reading, but it is the one edge the sheet cannot match.
- The overview is redrawn each flight frame rather than copied. It uses the
  same caches and windowed band as the resting overview, so the cost is the
  overview's own, but a texture snapshot would still be cheaper. The toolkit
  exposes no such snapshot to application code.
- The note is laid out at its final rect for the whole flight (so focus, caret
  restore and typing are live) while it is painted at opacity 0. Its shaping
  cost is paid a few frames earlier than before.
- In flat mode the chrome/header bands are tinted with the flight's progress;
  the tab strip's own overflow-fade surface is not part of that tint, which can
  show as a one-DIP seam where an overflowing strip fades.
- The overview only exists in the first window, so the transition is
  first-window only, as the home view itself is.

## Performance

- The receding overview is **not** a snapshot and **not** a second build: the
  canvas stops building the overview and the overlay builds it once per frame
  through the existing `GridState` — cached masonry, revision-keyed cards and
  the same visible-band culling the 10k-note perf gates cover
  (`vaulthome/perf_gate_test.go`). Its cost is the resting overview's cost, not
  a full-collection rebuild.
- The note is laid out once per frame at its final rect, which is the cost the
  page has after the transition anyway; at opacity 0 its paint is skipped
  until the landing.
- The transition adds two absolutely positioned boxes (overview copy and
  sheet). There is no blur, no texture copy and no per-frame re-layout of the
  home beyond what the overview does at rest. At 120 Hz a flight is ~13 frames.

## Rejected alternatives

- **Plain crossfade.** Cheap and seamless, but it says "two pages swapped", not
  "this card became that page" — the whole point of the transition.
- **Whole-page zoom (scale the editor from the card).** The note's text would
  scale for 300 ms (soft, large type), the page would move as one rigid
  rectangle, and the reader is told "the page is smaller", not "the sheet
  unfolded". It also needs the editor laid out and scaled every frame, which
  regresses text quality.
- **Animating the shell card's rect.** The shell lays the card out for the
  final pane; moving it would drag the tab strip and the whole editor with it,
  and the strip must not move on this click.
- **Keeping the overview in the canvas under a fade.** The overview is drawn on
  the canvas (no card paper) while the editor canvas is inside the card, so the
  pane insets differ by 8–9 DIP: the overview would pop on the click frame. It
  also means the card paper is painted from frame one, so the sheet has nothing
  to expand over.
- **MyGo's `ElementTransition` `Match`/`Fly`.** It flies a copy of the whole
  matched element (the editor card), which is the zoom above, and needs the
  note built in the frame before the click.
- **A raster snapshot of the overview.** The toolkit exposes no snapshot of a
  built subtree to application code; the Exit transition's copy is internal and
  is not retained across the shell's canvas-swap in this app. Redrawing through
  the caches keeps the same asymptotic cost the overview already pays.

## Tests

- `native/nativeui/workbench/framework/paperflight/flight_test.go` — the
  timeline: starts on the card, strictly inside both rects halfway, lands
  exactly on the target, retargets, falls back without geometry.
- `native/nativeui/workbench/features/vaulthome/anchor_test.go` — a click
  records the whole card's rect and radius for a grid card and a list row.
- `native/nativeui/home_reveal_test.go` — the integration contract on the real
  window: state immediate, the paper growing (geometry and pixels), the plain
  note page at the end, the reduced-motion fallback, a tab change during the
  flight leaving a clean final frame, and a resize mid-flight retargeting.
- `native/nativeui/workbench/framework/shell/canvas_paper_test.go` — the page
  rect the shell paints for each canvas style.
- `native/nativeui/home_reveal_capture_test.go` — headless frames at 0/105/190
  ms and after landing, in both appearances, gated by `HOME_REVEAL_CAPTURE`.

```
cd native
HOME_REVEAL_CAPTURE=../docs/images/home-card-transition \
  go test ./nativeui -run TestCaptureHomeCardTransition
```
