package copy

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
)

// fakeClipboard records what the copy path put there.
type fakeClipboard struct {
	writes [][]Flavour
	err    error
}

func (f *fakeClipboard) Write(flavours []Flavour) error {
	if f.err != nil {
		return f.err
	}
	f.writes = append(f.writes, append([]Flavour(nil), flavours...))
	return nil
}

func pngImage(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func kinds(flavours []Flavour) []Kind {
	out := make([]Kind, len(flavours))
	for i, f := range flavours {
		out[i] = f.Kind
	}
	return out
}

func equalKinds(got, want []Kind) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestImageOffersPictureBeforeMarkdown(t *testing.T) {
	src := pngImage(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "shot.png")
	im := ImageBlock{Path: path, Rel: "Attachments/shot.png", Alt: "shot", Bytes: src}

	got := im.Flavours(DefaultContext())
	want := []Kind{Image, FileURL, Markdown, Plain}
	if !equalKinds(kinds(got), want) {
		t.Fatalf("kinds = %v, want %v", kinds(got), want)
	}
	if !bytes.Equal(got[0].Bytes, src) {
		t.Fatal("a PNG source should pass through untouched")
	}
	if got[0].MIME != MIMEImage {
		t.Fatalf("image MIME = %q", got[0].MIME)
	}
	if got[1].Path != path {
		t.Fatalf("FileURL path = %q, want %q", got[1].Path, path)
	}
	if got[2].Text != "![shot](Attachments/shot.png)" {
		t.Fatalf("Markdown = %q", got[2].Text)
	}
	if got[3].Text != "shot" {
		t.Fatalf("plain = %q, want the alt text", got[3].Text)
	}
}

func TestImageWithoutFileKeepsPictureAndMarkdown(t *testing.T) {
	im := ImageBlock{Rel: "diagram.png", Bytes: pngImage(t)}
	got := im.Flavours(DefaultContext())
	want := []Kind{Image, Markdown, Plain}
	if !equalKinds(kinds(got), want) {
		t.Fatalf("kinds = %v, want %v", kinds(got), want)
	}
	if got[2].Text != "diagram.png" {
		t.Fatalf("plain = %q, want the path", got[2].Text)
	}
}

func TestImageReencodesNonPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, img, nil); err != nil {
		t.Fatal(err)
	}
	got := ImageBlock{Path: filepath.Join(t.TempDir(), "photo.jpg"), Bytes: raw.Bytes()}.Flavours(DefaultContext())
	if !bytes.HasPrefix(got[0].Bytes, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("JPEG source did not become PNG: % x", got[0].Bytes[:min(8, len(got[0].Bytes))])
	}
	if _, err := png.Decode(bytes.NewReader(got[0].Bytes)); err != nil {
		t.Fatalf("re-encoded bytes are not a PNG: %v", err)
	}
}

func TestImageCopyNarrowedToMarkdownLeavesOneFlavour(t *testing.T) {
	im := ImageBlock{Path: filepath.Join(t.TempDir(), "shot.png"), Rel: "shot.png", Alt: "shot", Bytes: pngImage(t)}
	all := im.Flavours(DefaultContext())
	only := Narrow(all, Markdown)
	if len(only) != 1 || only[0].Kind != Markdown {
		t.Fatalf("narrowed = %v, want exactly Markdown", kinds(only))
	}
}

func TestImageMarkdownEscapesWikiTargets(t *testing.T) {
	im := ImageBlock{Rel: "a|b].png", Alt: "x", Wiki: true}
	got := im.Flavours(DefaultContext())
	md := Narrow(got, Markdown)
	if len(md) != 1 {
		t.Fatalf("kinds = %v, want Markdown", kinds(got))
	}
	if want := "![[a\\|b\\].png]]"; md[0].Text != want {
		t.Fatalf("wiki Markdown = %q, want %q", md[0].Text, want)
	}
}

func TestTableFlavoursAndStyleSwitch(t *testing.T) {
	tbl := TableBlock{Rows: [][]string{{"name", "value"}, {"alpha", "1"}}, Header: true}
	if got, want := kinds(tbl.Flavours(DefaultContext())), []Kind{RichText, TSV, Markdown, Plain}; !equalKinds(got, want) {
		t.Fatalf("styled kinds = %v, want %v", got, want)
	}
	if got, want := kinds(tbl.Flavours(CopyContext{})), []Kind{TSV, Markdown, Plain}; !equalKinds(got, want) {
		t.Fatalf("unstyled kinds = %v, want %v", got, want)
	}
}

func TestTableTSVIsTabAndNewlineCorrect(t *testing.T) {
	tbl := TableBlock{Rows: [][]string{
		{"name", "value"},
		{"pipe | here", "tab\there"},
		{"line\nbreak", "plain"},
	}}
	tsv := tbl.tsv()
	want := "name\tvalue\npipe | here\ttab here\nline break\tplain"
	if tsv != want {
		t.Fatalf("TSV = %q, want %q", tsv, want)
	}
	rows := parseTSV(t, tsv)
	if len(rows) != 3 || len(rows[1]) != 2 || rows[1][0] != "pipe | here" || rows[1][1] != "tab here" {
		t.Fatalf("TSV did not round-trip: %#v", rows)
	}
	for _, f := range tbl.Flavours(DefaultContext()) {
		if f.Kind == TSV || f.Kind == Plain {
			if strings.Count(f.Text, "\t") != 3 || strings.Count(f.Text, "\n") != 2 {
				t.Fatalf("%s flavour broke the shape: %q", f.Kind, f.Text)
			}
		}
	}
}

func TestTableMarkdownEscapesPipes(t *testing.T) {
	tbl := TableBlock{Rows: [][]string{{"a|b", "c"}, {"d", "e|f"}}, Header: true}
	md := tbl.markdown()
	if !strings.Contains(md, `a\|b`) || !strings.Contains(md, `e\|f`) {
		t.Fatalf("Markdown did not escape pipes: %q", md)
	}
	lines := strings.Split(md, "\n")
	if len(lines) != 3 || lines[1] != "| --- | --- |" {
		t.Fatalf("Markdown table shape = %#v", lines)
	}
}

func TestTableHTMLRespectsHeaderAndEscapesCells(t *testing.T) {
	tbl := TableBlock{Rows: [][]string{{"h<1>"}, {"<script>"}}, Header: true}
	got := tbl.html()
	if !strings.Contains(got, "<thead><tr><th>h&lt;1&gt;</th></tr></thead>") {
		t.Fatalf("header HTML = %q", got)
	}
	if strings.Contains(got, "<script>") || !strings.Contains(got, "&lt;script&gt;") {
		t.Fatalf("cell HTML was not escaped: %q", got)
	}
}

func TestTextStyledHTMLAndPlain(t *testing.T) {
	txt := TextBlock{Source: "**bold**", HTML: `<p><strong>bold</strong></p>`}
	if got, want := kinds(txt.Flavours(DefaultContext())), []Kind{RichText, Plain, Markdown}; !equalKinds(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if got, want := kinds(txt.Flavours(CopyContext{})), []Kind{Plain, Markdown}; !equalKinds(got, want) {
		t.Fatalf("unstyled kinds = %v, want %v", got, want)
	}
	if got := txt.Flavours(DefaultContext())[0].Text; got != `<p><strong>bold</strong></p>` {
		t.Fatalf("RichText = %q", got)
	}
}

func TestCodePlainIsCodeAlone(t *testing.T) {
	code := CodeBlock{Lang: "go", Code: "fmt.Println(`x`)"}
	flavours := code.Flavours(DefaultContext())
	if got, want := kinds(flavours), []Kind{Plain, RichText, Markdown}; !equalKinds(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if flavours[0].Text != code.Code {
		t.Fatalf("plain = %q, want the code alone", flavours[0].Text)
	}
	if !strings.Contains(flavours[1].Text, `<pre><code class="language-go">`) {
		t.Fatalf("RichText = %q", flavours[1].Text)
	}
	if got := kinds(code.Flavours(CopyContext{})); !equalKinds(got, []Kind{Plain, Markdown}) {
		t.Fatalf("unstyled kinds = %v", got)
	}
}

func TestCodeMarkdownFenceOutgrowsCode(t *testing.T) {
	code := CodeBlock{Lang: "md", Code: "```\ninner\n```"}
	md := code.markdown()
	if !strings.HasPrefix(md, "````md\n") || !strings.HasSuffix(md, "\n````") {
		t.Fatalf("fence did not outgrow the code: %q", md)
	}
}

func TestLinkFlavours(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.pdf")
	link := LinkBlock{Title: "Note", Target: "note.pdf", FileURL: true, Path: path}
	flavours := link.Flavours(DefaultContext())
	if got, want := kinds(flavours), []Kind{Plain, Markdown, FileURL}; !equalKinds(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if flavours[0].Text != "Note" || flavours[1].Text != "[Note](note.pdf)" || flavours[2].Path != path {
		t.Fatalf("flavours = %#v", flavours)
	}
	if got := kinds(LinkBlock{Title: "site", Target: "https://x.test"}.Flavours(DefaultContext())); !equalKinds(got, []Kind{Plain, Markdown}) {
		t.Fatalf("remote link kinds = %v", got)
	}
}

func TestCopyWritesFlavoursThroughClipboard(t *testing.T) {
	clip := &fakeClipboard{}
	im := ImageBlock{Rel: "shot.png", Alt: "shot", Bytes: pngImage(t)}
	if err := Copy(clip, im, DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if len(clip.writes) != 1 {
		t.Fatalf("writes = %d, want one", len(clip.writes))
	}
	if got, want := kinds(clip.writes[0]), []Kind{Image, Markdown, Plain}; !equalKinds(got, want) {
		t.Fatalf("clipboard kinds = %v, want %v", got, want)
	}
}

func TestCopyEmptySelectionWritesNothing(t *testing.T) {
	clip := &fakeClipboard{}
	if err := Copy(clip, TextBlock{}, DefaultContext()); err != ErrNothing {
		t.Fatalf("empty text error = %v, want ErrNothing", err)
	}
	if len(clip.writes) != 0 {
		t.Fatalf("empty text wrote %d times", len(clip.writes))
	}
}

// parseTSV is the tiny parser the round-trip test uses: one record per line,
// one field per tab, no quoting.
func parseTSV(t *testing.T, s string) [][]string {
	t.Helper()
	var rows [][]string
	for _, line := range strings.Split(s, "\n") {
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

func TestImageRelativePathResolvesToFileURL(t *testing.T) {
	ctx := DefaultContext()
	ctx.AbsolutePath = func(rel string) string { return filepath.Join("/vault", rel) }
	got := ImageBlock{Rel: "img/a.png"}.Flavours(ctx)
	if got, want := kinds(got), []Kind{FileURL, Markdown, Plain}; !equalKinds(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if want := filepath.Join("/vault", "img/a.png"); got[0].Path != want {
		t.Fatalf("FileURL = %q, want %q", got[0].Path, want)
	}
}

func TestLinkRelativeTargetResolvesToFileURL(t *testing.T) {
	ctx := DefaultContext()
	ctx.AbsolutePath = func(rel string) string { return filepath.Join("/vault", rel) }
	got := LinkBlock{Title: "Note", Target: "notes/a.md", FileURL: true}.Flavours(ctx)
	if got, want := kinds(got), []Kind{Plain, Markdown, FileURL}; !equalKinds(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if want := filepath.Join("/vault", "notes/a.md"); got[2].Path != want {
		t.Fatalf("FileURL = %q, want %q", got[2].Path, want)
	}
}
