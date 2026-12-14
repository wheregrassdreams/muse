package shell

import (
	"slices"
	"time"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	"github.com/wheregrassdreams/tarn/internal/shell/features/palette"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/transfer"

	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
)

func (a *App) catalogIsDirectory(path string) bool {
	return a != nil && a.workspace.vault != nil && path != "" &&
		a.vaultFileUseCases().IsCatalogDirectory(a.workspace.vault, path)
}

func (a *App) newFileIn(directory string) {
	if a == nil {
		return
	}
	explorer.HandleAction(explorer.Action{Kind: explorer.CreateFile, Directory: directory}, explorer.ActionPorts{
		CreateNote: func(directory string) (string, error) {
			source, err := document.NewNoteSource(time.Now())
			if err != nil {
				return "", err
			}
			return a.vaultFileUseCases().CreateFile(vaultfiles.CreateFileCommand{
				Directory: directory, Name: i18n.DocumentUntitled(), Extension: ".md", Content: []byte(source),
			})
		},
		Open:       a.openNoteInTab,
		OnError:    func(err error) { a.notice(i18n.CommonCreateFailed(err.Error())) },
		Invalidate: a.invalidate,
	})
}

func (a *App) newFolderIn(directory string) {
	if a == nil {
		return
	}
	explorer.HandleAction(explorer.Action{Kind: explorer.CreateFolder, Directory: directory}, explorer.ActionPorts{
		CreateFolder: func(directory string) error {
			_, err := a.vaultFileUseCases().CreateFolder(vaultfiles.CreateFolderCommand{
				Directory: directory, Name: i18n.FilesNewFolderDefault(),
			})
			return err
		},
		OnError:    func(err error) { a.notice(i18n.CommonCreateFailed(err.Error())) },
		Invalidate: a.invalidate,
	})
}

// paletteCatalog is the static catalog plus the commands whose availability
// depends on app state. Save and Save As write a note the editor holds, so an
// image tab removes them from the list rather than showing a command that
// cannot run.
func (a *App) paletteCatalog() []palette.Command {
	commands := palette.Catalog(a.features.settings != nil && a.features.settings.Runtime().AIEnabled)
	if a.imageDocumentOpen() {
		commands = slices.DeleteFunc(commands, func(command palette.Command) bool {
			return command.ID == palette.DocumentSave || command.ID == palette.DocumentSaveAs
		})
	}
	if a.renameState.undo != nil {
		commands = append(commands, palette.Command{ID: palette.UndoTypeRename, Name: i18n.TypeRenameUndo()})
	}
	return commands
}

// routeExplorerAction is deliberately small: the feature owns presentation
// state and typed intent construction; application/vault owns path safety and
// file mutations.
func (a *App) routeExplorerAction(action explorer.Action) {
	if a == nil {
		return
	}
	switch action.Kind {
	case explorer.OpenEntry:
		a.sidebar.selectedPath = action.ID
		a.openNoteInTab(action.ID)
		return
	case explorer.OpenRecent:
		if action.Recent.Path == "" {
			return
		}
		if action.Recent.IsDir {
			a.setWorkspace(action.Recent.Path)
		} else {
			a.sidebar.selectedPath = action.Recent.Path
			a.openNoteInTab(action.Recent.Path)
		}
		return
	case explorer.StartDrag:
		a.sidebar.dragItem = action.Payload
		return
	case explorer.EndDrag:
		a.sidebar.dragItem = transfer.VaultItem{}
		return
	case explorer.DropEntries:
		paths := action.ItemIDs
		if len(paths) == 0 && action.Payload.Path != "" {
			paths = []string{action.Payload.Path}
		}
		a.moveTreeEntries(paths, a.vaultFileUseCases().DestinationForPath(action.ID))
		return
	case explorer.DropNative:
		a.dropExplorerTransfer(action.Drop, a.vaultFileUseCases().DestinationForPath(action.ID))
		return
	case explorer.ImportFiles:
		a.importExplorerFiles(action.Paths, a.vaultFileUseCases().DestinationForPath(action.ID))
		return
	case explorer.InvokeCommand, explorer.InvokeContextCommand:
		switch action.CommandID {
		case explorer.CommandOpenFile:
			a.openFileDialog()
			return
		case explorer.CommandOpenFolder:
			a.openFolderDialog()
			return
		case explorer.CommandChangeIcon:
			a.openNavIconPicker(action.ID)
			return
		}
	}
	explorer.HandleAction(action, explorer.ActionPorts{
		CreateNote: func(directory string) (string, error) {
			return a.vaultFileUseCases().CreateUntitledNote(directory, i18n.DocumentUntitled())
		},
		CreateFolder: func(directory string) error {
			_, err := a.vaultFileUseCases().CreateDefaultFolder(directory, i18n.FilesNewFolderDefault())
			return err
		},
		Open: a.requestOpen,
		OnError: func(err error) {
			a.notice(i18n.CommonCreateFailed(err.Error()))
			a.invalidate()
		},
		Invalidate: func() {
			if a.storage.directoryCatalog != nil {
				// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
				a.storage.directoryCatalog.Invalidate()
			}
			if a.features.fileTree != nil {
				a.features.fileTree.InvalidateRows()
			}
			a.invalidate()
		},
	})
}
