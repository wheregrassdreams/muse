// Package e2e holds black-box end-to-end tests that cross real filesystem,
// index, catalog, search, and session boundaries through public packages only.
//
// Every test lives in package e2e_test and is guarded by the `e2e` build tag:
//
//	go test -tags=e2e -count=1 -p 1 ./e2e/...
//
// Tests create their own vault under t.TempDir() and must not import
// internal/nativeui or reach into unexported production state. Scenarios that
// need App-internal helpers belong in an apptest harness, not in this package.
package e2e
