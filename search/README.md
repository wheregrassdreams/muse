# Search
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Persistent full-text index, backend-neutral query language, metadata filters, and ranking.

## Public surface
- `Doc` / `Hit` / `Index` — corpus snapshots, source ranges, and the persistent index.
- `OpenWithStorage` / `Index.SearchQuery` — persistence and backend entry points.
- `query.Parse` / `fields.Registry` / `plan.Compile` — typed filters and reusable metadata plans.
## Depends on
- `document/types` metadata, `document/date`, and the `query`/`fields`/`plan`/`rank` subpackages.
- Must not import `vault`; callers push snapshots through `Corpus`/`Reconcile`; FS only via `Persistence`.
## Invariants
- Search never discovers documents; corpus enumeration belongs to the caller.
- `Doc.ID` is stable across path changes; `Revision` identifies the snapshot.
- Manifest, dirty-marker, and lock policy live in the shared layer, not in a backend.
