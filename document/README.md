# Document
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Durable note identity, source, properties, and revisions; it owns no editor or rendering state.

## Public surface
- `Record` / `RevisionOf` / `PropertySet` / `Property` — durable source and ordered typed properties.
- `InspectProperties` / `ProjectProperties` — read-only property snapshots and presentation policy.
- `Session` / `Saver` / `MetadataEditor` — autosave, conflict recovery, and source-port edits.
## Depends on
- `types` (schema, field catalog, metadata) and `frontmatter` internally; `internal/events` for saves.
- Must not import UI, editor, or rendering packages; persistence enters via `Repository` and `RecoveryRepository`.
## Invariants
- Path is identity: a move is delete plus create.
- Frontmatter/YAML never crosses the public boundary; callers see `PropertySet`.
- A save checks the expected disk revision and writes recovery before the durable source.
