# Document
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Durable note identity, source, properties, and revisions; it owns no editor or rendering state.

## Use
Properties panel: one parse supplies properties, body, and file facts.
```go
snap := document.InspectDocument(source, path, metadataReader)
props := document.ProjectProperties(snap.Properties, nil)
fmt.Println(props.Visible, snap.Body, snap.Facts.BodyWords)
```
Durable record for the save lifecycle:
```go
rec := document.NewRecord(path, source, document.RevisionOf(source))
fmt.Println(rec.Path, rec.Revision)
```
`NewRecord` owns only path, source, and revision and never parses the source; metadata is parsed by `InspectDocument`/`InspectProperties`, so pairing the two on the same source costs one parse, not two.
## Public surface
- `Record` / `RevisionOf` — path identity, source, and disk fingerprint; metadata comes from `InspectDocument`, not from `Record` construction.
- `PropertySet` / `Property` — ordered typed properties with YAML hidden.
- `InspectDocument` / `PropertiesSnapshot` (`Body`, `Facts`) / `ProjectProperties` / `Session` — one-parse snapshots, policy, save lifecycle.
- `InspectProperties` — property-only snapshot when metadata facts are not needed.
## Depends on
- `types` and internal `frontmatter`; `internal/events` for save events; persistence via `Repository` ports.
- Must not import UI, editor, or rendering packages.
## Invariants
- Path is identity: a move is delete plus create.
- Frontmatter never crosses the public boundary; callers see `PropertySet`.
- A save checks the expected revision and writes recovery before the durable source.
