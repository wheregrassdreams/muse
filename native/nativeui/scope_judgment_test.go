package nativeui

import (
	"os"
	"path/filepath"
	"testing"
)

// TestScopeJudgmentSurvivesReflow drives the REAL app sidebar (zlayers,
// scroll, the shared DropState): two nested folders expanded, then a note is
// dragged onto the nested folder's row right after the tree re-laid out —
// the exact moment the reflow slide used to sweep hit boxes across the
// pointer and light the wrong folder.
func TestScopeJudgmentSurvivesReflow(t *testing.T) {
	root := t.TempDir()
	for _, f := range []struct{ dir, name string }{
		{"Projects", "Overview.md"},
		{"Projects/Atlas", "Design Notes.md"},
		{"", "Home.md"},
	} {
		dir := filepath.Join(root, filepath.FromSlash(f.dir))
		if f.dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		} else {
			dir = root
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte("# "+f.name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, _ := runtimeFixtureAt(t, root, filepath.Join(root, "Home.md"))
	tt.Frame()

	a.toggleSidebarFolder("Projects")
	a.toggleSidebarFolder("Projects/Atlas")
	tt.Frame()
	tt.Frame()

	atlas, ok := tt.Find("Atlas")
	if !ok {
		t.Fatalf("Atlas missing; texts=%v", tt.Texts())
	}
	overview, ok := tt.Find("Overview")
	if !ok {
		t.Fatalf("Overview missing; texts=%v", tt.Texts())
	}

	// Drag Overview — Atlas's child — onto the Atlas row, while the reflow
	// from the expansion is still settling.
	tt.Press(overview.X+40, overview.Y+overview.H/2)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.Move(overview.X+(atlas.X+40-overview.X)*f, overview.Y+(atlas.Y+atlas.H/2-overview.Y)*f)
	}
	for f := 0; f < 4; f++ {
		tt.Frame()
		d := a.sidebarDrop
		if d.OverPath != "Projects/Atlas" {
			t.Fatalf("frame%d: the drag over the Atlas row judged %q, want Projects/Atlas", f, d.OverPath)
		}
		if !d.ScopeLit || d.ScopeTarget.H == 0 {
			t.Fatalf("frame%d: the scope is not lit (lit=%v target=%+v)", f, d.ScopeLit, d.ScopeTarget)
		}
	}
}
