# Handover: the tab preview is a snapshot of the real page

Branch `lab/tab-preview-snapshot` · worktree `muse-tab-preview-snapshot-20261206`
Written 2026-12-06 by the agent that finished the implementation, then stopped
on request (no tests, no builds after that point).

## 1. State

- Last code commits: `c9d09142 feat(tabs): the hover card is the page's own
  snapshot`, `11ead1a1 feat(editor): build the page's frame once for a
  preview`; the plan they implement is `42c629d4 docs(tabs): answer whether the
  tab preview can snapshot the real page`.
- This file and the three doc updates (`docs/tab-preview-snapshot-plan.md`,
  `docs/visual-consistency-log.md`, `docs/visual-backlog.md` §5.1) are the last
  commit; after it the tree is clean. **Nothing was pushed.**
- Compiles (verified at `c9d09142`, before the stop): `go build ./...`,
  `go build -tags fontlab,stylelab ./...`, `go build ./cmd/muse-native` — all
  three passed. A stray `native/muse-native` binary from that build was removed.
- **Route the plan chose: A′ + B, not a layer capture.** Route A ("grab the
  page's already-painted layer") is impossible from the app: `ui.Cache` keeps a
  layer but exposes no bitmap, and `internal/gpu` is not importable. The plan
  chose: build the page's own detached `render.Frame`, paint it once into a
  `ui.Canvas` through `ui.Scaling(k)`, show the canvas bitmap in the card.
- **The code matches it.** `Editor.paint` now calls the extracted
  `buildPageFrame(..., preview=false)`; `Editor.DrawPreview` calls the same
  builder with `preview=true` and paints the frame into the canvas; the card
  shows the bitmap. There is no second miniature.

## 2. Done

### The path

1. `App.updateTabPreview` → `refreshTabPreviewSnapshot(c, st, tabID, path)` on
   every hover frame. It reads the tab's live pane (`tabPreviewLivePane`), its
   column (`PreviewWidth` via `surface.PreviewCommands`), the card's inner box
   and the theme, builds the key, and requests a capture only if the key
   differs — **never draws there**.
2. `renderTabPreviewCard`'s `Draw` callback calls `captureTabPreview(p, st)`.
   On a pending key it (re)creates the canvas at `innerW×innerH×p.Scale()` and
   calls `Editor.DrawPreview(p, theme, scroll, column, canvas)`.
3. `DrawPreview` saves the editor's `scroll.Y/colW/colX/viewH`, sets the tab's
   scroll and the page column, lays out, builds the page frame for
   `scroll..scroll+pageH`, paints it into the canvas under `Scaling(k)` where
   `k = canvasPixels / pageColumn`, then restores the editor and invalidates its
   layout (`leavesLaid=false; laidKey=laid{}`).
4. The card draws `canvas.Bitmap()` 1:1 into the inner rect, or three quiet
   skeleton bars when there is no canvas yet.

`buildPageFrame(..., preview=true)` leaves out: caret, selection, search and vim
highlights, yank washes, fold chevrons, block row backgrounds/bars, table
structure selection, image-row markers, grips and scrollbars.

### Cache key and bounds

`tabPreviewSnapshotKey{ tabID, path, rev, scroll, width, height, scale, dark,
font, column }`. `match` ignores `scale`; the paint separately compares
`key.scale != p.Scale()` so a monitor change recaptures instead of stretching.

- `rev` for a live pane: FNV-1a of the pane's buffer (`tabPreviewSourceRev`), so
  an unsaved keystroke is a miss.
- `rev` for a tab with no pane: the file's `mtime.UnixNano():size`
  (`tabPreviewFileRev`), so the note is read and laid out only when it changed.
  A detached `editor.Editor` is kept per card/entry for that tab.
- `tabPreviewSnapshots` on `App`: LRU of `tabPreviewSnapshotLimit = 4`
  canvases, newest last; `get` marks recent, `put` replaces and evicts the
  front; `bytes()` is `w*h*4` per entry.
- `tabPreviewSnapshotBuilds` (package counter) is the observable a test uses to
  prove a hit painted nothing.

### Deleted from the miniature path (~186 lines)

- `native/nativeui/tabs_preview_page.go`: 140 deleted — `tabPreviewPage`,
  `refreshTabPreviewPage`, `tabPreviewPageOf`, `renderTabPreviewMiniature`,
  `tabPreviewScale`, `tabPreviewImageTargetWidth`, and the fixed
  `tabPreviewPageColumn/PadX/Width` constants.
- `native/nativeui/tabs_preview.go`: 24 deleted — `stripFrontMatter` and its
  `strings` import.
- `native/nativeui/tabs_preview_image_test.go`: 22 lines, deleted (it tested
  `tabPreviewImageTargetWidth`, which no longer exists).

### What the card still draws itself

Mat fill (`#0B0B0C`), 1 DIP hairline, 8 DIP inset, 12 DIP radius, 16 % shadow,
clipped, near-black in both appearances; the paper rect inside; the canvas
bitmap; the skeleton bars when there is none; the entrance scale/fade, the
position spring and the anchor above the pill; it swallows pointer and wheel.
The note card has **no title row, no eyebrow and no fullscreen control** — that
was already true at `42c629d4` and the mat test pins it ("no title row"). The
picture tab's card still has its caption band (`tabs_preview_picture.go`).

## 3. Not done

- **Async image/decode arrival does not invalidate the snapshot.** The editor's
  `OnAsync` calls `a.invalidate()`, which repaints, but the key (rev/scroll/
  size/appearance) is unchanged, so `refresh` sees a hit and does not recapture.
  A picture that finishes decoding after the capture stays the editor's loading
  placeholder until something else changes. Fix: add an image/decode generation
  or the editor's asset revision to the key.
- **First pixel is the capture frame.** There is no deferred capture: the frame
  the card first opens on performs the capture before drawing the bitmap, so the
  user waits one capture for the card's content. The skeleton is only seen if a
  capture cannot draw at all (no pane yet, no detached page). Headless numbers:
  opening frame 19–28 ms (of which `DrawPreview` 1.7–7.8 ms). If that must be
  under one frame, draw the skeleton on the opening paint and capture on the
  next (`pendingAt` + one-frame guard) — not implemented.
- **No real-GPU measurement.** All numbers are from the headless `ui.Tester`
  software rasterizer (capture 0.34–0.51 ms warm, 1.6–3.4 ms at 2×, hit frame
  3–8 µs, canvas 221 KB at 1× / 884 KB at 2×, cache ≤ 3.4 MB at 2×). The Metal
  window path was never timed.
- **The full-suite comparison against base did not finish.** The suite was
  started and interrupted. Base `42c629d4` was measured: 20 `nativeui` failures
  and ~30 `editor` failures, including six tab-preview tests failing with "the
  card did not open" (`DwellQuickPassAndGrace`, `OneCardTravels`,
  `CardAndTooltipAreAlternatives`, `ShowsTheLiveBuffer`,
  `MirrorsTheTabsOwnScroll`, `PageCache`; the log was at `/tmp/base-fails.txt`
  on the machine that ran it). The rewritten preview tests pass in isolation on
  the branch (`-run 'TestTabPreview|TestAnImageTab'`), so the branch is a subset
  for those, but "failing set matches base" is not proven.
- The image tab's card is still the viewer's own composition, not a page
  snapshot (deliberate: its bytes are not Markdown).
- No coalescing when the page's scroll is animating while the card is open: each
  scroll change is a miss (~0.4 ms warm) on every frame of the glide.
- The cost test asserts shape and logs numbers; it does not assert a wall-clock
  budget.

## 4. Traps

- **Capture timing.** Capture runs on the UI thread inside the card's `Draw`
  callback, under `paintMu`, only when `snapshot.pending != nil`. Do not move it
  into `updateTabPreview` or an event handler: a hover tick must stay cheap.
  `ui.Canvas.Draw` only records; the canvas is rasterized by the frame's
  renderer, so `snapshot.lastCapture` (the call) is much smaller than the frame
  that contains it. `Tester.Frame()` also runs a frame in its constructor — a
  cost test that times `NewTester(...)` will attribute the capture to the wrong
  place (this bit once).
- **The page's scroll state while the card is open.** `DrawPreview` mutates the
  *live* editor's `scroll.Y`, `colW`, `colX` and `viewH` and restores them, then
  clears `laidKey`/`leavesLaid` so the page re-lays out in its own pass. If the
  page paints after the card in the same frame it pays that re-layout; if before,
  it is unaffected. Removing the restore corrupts the live page.
- **Appearance changes.** `dark` and `font` are in the key, so a theme switch
  recaptures. The display scale is compared separately because `match` zeroes
  it. The canvas keeps the old pixels while a new key is pending — that is why
  a scroll/edit/appearance change does not flash blank.
- **Tab changes and panes built later.** On a tab change the card takes the
  cached entry (`get`). If the tab later gains a live pane, `refresh` sets
  `snapshot.detached = nil` and `captureTabPreview` prefers the live pane over a
  detached editor; keep that order. If a capture cannot draw, `pending` is kept
  and the previous canvas stays on screen.
- **File-backed tabs.** `tabPreviewFileRev` is mtime+size; a same-size edit that
  preserves mtime would not invalidate.
- **Tests deleted or rewritten, and why.** The page is pixels now, so tests that
  found text in the card had to change:
  `TestTabPreviewLineBreaksMatchThePage` → `TestTabPreviewIsThePagesOwnFrame`
  (ink pixels; asserts the card has no page text elements at all — that is the
  "miniature is gone" assertion). `TestTabPreviewPageCache` →
  `TestTabPreviewSnapshotCache` plus `TestTabPreviewSnapshotFromTheLivePane`.
  `TestTabPreviewMirrorsTheTabsOwnScroll` and `TestTabPreviewShowsTheLiveBuffer`
  now assert `snapshot.key.scroll` / `snapshot.key.rev` and
  `tabPreviewSnapshotBuilds` instead of `tt.HasText`. `tabs_preview_image_test.go`
  deleted with its function. New: `tabs_preview_capture_test.go` (renders) and
  `tabs_preview_cost_test.go` (measurements + cache bound).

## 5. How to verify

```sh
cd native
go build ./... && go build -tags fontlab,stylelab ./...
go test ./nativeui/ -run 'TestTabPreview|TestAnImageTab' -count=1
go test ./nativeui/ -run TestTabPreviewSnapshotCost -count=1 -v   # prints the numbers
TAB_PREVIEW_CAPTURE=/tmp/tab-preview go test ./nativeui/ \
  -run TestCaptureTabPreviewSnapshot -count=1
```

The last command writes six 2× PNGs — `table-{light,dark}`, `picture-{light,dark}`,
`long-{light,dark}` — each the real page on the left at the note's own scroll
and the card on the right: a note with a table, a note with a picture, and a
long note scrolled halfway. The card's first visible line, line breaks, table
borders, picture box and paper colour match the page; the card's content is a
bitmap, so its text is not in `tt.Texts()`.

For the base comparison: check out `42c629d4` in a second worktree, run
`go test ./nativeui/ ./nativeui/workbench/features/editor/`, and diff the
`--- FAIL` lists against the branch. Expect many pre-existing failures in both
(the base list above).
