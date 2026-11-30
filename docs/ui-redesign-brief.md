# UI redesign brief — 2026-11-28

Source of truth for the shell redesign in `ui/redesign-20261128`.
The prototype images are references, not a pixel contract. This brief fixes the
shared parts so parallel work can land without conflicts.

What a card, a slot, a selection, a quiet ink or a fade *looks like* — with the
numbers and the places that still disagree — is catalogued in
[`visual-language.md`](visual-language.md). Read it before introducing a new
colour, radius or timing.

## Product model

- A **collection** is an organisational entry, never a single note. Clicking a
  collection opens its **home** page (collection overview).
- Collections: `收件箱` (root notes), `全部笔记`, `最近打开`, `归档`, plus each
  top-level vault folder under the `类型` section.
- Clicking a specific note opens it (a tab). Clicking Home returns to the active
  collection's home.
- Home is a view state, not a tab. Tabs stay visible while a collection home is
  shown; no tab is active in that state.
- Archive is `archived: true` in frontmatter. Archived notes are excluded from
  Inbox / All / Recent / folder collections.
- `Note` is the English type label (already the locale value).

## Layout (DIPs)

- Sidebar: opens at 22% of the window's width, 216–268, so a restored narrow
  window does not start with a third of the canvas taken by the sidebar.
  Draggable between 152 and 440. Header 44 high (the pre-redesign scale).
  The brand row drops the app's name (the logo stays) when the panel is too
  narrow to hold it whole: 214 without the assistant button, 246 with it.
- Sidebar rows: nav/tree 28 high, 13/12.5 text, 14 icons, 7 radius.
  Selected background = `theme.SidebarSelected(dark)`, never a light tint.
  Icons use `theme.SidebarIcon(dark)`; labels use `theme.SidebarText(dark)`.
- Sidebar scroll: collections, types and the folders tree scroll as one page.
  The brand row above and the settings at the foot are fixed.
- Folders (`文件夹`) is the vault's real file tree, not a note list: folders
  expand in place (chevron, 14 per depth), files open in a tab and show their
  chosen icon; a Markdown file shows its name without `.md`. Opening a note
  reveals its folders once, so the tree shows where the document is.
- Eyebrow labels (`类型`, `文件夹`): 10.5, weight 650, `theme.Eyebrow(dark)`,
  18 top margin. 1px divider `theme.Divider(dark)` between groups.
- Canvas, floating card mode (default): the tab strip owns the 44 bar and the 8
  canvas inset above the card with it, so the active tab is centred between the
  window's edge and the card (10 above and below). The editor card follows, 8
  right/bottom inset. Card radius 10, `theme.Paper(dark)`, border
  `theme.PaperBorder(dark)`, soft shadow. Back/forward, info and more stay in
  the editor header inside the card.
- Canvas, flat mode (existing `flat` setting): no card. The tab bar is the
  low-contrast `theme.Canvas(dark)` strip; the editor is `theme.Paper(dark)`
  and fills to the window edges below it. Back/forward, info and more move into
  the tab bar (reference image #3); no editor header is drawn. Light mode is
  the near-white editor with the light-gray tab strip.
- Card-mode tab bar: Home button 26×26 (active while a collection home is
  shown), tabs 32 high inside the 44 strip, 13 text, active tab is a paper
  pill with radius 12, close x on the active/hovered tab, `+` at the end.
  Selection is the pill, not a heavier glyph: the title keeps one weight and
  only its colour follows the state. The window buttons sit on the strip's
  centre line (`TrafficLightPosition` Y=18 inside the 44 band); the band
  itself stays 44, so the offset never grows the rows that clear the lights.
- Flat-mode tab bar: back/forward at the left, tabs, `+`, then a spacer, info
  and more at the right. No Home button; a collection is opened from the
  sidebar, and the more menu carries a "集合首页" item.
- Collection home: shown above the canvas instead of the card; the tab bar
  keeps the card-mode chrome (Home active), tabs stay visible but inactive.
- Editor internals (note typography, metadata row, table, quote, outline rail,
  editor header) are unchanged.
- Home: title 30/650, count 13 muted; grid/list toggle 28; search field with a
  bottom rule; 2-column grid, 16 gap, cards radius 14, paper, 24 padding,
  clipped preview, min height 360. List mode uses compact rows.
- Dark mode: map every new token through `theme` helpers; do not hard-code
  light hex values in feature packages.

## Ownership (parallel agents)

- `native/nativeui/workbench/features/sidebar/**` — new sidebar UI package.
- `native/nativeui/workbench/features/vaulthome/**` — rewritten collection home.
- `native/nativeui/workbench/features/tabs/**` — new tabs bar package.
- `native/nativeui/workbench/features/library/**` + archived parsing in
  `native/vault/index/**` — collection/note data builder.
- Shell layout, theme tokens, `app.go`, `view.go`, integration and screenshots
  are the lead's files. Agents must not edit them.

## Shared rules for agents

- Work only inside your owned paths; do not run git commands.
- Use `theme.Canvas/Paper/PaperBorder/SidebarSelected/SidebarIcon/SidebarText/
  Eyebrow/Divider` from `native/theme/chrome.go`.
- Keep public APIs small and documented; add package tests with literal data.
- Run `sh scripts/go.sh -C native test ./nativeui/workbench/features/<pkg>`.
- Report: files changed, public API, test command/result, and any assumptions.
