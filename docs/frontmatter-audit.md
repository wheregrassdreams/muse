# Frontmatter: a hidden block the document model does not own

Audit on `lab/frontmatter-audit` at `fa5fa6e7`, 2026-12-06. Sections 1–5 are that
audit and cite the audit base; the two tests that pin `fm-001` and `fm-002` were
red there by design.

**Implementation: `lab/frontmatter-fix`, based on `lab/inset-scale` at
`20c0e749` (two commits newer than the audit: image tabs and a search-pane
fix).** `fm-001`, `fm-002`, `fm-004` and `fm-005` are fixed; `fm-003` is tested
and left as the product question it is. Section 6 states the canonical span,
every consumer changed, the new tests and the render pair; section 7 is what
remains for the collapsible block (C). Commits: `ae9fd51c` (span + caret +
search), `62a752d7` (per-document hiding), `ac26a117` (save idempotence test).

## Summary (read this first)

The YAML frontmatter is parsed, and the page hides it — but hiding is a
**display filter over a leaf list**, not a property of the document. The
editor's document model does contain a "this is frontmatter" block (a raw leaf
with `frontMatter=true` spanning `[0, frontmatterEnd)`), yet:

- **FM-002 — the leak after an image tab (reproduced; fixed).** `Options.HideFrontmatter`
  is per-*editor* state, recomputed by `App.editorOptions` from an app-level
  fact: "an image document is open *somewhere*" makes the properties projection
  say the note is not Markdown (`native_adapter.go:48`), which makes
  `app.go:967` return `HideFrontmatter=false`. Any `configureActiveNote` while an
  image is on screen — the vault-index refresh does this on every snapshot
  (`view.go:374`, `app.go:2442`) — writes that `false` into the note editor
  underneath. Closing the image only invalidates (`app.go:2155`); it never
  reconfigures the note. The note's next paint shows YAML as body text, which is
  exactly the screenshot. Reproduced end to end;
  `native/nativeui/frontmatter_image_tab_test.go`.
- **FM-001 — `gg` into the hidden region (reproduced; fixed).** Vim `gg` sets the caret
  to literal offset `0` (`vim_adapter_host.go:284`), while every other "first
  line" path uses `firstStop()` (`production_editor.go:1359`), which walks the
  filtered leaves and lands on the body. So the caret sits inside a range that
  is not painted (`caretRect(0)` returns no rectangle), and an edit there edits
  the invisible YAML. Select-all, vim `/`, find/replace, and
  `NavigateToRange/Offset` also use raw source offsets; a vim `x` after `gg`
  deletes the first `-` of the opening fence, and the block reappears as body
  text (`haveFMLeaf=false`). Reproduced; `frontmatter_hidden_region_test.go`.
- **FM-003 — the blank line on save (half reproduced; tested, unchanged).** The managed timestamp
  does not add a separator on every save: `UpdateManagedTimestamp` is
  byte-idempotent after the first write. But on a note that never had
  frontmatter it inserts the whole core block **plus a `\n\n` separator**
  (`frontmatter.go:257`), so the first save changes the page from `# H1` at
  `y=0` to YAML + a blank line + an H1 at `y=38.4` (16 px, 1.5 line height).
  That is the "blank line above the H1", once per note, not once per save. The
  properties source-mode writer does the same (`properties.go:249-251`). No
  accumulation was reproduced.
- **FM-004 — several frontmatter scanners, two end conventions (fixed).** The ends are
  computed by five different functions in this tree and its sibling editor
  module, and they disagree for empty frontmatter and for a BOM. A BOM'd note is painted with its YAML as body text
  *while* `HideFrontmatter=true`, because the hide threshold resolves to 0
  (reproduced at editor level).
- **FM-005 — content consumers do not exclude the hidden region (fixed).** Vault
  full-text search indexes `SearchText = source` (`vault/index/parse.go:76`), and
  find/replace scans `Editor.Source()` (`search/findreplace/state.go:102`), so
  both can select and (for replace) rewrite the YAML behind the hidden page.

The editor's own guard for the layout half of this — one blank line after
hidden frontmatter must not move the H1 — is **already failing at HEAD**
(`frontmatter_visibility_test.go:12-33`).

## 1. The pipeline, as it actually is

Line references in sections 1–5 are to the audit base `fa5fa6e7`; section 6
has the current ones.

### 1.1 Parsing, and who owns the body offset

Five independent frontmatter scanners exist (four are enough to show the
divergence; the fifth is `frontmatterEnd` in `vault/index/parse.go:267`):

| # | Location | Returns | Empty `---\n---` | BOM |
|---|---|---|---|---|
| 1 | `document/frontmatter.Parse` (`frontmatter.go:73`) | private `offset` = content start; exported `End` = **body start** (after the closing line) | `End = 8` | **not recognized** (`End = 0`, `Err = nil`) |
| 2 | `symbols/frontmatter.go:60` `frontmatterBounds` | `start/end` (YAML content) and `body` = **body start** | recognized | recognized (skips 3 bytes) |
| 3 | `muse-editor/markdown/source.FrontmatterEnd` (`markdown/source/source.go:100`, replace target `native/go.work:7`) | **fm end**: the offset of the newline ending the closing `---` line, i.e. body start − 1 | returns **0** by explicit rule (`off == 4 \|\| off == 5`) | **not recognized** |
| 4 | `hideFrontMatterEnd` (`editor/document_projection.go:285`) | 3, plus a display-only fallback that recognizes the empty pair | returns 7 | **not recognized** |

`frontmatter.Document` (`frontmatter.go:21-27`) exposes `Fields`, `Start`,
`End`, `Err`, and keeps `root`, `body`, `offset` private. `Start` is **never
written** (it is always 0), and every consumer reads `End` only. `body` is the
YAML text, and `offset` is the only pointer to where content begins; neither
leaves the package. So the answer to "is the body offset authoritative" is
**no** — there are two exported facts (`End` = body start, and item 3's
"fm end" = body start − 1) and the editor uses the second while the
properties/application layer uses the first:

- `application/document/inspector.go:53-60` slices the body at `Parse(...).End`;
- `document/frontmatter/properties.go:223-229` (`YAMLSource`) slices at `End`;
- `properties.go:233-252` (`ReplaceYAMLSource`) splices at `End`;
- `frontmatter.Title` (`frontmatter.go:170-177`) slices at `End`;
- the editor sets its parser with `source.FrontmatterEnd` (`production_editor.go:896`,
  `session_adapter.go:96`) and masks `[0, end)` (`source.go:59-76`,
  `maskFrontMatter` at `source.go:258`);
- the hide filter compares leaf `lineStart` against `hideFrontMatterEnd`
  (`production_editor.go:910-912`).

The one-byte difference is invisible in practice because callers compensate
(one skips the newline, the other does not), but the two parsers disagree
outright for the empty pair and for a BOM. Probe (scratch test, removed):

```
ex:  Start=0 End=36 Err=<nil> fields=1 yaml="---\naliases:\n  - Atlas Overview\n---\n"
bom: Start=0 End=0  Err=<nil> fields=0 yaml="---\n---\n"
bom yaml roundtrip: out="---\n---\n\n\ufeff---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody\n"
```

So `YAMLSource` fabricates an empty block for a BOM'd note, and applying that
draft prepends `---\n---\n\n` ahead of the real YAML: the real block becomes
body text (FM-004).

### 1.2 The editor's document model

`Editor.leaves` is built by `buildLeaves` (`document_projection.go:472`) from
the external projector (`markdown/render/source_projection.go:236-239`), which
**does** create a dedicated block:

```go
if fm > 0 {
    out = append(out, rawLeaf(a, src, 0, fm, true))
}
```

The host copies that to `leaf.frontMatter` (`document_projection.go:490`) on a
`kRaw` leaf whose `LineStart` is 0 and whose `End` is the fm end. So there is a
"this range is frontmatter" concept — as **a block**, not as a hidden region:

- nothing excludes `[0, fm)` from the caret, the selection, search or
  replacement;
- `fm` comes from `source.FrontmatterEnd`, so the block does not exist for empty
  frontmatter (the parser deliberately sees two rules) nor for a BOM;
- the block is removed only by a filter in `Editor.sync`
  (`production_editor.go:908-922`): if `opts.HideFrontmatter` and the threshold
  is > 0, every leaf with `lineStart < threshold` is dropped, and a phantom is
  inserted for a frontmatter-only document;
- the option is per-editor state (`Options.HideFrontmatter`,
  `production_editor.go:132`), not per-document. `SetSource`/`Open` do not reset
  it (`production_editor.go:773-790`, `ResetForDocumentOpen` never touches
  `opts`).

The host-side uses of `frontMatter` are only: hit-test refusal for drops
(`drop_insert.go:86`), block-drag refusal (`block_drag.go:192`), the layout
cache key (`production_layout_host.go:374`), and view carry-over
(`carry_views.go:59`). Nothing navigation-related.

### 1.3 What the page paints

`Editor.sync` builds leaves, then filters them as above; the layout and paint
walk `leaves`/`visibleLeaves`. On the first block the layout also has to decide
how much space the hidden prefix leaves above it
(`production_layout_host.go:1365-1385`): it starts counting blank lines at the
hide threshold and skips one `\r`/`\n` so the closing fence's own line ending is
not counted as a blank line. That is why a note whose body starts immediately
after `---\n` renders with the H1 at `y=0`, while a note with one blank line
after the fence renders the H1 at one line *plus* its heading top margin
(measured 38.4 px at 16 px/1.5).

### 1.4 The source view

`app.go:963-968` sets `HideFrontmatter = !propertiesPanel.IsSourceMode() &&
facts.FrontmatterValid`. So:

- normal page: hidden when the YAML parses (including when there is no
  frontmatter at all, since `Parse` then returns `Err=nil`);
- properties source mode: **not** hidden, and the frontmatter is painted as
  plain raw prose — no code panel, no dimming, no gutter mark
  (`frontmatter_visibility_test.go:34-49` asserts `view.panel == false`). There
  is no visual "this is YAML" mark on the page; the YAML presentation lives in
  the properties panel's textarea (`properties/view.go:538`) built from
  `YAMLSource`;
- parse error: visible as plain text, because `FrontmatterValid=false`
  (`frontmatter_visibility_test.go:139-160`).

## 2. The three symptoms

### FM-002 — the leak after an image tab

Reproduced with the real app and window host
(`native/nativeui/frontmatter_image_tab_test.go`; scratch output below):

```
A: opened second                       hide=true  path=.../second.md
B: image open? true                    hide=true
C: after configureActiveNote           hide=false      <- poisoned
D: image closed                        hide=false      <- never recomputed
E: openNoteInTab(second) [has a tab]   hide=false      <- early return keeps it
F: openNoteInTab(note.md) [new tab]    hide=true
G: third opened with image on screen   hide=false
H: image closed, third                 hide=false
```

Where the wrong value is trusted:

1. `properties/native_adapter.go:47-49`:
   `markdown := path != "" && types.IsMarkdownPath(path) && (ImageDocument == nil || !ImageDocument())`.
   `ImageDocument` is `App.imageDocumentOpen` (`app.go:657`), a **global**
   "an image is stacked over the pane" flag. The `path`/`source` passed in are
   still the *note's* (`app.go:653-657`), so the projection mixes "note path"
   with "not Markdown".
2. `app.go:967` (`editorOptions`) turns that into `HideFrontmatter=false`.
3. `app.go:1327-1350` (`configureActiveNote`) copies it into the live note
   editor, whatever document that editor holds.
4. `view.go:374` (`if indexChanged { configureActiveNote(0) }`) and
   `app.go:2442` (link-index refresh) do this on ordinary vault events, so an
   image being open for a moment is enough.
5. `app.go:837` (`NewNativeContent(..., NativeEditorOptions{Editor: a.editorOptions()})`)
   also seeds a newly opened pane with `false` if the image document is still
   considered open.
6. Closing the image calls only `OnChanged -> a.invalidate()`
   (`app.go:2155-2157`, `imagedocument/controller.go:123-131`). There is no
   reconfigure, and `closeImageDocument` (`app.go:2173`) has no callers at all.
   The poison can self-heal on the next vault-index change (`view.go:374`) or
   pointer-hide change (`view.go:465`), which is why the bug is intermittent.
7. If the note that is clicked next already has a tab, `openNoteInTab` goes
   `tabForPath -> activateTabPane` and hits the early return at
   `tabs_navigation.go:166-173`, which focuses and invalidates but does **not**
   configure. The stale `false` survives (step E).

What is painted: with `HideFrontmatter=false` the raw `frontMatter` leaf stays
in `leaves` and is painted as plain text (the same path
`TestVisibleFrontmatterUsesPlainEditorText` exercises), so the page shows
`---`, `aliases:`, `- Atlas Overview`, `---`, then the real H1 — the reported
screenshot. The image path contributes nothing else: an image document has no
parser and no source (`imagedocument/content.go`), it only changes the answer to
`Project()`.

Kind of bug: **ambient app state cached in a widget**, plus a **missing
configure on close**. It is not a per-document cache keyed by revision; the
revision-keyed parse cache (`e.parsed`) is sound because the session revision
is a content hash.

### FM-001 — `gg` in the hidden region

Reproduced (`frontmatter_hidden_region_test.go`; scratch output):

```
gg: hideFMEnd=35 firstStop=38 caret=38
gg: after gg caret=0 scrollY=0
gg: caretRect(0) ok=false leafIndex=-1
gg: lineStartAt=0 src[caret:]="---\nalias"
gg+x: source="--\naliases:\n  - Atlas Overview\n---\n..." leaves=7 haveFMLeaf=false
```

The caret clamps to **offset 0**, not to the body's first visible offset:

- `vim_adapter_host.go:283-295`, `case helix.CommandFirstLine: off := 0` — a
  literal zero, no `firstStop()`;
- `nativeSetCaret` (`vim_native_commands.go:138-145`) forwards to `setCaret`;
- `setCaret` clamps only to `[0, len(Source())]`
  (`production_editor.go:1436`) — no hidden-range concept;
- `caretRect` has no leaf for offset 0 (`leafIndex = -1`), so the cursor is not
  drawn: the "somewhere in the page that is not shown".

The correct primitive already exists and is used elsewhere:
`firstStop()` (`production_editor.go:1359-1381`) walks the filtered leaves and
returns 38 for this note; `Home`/`Cmd+Home` use it
(`input_production.go:840-866`) and Up/Down at the first/last leaf do too
(`navigation_host.go:930,947`). So this is a **missed call
site**, not a missing idea. The same omission appears in:

| path | where | result |
|---|---|---|
| vim `gg` | `vim_adapter_host.go:284` | caret 0 |
| select all | `input_production.go:770-780` | selection `[0, len)` includes the YAML; copy/cut take it |
| vim `/` search | `vim_adapter_host.go:759-762` (`NewTextSearchWithBoundaries(e.Source())`) | a match at 17 inside `aliases:` moves the caret there |
| find/replace | `search/findreplace/state.go:102`, `host.go:112-121` | matches and replaces inside the YAML (`editfind.Find(source, query)`) |
| search/backlink/outline jumps | `operations_host.go:98-135` (`NavigateToOffset/Range`), `production_editor.go:1504` (`Select`) | clamp only `[0, len]` |
| open caret | `surface/content.go:731-762` | correct for non-empty LF/CRLF, wrong for empty frontmatter and BOM (threshold 0) |

Mouse hit-testing, Home/End, Up/Down, page jumps that go through leaves, and
block drag/drop are **aware** (they walk `leaves`, which excludes the block) —
a click at the top of the page lands on the H1 (`caret=37` in the probe, the
heading text).

### FM-003 — the blank line on save

Reproduced twice: at the API and through the real autosave
(`native/nativeui` scratch, removed):

```
SAVE in="# Atlas Overview\n\nBody.\n"
 ->1="---\ntype: \"note\"\ntags: []\naliases: []\ncreated_at: \"\"\nupdated_at: \"2026-12-06T12:00:00Z\"\n---\n\n# Atlas Overview\n\nBody.\n"
 ->2 same                                                      idempotent=true

SAVEAPP round 1 disk="---\naliases:\n  - Atlas Overview\ntype: \"note\"\n...\n---\n# Atlas Overview\n\nBody.\nedit1"
SAVEAPP round 2 disk="... updated_at ...\n---\n# Atlas Overview\n\nBody.\nedit1edit2"
```

So:

- a note **with** frontmatter never gains a blank line after the fence; only
  `updated_at` changes. The separation it has is preserved;
- a note **without** frontmatter gains a whole core block plus the `\n\n`
  separator on its first managed write. `EnsureCore`
  (`frontmatter.go:227-260`) returns
  `"---" + nl + keys + nl + "---" + nl + nl + src` (line 257). The
  blank line is deliberate, and with the YAML hidden it becomes the first
  visible line of the page: the H1 moves from `y=0` to one line + heading
  margin (`38.4` px in the layout probe);
- the properties source-mode writer repeats the same rule
  (`properties.go:249-251`, `end == 0` → trim + `"\n\n"`);
- **the insertion is not repeated on later saves**: it is guarded by
  `d.End == 0`, which becomes false after the first write, and `SetTyped` only
  rewrites the existing value. I tried three writes at the API and two real
  autosaves at the app level; no accumulation.
- one oddity: for an **empty** pair (`---\n---`) `EnsureCore` inserts a blank
  line *inside* the block, right after the opening `---`
  (`sep = "\n"` because `d.body == ""`), producing
  `---\n\ntype: ...\n---\n`. It is idempotent and stays inside the YAML, but it
  is not what "keep the block as authored" should do.

The user's "the separator is being added again on each save" is therefore
**not reproduced**; "added to notes that never had frontmatter" **is**.
One plausible way to observe repetition without a bug is undo: the system patch
folds into the previous history entry
(`muse-editor/text/session/system_patch.go:104`), so undoing the edit also
removes the inserted block, and the next save re-inserts it — the file changes
again, but the bytes are the same as the first time.

The layout half is also red at HEAD: `TestHiddenFrontmatterDoesNotAddAClosingDelimiterBlankLine`
(`frontmatter_visibility_test.go:12-33`) fails for `blanks = 1` because it
expects the H1 at `padTop + 1 line` (24) and gets `38.4` (the blank line plus
`HeadingTopMargin`). Whether that test encodes the intended layout or was
already wrong before this branch was not determined (no bisect).

## 3. Every place that must know about the frontmatter

| consumer | where | consults the range? | evidence |
|---|---|---|---|
| painting, WYSIWYG | `production_editor.go:908-922` + `document_projection.go:490` | **yes**, display filter (`HideFrontmatter && threshold > 0`) | leaves drop the `frontMatter` block |
| painting, source mode | same, option false | shows it, but as plain prose with no mark | `frontmatter_visibility_test.go:34-49` |
| parser/mask (all block offsets) | `source.go:59-76`, `maskFrontMatter:258` | **yes**, `[0, frontEnd)` blanked, offsets preserved | outline/rail/search offsets stay byte-true |
| parser incremental fast path | `production_editor.go:893-905` | **yes**, compares `source.FrontmatterEnd` before `Edit` | falls back to `Set` when the fence moves |
| caret, first/last/Home/End/Up/Down | `production_editor.go:1359-1390`, `input_production.go:840-866` | **yes**, via filtered leaves | `Cmd+Home → 38` |
| caret, vim `gg` | `vim_adapter_host.go:284` | **no** | `gg → 0`, no caret rect |
| caret, open | `surface/content.go:731-762` | partly (empty pair, BOM → 0) | FM-004 |
| selection, select all | `input_production.go:770-780` | **no** | selects `---\n…` |
| selection, search/backlink target | `production_editor.go:1504`, `operations_host.go:98,121` | **no** | `Select(3,10)` selects `\naliase` |
| hit-testing / click | `setCaretAtPoint`, `leafAtPoint` | **yes**, leaves | click at top → H1 |
| vim `/`, `n` | `vim_adapter_host.go:759-762` | **no** | match at 17 |
| find/replace (Cmd+F) | `search/findreplace/state.go:102`, `host.go:118` | **no** | scans/replaces the YAML |
| vault full-text search | `vault/index/parse.go:76`, `index.go:340-345` | **no** (`SearchText = source`) | hits inside the YAML |
| outline sidebar | `app.go:2582-2590` (`Navigation.Headings`) | **yes** (masked parser) | body offsets |
| rail ticks | `production_layout_host.go:1248-1252`, `:1281` from leaves | **yes** | body offsets |
| wiki `#heading` links | `app.go:2860-2868` | **yes** (masked parser) | body offsets |
| backlinks | `vault/index/parse.go:74` (`parseLinks(..., body, ...)`) | **yes** (body slice) | body offsets |
| block drag / drop | `block_drag.go:192`, `drop_insert.go:86` | **yes**, refuses | — |
| copy / cut | follows the selection | **no** own check; inherits select-all | FM-001 |
| undo/redo | session history over source | no range notion; system patch folds into previous | see FM-003 |
| folding | `foldHidden`, `foldSections`; fm leaf is `kRaw` | not applicable (never folded), but also not protected | — |
| line numbers | none in this editor (the gutter is fold/handle, `gutter_column.go`) | n/a | — |
| scrollbar extent / scroll | layout from leaves | **yes** | hidden block takes no height |
| autosave / dirty range | writes the whole buffer (`workflows.go:176-194`) | no range; saves whatever the YAML holds | FM-005 |
| properties panel | `application/document/inspector.go:53-60` | **yes**, own parser (`End`) | separate authority |
| properties YAML source | `properties.go:223-252` | **yes**, but BOM/empty diverge | FM-004 |
| app options | `app.go:963-968` + `properties/native_adapter.go:47-49` | **no** — derives from global image state | FM-002 |
| title | `frontmatter.Title` | **yes** | — |

## 4. Invariants that should hold, and which do today

1. **No caret position inside `[0, bodyStart)` while the block is hidden.**
   False today: `gg → 0`, select-all → 0, vim search → 17, find/replace →
   YAML offsets, `NavigateToRange` → any offset. Tests:
   `TestFM001*` (red).
2. **The page's first painted line is the body's first line.** Holds for a
   normal non-empty LF/CRLF block (the H1 is at `y=0` when no blank line
   follows). False for a BOM (`hideFMEnd = 0`, YAML painted,
   `HideFrontmatter=true`) and, in a different way, for an empty pair (paint
   hides it, but the *parser* still reads `---\n---` as two rules, so search and
   headings inside that prefix would be body).
3. **Opening the same note twice renders the same page.** False across an image
   document (FM-002). This is the invariant the user's sequence violates.
4. **Save is byte-idempotent.** Holds for `UpdateManagedTimestamp`/`EnsureCore`
   after the first write (`->2 == ->1`), and for the real autosave except
   `updated_at`. It does **not** hold as "save does not change bytes the user
   did not edit": the first save of a plain note inserts the core block and its
   separator.
5. **The hidden region is never edited.** False: `gg` then `x` removes the
   fence's first `-`; the block then parses as body and the YAML appears on the
   page. The same is reachable by select-all + type and by replace-all.
6. **One frontmatter range, agreed by every layer.** False: `Parse.End`,
   `source.FrontmatterEnd`, `symbols.BodyStart`, `hideFrontMatterEnd`, and
   `frontmatterEnd` in `vault/index/parse.go:267` are five computations with
   two conventions and two input classes they do not handle.
7. **The properties panel and the page agree about the document.** False for a
   BOM: the panel sees no frontmatter (`Fields=0`, `YAMLSource` fabricates
   `---\n---\n`) while the page paints the real YAML.
8. **A search hit is a place the user can be taken to.** False: hits inside the
   YAML have no painted caret and may be "replaced" invisibly.

## 5. Options, with costs

None of these is implemented here.

### A. A document-owned hidden region `[frontmatterStart, bodyStart)`

Put the range in the session/document model (`text/session` in the sibling
module needs a `CaretDomain` or a content-range list; the host's
`editormodel.Session` can carry it), derive the parse mask, the paint filter,
and all clamping from it. `setCaret`, `Select`, `SelectAll`,
`NavigateToOffset/Range`, the vim adapter (`CommandFirstLine`), find/replace,
and the search jump all ask one function whether an offset is addressable.

- Touches: external `text/session`, `markdown/source`, `editor/*` navigation,
  find/replace host, vault search text, plus every caller of `Parse.End`.
- Fixes: FM-001 completely (one clamp, not eight), FM-005's *navigation* half,
  FM-004 if `Parse` becomes the single source of the range.
- Does not fix: FM-002 by itself — visibility would still have to be a
  document/session property, not an `Options` field, or the same widget-state
  leak returns. It also does not fix the save separator.
- Risk: high. It changes the meaning of "selection is a source range", which
  copy, undo, the table/math sessions, IME, and the block projector all rely
  on. Search and outline offsets are already byte-true (masking), so they
  survive *if* the range only restricts carets/selections and does not renumber
  bytes. A safe first step is a clamp helper used by the offenders, keeping
  offsets unchanged.

### B. Paint-level hiding plus navigation clamping (smallest)

Keep the current filter, but (1) compute `HideFrontmatter` per document and
recompute it on image close / tab activation (`imagedocument.Controller` needs
an `OnClosed -> configureActiveNote`, and `activateTabPane`'s early return
should configure), (2) make `gg` use `firstStop()`, (3) clamp
`Select`/`SelectAll`/`NavigateTo*`/find-replace/vim-search to `bodyStart` when
hidden, (4) filter vault search and find/replace to the body when hidden.

- Touches: ~10 call sites in `editor/*`, `search/findreplace`, `vault/index`,
  `nativeui/app.go`, `tabs_navigation.go`.
- Fixes: FM-001 (by enumeration), FM-002, the visible part of FM-005.
- Does not fix: the BOM/empty-pair divergence (FM-004), the two-authority
  problem, the source/save separator. New navigation paths will keep having to
  remember the clamp.
- Risk: low, and it is testable with the two tests already added. The main risk
  is product behaviour: Cmd+A would no longer copy the YAML, and a user who
  deliberately searches for an alias value would stop finding it in the body
  (aliases are still indexed as metadata, so alias navigation survives).

### C. Frontmatter as a real block with its own renderer (collapsible)

Keep the `frontMatter` leaf always, render it as a collapsed "Properties" chip
or a one-line gutter mark, and let the existing fold machinery
(`foldHidden`, which already removes leaves from layout and from
`firstStop`/`lastStop`) own the collapsed state.

- Touches: paint/layout, `production_layout_host.go`, the fold state (keyed by
  source line, cleared on edit), and the navigation that already skips folded
  leaves.
- Fixes: the "marked in source view" expectation; gives the block a visible
  identity; makes `gg` land on the chip instead of nowhere if the chip is
  addressable; removes the need for a separate `hideFrontMatterEnd` because the
  leaf bounds are the range.
- Does not fix: FM-002 unless visibility becomes document state; FM-003; the
  search/replace rewriting the YAML; the BOM parse.
- Risk: medium. Folds are presentation state keyed by `lineStart` and cleared
  whenever the source moves; making the frontmatter a fold means an edit inside
  the YAML can unfold it. The layout would also need a rule for the collapsed
  chip's height, which interacts with the existing "no vertical gap" test.

### D. One canonical range (prerequisite for A/B/C)

Move `FrontmatterEnd` into `document/frontmatter` (or make `source` call it),
delete the duplicate empty-pair rule, handle BOM in one place, and make
`symbols` reuse it. Add a table test over `{LF, CRLF, BOM, empty pair,
unclosed, indented fence, `...` terminator}` asserting `Start=0`,
`End=bodyStart`, and that every layer returns the same threshold.

- Touches: `document/frontmatter`, `muse-editor/markdown/source` (external),
  `symbols`, `vault/index`.
- Fixes: FM-004, invariant 6 and 7; removes the "two parsers, one byte apart"
  trap; makes the BOM case fail closed (visible frontmatter) instead of
  silently painting it.
- Does not fix: anything about the caret domain or the image leak.
- Risk: low-to-medium; it changes a public function in the sibling module and
  will move a few tests, but it is the cheapest way to stop the classes of bug
  that all three symptoms share.

## What I could not determine

- The screenshot at
  `/Users/zane/.dsh/attachments/v1/objects/af1d089846fbd5c8c7b9bc59224095d4b410e875c18dd6050cdfd14a14bc7383`
  was not readable from this sandbox, so the pixel description is inferred from
  the leaves and the existing paint tests, not from the image.
- Which exact click sequence the user performed: the "note already had a tab"
  path (step E) and the "note opened while the image is still on screen" path
  (step G) both reproduce, but there is no event log to say which happened.
- Whether `TestHiddenFrontmatterDoesNotAddAClosingDelimiterBlankLine` was green
  before this branch. It is red at HEAD; I did not bisect, and the test may
  encode a layout expectation (no heading margin above a body that starts with
  blank lines) that was never true.
- The BOM properties-panel write was exercised at the `frontmatter` API level
  only (`YAMLSource`/`ReplaceYAMLSource`), not through the UI.
- Whether any product surface other than `App` calls
  `ReplaceYAMLSource`/`EnsureCore` in a way that could turn the one-time
  separator into a repeated one; I found only the two writers above.
- The two pinned tests are red **by design**; they assert the invariant, not
  today's behaviour. `TestFM001*` and `TestFM002*` should go green with the fix,
  and no product code was changed to make them pass.

## Reproducing

On the audit branch `lab/frontmatter-audit` these were red by design; on
`lab/frontmatter-fix` the same commands are green:

```
cd native
go test ./nativeui/workbench/features/editor -run 'TestFM001' -count=1   # fm-001
go test ./nativeui -run 'TestFM002|TestFM003' -count=1                  # fm-002, fm-003
go test ./document/frontmatter/ -count=1                                # the span's rules
go test ./vault/index/ -run TestSearchDoesNotMatchFrontmatter -count=1   # fm-005
go test ./nativeui/workbench/features/search/findreplace/ -count=1       # fm-005
```

## 6. What shipped on `lab/frontmatter-fix`

Base: `lab/inset-scale` at `20c0e749` (image tabs and a search-pane fix landed
after the audit base; the work was rebased onto it). Three commits:
`ae9fd51c` (`fm-001`, `fm-004`, `fm-005`), `62a752d7` (`fm-002`), `ac26a117`
(`fm-003`, test only), plus this document.

### 6.1 The canonical span

`native/document/frontmatter/span.go:34`:

```go
type Span struct { Start, End, BodyStart int; Has bool }

func SpanOf(src string) Span                    // the only scanner
func Opens(src string) bool                     // "---" + break, closed or not
func (s Span) YAMLRange(src string) (int, int)  // content between the delimiters
func (s Span) YAML(src string) string
func (s Span) Body(src string) string
func (s Span) Mask(src string) string           // same length, block blanked
```

The rules are in the package doc comment and on `Span`; the table is the test
table (`span_test.go:TestSpanOfEdgeCases`):

| case | Has | Start | End | BodyStart | YAML |
|---|---|---|---|---|---|
| with frontmatter, LF | true | 0 | index of the closing line's `\n` | End+1 | between the delimiters |
| without frontmatter | false | 0 | 0 | 0 | — |
| empty pair `---\n---\n` | true | 0 | 7 | 8 | empty |
| empty pair closed by `...` | true | 0 | 7 | 8 | empty |
| BOM + block | true | 0 | as above | as above | after the opening line; the BOM is inside the span |
| BOM, no block | false | 0 | 0 | 0 | — |
| unterminated fence | false (`Opens` true) | 0 | 0 | 0 | — (Parse reports the missing delimiter) |
| a lone `---` (no break) | false | 0 | 0 | 0 | — |
| `----` first line | false | 0 | 0 | 0 | — |
| CRLF | true | 0 | `\n` index (the `\r` is inside the span) | End+1 | CRLF content |
| trailing spaces on a delimiter | true | 0 | as above | as above | trailing spaces are delimiter, not body |
| indented `---` inside a block scalar | does not close | | | | the block continues |
| closing line ends the file | true | 0 | len(src) | len(src) | — |

`Parse` is built on the span (`frontmatter.go:93`): `Document.Start` is the
span's start and `Document.End` keeps its old meaning, the body start, so the
properties panel, the inspector and the vault index keep their API. `Span.Mask`
is how search reads a note without seeing the block while keeping every byte
offset.

Behaviour changes that follow from the rule, deliberately:

- the empty pair is frontmatter everywhere now, so with hiding off it is a
  block of source, not two thematic breaks. The old test
  `TestHideEmptyFrontmatterKeepsDefaultTwoRulesAndMapsBodyCaret` became
  `TestEmptyFrontmatterIsCanonicalAndMapsBodyCaret`;
- an **indented** closing marker no longer closes the block (it is block-scalar
  content). `symbols` already worked this way; `Parse` now agrees;
- trailing spaces/tabs on either delimiter are tolerated;
- a BOM is recognised, and a block created for a BOM note is written *after*
  the BOM (`EnsureCore`, `insert`, `ReplaceYAMLSource`);
- an unterminated opening fence is not frontmatter: `Parse` still reports an
  error for the properties panel, but no byte is hidden or truncated.

### 6.2 Consumers changed

| consumer | where now | what changed |
|---|---|---|
| parse + YAML projection | `document/frontmatter/frontmatter.go:93` | `Parse` on `SpanOf`; `Start`/`End` from the span; BOM-aware block creation |
| properties YAML block | `document/frontmatter/properties.go:223`, `:232` | `YAMLSource`/`ReplaceYAMLSource` on the span; new blocks after a BOM |
| parser mask + edit fast path | `workbench/.../editor/production_editor.go:303`, `:872`, `:902` | the editor caches `e.frontmatter` in `sync`; `Set`/`Edit` compare `span.End` instead of `source.FrontmatterEnd` |
| hide filter | `production_editor.go:916` | drops leaves at `span.BodyStart`, phantom at `BodyStart` |
| layout first block | `production_layout_host.go:1375` | counts body blank lines from `BodyStart` (the old one-byte newline skip is gone) |
| open caret | `workbench/.../editor/surface/content.go:742` | starts at `BodyStart` |
| caret and selection setters | `workbench/.../editor/editor_api.go:153`, `:160`, `:167` | clamp to the body while hidden |
| `setCaret` | `production_editor.go:1444` | clamp at the single choke point (covers clicks, IME, tables, block drag) |
| select all | `input_production.go:776` | anchor at the body |
| search/outline jumps | `operations_host.go:103`, `:124` | `NavigateToOffset/Range` clamp |
| vim `gg` | `vim_adapter_host.go:286` | `firstStop()`, then line count |
| vim search and highlights | `vim_adapter_host.go:767` | reads `Span.Mask`, so nothing matches inside |
| find/replace | `search/findreplace/state.go:99`, `:106`; `host.go:79` | matches filtered at `BodyStart`; replace-all cannot see the block |
| vault full-text search | `vault/index/parse.go:77`; `index.go:27`, `:362` | `SearchText` is the masked body; hits before `BodyStart` are skipped |
| symbols bounds | `symbols/frontmatter.go:63` | delegates to `SpanOf` |
| app visibility | `nativeui/app.go:900`, `:912`, `:1376` | the option is derived from the document the editor holds |
| pane seeding | `nativeui/app.go:852` | the new pane is configured from the note it will hold, not the focused document |
| active note | `nativeui/app.go:1384` | `configureActiveNote` reads the pane's own snapshot |
| properties projection | `properties/native_adapter.go:50` | the "image document is open" flag no longer makes the note "not Markdown" |

`HideFrontmatter` is still a boolean on the editor, but it is now a *derived*
value for a specific document: `editorOptionsFor(path, source)` sets it from
that note's own `SpanOf`/`Parse` plus the source-mode preference. A reconfigure
that belongs to another surface (`view.go:374`, `app.go:2442`) recomputes the
same answer because it reads the pane's snapshot, and a pane opened while an
image tab is active is seeded from its own note.

### 6.3 Tests

| rule | test |
|---|---|
| the span's edge cases and the mask's offsets | `document/frontmatter/span_test.go` (`TestSpanOfEdgeCases`, `TestParseAgreesWithSpan`, `TestMaskKeepsOffsetsAndHidesTheYAML`, `TestNewBlockGoesAfterTheBOM`) |
| `gg` on the body's first line for a block, empty pair, BOM, CRLF, no block | `editor/frontmatter_hidden_region_test.go:TestFM001VimGGOnEveryFrontmatterShape` |
| no caret, selection or jump inside the block | `TestFM001VimGGLandsInsideTheHiddenFrontmatter`, `TestFM001NavigationCannotEnterTheHiddenFrontmatter`, `TestFM001SelectAllSelectsTheHiddenFrontmatter` |
| vim search cannot match the block | `TestFM001VimSearchFindsTheHiddenFrontmatter` |
| empty pair and unterminated fence paint no raw delimiter | `TestFM001EmptyPairAndUnterminatedFencePaintNoRawDelimiter` |
| hidden metadata renders like the body alone | `editor/frontmatter_visibility_test.go:TestHiddenFrontmatterRendersLikeTheBodyAlone` |
| hide survives an image, both orders, tabbed or not, tab or overlay | `nativeui/frontmatter_image_tab_test.go:TestFM002HideSurvivesTheImageInBothOrders` (4 subtests) and the pinned `TestFM002ImageDocumentClearsTheNotesHiddenFrontmatter` |
| the page is identical before/after an image tab | `TestFM002PageIsIdenticalBeforeAndAfterAnImageTab` |
| find/replace cannot match or rewrite the block | `findreplace/state_test.go:TestSyncDropsMatchesInsideTheHiddenFrontmatter`, `host_test.go:TestHostReplaceAllLeavesTheHiddenFrontmatterAlone` |
| vault search cannot match the block | `vault/index/index_test.go:TestSearchDoesNotMatchFrontmatter` |
| saving twice adds/removes nothing | `nativeui/frontmatter_save_test.go:TestFM003SavingIsIdempotent` |

Two deliberate test changes, with the measurement:

- `TestHiddenFrontmatterDoesNotAddAClosingDelimiterBlankLine` expected the H1 at
  one line per blank (24 px at 16 px/1.5) and got 38.4. The same body with no
  frontmatter at all renders at 38.4 too (blank line 24 + heading top margin
  14.4), so the test was asserting a margin rule that never held, not a
  frontmatter defect. It is now `TestHiddenFrontmatterRendersLikeTheBodyAlone`,
  comparing the hidden page leaf for leaf against the body alone.
- the empty-pair test above, because the empty pair is canonical frontmatter now.

The `gg` assertion in the pinned test changed from "caret equals `firstStop()`"
to "the caret's line is the body's first line": vim normal mode snaps a caret to
the line's first non-blank, so the fix lands on the heading's line start (36)
rather than the text after its marker (38). Both are outside the hidden block;
the line is what "the first line" means.

### 6.4 Renders

`TestFM002PageIsIdenticalBeforeAndAfterAnImageTab` captures the window before
the image tab, opens it, closes it, re-activates the note and compares pixels:
identical. It compares from y=60 down, because the tab strip above the page is
chrome and **has a pre-existing bug on the base**: a closed tab's pill stays
drawn. Reproduced with a plain note tab as well (close one of two notes; the
tab state has one tab, the strip still lists the closed one), so it is not
caused by frontmatter or by this branch. The note's page — header row, H1, body
and caret — is byte-identical.

### 6.5 Builds and the failing set

- `go build ./...`, `go build -tags stylelab ./...` and
  `go build -tags fontlab,stylelab ./...` all pass.
- Tests: the failing set is **the base's**, minus the one frontmatter layout
  test this branch replaced. Editor tree: 32 failures on the base, the same 31
  here, set for set. `nativeui`: the same names on both, with one flake each
  way — the base's `TestNavTreeIconPickerFiltersAndPersistsVaultRelativeChoice`
  passed 3/3 here, and `TestOneClickOnARailRowJumpsAndSettles` failed once in
  the full run here but passed 5/5 alone. They are table/vim-table pointer
  tests, hover previews, header fade, tab previews, torn-out windows and
  font-weight shots — none touch frontmatter, and each was reproduced on
  `20c0e749` before the branch's changes. The stable list:

```
editor: TestAppEditWaitsForPaint, TestAPressOnARowHandleKeepsTheView,
TestATableIsDraggedByItsGutterGrip, TestCalloutThemeShots,
TestCellMenuDrawsAKebabWhileHandlesKeepTheGrip,
TestDocumentVerticalSelectionCrossesTableAtomically,
TestEveryColumnHandleKeepsPointerCaptureAcrossPressedFrames,
TestFourthRowPartialSelectionRoundTrip,
TestHeadingSpacingKeepsDocumentStartAndSeparatesTitleFromSections,
TestHoveredRowHandleDrawsTheSixDotGrip,
TestLowercaseVLongTableHorizontalRowWrapAndBidirectionalFocus,
TestLowercaseVReenteredTableReprojectsSuspendedRegionToCaret,
TestMarkdownLinkCodeAndMarkColorsFollowAccent, TestMarkdownStyleFixture,
TestMousePlacementOnTheFirstLineDoesNotRevealTheTop,
TestRowVisualSelectionReversesAcrossContentBridge,
TestSaveActionsCommitSaveAsThroughApplicationWorkflow,
TestScrollCompensationSurvivesReveal,
TestSmoothCursorNavigationRebasesFromCurrentVisualPosition,
TestSmoothCursorOnlyTracksModalNormalNavigation,
TestStructuralSelectionCanLeaveDocumentEdge,
TestTableBoundaryTextDragStaysSeparateFromHandleReorder,
TestTableOverlayControlsRouteActualMixedScroll,
TestTableOverlayControlsRouteActualVerticalScroll,
TestTextVisualHFromBodyLicenseAcrossWrappedTableTracksSelectionState,
TestTheControlGoesWithThePointer, TestTheGhostOfATableIsTheGrid,
TestThreeRowStructureRetracesEveryStep,
TestVimMotionAcrossInlineMathKeepsItsDestination,
TestVimVisualTextSelectionPromotesAcrossCellsAndStaysStructural,
TestVVisualCrossCellThenLeaveTableKeepsCellProjection
nativeui: TestClickingNeverMovesTheShell, TestClosingOneWindowLeavesTheOtherAlone,
TestEditorOptionsKeepProductionCapabilitiesAndFrameInsets,
TestHeaderFadeOffCoversTheHeader, TestTabPreviewCardAndTooltipAreAlternatives,
TestTabPreviewDwellQuickPassAndGrace, TestTabPreviewMirrorsTheTabsOwnScroll,
TestTabPreviewOneCardTravels, TestTabPreviewPageCache,
TestTabPreviewShowsTheLiveBuffer, TestTheSourceWindowKeepsShowingTheTornOutNote,
TestTwoWindowsShowDifferentNotesOfOneVault,
TestVaultDocumentPathHeaderIsVaultRelative,
TestWikiAnimatedImageHoverAdvancesThumbnailFrames,
TestWikiHoverPreviewFollowsTheScrollingPage,
TestWikiImageHoverShowsThumbnailBeforeFullPreviewClick
(`TestOneClickOnARailRowJumpsAndSettles` is flaky and not reproduced alone.)
```

## 7. What remains for C — the collapsible frontmatter block

C is now a presentation change, not a plumbing one: the span is canonical and
`BodyStart` is the one range.

- **Render the leaf that already exists.** `buildLeaves` creates a raw
  `frontMatter` leaf for `span.Has` notes; the hide filter is what removes it.
  Keep it and give it a collapsed renderer (a one-line "Properties · N fields"
  row, or a chip in the gutter) instead of adding a second representation.
- **Replace the boolean with a presentation state.** `HideFrontmatter` becomes
  `FrontmatterPresentation{Expanded, Collapsed, Source}`. `expanded` and
  `source` make `BodyStart()` return 0 (the block is addressable and edited in
  place); `collapsed` returns the span's body start and the clamps already
  written here keep working unchanged. The properties panel's source mode
  selects `source` rather than flipping a separate flag.
- **Own the collapsed state in the document, not the fold cache.** Folds are
  keyed by a heading's `lineStart` and cleared whenever the source moves; the
  frontmatter's collapsed state should live beside the span (or be keyed by
  `span.End`) so typing in the block cannot unfold it by accident.
- **What it fixes that B does not**: the "marked in the source view" expectation
  (the block gets an identity on the page), and `gg` landing on a visible
  affordance instead of merely being clamped away from it.
- **What it does not fix**: fm-003's save-time block creation (a product call);
  the BOM/indented-marker rules are already canonical and stay.
- **Risk**: the layout must reserve the collapsed row's height and interact
  with the existing "hidden frontmatter leaves no vertical gap" rule; the rail
  and outline offsets are unaffected (they are body byte offsets and the span
  does not renumber anything). The tests from §6.3 are the regression net:
  parameterise the `gg`/clamp/render tests by presentation instead of writing
  new ones.
