# Handover: right sidebar toggle (`lab/right-toggle`)

Exploration branch, based on `lab/inset-scale` HEAD `a0d5ef4b`. **Do not push.**
The task was to try a right-hand mirror of the left panel toggle, produce two
candidate placements, and compare them with renders. The session was interrupted
before the renders and the remaining tests were written.

## 1. State

- Base: `a0d5ef4b` (docs(picker): the preview column, and why backlinks is a
  large picker).
- Code snapshot: `22ef0d55` (`wip(shell): inspector toggle, mirrored mark and
  two placements`). This handover is the next commit.
- Tree is clean after this commit. Nothing is pushed.
- **Compiles** (last run before the handover): `go test ./nativeui -run '^$'`
  passed, so the app package and its test binary built; the shell test package
  also compiled and ran. The icons package passed, including the new mirror
  test. The shell suite has the same baseline failures as before this branch,
  plus **one new red test** described below.
- **One new red test**: `TestTitleBandToggleReservesTheStripTrailingEdge`
  (in `nativeui/workbench/framework/shell/right_toggle_test.go`). The test is
  wrong, not the production reserve: it finds an `Absolute().Right(0)` marker,
  which is measured against the row's outer box, so both placements return the
  same edge (measured 993 px at width 1000). Fix the test by putting the marker
  in the row's flow (a trailing child) or by asserting the row padding itself.
  The production reserve is `stripRight += panelToggleSize` in `renderCanvas`.
- Known baseline failures (present before this branch; do not "fix" as part of
  this exploration): shell `TestPanelResizeHandleDoesNotAddCanvasGap`,
  `TestCollapsedHeaderInsetsTabsNotTheCard`,
  `TestPanelTogglePlacementAndFold`, `TestPanelToggleHoverInkStepsUp`,
  `TestTabStripKeepsItsLineAcrossHomeAndCard`,
  `TestTabStripKeepsItsBoxAcrossEveryCanvasStyle`; editor surface
  `TestSaveActionsCommitSaveAsThroughApplicationWorkflow`. A broader
  `go test ./nativeui/...` run at base also had many editor/table/vim failures;
  compare against base before blaming this branch.

## 2. Done

### The glyph

- Registered `panel-right-mark` in
  `native/nativeui/workbench/framework/components/icons/registered.go`, with
  `PanelRightMark()` accessor.
- Mirrored the **shipped left mark's path data**, not a new drawing and not
  Lucide's catalog `panel-right`. The left toggle ships Lucide's `panel-left`:
  `<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>`.
  Reflection about the viewBox's vertical axis is `x' = 24 - x`:
  - the `rect` is symmetric, so `x=3,width=18` is unchanged;
  - the divider `M9 3v18` becomes `M15 3v18`.
  Same `stroke-width="2"`, round caps and joins. No transform is used; the
  registered asset is real, cacheable and inspectable.
- The mirror is tested pixel-for-pixel in
  `components/icons/registered_test.go` (`TestPanelRightMarkIsTheLeftMarkMirrored`):
  the right image equals the horizontally reflected left image.
- **Licence note / correction**: the user's brief cited SVG Repo's
  `sidebar-left` (MIT) for the left mark. That mark exists only behind the
  `stylelab` build tag (`sidebar_lab.go`); the shipped left toggle uses
  Lucide's `panel-left` (ISC). Mirroring the lab-only SVG Repo mark would have
  paired a filled SVG Repo mark on the left with a Lucide line mark on the
  right in every normal build, which is the "two cousins" failure the brief
  wanted to avoid. The registered comment attributes the shipped source
  correctly. A stylelab build still has the mismatch (left = SVG Repo,
  right = Lucide mirror); mirroring the lab asset with a transform is an
  explicit follow-up, not done.

### The control

- `panelToggleButton` in `shell/app_layout.go` is now the single body used by
  both toggles: 36 DIP box, r16, 18 DIP glyph, 9 DIP pad, `SurfaceHover` field
  on hover, ink ladder `SidebarText` alpha **0.80 → 1.00**, animated with
  `grip.InkMotion` (120 ms). The left toggle keeps its travelling x; the right
  one is placed by its band or row.
- Accessible name: `locale.propertyPanelLabel` = "Properties panel" /
  "属性面板". Tooltip: `propertyShowPanel` = "Show Properties" /
  "显示属性" when closed, existing `propertyHide` = "Hide Properties" /
  "隐藏属性" when open. The label is deliberately **not** "Properties": the
  inspector sheet's own title owns that name, and two controls with one name is
  an accessibility collision (and a tester `Find` collision).
- New locale keys were added to `locales/en.json` and `locales/zh-Hans.json`;
  `catalog_gen.go` was regenerated with `sh scripts/generate.sh`.
- Key: `shell-inspector-toggle` (the left one remains `shell-panel-toggle`).

### Placement A — title band, right end

- `renderInspectorToggleAtTitleBand` draws it after the shell row, absolutely:
  `Top = WindowEdgeInset + TabsHeight/2 - panelToggleSize/2` = **6 DIP**;
  `Right = tabStripTrailingInset(c)` = **8 DIP** on macOS (the tab strip row's
  trailing inset), or `TitleBar.Right - 6` on Windows/Linux.
- New helper `tabStripTrailingInset` is shared by the strip rows and the
  toggle, so the "same right inset as the strip's trailing edge" is one value.
- `renderCanvas` reserves `panelToggleSize` (36 DIP) on the strip row's right
  while placement A is active and the inspector is closed:
  `stripRight += panelToggleSize`. The strip's own 12 DIP trailing pad then
  leaves a 12 DIP gap between its last control and the toggle's field. With the
  inspector open the strip is inside the canvas and its seam already clears the
  toggle, so no reserve is taken.
- The toggle's box trailing edge is the strip row's edge; the glyph is the
  centred 18 DIP mark inside the 36 DIP box.

### Placement B — document header right cluster

- `HeaderModel.InspectorToggle func(*ui.Context)` is a chrome slot, drawn in
  `RenderHeader` immediately before the info control (after the existing 6 DIP
  breather). It is inside the header's `Row` with `Gap(2)`, so it sits 2 DIP
  left of `ⓘ`; the 36 DIP box is vertically centred on the header's 28 DIP
  control rank (both centres on the 22 DIP line of the 44 DIP row).
- `HeaderToggleInspector` action kind added; `dispatchEditorHeader` routes it
  to `a.toggleInspector`.
- In flat mode the editor header is not drawn (flat moves info/more into the
  tab strip); on home and image pages the header overlay is not drawn. B is
  therefore a card-mode-only control today.

### The switch

- `native/nativeui/view.go`:
  `const inspectorTogglePlacement = shellui.InspectorToggleTitleBand`.
  This is the single switch. Changing it to
  `shellui.InspectorTogglePageHeader` moves the control with no layout maths
  edits: the shell reads `Frame.InspectorTogglePlacement`, the app reads the
  same constant to fill `HeaderModel.InspectorToggle`.
- `inspectorTogglePlacementOverride *shellui.InspectorTogglePlacement` is a
  **test-only** global so a future shot test can render both candidates in one
  process. Production never writes it. Reset it in `t.Cleanup`.
- Wiring: `shell.InspectorTogglePlacement` type + constants, `Frame` fields
  (`InspectorTogglePlacement/Label/Hint/Icon`), `ActionKind.ToggleInspector`,
  `ActionPorts.ToggleInspector`, `LayoutPorts.ToggleInspector`,
  `Composition`/host dispatch, app `toggleInspector()` and
  `inspectorToggleHint()`. Both placements dispatch the same action.
- The left toggle's geometry is untouched except for sharing
  `panelToggleButton` and the new `panelToggleRadius = 16` constant.

## 3. Not done

- **No renders exist.** No `right_toggle_shots_test.go`, no
  `docs/images/right-toggle/`, no contact sheet, no measurement table beyond
  this document. The original task's "two renders each / four states each /
  both appearances" is entirely open.
- No header or app integration test for placement B; no test that flipping the
  constant actually removes A and adds B. The shell tests cover A, geometry,
  ink, click and three widths (apart from the one red reserve test).
- No test for the accessible tooltip strings or the show/hide hint transition
  at app level.
- **Inspector open/close animation**: none. `properties.Host.Open/Close` flips
  a bool; the canvas's `rightInset` and the inspector pane appear/disappear in
  one frame. The toggle's ink is hover-only, so its state change is only the
  tooltip. A's strip reserve is keyed to `!inspector` and will pop 36 DIP the
  instant the sheet animates; B moves with the shrinking canvas and will slide
  left by the sheet width. This is the main thing to design before calling the
  control permanent.
- **Keyboard shortcut**: none. No command registration, menu item, or
  shortcut hint in the tooltip. The left toggle also has no key today.
- **Persisted open/closed state**: none. `properties.state.open` is in-memory;
  no preference key reads/writes it, so the sheet starts closed on every
  launch. There is also no persisted placement choice, by design (the brief
  asked for a constant, not a setting).
- Windows/Linux gap: when the tabs view has `model.RightInset > 0` it sets its
  own `barRightPadding = 0`. A's 36 DIP row reserve then leaves **0 DIP**
  between the last pill and the toggle, not 12. A shared trailing-control token
  is needed (see §4).
- The left toggle's own open inset is stale after the 16 → 18 DIP glyph change:
  `panelToggleInset` is 1, the glyph's right edge is 10 DIP from the panel edge,
  while comments and old tests still describe 4 / 14. The pair is not
  edge-symmetric: left box right = `panelWidth - 1`, right box right =
  `windowWidth - 8`. Do not paper over this when making the pair permanent;
  fix the left formula and its tests together.
- Stylelab build: the left SVG Repo mark is not mirrored; the right stays the
  Lucide reflection.

## 4. Decisions and measurements

Measurements at the shot window (1400 × 900 DIP, macOS, traffic lights left =
66, panel open at 248, default card mode with tabs inside; the canvas pane's
top is 49 DIP in the existing baseline test):

### Placement A (title band, right end)

| item | value |
| --- | --- |
| box | `x = 1356 .. 1392`, `y = 6 .. 42` |
| box centre | `(1374, 24)` |
| right inset | **8 DIP**, the tab strip row's trailing edge |
| glyph | 18 DIP centred: `1365 .. 1383`, `y = 15 .. 33` |
| strip row reserve | 36 DIP, so the row's right inset = 44 |
| strip content edge | plus ends at `1400 - 44 - 12 = 1344` |
| gap strip → toggle | 12 DIP (the strip's own trailing pad) |
| grid | right 8 and box width 36 are on the 4 DIP grid; top 6 is the shared 44 DIP band's centre (24), same as the left toggle |

At other widths, A is `x = width - 44 .. width - 8`; the top and the 8 DIP
inset do not change. It stays put when the inspector opens (it is window
chrome, above the sheet), which is intentional.

### Placement B (header right cluster)

| item | value |
| --- | --- |
| header top | 49 DIP (card mode tabs inside, overlay at `pane.Y`) |
| box | `x = 1292 .. 1328`, `y = 53 .. 89` |
| box centre | `(1310, 71)` |
| right inset to box | 108 DIP = `12 + 28 + 2 + 28 + 2 + 36` |
| info | `1330 .. 1358` |
| overflow | `1360 .. 1388` |
| gaps | 2 DIP between toggle/info and info/overflow |
| rank | 28 DIP controls' centre is 71; the 36 DIP box centres on it |
| grid | 12 DIP header inset, 28 DIP controls, 2 DIP gaps; the 108 DIP offset is on the 4 DIP grid except the existing 2 DIP gaps |

At other widths B is `x = width - 108 .. width - 72`; it slides left with the
canvas when the inspector opens, because the header is inside the page.

### Ink ladder and states

- Rest: `appearance.SidebarText(dark).Alpha(0.80)` → alpha **204**.
- Hover: `...Alpha(1.00)` → alpha **255**.
- Transition: `grip.InkMotion`, 120 ms.
- The open/closed state is carried by the tooltip, exactly as the left
  toggle carries the sidebar's state; there is no third "open" ink token. If a
  persistent active weight is wanted, that is a new token and a pair-wide
  decision.
- Four states per placement/appearance, still to shoot: `closed-away`,
  `closed-over`, `open-away`, `open-over`; dark and light; A and B = 16 images.

### Which placement holds the grid

- **A** shares the tab strip's band (both centres at 24), sits on the strip
  row's trailing inset (8), does not touch the info/overflow cluster, and
  reads as the left toggle's pair: same 36/r16/18, same axis, mirrored glyph,
  opposite sides of the window. It is the better chrome member.
- **B** shares the header's 28 DIP rank (centre 71), not the tab strip's band;
  it is 2 DIP from `ⓘ` and grows the right cluster by 38 DIP (absorbed by the
  header's grow spacer); the 36 DIP box next to two 28 DIP controls is visually
  the largest thing in that cluster; and it is absent in flat/home/image
  chrome. It does not read as a pair with the left toggle.
- **Keep A.** B is a useful second candidate but is a page control, not window
  chrome.

### What a permanent member would need

1. A shared chrome token for the toggle's 36/r16/18 box and the 80/100 ink,
   instead of private shell constants + a shared renderer.
2. A single "strip trailing control" token covering the row inset, the tabs
   bar's 12 DIP pad, the toggle width and the gutter, so macOS/Windows/Linux
   and `model.RightInset` cannot produce 0 or 20 DIP by accident.
3. An inspector open/close animation (width + content opacity, like the left
   panel's `panelProgress`), with A's reserve either static or animated on the
   same progress; otherwise the strip snaps 36 DIP.
4. A keyboard shortcut and a command/menu entry, plus the shortcut in the
   tooltip; a toggle role/pressed state (the current button carries only a
   label).
5. A persisted open/closed preference if the sheet is to reopen as the user
   left it (today it does not), or an explicit decision that it always starts
   closed.
6. Fix the left toggle's stale 1/10 DIP inset so the pair is truly symmetric,
   and update the old shell tests with it.

## 5. How to verify

Do not run these during the handover; they are the commands the next person
needs.

- Compile the app and tests:
  `cd native && go test ./nativeui -run '^$'`
- Glyph mirror (passes today):
  `go test ./nativeui/workbench/framework/components/icons -run TestPanelRightMarkIsTheLeftMarkMirrored -v`
- New shell control tests (all pass except the reserve test):
  `go test ./nativeui/workbench/framework/shell -run 'TestInspectorToggle|TestTitleBandToggle' -v`
- Compare against base (the failing set must match): check out `a0d5ef4b` in a
  second worktree wired to the same module mirrors and run the same packages.
- **Renders: none exist yet.** Planned shot test:
  `nativeui/right_toggle_shots_test.go`, `func TestRightToggleShots`,
  gated by `MUSE_SHOT_DIR` like `TestShots`/`TestMediaPageShots`. Use
  `newMediaShotApp` (1400×900, `tt.SetScale(2)`, `ReduceMotion`) or a one-note
  equivalent; for each placement set
  `inspectorTogglePlacementOverride`, for each open state
  `a.propertiesPanel.Open()/Close()`, for each pointer state
  `tt.Move(4, 4)` or move to the toggle's rect, then `tt.Image()` →
  `shotBackground` → `writeShot`.
  Run:
  `MUSE_SHOT_DIR=/tmp/right-toggle-shots go test ./nativeui -run TestRightToggleShots -v`
  Intended output directory: `docs/images/right-toggle/`; names
  `right-toggle-{a|b}-{dark|light}-{closed|open}-{away|over}.png` plus a
  2×-crop band around each control.
- Scenes to shoot at minimum: 1400×900, panel open 248, a note with frontmatter
  (so the sheet has content), inspector closed/open, pointer away/over, dark
  and light, placements A and B. Three widths are required by the brief
  (900/1200/1600); the four-state sheet is at 1400, with the other widths as
  geometry checks or extra shots.

## 6. Traps

- **Z-order**: A is drawn after the shell row, so it paints above the tab
  strip, canvas and inspector; B is inside the header's `PageChrome` zlayer and
  clipped to the page, so it cannot paint over the tab strip. Do not move B
  into the overlay stack without checking the page clip.
- **Hit testing**: B's 36 DIP hit/hover field is only 2 DIP from `ⓘ`'s 28 DIP
  field. They do not overlap, but the two hover fields are adjacent and the
  cluster grows by 38 DIP; at narrow widths verify the grow spacer absorbs it
  and that the info/overflow still receive clicks. A's right edge is 8 DIP from
  the window; on Windows/Linux subtract the caption reserve, never the raw
  window width.
- **Animation**: A's strip reserve is keyed to `!inspector`, which flips in one
  frame. If the inspector gains an animation, the reserve must animate too or
  be made static; otherwise the strip jumps 36 DIP at the start/end. B's
  toggle moves with the canvas as the sheet opens (pane shrinks), while A
  stays at the window edge — the visual difference that most strongly favors A.
- **Accessible names**: do not rename the control to "Properties". The sheet's
  title already uses it, and `Tester.Find("Properties")` then hits the title.
  `Properties panel` is the intentional distinct name.
- **Test-only global**: `inspectorTogglePlacementOverride` must be reset; a
  leaked override makes later app tests render placement B.
- **Mirror test**: if the left mark changes (or a stylelab build swaps it), the
  pixel-mirror test fails by design. That is the signal to mirror the new asset
  too, not to loosen the test.
- **`tabStripTrailingInset`**: it subtracts 6 from `TitleBar.Right`; a report of
  `Right <= 6` yields a negative inset. The old code had the same subtraction,
  but a permanent token should clamp it.
- **Locale generation**: `catalog_gen.go` is generated; after editing the JSON,
  run `sh scripts/generate.sh`, do not hand-edit the accessor.
- **Do not push**, and do not wire a preference/setting for the placement; the
  constant is the whole comparison mechanism.

## State at stop (2026-12-06, second pass)

The loose ends that could be closed without a design decision are closed:

- `native/nativeui/right_toggle_shots_test.go` (`TestRightToggleShots`,
  opt-in via `MUSE_SHOT_DIR`) renders both placements' four states in both
  appearances at 2×; the band crops live in `docs/images/right-toggle/`
  (16 images). A and B both verified on film: hover ink steps up, B sits
  beside `ⓘ` in the header cluster.
- `native/nativeui/right_toggle_placement_test.go`
  (`TestInspectorTogglePlacementFlip`) proves the app-level constant moves
  the control: B draws the toggle in the document header, A puts it back at
  title-band top 6. **Trap learned: the fixture's locale is zh-Hans — find
  the control by `locales.PropertyPanelLabel()`, never by the English
  string.**

Still open (each is a permanent-member decision, not a loose end): the
style-lab left-mark mirror, the left toggle's stale 1/10 DIP inset, the
strip trailing-control token, inspector open/close animation, keyboard
shortcut and persisted state — §4's list, unchanged.

## Older state (2026-12-06)

**The branch is now rebased onto the integration tip `cc9813d9`** and the two
commits apply cleanly; no conflict remains. The rebase had one conflict, in
`shell/app_layout.go`, resolved by keeping the new frame/band ownership:
`renderCanvas` keeps its `chrome.Frame` argument and all four strip call sites
build through `chrome.Row`; the strip's right air is the new
`tabStripTrailingInset(c)` (plus the 36 DIP reserve while A is closed), so the
old `windowControls` subtraction is gone; `renderPanelToggle` keeps
`top := band.Inset + band.Band/2 - panelToggleSize/2`; and
`renderInspectorToggleAtTitleBand` now takes the `chrome.Frame` and uses the
same band expression for its top instead of `WindowEdgeInset + TabsHeight/2`.
The red test is **fixed and green**: the marker now sits inside a fill box, so
it measures the row's inner (content) trailing edge rather than the padding
box that is identical in both placements; it asserts the 36 DIP reserve as the
difference between A-closed and B-closed and pins B's edge to
`width - frame - canvas - border - 8`. `go test ./nativeui/workbench/framework/shell
-run 'TestInspectorToggle|TestTitleBandToggle'` passes. **Not run after the
rebase:** the app/icon compile checks and the two builds (next: `go test
./nativeui -run '^$'` and the icons test). Still open: all renders and the shot
test, the B integration test, the style-lab left-mark mirror, the left
toggle's stale inset, and the `docs/visual-backlog.md` entries — none started.
