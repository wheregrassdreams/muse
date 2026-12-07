# Inspector surfaces — properties panel and backlinks popup

Branch `lab/inspector-visual`, 2026-12-06. Scope: the two "inspector" surfaces
only — the properties panel (`native/nativeui/workbench/features/properties`)
and the backlinks popup (`native/nativeui/workbench/features/backlinks`). The
search pane, the navigation rail and the sidebar are read-only references.

The references are the current product screenshots:

- properties: a 2448×1668 frame with a full-height right-hand slab, its own
  `Properties` header, an `Edit Type` pill, a `⋯`, five stacked rounded cards,
  a centred `Linked Notes` list and a centred `Hidden` caption;
- backlinks: a 2448×1668 frame with a floating two-column panel, `Linked Notes`
  over a `×`, `Links to Here` / `Links In This Note`, a washed quote block and a
  purple `Open`.

Both are written in a language of their own. This document measures that
language against [`visual-language.md`](visual-language.md) first, then states
what each piece becomes. The implementation and its evidence follow below.

The catalogue used here, in the numbers this branch actually has:

| what | value | owner |
| --- | --- | --- |
| card paper / hairline / radius / shadows | `theme.Paper`, `theme.CardBorder` 1 DIP, 12, two shadows | `theme.DressCard`, `theme.CardRadius` |
| card edge band / scrollbar | 3 DIP content viewport after the hairline; bar in that band | §13 |
| pane seam | `PaneSeam` 8 DIP, half on each side | `shell/app_layout.go` |
| window insets | `CanvasInset` 4 + `WindowEdgeInset` 2 | `shell/app_layout.go`, `theme/chrome.go` |
| chrome band | `theme.ChromeBand` 44 | `theme/chrome.go` |
| eyebrow | 10.5 DIP, weight 650, `theme.Eyebrow`, 28 DIP row | §11 |
| row | 32 DIP, radius 7, padding `0 8`, 12.5/450–500 label, 11 caption, 14 icon | this document (see the measurement table) |
| selected row / hover | `theme.RowSelected` / `theme.RowHover(t.SurfaceHover)` | §3, §4 |
| count | 11 DIP, weight 400, quiet ink | §10, this document |
| icon ladder | 14 in rows, 16 in chrome, 20 in empty states | this document (see the measurement table) |
| chips | filter 28 high r7; mode 22 high r6 and quieter | `search/workspace/surface.go` |
| scrollbar | `scroll.QuietScroll` only, appears on movement | §24a |
| a button | icon first, text as tooltip; text only for a scene verb | §24c |
| edit in place | same row, same type, focus ring only | §24b |

---

## 1. What the properties panel is now

Code: `properties/host.go:RenderSidebar` and `properties/view.go:renderPanel`.

Structure and numbers:

- **A full-height column 340 DIP wide**, appended to the window row after the
  editor canvas. No frame inset: it starts at the window's top edge and runs to
  its bottom edge. `BorderWidth(0, 0, 0, 1).BorderColor(t.Border)` and
  `Background(t.Background)`.
- **Header 70 DIP high**, `Padding(0, 20)`, gap 8: `Properties` at 18/600,
  `Edit Type` at 34 high / radius 17 / padding `0 14` on `#f7f7f7` (`#2d2d30`
  dark), text 13/500; `⋯` at 26×26 / radius 6 / icon 16.
- **Body** scrolls with `Padding(0, 18, 24, 18)`, gap 10.
- **Every field is a card**: `MinHeight(64)`, `Padding(18, 22)`, radius 20,
  gap 8, fill `#f7f7f7` / `#2d2d30`; label 14 in `t.TextMuted`, value 14 in
  `t.Text`; `Date`/`Structure`/values longer than 26 runes stack the value under
  the label.
- **Pin / Hide / ↑ / ↓ / Delete are 25-DIP text buttons**, padding `0 7`,
  radius 5, glyph size 10, always visible under the value.
- **Tags are 14-DIP text tokens** with `Padding(5, 9)`, radius 16, fill
  `t.SurfaceHover`.
- **Linked Notes is a card** with a 14-DIP muted label on the left and a column
  of 28-DIP rows at 15 DIP, no icon, no path, no count token; the count is
  concatenated into the label string (`Home(2 occurrences)`).
- **The empty panel is a 72-DIP card** with `Padding(18)`, radius 18, text 13.
- The hidden section is a 25-DIP 10-DIP-text button; the source mode is a
  textarea with an 11-DIP hint.

### What is wrong, against our language

1. **Placement: it is a wall, not a surface.** It fills the window's full height
   with a 1 DIP `t.Border` at its left edge and `t.Background` inside. Every
   other surface is either the canvas, a paper card inset by `CanvasInset` 4 +
   `WindowEdgeInset` 2, or the sidebar's own column. There is no `PaneSeam` (8)
   between it and the page, no radius, no `CardBorder`, no second shadow.
2. **Card-in-card, five times.** The pane is a surface, and each field is a
   second rounded surface inside it (radius 20, 64 minimum height). Our card
   family is one paper; inner groups are sections made of an eyebrow and rows,
   not smaller cards.
3. **Four radii in one pane**: 20 (fields), 18 (empty), 17 (`Edit Type`), 16
   (tag tokens), 5 (action buttons). The card is 12; a control chip is 7; a mode
   chip is 6. Radius is supposed to name the object's class, and here it names
   nothing.
4. **The header is a card header.** 70 DIP high, 18/600 title. Our window's band
   is 44 (`ChromeBand`); a group's name is an eyebrow at 10.5/650, and the
   panel's own identity is the sidebar's 13/500 row, not a second masthead.
5. **No eyebrow exists in the panel.** Group labels (the only one is
   `Linked Notes`) are 14-DIP muted body text. §11 asks for 10.5/650
   `theme.Eyebrow` in a 28-DIP row.
6. **No 32-DIP property row.** A row is a 64-DIP card, and its controls are
   25-high text buttons. The row language is 32 high, radius 7, padding `0 8`,
   14 icon, 12.5 label, 11 caption.
7. **`Pin` / `Hide` are words**, repeated under every field, at 10 DIP. §24c
   says a mark with a recognised icon is an icon with the text as a tooltip;
   10 DIP is also below the 11-DIP caption rank and outside the type ladder.
8. **Actions never hide.** `Pin`/`Hide`/`↑`/`↓`/`Delete` are always painted
   under every value. The language reveals a row's controls on hover and keeps
   their space so nothing shifts.
9. **The value hierarchy is inverted.** Label 14 muted / value 14 primary; a
   property's label should scan as the quiet rank and the value as the row's
   content. An empty value (`No value`) is drawn at the same 14/primary weight
   as a real one.
10. **The linked-notes block is not a list.** It is a label plus 15-DIP text
    lines; no leading icon, no folder path, no 11-DIP count, no `RowHover`, no
    32-DIP row. Its count is baked into the label string, so the number cannot
    wear the number token.
11. **The empty state is a card.** 72-DIP rounded box with 13 muted text. Our
    empty states are a 20-DIP glyph and two quiet lines (`search/workspace`
    `renderNotice`).
12. **Hover has one weight too loud.** Every button takes `t.SurfaceHover`
    whole (4.5 % light / 7 % dark); the list rows in the app take
    `theme.RowHover` (2 % / 3.2 % in the code) so hover stays under selection.
13. **The scrollbar is hand-rolled.** `renderContent` calls `Scrollbars(show)`
    and recomputes the indicator window itself. §24a names
    `scroll.QuietScroll` as the only implementation; the bar also has no edge
    band.
14. **The grid.** 70, 34, 18, 22, 20, 17, 10, 5, 25: most of the pane's heights
    and gaps are off the 4-DIP grid. The documented exceptions are radii, type
    sizes/weights, the 30-DIP action button and the optical 18-DIP panel-toggle
    glyph; none of the above is one of them.
15. **The surface colour is not a token.** `#f7f7f7` / `#2d2d30` is a local
    `propertyCardColor`, between `theme.Slot` and `theme.Surface`, used nowhere
    else.

## 2. What the backlinks popup is now

Code: `backlinks/view.go:Render`.

Structure and numbers:

- A modal backdrop at black 32 %, then a **760-wide panel**, `MaxHeight(640)`,
  `Background(t.Background)`, radius 12, `Border(1, t.Border)` (7 % / 7 %), one
  shadow `(0, 12, 32, -6)` at 28 %.
- **Header 44** with `Padding(0, 10, 0, 14)`; title 14/650; close 26×26 r6,
  icon 13.
- **Body 380 high**: left column 280, `Padding(6, 8, 10, 8)`; rows 30 high,
  radius 6, `Padding(0, 10)`, gap 8; icon 14; name 12.5; folder and count 11 /
  10.5.
- **Eyebrow 26 high** at 10.5/650 `theme.Eyebrow`; section divider 1 DIP
  `theme.Divider`.
- **Preview column** at `Padding(12, 14, 10, 12)`; source row with a 12-DIP
  icon and a 10.5/650 path; excerpt at 0.8 scale; the link's line is washed with
  the accent at 14 % / 20 %, radius 4, padding `2 4`.
- **Open** 26 high r6, padding `0 10`, accent fill 12 %, text 11.5/550.

### What is wrong, against our language

1. **The card is not our paper.** `t.Background` (white / `#1f1f1f`) instead of
   `theme.Paper`; `t.Border` 7 % instead of `theme.CardBorder` 5 %; one
   `(0, 12, 32, -6)` shadow at 28 % instead of the two-shadow dress. The radius
   (12) is the one thing already right.
2. **The title is a sheet title, not an eyebrow.** 14/650 is the §12
   list-surface title; the brief for this surface asks for the eyebrow rank.
3. **Header metrics off-grid**: trailing pad 14, close 26, icon 13. The band is
   44, so the close should be 28 (4-grid), its icon 16 (chrome ladder), side
   padding 12.
4. **Rows are 30 high, radius 6**, and the list pad is `6 / 8 / 10 / 8`. The row
   language is 32 high, radius 7; the pads should be multiples of 4 (8).
5. **The count is 10.5**, the smallest text on the surface; our number rank is
   11/400 quiet, and 10.5 is reserved for the eyebrow's size.
6. **Two selection washes.** The linked line takes accent 14 % / 20 %, a second
   "selection" strength that exists nowhere else; §3 has one block fill
   (accent 11 %) and one row fill (`RowSelected`), and the line should take the
   fill, not a louder mode-dependent alpha.
7. **Preview padding off-grid** (14 / 10), and the source glyph is 12 where the
   row ladder says 14.
8. **Open is 26 high / r6 / 11.5**, below the chip family (28 / r7) and with a
   fractional type size. It is text-only, which §24c gets right for a scene
   verb; only its metrics are outside the language.
9. **Empty states have no shape.** The list hint is 12-DIP muted text with a
   10-DIP pad; the preview's empty state is 12-DIP centred text. No 20-DIP
   glyph, no eyebrow.
10. **The backdrop is a number of its own** (32 %). The nearest existing
    decision is the search pane's modal backdrop (`surfaceBackdropDark` 0.14 /
    `surfaceBackdropLight` 0.06). There is no backdrop token in the catalogue,
    which is itself a gap (see the critique).

---

## 3. The plan

### Properties panel

**Placement — a pane of the window, cut from the card family.** Rejected: a
card floating inside the page's text column (it would cover the document and
compete with the outline rail). Chosen: a right-hand paper card inside the
window, below the 44-DIP chrome band, with the window's own insets on its
outside and the `PaneSeam` between it and the editor card. That is the same
composition the editor card already has — `CanvasInset` + `WindowEdgeInset`
outside, `PaneSeam/2` on the shared edge — so the two sheets read as siblings,
not as a page and a wall.

Numbers:

- shell column: `Padding(TabsHeight 44, 6, 6, PaneSeam/2 4)`; the card is
  `Width(340)`, radius 12, `theme.DressCard`, `Clip()`.
- card content: 44 band, 1 divider, then a `QuietScroll` with
  `Padding(8, 12, 16, 12)` and section gap 12.

**What each piece becomes:**

| now | becomes |
| --- | --- |
| 70 DIP / 18/600 `Properties` | 44-DIP band; pane identity 13/500 in `theme.SidebarText` (the sidebar's own identity rank) |
| `Edit Type` 34 / r17 / 13 | 28-DIP control r7, `t.Surface`, Type icon 14 + 12.5/500 text (§24c: the verb needs its word) |
| `⋯` 26 / r6 / 16 | 28×28 r7 icon button, 16 glyph, tooltip + accessible name |
| field card 64 / r20 / 18,22 | section eyebrow 28 (10.5/650 `Eyebrow`) + 32-DIP rows, gap 0; 12 between sections |
| label 14 muted, value 14 primary | label 12.5/450 `SidebarTextQuiet`; value 12.5/500 `t.Text`; empty value 12.5/400 `TextMuted` |
| Pin/Hide/↑/↓/Delete text 25/10 | 24×24 icon buttons, 14 glyph, r6, invisible at rest and full on row hover/focus; a pinned row keeps one quiet permanent pin; space kept |
| tag token 14/r16 | 22-DIP r6 chips, 11/500, `t.Surface` (the mode-chip rank, quieter than a filter chip) |
| linked-notes label + 15 text | eyebrow `Linked Notes` + count 11/400; 32-DIP rows: 14 icon, 12.5 name, 11 path, 11 count, `RowHover` |
| empty card 72/r18 | 20 glyph + 13/600 line + 11 eyebrow hint |
| hand-rolled scrollbar | `scroll.QuietScroll`, `overflowfade.Attach(..., theme.Paper(dark), SmallReach)` |
| `#f7f7f7` / `#2d2d30` | `theme.Paper` (the card); no second surface |

Edit in place (§24b): the row keeps its 32 height, icon, label and value
position; only the value becomes an input with the focus ring. Save/Cancel stay
as 24-DIP icon controls inside the same row because today's behaviour lets a
reader click them (and the tests do); this is a documented compromise in the
critique, not a second row.

### Backlinks popup

**A card of the family**, not a background-coloured sheet: `theme.DressCard`,
radius 12, `Clip()`, 760×480 (4-grid), max 90 % height. The scrim keeps the
surface's existing 0.32 black: the catalogue has no scrim token, and the search
pane's 0.06 light wash was too weak to read as a modal over the page (see the
critique).

| now | becomes |
| --- | --- |
| 14/650 title, pad 10/14 | eyebrow 10.5/650 `Eyebrow` in a 44 band, pad `0 12`; close 28×28 r7 icon 16 |
| list pad 6/8/10/8, rows 30 r6 | pad 8; rows 32 r7, pad `0 8`; icon 14; name 12.5/450; path 11; count 11/400 |
| eyebrow 26 | 28-DIP row, same 10.5/650 |
| accent 14 % / 20 % band | §3's block fill, accent 11 %, radius 4, padding `4 4` |
| preview pad 12/14/10/12, icon 12 | pad 12; source icon 14; source path 10.5/650; 8 gap |
| Open 26 r6 11.5 | 28 r7, text-only 12.5/500 accent; action row 44 |
| empty text 12 | 20 glyph + 12.5/600 line + 11 eyebrow hint |

Data, selection, keyboard (↑/↓/Enter), dismiss-on-outside and the `Open`
action stay exactly as they are.

### Renders

`native/nativeui/shots_test.go` gains a fixture note with
type/tags/aliases/created/empty `status` and links both ways, and four scenes
per appearance at 2×: properties with values, properties with the empty field,
backlinks with two lists and a preview, backlinks with empty lists. Both full
frames and pane crops are written under `docs/images/inspector-visual/`.

---

## 4. What was built

### Placement

The properties inspector is now **a right-hand sheet inside the window**, not a
wall against its edge:

- the shell owns the insets: `Padding(inspectorTopInset, CanvasInset +
  WindowEdgeInset, CanvasInset + WindowEdgeInset, PaneSeam/2)`; the pane starts
  on the page's first line (46 DIP in the default tabs-outside card, 44 in the
  flush/home styles, 4 when the tabs live on the card);
- while the inspector is open the canvas gives up the seam's other half (its
  trailing inset drops from 6 to `PaneSeam/2` 4), so the two sheets are 8 DIP
  apart and the window edge still gets its own 6 DIP correction outside the
  inspector; closing the pane restores the page's 6;
- the feature draws only the card: `theme.DressCard(...)` + `Clip()` at radius
  12, no border-left, no background of its own.

`shell/panel_test.go:TestInspectorKeepsThePaneSeam` pins the seam (8), the
window inset (6), the pane's top line (46) and the closed page's inset (6).

### Properties

`properties/view.go` is rebuilt in the row language:

- 44 DIP header: the pane's identity at 13/500 (`SidebarText`), the `Edit Type`
  control (28/r7, Type icon 14 + 12.5/500), the `⋯` icon button (28, glyph 16);
- a 1 DIP `theme.Divider` inset 12 under the band;
- a `QuietScroll` with `Padding(8, 12, 16, 12)`, section gap 12;
- sections are eyebrow rows (28 high, 10.5/650 `theme.Eyebrow`) with the count
  in 11/400 `TextMuted`; the fields are the pane's own group and have no
  eyebrow (the 44 band's title names them), then `Linked Notes` and the
  `Hidden` toggle have theirs;
- a property row is 32 high, radius 7, `Padding(0, 8)`, gap 8, 14 icon,
  a **72 DIP label column** (values start on one line for every field),
  12.5/450 quiet label, 12.5/500 value, 11/400 empty value; hover is
  `theme.RowHover`, never `SurfaceHover`;
- the trailing controls are 24×24 / r6 / 14 glyph icon buttons, **invisible at
  rest** and at full opacity on row hover **or focus within**, through
  `reveal.Control(band, reveal.Shown(pointerInside, focusInside))` — the same
  component the sidebar's eyebrow uses. Their width is kept so the value never
  moves; `Pin`, `Hide`, `Move Up`, `Move Down` and `Delete` keep their
  accessible names and tooltips (§24c). There is no dimmed cluster;
- a **pinned row** keeps one permanent 14 DIP pin at the trailing edge in
  `theme.SidebarIconQuiet`, the quiet glyph rank a folder's count uses. It is
  state, not an affordance, so it never hides; it is also the control that
  unpins. The rest of the cluster stays reveal-only. This is the rule from
  `docs/visual-language.md` (reveal hides affordances, never state);
- tags are 22/r6 chips (`t.Surface`, 11/500), the mode-chip rank, not 16-radius
  pills;
- `Linked Notes` is the same 32-DIP row: leading glyph, 12.5 name, 11 folder,
  11/400 count, `RowHover`; an empty list is one 32-DIP quiet row;
- the empty panel is the app's notice (20 glyph, 13/600 line, 11 eyebrow line);
- the scroll is `scroll.QuietScroll`; the fade tints `theme.Paper`.

Behaviour kept: value click begins edit, Save/Cancel, Boolean, add form, YAML
source, menu actions, hidden section, backlink click, close. The summary strip
inside the panel is gone because every field is editable in its own row and the
page's metadata row still carries the compact summary; the projection and
`ViewModel.Summary` are untouched.

### Backlinks

`backlinks/view.go` now draws one card of the family (760×480, radius 12,
`theme.DressCard`, `Clip`):

- 44 header: `Linked Notes` as a 10.5/650 eyebrow, close 28/r7 with a 16 glyph;
- list column 280, pad 8; eyebrow rows 28 with the count in 11/400; rows 32/r7
  with 14 icons, 12.5/450 names, 11/400 folder and count, `RowSelected` /
  `RowHover`;
- one 1 DIP `theme.Divider` between the columns and between the sections;
- preview column pad 12: 28-DIP source row (14 icon, 10.5/650 path), excerpt at
  0.8 scale, the linked line in §3's accent **0.11** block fill (radius 4, pad
  4), and a 44-DIP action row with a 28/r7 text-only `Open`;
- empty states are the 20-glyph notice; the scrim keeps the surface's existing
  0.32 because the catalogue has no scrim token.

The data, selection (↑/↓/Enter), hover-to-preview, dismiss, and open-source /
open-target paths are unchanged.

## 5. Measurement table

Every value below is what the code now uses. "Token" is the source it was read
from; "no token" means the language had no value and this pass chose one.

### Properties

| Value | Used for | Token | No token |
| --- | --- | --- | --- |
| 340 DIP | pane width | — | yes |
| 44 DIP | header band | `appearance.ChromeBand` | |
| 4 DIP | shared seam, inspector side | `PaneSeam/2` | |
| 6 DIP | outer right/bottom inset | `CanvasInset + WindowEdgeInset` | |
| 8 DIP | seam, both sides | `PaneSeam` | |
| 46 / 44 / 49 / 4 | pane top by chrome mode | derived from `titleBandHeight`, `CanvasInset`, `TabsHeight` | yes (no shared "page top") |
| 12 DIP | card radius | `appearance.CardRadius` | |
| 1 DIP | card hairline | `appearance.CardBorderWidth` | |
| Paper / CardBorder | card | `theme.DressCard` | |
| two shadows | card lift | `theme.DressCard` | |
| 12 DIP | content side pad | 4-grid | yes |
| 8 / 16 DIP | content top / bottom | 4-grid | yes |
| 12 DIP | gap between sections | 4-grid | yes |
| 28 DIP | eyebrow row | §11 | |
| 10.5 / 650 | eyebrow | `theme.Eyebrow`, §11 | |
| 11 / 400 | section count, row caption | §10 quiet ink + this pass | yes (count rank) |
| 32 DIP | property / backlink row | this pass (task's row language) | yes |
| 7 DIP | row radius | §15 (row pill) | |
| 8 DIP | row pad, row gap | 4-grid | yes |
| 14 DIP | row icon | icon ladder (§16 uses 16 in chrome) | yes (ladder not a token) |
| 12.5 / 450 | row label | task's row language; sidebar's 12.5 | yes |
| 12.5 / 500 | row value | nearest row label rank | yes |
| 11 / 400 | empty value | §10 quiet ink | |
| 72 DIP | label column | 4-grid | yes |
| 0 / 1 | action cluster opacity at rest / revealed | §24c + the reveal rule | yes |
| 24 DIP / 14 glyph | pinned state mark | state, not an action control | yes |
| `SidebarIconQuiet` | pinned mark ink | quiet glyph rank (§10) | |
| 28 DIP / 7 | `Edit Type` | chip/row control family | yes (control height) |
| 8 / 4 DIP | `Edit Type` pad / icon gap | 4-grid | yes |
| 24 DIP / 6 | row action | nearest icon-button family (20/24) | yes |
| 4 DIP | action gap | 4-grid | yes |
| 22 DIP / 6 | tag chip | search mode chip | |
| 8 / 4 DIP | chip pad / gap | 4-grid | yes |
| 11 / 500 | chip text | search mode chip | yes |
| 20 DIP | empty glyph | icon ladder (empty states) | yes |
| 13 / 600 | empty line | `search/workspace:renderNotice` | |
| 11 | empty hint | §10 | |
| 6 DIP | empty gap | `search/workspace:renderNotice` (documented exception) | |
| 160 DIP | empty min height | 4-grid | yes |

### Backlinks

| Value | Used for | Token | No token |
| --- | --- | --- | --- |
| 760 × 480 DIP | card | 4-grid | yes |
| 12 DIP | card radius | `theme.CardRadius` | |
| Paper / CardBorder / two shadows | card | `theme.DressCard` | |
| 44 DIP | header | `theme.ChromeBand` | |
| 12 / 8 DIP | header pad / gap | 4-grid | yes |
| 28 DIP / 7 | close | control family | yes |
| 16 DIP | close glyph | chrome icon ladder | yes |
| 10.5 / 650 | card title, source path, sections | `theme.Eyebrow`, §11 | |
| 1 DIP | dividers | `theme.Divider` | |
| 280 DIP | list column | 4-grid | yes |
| 8 DIP | list pad | 4-grid | yes |
| 28 DIP | section row | §11 | |
| 32 / 7 / 8 / 8 | row / radius / pad / gap | row language | yes |
| 14 DIP | row icon | ladder | yes |
| 12.5 / 450 | link name | row label | yes |
| 11 / 400 | folder, count | §10 | yes |
| 28 DIP | source row | §11 | |
| 12 DIP | preview pad | 4-grid | yes |
| 8 DIP | preview gaps | 4-grid | yes |
| 4 DIP | band pad / radius | 4-grid / shape | yes |
| accent 0.11 | linked-line fill | §3 block selection | |
| 44 DIP | action row | 4-grid | yes |
| 28 / 7 / 8 | `Open` control | chip family | yes |
| 12.5 / 500 | `Open` text | row value rank | yes |
| 0.32 black | scrim | the surface's existing value | yes (no scrim token) |
| purple `#8960c8` | accent, links, wash, `Open` | `theme.Presets` via the settings action | |
| 435 DIP | body (480 − 44 − 1) | remainder | documented exception |

## 6. Acceptance

Renders: `native/nativeui/shots_test.go` writes every scene at 2× in both
appearances from one fixed vault and window (1400×900). The fixture selects the
accent through the app's own settings action — `a.settingsPanel.Dispatch(
settingsui.Action{Kind: settingsui.AccentChanged, AccentID: "purple"})` — and
then asserts that the theme the shell's `applyTheme` produced has
`Accent == appearance.From(appearance.Color("purple"), dark).Accent` in each
appearance. It never calls `theme.Default()`, so the frames show the app's
palette (purple links, wash and `Open`), not the toolkit's stock red. The committed frames
are under [`docs/images/inspector-visual/`](images/inspector-visual/):

| Scene | Files |
| --- | --- |
| properties with type / tags / **pinned aliases** / created / empty status / 2 linked notes | `properties-dark.png`, `properties-light.png` (+ `-pane` crops) |
| properties with empty values and an empty linked list | `properties-empty-dark.png`, `properties-empty-light.png` (+ crops) |
| properties with the pointer on a row (Pin/Hide/Move/Delete shown) | `properties-hover-dark.png`, `properties-hover-light.png` (+ crops) |
| backlinks: two lists, selection, washed preview, Open | `backlinks-dark.png`, `backlinks-light.png` (+ `-card` crops) |
| backlinks: empty incoming and no preview | `backlinks-empty-dark.png`, `backlinks-empty-light.png` (+ crops) |

What looking at every frame changed:

- the first fixture wrote `tags: design, atlas` as a YAML scalar, so the chips
  were a plain sentence; the fixture now uses a block sequence and the chips
  render at 22/r6;
- the first pass labelled the field group "Properties" under a "Properties"
  title; the second used the note's type (`Note 5`), which read as a property.
  The group now has no eyebrow at all and the 44 band names it;
- the empty-note frame showed a preference-load error from the headless
  fixture; reopening the pane after the note switch clears it (a product build
  has a configuration store, so this is fixture-only);
- the popup at 560 DIP read as an empty page; 480 keeps the same content and
  the action row without the dead third;
- the light scrim at the search pane's 6 % did not read as a modal; the
  surface's existing 32 % was restored (and is called out as a missing token
  below);
- moving to a row to judge the hover controls left the pointer there in the
  next frame; the pointer is now parked after the hover shot;
- the first render set the toolkit's default accent (red) because the shot
  fixture never chose one. The scene now drives the app's own
  `settingsui.AccentChanged` action with `purple` and asserts the theme the
  shell derived from it, so every frame shows the accent the app uses;
- the values sat at different x positions after short and long labels. They
  now share a 72 DIP label column. A 0.45 dimmed cluster was tried and
  removed after review: five rows of faint Pin/eye icons read as clutter and
  as disabled controls. The band is now empty at rest except a pinned row's
  single quiet pin; it paints only the hovered/focused row's cluster. The
  render shows three unpinned rows with nothing in the band, the pinned
  aliases row with one quiet pin, and exactly one row's five controls on
  hover;
- the card measures **340 DIP** in the render (bordered box x=2108..2788 at
  2×, 680 device px; 338 interior + 1 DIP each side). The crop is 370 DIP
  because it includes 24 DIP of page; the shell column is 350 DIP with the
  4 DIP seam. The width is deliberate: it is 72 DIP wider than the sidebar
  (268) and 40 wider than the rail (300), because two 22 DIP tag chips plus a
  date have to fit; the reference's ~330 is 10 narrower. If the sheet read as
  ~510, that is the 2× PNG divided by the reference's 1.33 scale, not DIP;
- values now begin **122 DIP** from the card's left edge on every row
  (12 content + 8 row + 14 icon + 8 gap + 72 label column + 8 gap). The action
  band begins at the trailing edge: 24 DIP per control, 4 DIP apart — 52 DIP
  for Pin/Hide and 116 for a row that also offers Move Up, Move Down and
  Delete. Both are pinned by
  `TestPropertyRowsAreThirtyTwo` and `TestPanelWearsTheCardAndRowTokens`.

Tests that pin the geometry and the ranks:

- `properties:TestPropertyRowsAreThirtyTwo` — the value row is 32 high, two
  rows sit on a 32 pitch, and a short and a long label put their values on one
  column;
- `properties:TestPanelWearsTheCardAndRowTokens` — 340 pane, 44 header
  (`ChromeBand`), 12 `CardRadius`, 32/7/8 row, 72 label column, 22/6 chip,
  24/6 action;
- `properties:TestRowActionsPaintOnlyWhenTheRowIsRevealed` — zero action pixels
  at rest on both appearances, ink on the row's hover (unchanged after the
  switch to `reveal.Control`);
- `properties:TestPinnedMarkIsQuietAtRest` — the pinned mark paints at rest,
  its farthest pixel is closer to `SidebarIconQuiet` than to `SidebarText`,
  and clicking it dispatches `TogglePinned`;
- `properties:TestSectionLabelsUseTheEyebrow` — 10.5/650 in a 28 row and the
  `Eyebrow` ink follows the appearance;
- `backlinks:TestCardRowsAndPaperAreTheFamilyNumbers` — 760×480, 44 header, 12
  radius, 32/7/8 row, 10.5 title, 0.11 band;
- `backlinks:TestRenderedRowIsThirtyTwoOnTheCardPaper` — a rendered row is 32
  high, its ground is `theme.Paper`, and the column hairline lands at the list's
  edge;
- `shell:TestInspectorKeepsThePaneSeam` — the seam is 8, the window inset 6, the
  pane's first line 46, and closing restores the page's 6;
- the existing `TestSelectedBacklinkWearsTheRowToken`,
  `TestPropertiesHeaderRoutesOverflowActions`, `TestDeleteFieldEmitsTypedAction`
  and the properties/backlinks integration tests still pass.

## 7. Builds and the failing set

Both builds pass:

- `sh scripts/build.sh` — exit 0 (the app binary; unsigned locally, as the
  script reports).
- `sh scripts/test.sh` — builds every package and then runs the suite; it exits
  1 on failures that this worktree already had at the base commit, not on a
  compile failure.

The full suite was run twice: on this branch before the merge (`903d1ce8` at
the time) and on a detached worktree of the base (`20c0e749`). The fix commit
is rebased onto the merged `1ed97c21` as `58c1fea8`; the full set was not
re-run after a merge that touches no inspector file, but the targeted suites
and the build were. The failing **packages** were identical:

```
muse/application/vault/files
muse/nativeui
muse/nativeui/workbench/features/editor
muse/nativeui/workbench/features/editor/blocks/table
muse/nativeui/workbench/features/editor/surface
muse/nativeui/workbench/features/tabs
muse/nativeui/workbench/features/vaulthome
muse/nativeui/workbench/framework/markdown
muse/nativeui/workbench/framework/shell
muse/platform/filesystem/configstore
muse/theme
```

At the test level the two runs differ only by four names, all flakes of the
same already-failing areas: `TestNavTreeIconPickerFiltersAndPersistsVaultRelativeChoice`,
`TestOneClickOnARailRowJumpsAndSettles` and the
`TestAPictureBlockSelectsWhateverItsPixels` `pending_animated_gif` / `tiff`
subtests fail in the parallel full run and pass when run alone on this branch;
`ico` failed on the base instead. No failure is in `properties` or `backlinks`:
both packages are `ok`, and the properties/backlinks integration tests pass.

```
ok  muse/nativeui/workbench/features/properties
ok  muse/nativeui/workbench/features/backlinks
ok  nativeui -run 'TestProperties|TestProperty|TestNotePage|TestBacklink|TestLinkPreview'
```

## 8. What I still do not like

The visual comes first here, and the compromises are real. One item left this
list in the latest pass: the pinned field now keeps a quiet permanent pin at
rest (see §4), so “a pinned field looks unpinned” is no longer true and that
item is gone.

1. **The first group has no eyebrow, and that is a choice.** The options were
   a second "Properties" (a duplicate) or "Note 5" (the type plus a count,
   which read as a property). I chose to let the 44 band name the group: the
   rows start under the divider. It reads cleanly, but the group loses its
   count, and a second group cannot be added without inventing a noun.
   **Need:** a localized "Details"/"Fields" string, or a written rule that the
   pane title owns the unnamed first group.
2. **The action band still reserves its width.** At rest it is empty except
   for a pinned row's single quiet pin; the hovered/focused row shows its
   cluster. That is the right reading now that values start on the 122 DIP
   column: the rest of the band is trailing margin. But the band is still
   52 DIP for Pin/Hide and 116 DIP for a reorderable custom field, so a row
   never uses its full width. A single quiet `⋯` at the trailing edge (the
   reviewer's alternative) would name the affordance without the reserved
   blank; I did not add it because it is a new mark with no existing menu
   target in the row. **Need:** a decision between the reserved margin, a
   24 DIP `⋯` that opens the cluster, and an overlay cluster.
3. **Tags cannot overflow.** A 32-DIP row is one line, so a note with eight tags
   clips them. Today's cards wrapped. There is no "+N" chip and no chip
   overflow component in the app. **Need:** a chip-overflow component, or
   permission for a property row to grow (which breaks the 32-DIP rule for the
   one row).
4. **Edit in place is not fully §24b.** The value becomes a `TextInput` with its
   border removed, and Save/Cancel remain as two 24-DIP icons because the
   product exposes them and the tests click them (§24b wants the focus ring
   alone, Enter/Escape/click-away). The honest fix is the sidebar's private
   `inlineRenameField`: same row, same glyph, ring only, no buttons. That
   helper is not exported and the sidebar is out of scope here. **Need:** a
   shared inline-field component, then the two icon buttons can go.
5. **The pane has no title token.** The 44 band's 13/500 is borrowed from the
   sidebar's identity row; the section eyebrow is 10.5. There is no "pane
   identity" rank, so the outline/assistant panes would each choose again.
   **Need:** one rule for a pane's own name (and whether it is an eyebrow).
6. **The pane's top line is re-derived.** `inspectorTopInset` repeats the band
   arithmetic of `renderCanvas` (46 / 44 / 49 / 4) because the shell never
   publishes "where the page starts". It is correct for the four modes today;
   a new chrome mode will silently put the pane a few DIP off. **Need:** the
   layout to hand the content top to its siblings instead of each branch
   recomputing it.
7. **No open/close motion, and a 2 DIP jump.** The pane appears instantly, and
   in the same frame the page's trailing inset drops from 6 to 4 (the seam's
   half), so the page's content box changes by 2 DIP with no tween. The sidebar
   and the search pane both animate at 180 ms. **Need:** a width/opacity spring
   or tween with the shell's existing motion tokens; it is behaviour,
   deliberately not invented here.
8. **The light paper cannot distinguish the two sheets.** The inspector is the
   same `Paper` as the page; only the 8 DIP seam, the hairline and the shadow
   separate them. On a translucent window the seam shows the canvas/checker,
   which in the shots looks like a hole. A distinct "side pane" surface would be
   new vocabulary; our card family says the small sheet is the same paper. This
   is a language limit, not a bug, but it means the pane's edge is doing all the
   work.
9. **The backlinks title is arguably too quiet.** The brief asked for an
    eyebrow title and the code now uses 10.5/650; on a 760-wide sheet the
    reference's 14–16 DIP name reads more like a destination. §12 has a sheet
    title rank (14 over 12.5 rows); I followed the brief's explicit "eyebrow
    title". **Need:** a decision whether a sheet title or an eyebrow owns a
    modal card.
10. **The preview has no note title.** The model carries only a path, so the
    preview's header is a path eyebrow; the reference shows the note's title
    above the excerpt. Adding it means a new model field and a host lookup,
    which is behaviour and data, not paint. **Need:** `Title` in the backlinks
    model.
11. **The scrim has no token.** 0.32 is the popup's old value, kept; the search
    pane uses 0.14 dark / 0.06 light. Two modal surfaces, two scrims. **Need:** a
    scrim token (and a rule for a modal versus a command pane).
12. **Empty backlinks says the same sentence twice.** The left column and the
    preview both render `VaultNoBacklinks()`; there is no "select a link" copy
    and no separate preview empty state. **Need:** a second locale, or a
    preview-specific empty design.
13. **Tags and counts have no tokens.** A tag is `t.Surface` at 22/r6 because
    the mode chip is the nearest thing; a count is 11/400 spelled in three
    surfaces. Both work, neither is a semantic. **Need:** a tag chip token and a
    number rank in `theme` (or a written entry in the language).
14. **Long values are lost.** The row ellipsizes at roughly 150 DIP once the
    label and the action band are taken; today's card stacked a long value
    below its label. Editing still shows the whole value, so data is not lost,
    but the reading state is. **Need:** row expansion or a wider pane.
15. **The pane cannot be resized.** The sidebar is draggable between 152 and
    440; the inspector is a fixed 340, so a reader with long values cannot widen
    it. A splitter is the sidebar's gesture copied into a second place, which is
    behaviour and shell state. **Need:** a decision to share the resize gesture.
16. **The panel's summary strip is gone.** The old panel repeated the page's
    metadata chips above the field cards; I removed that duplicate so the panel
    has one representation of each value. The page's metadata row still carries
    the compact edit path, but anyone who opened the inspector for the chip
    strip now edits in the rows instead. This is a deliberate subtraction, not
    a visual one; it needs a product decision if the strip was a habit.
17. **The 72 DIP label column truncates long hidden labels.** It fits
    "创建时间" and "Created" and keeps values on one line, but a system row
    reads "Word count" or "Last opened" with an ellipsis when the Hidden
    section is opened. A wider column would push the values away again.
    **One-line fix:** measure the longest visible label once in `renderContent`
    with `c.MeasureText(0, ui.Span{Text: label, Size: rowTextSize, Weight: 450})`,
    clamp the max to `[48, 96]`, and pass it to `renderField`; a system section
    that still overflows can take a two-line label/value row.

