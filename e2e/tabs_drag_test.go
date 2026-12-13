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

func TestE2ETabDragReorders(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"tab-alpha", "tab-beta", "tab-gamma"} {
		body := "body\n"
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	for _, name := range []string{"tab-alpha", "tab-beta", "tab-gamma"} {
		app.ClickTreeRow(t, tt, name)
		tt.Frame()
	}
	if err := tt.Click(i18n.SidebarLabel()); err != nil {
		t.Fatalf("close sidebar: %v", err)
	}
	tt.Frame()
	r, ok := tt.Find("tab-alpha")
	if !ok {
		t.Fatal("alpha tab not found")
	}
	target, ok := tt.Find("tab-gamma")
	if !ok {
		t.Fatal("gamma tab not found")
	}
	from := ui.Point{X: r.X - 10, Y: r.Y + r.H/2}
	to := ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2}
	tt.Press(from, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.MoveTo(ui.Point{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f})
	}
	tt.Release(to)
	tt.Frame()
	got := app.TabOrder()
	want := []string{"tab-beta", "tab-gamma", "tab-alpha"}
	if len(got) != len(want) {
		t.Fatalf("tabs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tabs = %v, want %v", got, want)
		}
	}
}
