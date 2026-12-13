package shell

import (
	"encoding/csv"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/naviconpicker"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/blockactions"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"github.com/wheregrassdreams/tarn/platform"
	vaultlinksapp "github.com/wheregrassdreams/tarn/vault"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActiveLinkIndexQueueClearsWhenVaultIsUnavailable(t *testing.T) {
	now := time.Now()
	index := &vaultlinksapp.ActiveLinkIndex{}
	if _, scheduled := index.ScheduleDocument("notes/current.md", "[[stale]]", now); !scheduled {
		t.Fatal("fixture did not schedule Markdown source")
	}

	app := &App{features: featureHosts{activeLinks: index}}
	app.queueLinkIndexSnapshot()
	if _, remaining, ready := index.Take(now.Add(time.Hour)); ready || remaining != 0 {
		t.Fatalf("unavailable vault left link indexing pending: ready=%v remaining=%v", ready, remaining)
	}
}

func writeRenameVault(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Old.md"), []byte("# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Box"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Box", "Inner.md"), []byte("# Inner\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func newRenameApp(t *testing.T) (*App, string) {
	t.Helper()
	root := writeRenameVault(t)
	app := newFileTreeTestApp(t, root)
	store, err := platform.NewNavIconStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app.wireNavIcons(store)
	app.setWorkspace(root)
	return app, root
}

// TestSidebarNoteRenameInPlace: a note's own title becomes the field, and the
// committed name renames the file on disk while the row keeps its place.
func TestSidebarNoteRenameInPlace(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if !tester.HasText("Old") {
		t.Fatalf("tree has no Old row: %q", tester.Texts())
	}
	app.beginTreeRename("Old.md")
	tester.Frame()
	field, ok := tester.AccessNamed(i18n.FilesRenameTitle())
	if !ok || field.Value != "Old" || !field.Focused {
		t.Fatalf("rename field = %+v (present=%v), want a focused field holding Old", field, ok)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("New")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if _, err := os.Stat(filepath.Join(root, "New.md")); err != nil {
		t.Fatalf("New.md was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Old.md")); !os.IsNotExist(err) {
		t.Fatalf("Old.md still exists (err=%v)", err)
	}
	if app.renameState.inline != nil {
		t.Fatalf("rename still open after Enter: %+v", app.renameState.inline)
	}
	if !tester.HasText("New") {
		t.Fatalf("sidebar does not show New: %q", tester.Texts())
	}
}

// TestSidebarFolderRenameInPlace: a folder's name is the field, and the
// rename carries what it holds.
func TestSidebarFolderRenameInPlace(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	app.beginTreeRename("Box")
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Holder")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if _, err := os.Stat(filepath.Join(root, "Holder", "Inner.md")); err != nil {
		t.Fatalf("Holder/Inner.md was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Box")); !os.IsNotExist(err) {
		t.Fatalf("Box still exists (err=%v)", err)
	}
	if !tester.HasText("Holder") {
		t.Fatalf("sidebar does not show Holder: %q", tester.Texts())
	}
}

// TestRenameEscapeLeavesTheName: Escape drops the draft before the host
// touches the disk, and the row shows the name it had.
func TestRenameEscapeLeavesTheName(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	app.beginTreeRename("Old.md")
	tester.Frame()
	tester.Type("Wrong")
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if app.renameState.inline != nil {
		t.Fatalf("rename still open after Escape: %+v", app.renameState.inline)
	}
	if _, err := os.Stat(filepath.Join(root, "Old.md")); err != nil {
		t.Fatalf("Escape renamed the note: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "OldWrong.md")); !os.IsNotExist(err) {
		t.Fatalf("Escape wrote OldWrong.md (err=%v)", err)
	}
	if !tester.HasText("Old") {
		t.Fatalf("row does not show Old after Escape: %q", tester.Texts())
	}
}

// TestRenameEmptyNameKeepsThePreviousOne: clearing the field and confirming it
// falls back rather than renaming anything to nothing.
func TestRenameEmptyNameKeepsThePreviousOne(t *testing.T) {
	app, root := newRenameApp(t)
	app.beginTreeRename("Old.md")
	app.commitRename("   ")
	if _, err := os.Stat(filepath.Join(root, "Old.md")); err != nil {
		t.Fatalf("Old.md was renamed by an empty name: %v", err)
	}
	if app.renameState.inline != nil {
		t.Fatalf("rename still open: %+v", app.renameState.inline)
	}
}

// TestRenameKeepsTheExtension: typing a note's name without the extension
// keeps the file's own, so the note stays Markdown.
func TestRenameKeepsTheExtension(t *testing.T) {
	app, root := newRenameApp(t)
	app.beginTreeRename("Old.md")
	app.commitRename("Fresh")
	if _, err := os.Stat(filepath.Join(root, "Fresh.md")); err != nil {
		t.Fatalf("Fresh.md was not written: %v", err)
	}
}

// TestRenameRejectsAPathSeparator: a name is one segment; the use case
// refuses a path and nothing moves.
func TestRenameRejectsAPathSeparator(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	tester.Frame()
	app.beginTreeRename("Old.md")
	app.commitRename("nested/Old")
	if _, err := os.Stat(filepath.Join(root, "Old.md")); err != nil {
		t.Fatalf("Old.md moved after a refused name: %v", err)
	}
	if app.renameState.inline != nil {
		t.Fatalf("rename still open: %+v", app.renameState.inline)
	}
}

// TestVaultRenameIsInPlaceAndDisplayOnly: the brand row's name is the field;
// the vault's folder stays where it is, and the shown name is kept in the
// vault's own display store.
func TestVaultRenameIsInPlaceAndDisplayOnly(t *testing.T) {
	app, root := newRenameApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	tester.Frame()
	app.beginVaultRename()
	tester.Frame()
	field, ok := tester.AccessNamed(i18n.FilesRenameTitle())
	if !ok || field.Value != filepath.Base(root) || !field.Focused {
		t.Fatalf("vault field = %+v (present=%v), want the folder's name", field, ok)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Study")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if got := app.vaultShownName(); got != "Study" {
		t.Fatalf("shown vault name = %q, want Study", got)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("the vault folder moved: %v", err)
	}
	if app.renameState.display == nil || app.renameState.display.vaultLabel() != "Study" {
		t.Fatalf("the display name was not stored: %+v", app.renameState.display)
	}
	if !tester.HasText("Study") {
		t.Fatalf("brand row does not show Study: %q", tester.Texts())
	}
}

// TestTypeRenameEmptyKeepsTheDisplayLabel: the type row's empty commit keeps
// the label it showed, as every rename path now does.
func TestTypeRenameEmptyKeepsTheDisplayLabel(t *testing.T) {
	app, _, _ := typeDisplayFixture(t)
	if app.renameState.display == nil {
		t.Fatal("type display store is not wired")
	}
	app.beginTypeRename("project")
	app.commitRename("")
	if got := app.renameState.display.label("project"); got != "" {
		// With no override the row still shows the library label; what matters
		// is that no override was invented.
		t.Fatalf("an empty rename stored %q", got)
	}
	app.beginTypeRename("project")
	app.commitRename("Bets")
	if got := app.renameState.display.label("project"); got != "Bets" {
		t.Fatalf("display label = %q, want Bets", got)
	}
	app.beginTypeRename("project")
	app.commitRename("")
	if got := app.renameState.display.label("project"); got != "Bets" {
		t.Fatalf("empty commit replaced the previous name with %q", got)
	}
}

// The inspector motion measurement, on the real window: the properties
// panel's own header ("属性") is the marker, so every number below is read
// from the same content the user sees, not from a stand-in.
//
// Open and close are sampled one refresh at a time; each sample records
// whether the header composed at all and where its leading edge is. The
// header's x is the card's leading edge plus a fixed inset, so its frame-to-
// frame movement is the sheet's own, and a sample without the header is a
// frame that painted no properties content.
//
// TARN_INSPECTOR_MOTION_DIR also writes the frames as PNGs and the samples as
// CSV:
//
//	TARN_INSPECTOR_MOTION_DIR=/tmp/muse-inspector-motion \
//	  go test ./nativeui -run TestInspectorMotionFrames -v

// inspectorHeaderLabel is the properties panel's title: composed only while
// the feature draws its card.
const inspectorHeaderLabel = "属性"

// inspectorMotionWidth is the test window's width, the frame the sheet's
// settled position is measured against.
const inspectorMotionWidth = 1400

type inspectorAppFrame struct {
	Step   int
	AtMS   float64
	Found  bool
	Header float32 // the header's leading edge (DIP)
}

// TestInspectorMotionFrames measures the sheet's open and close on the real
// window and fails when the motion is not one continuous slide of the real
// content: a frame that puts the card at full size before the slide starts,
// or a frame that drops the card while the sheet is still open.
func TestInspectorMotionFrames(t *testing.T) {
	a, tt, _, _ := newMediaShotApp(t)
	// The desktop's motion is the subject; the shot fixture settles with it
	// reduced, which would land every frame on the target at once.
	tt.SetPreferences(ui.Preferences{})

	a.features.properties.Close()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	// The settled open position is known from the layout's own arithmetic:
	// the card, the seam's half and the window's inset on each side.
	full := shellui.PaneSeam/2 + propertypanel.SheetWidth + appearance.CanvasInset + appearance.FrameInsets().Right
	openSheetX := inspectorMotionWidth - full

	openSamples := measureInspectorMotion(t, "open", tt, func() { a.features.properties.Open() })
	settled := openSamples[len(openSamples)-1]
	if !settled.Found {
		t.Fatal("the inspector's header never composed after opening")
	}
	cardInset := settled.Header - openSheetX
	closeSamples := measureInspectorMotion(t, "close", tt, func() { a.features.properties.Close() })

	logInspectorSamples(t, "open", openSamples, cardInset)
	logInspectorSamples(t, "close", closeSamples, cardInset)
	dumpInspectorSamples(t, "open", openSamples, cardInset)
	dumpInspectorSamples(t, "close", closeSamples, cardInset)

	checkInspectorOpen(t, openSamples, cardInset, openSheetX)
	checkInspectorClose(t, closeSamples, cardInset)
}

// measureInspectorMotion flips the panel and samples the next 400 ms at half
// a refresh, so no painted frame is skipped.
func measureInspectorMotion(t *testing.T, name string, tt *ui.Tester, flip func()) []inspectorAppFrame {
	t.Helper()
	flip()
	tt.Frame()
	samples := []inspectorAppFrame{sampleInspectorFrame(0, 0, tt, name)}
	for i := 1; i <= 50; i++ {
		tt.Advance(8 * time.Millisecond)
		samples = append(samples, sampleInspectorFrame(i, float64(i)*8, tt, name))
	}
	return samples
}

// sampleInspectorFrame reads the header's box and, when asked, writes the
// frame out as a PNG.
func sampleInspectorFrame(step int, atMS float64, tt *ui.Tester, name string) inspectorAppFrame {
	f := inspectorAppFrame{Step: step, AtMS: atMS}
	if box, ok := tt.Find(inspectorHeaderLabel); ok {
		f.Found = true
		f.Header = box.X
	}
	if img := tt.Image(); img != nil {
		if dir := os.Getenv("TARN_INSPECTOR_MOTION_DIR"); dir != "" {
			path := filepath.Join(dir, fmt.Sprintf("%s-%03d.png", name, step))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				panic(err)
			}
			file, err := os.Create(path)
			if err != nil {
				panic(err)
			}
			if err := png.Encode(file, shotBackground(img)); err != nil {
				panic(err)
			}
			_ = file.Close()
		}
	}
	return f
}

func logInspectorSamples(t *testing.T, name string, samples []inspectorAppFrame, cardInset float32) {
	t.Helper()
	for _, f := range samples {
		if !f.Found && f.Step%4 != 0 {
			continue
		}
		if !f.Found {
			t.Logf("%s step=%2d t=%4.0fms found=false: no card", name, f.Step, f.AtMS)
			continue
		}
		t.Logf("%s step=%2d t=%4.0fms headerX=%7.2f sheetX=%7.2f",
			name, f.Step, f.AtMS, f.Header, f.Header-cardInset)
	}
}

// dumpInspectorSamples writes the samples as CSV next to the PNGs.
func dumpInspectorSamples(t *testing.T, name string, samples []inspectorAppFrame, cardInset float32) {
	t.Helper()
	dir := os.Getenv("TARN_INSPECTOR_MOTION_DIR")
	if dir == "" {
		return
	}
	file, err := os.Create(filepath.Join(dir, "app-"+name+".csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	w := csv.NewWriter(file)
	_ = w.Write([]string{"step", "at_ms", "found", "header_x", "sheet_x"})
	for _, f := range samples {
		_ = w.Write([]string{fmt.Sprint(f.Step), fmt.Sprintf("%.0f", f.AtMS), fmt.Sprint(f.Found),
			fmt.Sprintf("%.2f", f.Header), fmt.Sprintf("%.2f", f.Header-cardInset)})
	}
	w.Flush()
}

// checkInspectorOpen holds the open motion to one slide that carries the
// content: the frame before the slide starts draws no card at all, then every
// frame draws it, and its edge only moves toward the window's edge.
func checkInspectorOpen(t *testing.T, samples []inspectorAppFrame, cardInset, openSheetX float32) {
	t.Helper()
	if samples[0].Found {
		t.Errorf("open: the flip frame composed the card at x=%.1f before the slide started; the sheet is drawn bare at full size for that frame, which is the flash", samples[0].Header)
	}
	firstFound := -1
	last := float32(0)
	for _, f := range samples[1:] {
		if !f.Found {
			if firstFound >= 0 {
				t.Errorf("open step %d (t=%.0fms): the card vanished after being drawn; a blank frame", f.Step, f.AtMS)
			}
			continue
		}
		if firstFound < 0 {
			firstFound = f.Step
			if f.Step > 3 {
				t.Errorf("open: the card only appeared at step %d (t=%.0fms), after the slide had started", f.Step, f.AtMS)
			}
		}
		if last != 0 && f.Header > last+0.01 {
			t.Errorf("open step %d (t=%.0fms): the card's edge went back to %.1f after %.1f", f.Step, f.AtMS, f.Header, last)
		}
		last = f.Header
	}
	if firstFound < 0 {
		t.Fatal("open: the card never composed")
	}
	if want := openSheetX + cardInset; absFloat(last-want) > 0.6 {
		t.Errorf("open: the card settled at %.1f, want %.1f", last, want)
	}
}

// checkInspectorClose holds the close to a slide that keeps the content until
// the sheet is gone: the card is drawn in the flip frame and every frame
// after it while the sheet still has width, and gone once it has closed.
func checkInspectorClose(t *testing.T, samples []inspectorAppFrame, cardInset float32) {
	t.Helper()
	if !samples[0].Found {
		t.Errorf("close: the flip frame dropped the card, so the sheet slides shut empty")
	}
	last := float32(0)
	gone := false
	for _, f := range samples {
		if !f.Found {
			gone = true
			continue
		}
		if gone {
			t.Errorf("close step %d (t=%.0fms): the card came back at x=%.1f after disappearing", f.Step, f.AtMS, f.Header)
		}
		if last != 0 && f.Header < last-0.01 {
			t.Errorf("close step %d (t=%.0fms): the card's edge went back to %.1f after %.1f", f.Step, f.AtMS, f.Header, last)
		}
		last = f.Header
	}
	if !gone {
		t.Errorf("close: the card is still composed after the sheet closed: x=%.1f", last)
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// A dialog call must return at once from the UI thread; these fakes stand in
// for the system pickers, whose real implementations block until chosen.
func TestOpenFileDialogReturnsImmediately(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "one.md")
	if err := os.WriteFile(file, []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := openDialog
	openDialog = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{file}, nil
	}
	defer func() { openDialog = old }()

	a := New()
	withDocumentPorts(t, a)
	done := make(chan struct{})
	go func() {
		a.openFileDialog()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("openFileDialog blocked")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.documentPath() != file {
		time.Sleep(5 * time.Millisecond)
	}
	if a.documentPath() != file {
		t.Fatalf("path = %q, want %q", a.documentPath(), file)
	}
	if a.statusLine.busy {
		t.Fatal("busy stayed set")
	}
}

func TestOpenFolderDialogReturnsImmediately(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.md"), []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := openDialog
	openDialog = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{dir}, nil
	}
	defer func() { openDialog = old }()

	a := New()
	done := make(chan struct{})
	go func() {
		a.openFolderDialog()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("openFolderDialog blocked")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (a.root != dir || a.statusLine.busy) {
		time.Sleep(5 * time.Millisecond)
	}
	if a.root != dir {
		t.Fatalf("root = %q, want %q", a.root, dir)
	}
	if a.statusLine.busy {
		t.Fatal("busy stayed set")
	}
}

// The empty Files surface used to stack a folder button and a "或打开单个文件"
// link. The redesigned sidebar leaves its folder tree empty ("还没有文件夹")
// and opens a vault or a file from the brand row's one workspace menu.
func TestFilesEmptyStateOpensFileOrFolderFromOneButton(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.md"), []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := openDialog
	openDialog = func(opts mygo.OpenDialogOptions) ([]string, error) {
		if !opts.Directory {
			t.Error("the folder item should ask for a directory")
		}
		return []string{dir}, nil
	}
	defer func() { openDialog = old }()

	a := New()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("还没有文件夹") {
		t.Fatalf("empty tree copy missing; texts=%q", tt.Texts())
	}
	if tt.HasText("打开文件或文件夹") || tt.HasText("或打开单个文件") {
		t.Fatal("the retired one-button empty-state copy is still rendered")
	}
	// The brand row's workspace button is the one place that opens a vault or
	// a single file now; its menu must offer both.
	if err := tt.Click("打开文件夹…"); err != nil {
		t.Fatalf("workspace menu: %v", err)
	}
	items := strings.Join(tt.Menu(), ",")
	if !strings.Contains(items, "打开文件…") || !strings.Contains(items, "打开文件夹…") {
		t.Fatalf("menu items = %q", items)
	}
	if err := tt.ChooseMenuItem("打开文件夹…"); err != nil {
		t.Fatalf("choose folder: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (a.root != dir || a.statusLine.busy) {
		time.Sleep(5 * time.Millisecond)
	}
	if a.root != dir || a.statusLine.busy {
		t.Fatalf("root = %q busy=%v, want %q", a.root, a.statusLine.busy, dir)
	}
}

func TestNavTreeIconPickerFiltersAndPersistsVaultRelativeChoice(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	waitDocument(t, tt, func() bool { return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready })
	item := filepath.Join(a.root, "Home.md")
	rightClickTreeRow(t, tt, "Home")
	if err := tt.ChooseMenuItem("更改图标…"); err != nil {
		t.Fatalf("open tree icon picker from context menu: %v", err)
	}
	var matches []naviconpicker.Option
	var loading bool
	for i := 0; i < 100; i++ {
		tt.Frame()
		snapshot := a.surfaces.navIconPicker.Snapshot()
		matches, loading = snapshot.Results, snapshot.Loading
		if !loading {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if loading || len(matches) < 2000 || !tt.HasText("选择图标") {
		t.Fatalf("compact icon picker is not visible: %q", tt.Texts())
	}
	runtimeShot(t, tt, "nav-icon-picker")
	tt.Scroll(ui.Point{X: 150, Y: 500}, 0, 360)
	tt.Frame()
	nearRect, nearOK := tt.Find("Align End Horizontal")
	pickerTitle, titleOK := tt.Find("选择图标")
	if !nearOK || !titleOK || nearRect.Y < pickerTitle.Y+60 || nearRect.Y > pickerTitle.Y+400 {
		t.Fatalf("icons disappeared after a short scroll: row=%+v title=%+v scroll=%+v texts=%q", nearRect, pickerTitle, a.surfaces.navIconPicker.Snapshot().Scroll, tt.Texts())
	}
	runtimeShot(t, tt, "nav-icon-picker-scroll-short")
	tt.Scroll(ui.Point{X: 150, Y: 500}, 0, 3000)
	tt.Frame()
	if a.surfaces.navIconPicker.Snapshot().Scroll.Y() < 3000 {
		t.Fatalf("icon list did not scroll to its middle: y=%v", a.surfaces.navIconPicker.Snapshot().Scroll.Y())
	}
	middleRect, middleOK := tt.Find("Book Type")
	if !middleOK || !titleOK || middleRect.Y < pickerTitle.Y+60 || middleRect.Y > pickerTitle.Y+400 {
		t.Fatalf("middle virtual row is outside the visible picker viewport: row=%+v title=%+v scroll=%+v texts=%q", middleRect, pickerTitle, a.surfaces.navIconPicker.Snapshot().Scroll, tt.Texts())
	}
	runtimeShot(t, tt, "nav-icon-picker-scroll-middle")
	tt.Scroll(ui.Point{X: 150, Y: 500}, 0, 30000)
	tt.Frame()
	if !tt.HasText("Zoom In") {
		t.Fatalf("last virtual rows are missing at the end of the icon list: %q", tt.Texts())
	}
	runtimeShot(t, tt, "nav-icon-picker-scroll-end")
	if err := tt.Click("搜索图标"); err != nil {
		t.Fatalf("focus icon search: %v", err)
	}
	tt.Type("bookmark")
	for i := 0; i < 100; i++ {
		tt.Frame()
		snapshot := a.surfaces.navIconPicker.Snapshot()
		matches, loading = snapshot.Results, snapshot.Loading
		if !loading && len(matches) > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// The retained, virtualized list commits its boxes on the frames after
	// the results settle; wait for the row the test clicks to have a box.
	settlePickerRows(t, tt, "书签")
	containsBookmark := false
	for _, icon := range matches {
		containsBookmark = containsBookmark || icon.ID == "bookmark"
	}
	if loading || len(matches) == 0 || !containsBookmark || !tt.HasText("书签") || len(matches) >= 2356 {
		t.Fatalf("icon query did not filter picker options: %q", tt.Texts())
	}
	if err := tt.Click("书签"); err != nil {
		t.Fatalf("choose bookmark icon: %v", err)
	}
	bookmarked, _ := componenticons.Lookup("bookmark")
	if a.surfaces.navIconPicker.IsOpen() || a.surfaces.navIconPicker.IconID(item) != "bookmark" || a.surfaces.navIconPicker.IconForPath(item, false) != bookmarked {
		t.Fatalf("tree icon was not applied: picker=%v ID=%q", a.surfaces.navIconPicker.IsOpen(), a.surfaces.navIconPicker.IconID(item))
	}
	if got := a.surfaces.navIconPicker.IconID(item); got != "bookmark" {
		t.Fatalf("persisted icon key lookup = %q", got)
	}
	runtimeShot(t, tt, "nav-tree-custom-icon")
	rightClickTreeRow(t, tt, "Home")
	if err := tt.ChooseMenuItem("更改图标…"); err != nil {
		t.Fatalf("reopen tree icon picker: %v", err)
	}
	settlePickerRows(t, tt, "恢复默认图标")
	if err := tt.Click("恢复默认图标"); err != nil {
		t.Fatalf("reset icon in picker: %v", err)
	}
	if a.surfaces.navIconPicker.IsOpen() || a.surfaces.navIconPicker.IconID(item) != "" || a.surfaces.navIconPicker.IconForPath(item, false) != componenticons.File() {
		t.Fatalf("reset-to-default did not restore file icon: picker=%v ID=%q", a.surfaces.navIconPicker.IsOpen(), a.surfaces.navIconPicker.IconID(item))
	}
	if got := a.surfaces.navIconPicker.IconID(item); got != "" {
		t.Fatalf("reset to default left a custom icon: %q", got)
	}
}

// TestTheAppReusesPersistedThumbnailsAcrossAppInstances: the composition
// root's ThumbnailCache reaches the store, so a second app over the same
// cache root draws the picture without a cold decode. This is the persistence
// the sidebar and tabs get between launches.
func TestTheAppReusesPersistedThumbnailsAcrossAppInstances(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "picture.png")
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 30, B: 30, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	cache := platform.NewThumbnailStore(t.TempDir(), 1<<20)
	deps := Dependencies{ImageLocalFiles: platform.NewLocalImageFiles(), ThumbnailCache: cache}
	first := NewWithDependencies(deps)
	deadline := time.Now().Add(5 * time.Second)
	for first.thumbnailFor(path) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the first app never produced a thumbnail")
		}
		time.Sleep(time.Millisecond)
	}
	if got := first.thumbnailStore().Stats().Decodes; got != 1 {
		t.Fatalf("first app cold decodes = %d, want 1", got)
	}

	second := NewWithDependencies(deps)
	deadline = time.Now().Add(5 * time.Second)
	for second.thumbnailFor(path) == nil {
		if time.Now().After(deadline) {
			t.Fatal("the second app never drew the persisted thumbnail")
		}
		time.Sleep(time.Millisecond)
	}
	stats := second.thumbnailStore().Stats()
	if stats.Decodes != 0 || stats.DiskHits != 1 {
		t.Fatalf("second app stats = %+v, want one persistent hit and no cold decode", stats)
	}
}

// TestTheAppCachesOneThumbnailPerImagePath: the sidebar and the tabs share the
// store, and a plain note never asks it for a picture.
func TestTheAppCachesOneThumbnailPerImagePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "picture.png")
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 30, B: 30, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	a := New()
	a.storage.imageFiles = platform.NewLocalImageFiles()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if a.thumbnailFor(path) != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the app never produced a thumbnail")
		}
		time.Sleep(time.Millisecond)
	}
	store := a.thumbnailStore()
	if store == nil || store.Stats().Decodes != 1 {
		t.Fatalf("store stats = %+v, want one decode", store.Stats())
	}
	if bmp := a.thumbnailFor(filepath.Join(dir, "note.md")); bmp != nil {
		t.Fatal("a Markdown note produced a thumbnail")
	}
	if got := store.Stats().Decodes; got != 1 {
		t.Fatalf("a non-image asked the loader: %d decodes", got)
	}
}

// TestWikiAcceptSurvivesTheFirstSaveAndLandsTheCaret is the report's defect
// through the real app: the fixture note has no frontmatter on disk, so the
// first save writes one — a system edit above the token — while the completion
// panel is open. Accepting must still write the link over the token and leave
// the caret on the link's line, not at the document's first stop.
func TestWikiAcceptSurvivesTheFirstSaveAndLandsTheCaret(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.CopyFS(root, os.DirFS("../../testdata/vault-fixture")); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "Home.md")
	a, tt, _ := runtimeFixtureAt(t, root, home)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.workspace.vaultSnapshot.Ready && len(a.workspace.vault.WikiSuggestions()) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	editor := a.noteEditor()
	editor.FocusCommands().Focus()
	navigation := editor.NavigationCommands()
	src := editor.Source()
	// The blank line the report used: between the search phrase and the
	// attachment gallery.
	at := strings.Index(src, "\n\n## Attachment gallery") + 1
	navigation.Select(at, at)
	tt.Frame()
	for _, ch := range []string{"[", "[", "J", "o", "u", "r"} {
		tt.Type(ch)
		tt.Frame()
	}
	// The managed timestamp flushes before the first autosave and writes the
	// metadata block the note did not have. It is a system edit above the
	// token: every offset the panel holds has just moved.
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero() && state.MetadataDue.IsZero()
	})
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	source := a.noteEditor().Source()
	link := strings.Index(source, "[[2026-11-12]]")
	if link < 0 {
		t.Fatalf("accept did not write the link: %q", source)
	}
	if strings.Contains(source, "[[Jour]]") {
		t.Fatalf("the typed token survived the accept: %q", source)
	}
	caret := navigation.Caret()
	if caret <= link || caret > link+len("[[2026-11-12") {
		t.Fatalf("caret %d is outside the link at %d: %q", caret, link, source)
	}
	x, y, ok := navigation.WindowPoint(caret)
	lx, ly, linkOK := navigation.WindowPoint(link)
	if !ok || !linkOK {
		t.Fatalf("caret or link has no window point: caret=%v link=%v", ok, linkOK)
	}
	if y < ly-1 {
		t.Fatalf("caret at (%v,%v) is above the link's line (%v,%v): the top of the page", x, y, lx, ly)
	}
	if want := strings.Index(source, "## Attachment gallery"); link > want && want > 0 {
		t.Fatalf("link at %d is past the heading it preceded (%d)", link, want)
	}
}

// zSceneGeometry is the one cluster the scene draws: a page's top edge, a
// block's scroll edge, a block's action row and a row handle all crossing.
var (
	zScenePage    = ui.Rect{X: 40, Y: 20, W: 520, H: 250}
	zSceneBlock   = ui.Rect{X: 480, Y: 20, W: 40, H: 200}
	zSceneToolbar = ui.Rect{X: 80, Y: 40, W: 440, H: 34}
	zSceneHandle  = ui.Rect{X: 455, Y: 40, W: 40, H: 36}
)

// zScenePaper is the page under the cluster: plain where the marking is, so a
// sample is the layer's own colour and not a cell's.
var zScenePaper = s.RGB(247, 244, 238)

// zScene draws the four layers in the window's document-chrome layer, in the
// same order the editor builds them. ladder false is the old order: the page
// edge is painted on the page itself, so every block overlay lands above it.
func zScene(edge edgefade.ScrollEdge, ladder bool) {
	zlayers.Begin()
	defer zlayers.End()
	if ladder {
		zlayers.OpenPage(zScenePage, 12)
		defer zlayers.ClosePage()
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(210, 214, 220)))
	// TODO(mygo 1.0): .Left(zScenePage.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(zScenePage.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(zScenePage.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(zScenePage.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	page := ui.Box().Style(s.Position(s.Absolute), s.Left(zScenePage.X), s.Top(zScenePage.Y), s.Width(zScenePage.W), s.Height(zScenePage.H), s.Radius(12), s.Overflow(s.Clip), s.Background(zScenePaper))
	page.Children(func() {
		// A table's own ink below the cluster, so the page reads as a page.
		for _, y := range []float32{96, 132, 168, 204} {
			// TODO(mygo 1.0): .Left(zScenePage.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(zScenePage.Y + y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(zScenePage.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(zScenePage.X), s.Top(zScenePage.Y+y), s.Width(zScenePage.W), s.Height(1), s.Background(s.RGB(210, 205, 196)))
		}
	})
	if !ladder {
		page = edge.Apply(page, zScenePage)
	}
	zlayers.Build(zlayers.BlockDecoration, func() {
		// TODO(mygo 1.0): .Left(zSceneHandle.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(zSceneHandle.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(zSceneHandle.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(zSceneHandle.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Position(s.Absolute), s.Left(zSceneHandle.X), s.Top(zSceneHandle.Y), s.Width(zSceneHandle.W), s.Height(zSceneHandle.H), s.Radius(10), s.Background(s.RGB(54, 118, 232))).
			Draw(func(p *ui.Painter, box ui.Rect) {
				grip.Grip(p, box, grip.Horizontal, s.RGB(255, 255, 255))
			})
	})
	blockactions.Render(blockactions.Model{
		Bounds: zSceneToolbar,
		Actions: []blockactions.Action{{
			ID: "table-source", Label: "Source", Icon: componenticons.Fine("code-xml"), Run: func() {},
		}},
		Visible: true,
	})
	zlayers.Build(zlayers.BlockScrollEdge, func() {
		edgefade.Show(zSceneBlock, edgefade.Fade{
			Edges: edgefade.Edges{Right: true},
			Reach: zSceneBlock.W,
			Tint:  s.RGBA(192, 66, 48, 0.85),
		})
	})
	if ladder {
		zlayers.Build(zlayers.PageScrollEdge, func() { edge.PaintBand(zScenePage) })
	}
}

func zSceneImage(t *testing.T, a *App, ladder bool) *image.RGBA {
	t.Helper()
	edge, ok := a.editorScrollEdge(300)
	if !ok {
		t.Fatal("the page edge is off")
	}
	tt := ui.NewTester(func() {
		zScene(edge, ladder)
	}, 600, 300)
	tt.SetScale(2)
	tt.Frame()
	return tt.Image()
}

// TestZLayerOverlapOrder is the defect as a picture: the same four layers,
// the page edge last under the ladder and first without it. It also writes the
// two renders when TARN_SHOTS says where.
func TestZLayerOverlapOrder(t *testing.T) {
	a := New()
	a.setHeaderFade(true)
	before := zSceneImage(t, a, false)
	after := zSceneImage(t, a, true)
	fadeShot(t, before, "zlayers-overlap-before")
	fadeShot(t, after, "zlayers-overlap")

	// The render is 2x: a sample point is logical, the image is DIPs doubled.
	// The render is 2x: a sample point is logical, the image is DIPs doubled.
	at := func(img *image.RGBA, p image.Point) color.RGBA { return img.RGBAAt(p.X*2, p.Y*2) }
	handleAlone := image.Pt(465, 70)       // below the band, clear of the button
	handleInBand := image.Pt(465, 46)      // the same handle, inside the page's band
	handleBelowBand := image.Pt(465, 74)   // its foot, below the band
	toolbarOverHandle := image.Pt(492, 60) // the button, on the handle
	edgeOverToolbar := image.Pt(505, 60)   // the cut edge, on the button
	edgeOverHandle := image.Pt(492, 46)    // the cut edge, on the handle
	edgeInBand := image.Pt(500, 40)        // the cut edge, inside the band
	edgeBelow := image.Pt(500, 120)        // the cut edge, below the band
	toolbarInBand := image.Pt(495, 61)     // the button's glyph, inside the band

	blue := func(c color.RGBA) int { return int(c.B) - int(c.R) }

	// The handle is the bottom rung: alone it is blue, and the toolbar and the
	// block's edge paint over it where they cross.
	old := at(before, handleAlone)
	if blue(old) < 60 {
		t.Fatalf("before, the handle is not blue where it is alone: %v", old)
	}
	if got := at(before, toolbarOverHandle); blue(got) >= blue(old) || got.R < 150 {
		t.Fatalf("the toolbar does not paint over the handle: %v against %v", got, old)
	}
	if got := at(before, edgeOverHandle); blue(got) > blue(old)-30 {
		t.Fatalf("the block's edge does not paint over the handle: %v against %v", got, old)
	}
	if got := at(before, edgeOverToolbar); int(got.R)-int(got.B) < 15 {
		t.Fatalf("the block's edge does not paint over the toolbar: %v", got)
	}

	// The page edge is above all three: the handle and the block's edge inside
	// the band change, and nothing below the band does.
	bOld := at(before, handleInBand)
	aOld := at(after, handleInBand)
	if blue(bOld) < 60 {
		t.Fatalf("before, the handle is not over the page edge: %v", bOld)
	}
	if blue(bOld)-blue(aOld) < 20 {
		t.Fatalf("after, the page edge did not paint over the handle: before %v after %v", bOld, aOld)
	}
	if got, want := at(after, handleBelowBand), at(before, handleBelowBand); got != want {
		t.Fatalf("after, the handle below the band changed: %v against %v", got, want)
	}
	oldEdge := at(before, edgeInBand)
	if int(oldEdge.R)-int(oldEdge.B) < 30 {
		t.Fatalf("before, the block's edge does not read red: %v", oldEdge)
	}
	if got := at(after, edgeInBand); got == oldEdge {
		t.Fatalf("after, the page edge did not paint over the block's edge: %v", got)
	}
	if got, want := at(after, edgeBelow), at(before, edgeBelow); got != want {
		t.Fatalf("after, the block's edge below the band changed: %v", got)
	}
	bGlyph := at(before, toolbarInBand)
	aGlyph := at(after, toolbarInBand)
	if int(bGlyph.R)+int(bGlyph.G)+int(bGlyph.B) > 500 {
		t.Fatalf("before, the toolbar glyph is not dark under the page edge: %v", bGlyph)
	}
	if delta := int(aGlyph.R) - int(bGlyph.R); delta < 5 {
		t.Fatalf("after, the page edge did not paint over the toolbar: before %v after %v", bGlyph, aGlyph)
	}
}

// zClipPage is the page the clip scene draws: a card with a real tab strip's
// worth of window above it, so a block-owned mark that escapes the page has
// somewhere visible to land.
var zClipPage = ui.Rect{X: 40, Y: 120, W: 520, H: 240}

// zClipScene draws a table taller than the page, scrolled so a row handle and
// a row of its ink are above the page's top edge, plus a block toolbar at the
// page's top corner. clipped false is the old behaviour: the rungs are
// siblings of the page with no page clip, so the mark paints into the strip.
func zClipScene(edge edgefade.ScrollEdge, clipped bool) {
	zlayers.Begin()
	defer zlayers.End()
	if clipped {
		zlayers.OpenPage(zClipPage, 12)
		defer zlayers.ClosePage()
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(210, 214, 220)))
	// TODO(mygo 1.0): .Left(zClipPage.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(zClipPage.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(zClipPage.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(zClipPage.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	page := ui.Box().Style(s.Position(s.Absolute), s.Left(zClipPage.X), s.Top(zClipPage.Y), s.Width(zClipPage.W), s.Height(zClipPage.H), s.Radius(12), s.Overflow(s.Clip), s.Background(zScenePaper))
	page.Children(func() {
		// A table taller than the page, its rows crossing the top edge. The
		// card's own clip stands in for the scroller's clip.
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for y := float32(-60); y < zClipPage.H; y += 32 {
			// TODO(mygo 1.0): .Width(zClipPage.W - 80) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(80), s.Top(y), s.Width(zClipPage.W-80), s.Height(1), s.Background(s.RGB(210, 205, 196)))
			ui.Box().Style(s.Position(s.Absolute), s.Left(120), s.Top(y+8), s.Width(120), s.Height(10), s.Background(s.RGB(190, 186, 178)))
		}
	})
	if !clipped {
		page = edge.Apply(page, zClipPage)
	}
	// The row handle for the row that has scrolled above the page: its whole
	// plate is in the strip, and only the page clip can keep it off.
	zlayers.Build(zlayers.BlockDecoration, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(220), s.Top(96), s.Width(40), s.Height(20), s.Radius(10), s.Background(s.RGB(54, 118, 232))).
			Draw(func(p *ui.Painter, box ui.Rect) {
				grip.Grip(p, box, grip.Horizontal, s.RGB(255, 255, 255))
			})
	})
	// A handle inside the page, to show the clip does not erase the page.
	zlayers.Build(zlayers.BlockDecoration, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(220), s.Top(160), s.Width(40), s.Height(20), s.Radius(10), s.Background(s.RGB(54, 118, 232))).
			Draw(func(p *ui.Painter, box ui.Rect) {
				grip.Grip(p, box, grip.Horizontal, s.RGB(255, 255, 255))
			})
	})
	// The block toolbar at the page's top-right, half in the strip.
	blockactions.Render(blockactions.Model{
		Bounds: ui.Rect{X: 300, Y: 90, W: 240, H: 34},
		Actions: []blockactions.Action{{
			ID: "table-source", Label: "Source", Icon: componenticons.Fine("code-xml"), Run: func() {},
		}},
		Visible: true,
	})
	// A table's cut edge, from above the page to below it.
	zlayers.Build(zlayers.BlockScrollEdge, func() {
		edgefade.Show(ui.Rect{X: 480, Y: 80, W: 40, H: 300}, edgefade.Fade{
			Edges: edgefade.Edges{Right: true},
			Reach: 40,
			Tint:  s.RGBA(192, 66, 48, 0.85),
		})
	})
	if clipped {
		zlayers.Build(zlayers.PageScrollEdge, func() { edge.PaintBand(zClipPage) })
	}
}

func zClipImage(t *testing.T, a *App, clipped bool) *image.RGBA {
	t.Helper()
	edge, ok := a.editorScrollEdge(300)
	if !ok {
		t.Fatal("the page edge is off")
	}
	tt := ui.NewTester(func() {
		zClipScene(edge, clipped)
	}, 600, 400)
	tt.SetScale(2)
	tt.Frame()
	return tt.Image()
}

// TestZLayerPageClipKeepsBlocksInsideThePage is the structural claim: a row
// handle, a toolbar and a cut edge that cross the page's top edge are cut at
// the page, while the same marks inside it still paint. The two renders show
// the before (in the strip) and after (page background).
func TestZLayerPageClipKeepsBlocksInsideThePage(t *testing.T) {
	a := New()
	a.setHeaderFade(true)
	before := zClipImage(t, a, false)
	after := zClipImage(t, a, true)
	fadeShot(t, before, "zlayers-pageclip-before")
	fadeShot(t, after, "zlayers-pageclip")

	at := func(img *image.RGBA, p image.Point) color.RGBA { return img.RGBAAt(p.X*2, p.Y*2) }
	strip := color.RGBA{210, 214, 220, 255} // the window above the page
	for _, p := range []image.Point{
		{220, 105}, // the handle's plate
		{522, 100}, // the toolbar's button
		{500, 105}, // the block's cut edge
	} {
		if got := at(before, p); got == strip {
			t.Fatalf("%v: nothing painted in the strip before the clip", p)
		}
		if got := at(after, p); got != strip {
			t.Fatalf("%v: %v painted in the strip after the clip, want %v", p, got, strip)
		}
	}
	if got := at(after, image.Pt(220, 170)); int(got.B)-int(got.R) < 60 {
		t.Fatalf("the handle inside the page was clipped away: %v", got)
	}
	if got := at(after, image.Pt(500, 160)); int(got.R)-int(got.B) < 15 {
		t.Fatalf("the cut edge inside the page was clipped away: %v", got)
	}
}
