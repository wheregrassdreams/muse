# e2e

Black-box end-to-end tests for tarn. Files are `package e2e_test`, start with
`//go:build e2e`, and import public packages only. Each test builds a real vault
under `t.TempDir()`; the pilot runs with `-p 1` for stable timing.

`doc.go` deliberately has no build tag, so a plain `go test ./...` sees an
ordinary package instead of "build constraints exclude all Go files".

    sh scripts/e2e.sh
    sh scripts/e2e.sh -run TestVaultSessionFlow -v

Unit tests stay beside their package and may use unexported identifiers.
Integration tests may cross packages but use in-process fakes. Scenarios that
need the native App's private state belong in an `internal/nativeui/apptest`
harness, not here. CI wiring is deferred to P6.
