# Search
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Persistent full-text index, backend-neutral query language, metadata filters, and ranking.

## Use
```go
idx, err := search.OpenWithStorage(store) // store implements search.Persistence
hits, err := idx.SearchQuery(ctx, "tag:work", 20, search.QueryOptions{})
for _, hit := range hits { fmt.Println(hit.Path, hit.Snippet) }
```
## Public surface
- `Doc` / `Hit` / `Index` — corpus snapshots, source ranges, persistent index.
- `OpenWithStorage` / `Index.SearchQuery` — persistence and query entry points.
- `query.Parse` / `fields.Registry` / `plan.Compile` — typed filters and plans.
## Depends on
- `document/types`, `document/date`, and the `query`/`fields`/`plan`/`rank` subpackages.
- Must not import `vault`; FS only through `Persistence`.
## Invariants
- Search never discovers documents; callers own corpus enumeration.
- `Doc.ID` is stable; `Revision` identifies the snapshot.
- Manifest and lock/recovery policy live in the shared layer, not backends.
