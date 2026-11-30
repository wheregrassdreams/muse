# Block capabilities

## Thesis

A block does not need a bigger interface; it needs a small, fixed vocabulary
for the questions the UI is already asking it. Today the editor answers those
questions by switching on a leaf's kind in 151 places, and the same question —
"is this one picture and nothing else?" — is asked from five files. This
proposal turns each question into a named capability (`Draggable`, `Expandable`,
`HoverCard`, `CopySource`, `Clickable`, …), computes the block's capabilities
once per frame from a registry keyed by kind plus per-block overrides, and
replaces kind switches at the *decision* sites with `caps.Expandable()` /
`caps.CopySource()`. Conditional behaviour does not become a flag on the block:
it becomes a **policy** value (`ExpandPolicy`, `HoverTrigger`) that the
framework resolves from the frame's trigger state. Capabilities describe what
can be asked; they do not draw, move, or edit anything. The renderer and input
layer keep doing the work.

Two rules keep it honest: a block with no `Clickable` falls back to the caret,
and a capability that exists only to justify one `if` is not a capability.

The first slice adapts four existing surfaces — copy, expand, hover card,
click — without changing a pixel of their behaviour, so the vocabulary can be
judged against real call sites before it spreads.

---

## 1. Today's state, measured

Measured on `feat/block-capabilities` at `ed4c34e` (cut from
`ui/redesign-20261128`). Counts are non-test occurrences unless stated.

### 1.1 The markers

| marker | where it lives | non-test sites | files | who decides |
|---|---|---|---|---|
| `pictureBlock` | `navigation_host.go:1460` | **17** | 5 | "one picture, nothing else" |
| `objectOpen` | `display_projection.go:159` | **7** | 2 | whether an inline object shows its source |
| `tableSourceOpen` | `image_slot.go:396` | **5** | 3 | whether a raw leaf is the open table's source |
| `sourceOpen` | `navigation_host.go:1518` | **9** | 3 | whether a block shows its Markdown |
| `sourceOK` (state) | `production_editor.go:507` | **12** | 4 | the open source block, by line |
| `blockSpanAt` | `block_drag.go:919` | **4** | 1 | the top-level block a move carries |
| `VimHostAt` / `vimHostForLeaf` | `vimhost.go:201` | **8** | 2 | whether Vim can enter a block |
| `wholeBlock` | `navigation_host.go:1449` | **4** | 2 | whether a block is one unit of source |
| `selectedBlock*` | `production_editor.go:307` | **7** | 4 | whether a block is block-selected |
| `hoverLink` (state) | `production_editor.go:418` | **15** | 4 | which link is hovered |
| `inlineMath` | 7 files | **25** | 7 | which formula is active, and its preview |
| `imageVimHost` | `vimhost.go`, `image_slot.go` | **10** | 2 | the picture's virtual lines |
| `kTable` mentions | editor package | **56** | — | table identity, everywhere |
| `kMath` mentions | editor package | **22** | — | maths identity, everywhere |
| kind equality checks | editor package | **151** | **32** | — |
| `switch … .kind` | editor package | **17** | — | — |

`tableBlock` does **not** exist. Tables have no predicate at all: every site
writes `l.kind == kTable` or `l.tab != nil`. That is the clearest evidence
that the vocabulary is missing rather than merely scattered.

`Copyable` / `Flavours` / `blockcopy` do **not** exist either. Copy is not yet
a block abstraction: `Editor.Copy` (`inline_editor_format.go:481`) reads the
selection, asks `selectionParts`, and special-cases a table region inside the
loop; `copyImageObject` (`media_controls_host.go:119`) hand-builds an
`![[…]]` embed and writes the clipboard itself.

### 1.2 How many places ask the same question

The five that repeat most:

1. **"Is this a picture block?"** — asked by Vim entry (`vimhost.go`), pointer
   entry (`input_production.go:234`), the source action (`image_slot.go:106`),
   block accounting (`production_editor.go:876`), and navigation
   (`navigation_host.go:1526`). Five files, 17 sites, each reconstructing the
   same condition from `kind`, `view.disp.pieces`, and `aloneImage`.
2. **"Is the source showing?"** — `objectOpen` (builder), `sourceOpen`
   (editor), `tableSourceOpen` (slot), `sourceOK`/`sourceAt` (state), plus the
   projection's `RevealSource` copy at `display_projection.go:538`. The state
   was copied into the builder because the builder cannot ask the editor.
3. **"What is the top-level block here?"** — `wholeBlock`, `blockSpanAt`, and
   the drag's two calls into it; selection (`input_rectangle.go:201`) has its
   own `u.kind == kTable || u.table != nil` version of the same thought.
4. **"Can Vim stand here?"** — `VimHostAt`/`vimHostForLeaf` answer for pictures
   only, but `vimBlockWalkActive`, `noteVimBlockCaret`, `vimImageAnimation`,
   and the paint path each re-check `pictureBlock`/`vimImageEnter` before
   asking.
5. **"Which link is hovered, and when does its card open?"** — `hoverLink`
   state, `linkRangeAt`, `wikiLinkHoverAt`, `setWikiHover`, and the app's
   `linkpreview.Controller` (dwell + leave delays). The inline-maths preview
   has a parallel but separate path: `PreviewAllowed` in
   `media_inline_math_preview_host.go:29` decides from `focused`,
   `isComposing`, and `PreviewHidden` whether the card shows. Two popovers,
   two trigger mechanisms, no shared name.

### 1.3 What this costs today

- A new block kind must be taught to 17 switches and 151 comparisons; the
  compiler helps with none of them.
- A behaviour added to one kind (say, dragging a code fence) is invisible to
  the other surfaces unless every predicate is found by grep.
- Conditions that are policies are written as booleans at each site, so
  "expand when the caret enters" and "expand on a click" cannot share a test.

### 1.4 The questions nobody named yet

A pass over the rest of the editor and shell for behaviour still chosen by
kind. Counts are the kind checks or predicate uses the capability would
replace. The verdict is whether the question is a capability — a fact the UI
can ask — or work that must stay where it happens.

| candidate | what it would answer | sites today | verdict |
|---|---|---|---|
| `Clickable` | what a press means | **7**: image press, wiki-link press, three table-cell press paths, footnote target, task box | **Framework.** The fallback ("no opinion → caret enters") is what makes it safe. |
| `Editable` / `Atomic` | can the caret enter at all; can the block split or merge at its edges | **12**: `wholeBlock` 4, the Enter/Backspace kind switches 6, `blockRangeAt` 2 | **Framework, later.** Highest payoff and highest risk: the rules are the leaf decomposition itself. |
| `DropTarget` | which payloads a block accepts and what a drop means | **4** kind checks in the three drop paths, plus the `dnd.Zone` table the block paths bypass | **Framework.** `dnd` already asks `Zone.Accepts`; blocks are the one place the question is re-decided. |
| `Resizable` | whether a width handle exists and what range it may write | **3**: the image grip, two table column-width paths | **Framework, thin.** Handle geometry differs; "can this be resized, within what bounds" is shared. |
| `Foldable` | fold state and toggle | **22** `foldHidden` uses in **12** files | **Framework, thin.** Presence and toggle are shared; the section model stays editor-wide. |
| `Searchable` | how a find-in-note hit maps inside the block | **12** match/kind sites | **Outside.** Search is a document projection; a hit is a range, not a block question. |
| `Anchored` | where chrome (grip, action row, card, popover) floats | **17** anchor sites | **Outside for now.** It needs `ui.Rect`, which would break the UI-free rule, and each surface anchors differently. |
| `Focusable` | what "focused" means for the block | **25** `focused` mentions, one editor focus | **Reject today.** The editor is one focus target; per-block focus is not a real question yet. |
| `MenuSource` | the block menu derived from capabilities | **14** kind-gated actions: the image row, table align menu, code label, fold chevron | **Framework, after the slice.** The most visible payoff: "copy" appears because `CopySource` exists, not because the kind is a table. |
| `Measurable` | a height estimate for layout | **10** `EstimateHeight` uses, all collection/preview | **Outside.** The editor measures by laying out; estimates belong to the grid. |
| `Zoomable` | pan/zoom state | **19** zoom/diagPan mentions, one block kind | **Outside.** One kind is not a vocabulary, and an image's zoom and a diagram's pan have different rules. |
| `Diagnosable` | an error state to show in chrome | **30** missing/failed mentions | **Maybe.** The chrome wants "this block is broken"; the message is kind-specific. Wait for two surfaces to ask the same question. |
| `Tooltip` | hover text for a block | **43** in shell/tabs, **0** on blocks | **Reject.** No block tooltip exists; a capability invented for a feature that does not exist is the abuse case in §4. |

Ranked by (switches collapsed) × (risk), three after the first slice:

| rank | capability | collapsed | risk | why this order |
|---|---|---|---|---|
| 1 | `DropTarget` | 4 | low | Finishes the drag story; `dnd` already speaks this vocabulary, so the adapter is small. |
| 2 | `Resizable` | 3 | low | Two handles, one question, no new state; can land independently. |
| 3 | `Diagnosable` | 30 mentions | low | Two surfaces already show an error (missing image, failed formula); naming it lets the chrome ask once. |
| — | `Editable` / `Atomic` | 12 | high | The real prize, but it moves the leaf decomposition; it waits for §6's answer. |
| — | `MenuSource` | 14 | medium | **Done in this slice**, through the provider. |
| — | `Foldable` | 22 | high | The count is large but the section model is editor-wide; a capability here would mostly rename `foldHidden`. |

---

## 2. The abstraction

Package `native/nativeui/workbench/framework/blockcaps` (no UI import). The
adapters stay in `features/editor`, where the private `leaf` lives.

### 2.1 Capabilities are small interfaces

```go
type Capability interface{ Name() Name }

type Draggable interface {
    Capability
    DragPayload() Payload // what a move carries, opaque to the framework
}
type Selectable interface {
    Capability
    SelectRange() Range // the source the UI may select as one unit
}
type Expandable interface {
    Capability
    ExpandState() ExpandState
    ExpandPolicy() ExpandPolicy
    ExpandLayout() ExpandLayout // keep lines (rows) or wrap (prose)
    ToggleExpand() bool         // true when the block's own state changed
}
type HoverCard interface {
    Capability
    CardFor(target CardTarget) (CardSpec, bool)
}
type CaretHost interface {
    Capability
    Lines() int // virtual lines Vim may stand on
}
type CopySource interface {
    Capability
    Flavours() []Flavour // what a copy of this block puts on the clipboard
}
type SourceView interface {
    Capability
    SourceRange() Range // the Markdown range a source view reveals
}
type Clickable interface {
    Capability
    Click(ctx ClickContext) ClickAction // what a press means here
}
```

Notes on the shape:

- **No `DrawIn` in `CaretHost`.** The suggested sketch had drawing in the
  capability, which would drag `ui.Painter` into a package that must stay
  UI-free. `CaretHost` says how many stops the block offers; the block's paint
  adapter asks for the host and draws it. Same split as the existing
  `media.InlineMathHost`.
- **`HoverCard.CardFor(target)` rather than `Card()`.** A paragraph hosts two
  kinds of card (a note link and an inline formula), so a block's answer
  depends on the construct. The target is a small enum (`CardNoteLink`,
  `CardMath`, `CardImage`), not a pointer or a widget.
- **`Flavour` is a MIME string plus bytes**, so `blockcaps` does not import
  `transfer`. The editor maps `Flavour` to `transfer.Representation`.
- Ranges, payloads, and card specs are values. Nothing in the package retains
  a pointer to editor state beyond the adapter's own lifetime.

### 2.2 Discovery: one value per block per frame

```go
type Kind string // "paragraph", "image", "table", "link", "inline-math", …

// Registry is the kind → capability-set table, compiled once.
type Registry struct { byKind map[Kind]Capabilities }
func (r Registry) For(kind Kind, overrides ...Capability) Capabilities

type Capabilities struct {
    names Name          // bitmask, one bit per capability name
    items [8]Capability // at most one per name
}
func (c Capabilities) Has(n Name) bool
func (c Capabilities) Draggable() (Draggable, bool)
func (c Capabilities) Expandable() (Expandable, bool)
// … one typed accessor per interface
```

`Capabilities` is a value with a bitmask, not a map: `Has` is one `&`, and a
copy is eight words. The UI rule is one line and applies everywhere:

> Ask `caps.Has(blockcaps.CapDraggable)` or, better, the typed accessor.
> Never switch on `leaf.kind` to decide whether a question can be asked.

Go cannot pass an interface type as a plain value (`caps.Has(Draggable)`), so
the spelling is a `Name` bit or the typed accessor. The typed accessor is the
preferred form because it hands back the capability, not just a yes.

The registry is built once at editor construction. Per-block overrides are
rare and explicit: a link is not a kind of block, but a construct inside a
paragraph, so the paragraph's adapter can add/replace a capability for the
construct at an offset. The adapter is the only place that knows `leaf`.

---

## 3. The conditional cases

### 3.1 Expansion is a policy

```go
type ExpandPolicy uint8
const (
    ExpandNever ExpandPolicy = iota // cannot expand at all
    ExpandManual                    // an explicit control owns the state
    ExpandAlways                    // always open; the toggle is a no-op
    ExpandOnCaretEnter              // open while the caret is inside
    ExpandOnHover                    // open while the pointer is on the block
    ExpandOnSelection                // open while any selection touches it
    ExpandOnModifier                 // open while the trigger modifier is held
)

type ExpandState uint8
const (
    ExpandCollapsed ExpandState = iota
    ExpandExpanded
)

type Triggers struct {
    CaretInside bool
    Hover       bool
    Selection   bool
    Modifier    bool
}

// Expanded resolves a policy against one frame's trigger state. open is the
// block's explicit toggle state, which only ExpandManual reads.
func (p ExpandPolicy) Expanded(open bool, t Triggers) bool
```

`ExpandNever` means the block has no expanded form at all: `ToggleExpand`
cannot open it and `open` is ignored. `ExpandManual` is the table's source
view and the code fence's label — an explicit control owns the state, nothing
ambient opens it, and the caret leaving closes it through the editor's existing
sync. The image's entered line is `ExpandOnCaretEnter`: same `Expandable`
surface, same `ToggleExpand`, different policy. "Expand on click" is
`ExpandManual` plus a control that calls `ToggleExpand`; "expand when Vim
enters" is `ExpandOnCaretEnter` plus the editor reporting `CaretInside`.

The split is deliberate. A `Never` that still reads a manual toggle would be
exactly the flag-hiding-a-difference smell §4 names, and it would make "this
block cannot expand" unrepresentable. A `ClickToggle` action is for a press on
the block itself; the table's control is not a block press, so it stays
`ExpandManual`.

`ExpandPolicy` is the *only* place the difference lives. The paint path still
decides how to draw an expanded block; it does not decide whether the block is
allowed to be expanded.

### 3.2 The hover card's trigger

```go
type HoverTrigger uint8
const (
    TriggerHover        HoverTrigger = iota // pointer rests on the anchor
    TriggerCaretInside                      // caret enters the anchor
    TriggerFocus                            // anchor's block has focus
    TriggerModifier                         // pointer on anchor + modifier
)

type CardSpec struct {
    Kind    CardKind     // note preview, maths result, image preview
    Trigger HoverTrigger
    Dwell   time.Duration // 0 for caret/focus triggers
    Target  string        // opaque: a wiki target or a formula's TeX
}
```

This is what makes the wiki-link popover and the inline-maths result one
mechanism: both are `HoverCard`; the link's spec is
`{Kind: CardNote, Trigger: TriggerHover}`, the formula's is
`{Kind: CardMath, Trigger: TriggerCaretInside}`. The renderers stay separate
(a note preview is not a typeset formula), but the *decision to show* and the
*lifetime* are shared. The existing `linkpreview.Controller` remains the
renderer of note cards; it is not rewritten in this pass, and its 450 ms dwell
stays the renderer's business.

**The rule belongs to the construct, not the block.** A block-level `CardFor`
is only a delegate: the editor keeps a table keyed on the construct
(`TargetNoteLink`, `TargetMath`, `TargetImage`), and `CardFor` returns a rule
only when the named range really holds that construct. A paragraph hosts both
cards; a range of plain text inside it hosts neither. That keeps the block
table from accumulating per-inline exceptions and keeps a link, which is not a
leaf, from becoming one by accident.

### 3.3 A click is a capability with a fallback

```go
type ClickAction uint8
const (
    ClickDefault ClickAction = iota // no opinion: the caret enters
    ClickSelect                     // select the block, and reveal it
    ClickOpen                       // navigate (link-like)
    ClickToggle                     // expand/collapse (source, fold)
    ClickCustom                     // the block handles it itself
)

type ClickContext struct {
    Offset int   // where in the block the press landed
    Source Range // the block's source
}

type Clickable interface {
    Capability
    Click(ctx ClickContext) ClickAction
}
```

`ClickDefault` is the point of the whole thing: a block with no `Clickable`,
or one that returns `ClickDefault`, gets today's behaviour — the caret enters.
The input layer asks once and never switches on kind:

```go
switch caps.ClickAction(ctx) {
case ClickSelect:
    e.selectBlock(l)
case ClickOpen:
    e.followWikiLink(link)
case ClickToggle:
    e.toggleSource(l)
default:
    e.placeCaret(off)
}
```

The three surfaces asked about explicitly are all here today: a press on a
picture selects it and centres it (`input_production.go:234`), a press on a
wiki link navigates (`input_production.go:283`), a press on a table cell puts
the caret in it (the default). The capability is what lets the picture and the
link say so without the press handler knowing what they are. A click on a
picture is `ClickSelect` even though the picture also has `Expandable`: a
press selects, and the block's action row enters its caret-entered source
line. Those are different questions and stay different capabilities.

### 3.4 Policies compose with the registry, they do not replace it

A capability's policy is data returned by the adapter, so the registry stays a
static table and the frame's state stays a value. The UI asks:

```go
if x, ok := caps.Expandable(); ok {
    open := x.ExpandPolicy().Expanded(manualOpen, e.triggers(l))
}
```

Nothing loops over "all capabilities" at runtime; the framework never calls a
capability the UI did not ask for. That is the guard against capability soup.

### 3.5 The shell asks a provider; the menu is generated

The context menu is chrome, not block logic: it decides nothing about a block,
it renders what the block says. It asks a provider registered on the editor's
`Options` rather than reading a `leaf` — the same port a shell outside the
package would use, so the two never need different lookups:

```go
type Rect struct{ X, Y, W, H float32 }

type Target struct {
    Kind   Kind   // what the caller believes the block is
    Source Range  // the range to resolve
    Rect   Rect   // where it is, for anchoring chrome
}

type Provider func(Target) Capabilities
```

`editor.CapabilitiesProvider()` is the one closure that answers it, and
`native_adapter.go` registers it into the options it just handed the editor:
`editorOptions.Capabilities = editor.CapabilitiesProvider()`. It is a per-pane
value, not a global registry, so it dies with the pane and cannot answer for a
dead editor. A surface that registers nothing (a bare editor in a test) leaves
the port nil.

The provider resolves by source range and **checks the kind claim**: a range
that holds another kind is a miss, and a miss is an empty `Capabilities`, so
the shell's fallback is the default behaviour.

The first consumer is the block menu. `e.blockMenuCaps` asks the registered
provider for the block under the caret and hands the answer to the generator;
it never calls `e.blockCaps` itself:

```go
type MenuItem struct {
    ID      string // MenuItemOpen / MenuItemCopy / MenuItemCopyMarkdown / …
    Label   string
    Enabled bool
    Checked bool
}

type MenuLabels struct{ Open, Copy, CopyMarkdown, CopyPlainText, Expand, Collapse string }

func MenuItems(caps Capabilities, click ClickContext, labels MenuLabels) []MenuItem

// CopyFlavour tells a consumer which representation each copy item writes.
func CopyFlavour(caps Capabilities, item string) (Flavour, bool)
```

Fixed order, one item per capability:

| item | emitted when | state |
|---|---|---|
| `open` | `ClickAction(click) == ClickOpen` | — |
| `copy` | `CopySource` offers at least one flavour | writes the richest: HTML, else Markdown, else text |
| `copy-as-markdown` | Markdown is offered and is not the `copy` flavour | writes `text/markdown` |
| `copy-as-plain-text` | `text/plain` is offered and is not the `copy` flavour | writes `text/plain` |
| `toggle-expand` | `Expandable` present and policy ≠ `ExpandNever` | `Checked` = expanded; the source toggle reads `locales.EditorSourceAction` (源码) closed, 收起 open |

Labels come from the caller, so the framework carries no product strings. A
block with no capabilities produces no items, which leaves the caller's
generic menu untouched — the same fallback rule as the click; with no provider
registered the menu is exactly that default. The image menu's *reference copy*
(`![[…]]`) stays outside `CopySource`: it is the image object's action, not a
copy of the block's Markdown, so the image branch keeps it and adds the
generated copy group and source toggle. The generic cut/copy/paste also stay
outside: they are selection-scoped and disabled without a selection, while the
copy group copies the block under the caret, which the selection path cannot
do on its own. The two paths share `CopySource`, so their bytes agree; they
differ only in what they act on.

---

## 4. What it must not become

The failure mode of this design is a second god object with nicer names.

- **Not one `Block` interface.** There must be no `type Block interface {
  Kind(); Lines(); Draw(); Copy(); Drag(); Expand(); … }`. That interface
  already exists de facto — it is `*leaf` — and it is why 151 switches were
  cheaper than the alternatives. Capabilities are opt-in and separate.
- **Not capability soup.** A capability is added only when at least two
  surfaces ask the same question and at least two block kinds answer it.
  `CopySource` qualifies (text, image, table). A hypothetical `HasHeader`
  does not. A capability that exists only to justify one `if` is not a
  capability — it is an `if` with a package.
- **Not flags instead of differences.** `ExpandPolicy` exists because
  expansion really is one mechanism with different triggers. A policy is not
  a place to park a genuinely different behaviour: a table's source view
  replaces the grid with lines; an image's entered line shrinks the picture
  and shows Markdown. Those stay two drawing paths, and the doc says so.
- **Not a renderer that knows the framework.** `blockcaps` may not import
  `ui`, `theme`, or the editor. The block's paint adapter may import
  `blockcaps`; the reverse is a design error.
- **Not a place to hide per-kind policy in the framework.** "A table's
  region copy uses `ClipboardHTML`" is table knowledge; it belongs in the
  table adapter, even though the result is a `Flavour`.
- **Not a behaviour change smuggled in as a refactor.** A migration step is
  done when the old predicate and the new capability return the same value on
  the same frame, and a test pins it.

The boundary in one sentence: **capabilities describe what can be asked; the
renderer, input layer, and editor still decide and do.**

---

## 5. Migration plan

### 5.1 The first ten call sites

| # | file:func | today | capability |
|---|---|---|---|
| 1 | `inline_editor_format.go:Copy` | selection → text/Markdown/HTML, table region special-cased | `CopySource.Flavours` per whole block |
| 2 | `input_production.go:press` (image body) | `pictureBlock` → dismiss entry, select block, centre | `caps.Clickable.Click = ClickSelect` |
| 3 | `image_slot.go:slotOverflow` | `tableSourceOpen` or `pictureEntered` | `caps.Expandable().ExpandState` |
| 4 | `navigation_host.go:toggleSource` | `pictureBlock` branch + table/image branches | `caps.Expandable().ToggleExpand` |
| 5 | `display_projection.go:objectOpen` | 4 predicates + `alone` + search | `caps.Expandable()` + `SourceView` |
| 6 | `navigation_host.go:controlsBlock` / `gridBlock` | `kind == kTable`, `kRaw && sourceOpen` | `caps.SourceView` presence |
| 7 | `navigation_host.go:wholeBlock` | kind switch + `pictureBlock` | `caps.Selectable` / `SourceView` |
| 8 | `block_drag.go:blockSpanAt` | kind/`wholeBlock` reconstruction | `caps.Draggable.DragPayload` |
| 9 | `vimhost.go:vimHostForLeaf` | `pictureBlock` + geometry | `caps.CaretHost` |
| 10 | `inline_wiki_suggestions_adapter.go:wikiLinkHoverAt` + `setWikiHover` | link range → target → app callback | `caps.HoverCard().CardFor(CardNoteLink)` |
| 11 | `virtual_view.go:menu` + `imageActionsView` | image/text/table menus built by hand | `Provider` + `MenuItems` (open, copy group, source toggle) |

Also collapsed early, though not in the top ten because they are one-liners:
`image_slot.go:dismissPictureEnteredOutside`, `production_editor.go:876`
(picture accounting), `paint.go:222`, the link press at
`input_production.go:283`, the maths preview's `PreviewAllowed`.

### 5.2 What stays as is, and why

- **`leaf.kind` as the layout key.** The leaf's kind still decides line
  height, wrapping, and which view builder runs. Layout is not a capability;
  it is the leaf's identity.
- **`*leaf` as the editor's storage.** No capability object owns editor
  state. Adapters read the editor; they do not become the model.
- **The table's grid and the picture's slot paint.** The capability says
  "expanded"; `paintTable`/`paintSlot` still draw it.
- **`linkpreview.Controller` and `previewcard`.** Adapted from the outside
  (trigger + target), not rewritten. Same for `markdown/images` and
  `features/linkpreview` if their HEAD is mid-flight.
- **`objectOpen`'s search/reveal branches.** Search and visual reveal are not
  expansion policies; they stay as source-reveal inputs to the build.

### 5.3 Order and size

| step | work | size |
|---|---|---|
| 0 | `blockcaps` package: interfaces, `Capabilities`, registry, policies, tests | ~380 LOC + ~280 test |
| 1 | editor adapter: kind → caps table, per-leaf values | ~220 LOC |
| 2 | copy: paragraph + table adapters, one call-site swap, equivalence tests | ~110 LOC |
| 3 | expand: `slotOverflow`, `toggleSource` via `Expandable` | ~80 LOC changed |
| 4 | hover card: construct-ruled link + maths specs; `PreviewAllowed` routed | ~90 LOC |
| 5 | click: image `ClickSelect`, link `ClickOpen`, default fallback | ~60 LOC |
| 6 | provider + menu: `Provider`, `MenuItems`, the editor's three menus | ~120 LOC |
| 7 | remaining top-ten sites, one commit each | ~300 LOC |

The first slice is steps 0–6. Steps after that can be picked off independently;
none of them needs the previous one to compile.

---

## 6. Risks

- **Per-frame allocation.** Building `Capabilities` boxes adapter structs
  into interface values. Measured on this slice,
  `BenchmarkCapabilitiesBuild` is **52.6 ns/op, 24 B/op, 1 alloc/op** for a
  table's three values plus the registry lookup; the value-sized
  `Capabilities` (bitmask + fixed array) and adapters holding only
  `{editor, leaf}` are what keep it there.

  Where it is called matters more than the number, so here is the audit:

  | site | frequency | in a shaping loop? |
  |---|---|---|
  | `slotOverflow` (from `linesView`, `production_layout_host.go:1045`) | once per code/math/raw leaf per **layout** | no: it runs after the line runs are built and only picks the `TextShape` |
  | `toggleSource` | per control click | no |
  | `clickActionAt` | per pointer press | no |
  | `hoverCardFor` | per link hover; per frame while a formula is being edited | no |
  | `blockCopyRepresentations` | per copy | no |
  | `CapabilitiesProvider` | per shell query (menu open, preview) | no |
  | `blockMenuItems` | per menu open (one provider call, not one per item) | no |

  Nothing calls `blockCaps` from `builder.inlines`, `builder.textRun`, or the
  code-run loop; the one layout-time call is `slotOverflow`, once per
  non-panel view. The provider is **not** called once per block per frame:
  the menu asks it when it opens. If this regresses, the
  fallback is to cache one `Capabilities` per revision in the arena, keyed by
  leaf line — not a map per frame.
- **Cache invalidation.** Capability values read live editor state
  (`sourceOK`, `vimImageEnter`, caret). They must be computed after `sync`,
  in the same place the frame's leaves are final; computing them earlier
  returns last frame's answer. This is the same rule `leafView` already
  follows.
- **The editor's leaf/block decomposition is the painful one.** A "block" in
  this design is a `leaf`, but a table is a leaf *and* a grid, a cell is a
  range inside it, and a link is a construct inside a paragraph leaf. The
  registry keys on `Kind`, which forces the adapter to translate "the thing
  the pointer is on" into a kind + offset. That translation is where the
  design will leak first; the first slice keeps it in one function
  (`blockCaps`) so it can be fixed once.
- **Provider staleness.** A provider closure reads the editor's live state,
  so the surface must register it once per pane, when it builds the editor.
  It is a value in `Options`, not a global registry: replacing the editor
  replaces the port with it, and no dead editor keeps answering.
- **Test coupling.** Existing tests assert on private fields
  (`sourceOK`, `vimImageEnter`). The adapters must preserve those fields as
  the storage of record for the first slice so the 45 `pictureBlock` test
  assertions do not all need rewriting at once.

---

## 7. The first slice

Three integrations, all adapters, no drawing change:

1. **Copy** — `CopySource` for paragraph, heading, image, table, code fence.
   A selection that is exactly one block asks that block for its flavours and
   produces byte-identical clipboard data to today; a sub-range, a table
   region, or a multi-block selection keeps the existing selection path.
2. **Expand** — `Expandable` + `ExpandPolicy` on the image
   (`ExpandOnCaretEnter`) and the table/code fence (`ExpandManual`, owned by
   their controls), routed through `slotOverflow` and `toggleSource`.
3. **HoverCard** — the construct's rule, hosted by the block: the wiki-link
   popup (`TriggerHover`; the renderer keeps its own 450 ms dwell) and the
   inline-maths result (`TriggerCaretInside`). A range that does not hold the
   construct gets no card.
4. **Clickable** — the image press returns `ClickSelect` and the wiki-link
   press returns `ClickOpen`; every other press returns `ClickDefault` and
   the caret enters exactly as it does now.
5. **Provider + MenuSource** — `CapabilitiesProvider()` gives the shell a
   range → capabilities lookup; the surface registers it in
   `Options.Capabilities` when it builds the pane, and `blockMenuItems` asks
   that port to feed the editor's context menu (the copy group and the source
   toggle) and the image menu, so the three menus share one generator.

## 8. Decisions from the first review

1. **Cards: the block hosts, the construct decides.** `CardFor` is a delegate;
   the rule table is keyed on the construct, and the range must really hold
   it. A paragraph hosts a note card and a maths card; a plain-text range
   hosts neither. This keeps the block table from growing per-inline
   exceptions and keeps a link from becoming a leaf by accident.
2. **The image is caret-entered; the table and code fence are manual.** The
   image's policy is `ExpandOnCaretEnter` — its action row enters the caret
   and types on the Markdown line, it does not replace the caret-entered
   state with a toggle of its own. The table's source view and the code
   fence's label are `ExpandManual`: their controls own the state. A
   control-driven press on a block itself would be `ClickToggle`, not a reuse
   of `ExpandNever`; "cannot expand" is a separate name and a separate test.
3. **The shell gets a provider, not the editor.** A UI-free
   `Provider(Target) Capabilities` is enough for `MenuSource`, the preview,
   and a future tooltip. The surface registers it as `Options.Capabilities`
   when it builds the pane; the menu is the first consumer and the proof —
   registered, it shows the block's items, and unregistered the menu keeps
   its default entries. The provider checks the kind claim and returns empty
   on a miss, so the fallback is always the default behaviour.

Open questions for the reviewer are at the end of the reply, not in this
document: the design is meant to be read first, then argued with.
