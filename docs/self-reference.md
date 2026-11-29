# A note's reference to itself cannot be deleted with the pointer

## Symptom

On a note such as `Self.md` whose body is

```markdown
This note points at [[Self]] and at [[Self|itself]].
```

press the pointer on the visible `Self` of the first `[[Self]]`, drag across it,
release, and press Backspace. Nothing is deleted: the caret jumps to the very
top of the note, no selection exists, Backspace does nothing, and typing a
character inserts it at position 0 while the reference stays in place. If the
same note is edited through a keyboard selection, the reference deletes
normally, so the document, the file and the index are all capable of losing it;
the pointer press is the only broken part. Because the link's target is the
note being edited, the navigation the click triggers is a no-op inside the same
document, which is why the failure reads as "this reference cannot be deleted"
and why it is noticed on self-references rather than on links to other notes.

## Reproduction

Headless, in this worktree:

```sh
sh scripts/go.sh -C native test ./nativeui \
  -run 'TestSelfReferenceDeletesLikeAnyOtherText|TestSelfReferenceIsListedInTheLinksSheetButDoesNotBlockDeletion' -count=1 -v
```

The test that pinned the bug is
`nativeui/selfref_integration_test.go:TestSelfReferenceDeletesLikeAnyOtherText`.
Before the fix (commit `3ae77dd`) its `pointer drag deletes the reference`
subtest failed with:

```
the self-reference "[[Self]]" survived Backspace:
    source="This note points at [[Self]] and at [[Self|itself]].\n"
    caret=0 selection={Start:0 End:0}
the self-reference "[[Self]]" came back after typing:
    source="xThis note points at [[Self]] and at [[Self|itself]].\n"
the saved file still contains "[[Self]]": "...\n\nxThis note points at [[Self]] ..."
the link index still has the deleted self-reference:
    {Source:Self.md Target:Self Label: Kind:wiki Start:121 End:129}
```

(The `Start:121` is the offset after the autosaved frontmatter and the `x`
prepended by the failed attempt; the link itself never moved.)

Before the fix the other subtests passed and bracketed the failure:

| Subtest | Result | What it shows |
| --- | --- | --- |
| `pointer drag deletes the reference` | **failed before `3ae77dd`** | pointer selection on a self wiki link started no selection; caret parked at 0 |
| `keyboard selection deletes the reference` | passes | once a selection exists, Backspace, autosave, the file and the index all drop the reference |
| `pointer drag deletes a self embed` (`![[Self]]`) | passes | embeds are not navigation targets; the press selects the atom and Backspace removes it |
| `pointer drag deletes a Markdown link to the note` (`[itself](Self.md)`) | passes | plain clicks do not follow Markdown links; the drag selects and deletes |
| `control link to another note deletes` | passes | keyboard deletion of `[[Other]]` reaches the editor, the file and the index |
| `TestSelfReferenceIsListedInTheLinksSheetButDoesNotBlockDeletion` | passes | the links sheet lists the note itself, closes back onto the same document, and does not block a later deletion |

## What happens on each surface

### The editor: the press is consumed as navigation before a selection starts

`nativeui/workbench/features/editor/input_production.go:press` (line 205)
resolves the press with `linkAt`/`linkRangeAt` and, for a wiki link without
Shift, calls `OnLink` and returns `true` at line 281. That return is **before**
`e.dragging = true` (line 325) and before `setCaretAtPoint` (line 355), so the
press never becomes a text drag. `nativeui/app.go:openLink` (line 2627) routes
the href through `application/vault/links.LinkNavigation.ResolveClick`
(`link_navigation.go:83`), which resolves `wiki:Self` to
`LinkDestinationNote{Path: "Self.md", Offset: 0}` (a bare note target has no
heading or block anchor). `nativeui/app.go:routeLinkDestination` (line 2634)
sends that to `navigateIndexed` (line 1037). Its same-path branch does not open
a tab; it calls `Editor.ScrollToOffset`, i.e. `NavigateToOffset`
(`operations_host.go:98`), which calls `setSessionSelection(off, off)` with the
target's offset — 0. The caret is parked at the top of the note, the viewport
follows it, and `wantReveal` is cleared.

Consequences:

* no selection is created, so Backspace/Delete have nothing to delete;
* typing goes to offset 0 and leaves the reference untouched (the "does the
  link come back?" step — it never left);
* the document is not reverted or reloaded; only the caret/scroll jump, which
  can read as a revert;
* the caret is not trapped: arrow keys, `Cmd+A`, and a keyboard selection all
  recover it. Keyboard selection plus Backspace deletes the reference.

`nativeui/workbench/features/editor/blocks/inline` and the `[[` completion
popup are not involved: deleting character by character works (the popup may
reopen on an unmatched `[[`, but it never accepts a suggestion by itself), and
a deletion followed by typing does not re-expand the link. The empty-pair rule
in `backspace` can leave a literal `[]` when a link is deleted down to its
brackets, which is ordinary text and still deletable.

### Why only when the target is the note itself

An ordinary click on a wiki link is defined to follow the link:
`input_production.go:281` does it for every wiki link, and
`nativeui/workbench/features/editor/inline_wiki_suggestions_test.go:TestWikiLinkOpensOnOrdinaryClick`
pins that behaviour. For a link to another note, the press visibly changes
documents, so a reader understands it as navigation and does not read it as
undeletable text. For a link to the note itself, `ResolveClick` returns the
current note at offset 0, so following it is a silent no-op that only steals
the caret; the text under the pointer is never selected, and the reference
stays. In other words the press-swallowing is general to wiki links, but only
the self target makes it invisible and destructive. This is also why the
control (`[[Other]]`) is fine through the keyboard but would navigate away if
the same pointer gesture were used.

A second, self-only detail makes the destination unhelpful even when it is not
silent: a plain note target has no anchor, so the destination offset is 0.
Following a link inside the same note therefore means "scroll to the top",
not "go to the link".

### The vault index and backlinks: no stale self entry

The index is not the problem. Editor edits are applied through
`nativeui/app.go:queueLinkIndexSnapshot`/`linkIndexTick` (line 2262/2272) and
`application/vault.Session.ApplyActiveDocument` (`application/vault/session.go`),
which parses the live source and calls `vault/index.ApplySnapshot` plus
`LinkGraph.Apply`. `vault/links.Index.ApplySnapshot` unindexes the previous
document projection, indexes the new one, bumps its revision and clears
`backlinksCache`, `backlinkSourcesCache` and the ordering list. `Backlinks`
then keeps a self link only when `resolvesLocked` still resolves it; with the
text gone, it does not. The debounce is 120 ms
(`application/vault/links/active_link_index.go`), so the row may lag one
keystroke, but it does not survive.

The keyboard subtest and the links-sheet test both observe the backlinks drop
from two to one (and `Outgoing` lose the plain `[[Self]]`) once the text is
actually deleted. A direct `vault/links` probe with two self links, a partial
`ApplySnapshot` and a final empty one also showed correct unindexing for
`"Self"`, `"Self.md"` and `"self.md"` target spellings. No code skips an edit
whose source equals its target, and no cache is keyed by a path that a note's
own edit leaves stale.

### Autosave and reload: the write path is fine; there is simply no edit

Deleting through the keyboard schedules the normal autosave
(`application/document/session.go` `AutosaveDelay` 750 ms,
`nativeui/document_tick.go:documentTick` and
`application/document/workflows.go:Advance`/`FlushManagedTimestampAt`). The
frontmatter timestamp patch is applied through the current buffer, the save
lands, and `applyPaneSaveResult` reconciles the watcher observation against the
durable bytes. Reopening reads the new text; no reload restores the old one.

When the pointer path swallows the keystroke, the buffer is unchanged, so there
is nothing to save; the file still contains the reference because no deletion
happened, not because the writer dropped it. The failing test makes this
explicit: after the failed Backspace and a typed `x`, autosave writes
`xThis note points at [[Self]] ...` — the `x` lands at offset 0 and the link is
still in the saved bytes.

### The links dialog: lists the note itself, does not break the delete

Opening 关联笔记 on a self-referencing note lists `Self.md` as its own incoming
source once, with a count of two (`BacklinkSources` groups by source), and both
references under 本文链接. The sheet's preview reads the same note around the
link through `application/vault.Session.Document` and
`features/backlinks.Snippet`, with no recursion and no rewrite. Closing it
returns to the same document; with the editor focused again, a subsequent
selection and Backspace work. The sheet does not itself delete or resurrect
links. The only interaction worth noting is that the sheet's "打开" on the self
row routes through the same `navigateIndexed` same-path branch, so it scrolls
within the note rather than opening another document.

### The other reference shapes

* `![[Self]]` is never a navigation target: `linkAt` skips embeds and
  `wiki_embed.go:wikiNoteObject` returns the circular-embed guard object, which
  is a selectable atom. A press selects it and Backspace removes it.
* `[itself](Self.md)` is a Markdown inline link; `press` only follows Markdown
  links with Cmd held, so an ordinary press places the caret and starts a drag.
  The drag selects it and Backspace removes it.
* A wiki link to another note is the control: the press follows it and opens
  the other note (by design); deleting the reference there is a keyboard
  operation, which works and updates the file and the index.

## The code path responsible

1. `nativeui/workbench/features/editor/input_production.go:281` — a wiki-link
   press calls `OnLink` and returns before any selection/caret work.
2. `nativeui/app.go:openLink` → `routeLinkDestination` →
   `navigateIndexed` — a `LinkDestinationNote` is routed to navigation.
3. `nativeui/app.go:1037` — the same-path branch calls `ScrollToOffset`
   instead of opening a tab.
4. `nativeui/workbench/features/editor/operations_host.go:98`
   `NavigateToOffset` — sets the selection to the destination offset (0 for a
   bare note target) and scrolls there.
5. `application/vault/links/link_navigation.go:83` `ResolveClick` — resolves
   `wiki:Self` to `{Path: "Self.md", Offset: 0}`; the absence of an anchor is
   what makes the destination the top of the note.

## The fix (`3ae77dd`)

The editor now consults a navigation predicate on a wiki-link press, so a plain
press on a link that resolves to the note being edited stays an edit instead of
being consumed as navigation:

* `nativeui/workbench/features/editor/production_editor.go` — add
  `LinkNavigates func(url string) bool` to `Options` (nil means navigate, as
  today), documented as the ordinary-click policy for links.
* `nativeui/workbench/features/editor/input_production.go:press` — in the wiki
  branch, consume the press only when Cmd is held or the predicate is nil or
  returns true; otherwise fall through so the existing caret/drag path runs.
* `nativeui/app.go` — wire `LinkNavigates: a.linkNavigates` in `editorOptions`
  and add `(*App).linkNavigates`: resolve the href with
  `linkNavigation().ResolveClick`; return false for `LinkDestinationIgnored`
  (an unresolved target has nowhere to go, so it must not eat the press);
  for `LinkDestinationNote`, keep `#`/`^` targets navigating and return false
  only when the root-joined target path cleans equal to `a.documentPath()`;
  return true for everything else (pending/unknown index, files, images,
  external URLs).

This keeps ordinary-click-opens for every other target (the pinned
`TestWikiLinkOpensOnOrdinaryClick` and
`TestWikiLinkClickUsesVaultIndexAndHeadingAnchor` still pass), keeps
`[[Self#Heading]]`/`[[Self^block]]` navigation, and makes a bare self-link
behave like text for both a click and a drag.

The implemented change makes the reproduction subtest green and keeps
`TestWikiLinkOpensOnOrdinaryClick` and
`TestWikiLinkClickUsesVaultIndexAndHeadingAnchor` green. The new
`TestSelfReferenceLinkNavigationPolicy` pins the seam end to end: a bare self
link and an unresolved target do not navigate (the press places the caret),
while an anchored self link and a link to another note do.

Verification: `go test ./nativeui -count=1` passes. `go test ./nativeui/... -count=1`
still reports failures in `features/editor` (Vim/table state), `features/editor/surface`
(save-as path) and `framework/components/actionbutton` (colour); the same tests
fail with the three changed files reverted to `e8cb90a`, so they predate this fix.

Risk: the change is user-visible (a bare self-link click now places the caret
instead of scrolling to the top; Cmd-click still follows it), so it deserves a
changelog line. Path
identity is lexical (`filepath.Clean`); a symlinked or differently spelled
current path would simply fall back to navigating (today's behaviour), not
break deletion. The predicate resolves in memory on a press, with the index's
existing `LinkDestinationPending` handling covering a vault that is not ready.

## Alternatives considered and rejected

1. **One line: require Cmd for wiki-link navigation** (`&& ev.Mods&ui.Cmd != 0`
   in the branch at `input_production.go:281`). This matches the `OnLink`
   option's comment ("opens a link the user Cmd-clicked") and the editor polish
   spec, and would make every wiki link pointer-selectable. Rejected as the
   repro fix because it contradicts the pinned ordinary-click behaviour and
   changes every link, not just the self case; it needs the owner's decision.
2. **Defer navigation to pointer-up when the pointer did not move** (press
   starts the drag, a click without movement follows the link). This is the
   better general fix for pointer selection of all wiki links, but it is a
   larger change to the pointer state machine (`press`/`drag`/PointerUp`, a
   pending-link and a moved flag) and a plain click on a self-link would still
   move the caret to offset 0. Worth doing later, not as the narrow repro fix.
3. **In `navigateIndexed`, do not move the caret for a same-path destination**
   (scroll only, or do nothing). The press is already consumed before a
   selection can start, so the text stays unselectable; this only hides the
   jump.
4. **Exclude the current note from `WikiSuggestions`** (so a self-link cannot
   be created). It does not delete existing references, removes a legitimate
   target Obsidian offers, and does not address the reported note.
5. **Carry the resolved path in `ResolveWikiLink`/`LinkTargetState`.** That
   callback is a paint-time validity probe; overloading it with click policy
   mixes rendering state with navigation. A dedicated predicate is clearer.
