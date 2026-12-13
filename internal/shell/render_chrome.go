package shell

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	dialogsui "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/export"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/titlebar"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// inspectorTogglePlacement is the one switch between the two candidates this
// exploration compares. Changing it moves the control between the window's
// title band and the document header's right cluster; neither placement needs
// a different layout calculation, because both read this value.
const inspectorTogglePlacement = shellui.InspectorToggleTitleBand

// inspectorTogglePlacementOverride lets the opt-in shot test render both
// candidates in one run. Production never writes it; a shipped frame reads the
// constant above.
var inspectorTogglePlacementOverride *shellui.InspectorTogglePlacement

func activeInspectorTogglePlacement() shellui.InspectorTogglePlacement {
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
// host owns the open state; opening also re-projects the active document, and
// closing leaves the feature's drafts untouched, as its own Close does.
func (a *App) toggleInspector() {
	if a == nil || a.features.properties == nil {
		return
	}
	if a.features.properties.IsOpen() {
		a.features.properties.Close()
	} else {
		a.features.properties.Open()
	}
	a.invalidate()
}

func (a *App) renderEditorHeader(flat bool) {
	a.renderEditorHeaderFor(flat, a.windowing.viewing)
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

// renderEditorHeaderOverlay floats the document header over the page's top
// band. The strip is transparent on purpose: the graded blur behind it is the
// separation, and a fill or a hairline would be a second one laid over the
// pixels the blur just softened. The header is always there, so the note's
// location stays readable while the note scrolls under it.
func (a *App) renderEditorHeaderOverlay(pane ui.Rect) {
	c := ui.Current()
	if a == nil || c == nil {
		return
	}
	// The header floats over the page's cut edge, so it is page chrome above
	// that edge: both are in the window's overlay stack, and the ladder puts
	// the header one rung above the edge it sits on. It gets a page box of
	// its own, clipped to the canvas, so the clip is the same one the page
	// gives its blocks and no block rung can paint over the header.
	// The editor's own page rect, reported by its draw. The top edge and the
	// header share this one page box, so the edge cannot paint over the header
	// and the header cannot land in the tab band; a frame before the draw
	// falls back to the canvas pane.
	page := pane
	if a.panelState.editorEdgeValid {
		page = a.panelState.editorEdgePage
	}
	if page.Y <= 0 {
		page.Y = titleBand
	}
	zlayers.OpenPage(page, appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth))
	defer zlayers.ClosePage()
	if a.panelState.editorEdgeValid {
		if edge, ok := a.editorScrollEdge(a.panelState.editorEdgeScroll); ok {
			zlayers.Build(zlayers.PageScrollEdge, func() { edge.PaintBand(page) })
		}
	}
	zlayers.Build(zlayers.PageChrome, func() {
		bar := ui.Box().Style(s.Position(s.Absolute), s.Left(page.X), s.Top(page.Y), s.Width(page.W), s.Height(editorHeaderH))
		bar.Children(func() { a.renderEditorHeader(a.panelState.flat) })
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
	mode := ""
	if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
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
	if activeInspectorTogglePlacement() == shellui.InspectorTogglePageHeader {
		model.InspectorToggle = func() {
			shellui.RenderInspectorToggle(shellui.InspectorToggleOptions{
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

// editorHeader is retained as the narrow callback used by hosted image
// documents. The implementation is the same header rendered by the note
// canvas, so both content types keep the same controls and dimensions.
func (a *App) editorHeader() { a.renderEditorHeader(false) }

func (a *App) headerH() float32 {
	return editorHeaderH
}

// renderChromeSlots hands the title band's app slots to the framework. The
// left toggle is a leading slot; it right-aligns inside the zone so the
// control keeps its place at the sidebar's edge.
func (a *App) renderChromeSlots(g layout.Output, session *windowSession) {
	icon, tooltip := componenticons.PanelLeftOpen(), i18n.AiSidebarShow()
	if a.sidebarState(session).Open {
		icon, tooltip = componenticons.PanelLeftClose(), i18n.AiSidebarHide()
	}
	slot := contract.Slot{
		ID:   "panel-toggle",
		Size: contract.SlotSize{Flex: true},
		View: func(r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			button := shellui.RenderPanelToggleContent(shellui.PanelToggleContent{
				Label: i18n.SidebarLabel(), Tooltip: tooltip, Icon: icon,
				OnClick: func() {
					if w := a.workbenchFor(session); w != nil {
						w.TogglePanel()
					}
				},
			})
			x := r.X + r.W - appearance.ToggleSize - shellui.PanelToggleInset()
			if x < r.X {
				x = r.X
			}
			button.Style(s.Position(s.Absolute), s.Left(x), s.Top(r.Y+(r.H-appearance.ToggleSize)/2))
		},
	}
	titlebar.RenderSlots(g, []contract.Slot{slot}, nil, nil)
}
