# 120 fps for this look: techniques, a shadow-texture prototype, and what the numbers say

A playbook for Muse's overview — translucent window, blurred scroll edge,
rounded paper cards, two-layer shadows, clipped/faded previews, large type —
on the external 144 Hz display at 1100×700 @2x. It is the follow-up to
[the 120 fps report](120fps-report.md); that report's numbers are treated as
the baseline here and are not re-derived.

Two experiments were run on `mygo-muse-perf120` (branch `perf/shadow-texture`,
based on the band-blur commit `37e3528d`, tag `ref-perf120-baseline` intact):

1. **Shadow texture reuse** — bake one shadow per unique geometry and draw
   the rest as 1:1 blits. Implemented, tested, measured, committed
   (`cd003012`). It works and is essentially pixel-identical, but saves much
   less time than the batch count suggests.
2. **Graded-blur variants** — band-only (already committed) re-measured,
   four vs two vs one blur level, and the resolution the blur already runs
   at. Band-only is pixel-identical; two levels is a 0.02 %-of-pixels,
   ≤1/255 trade; half resolution is not pixel-safe and barely helps.

The headline is uncomfortable: **on this machine the nine cards alone are a
few milliseconds of GPU work, while `present` is ~79 ms.** The shadow
and blur work is real, but it is not where the 79 ms goes. Section 1 states
where the 8.3 ms has to come from, in order.

---

## 1. Verdict: where the 8.3 ms must come from

Target: 8.33 ms per frame including present, on the G27M7Pro (144 Hz). The
built-in panel is 60 Hz and cannot show 120 fps at all; nothing here changes
that.

Measured offscreen GPU time for the nine-card overview at 2200×1400 (the
same 1100×700 @2x), by command-buffer timestamps, on an M3:

| frame | GPU p50 (one run) | GPU p50 (another run) | batches |
|---|---:|---:|---:|
| nine cards, direct shadows | 10.3 ms | 24.9 ms | 226 |
| nine cards, baked shadows | 2.7 ms | 21.7 ms | 73 |
| nine cards, no blur effect | 2.2 ms | 20.4 ms | 73 |
| + graded blur, band-limited | 13.9 ms | 68.3 ms | 52 |
| + graded blur, whole layer | 20.5 ms | 86.6 ms | 2 |

The spread is the machine, not the code: load average was 10–64 throughout,
with WindowServer and other agents on the same GPU. Two conclusions survive
the noise:

- **The graded blur is the largest GPU line in the frame** (roughly 7–48 ms
  on top of the cards, depending on load and variant). It is also the one
  where the committed band limit is worth 7–18 ms *and* is pixel-identical
  (0 of 3,080,000 pixels differ in the headless Metal render).
- **The two-layer card shadows are 1–8 ms of GPU time (best estimate ~3) and 153 of 226
  batches.** Baking them is a real but single-digit-millisecond win.

If `present` is 79 ms while this frame's GPU work is single-digit
milliseconds, the remaining ~70 ms is not shading. It is the frame waiting
for a drawable or for the GPU queue in `waitSlot`
(`internal/gpu/metal/metal.go`): `present` wraps `host.present`, which
includes `prepare`'s `waitSlot` for the frame two back. On a quiet machine
that wait is the frame's own GPU time; on a contended one it is the
WindowServer's schedule. **No content optimisation can be shown to reach
8.3 ms until `present` is split into encode, drawable wait and completion
wait on a quiet machine.** That instrument is the first action, not an
optimisation.

Order of work, by expected effect on the 8.3 ms budget:

1. **Measure `present` properly** (split `waitSlot` vs `nextDrawable` vs
   encode), on a quiet machine. This decides whether anything below can
   matter. Effort S; no look change.
2. **Cut the blur effect's GPU cost** — the largest measured line. Keep the
   band limit (done, pixel-identical). Then try the framebuffer-sampled band
   blur (§6.5), which removes the effect canvas and the second render of the
   body. Two blur levels is a cheap, nearly invisible trade if more is
   needed. Effort M–L.
3. **Bake the shadows** (§3). 1–8 ms GPU (best ~3) and 153 batches, app unchanged,
   ≤1/255 on 0.02 % of pixels in Metal. Effort M.
4. **Snap kept layers to device pixels** (§4) before any card bitmap cache.
   Without it the cache ghosts; with it a cached card is 1:1. Effort M.
5. **A retained scroll layer/tiles** (§5) is the structural fix that makes a
   scroll a translate instead of a re-encode. Largest effort, largest
   upside, and the only way the body stops being repainted every frame.
6. Presentation buffering (`ringSize`) only after 2–5: at 2 frames in flight
   the toolkit already overlaps CPU encode with GPU draw, and the measured
   frame work outside present is ~1.2 ms. A bigger ring hides stalls and adds
   latency; it does not raise throughput.

What not to expect: the built-in panel, 60 Hz, anything; or a content-only
change claiming 120 fps while `present` is 79 ms under load.

---

## 2. Technique table

Savings are estimates from the prototype/harness unless marked measured.
"Pixel" means a Metal offscreen A/B of the same UI frame at 2x.

| # | Technique | What it changes | Why the look survives | Saving (estimate) | Where (mygo) | Risk | Effort | Verify |
|---|---|---|---|---|---|---|---|---|
| 1 | **Shadow texture reuse** | One baked blurred-rect texture per unique (size, radii, blur, colour); subsequent shadows are one image quad each | Same shader renders the bake; 16F target keeps values; 1:1 blit | **1–8 ms GPU measured, ~3 ms best estimate**; 226→73 batches; app unchanged | `ui/paint.go` `shadow`/`shadowOp`; new `ui/shadowcache.go`; `Canvas`; `scene.Image.Float`; Metal canvas format | 8-bit bake differs ≤2/255 (CPU) / ≤1/255 on 0.02 % (16F Metal); ~4.6 MB per card size at 16F | M | Pixel diff + GPU p50 + batches (`ui/shadowcache_gpu_test.go`, `TestPerfReport`) |
| 2 | **Band-limited graded blur** (committed) | Effect layer holds only the gradient's band; body below painted directly | Pixel-identical: 0/3.08 M differ, whole frame | **7–18 ms GPU measured** vs whole layer (13 ms in the original present A/B) | `ui/effect.go` `gradedBlurBand`, `paintBelowGradedBand`, `gradedBlurRows` | Body below gets direct (subpixel) text instead of canvas (grayscale) text — a sharpness change, no layout change | done | `TestEffectBandPixelDiff`; `TestGradedBlurBandIsTheSamePixels` |
| 3 | **Two blur levels** | 4 graded levels → 2 (sharp + one blurred) | 682/3.08 M pixels (0.02 %) differ, max 1/255; only in the band | **0–8 ms GPU measured** (13.7 vs 13.9 in one run; 60.3 vs 68.3 in another) | `ui/effect.go` `gradedBlurLevels` | Banding on a large gradient at 144 Hz has not been judged visually | S | Pixel diff (`TestEffectBandPixelDiff`), quiet A/B |
| 4 | **Framebuffer-sampled band blur** | Read the target's band (already painted) and blur it, instead of flattening the subtree into a canvas | Blur of content-over-constant-paper equals blur(content) over paper (linearity); paper under the band is constant | **est. 10–30 ms** (removes one body render + canvas) | `internal/gpu` `readBackdrop`; `scene.Effect` backdrop; `ui/effect.go` | Header mask/fade must still apply; needs an effect shader; paper must be opaque/constant | L | Pixel diff of band + GPU p50 |
| 5 | **Pixel-snapped kept layers** | Cache a card/preview at whole device pixels; blit at whole device offsets | 1:1 sampling, no resample; text inside keeps a fixed phase | Precondition for #6; no direct ms claim | `ui/cache.go` `keptLayer`, `ui/effect.go` `layer`/`layerOp`, `ui/scroll.go` | Whole-pixel scroll moves in 2-px steps at 2x; re-record on phase change if needed | M | Capture at fractional offsets; diff against direct |
| 6 | **Retained scroll layer/tiles** | Scroll becomes a translate of a retained texture; only newly exposed rows and the blur band repaint | Same pixels, just not re-encoded | **est. 10–30 ms**, the structural fix | `scene` ops/damage, `gpu` renderer, app tiling | Hit testing, overlays, blur band, memory (tiles) | XL | Damage counters + present on a quiet machine |
| 7 | **Presentation buffering** | Split encode/drawable/completion; keep ring 2 | No pixels | 0 by itself; decides where 79 ms goes | `internal/gpu/metal/metal.go` `waitSlot`, `render`, `present.go` | Wrong attribution if not instrumented | S | Frame stats with three new counters |
| 8 | **Glyph atlas** | Already caches by font/id/scale/subpixel phase/shade | No pixel change | ~0; steady state never re-rasterises | `internal/text/raster.go` | Atlas repack on fill (`MakeRoom`) can cause a one-frame repaint | — | Do not spend time here |

---

## 3. The shadow plan, in detail

### 3.1 What mygo does today

`Element.Shadow(x, y, blur, spread, colour)` appends to the node
(`ui/element.go`). `Painter.shadow` (`ui/paint.go`) turns it into one
`scene.OpShadow`: a rounded rect (`Rect`, `Radii`, `Continuous`), a blur
radius (`Blur * scale`), and the box casting it (`Cast`, `CastRadii`). The
GPU shaders evaluate the blurred rounded rect **per pixel per frame**
(`internal/gpu/metal/shader.metal`, `boxShadow`: erf along x, four Gaussian
samples along y; `contInset` regula falsi for continuous corners). The
builder splits each shadow around the caster (`internal/gpu/bands.go`
`addAround`, `internal/gpu/corners.go` `addCorners`), which is where ~7
draw calls per shadow come from: 18 shadows → 132 batches in the app,
226 for the nine-card probe here.

It is not a texture and it is not cached. Every frame re-shades the whole
ring. GPUI's shader does the same closed-form blurred rect
([gpui_wgpu/shaders.wgsl](https://github.com/zed-industries/zed/blob/20a3f770/crates/gpui_wgpu/src/shaders.wgsl));
it is the modern default, but nine large shadows at 2x are a lot of
per-pixel ALU for one style constant.

### 3.2 The prototype

Branch `perf/shadow-texture`, commit `cd003012`, in
`/Users/zane/Workspace/code/worktrees/mygo-muse-perf120`
(`ref-perf120-baseline` untouched at `97f18c4a`).

What it adds:

- `ui/shadowcache.go`: a per-window map keyed by the shadow's **pixels**
  (width, height, caster size and offset, radii, cast radii, blur, colour,
  continuous), a **32 MiB budget** and a 64-entry cap. On a miss it creates
  a `ui.Canvas`, paints the same `scene.OpShadow` into it at opacity 1, and
  stores it. On a hit it emits one `scene.OpImage` at the shadow's quad,
  with the painter's opacity. `Painter.shadow` is split into `shadowOp`
  (unchanged op construction) and the cache/blit path.
- `scene.Image.Float` and Metal's `drawCanvas` choose `RGBA16Float` for
  such a canvas. This is what takes the bake from 8-bit to effectively
  exact: 155,405 differing pixels (max 3) at 8-bit → **678 of 3,080,000
  (0.022 %), max 1/255** at 16F, in the same 2200×1400 frame.
- A bake is used only when it is safe: no transform, no wide-gamut colour,
  integer blur reach (so the quad and the blit land on the same whole
  pixels), and the canvas fits the budget. Everything else draws directly.

The diff is small: 158 lines of new cache and tests, 13 changed lines in
`ui/paint.go` (the `shadow`/`shadowOp` split and the cache call), 3 in
`ui/runtime.go` (the map), 6 in `internal/scene/scene.go` (`Image.Float`),
17 in `internal/gpu/metal/metal.go` (16F canvas), 4 in `offscreen.go` (a
batch count for benchmarks). Porting it to `mygo-muse` means taking those
files, not an app change.

The app does **not** change: `Shadow(...)` is untouched. The cache lives
under the painter, so cards, rows, popovers and the editor's surfaces all
benefit without knowing. `MYGO_SHADOW_TEXTURE=0` draws every shadow directly
for A/B runs.

### 3.3 The arithmetic

Card: 197.6×279 DIP → 395×558 px at 2x. Radius 14 DIP = 28 px.

- Soft shadow `(0, 6, 20, -4, 13 %)`: rect 188×278 DIP = 376×556 px;
  `sigma = blur/2 = 10 DIP = 20 px`; the vertex shader grows the quad by
  `3σ + 1 = 61 px` → 498×678 = 338 k px. The caster core is inset by
  `1.7×28 + 2 ≈ 50 px` → 276×456 = 126 k; the shaded ring is **212 k px**.
- Tight shadow `(0, 1, 2, 0, 6 %)`: 376×556 + 7 px reach → 390×570 = 222 k;
  core ≈ 276×456; ring ≈ **96 k px**.
- Per card ≈ 308 k px, nine cards ≈ **2.8 Mpx** of shadow shading per frame.

Baked, those 2.8 Mpx become texture fetches with the same overdraw (the
prototype does not scissor the transparent core; scissoring the blit to the
caster core would remove about 45 % of the fetched pixels and is the next
increment). What was measured:

| run (load) | direct GPU p50 | baked GPU p50 | saving | direct batches | baked batches |
|---|---:|---:|---:|---:|---:|
| interleaved, load ~10 | 24.85 ms | 21.66 ms | 3.19 ms | 226 | 73 |
| interleaved, load ~13 | 10.29 ms | 2.65 ms | 7.64 ms | 226 | 73 |
| alternating, repeated renders | 12.94 / 15.56 / 4.35 ms | 11.41 / 12.58 / 3.34 ms | 1.5 / 3.0 / 1.0 ms | 226 | 73 |

**Estimate: 1–8 ms of GPU on this frame, best single number ~3 ms, and 153
fewer draw calls.** The batch change is certain; the millisecond number is
not, because the GPU was shared throughout (load 10–64). The saving does not
scale with the app's 60 ms "card content" claim: that claim is a `present`
A/B, and present is dominated by waiting, not by this shading.

Memory: soft 498×678 + tight 390×570 = 559 k px. At 16F (8 B/px) that is
4.5 MB per card size; the overview has at most two card heights, so
**≈9 MB**, under the 32 MiB budget. At 8F it halves. A bake is one texture
and one extra small render pass, once, at first use.

Pixel diff:

| renderer | differing pixels | max Δ | where |
|---|---:|---:|---|
| Metal 16F, 1:1 (adopted prototype) | **678 / 3,080,000 (0.022 %)** | 1/255 | shadow ring, rounding boundaries |
| Metal 16F, 2× supersampled | 109,432 (3.6 %) | 2/255 | shadow ring; the box average is not a point sample |
| Metal 8F, 1:1 | 155,405 (5.0 %) | 3/255 | shadow ring |
| CPU raster (canvas is always 8F) | 12,909 (3.0 %) | 2/255 | shadow ring |

So it is **not bit-identical**, and cannot be without a 32F target or a
renderer-level cache that bakes into the exact target format. At 16F it is
visually identical (max one level, 0.02 % of pixels) and that is the honest
bar it meets.

### 3.4 Why a nine-patch is the wrong first move here

A nine-patch would let cards of different sizes share one texture
(Chromium uses a `cc::NinePatchLayer` for window shadows). But the
prototype's key is already cheap: two card heights → two soft + two tight
textures. Stretching an aperture is only exact when the stretched middle is
translation-invariant; at a blurred rounded rect's corners it is, but the
aperture must be at least the blur's support and the stretch must be an
integer number of pixels, or the corner/edge join resamples. Exact-size keys
are simpler and were enough. Revisit nine-patch only if the app grows many
card sizes.

### 3.5 Recommendation

Adopt the cache behind a default-on switch, but **not as the 120 fps
lever**. It is a clean, app-transparent 1–8 ms (best ~3) and 153 batches, with a
0.02 %/1-level pixel cost. Before porting:

- scissor the baked blit to the caster's core (the transparent interior) —
  expected to remove ~45 % of the fetched pixels and add a few ms;
- run the real-window A/B on a quiet machine, splitting present into
  drawable wait and GPU completion;
- decide whether 16F canvases are acceptable on every backend; GL/D3D treat
  `Image.Float` as 8-bit today, which is the 5 %/3-level version.

---

## 4. Snapping kept layers (the precondition for card bitmaps)

`Cache()` keeps a subtree's scene in a texture (`ui/cache.go`) and draws it
as one image (`ui/effect.go` `layerOp`). The preview cache ghosted while
scrolling: text read as a doubled, softened copy.

The mechanism is in the layer's bounds, not in the blit. `Painter.layer`
computes the bitmap from the element's ink area with

```
x0 = floor(from.X * scale)      x1 = ceil((from.X + from.W) * scale)
w  = x1 - x0
```

When `from.X * scale` is fractional, `w` is the true width **plus one
pixel**. `layerOp` then draws that `w`-pixel bitmap into the *snapped*
destination width, which is `w` rounded back — a sub-pixel stretch over the
whole bitmap. Linear sampling then doubles every glyph edge by a fraction of
a pixel: exactly the ghost.

The fix used by compositors is to keep the layer and its offset on the
device-pixel grid: Chromium snaps the composited layer's offset for
fractional scroll offsets
([commit `cd60d08`](https://chromium.googlesource.com/chromium/src.git/+/cd60d08f2cb3ceb9fcb534f5cc8fa50d0825b8b3)),
Core Animation's `contentsScale` maps points to whole pixels and layers are
positioned on pixel boundaries, and Flutter's raster cache keys a layer by
its transform and re-rasterises when the fractional phase changes.

The mygo change:

1. Round `from` to whole device pixels *before* `p.layer` (floor the origin,
   round the extent), so `w` is exactly the drawn width; `layerOp` already
   snaps its destination and samples 1:1.
2. Record the layer's content with that integer origin (`-x0/s` stays
   fractional in DIP, but the pixel mapping is exact).
3. If the element's fractional phase changes while it scrolls, either
   re-record (expensive, defeats the cache) or snap the scroll offset to
   `1/scale` DIP. At 2x that is 0.5 DIP steps, i.e. 1–2 device pixels per
   frame at 133 DIP/s — the standard trade. Text inside the bitmap keeps one
   phase and stays crisp; the card steps by whole pixels instead of
   resampling.
4. Add a test that captures a card at x.0, x.37 and x.61 and diffs the
   cached and direct frames; the current ghost is a >0 diff along every
   glyph edge.

Only after 1–3 does a whole-card or preview bitmap make sense. Note the
measured reality: the preview cache collapsed 1218 glyph instances to ~280
but left the shadow class untouched (82–91 batches either way) and present
inside the noise. Snapping makes it *safe*, not automatically faster.

---

## 5. Compositor and scroll

A scroll today rebuilds the scene with every card at a new position. The
differ (`internal/scene/damage.go`) compares ops from both ends and finds
the whole moved range changed; the renderer's partial redraw then redraws
the viewport. Translations are folded into geometry (`internal/scene/fold.go`),
which avoids a general transform path but does not retain anything: the
display list is re-encoded and every shadow/text op is re-submitted.

There is no retained scroll layer and no tile tree. `Cache()` is the
closest primitive, but it is per element and keyed by scene equality; a
scroll changes the scene, so it re-records (and ghosts, §4).

To make a scroll a translate:

- keep the body (or tiles of it) in a texture rendered once;
- draw it at a whole-device-pixel offset, 1:1;
- repaint only (a) newly exposed rows at the leading edge, (b) the blurred
  band at the top, (c) the scrollbar and overlays;
- keep hit testing on the logical elements (the app already has the cards as
  elements; a promoted layer would be painted while the elements still
  handle input).

The app can prototype this with a tall `ui.Canvas` and a `ScrollState`
rounded to device pixels, without mygo changes, as long as the content is
static enough (hover only changes a colour; the band is a separate effect).
It does not scale to thousands of notes; the real version is a tile cache in
mygo with damage per tile, which is the XL item in the table.

Expected: the body's GPU cost becomes one texture read per pixel, and the
frame's batch count collapses to the band + overlays. On a frame whose GPU
content is already single-digit ms, the win is mostly in the decode/submit
path and in not re-rasterising text; it cannot fix a present wait that is
WindowServer-bound. Verify by counting ops/batches per frame and by
`present` on a quiet machine, not by eye.

---

## 6. Blur

### 6.1 What the current implementation is

`GradedBlur(sigma, gradient)` sets `e.blur` and a mask gradient. In
`paintEffect`, the element's band is rendered into a canvas, then
`layerGradedBlur` composites four levels (sharp, then 3/4, 1/2, 1/4 of the
sigma), each masked to where the gradient shows it, into a second canvas,
which is drawn once with the element's opacity and mask. Below the band,
`paintBelowGradedBand` paints the element directly.

The blur of each level is a **separable two-pass Gaussian** on a
**downsampled** image: `scene.BackdropOf` picks a power of two (up to 8)
that leaves at least 2 texels of sigma, subtracts the box variance, and
gives a radius of `ceil(3σ)`. For the home's 10 DIP blur at 2x (20 device
px): levels at 6.7/13.3/20 px blur compute at **down 2/4/8**, sigma ≈ 2.5
texels, radius 8 — a 17-tap separable kernel on a tiny texture. The
full-resolution part is the *downsample read* of the band and the final
composite, not the kernel.

### 6.2 Band-only (committed, reference)

`TestEffectBandPixelDiff` compares the band-limited frame with the whole
layer flattened: **0 of 3,080,000 pixels differ**. GPU: band 13.9 ms vs
full 20.5 ms in one interleaved run, 68.3 vs 86.6 ms in another — a
**7–18 ms** win, consistent in direction with the original 13 ms present
A/B. Keep it.

The band limit also paints the body below the band directly. On the home
that body sits on opaque paper, where direct (subpixel) and canvas (grayscale)
text resolve to the same pixels — the 0 diff confirms it. If the body were
translucent, the two would differ; that is the case to test before applying
the band limit to another surface.

Effect variants, interleaved in one run so they see the same machine
(load ~10 and ~13; GPU p50 by command-buffer timestamps, 2200×1400):

| variant | GPU p50 | batches | pixel diff | verdict |
|---|---:|---:|---|---|
| no effect | 2.2 / 20.4 ms | 73 | reference | the cards alone |
| band-limited (committed) | 13.9 / 68.3 ms | 52 | **0 / 3.08 M** | keep |
| whole layer flattened | 20.5 / 86.6 ms | 2 | 0 vs band | 7–18 ms worse GPU; band wins |
| band, 3 levels | 17.9 ms | 52 | not measured | intermediate |
| band, 2 levels | 13.7 / 60.3 ms | 52 | **682 (0.02 %), max 1** | possible trade; quiet A/B first |
| band, 1 level (no blur) | 8.6 ms | 52 | visible (no band blur) | isolates the kernel at ~5 ms |
| half-res canvas | not built | — | softens the sharp band | reject |
| framebuffer-sampled | not built | — | expected 0 (linearity) | next structural try |

The two runs disagree on absolute times by 4–5× because the GPU was shared;
the orderings (band < full, fewer levels < more) held in both. The pixel
diffs are stable: they come from the same deterministic headless frame.

### 6.3 Half-resolution effect canvas

Not worth it, and not pixel-safe:

- The kernel already runs at down 2/4/8; halving the canvas does not change
  those factors.
- The only full-resolution work that halves is the downsample read of the
  band: `4 levels × 2200×212 px ≈ 1.9 Mpx` becomes ≈0.5 Mpx, plus the final
  composite 3.1 Mpx → 0.8 Mpx. At the observed effect throughput (roughly
  5 Mpx per 14–68 ms, i.e. 70–350 Mpx/s under load) that is **~2–10 ms**,
  not 18.
- The sharp level is part of the band: a half-resolution canvas softens the
  text and card edges in the band, which is a visible look change. To keep
  it sharp you would have to composite the sharp level at full resolution
  separately, at which point the saving is only the blurred levels' down
  passes.

### 6.4 Cached/incremental blurred backdrop

The frame model cannot express "only this band changed" for an effect:
`scene.Differ` works on ops, and an effect element's layer is a canvas whose
version changes whenever it is painted. A scroll changes the band's content
every frame, so a naive cache is always dirty. A correct cache would have to
keep a taller pre-blurred strip and shift it with the scroll, extending it
only where new rows enter; that is a tile/retained-layer feature (§5), not
an effect tweak.

### 6.5 Sampling what is already painted (the promising variant)

The backend can read the current render target: `readBackdrop` already
does `endEncoding` → downsample → two blur passes → reopen with `load` for
`scene.Effect` backdrops. A graded blur could paint the body **once**,
then read the band from the target, blur it, and composite it back, with no
effect canvas and no second body render.

Why it can be pixel-identical: for an opaque, constant paper colour `B`
and content `C` with alpha `a`, the current path computes
`blur(a·C) over B`; the framebuffer path computes
`blur(a·C + (1−a)·B) = blur(a·C) + B·(1−blur(a))`, which is the same over
`B`. The paper under the band is constant, and the header overlay is drawn
after, so it is not in the read. The risks are the window's translucency at
the edges and the mask/fade, which must still apply once. Estimated cost:
one band-sized read + the same two-pass blur at down 4/8, **well under the
current effect**, but this is not implemented. It is the first thing to try
after the present instrumentation.

---

## 7. Presentation

Facts from the code:

- `ringSize = 2` (`internal/gpu/metal/metal.go`). Each slot owns the main
  target's and every canvas's instance buffer. `prepare` calls
  `waitSlot` for the slot it is about to reuse, i.e. waits for the frame two
  back to complete.
- A presenter thread (`present.go`) fetches the next drawable while the main
  thread builds/draws; frames that arrive during a fetch are stashed and
  drawn when it lands.
- `presentsWithTransaction` is used only when the layer changes or a web
  view (hole) is present; ordinary scroll frames use `presentDrawable` +
  `commit`, so they present as soon as the GPU has them.

`present` as measured includes `waitSlot`, so it is an end-to-end
"can I submit and did the GPU finish the frame two back" number, not this
frame's GPU duration. At 120 Hz the budget is 8.33 ms; ring 2 is enough if
the GPU frame is ≤8.33 ms and a drawable is available each refresh. A third
slot only helps when CPU encoding is the long pole, which the report's
~1.2 ms outside present rules out; it adds a frame of latency. **Do not make
ring size the first move.**

The useful instrument: log separately (a) time in `waitSlot`, (b) time in
`nextDrawable`/`prefetch`, (c) encoding, (d) time from commit to completion.
If (b) dominates, the compositor is the limit; if (a)/(d) dominate, GPU
work is; if (c), the display list is. Only after that does a buffering
change make sense.

---

## 8. Text

Glyphs are cached in `internal/text/raster.go` under a key of font, glyph
id, scale, **subpixel phase** (`subX`), shade, subpixel flag, stroke and
shadow. Core Text quantizes placement to at most five positions within a
pixel, and fewer for larger type (`positions`: `ceil(100/(3·px))`, capped at
5); at 2x, 13 px text has 2 phases and 18 px text 1. A scroll therefore
introduces at most a couple of new atlas entries per glyph and then reuses
them; steady-state frames do not rasterise glyphs. The atlas repacks when
full (`MakeRoom`), which can cost one repainted frame, not a per-frame cost.

The earlier preview cache collapsed 1218 glyph instances to ~280 and did not
move present outside noise, and the shadow class was untouched. **Text is
not the budget.** The only text-related work worth doing is keeping glyphs
out of the effect canvas where they can be drawn directly (the band limit
already does this below the band).

---

## 9. What must change in mygo vs the app

**mygo (port deliberately):**

- the shadow cache in the painter (`ui/shadowcache.go`, `paint.go`,
  `runtime.go`), plus a way to bake at 16F (`scene.Image.Float` and the
  Metal canvas format) or an explicit decision to accept 8-bit on other
  backends;
- scissor the baked shadow blit to the caster core (next increment);
- device-pixel rounding of kept-layer bounds in `ui/effect.go` `layer`, and
  optionally a snapped-scroll mode in `ui/scroll.go`;
- a retained/tiled scroll layer in the scene + renderers, if the structural
  fix is pursued;
- present instrumentation in `internal/gpu/metal` (counters, not a look
  change).

**The app:**

- nothing for shadows: `Shadow(...)` stays as it is;
- if the framebuffer-sampled band blur lands, `GradedBlur` keeps its call
  sites; the gradient still states the band;
- the overview can prototype a tall cached canvas + snapped `ScrollState`
  without mygo changes, but only as an experiment (it must keep hit testing
  and the header overlay outside the bitmap);
- no look change is required by any adopted item.

---

## 10. Do not do

- **Half-resolution effect canvas.** The blur is already down 2/4/8;
  halving softens the sharp band and buys ~2–10 ms at best, not the 18 ms
  the kernel line suggests. Not pixel-safe.
- **`ringSize` as a first move.** Not the bottleneck; adds latency.
- **Trim or drop a shadow.** A look change, and shadows are only 1–8 ms.
- **Whole-card or preview cache without snapping.** It ghosts by
  construction (§4): the layer is recorded at one subpixel phase and blitted
  at another with a one-pixel-stretched bitmap.
- **Effect-removal tricks that pop.** Removing the band changes the look;
  the mask is free, the blur is the point.
- **CPU-side raster baking of shadows.** It needs the CPU/GPU match to be
  exact; the measured CPU-vs-Metal shadow diff is up to 2/255 on 6 % of
  pixels, and it links the raster renderer into every app.
- **8-bit shadow textures if bit-exactness is required.** 5 %/3-level; use
  16F (0.02 %/1-level) or do not cache.
- **A nine-patch before exact-size keys.** Only worth it with many sizes;
  integer aperture and 1:1 stretch are required to stay exact.
- **A glyph-atlas project.** Steady state already reuses glyphs.

---

## 11. Open questions (need a quiet machine)

1. **Where does `present`'s 79 ms go?** Split waitSlot / drawable / encode /
   completion. No load < 2 was available: this session's load was 10–64,
   with WindowServer on the same GPU. Until this is answered, no technique
   can be claimed to reach 8.3 ms.
2. **Does the original 60 ms "card content" reproduce quietly?** The
   offscreen nine-card frame is single-digit ms of GPU on an idle GPU; the
   present A/B may have measured queueing.
3. **Is two-level graded blur visibly banded at 144 Hz?** It differs on
   0.02 % of pixels by ≤1/255 in the harness; a human check on the external
   display is still needed.
4. **Is the framebuffer-sampled band blur pixel-identical** with the
   window's translucency and the header mask? The linearity argument holds
   on constant paper; the window edge needs a test.
5. **Real-window A/B of the shadow cache.** The app could not be linked in
   this worktree (`-lresolv`, then `-ltantivy_go`, with the Nix clang); the
   numbers here are GPU timestamps from the offscreen Metal renderer, not
   `present`. The prototype is committed and ready for that run.

---

## 12. Reproduce

In `mygo-muse-perf120` on `perf/shadow-texture`:

```
go test ./ui -run 'TestShadowTextureMatches|TestShadowTextureMatchesGPU|TestEffectBandPixelDiff|TestBlurDown' -v
MYGO_PERF_REPORT=1 go test ./ui -run TestPerfReport -v
```

`TestPerfReport` builds the nine-card view with direct and baked shadows and
the effect variants (plain, band, full, 3/2/1 levels) and draws them in turn (so they see the same machine), reporting GPU p50/p95 and
batches. `MYGO_SHADOW_TEXTURE=0` runs the app with direct shadows.

The app worktree is unmodified by the prototype except for this document.

External references used:

- Chromium, pixel-snapped composited offsets:
  <https://chromium.googlesource.com/chromium/src.git/+/cd60d08f2cb3ceb9fcb534f5cc8fa50d0825b8b3>
- Chromium `cc::NinePatchLayer` for window shadows:
  <https://chromium.googlesource.com/chromium/src.git/+/98a5913ac7c1df946d9ddf0187770db904307cb0>
- Impeller text-shadow cache and render-target eviction:
  <https://github.com/flutter/flutter/issues/194773>
- Impeller rrect blur fast path:
  <https://dart.googlesource.com/external/github.com/flutter/engine/+/bc4abcda6357c2d83a1aaee5fbe14548fcf59626>
- GPUI closed-form blurred rounded rect:
  <https://github.com/zed-industries/zed/blob/20a3f770/crates/gpui_wgpu/src/shaders.wgsl>
- Skia blur-mask cache keyed by rect size:
  <https://codereview.chromium.org/708073002>
- Core Animation `contentsScale`:
  <https://developer.apple.com/documentation/quartzcore/calayer/contentscale>
