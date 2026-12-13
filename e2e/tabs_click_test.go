//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell"
)

func TestE2ETabClickSwitchesDocument(t *testing.T) {
	dir := t.TempDir()
	alpha := filepath.Join(dir, "alpha.md")
	beta := filepath.Join(dir, "beta.md")
	if err := os.WriteFile(alpha, []byte("# AlphaTab\n\none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(beta, []byte("# BetaTab\n\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := shell.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()
	app.ClickTreeRow(t, tt, "alpha")
	tt.Frame()
	app.ClickTreeRow(t, tt, "beta")
	tt.Frame()
	if got := app.DocumentPath(); got != beta {
		t.Fatalf("beta not open: %q", got)
	}
	r, ok := tt.Find("AlphaTab")
	if !ok {
		t.Fatal("tab label not found")
	}
	t.Logf("tab rect %+v", r)
	tt.ClickAt(ui.Point{X: r.X + 12, Y: r.Y + r.H/2})
	tt.Frame()
	if got := app.DocumentPath(); got != alpha {
		t.Fatalf("tab click did not switch document: %q, want %q", got, alpha)
	}
}
