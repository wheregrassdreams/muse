// Package exporter turns one durable document into export artifact bytes. It
// owns the export formats, the HTML shell, artifact naming, and the PDF/writer
// ports; the composition root supplies the platform adapters.
package exporter

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/wheregrassdreams/tarn/editor/core/markdown/render"
	"github.com/wheregrassdreams/tarn/document"
)

// Format is one artifact shape the exporter can produce.
type Format uint8

const (
	ExportMarkdown Format = iota
	ExportHTML
	ExportPDF
)

// Request is a detached document snapshot plus the presentation choices for
// one export. An empty Title falls back to the document's own title.
type Request struct {
	Source   string
	Path     string
	Format   Format
	Title    string
	BaseURL  string
	Language string
}

// PDFRenderer converts a prepared HTML document into PDF bytes. Rendering is a
// platform capability; the use case receives it through this port.
type PDFRenderer interface {
	RenderPDF(context.Context, string, string) ([]byte, error)
}

// Writer persists an artifact at the path selected by the presentation.
type Writer interface {
	WriteExport(context.Context, string, []byte) error
}

// Extension is the file suffix for a known format. ok is false for a zero or
// out-of-range Format, so callers cannot persist an untitled extension.
func (f Format) Extension() (string, bool) {
	switch f {
	case ExportMarkdown:
		return "md", true
	case ExportHTML:
		return "html", true
	case ExportPDF:
		return "pdf", true
	default:
		return "", false
	}
}

// Service binds the platform PDF renderer once; the use cases stay methods so
// callers do not pass a renderer through every export.
type Service struct {
	PDF PDFRenderer
}

// PrepareExport runs the use case with the service's renderer.
func (s Service) PrepareExport(ctx context.Context, req Request) ([]byte, error) {
	return PrepareExport(ctx, req, s.PDF)
}

// PrepareExport produces the bytes for one export format. Markdown is the
// source verbatim, HTML renders through the Markdown engine, and PDF extends
// the HTML path through the renderer port.
func PrepareExport(ctx context.Context, req Request, pdf PDFRenderer) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch req.Format {
	case ExportMarkdown:
		return []byte(req.Source), nil
	case ExportHTML, ExportPDF:
		doc := htmlDocument(req)
		if req.Format == ExportHTML {
			return []byte(doc), nil
		}
		if pdf == nil {
			return nil, fmt.Errorf("exporter: PDF renderer is unavailable")
		}
		return pdf.RenderPDF(ctx, doc, req.BaseURL)
	default:
		return nil, fmt.Errorf("exporter: unsupported export format %d", req.Format)
	}
}

func htmlDocument(req Request) string {
	base := ""
	if req.BaseURL != "" {
		base = `<base href="` + html.EscapeString(req.BaseURL) + `">`
	}
	language := html.EscapeString(req.Language)
	if language == "" {
		language = "en"
	}
	title := req.Title
	if title == "" {
		title = document.DocumentTitle(req.Source, req.Path)
	}
	return `<!doctype html>
<html lang="` + language + `">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + html.EscapeString(title) + `</title>
` + base + `
<style>
:root { color-scheme: light; font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; color: #242424; background: #fff; }
body { max-width: 860px; margin: 48px auto; padding: 0 32px; line-height: 1.65; overflow-wrap: anywhere; }
img, video { max-width: 100%; height: auto; }
pre { overflow: auto; padding: 1em; background: #f3f4f6; border-radius: 6px; }
code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
blockquote { margin-left: 0; padding-left: 1em; border-left: 3px solid #bbb; color: #555; }
table { border-collapse: collapse; width: 100%; }
th, td { border: 1px solid #ccc; padding: .45em .7em; text-align: left; vertical-align: top; }
th { background: #f3f4f6; }
hr { border: 0; border-top: 1px solid #ccc; }
@media print { body { max-width: none; margin: 0; padding: 0; } pre, blockquote, table { break-inside: avoid; } }
</style>
</head>
<body>
` + render.ExportHTML(req.Source) + `
</body>
</html>`
}

// FileBaseURL returns an escaped file URL for relative note assets.
func FileBaseURL(sourcePath string) string {
	if sourcePath == "" {
		return ""
	}
	dir, err := filepath.Abs(filepath.Dir(sourcePath))
	if err != nil {
		return ""
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(dir) + "/"}).String()
}

// ExportBaseName derives the artifact name from the document path, falling
// back to the title and finally to "Untitled".
func ExportBaseName(name, sourcePath string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if sourcePath != "" {
		base = strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))
	}
	if base == "" {
		return "Untitled"
	}
	return base
}
