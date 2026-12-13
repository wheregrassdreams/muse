//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell"
)

func TestE2EPanelToggleClosesSidebar(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "alpha.md"), []byte("# Alpha\n\nbody\n"), 0o644)
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	if !app.PanelOpen() {
		t.Fatal("sidebar starts closed")
	}
	if err := tt.Click(i18n.SidebarLabel()); err != nil {
		t.Fatalf("panel toggle: %v", err)
	}
	tt.Frame()
	if app.PanelOpen() {
		t.Fatal("panel toggle did not close the sidebar")
	}
}
