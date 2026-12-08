# Document
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Durable note identity, source, properties, and revisions; it owns no editor or rendering state.

## Use
```go
rec := document.NewRecord(path, source, document.RevisionOf(source))
snap := document.InspectProperties(source)
props := document.ProjectProperties(snap.Properties, nil)
fmt.Println(rec.Path, props.Visible, snap.Valid)
```
## Public surface
- `Record` / `RevisionOf` — path identity, source, and disk fingerprint.
- `PropertySet` / `Property` — ordered typed properties with YAML hidden.
- `InspectProperties` / `ProjectProperties` / `Session` — snapshots, policy, save lifecycle.
## Depends on
- `types` and internal `frontmatter`; `internal/events` for save events; persistence via `Repository` ports.
- Must not import UI, editor, or rendering packages.
## Invariants
- Path is identity: a move is delete plus create.
- Frontmatter never crosses the public boundary; callers see `PropertySet`.
- A save checks the expected revision and writes recovery before the durable source.
