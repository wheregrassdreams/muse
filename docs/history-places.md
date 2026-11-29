# History places

A navigation history entry is no longer a path, a caret and a scroll. It is a
**place**: everything a reader expects to come back to when the same note opens
again.

## What a place holds

| Part | Stored as | Notes |
| --- | --- | --- |
| Path | vault-absolute path | the entry's identity; never changed by a capture |
| Caret / focus | byte offset | `Caret` is the selection focus, or the caret when nothing is selected |
| Selection | `{start, end}` | `start` is the anchor, `end` the focus, so a backwards selection keeps its direction. Vim's characterwise visual selection is stored as the highlighted source range (the caret plus the grapheme it includes). |
| Vertical scroll | DIPs | the page offset the history restore already had |
| Horizontal scroll | `{offset, x}` per block | `offset` is the first source offset of the block (table, code fence, raw slot, diagram), not a leaf index; `x` is that block's pan. Restoring clamps it to the block's current width. |
| Folds | `{start, end}` per collapsed section | `start` is the collapsed heading's source offset and `end` the section end. Restoring matches sections by their heading offset; a range whose heading no longer starts there is dropped instead of collapsing the wrong part of an edited note. |
| Vim mode | `""`, `"insert"`, `"visual"` | only stored/restored when the editor is in Vim. Normal is the default and stays empty. Visual is applied only when the restored selection is non-empty. Insert is restored because after open the editor is a fresh session with no pending operator or composition. |

An image document has no editor place, so its entry keeps only its path.

A place is applied **once**. `App.pendingRestores` is keyed by pane, so a
startup that rebuilds several tabs keeps one waiting place per pane rather than
letting the last open overwrite the others. The frame that applies a place
removes its record; later frames do not touch the view. `RestorePlace` also
clears `wantReveal`, page-jump, scroll-goal and composition state before setting
the remembered scroll, so the editor's reveal-on-open cannot move the reader
after the place lands.

## Two stores

- **Navigation history** (`application/workspace.DocumentHistory`) is per
  window and lives for the process. It is capped at 100 entries. Going
  back/forward commits an entry and restores its place.
- **Place cache** (`application/workspace.PlaceCache`) is per vault and lives
  across restarts. It has the newest place for each note and is consulted when
  any note opens, not only when history moves.

Closing a tab captures every pane's place before the surface is disposed and
writes it to the cache. The history entry is kept, so the note can be reopened
from the sidebar, the palette, a link, or back/forward and still return there.
On quit, every live note pane is captured as well, so a note that never
navigated away is remembered too.

## Where the cache lives

The cache uses the app's disposable cache root, `MUSE_CACHE_DIR` when set and
otherwise `~/.cache/muse`:

```
<MUSE_CACHE_DIR>/places/<sha256(vault-root)>.json
```

One JSON file per vault root; the file repeats the root and two vaults therefore
never share a place. The format is:

```json
{
  "version": 1,
  "root": "/Users/me/Notes",
  "entries": [
    {
      "path": "/Users/me/Notes/Journal/2026-11-30.md",
      "caret": 260,
      "selection": { "start": 100, "end": 260 },
      "scroll": 133.5,
      "horizontal": [{ "offset": 147, "x": 42 }],
      "folds": [{ "start": 147, "end": 320 }],
      "mode": "visual"
    }
  ]
}
```

Entries are written most recently left first. Writes are debounced by 750 ms of
quiet (captures are navigation/close events, not keystrokes) and use the shared
atomic-file helper, so a crash cannot leave a half-written cache. A malformed or
version-mismatched file is treated as empty; the cache is disposable.

## Pruning and bounds

- At most `MaxPlaceEntries` (200) entries per vault; oldest fall off.
- One entry per note: a newer place replaces the older place for the same path
  and moves it to the front.
- A zero place (caret 0, no selection, no scroll, no folds, no horizontal pan,
  no mode) is removed instead of stored, so returning to the top of a note does
  not preserve an older jump target.
- On load and before every save, entries whose path is no longer a regular file
  are dropped. Deleting a note while Muse is closed removes its place on the
  next launch; deleting it while Muse is open removes it on the next save.

A shortened file clamps the same way the caret restore already did: caret and
selection endpoints clamp to the new source length, the scroll clamps to the
layout's current maximum (after folds are restored), block horizontal offsets
clamp to the current content width, and a fold whose heading disappeared is
ignored.

## What is still not stored

- Table cell regions, rectangle/block selections and multi-range selections.
  They collapse to their text envelope because the place is a single
  anchor/focus pair.
- Vim's linewise (`V`) and block-wise (`Ctrl+V`) visual kinds: the selected
  source range comes back, but characterwise. Only the mode, not the linewise
  flag, is stored.
- Vim counts, operators, registers, marks, search state and pending input.
- Undo/redo history, dirty state, split-pane geometry and per-window tab
  activation. The durable workspace session owns the last two.
- Folds that are not heading sections (there are none in the editor today), and
  the fold's visual ellipsis state beyond "collapsed".
- Image/document zoom or preview pan, since an image document has no editor
  place.
