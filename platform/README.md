# Platform
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

OS/fs adapters only: they implement ports and leave policy to vault, document, search, and workspace.

## Use
```go
src, err := platform.NewVaultIndexSource(root) // vaultindex.New(src) satisfies vault.IndexPort
docs := platform.NewDocumentStore(dir)          // document.Repository + recovery
fs := platform.NewVaultFileSystem(trashItem)    // vault/files adapter
```
## Public surface
- Filesystem and watch: `NewVaultFileSystem`, `NewVaultIndexSource`, `NewWatcherBackend`.
- Persistence and caches: `NewDocumentStore`, `NewConfigStore`, `NewWorkspaceStore`, `NewVaultSearchStore`.
- Services: `NewProvider` / `NewProviderClient`, `OpenExternal`, `CacheRoot`.
## Depends on
- Port definitions in `vault`, `document`, `search`, and `internal/core/workspace`.
- Must not depend on app, editor, or presentation packages.
## Invariants
- Adapters translate; business policy stays with the port owner.
- User-state writes are atomic and private.
- OS types (fsnotify, HTTP) never leak into feature code.
