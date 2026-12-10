package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// writeTypeNote writes a root note whose frontmatter names typ.
func writeTypeNote(t *testing.T, root, name, typ string) {
	t.Helper()
	body := "---\ntype: " + typ + "\n---\n# " + name + "\n"
	if err := os.WriteFile(filepath.Join(root, name+".md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSidebarTypeLabelsShowChineseIntact: the types section lists the
// frontmatter value as written; a Chinese type must not arrive as the head of
// its first rune followed by replacement characters.
func TestSidebarTypeLabelsShowChineseIntact(t *testing.T) {
	root := t.TempDir()
	writeTypeNote(t, root, "record", "记录")
	writeTypeNote(t, root, "stats", "统计")

	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()

	for _, want := range []string{"记录", "统计"} {
		if !tt.HasText(want) {
			t.Fatalf("sidebar type %q missing; texts = %q", want, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if !utf8.ValidString(text) || strings.ContainsRune(text, '\uFFFD') {
			t.Fatalf("sidebar text %q is not intact UTF-8", text)
		}
	}
}

// TestLongChineseTypeLabelTruncatesWithoutReplacementCharacters: a type wider
// than the row is clipped by the toolkit's rune-safe ellipsis, never by a
// byte slice that could split a rune.
func TestLongChineseTypeLabelTruncatesWithoutReplacementCharacters(t *testing.T) {
	const typ = "项目计划记录与统计报告汇编归档资料长期保存"
	root := t.TempDir()
	writeTypeNote(t, root, "plan", typ)

	a := newFileTreeTestApp(t, root)
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 900, 800)
	tt.Frame()

	if !tt.HasText(typ) {
		t.Fatalf("long type label missing; texts = %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if !utf8.ValidString(text) || strings.ContainsRune(text, '\uFFFD') {
			t.Fatalf("sidebar text %q is not intact UTF-8", text)
		}
	}
	rect, ok := tt.Find(typ)
	if !ok {
		t.Fatalf("long type row missing; texts = %q", tt.Texts())
	}
	// A 22-rune label cannot lay out its full width inside the panel, so the
	// row must have clipped it rather than grown past the sidebar.
	if natural := float32(utf8.RuneCountInString(typ)) * 13; rect.W >= natural {
		t.Fatalf("label box is %.1f wide, want it clipped below its natural %.1f", rect.W, natural)
	}
	if rect.X+rect.W > a.panelState.panelWidth {
		t.Fatalf("label ends at %.1f, past the sidebar's width %.0f", rect.X+rect.W, a.panelState.panelWidth)
	}
}
