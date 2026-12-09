// Package e2e holds black-box end-to-end tests that cross real filesystem,
// index, catalog, search, and session boundaries through public packages.
//
// Every test lives in package e2e_test and is guarded by the `e2e` build tag:
//
//	go test -tags=e2e -count=1 -p 1 ./e2e/...
//
// Tests create their own vault under t.TempDir(). A scenario that must drive the
// native App uses nativeui.E2EApp, an adapter compiled only under the `e2e`
// tag: it exposes assembly, document state, and user gestures without exporting
// App's unexported state to the production build.
package e2e
