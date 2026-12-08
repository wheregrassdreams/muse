package platform

import (
	"context"
	"errors"
	"os"
)

type ExportWriter struct{}

func NewExportWriter() *ExportWriter { return &ExportWriter{} }

func (ExportWriter) WriteExport(ctx context.Context, path string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if path == "" {
		return errors.New("exportstore: path is required")
	}
	return os.WriteFile(path, data, 0o644)
}
