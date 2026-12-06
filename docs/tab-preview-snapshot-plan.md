# Tab preview: a snapshot of the real page

Status: feasibility answered, implemented and measured on `lab/tab-preview-snapshot`
(`42c629d4` + the implementation commits); the numbers are at the end.

## The question

Can the tab hover preview show the page's *real* render, scaled, instead of a
second miniature composition? Three routes were checked against the toolkit
(`github.com/wheregrassdreams/mygo v0.10.0-muse.4`, the `muse/v0.10.0` branch of
the fork) and against the editor's own renderer.

## A. Capture the page's already-rendered layer

**Not exposed.** There is no app-facing API that reads an element's or a
window's already-painted layer back as a bitmap or texture.

- `ui.Cache()` (`ui/cache.go`) is the closest thing: it makes an element paint
  into a GPU layer and keeps it while the subtree's scene does not change. It
  deliberately exposes no bitmap, pixels or texture — `keptLayer` is internal
  and `Cache()` returns the element, not the layer. It is a repaint optimisation,
  not a capture.
- `internal/gpu/{metal,d3d11,gl}/offscreen.go` has `RenderOffscreen` /
  `NewOffscreen`, but those are **internal** packages: the application cannot
  import them. They exist for renderer tests.
- The CPU renderer keeps pixels in `scene.Image`, again internal.

So "grab the layer the page already painted" is not an API we can call. A
readback would also be the wrong cost: it would stall the GPU and copy a
page-sized buffer on the UI thread.

What *does* exist is `ui.Canvas`, a render-to-texture surface open to apps:

```go
cv := ui.NewCanvas(w, h)          // w×h pixels
cv.Draw(p, func(cp *ui.Painter) { // during a frame, with a real painter
    // paint with cp
})
p.Image(cv.Bitmap(), r, ui.FillBox) // anywhere a bitmap shows
```

- It captures **what you paint into it**, not an existing layer's pixels.
- It is **on demand**: `Draw` clears and repaints the canvas; frames that only
  show `Bitmap()` cost one image. A canvas keeps its texture until drawn again.
- Its pixels are its own units; the canvas painter has scale 1, so the caller
  chooses the resolution and the transform.
- It runs on the **UI/main thread**, synchronously inside paint. The GPU upload
  happens before the frame is presented; there is no CPU readback.
- It is already the editor's own snapshot mechanism: the block-drag ghost
  (`nativeui/workbench/features/editor/block_drag.go`, `blockGhostSnapshot`)
  and the table-band ghost (`table_ghost.go`) paint a detached `render.Frame`
  into a `ui.Canvas` once and show its bitmap while it moves.

**Verdict: A as literally stated is impossible; A′ — paint the page's real,
detached render frame into a `ui.Canvas` once and show that bitmap — is
possible and is already proven in this codebase.**

## B. Render the same page view at a transform

**Supported.** A page frame can be painted through a scale:

- `ui.Painter.Transform(t, ox, oy, fn)` (`ui/transform.go`) applies a
  `ui.Scaling(k, k)` to everything `fn` paints, around an origin. It nests and
  does not change layout.
- `ui/rasterscale.go` makes text and kept layers under a scaling transform
  rasterize at the scale they show at, rather than at the window scale and then
  stretched. That is what keeps a 0.36× page readable instead of blurry.
- An element-level `Scale` has the same property: children keep their own
  layout, only paint is transformed.

The page's own machinery:
- The editor's visible blocks are already laid out (`layoutIfNeeded`) at the
  page's column and scroll; a preview of a tab that has been shown reuses that
  layout. No second composition of blocks is needed.
- Virtualisation is a layout concern, not a paint concern: the preview asks for
  one visible band (`paintVisibleSpan`) around the tab's own scroll. It does not
  drive a second editable view, caret, IME or scroll state. The only state
  driven twice is the read-only frame build (one visible-band pass), once per
  cache miss.
- For a tab whose pane was never built, there is no live layout. The honest
  fallback is one detached `editor.Editor` of the page at the standard reading
  column, laid out once and cached — still the page's renderer, not a
  per-block miniature.

**Verdict: B works, and the cheapest correct form is B inside A′: build the
page's existing `render.Frame` and paint it into a `ui.Canvas` through
`Scaling(k)`, then show the canvas bitmap.**

## C. Neither

Not the answer: `ui.Canvas` + `render.Paint` is available, and the editor
already uses it for the drag ghosts. The only thing that is not available is
reading back a layer the toolkit painted, which is not needed.

## Chosen route

**A′ + B: the card shows a `ui.Canvas` holding the page's real
`render.Frame`, painted at the card's pixel size through a scale transform.**

1. On the frame the card opens (and on a cache miss), the page's editor builds
   the same detached frame its own `paint` builds (`editorRenderScratch` →
   `render.Frame`), with the tab's own scroll and its own column width. Caret,
   selection, search/vim marks, block chrome, grips and scrollbars are omitted;
   blocks, tables, images, math, diagrams and callouts are exactly the page's.
2. The frame is painted into a `ui.Canvas` of `innerW×innerH × displayScale`
   pixels under `ui.Scaling(k)`, where `k = canvasPixels / pageColumn`. Text
   rasterizes at the shown size (`rasterscale.go`), so the snapshot is as sharp
   as the card can show.
3. The card draws the canvas bitmap 1:1 into its inner rect. Its aspect is the
   page's by construction (`pageHeight = innerH / k`).
4. A cache keyed by `(tab/document revision, scroll, card inner size, display
   scale, appearance/font, page column)` decides hit or miss. The canvas is
   reused only when the key matches; one card shows one canvas, and
   `tabPreviewSnapshots` keeps the tab under the pointer plus the three it left
   (LRU, `tabPreviewSnapshotLimit = 4`), so returning to a recent tab is one
   image draw. A miss redraws the canvas; a hit is one image draw.
5. The card's surface, hairline/lift, title row, fullscreen control and
   position/anchor are unchanged: only the miniature inside the mat is
   replaced.

### What actually landed

- `editor.buildPageFrame(p, r, top, bottom, viewport, preview)` — the frame
  builder extracted from `paint`, with the editor's chrome (caret, selection,
  search/vim marks, fold chevrons, block bars, grips, scrollbars) gated on
  `preview`.
- `editor.Editor.DrawPreview(p, theme, scroll, width, canvas) bool` and
  `PreviewWidth() float32` — the page's own frame painted into a canvas through
  `ui.Scaling(k)`, with the editor's live scroll/width saved and restored around
  the capture.
- `surface.PreviewCommands` — the narrow port the app asks a pane through; it
  exposes no editor type, caret or document state.
- `nativeui`: `refreshTabPreviewSnapshot` (key, stat-based file revision,
  detached page for a tab with no pane), `captureTabPreview` (inside the card's
  paint, only on a pending key), `tabPreviewSnapshots` (bounded LRU of
  canvases), `tabPreviewSourceRev`, `tabPreviewFileRev`.


### What the snapshot contains

- The page's reading column at its real width, at the tab's scroll: headings,
  paragraphs with their real line breaks, tables (real cells and borders),
  pictures at the page's image box, code panels, callouts, math and diagrams.
- The page's light/dark paper and Markdown colours, because the editor's look is
  applied before the frame is built.
- It does **not** contain the page's metadata/header row, the window chrome, the
  caret, selection, search highlights or the scrollbar. Those are editor/shell
  chrome, not the page's content; the card has its own chrome.

### Cost

- Capture is one visible-band frame build plus one canvas paint. It is
  synchronous on the UI thread, only on a cache miss, never per frame.
- Memory is the canvas texture, `innerW·s × innerH·s × 4` bytes. At the shipped
  285×230 card (267×212 inner) that is 221 KB at 1× and 884 KB at 2×. A bounded
  cache of four is at most 884 KB (1×) / 3.4 MB (2×).
- Invalidation: document revision (an unsaved keystroke, or a file's stat for a
  tab with no pane), scroll offset, card size, display scale, appearance
  (dark/light and font), page column width.
- Time to first pixel: the close is not blocked. The card's opening frame is the
  frame the capture lands in — the canvas does not exist before it — so the
  card's first pixels arrive after one capture; on later frames (a scroll, an
  edit, an appearance change) the previous canvas stays on screen until the new
  one replaces it. Measured numbers below.

### What is still approximated

- The snapshot is the page's **reading column**, not its outer window/pane
  margins. That is deliberate: the card has a fixed width and the type must stay
  readable; the column is the page's own measure.
- A tab whose pane was never built has no live editor. It gets a detached editor
  laid out at the standard page column (the same renderer and options); the
  pane's own narrow width, if it would have been narrower, is not known. The
  file is stat'ed on each hover frame and read only when its modified time or
  size changed.
- Content whose image/decode/math is still loading shows the editor's loading
  placeholder in the snapshot; the editor's own async image callback invalidates
  the card, which recaptures on the next key change.
- The page's metadata row is not part of the frame; the card keeps its own
  title row instead.

## Measurements

`go test ./nativeui/ -run TestTabPreviewSnapshotCost -v` on this machine
(2026-12-06, headless `ui.Tester`, software rasterizer; an 80-paragraph note,
267×212 inner card):

| what | cost |
| --- | --- |
| opening frame, 1× (cold layout + first canvas) | 19–28 ms, of which `DrawPreview` 1.7–7.8 ms |
| warm miss (same page, scrolled), `DrawPreview` | 0.34–0.51 ms |
| 2× capture, `DrawPreview` | 1.6–3.4 ms |
| hit frame (one image draw, no page) | 3–8 µs |
| canvas at 1× / 2× | 221 KB / 884 KB |
| cache bound | 4 entries, ≤ 3.4 MB at 2× |

The frame cost above the `DrawPreview` call is the headless renderer rasterizing
the canvas scene and the page's text at the preview scale for the first time
(glyph/texture caches); the Metal path was not measured in CI. `ui.Canvas.Draw`
defers the canvas's own rasterization to the frame's renderer, so a "frame" and
a "capture" are two different numbers.


## Tests

- `editor.TestDrawPreviewPaintsThePagesOwnFrame` — the page's own frame reaches
  the canvas (text and table pixels).
- `nativeui.TestTabPreviewIsThePagesOwnFrame` — the card's ink is the page's, a
  scroll changes it, and the card holds no page text as elements (the old
  miniature path is gone, not merely unused).
- `nativeui.TestTabPreviewSnapshotCache` — hit paints nothing; revision, scroll,
  appearance and display scale each miss; the canvas is the card at the scale.
- `nativeui.TestTabPreviewSnapshotFollowsAFileOnDisk` — a tab with no pane is
  read once, follows the file's stat, and recaptures on an edit.
- `nativeui.TestTabPreviewSnapshotsKeepTheRecentPagesOnly` — the LRU bound and
  its order.
- `nativeui.TestTabPreviewCardSizeIsPinned` — the snapshot's aspect is the
  card's, and the page's visible height follows from the column.
- `nativeui.TestTabPreviewSnapshotFromTheLivePane` — a background tab is
  captured from its own live pane at its own column and scroll.
- `nativeui.TestCaptureTabPreviewSnapshot` (`TAB_PREVIEW_CAPTURE=dir`) — writes
  the card beside the real page at 2× in both appearances for a table note, a
  picture note and a long note scrolled halfway.

