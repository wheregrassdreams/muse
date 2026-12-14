package tabs

import (
	"fmt"
	"path/filepath"
	"slices"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/workspace"
)

// ---- Tab use cases shared by the app and the strip ----

// TabTypeFacts resolves what the strip draws about a tab's document: the
// registered type's ID and whether its body opens on the media surface. A path
// no type claims has no type and is not media; IsMedia owns the answer so the
// strip cannot drift from the surface the composition root opens.
func TabTypeFacts(absolute string) (typeID string, isImage bool) {
	if absolute == "" {
		return "", false
	}
	tp := doctypes.TypeOfPath(absolute)
	if tp == nil {
		return "", false
	}
	return tp.ID, tp.IsMedia()
}

// ActiveTabPane returns the pane a tab is showing, or "" when the state has no
// such tab.
func ActiveTabPane(state workspace.State, tabID workspace.TabID) workspace.PaneID {
	for _, tab := range state.Tabs {
		if tab.ID == tabID {
			return tab.ActivePaneID
		}
	}
	return ""
}

// SameDocumentPath reports whether two paths name the same document. An empty
// side is never the same document.
func SameDocumentPath(left, right string) bool {
	if left == "" || right == "" {
		return false
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

// NextTabID returns the first tab id the state does not use.
func NextTabID(state workspace.State) workspace.TabID {
	for index := 1; ; index++ {
		id := workspace.TabID(fmt.Sprintf("tab-%d", index))
		if !slices.ContainsFunc(state.Tabs, func(tab workspace.Tab) bool { return tab.ID == id }) {
			return id
		}
	}
}

// NextPaneID returns the first pane id the state does not use.
func NextPaneID(state workspace.State) workspace.PaneID {
	for index := 1; ; index++ {
		id := workspace.PaneID(fmt.Sprintf("pane-%d", index))
		used := slices.ContainsFunc(state.Tabs, func(tab workspace.Tab) bool {
			return slices.ContainsFunc(tab.Panes(), func(pane workspace.Pane) bool { return pane.ID == id })
		})
		if !used {
			return id
		}
	}
}

// ---- The strip's document menu ----

// MenuAction names one command of the strip's document menu. The id is the
// string the menu reports back, so rendering, filtering and dispatch all read
// the same row instead of three parallel lists.
type MenuAction uint8

const (
	MenuInvalid MenuAction = iota
	MenuSave
	MenuExportMarkdown
	MenuExportHTML
	MenuExportPDF
	MenuCopyPath
	MenuProperties
	MenuHome
	MenuClose
)

// MenuCommand is one command of the strip's document menu.
type MenuCommand struct {
	Action   MenuAction
	ID       string
	Label    func() string
	NoteOnly bool
}

// MenuCommands is the strip's document menu, in order. NoteOnly marks the
// commands that write a note: an image tab has no editor, so they are absent.
var MenuCommands = [...]MenuCommand{
	{Action: MenuSave, ID: "save", Label: i18n.MenuSave, NoteOnly: true},
	{Action: MenuExportMarkdown, ID: "export-md", Label: i18n.DocumentExportMarkdown, NoteOnly: true},
	{Action: MenuExportHTML, ID: "export-html", Label: i18n.DocumentExportHTML, NoteOnly: true},
	{Action: MenuExportPDF, ID: "export-pdf", Label: i18n.DocumentExportPDF, NoteOnly: true},
	{Action: MenuCopyPath, ID: "copy-path", Label: i18n.DocumentCopyPathMenu},
	{Action: MenuProperties, ID: "properties", Label: i18n.DocumentInfo},
	{Action: MenuHome, ID: "home", Label: i18n.CollectionHome},
	{Action: MenuClose, ID: "close", Label: i18n.CommonClose},
}

// MenuCommandByID finds the menu command with the given id.
func MenuCommandByID(id string) (MenuCommand, bool) {
	for _, item := range MenuCommands {
		if item.ID == id {
			return item, true
		}
	}
	return MenuCommand{}, false
}
