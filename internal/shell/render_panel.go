package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"github.com/wheregrassdreams/tarn/internal/shell/workbench"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"path/filepath"
)

// renderPanelSurface restores the shared workspace header and footer that
// frame every sidebar feature. Feature renderers own only the panel body.
func (a *App) renderPanelSurface(surface workbench.Surface, render func()) {
	c := ui.Current()
	if a == nil || c == nil {
		return
	}
	name := i18n.DocumentUntitled()
	if a.root != "" {
		// The vault's own display name first, as the sidebar's brand row reads
		// it; the folder's name when the vault has none.
		name = a.vaultShownName()
	} else if path := a.activeDocumentPath(); path != "" {
		name = filepath.Base(filepath.Dir(path))
	}
	// The host owns the column's width; this body fills what it is given.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// The title band keeps clear of the window controls, which move as
		// the window enters and leaves full screen: the inset is read in the
		// style's binding rather than once for the life of the panel.
		bar := c.TitleBar()
		ui.Row().Style(s.Height(titleBand), s.NoShrink(true), s.Padding(0, 8), s.PaddingLeft(func() float32 {
			return max(float32(34), bar.Get().Left+34)
		})).DragWindow().Children(func() {
			if a.features.settings != nil && a.features.settings.Runtime().AIEnabled {
				a.panelIcon(componenticons.AI(), i18n.AiAssistant(), func() { a.selectPanel(workbench.SurfaceAgent) })
			}
		})
		ui.Row().Style(s.Height(44), s.NoShrink(true), s.Padding(0, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
			space := ui.ButtonBase().Style(s.Height(28), s.Padding(0, 4), s.Radius(6)).Label(name).Tooltip(i18n.WorkspaceLabel())
			space.Menu(func(menu *ui.Menu) {
				menu.Item(i18n.FilesOpenFolderMenu()).OnClick(func() {
					a.openFolderDialog()
				})
				menu.Item(i18n.FilesOpenFileMenu()).OnClick(func() {
					a.openFileDialog()
				})
				menu.Separator()
				menu.Item(i18n.MenuOutline()).OnClick(func() {
					a.selectPanel(workbench.SurfaceOutline)
				})
				menu.Item(i18n.MenuSearchWorkspace()).OnClick(func() {
					a.openWorkspaceSearch()
				})
				if a.features.settings != nil && a.features.settings.Runtime().AIEnabled {
					menu.Item(i18n.AiAssistant()).OnClick(func() {
						a.selectPanel(workbench.SurfaceAgent)
					})
				}
			})
			space.Children(func() {
				ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"))
					ui.Icon(componenticons.ChevronDown()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Spacer()
			a.panelIcon(componenticons.Search(), i18n.MenuSearchWorkspace(), a.openWorkspaceSearch)
			ui.Row().Style(s.Height(28), s.Radius(8), s.Background(s.Palette.Surface), s.Align(s.Center)).Children(func() {
				a.panelIcon(componenticons.Edit(), i18n.DocumentNew(), func() {
					if a.root != "" {
						a.newFileIn(a.root)
					} else {
						a.newDoc()
					}
				})
				more := ui.ButtonBase().Style(s.Width(20), s.Height(28), s.Padding(0)).Label(i18n.DocumentNewMenu()).Tooltip(i18n.DocumentNewMenu())
				more.Menu(func(menu *ui.Menu) {
					menu.Item(i18n.FilesNewFolderMenu()).OnClick(func() {
						a.newFolderIn(a.root)
					})
				})
				more.Children(func() {
					ui.Icon(componenticons.ChevronDown()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
		if surface != workbench.SurfaceFiles {
			ui.Row().Style(s.Height(30), s.NoShrink(true), s.Padding(0, 10), s.Align(s.Center)).Children(func() {
				a.panelIcon(componenticons.ChevronLeft(), i18n.FilesBackToTree(), func() { a.selectPanel(workbench.SurfaceFiles) })
			})
		}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			if render != nil {
				render()
			}
		})
		ui.Row().Style(s.NoShrink(true), s.Padding(0, 8, 10, 8)).Children(func() {
			a.panelIconWithColor(componenticons.Settings(), i18n.SettingsTitle(), a.openSettings, s.Palette.TextMuted)
		})
	})
}

func (a *App) panelIcon(icon *ui.SVG, label string, fn func()) {
	c := ui.Current()
	color := s.Palette.TextMuted
	if c.Theme().Dark {
		color = s.RGBA(255, 255, 255, 0.92)
	}
	a.panelIconWithColor(icon, label, fn, color)
}

func (a *App) panelIconWithColor(icon *ui.SVG, label string, fn func(), color s.Color) {
	button := ui.ButtonBase().Style(s.Width(26), s.Height(26), s.Radius(6), s.Padding(0), s.Justify(s.Center), s.Align(s.Center)).Label(label).Tooltip(label)
	if fn != nil {
		// The hover tint is a style state: it follows the pointer with no
		// per-frame read of the element.
		button.Style(s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(fn)
	}
	button.Children(func() { ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(color)) })
}

// homePageMargin is the overview page's side margin, either side of the grid.
const homePageMargin float32 = 24

// renderCollectionHome draws the overview of the selected collection. It is
// not a tab: the tab strip stays visible above it and no tab is active.
func (a *App) renderCollectionHome(pane ui.Rect) {
	c := ui.Current()
	if a == nil || c == nil {
		return
	}
	collection, _ := a.activeCollectionModel()
	cards, count, revision := a.homeCardList()
	mode := vaulthome.Grid
	if a.home.mode == int(vaulthome.List) {
		mode = vaulthome.List
	}
	// The page is named the way the type's sidebar row is: a renamed type
	// keeps one name wherever the reader meets it.
	title := a.typeLabel(collection)
	// The tree's own judgment of where a drag in flight would land, only
	// while the tree is the panel showing: a stale answer from a panel
	// since swapped would shrink copies over a sidebar that is not there.
	folderDrop := ""
	if a.panelOpen() && a.shellSurface() == workbench.SurfaceFiles {
		folderDrop = a.sidebar.drop.OverPath()
	}
	model := vaulthome.ViewModel{
		Title: title, CountLabel: i18n.WorkspaceNoteCount(count),
		// The shell measured the content pane; the grid lays out against it
		// instead of measuring its own page, which is zero until the first
		// frame has been laid out.
		Width: max(pane.W-2*homePageMargin, 0),
		Mode:  mode, Search: a.home.search, Scroll: a.home.scroll, ScrollIndicator: &a.home.scrollIndicator,
		Grid:              &a.home.grid,
		ScrollEdge:        a.headerFadeEnabled(),
		SearchPlaceholder: i18n.CollectionSearchPlaceholder(),
		Cards:             cards,
		Revision:          revision,
		EmptyTitle:        i18n.CollectionEmptyTitle(),
		EmptyMessage:      i18n.CollectionEmptyMessage(),
		NewLabel:          i18n.CollectionNewNote(),
		OpenLabel:         i18n.CollectionOpenFile(),
		MoveFolders:       a.moveVaultFolders,
		FolderDrop:        folderDrop,
	}
	vaulthome.Render(model, func(action vaulthome.Action) {
		switch action.Kind {
		case vaulthome.OpenNote:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
		case vaulthome.CopyPath:
			a.copyVaultPath(action.Path)
		case vaulthome.CopyLink:
			a.copyVaultLink(action.Path, action.Label)
		case vaulthome.Reveal:
			a.revealInSidebar(action.Path)
		case vaulthome.MoveInto:
			a.moveVaultItem(action.Path, action.TargetPath)
		case vaulthome.Trash:
			a.trashVaultItem(action.Path)
		case vaulthome.SetGrid:
			a.home.mode = int(vaulthome.Grid)
			a.invalidate()
		case vaulthome.SetList:
			a.home.mode = int(vaulthome.List)
			a.invalidate()
		case vaulthome.SearchChanged:
			a.home.search = action.Query
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			a.home.scroll = ui.NewScrollState()
			a.home.grid = vaulthome.GridState{}
			a.invalidate()
		case vaulthome.NewNote:
			if a.root != "" {
				a.newFileIn(a.activeDirectory())
			} else {
				a.newDoc()
			}
		case vaulthome.OpenFile:
			a.openFileDialog()
		}
	})
}
