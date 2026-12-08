// Package imagefiles implements the markdown image module's local file port.
package platform

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
)

// LocalImageFiles uses the host filesystem for local image sources.
type LocalImageFiles struct{}

func NewLocalImageFiles() *LocalImageFiles { return &LocalImageFiles{} }

func (*LocalImageFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }

func (*LocalImageFiles) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (*LocalImageFiles) EvalSymlinks(path string) (string, error) { return filepath.EvalSymlinks(path) }

var _ images.LocalFiles = (*LocalImageFiles)(nil)
