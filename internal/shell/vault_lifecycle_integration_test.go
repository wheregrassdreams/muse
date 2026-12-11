package shell

import (
	"os"
	"path/filepath"
	"testing"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
)

func vaultRowsForIntegration(a *App, root string) []explorer.Row {
	files := vaultfiles.NewFileUseCases(root, a.storage.fileOperations, nil)
	return a.features.fileTree.Rows(root, explorer.CatalogPort{
		Pending:  a.workspace.vault == nil || !a.workspace.vaultSnapshot.CatalogReady || filepath.Clean(a.workspace.vaultSnapshot.Root) != filepath.Clean(root),
		Revision: a.workspace.vaultSnapshot.FilesRevision,
		Children: func(directory string) []explorer.CatalogEntry {
			if a.workspace.vault == nil || !a.workspace.vaultSnapshot.CatalogReady || filepath.Clean(a.workspace.vaultSnapshot.Root) != filepath.Clean(root) {
				return nil
			}
			entries := files.CatalogChildren(a.workspace.vault, a.storage.directoryCatalog, directory, vaultfiles.CatalogVersion{
				Ready: a.workspace.vaultSnapshot.CatalogReady, Revision: a.workspace.vaultSnapshot.FilesRevision,
			})
			children := make([]explorer.CatalogEntry, 0, len(entries))
			for _, entry := range entries {
				switch entry.Kind {
				case vaultfiles.EntryDirectory:
					children = append(children, explorer.CatalogEntry{Path: entry.Path, Kind: explorer.CatalogDirectory})
				case vaultfiles.EntryRegular:
					children = append(children, explorer.CatalogEntry{Path: entry.Path, Kind: explorer.CatalogFile})
				}
			}
			return children
		},
		VisibleFile: doctypes.IsVisibleWorkspacePath,
	})
}

func TestCatalogVersionRefreshesTreeCachedBeforeVaultStartup(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "first.md")
	if err := os.WriteFile(note, []byte("# first"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newFileTreeTestApp(t, root)
	session := a.workspace.vault
	a.workspace.vault = nil
	a.workspace.vaultSnapshot = applicationvault.SessionSnapshot{}

	a.setWorkspace(root)
	if got := vaultRowsForIntegration(a, root); len(got) != 0 {
		t.Fatalf("rows before vault startup = %v, want empty", got)
	}

	a.workspace.vault = session
	a.workspace.vaultSnapshot = session.Snapshot()
	got := vaultRowsForIntegration(a, root)
	if len(got) != 1 || got[0].Path != note {
		t.Fatalf("rows after SessionReady = %+v, want [%s]", got, note)
	}
}

func TestCloseVaultSessionReleasesWikiSuggestionData(t *testing.T) {
	root := t.TempDir()
	a := newFileTreeTestApp(t, root)
	session := a.workspace.vault

	a.closeVaultSessionNow()

	if a.workspace.vault != nil {
		t.Fatal("closeVaultSessionNow left a vault session attached")
	}
	if session.Snapshot().Ready || session.WikiSuggestions() != nil {
		t.Fatal("closeVaultSessionNow retained data for the closed session")
	}
}

func TestWorkspaceSwitchReleasesPreviousVaultSession(t *testing.T) {
	oldRoot, newRoot := t.TempDir(), t.TempDir()
	a := newFileTreeTestApp(t, oldRoot)
	session := a.workspace.vault

	a.setWorkspace(newRoot)

	if a.workspace.vault == session {
		t.Fatal("workspace switch retained the previous vault session")
	}
}
