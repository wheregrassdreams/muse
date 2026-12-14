# Scripts

## Day to day

- `dev.sh` — run Tarn from source, signed with a stable identity so macOS keeps permission grants across rebuilds.
- `build.sh` — build `out/Tarn`, signed with the same identity.
- `test.sh` — the standard test entry point. Logs every run under `.mygo/test/<timestamp>-<worktree>/`.
  - `sh scripts/test.sh` — full suite; warns about gofmt drift in changed files, builds every package, then tests with `-count=1`
  - `sh scripts/test.sh ./internal/shell/... -run Foo` — focused tests, forwarded to `go test`
  - `TARN_TEST_SHOTS=1` — write UI screenshots into the run directory
  - `TARN_TEST_JOBS=2` — limit package parallelism when several worktrees run at once

## Playground

- `play.sh` — run Tarn on a disposable copy of `testdata/vault-fixture`, rebuilding on save. `--build-only` and `--once` are described at the top of the script.

## Checks and tooling

These are occasional checks, not separate test entry points.

- `go.sh` — run `go` with the pinned Tantivy library and the macOS SDK setup. Use this instead of a bare `go` command. For example: `sh scripts/go.sh vet ./...`.
- `check-layering.sh` — enforce the layer direction rules in `docs/architecture-target.md`, including the workbench dependency guard: `sh scripts/check-layering.sh`.
- `check-window.sh` — enforce the window composition dependency boundary (formerly `check-workbench.sh`). Production imports of `internal/shell/window` may use `internal/shell/{layout,chrome,sidebar,overlay,contract}`, `internal/ui/*` and public packages; `internal/shell/features/*` and `internal/shell/noteeditor/*` are rejected. It runs standalone and is also called by `check-layering.sh`.
- `check-shell-design.sh` — verify that the frozen `internal/shell` design (`docs/shell-design.md`) still matches its hash lock. `--update` is owner-only; see the design's change-control section.
- `check-shell-packages.sh` — enforce the frozen `internal/shell` package layout: package name = directory name, no packages outside the target tree, no empty directories, no `*host`/`*_page`/root `*_adapter.go` names, and no shell `Page*` vocabulary outside the editor layer. Read-only; also called by `check-architecture.sh`.
- `check-architecture.sh` — layering (including the workbench guard), the frozen shell-design hash, the shell package layout, plus the public-package boundary: `sh scripts/check-architecture.sh`.

## Release

- `build-macos-app.sh` — package a native Muse binary into a `.app` bundle and DMG for macOS releases. Set `MACOS_SIGNING_IDENTITY` to sign with a real certificate; without it the bundle falls back to ad-hoc signing.

## Internal helpers

These are sourced or called by the scripts above; they are not separate entry points.

- `common.sh` — shared root paths plus `muse_generate`, `muse_go_build`, `muse_build`, and signing helpers.
- `generate.sh` — the single MyGo/locale generation step used by dev and release builds.
- `prepare-tantivy.sh` — download and verify the pinned Tantivy static library for `go.sh`.
- `signing.sh` — resolve `MACOS_SIGNING_IDENTITY` or the first `Apple Development` identity in the keychain.
- `strip_locale_messages.go` — normalizes generated locale accessors after `mygo generate`.
