# Block action controls — an audit

**Scope.** The small buttons a block shows for its own operations: table, image,
code block, math, mermaid, and the image preview overlay (lightbox). Analysis
only. No product code was changed; the renders live under
`/tmp/block-actions/` and are not committed.

**Branch / revision.** `lab/block-actions-audit` at `0a5c9f95`, worktree
`/Users/zane/Workspace/code/worktrees/muse-block-actions-audit-20261206`.
Carried into `lab/block-family` (2026-12-06) so the backlog's reference resolves;
§5's P0 and P1 are implemented on that branch (see
`docs/visual-consistency-log.md`, 2026-12-06).

**Method.** Every number below is read from the code at the cited line, not from
a comment; every contrast figure is WCAG relative luminance computed from the
composited sRGB values; every placement claim has a render at 2× in both
appearances (`/tmp/block-actions/run2/`, 1400×900 DIP at 2× = 2800×1800 px,
`MUSE_SHOT_DIR` shot harness, deleted after the run). The renders are named in
§1.7.

---

## One-screen summary

One job — "act on this block" — is worn by **four different controls**, and only
one of them is the family the app rebuilt in the last two days.

| # | family | where it is used | square | corner | glyph | surface at rest | states it has |
| --- | --- | --- | --- | --- | --- | --- | --- |
| **A** | block action row (`actionbutton`/`blockactions`) | table, image, mermaid preview | **30** | **10** | 16 DIP, **1.5 stroke** (`icons.Fine`) | paper at 72 % + 1 DIP `PaperBorder` + `(0,1,2)` shadow; **liquid glass** when `Frost*` | hover raises paper to 0.88 / glass tint +0.04; press 0.96 / +0.08; no disabled; glass grows 1.1 DIP × 0.45 DIP |
| **B** | painted text label (`paint.go`) | code block, mermaid block | n/a (text at 0.7 em ≈ 9.8 DIP) | 4 (mermaid hover wash only) | **the word itself** | none | code: **none at all**; mermaid: accent wash at 12 % |
| **C** | chrome control (`imagedocument.controlButton`) | image page; the header, tab strip and sidebar already had it | **28** | **7** | 16 DIP, **2.0 stroke** (registered/catalog) | **none**; `SurfaceHover` on hover | quiet ink → primary ink; disabled = quiet ink at 35 %, press inert |
| **D** | lightbox chip (`imagepreview.toolbarButton`) | image preview overlay only | **30** | **10** (close: 15, a circle) | 16 DIP, **1.5 stroke** | **clear glass** + paper tint 72 % over the near-black scrim | hover tint +0.04, glass grows; **no disabled** |

The five things that matter:

1. **The same action has four bodies.** "Source" is a 30 DIP glass chip on an
   image, a 30 DIP glass chip on a table, a muted word inside a code panel, an
   accent word beside a diagram, and **nothing at all on math**
   (`production_layout_host.go:986` has no control). "Preview" is a 30 DIP glass
   chip on the image, a 28 DIP borderless mark on the image page, and a 30 DIP
   glass chip in the lightbox.
2. **The written language describes family A, and the newest surface work
   contradicts it.** §16 of `docs/visual-language.md` specifies the 30/r10/16-at-1.5
   chip as the block action row; the 2026-12-06 image-viewer case doc and log
   (`docs/visual-consistency-log.md:16-21`) establish 28/r7/16-at-2.0 borderless
   as the chrome control, and §10's quiet→primary ink ladder applies to both. So
   the question is not "which is the rule" but "which rank a block action belongs
   to" — and the app already has a third, denser rank (24/r6/14) for actions
   inside content.
3. **Glass is not a material in our language, and it is used for two different
   jobs.** It is the toolkit's `plugins/glass` shader, wired in exactly one place
   (`actionbutton.go:204`). Over a photo in the light appearance it does a real
   job (it bounds the backdrop so a light chip stays a chip); over a table it
   frosts paper into paper; and in the dark appearance over a bright photo it
   does not even do the first — the row's white-54 % ink measures **2.90:1** on
   the toned chip. Details and numbers in §2.
4. **The two text labels fail the ink floor.** Code's language label is
   `TextMuted` at 0.75 alpha = **3.29:1** on paper; mermaid's "Source" link is
   accent red on paper = **3.93:1** (`paint.go:406-414`, `:581-607`). §10's floor
   for words is 4.5:1. Neither is an element: no accessible name, no Tab stop, no
   tooltip (`input_production.go:665`, `:619`).
5. **The lightbox does not tell the truth at its limits.** At 10 % its zoom-out
   looks exactly like it does at 100 % and still dispatches
   (`view.go:301-302,323-330`); the image page at the same 10 % fades the mark to
   35 % and goes inert
   (`imagedocument/view.go:312-345`). The app wrote that rule on 2026-12-06 and
   the overlay did not get it.

The shape of the answer (§3-§5): the block action becomes the **row-action step
of the chrome family — 24/r6, 14 DIP glyph at 2.0**, which the inspector already
uses; one anchor (the block's own top-right, inset 8, over its face) for all five
block types, with the plate as the separator; family D is deleted and the
lightbox reuses family C's row on its scrim. Glass survives only if we define
it; otherwise the image row needs one new semantic (an "over-media chip"),
because a paper chip's shape fails on a white photograph and the current glass
chip's ink already fails on one in dark.

---

## 1. Inventory, per surface

Measurement basis: sizes are DIP; corner radii are DIP; colours are the
composited sRGB the renderer produces; "ink" is the glyph token; "a11y" is the
accessible name as the toolkit exposes it (`Label`), which for these controls is
also the tooltip.

### 1.1 Table

| control | position | square | corner | fill | border | ink | icon | states | a11y |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Source (`源码` / "Source") | block action row, inset **8** from the *visible* table's top-right, **overlapping the last header cell** | **30** | **10** | paper 72 % over **regular glass** | 1 DIP `PaperBorder` | `SidebarIcon` (black 62 % / white 54 %) | `icons.Fine("code-xml")`, 16 DIP, **1.5 stroke** | hover: glass tint +0.04, pane grows 1.1/0.45 DIP; press +0.08; **no disabled** | **"Source"** (label + tooltip), role button, focusable, no focus ring |
| Cell menu (kebab) | the last 12 DIP of every cell's right edge | 12×24 hit, **12×24 plate** | 5 | `TableControlBackground` `#ededed` / `#333335`, **only on hover** | none | `TableControlInk` `#8b8b88` / `#b0b0ad` | **hand-painted dots**, 2 DIP, 4 DIP apart | drawn only while hovered or near (`tableui.go:343`) | "Table cell r,c alignment" (label), tooltip "Table column alignment" |
| Add row / add column | a 24 DIP strip hugging the table's bottom and right edges, inset 10 from the corner | 24 tall (row) / 24 wide (column) | `min(w,h)/2` → **a pill** | `TableControlBackground`, hover only | none | `TableControlInk` | **hand-painted plus**, two 8×2 / 2×8 rects | hover/proximity only (`tableui.go:105`); press inserts | "Add row below" / "Add column right", label + tooltip, **not a button role, not focusable** |
| Row / column handles | in the table's top/left margin strips | grip box 12×26 | — | none | none | grip dots, alpha 0.28 rest / 0.5 hover / 0.85 held | **six painted dots** (`grip.go:26-31`) | rest/hover/held, drag | none (drag-only) |

Files: `native/nativeui/workbench/features/editor/virtual_view.go:957-1000`
(`tableSourceActionsView`), `:837-838` (build order), `blockactions.go:14-109`,
`actionbutton.go:45-97` and `:126-220`, `navigation_host.go:1508-1513`
(`showsSourceControl`), `blocks/table/tableui.go:63-133` (`EdgesView`),
`:287-359` (`CellMenus`), `:361-379` (dots and colours),
`native/theme/markdown.go:28-29,41-42`.

**Prose.** The table shows exactly one action, and it is the *only* thing in the
table that belongs to family A. It is a 30 DIP frosted chip with a hairline and a
soft shadow, floating 8 DIP inside the table's visible top-right corner. Because
the bounds are `tableViewportWidth` (the visible box, `virtual_view.go:1003-1008`)
the chip's x follows the horizontal scroll; with a wide table it sits at the
window's right edge, not the table's. In the render it lands **inside the last
column's header cell** — the Gamma header's right edge is under the chip
(`band-table-hover-light.png`: table right edge 1180 DIP, chip 1140–1170, cell
starts at 949). It does not cover the word "Gamma" only because this column is
wide; a narrow last column would be covered. The rest of the table's own chrome
is a *different* rank: 12×24 kebab, 24 DIP pill strips, six-dot grips, all painted
by hand, all hover-only, and all in `TableControlBackground`/`Ink` rather than a
theme surface token. Of the table's own chrome, only the kebab is a
`ui.ButtonBase`.

### 1.2 Image

| control | position | square | corner | fill | border | ink | icon | states | a11y |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Preview (`图像预览` / "Image Preview") | block action row, inset 8 from the **picture's** top-right, on the picture | **30** | **10** | paper 72 % over **clear glass** | 1 DIP `PaperBorder` | `SidebarIcon`; **dark over a bright photo = 2.90:1** (fill 104, ink 187) | `icons.Fine("zoom-in")`, 16, 1.5 | hover +0.04, grow; press +0.08; no disabled | label + tooltip |
| Source (`源码`) | same row, left of Preview (the row reverses, so the first action is rightmost) | 30 | 10 | same | same | same | `icons.Fine("code-xml")`, 16, 1.5 | same | label + tooltip |
| Resize grip | lower-right corner of the picture, inset 6 | 10 DIP arms, 2 DIP stroke | 4 DIP elbow | none | — | `Text` at 50 % | **hand-drawn bracket** (`paint.go:826-850`) | hover-only | none (drag-only) |

Files: `virtual_view.go:882-950` (`imageActionsView`), `:905-908` (settled box
while the picture is entered), `:911-913` (a picture narrower than
`imageActionRowWidth` = 2×30 + 6 + 2×8 = **82 DIP** shows nothing),
`blocks/media/image_geometry.go:56-58` (`GripRect`), `paint.go:812-850`.

**Prose.** Two glass chips sit on the photograph itself, 8 DIP inside its
top-right corner, sourced from `FrostClear` because "the row sits on the picture:
clear glass keeps its colours" (`virtual_view.go:932`). This is the only block
whose controls are guaranteed to be over an arbitrary bitmap, and it is the only
block where the fill has to do work (§2). The render pair
`band-picture-rest-*` / `band-picture-hover-*` shows the chips as pale rounded
squares over the photograph in light, and as **mid-grey plates with light ink in
dark**; at rest they are invisible (the row is hover-only). In dark over the
photo's bright sky the glyph measures **2.90:1** (fill 104, ink 187 sampled from
`band-picture-hover-dark.png`), under both the 4.5:1 text floor and the 3:1
non-text floor. The picture also carries a hand-drawn resize bracket at its
lower-right, at `Text` 50 % — a second, quieter affordance in a completely
different medium (a painted polyline, no plate, no label).

### 1.3 Code block

| control | position | size | corner | fill | ink | icon | states | a11y |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Language label, which is also the source toggle | **inside the code panel**, right-aligned on the panel's first line, inset 0.6 em from the content edge | text at **0.7 em** of body (≈ 9.8 DIP at 14 DIP body) | none | **none** | `muted` at **0.75 alpha** → **3.29:1** on paper | none — it is the language string (`go`) | **no hover state, no focus, no press feedback**; always visible while the block is drawn | **none**: a paint overlay, not an element; no label, no role, no Tab stop |

Files: `production_layout_host.go:808-818` (the label string),
`paint.go:406-414` (the paint), `input_production.go:665-677` (`codeLabelAt`,
hit box `l.x+l.w-6em … l.x+l.w` × `l.y … l.y+1.4em`), `:572` (pointer cursor),
`navigation_host.go:1526-1542` (`toggleSource`).

**Prose.** The code block does not have a control in the button sense. It has a
word — the fence's language — painted at `0.7 em` in `muted.Alpha(0.75)` on the
panel's first line, and a generous invisible hit box around it. Clicking it
toggles the fence and the source. This is the most legible of the three text
surfaces (it is always visible) and the least discoverable (nothing says it is
clickable: no hover change, no chip, no icon, no tooltip, and the cursor is the
only cue). It is also the only one whose "off" state is the block's normal
rendered state, so the label doubles as a state marker ("go") and a button
("show source"), which is why the 3.29:1 ink has survived review: it reads as
metadata, not as a control. `band-code-rest-light.png` shows it as a faint "go"
in the panel corner.

### 1.4 Math

| control | position | size | corner | fill | ink | states | a11y |
| --- | --- | --- | --- | --- | --- | --- | --- |
| **none** | — | — | — | — | — | — | — |
| Inline math preview card (a different object: the hover preview, not a block action) | floats under the inline formula | formula + 24 DIP padding | 8 | `theme.Background` (opaque) | theme text / muted error | appears on hover of an inline `$…$` | none |

Files: `production_layout_host.go:984-1014` (`mathView`) draws only the typeset
object, or the TeX above it while the caret is inside; `blocks/media/math_preview.go:29-54`
for the inline card; `block_capabilities.go:58-61` declares
`CapCopySource, CapSourceView` for math, but `blockcaps/menu.go:38-53` only ever
produces Open / Copy / Expand items, and math declares no `CapExpandable` — so
**`CapSourceView` for math is unreachable dead capability**: there is no visible
control and no menu item. `band-math-rest-light.png` is an empty band: the
formula, and no control anywhere.

**Prose.** Math is the outlier that makes the rest look accidental. The block
renders a centred formula on the page (no panel, no label, no corner) and the
only way to see its TeX is to put the caret in it. It declares the same copy
and source-view capabilities as a code block, but only the copy reaches the UI
(through the block menu); the source view has no control and no menu item. If the
goal is "table / image / code use one language", math must get the same row as
code; today it is the one surface where there is nothing to restyle.

### 1.5 Mermaid

| control | position | size | corner | fill | ink | icon | states | a11y |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Source / Chart (`源码` / `图表`) | inside the panel, immediately left of the language label on the first line | text at **0.7 em** | 4 | **none at rest**; accent at **12 %** on hover, padded 4/2 | `accent` → **3.93:1** on paper | none | hover wash only | **none** (paint overlay) |
| Language label `mermaid` | after the link, right-aligned | 0.7 em | none | none | muted 0.75 | none | none | none |
| Diagram preview hot corner | top-right of the diagram, `x = w − 2.35 em`, `y = 0.18 em`, `1.65 em × 1.25 em` | ≈ 23×17 DIP at 14 DIP body | — | **none — nothing is painted** | — | **none** | **invisible**, always live | **none**: a hit rect with no mark, no label, no focus |
| (the mermaid *preview* overlay, a separate surface) | bottom-right of the canvas | 30 | 10 | clear glass | 16, 1.5 | `zoom-out`, `zoom-in`, `maximize` | same as A; plus a text `×` close button in the top bar | labels |

Files: `paint.go:581-607` (`paintDiagramToggle`), `:406-414` (label),
`input_production.go:597-599` (`diagramPreviewControlRect`), `:619-632`
(`diagramToggleAt`), `:634-643` (`diagramPreviewAt`), `:268-277` (the click
dispatch), `app.go:943` (the app wires `OnDiagramPreview`), and
`features/mermaidpreview/content.go:98-145` (the overlay's own row and its
`ui.Button(c, "×")` close).

**Prose.** Mermaid inherits the code block's label and adds a second word to its
left — "Source" or "Chart" — in accent, with a faint accent wash on hover. So a
mermaid block has *two* painted text controls where a code block has one, and
neither is an element: no accessible name, no keyboard path, no tooltip. On top
of that, the top-right corner of the *diagram* is a live, invisible button that
opens the full-screen preview: the rect exists in the hit test
(`input_production.go:597`), the app wires the callback (`app.go:943`), and no
paint call anywhere draws a mark or a label there. A reader can only find it by
clicking the corner of a diagram and being surprised by a modal. This is the
single worst control in the audit, because it is not merely inconsistent — it is
undiscoverable and unlabelled.

### 1.6 Image preview overlay (lightbox)

| control | position | square | corner | fill | border | ink | icon | states | a11y |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Zoom out | top-right of the window, inset **16** from top and right | **30** | **10** | **clear glass** + paper tint 72 % over the 0.88 black scrim | 1 DIP `PaperBorder` | `SidebarIcon` (light theme forced: `controls.Dark=false`) | `icons.Fine("zoom-out")`, 16, 1.5 | hover tint +0.04, pane grows; **no disabled — still dispatches at 10 %** | "Zoom Out" |
| Readout `58%` / `100%` | between the zoom buttons | 46 DIP slot, end-aligned | — | none | none | white 70 %, **12 DIP** tnum | — | click resets to 100 %; no hover | "Reset Zoom" (label + tooltip) |
| Zoom in | right of the readout | 30 | 10 | same | same | same | `icons.Fine("zoom-in")` | same, no disabled at 800 % | "Zoom In" |
| Fit | right of zoom in | 30 | 10 | same | same | same | `icons.Fine("maximize-2")` | live always | "Fit to Window" |
| Close | rightmost | 30 | **15 (circle)** | same | same | same | `icons.Fine("x")` | live | "Close Image Preview" |

Files: `features/imagepreview/view.go:275-311` (`previewToolbar`),
`:292-297` (the forced light theme and the row), `:316-318` (`controlsWidth` =
4×30 + 46 + 4×8 = **198 DIP**), `:323-330` (`toolbarButton`), `:332-344`
(`zoomReadout`), constants at `:20-31`; the drag gate at `:209`; zoom clamping at
`components/viewport/transform.go:9-23`; the scrim at `view.go:182`.

**Prose.** The lightbox is the only full-window surface in this audit. It paints
`rgba(0,0,0,0.88)` over the whole window and puts a title at the top-left and
five controls at the top-right — four 30 DIP clear-glass squircles and a
circular close, at a 16 DIP inset with an 8 DIP gap, reading white 70 % for the
number. It is a *different* row from the image page's, which was rebuilt days
earlier: 30 vs 28, r10 vs r7, filled glass vs borderless, 1.5 stroke vs 2.0,
inset 16 vs `ChromeInset` 12, gap 8 vs 2, readout 46 at 12 DIP vs 40 at 13 DIP,
and no disabled state vs a spent-ink state. The pair is the clearest "before and
after" in the audit: `lightbox-rest-light.png` beside
`band-imagepage-light.png`.

The overlay also has no *band*: its title and controls float at 16 DIP from the
window's edge over the photograph, and the only thing standing in for a band is
the canvas's drag gate — a drag only starts below 60 DIP (`view.go:209`),
precisely so it does not fight the header controls. There is no defined surface
behind them, which is why they need a fill at all.

### 1.7 The four families, side by side

| render | what to look at |
| --- | --- |
| `band-picture-hover-light.png`, `band-picture-hover-dark.png` | two 30 DIP pale glass chips, r10, inset 8, on the photograph |
| `band-table-hover-light.png` | one identical chip, over the last header cell; the faint kebab beside it |
| `band-code-rest-light.png` | the faint word "go", 3.29:1, no plate, no hover |
| `band-mermaid-rest-light.png` / `-hover-` | accent word "Source" + muted "mermaid"; accent 12 % wash on hover; the invisible corner is beside them |
| `band-math-rest-light.png` | nothing |
| `lightbox-rest-light.png`, `lightbox-zoom-min-light.png` | four 30 DIP chips + a circle, r10, inset 16; at 10 % the zoom-out is unchanged |
| `band-imagepage-light.png` | borderless 28 DIP marks at quiet ink, r7, inset 12, gap 2 |
| `band-sidebar-light.png` / `-dark-` | the sidebar's 28/r7 cluster, same shape as the image page's |
| `beside-sidebar-*.png` | the picture row and the sidebar cluster in one frame |

All under `/tmp/block-actions/run2/`, 2× (`MUSE_SHOT_DIR` harness, deleted after
the run; the harness itself was a temporary test file and is not part of the
change).

---

## 2. The glass question

### 2.1 What "liquid glass" is in the code

It is not ours. It is `plugins/glass` in the toolkit
(`github.com/egoist/mygo v0.8.3`), a `ui.Material` implemented as a **backdrop
shader**:

- `glass.Glass{Style, Tint, Interactive, Native, Clarity}`
  (`plugins/glass/glass.go:24-60`). `Style` is `Regular` (frost + tone) or
  `Clear` ("barely blurs nor tones… for glass over photos and video",
  `glass.go:97-106`).
- `PaintMaterial` (`glass.go:113-120`) either leaves a hole for the system's
  glass (`Native` on macOS 26+) or calls `paint`, which builds a `material` from
  the pane's shorter side, the pixel scale, the theme's dark flag and `Clarity`
  (`glass.go:174-260`), then draws it as a `scene.Effect` with a backdrop
  texture.
- The effect is one shader with four implementations: Metal (`glass.metal`),
  HLSL, GLSL, and a CPU pixel path (`pixels.go`). The Metal/HLSL versions are
  precompiled (`effect.go:18-45`, `shaders_darwin.go`).
- The look is **measured from macOS 27's `NSGlassEffectView`**, as the comment
  says: in light mode the regular material maps black to 54 % and white to 100 %,
  while the clear one barely tones — black to 12.5 %, white to 108 % and clamped
  (`paneMaterial`, `glass.go:240-265`; the tone tables at `:268-293`). It has a
  lens/refraction inside a bezel, a rim light, and it casts no shadow.

**Muse uses it in exactly one place**: `actionbutton.go:187-209`:

```go
b.Material(glass.Glass{
    Style:       frostStyle(m.Frost),   // FrostClear -> glass.Clear, else Regular
    Tint:        fill.Alpha(min(base, 1)),
    Interactive: true,
})
```

There is no `Native: true` anywhere in the tree (grep: the only `glass.Glass{`
construction is this one), so **the system glass is never requested** and the
shader is always the renderer.

### 2.2 How it depends on the macOS version

- **Today: not at all, at runtime.** `Native` is the only OS-version-dependent
  branch (`glass.go:113-120`), and Muse leaves it false. The shader path is the
  same on macOS, Windows and Linux.
- **In provenance: completely.** The material's constants are a measurement of
  macOS 27's `NSGlassEffectView`; the shader exists to reproduce a system
  material that only exists on macOS 26+ (`internal/darwin/surface.go:282-286`
  detects it with `hasClass("NSGlassEffectView")`; `ui/nativeglass.go:16-27`
  documents the hole-under-the-surface path).
- **Accessibility is handled, and worth knowing**: `paint` checks
  `ReduceTransparency` before drawing and falls back to `paintOpaque`
  (`glass.go:186-190`), which fakes the same tint on the theme's `Surface` (or
  `Background` for clear). `HighContrast` strengthens the rim and adds a stroke.
  So a reader who asks for less transparency does not get glass — they get an
  opaque chip in the same shape. Any replacement material must keep that
  contract or it is a regression.

So the honest answer to "does it depend on the macOS version" is: **the material
is a macOS 26/27 design, reimplemented portably; the app never asks for the
system version, so the pixels do not change with the OS.** The audit's objection
is not portability, it is that the app has no name for this material and no rule
for when a control wears it.

### 2.3 Is there an equivalent in our visual language?

**No.** `docs/visual-language.md` defines one floating material — the *card*
(§1: `Paper`, 1 DIP `CardBorder`, two shadows, radius by size) — plus the page
card, the slot (§2: `theme.Slot`, a recess), the hover wash (§4), and the glyph
and text ink ladders (§10). None of them is a translucent, blurred, tinted pane.
The word "glass" appears in the language document only in §16's description of
the action row itself and in the per-surface divergence notes
(`visual-language.md:944,952,969`), not as a token or a semantic. `native/theme`
has no glass token; `theme.Surface`/`Paper`/`Slot`/`CardBorder` are all opaque or
alpha-tinted flat fills.

§16 is therefore the closest thing to a rule, and it was written *about* this
component:

> on paper they are a light chip, over a picture they are clear glass, over the
> page they are regular glass — never a solid toolbar

That is a description of what the code does, not a decision that glass belongs to
the language. And it contains the contradiction the audit found: **regular glass
over the page is frosting paper.** The word "glass" there means "frosted chip",
but the material it names costs a full-screen backdrop sample to blur a flat
`#fbfbfb` into a flat `#fbfbfb`.

### 2.4 The two places that use it

**Place 1 — the table row (`FrostRegular`, `virtual_view.go:985`).**
The table is drawn on the page card's `Paper` (`theme.Paper` `#fbfbfb` /
`#202020`). Behind the chip there is nothing but paper. The nearest legal
material is **the flat paper chip that §16 already specifies and nothing
currently uses**: `FrostNone`, fill `Paper` at 0.72, 1 DIP `PaperBorder`, the
`(0,1,2)` shadow (all in `actionbutton.go:55-96,187-188`). What would be lost:
the 1 DIP glass lens/rim at the chip's edge (a subtle bright fringe) and the
0.04 tint lift on hover. What would be gained: no backdrop pass, no platform
material, and a chip whose fill is the page it sits on — which is what §16 says
should happen "on flat paper". **Nothing functional is lost.** This is a clean
P1 swap.

**Place 2 — the image row (`FrostClear`, `virtual_view.go:932`).**
Here the backdrop is a photograph, i.e. unbounded luminance and detail. A flat
paper chip was measured against the three extreme backdrops:

| backdrop | chip fill (paper 0.72 over it) | glyph `SidebarIcon` on it | 1 DIP `PaperBorder` vs backdrop |
| --- | --- | --- | --- |
| white photo | `#fcfcfc` | 6.15:1 | **1.20:1** |
| mid grey | `#d9d9d9` | 5.49:1 | 2.39:1 |
| black photo | `#b5b5b5` | 4.69:1 | 8.84:1 |

The *glyph* survives everywhere (≥ 4.69:1). The **shape** does not: on a bright
photo the chip's fill is 1.02:1 against the backdrop and its hairline is 1.20:1,
so the control's boundary is below the 3:1 non-text floor and the chip reads as
a faint square. The clear glass fixes exactly that: it lifts black to 12.5 % and
clamps white, so the *backdrop's* range is compressed before the 63 % paper tint
goes on — the border sits on a toned backdrop (6.15:1 against near-black, 1.69:1
against mid-grey at worst) and the panel's edge is carried by the rim. This is
the functional job, and **a plain paper surface fails it**.

The dark appearance crosses a second, independent line. There the chip's fill is
the dark paper over the toned backdrop (fill **104** over the photo's bright sky,
sampled from `band-picture-hover-dark.png`) and its ink is `SidebarIcon(dark)` =
white 54 %, which composites to **187** —
**2.90:1**, under the 4.5:1 floor the app sets for glyphs (§10) and under the 3:1
non-text floor too. The glass bounded the backdrop, but the *ink* was never
adjusted for a backdrop that is now mid-grey rather than near-black. So the
current row fails twice: its shape on a bright photo in light, and its glyph on a
bright photo in dark. Both are fixed by the same thing — a plate whose fill and
ink are fixed values (the over-media chip) — not by tuning the glass.

So for the image block the answer is one of two, and the choice is a product
decision, not a token swap:

- **(a) Define the over-media chip** — a new semantic, derived from the lightbox's
  own palette: fill `black` at 62 %, ink `white` at 92 %, hairline `white` at
  12 %, no blur. Measured across the same three backdrops: glyph 5.56:1 (white
  photo) / 11.3:1 (mid) / 17.6:1 (black), so it clears 4.5:1 everywhere *by
  construction* rather than by luck. What is lost: the photo's detail behind the
  control (38 % of it still shows), the lens/rim, and the "sits in the image"
  quality; what is gained: a legal, cheap, platform-free material that is
  recognisably the lightbox's own dark surface at control size. It must be
  written into `visual-language.md` before it is implemented (§“如何新增一条语义”).
- **(b) Keep glass, but name it** — promote `FrostClear`/`FrostRegular` into the
  language as one semantic ("the over-media chip") with the rule "only where the
  backdrop is not ours", and delete `FrostRegular` from the table row. This is
  the smaller code change and keeps the function; it accepts a toolkit shader as
  a product material, which no other surface does.

**Place 3 (bonus) — the lightbox row (`FrostClear`, `view.go:330`), and the
mermaid preview's row (`content.go:139`).** Both sit on a `rgba(0,0,0,0.88)`
scrim they paint themselves. Over that scrim the backdrop is already bounded;
a borderless mark at 28/r7 is measurable at 5.4:1 (quiet ink) and 5.7:1 (primary
ink) **on the scrim itself**. So the nearest legal material here is **none** —
it is family C on the scrim, which is exactly what the image page's row already
is. Nothing is lost, and the glass in these two rows is pure ornament.

## 3. The language each control should speak

### 3.1 The ranks the app already has

| rank | square | corner | glyph (DIP @ stroke) | surface at rest | ink | where |
| --- | --- | --- | --- | --- | --- | --- |
| **chrome** | **28** | **7** | 16 @ **2.0** | none | quiet → primary | document header (`editor/surface/header.go:161-175`), tab strip, sidebar cluster (`sidebar/view.go:883`), image page (`imagedocument/view.go:312-330`) |
| **row action** | **24** | **6** | 14 @ **2.0** | none | quiet → primary | inspector rows (`properties/view.go:141-142,147`; `rowAction` at `:623`), revealed on hover inside a 32 DIP row |
| **eyebrow action** | **20** | **5** | 12 @ **2.0** | none | quiet | sidebar section eyebrow (`sidebar/view.go:438,1701-1710`) |
| **block chip** | **30** | **10** | 16 @ **1.5** | paper 72 % + hairline + shadow / glass | `SidebarIcon` | table and image rows, the lightbox and the mermaid preview — the only surfaces that use 30 or 1.5 |

Two facts fall out of that table.

- **The block chip is the only control off the 4 DIP grid.** 28 is 7 cells, 24
  is 6, 20 is 5; **30 is 7.5**. The case doc's own checklist asks "is every size
  on the 4 DIP grid? 28 and 24; a 32 or 34 is a sign the control grew around its
  glyph" (`visual-consistency-case-image-viewer.md`, "A checklist for the next
  surface") — 30 is the same symptom one step earlier.
- **The app's control stroke is 2.0 at every size, except here.** 16 @ 2.0 is
  1.33 DIP; 14 @ 2.0 is 1.17; 12 @ 2.0 is 1.0. 16 @ 1.5 is also 1.0 DIP — so
  the block chip is not *illegible*, it is a **second weight for the same glyph
  id**: `zoom-in`, `maximize-2` and `x` are drawn at 1.5 in the lightbox and at
  2.0 in the image page, 200 DIP apart. The "softer weight" note in the case doc
  is the older decision; the newer one (2.0) is the one four other surfaces
  follow.

### 3.2 The block action belongs to the row-action rank: 24 / r6 / 14 @ 2.0

Why it is not the chrome rank (28) and not the eyebrow rank (20):

- **Same semantic as the inspector's row action.** Both are "an action revealed
  while the pointer is inside a content row", implemented with the same pattern
  (`reveal` / a hover predicate), not chrome standing on the window's grid.
- **24 DIP is the smallest rank that is also a legal target.** WCAG 2.2
  SC 2.5.8 (AA) puts the pointer target at 24×24; 20 DIP only passes through the
  spacing exception. The eyebrow's 20 is defensible because it sits inside a
  28 DIP pill; a block's only control should not be the smallest thing in the
  app.
- **One step under the page.** A block is inside the page; 24 under 28 is the
  same one-step relation the inspector (24) has to the header (28).
- **It resolves the stroke question by construction.** At 14 DIP a 1.5 stroke
  would be 0.875 DIP — a hairline — so 2.0 is required, and the `icons.Fine`
  split disappears.

On the brief's "~20 DIP action button": I could not find a 20 DIP block toolbar
anywhere in this tree. The only 20 DIP control is the sidebar eyebrow's
(`eyebrowButtonSize = 20`, radius 5, 12 DIP glyph). If the product wants a
still-more-recessive block row for a narrow block, 20/r5/12 is the **fallback
step of the same rank**, not a second family — and it must be documented with
the target-size caveat.

### 3.3 The plate

The block action is the one control in this audit that floats **over content**,
so unlike the chrome ranks it keeps a plate:

- **on the page, a panel or a grid**: `Paper` × 0.72, 1 DIP `PaperBorder`,
  `(0,1,2)` shadow, hover 0.88, press 0.96. These are §16's numbers unchanged;
  only the box changes (24 instead of 30).
- **over a picture**: the over-media chip from §2.4(a) — black 62 %, white 92 %
  ink, hairline white 12 % — or `FrostClear` at the new size if §2.4(b) is
  chosen.

The plate is what makes "over the face" legal. It is the only thing that says
"chrome, not content" when the control sits on a table header or a code line,
and it is why the image's plate cannot simply be deleted with the glass.

### 3.4 Where the row sits, relative to the block

**Decision: at the block's own box, top-right, one inset of 8, over the block's
face — the same anchor for table, image, code, math and mermaid.**

- **One anchor**: `l.x + l.w`, the block's box. Today the table row anchors to
  `tableViewportWidth` (`virtual_view.go:1003-1007`), i.e. the *visible* box, so
  a horizontally scrolled table's button follows the viewport edge and "the
  top-right of the block" has two definitions. If the button must stay visible
  while the block's corner is out of view, that is a **scroll rule** ("pin to
  the viewport while the corner is not visible"), not the anchor.
- **One inset of 8 and one gap of 4**: 8 is today's inset (no change to the
  block's corner rhythm) and 4 is the inspector's row gap
  (`properties/view.go:509`); both are on the 4 DIP grid.
- **Rejected — in the page's right margin, beside the block.** The heading rail
  already owns it: the strip is `Width` 28 + `Inset` 12 = **40 DIP** from the
  page's right edge (`navigationrail/tokens.go:13-18`), which is exactly
  `PageGutter` 40 — the margin is reserved but not free, and a row placed there
  would sit under the rail whenever a long document shows it. A small centred
  picture would also leave its row detached from the picture.
- **Rejected — in a band above the block.** The seam above a panel is
  `0.6 em` (its own bottom margin) + `1.2 em` (`panelTopEm`,
  `production_layout_host.go:190,1167-1207`) ≈ **23.8 DIP at a 14 DIP body**, so
  a 24 DIP row would touch both neighbours; and a hover-revealed band would move
  the block, which §24g forbids.
- **The one content it covers** is a table's last header cell. The fix is a
  reserved inset (`actionSize + inset` = 30 DIP) on the header row's trailing
  cell (P1-5), not moving the row.

### 3.5 Per control

| surface | today | should be | why |
| --- | --- | --- | --- |
| **table** | 30/r10 glass chip, `code-xml` at 1.5, visible-viewport anchor | 24/r6 chip, **paper plate**, `code-xml` at 2.0, block anchor | row-action rank; the table is on paper, so the flat chip is legal and the glass buys nothing |
| **image** | 30/r10 clear-glass chips `zoom-in` + `code-xml` at 1.5, over the photo | 24/r6 chips, **media plate**, `maximize-2` + `code-xml` at 2.0 | same rank; the media plate is the only place the over-media chip is needed, and `maximize-2` is already the app's preview/fit mark (`icons.FitWindow`) |
| **code** | painted word `go` at 3.29:1, no a11y | 24/r6 chip `code-xml` at 2.0 **plus** the language word as a *label* at `TextMuted` full (5.57:1), not clickable | §24c: an action with a recognised icon gets the icon; the language is a state, not a verb. Splitting state from action is the fix for "the label doubles as a button" |
| **math** | nothing | 24/r6 chip `code-xml` at 2.0, same as code | the capability exists and is unreachable; the row is the family |
| **mermaid** | accent word + muted word + an invisible preview rect | 24/r6 chips: `code-xml` (source, **`Selected`** while the source shows) + `fullscreen` (preview) | two actions, two chips; the dead `Selected` state gets its first real caller, and the invisible corner becomes a mark |
| **lightbox** | 30/r10 glass chips, 1.5 glyphs, 16 inset, circle close | **28/r7 borderless on the scrim**, 2.0 glyphs, 12 inset, close as a mark | §4 |

The `Selected` state already exists and has no caller
(`actionbutton.go:71-77,136-141,163-169`); its comment is "the selection is the
state; the accent says it". A mermaid block showing its source *is* that state,
so using it is reuse, not invention.

### 3.6 What stays decoration

The table's cell kebab (12×24, r5), the add-row/column strips (24, pill) and the
row/column grips (12×26, six dots) are **furniture**, not actions: proximity
marks with no plate at rest. They should not be promoted to the row-action rank
— but they should stop being a fifth ink palette (`TableControlBackground` /
`TableControlInk`, `theme/markdown.go:28-29,41-42`) and take the family's
`SurfaceHover` + `SidebarIconQuiet` (P2-5). The image's resize bracket and the
diagram's scrollbar are the same kind of mark and stay painted.

---

## 4. The overlay

### 4.1 Which surface family

**Not a card.** A card floats on the canvas and leaves a corner of the canvas
visible (§1); the lightbox covers the window with `rgba(0,0,0,0.88)`
(`imagepreview/view.go:182`), has no radius, border or shadow, and can only be
left by closing it. The app has one other surface of exactly this kind: the
mermaid preview, which paints the same `0.88` over the whole window
(`mermaidpreview/content.go:20`). They are a family the language document does
not name.

Name it the **viewer surface**: a full-window near-black scrim, one
`theme.ChromeBand` 44 DIP top band, a 13.5 DIP title at the left inset and
commands at the right inset, no card dress, no radius. §14's chrome surfaces are
bands *on* the window; a viewer is a surface *over* it, and it needs its own
entry so the next viewer (video, PDF, another diagram kind) does not invent a
third scrim.

### 4.2 What its controls should be

The chrome rank, on the scrim:

- **28 / r7, 16 DIP at 2.0, borderless**, `ChromeInset` 12 from the window's
  right, centred on the 44 DIP band (top = (44 − 28) / 2 = 8).
- **Ink**: the dark rung of the quiet ladder — `SidebarIconQuiet(true)` = white
  52 % (**5.41:1** on the scrim) at rest, `SidebarIcon(true)` = 54 % on hover
  (**5.72:1**), plus `SurfaceHover` dark = white 7 % as the visible hover step
  (the dark ink step is only 2 points; the fill carries the state, exactly as on
  the page — "hover: fill + ink step").
- **Disabled**: 35 % of quiet ink, press inert. At 10 % the zoom-out reads
  18 % white; at 800 % the zoom-in does.
- **Close is a mark** (`x-mark`, registered, 2.0), not a circle. The circle was
  "the one button a surface offers on its own" (`actionbutton.go:20-27`); here it
  is the fifth of five, so the circle is an arbitrary second shape.
- **Readout**: `properties.MetadataTextSize` 13 DIP, `tnum`, 40 DIP slot,
  end-aligned — not today's 12 DIP, 46 DIP slot.
- **Gap 2**, as on the page.

### 4.3 One row, two surfaces

**Yes — they should share one component.** They show the same four commands
(zoom out, readout, zoom in, fit) and differ only in the trailing action
(fullscreen on the page, close on the overlay). The overlay is the reason to do
the extraction now: the case doc records four copies of the 28/r7 button
(header, tab strip, sidebar, image page) as a missing component; the overlay
would be the fifth.

**Reuse exactly, from `features/imagedocument/view.go`:**

- the constants `controlSize` 28, `controlGlyph` 16, `controlRadius` 7,
  `controlGap` 2, `controlDisabledFade` 0.35, `zoomReadoutWidth` 40,
  `zoomStep` 1.25 (`:121-141`);
- `controlButton` (`:309-330`) and `controlInk` (`:332-345`);
- the readout's behaviour: `%.0f%%`, `FontFeatures("tnum")`, the fixed 40 DIP
  slot, end alignment, label and tooltip `ImageResetZoom` (`:291-294`);
- the limits `viewport.MinZoom` / `viewport.MaxZoom` and the predicates
  `vm.Zoom > MinZoom` / `vm.Zoom < MaxZoom`.

**Parameterise the two differences:**

- **trailing action**: `Fullscreen` on the page, `Close` on the overlay — same
  position, same shape;
- **the theme**: the page builds under `c.Theme()`; the overlay must build under
  `Dark: true` (the scrim is dark in both appearances) instead of today's forced
  `Dark: false` (`view.go:292-295`), or the ink ladder and the hover fill are the
  wrong rung.

**Do not share:** the page's metadata line
(`propertypanel.RenderMetadataLine`), the fullscreen behaviour, or the page's
`PageColumn` anchor. The overlay's title stays its own (13.5 DIP), but moves to
`ChromeInset` / `ChromeBand`. Delete `toolbarGap` 8 and `zoomSlot` 46 — 46 @ 12
vs 40 @ 13 is the "second measurement" the case doc already recorded as a
missing token.

### 4.4 What it would look like

One 44 DIP band: `landscape.webp` at the left inset 12; five 28 DIP marks at the
right ending on `ChromeInset` 12, gap 2, the readout between the zoom marks and
the close last; no plates at rest; the scrim is the surface. Compared with today:
five bordered 30 DIP chips become five borderless marks, the 16 DIP inset
becomes 12, the circle disappears, 10 % disables the zoom-out, and hover is a
white 7 % wash rather than a brighter chip. The mermaid preview's bottom-right
row uses the same component with no trailing action.

---

## 5. A plan with ranks

Sizes are "one small commit" units (one file or one component, its test, and a
render). Order is dependency order within a rank.

### P0 — broken, or against a hard rule

**P0-1 · The mermaid preview's invisible corner** — 1 commit.
- *What*: either draw a mark for `diagramPreviewControlRect` or delete the rect
  until the mermaid row exists. The plan is the second chip of that row (P1-1),
  but the rect must not stay invisible in the meantime.
- *Touches*: `input_production.go:597-599,634-643`, `paint.go:581-607`,
  `production_editor.go:217-219`.
- *Risk*: low. The hit rect and the app wiring exist, so adding a mark cannot
  break them; removing the rect changes a behaviour with no test.
- *Proof*: a hit-test test that the painted mark's rect and the live rect are the
  same; `tt.Access` finds a name; `band-mermaid-*` shows the mark.

**P0-2 · The two painted text controls** — 2 commits.
- *What*: replace the code language label's *click* with the row's 24/r6 chip
  and make the language a label at `TextMuted` full (5.57:1); replace mermaid's
  accent word with chips. Until the row lands, the accent word must at least
  move to a readable ink, because 3.29:1 and 3.93:1 are below the 4.5:1 text
  floor.
- *Touches*: `paint.go:406-414,581-607`, `input_production.go:619-677`,
  `production_layout_host.go:813`, `navigation_host.go:1526`.
- *Risk*: medium — `editor/controls_test.go:106,126,135,182` clicks at computed
  coordinates, so the hit boxes must be re-derived; the `!v.reveal` condition
  changes what is painted.
- *Proof*: `TestBlockControlsLeaveTheCaretAndTheViewAlone` still passes; new
  `tt.Access` assertions for both names; a contrast test on the label ink;
  `band-code-*`, `band-mermaid-*`.

**P0-3 · The lightbox at its zoom limits** — 1 commit.
- *What*: zoom-out takes `controlDisabledFade` 35 % at `MinZoom` and dispatches
  nothing; zoom-in at `MaxZoom`.
- *Touches*: `imagepreview/view.go:299-311,323-330` (or the shared row, if it
  lands first).
- *Risk*: low; the page already owns the predicate and the test.
- *Proof*: mirror `imagedocument.TestImageZoomControlsSpendTheirInkAtTheLimits`;
  `lightbox-zoom-min-*` shows the spent mark.

**P0-4 · The table's hand-drawn plus** — 1 commit.
- *What*: the add-row/add-column plate paints two rects
  (`tableui.go:115-117`); draw `icons.PlusMark()` (registered, 2.0) or `Plus()`
  at 12 DIP instead.
- *Touches*: `tableui.go:100-118`.
- *Risk*: low; the plate is 24 DIP and the glyph 12.
- *Proof*: a render of the strip; a pixel test that the plus's bbox is the
  icon's, not the two-rect bbox.

**P0-5 · The image row's ink in dark** — 1 commit.
- *What*: in the dark appearance the clear-glass chip over a bright photo leaves
  white-54 % ink at **2.90:1**. Either take a brighter ink on a darker tint, or
  fix it with the media plate (P1-2). The minimum is a test that pins the glyph's
  contrast against a bright backdrop, so the next material change cannot regress
  it silently.
- *Touches*: `actionbutton.go:131-145,187-209` (the ink under `FrostClear`).
- *Risk*: low-medium — one colour in one state; the product may prefer the
  plate.
- *Proof*: a test that composites the chip over white / mid-grey / black and
  asserts ≥ 4.5:1 for the glyph in both appearances;
  `band-picture-hover-dark.png` re-rendered.

**P0-6 · The mermaid preview's font-glyph close** — folded into P1-4.
- `ui.Button(c, "×")` (`mermaidpreview/content.go:98-103`) is a font character
  as an icon, which §24 forbids. It disappears when the preview reuses the
  shared row; if that is not built yet, use `icons.CloseMark()` in the P0-1
  commit.

### P1 — family inconsistency

**P1-1 · One block-action rank** — 3 commits.
- *What*: `actionbutton` moves to 24/r6/14 with 2.0 icons; `blockactions` inset
  8, gap 4; paper plate by default; retire `FrostRegular`; keep `FrostClear`
  only if §2.4(b) is chosen, otherwise add the over-media plate (P1-2).
- *Touches*: `actionbutton.go:45-97,126-220`, `blockactions.go:14-21,58-109`,
  `virtual_view.go:882-950,957-1000`, and the tests that pin 30:
  `TestSizeDefaultsToThirty`, `TestImageActionButtonsPaintTheSharedToken`,
  `TestTableSourceActionIsFrosted`, `TestActionsSitInOneRightAlignedRow`.
- *Risk*: high — every block's chrome; `imageActionRowWidth` goes from 82 to
  68 DIP and the table's minimum-box checks change with it; the shadow was tuned
  for 30.
- *Proof*: assertions on size/radius/stroke via `tt.Find` rects and the icon
  asset's stroke; `band-picture-*`, `band-table-*`; the editor suite.

**P1-2 · The over-media plate** (only if the glass leaves) — 1 commit + the doc.
- *What*: add the semantic to `visual-language.md` as §16b and a
  `FrostMedia`/`PlateMedia` variant: black 62 %, white 92 % ink, hairline white
  12 %, no blur; hover white 100 %, press fill 68 %.
- *Touches*: `theme` (the three values), `actionbutton.go`, the doc.
- *Risk*: medium — a new semantic must be named and tested, by the doc's own
  process.
- *Proof*: the contrast table above; a test that the fill and ink are the tokens
  at rest and hover; a render over a bright photo (the current fixture is grey —
  add one with a white sky, which is the case that fails).

**P1-3 · Math joins the family** — 1 commit.
- *What*: the 24/r6 row on math, one `code-xml` action. Prefer one row builder that
  every block asks, so the anchor cannot drift again.
- *Touches*: `production_layout_host.go:984-1014` or the new builder;
  `virtual_view.go`.
- *Risk*: medium; math has no box for a row today (the formula is centred in the
  column, the block box is the full width) — the row anchors to the block, not
  the formula.
- *Proof*: `band-math-*` shows the chip; `controls_test.go` gains a math case.

**P1-4 · The two viewer surfaces share the chrome row** — 3 commits.
- *What*: extract the 28/r7 control + readout into a shared
  `framework/components/...` package, then rebuild the lightbox and the mermaid
  preview row on it: band 44, `ChromeInset` 12, close as a mark, no glass,
  `Dark: true`, 40 DIP readout.
- *Touches*: the new package; `imagepreview/view.go:275-344`;
  `mermaidpreview/content.go:98-145`; `imagedocument/view.go:121-141,309-345`
  (to call the shared package); `imagepreview/view_toolbar_test.go:293`
  (asserts the glass fill) — rewrite.
- *Risk*: medium — the overlay's tests pin the glass and the light theme; the
  mermaid preview positions its row from a computed `rowW`.
- *Proof*: the shared package's tests; both renders; a test that both rows use
  the same constants.

**P1-5 · The table's anchor and header inset** — 1 commit.
- *What*: state the visible-viewport pin as a scroll rule, and reserve
  `actionSize + inset` (24 + 8 = 32 DIP) of right padding in the header row's
  trailing cell so a narrow last column's text never sits under the chip.
- *Touches*: `virtual_view.go:1003-1007`; the table header's text measure.
- *Risk*: medium (the header width is shared with the table model's measure).
- *Proof*: a render with a narrow last column; a unit test comparing the
  header's text right edge with the row's left edge.

### P2 — polish

- **P2-1** The table kebab: register a `kebab` mark, or formalise the three dots
  as a grip variant (`tableui.go:361-371`) — 1.
- **P2-2** One readout token: 40 @ 13, delete `zoomSlot` 46 @ 12 (inside P1-4).
- **P2-3** One disabled fade token: header 28 %, tabs 35 %, page 35 %, block
  none → `theme.DisabledInk` — 1.
- **P2-4** Two spellings of hover (paper-opacity lift vs `SurfaceHover` wash):
  document why the translucent plate lifts, or drop the translucency — 1.
- **P2-5** Table furniture ink → `SurfaceHover` + `SidebarIconQuiet` instead of
  `TableControlBackground/Ink` — 1.
- **P2-6** The image resize bracket and the diagram scrollbar use local
  constants; name them or move them into `grip` — 1.
- **P2-7** The overlay's title: 13.5 @ 16 → the band and `ChromeInset` — 0.5.
- **P2-8** The picture page's `t.Background` vs `Paper` (already recorded in the
  case doc) — 1.

**Totals**: P0 5–6 commits (about a day), P1 9–10, P2 5–6. P1-1 and P1-4 are
the two that need a review before code, because they change every block's chrome
and both viewer surfaces.

---

## 6. The renders

All 2×, 1400×900 DIP, both appearances, under `/tmp/block-actions/run2/`. The
comparison named in each line is against the page card and the sidebar's action
cluster (28/r7, borderless, quiet ink).

| frame | what the controls look like |
| --- | --- |
| `surface-picture-rest-*` | the picture fills its slot; there is no control, so nothing says the block has actions |
| `surface-picture-hover-light` | two 30/r10 pale chips with a hairline at the photo's top-right; beside them the sidebar's 28 borderless marks and the tab's 28 cluster read lighter and flatter — the chips are the only filled controls in the frame |
| `surface-picture-hover-dark` | the same two chips are mid-grey translucent plates with light ink (fill 104, ink 187, **2.90:1** — the one button in the audit whose glyph fails the floor in normal use), while the sidebar's cluster is white-54 % lines with no plate |
| `surface-table-rest-*` | a clean grid on paper, no control |
| `surface-table-hover-light` | one identical chip at the table's *visible* top-right, sitting inside the last header cell; the 12×24 kebab is a faint column beside it |
| `surface-table-hover-dark` | the light chip is the only filled surface on the dark page; the grid is unfilled, so the chip reads as a small card |
| `surface-code-rest-light` / `-hover-` | the word "go" at 3.29:1 in the panel's corner; the hover frame is **identical** — the pointer changes nothing |
| `surface-math-rest-*` / `-hover-` | the formula and no control at all; both frames are the same |
| `surface-mermaid-rest-light` | the accent word "Source" and the muted word "mermaid" at the panel's top-right, no plate; the invisible preview corner is immediately to their right |
| `surface-mermaid-hover-light` | a 12 % accent wash appears behind "Source" only; the words never become a button |
| `lightbox-rest-light` | four bordered 30/r10 chips and a circular close at the top-right of a 0.88 scrim, 16 DIP in; beside the image page's 28/r7 borderless row they are a different object |
| `lightbox-hover-light` | one chip a step brighter; nothing else changes |
| `lightbox-zoom-min-light` | at 10 % the zoom-out is unchanged — same fill, same ink, still live; the image page at the same zoom shows it spent |
| `imagepage-rest-*` | four borderless 28/r7 marks and a 13 DIP tabular readout at quiet ink, ending on the chrome grid |
| `band-imagepage-*` | the row at 2×: 2 DIP gaps, 16 DIP 2.0 glyphs, no fill at rest |
| `band-sidebar-*` | the sidebar's search + new-note cluster: the same 28/r7, no fill, quiet ink |
| `beside-sidebar-light` / `-dark-` | one frame with the picture's two chips and the sidebar's cluster: the chips are packed, filled and shadowed; the cluster is flat and quiet — two materials, two ranks, one app |

Note on the lightbox frames: they are the real `imagepreview.Render` view driven
directly with a decoded bitmap (the app-hosted overlay did not finish decoding in
the harness), so the controls are the shipped ones but the frame is not the
app's window.

---

## What I could not determine

- **The glass pass's cost.** I did not profile it. "It frosts paper into paper"
  follows from the material definition and the flat backdrop, not from a
  frame-time measurement; `docs/perf-lag-plan.md` and `docs/120fps-report.md` may
  hold a number, I did not run one.
- **Whether the mermaid hot corner was deliberate.** No design note or test
  refers to it; it may be a leftover from the preview feature.
- **Why math has no source control.** The capability is declared and unused; no
  note explains the omission.
- **Whether the backdrop is actually sampled at 30 DIP on paper**, or optimised
  away by the toolkit. I read the material path, not the renderer's effect
  scheduling.
- **The keyboard path to the block rows.** The rows render only under the pointer
  (`imageChromeHit`, `hoverBlock`); they do not use `reveal.Control`, so there is
  no focus path to the row itself. The same actions are reachable through the
  block context menu for image/table/code; for math the menu offers only copy,
  and the source view has no control at all. I did not verify that the context
  menu opens from the keyboard in this toolkit.
- **The exact lightbox appearance through the app host**, for the reason above.
- **Which of §2.4(a) / (b) the product wants.** That is a design decision, not
  an audit finding; the document gives the numbers for both.
