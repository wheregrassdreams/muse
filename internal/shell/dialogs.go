package shell

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/exporter"
	"github.com/wheregrassdreams/tarn/internal/shell/features/dialogs"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// saveDialog is the NativeUI platform seam used by export integration tests.
// Production delegates to MyGo's system save panel.
var saveDialog = mygo.Dialog.Save

var openDialog = mygo.Dialog.Open

func (a *App) openFileDialog() {
	if a == nil || a.dialogs.fileDialogs == nil {
		return
	}
	// Opening one file does not need a vault: the picked file's folder becomes
	// the workspace once the note is open, which is how a first document is
	// opened from the landing screen.
	a.dialogs.fileDialogs.OpenFile(dialogs.Request{
		Title: i18n.CommonDialogFileTitle(), FilterName: i18n.CommonDialogOpenFileFilter(),
		Extensions: append(doctypes.EditableExtensions(), doctypes.ImageExtensions()...),
	})
}

func (a *App) openFolderDialog() {
	if a == nil || a.dialogs.fileDialogs == nil {
		return
	}
	a.dialogs.fileDialogs.OpenFolder(dialogs.Request{Title: i18n.CommonDialogFolderTitle()})
}

func (a *App) save() {
	if a == nil || a.documents.save == nil {
		return
	}
	// Save belongs to a note the editor holds. A picture tab has no editor, so
	// the command is absent from the document menus; a keyboard route that
	// still reaches it does nothing instead of reporting a workflow failure.
	if a.noteEditor() == nil {
		return
	}
	a.documents.save.Save()
}

func applicationExportFormat(format dialogs.ExportFormat) exporter.Format {
	switch format {
	case dialogs.ExportHTML:
		return exporter.ExportHTML
	case dialogs.ExportPDF:
		return exporter.ExportPDF
	default:
		return exporter.ExportMarkdown
	}
}

func exportFormatLabel(format dialogs.ExportFormat) string {
	switch format {
	case dialogs.ExportHTML:
		return i18n.DocumentExportHTML()
	case dialogs.ExportPDF:
		return i18n.DocumentExportPDF()
	default:
		return i18n.DocumentExportMarkdown()
	}
}

func (a *App) coreMigrationSource() dialogs.MigrationSource {
	if a == nil || a.workspace.vault == nil {
		return dialogs.MigrationSource{}
	}
	session := a.workspace.vault
	root := a.workspace.vaultSnapshot.Root
	if root == "" {
		root = session.Snapshot().Root
	}
	candidates := document.CollectCoreMetadataCandidates(appCoreMetadataSource{session: session, root: root})
	return dialogs.MigrationSource{
		Ready: a.workspace.vaultSnapshot.Ready, Token: coreMigrationToken(session),
		Root: root, OpenPath: a.documentPath(), Candidates: candidates,
	}
}

// coreMetadataSession is the narrow index port appCoreMetadataSource needs.
// *applicationvault.Session satisfies it; the interface exists so the
// absolute-path adapter can be exercised without a live vault.
type coreMetadataSession interface {
	Paths() []string
	Document(path string) (applicationvault.Document, bool)
}

// appCoreMetadataSource adapts the vault session to document.CoreMetadataSource.
// Paths translates the session's vault-relative catalog into absolute paths, as
// the document port contract requires; ReadDocument keeps accepting the
// vault-relative paths that CollectCoreMetadataCandidates derives from them.
type appCoreMetadataSource struct {
	session coreMetadataSession
	root    string
}

func (s appCoreMetadataSource) RootPath() string { return s.root }

// Paths returns absolute paths, joining vault-relative session entries onto the
// absolute vault root. Entries that are already absolute are kept as-is and
// duplicates are dropped. An empty or relative root yields no paths: the
// absolute-path contract cannot be honoured without a root that is independent
// of the process working directory.
func (s appCoreMetadataSource) Paths() []string {
	if s.session == nil || s.root == "" || !filepath.IsAbs(s.root) {
		return nil
	}
	relative := s.session.Paths()
	if len(relative) == 0 {
		return nil
	}
	paths := make([]string, 0, len(relative))
	seen := make(map[string]struct{}, len(relative))
	for _, path := range relative {
		if path == "" {
			continue
		}
		absolute := path
		if !filepath.IsAbs(absolute) {
			absolute = filepath.Join(s.root, path)
		}
		if _, ok := seen[absolute]; ok {
			continue
		}
		seen[absolute] = struct{}{}
		paths = append(paths, absolute)
	}
	if len(paths) == 0 {
		return nil
	}
	return paths
}

func (s appCoreMetadataSource) ReadDocument(relativePath string) (document.CoreMetadataDocument, bool) {
	if s.session == nil {
		return document.CoreMetadataDocument{}, false
	}
	doc, ok := s.session.Document(relativePath)
	if !ok {
		return document.CoreMetadataDocument{}, false
	}
	return document.CoreMetadataDocument{Source: doc.Source, Revision: doc.Revision}, true
}

func coreMigrationToken(session *applicationvault.VaultSession) string {
	if session == nil {
		return ""
	}
	return fmt.Sprintf("%p", session)
}

// renderCoreMetadataMigration is called by the shell's overlay composition.
func (a *App) renderCoreMetadataMigration() {
	if a != nil && a.dialogs.migrationHost != nil {
		a.dialogs.migrationHost.Render()
	}
}
