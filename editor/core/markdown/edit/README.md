# Markdown source editing

`edit` plans source-preserving CommonMark/GFM operations on top of
`text.State`. It does not own a writable document or history. Callers parse
one snapshot per text revision, reuse it for commands, call `Snapshot.Transaction`
and commit with `text.Session.Apply`.

```go
state := session.Snapshot()
syntax := edit.Parse(state) // cache by state.Revision()
plan, ok := syntax.ContinueList(state.Selection().Head)
if ok {
    tx, err := syntax.Transaction(plan)
    if err != nil { return err }
    _, err = session.Apply(tx)
}
```

The parser context is Goldmark CommonMark + GFM. Source offsets and edits use
UTF-8 byte coordinates, matching `text.Transaction`. Muse-only syntax is not
reinterpreted here; product extensions can add planners around their own
syntax while still returning `text.Edit` values for the same session.

Current planners cover paragraph line splitting/joining, inline delimiter
wrap/toggle/link insertion, list continuation/exit/indent/lift, and table
cell/row/column insertion, deletion, movement, and alignment. The snapshot
stores parser state only for its immutable revision. It is disposable and
contains no undo, selection, or document mutation logic.
