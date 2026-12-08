# Exporter
> Status: WIP — extracted from document by the tarn reorg; see docs/reorg-plan.md (P3c).

Turns one document record into artifact bytes: Markdown, HTML, or PDF through a port.

## Use
```go
data, err := exporter.PrepareExport(ctx, exporter.Request{Document: rec, Format: exporter.ExportHTML, Title: "Note", BaseURL: exporter.FileBaseURL(rec.Path), Language: "en"}, pdfRenderer)
err = writer.WriteExport(ctx, "Note.html", data)
```

## Owns
- `Format`/`Request`/`PrepareExport`, the HTML shell, `FileBaseURL`, `ExportBaseName`.
- `PDFRenderer` and `Writer` ports; the app and platform provide the implementations.
## Depends on
- `document` for `Record` and title fallback; the Markdown render engine for HTML bodies.
