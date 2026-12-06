# The window with no vault — zero-state audit

Scope: this document began as an investigation with no product change. Option
(a) is now implemented on `lab/editor-card`; sections 5 and 6 record the fix,
while sections 1–4 keep the audit of the state before it. No first-run welcome
screen was added: the no-vault page is still the blank untitled note, now on the
same paper card as any note.

The question: with no folder open, the page area is not a card. The desktop
material shows through as a translucent wash, and inside it sit a `+`, a
back/forward pair, an info glyph, an overflow `…`, and `开始写作…`. Is that an
old page left behind, or a state nobody designed?

The short answer: **a state nobody designed.** It is the current blank note
drawn on the shell's collection-overview canvas. Nothing on that screen is
legacy; two current, designed surfaces are assembled under the wrong chrome.
It is fixed on `lab/editor-card` by making "an editor page is a card" one value
that the chrome and the content both read; see §5.

---

## 1. What paints the screen

The screen has three owners. None of them is a legacy document view.

| Element | Painted by | Where |
| --- | --- | --- |
| The cardless page area / the material showing through | The shell's **home canvas** branch: no `DressCard`, no background, no paper, no outline | `native/nativeui/workbench/framework/shell/app_layout.go:470` (branch), `:490` (transparent strip row), `:492` (canvas), `:572` (`DressCard` in the branch that is skipped) |
| The `+` | The tab strip's new-note button (`plusButton`); it is the strip's first item because `ShowHome` is off and there are no tabs | `native/nativeui/workbench/features/tabs/view.go:1447` (component), `:562` (no-tabs branch), `native/nativeui/tabs_ui.go:52` |
| The back / forward chevrons | The document header (`RenderHeader`), drawn as a transparent overlay | `native/nativeui/workbench/features/editor/surface/header.go:58`, `:82`, `:83` |
| The info glyph | The same header's right cluster | `header.go:93` (properties on) / `:95` (menu) |
| The `…` overflow | The same header | `header.go:106` |
| `开始写作…` | The editor's empty-document placeholder, painted as a span by the editor inside the default blank pane | locale set at `native/nativeui/app.go:891` (`editorOptions`), painted at `native/nativeui/workbench/features/editor/paint.go:151` |
| The header's floating position | The shell overlay path that belongs to the card editor | `native/nativeui/view.go:765` (`renderEditorHeaderOverlay`), `:777` (the bar) |
| The empty pane itself | The workspace host's default-pane slot | `native/nativeui/workbench/framework/workspace/host.go:74` |

So the owner of the page is **the shell's home canvas**; the owner of the
content is **the untitled note's editor surface**, plus the editor's header
overlay and the tab strip. It is not `vaulthome` (the overview component): the
overview is not drawn at all in this state, because it requires a vault
(`view.go:674`).

## 2. Why the card is absent

Not a transparent card, and not a card whose paper resolved to transparent:
**no card is constructed.**

`DressCard` is the only place the page's paper, 1 DIP outline and two shadows
come from (`native/theme/chrome.go:102`, `CardRadius` at `:114`). The shell calls
it in exactly one branch — the card chrome branch at
`native/nativeui/workbench/framework/shell/app_layout.go:572`.

Two flags bypass that branch:

- `FlatCanvas` paints a full-bleed paper instead (`app_layout.go:497`), which is
  the deliberate flat style; the screenshot is not that, because the flat path
  also moves the header into the strip and paints `Paper`.
- `HomeCanvas` (`app_layout.go:470`) paints **nothing under the content**. Its
  tab row has no background (`:490`) and its canvas column has no background
  (`:492`). It exists for the collection overview, which is designed to sit on
  the window material (the ghost cards in `vaulthome` are explicitly described
  as fading into "the canvas", `native/nativeui/workbench/features/vaulthome/view.go:754-776`).

The editor does not paint its own paper: its root is
`ui.Column(c).Fill()` with no background
(`native/nativeui/workbench/features/editor/virtual_view.go:707`). In the card
layout that is correct, because the card under it has the paper. On the home
canvas there is nothing under it at all, so the window material is the page.

Why is the shell in the home branch while the content is an editor? Two
predicates disagree:

- The shell derives the canvas kind from `homeVisible` alone:
  `home := a.homeVisible && session == nil` (`view.go:577`), then
  `HomeCanvas: home` (`view.go:602`).
- The content requires a vault for the overview:
  `if session == nil && a.homeVisible && a.root != ""` (`view.go:674`).

With no vault, `homeVisible` is still true — it is the default in
`NewWithDependencies` (`app.go:441`) — and `root` is empty. The shell therefore
takes the no-card overview canvas (`view.go:602` → `app_layout.go:470`), while
the content falls through to the workspace and its header overlay
(`view.go:680-683`). The editor's transparent page is then painted over the
window material, and the strip's `+`, the header's arrows/info/`…` and the
placeholder appear where the overview should have been.

This is the design invariant the shell states in its own comment:

> `HomeCanvas` places the canvas content directly on the canvas instead of the
> floating editor card. The collection home uses it; editors leave it false (the
> zero value) so the card stays the default.

— `app_layout.go:162-165`

The no-vault state is an editor with `HomeCanvas` true, so it violates that
invariant.

## 3. Its age: a designed surface, an undesigned combination

It is **not a leftover from an older page**. There is no old document view and no
old header idiom here:

- The `+` is `plusButton`, the current redesign's strip control
  (`tabs/view.go:1447`, with tests in `tabs/view_test.go`, e.g. `:285`).
- The back/forward/info/`…` row is `RenderHeader`, the current document header
  (`header.go:58`), used by every open note and image.
- The placeholder is the current editor option (`app.go:891`), painted by the
  current editor (`paint.go:151`).
- The no-card canvas is the current redesign's overview treatment
  (`app_layout.go:162-165`).

What is new and consistent is the **combination**:

- `dc31be27` (2026-11-28, "feat(ui): redesign shell with configurable editor and
  tab layouts") introduced `HomeCanvas`, the card/flat/home canvas split, and
  `renderEditorHeaderOverlay`. In that revision the no-vault state still drew
  the collection overview, so content and chrome agreed: both were "home".
- `c3e48907` (2026-11-29, "fix(app): open a window without a vault on its
  untitled note") changed only the content predicate to
  `a.homeVisible && a.root != ""`, so the no-vault window would open on the
  untitled note and typing would work. It did not change the chrome predicate
  (`view.go:577`). That is the exact seam where the hybrid appears.

The commit message states the intent — "without one the untitled note is the
canvas" — but the canvas around it is still the overview's.

There is no name, comment, or test for this screen as a surface. The overview's
empty state, by contrast, is a named component with tests
(`vaulthome/view.go:754`, `vaulthome/view_test.go:129-137`), and the home
canvas's layout is pinned by `home_canvas_test.go:86`. Before this audit there was no test that
put a window with no vault on screen at all.

Verdict: **a state we never designed** — a regression introduced by a partial
fix, not a surviving old page.

## 4. The state space

"Card?" is the pixel test used by the renders: the card's paper is opaque, the
window material is translucent. The measured values are in the render notes
below (centre alpha 255 vs 179). Line references are `native/...` and are the
pre-fix ones from the audit branch; §5–§6 use this branch's lines.

| State | What is painted | Card? | Where | Designed or leftover |
| --- | --- | --- | --- | --- |
| No vault at all (the screenshot) | Home canvas (material, no paper) + the blank untitled editor (placeholder) + header overlay (`+`, arrows, info, `…`) + strip with only `+` | **No** | `view.go:577`, `:602`, `:674`; `app_layout.go:470-492`; `header.go:58`; `tabs/view.go:562`; `virtual_view.go:707`; `app.go:891` | **Undesigned hybrid** (regression from `c3e48907`) |
| Vault, no collection selected | Home canvas + overview of a zero collection: no title, "0 篇笔记", search, ghost grid, "还没有笔记" | No | `home_ui.go:15`; `collections.go:143` (false result ignored); `vaulthome/view.go:187`, `:754` | Not reachable: the app always assigns Recent or All (`collections.go:50-54`), and `selectCollection` rejects an empty id (`collections.go:88`). Forced here only to record the fallback. |
| Vault, collection selected, empty | Home canvas + overview empty state: title, count 0, empty message, ghost card silhouette, "新建笔记 / 打开文件" | No | `home_ui.go:15-66`; `vaulthome/view.go:754-772`, `:792` | **Designed** (`vaulthome/view_test.go:129-137`) |
| Vault, collection selected, notes, none open | Home canvas + the card grid (or list) | No | Same as above (`vaulthome/view.go:187`) | **Designed** |
| A note open | Card: paper, 1 DIP outline, two shadows, radius 12; tab pill joined into it; header floats over the paper | **Yes** | `app_layout.go:572`; `theme/chrome.go:102`; `view.go:683`; `view.go:777` | **Designed** |
| An image open as a document | Card; the image viewer paints its own opaque background inside it; no tab pill (an image is not a workspace tab) | **Yes** | `view.go:668`; `app_layout.go:572`; `imagedocument/view.go:115` | **Designed** |
| The last tab closed (with a vault) | The overview of the collection that was last selected | No | `tabs_navigation.go:217`, `:255`; `view.go:674` | **Designed** (the overview is the designed "nothing open" surface when a vault exists) |
| The last tab closed (no vault) | Home canvas + header overlay + strip `+`; the pane is gone, so there is no placeholder at all | No | `tabs_navigation.go:255`; `view.go:577`, `:602`; `host.go:74` | **Undesigned leftover** (same cause as the screenshot) |
| An image open, then the window set to home | The image viewer flush to the window edge, square corners, no card | No | `view.go:668` wins before `:674`; shell still takes `view.go:602` → `app_layout.go:470` | **Undesigned**, same single-flag mismatch, no vault needed |

Two clarifications the state names hide:

- **"No vault" and "vault with no collection" are not the same thing, and the
  user's screen is the first.** With a vault, the app always selects Recent or
  All (`collections.go:50-54`), so a vault with no collection is not reachable;
  if it were, it would show the overview with a blank title, not this editor.
- **"A vault with an empty collection" and "a vault with notes but none open"
  are the same surface, `vaulthome`, with different data.** Both are designed
  and both are cardless on purpose.

After the fix, three rows change: no vault, last tab closed with no vault, and
an image open with a collection click. They now render as cards; the other six
are byte-identical. §6 has the before/after numbers.

## 5. The card rule after the fix

Option (a) was chosen: "an editor page is a card" is now unconditional for the
card style, decided once and passed, not re-derived by each view.

### The value

`shellui.PageSurface` is the whole page decision for one frame
(`nativeui/workbench/framework/shell/app_layout.go:187`):

- `PageEditor` (the zero value, `:176`) — a note, the untitled blank note a
  window opens on with no vault, or an image tab. The editor always owns paper.
- `PageHome` (`:181`) — the collection overview on the window material. It is
  the only cardless kind.
- `Flat` (`:192`) — a *dressing*, not a second kind: the editor page (or the
  overview) keeps its content, but the paper is the full-bleed flat sheet
  instead of the floating card. The flat style is therefore preserved; it is
  not the overview canvas and it is not the bug.

It is decided once by `App.pageSurface` (`nativeui/view.go:600`). That method is
the only place that reads `homeVisible`, `root` and the image document to choose
a card. It is put in `Frame.Page` by `workbenchFrame` (`view.go:642`), read by
the shell for the layout (`app_layout.go:401`, `:461`, `:530`), and handed to
the canvas port unchanged (`app_layout.go:556`, `:579`, `:606`, `:665`;
the port is `func(*ui.Context, ui.Rect, PageSurface)`, `app_layout.go:251`).
`renderEditorCanvas` (`view.go:707`) switches on `page.Kind` and `page.Flat`; it
no longer tests `homeVisible`, `root` or the image document at all.

### Why it cannot disagree

- **One value, zero default.** The zero value is `PageEditor`, so a frame that
  names no page still gets the editor's paper, never the overview's bare canvas.
- **The content receives the chrome's value.** `renderCanvas` calls
  `RenderCanvas(c, pane, frame.Page)`; there is no second expression to drift.
- **The image check is inside the decision.** `pageSurface` returns `PageHome`
  only when `!a.imageDocumentOpen()`, so an image can never be paired with the
  cardless canvas.
- **The test sees both halves.** `App.drawnPage` records the value the canvas
  actually drew (`view.go:708`), and
  `TestChromeAndContentAgreeOnEveryPageSurface` asserts, for all nine rows, that
  the frame's page, the drawn page and the expected kind are the same value, and
  checks the pixels for that kind.

### What each kind gets

- `PageEditor`, `Flat: false` — `appearance.DressCard` at radius 12: paper, the
  1 DIP `PaperBorder`, the two shadows, and the same page inset. This now
  includes the no-vault blank note (the screenshot's state) and the image
  viewer.
- `PageEditor`, `Flat: true` — the flat sheet: paper, no card. Deliberate style.
- `PageHome` — the overview on the material, cardless, unchanged.

### The image + collection case

Clicking a collection while an image is showing sets `homeVisible` (the app's
existing navigation), but `pageSurface` checks the image document first and
keeps the page `PageEditor`. The viewer therefore stays on the card; the test
`TestImageOnACollectionKeepsItsCard` drives the actual sidebar click. Before the
fix that state was pane x 268 with no outline; after it is pane x 273 with the
card's border and paper.

### The 5 DIP page column

The card's content pane starts 5 DIP right of the overview canvas's. That is not
a fudge and it is not applied to the no-vault branch: it is the paper's seat.

- `cardSeat = PaneSeam / 2` is the air between the panel and the card's outline
  (`app_layout.go:137-139`).
- `CardPageInset = cardSeat + CardBorderWidth` is where the page starts inside
  the canvas column (`app_layout.go:140-148`) — 4 + 1 = 5.
- The overview's page is the canvas, so it starts at the column itself. Both
  then add the same 12 DIP chrome inset for the strip and the header.

`TestThePageColumnKeepsTheChromeOnOneLine` (`nativeui/page_surface_test.go:214`)
pins all of it at one panel width: the document header's first control and the
tab pill share one x; they are the page column + 12; the card page column minus
the canvas page column is exactly `CardPageInset`; and the no-vault blank note's
page column equals a note's. No +5 correction exists on the no-vault path: it
gets the card column because it is an editor page.

## 6. After the fix: the nine states, before and after

Numbers are the rendered page at 2x: pane x in DIPs, and the alpha at the page
centre and at the page's left edge (255 is opaque; the window material is about
179). The before column is the same test file run at the base commit. Files are
under `/tmp/page-surface/before` and `/tmp/page-surface/after`.

| State | Kind after | Card after | Pane x before → after | Centre/edge alpha before → after | Status |
| --- | --- | --- | --- | --- | --- |
| No vault | `PageEditor` | yes | 268 → 273 | 179/179 → 255/255 | **fixed**: the blank note is on the card |
| Vault, no collection selected | `PageHome` | no | 216 → 216 | 179/179 → 179/179 | unreachable through the UI; fallback unchanged |
| Vault, empty collection | `PageHome` | no | 268 → 268 | 179/179 → 179/179 | designed; byte-identical |
| Vault, notes, none open | `PageHome` | no | 268 → 268 | 179/179 → 179/179 | designed; byte-identical |
| A note open | `PageEditor` | yes | 273 → 273 | 255/255 → 255/255 | designed; byte-identical |
| An image open | `PageEditor` | yes | 273 → 273 | 255/255 → 255/255 | designed; byte-identical |
| Last tab closed (vault) | `PageHome` | no | 264 → 264 | 179/179 → 179/179 | designed; byte-identical |
| Last tab closed (no vault) | `PageEditor` | yes | 264 → 269 | 179/179 → 255/255 | **fixed**: the page is a card; its content is still blank |
| Image open + collection click | `PageEditor` | yes | 268 → 273 | 255/179 → 255/255 | **fixed**: the viewer keeps its card |

The twelve images of the six unchanged states are byte-identical to the base
(PNG `cmp`): `note-open`, `image-open`, `vault-collection`,
`vault-empty-collection`, `vault-no-collection`, `last-tab-closed`, each dark
and light. The six changed images are the three fixed rows, dark and light.

What is still undesigned, and was left alone:

- **The no-vault content.** The window now shows the blank untitled note on
  paper, with the placeholder and the normal document header. That is the
  accepted outcome; there is still no first-run welcome surface.
- **Last tab closed with no vault.** The page is a card, but no pane is restored,
  so it is a blank card with the header and no placeholder. The card rule is
  satisfied; the content is not designed.
- **Image + collection click.** The viewer is carded, but it still shows the
  image while the sidebar highlights the collection, and the image tab is
  drawn inactive. That is a navigation-semantics question, not a page-surface
  one; it was not changed.
- **Flat style.** Flat editors remain full-bleed paper, not cards. The flat
  style is a deliberate dressing of `PageEditor`, and the overview keeps
  `PageHome` while wearing it.

## Renders

The audit's original renders (the state before the fix) are under
`/tmp/zero-state/`, from the audit branch. The before/after set for the fix is
under `/tmp/page-surface/before` and `/tmp/page-surface/after`: 1400×900 at 2×
(2800×1800), both appearances, over a checkerboard so transparency is visible as
transparency. Reproduce either side with:

```sh
cd native
MUSE_PAGE_SURFACE_DIR=/tmp/page-surface/after go test ./nativeui -run TestPageSurfaceShots -v
```

The table below describes the state before the fix; §6 gives the after numbers.

| File | One line |
| --- | --- |
| `no-vault-dark.png` | The screenshot: translucent page, no paper or outline, `+` on the strip row, dim arrows and info/`…`, the placeholder at the editor's 696 DIP column. |
| `no-vault-light.png` | The same in light: the wash becomes a near-white haze and the placeholder almost disappears; still no card. |
| `vault-no-collection-dark.png` | Forced zero collection: overview falls back to a blank title, "0 篇笔记", search, ghost grid and "还没有笔记"; no card, no editor header. |
| `vault-empty-collection-dark.png` | Designed empty collection: "全部笔记 / 0 篇笔记", empty banner, fading ghost cards, "新建笔记 / 打开文件"; no card, by design. |
| `vault-empty-collection-light.png` | The same empty overview in light; the ghost silhouette reads as pale blocks behind the empty message. |
| `vault-collection-dark.png` | Designed overview with two note cards; the cards are paper, the page is the material. |
| `vault-collection-light.png` | The same grid in light. |
| `note-open-dark.png` | The card: paper, radius, outline, shadow, joined tab pill; the header floats on the paper. This is what the screenshot is missing. |
| `note-open-light.png` | The same card in light; opaque white page. |
| `image-open-dark.png` | An image document on the card; the viewer paints its own background inside the card, and there is no tab pill. |
| `image-open-home-flag-dark.png` | The same image with `homeVisible` true: full-bleed to the window edge, square corners, no card — the same flag mismatch, without a vault. |
| `last-tab-closed-dark.png` | Closing the last tab with a vault returns to the designed overview (one Alpha card); no card. |
| `last-tab-closed-no-vault-dark.png` | Closing the last tab without a vault: translucent page, `+`, header arrows/info/`…`, and no placeholder because the pane is gone; no card. |

Measured pixels (page centre / right margin, alpha 0–255): no-vault 179 / 179;
note-open 255 / 182; image-open 255 / 182; image-on-home 255 / 255 (flush);
last-tab-closed-no-vault 179 / 179. The centre is the card test; the right
margin separates a surface that paints itself flush to the window from a card
inset from it.

## What the user is looking at (plain words)

Before the fix:

> You are looking at the blank note, not at an old page. The window thinks it is
> showing a collection's overview — the screen that is deliberately drawn
> straight on the desktop material, without the page card — but no folder is
> open, so there is no collection to show. The app falls back to its untitled
> blank note and draws it on that cardless canvas. The `+`, the back/forward
> arrows, the info circle and the `…` are the normal blank-note controls; the
> `开始写作…` is the editor's placeholder; the paper, border and shadow are
> simply never created. So you get the controls of a note on the surface of the
> desktop, which is why it looks like a draft with no paper.
>
> No folder at all is a different state from a folder that happens to be empty.
> The empty-folder case has a designed overview; this one has no designed
> surface of its own yet.

After the fix, the same first launch shows the blank note on the same paper card
as any other note: the placeholder sits on the page, the `+`, back/forward,
info and `…` are the note's normal controls on the card's tab row and header,
and the window material is outside the card rather than through it. The content
is still just the blank untitled note — no welcome screen.

## Options

**Chosen: (a).** Its text below is kept as the record of the decision; the
implementation is §5–§6. (b) and (c) were not taken.

### (a) Make the card unconditional for editors, and give the empty states real surfaces

Align the chrome with the content: one canvas-kind decision, so the no-vault
blank note is a card, and keep the overview as the one designed canvas surface
(or card it too, if the product wants "always a card" literally).

- **Touches:** `view.go:577` and `:602` (frame), `view.go:668-674` (content),
  `app_layout.go:409-494` (home branch) and `:572` (card branch); the tab strip
  line and insets (the card's content pane is 5 DIP right of the home canvas's);
  `home_canvas_test.go` and the shot baselines; both appearances, and flat mode.
- **Risk:** geometry, not design. The strip and header must keep their line
  across the overview/note swap (the reason `HomeCanvas` exists), and the
  overview must stay cardless unless the product explicitly changes it. Medium:
  contained to the shell, but every layout test and screenshot that crosses the
  swap has to be re-checked. If "unconditional" includes the overview, the ghost
  grid and the overview margins have to be redesigned inside a card.

### (b) Build one designed empty state per case

Keep the chrome as it is and give each "nothing here" case a real surface: no
vault ("open a folder" / "new note"), last tab closed with no vault, and the
already-designed empty collection. A new component with a name, copy and tests.

- **Touches:** a new feature package (or an extension of `vaulthome` for the
  collection cases), the no-vault branch at `view.go:674`, new locale strings,
  tests and shots. The shell would still be on the home canvas, so the new
  surface must paint its own background (like the overview and the image
  viewer), or option (a)'s alignment is needed anyway.
- **Risk:** design and product scope: first-run copy, whether the blank editor
  stays typable, and a new surface to keep consistent with the overview. Low
  mechanical risk to existing note/image paths if the new surface is only
  entered from the no-vault branch; medium overall because the first-run
  decision is a product decision, not a layout one.

### (c) Delete the leftover

Name the leftover precisely: the **editor drawn on the home canvas**. Deleting it
can mean three different things, with very different risk:

1. Delete the no-vault editor fallback and return to the overview. That reverts
   `c3e48907` and restores the pre-fix state: a landing with nothing to land on
   and no typing surface. **High risk; not recommended.**
2. Delete the home-canvas bypass for editor content (make `HomeCanvas` false
   whenever the content is an editor/image). This is effectively the minimal
   version of (a): one predicate, the card returns, and the overview keeps its
   canvas. **Low code risk**, but it leaves the no-vault state as "a blank card
   with a placeholder" — correct, not designed.
3. Delete the card exception entirely (card everything). **High risk** to the
   overview design and the strip geometry, as in (a)'s last paragraph.

Recommendation for a follow-up, not this audit: take (c.2) as the correctness
floor (one shared predicate), then decide between (a) and (b) for the surface
the user actually sees. The smallest change that removes the translucent wash is
to make the frame's `home` predicate agree with the content's — no new design,
just the card returning.

## Evidence index

- Redesign that introduced the canvas kinds:
  `git show dc31be27 -- native/nativeui/view.go native/nativeui/workbench/framework/shell/app_layout.go`
- Partial fix that created the hybrid: `git show c3e48907`
- Shell's own invariant for `HomeCanvas`: `app_layout.go:162-165`
- The two disagreeing predicates: `view.go:577` vs `view.go:674`
- Card construction: `theme/chrome.go:102`, `app_layout.go:572`
- Editor paints no paper: `virtual_view.go:707`
- Overview designs its empty state and ghost grid for the material:
  `vaulthome/view.go:754`, `:792`
- Image viewer paints its own background: `imagedocument/view.go:115`
- No-vault default: `app.go:441`; blank pane: `host.go:74`; placeholder:
  `app.go:891`, `paint.go:151`
- Overview needs a vault: `view.go:674`; collection fallback:
  `collections.go:50-54`; last tab close returns home: `tabs_navigation.go:217`,
  `:255`
- The fix (this branch): `PageSurface` and `CardPageInset`
  (`app_layout.go:148`, `:187`); the one decision (`view.go:600`); the content
  switch (`view.go:689`); the tests (`nativeui/page_surface_test.go`) and the
  before/after shots (`nativeui/page_surface_shots_test.go`)
