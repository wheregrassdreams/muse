# Workspace
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Portable editing-session state: open documents, tab/pane layout, navigation history, places, and recents.

## Use
```go
sess, err := workspace.NewSession(repo, initial) // repo implements workspace.Repository
state := sess.Snapshot()
plan, err := sess.Restore(state)
```
## Public surface
- `State` / `Tab` / `Pane` / `LayoutNode` — the validated layout snapshot.
- `NewSession` / `Session` — focus, tab/pane mutations, `Snapshot`, `Restore`.
- `DocumentHistory` / `Place` / `PlaceCache` / `RecentItems` — navigation and places.
## Depends on
- `document/types` for document kind and `internal/events` for restore events.
- Must not own document source, editor buffers, or rendered pane contents; no UI/editor imports.
## Invariants
- A layout node has exactly one variant: `Pane` or `Split`.
- Paths are absolute and validated before persistence.
- `WindowSession` aggregation is planned (P5), not implemented; history is transient.
