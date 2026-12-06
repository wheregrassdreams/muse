# Search pane, AnyType frame

Branch `lab/search-anytype`, 2026-12-06. The surface only: the search engine,
`domainsearch.Hit`, the application workflow and the ranking are untouched.
The frame is measured from the AnyType reference (2122×1596, 2×) and from the
old Muse pane (1984×1364, 1.4×), both read at 1:1.

The reference resolves to **686 × 640 DIP, radius 16**, at 2×. Its bands are a
55 DIP field, a 43 DIP filter strip, a 36 DIP section header, 55 DIP rows and a
39 DIP footer. The whole design is one wide sheet of paper over the page, not a
dialog with a title bar: every row is a line in the same sheet, and the sheet
is cut off by the pane's own rounded edge.

## What changed

- **The field row** is now the reference's: magnifier, vault chip (thumbnail,
  name, round close), the two-ink placeholder (`Search · / to filter…`), a
  clear button when the query is not empty, and the two real mode chips
  (`全文` / `字面量`) at the far right. The mode chips are an option on the
  query, not a filter on the result set.
- **The filter strip** below the field is a real filter: the scopes present in
  the rows the engine returned (the vault root is "All"). Clicking a chip
  narrows the visible rows; it never reruns the query.
- **The section header** carries the count (or "Recently opened" for recents,
  or "Searching…" while busy) on the left and a real sort control on the right:
  relevance/recency by default, title on click.
- **Rows** are the reference's two-line rows: a 40 DIP media slot holding the
  type glyph, a 14 DIP semibold title, an 11 DIP type caption. The row under
  the keyboard selection carries `theme.RowSelected`; the hovered row carries
  `theme.RowHover`; they never stack. The row's path and snippet are no longer
  drawn (they remain in `Result`).
- **The footer** is keycaps, not a sentence: `↑ ↓` navigate, `Ctrl N/P`
  select, `↵` open, `Esc` close.
- **Motion** is a paint transform, not a layout animation: the pane arrives
  from 0.98 scale at 72 % opacity over 180 ms and leaves to 0.98 at 0 over
  170 ms, both cubic ease-out. It never grows from zero, and the input keeps
  its identity and its focus throughout.

## Measurement table (DIP)

| Element | Reference | Ours | Note |
| --- | ---: | ---: | --- |
| Pane width | 686 | 686 | `.Width(686)` |
| Pane height | 640 | 640 | `.Height(640)` |
| Pane radius | 16 | 16 | |
| Pane border | 1 | 1 | `theme.PaperBorder`: 9 % white dark / 7 % black light vs the reference's ~10 % white |
| Field row | 55 | 56 | rounded to the app's even row unit |
| Field content inset | 22.5 | 24 | the app's 24 DIP gutter |
| Magnifier | 16 | 16 | |
| Vault chip | 111 × 23, radius 11.5 | ~111 × 24, radius 12 | width follows the name |
| Vault chip close | 18 round | 18 round | |
| Filter strip | 43 | 44 | |
| Filter label | 13 | 13 | text left 31.5 vs 32 |
| Filter chip hit | text only | 28 high, radius 7 | no resting fill; state in ink and weight |
| Section header | 36 | 36 | |
| Section label | ~11.5 muted, left 26 | 10.5 / 650 `theme.Eyebrow`, left 22 | the app's eyebrow (§11), set to the slot's edge |
| Sort control | ~24 | 24, radius 6, 11.5 | |
| Row height | 55 | 56 | |
| Row inset | 10 | 10 | selection width 666 vs ~665 |
| Row radius | 10 | 10 | |
| Row padding | ~11.5 | 12 | |
| Media slot | 39 × 40, radius ~10 | 40 × 40, radius 10 | the reference's tile is #222 on #171717, the same value as its selected-row wash; ours is `RowSelected`, so it merges on the selected row exactly as the reference's does |
| Title | ~15 / 600, text at 73.5 | 14 / 600, text at 74 | 14 is the row-title step above the 13 DIP body |
| Caption | ~11 | 11 | |
| Footer | 39 | 40 | |
| Keycap | 19 high, radius 4 | 20 high, radius 4 | |
| Keycap glyph | ~11 | 10.5 / 600 | |
| Selected row | #222 on #181818 (~4.3 % white) | `RowSelected` 4.2 % white | #2a2a2a over #202020 |
| Pane fill | #181818 on #141414 | `theme.Paper` #202020 on Canvas #1e1e1e | the app's floating paper (§1) |

The pane's fixed bands sum to 179 DIP including three 1 DIP dividers, leaving
461 DIP for the list: eight 56 DIP rows and 13 DIP of air. The reference holds
eight 55 DIP rows and about 20 DIP of air.

## Token gaps

Every element below borrowed the nearest existing token. None invented a new
one; the last column says whether the app should grow one.

| Element | Reference | Ours | Add a token? |
| --- | --- | --- | --- |
| Keycap | 19 high, radius 4, #222 on #181818 | 20 high, radius 4, `theme.Surface` on `theme.Paper` | Not yet. One surface draws keys; the command palette would be the second. Then `theme.Keycap` is worth it. |
| Vault chip | 23 high, pill, 20 px vault thumbnail, 18 px close | 24 high, `theme.Surface`, 18 px `theme.Slot` tile + 11 px Library mark, `theme.SurfacePressed` close | No chip token needed. A real per-vault image would need a `View.VaultIcon`; the model has none. |
| Filter chip | text-only 13, no pill | 28 high, radius 7, no resting fill, `RowHover` on hover | No. It is a row-scale control, not a new surface. |
| Section eyebrow + sort | ~11.5 muted left, ~12 white right | `theme.Eyebrow` 10.5/650 left; 11.5 `theme.Text` right in a 24 DIP button | No. Eyebrow is the sidebar's token (§11), reused. |
| Type glyph | ~20, filled, ~22 % white in dark | 20, Lucide outline, `theme.SidebarIconQuiet` (52 % white) | **Yes, eventually.** The icon ladder has no decorative rank between "quiet" (52 %) and nothing. A `theme.IconDecorative` at ~28 % white / 30 % black would match the reference's watermark. Until a second surface needs it, the nearest token is used and the glyph reads louder than the reference. |
| Row media slot | 39 × 40, radius ~10; a filled tile, #222 on #171717 | 40 × 40, radius 10, `theme.RowSelected` on unselected rows; the selected row's tile merges | The tile is the reference's *selection wash*, not its recess. `theme.Slot` (#262626) is only +6 on our #202020 paper and disappeared at 32 DIP. Use `RowSelected`; add a `RowTile` token if a second surface needs the same tile. |
| Footer quiet label | ~11, near-white in the reference | 10.5 `theme.TextMuted` | No. The brief asks for quiet ink; TextMuted is the text floor. |
| Mode chip | none in the reference | 22 high, radius 6, 11 / 500–600, active `RowSelected` | No. It is a chip, not a filter tab. |
| Pane fill / border | #181818 / 10 % white | `theme.Paper` / `theme.PaperBorder` | No. §1's paper is the floating sheet. |
| Backdrop | none or very slight | 14 % black dark / 6 % black light | No. The modal scrim at a whisper; the page stays readable. |
| Scrollbar | hidden at rest | the app's indicator | No. |

## Missing icons

The bundled Lucide 1.72 catalog has every mark the reference uses. What is
missing is a named `componenticons` accessor and, more importantly, a **type**
on the hit to choose one:

| Reference type | Lucide id | Solar table | Drawn? |
| --- | --- | --- | --- |
| Media / image | `image` | not mapped; add `gallery-bold` | **Yes**, for image paths (`componenticons.Image`) |
| Page | `file` | not mapped; add `document-bold` | No (not a file type this model can return) |
| Note | `file-text` | mapped to Solar `file-text` | **Yes**, `componenticons.Note` (the common case) |
| Task | `list-checks` | not mapped; add `checklist-bold` | No |
| Collection | `files` | mapped to Solar `files` | No |
| Bookmark | `bookmark` | not mapped; add `bookmark-bold` | No |
| Document | `file-text` | mapped to Solar `file-text` | Fallback `componenticons.File` |
| Filter affordance | `list-filter` | not mapped; add `filter-list-bold` | No; the reference's chips are text-only and no filter menu exists |
| Sort arrow | none (a text `→`) | — | Drawn as text |

Only the three accessors already in `componenticons` are drawn (`Image`,
`Note`, `File`). No new icon accessor was registered, because registering a
glyph this surface cannot choose would be dead code. If the hit model later
carries a kind, add `Page`, `Task`, `Collection`, `Bookmark` and `Document`
accessors then.

## Motion

| | Open | Close |
| --- | --- | --- |
| Duration | 180 ms | 170 ms |
| Easing | cubic ease-out | cubic ease-out |
| Scale | 0.98 → 1 | 1 → 0.98 |
| Opacity | 0.72 → 1 | 1 → 0 |
| Backdrop | 0 → 14 % / 6 % | 14 % / 6 % → 0 |
| Motion type | paint transform, origin centre | paint transform, origin centre |

Why these endpoints: the first frame is already a **visible** sheet at 72 %
and 0.98, so the surface arrives rather than being switched on. The close ends
at opacity 0 (a clean departure) and scale 0.98 (it does not shrink to a
point); its first frame is 1/1, so neither motion starts from zero. Both are
`Element.Scale` + `Element.Opacity`, which do not relayout the text input:
the caret and the keyboard focus are unaffected. `ReduceMotion` settles both
at once.

The backdrop is tied to the same visibility, so the page dims as the sheet
arrives and returns as it leaves. This is why it reads as a surface over the
page instead of a modal appearing.

## Shortcuts

The footer keeps only what the app really does. The reference's own actions
are listed so the difference is a decision, not an omission.

| Reference | Ours | Why |
| --- | --- | --- |
| `↑ ↓` navigate | `↑ ↓` navigate | same |
| `Tab` / `→` refine search | — | there is no refine mode or query grammar |
| `Esc` close | `Esc` close | same |
| `⇧ + ⌥` filters | — | there is no filter palette; the scopes are clickable chips |
| `⌘ + L` copy link | — | the surface has no copy-link action |
| — | `Ctrl N/P` select | the app's existing chord, kept |
| — | `↵` open | the app's existing chord, kept |

The reference's `/ to filter…` placeholder is kept for the frame's sake, but
`/` is **not wired** in this pass: there is no filter menu to open, and
intercepting `/` would break queries that contain a path. The strip is the
real filter. Either wire a filter popover later or soften the hint to
`· filter…`; it is recorded here as a known dead affordance, not a shortcut.

## What is intentionally different

- **Type chips vs folder scopes.** The engine returns Markdown notes only, and
  `domainsearch.Hit` has no object type, so AnyType's 媒体 / Pages / Notes / …
  chips have no data behind them. The strip filters by the first-level folder
  the hits actually come from. Same geometry, same interaction, honest labels.
- **File type captions.** Rows say `Markdown` / `Image` / `File`, the app's
  real file types, not `Page` / `Collection` / `Bookmark`.
- **Relevance, not "Recently created".** The right-hand control says
  `→ 相关度` (or `→ 最近` for recents) because that is the order the engine
  produces. It toggles to `→ 标题`.
- **No date group headers.** The reference groups rows by month. Our list is
  one relevance-ranked section; inserting folder/date groups would reorder the
  hits, which the surface must not do.
- **No trailing search button on a row.** The reference's first row has a
  round magnifier at its right edge. It has no action here.
- **No snippets or paths in rows.** The reference has two lines; the model
  still carries `Snippet` and `PathLabel` for a future "show context" action.
- **Mode chips exist.** AnyType has no literal mode; ours does, and a literal
  match is a real diagnostic. They sit at the field's right as two **quieter**
  chips: 22 DIP high, radius 6, 11 DIP type, active fill `theme.RowSelected`
  (4.2 % white dark / 3.2 % black light), inactive text-only. The filter chips
  are 28 DIP high, radius 7, 13 DIP type, with **no resting fill at all** and
  their state carried by ink and weight. So the two are not the same family:
  the mode chips are a smaller, fainter sibling. That is what it looks like,
  not what it should look like.

## Self-review

Every frame was rendered at 2× (2800×1800, 1400×900 window) in both
appearances and read beside the reference.

1. **The first long-title scene did not truncate** — the fixture title fit the
   row. The fixture is now longer and the ellipsis is visible at the right
   edge; the title's right edge stops at the row's 8 DIP padding.
2. **The mode chip read as a filter chip** — at `SidebarSelected` (10 % white)
   its pill was louder than the filter strip's active label. It now uses
   `RowSelected` (4.2 % white), the same wash as a selected row, and is 6 DIP
   shorter and 2 DIP smaller in type than a filter chip.
3. **The empty state said "最近" twice** (section left, sort right). The left
   is now `最近打开` / "Recently opened"; the right stays `→ 最近`.
4. **The media slot was not drawn, its size was wrong, and the header had a
   third edge.** Measured the reference's slot at **39 × 40 DIP, radius ~10**
   from the pixel fill (not 32), its tile #222 on #171717 — the same value as
   its selected-row wash — and its title at 73.5 DIP. Ours is now a 40 × 40
   `RowSelected` tile with a 10 DIP radius; the row inset 10, pad 12, slot 40
   and gap 12 put the title at 74. The selected row's tile is skipped, so it
   merges with the selection wash exactly as the reference's selected row does.
   The section header is inset to 22, the slot's own left edge, so the content
   column now has two edges — slot/header 22, title 74 — instead of three. The
   rendered title ink starts at 75.5; the header ink at 23.5.
   **Row separation:** the reference has no hairline and no row-surface change;
   the pixel between two rows is #171717 continuously (measured at x=1700,
   y=502–510). What separates rows is the 40 DIP filled tile in every row and,
   between groups, the date header. We now draw the tile; we have no dates, so
   within one section the tile rhythm is the separation. No line was invented.
5. **The type glyph is brighter than the reference.** This is the one visible
   difference kept on purpose: the app's quietest icon token is 52 % white,
   and going below it would invent a decorative rank the icon ladder does not
   have. The token table recommends adding one if the glyph repeats.
6. **The vault chip uses a library glyph, not a vault image.** There is no
   per-vault image in the model; the slot and the mark are the nearest
   material.
7. **The field's hint is painted only while the field is empty and
   unfocused.** A native placeholder has one ink; the reference has two. The
   two-ink hint is a paint layer that ignores input, and the input remains the
   click target. While the field has focus it is not drawn at all: the layer is
   a later sibling of the input, so painting it there would cover the caret and
   an input method's composition, and the field would read as unfocused on its
   first frame. A focused empty field is only its blinking caret, as one being
   typed into.
8. **The section label is 10.5 DIP**, not the reference's ~11.5. That is the
   app's eyebrow token, reused rather than invented (§11).
9. **The footer labels are quiet ink** (`TextMuted`), as the brief asks, while
   the reference's are near-white. The label is a hint, not a row.
10. **The reference's date groups, trailing row button, and three extra
    shortcut groups are absent.** Each has no data or action here; they are
    listed above instead of being drawn as decoration.
11. **An image row's slot carries its own picture.** The 40 DIP tile is the
    icon slot, so the picture is cover-cropped square to the whole slot (the
    same `thumbnail` component the sidebar and tabs use), with the sidebar's
    0.5 DIP `PaperBorder` hairline and the slot's 10 DIP corner. A loading or
    failed picture keeps the Image glyph on the tile, so nothing flickers; a
    Markdown row keeps the Note glyph and never asks the store. The pane asks
    only while it is on screen, and asking never decodes on the paint path.

The frame's numbers and the motion's endpoints are pinned by tests in the
package: `TestSurfaceGeometry`, `TestKeycapRendering`,
`TestKeyboardMovesSelection`, `TestSurfaceMotionEndpoints`,
`TestSurfaceCloseStaysVisibleUntilTheEnd` and
`TestTheFieldTakesTheCaretOnTheFirstFrame`. The renders come from
`TestSearchShots` (set `MUSE_SEARCH_SHOT_DIR`); the fourteen acceptance frames
are under `out/search-anytype/` after a run.
