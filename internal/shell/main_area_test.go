package shell

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
)

// shellNoteApp is a settled no-vault note: the same main-area shell a vault
// note wears, without waiting on a catalog.
func shellNoteApp(t *testing.T, source string) (*App, *ui.Tester) {
	t.Helper()
	a := New()
	a.loadDoc(source)
	tt := ui.NewTester(a.View, 1200, 800)
	for range 3 {
		tt.Frame()
	}
	return a, tt
}

func countText(texts []string, want string) int {
	n := 0
	for _, text := range texts {
		if text == want {
			n++
		}
	}
	return n
}

// TestMainHeaderIsInsideTheCardAndBelowTheBand is the frame's structural
// contract: the document header is in the main card's content column, never
// over the title band, and the editor body starts below it.
func TestMainHeaderIsInsideTheCardAndBelowTheBand(t *testing.T) {
	for _, flat := range []bool{false, true} {
		name := "card"
		if flat {
			name = "flat"
		}
		t.Run(name, func(t *testing.T) {
			a := New()
			a.panelState.flat = flat
			a.loadDoc("# Title\n\n" + strings.Repeat("A paragraph of body text.\n\n", 40))
			tt := ui.NewTester(a.View, 1200, 800)
			for range 3 {
				tt.Frame()
			}
			header, ok := tt.Find(i18n.ToolbarBack())
			if !ok {
				t.Fatalf("no document header; texts=%q", tt.Texts())
			}
			editor, ok := tt.Find(i18n.DocumentDefaultLabel())
			if !ok {
				t.Fatalf("no editor body; texts=%q", tt.Texts())
			}
			pane := a.panelState.paneRect
			band := a.workbenchFor(nil).Chrome().Geometry().BandHeight
			if pane.W <= 0 || pane.H <= 0 {
				t.Fatalf("no main-area pane: %+v", pane)
			}
			if header.Y < band {
				t.Fatalf("header top %.1f is inside the title band (bottom %.1f)", header.Y, band)
			}
			if header.X < pane.X || header.Y < pane.Y ||
				header.X+header.W > pane.X+pane.W+0.5 || header.Y+header.H > pane.Y+pane.H+0.5 {
				t.Fatalf("header %+v is outside the main card %+v", header, pane)
			}
			if editor.Y < header.Y+header.H-0.5 {
				t.Fatalf("editor body starts at y=%.1f, above the header's bottom %.1f", editor.Y, header.Y+header.H)
			}
		})
	}
}

// TestScrollEdgeNeverCoversTheHeader: the page edge is a treatment of the
// body's own top, so scrolling under it leaves the shell header untouched and
// above the body.
func TestScrollEdgeNeverCoversTheHeader(t *testing.T) {
	a, tt := shellNoteApp(t, "# Top\n\n"+strings.Repeat("Scrollable body line.\n\n", 200))
	a.setHeaderFade(true)
	tt.Frame()
	tt.Frame()
	before, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatal("no document header")
	}
	tt.SetFocused(false)
	tt.Frame()
	beforeImg := tt.Image()
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	centered := before.Center()
	tt.MoveTo(ui.Point{X: centered.X, Y: 300})
	tt.Wheel(ui.Point{X: centered.X, Y: 300}, 0, 600, false, 0)
	tt.Advance(200 * time.Millisecond)
	for range 3 {
		tt.Frame()
	}
	if a.noteEditor().NavigationCommands().ScrollY() <= 0 {
		t.Fatal("the note did not scroll")
	}
	after, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("the scrolled note lost its header; texts=%q", tt.Texts())
	}
	if after != before {
		t.Fatalf("scroll moved the header: %+v -> %+v", before, after)
	}
	// The edge paints inside the body's own viewport. If it reached the
	// header, the header's pixels would change with the scroll; comparing the
	// same control's box before and after is the visible half of the contract.
	afterImg := tt.Image()
	for y := int(before.Y) + 2; y < int(before.Y+before.H)-2; y++ {
		for x := int(before.X) + 2; x < int(before.X+before.W)-2; x++ {
			if p, q := beforeImg.RGBAAt(x, y), afterImg.RGBAAt(x, y); p != q {
				t.Fatalf("the scroll edge changed the header at (%d,%d): %v -> %v", x, y, p, q)
			}
		}
	}
}

// TestImageHasExactlyOneHeaderAndSharesTheNoteShell opens a picture in the
// real window after a note and counts the header controls: the media body has
// no header of its own, and both documents render the shell's one row.
func TestImageHasExactlyOneHeaderAndSharesTheNoteShell(t *testing.T) {
	a, tt, _, picturePath := newMediaShotApp(t)
	noteHeader, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("the note has no header; texts=%q", tt.Texts())
	}
	notePane := a.panelState.paneRect
	noteOffset := noteHeader.Y - notePane.Y
	if got := countText(tt.Texts(), i18n.ToolbarBack()); got != 1 {
		t.Fatalf("the note renders %d header backs, want one", got)
	}

	a.openImageInTab(picturePath)
	for range 4 {
		tt.Frame()
	}
	imageHeader, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("the picture has no header; texts=%q", tt.Texts())
	}
	imagePane := a.panelState.paneRect
	if got := countText(tt.Texts(), i18n.ToolbarBack()); got != 1 {
		t.Fatalf("the picture renders %d header backs, want exactly one (no media header): %q", got, tt.Texts())
	}
	if got := countText(tt.Texts(), i18n.DocumentMore()); got != 1 {
		t.Fatalf("the picture renders %d header menus, want exactly one: %q", got, tt.Texts())
	}
	if imageHeader.H != noteHeader.H {
		t.Fatalf("picture header is %.1f high, note header %.1f: they must share one shell", imageHeader.H, noteHeader.H)
	}
	if imageHeader.Y-imagePane.Y != noteOffset {
		t.Fatalf("picture header sits %.1f below its pane, note header %.1f: one frame", imageHeader.Y-imagePane.Y, noteOffset)
	}
}

// TestHeaderDirtyAndStatusFollowSignals: typing updates the dirty dot, and the
// status and mode text update from their signals without touching the body.
func TestHeaderDirtyAndStatusFollowSignals(t *testing.T) {
	source := "# Signal\n\nA body line.\n"
	a, tt := shellNoteApp(t, source)
	if _, ok := tt.Find(i18n.DocumentUnsaved()); ok {
		t.Fatal("a clean note already shows the dirty dot")
	}
	editor, ok := tt.Find(i18n.DocumentDefaultLabel())
	if !ok {
		t.Fatal("no editor body")
	}

	tt.ClickAt(editor.Center())
	tt.Frame()
	tt.Type("x")
	tt.Frame()
	if !a.documentDirty() {
		t.Fatal("typing did not make the document dirty")
	}
	if _, ok := tt.Find(i18n.DocumentUnsaved()); !ok {
		t.Fatalf("typing did not update the dirty dot; texts=%q", tt.Texts())
	}
	after, ok := tt.Find(i18n.DocumentDefaultLabel())
	if !ok {
		t.Fatal("typing lost the editor body")
	}
	if after != editor {
		t.Fatalf("typing rebuilt/moved the editor body: %+v -> %+v", editor, after)
	}

	commands := a.noteEditor()
	reader, ok := commands.(noteeditor.HeaderReadCommands)
	if !ok {
		t.Fatalf("%T does not expose header signals", commands)
	}
	reads := reader.HeaderReads()
	reads.Status.Set("已保存")
	reads.Mode.Set("NORMAL")
	tt.Frame()
	if !tt.HasText("已保存") {
		t.Fatalf("the status signal did not reach the header; texts=%q", tt.Texts())
	}
	if !tt.HasText("NORMAL") {
		t.Fatalf("the mode signal did not reach the header; texts=%q", tt.Texts())
	}
	if after, ok := tt.Find(i18n.DocumentDefaultLabel()); !ok || after != editor {
		t.Fatalf("a signal update rebuilt the editor body: %+v -> %+v", editor, after)
	}
	reads.Status.Set("")
	reads.Mode.Set("")
	tt.Frame()
	if tt.HasText("已保存") || tt.HasText("NORMAL") {
		t.Fatalf("cleared signals still show; texts=%q", tt.Texts())
	}
}

// TestHomeWearsTheSameShellAndSettles: the overview goes through the same
// main-area frame (one header, body below it) and, once settled, asks for no
// more frames.
func TestHomeWearsTheSameShellAndSettles(t *testing.T) {
	a, _ := mainSurfaceVault(t, "main-shell-home", map[string]string{
		"Alpha.md": "# Alpha\n\nA note.\n",
	})
	a.showHome()
	tt := ui.NewTester(a.View, 1200, 800)
	waitDocument(t, tt, func() bool { return a.workspace.vaultSnapshot.Ready })
	for range 6 {
		tt.Frame()
	}
	if a.panelState.drawn.Kind != shellui.Overview {
		t.Fatalf("home drew %+v, want the overview", a.panelState.drawn)
	}
	header, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("home has no shared header; texts=%q", tt.Texts())
	}
	pane := a.panelState.paneRect
	if header.X < pane.X || header.Y < pane.Y ||
		header.X+header.W > pane.X+pane.W+0.5 || header.Y+header.H > pane.Y+pane.H+0.5 {
		t.Fatalf("home header %+v is outside the main area %+v", header, pane)
	}
	card, ok := tt.Find("Alpha")
	if !ok {
		t.Fatalf("home draws no collection card; texts=%q", tt.Texts())
	}
	if card.Y < header.Y+header.H-0.5 {
		t.Fatalf("the home body starts at y=%.1f, above the header bottom %.1f", card.Y, header.Y+header.H)
	}

	for range 3 {
		tt.Frame()
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("the settled home keeps asking for frames: animating=%v requested=%v", tt.Animating(), tt.FrameRequested())
	}
}

// TestNoteMetadataRowSitsInTheShellNotTheEditor: the note's properties line is
// the main-area frame's metadata slot, between the header and the body. The
// editor no longer draws a header row of its own.
func TestNoteMetadataRowSitsInTheShellNotTheEditor(t *testing.T) {
	a, root := mainSurfaceVault(t, "main-shell-metadata", map[string]string{
		"Note.md": "---\ntype: Article\ntags: [图形学]\n---\n\n# Heading\n\nBody line.\n",
	})
	a.openNoteInTab(filepath.Join(root, "Note.md"))
	tt := ui.NewTester(a.View, 1200, 800)
	for range 3 {
		tt.Frame()
	}
	header, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("no header; texts=%q", tt.Texts())
	}
	tag, ok := tt.Find("图形学")
	if !ok {
		t.Fatalf("the note metadata projection is missing; texts=%q", tt.Texts())
	}
	if tag.Y < header.Y+header.H-0.5 {
		t.Fatalf("the metadata row starts at %.1f, inside the header ending at %.1f", tag.Y, header.Y+header.H)
	}
	pane := a.panelState.paneRect
	if tag.X < pane.X {
		t.Fatalf("the metadata line is outside the main area: tag %+v pane %+v", tag, pane)
	}
	if got := a.noteEditor().PresentationCommands().Settings().TopInset; got != 0 {
		t.Fatalf("the editor still reserves a header inset %.1f; the shell owns the top", got)
	}
}

// TestNoticeReachesTheHeaderStatusWithoutRemakingTheBody: the shell's notice
// path publishes through the current surface's status signal, so the header
// text changes on the next frame while the body and the header's controls are
// the same nodes they were.
func TestNoticeReachesTheHeaderStatusWithoutRemakingTheBody(t *testing.T) {
	a, tt := shellNoteApp(t, "# Notice\n\nA body line.\n")
	editor, ok := tt.Find(i18n.DocumentDefaultLabel())
	if !ok {
		t.Fatalf("no editor body; texts=%q", tt.Texts())
	}
	header, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("no document header; texts=%q", tt.Texts())
	}
	const notice = "已保存"
	if tt.HasText(notice) {
		t.Fatalf("the status text is already showing; texts=%q", tt.Texts())
	}

	remakes := len(tt.Remakes())
	a.notice(notice)
	tt.Frame()

	if !tt.HasText(notice) {
		t.Fatalf("the notice did not reach the header status; texts=%q", tt.Texts())
	}
	if after, ok := tt.Find(i18n.DocumentDefaultLabel()); !ok || after != editor {
		t.Fatalf("the notice rebuilt/moved the editor body: %+v -> %+v", editor, after)
	}
	if after, ok := tt.Find(i18n.ToolbarBack()); !ok || after != header {
		t.Fatalf("the notice rebuilt/moved the header controls: %+v -> %+v", header, after)
	}
	// Only the header's state cluster may remake: anything else would mean the
	// notice went through a rebuild rather than the status signal.
	newRemakes := tt.Remakes()[remakes:]
	if len(newRemakes) != 1 {
		t.Fatalf("the notice made %d remakes, want the header's state cluster alone: %+v", len(newRemakes), newRemakes)
	}
	if r := newRemakes[0]; r.Cause != ui.RemakeRead || !strings.Contains(r.At, "editor/surface/header.go") {
		t.Fatalf("the notice remade %s (%s), not the header's status cluster", r.At, r.Cause)
	}
}
