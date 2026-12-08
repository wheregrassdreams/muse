// Package filemetadata adapts filesystem timestamps for application use cases.
package platform

import (
	"os"

	documentapp "github.com/wheregrassdreams/tarn/document"
)

type FileMetadataReader struct{}

func NewFileMetadataReader() *FileMetadataReader { return &FileMetadataReader{} }

func (*FileMetadataReader) ReadMetadata(path string) (documentapp.FileMetadata, error) {
	info, err := os.Stat(path)
	if err != nil {
		return documentapp.FileMetadata{}, err
	}
	return documentapp.FileMetadata{
		CreatedAt:  creationTime(info),
		ModifiedAt: info.ModTime(),
		Size:       info.Size(),
	}, nil
}

var _ documentapp.MetadataReader = (*FileMetadataReader)(nil)
