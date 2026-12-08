package files

import (
	"strings"
	"time"

	documentsave "github.com/wheregrassdreams/tarn/document"
)

// CreateUntitledNote applies the application's default note type, name, and
// initial source before delegating the filesystem operation to this vault.
func (u *FileUseCases) CreateUntitledNote(directory, defaultName string) (string, error) {
	source, err := documentsave.NewNoteSource(time.Now())
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(defaultName)
	if name == "" {
		name = "Untitled"
	}
	return u.CreateFile(CreateFileCommand{
		Directory: directory, Name: name, Extension: ".md", Content: []byte(source),
	})
}

// CreateDefaultFolder applies the application's default folder name and
// delegates collision handling and path validation to the vault operation.
func (u *FileUseCases) CreateDefaultFolder(directory, defaultName string) (string, error) {
	name := strings.TrimSpace(defaultName)
	if name == "" {
		name = "New Folder"
	}
	return u.CreateFolder(CreateFolderCommand{Directory: directory, Name: name})
}
