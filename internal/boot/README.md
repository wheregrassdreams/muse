# boot
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Not a domain subsystem: package `app` in `internal/boot` is the process composition root that selects platform adapters and wires feature ports.

## Use
```go
rt, err := app.NewRuntime(trashItem) // package app; directory internal/boot
defer rt.Close()
newIndex, err := rt.NewVaultIndex(root) // inject into vault.NewSession
```
## Public surface
- `NewRuntime` — builds process-scoped configuration, document, workspace, search, and assistant ports.
- `Runtime` — injectable capabilities, including `NewVaultIndex`, `NewVaultCatalog`, and `NewWatcher`.
- `Runtime.RebuildVaultSearchIndex` / `Close` / `ConfigureRuntimeGCPolicy` — lifecycle and headless entry points.
## Depends on
- `platform`, `vault`, `document`, `internal/exporter`, `internal/core/workspace`, `internal/config`, and `internal/agent`.
- Holds no business rules or presentation; entry points call the ports it exposes.
## Invariants
- The only place platform adapters are bound to vault/document ports.
- Construction is process-scoped; per-vault and per-window state belong to the modules.
- `Close` releases process-wide dispatchers and is idempotent.
