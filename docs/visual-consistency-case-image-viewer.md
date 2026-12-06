# A visual-consistency repair: the image viewer's page chrome

This is the worked case, not just the record: how the picture page's top line
and controls were measured against the note page, what "belongs to the
language" meant for each fact, and what a reader should ask of the next surface
they audit.

**The frame** — the picture page before this change: `2 backlinks` at the far
left of the pane, a row of five bordered chips at the far right, one chrome
band of empty space between the tab strip and that row. The note page beside it
put its metadata line on its text column, one page inset under the chrome, with
no chip around it.

| before — the picture page | after — the same page |
| --- | --- |
| ![before](images/visual-consistency-image-viewer/before-rest-dark.png) | ![after](images/visual-consistency-image-viewer/image-rest-dark.png) |

---

## The method

The audit is five questions per element, asked against a **sibling that already
owns the fact**. A screenshot is evidence of a symptom; the sibling's code is
the reference.

1. **Name the fact.** Not "the button looks wrong" but "a page's last control
   stands on the chrome grid's right edge". A fact can be shared; a look cannot.
2. **Find the number.** Grep the constant in the sibling, not the comment. If
   the number lives in two packages, that is already a divergence (§24d).
3. **Name the token.** Fill, ink, radius, size, gap, timing. If the value has no
   token, say so: that is either a new semantic or a local decision, and it must
   be recorded as one.
4. **Check the component, not the resemblance.** Two pieces of code can draw
   the same pixels today and drift tomorrow. The note's metadata line is a
   component (`RenderMetadataLine`); the picture page had a copy.
5. **Pin it with the test that would fail if the number moved.** A semantic
   without a test is a comment.

The sibling here is the note page, because it is the other page the same pane
hosts. The reference implementation is its metadata row
(`native/nativeui/workbench/features/properties/view.go`), not the picture
page's neighbours.

---

## The audit, token by token

### 1. The properties line was a second component

| fact | before (picture page) | the note page | why the number was wrong |
| --- | --- | --- | --- |
| the line's component | bespoke row in `imagedocument.Render` | `properties.renderMetadataHeader` | a copy drifts: the ink was already different |
| type | 13 DIP | 13 DIP (`metadataTextSize`) | same size, but the ink was not the same token |
| ink | `t.TextMuted` = `#65656f` / `#9c9c9c` | `EditorColors.Muted` = `#777774` / `#858585` | two tokens for one fact; in light the copy was 18 values darker in red and green, and cooler |
| order | count only | type `·` count | a picture has no type, so the count is the line; the component still owns the order |
| row height | 36 DIP | 24 DIP (`MetadataRowHeight`) | 12 DIP of air the note does not have |
| left inset | `Padding(0, 12)` + button padding 7 | the page column: `PageGutter` 40 + centring | the picture's text began 193 DIP left of the note's at a 1400 DIP window (292 vs 485) |
| backlink control | height 30, `Padding(0, 7)`, `Radius(5)`, `SurfaceHover` fill | height 30, `Padding(0)`, no radius, no fill | the hit area was right; the chip around it was invented |
| hover | a fill behind the count | none | the note's count is a link, not a chip |

The fix is not to copy the note's numbers into the picture page. It is to call
the note's component:

```go
propertypanel.RenderMetadataLine(c, propertypanel.ViewModel{
    BacklinkCount: vm.BacklinkCount,
}, dispatchOpenBacklinks)
```

That is why the ink, the separator, the order and the hit area are now the
same by construction. The picture has no frontmatter, so `DocumentType` stays
empty and the line is just the count — the same line a type-less note draws.

### 2. The row sat a whole chrome band too low

The picture page drew the document header in flow, then reserved its height
again with a spacer, then drew the row:

```
header row      44 DIP   (in flow)
header spacer   44 DIP   (again)
row             36 DIP
```

A note page starts its first line `pageTopInset` under the chrome: the 44 DIP
band minus a 4 DIP grid step, because the header floats over a transparent bar
and its own content is vertically centred. The note's metadata text therefore
began at 93.34 DIP in a 1400 DIP window; the picture's at 147.34 — 54 DIP
lower (44 for the doubled band, the rest in the taller row).

The fix is one fact, read once: `pageTopInset` (the app now returns it and both
the editor's `TopInset` and the picture page read it), and the page reserves
`pageTopInset + MetadataRowHeight` total, subtracting the header's band only
when the header is in flow. The row is `Absolute().Top(pageTopInset)` and the
canvas begins after the reserved band, so the controls never float over the
picture.

| fact | before | after | token |
| --- | --- | --- | --- |
| first-line offset | 88 DIP | 40 DIP | `pageTopInset` (44 − 4) |
| metadata row | 36 DIP | 24 DIP | `properties.MetadataRowHeight` |
| controls' row | 32 DIP, `Top = header + 12` | 28 DIP, centred on the row | `controlSize`, `controlTop` |

### 3. The controls were chips, not buttons

| fact | before | after | token |
| --- | --- | --- | --- |
| square | 34×32 DIP (fit: 88×32) | 28×28 | `controlSize` |
| height on the 4 DIP grid | 8 cells (32) | 7 cells (28) | `controlSize` |
| corner | theme radius 7 on a 32 DIP box, and 5 on the backlink | 7 on 28 | `controlRadius` |
| gap | 6 | 2 | `controlGap` |
| border | 1 DIP `t.Border` (`rgba(0,0,0,.07)` / `rgba(255,255,255,.07)`) | none | — |
| resting fill | `t.Surface` (`#f3f3f6` / `#252525`) | none | — |
| glyph | font characters `−` `+` `⛶` at 13 DIP | Lucide ids at 16 DIP, 2.0 stroke (1.33 DIP) | `controlGlyph`, `icons` |
| glyph ink | `t.Text` (`#1d1d1f` / `#ededed`) | `SidebarIconQuiet` (58 % / 52 %) | §10 quiet glyph |
| hover | a second filled surface; ink unchanged | `SurfaceHover` fill + `SidebarIcon` (62 % / 54 %) | §4, §10 |
| disabled | none | quiet ink at 35 %, press inert | `controlDisabledFade` |
| right edge | `Right(16)` | `Right(ChromeInset)` = 12 | `theme.ChromeInset` |

The radius deserves a note, because "the radius is wrong" was true in two
different ways. The backlink control drew an invented **5**. The buttons drew
the theme's **7** — our number — on a **32 DIP** box, so the corner was 22 % of
the side where the family's 7-on-28 is 25 %. The chip read tighter because its
box was bigger, not because the token was wrong. Fixing the token alone would
not have fixed the look; fixing the box did.

### 4. The marks were font characters

`−` is U+2212, `+` is ASCII, `⛶` is U+26F6 (SQUARE FOUR CORNERS). Each inherits
the font's weight, metrics and hinting; the fullscreen one also depends on the
font carrying the codepoint at all. §24 says a glyph is not an icon. The
registered set already had `Fullscreen()` (four corner brackets at Lucide's 2
stroke) and `PlusMark()`; the catalog has `minus` and `maximize-2`. The picture
page now asks for ids, never draws a path at the call site:

| control | id | where |
| --- | --- | --- |
| zoom out | `minus` | `icons.Minus()`, catalog |
| zoom in | `plus-mark` | `icons.PlusMark()`, registered |
| fit | `maximize-2` | `icons.FitWindow()`, catalog — the same mark the picture preview's fit control uses |
| fullscreen | `fullscreen` | `icons.Fullscreen()`, registered |

At 16 DIP the `Fine` 1.5 stroke would be 1.0 DIP; these marks keep the catalog's
own 2.0, which is 1.33 DIP at 16 — the 13–18 DIP row of §“Stroke
against size”. (The block action row uses `icons.Fine` at 16 for a softer
weight; this row is chrome, and the document header's 16 DIP icons are also
2.0. The row matches the header.)

### 5. The readout was a headline

| fact | before | after | token |
| --- | --- | --- | --- |
| size | 13 DIP (theme default) | 13 DIP | `properties.MetadataTextSize` |
| ink | `t.Text` (primary) | `MetadataInk` (the line's quiet) | `properties.MetadataInk` |
| figures | proportional | tabular (`tnum`) | — |
| slot | 48 DIP, centre-aligned | 40 DIP, end-aligned | `zoomReadoutWidth` |
| measured string | — | `100%` = 36.29 DIP at 13 tnum; `768%` = 36.29 | — |

Tabular figures keep each digit's advance, but not the string's width; the
fixed slot is what keeps the plus from moving as the number changes. 40 is the
next 4 DIP step above the measured 36.29, so the widest string fits and the
slot never clips (36 clipped the `%`). End alignment keeps the number's right
edge — and therefore the gap to the plus — still.

### 6. `Fit to…` was a sentence in a toolbar

§24c: a recognised icon gets an icon and a tooltip; text is for a verb with no
recognisable mark, or for an icon whose meaning needs a reminder. “Fit to
window” has a mark already in this product: the picture preview's fit control
draws Lucide `maximize-2` and calls it `ImageFitWindow()`. The old label also
ended in an ellipsis, promising a menu that never opened — the control only did
`ResetView`. The icon removes the false promise and the 88 DIP chip with it.

### 7. The alignment had two anchors, and used neither

A note page has two horizontal anchors:

- its **text column**: `PageColumn` 696 DIP, centred with `PageGutter` 40 —
  the metadata line and the title start here;
- its **chrome grid**: `ChromeInset` 12 DIP from the pane's edge — the
  document header's first and last controls stand here.

The picture page's line used neither (12 DIP and a button padding), and its
controls used 16. The repair puts the line on the column (the note's component
in the editor's own centred column) and the controls on the chrome grid. The
row is one 24 DIP band; the controls are pinned horizontally, not vertically,
so they share the line's centre line.

Measured in a 1400 DIP window:

| fact | before | after |
| --- | --- | --- |
| note metadata text x | 485 | 485 |
| picture line x | 292 | 485 |
| note metadata text y | 93.34 | 93.34 |
| picture line y | 147.34 | 93.34 |
| picture controls' right edge | 1377 | 1381 |
| note header controls' right edge | 1381 | 1381 |

The last two are the point of the chrome grid: the picture page's last control
now ends on the same line as the note header's “more” button.

---

## What I changed

| file:function | change |
| --- | --- |
| `properties/view.go:RenderMetadataLine` | exported the note's row as the one component; `Host.RenderSummary` projects into it through `renderMetadataHeader` |
| `properties/view.go:MetadataInk`, `MetadataTextSize` | the line's ink and size, for the readouts that stand beside it |
| `imagedocument/view.go:renderPageChrome`, `controlButton`, `controlInk` | the row, the borderless buttons, the quiet ladder, the disabled fade |
| `imagedocument/view.go:Render` | one page-top reservation; the canvas starts below the band; the controls are built after the canvas so their wash paints above it |
| `imagedocument/content.go`, `image_panes.go` | the surface reports whether the header floats and where the page starts |
| `app.go:pageTopInset` | the 44 − 4 rule, read by the editor's `TopInset` and the picture page |
| `theme/chrome.go:ChromeInset`, `PageColumn`, `PageGutter` | one chrome inset and one page column, shared |
| `viewport/transform.go:MinZoom`, `MaxZoom` | the zoom limits, so a control can know when its action is spent |
| `icons/icons.go:Minus`, `FitWindow` | the two marks that were font characters |

### The new values, beside their tokens

| value | token / owner |
| --- | --- |
| page's first line at 40 DIP | `app.pageTopInset` (44 band − 4 grid step) |
| metadata row 24 DIP | `properties.MetadataRowHeight` |
| metadata type 13 DIP | `properties.MetadataTextSize` (`metadataTextSize`) |
| metadata ink `#777774` / `#858585` | `properties.MetadataInk` (`EditorColors.Muted`) |
| column 696 DIP, gutter 40 DIP | `theme.PageColumn`, `theme.PageGutter` |
| control 28×28 DIP | `imagedocument.controlSize` |
| corner 7 DIP | `imagedocument.controlRadius` (the family's button radius) |
| gap 2 DIP | `imagedocument.controlGap` |
| glyph 16 DIP at 2.0 stroke (1.33 DIP) | `imagedocument.controlGlyph` + the catalog/registered asset |
| resting ink 58 % / 52 % | `theme.SidebarIconQuiet` |
| hover ink 62 % / 54 %, fill `rgba(0,0,0,.045)` / `rgba(255,255,255,.07)` | `theme.SidebarIcon`, `ui.Theme.SurfaceHover` |
| spent ink at 35 % of quiet | `imagedocument.controlDisabledFade` |
| chrome grid inset 12 DIP | `theme.ChromeInset` |
| readout 13 DIP tabular, slot 40 DIP, end-aligned | `properties.MetadataTextSize`, `FontFeatures("tnum")`, `imagedocument.zoomReadoutWidth` |
| zoom range 0.1×–8× | `viewport.MinZoom`, `viewport.MaxZoom` |
| zoom step 1.25× | `imagedocument.zoomStep` (the preview's step) |
| minus / plus / fit / fullscreen ids | `icons.Minus`, `icons.PlusMark`, `icons.FitWindow` (`maximize-2`), `icons.Fullscreen` |

### The tests that hold it

| test | what it would catch |
| --- | --- |
| `properties.TestMetadataLineKeepsTheNotesOrder` | the line's facts reordered, or the separator dropped |
| `imagedocument.TestImageMetadataLineIsTheNotesLine` | a second line with a different size or ink: the picture's crop and a note page's crop must be the same bytes, in both appearances |
| `imagedocument.TestImagePageStartsWhereANoteStarts` | the doubled header band (the line 44 DIP low) |
| `imagedocument.TestImageControlsAreOneChromeRow` | the square, the 2 DIP gap, the 40 DIP slot, the 12 DIP right edge, the shared centre line |
| `imagedocument.TestImageBacklinkCountOpensTheBacklinks` | the count's 30 DIP hit area drifting, or the line losing its action |
| `imagedocument.TestImageZoomControlsSpendTheirInkAtTheLimits` | a disabled control that still dispatches, or a live control at the limit |
| `imagedocument.TestImageControlInkFollowsTheQuietLadder` | hover or disabled ink drifting off the tokens |
| `imagedocument.TestImageControlHoverIsAFillNotABorder` | a border or a resting fill creeping back in |
| `nativeui.TestImagePageChromeMatchesANotePage` | the real app: line starts and baselines no longer shared, or the controls leaving the chrome grid |

---

## What “belongs to the language” meant here

It did **not** mean making the picture page look like a note. A picture has no
type, no summary fields and no title line; those absences are correct and were
left alone. It meant:

- **One component per fact.** The metadata line is the note's component, so the
  count's size, ink and order cannot drift. Reuse was the change, not a
  repaint.
- **One number per fact.** The page column (696/40), the chrome inset (12), the
  control square (28), the glyph (16), the gap (2) and the radius (7) each have
  one home now. The same numbers were already used elsewhere; they were copied
  here.
- **The rank, not the pixel.** The picture's line had to be as quiet as the
  note's line, and the controls had to sit on the glyph ladder — quiet at rest,
  a step up under the pointer, faded when spent. “Full brightness” was the
  symptom; the fact was “a control is not body text”.
- **The states a control claims.** A control whose action cannot change
  anything (zoom at 0.1 or 8) has to say so; a chip that looks live but does
  nothing is a broken promise. Disabled is spent ink, not a second outline.

What stayed local: the picture's zoom verbs (`−`, `+`, fit, fullscreen), the
readout, the canvas and its fit margin. They are the picture page's own
content, but they wear the chrome's numbers.

---

## What I could not change without a new token

These are recorded so the next audit does not mistake them for oversights.

1. **A shared icon-button component.** The family's numbers (28 square, 7
   corner, 16 glyph, 2 gap, quiet→primary ink, hover fill) are still copied in
   the document header (`headerButton`), the tab strip (`iconButton`), the
   sidebar (`iconButtonSized`) and now the picture page (`controlButton`). The
   picture page matches the header, but there is no single owner. A
   `framework/components/...` button and a `DisabledIconInk` token would end it;
   that is a semantic, not a local edit.
2. **The disabled ink fade.** The header fades to 28 %, the tab strip to 35 %,
   and this row to 35 %. Disabled ink is exempt from the 4.5:1 floor, but the
   fade is a local constant three times over.
3. **The readout slot.** 40 DIP is derived from measuring this string at this
   size (36.29). If another surface shares the slot, it needs a token; the
   preview's is 46 at 12 DIP, a different measurement.
4. **A picture's type.** Showing `Image · 2 backlinks` would need a document-type
   fact for pictures, which the frontmatter model does not have. The line is
   correct with an empty type slot; inventing a type would be a new fact, not a
   visual repair.
5. **The tab strip's 12.** `tabs.barPadding` is still its own constant with the
   same value as `theme.ChromeInset`. The header and the picture row now read
   the token; the strip is a small follow-up.
6. **The page's material.** The picture page paints `t.Background`; a note page
   paints the card's `Paper`. In light that is `#ffffff` vs `#fbfbfb`, in dark
   `#1f1f1f` vs `#202020` — within one step, so it does not read as a second
   material, but it is a second surface decision. Making the picture page a
   paper card is a design question, not a token swap.
7. **The canvas fit margin.** The picture is laid out with 32 DIP of air on each
   side (`vw-64`, `vh-64`). That is the canvas's own rule, not page chrome; it
   was not touched.
8. **Fit's enabled state.** Fit is never disabled, because `ResetView` also
   recentres the pan; it is only a no-op when the zoom is 1 and the pan is 0.
   A true “spent” state would need a “nothing to reset” inference, not a token.

---

## Self-review

### Beside a note page

| before — the two page chromes | after — the same two pages |
| --- | --- |
| ![before, beside a note page](images/visual-consistency-image-viewer/before-beside-note-light.png) | ![after, beside a note page](images/visual-consistency-image-viewer/image-beside-note-light.png) |

![beside a note page, dark](images/visual-consistency-image-viewer/image-beside-note-dark.png)

The two page chromes now read as one product: both lines start on the text
column, both sit on the same baseline one page inset under the chrome, both
are the same quiet 13 DIP type. Every remaining difference, and whether it is
intentional:

| difference | intentional? | why |
| --- | --- | --- |
| the note's line has a type (`project · …`), the picture's does not | yes | a picture has no frontmatter; the type slot is empty, as on a type-less note |
| the note's line can carry summary fields; the picture's cannot | yes | there is nothing to summarise |
| the picture's line has view controls at its right; the note's has none | yes | the picture's zoom verbs have no other home; they align with the chrome header, not the text column |
| the note has a title and body; the picture has the picture | yes | the content differs, not the chrome |
| the picture page paints `t.Background`, the note paints `Paper` | recorded, not changed | within one value step in both appearances; see “could not change” #6 |
| the note's header controls and the picture's controls are on one line, but the picture's are in the page row, the note's in the chrome header | yes | both end on `ChromeInset`; the row a control lives in is not the fact |

### Beside the action clusters

- **The sidebar's action cluster** (`sidebar.iconButtonSized`): 28 square,
  radius 7, 16 DIP glyph, no border and no resting fill, quiet ink, a fill on
  hover. The picture's controls are the same shape at the same size with the
  same hover rule. One deliberate difference: the sidebar fades its hover fill
  to 45 % (`RowHover`) because it is a list's cluster; this row takes the fill
  whole, as the document header does, because it is page chrome, not a row.
- **The rail panel's action row** (`navigationrail.drawPanelAction`): a text
  verb row on the panel's own text column (`TextMuted`, no fill). The family
  resemblance is the quiet rank and the 7 DIP arc, not the medium: a text verb
  and an icon control draw from different ladders (§10 — text ink vs glyph ink),
  and the picture's readout is the one text piece in the row, so it uses the
  text token while the buttons use the glyph ladder. Giving the rail a fill on
  hover would make a text row look like a list row; that is a separate
  decision.

The controls were also checked against the **document header** (`headerButton`),
the closest sibling: 28 square, 7 corner, 16 glyph, no border, hover fill, and
disabled-is-spent-ink. The picture's row now uses the same shape and the same
hover, with the disabled fade at 35 % instead of 28 % — recorded above as a
missing token, not a silent difference.

---

## A checklist for the next surface

Before a new page or panel lands, answer these against its sibling:

- [ ] **Which sibling owns this fact?** Render the two side by side at the same
      window width; do not compare a screenshot to a memory.
- [ ] **Is it the same component or a copy?** If it is a copy, diff the ink and
      the type first; those are the parts that drift.
- [ ] **Does the first line start where the sibling's starts?** Read the page
      top from one value (`pageTopInset`), not from the header height plus a
      guess. Count the bands: a header drawn in flow and a spacer is two.
- [ ] **Which column does each thing belong to?** A page's text starts on
      `PageColumn`/`PageGutter`; its chrome controls end on `ChromeInset`. A
      row that mixes both is fine if the two anchors are deliberate.
- [ ] **Is every size on the 4 DIP grid?** Row 24, control 28; a 32 or 34 is a
      sign the control grew around its glyph.
- [ ] **Is the control family complete?** Square, corner, glyph size, gap,
      resting fill (none), border (none), ink, hover (fill + ink step), disabled
      (spent ink, no press).
- [ ] **Does every glyph come from a set?** Check `icons`/`registered` by id;
      no font characters, no emoji, no inline path. Match the stroke to the
      display size (§“Stroke against size”).
- [ ] **Is the readout text or a glyph?** Text ink, tabular figures, a fixed
      slot on the grid, end-aligned if a control follows it.
- [ ] **Does the control tell the truth at its limits?** Press it when the
      action cannot change anything; it must look spent and dispatch nothing.
- [ ] **Does a text label earn its place?** §24c: a recognised icon gets an icon
      and a tooltip; an ellipsis means a menu, and a menu that does not open is
      a lie.
- [ ] **What is intentionally different?** List it. A remaining difference
      without a reason is the next bug report.
- [ ] **Name the test that pins each number.** If there is none, write it.

---

## Evidence

Rendered by `native/nativeui/image_chrome_shots_test.go` at 2× (2800×1800 for a
1400×900 window), both appearances; run it with `MUSE_SHOT_DIR` pointing at
`docs/images/visual-consistency-image-viewer`:

| scene | dark | light |
| --- | --- | --- |
| at rest | `image-rest-dark.png` | `image-rest-light.png` |
| one control hovered | `image-hover-dark.png` | `image-hover-light.png` |
| zoom minimum (0.1×; zoom-out spent) | `image-zoom-min-dark.png` | `image-zoom-min-light.png` |
| zoom maximum (8×; zoom-in spent) | `image-zoom-max-dark.png` | `image-zoom-max-light.png` |
| beside a note page | `image-beside-note-dark.png` | `image-beside-note-light.png` |

`image-rest-dark-band.png` is the 2× crop of the chrome row, for the 16 DIP
glyphs and the 2 DIP gap; the two `before-…` images come from the base revision
with the same scene file, so the pair is the same scene, not a reconstruction.
