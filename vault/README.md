# Vault
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Fs-backed note system: one session coordinates a vault's index, catalogue, link graph, search, and watcher.

## Use
```go
deps := vault.SessionDependencies{NewIndex: newIndex, NewCatalog: newCatalog, NewWatcher: newWatcher}
sess, err := vault.NewSession(root, deps) // factories are platform adapters wired by internal/boot
doc, ok := sess.Document("Notes/alpha.md")
fmt.Println(doc.Title, doc.Properties.List("tags"), doc.Body())
```
## Public surface
- `Document` — public note entity: type, properties, source, links, revision.
- `NewSession` / `Session` — snapshot, query, refresh, paths, document, backlinks.
- `SessionDependencies` / `LinkGraph` — port injection and derived link resolution.
## Depends on
- `document`, `search`, and `index`/`files`/`links`/`watch`/`migration` (`registry` planned).
- FS only through injected ports; no MyGo/app/editor imports.
## Invariants
- The index owns parsed snapshots; `Session` coordinates and never reads files.
- `Document` is detached; no index record or mutable session state escapes.
- Frontmatter stays internal; results are latest-state only.
