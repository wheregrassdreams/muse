# 120 fps: what the display and the toolkit can do, and what the measurements say

A report of an isolated experiment on `perf/120fps-20261129` (based on
`ae538c4`) and a copy of mygo (`mygo-muse-perf120`, branch `perf120`,
baseline tag `ref-perf120-baseline`). It records what was measured, what
was adopted, what was rejected, and what still blocks 120 fps.

## 1. Step 0: can this machine run at 120 Hz?

Measured with a small AppKit probe (`NSScreen.maximumFramesPerSecond` and
`CGDisplayModeCopyDisplayMode`) on 2026-11-29:

| display | pixels | logical | refresh | maxFPS |
|---|---|---|---|---|
| Built-in Retina Display | 2560×1664 | 1280×832 @2x | **60.00 Hz** | **60** |
| G27M7Pro (external) | 5120×2880 | 2560×1440 @2x | **144.00 Hz** | **144** |

- The built-in panel is **not ProMotion**: 60 Hz, and the system reports
  `maximumFramesPerSecond = 60`. **120 fps is physically impossible on the
  built-in display.** Every frame measurement below was therefore taken on
  the G27M7Pro.
- The toolkit does **not** pin 60 Hz. `internal/darwin/surface.go` asks the
  view for its `NSDisplayLink` (`displayLinkWithTarget:selector:`), unpauses
  it when a frame is due, and reads `NSScreen.maximumFramesPerSecond` only
  for the fallback timer's delay (`refresh()`). The measured cadence
  without the home's effect layer is **interval p50 7.0 ms**, i.e. the
  144 Hz tick, not a 16.7 ms cadence.
- So the app can target 120 Hz today, on an external display whose refresh
  is 120 Hz or more. On the owner's built-in panel it cannot, by hardware.

## 2. How it was measured, and what the numbers are worth

- Same window: 1100×700 content at 2x, placed fully on the G27M7Pro
  (`(500,-1200)`, the display's top-left coordinates), 9 cards in the
  All-notes overview, `MYGO_FRAME_STATS=all`, a 6 s constant-velocity
  scroll (0→400 DIP and back, 133 DIP/s) driven by a temporary env-gated
  hook, since removed from the tree.
- `present` is the phase around `host.present`: command-buffer encode plus
  `waitUntilCompleted`. It is GPU- and present-bound work, not our build.
- Frames whose path says `unchanged` are **excluded**: the hook invalidates
  faster than the display refreshes, and a no-op frame reports present 0.0,
  which drags any median to zero. My first pass made that mistake; the
  numbers here are of frames that drew.
- **Load caveat.** The machine is shared with other agents and the owner's
  apps. The numbers in section 3 were taken at load average 3.4–7.9, which
  is already noisy: two back-to-back runs of the same binary differed by
  ~25 % (present p50 67 and 84 ms for the same baseline). Later attempts
  (load 8–20, plus the owner's Muse window and WindowServer busy on the 5K
  panel) produced 100–500 ms present for every configuration, including
  the baseline, and are **not** evidence of anything. There was no quiet
  window (<2) in this session. Treat section 3 as relative A/B evidence on
  the same machine minute, not as absolute frame times.

## 3. The numbers that are trustworthy (load 3.4–7.9, external 144 Hz)

| configuration | n | interval p50/p95 ms | present p50/p95 ms | >8.3 ms | >16.7 ms | batches p50 | load |
|---|---|---|---|---|---|---|---|
| baseline, 6 s scroll (rep 1) | 90 | 69.4 / 101.2 | 67.1 / 96.6 | 98 % | 98 % | 19 | 3.5 |
| baseline, 6 s scroll (rep 2) | 72 | 88.4 / 141.1 | 84.5 / 130.7 | 97 % | 97 % | 19 | 3.5 |
| baseline, earlier pair | 78/77 | 83.4 / 112.7, 85.0 / 130.3 | 79.6 / 106.2, 80.5 / 115.4 | 97 % | 97 % | 19 | 3.4–7.9 |
| no GradedBlur (body drawn directly) | 73 | 67.2 / 83.2 | 63.6 / 79.0 | 99 % | 99 % | 212 (132 shadow) | 7.9 |
| mask off, blur on | 104 | 62.9 / 88.4 | 60.0 / 85.8 | 98 % | 98 % | 19 | 7.9 |
| blur levels limited to the band rows | 93 | 69.9 / 114.1 | 65.9 / 110.6 | 98 % | 98 % | 19 | 7.9 |
| blur kernel reduced to 1 row | 105 | 64.3 / 80.5 | 60.5 / 74.0 | 98 % | 98 % | 19 | 7.9 |
| full blur, no band limit | 80 | 81.3 / 109.8 | 78.7 / 103.7 | 97 % | 97 % | 19 | 7.9 |

What this says, in order of size:

1. **The card content dominates: ~60 ms of present.** With no GradedBlur
   the frame draws the body directly: 212 batches, **132 of them the shadow
   class**, present p50 63.6 ms. That is the home's real cost, and it is the
   shadow blurs of the 9 cards at 2x.
2. **The effect layer costs ~16 ms on top.** The same content flattened
   into the GradedBlur canvas: present 79–81 ms. The frame's own batch line
   then says `19 batches, shadow 0` — the shadows are drawn *inside the
   effect canvas*, so a frame summary taken while the body is in a layer
   does not show them. This is the correction to the earlier "132–156
   shadow batches" claim: those batches exist when the body is drawn
   directly (at rest, or with the blur off), and are hidden, not gone, when
   it is flattened.
3. **The blur kernel costs ~18 ms at full size, ~13 ms of which the band
   limit removes** (`78.7 → 65.9`). Setting the blurred rows to 1 (kernel
   effectively off) gives 60.5, i.e. the layer itself costs ~0 beyond the
   content; the four blurred draws are the cost.
4. **The mask is free** (`60.0` with the blur kept and the mask removed).
5. **Shadows off changes nothing in the blurred frame** (78 vs 79): they
   are inside the canvas either way.

## 4. What was tried, adopted, and rejected

### 4.1 Band-limited graded blur — adopted (mygo)

`GradedBlur` used to flatten the **whole** element and blur all of it. For
the home that is ~630 DIP of body for the ~106 DIP the header's edge can
actually fade. `ui/effect.go` now reads the band from the gradient itself
(`End`), so no app constant is involved: the home, the sidebar and the
editor's edge all get it.

Two changes, both in the same mygo commit:

1. The blurred levels read and blur only the rows the gradient can show in
   (plus 3σ for the kernel). `78.7 → 65.9 ms` present in the A/B above.
2. The effect layer holds **only the band**; below it, the element is
   painted as it is, in a region that starts where the layer ends, so no
   pixel is drawn twice. The body's shadows then live in the frame's scene
   again instead of inside a flattened canvas.

Pixel-identity is proved headlessly, not argued:

- `TestGradedBlurBandIsTheSamePixels` renders a graded-blurred header band
  with the layer whole and with the band-only layer, and compares **every
  pixel** of the band *and the strip below it*: 0 differ.
- `TestGradedBlurRowsBand` and `TestGradedBlurBandRect` pin the rows and
  the band rect, and that a gradient which is not the top band keeps its
  whole layer.

Commit: `37e3528d` on `perf120` in `mygo-muse-perf120` (baseline tag
`ref-perf120-baseline` untouched). No app-side wiring is needed; the
existing `GradedBlur` calls state their band through the gradient.

### 4.2 Whole-card `Cache()` — implemented, **reverted**

The card (sheet, border, two shadows, preview) was wrapped in one `Cache()`
so a scroll would draw nine bitmaps instead of rasterising 132 shadow
batches. Headless tests showed `Cache()` is pixel-identical inside a scroll,
including fractional offsets and a nested preview cache.

But two things argued against shipping it:

- Its frame benefit was never measured on a quiet machine; the runs at load
  4–20 were worse than the baseline (81–115 ms), and could not separate the
  change from the machine.
- The owner reports ghosting while things move. The owner's build does not
  contain this commit (it exists only on this branch), so this cache cannot
  be *their* ghost — but an unproven cache that might add a second ghost
  source is not worth keeping.

Reverted in `9a8f5c2`. If it is revisited, it must be a **content-keyed
bitmap drawn at the card's current position** (a retained texture blitted
by transform). mygo's `Cache()` is exactly that in the headless renderer —
the open question is the window/damage path, which could not be tested
here.

### 4.2b The preview's kept bitmap — removed (ghosting)

The owner saw a doubled, softened copy of a card's text while the overview
moved. The parent isolated it to the **preview's own `Cache()`** (the
`ui.Box(c).FillWidth().Cache()` around `notepreview.Render`): with that one
line dropped the ghost disappears. A kept bitmap is recorded once and then
blitted at the card's current position; while the overview scrolls the card
moves by fractional device pixels, so the bitmap is resampled at a
different phase each frame — the text reads as two overlapping copies.

What the removal costs, measured back-to-back on the same window and minute
(load 6.0–8.5, external 144 Hz, so treat it as a relative pair):

| preview | present p50/p95 ms | interval p50/p95 ms | batches (shadow) p50 | instances p50 |
|---|---|---|---|---|
| with `Cache()` (rep 1) | 104.0 / 173.6 | 109.0 / 178.6 | 140 (82) | 272 |
| without (rep 1) | 76.5 / 170.0 | 79.4 / 174.5 | 147 (82) | 1218 |
| with `Cache()` (rep 2) | 84.1 / 132.6 | 91.0 / 140.3 | 152 (91) | 284 |
| without (rep 2) | 81.5 / 233.2 | 91.7 / 250.6 | 146 (82) | 1226 |

The cache collapses the preview's text into a bitmap (1218 → ~280
instances) but leaves the shadow class untouched (82–91 batches either
way), and the shadow class is what the frame waits on. The present delta
is inside this machine's noise, so **removal is the answer**: the ghost is
worth more than a saving that cannot be measured here. It is also why the
whole-card `Cache()` in 4.2 was rejected: a cached card would be resampled
by the same fractional scroll, and would ghost for the same reason.

### 4.2c Snapping the cached draw — the fix if a kept card bitmap is wanted

The mechanism points at a contained mygo change: draw a kept layer at
whole **device** pixels (round `x0, y0` to the device pixel grid, and round
a scrolling element's offset the same way) so a bitmap is never resampled
between pixels. That would keep `Cache()` ghost-free and crisp, and would
also make text sharper while scrolling. It was not implemented here: the
ghost could not be reproduced in a capture on this machine, so the snap
could not be verified visually, and the cache's frame benefit is unproven
while the shadow class dominates. If a kept card bitmap is revisited for
120 fps, this is the change to make first, and the test is a capture at a
fractional scroll offset that shows no doubled text.

### 4.3 Half-resolution blur — rejected

The blur kernel is only ~18 ms of a ~79 ms frame; even at 4× less it would
not matter while the content costs ~60 ms. Dropped.

### 4.4 `ringSize` 2→3, adaptive `waitSlot` — rejected

Not the bottleneck: with the body drawn directly the cadence is already
interval p50 7.0 ms (144 Hz), and present p50 is 0 for no-op frames. The
native presentation wait is not what holds the home back. Dropped.

### 4.5 Shadow trimming / dropping a shadow — rejected

A visual change, not allowed; and 4.1 means the shadows are no longer
inside a canvas. The whole-card cache would have removed them, but 4.2.

### 4.6 Compositor-only scroll (promoted scroll layer) — not attempted

The band-only layer already keeps the body out of a canvas; a promoted
scroll layer would be the next structural step, but it is the largest
change and there was no quiet window to judge it. Left for a later round.

## 5. What still blocks 120 fps

- **The built-in panel: 60 Hz.** Nothing in software changes that.
- On the external 144 Hz panel, the remaining cost is the home's own card
  content (~60 ms with the body direct, at 2x). The band-only layer removes
  the ~16 ms it added; the 132 shadow batches need either the whole-card
  bitmap (4.2, unproven) or a cheaper shadow rasterisation. Until that cost
  falls, present cannot approach 8.3 ms and 120 fps cannot be claimed.
- **No quiet measurement window.** Every number here is relative evidence
  at load 3.4–7.9; the final A/B needs the machine under load 2, ideally
  with no other Muse or 5K compositing work. This is the honest state: the
  band limit is a measured, pixel-identical improvement; the 120 fps target
  is not demonstrated.

## 6. Other fixes in this branch

- `5914852` — the 滚动边缘 / header-fade setting now reaches the note that
  is already open: `editorOptions` always installs the edge, and
  `editorEdge` returns the scroll untouched when the setting is off. A
  toggle shows on the next frame. The home and sidebar already read the
  setting per frame; no other per-pane caching of it was found.
- The card preview is inert (no inner scroll, no wheel capture) — applied
  on the main branch by the parent, not carried here.

## 7. Idle

With the display awake and the vault settled (25 s), the fixes draw **0
frames in 10 s** and the process's CPU time does not move (0.95 s → 0.95 s
without the card cache, 1.34 s → 1.35 s with it). The 45 frames seen in a
first attempt were the vault's first index under load, not a repaint loop.

## 8. How to reproduce

The measurement hook and scripts lived outside the tree
(`/tmp/perf120/`: `run.sh`, `parse.py`, `shoot.sh`, `perf120_tmp.go.keep`);
they are not committed. The hook sizes and places the window, drives a 6 s
ping-pong scroll, and marks the interval with `PERF120 BEGIN/END` lines;
`MYGO_FRAME_STATS=all` supplies the per-frame lines, and `parse.py` computes
the table, excluding `unchanged` frames.
