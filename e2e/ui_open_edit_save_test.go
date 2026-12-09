//go:build e2e

package e2e_test

// UI end-to-end flow over the real App view, driven by the headless UI tester:
// open a file from the workspace tree, edit it in the editor, save, and verify
// the bytes that reach disk. It uses the e2e-tagged nativeui.E2EApp harness for
// assembly only; the scenario itself goes through the public view and commands.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui"
)

func TestE2EOpenEditSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "周报.md")
	src := "# 缪斯周报\n\n## 本周进展\n\n- 原始行\n\n> 所写，即所见。\n"
	if err := os.WriteFile(one, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	app := nativeui.NewE2EApp(t, dir)
	app.SetWorkspace(dir)
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()

	app.ClickTreeRow(t, tt, "周报")
	tt.Frame()
	if got := app.DocumentPath(); got != one {
		t.Fatalf("DocumentPath() = %q, want %q", got, one)
	}
	if !strings.Contains(app.DocumentSource(), "原始行") {
		t.Fatalf("file not loaded: %q", app.DocumentSource())
	}

	// Click the rendered list item, go to its end and type.
	app.ClickSource(t, tt, "原始行")
	tt.Key(0, ui.KeyEnd)
	tt.Type(" E2E 追加")
	tt.Frame()
	if !app.NoteEditor().Snapshot().Dirty {
		t.Fatal("typing did not mark the document dirty")
	}

	app.Save()
	tt.Frame()

	got := nativeui.WaitFileContains(t, one, "E2E 追加")
	for _, want := range []string{"# 缪斯周报", "## 本周进展", "- 原始行 E2E 追加", "> 所写，即所见。"} {
		if !strings.Contains(got, want) {
			t.Fatalf("saved markdown missing %q; got:\n%s", want, got)
		}
	}
	if app.NoteEditor().Snapshot().Dirty {
		t.Fatalf("dirty stayed true after a successful save")
	}
}
