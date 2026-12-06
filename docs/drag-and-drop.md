# Drag and drop — the frame the surfaces share

Status: framework in place, four surfaces wired, links drop into documents,
and drop zones wear the dashed overlay (`dnd.DropOverlay`, theme tokens). The
trash, the scrolled-strip reorder and mouse-free moves are the next slices.

## What the toolkit already gives

`mygo/ui` carries values between elements inside a window:

- `el.Drag(value)` — a press that moves 4 DIPs starts a drag; a copy of the
  element follows the pointer; a press that drags is not a click.
- `ui.DragOver[T](el)` — the value is over `el` this frame, for previews.
- `ui.Drop[T](el)` — the value was released on `el`; delivered once.
- `el.DragMissed()` — released over nothing (and where), for "drag out".
- The value's **Go type** selects the target: the innermost element asking for
  that type takes the drop.

So the toolkit answers *who gets it and when*. It says nothing about what a
drag means, which is what this package adds.

## The vocabulary

`native/nativeui/workbench/framework/dnd`

```
Kind     what a thing is: Note, File, Folder, Tab
Item     Kind + ID + Label. ID is whatever the owner calls it: a
         vault-relative path, a tab id.
Carried  Item + From (the surface family it left), the value dragged.
Zone     Accepts []Kind, SourceFamilies []string, Refuse(Carried),
         Drop(Carried).
```

Two calls do everything a surface needs:

```go
// a source says what it carries
card = dnd.Carries(card, dnd.Item{Kind: dnd.Note, ID: path, Label: title}, "overview")

// a zone says what it takes and what to ask for
over := dnd.Takes(row, dnd.Zone{
    Accepts: []dnd.Kind{dnd.Note, dnd.File, dnd.Folder},
    Refuse:  func(c dnd.Carried) bool { return inside(c.ID, row.Path) },
    Drop:    func(c dnd.Carried) { emit(dispatch, Action{Kind: MoveInto, ...}) },
})
```

**Zones never mutate anything.** `Drop` emits the surface's own intent — the
same typed action its clicks emit — and the host turns it into a file move, a
tab, or a delete. That is the property that makes a new surface cheap: a trash
can is a zone that emits `Delete`, and no source changes.

**Kinds are the contract, not the source.** A card, a tree row and a tab all
carry `Item{Kind: Note}` when they stand for the same note, so a folder does
not care where the drag started. `From` exists only for the cases where a
surface must refuse its own rows (the strip refuses `tabs`; a folder refuses
its own subtree).

## References and referents

Everything a drag carries is a **reference**. `Item.ID` names the thing it
points at — the **referent** (for a note, the file in the vault); the rest of
the item is the reference's own **form**: a file row, an overview card, a tab
and a search hit are all the same note carried in different shapes. `Carried.
From` names the family of surface the reference left (`"tree"`,
`"overview"`, `"tabs"`, `"search"` — the `dnd.From*` constants).

Actions split along that line:

- **Referent actions** act on the thing the reference points at: trash,
  archive, retype, move, rename. They are defined once, on the path, and a
  reference of any form can carry them.
- **Reference actions** act on the reference's own form only: closing a tab,
  unpinning a card. "Close" is a thing a tab has, not a thing a file has.

**What counts as a real reference** is a test with three conditions:

1. **Independent identity** — the form names its own thing to act on (a
   referent, or itself).
2. **Surface scope** — the form lives on a surface, not in a persistent
   structure.
3. **Multi-instance** — the same referent can appear in the form more than
   once at the same time.

All three make it a reference; miss one and it is not. The tree's folder rows
fail surface scope and multi-instance — they are persistent structure — so a
folder row is a **place**, a landing surface, never something a drag carries
around.

The current inventory:

| Form | Kind of reference |
| --- | --- |
| file row | primary |
| overview card | primary |
| tab | secondary |
| search result | secondary (a projection of its query — no "only reference" special case) |
| tree folder row | not a reference — a landing place |

**Primary** means the form's whole purpose is to show the referent itself.

Four rules follow:

1. **A non-destructive referent action** (archive, retype, move) **can be
   launched from any reference form.**
2. **A destructive referent action** (trash) **accepts only primary
   references.** A secondary reference dragged onto a destructive landing
   zone is refused outright — no degrading explanation. Dropping a tab on the
   trash does not close the tab and does not delete the file; it lands
   nowhere. A zone states this with `Zone.SourceFamilies`: the families it
   trusts (empty takes every form, non-empty requires `Carried.From` to be
   one of them), judged in `Zone.Takes`.
3. **Search results follow the same rules as any secondary reference**, and
   rule 1 applies to them unchanged.
4. **Reference actions have a landing place in the framework, and no
   interface yet.** `dnd.CloseReferenceZone(action, emit, families...)`
   builds the zone a reference action drops into: `action` turns the carried
   reference into the surface's own typed action (as its menus do), `emit`
   dispatches it, and `families` states which forms it takes (a tab's close
   point takes `dnd.FromTabs`, so nothing else lands there). No surface
   renders one today; the seam is held by a test in `features/tabs` that
   drops a tab on such a zone and asserts the tab's own close is emitted and
   the document the tab shows is never touched.

## Two constraints worth knowing

1. **The innermost element asking for the type wins.** Every zone asks for
   `dnd.Carried`, so **do not nest zones**. A zone that refuses an item while
   nested inside another zone swallows the drop instead of passing it up. Zones
   sit on the most specific thing that can take the drop — a row, a strip — not
   on both a row and its list.
2. **An element takes one dragged type at a time.** `accepts` is per element
   and the last `Drop[T]`/`DragOver[T]` call of a frame wins, so two zones of
   different types on the same element fight. That is why the document's link
   zone sits on the page viewport while the same surface still answers the
   native file drag: two elements, two types.
3. **There is no "a drag is in flight" query yet.** A zone learns about a drag
   only when the pointer is over it (`DragOver`). Affordances that must appear
   *during* a drag anywhere (a trash that slides in) need one small toolkit
   addition: exposing the current drag value on the context.

## The tree's rows judge their part

A tree row is a place, and *where* in the row the pointer is says what the drop
means:

| Pointer | Target |
| --- | --- |
| the middle of a folder's row | that folder — the item goes inside it |
| the band above or below a row | the folder holding the row — the item joins that level |
| anywhere on a file's row | the folder holding the file |

So the whole tree is reachable, not only its folders, and a note can be moved
to the level above a folder without aiming at the parent row. A drop beside a
row paints a line at the row's edge, indented to its level; a drop inside a
folder fills the row. A move that would not change the place is refused, so a
line never promises something it will not do.

**A drag resting on a closed folder opens it** after half a second, and the
wait holds across frames (`sidebar.DropState`, owned by the host, like the
scroll and the reflow): the spring is what a still pointer does, not a frame
count. A folder the drag only crosses stays closed, and the folder a drag
pressed open is open afterwards — the tree is where the user put it, not a
transient overlay.

## The zone paints its own shape (the drop overlay)

While a drag is over a zone, the zone shows a low-alpha rounded fill and a
dashed border, so the reader sees the whole place the drop would land in and
where it ends — not just the insertion point the strip's gap or the tree's
edge line already mark. One helper paints it everywhere:
`dnd.DropOverlay(p, rect, radius, dark)` from the zone's `DrawOver`.

The rule that keeps it honest:

- **The overlay's box is the zone's own full box, padding included.** The
  zone's padding is the overlay's *inner air* — the content stands 12 and 4
  DIP inside the band — never something the band eats. A band drawn at the
  content edge runs its stroke along the first pill's or the row label's
  edge, which is their breathing room; that was the experiment's first shape
  and it read as the strip losing its padding. From the zone's box the stroke
  lands in the whitespace instead.
- **The radius is the rounding the zone's content already uses**, so the band
  hugs the shape the reader knows: the strip's band rounds like a pill
  (`tabRadius`), a folder row like its row radius.
- **The material is one theme block for every surface**
  (`theme.DropZone*`): a 7 % monochrome fill — white on dark, black on light
  — a 40 % dashed stroke at 1.5 DIP, no accent, because selection and the
  tree's drag indicator already own it. It reads over the strip's hover wash
  and plain sidebar rows alike.
- **It marks the zone, it does not replace the placement affordances.** The
  strip's gap and the tree's edge line still say *where in the zone*; the
  overlay says *that the zone takes the drop*. In the sidebar the overlay
  replaced the older solid 1-DIP inside-drop border (two borders on one row
  was noise); the wash stays.

Wired today: the tab strip (band = the bar's box) and the sidebar's folder
rows (band = the row's wash shape, inside-drop only; the beside-row line is
the edge affordance and wears no overlay). Tab reorder keeps its gap and
wears no overlay — the strip is already its indicator.

## Refusal is part of the design

Every wired zone refuses what it cannot mean:

| Zone | Refuses |
| --- | --- |
| folder row | itself, its own subtree, anything already directly inside it |
| tab strip | tabs dragged from the strip itself |

A refused drop is a no-op, never an error.

## A drag is a session, and the framework ends it

A surface that hides the dragged thing — a pill taken out of the strip — has to
put it back when the press ends. The first version of the reorder hid the pill
and forgot to bring it back, so a released tab vanished. That rule is the
same on every surface, so it lives in the framework:

```go
dnd.Session                // one surface's drag in flight, kept between frames
session.Track(el, item)    // every source reports itself as the surface builds it
session.Settle()           // closes the frame; nothing reported means it ended
```

`Settle` clears the item the frame after the press ends — a release, a drop
over nothing, Escape — so no surface writes "and then clear the state" by
hand. The invariant it enforces: **a source stays in the frame while it
drags**. Hiding it completely would end the session on that very frame and
bring the item straight back, which is why the strip keeps the dragged pill at
zero width instead of removing it.

**State that only an event clears is a bug waiting to be reported.** The same
class of failure has come back often enough to be a rule of its own: a press
flag set on pointer-down and cleared on pointer-up leaks whenever the release
does not reach the element — the drop zone takes it, the pointer leaves the
window, or the element is not rebuilt in that frame — and then the surface
stays "dragging": a pinned handle, a bar that will not go, a drop zone over the
document that swallows typing.

Two habits keep a surface from growing that bug:

- **derive, do not book-keep.** The toolkit answers the press every frame
  (`el.Pressed()`, `el.PressedButton()`, `el.Dragging()`), so a surface asks
  instead of remembering. A value computed from the frame cannot be stale.
- **one cleanup point, at the end of the build.** The session's `Settle` ends
  the drag; the surface's own leftovers — the block a handle took, the bar, the
  ghost, the animation seed — are cleared in the same place, in one function,
  never in a second code path.

Every draggable surface owes a test for the ends rather than the middle:
release over the document, release outside the window, release on another
surface's control, release after the dragged thing moved, and a press that
never moves. Each one asserts the surface afterwards — no bar, no ghost, no
zone, the handle follows the pointer again, typing moves the caret, and a
second drag still starts.

## Reordering with a live gap

The strip answers a reorder the way Craft does: the dragged pill leaves its
place and a gap sits where it would land, so the strip itself is the drop
indicator. Three rules make it stable:

- **The dragged pill stays in the tree but out of the flow.** It is built at
  zero size, clipped and invisible. Removing it would end the press: the
  toolkit tracks the drag by element, and a source that disappears stops
  reporting `Dragging`. Leaving it *in the flow* is the other mistake — it
  takes its width and its gap, so the gap that stands for it is a second item
  and the strip widens, pushing the last pill past its edge.
- **The gap replaces the pill, one-for-one.** The strip shows one item fewer
  and one gap more, so its width is what it was at rest: the pills that stay
  shift by exactly the width of the one lifted, and nothing is clipped at the
  end.
- **The gap is painted, not laid out.** An absolute box at the gap's place
  marks it without changing the strip's width, so the `+` and the overflow
  edges stay put.
- **The pointer is judged against the pills as they rest**, not against the
  re-flow the gap opened: a boundary that moved with the gap would have to be
  crossed twice, which made the way back a whole pill long. The trigger also
  reads the direction of travel, so a pill is entered through its near edge
  each way and the band between the two entries cannot flap.
- **The gap's place is computed once per frame and it is the promise.** The
  same value lays the gap out, is kept in `DragState.Index`, and is the index a
  release asks for; the release does not read the pointer again and recompute.
  The toolkit reports the drop to the build after the release, so a recompute
  there would judge the release point rather than the place the hand was shown
  — exactly the frame where the strip used to move a pill the gap had already
  placed. `dnd.Dropped` peeks at the pending drop so the strip can keep its
  shown place; the value is still delivered to `dnd.Takes`.
- **The drop draws its own order.** The frame the pointer lets go is the frame
  that draws the new order, from the surface's own copy of the move the host is
  about to apply. Otherwise the strip animates the same move a second time: the
  hand has already put everything where the gap said, and the release would
  move it again.
- **The lifted pill's place is settled, not animated.** Its hidden element is
  told it shows at the gap (`Reflow.Settle`), because that is where it lands.
  Sliding it from where it was before the drag is the second trajectory a drop
  must not play.
- **The strip holds the room its pills still show in.** A pill sliding left,
  or a strip that is mid-reorder, keeps the box it is drawn in until it
  arrives: the strip's width is its own width plus whatever the widest pill
  still reaches past it. Otherwise closing a tab shrinks the box first, and
  the pill beside it — and the `+`, which the box places — jump or clip before
  the motion is over.
- **The scrolling strip previews the same way.** A strip too wide for its
  viewport scrolls, and the pointer is judged in the content's coordinates
  (`pointer + scroll.X`), so the gap, the lifted pill and the drop index behave
  as they do in the fitting one.

The other pills move by translate (`dnd.Reflow` on the horizontal axis), so
they slide as the gap changes. The drop emits `tabs.MoveTab(tabID, index)`,
which the host applies with `workspace.Session.MoveTab` and persists.

## Reflow: the rows a drop pushes aside

`dnd.Reflow` is the other half of the feel. A list lays its rows out at their
new places; `Reflow.Slide(now, key, y)` returns the offset that starts a row at
the place it showed before, so insertions and removals close ranks instead of
jumping:

```go
dy := reflow.Slide(c.Now(), row.Path, index*(rowHeight+1))
ui.Box(c).Translate(0, dy).Children(drawRow)
if reflow.Moving() { c.After(16 * time.Millisecond) }
```

180 ms, cubic ease-out, retargets from where the row shows if a second change
lands mid-slide. The overview's masonry keeps its own two-dimensional version
(`vaulthome.GridState`); the sidebar tree uses `dnd.Reflow`.

## Dropping a link into a document

A note or file dragged onto the editor becomes a link where the pointer is.
`linkfmt` writes it — the vault's own `[[target]]`, `[[target|title]]` or
`![[image.png]]`, or Markdown when the preference says so — and the editor's
own transaction writes it, so a drop is one undo step like typing.

The preview is three stages, because a drop has to answer two questions that a
single marker cannot:

1. **The caret.** The pointer picks an exact source boundary and a caret marks
   it. Nothing has moved yet.
2. **The gap.** After the pointer rests 400 ms, the caret opens into a gap the
   width of the link itself (160 ms, ease-out), so the preview shows the room
   the link takes instead of a point it might take. Any movement of the pointer
   returns it to a caret.
3. **The write.** Releasing inserts. The caret lands after the link.

**The rule for a legal place lives in one function**, `Editor.linkDropPlaceAt`:

- **A line of text takes the link where the pointer is.** Over the text of a
  paragraph, a heading, a list item or a table cell, the drop is *inline*: the
  caret is the character the link follows, and a link written inside a line is
  ordinary Markdown, so nothing is cut open. Inside a cell the offset is a
  byte range of the cell's own text (`OffsetInCell`), never its pipes.
- **A block's gutter takes it as a block of its own.** Left of the text — the
  strip where the block's handle sits — a drop means the whole block: the
  link becomes a new `\n\n`-separated line after the **top-level block** the
  pointer is beside. A line inside a list or a quotation belongs to its
  container, so the link goes after the whole container rather than splitting
  a list or a quote in two. When the next block starts on the very next line —
  a heading and its paragraph — one more `\n` keeps the link from reading as
  that block's first line.
- **A place a Markdown unit owns refuses the drop**: inside a fence of code or
  math, inside a block of HTML, inside the frontmatter, and on a table's own
  structure (its pipes and delimiter row) rather than in a cell. Those units
  are read as the lines they are written as, so a block placed at one of their
  lines would change what they mean.

A refused drop writes nothing, shows no preview, and asks the pointer to show
not-allowed. The preview marks the place the write will take in both cases: the
caret sits at the exact source boundary — for a new block, the start of the
line it would hold — and the opened gap is the link's own width and the line
height the block will have.

A Markdown link is written relative to the note that holds it; a wiki link
ignores where it sits. That difference is `linkfmt.Link`'s third argument, the
document's directory.

The shape is a global preference (`Use [[Wikilinks]]`, on by default), stored
with the editor settings and carried to the editor as `Options.Wikilinks`.

## Menus speak the same vocabulary

A right click offers what the same surface offers a drag, because both end in
the surface's typed actions: a tab closes or closes the others, a card opens,
a row creates a note inside a folder, and every one of them copies its path or
a link to it. The link is `linkfmt`'s, so a pasted `[[target]]` reads like a
dropped one, and the Markdown shape follows the same preference.

Two rules keep the menus honest:

- **An item is offered only when the surface can do it.** "Close Others" is
  grayed out on the last tab; a folder, being a place rather than a target,
  has no "Copy Link".
- **A menu emits an action; it never touches the vault.** The host turns it
  into a clipboard write, a tab close, or a file created in a folder, exactly
  as a click or a drop would.

That is what makes the trash cheap when it comes: it is one more item, on the
same intents, and one more zone on the same `dnd.Carried`.

## What is wired today

| Surface | As a source | As a zone |
| --- | --- | --- |
| overview card | `Note` (vault-relative path) | — |
| tab | `Note` (the document the tab shows) | — |
| sidebar tree row | `Folder` / `Note` / `File` | every row takes notes, files and folders: into a folder, or beside a row (move) |
| tab strip | — | takes notes and files (open as a tab) |
| editor page | — | takes notes and files (write a link inline in a cell, or as a block after the block under the pointer) |

Host intents: `tabs.OpenPath` → open a tab; `sidebar.MoveInto` → `moveTreeEntries`
(with no target meaning the vault itself); `sidebar.ExpandFolder` → a folder a
drag sprung open.
The editor writes its own drop, as it writes every other edit it owns.

## A zone's hit region is the pixels it paints

A zone whose element lays out wider than the drop area it shows — the tree's
scope containers are full-width boxes whose dashed frame starts at the
folder's own indent column — narrows its hit region to the painted frame with
`DropClip`. A pointer the clip refuses is not the zone's at all: the toolkit
passes it to the element around it, exactly as a point outside the element
would. That is what makes the tree's levels judge by indent across as well as
by height: the gutter left of a folder's box is the folder around it's to
answer, and the judgment and the pixels stay one shape.

The tree publishes the same judgment for the frame's other readers: while one
of its zones would take the drop, `DropState.OverPath` names the folder it
would land in. The overview reads it to scale its card's drag copy to a
quarter over a folder target — the sheet is wider than the sidebar column,
and at full size it hides the very rows that judge it. The toolkit's
`DragScale` scales that copy about the hand, painting it from the ghost
snapshot, so the live tree keeps its own transforms to itself; the source
card fades in its slot while its picture is out (the look is pinned in
visual-language §7, "Overview 卡").

## Adding a surface (the trash, for instance)

1. Pick the kinds it takes.
2. Render it with `dnd.Takes(el, dnd.Zone{Accepts: …, Drop: func(c) { emit(Delete…) }})`.
3. Paint the `over` state — `el.DrawOver(func(p, box) { dnd.DropOverlay(p, box, radius, dark) })`,
   `box` unmodified: the rule is that the zone's box, padding included, is the
   overlay's.

No change to cards, rows or tabs.

## Next

- **Context menus** for cards, rows and tabs, sharing the same intent vocabulary.
- **The explorer page's own drop path** still formats its links by hand
  (`Editor.dropVaultItem`); it predates `linkfmt` and should delegate to it.
- **Trash** as a zone that takes every kind.
- **Drag out of the window**: the toolkit reports `DragMissed` with the drop
  point; a tab can become a window there.
- **A compact drag chip**: today the copy under the pointer is the whole
  element, which is heavy for a card. Needs a toolkit hook for a custom image,
  or a small handle element to drag instead.
