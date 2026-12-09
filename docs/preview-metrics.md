# Preview metrics: one size model for every block

A note in the overview and in the wiki-link hover is drawn by
`features/notepreview` through `internal/ui/markdown`. Before this change each
block inside it decided its own size, and only body text listened to the card:
a table kept the editor's column floor, an image was capped at a card-scale
box regardless of the card's width, display math was always typeset at 18
DIPs, and Mermaid drew at its natural width and ran off the paper. The card's
height was a separate character-count guess, so the masonry and the preview
were solving different problems.

This document records what decided each block's size, the model that replaced
those per-block rules, the measured result at three card widths, and what
still does not scale.

Numbers below are DIPs. Card widths are 240, 330 and 460; the card's padding
is 20, so the content boxes are 200, 290 and 420 wide. A card is at most
`width / 0.7071` tall (A4) and at least `1.15 × width`.

## What decided each block's size before

The preview host set `BodyFontSize = 10 × scale`, `Padding = 0.01`,
`ContentWidth = 0`, `ImageMaxWidth = 240 × scale`, `ImageMaxHeight = 140 ×
scale`, `CompactTables = true`. With `ContentWidth` forced to 0, `View` filled
the window and every fallback width in the renderer became the editor's:
`inlineWidth()` returned 760, the image cap 720, the math cap 800. The card's
`scale` was `min(max(width/180, 0.8), 1.05) × 0.8`, which is 0.84 for every
card 240 wide or wider: body text was 8.4 DIPs and did not grow again.

| Block | Before: width | Before: height | Honoured `scale`? | Honoured the content width? |
| --- | --- | --- | --- | --- |
| Table | equal `Grow(1)` columns, each at its min-content width; the six-column fixture laid out at least 217 wide in a 200 box | rows of wrapped text, then clipped by the card | only through body size, with an `8` DIP floor | no: cells that did not fit were clipped at the table's right edge |
| Image | 39 × 118 for the 400×1200 fixture **at every card width**; width capped by `ImageMaxWidth`/`ImageMaxHeight`, not by the card | the cap, never the room left in the card | yes, but the whole block was width-independent above 240 | no: `maxW` fell back to 720 |
| Display math | 197 × 60 **at every card width**; `RenderMathVisual(…, 18, …)` | natural bitmap height | no: fixed 18 DIP type | only by `maxWidth` 800, so at 140 it was centered and clipped |
| Mermaid | natural layout width (371 for the fixture), drawn into a `FillWidth` box with `Layout(r.W)` | natural height (372), clipped by the card | no | no: fixed node sizes spilled past the 200 box |
| Code | body × 0.875, wrapping | wrapped lines, clipped by the card | yes | yes (wrap), the one block already following the type scale |
| Card height | `len(Source)` / chars-per-line × 17 + 72, clamped to `[1.15w, 1.414w]` | — | no | no: a table or image note got the same character guess as prose |

The result is visible in `images/preview-metrics/before/wide.md-240-light.png`:
the sixth column is not on the card, the fifth is cut mid-word, and the card is
only as tall as its character guess. The dark variants show the same shapes.

## The model

`internal/ui/markdown/metrics.go` defines one `PreviewMetrics` value and every
block renderer reads it:

```go
type PreviewMetrics struct {
    ContentWidth float32 // no block may exceed this
    Height       float32 // the preview's room; 0 means unbounded
    Scale        float32 // type scale, 1 at PreviewReferenceWidth
}
```

`PreviewMetricsFor(contentWidth, height, base)` derives the scale from the
content width, not the card: `clamp(width/180, 0.62, 1.05) × base`. At a content
width of 180 the body is 10 DIPs; the narrowest card content (about 140) draws
at 0.78; every card from content 189 up reaches the 1.05 cap, so a wide card
shows more of the note rather than a larger page — the same policy the old
`min(…, 1.05) × 0.8` encoded. The overview's usual 177-DIP content therefore
draws at 9.8 DIP body text instead of 8.4, and the narrowest card at 7.8
instead of 8.0: the hierarchy and the sheet are unchanged, the text is a little
larger where the old formula's `× 0.8` miniature bit hardest. A host with no measured width yet (the first
frame of an unmeasured masonry column) gets a conservative 160 DIP content
box and the 0.8 miniature.

`notepreview.Model` gains `Width`, and `Options.Preview` + `Options.PreviewBudgets`
carry the model into the renderer. The overview passes `cardWidth − 2×padding`,
the wiki hover passes its own content width, and the backlinks excerpt passes
its fixed column's content width.

### Width contract

- **Tables.** `previewTableWidths` measures every cell with the font it is
  drawn in (`ui.Context.MeasureText`), adds the cell padding, and
  `fitColumns` distributes the content width: if the natural widths fit, the
  extra is shared in proportion; if not, the widest columns give up the most
  with a floor (`2.4 × font`), and if even the floor total does not fit the
  columns share the width equally. The columns sum to exactly
  `ContentWidth − 2` (the table's border), so the table ends at the content
  box's right edge instead of being cut there. Cell text wraps to four lines
  and then ellipsizes. Math cells get their real column width instead of
  `(760 − 2)/columns`.
- **Images.** A preview image lives in one media band, `0.78 × ContentWidth`
  high. The source is fitted inside the band preserving aspect, never
  upscaled, and never wider than the content box. The band is the block's box,
  so the image is centered in it, and the card's height estimate knows the
  same number.
- **Display math.** Typeset at `18 × scale`, fitted to `ContentWidth` and to a
  band of `3.4 × MathSize`. The formula shrinks with the card instead of
  keeping 18 DIP type in a miniature.
- **Mermaid.** Every kind (Gantt, class, pie, state, sequence, flowchart) is
  parsed by one path and drawn through one `Diagram` + one painter
  `Transform(Scaling)`. The transform fits the whole drawing to
  `min(ContentWidth / naturalWidth, band / naturalHeight, 1)` at
  `scale × fit`; nodes, labels and line work scale together. The diagram's box
  is derived by the same function (`diagramHeight`) the height estimate uses.
- **Code** still wraps at the content width and follows `BodyFontSize × 0.875`.

### Height contract

- `EstimateBlocks(doc, metrics, limit)` walks top-level blocks in order,
  adding each block's height and the column gap, and stops once `limit` is
  reached. Media heights are exact by construction: `ImageBand()`,
  `MathBand()` and `diagramHeight()` are the same functions the renderers use.
  Text line counts use a rune-advance model (CJK 1 em, Latin ≈ 0.52 em, ×1.05
  for tracking) because the masonry cannot shape every paragraph of every note
  in a large vault.
- `PlanPreview(doc, metrics, chrome)` returns the room left above each
  top-level block. A media block takes `min(band, budget)`; if the budget is
  smaller than `MinMedia` (16 × scale) the block is **not drawn at all** — an
  image or diagram at the preview's foot is scaled or omitted deliberately,
  never silently cropped. Nested media inherits the enclosing block's budget.
- `notepreview.EstimateHeight` adds the chrome (eyebrow, fallback title) using
  the same rules `Render` draws with, and is what `vaulthome.cardHeight` now
  calls:

  ```go
  h := 2*padding + EstimateHeight(doc, meta, title, metricsFor(contentWidth), maxInner)
  return clamp(h, width*1.15, width/cardA4)
  ```

  The preview is then drawn with `Height = cardHeight − 2×padding`, so the
  card's room and the preview's model are the same function. `cardHeight` is
  cached per layout width and card index in `gridLayoutState`, so a card is
  estimated once per revision rather than once per walk, checkpoint and
  window.

### What it costs

`cardHeight` is no longer O(1): it reads the note's opening up to the tallest
sheet. On the 10k-note harness (852 DIP page, ~201 DIP cards) the first layout
takes **≈76 ms**, against **≈0.6 ms** for the old character count, and 50 KB
of cached heights. It happens once per revision/width, is spread over the
existing 2048-card layout slices (~15 ms a frame), and a scroll or a settled
resize does not repeat it. The walk stops at the card's maximum inner height,
so a 25-paragraph note costs its first screenful, not its source.

## Measurements

Fixtures (generated by `vaulthome/capture_test.go`): a six-column prose table,
a 400×1200 gradient image, `∫ e^{-x²} dx = √π`, a five-node top-down Mermaid
flowchart, and a mixed note (paragraph, 3-column table, `E = mc²`, LR diagram,
paragraph). Captures are at card widths 240/330/460, light and dark.

### Block geometry before → after

| Block | Card 240 (content 200) | Card 330 (content 290) | Card 460 (content 420) |
| --- | --- | --- | --- |
| Six-column table | before ≥217 wide, clipped to 200 → the fifth column cut and the sixth off-card; after **200 wide, 6/6 columns** | before 6/6, equal columns; after **290, 6/6, columns sized from cells** | before 6/6; after **420, 6/6** |
| Image 400×1200 | before **39 × 118**; after **52 × 156** | before 39 × 118; after **75 × 226** | before 39 × 118; after **109 × 328** |
| Display math | before **197 × 60** (clipped when content < 197); after **200 × 61** | before 197 × 60; after **207 × 63** | before 197 × 60; after **207 × 63** |
| Mermaid (371 × 372 natural) | before **371 × 372, clipped to 200 × 236** (54% of its width visible); after **156 × 156, fully visible** | before clipped to 290 × 339 (78% of width); after **215 × 215, fully visible** | before 371 × 372, fully visible; after **311 × 311** |
| Card height, mixed note | before **276** (character guess); after **338** (the blocks need the room) | 379.5 → 379.5 (minimum sheet) | 529 → 529 (minimum sheet) |

A block's box area as a share of the card's content box (content box =
`contentWidth × (cardHeight − 40)`):

| Block | before 240 / 330 / 460 | after 240 / 330 / 460 |
| --- | --- | --- |
| Image | 9.8% / 4.7% / 2.2% | **17.2% / 17.3% / 17.4%** |
| Display math | 24.9% / 12.0% / 5.7% | 25.7% / 12.3% / 5.9% |
| Mermaid | 292% / 140% / 67% of the box (the overflow is clipped away) | **51.2% / 46.7% / 47.1%** (fully visible) |
| Table | >100% wide at 240, clipped | 100% of the width, 6/6 columns |

The image row is the proportion complaint in one line: before, the same 39 ×
118 stamp on every card; after, the band grows with the card and the picture
keeps its 1:3 aspect. Math's type size is capped at the same 1.05 scale as body
text, so its box only grows with the width; at the narrowest cards (content
140) it is fitted to 140 × 43 instead of the old 197 × 60, which was centered
and clipped on both sides.

Whole-preview ink coverage (light captures, title and blocks together) moved
from 12.8% to 16.7% (table, 240), 12.2% to 20.5% (image, 240), 17.6% to 11.2%
(diagram, 240 — it shrank to become wholly visible), and 9.6% to 12.6% (mixed,
240). The full numbers are in the capture set; the ink area is not a quality
measure by itself, which is why the block boxes above are the primary numbers.

### Estimate vs rendered height

Rendered in an unbounded box at the same content width, measured through a
`ui.Handle` on the preview column:

| Fixture | content 200 | content 290 | content 420 |
| --- | --- | --- | --- |
| Table | −10.2% | −6.7% | +18.5% |
| Tall image | 0.0% | 0.0% | 0.0% |
| Display math | 0.0% | 0.0% | 0.0% |
| Mermaid | 0.0% | 0.0% | 0.0% |
| Mixed note | +1.0% | +1.0% | +0.9% |

Media is exact when the picture fills its band (the tall image does); a
picture smaller than its band keeps its own height, so an icon does not float
in air, and the card still reserves the band, which shows as blank paper at
its foot rather than a moved block. The table's error is one wrapped row
either way: the renderer measures real glyph widths, the estimate uses
rune advances, and a cell that wraps to one more or one fewer line moves the
whole row. The tests hold the table to 22% and every other fixture to 2%
(`notepreview/preview_metrics_test.go`). The card's *height* error is smaller
than that table: `cardHeight` uses the same estimate, and the `[1.15w, 1.414w]`
clamp means most cards sit on the minimum or maximum sheet — the estimate only
decides notes that fall between, such as the mixed note above.

### Captures

```
docs/images/preview-metrics/
  before/{wide,tall,math,mermaid,mixed}.md-{240,330,460}-{light,dark}.png
  after/…same names…
  before/overview-{light,dark}.png
  after/overview-{light,dark}.png
```

The before set is the same capture test run at `c06278b` in a pristine
worktree; the after set is the current tree. Regenerate:

```sh
cd native
PREVIEW_METRICS_CAPTURE=../../docs/images/preview-metrics/after \
  go test ./nativeui/workbench/features/vaulthome/ -run TestCapturePreviewMetrics
```

Capture sizes are 240/330/460 + 80 DIPs of margin; the overview is 1200 × 900.

## Tests

- `internal/ui/markdown/metrics_test.go`: scale bounds and base multiplier;
  `fitColumns` sums to the available width and respects the floor; no block
  paints past the content box at 140/200/290/420; a six-column table's last
  column is *laid out* inside the content box (this test fails on the old
  equal-column floor, which clipped instead); plan budgets decrease and reach
  zero; empty documents estimate zero.
- `features/notepreview/preview_metrics_test.go`: no ink past the content box
  for every fixture at four widths; a 400×1200 image is scaled with its aspect
  kept and never taller than the preview, and an image that cannot fit is
  omitted; the estimate matches the rendered height within 2% (22% for the
  table).
- `features/vaulthome/preview_metrics_test.go`: a card keeps its sheet shape;
  `cardHeight` is the clamped preview estimate; the room the card gives the
  preview covers what the preview draws; the chunked, checkpointed layout's
  slots equal `cardHeight`.
- `features/linkpreview/view_test.go`: a twelve-column table in the hover is
  laid out inside the hover's content box (the old hover put its last column
  at x=450 in a 356-wide box).

## What still does not scale, and why

- **Mermaid layout is scaled, not reflowed.** The diagram's node sizes and rank
  spacing are computed at one design size by `markdown/diagrams`, then the
  whole drawing is painted through a transform. Text scales with it, so a
  five-rank flowchart on a 200-DIP card is legible but small (about 7 px
  labels); a card cannot re-lay-out a graph. Reflowing at a smaller font would
  need a width-aware layout pass in the diagrams model.
- **An image's intrinsic size is unknown when the card height is chosen.**
  Reading it would mean a header read (or decode) per card in the masonry,
  which the 10k-note case cannot afford. The block reserves a band; a picture
  that fills it is centered exactly, a shorter one keeps its own height (and
  the card keeps the band's room as blank paper), and a very tall one is
  letterboxed by width. Caching intrinsic sizes per attachment would remove
  the band and the over-reservation.
- **Table height is one wrapped row uncertain**, as above. Exact agreement
  would need cell text shaped at layout time (the masonry's estimate has no
  `ui.Context`), or a two-pass layout with a visible reflow.
- **Text lines are estimated from rune advances**, not shaped; a paragraph can
  be one line off, and bold/italic tracking is not modelled.
- **Long notes still clip at the card's foot.** The A4 maximum is deliberate;
  the fade covers the cut, and the height budget skips media that would be
  cropped inside the visible part.
- **The first frame of an unmeasured masonry column** has no width: it uses the
  160-DIP fallback and the 0.8 miniature for one frame, then the measured frame
  replaces it. The measured grid path is the one that shows.
- **Inline math** in paragraphs still renders as Unicode text at body size
  (unchanged); only display math is typeset and sized.
- **Code blocks wrap** rather than scroll in a preview: a long line becomes
  several lines rather than a horizontal scrollbar, which is the old preview
  behaviour and keeps the card free of nested scrolling.
