# Handover: right sidebar toggle (`lab/inset-scale`)

The right inspector toggle ships: placement A (title band), the SVG Repo
filled sidebar pair, the open/close animation, the Tier-1/2 control tokens.
Completed work lives in `docs/visual-consistency-log.md` and the commits;
this file carries only what is still open and what still bites.

## Still open (permanent-member decisions)

1. **Horizontal open inset**: the left toggle sits 1 DIP from its window
   edge, the right one 8. Vertical placement is already one expression.
   Moving the left to 8 is a visual call; its pinned test
   (`TestPanelTogglePlacementAndFold`) is red on the old value until then.
2. **Strip trailing-control token**: promote the remaining consumers (the
   tabs bar's 12 DIP pad, the toggle width, the gutter) onto
   `theme.StripTrailingInset`, so a platform report cannot produce 0 or 20
   DIP by accident.
3. **Keyboard shortcut** + command/menu entry; the shortcut in the tooltip;
   a toggle role/pressed state on the button.
4. **Persisted open/closed preference** (today the sheet always starts
   closed), or an explicit decision that it does.
5. **Tier-3 audit**: the shadow ladder's other panels — the vault-home list
   row still wears the floating stack at rest and whitens on press; the
   previewcard's by-eye radii (14-era `expandRadius` 12, image 6); the
   missing tokens in `docs/visual-backlog.md` §一. Also parked there: the
   page-card `ui.Canvas` snapshot proposal (only if a long-note card still
   stutters on the shipped 150/90 ms pose motions).

## Traps

- **Z-order**: A is drawn after the shell row and paints above tab strip,
  canvas and inspector; do not move it into the page's `PageChrome` layer
  (clipped to the page, cannot paint over the strip).
- **Accessible names**: the control is `Properties panel`, never
  `Properties` — the sheet's title owns that word, and `Tester.Find`
  collides.
- **Fixture locale is zh-Hans**: find controls by locale accessors
  (`locales.PropertyPanelLabel()`), never by English strings.
- **`inspectorTogglePlacementOverride`** is test-only and must be reset; a
  leaked override renders later app tests in placement B.
- **Panel-card pose**: the motions are `grip.LiftMotion`/`PressMotion`
  (plain eases — a spring billed 500 ms of repaints). The lifted shadow must
  hold through a press (`Hovered() || Pressed()`): the 3 % squeeze can push
  an edge pointer out of the box, and a hover-tested shadow flickers
  between the ladder's two stacks while it is held.
- **The close side has no fade**: the properties feature gates its content
  on `IsOpen()`, so the first close frame drops it. Keeping it would pay a
  per-frame frontmatter projection or break the ports contract
  `TestLayoutComposesSurfacesThroughPorts` pins. The open animates; the
  close is a width collapse.

## Decisions on film

- **Placement A over B**: A pairs with the left toggle as window chrome; B
  is a page control (lives and dies with the header cluster, absent in
  flat/home chrome). Geometry pins are in
  `shell/right_toggle_test.go`; the 16 band shots in
  `docs/images/right-toggle/`.
