package commandpalette

import "muse/locales"

const (
	DocumentNew         CommandID = "document.new"
	DocumentSave        CommandID = "document.save"
	DocumentSaveAs      CommandID = "document.save-as"
	WorkspaceSearch     CommandID = "workspace.search"
	WorkspaceQuickOpen  CommandID = "workspace.quick-open"
	DocumentOpenFile    CommandID = "document.open-file"
	WorkspaceOpenFolder CommandID = "workspace.open-folder"
	WorkspaceNewFile    CommandID = "workspace.new-file"
	WorkspaceNewFolder  CommandID = "workspace.new-folder"
	PanelFiles          CommandID = "panel.files"
	PanelOutline        CommandID = "panel.outline"
	WorkspaceSearchAll  CommandID = "workspace.search-all"
	AppSettings         CommandID = "app.settings"
	PanelAssistant      CommandID = "panel.ai-assistant"
	// UndoTypeRename reverses the last vault-wide type rename. The root adds
	// it only while an undoable run exists, since it is not a capability the
	// catalog can decide on its own.
	UndoTypeRename CommandID = "vault.undo-type-rename"
)

// Catalog returns the commands available in the current workbench state.
// Availability and localized labels are owned by the command-palette feature;
// the caller only supplies cross-feature capability facts.
func Catalog(assistantEnabled bool) []Command {
	commands := []Command{
		{ID: DocumentNew, Name: locales.DocumentNew(), HintID: "file.new"},
		{ID: DocumentSave, Name: locales.MenuSave(), HintID: "file.save"},
		{ID: DocumentSaveAs, Name: locales.CommonSaveAs(), HintID: "file.save-as"},
		{ID: WorkspaceSearch, Name: locales.MenuWorkspaceSearch(), HintID: "workspace.search"},
		{ID: WorkspaceQuickOpen, Name: locales.WorkspaceQuickOpenPath()},
		{ID: DocumentOpenFile, Name: locales.CommonOpenFile()},
		{ID: WorkspaceOpenFolder, Name: locales.CommonOpenFolder(), HintID: "file.open-folder"},
		{ID: WorkspaceNewFile, Name: locales.PaletteNewFile()},
		{ID: WorkspaceNewFolder, Name: locales.PaletteNewFolder()},
		{ID: PanelFiles, Name: locales.WorkspaceFilePanel(), HintID: "panel.files.toggle"},
		{ID: PanelOutline, Name: locales.WorkspaceOutlinePanel()},
		{ID: WorkspaceSearchAll, Name: locales.MenuSearchWorkspace(), HintID: "find.workspace"},
		{ID: AppSettings, Name: locales.MenuSettings(), HintID: "app.settings"},
	}
	if assistantEnabled {
		commands = append(commands, Command{ID: PanelAssistant, Name: locales.AiAssistantPanel()})
	}
	return commands
}
