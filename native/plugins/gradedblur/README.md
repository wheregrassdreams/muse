# gradedblur

A plugin-side graded blur for Muse: an element's own pixels, blurred by a sigma
that follows a linear-gradient mask, as the mygo fork's `Element.GradedBlur`
did. It is built from the public `ui/shader` API, so it needs no core patch:

```go
body.Effect(gradedblur.Tint{Angle: 180, Sigma: 10, Stops: []gradedblur.Stop{
	{Alpha: 1, At: 0}, {Alpha: 0, At: 0.16},
}})
```

It is a nested Go module (`muse/plugins/gradedblur`), not imported by the app
yet. Its tests run through the native workspace:

```sh
scripts/go.sh -C native test ./plugins/gradedblur -count=1 -v
```

## What it does

`Tint` implements `ui.Effect` by delegating to one `ui/shader` effect:

- the element and its children render into the effect's layer;
- a `LayerEffect` shader reads that layer with `layerAt`/`layerSample` (image 3,
  `shader.LayerImage`), evaluates the mask's alpha at the pixel's position along
  the gradient's line, and sets the Gaussian's sigma to `Sigma × alpha`;
- the kernel is a fixed 9×9 grid of taps at ±0.75σ and ±3σ (`tap` in the
  shader), so 81 samples per blurred pixel, 1 where sigma is under 0.35 DIP;
- taps and weights are premultiplied, and the result is divided by the weights'
  sum over all four channels: a translucent element keeps its own alpha instead
  of growing an opaque grey block.

`MaxSampleOffset` is 3σ (30 DIP at `Sigma: 10`), which is the layer's margin —
the Gaussian's reach, not a limit of the API.

## Measurements (2026-12-01, this machine)

The numbers below are the reason the app does not use this plugin yet.

### Headless (`ui.Tester`, 900×680 at scale 1, the 40-card fixture home, scrolled)

Measured through `vaulthome.Render`, 10 frames per variant, scroll 200:

| edge | frame |
| --- | --- |
| no edge | 17–34 ms |
| fork `Element.GradedBlur` (band-limited) | 109–282 ms |
| this plugin, 81 taps | **4.8–6.7 s** |
| this plugin with `Sigma: 0` (identity) | 383–719 ms |
| the effect's layer alone, no shader | 117 ms |

The `vaulthome` package's tests went from 14.8 s to 261.9 s with the edge
switched to the plugin.

Where the time goes: `ui.Effect` has no band, so the whole body (612k px at
900×680) is layered every frame, and the CPU shader interpreter runs on every
one of those pixels — about 1 µs a pixel even for the identity path. The blurred
band (106 px tall, 900 wide) then adds 95k × 81 = 7.7M samples at ~0.8 µs each.

### Real window (Metal, `MYGO_FRAME_STATS=all`, 46-note home, scripted scroll)

Window 1065×633 DIP at 2x (both binaries captured 2130×1266 px), 12 s of
scrolling. Because the machine was loaded by other work during the runs, the
runs are interleaved, and the second pair matches the first pair's shape rather
than its absolute values:

| run | frames | total p50 / p95 | present p50 / p95 |
| --- | ---: | ---: | ---: |
| fork `GradedBlur` | 574 | 3.80 / 20.40 ms | 1.00 / 17.70 ms |
| this plugin | 554 | 4.20 / 14.70 ms | 1.00 / 10.20 ms |
| fork `GradedBlur` | 409 | 7.20 / 31.50 ms | 3.10 / 28.80 ms |
| this plugin | 490 | 5.50 / 28.90 ms | 1.20 / 25.80 ms |

So the GPU path is not slower — one shader pass is at least as cheap as the
fork's four composited blur levels. At 2x the band is 2130 × 212 = 451k px, so
37M samples a frame, and the effect layer is the full window (~11 MB) instead of
the band (~1.8 MB); the layer is transient, so it is redrawn every frame the
element paints, even when its pixels did not change.

### Fidelity: the blocker

The 9×9 kernel is too sparse to prefilter text at σ = 10 DIP (20 px at 2x), and
`layerSample` offers only bilinear filtering, which cannot stand in for a box
prefilter. Against the fork path on the headless home at scroll 200, per
channel, three rows through the edge:

| rows | plugin vs fork (max / p95 / mean) | no edge vs fork |
| --- | --- | --- |
| 0–30 (fade ~0) | 7 / 2 / 0.72 | 35 / 12 / 2.87 |
| 30–76 | 69 / 13 / 2.40 | 71 / 19 / 3.38 |
| 76–110 (fade ~1) | 99 / 51 / 8.66 | 37 / 8 / 1.29 |
| 110+ | 0 / 0 / 0 (exact) | 0 / 0 / 0 |

Below the band the plugin is pixel-identical to the element, as it should be.
Inside it the sparse blur is *farther* from the approved look than leaving the
content sharp: on glyph edges it reads as a crosshatch in the real window, where
the fork's path reads as a smooth smear.

## Options, if this is to be adopted

1. **More taps** (13×13, 25×25): quality improves slowly and cost is O(σ²);
   25×25 is 262M samples a frame at 2x and would still alias (5 px tap spacing),
   and the headless tests move from seconds to minutes.
2. **A downscaled blur buffer**: render the layer into a canvas at 1/4 (or 1/8),
   run one 9×9 pass there, upsample — the fork's own algorithm (box prefilter,
   then Gaussian). GPU cost stays in this range and the headless cost falls to
   ~150–250 ms a frame, but it needs two or three canvases, which is the
   "compositing canvases" the review asked to avoid.
3. **A toolkit effect** (the `plugins/glass` shape, `scene.Effect` with the
   renderers' blur passes): a band and a proper kernel come for free, and it is
   not a core API — but it is a change inside the mygo module, and this task
   keeps the toolkit untouched.
4. **Keep `Element.GradedBlur`** until one of the above holds.
