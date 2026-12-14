package shell

import (
	"github.com/egoist/mygo"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	dialogsui "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/export"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebarhost"
	"github.com/wheregrassdreams/tarn/internal/shell/workbench"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// inspectorTogglePlacement is the one switch between the two candidates this
// exploration compares. Changing it moves the control between the window's
// title band and the document header's right cluster; neither placement needs
// a different layout calculation, because both read this value.
const inspectorTogglePlacement = workbench.InspectorToggleTitleBand

// inspectorTogglePlacementOverride lets the opt-in shot test render both
// candidates in one run. Production never writes it; a shipped frame reads the
// constant above.
var inspectorTogglePlacementOverride *workbench.InspectorTogglePlacement

func activeInspectorTogglePlacement() workbench.InspectorTogglePlacement {
	if inspectorTogglePlacementOverride != nil {
		return *inspectorTogglePlacementOverride
	}
	return inspectorTogglePlacement
}

// inspectorToggleHint is the tooltip that carries the sheet's state: the same
// pattern as the left toggle's "Show/Hide Sidebar", not a second open marker.
func (a *App) inspectorToggleHint() string {
	if a.features.properties != nil && a.features.properties.IsOpen() {
		return i18n.PropertyHide()
	}
	return i18n.PropertyShowPanel()
}

// toggleInspector is the one action both placements dispatch. The properties
// host owns the feature's content and open state; the window's sidebar host is
// told in the same handler, so the trailing column's reveal is a host state
// change rather than a second animation. Opening also re-projects the active
// document, and closing leaves the feature's drafts untouched, as its own
// Close does.
func (a *App) toggleInspector() {
	if a == nil || a.features.properties == nil {
		return
	}
	open := !a.features.properties.IsOpen()
	if open {
		a.features.properties.Open()
	} else {
		a.features.properties.Close()
	}
	if host := a.sidebarHost(a.activeSession()); host != nil {
		host.SetOpen(sidebarhost.Trailing, open)
	}
	a.invalidate()
}

// renderEditorHeaderFor draws the document header for the window whose session
// built it. Header buttons run on input, after the frame that drew them: the
// captured session keeps Save, Export and Info on that window's document.
func (a *App) renderEditorHeaderFor(flat bool, session *windowSession) {
	if a == nil {
		return
	}
	noteeditor.RenderHeader(a.editorHeaderModel(flat), func(action noteeditor.HeaderAction) {
		a.withSession(session, func() { a.dispatchEditorHeader(action) })
	})
}

func (a *App) editorHeaderModel(flat bool) noteeditor.HeaderModel {
	snapshot := a.documentSnapshot()
	path := snapshot.Path
	if a.imageDocumentOpen() {
		path = a.imageDocumentPath()
	}
	label := path
	if path == "" {
		label = i18n.DocumentUntitled()
	} else if a.root != "" {
		if relative, err := filepath.Rel(a.root, path); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			label = filepath.ToSlash(relative)
		}
	}
	commands := a.noteEditor()
	mode := ""
	if commands != nil && commands.ModalCommands() != nil {
		mode = commands.ModalCommands().ModeLabel()
	}
	items := []string{i18n.DocumentPathValue(label)}
	// A picture has no characters or lines to count; only its path and its
	// file's modification time are true of it.
	if !a.imageDocumentOpen() {
		chars := utf8.RuneCountInString(snapshot.Source)
		lines := strings.Count(snapshot.Source, "\n") + 1
		items = append(items, i18n.DocumentCharacterLineCount(chars, lines))
	}
	if info, err := os.Stat(path); err == nil {
		items = append(items, i18n.DocumentModifiedAt(info.ModTime()))
	}
	model := noteeditor.HeaderModel{
		Flat:       flat,
		PanelWidth: a.sidebarReveal(), HeaderHeight: titleBand,
		Path: label, HasPrevious: a.activeHistory() != nil && a.activeHistory().CanMove(-1),
		HasNext:       a.activeHistory() != nil && a.activeHistory().CanMove(1),
		ImageDocument: a.imageDocumentOpen(), Mode: mode, Status: a.statusLine.text,
		Dirty: snapshot.Dirty, Properties: a.features.properties != nil && a.features.properties.Enabled(),
		CanExport: path != "" && !a.imageDocumentOpen() && doctypes.IsMarkdownPath(path),
		InfoItems: items, HasFile: path != "",
	}
	if reads, ok := commands.(noteeditor.HeaderReadCommands); ok {
		live := reads.HeaderReads()
		model.Reads = &live
	}
	if activeInspectorTogglePlacement() == workbench.InspectorToggleMainHeader {
		model.InspectorToggle = func() {
			workbench.RenderInspectorToggle(workbench.InspectorToggleOptions{
				Label:   i18n.PropertyPanelLabel(),
				Hint:    a.inspectorToggleHint(),
				Icon:    componenticons.PanelRightMark(),
				OnClick: a.toggleInspector,
			})
		}
	}
	return model
}

func (a *App) dispatchEditorHeader(action noteeditor.HeaderAction) {
	switch action.Kind {
	case noteeditor.HeaderBack:
		a.navigateDocumentHistory(-1)
	case noteeditor.HeaderForward:
		a.navigateDocumentHistory(1)
	case noteeditor.HeaderOpenImagePreview:
		a.openImagePreview(a.imageDocumentPath())
	case noteeditor.HeaderSave:
		if a.documents.save != nil {
			a.documents.save.Save()
		}
	case noteeditor.HeaderOpenProperties:
		if a.features.properties != nil {
			a.features.properties.Open()
			if host := a.sidebarHost(a.activeSession()); host != nil {
				host.SetOpen(sidebarhost.Trailing, true)
			}
			a.invalidate()
		}
	case noteeditor.HeaderToggleInspector:
		a.toggleInspector()
	case noteeditor.HeaderRevealFile:
		if path := a.activeDocumentPath(); path != "" {
			mygo.Shell.ShowItemInFolder(path)
		}
	case noteeditor.HeaderExportMarkdown:
		if a.dialogs.exportHost != nil {
			a.dialogs.exportHost.Select(dialogsui.ExportMarkdown)
		}
	case noteeditor.HeaderExportHTML:
		if a.dialogs.exportHost != nil {
			a.dialogs.exportHost.Select(dialogsui.ExportHTML)
		}
	case noteeditor.HeaderExportPDF:
		if a.dialogs.exportHost != nil {
			a.dialogs.exportHost.Select(dialogsui.ExportPDF)
		}
	case noteeditor.HeaderOpenHistory:
		if commands := a.noteEditor(); commands != nil {
			if entries, err := commands.ListHistory(a.documentPath()); err == nil {
				a.dialogs.documentDialogs.OpenHistory(a.documentPath(), entries)
			}
		}
	case noteeditor.HeaderOpenRecovery:
		if commands := a.noteEditor(); commands != nil {
			if drafts, err := commands.ListDrafts(); err == nil {
				a.dialogs.documentDialogs.OpenRecovery(drafts)
			}
		}
	case noteeditor.HeaderOpenBacklinks:
		a.openLinks()
	case noteeditor.HeaderSetWorkspace:
		if path := a.activeDocumentPath(); path != "" {
			a.setWorkspace(filepath.Dir(path))
		}
	case noteeditor.HeaderCopyPath:
		if path := a.activeDocumentPath(); path != "" {
			mygo.Clipboard.WriteText(path)
			a.notice(i18n.DocumentCopiedPath())
		}
	}
	a.invalidate()
}
