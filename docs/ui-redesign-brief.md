# UI redesign brief — 2026-11-28

Source of truth for the shell redesign in `ui/redesign-20261128`.
The prototype images are references, not a pixel contract. This brief fixes the
shared parts so parallel work can land without conflicts.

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

- Sidebar: 268 default, 224–440 range. Header 44 high (the pre-redesign scale).
- Sidebar rows: nav/notes 28 high, 13/12.5 text, 14 icons, 7 radius.
  Selected background = `theme.SidebarSelected(dark)`, never a light tint.
  Icons use `theme.SidebarIcon(dark)`; labels use `theme.SidebarText(dark)`.
- Eyebrow labels (`类型`, `笔记`): 10.5, weight 650, `theme.Eyebrow(dark)`,
  18 top margin. 1px divider `theme.Divider(dark)` between groups.
- Canvas, floating card mode (default): tabs bar 56 high at the top of the
  editor column, then 12 gap, then the editor card, 12 right/bottom inset.
  Card radius 16, `theme.Paper(dark)`, border `theme.PaperBorder(dark)`, soft
  shadow. Back/forward, info and more stay in the editor header inside the card.
- Canvas, flat mode (existing `flat` setting): no card. The tab bar is the
  low-contrast `theme.Canvas(dark)` strip; the editor is `theme.Paper(dark)`
  and fills to the window edges below it. Back/forward, info and more move into
  the tab bar (reference image #3); no editor header is drawn. Light mode is
  the near-white editor with the light-gray tab strip.
- Card-mode tab bar: Home button 26×26 (active while a collection home is
  shown), tabs 28 high, active tab is a paper pill with radius 8, 12.5 text,
  close x on the active/hovered tab, `+` at the end.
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
