package shell

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// unpolledSidebarTester renders the real sidebar without the per-frame vault
// pump: a move must reach the tree on its own, before the asynchronous vault
// result is polled and applied.
func unpolledSidebarTester(a *App) *ui.Tester {
	tt := ui.NewTester(func() {
		if a.workspace.vault != nil {
			a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		}
		a.renderSidebar(nil)
	}, 320, 640)
	tt.Frame()
	drainVaultResults(a)
	return tt
}

func drainVaultResults(a *App) {
	if a == nil || a.workspace.vault == nil {
		return
	}
	for {
		select {
		case <-a.workspace.vault.Results():
		default:
			return
		}
	}
}

// pumpVaultRefreshOnce waits for the move's asynchronous vault refresh result,
// applies it as the shell tick would, and frames it once.
func pumpVaultRefreshOnce(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if a.workspace.vault != nil {
			select {
			case result := <-a.workspace.vault.Results():
				a.applyVaultResult(result)
				if result.Kind == applicationvault.FilesRefreshed {
					tt.Frame()
					return
				}
				continue
			default:
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("vault refresh did not publish a result")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func treeRowPath(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("the row %q is missing; texts=%v", label, tt.Texts())
	}
	return rect
}

func TestNoteDraggedIntoFolderShowsImmediatelyWithoutVaultPoll(t *testing.T) {
	root := folderDropVault(t, map[string]string{
		"Box/Alpha.md":  "# alpha\n",
		"Other/keep.md": "# keep\n",
		"Loose.md":      "# loose\n",
	})
	a := newFileTreeTestApp(t, root)
	a.toggleSidebarFolder("Box")
	tt := unpolledSidebarTester(a)

	before := sidebarRows(a)
	if rowIndex(before, "Loose.md") < 0 {
		t.Fatalf("the note is not at the root before the move; rows=%v", rowPaths(before))
	}
	note := treeRowPath(t, tt, "Loose")
	box := treeRowPath(t, tt, "Box")
	dragRowToPoint(tt, note, box.X+box.W/2, box.Y+box.H/2)

	rows := sidebarRows(a)
	if rowIndex(rows, "Loose.md") >= 0 {
		t.Fatalf("the note stayed at the root after the move; rows=%v", rowPaths(rows))
	}
	noteAt := rowIndex(rows, "Box/Loose.md")
	alphaAt := rowIndex(rows, "Box/Alpha.md")
	if noteAt < 0 {
		t.Fatalf("the moved note is missing from Box before any vault poll; rows=%v", rowPaths(rows))
	}
	if rows[noteAt].Depth != 1 {
		t.Fatalf("moved note sits at depth %d, want 1; rows=%v", rows[noteAt].Depth, rowPaths(rows))
	}
	if alphaAt < 0 || !(alphaAt < noteAt) {
		t.Fatalf("the moved note does not sit after its sibling in Box; rows=%v", rowPaths(rows))
	}

	pumpVaultRefreshOnce(t, a, tt)
	after := sidebarRows(a)
	if rowIndex(after, "Box/Loose.md") < 0 || rowIndex(after, "Loose.md") >= 0 {
		t.Fatalf("the moved note changed after the vault poll; rows=%v", rowPaths(after))
	}
}

func TestFolderDraggedIntoFolderShowsItsTreeImmediatelyWithoutVaultPoll(t *testing.T) {
	body := "# deep\n\nkept with the folder\n"
	root := folderDropVault(t, map[string]string{
		"Archive/keep.md":      "# keep\n",
		"Drafts/Child/Deep.md": body,
		"Drafts/Loose.md":      "# loose\n",
	})
	a := newFileTreeTestApp(t, root)
	a.toggleSidebarFolder("Archive")
	a.toggleSidebarFolder("Drafts")
	a.toggleSidebarFolder("Drafts/Child")
	tt := unpolledSidebarTester(a)

	before := sidebarRows(a)
	if rowIndex(before, "Drafts") < 0 {
		t.Fatalf("the folder is not at the root before the move; rows=%v", rowPaths(before))
	}
	drafts := treeRowPath(t, tt, "Drafts")
	archive := treeRowPath(t, tt, "Archive")
	dragRowToPoint(tt, drafts, archive.X+archive.W/2, archive.Y+archive.H/2)

	rows := sidebarRows(a)
	if rowIndex(rows, "Drafts") >= 0 || rowIndex(rows, "Drafts/Child") >= 0 {
		t.Fatalf("the moved folder stayed at the root after the move; rows=%v", rowPaths(rows))
	}
	for path, wantDepth := range map[string]int{
		"Archive/Drafts":               1,
		"Archive/Drafts/Child":         2,
		"Archive/Drafts/Child/Deep.md": 3,
		"Archive/Drafts/Loose.md":      2,
		"Archive/keep.md":              1,
	} {
		i := rowIndex(rows, path)
		if i < 0 {
			t.Fatalf("the moved tree does not show %q before any vault poll; rows=%v", path, rowPaths(rows))
		}
		if rows[i].Depth != wantDepth {
			t.Fatalf("%q sits at depth %d, want %d; rows=%v", path, rows[i].Depth, wantDepth, rowPaths(rows))
		}
	}

	pumpVaultRefreshOnce(t, a, tt)
	after := sidebarRows(a)
	for path := range map[string]int{
		"Archive/Drafts":               1,
		"Archive/Drafts/Child":         2,
		"Archive/Drafts/Child/Deep.md": 3,
		"Archive/Drafts/Loose.md":      2,
	} {
		if rowIndex(after, path) < 0 {
			t.Fatalf("%q disappeared after the vault poll; rows=%v", path, rowPaths(after))
		}
	}
	if rowIndex(after, "Drafts") >= 0 {
		t.Fatalf("the old folder row returned after the vault poll; rows=%v", rowPaths(after))
	}
}

func TestMoveToMenuMovesNoteAndFolderImmediatelyWithoutVaultPoll(t *testing.T) {
	t.Run("note", func(t *testing.T) {
		root := folderDropVault(t, map[string]string{
			"Box/Alpha.md":  "# alpha\n",
			"Other/keep.md": "# keep\n",
			"Loose.md":      "# loose\n",
		})
		a := newFileTreeTestApp(t, root)
		a.toggleSidebarFolder("Box")
		tt := unpolledSidebarTester(a)
		if err := tt.RightClick("Loose"); err != nil {
			t.Fatalf("right click the note row: %v; texts=%v", err, tt.Texts())
		}
		tt.Frame()
		if err := tt.ChooseMenuItem(i18n.CommonMoveTo(), "Box"); err != nil {
			t.Fatalf("choose Box: %v; menu=%q", err, tt.Menu())
		}
		tt.Frame()
		rows := sidebarRows(a)
		if rowIndex(rows, "Box/Loose.md") < 0 || rowIndex(rows, "Loose.md") >= 0 {
			t.Fatalf("the note did not move into Box before any vault poll; rows=%v", rowPaths(rows))
		}
		pumpVaultRefreshOnce(t, a, tt)
		rows = sidebarRows(a)
		if rowIndex(rows, "Box/Loose.md") < 0 || rowIndex(rows, "Loose.md") >= 0 {
			t.Fatalf("the moved note changed after the vault poll; rows=%v", rowPaths(rows))
		}
	})

	t.Run("folder", func(t *testing.T) {
		root := folderDropVault(t, map[string]string{
			"Archive/keep.md":      "# keep\n",
			"Drafts/Child/Deep.md": "# deep\n",
			"Drafts/Loose.md":      "# loose\n",
		})
		a := newFileTreeTestApp(t, root)
		a.toggleSidebarFolder("Archive")
		a.toggleSidebarFolder("Drafts")
		a.toggleSidebarFolder("Drafts/Child")
		tt := unpolledSidebarTester(a)
		if err := tt.RightClick("Drafts"); err != nil {
			t.Fatalf("right click the folder row: %v; texts=%v", err, tt.Texts())
		}
		tt.Frame()
		if err := tt.ChooseMenuItem(i18n.CommonMoveTo(), "Archive"); err != nil {
			t.Fatalf("choose Archive: %v; menu=%q", err, tt.Menu())
		}
		tt.Frame()
		rows := sidebarRows(a)
		if rowIndex(rows, "Archive/Drafts") < 0 || rowIndex(rows, "Drafts") >= 0 {
			t.Fatalf("the folder did not move into Archive before any vault poll; rows=%v", rowPaths(rows))
		}
		if rowIndex(rows, "Archive/Drafts/Child/Deep.md") < 0 {
			t.Fatalf("the moved folder's tree is missing before any vault poll; rows=%v", rowPaths(rows))
		}
		pumpVaultRefreshOnce(t, a, tt)
		rows = sidebarRows(a)
		if rowIndex(rows, "Archive/Drafts/Child/Deep.md") < 0 || rowIndex(rows, "Drafts") >= 0 {
			t.Fatalf("the moved folder changed after the vault poll; rows=%v", rowPaths(rows))
		}
	})
}

func TestDraggingWithinSameFolderIsStrictNoOp(t *testing.T) {
	root := folderDropVault(t, map[string]string{
		"Box/Alpha.md":    "# alpha\n",
		"Box/Beta.md":     "# beta\n",
		"Box/Holder.md":   "# holder\n",
		"Box/Sub/Item.md": "# item\n",
	})
	a := newFileTreeTestApp(t, root)
	a.toggleSidebarFolder("Box")
	a.toggleSidebarFolder("Box/Sub")
	tt := unpolledSidebarTester(a)
	before := rowPaths(sidebarRows(a))
	if rowIndex(sidebarRows(a), "Box/Sub/Item.md") < 0 {
		t.Fatalf("the nested item is not visible before the drag; rows=%v", before)
	}

	alpha := treeRowPath(t, tt, "Alpha")
	beta := treeRowPath(t, tt, "Beta")
	// The band above Beta names Box, which is where Alpha already lives.
	dragRowToPoint(tt, alpha, beta.X+beta.W/2, beta.Y+2)
	rows := sidebarRows(a)
	if got := rowPaths(rows); !slices.Equal(got, before) {
		t.Fatalf("same-folder note drag changed the rows: before=%v after=%v", before, got)
	}
	if rowIndex(rows, "Box/Alpha.md") < 0 {
		t.Fatalf("the dragged note disappeared from its folder; rows=%v", rowPaths(rows))
	}

	sub := treeRowPath(t, tt, "Sub")
	beta = treeRowPath(t, tt, "Beta")
	// The band above Beta names Box, which is also Sub's current parent.
	dragRowToPoint(tt, sub, beta.X+beta.W/2, beta.Y+2)
	rows = sidebarRows(a)
	if got := rowPaths(rows); !slices.Equal(got, before) {
		t.Fatalf("same-folder folder drag changed the rows: before=%v after=%v", before, got)
	}
	if rowIndex(rows, "Box/Sub/Item.md") < 0 {
		t.Fatalf("the dragged folder's item disappeared; rows=%v", rowPaths(rows))
	}
	for _, rel := range []string{"Box/Alpha.md", "Box/Sub/Item.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("same-folder drag changed %s: %v", rel, err)
		}
	}
}
