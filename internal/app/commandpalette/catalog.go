package commandpalette

import "github.com/wheregrassdreams/tarn/internal/i18n"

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
		{ID: DocumentNew, Name: i18n.DocumentNew(), Hint: "⌘N"},
		{ID: DocumentSave, Name: i18n.MenuSave(), Hint: "⌘S"},
		{ID: DocumentSaveAs, Name: i18n.CommonSaveAs(), Hint: "⇧⌘S"},
		{ID: WorkspaceSearch, Name: i18n.MenuWorkspaceSearch(), Hint: "⌘O"},
		{ID: WorkspaceQuickOpen, Name: i18n.WorkspaceQuickOpenPath()},
		{ID: DocumentOpenFile, Name: i18n.CommonOpenFile()},
		{ID: WorkspaceOpenFolder, Name: i18n.CommonOpenFolder(), Hint: "⇧⌘O"},
		{ID: WorkspaceNewFile, Name: i18n.PaletteNewFile()},
		{ID: WorkspaceNewFolder, Name: i18n.PaletteNewFolder()},
		{ID: PanelFiles, Name: i18n.WorkspaceFilePanel()},
		{ID: PanelOutline, Name: i18n.WorkspaceOutlinePanel()},
		{ID: WorkspaceSearchAll, Name: i18n.MenuSearchWorkspace(), Hint: "⇧⌘F"},
		{ID: AppSettings, Name: i18n.MenuSettings()},
	}
	if assistantEnabled {
		commands = append(commands, Command{ID: PanelAssistant, Name: i18n.AiAssistantPanel()})
	}
	return commands
}
