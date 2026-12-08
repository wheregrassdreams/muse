# Vault
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Fs-backed note system: one session coordinates a vault's index, catalogue, link graph, search, and watcher.

## Public surface
- `Document` — the public note entity (type, properties, source, links, revision).
- `NewSession` / `Session` — `Snapshot`, `Query`, `Refresh`, `Paths`, `Document`, `Backlinks`.
- `SessionDependencies` / `LinkGraph` — injected ports and derived link resolution.
## Depends on
- `document`, `search`, and `index`/`files`/`links`/`watch`/`migration` (`registry` is planned).
- FS only through injected ports; `platform` adapters come from `internal/boot`; no MyGo/app/editor imports.
## Invariants
- The index owns parsed snapshots; `Session` coordinates and never reads files itself.
- `Document` is detached: no index record or mutable session state escapes.
- Frontmatter/YAML stays internal; callers consume `PropertySet`; results are latest-state only.
