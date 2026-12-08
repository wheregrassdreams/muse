# Workspace
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Portable editing-session state: open documents, tab/pane layout, navigation history, places, and recents.

## Public surface
- `State` / `Tab` / `Pane` / `LayoutNode` — the durable, validated layout snapshot.
- `NewSession` / `Session` — focus, tab/pane mutations, `Snapshot`, `Restore`, `SwitchVault`.
- `DocumentHistory` / `Place` / `PlaceCache` / `RecentItems` — history, carets, scroll, folds, and recents.
## Depends on
- `document/types` for document kind and `internal/events` for restore events.
- Must not own document source, editor buffers, widgets, or rendered pane contents; no UI/editor imports.
## Invariants
- A layout node has exactly one variant: `Pane` or `Split`; paths are absolute and validated.
- History is transient and truncates forward on push; places are rebuildable cache.
- Aggregating these into one `WindowSession` API is planned (P5), not implemented.
