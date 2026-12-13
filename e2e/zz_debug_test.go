//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell"
)

func TestZZDebugScreenshot(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "alpha.md"), []byte("# Alpha\n\nbody\n"), 0o644)
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	app.ClickTreeRow(t, tt, "alpha")
	tt.Frame(); tt.Frame()
}
