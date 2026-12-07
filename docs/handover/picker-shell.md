# Handover — the picker shell and backlinks

Branch `lab/picker-shell`, worktree
`/Users/zane/Workspace/code/worktrees/muse-picker-shell-20261206`.

## −1. Second pass (2026-12-06, later): the loose ends are closed

- **Wheel**: both directions proven. `TestWheelOverTheListScrollsTheListIsTheMirror`
  wheels over a list row: the list scrolls, the preview keeps its place; the
  existing preview test covers the other side. No `wheelscope` needed — the
  modal scrim already stops the page behind from ever being hit.
- **The parked shot test was finished, not rewritten**: `shots_test.go`
  compiles as parked and renders 8 frames (two sections / narrow / empty /
  beside the search pane, both appearances) into `docs/images/backlinks-picker/`.
  All were looked at: the wash, the narrow captions, the empty states and the
  family resemblance to the search pane all read correctly.
- **Docs updated**: `picker-preview-design.md`'s token section is now the
  settled table (with the 437 list column), the consistency log has the
  round's entry, the backlog ticks what backlinks closed.
- **Integration**: the five backlinks app tests pass, including
  `TestBacklinkListDisplaysAndNavigatesToNestedSource`; both builds pass.
- Still open (deliberate, not loose ends): the search-pane migration, the
  token audit, `Row.Context`'s per-frame reads in narrow mode, and §3.8's
  narrow-mode `打开` label duplication.

## 0. State at stop (2026-12-06, evening)

The round's code is **committed and the tree is clean**: `6b4d8dba` the shell
package, `cb291895` backlinks rebuilt on it, `8e2c45da` its tests (the
divider formula in `view_geometry_test.go` is the shipped one — the list
column's 437 includes its 6 DIP padding, so the seam is
`row.X − PanelPadding + (Width − 2·PanelBorder − Hairline − PreviewWidth)`
= 508 at 900 wide, and that test passes). Verified on this tree:
`go test ./nativeui/workbench/framework/components/picker/
./nativeui/workbench/features/backlinks/` passes, and both builds pass —
`sh scripts/go.sh -C native build ./nativeui/...` and the same with
`MUSE_TAGS=stylelab`. **Not done:** the wheel-containment work is untouched
(`framework/wheelscope` is not on this branch — it lives on `f7e264a5`/the
integration line — so nothing was vendored and no handler was added); the
existing wheel test proves only that a wheel over the preview column moves
the preview and leaves the list alone, **not** that a wheel over the list
scrolls it nor that the page behind does not move, which needs a page
rendered under the popup; no renders exist; `docs/picker-preview-design.md`,
the consistency log and the backlog are **not** updated; and the launched
shot test that was in flight when this round stopped is parked at
`docs/handover/backlink-shots_test.go.txt` (it referenced helpers it never
got, `pickerState` / `newSearchHandle` / `newSearchAction` / `newSearchView`
— finish it against the real API or replace it, but do not restore it as a
`_test.go` until it compiles). Everything below §1 is the pre-stop snapshot
and its "tree is dirty" lines are now stale; read it for the analysis, not
for the state.

## 1. State (as handed over at 18:41; commits since are listed in §0)

- **Last commit: `a0d5ef4b`** ("docs(picker): the preview column, and why
  backlinks is a large picker"). That is the branch point, not work from this
  round.
- **The tree is dirty.** Nothing from this round is committed yet; this
  handover file is the only commit made after `a0d5ef4b` (doc only). The
  working tree holds all of the code below.
- Changed/added:
  - new `native/nativeui/workbench/framework/components/picker/`
    (`picker.go`, `metrics.go`);
  - `native/nativeui/workbench/features/backlinks/` — `content.go`,
    `snippet.go`, `view.go` rewritten; new `quote.go`;
  - tests rewritten: `host_test.go`, `snippet_test.go`,
    `view_geometry_test.go`, `view_selection_test.go`; new
    `view_preview_test.go`;
  - `native/nativeui/app.go` — the backlinks port now returns a
    `backlinksui.Quote`.
- **Compilation, from memory (nothing was run after the last edits):** the
  last `go build ./nativeui/...` passed. After that, the last
  `go test ./nativeui/workbench/features/backlinks/` compiled everything and
  ran; it had three failures (divider x, narrow caption, wheel). Those three
  were then edited but **not recompiled or re-run**: the divider formula and
  the card-left formula in `view_geometry_test.go`, the synthetic quote text
  in `view_preview_test.go`, and nothing on the wheel test yet. Treat the
  tests as *unverified*; production code has not changed since the passing
  build except the `listColumn` wrapper, which was part of that build's test
  run.
- No renders were produced. No docs were updated.

## 2. Done (against the brief)

- [x] **Shell package** `framework/components/picker`.
  - API types: `Row` (`picker.go:42`), `Section` (`:63`), `Action` (`:76`),
    `Preview`/`PreviewCard` (`:84`/`:97`), `Frame` (`:113`), `State` (`:135`).
  - `Render(c, frame, *State) ui.Element` (`picker.go:156`) draws the card:
    `Paper`, `PaperBorder` 1 DIP, `CardRadius` 12, the floating-panel shadow
    `(0,10,28,-5)` at 0.40/0.12, `Clip`.
  - Header band 44 (`theme.ChromeBand`) with eyebrow title + 28/r7 close
    (`renderHeader`, `picker.go:283`).
  - Sections with eyebrow + count (`sectionHeader`, `picker.go:345`), 40 DIP
    rows (`drawRow`, `picker.go:360`), 24/r6 `theme.Slot` indicator tile
    (`picker.go:379`), title 13/500, caption 11 muted, `RowSelected` for the
    selection, no second hover wash.
  - Keycap footer (`renderFooter`, `picker.go:471`), 32 DIP, groups
    `↑↓ / ↵ / Esc` with the surface's verbs, plus the narrow-mode action on
    the right.
  - Optional preview column (`previewColumn`, `picker.go:429`) behind a 1 DIP
    `PaperBorder` hairline (`picker.go:211`); 320 wide; own
    `scroll.QuietScroll` (`picker.go:443`); title 13/600, type/path 11 muted, quote, 44 DIP
    action row at the *bottom of the column*.
- [x] **Sizes.** `metrics.go`: 760 / 686 / 320 / threshold 720 (`:18`,
  `:22`, `:24`, `:27`), row 40 (`:69`), tile 24/r6 (`:74`), panel 12 + 6 +
  row 6, header 44, section 28, footer 32, action row 44, preview padding 12,
  quote 13 @ 1.55, debounce 60 ms (`:140`). `Geometry(windowWidth,
  wantsPreview)` at `metrics.go:165`.
- [x] **Backlinks rebuilt on the shell.**
  - `view.go:19` `Render` keeps the scrim (0.32), centres the card, and
    dismisses on Escape.
  - `view.go:38` `frame` maps the model onto the shell: header, two sections,
    footer verbs, preview.
  - `view.go:83` incoming section (Links to Here), `view.go:124` outgoing
    section (Links in This Note, `Section.Static`: not part of the selection).
  - `view.go:148` preview card: name, `Markdown · path`, quote, `打开`.
  - `quote.go:95` quote rendering; `quote.go:118` the spans.
  - `snippet.go:49` `Quote`; `snippet.go:60` `SnippetQuote` computes the
    readable matched range.
  - Data source unchanged: `app.go:2593` still passes
    `session.BacklinkSources`/`snapshot.Outgoing`; `app.go:2606` now returns
    `backlinksui.Quote`.
- [x] **One selection, keyboard and pointer.** `picker.go:174` arrows call
  `OnSelect`; `picker.go:415` hover calls the same; both use the same
  `Selected` index. `picker.go:187` ↵ calls `OnOpen`.
- [x] **60 ms debounce, first frame immediate.** `State.settle`
  (`picker.go:251`): first frame lands on `Selected`; later moves arm a
  timer and ask for a frame; the preview follows after `Debounce`.
- [x] **Preview scrolls on its own / no wheel leak (code, unverified).** The
  preview is a sibling column with its own `ui.ScrollState` and
  `QuietScroll` (`picker.go:437`); the list is a separate scroll
  (`picker.go:309`). In a modal popup the backdrop covers the page, so the
  only chain under the pointer is the card's. **The wheel still did not move
  the preview in the test harness — see §3.1.**
- [x] **First open shows the first row's preview**: the `!s.ready` branch of
  `settle` (`picker.go:257`) sets `settled` to the selection at once.
- [x] **Narrow behaviour.** `Geometry` drops the preview below 720
  (`metrics.go:165`); `drawRow` swaps the caption for `Row.Context`
  (`picker.go:395`); `renderFooter` puts `Frame.Action` at the footer's right
  when there is no preview (`picker.go:474`); backlinks supplies it at
  `view.go:75`.
- [x] **Every new value from the design's token list has a named constant**
  with a comment in `metrics.go` (panel widths, preview width, seam, quote
  line height/padding, preview title size, debounce, narrow threshold). The
  doc half of item 5 is **not** done.
- [x] **Search pane untouched.** It still uses its own `surface.go` numbers;
  the follow-up is not started.
- [x] **Scrim + click-out.** The old `backdrop.PressedOutside()` could never
  fire (the scrim covers the window, so every press is inside it). Replaced
  with a clickable backdrop (`view.go:25`) and a no-op click on the card
  (`picker.go:201`) so presses on the card's paper do not dismiss. Escape is
  still `backdrop.OverlayShortcut` (`view.go:30`). Tests:
  `host_test.go:81`, `host_test.go:101`.
- [x] **Tests written** (all unverified except as noted in §1):
  - `view_geometry_test.go:18` shell row/tile/radii;
  - `view_geometry_test.go:30` 40 DIP row, paper, tile 24, hairline
    `PaperBorder`, rounded card corner;
  - `view_geometry_test.go:114` preview at 720, dropped at 719/700;
  - `view_selection_test.go:17` `RowSelected`, not accent;
  - `view_selection_test.go:64` hover asks for the row it is over;
  - `view_preview_test.go:28` first frame preview;
  - `view_preview_test.go:43` debounce with the fake clock;
  - `view_preview_test.go:76` wash is `RowSelected`, readable alias range;
  - `view_preview_test.go:109` wheel over preview does not move the list;
  - `view_preview_test.go:164` narrow keeps the match and `打开`;
  - `host_test.go:125` preview action opens the selected note;
  - `snippet_test.go:38`/`:53` quote range.

## 3. Not done (most specific first)

1. **The wheel test / wheel containment is unresolved.** In the shell,
   `state.List.MaxY` and `state.Preview.MaxY` are > 0, but `tester.Wheel` and
   `tester.Scroll` moved neither scroll. A bare root `ui.Scroll` in the same
   package/test binary scrolls correctly (the mygo `TestWheelGlides` pattern
   works), so it is specific to the card's structure or the harness's hit
   chain (modal backdrop + centred card). Two ways forward, in order:
   - try the wheel immediately after `tester.Move` (no `Frame` in between)
     and at a point known to be inside the scroll (the caption's box is
     296 × 13 at `x≈521,y≈183` in a 900 × 700 frame);
   - if that stays dead, put a `HandleInput` on the preview column that
     consumes `InputScroll` and applies `state.Preview.Y = clamp(Y+DY, 0,
     MaxY)` itself. Handlers run before scroll containers, so this is also
     the explicit §24k guarantee and removes the dependency on hit tests.
     It must not be added to the whole panel (it would preempt row/button
     clicks).
2. **Re-run the backlinks tests** after the last edits. Expected remaining
   edits: `view_geometry_test.go` divider (`listWidth` must be
   `Width - 2*PanelBorder - PreviewWidth - Hairline`, *not* minus
   `2*PanelPadding`: the padding is inside the list column; divider at
   `row.X - PanelPadding + listWidth`). Card left is
   `row.X - PanelPadding - PanelBorder`. These fixes are in the file but
   unverified.
3. **Renders — none produced.** Add a `backlinks/shots_test.go` gated by
   `MUSE_BACKLINK_SHOT_DIR` (pattern: `features/editor/blocks/inline/
   picker_shots_test.go`), 2× (`tester.SetScale(2)`), both appearances:
   - two sections + preview, with the quote wash;
   - narrow (700 window) with the caption carrying the match and the footer
     action;
   - one empty section (incoming empty, outgoing rows, preview empty state);
   - beside the search pane: `workspace.NewHandle()` → `Open()` →
     `handle.Render(c, view, nil)` is exported; render it in a second tester
     and stitch the two frames (or draw both in one frame) so the family
     resemblance is visible.
   Then **look at every frame**, both appearances.
4. **Documentation.**
   - `docs/picker-preview-design.md`: replace the `待补的 token` section with
     what the implementation settled on (the table in §4 below), state that
     the actual list column is **437**, not the design's estimated 400
     (content 758 = list 437 + seam 1 + preview 320; panel padding 6 lives
     *inside* the list column, not around the header), and note that the
     search-pane migration is the follow-up.
   - `docs/visual-consistency-log.md`: append one entry at the top
     (发现 / 改 / 留下 / 下一轮).
   - `docs/visual-backlog.md`: tick what this round closed for backlinks
     (the action-row 44, picker padding/row radius, and the scrim literal are
     now named for backlinks; the scrim is still not a `theme` token). Do not
     rewrite unrelated rows.
5. **Commit the code in small pieces** (the brief asks for small commits):
   the shell package first, then backlinks, then tests, then docs.
6. **Verify the app integration.** `nativeui/linkpreview_integration_test.go`
   counts the row label `反向链接：<path>` exactly once per row and clicks the
   row title; both should still hold (the shell sets `Row.Label` to the same
   locale string and the title to `path.Base`). Not run.
7. **Check `app.go` imports.** Removing `Preview: a.previewOptions(library.
   Note{Path: rel})` may leave `library` unused in `app.go`; the last build
   passed, so it is still used elsewhere, but re-check after any further edit.
8. **A11y / label collision.** In narrow mode the footer says `↵ 打开` and
   the action says `打开`; both are text labels, so `tester.Click("Open")`
   finds the hint first. The narrow test clicks by coordinates
   (`view_preview_test.go:190`). Consider giving the action an
   accessible name that says what it opens, or dropping the `↵` verb when
   the action is present.
9. **Cost of the narrow context.** `Row.Context` reads the note for every
   row, every frame in narrow mode. It is lazy (not called in wide mode), but
   a 100-row list in a narrow window will call `session.Document` 100×/frame.
   Cache per frame or only compute visible rows.
10. **Token gaps left as local constants** (fine for this branch, not
    closed): footer height 32, quote size/line-height, preview padding, preview
    title size, action 28/r6/pad 8, section gap 8, shadow alphas, scrim 0.32.
11. **Do not use `ui.WheelScope`.** The local mygo checkout
    (`/Users/zane/Workspace/code/worktrees/mygo-muse`, HEAD `83e5ab59`) has
    it, and `native/go.work` replaces mygo with that checkout, but the
    **pinned** `github.com/wheregrassdreams/mygo v0.10.0-muse.4` does **not**.
    A build with `GOWORK=off` would fail. If the shell later needs a wheel
    boundary without a backdrop, bump the mygo tag first (not possible from
    this branch).

## 4. Decisions taken

### API shape

`picker.Render(c *ui.Context, frame picker.Frame, state *picker.State) ui.Element`
returns the card so the caller places it (backlinks centres it in the scrim).

- `Frame{Header *Header, Sections []Section, Footer Footer, Preview *Preview,
  Height float32, Selected int, OnSelect func(int), OnOpen func(int),
  Action *Action}` — the four regions named by the design plus the shared
  selection and the narrow fallback action.
- `Header{Title, OnClose}`; `Footer{Move, Open, Close}` (verbs only; keys are
  fixed by the family).
- `Section{Eyebrow, Count, Rows []Row, Static bool, Empty func(*ui.Context)}`.
  `Static` marks action rows (outgoing links) outside the selection.
- `Row{Glyph, Thumbnail, Title, Caption, Context func() string, Count,
  Label, OnClick}`. `Context` is lazy so a wide frame does not read every
  note.
- `Preview{For func(index int) PreviewCard, Empty string}`;
  `PreviewCard{Title, Caption, Body func(*ui.Context), Action *Action}`.
  `For` receives the **settled** index; the card's `Action` opens that card,
  so the action and the words agree during the 60 ms settle.
- `Frame.Action` is the selected row's action and is only drawn in the
  footer when the preview column is absent.

### Sizes as shipped (DIP)

| element | value |
| --- | --- |
| card with preview / without | 760 / 686 |
| preview column | 320 |
| preview drop threshold | window < 720 |
| card corner / border | 12 / 1 `PaperBorder` |
| list column padding / row radius | 6 / 6 (concentric) |
| row | 40 (pad 8, gap 8) |
| indicator tile | 24 × 24, r6, `theme.Slot` |
| row title / caption | 13 / 500, 11 muted |
| header | 44 (`theme.ChromeBand`), pad 12 |
| section eyebrow / gap | 28, 8 |
| footer | 32 (keycap 20 + 6/6) |
| preview padding / title / caption | 12 / 13·600 / 11 muted |
| quote | 13 @ 1.55, wash r3 pad 2 |
| action row / action | 44 / 28·r6, pad 8, 13·500 |
| hairline | 1 (`PaperBorder` between columns, `Divider` for bands) |
| debounce | 60 ms |
| shadow | `(0,10,28,-5)`, 0.40 dark / 0.12 light |

The design's 760 was an estimate of 400 + 1 + 320 + padding; the implemented
list is 437 because the 6 DIP padding is inside the list column. The three
named widths (760 / 686 / 320) are exact.

### Selection / debounce

One `Selected` index over non-static rows, shared by arrows and hover. The
shell asks the surface to move it (`OnSelect`); it does not own the value.
`State` keeps `settled`, `pending`, `armed`, `since`, `ready`. First frame:
`settled = Selected` immediately. A move arms a 60 ms timer
(`c.After`); until it fires the preview shows the previous row. When it
fires, `settled = pending` and `Preview.Y = 0`.

### Backlinks: lost vs gained

Lost: the Markdown-rendered excerpt (`notepreview`/`mdoc`, images, headings,
inline formatting) is now a plain quote of the note's lines; the accent band
(11 % accent) is gone; the accent-filled `打开` pill is gone; 32 DIP rows are
gone; the divider between the two lists is gone (8 DIP section gap instead);
the preview title lost its type icon; the fixed 280 DIP list column is gone.

Gained: family 40 DIP rows with the 24/r6 tile, one neutral selection, the
shared keycap footer, a preview that settles instead of flickering, a narrow
fallback that keeps the matched line and the action, and one shell the search
pane can adopt next. Data, dismissal, scrim and opening behaviour are
unchanged; `打开` still opens the incoming source at its offset.

### Dismissal

The old `PressedOutside` was ineffective on a full-window scrim; the card is
now clickable (no-op) and the scrim is clickable (dismiss), which is the
behaviour the brief asks to keep.

## 5. How to verify

```sh
cd /Users/zane/Workspace/code/worktrees/muse-picker-shell-20261206

# focused: shell + backlinks
sh scripts/go.sh -C native test ./nativeui/workbench/framework/components/picker/ \
    ./nativeui/workbench/features/backlinks/ -count=1 -v

# full backlinks file, with the run log
sh scripts/test.sh ./nativeui/workbench/features/backlinks/ -count=1

# full suite (compare the failing set with base a0d5ef4b)
sh scripts/test.sh

# the two builds the brief means
sh scripts/build.sh
GOWORK=off sh scripts/go.sh -C native build ./...   # pinned mygo; no WheelScope here
```

Renders to shoot (2×, both appearances):

```sh
MUSE_BACKLINK_SHOT_DIR=/tmp/backlink-shots \
  sh scripts/go.sh -C native test ./nativeui/workbench/features/backlinks/ \
  -run TestBacklinkShots -count=1
```

Scenes: (1) two sections + preview with a washed quote, first and middle row
selected; (2) 700-wide window, preview dropped, caption carries the match,
footer action; (3) incoming empty + outgoing rows + preview empty state;
(4) beside the search pane (`workspace.NewHandle().Open()` then
`handle.Render`). Also re-shoot the existing app scenes
(`MUSE_SHOT_DIR=... sh scripts/test.sh ./nativeui/ -run TestShots`) because
the backlinks card appears in them, and the small picker
(`MUSE_PICKER_SHOT_DIR=...`) for the family comparison.

## 6. Traps

- **List width is not `Width − 2·border − 2·padding − seam − preview`.**
  The 6 DIP padding is inside the list column. Use
  `Width − 2·border − preview − seam` = 437 at 760. `Find(rowLabel).X` is the
  list *content* edge (77 at 900 wide), so the divider is
  `row.X − PanelPadding + listWidth` (508). The card's left is
  `row.X − PanelPadding − PanelBorder` (70).
- **`Find` on a plain text can return `W:0 H:0`.** Use the row's `Label`
  (`Find(locales.VaultBacklinkSourceLabel(path))`) when you need the row box;
  `Find("n00.md")` gave zero size in the debug.
- **Row 0 is selected.** Sampling "paper" inside it gives `RowSelected` over
  paper. Sample an unselected row for tile/paper geometry.
- **The wheel did not move either scroll inside the shell**, although
  `MaxY` was right and a bare root scroll responded. Do not assume the
  current wheel test is correct; see §3.1. If all else fails, the
  preview-column `HandleInput` fallback is acceptable and guarantees §24k.
- **Do not add `HandleInput` to the whole panel** to hold clicks: handlers
  run before clickable children, so it would swallow every row and button.
  The panel uses `OnClick` (a no-op) instead; rows/buttons stay deeper
  targets.
- **Escape needs an overlay.** `OverlayShortcut` only fires when the content
  is in an `ui.Overlay`; the host test wraps `host.Render` in
  `ui.Overlay` for that reason. The app already puts it in a modal overlay.
- **The label `反向链接：<path>` must appear exactly once per row.** The
  integration test counts it. The shell sets `Row.Label` from
  `locales.VaultBacklinkSourceLabel`; do not change that to the title.
- **`打开` is duplicated in narrow mode** (footer verb + action). Clicking by
  text finds the verb; the test clicks by coordinates. Prefer a unique
  accessible name if you touch it.
- **`SnippetQuote` slices by byte offsets** computed from `len()` of readable
  prefixes/tokens; this is valid only because the boundaries are whole
  substrings. Keep it that way if you change `readable`.
- **`Static` sections do not advance the selection index.** Only non-static
  rows count; outgoing rows are clickable but never previewed.
- **The local mygo HEAD has `WheelScope`; the pinned tag does not.** Tests
  run with `native/go.work` (local fork) by default. A `GOWORK=off` build is
  the committed contract; do not introduce `WheelScope` without a tag bump.
- **The tree is dirty.** If you continue, `git add` the code in small
  commits; the only commit after the base is this handover doc.
- **`view_preview_test.go`'s narrow click is coordinate-based** (`7+660`,
  `110+463` for a 700 × 700 window). If the footer or card height changes,
  update it.
