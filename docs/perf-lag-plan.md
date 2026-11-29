# The lag: diagnosis and optimisation order

A decision document, not a full report. Numbers are from `perf/lag-20261129`
(`c1b0750` + measurement-only hooks, since removed) on the built-in
2560x1664@60 Hz display, 1100x700 at 2x, `MYGO_FRAME_STATS=all`, while the
machine was under heavy external load (see the caveat in section 2).

## 1. What the owner actually runs

The owner launches Muse with `scripts/play.sh`, which rebuilds
`native/.mygo/play/Muse` on every launch (the running binary's mtime is today,
after the merges). Their window already contains the home-card culling, the
editor layout work and today's merges.

`/Applications/Muse.app` is built from `c250b05` (main, Nov 15) and predates
every fix on this branch, but it is a separate install. **It is not what the
owner experiences and must not be used to explain the lag.** The residue is on
current code.

## 2. The numbers, and how much they are worth

| surface | frame p50 | our build+layout+paint | present p50 | result |
|---|---|---|---|---|
| idle (nothing happens) | — | — | — | **0 frames in 6 s, 0.0 % CPU** |
| editor scroll (Long.md) | 6.3–8.7 ms | ~5.5 ms | **0.6–0.7 ms** | 60 fps, 16.7 ms intervals |
| All-notes home scroll | 24 ms | ~1.2 ms | **22.4 ms** | ~41 fps, every frame over budget |
| control: `examples/loading` (continuous animation) | 0.3–1.1 ms | — | 0.2–0.7 ms | ~56 fps |

Same window, same code, same minute: the editor and a plain MyGo app are
fine; the home page is 20–50x more expensive to present. `sample` during a
home scroll puts ~25–30 % of the main thread in
`-[_MTLCommandBuffer waitUntilCompleted]` (GPU present wait); the largest
app-side CPU symbols are small by comparison (`raster.clipMasker.row` 620
samples, `raster.coverage` 165, `raster.painter.at` 142). This is
GPU/presentation-bound, not our per-frame CPU.

**Weight of these numbers.** They were taken while other agents were
building and testing on the same machine: load average 7–31, GPU utilisation
reported at 100 %, and the home's present inflating from ~22 ms to 70–150 ms
between runs of the same binary. The ~41 fps home figure is therefore a
**floor, not a precise measurement**, and relative A/B pairs are more
trustworthy than absolutes. The owner's own perception of the current
`play.sh` build is the reference we should judge against.

The suspects are exactly what other surfaces do not have: the home's scroll
body is wrapped in `GradedBlur` (4 blur levels, `ui/effect.go`), and each card
carries two shadows plus a `Clip` and a cached preview. A 9-card frame is 451
instances in **262 batches**, of which **156 are shadow batches**; the
editor's frame is roughly 10x fewer batches.

## 3. Shipped in this round: the dead `invalidate()`

This is a responsiveness problem, independent of the GPU cost.

**Diagnosis.** `Runtime.openWindow` creates the window, but `App.win` was
never assigned anywhere: the field existed, `invalidate()` guarded on
`a.win != nil`, so every invalidation outside a frame was silently dropped.
A finished vault load, a file-watcher refresh, a theme change, a settings
write or a completed migration only appeared when the next input frame
happened to be drawn. That is exactly the "the app is behind my hands"
symptom, and it is not fixed by any of the GPU work below.

**Fix** (`cf5e94e`). `shell.RuntimeOptions.OnWindow` hands the window to the
app before it is shown; `App.attachWindow` stores it; `invalidate()` reaches
it and still skips a destroyed window. A test seam (`windowInvalidate`) lets
`TestStateChangeSchedulesOneFrame` pin the contract: one state change asks
for exactly one frame, and nothing asks before a window exists.

**Must not break.** No idle repaint: after the fix, the app still draws 0
frames in 10 s idle, 0.0 % CPU. `go build ./...` and `go vet ./...` pass.

**To confirm later.** With the app idle on the home, create a file in the
vault: exactly one frame should follow within 1 s, with no input. Before the
fix: zero frames until the pointer moves.

## 4. Home page present cost: options

None of these is implemented yet. Each must keep the look: shadows, masks,
blur, translucency and radii stay.

### 4.1 Cache the whole card, not just the preview (recommended first)

- **What changes:** wrap each card's background, border, two shadows and
  preview in one `Cache()` layer; leave hover/press as an outer modifier
  that only invalidates on hover.
- **Why the look holds:** the cache is a bitmap of the same paint; the card
  is static while it scrolls, so the pixels are identical.
- **Expected effect:** removes two shadow rasterisations and the clip work
  per visible card per frame. That is most of the 156 shadow batches and the
  `raster.clipMasker` CPU. The home's own CPU is already only ~1.2 ms, so
  expect a modest win, mostly in the GPU command buffer / batch count.
- **Risk:** hover repaints the card once (acceptable); fractional scroll
  offsets may soften the cached card by a fraction of a pixel (verify with
  screenshots).
- **Effort:** S (one file, `vaulthome/view.go`).
- **Confirm:** A/B present p50/p95 and batch counts on the same quiet
  machine; pixel-diff screenshots at rest and mid-scroll.

### 4.2 Blur only the band that can change (needs mygo)

- **What changes:** the mask's alpha is 0 below `homeHeaderH + 30` ≈ 106 of
  ~630 DIPs, yet `layerGradedBlur` renders the whole body into a canvas and
  blurs it four times. Blur a layer clipped to the band, draw the unblurred
  body below.
- **Why the look holds:** the mask is transparent below the band, so the
  visible pixels are the same.
- **Expected effect:** ~6x less blur work and a much smaller effect texture.
- **Risk:** low mathematically, but the app cannot express it:
  `ui/effect.go` has no band/clip parameter for `GradedBlur`.
- **Effort:** M in mygo, S in the app afterwards.
- **Confirm:** same A/B, plus a pixel-diff of the top band.

### 4.3 Half-resolution blur (needs mygo)

Same argument, but scales the effect canvas to 0.5x. A blur is already
low-frequency, so the result should be indistinguishable; needs a mygo API to
set the effect scale and a pixel-diff to prove it.

### 4.4 Analytic veil instead of a real blur

Replace the blur with a pre-rendered translucent gradient. Cheap, but the
look changes (no blurred text under the header) — **not recommended** unless
the owner explicitly trades the effect.

### 4.5 Per-card layers, smaller changes

- **One shadow instead of two:** visible change, not allowed.
- **Drop `Clip`:** can change overflow, not allowed.
- **Cull shadows on cards the window cannot show:** already done by
  `cardInView`; no-op.
- **Draw the preview into the card's own paint:** that is 4.1.

### 4.6 Compositor-only scrolling (needs mygo)

Today a scroll rebuilds and repaints the body each frame. If the scrolled
content were promoted to a layer and a scroll were a translate, the body
would not be re-encoded; only the blur band would need work. This is a mygo
change (`ui/scroll.go`, `ui/runtime.go`), not an app one.

### 4.7 Skip effects during a fling

Would pop when the fling settles; visible. Not recommended.

## 5. What must change in mygo (read-only here)

1. `ui/effect.go` — `layerGradedBlur`/`paintEffect`: allow the effect bitmap
   to be clipped to the mask's visible band (4.2) or scaled (4.3). The app
   cannot limit the effect area.
2. `ui/scroll.go` + `ui/runtime.go` — a promoted scroll layer, so a scroll
   is a translate rather than a rebuild/repaint of the body (4.6).
3. `internal/gpu/metal/metal.go` — `waitSlot`, `ringSize = 2`: a frame waits
   for the GPU frame two back; with heavy frames this is a hard stall on the
   main thread. Consider 3 slots or adaptive buffering. Confirm with GPU
   timings before changing.
4. Shadow caching: `ui/element.go` shadows are rasterised per frame with no
   texture cache; a cached shadow (or making `Cache` include the shadow by
   default) would help lists. The app can work around it with 4.1.
5. Confirm whether nested canvases inside an effect layer force the inner
   `Cache` layers to re-record (`ui/cache.go` + `ui/effect.go`). If they do,
   a mygo fix would make 4.1 cheaper still.

## 6. Recommended order

1. **App.win fix** (done, `cf5e94e`): responsiveness, no visual change.
2. **4.1 whole-card cache**: the best effect/risk ratio the app can do
   alone; measure before/after.
3. **Ask mygo for 4.2 band-limited blur**, then apply it to the home (and
   editor) and measure.
4. Only if still short of 60 fps: 4.6 scroll layer, then 5.3 ring size.

The owner's `play.sh` build already has the branch; no rebuild instruction
is needed. The next decision is which of 4.1/4.2 we implement, not whether
the code is current.

## 7. How we will measure (when the machine is quiet)

- Same binary, same 1100x700 window at 2x on the built-in display,
  `MYGO_FRAME_STATS=all`, a 6 s constant-velocity scroll driven by a
  temporary env hook.
- Base and variant back-to-back, 3 repetitions; compare present p50/p95,
  frame total, batch counts, and pixel-diff screenshots.
- Accept: present p50 < 8 ms (60 fps with headroom) and pixel-identical
  screenshots. Reject any visible change.
- The machine must be quiet: this session saw load average 7–31 and GPU
  utilisation pinned at 100 % by other agents, which inflated present by
  3–6x. Numbers taken under that load are relative evidence, not absolutes;
  the owner's perception of the play build remains the reference.

## 8. What we need from the owner

- A quiet window for the final measurement, or agreement to accept the
  relative A/B evidence above.
- Sign-off that a band-limited blur which is pixel-identical in principle is
  an acceptable mygo request.
- Confirmation that no visual element may be dropped (we will keep both
  shadows, the masks and the blur).
- Confirmation that the `play.sh` build the owner is running is the one we
  should use for the before/after judgement (same branch, rebuilt on launch).
