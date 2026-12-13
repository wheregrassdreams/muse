//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell"
)

func TestE2ETabCloseButtonClosesTab(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte("# "+name+"\n\nbody\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	app.ClickTreeRow(t, tt, "alpha")
	tt.Frame()
	app.ClickTreeRow(t, tt, "beta")
	tt.Frame()
	if got := app.TabCount(); got != 2 {
		t.Fatalf("tabs = %d, want 2", got)
	}
	if err := tt.Click("关闭 beta"); err != nil {
		t.Fatalf("close click: %v", err)
	}
	tt.Frame()
	if got := app.TabCount(); got != 1 {
		t.Fatalf("tabs after close = %d, want 1", got)
	}
	if got := app.DocumentPath(); got != filepath.Join(dir, "alpha.md") {
		t.Fatalf("document after close = %q, want alpha", got)
	}
}
