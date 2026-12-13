package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
)

// folderDropVault writes a vault for the folder-drop tests: a file at the
// vault root, then the notes the trees below are named by. Every folder gets
// a file so no visibility rule hides it.
func folderDropVault(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for relative, body := range files {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// sidebarRows is the tree the sidebar would show, in the order it shows it.
func sidebarRows(a *App) []sidebar.TreeRow {
	return a.sidebarTreeRows("")
}

// rowIndex returns where path sits in rows, -1 when the tree does not show it.
func rowIndex(rows []sidebar.TreeRow, path string) int {
	for i, row := range rows {
		if row.Path == path {
			return i
		}
	}
	return -1
}

// waitSidebarPath frames until the tree shows path (or hides it), driving the
// vault's async refresh through the tester's frame pump: a move reaches the
// catalog a beat after the filesystem changed.
func waitSidebarPath(t *testing.T, a *App, tt *ui.Tester, path string, present bool) []sidebar.TreeRow {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		tt.Frame()
		rows := sidebarRows(a)
		if (rowIndex(rows, path) >= 0) == present {
			return rows
		}
		if time.Now().After(deadline) {
			t.Fatalf("sidebar path %q present=%v, want %v; rows=%+v", path, !present, present, rowPaths(rows))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// rowPaths names rows for a failure message.
func rowPaths(rows []sidebar.TreeRow) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = strings.Repeat("  ", row.Depth) + row.Path
	}
	return out
}

// dragRowToPoint presses the middle of from, crosses to (x, y) and releases
// there, so a band's few-pixel sliver can be the release point.
func dragRowToPoint(tt *ui.Tester, from ui.Rect, x, y float32) {
	fromX, fromY := from.X+from.W/2, from.Y+from.H/2
	tt.Press(ui.Point{X: fromX, Y: fromY}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.MoveTo(ui.Point{X: fromX + (x-fromX)*f, Y: fromY + (y-fromY)*f})
	}
	tt.Release(ui.Point{X: x, Y: y})
	tt.Frame()
}

// TestAFolderDroppedOnAnotherFolderMovesItsWholeTree: a folder is one thing,
// so dropping its row on another folder's row moves the directory, its child
// files and its child folders together into the destination, and the source
// folder leaves its old parent.
func TestAFolderDroppedOnAnotherFolderMovesItsWholeTree(t *testing.T) {
	body := "# deep\n\nkept with the folder\n"
	root := folderDropVault(t, map[string]string{
		"Archive/keep.md":       "# archive\n",
		"Drafts/Child/Deep.md":  body,
		"Drafts/Loose.md":       "# loose\n",
		"Drafts/Child/Loose.md": "# also loose\n",
	})
	a := newFileTreeTestApp(t, root)
	tt := sidebarTester(a)

	before := sidebarRows(a)
	t.Logf("tree before: %v", rowPaths(before))
	if rowIndex(before, "Drafts") < 0 {
		t.Fatalf("the source folder is not at the root before the drag; rows=%v", rowPaths(before))
	}
	drafts, ok := tt.Find("Drafts")
	if !ok {
		t.Fatalf("the source folder row is missing; texts=%v", tt.Texts())
	}
	archive, ok := tt.Find("Archive")
	if !ok {
		t.Fatalf("the destination folder row is missing; texts=%v", tt.Texts())
	}

	// Archive is collapsed, so its middle is the "into this folder" band.
	dragRowToPoint(tt, drafts, archive.X+archive.W/2, archive.Y+archive.H/2)
	waitSidebarPath(t, a, tt, "Drafts", false)

	if _, err := os.Stat(filepath.Join(root, "Drafts")); !os.IsNotExist(err) {
		t.Fatalf("the source folder stayed at the root (stat err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Archive", "Drafts")); err != nil {
		t.Fatalf("the folder did not move under Archive: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "Archive", "Drafts", "Child", "Deep.md")); err != nil || string(got) != body {
		t.Fatalf("the nested note did not follow the folder: %q (%v)", got, err)
	}

	// Open the destination and the moved folder: the moved folder is
	// Archive's child, and its own children are its children — not the
	// root's and not Archive's.
	a.toggleSidebarFolder("Archive")
	tt.Frame()
	waitSidebarPath(t, a, tt, "Archive/Drafts", true)
	a.toggleSidebarFolder("Archive/Drafts")
	tt.Frame()
	waitSidebarPath(t, a, tt, "Archive/Drafts/Child", true)
	a.toggleSidebarFolder("Archive/Drafts/Child")
	tt.Frame()
	after := waitSidebarPath(t, a, tt, "Archive/Drafts/Child/Deep.md", true)
	t.Logf("tree after expanding Archive: %v", rowPaths(after))

	if rowIndex(after, "Drafts") >= 0 {
		t.Fatalf("the old root row survived the move; rows=%v", rowPaths(after))
	}
	for path, wantDepth := range map[string]int{
		"Archive/Drafts":               1,
		"Archive/Drafts/Child":         2,
		"Archive/Drafts/Child/Deep.md": 3,
		"Archive/Drafts/Loose.md":      2,
	} {
		i := rowIndex(after, path)
		if i < 0 {
			t.Fatalf("the moved tree does not show %q; rows=%v", path, rowPaths(after))
		}
		if got := after[i].Depth; got != wantDepth {
			t.Fatalf("%q sits at depth %d, want %d; rows=%v", path, got, wantDepth, rowPaths(after))
		}
	}
	// The children follow the folder in the flattened order: each child row
	// sits after the folder that owns it.
	if !(rowIndex(after, "Archive/Drafts") < rowIndex(after, "Archive/Drafts/Child")) ||
		!(rowIndex(after, "Archive/Drafts/Child") < rowIndex(after, "Archive/Drafts/Child/Deep.md")) {
		t.Fatalf("the children are not under their moved folder; rows=%v", rowPaths(after))
	}
}

// TestAFolderDroppedOnAFolderBandJoinsItsParent: the row's top and bottom
// slivers mean "beside this folder", so the carried folder joins the row's
// parent at the tree's own order instead of nesting under the row it was
// released on.
func TestAFolderDroppedOnAFolderBandJoinsItsParent(t *testing.T) {
	root := folderDropVault(t, map[string]string{
		"Dest/Alpha/a.md":         "# alpha\n",
		"Dest/Zulu/z.md":          "# zulu\n",
		"Source/Tool/Deep.md":     "# tool\n",
		"Source/Zeta/Nested.md":   "# zeta\n",
		"Source/Tool/Child/In.md": "# in tool\n",
	})
	a := newFileTreeTestApp(t, root)
	tt := sidebarTester(a)
	a.toggleSidebarFolder("Source")
	a.toggleSidebarFolder("Dest")
	tt.Frame()
	before := waitSidebarPath(t, a, tt, "Source/Tool", true)
	t.Logf("tree before: %v", rowPaths(before))

	tool, ok := tt.Find("Tool")
	if !ok {
		t.Fatalf("the carried folder is missing; texts=%v", tt.Texts())
	}
	zulu, ok := tt.Find("Zulu")
	if !ok {
		t.Fatalf("the band target is missing; texts=%v", tt.Texts())
	}
	// Zulu is collapsed: two pixels from its top is its upper band, which is
	// the folder around it, Dest — not Zulu.
	dragRowToPoint(tt, tool, zulu.X+60, zulu.Y+2)
	waitSidebarPath(t, a, tt, "Dest/Tool", true)

	if _, err := os.Stat(filepath.Join(root, "Source", "Tool")); !os.IsNotExist(err) {
		t.Fatalf("the folder stayed under Source (stat err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Dest", "Zulu", "Tool")); !os.IsNotExist(err) {
		t.Fatalf("the folder landed inside Zulu (stat err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Dest", "Tool", "Child", "In.md")); err != nil {
		t.Fatalf("the folder's children did not follow it: %v", err)
	}

	// The bottom band of Alpha names the same parent: the folder joins Dest
	// and the tree keeps its own order there.
	zeta, ok := tt.Find("Zeta")
	if !ok {
		t.Fatalf("the second carried folder is missing; texts=%v", tt.Texts())
	}
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatalf("the second band target is missing; texts=%v", tt.Texts())
	}
	dragRowToPoint(tt, zeta, alpha.X+60, alpha.Y+alpha.H-2)
	after := waitSidebarPath(t, a, tt, "Dest/Zeta", true)
	t.Logf("tree after: %v", rowPaths(after))

	for path, wantDepth := range map[string]int{
		"Dest/Alpha": 1,
		"Dest/Tool":  1,
		"Dest/Zeta":  1,
		"Dest/Zulu":  1,
	} {
		i := rowIndex(after, path)
		if i < 0 {
			t.Fatalf("the tree does not show %q; rows=%v", path, rowPaths(after))
		}
		if got := after[i].Depth; got != wantDepth {
			t.Fatalf("%q sits at depth %d, want %d; rows=%v", path, got, wantDepth, rowPaths(after))
		}
	}
	// The destination's direct children keep the tree's order: the carried
	// folders sort among their new siblings rather than landing beside them
	// in drag order.
	want := []string{"Dest/Alpha", "Dest/Tool", "Dest/Zeta", "Dest/Zulu"}
	var got []string
	for _, row := range after {
		if row.Depth == 1 && strings.HasPrefix(row.Path, "Dest/") && strings.Count(row.Path, "/") == 1 {
			got = append(got, row.Path)
		}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Dest's children = %v, want %v (rows=%v)", got, want, rowPaths(after))
	}
}
