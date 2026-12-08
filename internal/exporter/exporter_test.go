package exporter

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/document"
)

type fakePDFRenderer struct {
	html, baseURL string
}

func (p *fakePDFRenderer) RenderPDF(_ context.Context, html, baseURL string) ([]byte, error) {
	p.html, p.baseURL = html, baseURL
	return []byte("pdf bytes"), nil
}

func readGolden(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPrepareExportMarkdownIsSourceVerbatim(t *testing.T) {
	req := Request{Document: document.Record{Source: "# Note\n"}, Format: ExportMarkdown, Title: "Note"}
	data, err := PrepareExport(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := readGolden(t, "markdown.golden"); string(data) != string(want) {
		t.Fatalf("Markdown export = %q, want %q", data, want)
	}
}

func TestPrepareExportHTMLMatchesGoldenShellAndContent(t *testing.T) {
	req := Request{
		Document: document.Record{Source: "# Hello"},
		Format:   ExportHTML,
		Title:    "A <note>",
		BaseURL:  "file:///tmp/",
		Language: "zh-CN",
	}
	data, err := PrepareExport(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := readGolden(t, "html.golden"); string(data) != string(want) {
		t.Fatalf("HTML export differs from the pre-extraction golden:\n got %q\nwant %q", data, want)
	}
	for _, want := range []string{`lang="zh-CN"`, `<title>A &lt;note&gt;</title>`, `<base href="file:///tmp/">`, "<h1>Hello</h1>"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("HTML export missing %q", want)
		}
	}
}

func TestPrepareExportPDFUsesPortWithTheSameHTML(t *testing.T) {
	req := Request{
		Document: document.Record{Source: "# Hello", Path: "/notes/note.md"},
		Format:   ExportPDF,
		Title:    "Note",
		BaseURL:  "file:///notes/",
		Language: "en",
	}
	renderer := &fakePDFRenderer{}
	data, err := PrepareExport(context.Background(), req, renderer)
	if err != nil || string(data) != "pdf bytes" {
		t.Fatalf("PDF export = %q, %v", data, err)
	}
	if renderer.baseURL != "file:///notes/" {
		t.Fatalf("renderer base URL = %q", renderer.baseURL)
	}
	htmlReq := req
	htmlReq.Format = ExportHTML
	wantHTML, err := PrepareExport(context.Background(), htmlReq, nil)
	if err != nil {
		t.Fatal(err)
	}
	if renderer.html != string(wantHTML) {
		t.Fatalf("PDF renderer HTML differs from HTML export:\n got %q\nwant %q", renderer.html, wantHTML)
	}
	for _, want := range []string{"<title>Note</title>", "<h1>Hello</h1>"} {
		if !strings.Contains(renderer.html, want) {
			t.Errorf("renderer HTML missing %q", want)
		}
	}
}

func TestPrepareExportRequiresPDFPort(t *testing.T) {
	_, err := PrepareExport(context.Background(), Request{Format: ExportPDF}, nil)
	if err == nil || err.Error() != "exporter: PDF renderer is unavailable" {
		t.Fatalf("missing PDF renderer error = %v", err)
	}
}

func TestPrepareExportUnsupportedFormat(t *testing.T) {
	if _, err := PrepareExport(context.Background(), Request{Format: Format(9)}, nil); err == nil {
		t.Fatal("expected unsupported format error")
	}
}

func TestPrepareExportTitleFallsBackToDocumentTitle(t *testing.T) {
	cases := []struct {
		name, source, path, want string
	}{
		{"body heading", "# Hello", "/notes/actual.md", "<title>Hello</title>"},
		{"file name", "body only\n", "/vault/Fallback.md", "<title>Fallback</title>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := PrepareExport(context.Background(), Request{
				Document: document.Record{Source: tc.source, Path: tc.path},
				Format:   ExportHTML,
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), tc.want) {
				t.Errorf("HTML export missing %q", tc.want)
			}
		})
	}
}

func TestExportBaseName(t *testing.T) {
	if got := ExportBaseName("Draft.md", "/notes/Actual.md"); got != "Actual" {
		t.Fatalf("ExportBaseName = %q", got)
	}
	if got := ExportBaseName("", ""); got != "Untitled" {
		t.Fatalf("empty ExportBaseName = %q", got)
	}
}

func TestFormatExtension(t *testing.T) {
	cases := map[Format]string{ExportMarkdown: "md", ExportHTML: "html", ExportPDF: "pdf"}
	for format, want := range cases {
		if got := format.Extension(); got != want {
			t.Errorf("Format(%d).Extension() = %q, want %q", format, got, want)
		}
	}
}

func TestFileBaseURL(t *testing.T) {
	if got := FileBaseURL(""); got != "" {
		t.Fatalf("FileBaseURL(empty) = %q", got)
	}
	if got := FileBaseURL("/notes/note.md"); !strings.HasPrefix(got, "file://") || !strings.HasSuffix(got, "/notes/") {
		t.Fatalf("FileBaseURL = %q, want the note's directory as a file URL", got)
	}
}
