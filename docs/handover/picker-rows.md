# Handover · `lab/picker-rows` — the capped picker stops cutting its last row

Written 2026-12-06 on `lab/picker-rows` in
`/Users/zane/Workspace/code/worktrees/muse-picker-rows-20261206`.
Base: `lab/inset-scale` @ `14631cc8` (`docs(backlog): a capped picker cuts its
last row in half`). Nothing is pushed.

## 1. State

| | |
| --- | --- |
| Branch | `lab/picker-rows`, based on `14631cc8` |
| Commits on top | `fix(picker): a capped list keeps whole rows` + `docs(handover): picker-rows` |
| Tree | clean after those two commits |
| Builds | `sh scripts/test.sh` (full) **built every package** before its test phase; the run then went on to tests and was interrupted on handover. No build error was seen. |
| Focused tests | `sh scripts/test.sh ./nativeui/workbench/features/editor/blocks/inline -count=1` → **PASSED** (last run 18:18:50). |
| Full suite | **Not compared against base.** One failure was seen in the interrupted run: `muse/application/vault/files TestFileUseCasesOwnCatalogPathResolution`. It looks unrelated to the picker and was not checked at base, so treat "fail set matches base" as **unproven**. |
| Signed app build | `sh scripts/build.sh` was **not** run. |
| Renders | `native/.mygo/picker-shots-final/` (git-ignored) holds `short-page-{dark,light}.png` and `short-page-compare-{dark,light}.png`; the before frames are in `native/.mygo/picker-shots-before/short-page-{dark,light}.png` |

Changed files:

- `native/nativeui/workbench/features/editor/blocks/inline/suggestions.go` — the
  fix: `snappedHeight`, the cap branch in `Bounds`, doc comment.
- `.../inline/picker_test.go` — three new tests (see §3).
- `docs/picker-family.md` — `Bounds` pseudo-code + a paragraph on row snapping,
  a row in the measured-values table, test names.
- `docs/visual-language.md` — §24i rule 3 and §24l rule 3 now say the capped
  height lands on a row boundary and the remainder belongs to the page.
- `docs/visual-consistency-log.md` — one appended line inside the picker
  round-3 entry (the entry itself was not rewritten).
- `docs/visual-backlog.md` — the "补全被压高度时切半行" row is ticked (✅) with
  the fix note.
- this file.

## 2. The fix

Owned by `inline.snappedHeight` (`suggestions.go`) and one branch in
`inline.Bounds`.

```
fixed  = 2·border + 2·padding                 (the bare panel's fixed cost, 14)
space  = min(the chosen side's room, windowBottom − windowTop)
n      = floor((space − fixed) / rowH)        rowH = 40
height = fixed + n·rowH                       n ≥ 1, n ≤ list row count
```

- Applied only when the panel is capped (`height < natural`). At natural height
  nothing changes.
- The **near edge does not move**: below the line the panel's top stays at
  `lineBottom + 4`; above the line its **bottom** stays at `lineTop − 4`. So
  snapping only pulls the **far** edge inward, never towards the anchor. This
  is why a flipped-above panel keeps the row at the trigger side whole: the
  bottom edge is the row boundary and the window can only clip the top.
- **Hint footer**: stays dropped whenever the panel is capped. `hintVisible`
  requires `panelH ≥ fixed + dividerBlock + hintH + rows·rowH`, and the snapped
  height is measured from the bare panel, so a capped panel can never satisfy
  it. Every DIP of the cap goes to a row; the footer returns as soon as the
  whole list fits.
- **Remainder**: `space − height` is left as page. The panel is not grown to
  the window's inner edge — that would just put the half row at the far edge.
- **Degenerate case** (`n = 0`, no whole row on the chosen side): the old
  behaviour is kept verbatim — `height = min(height, bare)`, then the
  `height < minPanelHeight()` branch raises it to `minPanelHeight` (54) and lets
  the window clip the far edge while the trigger line stays visible. Both sides
  are under one row there by construction (`room` is the larger side), so this
  is the documented physical limit, not a bug.
- `listHeight`/`HitTest` need no change: they derive the list height from the
  panel height, which now always ends on a row boundary.

Short-page scene, as rendered by `picker_shots_test.go` (`900 × 420` DIP at 2×,
anchor `y = 150`): line bottom 186 → panel top 190; surface 224;
`n = floor((224 − 14) / 40) = 5`; height `14 + 200 = 214`; panel ends at 404,
10 DIP of page (and shadow) above the window's inner bottom 414. Before the
fix the height was 224 and the list was 210 = 5.25 rows, so "Day two" was sliced
at 410.

## 3. Not done

Written and passing in the focused package (re-check them if the branch is
rebuilt):

- `TestCappedHeightEndsOnARowBoundary` — free spaces of **1.2×, 1.9× and 2.5×**
  a row (62 / 90 / 114 DIP of side room) → heights 54 / 54 / 94, `n = 1 / 1 / 2`;
  asserts `listHeight == n·rowH`, footer dropped, panel starts at the line's
  edge, remainder 8 / 36 / 20 DIP left to the page.
- `TestCappedPanelRendersWholeRows` — 2× render, dark + light: the last whole
  row's wash reaches the list's bottom edge, the padding under it is paper, the
  trigger line's pixels are page (canvas), the snapped-off band is not panel
  paper. Needs `frame.opened` set back one hour, or the 120 ms fade renders
  nothing (this bit the first draft).
- `TestCappedPanelAboveKeepsTheNearestEdge` — flipped above: bottom edge is
  `lineTop − 4`, height is `fixed + n·rowH`, list bottom is a row boundary, the
  far edge stays inside the window.

Renders: `native/.mygo/picker-shots-final/short-page-compare-{dark,light}.png`
are before | after at 2× (left = old frame from the same branch with the fix
stashed; seam `#6a6a6a`). Regenerating the "before" side needs the fix stashed;
the composer was a throwaway `go run` of a ~40-line stdlib program (copy
`image/png`, side by side) and is gone.

Still open for the next person:

- full-suite **fail-set comparison against base** (`git stash` → run → pop);
- `sh scripts/build.sh` (signed app) and a launch check;
- decide whether the rendered evidence should live in the repo or only in the
  PR description (`.mygo/` is ignored);
- docs review: the log line and backlog tick are written, but nobody has
  re-read them in the rendered context.

## 4. Traps

- **`listHeight`/`hintVisible` are height-derived, not cap-derived.** They
  follow `panelH`, so the snap is invisible to them — that is the point. Do not
  "fix" them to take the cap; `HitTest`, the scroller height and the footer all
  read them.
- **Degenerate one-row case**: `n = 0` must fall through to the old
  `min(height, bare)` path; snapping to zero rows, or padding to `minPanelHeight`
  *upwards* from the panel's near edge, would cover the trigger line. The
  window clipping the far edge is the intended outcome (§24l exception).
- **Float truncation**: `int((space − fixed) / rowH)` can drop a row when
  `space` is a hair under a multiple (insets are sums of floats). Do not add a
  fudge DIP to the panel to hide it; the remainder is the page's.
- **Wheel and scroll**: the fix aligns the panel's *viewport*, not the scroll
  offset. `scroll.QuietScroll` + `runtime.scroll` still move by wheel pixels, so
  rows are cut **while** a wheel gesture is in flight — expected. The static
  scrolled scene only looks whole because `ScrollIntoView` (as-little-as-shows)
  lands on `k·40`. If a static scrolled frame must also be whole, snap
  `scroll.Y` and re-check the indicator window and `ScrollIntoView`.
- **Input ownership**: the panel and rows dispatch `ActionPointerMoved` from
  `InputPointerMove`; a wheel must not be turned into a claim, and §24k says the
  wheel belongs to the list even when it cannot scroll (never to the page).
  The new tests call `ApplyAction` directly, so they do not exercise the claim.
- **`ui.Overlay` + fade**: any new render test must set `frame.opened` in the
  past (`time.Now().Add(-time.Hour)`), otherwise the tester draws nothing and
  every pixel reads as canvas.

## 5. How to verify

```sh
cd /Users/zane/Workspace/code/worktrees/muse-picker-rows-20261206

# focused, fast
sh scripts/test.sh ./nativeui/workbench/features/editor/blocks/inline -count=1
sh scripts/test.sh ./nativeui/workbench/features/editor/blocks/inline \
  -count=1 -run 'Capped|ShortSpace|Bounds|NeitherSide' -v

# the short-page scene + every acceptance shot, 2×, dark and light
MUSE_PICKER_SHOT_DIR=$PWD/native/.mygo/picker-shots-final \
  sh scripts/test.sh ./nativeui/workbench/features/editor/blocks/inline \
  -count=1 -run TestPickerShots

# whole repo, then the same at base for the fail set
sh scripts/test.sh
git stash && sh scripts/test.sh; git stash pop
```

The scene lives in `picker_shots_test.go` (`short-page`: viewport `900 × 420`,
`anchorY: 150`, eight rows, selected 3) and is also the regression the user
reported. Expected: panel top 190, bottom 404, five whole rows, last row
"Design Notes", 10 DIP of page beneath the card; the old frame slice "Day two"
at the window edge.
