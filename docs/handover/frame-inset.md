# Handover: the frame inset (branch `lab/frame-inset`)

Written 2026-12-06 after the session was interrupted during the `./nativeui`
package test run. This document is the state of the branch, not a finished
report.

## 1. State

- **Last commit**: `f5f4b50e` — `test(shell): the frame's four sides, one
  source, and the drift guard`. The two code commits are `fedb4323` (the
  refactor) on top of base `1f62d0b4`.
- **Tree**: clean when this document was committed (this doc is the only
  addition after `f5f4b50e`).
- **Pushed**: no. The branch is local only, as instructed.
- **Changed/added files** (all in `native/`):
  - `theme/chrome.go` — `FrameInset()` getter + `SetFrameInset` (the single
    owner, replacing the removed `WindowEdgeInset`), and `CanvasInset` moved
    here from the shell.
  - `nativeui/workbench/framework/components/chrome/chrome.go` — new package:
    the one band constructor (`Frame`, `Spec`, `Row`).
  - `nativeui/workbench/framework/shell/app_layout.go` — the frame value is
    read once per frame; all band call sites go through `chrome.Row`; the
    derived insets are functions; the card's zero-top exception is commented
    once.
  - `nativeui/workbench/features/sidebar/view.go` — outer lead restored to
    `theme.FrameInset() + 4`; title band built by `chrome.Row`; top/bottom rim
    from the frame; `sidebarEdgePad` is now a function.
  - `nativeui/guides.go` — both the grid origin and the band top read
    `theme.FrameInset()`.
  - `nativeui/workbench/features/editor/blocks/inline/suggestions.go` — the
    picker clamp is `theme.FrameInset() + theme.CanvasInset` (a method, read
    live).
  - Updated tests: `shell/panel_test.go`, `sidebar/brand_name_test.go`,
    `sidebar/scrollbar_policy_test.go`, `sidebar/view_test.go`,
    `inline/picker_test.go`.
  - New tests: `shell/frame_inset_test.go`, `nativeui/frame_inset_shots_test.go`.
- **What compiles today (from memory, bleve backend)**:
  - `build ./nativeui/...`, `build ./theme`, `build ./nativeui/workbench/...`:
    passed after the final edits.
  - `build -tags stylelab ./nativeui/...`: passed (guides.go compiles).
  - `test ./nativeui/workbench/framework/shell`: compiled; new three tests
    passed; four pre-existing failures remained (see §5).
  - `test ./nativeui/workbench/features/sidebar`: passed.
  - `test ./nativeui/workbench/features/editor/blocks/inline`: passed
    (including the new clamp test).
  - `test ./nativeui` (whole package): **not known**. It was interrupted. The
    `TestFrameInsetShots` test inside it did pass when run alone.
  - The default Tantivy build (`sh scripts/go.sh`, no `MUSE_SEARCH_BACKEND`)
    was **not** run after the change. Everything above used
    `MUSE_SEARCH_BACKEND=bleve`.

## 2. The plan, as a checklist

The structure being built (analysis §A + §B):

- [x] **One `FrameInset`**: `theme.frameInset` is the only value; `FrameInset()`
      is the only read. Demos/tests can move it with `SetFrameInset`.
- [x] **One chrome band constructor**: `components/chrome.Row` builds all four
      bands. Height is `theme.ChromeBand` (via `chrome.Frame.Band`), the top
      offset is the frame's rim (`chrome.Frame.Rim()`) or the caller's
      placement, and the horizontal air is the band's own.
- [x] **The four bands use it**: sidebar identity row (`brandRow`), sidebar
      title band (`dragRow`), document header wrapper, tab strip (all four
      placements: card/outside, card/inside, flat/outside, flat/inside), plus
      the home band.
- [x] **The zero-top exception is expressed once**: the card branch's
      `cardTopInset = 0` now carries the comment explaining that the band above
      already ends on the frame's floor, so the identity row and the document
      header meet on one line.
- [x] **No child re-derives the correction**: card outer inset, inspector outer
      inset, band top, toggle top and picker clamp read `FrameInset()` / the
      frame value; the shell's derived insets are functions of it.
- [x] **Diagnostics follow**: `guides.go` grid origin and band top read
      `FrameInset()`.
- [x] **The home strip inherits**: the home branch's band now starts at
      `band.Rim()` instead of 0; it is not a special case in the strip.
- [ ] **Docs updated**: `docs/frame-inset-analysis.md` and
      `docs/visual-consistency-log.md` were NOT updated. This is the next
      writing task (see §3).
- [ ] **Decide the sidebar's 2 DIP** (see §3, first item).

## 3. Not done

1. **Decide and, if needed, revert the sidebar's outer lead.**
   - Base rendered the sidebar's first row at **x=4** and its page-side pad at
     **6** (the `Padding` args are effectively swapped relative to the commit
     that introduced them: outer should be `FrameInset + 4 = 6`, page side
     `4`). The panel's own tests (`brandRowWidth = panel - 2*sidebarEdgePad`,
     the scrollbar expectations `width - sidebarEdgePad`) already assume 6 on
     both sides.
   - This branch sets both sides to `sidebarEdgePad()` = `FrameInset + 4` = 6.
     Result: the sidebar's content shifts **2 DIP right** and its rows narrow
     by 2 (right edge unchanged). The seam crop is **byte-identical**; the
     card, tabs, toggle, band and inspector do not move.
   - Consequence: all four nearest surfaces are 6 from the window edge, which
     is what "equal framing" needs, and the base's missing correction is
     exposed.
   - If the reviewer insists on **zero** visual change, change the sidebar root
     back to `Padding(0, sidebarEdgePad(), theme.FrameInset(), 4)` (outer lead
     4, page side 6) and relax the equal-framing test's left expectation (or
     drop the left assertion). The seam's PaneSeam 8 stays unrealised either
     way; see the trap in §4.
2. **Docs**: update `docs/frame-inset-analysis.md` with what it became
   (including the two extra missed sites found: the home strip and the
   sidebar's outer lead), and append a dated entry to
   `docs/visual-consistency-log.md` (newest on top; four sections:
   found / changed / left / next).
3. **Finish verification**: run the full suites and both search backends
   (default Tantivy and bleve), and `sh scripts/test.sh` for the full build.
   Compare the failing set with base (`1f62d0b4`); the known base failures are
   listed in §5.
4. **The three acceptance tests** are written and pass on this branch:
   - `TestTheWindowFrameIsEqualOnEverySide` (`shell/frame_inset_test.go`) —
     **must fail on base `1f62d0b4`**. It does: the base's home strip starts at
     4 instead of 6, the home canvas at 44 instead of 46, and the sidebar's
     outer lead is 4 instead of 6.
   - `TestOneFrameInsetMovesEveryBandAndTheCard` — moves `FrameInset` 2→3 and
     asserts every band, the card's outer edges, the sidebar rows, the toggle
     and the inspector move by 1 DIP with relative distances unchanged.
   - `TestEveryChromeSurfaceReadsTheFrameInset` — the surface table; each
     offset is compared with the frame's expression, never a literal.
   - Plus `TestWindowClampReadsTheFrameTokens` in the inline package, so the
     picker follows a moved value.
5. **Renders**: before/after were produced under `/tmp/frame-shots-before` and
   `/tmp/frame-shots-after` (may be gone). Results in §5; re-run with the
   command in §6 if needed.

## 4. Traps

### Sites that added `WindowEdgeInset` (from the analysis), plus the two found

| Site | Now |
| --- | --- |
| Card row right/bottom | `CanvasInset + band.Inset` (one expression) |
| Tab row top (strip outside the card) | `band.Rim()` through `chrome.Row` |
| Inspector right/bottom | `CanvasInset + band.Inset` |
| Sidebar top/bottom | frame rim in the root padding; the title band's top is `band.Rim()` |
| Panel toggle top | `band.Inset + band.Band/2 - size/2` |
| Picker window clamp | `theme.FrameInset() + theme.CanvasInset` |
| Guides origin / band top | `theme.FrameInset()` |
| **Home tab strip (missed at base)** | `band.Rim()` in the home branch; the home canvas moves from 44 to 46 |
| **Sidebar outer lead (missed at base)** | `sidebarEdgePad()` = `FrameInset + 4`; rows move 2 DIP right (see §3) |

### The deliberate zero

- Card branch, strip outside the card: `cardTopInset = 0`. The band above
  already ends on `FrameInset + ChromeBand`; the card must start there so the
  sidebar's identity row and the document header are one seam. The comment is
  on that line. Do not "fix" it by adding `CanvasInset`.
- The flat sheet is the other exception, expressed as "it is the window's own
  material and reaches its edge": the flat branches pass `Top: 0` to the band
  and keep the page flush (no rim). The cardless home canvas is flush at the
  right/bottom too; only its top band carries the rim.

### What moves when `FrameInset` changes (and what does not)

- Moves: all four band tops, the card's right/bottom outline, the sidebar's
  outer lead and rows, the toggle's top, the inspector's right/bottom/top, the
  picker clamp, guides.
- Does **not** move: the card's top with the tabs inside the card (it stays
  `CanvasInset`, by design — the card's own margin), the seam widths
  (`PaneSeam`), the card's left/seat, the strip's column inside the canvas.
- Derived values are functions now (`sidebarRowContentInset`,
  `panelToggleInset`, `cardContentInset`, `collapsedHeaderInset`); if you turn
  one back into a `const` the value stops following.

### Sidebar / seam arithmetic

- `sidebarRowContentInset()` = `FrameInset + 4 + 8` = 14. It assumes the
  sidebar's **page-side** pad stays 6. That is what keeps the toggle's open x
  and the row content column unchanged. If the seam is ever made really 8
  (page-side pad 4), this must become 12 and the toggle moves 2 — and the
  scrollbar formula (`TrackWidth - sidebarEdgePad`) and `brandRowWidth`
  (`panel - 2*sidebarEdgePad`) need the same review.
- `brandRowWidth` now matches the real content width (both 236 at panel 248).
- `chrome.Row` deliberately does **not** call `FillWidth`: the brand row's
  `Margin(0, -2, 0, 0)` bleed depends on the row stretching with its margin.
  Call sites that need an explicit fill chain `.FillWidth()` (the tab strips and
  the header wrapper do).

### Other

- `theme.WindowEdgeInset` no longer exists. Any unmerged branch or tool still
  naming it will not compile.
- `SetFrameInset` is process-global; every test that calls it must restore 2
  with `defer` (the new tests do).
- The pane seam between the sidebar rows and the card still renders **10** DIP
  (6 + 4), not the `PaneSeam` 8: the base swaps the sidebar's outer/page pads.
  This branch did **not** change the page-side pad, so the 10 is unchanged; the
  docs claim 8. Report it, don't "fix" it silently.

## 5. What was run, and what it showed

Bleve backend, affected packages, compared against base `1f62d0b4`:

- `shell`: new tests pass. Remaining failures are exactly the base's:
  - `TestPanelResizeHandleDoesNotAddCanvasGap` (expects canvas x 257, gets 253)
  - `TestCollapsedHeaderInsetsTabsNotTheCard` (same 257/253)
  - `TestPanelTogglePlacementAndFold` (expects `panelToggleInset` 4, gets 1)
  - `TestPanelToggleHoverInkStepsUp` (hover ink 255 vs ~217)
  - Base also failed `TestTabStripKeepsItsLineAcrossHomeAndCard` and
    `TestTabStripKeepsItsBoxAcrossEveryCanvasStyle/card-tabs-outside`; both now
    pass because the home strip inherits the rim.
- `sidebar`: pass (the tests already assumed 6 on the right; the left is not
  asserted there).
- `inline`: pass.
- `tabs` and `theme`: pre-existing failures identical at base (tab plus
  overflow placement; dark ink floors and the markdown palette).
- `./nativeui`: interrupted; unknown. `TestFrameInsetShots` passed alone.

Renders (same scene file copied to a base checkout):

| scene | pixels differing | where |
| --- | --- | --- |
| editor tabs-outside, inspector, tabs-inside, flat (both appearances) | ~0.30% | only x 4..84.5 DIP, y 62..889 — the sidebar's content shifted right 2 DIP |
| seam crop | **0.00% (byte-identical)** | the sidebar/card gap, brand actions and card edge did not move |
| home tabs-outside | ~1.7–1.9% | the strip and the whole overview move 2 DIP down (the intended band fix) plus the sidebar shift |

The equal-framing measurement on base (same probe, base's
`appearance.WindowEdgeInset` substituted for `FrameInset()`):

```
left (sidebar row) 4.0, want 6.0   (all three sizes)
home sidebar row left 4.0, want 6.0
home strip top 4.0, want 6.0
home canvas top 44.0, want 46.0
```

## 6. How to verify

From the repo root (`native/` for the go commands):

```sh
# The three measurements.
cd native
MUSE_SEARCH_BACKEND=bleve sh ../scripts/go.sh -C . test \
  ./nativeui/workbench/framework/shell \
  -run 'TestTheWindowFrame|TestOneFrameInset|TestEveryChrome' -count=1 -v

# The band constructor compiles under the style-lab tag too.
MUSE_SEARCH_BACKEND=bleve sh ../scripts/go.sh -C . build -tags stylelab ./nativeui/...

# Re-render the six scenes, both appearances.
rm -rf /tmp/frame-shots-after
MUSE_FRAME_INSET_DIR=/tmp/frame-shots-after MUSE_SEARCH_BACKEND=bleve \
  sh ../scripts/go.sh -C . test ./nativeui -run '^TestFrameInsetShots$' -count=1
```

Base images: `go.work`/`native/go.work` are untracked, so a plain
`git archive 1f62d0b4` checkout needs them copied in; then copy
`native/nativeui/frame_inset_shots_test.go` into the base tree and run the same
command. `tools/shots/shots.sh` can do the worktree wiring, but this scene file is
the frame-specific one (the stock shots use tabs-inside).

Pixel comparison: `GOWORK=off go build -o /tmp/shotsdiff ./scripts/shotsdiff.go`
gives the per-scene percentage; a per-pixel bounding box needs a small
`image/png` decoder (one was used ad hoc, not committed).

Full suite (when the tree is stable):

```sh
sh scripts/test.sh                     # default Tantivy, full build + tests
MUSE_SEARCH_BACKEND=bleve sh scripts/test.sh   # pure-Go backend
```
