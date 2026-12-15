# Text engine

`text` is an independent, headless UTF-8 editing engine. It owns text buffers,
directional selections, transactions, position mappings, history, and
toolkit-neutral command/keymap contracts. It has no dependency on Muse, MyGo,
Markdown, ygo, or the block engine.

The buffer is a persistent piece tree. `Session.Snapshot` retains a root, while
`State.View` exposes read-only range and rune access without materializing the
document. `State.Text` is the explicit full-string boundary for serialization
and interoperability. Transactions are bound to both session identity and
revision, validate UTF-8 boundaries before applying, and update history
atomically.

`Session.ResetSource` atomically installs a new document baseline, resets the
selection to byte offset zero, increments the revision, and clears undo/redo.
`ApplySystemPatch` applies a validated correction through the same transaction
and mapping path while either folding it into the latest undo group or making
the corrected source a new baseline. It never creates a standalone user undo
step.

Transactions can carry `Origin`, `Timestamp`, and `MergePrevious`. Typing and
backspace/delete transactions with the same origin and group coalesce only
when edits are contiguous and within two seconds. Inserted/deleted character
content does not determine grouping: spaces and line breaks follow the same
rules as other text. Selection changes, `CloseHistoryGroup`, group/origin
changes, or an elapsed time window close the group. Single-character
typing/backspace/delete edits receive default groups if `Group` is omitted.
`MergePrevious` explicitly combines a domain operation with the latest undo
group.

Features that have semantic state coupled to a text edit can register a typed
`HistoryParticipant[T]`. Capture immutable before/after values with
`HistoryMetadata` when the domain state changes before the transaction is
applied. Undo and redo restore those values in the same history transition.
`UpdateLastHistoryValue` covers a domain change that is committed after the
source transaction. Viewport, focus, hover, animation, and other presentation
state do not belong in history participants.

`Offset` is a UTF-8 byte offset. Transaction ranges may address any rune
boundary, while user-visible `Selection` endpoints must also be extended
grapheme-cluster boundaries (UAX #29). `View.NormalizeGraphemeOffset` and
`View.NormalizeSelection` snap host-provided caret/selection anchors to the
nearest boundary; ties snap backward. Mouse hit-testing and IME selection
anchors should use this contract. The buffer uses
`github.com/go-text/typesetting/segmenter` v0.3.5 for UAX #29 segmentation.
Grapheme queries segment bounded windows around the requested offset and
expand context when a cluster or context-sensitive sequence crosses a window
edge. They do not build a document-sized boundary table after edits.

## Vim behavior

The `text/vim` keymap is independently consumable and currently provides:

- Normal, insert, character-visual, and line-visual modes.
- Counts; `h/j/k/l`, arrows, `w/W`, `b/B`, `e/E`, `0`, `^`, `$`, `gg`, `G`,
  `f/F/t/T`, `;` and `,`.
- `d/c/y` with common motions, line operators (`dd/cc/yy`), `x/X/D/C`, and
  `i/a/I/A/o/O` insert entry points.
- An unnamed register, character and linewise `p/P`, including empty and
  unterminated final lines.
- Literal `/` and `?` search with wraparound and `n/N` repeat navigation.
- Basic `iw/aw` and `iW/aW` word objects, quoted objects, and nested
  parenthesis/bracket/brace objects.
- `r{char}` replacement and `.` repeat for insert/delete/change recipes,
  including typed text, Enter/Tab, Backspace and Delete event sequences.
- Undo/redo commands and a registration seam for consumer-specific commands.
- A `SearchProvider` port and a `Clipboard` port. The default search provider
  matches literal grapheme sequences with Muse-compatible smart case (queries
  containing uppercase letters are case-sensitive; other queries use
  Unicode-aware case-insensitive matching) and wraps at document boundaries.
  `"+y/p/P` is routed through the clipboard port; the host supplies the system
  clipboard implementation.

This is a common general text-editing subset, not full Vim compatibility. It
does not implement regex search, search command-line editing/history, named
registers, macros, all Vim text-object edge cases, the complete operator and
motion grammar, or all Vim options (for example, `ge`, Replace mode `R`,
`gJ`, and command-line ex commands). Dot repeats the recorded text/operator
recipe and insert event sequence, but does not replay arbitrary custom host
commands. The engine has no UI or built-in system clipboard backend, and has no
Markdown/table semantics, block selection, folding, media-row navigation, or
host scroll commands. Consumers add such behavior through registered handlers
and the search/clipboard ports without coupling this package to a UI or format.
See [Vim coverage against Muse](../docs/vim-coverage.md) for the port matrix,
host-extension boundaries, and Muse-side deletion candidates with LOC.

`go test ./text/...` runs package tests. `go test -race ./text/...` and
`go vet ./text/...` check concurrent safety and static correctness. The
`BenchmarkEditThenGraphemeNavigation10MiB` benchmark measures a transaction
followed by next/previous grapheme navigation in a 10 MiB buffer; it reports
per-operation p50/p99 wall time and Go allocation metrics. The transaction-only
path is measured separately by `BenchmarkApply10MiB`.
