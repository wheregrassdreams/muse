package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"

	blockcopy "github.com/wheregrassdreams/tarn/internal/copy"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

func hasFormat(data transfer.Data, format transfer.Format) bool {
	for _, f := range data.Formats() {
		if f == format {
			return true
		}
	}
	return false
}

// TestCopySelectedImageBlockCarriesPictureAndFile is the regression test for
// the reported bug: copying a picture block used to put only its Markdown
// string on the clipboard.
func TestCopySelectedImageBlockCarriesPictureAndFile(t *testing.T) {
	dir := flatPicture(t, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	h, hit := pictureHarness(t, "![flat](flat.png)", dir)
	path := filepath.Join(dir, "flat.png")
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	h.e.selectBlock(hit.leaf)
	if !h.e.Copy() {
		t.Fatal("copy of a selected image block failed")
	}
	for _, format := range []transfer.Format{transfer.PNG, transfer.FileList, transfer.Markdown, transfer.Text} {
		if !hasFormat(h.clip, format) {
			t.Fatalf("clipboard formats = %v, missing %s", h.clip.Formats(), format)
		}
	}
	if got := h.clip.Formats(); len(got) == 1 && got[0] == transfer.Markdown {
		t.Fatal("copying an image block still produces Markdown alone")
	}
	png, err := h.clip.Read(transfer.PNG)
	if err != nil || !bytes.Equal(png, want) {
		t.Fatalf("clipboard image = %d bytes, err %v; want the stored %d bytes", len(png), err, len(want))
	}
	if md, _ := h.clip.Read(transfer.Markdown); string(md) != "![flat](flat.png)" {
		t.Fatalf("Markdown flavour = %q", md)
	}
	if plain, _ := h.clip.Read(transfer.Text); string(plain) != "flat" {
		t.Fatalf("plain flavour = %q, want the alt text", plain)
	}
}

func TestCopyImageAsMarkdownNarrowsToOneFlavour(t *testing.T) {
	dir := flatPicture(t, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	h, hit := pictureHarness(t, "![flat](flat.png)", dir)
	h.e.selectBlock(hit.leaf)
	if !h.e.CopyAs(blockcopy.Markdown) {
		t.Fatal("CopyAs(Markdown) failed")
	}
	if got, want := h.clip.Formats(), []transfer.Format{transfer.Markdown}; len(got) != 1 || got[0] != want[0] {
		t.Fatalf("narrowed formats = %v, want only Markdown", got)
	}
	if md, _ := h.clip.Read(transfer.Markdown); string(md) != "![flat](flat.png)" {
		t.Fatalf("narrowed Markdown = %q", md)
	}
}

func TestCopyTableCellRegionOffersTSV(t *testing.T) {
	h := newHarness(t, "| name | value |\n| --- | --- |\n| alpha | one |\n| beta | two |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	if !h.e.selectTableCellRegion(table, 1, 0, 2, 1) {
		t.Fatal("could not select the data region")
	}
	if !h.e.Copy() {
		t.Fatal("copy of a table region failed")
	}
	if !hasFormat(h.clip, blockcopy.MIMETSV) {
		t.Fatalf("formats = %v, want a TSV flavour", h.clip.Formats())
	}
	tsv, err := h.clip.Read(blockcopy.MIMETSV)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(tsv), "alpha\tone\nbeta\ttwo"; got != want {
		t.Fatalf("TSV = %q, want %q", got, want)
	}
	lines := strings.Split(string(tsv), "\n")
	if len(lines) != 2 || len(strings.Split(lines[0], "\t")) != 2 {
		t.Fatalf("TSV shape = %#v", lines)
	}
	if !hasFormat(h.clip, transfer.Markdown) || !hasFormat(h.clip, transfer.HTML) {
		t.Fatalf("formats = %v, want Markdown and HTML too", h.clip.Formats())
	}
}

func TestCopyTextSelectionOffersHTMLMarkdownPlain(t *testing.T) {
	h := newHarness(t, "before **bold** after")
	h.e.setSessionSelection(0, len("before **bold**"))
	h.e.wantReveal = true
	h.frame()
	if !h.e.Copy() {
		t.Fatal("copy of a text selection failed")
	}
	for _, format := range []transfer.Format{transfer.HTML, transfer.Markdown, transfer.Text} {
		if !hasFormat(h.clip, format) {
			t.Fatalf("formats = %v, missing %s", h.clip.Formats(), format)
		}
	}
	if md, _ := h.clip.Read(transfer.Markdown); string(md) != "before **bold**" {
		t.Fatalf("Markdown = %q", md)
	}
	if !strings.Contains(string(mustRead(t, h.clip, transfer.HTML)), "<strong>bold</strong>") {
		t.Fatal("HTML flavour lost the strong run")
	}
}

func mustRead(t *testing.T, data transfer.Data, format transfer.Format) []byte {
	t.Helper()
	b, err := data.Read(format)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCopyCodeBlockPlainIsCodeAlone(t *testing.T) {
	h := newHarness(t, "before\n\n```go\nfmt.Println(\"hi\")\n```\n\nafter")
	h.e.layoutIfNeeded()
	var code *leaf
	for _, l := range h.e.leaves {
		if l.kind == kCode {
			code = l
			break
		}
	}
	if code == nil {
		t.Fatal("no code leaf")
	}
	h.e.selectBlock(code)
	if !h.e.Copy() {
		t.Fatal("copy of a code block failed")
	}
	if plain, _ := h.clip.Read(transfer.Text); string(plain) != "fmt.Println(\"hi\")" {
		t.Fatalf("plain = %q, want the code alone", plain)
	}
	if md, _ := h.clip.Read(transfer.Markdown); string(md) != "```go\nfmt.Println(\"hi\")\n```" {
		t.Fatalf("Markdown = %q", md)
	}
	if html, _ := h.clip.Read(transfer.HTML); !strings.Contains(string(html), `<pre><code class="language-go">`) {
		t.Fatalf("HTML = %q", html)
	}
}

func TestCopyReportsLocalizedLabel(t *testing.T) {
	h := newHarness(t, "copy me")
	var label string
	opts := h.e.Options()
	opts.OnCopied = func(got string) { label = got }
	h.e.SetOptions(opts)
	h.e.setSessionSelection(0, len("copy me"))
	h.e.wantReveal = true
	h.frame()
	if !h.e.Copy() {
		t.Fatal("copy failed")
	}
	if want := i18n.CommonCopiedText(); label != want {
		t.Fatalf("label = %q, want %q", label, want)
	}
}

func TestImageContextMenuCopyAsMarkdownNarrows(t *testing.T) {
	root := t.TempDir()
	imagePath := filepath.Join(root, "Attachments", "diagram.png")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, pngBytesForTest(t), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "![[Attachments/diagram.png]]")
	opts := h.e.Options()
	opts.AssetRoot = root
	opts.BaseDir = root
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("inline image has no hit box")
	}
	box := h.e.imageHits[0].box
	h.tt.RightClickAt(box.X+box.W/2, box.Y+box.H/2)
	h.frame()
	menu := h.tt.Menu()
	found := false
	for _, item := range menu {
		found = found || item == i18n.CommonCopyAsMarkdown()
	}
	if !found {
		t.Fatalf("image context menu = %#v, missing Copy as Markdown", menu)
	}
	if err := h.tt.ChooseMenuItem(i18n.CommonCopyAsMarkdown()); err != nil {
		t.Fatal(err)
	}
	if got := h.clip.Formats(); len(got) != 1 || got[0] != transfer.Markdown {
		t.Fatalf("narrowed formats = %v, want only Markdown", got)
	}
	if md, _ := h.clip.Read(transfer.Markdown); string(md) != "![[Attachments/diagram.png]]" {
		t.Fatalf("Markdown = %q", md)
	}
}

func pngBytesForTest(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
