# Where `present` goes: the split, the settings, and what it means for 8.3 ms

Measured 2026-11-29 on `perf/present-split-20261129` (app worktree
`muse-present-20261129`, based on `9941095`) with `mygo-muse-perf120` on
`perf/present-split` (based on `cd003012`, `ref-perf120-baseline` intact),
on the external **G27M7Pro, 144 Hz**, window 1100×700 at 2x on the
All-notes page with 9 cards. Load average is given per run; it was 2.9–4.4
for the table and 8–27 for the load series. There was **no window under
load 2** in this session; the table is relative evidence measured in the
same minutes.

## 1. What was measured

`MYGO_PRESENT_STATS=1` (with `MYGO_PRESENT_STATS_CSV=path`) instruments
`internal/gpu/metal`, off by default. Each `Render` and each deferred
draw (`finishPending`) records, in µs:

| bucket | what it is |
|---|---|
| `interval` | start of this `Render` to the start of the previous one (deferred draws included in the gap) |
| `waitSlot (ring)` | `prepare`'s `waitSlot`: `waitUntilCompleted` on the command buffer two frames back |
| `nextDrawable` | waiting for a drawable: the presenter's fetch (`take`) or an inline `nextDrawable` |
| `encode` | our CPU work: `prepare`'s build + `drawBuilt` + `commit`, **with GPU waits inside them subtracted** |
| `texture sync` | `waitLast` inside atlas/image uploads (also a `waitUntilCompleted`) |
| `waitCompleted` | every `waitUntilCompleted` in the frame: ring slot + texture syncs |
| `waitScheduled` | the sync path's `waitUntilScheduled` (frames that change the layer, or have holes) |
| `clip masks` | clip masks `gpu.Builder.clipTexture` rasterises on the CPU, and their area |
| `cpu` | the process's CPU time during the sample, to tell work from waiting for a shared machine |

There is **no `waitUntilCompleted` for the current frame inside
`present`**: completion is awaited by a *later* frame's ring slot (that is
what `waitSlot` is). A heavy frame therefore shows `waitSlot 0` — the GPU
finished while we were still encoding it.

## 2. The split at load 3–4 (p50 / p95, ms)

`2 ms` is the demo hook setting `homeScroll.Y` and invalidating every 2 ms
(faster than the display); `7 ms` is the same scroll paced at the display's
refresh, as the app's own animation / an input-driven scroll would be.

| run | n | load | interval | waitSlot (ring) | nextDrawable | encode | waitCompleted | present total | >8.3 ms | GPU frame (N-2) |
|---|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|
| ring2, 2 ms hook | 292 | 4.04–3.97 | 11.0 / 49.4 | 0.018 / 9.17 | 0.000 / 0.003 | 1.05 / 46.6 | 0.12 / 9.31 | 3.73 / 48.0 (mean 13.6) | 35% | 10.1 / 23.2 |
| ring2, 7 ms paced | 384 | 3.97–3.60 | 7.0 / 47.0 | 0.002 / 0.018 | 0.001 / 0.004 | 0.43 / 44.3 | 0.00 / 1.42 | 0.48 / 46.0 (mean 8.3) | 17% | 4.2 / 6.0 |
| ring2, 7 ms paced (rep) | 389 | 4.44–4.14 | 7.0 / 48.1 | 0.003 / 0.010 | 0.002 / 0.004 | 0.85 / 44.8 | 0.00 / 2.51 | 0.92 / 46.7 (mean 8.7) | 18% | 4.1 / 5.9 |
| ring3, 2 ms hook | 317 | 3.16–3.05 | 9.2 / 50.8 | 0.005 / 0.020 | 0.000 / 0.004 | 1.00 / 48.4 | 0.00 / 0.92 | 1.11 / 49.4 (mean 11.5) | 23% | 7.7 / 14.7 |
| ring3, 7 ms paced | 389 | 3.05–2.89 | 7.0 / 48.5 | 0.005 / 0.020 | 0.002 / 0.004 | 0.98 / 46.8 | 0.00 / 1.44 | 1.06 / 47.5 (mean 9.9) | 20% | 4.3 / 6.3 |

`encode` = build + draw + commit; draw is 0.02–0.09 ms and commit 0.01–0.02
ms, i.e. **encoding is all build**. The frame logs the same total: the
`MYGO_FRAME_STATS` present phase and the CSV agree within 1–2 ms of p50.

The distribution is two populations, and the median is the cheap one:

| | share | encode p50 | of which canvas / scene | clip masks p50 | present p50 | waitSlot |
|---|---:|---:|---:|---:|---:|---:|
| ring2, 2 ms: frames that draw a part | 76% | 0.95 ms | 0.73 / 0.19 | 0 | 1.56 ms | 0.07 ms |
| ring2, 2 ms: frames that redraw the cards | 24% | 42.5 ms | 19.6 / 22.6 | 18 (3.2 Mpx) | 43.9 ms | 0.00 ms |
| ring2, 7 ms: frames that draw a part | 83% | 0.34 ms | 0.26 / 0.08 | 0 | 0.42 ms | 0.003 ms |
| ring2, 7 ms: frames that redraw the cards | 17% | 41.2 ms | 18.8 / 22.4 | 18 (2.2 Mpx) | 42.3 ms | 0.00 ms |

The two numbers move together: correlation of mask pixels with build time
is **0.87–0.90**. A CPU profile of a 6 s paced scroll attributes **54% of
the process's samples to `raster.clipMasker.row`**, all of it under
`gpu.Builder.clipTexture` → `raster.ClipMask`
(`go tool pprof -top`: `clipMasker.row` 1.42 s flat / 2.77 s cum of 5.17 s;
`raster.coverage`, `clipMasking.at` and 10% `runtime.madvise` — the mask
images' allocation churn — follow it). **The frames that miss 8.3 ms are
missing it in our own CPU clip-mask rasterisation, not in the GPU, the
drawable, or the compositor.**

### What the masks are

Each rasterised mask was counted by cause (transformed clip, gradient or
image paint, a cut corner, reaching into a rounded one). On every heavy
frame, **all of them are `painted`**: `moved 0, cut 0, enclosed 0`, and
the raster time is 85–95% of the heavy build (`maskTime` 88.7 ms for a
104.4 ms build at load 15; 75.5 of 79.5 ms at load 10). They are not the
cards' rounded rectangles (those the shader can evaluate), they are the
**gradient masks on the scroll body and on each card preview**:

- `vaulthome/view.go` masks the whole scroll `body` with a linear
  gradient while the scroll edge is on and `Scroll.Y > 0.5` — a mask over
  the viewport, up to ~3.1 Mpx at 2x, whose gradient grows with `Scroll.Y`
  until `homeEdgeReach`;
- each card's preview box (310×416 px) is masked with a linear gradient
  fade (the `MaskLinearGradient` at the card's foot), 4–9 of them per
  frame as cards enter the damaged area;
- a smaller one is the ghost grid's fade in the empty state.

None is a transformed or rounded-corner clip, so the shader's
`rectCoverage` path (mode 0) cannot take them: the shader does not
evaluate gradient **masks**, only gradient fills.

### The mask fixes, assessed

The measured ceiling: removing the raster takes the heavy frame from
~42 ms to the non-mask part of the build (maskTime is 85–95% of it), i.e.
single-digit milliseconds. Two ways to get there:

1. **Share masks by geometry (prototype, `perf/mask-cache` in the
   isolated `mygo-muse-iso` worktree).** Key a mask by its clip shapes
   with the translation to the scissor's origin taken out, including the
   subpixel phase, and reuse the image with the sharing clip's own
   `maskArea`. It works: two identical gradient clips at different whole
   pixel offsets share one raster (`TestMaskSharedAcrossTranslation`),
   and an app capture at `Scroll.Y = 200` is **pixel-identical** (0
   differing pixels of 3.08 M) with a canonical mask area. But on the
   real page it shares only **≤ 3 of ~18 masks per frame**: the cards'
   previews sit at different subpixel phases (the grid pitch is not a
   whole number of device pixels), and the scissor's integer size varies
   by ±1 px with the phase, so exact keys rarely match. Making it hit
   needs a canonical mask area (the 0-diff capture used one) and a
   phase-quantised key (not exact), and it broke three internal
   mask-area invariants; it is a fragment, not the fix.
2. **Evaluate the gradient mask in the shader.** The scene already gives
   the mask's paint, stops and rect; the shader already evaluates
   gradients for fills. A mask whose shapes are an axis-aligned
   rectangle with a gradient (all of the ones measured) is then a
   gradient sample times the rect's coverage, with no CPU raster at all.
   It needs a mask-paint path in `shader.metal` and the mask's paint in
   the instance (a few fields or a stops slice), which is the larger
   change, but it removes the cost entirely rather than sharing part of
   it. This is the one to take.

Round-corner coverage in the shader (the original hypothesis for (b))
does not apply to these masks: they are gradient masks, not rounded
clips.

## 3. The 79 ms: what it was and what it is not

`present` p50 did not reproduce as 79 ms on this tree. The load series:

| load | config | n | present p50 / p95 / mean | encode p95 | waitSlot (all waits) | GPU p50 | >8.3 ms |
|---|---|---:|---:|---:|---:|---:|---:|
| 3–4 | ring2, 7 ms paced | 384 | 0.5 / 46.0 / 8.3 | 44.3 | — (0.02 ms ring) | 4.2 | 17% |
| 7.9–9.0 | ring2, 2 ms | 158 | 15.8 / 104.0 / 30.9 | 103.9 | 2.0 / 21.7 | 23.4 | 70% |
| 17.9–21.0 | ring2, 2 ms | 86 | 21.6 / 141.9 / 45.6 | 89.7 | 16.4 / 51.3 (all waits) | 43.2 | 59% |
| 23.7–26.9 | ring2, 2 ms | 61 | 5.5 / 196.9 / 48.0 | 166.2 | 0.014 / 37.0 | 39.9 | 48% |

(At load 18–27 the older runs predate the slot/texture split, so
`waitSlot` there is all `waitUntilCompleted`.) Two things are stable
across every load: **`nextDrawable` is ~0**, and the CPU encode is the
bucket that makes the p95, except under GPU contention where the ring-slot
wait grows with it. The old 79 ms p50 sits above everything measured here,
even at load 27, and the old tree is not in this worktree to A/B. Its own
log shows why this tree is different: every one of its scroll frames
rebuilt the whole frame (from frame 9 on: `150 instances in 19 batches`,
the body inside the effect canvas, present 95–140 ms), while on this tree
76–83% of scroll frames draw only a part (0.3–1.6 ms) and 17–24% redraw
the cards (42 ms). The old number was a whole-frame rebuild every frame;
this tree draws most scroll frames partially. What remains of the slow
frames is the clip-mask cost above, and two A/Bs (each at load ~3.5, 2 ms
hook) confirm that neither the effect layer nor the shadow texture is what
the slow frame is waiting on — they only move the same masking work
around:

| variant | present mean | heavy frame | masks / area |
|---|---:|---:|---:|
| band-limited effect, baked shadows (baseline) | 13.6 ms | 42.5 ms (canvas 19.6 + scene 22.6) | 18 / 3.2 Mpx |
| whole-layer graded blur (`gradedBlurBandLimit=false`, temporary) | 7.9 ms | 20.0 ms (canvas only) | 9 / 1.8 Mpx |
| direct shadows (`MYGO_SHADOW_TEXTURE=0`) | 9.1 ms | 42.6 ms | 18 / 3.0 Mpx |

The whole-layer variant is a visual change and not a candidate; it is
reported because it halves the slow frame at this load by rasterising half
the mask area in the canvas instead of both canvas and scene — the same
CPU work, in a different bucket. Baked versus direct shadows does not move
the slow frame.

## 4. The layer and display, as found

Logged at startup with `MYGO_PRESENT_STATS=1`:

```
mygo: present display: "G27M7Pro" maximumFramesPerSecond=144, layer-backed=yes, window at {772 -1266 987 878}
mygo: present layer: maximumDrawableCount=3, presentsWithTransaction=yes, displaySyncEnabled=yes,
      allowsNextDrawableTimeout=yes, framebufferOnly=no, maximumFramesPerSecond=no (not implemented) (0)
```

- The window is on the **G27M7Pro (144 Hz)**; the built-in panel (60 Hz, and
  not ProMotion) was never used. Placed at `{500 -1200 1100 700}`, drawn at
  2x (a screenshot of the window is 2200×1400 px).
- `maximumDrawableCount = 3` (`metal.New`, macOS 10.13+: the layer has the
  setter, so the pool is 3, not Core Animation's default 2).
- `presentsWithTransaction` is **yes at creation, and set per frame**: it is
  on only for frames that change the layer or show holes (web views); the
  CSV flags show `sync` on 1–4% of scroll frames. Ordinary scroll frames
  use `presentDrawable` + `commit`.
- `displaySyncEnabled = yes` (`respondsTo` is true; the toolkit never sets
  it, so this is Core Animation's default: presentations are display
  synchronised).
- `allowsNextDrawableTimeout = yes` (default; `nextDrawable` may block up
  to 1 s — it is not blocking in practice: 0 ms p50, ≤ 0.005 ms p95).
- `maximumFramesPerSecond` is **not implemented on macOS** (`respondsTo`
  false); the rate comes from `NSScreen.maximumFramesPerSecond` (144) for
  the display link and its fallback timer. The measured tick is 7.0 ms.
- `framebufferOnly = no`, because effects read back the drawable.

No configuration problem was found: the window is on the right display, the
pool is 3, and the drawable wait is nil.

## 5. Did the demo hook inflate `present`?

Yes, but **not through a drawable/vsync wait**. At load ~4, the 2 ms hook
vs the 7 ms paced scroll: present mean 13.6 → 8.3 ms, share over 8.3 ms
35% → 17%, heavy (card-redrawing) frames 24% → 17%, GPU frame p50 10.1 →
4.2 ms, ring-slot p95 9.17 → 0.018 ms. `nextDrawable` stayed 0.000/0.003 ms
in both. The hook asks for more frames than the display presents; the
extra frames queue behind the GPU and a larger share of them redraw the
cards, so the per-frame present distribution worsens — it is not a hidden
drawable wait inside present. **The 7 ms paced numbers are the ones a real
input-driven scroll would pay**; the 2 ms hook overstates present by ~60%
in the mean and by ~2× in the share over budget.

A real-wheel comparison was attempted (`CGEventCreateScrollWheelEvent2` +
`CGEventPostToPid`, 7 ms, one pixel-unit notch each): the app received no
scroll (`scroll=0`), i.e. the process lacks input-injection permission.
The 7 ms paced hook is the surrogate; it scrolls the same page at the same
velocity and requests frames once a refresh.

## 6. `ringSize` 2 → 3

One-line change, same commits otherwise, measured back-to-back:

| | present p50 / p95 / mean | >8.3 ms | heavy frame build | ring slot p95 |
|---|---:|---:|---:|---:|
| ring2, 7 ms paced | 0.48 / 46.0 / 8.3 | 17% | 41.2 ms | 0.018 ms |
| ring3, 7 ms paced | 1.06 / 47.5 / 9.9 | 20% | 42.1 ms | 0.020 ms |
| ring2, 2 ms hook | 3.73 / 48.0 / 13.6 | 35% | 42.5 ms | 9.17 ms |
| ring3, 2 ms hook | 1.11 / 49.4 / 11.5 | 23% | 43.3 ms | 0.020 ms |

The slot wait is not the bottleneck: at display pace it is microseconds,
and the frames that miss the budget wait for **nothing** (slot 0) — they
are still being built. A third slot does not touch the 40 ms build. Do not
grow the ring for this.

## 7. Conclusion

**The 79 ms was not shading, a drawable wait or the compositor: on this
tree every slow frame is our own CPU build of the frame, dominated by
rasterising the linear-gradient clip masks of the scroll edge and of each
card preview (18 masks, 2–3 Mpx) whenever a scroll frame has to redraw
them (17–24% of frames, 40–46 ms each, p50 `waitSlot` 0, `nextDrawable`
0); therefore the 8.3 ms comes from removing that raster — evaluating the
gradient mask in the shader (the one to take), or not re-masking the
scrolling content at all — not from ring size, `nextDrawable`, the effect
layer, or sharing masks by geometry (pixel-identical as a prototype, but
it only hits ≤3 of 18 masks per frame at exact phases).**

The next experiment, with this same instrument: give `shader.metal` the
mask gradient (paint, stops, rect) the way it has the fill gradient, and
have `Builder` choose that path for masks whose shapes are one
axis-aligned rectangle with a gradient. Keep the CSV as the acceptance
measure: heavy-frame `build` should fall from ~42 ms toward the cheap
frame's ~0.5 ms, and the share over 8.3 ms from 17–24% to single digits;
the pixel tests of `gputest.MaskedClipScene` and an app capture at
`Scroll.Y = 200` are the exactness check.

## 8. Reproduce

- Instrumentation: `mygo-muse-perf120` branch `perf/present-split`;
  `MYGO_PRESENT_STATS=1 MYGO_PRESENT_STATS_CSV=/tmp/x.csv`.
- Harness (not committed): `/tmp/present-split/` — `run.sh TAG [scroll|paced|wheel|idle]`,
  `parse.py` / `table.py` (p50/p95 over the `PERF120 BEGIN`/`END` window,
  idle frames excluded), `frames.py` (cross-check against
  `MYGO_FRAME_STATS`), `screens.m` (display arrangement), `cpu-*.prof`
  (the profiles in §2).
- Env for a run: `MUSE_WORKSPACE=<9-note vault> MUSE_HOME=1
  MUSE_COLLECTION=all MUSE_PERF120_X=500 MUSE_PERF120_Y=-1200
  MYGO_FRAME_STATS=all MYGO_PRESENT_STATS=1`.
