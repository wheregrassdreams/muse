# The home card's sheet unfolding into the note page

A design note for the transition that opens a note from a collection home. It is
implemented in `native/nativeui/workbench/framework/paperflight` (timeline and
geometry), `native/nativeui/home_reveal.go` (the app's state and the two
layers), `native/nativeui/workbench/framework/motion` (`Progress`, the house
integrator tuned for a 0..1 value), `native/theme/chrome.go` (`CardShadows`) and
the `CanvasFlight` frame in
`native/nativeui/workbench/framework/shell/app_layout.go`.

## Intent

Clicking a card used to be a cut: the overview vanished and the note page was
simply there. Now the clicked card's paper unfolds into the page, **with the
note already on it**: the note's own page, at its final layout, is mapped onto
the growing sheet and becomes the page as the sheet lands. The overview recedes
behind both.

The transition is **purely visual**. `homeVisible`, the tab, focus, history,
autosave and restore are all final on the click. No interaction waits for it,
and the note is interactive (typing, shortcuts) from the first frame.

## Timeline

| t | What moves |
| --- | --- |
| **0 ms** | The click has already opened the tab and hidden the overview. The paper starts exactly on the clicked card's rect (radius 14 on a grid card, 12 on a list row); the note's page is mapped into that same rect and fades in with the paper over 32 ms. The tab strip is already the note's. |
| **45 ms** | The spring is most of the way to the page (~81 %). The paper and the note are both clearly between the card and the page, the note's ink is up, and the overview is almost gone (its own cards are still fading above the sheet). |
| **105 ms** | The sheet is nearly the page (~99 %) with the note at nearly its size; the overview is gone. The remaining travel is the spring's soft tail. |
| **150 ms** | The sheet lands **exactly** on the shell's page: the canvas stops painting bare and the real card paper, border and shadow take over on the same rect; the note's mapping is the identity. The hand-off frame is the plain note page. |
| **162 ms** | The short landing guard ends and the transition's state is gone. Nothing was faded out at the landing: the ink has been on the paper since early in the flight. |

The move is **162 ms**: `FlightDuration` 150 ms (the spring's cap and exact
snap) + `LandingDuration` 12 ms. The overview recedes over
`HomeFadeDuration` 75 ms, the paper and its ink appear over
`SheetFadeDuration` 32 ms. It is sampled from the clock, never stepped.

## The spring, and why not a tween

The progress is one 0..1 scalar: the paper's rect, its four corner radii and
the note's content rect all read it, so no edge can arrive on its own. It is
driven by `motion.Progress`, the house semi-implicit integrator with its own
tuning:

- `Response` **115 ms**, `Damping` **1.0** — critically damped, so the sheet
  cannot pass the page's edge.
- an initial velocity of **0.5 ω**, the click's push: a critically damped
  spring from rest spends its first frames barely moving, which is what makes a
  click feel late. With the push, the progress is ~48 % at 20 ms, 90 % at
  ~60 ms and 99 % at ~110 ms.
- it is capped at `FlightDuration` 150 ms. The spring is within a pixel by
  then; the cap snaps the progress to exactly 1 and the app also snaps the
  drawing once both rects are within 2 DIPs, so the total never drifts and the
  landing frame is exact.

Measured against the fallback fixed ease-out (`ui.EaseOut` over the same
150 ms, no momentum), the curves meet at the same landing and the same total:

| t | spring (115/1.0, push) | ease-out |
| --- | --- | --- |
| 20 ms | 0.48 | 0.35 |
| 45 ms | 0.81 | 0.66 |
| 60 ms | 0.90 | 0.78 |
| 105 ms | 0.99 | 0.97 |
| 150 ms | 1 (snap) | 1 |

The spring leaves the click earlier and spends its remaining time in the soft
tail instead of a constant-speed approach. It is the default
(`paperflight.Begin`); `BeginEaseOut` keeps the same geometry and clock for
comparison and as the fallback if a platform's frame pacing ever makes the
spring's tail read as a hang.

## Geometry

`content` is the window less the sidebar's **visible** width — the shell's
content pane, never the window. From it the shell derives the page it paints
(`shell.CanvasPaper`), and the transition derives the paper (the page's sheet
below the strip) and the note's page (the canvas rect itself):

| Canvas | Paper target | Page (the note's own rect) | Corner radii |
| --- | --- | --- | --- |
| Editor card, strip inside | card paper below the 44 DIP band and its 1 DIP hairline | paper inset 1 DIP left/right/bottom | 0, 0, 10, 10 |
| Editor card, strip on the canvas | the whole card paper | paper inset 1 DIP on every side | 10, 10, 10, 10 |
| Flat, strip on the page | below the 44 DIP strip | the same rect | 0, 0, 0, 0 |
| Flat, chrome strip above the page | below the 44 DIP chrome strip and the document header | the same rect | 0, 0, 0, 0 |

With one progress `p` (the spring or the ease-out):

```
paper   = lerp(anchor, paperTarget, p)     each of X, Y, W, H
radiusᵢ = anchor.Radius + (target.Radiusᵢ - anchor.Radius) · p
content = lerp(anchor, pageTarget, p)      the note's own page, mapped
```

The anchor is the clicked card's committed rect in window DIPs, read from a
`ui.Handle` at click time (`vaulthome.Action.Anchor` / `AnchorRadius`) — never
the pointer, the title's text box or the window.

The target is recomputed **every frame** from `c.Size()` and the sidebar's
visible width, and again in the canvas once the shell has settled the panel's
width for the frame. The note's page rect is also the origin of the canvas'
coordinate space, so at `p = 1` its mapping is the identity and the next frame
is the ordinary page.

## Layers

Bottom to top:

1. **The shell's canvas, bare.** While `Frame.CanvasFlight` is set the shell
   paints no card paper, border or shadow (the card keeps the 1 DIP its
   hairline took, so the strip does not step). The strip's band and, in flat
   mode, the paper column are tinted from the canvas colour to the page's with
   `CanvasFlightProgress`; at the landing frame they are already the page's.
2. **The paper sheet**, inside the canvas: an absolute box at the current paper
   rect, `theme.Paper`, a 1 DIP `CardBorder`, `theme.CardShadows`, the
   interpolated radii, in flat mode fading its edge and shadow out over the
   last stretch.
3. **The note**, inside the canvas, above the paper: the real workspace,
   rendered **once** at its final page size and mapped by a transform — the
   box is placed at the content rect and scaled by
   `content.W/page.W` × `content.H/page.H`, clipped to the content rect. The
   layout never changes on the way, so text is not reshaped; only its paint is
   scaled. Hit testing goes through the toolkit's existing transform path, and
   keyboard input is unaffected.
4. **The overview receding**, in the window overlay: the same live view model
   and `GridState` the click came from, faded and scaled to 0.985, inert. It is
   drawn *above* the canvas, so its cards stay above the sheet until they fade,
   while its transparent page lets the growing sheet and its ink show through.
5. The normal note page, from the landing frame on.

## Tokens

- Paper `theme.Paper`, hairline `theme.CardBorder`, the two shadows in
  `theme.CardShadows` — the same material as `theme.DressCard`, so the sheet,
  the overview card and the editor card are one paper. Dark mode follows the
  theme throughout; no colour is hard-coded.
- Radius follows size, as the house rule says: 14 for grid cards, 12 for list
  rows, 10 for the editor card, 0 for the flush page; interpolated per corner.
- The note's ink is the editor's own; nothing is recoloured or blurred.

## Input and interruption

The transition never takes input from the note: the paper is `IgnoreInput` and
the note inside the canvas keeps the keyboard and the pointer from the first
frame. The receding overview is inert, so no second card can be opened
mid-flight; the tab strip and the sidebar stay interactive.

The note still opens on the **release**, as it did before. The card's press
feedback had to go, though: `previewcard` washes a pressed paper card with
`theme.SidebarSelected` over the paper, which darkened the sheet on the frame
before the flight and read as a flash at the start of the transition. The
overview sets the new `previewcard.ViewModel.NoPressWash` on its cards, and the
list row drops its pressed background too (hover keeps its hairline). The wash
stays the default for every other surface — the hover popover, the tab preview
— so nothing else changes. A held card is the paper it was, and the flight's
first frame is the overview the press began on.

The state is *derived* every frame before anything is built, and is dropped
whenever the frame no longer belongs to it:

- `homeVisible` (Home pill, collection row, closing the last tab), a different
  document (`documentPath()`), or `ReduceMotion` became true → the sheet is
  retired before that frame is drawn; the view is simply the new state.
- A second press on the same card before the frame that hides the overview
  keeps the sheet already flying.
- A resize or sidebar change mid-flight moves the page the progress is aimed
  at; the progress keeps going from where it was (it never restarts), and the
  snap lands on the new page.
- No geometry (unmeasured card, zero-sized pane, window too small for a page)
  or `Preferences.ReduceMotion` at the click: the note opens instantly.

## Performance

- The note is rendered **once per frame at its final layout**, as the page is
  after the transition; only the paint is transformed. No second shaping, no
  second workspace.
- The overview is not snapshotted and not rebuilt twice: the canvas stops
  building it, and the overlay builds it through the existing `GridState` —
  cached masonry, revision-keyed cards and the same windowed culling the
  10k-note perf gates cover. Its cost is the resting overview's.
- The transition adds one absolute paper box and one clipping transform inside
  the canvas. No blur, no texture copy, no extra editor pass. At 120 Hz the
  flight is ~18 frames.

## Known limits

- The progress spring is one scalar, so an *instant* retarget changes the
  sheet's position by the target's delta immediately (scaled by `1-p`); the
  spring carries its velocity in progress, not per-axis momentum. The retargets
  that happen in practice — a window drag, a sidebar slide — move the page
  continuously, and the sheet follows them. A rect spring would carry per-axis
  momentum and is the natural follow-up if a jump ever shows.
- The note's clip is rectangular inside a paper with rounded corners. The note's
  own page padding leaves the corners empty, and the shell's card clips the
  final frame anyway; a note that painted its very corner would show it.
- In flat mode the chrome/header bands are tinted with the progress; the tab
  strip's own overflow-fade surface is not part of that tint.
- The overview only exists in the first window, so the transition is
  first-window only.
- The headless tester on a host without text shaping paints no glyphs (all its
  frames say so); the ink test proves the environment can draw a page before it
  asserts ink, and skips where it cannot. The Windows build shows the text.

## Tests

- `native/nativeui/workbench/framework/paperflight/flight_test.go` — the
  timeline and the spring: eager start, strictly between at 60 ms, exact snap
  at 150 ms, no overshoot, retarget without restart, both curves landing on the
  same page.
- `native/nativeui/workbench/framework/motion/progress_test.go` — the progress
  integrator lands on 1 (not 5 % early), never passes it, and the click's push
  is real.
- `native/nativeui/workbench/features/vaulthome/anchor_test.go` — a click
  records the whole card's rect and radius for a grid card and a list row.
- `native/nativeui/workbench/features/vaulthome/press_test.go` and
  `previewcard/press_test.go` — pressing a home card (grid and list) changes
  no paper pixel, the wash is still the default elsewhere, and the note still
  opens on the release.
- `native/nativeui/home_reveal_test.go` — the integration contract on the real
  window: state immediate, no flash on the click frame, the paper and the note
  both between the card and the page one frame in with the ink up, the exact plain
  page at the end, the reduced-motion fallback, a tab change and Home during
  the flight leaving a clean final frame, a resize retargeting, a double press
  opening one tab, and a pixel sample of the ink where the host can shape text.
- `native/nativeui/workbench/framework/shell/canvas_paper_test.go` — the page
  rect the shell paints for each canvas style.
- `native/nativeui/home_reveal_capture_test.go` — headless frames at 0/45/105
  ms and after landing, in both appearances, gated by `HOME_REVEAL_CAPTURE`:

```
cd native
HOME_REVEAL_CAPTURE=../docs/images/home-card-transition \
  go test ./nativeui -run TestCaptureHomeCardTransition
```

## Rejected alternatives

- **Keeping a blank sheet and fading the note in at the landing.** It was the
  first version and it breaks the continuity: for ~150 ms the sheet carries no
  information, so the reader sees two disconnected states. The note is now
  mapped onto the sheet from the first frame.
- **A plain crossfade.** Cheap, but it says "two pages swapped", not "this card
  became that page".
- **Whole-page zoom.** The note would scale from the click with its text soft
  for the whole move, and the page would move as one rigid rectangle instead of
  paper unfolding.
- **Animating the shell card's rect.** The shell lays the card out for the
  final pane; moving it would drag the tab strip and the whole editor.
- **Drawing the sheet in the overlay above the overview.** The note's canvas is
  below the overlay, so an opaque sheet there would cover the ink; a
  transparent one would only read as a haze.
- **MyGo's `ElementTransition` `Match`/`Fly`.** It flies a copy of the whole
  editor card (the zoom above) and needs the note built in the frame before the
  click.
- **A raster snapshot of the overview.** The toolkit exposes no snapshot of a
  built subtree to application code; redrawing through the caches keeps the
  overview's own cost.
