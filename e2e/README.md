# e2e

Black-box end-to-end tests for tarn. Files are `package e2e_test`, start with
`//go:build e2e`, and use public packages plus the e2e-only `nativeui.E2EApp`
adapter. Each test builds a real vault under `t.TempDir()`; the pilot runs with
`-p 1` for stable timing.

`doc.go` deliberately has no build tag, so a plain `go test ./...` sees an
ordinary package instead of "build constraints exclude all Go files".

    sh scripts/e2e.sh
    sh scripts/e2e.sh -run TestVaultSessionFlow -v

Unit tests stay beside their package and may use unexported identifiers.
Integration tests may cross packages but use in-process fakes. A scenario that
needs the native App drives it through the e2e-tagged `nativeui.E2EApp` harness
and stays in `package e2e_test`, using only its exported methods. CI wiring is
deferred to P6.
