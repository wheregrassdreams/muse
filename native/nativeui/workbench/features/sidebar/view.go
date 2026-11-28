// Package sidebar renders the application sidebar of the redesigned shell:
// the brand row, the collection navigation, top-level folder types and the
// note list.
//
// The package is a pure renderer. It receives a plain view model and
// dispatches typed user intents; navigation, collection membership, note
// loading and window operations belong to the application shell.
package sidebar

import (
	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/theme"
)

// Collection is one clickable organisational row: a built-in collection or a
// top-level vault folder. ID is opaque to this package.
type Collection struct {
	ID       string
	Label    string
	Icon     *ui.SVG
	Selected bool
}

// Note is one already ordered and already visible note row.
type Note struct {
	Path     string
	Title    string
	Icon     *ui.SVG
	Selected bool
}

// ViewModel is the caller's projection of the sidebar. The host owns vault
// discovery, filtering, selection and localized labels.
type ViewModel struct {
	AppName     string
	VaultName   string
	ShowAI      bool
	Collections []Collection
	Types       []Collection
	Notes       []Note
	Labels      Labels
	// ScrollEdge softens the note list as it scrolls under the fixed rows.
	ScrollEdge bool
	// Scroll keeps the list's place.
	Scroll *ui.ScrollState
}

// Labels carries the visible text of the sidebar. Empty fields fall back to
// DefaultLabels, so a host only overrides what it wants to change.
type Labels struct {
	Types       string
	Notes       string
	EmptyNotes  string
	Search      string
	New         string
	NewMenu     string
	SwitchVault string
	Settings    string
	AI          string
	NewNote     string
	NewFolder   string

	// OpenFolder, OpenFile and Outline label the vault menu.
	OpenFolder string
	OpenFile   string
	Outline    string
}

// DefaultLabels returns locale-backed defaults for the sidebar chrome.
func DefaultLabels() Labels {
	return Labels{
		Types:       "Types",
		Notes:       "Notes",
		EmptyNotes:  "No notes yet",
		Search:      locales.MenuSearchWorkspace(),
		New:         locales.DocumentNew(),
		NewMenu:     locales.MenuNew(),
		SwitchVault: locales.MenuOpenFolder(),
		Settings:    locales.SettingsTitle(),
		AI:          locales.AiAssistant(),
		NewNote:     locales.DocumentNew(),
		NewFolder:   locales.FilesNewFolderMenu(),
		OpenFolder:  locales.MenuOpenFolder(),
		OpenFile:    locales.CommonOpenFile(),
		Outline:     locales.MenuOutline(),
	}
}

func (l Labels) withDefaults() Labels {
	d := DefaultLabels()
	l.Types = or(l.Types, d.Types)
	l.Notes = or(l.Notes, d.Notes)
	l.EmptyNotes = or(l.EmptyNotes, d.EmptyNotes)
	l.Search = or(l.Search, d.Search)
	l.New = or(l.New, d.New)
	l.NewMenu = or(l.NewMenu, d.NewMenu)
	l.SwitchVault = or(l.SwitchVault, d.SwitchVault)
	l.Settings = or(l.Settings, d.Settings)
	l.AI = or(l.AI, d.AI)
	l.NewNote = or(l.NewNote, d.NewNote)
	l.NewFolder = or(l.NewFolder, d.NewFolder)
	l.OpenFolder = or(l.OpenFolder, d.OpenFolder)
	l.OpenFile = or(l.OpenFile, d.OpenFile)
	l.Outline = or(l.Outline, d.Outline)
	return l
}

func or(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// ActionKind is the kind of a sidebar intent.
type ActionKind uint8

const (
	// SelectCollection opens a collection home; CollectionID is set.
	SelectCollection ActionKind = iota + 1
	// OpenNote opens a note in the editor; Path is set.
	OpenNote
	// Search opens workspace search.
	Search
	// NewNote creates a note in the active collection.
	NewNote
	// NewFolder creates a top-level folder.
	NewFolder
	// SwitchVault asks the host for its own vault switcher. Render does not
	// emit it: the brand menu is rendered in place.
	SwitchVault
	// Settings opens the settings window.
	Settings
	// ToggleAI shows or hides the AI assistant.
	ToggleAI
	// OpenFolder opens a folder as the vault.
	OpenFolder
	// OpenFile opens a file in the editor.
	OpenFile
	// ToggleOutline shows or hides the outline panel.
	ToggleOutline
)

// Action is a typed sidebar intent. Only the fields the kind needs are set.
type Action struct {
	Kind         ActionKind
	CollectionID string
	Path         string
}

var logoPurple = ui.Hex("#7c5cff")

const (
	dragRowMinHeight = 44
	brandRowHeight   = 44
	rowHeight        = 28
	rowRadius        = 7
	footerHeight     = 32
	// The rows blur as they slide under the section header, sharp again this
	// far below it.
	sidebarEdgeReach = 14
	sidebarEdgeBlur  = 6
)

// Render draws the sidebar into the area its parent gives it: the full height
// of the panel, transparent so the shell's canvas or material shows through.
func Render(c *ui.Context, model ViewModel, dispatch func(Action)) {
	if c == nil {
		return
	}
	labels := model.Labels.withDefaults()
	ui.Column(c).Fill().Background(ui.Transparent).Padding(0, 10).Children(func() {
		dragRow(c)
		brandRow(c, model, labels, dispatch)
		collectionRows(c, model.Collections, dispatch)
		if len(model.Types) > 0 {
			divider(c)
			eyebrow(c, labels.Types)
			typeRows(c, model.Types, dispatch)
		}
		divider(c)
		eyebrow(c, labels.Notes)
		notes(c, model.Notes, labels, model.ScrollEdge, model.Scroll, dispatch)
		footer(c, labels, dispatch)
	})
}

// dragRow is the window drag band. It paints nothing: the system traffic
// lights and the shell's absolute panel toggle own the left area.
func dragRow(c *ui.Context) {
	bar := c.TitleBar()
	ui.Row(c).Height(max(float32(dragRowMinHeight), bar.Height)).Shrink(0).
		Padding(0, bar.Right, 0, bar.Left).DragWindow()
}

func brandRow(c *ui.Context, model ViewModel, labels Labels, dispatch func(Action)) {
	t := c.Theme()
	dark := t.Dark
	ui.Row(c).Height(brandRowHeight).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
		logo(c)
		ui.Text(c, appName(model.AppName)).FontSize(14).FontWeight(600).
			TextColor(theme.SidebarText(dark)).SingleLine()
		vaultMenu(c, model, labels, dispatch)
		ui.Spacer(c)
		if model.ShowAI {
			iconButton(c, icons.AI(), labels.AI, theme.SidebarIcon(dark), func() {
				emit(dispatch, Action{Kind: ToggleAI})
			})
		}
		iconButton(c, icons.Search(), labels.Search, theme.SidebarIcon(dark), func() {
			emit(dispatch, Action{Kind: Search})
		})
		newNoteGroup(c, labels, dispatch)
	})
}

func logo(c *ui.Context) {
	ui.Box(c).Size(22, 22).Shrink(0).Radius(6).Background(logoPurple).
		Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "M").FontSize(12).FontWeight(700).TextColor(ui.RGBA(255, 255, 255, 1))
	})
}

func appName(name string) string {
	if name == "" {
		return "Muse"
	}
	return name
}

// vaultMenu is the small chevron beside the brand name. The menu is rendered
// here; choosing an item dispatches its intent.
func vaultMenu(c *ui.Context, model ViewModel, labels Labels, dispatch func(Action)) {
	t := c.Theme()
	dark := t.Dark
	button := ui.ButtonBase(c).Size(20, 22).Shrink(0).Radius(6).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(labels.SwitchVault).Tooltip(labels.SwitchVault)
	if button.Hovered() {
		button.Background(hoverFill(t))
	}
	button.Menu(func(menu *ui.Menu) {
		if model.VaultName != "" {
			menu.Item(model.VaultName).Disabled(true)
			menu.Separator()
		}
		if menu.Item(labels.OpenFolder).Chosen() {
			emit(dispatch, Action{Kind: OpenFolder})
		}
		if menu.Item(labels.OpenFile).Chosen() {
			emit(dispatch, Action{Kind: OpenFile})
		}
		if menu.Item(labels.Outline).Chosen() {
			emit(dispatch, Action{Kind: ToggleOutline})
		}
		menu.Separator()
		if menu.Item(labels.Search).Chosen() {
			emit(dispatch, Action{Kind: Search})
		}
		if model.ShowAI && menu.Item(labels.AI).Chosen() {
			emit(dispatch, Action{Kind: ToggleAI})
		}
	})
	button.Children(func() {
		ui.Icon(c, icons.ChevronDown()).Size(12, 12).TextColor(theme.SidebarIcon(dark))
	})
}

func newNoteGroup(c *ui.Context, labels Labels, dispatch func(Action)) {
	t := c.Theme()
	iconButton(c, icons.New(), labels.New, theme.SidebarIcon(t.Dark), func() {
		emit(dispatch, Action{Kind: NewNote})
	})
	chevron := ui.ButtonBase(c).Size(18, 26).Shrink(0).Radius(6).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(labels.NewMenu).Tooltip(labels.NewMenu)
	if chevron.Hovered() {
		chevron.Background(hoverFill(t))
	}
	chevron.Menu(func(menu *ui.Menu) {
		if menu.Item(labels.NewNote).Chosen() {
			emit(dispatch, Action{Kind: NewNote})
		}
		if menu.Item(labels.NewFolder).Chosen() {
			emit(dispatch, Action{Kind: NewFolder})
		}
	})
	chevron.Children(func() {
		ui.Icon(c, icons.ChevronDown()).Size(11, 11).TextColor(theme.SidebarIcon(t.Dark))
	})
}

// iconButton is the 26x26 chrome button shared by the brand and footer rows.
func iconButton(c *ui.Context, icon *ui.SVG, label string, tint ui.Color, onClick func()) {
	button := ui.ButtonBase(c).Size(24, 24).Shrink(0).Radius(6).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Label(label).Tooltip(label)
	if button.Hovered() && onClick != nil {
		button.Background(hoverFill(c.Theme()))
	}
	if onClick != nil {
		button.OnClick(onClick)
	}
	button.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(tint)
	})
}

func collectionRows(c *ui.Context, collections []Collection, dispatch func(Action)) {
	if len(collections) == 0 {
		return
	}
	ui.Column(c).FillWidth().Shrink(0).Gap(1).Children(func() {
		for _, collection := range collections {
			collection := collection
			navRow(c, collectionIcon(collection), collection.Label, collection.Selected, func() {
				emit(dispatch, Action{Kind: SelectCollection, CollectionID: collection.ID})
			})
		}
	})
}

func typeRows(c *ui.Context, types []Collection, dispatch func(Action)) {
	ui.Column(c).FillWidth().Shrink(0).Gap(1).Children(func() {
		for _, folder := range types {
			folder := folder
			navRow(c, folderIcon(folder), folder.Label, folder.Selected, func() {
				emit(dispatch, Action{Kind: SelectCollection, CollectionID: folder.ID})
			})
		}
	})
}

func collectionIcon(collection Collection) *ui.SVG {
	if collection.Icon != nil {
		return collection.Icon
	}
	switch collection.ID {
	case "inbox":
		return icons.Inbox()
	case "recent":
		return icons.Clock()
	case "archive":
		return icons.Archive()
	case "all":
		return icons.Files()
	}
	return icons.Folder()
}

func folderIcon(folder Collection) *ui.SVG {
	if folder.Icon != nil {
		return folder.Icon
	}
	return icons.Folder()
}

func noteIcon(note Note) *ui.SVG {
	if note.Icon != nil {
		return note.Icon
	}
	return icons.Note()
}

// navRow is a collection or folder row: 32 high, 8 radius, 16 icon, 14 label.
func navRow(c *ui.Context, icon *ui.SVG, label string, selected bool, onClick func()) {
	t := c.Theme()
	dark := t.Dark
	row := ui.ButtonBase(c).Label(label).FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, 8).Gap(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	switch {
	case selected:
		row.Background(theme.SidebarSelected(dark))
	case row.Hovered():
		row.Background(hoverFill(t))
	}
	row.OnClick(onClick)
	row.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(theme.SidebarIcon(dark))
		ui.Column(c).FillWidth().MinWidth(0).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(500).
				TextColor(theme.SidebarText(dark)).SingleLine().Ellipsis("…")
		})
	})
}

// noteRow opens a note: 32 high, a 14px document icon, 13.5 label.
func noteRow(c *ui.Context, note Note, dispatch func(Action)) {
	t := c.Theme()
	dark := t.Dark
	title := note.Title
	if title == "" {
		title = note.Path
	}
	row := ui.ButtonBase(c).Label(title).FillWidth().Height(rowHeight).Shrink(0).
		Radius(rowRadius).Padding(0, 8).Gap(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	switch {
	case note.Selected:
		row.Background(theme.SidebarSelected(dark))
	case row.Hovered():
		row.Background(hoverFill(t))
	}
	row.OnClick(func() {
		emit(dispatch, Action{Kind: OpenNote, Path: note.Path})
	})
	row.Children(func() {
		ui.Icon(c, noteIcon(note)).Size(13, 13).TextColor(theme.SidebarIcon(dark))
		ui.Column(c).FillWidth().MinWidth(0).Children(func() {
			ui.Text(c, title).FontSize(12.5).FontWeight(500).
				TextColor(theme.SidebarText(dark)).SingleLine().Ellipsis("…")
		})
	})
}

// notes scrolls independently and fills the room the fixed sections leave.
func notes(c *ui.Context, list []Note, labels Labels, scrollEdge bool, scroll *ui.ScrollState, dispatch func(Action)) {
	ui.Box(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		body := ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).TrackScroll(scroll)
		if scrollEdge && scroll != nil && scroll.Y > 0.5 {
			// The rows blur and give up their alpha into the window's own
			// background: no band is painted, so a translucent sidebar keeps
			// the desktop's colour under its edge.
			if _, height := c.Size(); height > 0 {
				frac := min(min(scroll.Y, sidebarEdgeReach)/height, 0.5)
				body = body.
					GradedBlur(sidebarEdgeBlur, ui.LinearGradient{
						Angle: 180, From: ui.RGB(0, 0, 0), To: ui.Transparent,
						Start: 0, End: frac,
					}).
					MaskLinearGradient(ui.LinearGradient{
						Angle: 180, From: ui.Transparent, To: ui.RGB(0, 0, 0),
						Start: 0, End: frac,
					})
			}
		}
		body.Children(func() {
			if len(list) == 0 {
				ui.Row(c).FillWidth().Padding(8, 8).Children(func() {
					ui.Text(c, labels.EmptyNotes).FontSize(12).
						TextColor(c.Theme().TextMuted.Alpha(0.8)).Wrap()
				})
				return
			}
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, note := range list {
					note := note
					noteRow(c, note, dispatch)
				}
			})
		})
	})
}

func footer(c *ui.Context, labels Labels, dispatch func(Action)) {
	t := c.Theme()
	ui.Row(c).Height(footerHeight).Shrink(0).AlignItems(ui.Center).Children(func() {
		iconButton(c, icons.Settings(), labels.Settings,
			t.TextMuted.Alpha(0.7), func() { emit(dispatch, Action{Kind: Settings}) })
	})
}

func eyebrow(c *ui.Context, label string) {
	ui.Row(c).FillWidth().Shrink(0).Padding(10, 6, 4, 6).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(650).
			TextColor(theme.Eyebrow(c.Theme().Dark)).SingleLine().Ellipsis("…")
	})
}

func divider(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).MarginY(8).
		Background(theme.Divider(c.Theme().Dark))
}

func hoverFill(t *ui.Theme) ui.Color {
	return t.SurfaceHover.Alpha(0.6)
}

func emit(dispatch func(Action), action Action) {
	if dispatch != nil {
		dispatch(action)
	}
}
