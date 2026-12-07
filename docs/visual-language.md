# 视觉语言 / Visual language

A maintained record of the visual semantics this app has accumulated.

These are not design tokens and they do not map to one component or one snippet
of code. A semantic here is a thing a reader would call **the same** when they
see it twice: the paper under the editor and under an overview card, the recess
behind a picture and behind a raw table, the ink of a chevron and of a count.
Implementations move — a package is split, a card is rebuilt, a surface is
reimplemented — and the semantic must survive that. So it is written down here,
with the numbers and with the places that already disagree.

**Verified** against the branch working tree on 2026-11-30 (branch
`ui/redesign-20261128`, with that day's in-flight preview/link-preview/markdown/
sidebar/tabs work). Because that tree was moving while this was written,
citations name **functions**, not line numbers. The code's number is the number;
where prose elsewhere says otherwise, the entry's `Divergence` says so. One owner cited below, `framework/overflowfade`, is part
of that in-flight work (§5); if it is not in your checkout, the same rule is
still implemented by hand in `previewcard.scrollEdges`, `header_fade.go` and the
sidebar's `Render`.

**Verified again, and partly repaired, on 2026-12-01.** The audit's four
user-visible divergences were fixed rather than only recorded: the three lists'
hard-coded blue and the search pane's selection-equals-hover (§3, §4), the raw
table that lost its selection (§2), the chained footer glyph with the ink floors
it broke (§10), and the marker and eyebrow under their floors (§10, §19). Their
entries carry the new numbers and the tests that guard them; the
[验证记录](#验证记录--how-far-to-trust-these-numbers) says which claims moved.

Drag **behaviour** is not recorded here. It lives in
[`docs/drag-and-drop.md`](drag-and-drop.md); this document records only what a
drag *looks like* (§6, §7).

## 怎么读 / How to read an entry

Every entry has the same five fields:

- **意图 / Intent** — what it means to the reader, in one sentence.
- **When** — the conditions it applies in, and explicitly when it must **not**.
- **Form** — the visual facts: sizes, alphas, radii, weights, timings.
- **Where** — the surfaces that must wear it, and the code that owns it today
  (`file:func`).
- **Divergence** — places that claim to wear it and do not match yet. This is the
  part that keeps the document honest; an empty divergence is a claim, not a
  default.

If you are looking at a surface and do not know what you are seeing, start here:

| 看到什么 / What you see | 它是 / It is | § |
| --- | --- | --- |
| a rounded, recessed panel behind a picture, or behind a table's raw Markdown | a slot | 2 |
| a 5 % hairline and two shadows around a floating panel | a floating card | 1 |
| an 11 % accent tint with a 1.5 DIP accent outline at a block's edge | a selected block | 3 |
| a faint grey row behind a row, ~4 % in light | a selected row | 3 |
| a ~2.7 % grey wash under the pointer, no outline | hover | 4 |
| content thinning at a clipped edge, no band of colour | an overflow fade | 5 |
| a 2 DIP accent line with a soft accent glow, across the text column | the insertion bar | 6 |
| the block's own pixels at 60 %, no card, following the pointer | the drag ghost | 7 |
| six dots in the left gutter | the grip | 8 |
| a 2 DIP quiet bar in the gutter beside a picture | the Vim row marker | 9 |
| a 52 % white / 58 % black glyph | quiet ink | 10 |
| 10.5 DIP, weight 650, ~42 % black / 50 % white | an eyebrow | 11 |
| a 40 px H1 over 16 px body, or a 1.4× title inside a popover | the type ladder | 12 |
| a 3 DIP band between a card's edge and its scrollbar | the card padding | 13 |
| `#1e1e1e` showing under `#202020`, or `#141414` as the flat tab strip | the window's surfaces | 14 |
| one rounded fill behind a badge + name + chevron | a hover pill | 15 |
| a 24 DIP plated mark, or its language chip, at a block's corner | the action row | 16 |
| 180 / 170 / 150 / 120 ms | motion | 17 |
| three rounded bars holding a paragraph's shape | the skeleton | 18 |
| a dim `![` / `](` / `[[`, a link-coloured URL | punctuation furniture | 19 |
| a popover that moves with the text when the page scrolls | an anchored overlay | 20 |
| a tiny page in a near-black mount under a hovered tab | the tab preview | 22 |

---

## 1. 浮层纸面 / Floating card

**意图 / Intent** — anything that floats above the window base is cut from one
paper: the editor's page and the overview's previews are the same material, so a
small card reads as the big card seen at a smaller size, not as a panel that
happens to be nearby.

**When** — any surface that floats on the window base: the editor page card
(card mode), the collection grid's cards, the collection list's rows. **Not**
for surfaces *inside* the paper (a slot, a code panel, an inline-code pill) and
**not** for a card the host already wrapped, which asks
`previewcard.Surface{Paper: false}` and owns its own chrome (the hover
popover).

**Form** —

- fill `theme.Paper`: `#fbfbfb` light, `#202020` dark.
- border 1 DIP `theme.CardBorder`: black 5 % light, white 5 % dark
  (`rgba(0,0,0,.05)` / `rgba(255,255,255,.05)`).
- two shadows, never one:
  - light: `(0, 1, 2, 0)` black 5 % + `(0, 8, 20, -6)` black 11 %;
  - dark: `(0, 1, 2, 0)` black 24 % + `(0, 8, 20, -8)` black 42 %.
- radius follows the size, not the token: editor card **10**, list row **12**,
  grid card **14**. A card's corner is a function of how large the sheet is, so
  the paper stays one material while the corner stays proportionate.
- the border is counted as geometry: a paper card's content viewport starts
  after `CardPadding + 1` DIP (`paperInset`), so the scrollbar and the text both
  sit inside the drawn hairline.

**Where** — `native/theme/chrome.go:DressCard` (the owner: fill + `CardBorder` +
both shadows), `native/nativeui/workbench/framework/shell/app_layout.go:renderCanvas`
(editor card, radius 10), `native/nativeui/workbench/framework/previewcard/view.go:surface`
(every paper card; `theme.DressCard(...).Clip()`), `native/nativeui/workbench/framework/previewcard/card.go:GridSurface`
(radius 14), `native/nativeui/workbench/features/vaulthome/view.go:noteCard`
(grid), `native/nativeui/workbench/features/vaulthome/view.go:noteRow` (list,
radius 12).

**Divergence** —

- **The hover popover is not this paper.** `native/nativeui/workbench/features/linkpreview/view.go:Render`
  builds its own box: radius 14, `theme.Paper`, but `theme.PaperBorder`
  (7 % / 9 %, i.e. *louder* than the card's 5 %), and a single
  `(0, 12, 30, -6)` shadow at 22 % instead of the two-shadow dress. The card it
  shows inside is a bare `Surface{}` and takes its chrome from the popover. So
  the one floating surface a reader compares side by side with the editor card
  is cut from different paper.
- The grid card (radius 14), the list row (12) and the editor (10) are the same
  paper with three corners. That is the intended rule, but it means "the small
  card is the big card's indicator" is carried by the fill and the hairline, not
  by an identical corner.
- `previewcard.ViewModel`'s comment still describes the old defaults as
  "the paper card's 5 and 18" (see §13) — a number that no longer exists.

## 2. 槽 / Slot

**意图 / Intent** — content that is not running text sits in a recessed,
column-wide container, so a narrow picture still lines up with the paragraph, a
raw table still reads as a block, and the selection outline belongs to the block
rather than to whatever the picture happens to be.

**When** — a standalone picture block (one picture and no text in the leaf:
`pictureOnlyView`), a picture block showing its own Markdown on the slot's first
line, and a table showing its raw source. **Not** for an inline image in a
paragraph, a rendered table grid, a code fence (its own panel), or a block that
mixes a picture with text. A **missing** picture still gets its slot (the
placeholder sits in it); that is the point of the rule.

**Form** —

- x and width are the text column exactly (`colX`, `colW`); a picture keeps its
  rendered size — the slot's full width when it is wide enough to fill it,
  centred with slot on both sides when narrower, scaled to the column when
  wider — and the slot's height is the picture's height, never stretched to the
  column.
- radius **8**, fill `theme.Slot`: `#f1f1ef` light (one step *below* paper),
  `#262626` dark (one step *above* paper — the same recess would read as a hole
  in the dark).
- text on a slot (a raw table source) keeps `0.6 em` above and below
  (`slotPaddingEm`), so the slot hugs the lines it holds.
- **a selected slot wears the block selection (§3) whatever it holds** — a
  picture, a picture's Markdown line, or a raw table's source. One paint
  (`paintSlotSurface` for fill and tint, `paintSlotOutline` for the 1.5 DIP
  accent edge), so a table does not stop being selected when it shows its
  source.
- **paint only.** The slot is computed from the block's already laid-out box and
  painted behind it; it reserves no space and moves nothing. Entering and
  leaving a picture's source keeps the same slot height.

**Where** — `native/nativeui/workbench/features/editor/image_slot.go`:
`imageSlotRadius` / `slotPaddingEm` (constants), `paintSlotSurface`,
`paintSlotOutline`, `paintPictureSlot`, `slotForPicture` (image geometry),
`tableSourceSlot` (raw table geometry), `paintTableSourceSlot`;
`native/nativeui/workbench/features/editor/image_slot_test.go:TestPictureSlotIsDrawnForAMissingPicture`,
`TestSelectedPictureWearsTheSlotOutline`;
`native/nativeui/workbench/features/editor/table_source_slot_test.go:TestTableSourceWearsTheSlot`,
`TestSelectedTableSourceWearsTheSelection`.

**Divergence** —

- The slot's dark surface (`#262626`) is one step from the dark `theme.Surface`
  (`#252525`) and the dark paper (`#202020`). At a glance all three are "dark
  grey"; only the context says which is a recess and which is a raised chip.
- An inline image in a paragraph has no slot by design, but it also has no
  fallback outline, so the same picture shows two different selection
  behaviours depending on whether it is alone in its block.

## 3. 选中 / Selected

**意图 / Intent** — the thing the next action will act on is marked at the edge
of its own box with the accent, so the mark says "this one" without recolouring
the content inside it.

**When** — a selected picture or raw block (the slot); a selected collection,
type or tree row, and a row in quick open, the command palette, the backlinks
list or the search results (the faded row tint). **Not** for hover (§4), not for
a text selection (the document's own selection paint), not for a table's
structural selection (its own subsystem, but the same family).

**Form** —

- **A selected block** is painted on its slot, in this order: the slot fill, then
  accent at **0.11** over it, then an accent outline at **0.55**, **1.5 DIP**,
  radius 8. The outline is stroked on the slot's own rounded edge (inside the
  slot by 1.5 DIP) and drawn *in front of* the picture, so a full-width picture
  cannot eat the outline and a narrow picture cannot grow it.
- **A selected row** takes `theme.RowSelected(dark)` — `theme.SidebarSelected`
  at 55 % (`rowSelectedFade`), the one token every list paints:
  - light: black 7.5 % × 0.55 = **4.125 %** — `#dcdcdc` over the window base,
    `#f4f4f4` over a sheet's white;
  - dark: white 10 % × 0.55 = **5.5 %** — `#2a2a2a` over `#1e1e1e`, `#2b2b2b`
    over a sheet's `#1f1f1f`.
- **A row's hover** is `theme.RowHover(t.SurfaceHover)` — the surface's hover
  fill at 60 % (`rowHoverFade`), **2.7 %** light / **4.2 %** dark. So a selected
  row outranks a hovered one by weight as well as by the switch, which is what
  makes the two readable as different states, not as two greys.
- rows are **fill-only**: no outline, unlike a slot. A ring around a 28–42 DIP
  row reads as a control, and the slot's outline exists because a picture can
  cover its own fill.
- selection is **exclusive** with hover: the row switch is
  `case selected: tint; case hovered: fill`, so the two never stack. That
  exclusivity, not the alpha ordering, is what keeps a selected row quiet.
- the tint's felt weight is the **area** it covers: the search pane's 56 DIP
  result block reads heavier than a 28 DIP tree row at the same 4.1 %.

**Where** — `native/theme/chrome.go:RowSelected`, `RowHover`,
`rowSelectedFade`, `rowHoverFade` (the weights), `SidebarSelected` (the raw tint
the row fades, still worn whole where a *surface* is picked: a tab's drag gap, a
card, a home chip);
`native/nativeui/workbench/features/editor/image_slot.go`:
`imageSlotSelectionFill` / `imageSlotSelectionBorder` / `imageSlotSelectionWidth`,
`paintSlotSurface`, `paintSlotOutline`, `paintPictureSlot`, `paintTableSourceSlot`;
`native/nativeui/workbench/features/editor/block_drag.go:blockSelected`;
`native/nativeui/workbench/features/sidebar/view.go:navRow`, `treeRow`,
`typeRenameRow`, `hoverFill`;
`native/nativeui/workbench/features/quickopen/view.go:Render`;
`native/nativeui/workbench/features/commandpalette/view.go:Render`;
`native/nativeui/workbench/features/backlinks/view.go:row`, `context` (the band
on the linked line — the accent at 14 % / 20 %, not a selection);
`native/nativeui/workbench/features/search/workspace/view.go:renderResultRow`.
Guards: `quickopen:TestSelectedRowWearsTheRowToken`,
`commandpalette:TestSelectedCommandWearsTheRowToken`,
`backlinks:TestSelectedBacklinkWearsTheRowToken`,
`search/workspace:TestSelectedResultIsNotAHover`,
`editor:TestSelectedTableSourceWearsTheSelection`, and
`native/theme/one_selection_test.go`, which fails if any view spells the old
blue again.

**Divergence** —

- **The tree's drop target is a second row mark**: selected tint plus a 1 DIP
  `SidebarText.Alpha(0.28)` border (`sidebar/view.go:treeRow`), where a selected
  row has no border at all. A drop target and a selection are different states,
  but both read as "the row is picked".
- The row tint composites with different grounds: the sidebar is transparent on
  `theme.Canvas` (`#e5e5e5` / `#1e1e1e`), quick open, the palette and the
  backlinks sheet paint `t.Background` (`#ffffff` / `#1f1f1f`), and the search
  pane paints `theme.Paper` (`#fbfbfb` / `#202020`). One alpha, three grounds —
  the same 4.1 % is a 9-step drop on the base and an 11-step drop on white.

## 4. 悬停 / Hover

**意图 / Intent** — hover is a weak neutral wash that says "the pointer is here"
and nothing more; it must never be mistakable for selection.

**When** — rows, pills, list items, icon buttons. **Not** on an already-selected
row, not on a row that is a drop target, and not on the block a drag is
carrying (that block gets the page fade, §7).

**Form** — a row's wash is `theme.RowHover(t.SurfaceHover)` = `SurfaceHover` at
`rowHoverFade` 0.6; a tab, a button or a control takes `SurfaceHover` whole:

- row, light: black 4.5 % × 0.6 = **2.7 %**; dark: white 7 % × 0.6 = **4.2 %**;
- control/tab, light: **4.5 %**; dark: **7 %**.

The row/group keeps its own radius (§15); hover changes the fill only, never the
metrics. Icon buttons are the exception that proves the rule: they lift their
*paper opacity* (`0.72 → 0.88`, §16) instead of laying a grey wash over a
translucent fill.

**Where** — `native/theme/chrome.go:RowHover`, `rowHoverFade` (the weight);
`native/nativeui/workbench/features/sidebar/view.go:hoverFill` and its callers
`brandRow`, `iconButton`, `navRow`, `treeRow`, `eyebrow`;
`native/nativeui/workbench/features/quickopen/view.go:Render`,
`commandpalette/view.go:Render`, `backlinks/view.go:row`,
`search/workspace/view.go:renderResultRow` (the lists);
`native/nativeui/workbench/framework/shell/app_layout.go:applyTheme`
(the `SurfaceHover` values).

**Divergence** —

- **Two strengths, by role.** The sidebar's rows and the four list surfaces now
  all take the 0.6 fade (2.7 % / 4.2 %), which is what makes a selected row in
  them read as stronger than the hover beside it. A tab
  (`tabs/view.go:tabView`, `stripPills`) still takes the full `SurfaceHover`
  (4.5 % / 7 %) because it is a paper pill, not a row — 1.67× the wash of the row
  it sits above. The settings list, the outline, the properties panel and the
  assistant panel still hover at full alpha too, so "hover" is one name with two
  weights, chosen per surface rather than by one rule.
- The panel drawer's handle has no fill at all: it uses the grip's opacity ramp
  (`grip.Alpha`, §8), so the app's pointer feedback has a third spelling.

## 5. 溢出渐隐 / Overflow fade

**意图 / Intent** — content cut by a viewport edge shows that it continues: the
material behind the surface comes through, so the cut reads as the content
thinning and the reader sees "there is more", not a grey band or a hard crop.
**A dissolve gives up content; it never adds light** — on a translucent surface
that means a mask, not a tint. A surface that is a material in its own right
(the editor's page) keeps its pixels and only loses its focus instead.

**When** — only on an edge with hidden content in that direction: the top only
once the content has been scrolled past, the bottom only while it has not
reached its end, the left/right of a horizontal strip likewise. **Never** on a
settled end, never on content that fits, never over the scrollbar, and never
with input.

**Form** —

- the shared rule is `overflowfade.Cut(offset, max, overflows)` with a 0.5 DIP
  settle tolerance; a surface that fits and has been measured (`max` 0) gets no
  edge at all, and each edge is tested independently.
- a translucent surface dissolves: `overflowfade.ScrollEdge{Treatment:
  Dissolve}.Apply(el, viewport)` masks the element's own alpha with a linear
  gradient — clear at the cut edge, full one reach in — so the rows fade and the
  material behind them is what the band shows. No colour is painted. The
  gradient spans one axis; a surface cut on both takes the vertical one, the
  reading direction. The viewport is the box the last frame laid out, because
  the band's depth is in DIPs, not a fraction guessed before layout.
- `Treatment` names the three ways an edge can read: **Dissolve** for text over
  a surface the surface cannot name (the sidebar over the window material, the
  tab strip's sides); **Blur** for a surface that is a material and should stay
  put (the editor's page under its floating header); **Shadow** for a bar of
  items that must stay legible while it shows there is more. Dissolve and Blur
  are built; Shadow is declared and leaves the content as it is.
- a blurred edge is a strip over the element's top, not a mask on it:
  `ScrollEdge{Treatment: Blur}` paints the graded 8 / 3 / 1 DIP backdrop blur
  over the element's own pixels, near-solid over `Header`, reaching `Reach`
  below it, with the eye-tuned 20 % veil of the theme's background, and arrives
  over `FadeRamp` (48 DIP) of `ScrollY`. The strip stops `KeepOut` short of the
  right edge, so a scrollbar the element paints itself keeps its pixels. It is
  painted on the element (`DrawOver`), so a scroll container keeps its layout
  and its own bar.
- a tint is the fallback for a surface that is **provably opaque**: `Fade`,
  `Show`, `Paint` and `Attach` paint a linear gradient of the surface's own
  colour, solid at the cut edge and `tint.Alpha(0)` into the content. It is
  correct only where the tint equals what is actually painted behind the band —
  a paper card, a sheet filled with the same colour. On a translucent surface
  the same paint adds light, which is the bug this entry records.
- a vertical edge stops `KeepOut` short of the right edge, over the scrollbar's
  band (its 6 DIP thumb, 3 DIP inset and air). Defaults: reach 24, keep-out 10,
  bar keep-out 12. Keep-out is asked for only where the bar paints *inside* the
  element (the editor's page draws its own bar); a scroll container's own bar
  paints after its mask and stays clear without it. A dissolve pays a mask
  image for the union that keeps the band whole, and a blur only narrows its
  strip, so both take it explicitly rather than by default.
- reaches in use: tab strip **10**, short lists (sidebar, backlinks, search)
  **14** (`SmallReach`), a wide table's columns **16**, the editor's top strip
  **20** (`FadeReach`, under the 44 DIP header and arriving over 48 DIP of
  scroll), popover card **22**, grid card **34**. Keep-outs: card **8**
  (`fadeBarBand`), the editor's blur strip **12** (`BarKeepOut`), default **10**.
- every edge is visual only: no strip or mask takes input. A mask clips nothing
  of the element's input and the strips are `IgnoreInput(true)` / pass-through.

**Where** — `native/nativeui/workbench/framework/overflowfade/overflowfade.go`:
`Cut`, `ScrollEdge` (`Dissolve`, `Blur`), `Treatment`, `Fade`, `Show`, `Paint`,
`Attach`, `Cover`, `SmallReach`, `BarKeepOut`; and
`overflowfade/blur.go`: `FadeCache`, `FadeReach`, `FadeRamp`, `paintBlur` (the
shared owner);
`native/nativeui/workbench/features/sidebar/view.go:Render` (`ScrollEdge`,
reach 14, applied to the scroll body);
`native/nativeui/workbench/features/tabs/view.go:Render` (the strip's sides,
`Edges{Left, Right}`, reach 10);
`native/nativeui/nativeui/view.go:App.editorEdge` (the editor's top strip,
`Treatment: Blur`, header 44, reach 20 at `FadeReach`, keep-out 12, applied
through the editor's `Edge` hook);
`native/nativeui/workbench/framework/previewcard/view.go:scrollEdges` (opaque
cards, `Tint: theme.Paper`, `KeepOut: fadeBarBand`);
`native/nativeui/workbench/features/editor/blocks/table/tableui.go:OverflowFade`
(a wide table's columns, reach 16, tinted over the page);
`native/nativeui/workbench/features/outline/view.go:render` and
`features/search/findreplace/view.go:Render` (`AttachEdge`, `SmallReach`: lists
inside the sidebar panel, which is the window material when the shell is
translucent);
`native/nativeui/workbench/features/backlinks/view.go:Render` and
`features/search/workspace/view.go:renderBody`/`renderList` (`Attach`,
`SmallReach`, the sheet's own `theme.Paper` fill);

**Divergence** —

- **The tab strip used to read as a shadow.** Its edge was `tabEdgeInk` = black
  7 %, because the strip floats over a translucent window and had no opaque
  surface to thin. It now dissolves like the sidebar; the shadow survives only
  as the `Shadow` treatment's description.
- **The blur's veil adds a little light.** The strip keeps the page's pixels
  but paints 20 % of the theme's background over them as it fades out. That
  light is what takes the edge off the copy and it is eye-tuned; on paper it is
  invisible, but over a dark block it does lift the band's foot.
- **The collection home still hand-rolls the blur.** `vaulthome/view.go` wraps
  the whole scroll body in `GradedBlur` plus `MaskLinearGradient` instead of
  `Treatment: Blur`: the same idea as a page-wide effect layer, where the
  editor's is a strip over the header. The treatment is ready for it to move
  onto, but the home is being reworked separately.
- **Six reaches and three keep-outs** for one rule: 10 / 14 / 16 / 20 / 22 / 34
  and 8 / 10 / 12. The popover's 22 and the grid card's 34 are both "a card's
  edge"; the sidebar's, backlinks' and search's 14 are all "a short list". The
  shared package made the *decision* one function, but the numbers are still per
  surface, and the set is growing as surfaces join (the wide table's 16 is the
  newest).
- The card's fade stops 8 DIP short of the bar while the shared default is 10
  and the editor's strip is 12, for the same 6 DIP thumb.
- **`Attach`'s tint is only as right as the sheet behind it.** The popovers
  pass `t.Background`, which their own fill uses; a sheet that fills with any
  other colour must change its tint with it, or move to a mask. Same for the
  table's composed tint over `theme.Paper`.
- `Cut` treats a measured-zero `max` as "not yet laid out" and fades the end,
  which is deliberate: a first frame with overflow shows the foot fade rather
  than a hard crop. A surface that is genuinely unscrollable but reports
  `max == 0` while overflowing would show a fade that never goes away.
- A mask resolves its band against a viewport measured on a previous frame;
  both the sidebar and the tab strip ask for one more frame while that box is
  zero, so the first settled frame may show no edge for a tick.
- A dissolve is a paint effect on the element; the keep-out union is a mask
  image made once per size. It is cheaper than a per-frame effect layer and
  costlier than a plain gradient, which is why translucent surfaces take it and
  opaque ones keep the tint.

## 6. 插入指示条 / Insertion bar

**意图 / Intent** — where a dragged block will land is an accent bar across the
text column, lit by its own glow, so the eye reads a place on the page rather
than a line someone drew.

**When** — a block drag from the gutter is in flight and the pointer is over the
document. **Not** for a link drop into text (that is a caret which opens into a
gap, see [`drag-and-drop.md`](drag-and-drop.md)), not for a table's row/column
reorder (its own 3–4 DIP preview), not for a drag over another surface.

**Form** —

- short side **2 DIP** (`grip.BarThickness`), fill `theme.Accent`, ends rounded to
  half the thickness (1 DIP), length the text column's width.
- glow: accent at **0.45**, blur 10 DIP, no offset, painted under the line — the
  bar is *lit*, not ruled.
- the nearest boundary is always marked, clamped to the document's first/last
  block; the bar slides between boundaries at **150 ms** cubic ease-out and fades
  in over **120 ms**. It is **eager**: it appears on the first frame the drag is
  live and has no dwell. The carried block is simultaneously covered by the page
  at 0.55, so the bar and the pale copy say "from here, to there" together.

**Where** — `native/nativeui/workbench/framework/components/grip/grip.go`:
`BarThickness`, `BarMotion`, `Bar`; `native/nativeui/workbench/features/editor/block_drag.go`:
`blockDragBarView`, `blockDragBar`, `boundaryBar`.

**Divergence** —

- **The sidebar's drop line is the same bar, unlit.** `sidebar/view.go:treeRow`
  paints a 2 DIP accent line, radius 1, inset 4/6 in the row — same thickness,
  same colour, no glow, no slide (it is built where it lands). One semantic, two
  finishes.
- **Table reorder has a third bar.** `blocks/table/selection_ui.go` previews a
  row/column move with a 3 DIP accent bar at 0.5 alpha, and a 4 DIP bar while the
  handle drag is live. Neither the 2 DIP thickness nor the glow is shared.
- The link-drop preview is not this bar: it is a caret that rests 400 ms and then
  opens into a gap at 160 ms. A reader who has learned "a bar means a block will
  move" is not misled, but the two insertion signals are different objects.

## 7. 拖拽影像 / Drag ghost

**意图 / Intent** — what follows the hand is the block's *own painted pixels*,
ghosted: the thing being carried, not a card that describes it.

**When** — a block drag from the gutter, pointer inside the page. **Not** for a
tab drag (the real pill is lifted and slid, no ghost), not for a file/folder drag
from the tree (the dnd framework's own projection), not for a link drop (no
ghost at all). Behaviour is in [`drag-and-drop.md`](drag-and-drop.md); this entry
is only the look.

**Form** —

- opacity **0.6** on the block's bitmap; **no** background, border or radius.
- offset **+12 / +8 DIP** from the pointer (down and right, so the hand does not
  cover the text), kept **8 DIP** inside the window — except for a table (see
  below).
- size is the block's own, scaled by `min(1, 0.9·W/w, 0.85·H/h)`: capped
  proportionally to the window, and **never upscaled** (a small block drags at
  1:1). A block still too tall after the cap is cut, and its last **24 DIP** fade
  in **8** steps.
- **A table is the one exception**: its ghost keeps the whole grid — every
  column and row, from the table's content origin — is never scaled or cut, and
  follows the pointer past the page column and the window's edge. This is not
  the rule for other blocks; see
  [`block-drag-confinement.md`](block-drag-confinement.md).
- the bitmap's larger axis is capped at **1600 px**; the ghost is a thumbnail of
  the whole block, never a crop (a table's bitmap is likewise capped for memory,
  but its display size is the table's own).
- the source block is covered with `theme.Paper` at **0.55**
  (`blockDragFadeAlpha`), clipped to the viewport, so the page reads pale where
  the block was.

**Where** — the placement and raster rules are the shared
`native/nativeui/workbench/framework/dragghost` package (`ToWin`, `Carried.Place`,
`Snap`, `PolicyFor`; invariants in
[`ghost-invariants.md`](ghost-invariants.md)). The look lives in
`native/nativeui/workbench/features/editor/block_drag.go`: `blockGhostAlpha`,
`blockGhostOffsetX/Y`, `blockGhostMargin`, `blockGhostShareW/H`,
`blockGhostFadeH/Steps`, `blockGhostRasterCap`, `blockGhostSize`,
`blockGhostRaster`, `blockGhostView`, `blockGhostSnapshot`, `paintBlockGhost`;
`blockDragFadeView` (`blockDragFadeAlpha`). The table band ghost
(`table_ghost.go`, `blocks/table/selection_ui.go`) rides the same framework.

**Divergence** —

- **Two alphas a reader can confuse**: the carried copy is 0.6, the pale source is
  0.55. They are adjacent in meaning and 9 % apart in value; nothing in the
  screen says which is which except that one moves.
- The offset and the margin are still this drag's own presentation values, but the
  placement, the window share, the clamp and the raster are the shared `dragghost`
  policy now (see [`ghost-invariants.md`](ghost-invariants.md)); a second ghost draws
  from that table instead of copying these numbers. The dnd framework still has no
  shared "lift" (offset, margin, opacity), so a drag source outside the editor would
  either reuse `dragghost` or invent its own.
- The tab strip lifts the real pill instead of ghosting it
  (`tabs/view.go:stripPills`), and the tree uses dnd's projection. Three drag
  visuals, one of which is this entry; the other two are not recorded anywhere
  but their code.

**Overview 卡 / Overview card** — 卡片从 overview 拖出时,跟手的副本是 toolkit 的
拖拽影像本身(0.75 淡化);副本拖到**文件夹落点**上时等比缩到 **1/4**
(`vaulthome.dragFolderScale`),以按住点为锚——它是整页宽,全尺寸会盖住正在判定它的
树;手离开树的应答,副本长回原大。留在槽位里的**源卡**淡化到 **0.4**
(`cardDraggedFade`),与编辑器块的"源位蒙纸 0.55"同一语义:留下的是被拿住,不是被丢弃。

## 8. 把手 / Grip

**意图 / Intent** — six dots in the gutter are the one handle for moving a block
or a table row/column; quiet at rest, louder as the hand approaches, loudest in
the hand.

**When** — the block under the pointer or held; a table's row/column handles on
hover. **Not** on a block with no gutter (a narrow window: the grip would cover
the text), not when a block's own handles occupy that strip.

**Form** —

- six dots, `DotSize` 2, `DotStep` 4 → **6 × 10 DIP** of ink at scale 1; a table
  plate is **10 × 24** (vertical) / **24 × 10** (horizontal), radius 5,
  `TableControlBackground`.
- a block's grip is drawn at **`GripScaled` 1.35** (about 8 × 13 DIP of ink, 7 ×
  13 at some half-pixel positions), in a **12 × 26** hit box; the table keeps
  `Grip` at scale 1 so its dots stay exactly 6 × 10.
- gap from the text column: **20 DIP**; a table's is **34** (20 + 14,
  `tableViewHandleGap`), because its row handles are 14 wide and start 18 out.
- ink is `TableControlInk` (`#8b8b88` light, `#b0b0ad` dark); the opacity ramp is
  **0.28 rest / 0.5 hover / 0.85 held**, animated at **120 ms** ease-out with
  `NonMotion: true` (an opacity moves nothing, so it still deepens under
  "reduce motion"). There is no plate: the motion is what says "handle".
- a block's grip stays above the drag fade (`ZIndex(1)`), so it does not
  disappear under the page while it is being used.

**Where** — `native/nativeui/workbench/framework/components/grip/grip.go`:
`DotSize`, `DotStep`, `IconBox`, `Alpha`, `Grip`, `GripScaled`, `Ink`;
`native/nativeui/workbench/features/editor/block_drag.go:blockGripView`,
`blockGripRect`; `native/nativeui/workbench/features/editor/blocks/table/selection_ui.go:selectionHandle`.

**Divergence** —

- **The same "grip" is two sizes**: 1.35× for a block, 1× for a table. The
  comment explains why (the table's dots must stay what they were, and below ~1.35
  lucide's dots merge), but a reader comparing a table row handle with a block
  handle sees 6 × 10 next to ~8 × 13.
- **The drawer handle shares the ramp but not the shape**: a 2 × 8 / 3 × 40 /
  4 × 56 capsule (`app_layout.go`, the panel's edge) uses `grip.Alpha` with
  `Text` / `TextMuted` ink, not `TableControlInk`, and no dots. It is a sibling
  of the grip, not an instance.
- The table's plate appears only while the pointer is over the handle; the
  block's grip has no plate at all. "Grip" therefore has two chromes and one
  hit-box convention.
- The grip's ink is a *table* token (`TableControlInk`) used for the document
  gutter: a naming residue, not a visual mismatch, but the first thing to fix if
  the tokens are ever renamed.

## 9. Vim 行标记 / Vim row marker

**意图 / Intent** — when Vim walks the virtual rows of a tall picture, the
position inside the picture is a short quiet bar in the gutter: the picture's own
edge stays clean and no caret is drawn where there is no text.

**When** — the "lines" block-walk strategy, Vim normal/visual mode, the cursor on
a picture block with more than one virtual row, row > 0, and a gutter wide
enough to hold it. **Not** row 0 (that is the block's Markdown line and uses the
ordinary text caret, at the caret's own x), **not** the "one-stop" strategy, not
in insert mode, not when the window has no gutter, and not on a table or fence
(their rows hold text).

**Form** —

- width **2 DIP** (`vimImageRowMarkerW`), height `min(line height, the slot
  remaining below the row)`, one line per row so it grows with the text.
- x is centred in the **grip's** 12 DIP box (`grip.X + (12 − 2)/2`), so it lives
  in exactly the strip the grip stands in; it never reaches the slot's edge.
- ink is `theme.SidebarIconQuiet` (white 52 % / black 58 %) — the same quiet ink
  as a chevron, not the caret's accent, not the selection's accent. No glow, no
  cap, no text.
- the row is also scrolled into view by its own rect; the marker is the only
  thing painted.

**Where** — `native/nativeui/workbench/features/editor/media_virtual_image_rows_adapter.go`:
`vimImageRowMarkerW`, `vimImageRowMarkerRect`, `vimImageRowScrollRect`,
`vimImageGeometry`; painted in `native/nativeui/workbench/features/editor/paint.go`
(the walked-picture branch); `vim_image_row_marker_test.go` pins its geometry,
its gutter containment and its ink.

**Divergence** —

- **There is no marker for any other block type.** A tall table's virtual rows
  use the text caret because table rows carry text; a fence's or a diagram's
  rows have no position marker at all. The rule is written for pictures because
  pictures are the one block whose rows are not text.
- **The marker's x is the grip's box**, not a position constant. If the grip's
  gap or width changes, the marker moves with it — intentional, but it means the
  marker cannot be described without the grip's geometry.
- Its height is `min(line, slot remaining)`, so the last row can be shorter than
  a line; no test pins that, only that each marker sits at its row's y.

## 10. 墨色层级 / Ink hierarchy

**意图 / Intent** — primary ink is for what the reader acts on, quiet ink for
what they only need to locate, body ink for prose, eyebrow ink for labels; and
secondary ink must be *lighter* than primary in **both** appearances, or the
hierarchy inverts in one of them.

**When** — every glyph and every quiet line of text in chrome. **Not** for
disabled states (opacity), danger (its own red), links (accent-derived), or code
(the editor's token colours).

**Form** — two ladders, not one: **glyphs** (primary, quiet) and **text**
(body, muted, eyebrow). A token from one ladder is not ranked against the other;
what a reader compares is two glyphs side by side, or two words side by side.

| Role | Light | Dark | Notes |
| --- | --- | --- | --- |
| primary icon `SidebarIcon` | black **68 %** | white **60 %** | 7.2:1 / 6.7:1 on the base |
| quiet ink `SidebarIconQuiet` | black **58 %** | white **52 %** | 5.0:1 / 5.4:1 on Canvas; **do not chain another Alpha** |
| row label `SidebarText` | `#262626` | `#ededed` | |
| body `MarkdownColors.Body` | `#444442` | `#d6d6d2` | 9.4:1 / 11.2:1 on paper |
| muted body `theme.TextMuted` | `#65656f` | `#9c9c9c` | 4.6:1 on the base, 5.6:1 on paper; **text only, never a glyph** |
| eyebrow `Eyebrow` | black **56 %** | white **50 %** | 4.6:1 / 5.1:1 on the base |

- the glyph rule is an **ordering**, not a value: quiet < primary in perceived
  contrast, in both modes. On dark, "lighter" means closer to the background
  (lower white alpha); on light, closer to the background (lower black alpha).
- the **floors** are the WCAG ones: 3:1 for furniture a reader only locates (the
  Markdown marker, §19), 4.5:1 for anything with words in it — the eyebrow, the
  quiet glyphs and their counts — and for the muted body ink, which carries the
  note's path. Both floors are measured in
  `native/theme/ink_floor_test.go:TestInkFloors`.
- quiet ink is a *floor*: measured to keep 4.5:1 against the window base, and
  explicitly not to be multiplied again (`SidebarIconQuiet`'s comment records the
  count that a chained `Alpha` took to 4.4:1).
- **`TextMuted` is text, not a glyph**, and it is measured against text: 4.6:1
  on the base in light and 6.0:1 in dark, a rank under the primary *icon* (7.2 /
  6.7). A glyph that wants that weight takes `SidebarIconQuiet`; that is why the
  footer's settings mark is quiet ink and not `TextMuted.Alpha(0.7)`.
- the eyebrow used to sit at 2.9:1 in light because it was treated as "quieter
  than the quiet floor". It is text at 10.5 DIP, so it now clears 4.5:1, landing
  at the muted body ink's own weight.

**Where** — `native/theme/chrome.go`: `SidebarIcon`, `SidebarIconQuiet`,
`SidebarText`, `TextMuted`, `Eyebrow`, `Divider`;
`native/theme/markdown.go:MarkdownColors`;
`native/nativeui/workbench/framework/shell/app_layout.go:applyTheme` (which sets
`TextMuted` from `theme.TextMuted`);
`native/nativeui/workbench/features/sidebar/view_test.go:TestQuietGlyphsStayReadable`;
`native/theme/ink_floor_test.go:TestInkFloors`.

**Divergence** —

- **Four chevrons, two inks.** `sidebar/view.go:newNoteGroup` draws its menu
  chevron at `SidebarIcon` (primary), and `sidebar/view.go:vaultChevron` does
  the same for the vault menu, while a folder's disclosure in `treeRow` and the
  section eyebrow's fold control (`eyebrowButton`) draw at `SidebarIconQuiet`.
  The chevrons a reader can see in the same column can differ by a full rank.
- **Two ladders meet in one row.** Backlinks' glyph is `SidebarIconQuiet` and its
  path and count are `TextMuted` (`backlinks/view.go:row`). That is defensible —
  a glyph and a word, each on its own ladder — but on the sheet the two land at
  nearly the same weight (5.3:1 light / 5.5:1 dark for the glyph, 5.8 / 6.0 for
  the text), so the row reads as one quiet rank, not two.
- **Chained alphas below the floor are still in the tree.**
  `explorer/filetree/view.go:Render` draws its disclosure chevron at
  `TextMuted.Alpha(0.55)` and its "cut" label at `.Alpha(0.58)`, and the
  sidebar's empty-tree hint at `TextMuted.Alpha(0.8)`
  (`sidebar/view.go:treeRows`) — the pattern this entry forbids, in surfaces this
  pass did not own.

## 11. 眉标 / Eyebrow

**意图 / Intent** — a small, quiet, semibold label that names a group (a
sidebar section, a backlink's source, the folder of a note shown in a hover
popover) without competing with the rows it labels.

**When** — above a group of rows or a hover popover's title, and above the
context excerpt in the backlinks sheet. **Not** on a collection card: the card
starts at its title, and the folder is context only where the reader arrived
from a link elsewhere. **Not** for a card's fallback title, not for a count
beside a row (that is quiet ink, §10), not for a toolbar label.

**Form** —

- sidebar section label: **10.5 DIP**, weight **650**, `theme.Eyebrow`, one line
  with an ellipsis, in a 28 DIP row, radius 6, padding `0, 6, 0, 8`. The row's
  own height is the gap; a divider adds `8` above and below it. Its two controls
  (plus, fold) are 20 DIP buttons that fade in on hover and keep their space, so
  the label never shifts.
- backlinks: section label **10.5 / 650** in a 26 DIP row; the source-note label
  above the excerpt is the same **10.5 / 650** with `theme.Eyebrow`.
- popover context line: `ramp.Meta`, weight **600**, line 1.2, a 5 DIP gap under
  it. On the grid miniature's ramp `Meta = 9.5 × scale` (0.95 × its body, which
  the card's footer still uses); when a host names the card's body,
  `Meta = 0.72 × body`. The collection grid card does not draw it.
- **no uppercase and no letter-spacing anywhere.** The labels are CJK, the
  product's case is not a typographic device here, and no call site sets
  tracking. The eyebrow's quietness is carried by size, weight and ink only.

**Where** — `native/nativeui/workbench/features/sidebar/view.go:eyebrow`,
`eyebrowButton`, `eyebrowHeight`; `native/nativeui/workbench/features/backlinks/view.go:eyebrow`
and `context` (the source label); `native/nativeui/workbench/framework/previewcard/view.go:contentElement`
(the popover's context line); `native/nativeui/workbench/framework/previewcard/card.go:metaSize`,
`ramp`; `native/nativeui/workbench/features/linkpreview/view.go:popoverRamp`.

**Divergence** —

- **The "uppercase, slight tracking, 0.85–0.9 × body" description is not in the
  code.** Nothing uppercases or tracks. The measured ratios are 0.81 (10.5/13 in
  the sidebar), 0.84 (10.5/12.5 in backlinks), 0.95 (9.5/10 on the grid
  miniature's footer) and 0.72 (a popover's body-named ramp) — four ratios, no
  single band.
- The popover's eyebrow is weight **600**; the list's is **650**. Same semantic,
  two weights. The grid card has neither: it starts at its title.
- The backlinks meta row mixes two inks: the source name is eyebrow ink, the
  count is `TextMuted`. Both now clear the text floor (§10), but they are 4.6:1
  and 5.8:1 on the sheet, so one line still carries two weights.
- `ui-redesign-brief.md` gives the eyebrow an **18 DIP top margin**; there is no
  such constant in the code. The 28 DIP eyebrow row is the gap, and the section
  divider adds 8 above and below. The brief also says the eyebrow is uppercase —
  see the first bullet.

## 12. 字号层级 / Type hierarchy by surface

**意图 / Intent** — display size is a function of how much room the surface has:
a page can afford a masthead, a card cannot, and a popover sits between. The
ratio shrinks with the surface because a title's job changes from "name the
document" to "name this sheet among other sheets".

**When** — every title and document heading. **Not** for code, math, table text
or diagram labels, which carry their own scales.

**Form** —

- **page**: H1 **2.5×** body, H2 **1.7**, H3 **1.35**, H4 **1.15**, H5 **1.05**,
  H6 **1**. At the 16 DIP body that is 40 / 27.2 / 21.6 / 18.4 / 16.8 / 16. H1/H2
  are weight 700, line 1.25; the rest 600, line 1.35.
- **grid card (no host body)**: the body is the miniature's `10 × scale` (the
  scale is bounded to 0.62–1.05, so **6.2–10.5 DIP**), the fallback chrome title
  is `22 × scale` (**2.2×**), the meta `9.5 × scale`; document headings keep the
  **page's** ladder (2.5/1.7/…), because `CardHeadings` is nil for this host.
- **card with a named body (the popover)**: body = **0.9×** the editor body;
  chrome title = **1.4×** that body, capped at 24 DIP; meta **0.72×**; document
  headings are demoted to **1.8 / 1.45 / 1.25 / 1.12 / 1.03 / 1**.
- **list rows**: 15 title over a 13 excerpt (1.15); backlinks' sheet title 14 over
  its 12.5 rows (1.12); the collection home's own header is 30 (2.0× the list
  row's title).
- **why it shrinks**: a page's H1 is the document's name and can take a band of
  its own below the chrome. Inside a card the same H1 is one of a handful of
  lines and the card *already has* a chrome title above it; at 2.5× a 10 DIP body
  it would be 25 DIP — taller than the card's own title, and a second masthead on
  a 180 DIP sheet. Demoting it to 1.8 keeps the note's *relative* hierarchy
  (H1 > H2 > H3) while leaving the card's title the largest thing on the sheet.
  The same logic caps the popover's chrome title at 1.4×: the popover is a
  reading surface, not a poster.

**Where** — `render.StyleHeading` in the `muse-editor` module
(`markdown/render/typography.go`, ratios `2.5, 1.7, 1.35, 1.15, 1.05, 1`), used
by `native/nativeui/workbench/framework/markdown/typography.go:HeadingSize`;
`native/nativeui/workbench/framework/markdown/metrics.go:CardHeadings`,
`PreviewMetrics.HeadingSize`; `native/nativeui/workbench/framework/previewcard/card.go:ramp`,
`titleSize`, `bodyFontSize`, `metaSize`; `native/nativeui/workbench/features/linkpreview/view.go:popoverRamp`
and its `popover*Ratio` constants; `native/nativeui/workbench/features/vaulthome/view.go:noteRow`.

**Divergence** —

- **The circulated ratios are wrong.** The page's H1 is **2.5**, not 2.0; the grid
  card's fallback title is **2.2**, not 1.25; and 1.25 is the *card's H3* ratio,
  not a title. The popover's 1.4 is the only one of the three that matches.
- **The heading demotion misses the grid.** `CardHeadings` is applied only when
  the host names `TypeRamp.Body` — the popover. The grid miniature keeps the
  page's 2.5× H1, so a note opening with an H1 draws it at `25 × scale`, always
  larger than the card's own fallback title (`22 × scale`) and at the widest
  column (230 DIP, scale 1.05) larger than the chrome title in absolute DIPs
  (26.3 vs 23.1). A miniature note is the one place a heading outranks the sheet.
- The card's title cap (`min(body × 1.4, 24)`) exists only on the named-body
  path; the miniature has no cap, so the same note previewed in a card and in a
  popover has two different title-to-body relationships.
- The home's own title (30) is on no ladder: it is 2.0× the list row's 15, 2.9×
  the grid card's body, and unrelated to the page's H1 (40). It reads well, but
  a future surface has no rule to place itself against.

## 13. 两层内边距 / Two paddings

**意图 / Intent** — a card has an **edge band** that belongs to the chrome (the
scrollbar and the scroll edge live there) and a **reading margin** that belongs
to the text; they are different quantities with different owners, and merging
them moves the scrollbar whenever someone wants more air.

**When** — every paper card. **Not** for a bare card a host has already wrapped
(it keeps its own margins), and not for the slot's `0.6 em` padding (§2).

**Form** —

- **CardPadding = 3 DIP** (`DefaultCardPadding`): the band between the card's
  edge and the content viewport. With the 1 DIP paper hairline the viewport inset
  is **4** DIP (`Inset(GridSurface)`). The 6 DIP scrollbar is painted **3 DIP
  inside the card's edge**, i.e. in this band (`ScrollbarInsets(0, -viewportInset, 0, 0)`);
  the overflow fade also stops short of it (§5).
- **ContentPadding (reading) = `clamp(0.07 × W, 10, 18)`** — 7 % of the card's
  width, never below 10, never above 18: 185 → 13, 300 → 18. It is split per
  axis in the current tree (`ContentPaddingX`, `ContentPaddingY`); the popover
  takes **X = 24, Y = 18** so a 420 DIP column does not read cramped while the
  vertical rhythm stays the card's.
- the two are composed, not alternatives: a 180 DIP grid card spends 4 + 12.6
  ≈ **17** per side; the popover spends 4 + 24 = **28** horizontally and 4 + 18 =
  **22** vertically.

**Where** — `native/nativeui/workbench/framework/previewcard/card.go`:
`DefaultCardPadding`, `DefaultContentPadding`, `minContentPadding`,
`contentPadRatio`, `ContentPaddingFor`, `pads`, `Inset`, `viewportInset`;
`native/nativeui/workbench/framework/previewcard/view.go`: `contentElement`,
`contentPads`, the `ScrollbarInsets` call;
`native/nativeui/workbench/features/linkpreview/view.go`: `popoverReadPadX/Y`;
`native/nativeui/workbench/features/vaulthome/view.go:cardPadding`.

**Divergence** —

- **Which one must not move**: when someone asks to "make the padding bigger",
  the answer is **ContentPadding**, never **CardPadding**. Widening CardPadding
  moves the scrollbar and the fade's band; it is a chrome measurement, not a
  reading margin. The popover's 24 is exactly this: the reading margin grew, the
  edge band stayed 3 + 1.
- **The code comment is stale**: `previewcard.ViewModel` still says
  "CardPadding and ContentPadding default to the paper card's 5 and 18". The
  code's numbers are 3 and 18 (and the reading padding is now two fields). A
  reader who copies the comment gets a 5 DIP band and a scrollbar 2 DIP too far
  in.
- `vaulthome/view.go:cardPadding` is a derived constant
  (`Inset(GridSurface) + DefaultContentPadding` = 22) that no caller reads, and
  that would be wrong for a narrow card (whose reading padding is 10–18, not 18).
  It is the exact kind of duplicated number this document exists to prevent.
- The home page's own scrollbar is inset **8** (`ScrollbarInsets(0, 8, 0, 0)`),
  while a card's sits at 4. Two gutters for the same thumb, on the same screen.
- Splitting the reading padding into X/Y is new: a host that sets only one axis
  silently takes the width-derived value for the other, which is convenient but
  means "I set the padding" is only half true.

## 14. 会话 chrome / Chrome surfaces

**意图 / Intent** — the window is a room, the tab strip is a bar, the paper is
the page: three surfaces, each with one job, and dividers that separate without
drawing a box.

**When** — the shell around the document. **Not** inside a card (its surface is
the paper, §1) and not for a hover wash (§4).

**Form** —

- base **Canvas**: `#e5e5e5` light, `#1e1e1e` dark. It is the room under a
  floating card, and it *is* the collection home's page (home has no paper).
- strip **Chrome**: `#d9d9d9` light, `#141414` dark. It exists for the flush
  (flat-mode) tab strip only; in card mode the strip sits on the paper.
- page **Paper**: `#fbfbfb` light, `#202020` dark.
- dividers: `theme.Divider` (black/white 9 %) inset **12** from both sides and
  multiplied by **0.78**, so it lands at about **7 %** — visible, but fainter
  than a border.
- a flush paper's hairline is `PaperBorder` (7 % / 9 %); a floating card's is
  `CardBorder` (5 % / 5 %). The weaker hairline belongs to the shadowed surface,
  because the shadow already draws the edge.
- **one chrome band**: every panel's first row is **44** (`theme.ChromeBand`) —
  the window's title band, the tab strip, the sidebar's identity row and the
  document header. With the strip outside the card the sidebar and the card
  start that band on the same line, so the two rows meet as **one seam across
  the window**; the eye reads a band, not two columns. 

**Where** — `native/theme/chrome.go`: `Canvas`, `Chrome`, `Paper`, `PaperBorder`,
`CardBorder`, `Divider`, `ChromeBand`; `sidebar/view.go:brandRowHeight`,
`tabs/view.go:barHeight`, `nativeui/legacy_canvas_geometry.go:editorHeaderH`
and `titleBand` all reference the band; `native/nativeui/workbench/framework/shell/app_layout.go:renderCanvas`
and `applyTheme`; `native/nativeui/workbench/features/sidebar/view.go:divider`,
`dividerInset`, `dividerFade`.

**Divergence** —

- **Two dark bases one step apart**: `theme.Canvas(true)` is `#1e1e1e`, but
  `applyTheme` sets the toolkit's `t.Background` to `#1f1f1f`. A widget that
  paints its theme background and a surface that paints `Canvas` differ by one
  step, invisible in isolation and impossible to attribute in a screenshot.
- **Three near-paper greys**: paper `#202020`, `theme.Surface` `#252525`, slot
  `#262626`. A recess, a raised chip and the page are within 6 steps of each
  other in dark; only context says which is which.
- **The strip's surface depends on the mode**: `Chrome` in flat mode, `Paper`
  inside the card in card mode. "The strip" is therefore not one token; the
  comment on `Chrome` says "the separate tab-strip surface", which is true only
  when the strip is flush.
- **The divider exists only in the sidebar.** Elsewhere separators use
  `MarkdownColors.Rule` (black 9 %) or `TableRule` (`#ededed` / `#363638`), and
  the backlinks panel uses a `t.Border` hairline. Three divider values, one of
  which is the catalogued one.
- The home's page *is* Canvas, so "the base is only under the paper" is not true:
  the home has no paper, and its cards float directly on the base.
- **The seam holds only while the strip is outside the card.** Tabs-inside adds
  the canvas inset and the strip row above the card, so the document header
  starts a band lower than the sidebar's identity row. That is a composition
  difference, not drift: the sidebar is deliberately not padded to follow the
  card, because a floating identity row above a card that owns its own chrome
  is the intended shape of that layout.

## 15. 药丸悬停 / Hover pill

**意图 / Intent** — when a control is a *group* (a badge with a name and a
chevron, a tab with a title and a close, a row with an icon and a label), hover
lights the whole group as one rounded shape, so the pointer says "this whole
thing is one target".

**When** — the brand row, a tab, a collection/type/tree row, a section eyebrow
with its controls. **Not** for a single icon button (it has its own square, §16),
not for a card (it lifts, §1), not for a row that is selected (§3).

**Form** —

- brand pill: height **26**, radius **7**, horizontal padding **6**, gap **6**;
  it wraps badge + name + chevron, and the name drops out below 214 DIP (246 with
  the assistant button) so the pill never truncates to an ellipsis.
- tab pill: height **32**, radius **14**, active = paper, hover = `SurfaceHover`;
  the close `×` appears on the active/hovered tab, inside the same pill.
- row pill: height **28**, radius **7**, padding `0, 8`, gap 8; the icon and the
  label share one fill.
- eyebrow pill: height **28**, radius **6**, appears only while the pointer is in
  it; its two 20 DIP controls keep their 5-radius squares inside it.

**Where** — `native/nativeui/workbench/features/sidebar/view.go:brandRow`
(`brandPillH`, `brandPillPadH`), `navRow`, `treeRow`, `eyebrow`;
`native/nativeui/workbench/features/tabs/view.go:tabView` (`tabHeight`,
`tabRadius`).

**Divergence** —

- **"Pill" is not one radius**: 6 (eyebrow), 7 (brand, row), 14 (tab). The tab's
  14 is the paper tab shape, but the same 14 is used for a hovered *inactive*
  tab, so a hover fill and a selected pill share a corner while the sidebar's
  hover pill does not.
- Heights 26 / 28 / 32, and the backlinks and palette rows are 30 with radius 6
  while quick open's is 42; the search result's row is a 56 DIP block with a
  10 DIP corner. The family is wider than the three surfaces named here.
- The eyebrow contains its own pills (the plus and fold buttons at radius 5), so
  a pill-inside-a-pill is the normal case there, not an exception.
- The brand pill's hover is `hoverFill` (0.6×) while the tab's is full
  `SurfaceHover` — the same "pill" has two strengths (§4).

## 16. 动作行 / Action row

**意图 / Intent** — a block's own actions are **one rank and one anchor**: the
row-action step the inspector already uses, at the block's own top-right, inset
8, over its face. A **plate**, not a material, separates the control from what
is under it: the page's paper where the backdrop is ours, the over-media plate
where the backdrop is a picture. There is no glass in this family;
`plugins/glass` has no call site.

**When** — while a picture, a table or a math block is hovered, holds the caret
or shows its source; **always** while a fenced block shows its language or its
mode, because that is a state as well as an action (§24g rule 4). Not on a block
too small to hold the row, and never as a solid toolbar.

**Form** —

- **rank**: side **24** (`actionbutton.DefaultSize`), corner **6**
  (`size / 4`), glyph **14** (`IconSize`) from the registered or catalog set at
  its own **2.0** stroke. 24 is also WCAG 2.2 SC 2.5.8's pointer target. At 14
  DIP a 1.5 stroke would be 0.875 DIP, so the old `icons.Fine` weight is gone
  from every control.
- **row**: gap **4**, inset **8** from the block's box; the first action listed
  is nearest the corner, drawn right to left.
- **paper plate**: `Paper` × **0.72**, 1 DIP `PaperBorder`, `(0,1,2)` shadow;
  hover **0.88**, press **0.96**. This is the old `FrostNone`, and it is now the
  default on the page, in a panel and over a table.
- **over-media plate**: fill black **62 %**, ink white **92 %**, 1 DIP white
  **12 %** hairline, no blur; hover ink white **100 %**, press fill **68 %**. The
  fixed pair measures **5.56:1** over a white photograph (fill 97 / ink 242),
  **11.8:1** over mid grey and **17.9:1** over black, in both appearances — the
  glyph clears 4.5:1 *by construction*, not by the pixels behind it.
- **text chip**: the same height, corner, plate and states, with a word instead
  of a glyph — 12 DIP / 500 in `TextMuted` (5.57:1 on paper). A selected chip
  keeps **text ink** (accent ink on paper is 3.93:1, under the words floor) and
  says the state with the accent fill 0.12 and border 0.30.
- **selected mark**: accent fill 0.12, border 0.30, ink accent; danger keeps its
  red ink and mixes its tint into the paper.

**Where** —

- `native/nativeui/workbench/framework/components/actionbutton`:
  `DefaultSize` 24, `IconSize` 14, `RadiusDivisor` 4, `FillOpacity`,
  `MediaFillOpacity` / `MediaInkOpacity` / `MediaBorderOpacity`, `Selected*`,
  `Danger*`, `Render`, `RenderChip`, `ChipWidth`;
  tests `TestTheRankIsTwentyFourAtSix`,
  `TestTheMarkIsTheRegisteredGlyphAtFourteen`,
  `TestTheMediaPlateKeepsTheGlyphAboveTheFloor`.
- `components/blockactions`: `DefaultPadding` 8, `Gap` 4, `Width`, `Render`;
  test `TestActionsSitInOneRightAlignedRow`, `TestATextChipSitsInTheSameRow`.
- call sites: `features/editor/virtual_view.go` — `imageActionsView` (media
  plate), `tableSourceActionsView` (paper), `fencedActionsView` (the language
  chip and Mermaid's mode + fullscreen), `mathActionsView` (the source mark).
- the viewer row is a *different* rank, §14's chrome: `components/controlrow`
  at 28 / r7 / 16 at 2.0 / gap 2 / readout 40 at 13, worn by the image page, the
  image preview and the diagram preview.
- editor tests: `TestEveryBlockActionIsOneRank`,
  `TestImageActionPlateClearsTheInkFloorOverAWhitePicture`,
  `TestCodeFenceLanguageIsANamedChip`, `TestMathHasItsSourceRow`,
  `TestDiagramPreviewIsAVisibleBlockAction`, `TestDiagramToggleSource`.

**Divergence** —

- **Two reveal rules, one family.** A language or a mode is a state, so the code
  and Mermaid chips are always visible; the table, image and math rows appear
  on hover or while the block holds the caret. The rank, plate and anchor are
  the same; the difference is §24g rule 4, not a second family.
- **The code chip overlaps the panel's first line.** A 24 DIP plate at inset 8
  starts at 8 and ends at 32, inside the panel's 12.25 DIP top padding and over
  the first line's tail. No reserved right inset was added to the code layout,
  so a long first line runs under the chip.
- **Math's face is the whole column.** The formula is centred inside the block
  box, so its mark stands at the column's right edge, roughly the page gutter
  from the formula. The block, not the formula, is the anchor; the row is still
  the one documented gesture.
- **The table's anchor hugs `min(column, table width)`.** For a table wider than
  the column the chip stays at the column's right edge while the drawn table
  continues (the button must stay visible); this is scroll-independent, but it
  means the chip can sit inside the last header cell. The audit's reserved
  header inset (P1-5) is **not** done.
- **The table's other chrome is still painted furniture.** The 12×24 kebab, the
  24 DIP edge plates and the six-dot grips keep `TableControlBackground/Ink`
  (P2-5); the edge plus is now `icons.PlusMark()` at 12 DIP.
- **The lightbox's readout ink** is `SidebarIconQuiet(true)` on the scrim, the
  same rung as the page's row, rather than the old white 70 %.

## 17. 动效语言 / Motion

**意图 / Intent** — motion is a short, one-direction answer to an input: the eye
should see **one** movement, and it should be over before the next frame of
thought. The durations are the visual contract, not arbitrary tuning.

**When** — a transition the app initiates. **Not** for direct manipulation (a
drag follows the pointer 1:1), not for scroll inertia, not for the caret's blink
(530 ms) or its fade (120 ms) — those are the editor's own feedback clock.

**Form** (measured today) —

| Motion | Duration | Easing | Owner |
| --- | --- | --- | --- |
| panel width (open/close/resize) | **180 ms** | cubic ease-out | `app_layout.go` |
| Vim picture enter | **180 ms** | `easeOutCubic` | `vimhost.go` |
| Vim block exit / one-stop slide | **170 ms** | `easeOutCubic` | `vimhost.go` |
| reveal (outline, first line, clicked image) | **170 ms** | ease-in-out | `virtual_view.go` |
| insertion bar slide | **150 ms** | `ui.EaseOut` | `grip.go:BarMotion` |
| grip ink / bar fade | **120 ms** | `ui.EaseOut`, `NonMotion` | `grip.go:InkMotion` |
| list reflow (rows close ranks) | **180 ms** | `motion.Tween` on `ui.EaseOut` (§23), retargets from where a row shows | `dnd/reflow.go` |
| home grid card move | **240 ms** | `1-(1-k)³` | `vaulthome/grid.go` |
| drawer handle (spring) | **220 ms** | spring, bounce 0.16 | `app_layout.go` |

- the cubic **ease-out** is the app's transition curve: settle quickly, then
  drift. It is spelled four ways (`ui.EaseOut`, `easeOutCubic`, `1-(1-k)³`,
  `easeOut`) and they agree numerically. Scroll **reveals** are the one family
  on ease-**in-out** (`revealRange`): a viewport starts and ends at rest, so it
  eases both ways, while a panel or a bar only has to arrive.
- hover fills are **not** animated: a row's wash appears on the frame the pointer
  enters, because any fade on a 28 DIP row reads as lag.
- the insertion bar is eager (§6) and the page fade is instant; both answer
  "where", and neither is allowed a dwell.

**Where** — `native/nativeui/workbench/framework/shell/app_layout.go` (panel);
`native/nativeui/workbench/features/editor/vimhost.go` (`vimImageEnterDuration`,
`vimBlockExitDuration`, `easeOutCubic`); `native/nativeui/workbench/features/editor/virtual_view.go`
(`revealDuration`); `native/nativeui/workbench/framework/components/grip/grip.go`
(`InkMotion`, `BarMotion`); `native/nativeui/workbench/framework/dnd/reflow.go`
(`reflowDuration`); `native/nativeui/workbench/features/vaulthome/grid.go`
(`gridMoveDuration`).

**Divergence** —

- **"Fades are 150 ms" is not true.** The only 150 ms is the insertion bar's
  *slide*; fades are 120 ms (bar, grip ink) and 0 ms (hover fills). Edge fades are
  static gradients, not animations.
- **"Enter/exit 180 ms" is 180 in, 170 out**, and the one-stop slide is the same
  170 as the exit (it is one motion).
- **The springs share a token; the durations still do not.** The house spring
  (response, damping, substep, settle) is `workbench/framework/motion` (§23)
  and drives the tab preview card, the strip's reveal and the rail's card.
  Every *duration* above is still a package constant: the home's 240 ms move
  and the list's 180 ms reflow are the same "rows close ranks" semantic at two
  speeds, and the drawer's spring is its own.
- The same curve has four implementations. They agree today; nothing makes them
  agree tomorrow.
- No reduce-motion policy is stated for the non-opacity motions (panel, slide,
  grid move). `NonMotion` covers the ink ramp only; a reader who asks for less
  motion still gets the 240 ms grid move.

## 18. 加载骨架 / Skeleton

**意图 / Intent** — while content is on its way, the surface holds the exact
shape the content will take, in the surface's own low-contrast tone, so nothing
moves when the real thing lands.

**When** — a preview card whose note is not parsed yet (`Preparing`, or a loading
placeholder with no body); a fitted preview picture whose pixels are still
decoding. **Not** for an error (words, in danger ink), not for a box with no room
(the drawn picture would skip too), not for the editor's own document, not for a
live agent stream whose shape is unknown.

**Form** —

- text: **3** rounded bars at the body's line pitch — height `max(0.72 × body, 4)`,
  gap `max(body × leading − bar, 2)`, radius `min(bar / 2, 4)`, widths
  **100 / 94 / 62 %**, fill `theme.Surface`. They sit in the content column, so
  the body replaces them in place and the chrome above does not move.
- picture: **one** bar at the fitted picture's box, taking the picture's shape
  from the header's intrinsic size when it is known, fill `theme.Surface`, radius
  the image's own (6 in a card, 0 elsewhere). The box is the media band's, so the
  block's height is unchanged when the bitmap lands.
- no spinner, no shimmer, no pulse. The bars are static; the only motion is the
  content arriving.

**Where** — `native/nativeui/workbench/framework/previewcard/view.go:textSkeleton`
and its call in `contentElement`; `native/nativeui/workbench/framework/previewcard/card.go:preparing`;
`native/nativeui/workbench/framework/markdown/view.go:drawImageSkeleton` and its
call site in the image block; `native/nativeui/workbench/features/linkpreview/view.go:markdownPreviewModel`
(`Preparing: model.Document == nil`).

**Divergence** —

- **The picture skeleton can still change shape inside its box.** With no header
  size it fills the whole media box; when the bitmap arrives it is fitted and may
  be smaller. The *page* does not move (the band is reserved), but the bar the
  reader was looking at can shrink — the text skeleton has no such step.
- **The skeleton's contrast direction flips**: on light it is `Surface` `#f3f3f6`
  (darker than paper `#fbfbfb`), on dark `#252525` (lighter than paper `#202020`).
  Both read as a raised/recessed shape correctly, but "low contrast" means
  opposite things in the two modes and the token does not say so.
- **The assistant panel is the only spinner left** (`agent/view.go`,
  `ui.Spinner`). Its content is a live stream with no known shape, so the rule
  does not cover it — but it is the one place the app answers "loading" with
  motion instead of shape.
- **No skeleton for lists that load**: the backlinks sheet shows a hint line and
  the search pane shows only its "正在搜索…" section label while the first rows
  arrive. Both have a known row shape and could wear this rule; neither does.

## 19. 标点与引用记号 / Punctuation and reference marks

**意图 / Intent** — syntax the reader did not write for reading — `![`, `](`,
`[[`, `]]`, backticks, emphasis markers — is furniture: it must recede so the
content it wraps leads.

**When** — when the source line is actually shown: a picture block entered for
its Markdown (the source action, or Vim standing on row 0), a link whose caret
is inside it, a wiki link revealed, a code/math delimiter revealed. **Not** when
the construct is rendered (then there is no furniture at all), and **not** in a
preview card, which draws the rendered note.

**Form** —

- markers use `MarkdownColors.Marker`: **`#858583`** light, **`#6f6f6c`** dark;
  same font as the line, bold only where the construct is bold. That is
  **3.6:1** on paper and **3.3:1** on a slot in light, and **3.2:1** on paper /
  **3.0:1** on a slot in dark — above the 3:1 non-text floor, because the mark
  has to be locatable, and deliberately under the 4.5:1 text floor, because it
  is not there to be read.
- picture source: `![` and `](` and the closing `)` are markers; the alt text is
  body ink (muted); the **destination/URL is link ink** (accent-derived
  `theme.From(accent).Link`, tuned to ≥ 4.5:1). Wiki embeds use `![[` / `]]` as
  markers and the target/alias in link ink.
- link source: `[`, `]`, `(` … `)` are markers when revealed; the label is link
  ink. At rest an internal link has **no underline**; an external target gets a
  **1 DIP hairline at 38% of the link ink, 1.5 DIP below the baseline at 15 DIP
  type** (0.1 em, so it scales), so leaving the app is visible without shouting.
  Hover — and the caret inside a link — lifts the ink to `LinkHover` and takes
  the underline to full ink over **150 ms**.
- an external target also ends with **Lucide `external-link`**, not a font
  glyph: **0.75 em tall** (~11.25 DIP at 15), **0.18 em** after the label, its
  box centred on the x-height's centre so the arrow's tip reaches about cap
  height, drawn in the link ink at **85% alpha**, and lifted with the label on
  hover. The mark's box is an inline object, so the following text keeps its
  gap; when the link ends its block, only the gap takes width and the mark
  hangs past the last word into the margin, so it never widens the line to make
  room for itself. Lucide's 2.0 stroke survives the scale at about 1.1 DIP; the line-set
  arrows tried before it (Solar `square-top-down`, `arrow-right-up`) either
  thinned to a smudge or read as a bare tick beside 15 DIP text.
- wiki source: `[[`, `]]` and the `|` are markers; the label is link ink. When
  not revealed the brackets are not drawn at all — a wiki link reads as its label.
- inline code/math delimiters use the same marker ink (`codeMarker`), so the
  furniture of every construct is one colour.

**Where** — `native/theme/markdown.go:MarkdownColors` (`Marker`);
`native/nativeui/workbench/framework/markdown/typography.go:MarkdownMarkerColor`,
`InlineLinkColorFor`; `native/nativeui/workbench/features/editor/display_projection.go`:
`wiki`, `link`, `imageSourceLine`, `wikiImageSource`, `image`, `codeMarker`;
`native/nativeui/workbench/features/editor/production_layout_host.go` (fence
markers, code panels).

**Divergence** —

- **The furniture rank is a floor, not a free choice.** The marker is the one ink
  measured against 3:1 rather than 4.5:1; `#b5b5b3` was 2:1 and unreadable at any
  zoom. The ranks now read: marker 3.2–3.6:1 (furniture), eyebrow 4.6:1, muted
  text 4.6:1, quiet glyphs 5.0:1, primary 7.2:1 (§10) — five inks, each with a
  stated floor (`theme/ink_floor_test.go`).
- **The external mark is neither furniture nor content**: it is Lucide's own
  vector, parsed once and shown as a mask in the link ink at 85%, not a glyph
  from the text face. The glyph it replaced (`↗`) inherited the type's weight
  and hinting and read as an afterthought; the set's box-and-arrow carries the
  same "leaves here" idea without borrowing the text's voice. It is the path,
  not a trace of it: an early trace put the arrow's shaft on the box's top edge
  and read as a tick beside the label.
- **The rule is editor-only.** `previewcard` and the markdown renderer draw the
  rendered note, so a preview never shows a marker; the same note in the editor
  and in a hover preview differs by all of this furniture.
- Wiki brackets are drawn only while revealed, so "the brackets are dimmed" is a
  statement about the editing state; in the reading state they do not exist.
- A picture's markers exist only while its block is entered; the default state of
  a picture block is the picture and its slot, with no syntax at all.

---

## 20. 浮层锚点 / Overlay anchor

**意图 / Intent** — an overlay that belongs to a place in the document (a hover
preview, a pill, an action row, a grip, a resize handle) is a mark on that place:
when the page scrolls, the mark moves with the text. A mark left at its old
screen coordinates is not "fixed" — it is a bug the reader will report.

**When** — every overlay whose placement derives from document content. **Not**
for surfaces that belong to the window rather than the page — a modal, the
command palette, the image preview's backdrop, the image-document toolbar — which
are placed from the window or the pane on each frame anyway and legitimately
do not move with the text.

**Form** —

- An overlay stores a **document anchor**, never a screen rect:
  `overlay.Anchor{Note, From, To}` — the document the offsets belong to and a
  source range; `From == To` is a caret, for a host that only has a pointer.
- The rect is resolved from the document's layout **on every frame**, through
  `overlay.Resolver` (document offsets → the window rect they cover now). The
  overlay keeps no `ui.Rect` between frames.
- The resolver reports **false** when the range has no visible row: scrolled out
  of the viewport, or in a document that is no longer shown. The overlay then
  **dismisses**; there is no fallback to the last rect. (The hover preview
  follows its link while the link is on screen and closes when it is not —
  Obsidian's dismiss-on-scroll is the same rule applied one step earlier.)
- The **re-hover** after a scroll opens a new anchor at the place the pointer
  found, so the popover is placed against the link's rect at that moment, not
  the rect the link had when the popover first opened.

**Where** — `native/nativeui/workbench/framework/overlay/anchor.go`:
`Anchor`, `Resolver`, `Anchor.Rect`;
`native/nativeui/workbench/features/editor/anchor_host.go:RangeRect` (document
range → window rect through the current layout, false when off screen);
`native/nativeui/app.go:resolvePreviewAnchor` (the note owns the offsets);
`native/nativeui/workbench/features/linkpreview/overlay.go:RenderActive`
(dismisses on a false resolution);
`native/nativeui/workbench/features/editor/virtual_view.go:imageActionsView`,
`tableSourceActionsView` (document box + this frame's scroll, every frame).

Tests: `native/nativeui/linkpreview_anchor_integration_test.go` (the rect at
scroll 0, following a 200 DIP scroll, dismissing when the link leaves, the
re-hover after a scroll, a different link after a scroll),
`native/nativeui/workbench/framework/overlay/anchor_test.go`.

**Divergence** —

- **The explorer's file-tree image preview still takes a rect.**
  `native/nativeui/workbench/features/explorer/filetree/image_preview.go:
  RenderImagePreview` takes `ImagePreview.Anchor ui.Rect`, so a caller can hand
  it a stale one by construction. Nothing calls it today; the type is the work
  left, not a live bug.
- **The popover was the only live case.** The image and table action rows, the
  grip, the mermaid and resize controls, and the preview card's expand button
  already derive their box from the current layout on each frame (a document
  box plus `e.scroll.Y`, or a handle's bounds), so they followed the page
  before this rule was written down. The rule names what they were doing and
  forbids the one that did not.
- The hover popover's *height* is the placement rule's, not the card's: it is
  `min(460, roomOnTheChosenSide)`, so a link near the pane's edge gets a shorter
  card (§1). Following a scroll can therefore change the height as well as the
  position.

---

## 21. 按下后的焦点 / Focus after a press

**意图 / Intent** — a control that takes the keyboard because it was *pressed*
gives the editor focus without moving the page; only a caret move may reveal.

**When** — every app-driven focus that starts at a press: a block's controls,
a table's add-row/column plate and row/column handles, the gutter grip, a
block-select click. **Not** the focus that follows a caret move (find/replace,
the navigation rail), which may scroll the caret into view on purpose.

**Rule** — since mygo **v0.10.0** `Element.Focus()` scrolls the focused element
into view (**#1629**); **#1635** guards only a synchronous request, and **#1660**
added `ui.FocusOptions{PreventScroll: true}` as the escape hatch. So a press
calls `el.Focus(ui.FocusOptions{PreventScroll: true})`; in the editor that is
`Editor.focusWithoutScroll()`, which records the request and lets `View` apply
it on the next build. `Editor.Focus()` stays for the paths that reveal on
purpose.

**Where** — `production_editor.go:focusWithoutScroll`, `virtual_view.go:View`;
callers in `virtual_view.go` (`imageActionsView`, `tableSourceActionsView`),
`table_host.go:editorTableUIHost.Focus` (the table's own controls),
`block_drag.go` (the gutter grip's press and `selectBlock`).

---

## 22. 标签页预览 / Tab preview

**意图 / Intent** — hovering a tab shows **the note's own page**, uniformly
scaled down inside a dark mount: the same line breaks, the same headings, the
same pictures, at the same place the tab is scrolled to. It is a miniature of
the page, not a card that re-lays the text out.

**When** — the pointer rests on a tab pill and the Appearance setting
**标签页预览卡 / Tab Preview Card** is on (the default). Off, the pill's tooltip
is the only hover affordance: the two channels never show together, and
nothing shows at all while a card is disabled.

**Form** —

- card **285 × 230 DIP** (eye-tuned against Craft; the miniature's scale
  follows the box, so both numbers move together).
- the mount is `#0B0B0C` **in both appearances**: a mat is deliberately dark,
  the documented divergence from the paper cards (§1). The page inside keeps
  its own paper (`theme.Paper`), so the frame reads as a mount around a sheet.
- mat inset **8 DIP** on every side, outer radius **12**, page radius **4**,
  **1 DIP** hairline on the outer edge: white 10 % dark, black 12 % light; the
  existing `(0, 6, 22)` shadow at 16 % and `Clip()` stay.
- the inner rect is the note's page at its natural size, scaled by
  `k = innerW / 720` (700 DIP reading column + a 10 DIP paper margin each
  side), and never below **k = 0.35**: below it the mount crops the page
  symmetrically rather than shrinking the type. At 285 DIP the inner rect is
  267 × 212, `k ≈ 0.3708`, and the card shows about **572 DIP of the page**
  vertically. The floor only binds below a ~286 DIP window.
- **no eyebrow and no title row**: the inner rect starts on the note's own
  first line (its H1, front matter stripped). A folder path or a chrome band
  above it would make the card an excerpt, not a page.
- the crop starts at the tab pane's own scroll offset (`scroll × k`), so the
  card shows what switching to that tab would show, unsaved edits included;
  background tabs keep their own scroll.
- the card is inert: it swallows the pointer and the wheel without acting on
  them, and the miniature ignores input. A caret or a selection is not drawn —
  the same omission a browser's tab preview makes.
- the slide between pills is the house **spring** (§23): 20 ms into a 200 DIP
  trip the card has covered 20.1 % (a symmetric ease was at 0.9 %), it lands
  exactly at 250 ms with 0.03 DIP of overshoot, and a retarget only moves the
  target, so crossing pills carries the card's speed instead of restarting.
  Dwell (450 ms), leave grace (220 ms), the 120 ms entrance scale/fade and the
  110 ms exit fade are unchanged.

**Where** — `native/nativeui/tabs_preview.go` (dwell, slide, live-pane read,
setting); `native/nativeui/tabs_preview_page.go` (mat, miniature, page cache);
`native/nativeui/tabs_ui.go` and `workbench/features/tabs/view.go:HideTooltip`;
settings: `config/settings.go:Preferences.TabPreviewCard`,
`workbench/features/settings/view.go`, `native_adapter.go`.

**Divergence** —

- The mount is the one floating surface that is **not** paper (§1): it is
  near-black in the light appearance too. That is the point, and it is the
  only card in this document allowed to break the paper rule.
- The page's own 20 DIP top inset and the pane's header are not drawn: the
  miniature starts on the first line by design, so `scroll` maps 1:1 onto the
  card while the page would show the header above that point.
- A tab whose pane was never built falls back to the file on disk at scroll 0;
  once the tab has been shown, its live buffer and place are what the card
  draws. Two tabs on the same path cannot exist in the workspace, so a
  per-tab place is always a per-tab pane.

---

## 23. 动效原语 / The motion primitive

**意图 / Intent** — everything that moves uses one primitive and one set of
tokens, and the primitive is chosen by what the thing is doing, not by taste:
something the pointer steers is a **spring**; something that arrives or leaves
once is a **tween**; something already under the pointer is **instant**.

**When** — a value on screen moves between two states. **Not** for a hover fill
(§4) or the caret (the editor's own feedback clock, §17), and **not** for a
scroll container: its glide belongs to the toolkit's `ScrollState.ScrollTo`
(below), except where the app owns the offset and writes it each frame.

**Rule** —

| 用法 / Use | 原语 / Primitive | 判据 / Why |
| --- | --- | --- |
| 弹簧 **Spring** | starts on the frame the target changes, carries its velocity through a retarget, and is interruptible because a retarget only moves the target | the thing follows the pointer, or a place the pointer is steering |
| 缓动 **Tween** | duration + curve, sampled from the clock; a new value restarts it | the thing appears or disappears once and has no interaction to track |
| 瞬时 **Instant** | the new value on the frame | the thing is already under the pointer; any travel there reads as lag |

- **Spring** — the tab preview card (`tabs_preview.go:slideTabPreview`, §22),
  the outline rail's preview card (`navigationrail/view.go:Draw`), the tab
  strip's reveal of an activated tab (`tabs/motion.go:reveal`).
- **Tween** — the card's entrance scale and fade
  (`tabs_preview.go:tabPreviewScale`, 120 ms), a tab growing in or shrinking
  out (`tabs/motion.go:settle`, 160 ms, `ui.EaseOut`), a closing tab's ghost
  (the same tween backwards), and a list's reflow as its rows close ranks
  (`dnd/reflow.go`, 180 ms, `ui.EaseOut`; a second place re-aims it from where
  the row shows).
- **Instant** — a pill's place while the strip moves under a resting pointer
  (`tabs/view.go:layoutPills`); the gap a drag opens. A list's *post-drop*
  settle is the 180 ms reflow tween (§17), not this row.

**Form** — the house spring is `x'' = −ω²(x − target) − 2ζωx'`, integrated
semi-implicitly (velocity first, then position) on the time that really passed,
in steps of at most 4 ms. Tokens live in
`native/nativeui/workbench/framework/motion/motion.go`:

| Token | Value | What it decides |
| --- | --- | --- |
| `Response` | **180 ms** | the period; shorter is stickier (follows sooner) |
| `Damping` | **0.90** | just under critical: it arrives without a bounce |
| `Substep` | **4 ms** | the largest integration step; a 100 ms hitch becomes 25 |
| `SettleDistance` / `SettleVelocity` | **0.05 DIP** / **2 DIP/s** | where it snaps exactly onto the target |

A 200 DIP trip, sampled at 60 Hz:

| 20 ms | 35 ms | 50 ms | 80 ms | 150 ms |
| --- | --- | --- | --- | --- |
| **20.1 %** | **41.0 %** | **59.2 %** | **82.8 %** | **98.5 %** |

It is settled to 0.25 DIP at **217 ms**, lands exactly on the frame at
**250 ms**, and overshoots by **0.03 DIP** — below a pixel. The same run at
120 Hz differs by at most **0.1 DIP** (the test allows 1.5), and every frame
rate lands on the same frame. A **100 ms** hitched frame is cut into 4 ms
steps, stays within **0.04 DIP** of the smooth trajectory, and does not
overshoot.

**Why a symmetric ease is wrong for tracking.** The card's old 150 ms
ease-in-out covered **0.9 %** at 20 ms and half the distance only at 75 ms: it
starts at zero velocity, which is exactly the shape the eye reads as lag. The
spring is at **20.1 %** by 20 ms. A symmetric ease is also wrong in principle:
it has no velocity to carry, so an interrupted move restarts a leg and the
speed jumps at the retarget; the spring's retarget writes only the target.

**Measured migrations** —

| Site | Before | After |
| --- | --- | --- |
| tab preview card | 150 ms symmetric ease: 0.9 % at 20 ms, half at 75 ms | spring: 20.1 % at 20 ms, exact at 250 ms, 0.03 DIP overshoot |
| tab strip reveal | 200 ms `ui.EaseOut` tween; a second activation started a new leg from its current offset | spring: 0.25 DIP at **240 ms**, exact at **272 ms** (was 192 / 208 ms), and a second activation keeps its velocity |
| outline rail card | `Step` at 22 % of the remainder per 16 ms frame: a 42 DIP crossing took **336 ms** to 0.25 DIP and snapped at **544 ms**; at 120 Hz it moved twice as fast | spring: **176 ms** to 0.25 DIP, exact at **224 ms**, the same at any frame rate; it opens on the heading instead of sliding from the strip's middle |
| drag reflow | 180 ms on `dnd`'s own copy of the cubic ease-out, a private move struct and curve | `motion.Tween` on `ui.EaseOut`: 87.5 % at 90 ms, exact at 180 ms; a second place restarts from where the row shows, as before |

**Where** — `native/nativeui/workbench/framework/motion/motion.go` (tokens,
`Spring`, `Vec2Spring`, `RectSpring`) and `tween.go` (`Tween`);
`native/nativeui/tabs_preview.go:slideTabPreview`;
`workbench/features/tabs/motion.go:reveal` and `settle`;
`workbench/framework/dnd/reflow.go:Slide` (the reflow tween);
`workbench/features/editor/navigationrail/view.go:Draw`. Tests:
`framework/motion/spring_test.go` (the table above, retarget, 60/120 Hz,
hitch, extreme dt), `framework/dnd/reflow_test.go` (the 180 ms arrival and its
retarget), `tabs/motion_test.go:TestAnActivationMidRevealKeepsTheRevealVelocity`,
`navigationrail/card_motion_test.go`, and the card's `TestTabPreviewSpring*`
suite.

**Scroll is the toolkit's, not this primitive.** The editor's return to the
first line (an upward Vim move reaching the top) ends at
`virtual_view.go:revealBounds` → `ScrollState.ScrollTo(ui.Animation{Duration:
170 ms, Ease: ui.EaseInOut})`. That is mygo's own glide: it samples the clock,
turns smoothly toward a new target, and yields to the wheel. Its smoothness is
the toolkit's, and a second spring under it would fight the glide — **do not
add one**. The strip's reveal is the exception only because the app computes
its offset (`revealTarget`) and writes `scroll.X` itself every frame.

**Tuning** — change the tokens in `motion.go`, never a local copy. Lower
`Response` to make it stickier (follows sooner, arrives sooner); raise it for a
floatier card. Lower `Damping` below 1 for a visible bounce (0.90 overshoots
0.03 DIP on 200); 1.0 removes it. Raise `Substep` only with a reason: past 4 ms
a hitched frame starts to overshoot. `SettleDistance` / `SettleVelocity` are
the snap: coarser and the landing is visible, finer and a resting value can
sit an epsilon off its target. `spring_test.go` fails if a token change moves
the sampling table, so the change is deliberate.

**Divergence** —

- `navigationrail`'s tick scales still approach their hover size by `Step`
  (22 % per frame) — a discrete highlight, not position tracking, left alone.
  It is frame-rate dependent, the same gap the card just left.
- The tab press (`tabs_preview.go:pressDepth`, `pressRelease`) is a scripted
  90 / 200 ms squeeze with an overshoot of its own, neither a spring nor a
  `Tween`: a held press must stay put, which neither primitive models.
- The drawer handle's spring (§17) is still `app_layout.go`'s own. Its bounce
  (0.16) is a drawer's weight, not a pointer follower, and this primitive did
  not adopt it.

---


## 24a. 滚动条 / The scrollbar

**只在滚动时出现，不因为获得焦点、不因为悬停、不因为"反正有溢出"而出现。**

滚动条是一条**反馈**，不是一处**状态**：它回答"内容在动，你还在原位"，回答完就该消失。
一个有溢出但静止的列表没有任何东西要说，画一条一直在那儿的轨道只会让人以为那是内容的一部分。

- 出现：滚轮/触控板使内容位移，或程序滚动（`ScrollTo`、跳转动画）；
- 消失：位移停止后经过 `scrollbar.Indicator` 的窗口（约 700 ms，见 `muse/ui/scrollbar`）；
- **不因焦点出现**：点进行列表不画条；键移动选择若引起滚动，则按"位移"处理，会出现；
- **不改变布局**：条的通道是预留的，出现时不挤压内容——否则每次滚动都会让文字重排一次。
- 唯一实现：`workbench/framework/components/scroll.QuietScroll(...)`，不要再手写 `Scrollbars(true)`。

## 24b. 就地编辑 / Edit in place

**改名发生在它已经在的地方，用它自己的字形和样式。** 行内文字直接变为可编辑，保留字号、字重、颜色、对齐和左侧图标；编辑状态只用**焦点环**表达，不换成另一个控件。

不允许：独立输入框、弹窗字段、浮在行上的编辑层。它们把"我在改这一行的名字"变成"我在操作一个别的东西"，视觉上是一次断裂。

- 行高、行背景、上下相邻行都不因编辑而变；
- 图标与尾部标记（数字、chevron）留在原位，只有文字区域获得焦点环；
- Enter 提交、Escape 取消、点走提交、空值回退到原名。

## 24c. 按钮 / A button

**优先图标；文字是辅助，或者只作为 tooltip。** 一个动作如果已有公认的图标，就不要再给它配一个文字标签——文字标签会把工具条变成一个句子。

| 场景 | 表达 |
| --- | --- |
| 有公认图标（加号、关闭、更多、搜索） | 只画图标，文字进 tooltip |
| 图标含义含糊（分享、导入、发布） | 图标 + 文字，文字与图标同色同号 |
| 纯粹的场景动词（`Open in sidebar`） | 只画文字，不加图标 |

判断标准不是"能不能加图标"，而是"读者是否需要被提醒这个图标是什么意思"。

## 24d. 一个事实，一个推断点 / One fact, one inference

**同一个事实只允许有一处推断，写成一个值传下去。** 如果两个地方各自从原始状态推算同一个结论，它们迟早不一致——而且不一致的形状通常是"看起来能用"。

今天两次事故是同一个形状：

- **frontmatter 泄漏**：`HideFrontmatter` 由"是否打开图片文档"这个全局标志推断，图片在屏时把 `false` 写进了下面那篇笔记的编辑器；
- **无卡片的编辑器**：外壳用 `homeVisible` 决定"这是画布还是卡片"，内容用 `homeVisible && root != ""` 决定"画概览还是画编辑器"，两者在无 vault 时分叉，于是出现了**半透明、没有卡片、却能编辑**的页面。

判据很简单：**如果"这是卡片吗"需要两处代码来回答，那就是错的设计**。应当有一处算出 `CanvasKind`、`HideFrontmatter`、`IsTab` 之类的值，其余所有地方只读这个值。

配套要求（验收时必查）：**一致性测试**。例如"外壳算出的 kind 与内容算出的 kind 在九种状态下相等"，或"同一篇笔记在打开过图片 tab 前后渲染字节相同"。没有这条测试，这类 bug 只会以另一种形态回来。

## 24e. 相邻的卡之间，缝是一个量 / One seam, not two

**两块卡并排时，它们之间的距离是一个被定义的值，由两侧各给一半**，不是"A 的右内边距 + B 的左内边距"。

这条与 §24d 同源：如果"它们之间多宽"需要两处代码来回答，就会得到两个数相加的结果，而且改一处会悄悄改掉它。左栏与页面之间的缝已经是这样修的（`PaneSeam = 8`，两侧各给 4）；右侧的属性栏当初没有并入这个规则，于是它与页面的距离是"页面的外缘留白 + 属性卡自己的边距"，比左栏那条宽出一截——同一屏里出现两种"到卡片的距离"。

## 24f. 交付一个大规模视觉改动 / Delivering a large visual change

规模大的视觉改动（新表面、整块重构、跨多个组件）在交付时必须附一节 **「我还不满意的地方」**，逐条写出：哪一处是妥协、缺哪个 token、参考比我们好在哪、需要什么才能修好。小改动（一个数值、一处间距、一个图标）不需要。

理由不是礼貌，是**信息**：执行者处在最靠近细节的位置，比审阅者更早发现"这里将就了"。把这份清单交给审阅者，等于把最贵的判断提前；藏起来，审阅者只能从渲染里重新发现一遍，而且通常会漏。

配套：这些条目应当被**记录并排期**，而不是留在消息里。当前未解决的条目记在 `docs/inspector-visual.md` §8。

## 24g. 悬停显形 / Reveal on hover

**一个控件可以在容器被指向或获得焦点时出现，但它的位置必须一直留着。**

这是全站已经存在的惯例，不是某处的临时选择：

| 表面 | 隐藏时出现的控件 |
| --- | --- |
| 侧栏分区标题（eyebrow） | 折叠 chevron、新建笔记 / 新建文件夹 |
| 侧栏文件夹行 | 该文件夹的条目数 |
| 属性面板的属性行 | `Pin`、`Hide`、移动、删除 |
| 标签栏 | 关闭 ×（选中/悬停时更亮） |
| 行内图标位 | 图片行的缩略图（就绪前是图标） |

唯一实现：`workbench/framework/components/reveal`（`reveal.Shown(pointerInside, focusInside)` + `reveal.Control`）。

## 纪律

1. **占位不变**：隐藏时是 `Opacity(0) + IgnoreInput(true)`，不是从布局里拿掉。控件出现时文字**一像素都不许移动**。
2. **焦点等同悬停**：键盘把焦点放进这一行时，控件必须出现并且**可以 Tab 到**。只认指针等于把键盘用户锁在门外。
3. **只藏"强化"动作**：藏起来的必须是"这一行还能做更多"的动作。**主要动作不许藏**——新建按钮藏在悬停里、悬停没发生时用户找不到入口，那是把功能变成了猜谜。
4. **藏动作，不藏状态**：显形只用于"还能做什么"，状态必须**始终可见**。例如一个属性被固定（pinned），它在静止时就该有一个安静的标记；把"已固定"藏进悬停里，等于让人在不知情的情况下改变了数据的含义。同理：已删除、已归档、已折叠、有未保存改动——这些都不是动作。
5. **一次只亮一行**：悬停时**只有指针所在那一行**显形，不要整列都半亮（半亮读起来像禁用）。
6. **不做自否决**：这是已有 token，不是新发明。如果一次设计里"只在悬停时出现"会让某处显得空，正确的问法是"**这个动作该不该藏**"，而不是"隐藏是不是错的"。属性面板那轮就因此把一个已有惯例当成了缺陷，改成 0.45 常亮，反而更吵。
7. **新表面要接进来**：任何新增的行、分区、卡片，只要带"附加强化动作"，默认就该用 `reveal.Control`，并在测试里断言"静止时不可见、悬停时可见、占位不变"。

## 24h. 优化日志 / The optimisation log

**视觉优化不是一个分析换一次修改，而是一条不断追加的记录。**

每次对一个表面做视觉对齐，都往 `docs/visual-consistency-log.md` 追加一条：日期、表面、这一轮发现了什么、改了什么、**留下了什么**、下一轮要做什么。旧的条目**不改写**，只追加。

理由：同一个表面会被反复审视（一次抓结构、一次抓配色、一次抓交互），把过程写成"当前最佳答案"会丢掉**为什么当时那么决定**。而下一轮的人——往往是几周后的自己——需要的正是那个理由。

配套：单个表面如果值得展开（有方法、有对照表），另写一份案例文档；日志里只放**一行摘要 + 链接**。

## 24i. 弹层不得遮挡锚点 / A popover never covers what opened it

**弹出物的出现不能盖住触发它的东西。** 文本补全不能盖住正在输入的那几个字，链接预览卡不能盖住被悬停的链接，锚定到按钮的菜单不能盖住那个按钮。

理由：锚点是**读者的上下文**。盖住它，读者就失去"我正在哪儿、我在操作什么"的参照；补全尤其致命——你正在看自己打的 `[[`，面板却把它挡住了。

规则：

1. **矩形不相交**：锚点的矩形与弹层的矩形**不得相交**（测试断言，而不是目测）。
2. **留一个 gap**：弹层与锚点之间留 4–8 DIP，具体值由家族定义（picker 用 4）。
3. **优先下方，放不下就上方**。§24l 之后，"放不下"不再直接等于覆盖：贴着文字出现的浮层**先把高度压到该侧空间**，且**压后的高度吸附到整行边界**（`fixed + n·rowH`，余量留给页面），列表自己滚动；只有连最小面板（内距 + 一行）都放不下时才是例外，而且此时锚点所在的**整行**都必须可见，不是"一半"。
4. **锚点随内容移动时，弹层跟随**（滚动、换行、光标移动），不是"打开时算一次"。
5. **不要用"居中于锚点"来定位**：那必然遮挡。水平方向可以居中于锚点，垂直方向必须是"外侧"。

这条是补全面板和 link preview card 共同踩过的：两者都把弹层画在锚点正上方/正中。记录在这里，下次做任何"贴着某个东西出现"的表面，先读这一条。

## 24j. 悬浮层的边界是窗口，不是页面 / A floating surface lives over the window

**浮起来的表面可以越出 page 卡片，落在画布、侧栏或右栏之上。**

页面卡是"文档"的容器，不是"界面"的容器。补全、预览卡、菜单、轨道面板都是**窗口级的层**：它们盖在页面之上，也可以盖在侧栏之上——只要 z 顺序正确（`zlayers` 的 overlays 一档），读者的注意力不会因为"它跨过了一条缝"而中断。

反面做法（曾经出现过）：把弹层夹在页面矩形内，于是靠近页面右沿时它被迫缩窄或翻转，而右边明明有整块侧栏可以放。

规则：

1. **夹紧的边界是窗口**（`WindowEdgeInset` / `CanvasInset`），不是页面卡；
2. **可以横跨**页面与侧栏的缝，此时它自身的阴影和发丝边要保证边界清楚；
3. **z 顺序**在 overlays 一档，必须高于页面 chrome 与侧栏；
4. **不与锚点相交**（§24i）优先于本条：先确保锚点可见，再决定越界到哪一侧。

## 24k. 滚轮属于最上层 / The wheel belongs to the top

**指针在哪个表面之上，滚轮就归哪个表面。** 浮层滚动后不得把剩余的位移传给它下面的页面。

这是一条**结构性**规则，不是每个表面的礼貌：一旦传导，读者在浮层里滚到底，页面会在背后偷偷移动，回来时已经找不到原位。

- 浮层（预览卡、picker、菜单、属性栏、搜索面板）**吞掉**滚轮，即使自己没有溢出——差值为零也不传给下面；
- 浮层没有溢出时，滚轮应**什么也不做**（而不是穿透）；
- **唯一例外：轨道的展开 pane**——它贴在页面右沿、是页面的附属察看器，滚动它时页面随之滚动是期望行为，因为它展示的就是页面内容。这个例外必须写在代码注释里，避免被当成遗漏。

## 24l. 锚点对齐与"不盖住输入行" / Anchor alignment

补全、菜单这类贴着文字出现的浮层：

1. **左沿对齐 token 的起点**（而不是水平居中）。这是业界惯例（编辑器补全、系统菜单），因为读者从左往右读，浮层的左沿与触发它的文字左沿对齐时，视线不需要重新定位；
2. 空间不足时才水平夹紧到窗口；
3. **永远不要盖住正在输入的那一行**——宁可把列表改矮（自己的滚动），也不要把锚点让出去。§24i 的"两半可见"是最后手段，不是第一选择。改矮的高度按**整行**取（`fixed + n·rowH`，余量属于页面），滚动列表的末行不得被面板自己的边切半。

## 24m. 光标：动则实，静才眨 / The caret is solid while it moves

**意图 / Intent** — 一个正在移动的光标是**实心**的；闪烁是**静止**的状态。正在打字、按键、拖选、滚动，或正被平滑光标 / Vim 滑行 / 输入法带着走时，看到一条稳定的线；它停下之后，闪烁才开始。

**When** — 光标被键入、按键、拖选、滚动、Vim 块滑行、平滑光标插值或输入法 composition 携带。**不用于**结构性表格边界光标和行选择光标：它们另画自己的实心线，不闪。

**Form** — 从静止的那一刻起 **530 ms**（`feedback.CaretBlinkPeriod`）内 alpha 恒为 **1**，不跑相位；到点后进入原有闪烁（亮 530 / 暗 530），`CursorFade` 仍在两个眨边上做 **120 ms** 的 `CaretFadeOpacity`。只有一个静止时钟 `caretStillSince`；下列任一输入把它拨到 now：**offset 变、绘制矩形变（文档坐标）、视口 scroll 变、有 caret travel（平滑光标 / Vim slide / composition）、编辑 commit / 表格事务、非重复的 selection 变更、pointer press**。点击落在光标原 offset（同一位置再选一次）也算一次新落点，实心一个周期；offset 变而矩形不变、或矩形变而 offset 不变，都算动。失焦不画，回焦为实心一个周期。

**Where** — `native/nativeui/workbench/features/editor/caret_still.go`：`restartCaretStill` / `caretRest` / `observeCaret` / `forgetCaretFrame`；`feedback.CaretOpacity` / `feedback.CaretNextRedraw`；`paint.go:paintCaret`；复位在 `history_host.go:commit`、`table_host.go:Apply`、`editor_api.go:updateSessionSelection`、`input_production.go:press`。测试：`caret_still_test.go`、`feedback/caret_fade_test.go`。

**Divergence** — 表格边界光标与行选择光标不经过这条时钟；`virtual_view.go` 还有一处 `c.After` 用同一时钟排帧，与 painter 的 `p.After` 重复（最多多一帧）。

## 24n. 回家的拖拽不设欢迎 / A drag going home is a no-op

**意图 / Intent** — 一件东西被拖回它出发的表面，对那个表面是**无操作**：不出现任何"可以放在这里"的到达指示（底色提亮、落点带、插入条）。指示是给**外来**的搬运物的；自己家族的搬运有自己的语言（tab 回栏是缝指示，不是欢迎带），第一帧就亮了又取消的指示比没有更糟——它读作一次拒绝，而不是一次等待。

**When** — 拖拽源与落点同源：tab 拖回自己的 tab 栏、文件夹行拖回自己的树、块拖回自己的文档。**不用于**拖到**别的**窗口的同族表面——那是搬家，不是回家，要照常欢迎。

**Form** — 判断依据是搬运值的**来源**（`Carried.From`），不是本地的拖拽状态：拖起的第一帧，本地状态常常还没跟上（会话尚未 Track），用它守卫就会亮一帧再取消。来源相同 → 不画任何到达指示；落点语义仍由各自的缝/插入逻辑表达。

**Where** — `framework/dnd.Over`（来源窥视）；`features/tabs/view.go` 的条带落点带条件。测试：`dnd_test.go`。

**Divergence** — 回家投放仍然可以**改变位置**（tab 回栏落在缝里是重排）：无操作指的是**指示**，不是结果——结果由家族自己的落点语言给。

## 24o. 物动作与形态动作 / Referent actions and reference actions

**意图 / Intent** — 拖拽携带的从来不是"那个文件",而是**指向它的引用**:文件行、overview 卡、tab 是同一指向物的不同形态。动作因此分两类:**指向物动作**(trash、archive、改 type、move、rename——定义一次,挂在路径上)与**形态动作**(关 tab、取消固定——只作用于引用形态)。指向物动作写一次,所有引用形态自动拥有;这条分工正是 §24n("回家不设欢迎")的全局版。

**一个东西是不是引用:三条件全中才是** — ① 独立身份(引用有自己的生命周期:关 tab 文件还在);② 表面作用域(引用活在某个表面里:tab 活在窗口、卡活在查询结果);③ 可多实例(同一指向物可同时有多个该形态)。树文件夹行三条全不中——它是持久结构,**接收**物动作的落点,不是搬运物。

**规则** —

1. **非破坏性指向物动作,全形态通行**。archive、改 type、move、rename:tab 拖进 Archive 归档文件,卡片拖进 type 行改类型,搜索结果拖去任何地方——指向物动作可逆,引用形态自己会跟着状态走。
2. **破坏性指向物动作,只接主要引用**。主要引用 = 存在目的就是陈列指向物本身的形态(文件行、overview 卡);次要引用 = 形态服务于别的东西(tab 服务于"正在看",搜索结果服务于"查询")。tab 拖进回收 zone 是**拒绝**,不是"关 tab"也不是"删文件"——降级解释让 zone 或形态必有一个在撒谎,而拒绝有现成的语言(不亮落点带,松手无事)。想删文件有文件行和卡片,想关 tab 有关闭钮;每个动作都已有它自然的家,模糊只发生在把动作带去错误的家里。
3. **搜索结果按次要引用处理**,但规则 1 照常。不设"唯一引用"特例:特例会把三条件判定变成三条件加一堆例外。
4. **形态动作的落点框架里存在,界面按需接入**。关闭 zone 在框架层成立(拖 tab 进去 = 关闭),界面暂未使用;接入时它属于形态动作,与物动作落点互不越界。

**机制** — `dnd.Item` 已携带区分:ID 指向物、Tab 引用自己、From 来源家族。破坏性落点以 `Zone.SourceFamilies` 声明接受的主要引用家族;全文见 `docs/drag-and-drop.md`。

**Divergence** — 目前界面接入的物动作落点(archive、type 行、文件夹 move)全部规则 1;规则 2 的第一个消费者是尚未实现的回收 zone。

## 24p. 文件夹作用域框的几何 / The folder scope's frame

**意图 / Intent** — 拖拽作用域框(悬停文件夹时亮起的虚线框)的三条边各有唯一、有名字的定义。它的几何曾经三轮从文字描述重推,每轮差 8~16px——宽度没有"大概对",只有钉死的锚点。

**Form** —

- **左沿** = 列左缘 `+ depth×rowIndent`(chevron 列:顶层文件夹=树的左缘,每深一层缩进一步)。没有基础内距——不是图标列(`+8+depth×rowIndent`),那个 8 曾让顶层框凭空缩进一截。
- **右沿** = 列右缘 `− rowWashInset`(与行的选区洗底共用的右侧留白)。
- **高** = 文件夹的可见身体:展开=自己的行+子树行,收起=单行。展开/收起只变高度,框不横跳。
- **左沿同时是命中沿**:zone 的命中区经 `DropClip` 收窄到框自己画的范围——指针落在框左侧的槽沟里,判定归**包着它的那一层**(按 indent 横向定层,不是只按高度)。行的带状判定同样:收起文件夹行在自身 indent 列以左不接 drop。

**Where** — `features/sidebar/view.go`:展开文件夹容器的 `DrawOver`(画自己的身体框)与收起文件夹行的 `DrawOver`(行靶);两处共用同一对左右沿定义。

**Divergence** — 作用域在文件夹行之间转移的过渡动画悬置(backlog §八,mygo 投递空窗);悬停子文件行时由容器代答(子文件行不设 zone)。

## 24q. 滚动的页面不给表面姿态 / A scrolling page grants no poses

**意图 / Intent** — 页面滚动时,滑过静止指针的表面保持**静息形态**:hover 抬起这类 transform 姿态不启动。一个姿态在动画的每一帧都会全量重画它附着的整个子树的文字(mygo 悬置:backlog §九,静止的非零 pose 也逐帧付 ~5ms),而滚动恰恰让 hover 进出最频繁——卡从指针下滑过,每次进出重启一次 150ms 的抬起,帧帧 ~25ms,滚动于是发抖。抬起的语义是"指针在这里"的一次**陈述**,滚动中的掠过不是陈述,是噪声——不抬反而更安静。

**Form** — 判断依据是页面的**运动状态**,不是指针:`GridState.Scrolling` 记录 scroll.Y 的最近一次移动,移动后 200ms 滑行尾内视为"滚动中"(与滚动条显隐同一族:条属于滚轮,不属于指针)。滚动中卡不 pose(`Surface.Lift` 置 false,连 shadow 换装一起收);静止后恢复,指针的下次进入照常抬起。首帧不算滚动(没有运动就没有尾)。

**Where** — `features/vaulthome/grid.go`(`GridState.Scrolling`、`gridScrollQuiet`);`view.go` 的 `gridView`(算 `still`)经 `noteCard` 传入 `previewcard`。基准与契约测试:`hover_lift_test.go`(`BenchmarkHomeScrollHover` 四场景 + `TestTheCardsKeepTheirRestPoseWhileThePageScrolls`)。

**Divergence** — 静止悬停(动画中/后)的重画代价仍在,等 mygo 修复(backlog §九)后 gate 可撤;sidebar 拖拽中的滑动抑制是另一条(`HoverSuppressed`,§24p 前身),那条管拖拽,这条管滚轮。

## 图标来源 / Where an icon comes from

**图标不自绘，除非确实没有可用的；字体字形和 emoji 不算图标。**

1. 先用现有集合：Solar 线性（`native/nativeui/workbench/framework/components/icons/solar.go`）、Lucide
   （目录表），以及我们已经拥有的 Nucleo 语汇标记。加一个 id 到表里，而不是在调用点画路径。
2. 一个集合里有同义项就用同义项，不要为「更像」而手画——手画的图形没有网格、没有统一的线宽与圆角，
   在 14–16 DIP 下最先露出破绽。
3. 确实要新画时，先写清为什么 A/B 集合都没有，再按网格/线宽/圆角规格画，并放进集合表里（不要内联在调用点）。
4. **不要用字体字形或 emoji 顶替图标**：字形会继承字体的重量、度量与 hinting，换字体会变形；
   emoji 的绘制由系统决定，颜色、基线、大小都不受我们控制。
5. 需要「临时」标记（例如试做阶段）时，用集合里的近似项，而不是画一个新的：近似项至少是同一个语汇。

**一张位图就是它自己的标记 / A raster picture is its own mark.** 侧栏行和标签页
的 14 DIP 图标槽里，位图笔记画一张 cover 裁成正方形的缩略图，圆角 3 DIP
（`size / 4.67`），边上一条 0.5 DIP 的发丝线（`PaperBorder`）；像素未就绪或解码失败时
才退回原来的字形。SVG 与 PDF 不缩略：一张图或一页纸不是照片，而且为每一行
栅格化正是字形替你省下的成本。实现只有一处：
`native/nativeui/workbench/framework/components/thumbnail`，尺寸是参数。

### 线宽与尺寸 / Stroke against size

小图标不能沿用大图标的线宽。24 网格上的 1.5 描边在 11 DIP 上只剩 **0.69 DIP（2x 下 1.4 px）**，
抗锯齿会把它磨灰；同一条线在 20 DIP 上还有 1.25 DIP，足够立住。

| 展示尺寸 | 建议线宽（24 网格） | 实际描边 |
| --- | --- | --- |
| ≤ 12 DIP | **2.0** | 0.9–1.0 DIP |
| 13–18 DIP | 2.0（或 1.75） | 1.1–1.5 DIP |
| ≥ 20 DIP | 1.5–2.0 | 1.25+ DIP |

因此 `plus`、`x`、`chevron-down` 这类在 tab 栏和侧栏里以 11–14 DIP 出现的小标记，
要用 **Lucide 的 2.0 版本按 id 注册**（`plus-mark`、`x-mark`、`chevron-down-mark`），
而不是让它们跟随 Solar 线性的 1.5。

## 如何新增一条语义 / How to add a semantic

1. **Name it in both languages and say the intent in one sentence.** If the
   sentence needs an "and", it is probably two semantics (e.g. "selected" and
   "hover" are two, even though both are a fill behind a row).
2. **Check it against this catalogue first.** Is it a variant of a slot, a card,
   an overflow fade, a selection, or one of the inks? If so, extend that entry —
   a new semantic has to be genuinely new, not a local opinion about an old one.
3. **Look for the number in the code, not in a comment.** Grep the constant.
   A comment is where numbers go to drift (see §13). If the number lives in three
   packages, that is already a divergence.
4. **Write the entry here before implementing it**: intent, when / when not,
   form (every number), where (`file:func` that owns it today), divergence (what
   already claims it and does not match). If you cannot fill `Where`, the
   semantic does not exist yet — it is a proposal.
5. **Implement it, then prove it.** Find the test that would fail if its numbers
   drifted (a pixel, a rect, a duration, a contrast), and name it in the entry;
   if there is none, write one. A semantic without a test is a comment.
6. **Finish the divergence.** A new semantic is not done when it is implemented
   once; it is done when the surfaces that claim to wear it either wear it or are
   listed here with a reason.

A semantic is **not a token**. Tokens are values a theme can swap; a semantic can
be a value, a shape, a stacking order, a paint pass and a timing together (the
drag ghost is a bitmap, an alpha, a cap and an offset). If it needs more than one
value, it belongs in this document, not in `theme`.

## 复查清单 / Review checklist

Before a visual change lands, answer these:

- [ ] Does the new surface use the existing **slot / card / fade / selection**
      instead of a new colour? If it introduces a colour, why can no existing
      token carry it?
- [ ] Does it keep the **scrollbar clear** — the card padding band (§13), the
      fade's keep-out (§5), the header's 12 DIP gutter?
- [ ] Does it honour the **ink hierarchy** — primary / quiet / body / eyebrow —
      and does the quiet ink stay ≥ 4.5:1 with no chained `Alpha` (§10)?
- [ ] Does **hover** ever paint on a selected row, and does **selection** use
      `theme.RowSelected` for a row (fill-only) or the accent fill + outline for
      a block, outranking the hover it replaces (§3, §4)?
- [ ] Does the **fade** appear only on an edge with hidden content, stop at the
      bar, and take no input (§5)?
- [ ] Does an **overlay** store a document anchor and resolve it every frame,
      and does it dismiss when that anchor has no visible row (§20)?
- [ ] Is a smaller version of the surface the **same paper** (radius may change,
      the fill and hairline may not) (§1)?
- [ ] Is the **motion primitive** chosen by the rule — spring when the thing
      follows the pointer, tween when it arrives or leaves once, instant when it
      is already under the pointer — and does it use the house tokens rather
      than a local curve (§23)?
- [ ] Does a **tween** fit the measured durations (120 / 150 / 160 / 170 / 180 /
      240) and use an existing curve — ease-out for transitions, ease-in-out for
      scroll reveals — rather than a new one (§17)?
- [ ] Does the **type ratio** follow the surface (2.5 page / 1.8 card headings /
      1.4 popover title) rather than a multiplier someone liked (§12)?
- [ ] Does a **loading state hold the final shape** (skeleton) rather than a
      spinner or a status word (§18)?
- [ ] Is every new number in this document, and does every entry's `Where` still
      point at the code that owns it?

## 验证记录 / How far to trust these numbers

Nineteen entries were checked against the code on 2026-11-30. **Ten** had a
number or a claim the code contradicts; each is corrected in place and listed in
that entry's `Divergence`:

| § | What the prose said | What the code does |
| --- | --- | --- |
| 1 | the popover is the same card paper | its own box: radius 14, `PaperBorder`, one shadow |
| 3 | a selected row is quieter than hover | 4.1 % vs 2.7 % — heavier; only quieter than the unfaded 7.5 % |
| 4 | hover is lighter than selected | true for rows (2.7 % vs 4.1 %); a tab still takes the full 4.5 % |
| 5 | every edge is the surface's own colour | the tab strip fades in black 7 %, the header in a blur |
| 11 | uppercase, tracked, 0.85–0.9 × body | no case or tracking; 0.72 / 0.81 / 0.84 / 0.95 depending on the surface |
| 12 | 2.0× page, 1.25× card | 2.5× page, 2.2× card fallback; 1.25 is the card's H3 |
| 13 | a 5 DIP card band | 3 DIP, and the reading padding is now X/Y |
| 14 | the base is only under the paper | the collection home is drawn on it |
| 16 | 16 DIP icons in 24/28 DIP buttons | 16 in **30** |
| 17 | 150 ms fades, 180/180 enter/exit | 120 ms fades; 180 in, 170 out |

The other nine matched. The tree moved while this was written (the shared
`overflowfade` package, the table's horizontal fade and the mermaid view
transform all landed during the pass); they are folded in above, and §5's
reach table is the part most likely to grow next.

**The 2026-12-01 pass fixed five divergences rather than recording them.** Each
row below is the *code* now, and each is guarded by a test, so a drift is a
failure and not a paragraph:

| § | Before | After | Guard |
| --- | --- | --- | --- |
| 2 | a selected raw table passed `selected: false` | slot fill + 0.11 accent + 1.5 DIP outline | `TestSelectedTableSourceWearsTheSelection` |
| 3 | three lists painted `rgba(107, 147, 255, …)`; search painted select = hover | one `theme.RowSelected`: 4.125 % / 5.5 %, the sidebar's own tint (the sidebar now calls the token too) | the three `TestSelected…WearsTheRowToken` tests, `TestSelectedResultIsNotAHover`, `theme/one_selection_test.go` |
| 4 | the lists hovered at the full 4.5 % / 7 % | `theme.RowHover`: 2.7 % / 4.2 %, under the selected row | the same pixel tests |
| 10 | footer glyph `TextMuted.Alpha(0.7)`; eyebrow 2.9:1; `TextMuted` #a9a9a9 (7.0:1) over the primary (6.7:1) | footer glyph `SidebarIconQuiet` (5.0:1); eyebrow 4.6:1; `theme.TextMuted` 4.6:1 base / 6.0:1 dark, under the primary | `TestQuietGlyphsStayReadable`, `theme/ink_floor_test.go` |
| 19 | marker `#b5b5b3`, 2.0:1 on paper | `#858583`, 3.6:1 paper / 3.3:1 slot (dark unchanged at 3.2:1) | `theme/ink_floor_test.go` |

One number outside the table above was also corrected by measurement: §15's
"the backlinks/palette/quick-open rows are 30" — quick open's is **42**, the
palette's and backlinks' are 30. The divergences left listed in §1, §5–§18 are
unchanged.

## 缺口 / Gaps

What this catalogue cannot pin down yet, in the order it is likely to bite:

1. **Duration tokens are still per-package.** The spring is shared (§23), but
   120 / 150 / 160 / 170 / 180 / 240 ms and the drawer's 220 ms spring remain
   decisions of their package; whether the home's 240 ms move and the list's
   180 ms reflow are one semantic is undecided, and there is no reduce-motion
   policy for the non-opacity motions. The reflow now uses §23's `Tween`, but
   its 180 ms is still `dnd`'s own constant.
2. **Vim block-walk strategies.** "Lines" and "one-stop" are both supported; the
   gutter row marker exists only for "lines" and only over pictures (§9). What a
   walked table, fence or diagram should look like — and whether the marker
   should follow the caret into a table — is not decided.
3. **The mermaid diagram's zoom state.** A view transform is landing
   (`mermaidpreview/mermaidview.go`: zoom 1 at rest, clamped to 0.25–4, pan
   follows the pointer, edges read by `overflowfade`), but it is new and not in
   this catalogue: the resting chrome (zoom readout? reset?) and the ink it
   wears are not recorded, and the diagram is the one block whose "fits the card"
   rule is a scale rather than a crop.
4. **The popover's own paper.** Radius 14 + `PaperBorder` + one shadow (§1) is a
   fourth card chrome. Reconciling it with `DressCard` changes the hover preview's
   weight, so it needs its own decision.
5. **The overflow-fade numbers.** The shared `overflowfade` package now owns the
   *rule* (§5), but six reaches and three keep-outs remain per surface, and the
   set is growing as surfaces join. Whether a card, a strip, a table column and a
   sidebar should share a reach is open.
6. **Near-paper greys.** `#1e1e1e` vs `#1f1f1f`, `#202020` vs `#252525` vs
   `#262626`: a token pass needs a naming rule (which is a recess, which is a
   raised chip, which is the page) before these can be collapsed without changing
   look.
7. **The reading-padding split.** X/Y are new; a host setting one axis silently
   inherits the other's width-derived value. Whether a card should be allowed to
   set only the horizontal margin is not decided.
8. **Surfaces introduced before this document.** The backlinks sheet, the search
   pane, the command palette and the assistant panel each grew their own row
   chrome, list padding and loading state. They are listed where they diverge
   (§3, §4, §10, §18), but they have not been walked against the catalogue as a
   whole.
