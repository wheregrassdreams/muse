# boot
> Status: WIP — this module is being reshaped by the tarn reorg; see docs/reorg-plan.md (P3c–P6).

Package `app` in `internal/boot`: the process composition root that selects platform adapters and wires feature ports.

## Public surface
- `NewRuntime` — builds process-scoped configuration, document, workspace, search, and assistant ports.
- `Runtime` — the injectable port set, including `NewVaultIndex`, `NewVaultCatalog`, and `NewWatcher`.
- `Runtime.RebuildVaultSearchIndex` / `Runtime.Close` / `ConfigureRuntimeGCPolicy` — lifecycle and headless entry points.
## Depends on
- `platform`, `vault`, `document`, `internal/workspace`, `internal/config`, and `internal/agent`.
- Must hold no business rules or presentation; entry points call the ports it exposes.
## Invariants
- This is the only place platform adapters are bound to vault/document ports.
- Construction is process-scoped; per-vault and per-window state belong to the modules.
- `Close` releases process-wide dispatchers and is safe to call more than once.
