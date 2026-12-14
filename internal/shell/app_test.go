package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	"github.com/wheregrassdreams/tarn/internal/shell/features/linkpeek"
	"github.com/wheregrassdreams/tarn/internal/shell/features/settings"
	commands "github.com/wheregrassdreams/tarn/internal/ui/commands"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	workspaceapp "github.com/wheregrassdreams/tarn/workspace"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeShellRendersMarkdown(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser("# 标题\n\n正文 **加粗**。\n\n- 一\n- 二\n"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	headings := a.noteEditor().NavigationCommands().Headings()
	if len(headings) != 1 || headings[0].Text != "标题" {
		t.Fatalf("headings = %+v", headings)
	}
	// The document is drawn by the editor: each of its blocks has a place
	// on the surface.
	for _, want := range []string{"标题", "正文", "加粗", "一", "二"} {
		off := strings.Index(a.documentSource(), want)
		if _, _, ok := a.noteEditor().NavigationCommands().WindowPoint(off); !ok {
			t.Fatalf("%q has no place in the editor", want)
		}
	}
}

func TestVimEscapeReachesEditorWhenNoHostedModalIsOpen(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser("# Start\n"); err != nil {
		t.Fatal(err)
	}
	a.noteEditor().ModalCommands().SetKeymap("vim")
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.Type("i")
	tt.Frame()
	if got := a.noteEditor().ModalCommands().ModeLabel(); !strings.Contains(strings.ToLower(got), "insert") {
		t.Fatalf("Vim did not enter insert mode: %q", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := a.noteEditor().ModalCommands().ModeLabel(); !strings.Contains(strings.ToLower(got), "normal") {
		t.Fatalf("Escape was swallowed by the window: mode=%q", got)
	}
}

func TestBlankLineSpaceSurvivesRealPaneNavigation(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser("alpha\n\nbeta"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	note := a.noteEditor()
	note.FocusCommands().Focus()
	tt.Frame()
	nav := note.NavigationCommands()
	nav.Select(len("alpha\n"), len("alpha\n"))
	tt.Type(" ")
	tt.Frame()
	want := "alpha\n \nbeta"
	if got := note.Source(); got != want {
		t.Fatalf("source after typing on blank line = %q, want %q", got, want)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := note.Source(); got != want {
		t.Fatalf("source after moving away and back = %q, want %q", got, want)
	}
	if _, _, ok := nav.WindowPoint(len("alpha\n")); !ok {
		t.Fatal("blank-line source position lost its display geometry after navigation")
	}
}

func TestWorkspaceSearchModalFocusAndEscape(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1200, 800)
	a.openWorkspaceSearch()
	tt.Frame()
	if !a.features.workspaceSearch.IsOpen() {
		t.Fatal("workspace search modal did not open")
	}
	tt.Type("needle")
	tt.Frame()
	if a.features.workspaceSearch.Query() != "needle" {
		t.Fatalf("autofocused search input got %q", a.features.workspaceSearch.Query())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.features.workspaceSearch.IsOpen() {
		t.Fatal("Escape did not close workspace search")
	}
}

func TestWorkspaceSearchClosesOnBackdropClick(t *testing.T) {
	a := New()
	a.openWorkspaceSearch()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()

	// Clicking inside the dialog keeps it open and continues to target the
	// search input. A press on the dimmed area closes it.
	tt.ClickAt(ui.Point{X: 400, Y: 120})
	tt.Frame()
	if !a.features.workspaceSearch.IsOpen() {
		t.Fatal("clicking inside the search dialog closed it")
	}
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if a.features.workspaceSearch.IsOpen() {
		t.Fatal("clicking outside the search dialog did not close it")
	}
}

func TestOpenDialogsRenderIndependentlyOfKeyboardOwnership(t *testing.T) {
	a := New()
	a.openSettings()
	a.openWorkspaceSearch()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("设置") || !tt.HasText("搜索笔记库") {
		t.Fatalf("one open dialog was hidden by another: %q", tt.Texts())
	}
	if !a.features.settings.IsOpen() || !a.features.workspaceSearch.IsOpen() {
		t.Fatalf("rendering changed dialog state: settings=%v search=%v", a.features.settings.IsOpen(), a.features.workspaceSearch.IsOpen())
	}
}

func TestCmdOOpensWorkspaceQuickSearch(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyO)
	tt.Frame()
	if !a.features.workspaceSearch.IsOpen() || a.quickOpenOpen() {
		t.Fatalf("Cmd+O should open workspace quick search: workspaceSearch=%v quickOpen=%v", a.features.workspaceSearch.IsOpen(), a.quickOpenOpen())
	}
	if !tt.HasText("搜索笔记库") {
		t.Fatalf("Cmd+O opened the wrong panel: %q", tt.Texts())
	}
}

func TestWorkspaceSearchEmacsNavigationAndVaultRelativePaths(t *testing.T) {
	config := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", config)
	root := t.TempDir()
	nested := filepath.Join(root, "Projects", "Atlas")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "Home.md")
	rendering := filepath.Join(nested, "Rendering Notes.md")
	for path, content := range map[string]string{home: "# Home\n", rendering: "# Rendering Notes\n"} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := New()
	a.setDependencies(Dependencies{RecentItems: workspaceapp.NewRecentItems(platform.NewRecentStore(filepath.Join(config, "recent.json")))})
	a.setWorkspace(root)
	if err := a.storage.recents.Add(rendering, false); err != nil {
		t.Fatal(err)
	}
	if err := a.storage.recents.Add(home, false); err != nil {
		t.Fatal(err)
	}
	a.openWorkspaceSearch()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	fadeShot(t, tt.Image(), "workspace-search-relative-paths")

	text := strings.Join(tt.Texts(), "\n")
	if strings.Contains(text, root) {
		t.Fatalf("recent path included the vault root: %q", text)
	}
	if !strings.Contains(text, "Projects/Atlas/Rendering Notes.md") {
		t.Fatalf("nested recent path lost its folder hierarchy: %q", text)
	}
	if a.features.workspaceSearch.Selection() != 0 {
		t.Fatalf("initial selection = %d, want 0", a.features.workspaceSearch.Selection())
	}
	tt.Key(ui.Ctrl, ui.KeyN)
	tt.Frame()
	if a.features.workspaceSearch.Selection() != 1 {
		t.Fatalf("Ctrl+N selection = %d, want 1", a.features.workspaceSearch.Selection())
	}
	tt.Key(ui.Ctrl, ui.KeyP)
	tt.Frame()
	if a.features.workspaceSearch.Selection() != 0 {
		t.Fatalf("Ctrl+P selection = %d, want 0", a.features.workspaceSearch.Selection())
	}
}

func TestSidebarMagnifierOpensWorkspaceSearch(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索笔记库"); err != nil {
		t.Fatalf("click sidebar search icon: %v", err)
	}
	tt.Frame()
	if !a.features.workspaceSearch.IsOpen() || !tt.HasText("搜索笔记库") {
		t.Fatal("sidebar magnifier did not open the workspace search modal")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.features.workspaceSearch.IsOpen() {
		t.Fatal("Escape did not dismiss the modal opened from the sidebar")
	}
}

func TestOpenWorkspaceAndFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.md"), []byte("# One\n\nFirst.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "two.md"), []byte("# Two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("one") {
		t.Fatalf("file tree missing one.md; texts = %q", tt.Texts())
	}
	clickTreeRow(t, tt, "one")
	if a.documentPath() != filepath.Join(dir, "one.md") {
		t.Fatalf("opened %q, want one.md", a.documentPath())
	}
	if a.documentSource() != "# One\n\nFirst.\n" {
		t.Fatalf("source = %q", a.documentSource())
	}
}

// TestSidebarModulesInsetFromWindowEdge: the views this sidebar can show sit
// on a quiet row of its own, inset from the window's edge, with the settings
// of the app at the sidebar's foot.
func TestSidebarModulesInsetFromWindowEdge(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
	}{{"wide", 1200}, {"narrow", 900}} {
		t.Run(tc.name, func(t *testing.T) {
			a := New()
			a.features.settings.Dispatch(settings.Action{Kind: settings.AssistantEnabledChanged, Enabled: true})
			tt := ui.NewTester(a.View, float32(tc.width), 800)
			tt.Frame()
			for _, label := range []string{"搜索笔记库", "AI 助手", "新建文档"} {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("module %q missing", label)
				}
				if r.X < 7 {
					t.Fatalf("%q starts at x=%.1f, want it inset from the window's edge", label, r.X)
				}
				if right := r.X + r.W; right > a.sidebarState(nil).Width {
					t.Fatalf("%q ends at x=%.1f, past the sidebar's width %.0f", label, right, a.sidebarState(nil).Width)
				}
			}
			if _, ok := tt.Find("设置"); !ok {
				t.Fatal("no settings control at the sidebar's foot")
			}
		})
	}
}

// TestSidebarOpensAtAShareOfTheWindow: the panel's opening width follows the
// window it opens in. A fixed 268 read as a third of a restored 900-wide
// window, where a fifth keeps the note list in proportion.
func TestSidebarOpensAtAShareOfTheWindow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		window int
		want   float32
	}{
		{"wide window keeps its full width", 1200, 264},
		{"narrow window gets a narrower sidebar", 900, 216},
		{"a very narrow window still holds the brand row", 600, 216},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := New()
			ui.NewTester(a.View, float32(tc.window), 700).Frame()
			if got := a.sidebarState(nil).Width; got != tc.want {
				t.Fatalf("sidebar opens at %.0f for a %d window, want %.0f", got, tc.window, tc.want)
			}
		})
	}
}

func TestSidebarDefaultHidesAIAndFollowsSystemInHeadless(t *testing.T) {
	captureDir := os.Getenv("TARN_SIDEBAR_CAPTURE_DIR")
	for _, tc := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		t.Run(tc.name, func(t *testing.T) {
			a := New()
			tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Dark: tc.dark})
			tt.Frame()
			if tt.HasText("AI 助手") {
				t.Fatal("AI is visible while disabled")
			}
			iconRect, ok := tt.Find("设置")
			if !ok {
				t.Fatal("sidebar settings icon is missing")
			}
			img := tt.Image()
			background := img.RGBAAt(100, 400)
			// The sidebar is no longer a flat panel of its own: it shows the
			// window's material (theme.Canvas) so the redesign's sidebar and
			// canvas read as one surface. Sample the window background above
			// the card; the panel must be that same surface, light or dark.
			bounds := img.Bounds()
			chrome := img.RGBAAt(bounds.Dx()-10, 5)
			if got := colorDistance(background, chrome); got > 2 {
				t.Fatalf("sidebar does not share the window's material: distance %.1f", got)
			}
			// And that shared surface still follows the system: a light theme
			// must read light, a dark theme dark.
			if l := iconLuminance(background); !tc.dark && l < 0.2 {
				t.Fatalf("light sidebar reads dark: luminance %.2f", l)
			} else if tc.dark && l > 0.1 {
				t.Fatalf("dark sidebar reads light: luminance %.2f", l)
			}
			iconPixels := 0
			for y := int(iconRect.Y); y < int(iconRect.Y+iconRect.H); y++ {
				for x := int(iconRect.X); x < int(iconRect.X+iconRect.W); x++ {
					if colorDistance(img.At(x, y), background) > 18 {
						iconPixels++
					}
				}
			}
			if iconPixels < 3 {
				t.Fatalf("sidebar settings icon has only %d pixels distinct from its background", iconPixels)
			}
			if captureDir != "" {
				if err := os.MkdirAll(captureDir, 0o700); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(captureDir, tc.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, img); err != nil {
					f.Close()
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func colorDistance(a, b color.Color) float64 {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	dr, dg, db := float64(int64(ar)-int64(br))/257, float64(int64(ag)-int64(bg))/257, float64(int64(ab)-int64(bb))/257
	return (dr*dr + dg*dg + db*db) / 3
}

func TestRailSelectsModulesAndHeaderCollapses(t *testing.T) {
	a := New()
	a.features.settings.Dispatch(settings.Action{Kind: settings.AssistantEnabledChanged, Enabled: true})
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !a.panelOpen() {
		t.Fatal("panel should start open")
	}
	if err := tt.Click("AI 助手"); err != nil {
		t.Fatalf("click AI: %v", err)
	}
	tt.Frame()
	// The active module is a view switch now: a second click (or a
	// double-click) must not hide the panel.
	tt.Advance(time.Second)
	if err := tt.Click("AI 助手"); err != nil {
		t.Fatalf("click AI again: %v", err)
	}
	tt.Frame()
	if !a.panelOpen() {
		t.Fatal("clicking the active rail icon collapsed the panel")
	}
	// The one sidebar toggle folds the panel away.
	tt.Advance(time.Second)
	if err := tt.Click("侧栏"); err != nil {
		t.Fatalf("collapse: %v", err)
	}
	tt.Frame()
	if a.panelOpen() {
		t.Fatal("the header icon did not collapse the panel")
	}
	tt.Advance(time.Second)
	if err := tt.Click("侧栏"); err != nil {
		t.Fatalf("reopen through the sidebar toggle: %v", err)
	}
	tt.Frame()
	if !a.panelOpen() {
		t.Fatal("the sidebar toggle did not reopen the panel")
	}
}

func TestSidebarHandleSlowDragAndReverseCatchUp(t *testing.T) {
	a := New()
	a.panelState.flat = true
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	edge, ok := tt.Find("调整面板宽度")
	if !ok {
		t.Fatal("sidebar resize handle is missing")
	}
	// The panel opens at 22% of a 1200 window (264), folds below 120 DIPs and
	// does not resize under 216. The handle's centre sits inside the sidebar's
	// edge, so the glyph under the pointer follows the drag one-for-one.
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	for _, delta := range []float32{-8, -16, -24, -32, -40, -48} {
		tt.MoveTo(ui.Point{X: x + delta, Y: y})
		tt.Frame()
	}
	if !a.panelOpen() {
		t.Fatal("slow drag collapsed the sidebar before crossing the fold threshold")
	}
	// Above the fold threshold the panel is open and already at its floor.
	tt.MoveTo(ui.Point{X: 130, Y: y})
	tt.Frame()
	if st := a.sidebarState(nil); !st.Open || st.Width != 216 {
		t.Fatalf("drag above the fold: open=%v width=%v, want open at the 216 floor", st.Open, st.Width)
	}
	// Below the fold threshold the panel folds away.
	tt.MoveTo(ui.Point{X: 100, Y: y})
	tt.Frame()
	tt.Frame()
	if a.panelOpen() {
		t.Fatal("slow drag did not collapse the sidebar after crossing the fold threshold")
	}
	// Reverse past the open threshold: the panel reopens at its floor, not at
	// the pointer, and the drag resumes from that floor one DIP for one DIP.
	tt.MoveTo(ui.Point{X: 140, Y: y})
	tt.Frame()
	tt.Frame()
	st := a.sidebarState(nil)
	if !st.Open || st.Width != 216 {
		t.Fatalf("reverse open = %+v, want open at the 216 floor", st)
	}
	tt.MoveTo(ui.Point{X: 141, Y: y})
	tt.Frame()
	if got := a.sidebarState(nil).Width; got != 217 {
		t.Fatalf("after the reopen the edge did not track 1:1: width=%v", got)
	}
	tt.Release(ui.Point{X: 141, Y: y})
	tt.Frame()
}

func TestDarkThemeRenders(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser("# 标题\n\n正文。\n\n```go\nx := 1\n```\n"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.SetDark(true)
	tt.Frame()
	tt.Frame()
	if _, _, ok := a.noteEditor().NavigationCommands().WindowPoint(strings.Index(a.documentSource(), "正文")); !ok {
		t.Fatal("the document is not laid out in the dark theme")
	}
}

// TestAssistantAndHoverCardDecodeImagesAtTheirDrawWidth pins the two surfaces
// that used to pass no ImageTargetWidth: the assistant's chat body and the
// hover card's body both decoded at source resolution while drawing in a
// much narrower box.
func TestAssistantAndHoverCardDecodeImagesAtTheirDrawWidth(t *testing.T) {
	app := &App{}
	for _, width := range []float32{320, 500, 700} {
		opts := assistantMarkdownOptions(app, width)
		if opts.ContentWidth != width {
			t.Fatalf("assistant content width is %v, want %v", opts.ContentWidth, width)
		}
		if want := imagebitmap.TargetWidth(width); opts.ImageTargetWidth != want {
			t.Fatalf("assistant %v-DIP body decodes at %d, want %d", width, opts.ImageTargetWidth, want)
		}
	}

	opts := app.linkPreviewPorts().MarkdownOptions(linkpeek.NoteTarget{})
	if opts.ContentWidth != 346 {
		t.Fatalf("hover card content width is %v, want 346", opts.ContentWidth)
	}
	if want := imagebitmap.TargetWidth(opts.ContentWidth); opts.ImageTargetWidth != want {
		t.Fatalf("hover card body decodes at %d, want its %v-DIP box's %d", opts.ImageTargetWidth, opts.ContentWidth, want)
	}
}

// TestStateChangeSchedulesOneFrame pins invalidation: a state change outside
// a frame asks the live window for one frame, and nothing does before the
// shell has made a window. A dead window reference made every invalidate a
// no-op, so a finished load, a watcher refresh or a theme change only showed
// on the next input frame.
func TestStateChangeSchedulesOneFrame(t *testing.T) {
	a := New()
	var asked []*mygo.Window
	old := windowInvalidate
	windowInvalidate = func(w *mygo.Window) { asked = append(asked, w) }
	t.Cleanup(func() { windowInvalidate = old })

	a.invalidate()
	if len(asked) != 0 {
		t.Fatalf("invalidate asked for %d frames before a window existed", len(asked))
	}
	w := &mygo.Window{}
	a.attachWindow(w)
	a.invalidate()
	if len(asked) != 1 || asked[0] != w {
		t.Fatalf("a state change asked for %d frames (%v), want exactly one on the window", len(asked), asked)
	}
	a.invalidate()
	if len(asked) != 2 {
		t.Fatalf("a second state change asked for %d frames in total, want 2", len(asked))
	}
}

// The integration tests in this package were written against the App-level
// document helpers that existed before the note pane became the owner of
// document identity and persistence. Production code now reaches that state
// through noteEditor() and the settings host. These helpers keep the tests'
// original vocabulary (load a source, ask whether it is dirty, name the open
// document) while routing every call through the current owners, so the
// assertions still exercise the shipped seams.

// loadDoc replaces the active document's source, keeping the path the test
// selected, and marks the result clean.
func (a *App) loadDoc(src string) {
	commands := a.noteEditor()
	if a == nil || commands == nil {
		return
	}
	_ = commands.Open(document.NewRecord(a.documentPath(), src, document.RevisionOf(src)), 0)
	a.home.visible = false
	a.invalidate()
}

// openPathNow is the synchronous open the tests use: it routes through the
// same pane opener as workspace navigation.
func (a *App) openPathNow(path string) { a.requestOpen(path) }

// applyOpen puts a path and source into the active pane without reading disk,
// as the old test seam did before a workspace switch.
func (a *App) applyOpen(path, src string) {
	commands := a.noteEditor()
	if a == nil || commands == nil {
		return
	}
	_ = commands.Open(document.NewRecord(path, src, document.RevisionOf(src)), 0)
	a.home.visible = false
	a.sidebar.selectedPath = path
	a.invalidate()
}

// setDocumentPathForTest selects the document identity without touching the
// filesystem, matching the old test-only setter.
func setDocumentPathForTest(a *App, path string) {
	commands := a.noteEditor()
	if a == nil || commands == nil {
		return
	}
	_ = commands.Relocate(document.NewRecord(path, commands.Source(), document.RevisionOf(commands.Source())))
}

func (a *App) documentDirty() bool { return a.documentSnapshot().Dirty }

// docPath is the vault-relative display path of the open document; an image
// document owns the title while it is open.
func (a *App) docPath() string {
	if a == nil {
		return ""
	}
	path := a.documentPath()
	if a.imageDocumentOpen() {
		path = a.imageDocumentPath()
	}
	if path == "" {
		return ""
	}
	if a.root != "" {
		if rel, err := filepath.Rel(a.root, path); err == nil && rel != ".." && !filepath.IsAbs(rel) && !hasParentPrefix(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return path
}

// displayName is the open document's title: the image's file name while an
// image document is open, otherwise the text document's file name.
func (a *App) displayName() string {
	if a == nil {
		return ""
	}
	if a.imageDocumentOpen() {
		return filepath.Base(a.imageDocumentPath())
	}
	if path := a.documentPath(); path != "" {
		return filepath.Base(path)
	}
	return ""
}

// children projects one vault directory the way the file tree does: hidden
// entries and non-image binaries are omitted, directories come first.
func (a *App) children(dir string) []string {
	if a == nil || a.workspace.vault == nil {
		return nil
	}
	return explorer.ProjectChildren(dir, a.catalogChildren(dir), doctypes.IsVisibleWorkspacePath)
}

// newAppWithDocumentPorts builds the headless app with the document store an
// untitled note needs in order to save through the dialog. The store is
// injected at construction so the initial pane owns it.
func newAppWithDocumentPorts(t *testing.T) *App {
	t.Helper()
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	a.home.visible = false
	return a
}

// reconcileExternalNote applies a snapshot the filesystem watcher observed.
// The application document workflow owns the revision policy and the
// defer/merge/conflict outcome.
func (a *App) reconcileExternalNote(note document.Record) {
	if a == nil || a.noteEditor() == nil || note.Path == "" {
		return
	}
	_, _ = a.documentWorkflows().ReconcileExternal(note)
}

func hasParentPrefix(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// closeVaultSessionNow detaches the active vault session the way a workspace
// switch does.
func (a *App) closeVaultSessionNow() {
	if a == nil || a.workspace.vault == nil {
		return
	}
	old := a.workspace.vault
	a.workspace.vault = nil
	a.workspace.vaultSnapshot = applicationvault.SessionSnapshot{}
	a.storage.directoryCatalog.CloseSession(old)
	_ = old.Close()
}

// focusPanel routes keyboard ownership to one window panel.
func (a *App) focusPanel(panel commands.PanelID) {
	if a == nil {
		return
	}
	a.features.focusedPanel = panel
}

func (a *App) loadEditorSettings() config.EditorSettings {
	if a.storage.config == nil {
		return config.DefaultEditorSettings()
	}
	settings, err := a.storage.config.LoadEditorSettings()
	if err != nil {
		return config.DefaultEditorSettings()
	}
	return config.NormalizeEditorSettings(settings)
}

func (a *App) loadNativePreferences() config.Preferences {
	if a.storage.config == nil {
		return config.DefaultPreferences()
	}
	preferences, err := a.storage.config.LoadPreferences()
	if err != nil {
		return config.DefaultPreferences()
	}
	return config.NormalizePreferences(preferences)
}

// applyNativePreferences re-reads persisted preferences into the settings
// host, which projects them to the shell and the active note.
func (a *App) applyNativePreferences(config.Preferences) {
	if a == nil || a.features.settings == nil {
		return
	}
	_ = a.features.settings.Load()
}

func (a *App) setEditorKeymap(keymap string) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.KeymapChanged, Text: keymap})
	// The settings host persists the choice and asks the editor to adopt it;
	// tests that continue on the same frame set it on the live modal port too.
	if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
		commands.ModalCommands().SetKeymap(keymap)
	}
}

func (a *App) setSmartTypography(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.SmartTypographyChanged, Enabled: enabled})
}

func (a *App) setVimBlockWalk(walk string) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.VimBlockWalkChanged, Text: walk})
}

func (a *App) setHeadingMarkerReveal(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.HeadingMarkerRevealChanged, Enabled: enabled})
}

func (a *App) setCursorFade(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.CursorFadeChanged, Enabled: enabled})
}

func (a *App) setSmoothCursor(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.SmoothCursorChanged, Enabled: enabled})
}

func (a *App) setHideMouseCursor(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.HideMouseCursorChanged, Enabled: enabled})
}

func (a *App) setSearchMatchPulse(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.SearchMatchPulseChanged, Enabled: enabled})
}

func (a *App) setVimYankFlash(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.VimYankFlashChanged, Enabled: enabled})
}

func (a *App) setThemeMode(theme settings.ThemeMode) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.ThemeChanged, Theme: theme})
}

func (a *App) setAIEnabled(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.AssistantEnabledChanged, Enabled: enabled})
}

func (a *App) themeMode() settings.ThemeMode {
	return a.features.settings.Runtime().Appearance.Theme
}

func (a *App) accentID() string {
	return a.features.settings.Runtime().Appearance.AccentID
}

func (a *App) dark() bool {
	return a.features.settings.Runtime().Appearance.Theme == settings.ThemeDark
}

func (a *App) aiEnabled() bool { return a.features.settings.Runtime().AIEnabled }

func (a *App) setHeaderFade(enabled bool) {
	a.features.settings.Dispatch(settings.Action{Kind: settings.HeaderFadeChanged, Enabled: enabled})
}

func (a *App) headerFade() bool { return a.features.settings.Runtime().Appearance.HeaderFade }

func (a *App) smoothPageJumps() bool { return a.features.settings.Runtime().Appearance.SmoothPageJumps }

// smartTypography reports the editor's effective preference: an unset value
// means enabled, which the settings host projects as DisableSmartTypography.
func (a *App) smartTypography() bool { return !a.editorOptions().DisableSmartTypography }

func (a *App) cursorFade() bool { return a.features.settings.Runtime().Editor.CursorFade }

func (a *App) smoothCursor() bool { return a.features.settings.Runtime().Editor.SmoothCursor }

func (a *App) hideMouseCursor() bool {
	return a.features.settings.Runtime().Editor.HideMouseCursor
}

func (a *App) vimBlockWalk() string {
	return a.features.settings.Runtime().Editor.VimBlockWalk
}

func (a *App) headingMarkerReveal() bool {
	return a.features.settings.Runtime().Editor.HeadingMarkerReveal
}

func (a *App) searchMatchPulse() bool {
	return a.features.settings.Runtime().Editor.SearchMatchPulse
}

func (a *App) vimYankFlash() bool {
	return a.features.settings.Runtime().Editor.VimYankFlash
}

const (
	themeSystem = settings.ThemeSystem
	themeLight  = settings.ThemeLight
	themeDark   = settings.ThemeDark
)

// TestSidebarGesturePersistsOnceAndRestoresAsDefault is the persistence half:
// one completed drag writes the width the window settled on, and the next
// window opens at it. A second window built beside the first keeps its own
// live state.
func TestSidebarGesturePersistsOnceAndRestoresAsDefault(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	store := platform.NewConfigStore()
	newApp := func() *App {
		return NewWithDependencies(Dependencies{
			Configuration:             store,
			AssistantSettingsLocation: store.AssistantSettingsLocation(),
		})
	}
	a := newApp()
	other := newApp()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	start := a.sidebarState(nil).Width
	if start != 264 {
		t.Fatalf("opening width = %v, want the 1200 window's 264", start)
	}
	otherWidth := other.sidebarState(nil).Width
	edge, ok := tt.Find("调整面板宽度")
	if !ok {
		t.Fatal("sidebar divider is missing")
	}
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: x + 40, Y: y})
	tt.Frame()
	tt.Release(ui.Point{X: x + 40, Y: y})
	tt.Frame()
	if got := a.sidebarState(nil).Width; got != start+40 {
		t.Fatalf("dragged width = %v, want %v", got, start+40)
	}
	if got := other.sidebarState(nil).Width; got != otherWidth {
		t.Fatalf("resizing one window changed another: %v -> %v", otherWidth, got)
	}
	prefs, err := store.LoadPreferences()
	if err != nil {
		t.Fatal(err)
	}
	if !prefs.SidebarOpen || prefs.SidebarWidth != float64(start+40) {
		t.Fatalf("persisted sidebar = open %v width %v, want open at %v", prefs.SidebarOpen, prefs.SidebarWidth, start+40)
	}

	// A window built after the gesture opens at the persisted width, not at
	// the window share.
	restored := newApp()
	ui.NewTester(restored.View, 1200, 800).Frame()
	if got := restored.sidebarState(nil).Width; got != start+40 {
		t.Fatalf("restored window width = %v, want %v", got, start+40)
	}
}
