//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell"
)

func TestE2ESidebarFolderClickExpands(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Journal"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Journal", "Day.md"), []byte("# Day\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("Day"); ok {
		t.Fatal("Day is visible before the folder opens")
	}
	if err := tt.Click("Journal"); err != nil {
		t.Fatalf("folder click: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("Day"); !ok {
		t.Fatal("clicking Journal did not reveal Day")
	}
}
