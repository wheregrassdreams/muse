//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell"
)

func TestE2ESidebarModuleClickShowsOverview(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "alpha.md")
	if err := os.WriteFile(note, []byte("# Alpha\n\none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	app.ClickTreeRow(t, tt, "alpha")
	tt.Frame()
	if app.HomeVisible() {
		t.Fatal("opening a note still shows the overview")
	}
	if err := tt.Click("最近打开"); err != nil {
		t.Fatalf("sidebar click: %v", err)
	}
	tt.Frame()
	if !app.HomeVisible() {
		t.Fatal("sidebar module click did not show the overview")
	}
	if got := app.PageKind(); got != "home" {
		t.Fatalf("page kind = %q, want home", got)
	}
	if got := app.ActiveCollection(); got != "recent" {
		t.Fatalf("active collection = %q, want recent", got)
	}
}
