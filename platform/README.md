# Platform
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

OS and filesystem adapters that implement ports owned by vault, document, search, and workspace.

## Public surface
- `NewVaultFileSystem` / `NewVaultIndexSource` / `NewWatcherBackend` — filesystem and watch adapters.
- `NewDocumentStore` / `NewConfigStore` / `NewWorkspaceStore` / `NewVaultSearchStore` — persistence.
- `NewImageCacheStore` / `NewThumbnailStore` / `NewPlaceStore` / `NewProvider` — caches and services.
## Depends on
- Port definitions in `vault`, `document`, `search`, and `internal/workspace`.
- Must not depend on app, editor, or presentation packages; this is the leaf that talks to the OS.
## Invariants
- Adapters translate; business policy stays in the module that owns the port.
- User-state writes are atomic and private; failures leave the previous file intact.
- Concrete OS types (fsnotify, HTTP, native handles) never leak into feature code.
