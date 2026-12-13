//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell"
)

func TestE2ETabDragReorders(t *testing.T) {
	dir := t.TempDir()
	for _, item := range []struct{ name, title string }{{"alpha", "TabAlpha"}, {"beta", "TabBeta"}, {"gamma", "TabGamma"}} {
		body := "---\ntitle: " + item.title + "\n---\n\n# " + item.name + "\n\nbody\n"
		if err := os.WriteFile(filepath.Join(dir, item.name+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	for _, name := range []string{"alpha", "beta", "gamma"} {
		app.ClickTreeRow(t, tt, name)
		tt.Frame()
	}
	r, ok := tt.Find("TabAlpha")
	if !ok {
		t.Fatal("alpha tab not found")
	}
	target, ok := tt.Find("TabGamma")
	if !ok {
		t.Fatal("gamma tab not found")
	}
	tt.Drag(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2})
	tt.Frame()
	got := app.TabOrder()
	want := []string{"beta", "gamma", "alpha"}
	if len(got) != len(want) {
		t.Fatalf("tabs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tabs = %v, want %v", got, want)
		}
	}
}
