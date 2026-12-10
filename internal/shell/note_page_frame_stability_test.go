package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// summaryProbe is the field the metadata row alone shows: a tag value, which
// the sidebar never lists, so Find reports the row and not a collection row.
const summaryProbe = "图形学"

// firstFramePage is the note such a test opens: frontmatter with a type, a tag
// and a backlink, over a page of blocks, so the metadata row has a row to draw
// and every block below it has a place to keep.
const firstFramePage = "---\ntype: Article\ntags: [图形学]\n---\n\n# Heading One\n\nParagraph one.\n\n## Heading Two\n\nParagraph two.\n"

// notePageBlocks are the offsets whose window y stands for a block's place:
// each is the first character of a block, so the caret's line is that block's
// first line.
func notePageBlocks(source string) [][2]any {
	return [][2]any{
		{"Heading One", strings.Index(source, "# Heading One")},
		{"Paragraph one", strings.Index(source, "Paragraph one.")},
		{"Heading Two", strings.Index(source, "## Heading Two")},
		{"Paragraph two", strings.Index(source, "Paragraph two.")},
	}
}

// notePageFrame is what one frame showed: where each block's first line sits
// in the window and the metadata row's rect, or the zero rect when its probe
// was absent. Both axes are kept: the page's column is measured late the same
// way its top is, so a frame can move a block sideways as well as up.
type notePageFrame struct {
	blocks map[string]ui.Rect
	row    ui.Rect
	hasRow bool
}

func recordNotePage(t *testing.T, a *App, tt *ui.Tester, source, probe string) notePageFrame {
	t.Helper()
	frame := notePageFrame{blocks: map[string]ui.Rect{}}
	for _, block := range notePageBlocks(source) {
		name, offset := block[0].(string), block[1].(int)
		if offset < 0 {
			t.Fatalf("block %q is not in the fixture", name)
		}
		x, y, ok := a.noteEditor().NavigationCommands().WindowPoint(offset)
		if !ok {
			t.Fatalf("block %q has no window place; the page may not be laid out", name)
		}
		frame.blocks[name] = ui.Rect{X: x, Y: y}
	}
	frame.row, frame.hasRow = tt.Find(probe)
	return frame
}

// assertNotePageStill requires the row's rect and every block's window place
// to be the same in every frame: once a note page has drawn, neither its
// top nor its column may move.
func assertNotePageStill(t *testing.T, source string, frames []notePageFrame) {
	t.Helper()
	first := frames[0]
	for i, later := range frames[1:] {
		if d := rectDistance(first.row, later.row); d > 0.5 {
			t.Fatalf("frame %d: properties row moved %.2f DIP, from (%v,%v %vx%v) to (%v,%v %vx%v); blocks=%v",
				i+2, d, first.row.X, first.row.Y, first.row.W, first.row.H,
				later.row.X, later.row.Y, later.row.W, later.row.H, later.blocks)
		}
		for _, block := range notePageBlocks(source) {
			name := block[0].(string)
			if d := rectDistance(first.blocks[name], later.blocks[name]); d > 0.5 {
				t.Fatalf("frame %d: block %q moved %.2f DIP, from (%v,%v) to (%v,%v); blocks=%v",
					i+2, name, d, first.blocks[name].X, first.blocks[name].Y,
					later.blocks[name].X, later.blocks[name].Y, later.blocks)
			}
		}
	}
}

// TestNotePageFirstFrameShowsItsPropertiesRow opens a note whose frontmatter
// fills the page's metadata row and compares its first frames. The row is
// drawn before either frame, but its height used to count towards the page's
// top only from the second frame on: the frame that first builds the row read
// a box that had committed no rect yet, so every block below it rose by the
// row and the gap under it (24 + 12 = 36 DIP) and the row itself sat a column
// to the left, where no width had been measured.
func TestNotePageFirstFrameShowsItsPropertiesRow(t *testing.T) {
	for _, flat := range []bool{true, false} {
		name := "card"
		if flat {
			name = "flat"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := openFirstFrameNote(t, firstFramePage, flat, true)
			frames := make([]notePageFrame, 0, 3)
			for i := 0; i < 3; i++ {
				tt.Frame()
				frames = append(frames, recordNotePage(t, a, tt, firstFramePage, summaryProbe))
			}
			if !frames[0].hasRow {
				t.Fatalf("frame 1 has no properties row; the frame shows %q", tt.Texts())
			}
			for i, frame := range frames {
				t.Logf("frame %d: row=(%v,%v %vx%v) blocks=%v",
					i+1, frame.row.X, frame.row.Y, frame.row.W, frame.row.H, frame.blocks)
			}
			assertNotePageStill(t, firstFramePage, frames)
		})
	}
}

// TestNotePageFirstFrameKeepsTheDefaultTypeRow is the same reserve for a note
// with no frontmatter: its row carries the default type and the backlink the
// index found, so it must be claimed on the first frame too.
func TestNotePageFirstFrameKeepsTheDefaultTypeRow(t *testing.T) {
	const source = "# Heading One\n\nParagraph one.\n\n## Heading Two\n\nParagraph two.\n"
	a, tt := openFirstFrameNote(t, source, true, true)
	frames := make([]notePageFrame, 0, 3)
	for i := 0; i < 3; i++ {
		tt.Frame()
		frames = append(frames, recordNotePage(t, a, tt, source, i18n.PropertyBacklinkCount(1)))
	}
	if !frames[0].hasRow {
		t.Fatalf("frame 1 has no properties row; the frame shows %q", tt.Texts())
	}
	for i, frame := range frames {
		t.Logf("frame %d: row=(%v,%v %vx%v) blocks=%v",
			i+1, frame.row.X, frame.row.Y, frame.row.W, frame.row.H, frame.blocks)
	}
	assertNotePageStill(t, source, frames)
}

// TestNotePageWithBrokenFrontmatterClaimsNoRow: a document whose frontmatter
// does not parse shows no metadata row at all, so the page may claim no height
// for one — a reserved row that never arrives would lift the page a frame late.
func TestNotePageWithBrokenFrontmatterClaimsNoRow(t *testing.T) {
	const source = "---\ntitle: [unclosed\n---\n\n# Heading One\n\nParagraph one.\n\n## Heading Two\n\nParagraph two.\n"
	a, tt := openFirstFrameNote(t, source, true, true)
	if facts := a.features.properties.PageFacts(); facts.SummaryRow {
		t.Fatal("a document with broken frontmatter reports a metadata row")
	}
	frames := make([]notePageFrame, 0, 3)
	for i := 0; i < 3; i++ {
		tt.Frame()
		frames = append(frames, recordNotePage(t, a, tt, source, summaryProbe))
	}
	if frames[0].hasRow {
		t.Fatalf("frame 1 drew a properties row at %v", frames[0].row)
	}
	for i, frame := range frames {
		t.Logf("frame %d: blocks=%v", i+1, frame.blocks)
	}
	assertNotePageStill(t, source, frames)
}

// openFirstFrameNote settles the window on a vault, then opens one note so the
// next frame drawn is the note page's first. An inbound link is what gives the
// metadata row its backlink count.
func openFirstFrameNote(t *testing.T, source string, flat, inbound bool) (*App, *ui.Tester) {
	t.Helper()
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := New()
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if inbound {
		if err := os.WriteFile(filepath.Join(root, "Source.md"), []byte(fmt.Sprintf("# Inbound\n\n[[%s]]\n", strings.TrimSuffix(filepath.Base(notePath), ".md"))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.panelState.flat = flat
	tt := ui.NewTester(a.View, 1200, 800)
	a.setWorkspace(root)
	waitDocument(t, tt, func() bool { return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready })
	a.openPathNow(notePath)
	return a, tt
}
