package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/events"
	"github.com/wheregrassdreams/tarn/i18n"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	explorer "github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"github.com/wheregrassdreams/tarn/internal/shell/features/settings"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	"github.com/wheregrassdreams/tarn/platform"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// clickSource clicks the editor at the start of the first occurrence of
// needle in the document, as the user clicks the rendered text there.
func clickSource(t *testing.T, a *App, tt *ui.Tester, needle string) {
	t.Helper()
	off := strings.Index(a.documentSource(), needle)
	if off < 0 {
		t.Fatalf("%q not in the document %q", needle, a.documentSource())
	}
	tt.Frame()
	x, y, ok := a.noteEditor().NavigationCommands().WindowPoint(off)
	if !ok {
		t.Fatalf("no position for %q", needle)
	}
	tt.ClickAt(ui.Point{X: x + 2, Y: y})
	tt.Frame()
}

func TestClickingTextDoesNotDirty(t *testing.T) {
	a := New()
	a.loadDoc("# 标题\n\n正文\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n")
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	clickSource(t, a, tt, "正文")
	clickSource(t, a, tt, "标题")
	clickSource(t, a, tt, "1 |")
	if a.documentDirty() {
		t.Fatal("clicking the document marked it dirty")
	}
}

func TestTypingDirties(t *testing.T) {
	a := New()
	a.loadDoc("# 标题\n\n正文\n")
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	clickSource(t, a, tt, "正文")
	tt.Key(0, ui.KeyEnd)
	tt.Type("！")
	tt.Frame()
	if !a.documentDirty() {
		t.Fatal("typing did not mark the document dirty")
	}
	if a.documentSource() != "# 标题\n\n正文！\n" {
		t.Fatalf("source = %q", a.documentSource())
	}
}

type countingDocumentRepository struct {
	document.Repository
	saves atomic.Int32
}

func (r *countingDocumentRepository) Save(path, source string, expected document.Revision) (document.Revision, error) {
	r.saves.Add(1)
	return r.Repository.Save(path, source, expected)
}

func TestAutosavePersistsEditAndTimestampInOneWrite(t *testing.T) {
	a, tester, path := runtimeFixture(t)
	repository := &countingDocumentRepository{Repository: a.documents.repository}
	a.setDependencies(Dependencies{Documents: repository, Recovery: a.documents.recovery, History: a.documents.history})
	// Reopen so the active pane is created from the repository being counted.
	a.openPathNow(path)
	if err := a.noteEditor().ReplaceUser("one edit"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tester, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero() && state.MetadataDue.IsZero() && !a.noteEditor().Snapshot().Dirty
	})
	if got := repository.saves.Load(); got != 1 {
		t.Fatalf("durable save count = %d, want exactly one", got)
	}
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "updated_at:") || !strings.HasSuffix(string(source), "\n\none edit") {
		t.Fatalf("saved source does not contain the edit and its timestamp: %q", source)
	}
}

type blockingInternalSaveRepository struct {
	document.Repository
	path    string
	entered chan string
	release chan struct{}
	once    sync.Once
	unlock  sync.Once
}

func (r *blockingInternalSaveRepository) unblock() { r.unlock.Do(func() { close(r.release) }) }

func (r *blockingInternalSaveRepository) Save(path, source string, expected document.Revision) (document.Revision, error) {
	revision, err := r.Repository.Save(path, source, expected)
	if err == nil && path == r.path {
		r.once.Do(func() {
			r.entered <- source
			<-r.release
		})
	}
	return revision, err
}

func TestInternalSaveWatcherAcknowledgesInFlightRevisionWhileBufferContinues(t *testing.T) {
	a, tester, path := runtimeFixture(t)
	dispatcher := events.New[document.DocumentSaved]()
	saved := make(chan document.DocumentSaved, 2)
	dispatcher.Subscribe(func(event document.DocumentSaved) { saved <- event })
	a.documents.events = dispatcher
	baseRepository := a.documents.repository
	blocking := &blockingInternalSaveRepository{
		Repository: baseRepository,
		path:       path,
		entered:    make(chan string, 1),
		release:    make(chan struct{}),
	}
	a.setDependencies(Dependencies{Documents: blocking, Recovery: a.documents.recovery, History: a.documents.history})
	// Reopen so the active pane publishes through the dispatcher and saves
	// through the blocking repository.
	a.openPathNow(path)
	t.Cleanup(blocking.unblock)

	beforeIndexRevision := a.workspace.vaultSnapshot.IndexRevision
	if err := a.noteEditor().ReplaceUser("first internal edit"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	tester.Frame() // Applies the managed timestamp system edit.
	tester.Frame() // Claims and starts the autosave.

	var inFlight string
	select {
	case inFlight = <-blocking.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("autosave did not reach the durable repository")
	}
	if !strings.Contains(inFlight, "updated_at:") || !strings.HasSuffix(inFlight, "first internal edit") {
		t.Fatalf("in-flight save omitted system metadata or user edit: %q", inFlight)
	}
	if !a.noteEditor().PersistenceState().IsSaving() {
		t.Fatal("save was not held in flight")
	}

	// Continue typing after the durable write has landed but before the save
	// result is delivered. The filesystem invalidation now describes Muse's own
	// in-flight revision, not an external edit to the newer buffer.
	if err := a.noteEditor().ReplaceUser("second internal edit"); err != nil {
		t.Fatal(err)
	}
	// A watcher snapshot can be stale by the time its event is reconciled.
	// Hold one such observation behind the active save and verify completion
	// accepts the write, drains the invalidation, then rereads the repository.
	a.reconcileExternalNote(document.NewRecord(path, "stale watcher snapshot", document.RevisionOf("stale watcher snapshot")))
	if a.noteEditor().PersistenceState().Deferred == nil {
		t.Fatal("non-matching watcher snapshot was not deferred during the in-flight save")
	}
	a.notice("sentinel")
	waitDocument(t, tester, func() bool {
		indexed, ok := a.workspace.vault.Document("note.md")
		return ok && indexed.Source == inFlight && a.workspace.vaultSnapshot.IndexRevision != beforeIndexRevision
	})
	if a.noteEditor().PersistenceState().ConflictPath != "" || a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatalf("Muse's in-flight save was surfaced as an external conflict: state=%+v", a.noteEditor().PersistenceState())
	}
	if a.statusLine.text != "sentinel" {
		t.Fatalf("Muse's in-flight save emitted an external-change notice: %q", a.statusLine.text)
	}

	blocking.unblock()
	var event document.DocumentSaved
	select {
	case event = <-saved:
	case <-time.After(3 * time.Second):
		t.Fatal("internal save did not publish DocumentSaved")
	}
	if event.Path != path || event.Revision != document.RevisionOf(inFlight) {
		t.Fatalf("DocumentSaved event=%+v, want path %q revision %q", event, path, document.RevisionOf(inFlight))
	}
	waitDocument(t, tester, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && !state.IsDeferring() && state.Revision == event.Revision && a.noteEditor().Source() == "second internal edit" && a.documentDirty()
	})
	if a.noteEditor().PersistenceState().ConflictPath != "" || a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatalf("completion of internal save opened a conflict: state=%+v", a.noteEditor().PersistenceState())
	}
}

func TestEditorHeaderPropertiesAvailability(t *testing.T) {
	for _, test := range []struct {
		name     string
		markdown bool
		want     bool
	}{
		{name: "markdown", markdown: true, want: true},
		{name: "unsupported document", markdown: false, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			panel := propertypanel.NewController(propertypanel.Ports{
				Project: func(map[string]propertypanel.FieldPreference) propertypanel.Projection {
					return propertypanel.Projection{Markdown: test.markdown}
				},
			})
			app := &App{features: featureHosts{properties: panel}}
			var model noteeditor.HeaderModel
			tester := ui.NewTester(func() {
				model = app.editorHeaderModel(false)
			}, 800, 600)
			tester.Frame()
			if model.Properties != test.want {
				t.Fatalf("Properties = %v, want %v", model.Properties, test.want)
			}
		})
	}
}

func TestFreshFixtureInitialCaretAlignsWithHeadingInAppView(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "vault-fixture")
	source, err := os.ReadFile(filepath.Join(fixture, "Home.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(source), "# Home") {
		t.Fatalf("Home fixture no longer starts with its heading: %q", source[:min(20, len(source))])
	}

	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	a, tt, path := runtimeFixtureAt(t, root, filepath.Join(root, "Home.md"))
	if got := a.documentPath(); got != path {
		t.Fatalf("active path = %q, want %q", got, path)
	}
	for range 2 {
		tt.Frame()
	}
	if !a.noteEditor().FocusCommands().Focused() {
		t.Fatal("opened workspace pane did not focus its document editor")
	}
	waitDocument(t, tt, func() bool { return a.noteEditor().MemorySnapshot().LoadedImageAssets > 0 })

	commands := a.noteEditor().NavigationCommands()
	caretOffset := commands.Caret()
	headingTextOffset := strings.Index(string(source), "Home")
	_, caretY, caretOK := commands.WindowPoint(caretOffset)
	_, headingY, headingOK := commands.WindowPoint(headingTextOffset)
	if !caretOK || !headingOK {
		t.Fatalf("fresh app geometry missing: caret=%v heading=%v", caretOK, headingOK)
	}
	if delta := caretY - headingY; delta < -1 || delta > 1 {
		t.Fatalf("fresh fixture caret y=%.1f is %.1f DIPs from first heading text y=%.1f; want same line", caretY, delta, headingY)
	}
}

func TestEditorOptionsResolveWikiLinksFromCurrentVaultContext(t *testing.T) {
	root := t.TempDir()
	for path, text := range map[string]string{
		"one/current.md": "# Local",
		"one/target.md":  "# Target",
		"two/current.md": "# Other",
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, _ := runtimeFixtureAt(t, root, filepath.Join(root, "one/current.md"))
	waitDocument(t, tt, func() bool { return a.workspace.vaultSnapshot.Ready })
	opts := a.editorOptions()
	if got := opts.LinkResolver.TargetState(opts.CurrentPath, "target"); got != inlineui.LinkTargetValid {
		t.Fatalf("target state=%v", got)
	}
	if got := opts.LinkResolver.TargetState(opts.CurrentPath, "missing"); got != inlineui.LinkTargetInvalid {
		t.Fatalf("missing target state=%v", got)
	}
	if got := opts.LinkResolver.TargetState(opts.CurrentPath, "#Local"); got != inlineui.LinkTargetValid {
		t.Fatalf("local heading state=%v", got)
	}
	firstContext, revision := opts.LinkContext, opts.LinkRevision

	setDocumentPathForTest(a, filepath.Join(root, "two/current.md"))
	opts = a.editorOptions()
	if opts.LinkContext == firstContext || opts.LinkRevision != revision {
		t.Fatalf("document context changed incorrectly: %+v", opts)
	}
	if got := opts.LinkResolver.TargetState(opts.CurrentPath, "target"); got != inlineui.LinkTargetValid {
		t.Fatalf("vault-wide target state=%v", got)
	}
	if got := opts.LinkResolver.TargetState(opts.CurrentPath, "#Local"); got != inlineui.LinkTargetInvalid {
		t.Fatalf("second-document local heading state=%v", got)
	}

	if err := os.Remove(filepath.Join(root, "one/target.md")); err != nil {
		t.Fatal(err)
	}
	if err := a.workspace.vault.Refresh(filepath.Join(root, "one/target.md")); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("one/target.md")
		return !ok && a.workspace.vault.Snapshot().IndexRevision > revision
	})
	a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	opts = a.editorOptions()
	if opts.LinkRevision <= revision || opts.LinkResolver.TargetState(opts.CurrentPath, "target") != inlineui.LinkTargetInvalid {
		t.Fatalf("updated vault snapshot did not refresh link style: revision=%d state=%v", opts.LinkRevision, opts.LinkResolver.TargetState(opts.CurrentPath, "target"))
	}
}

func TestEditorOptionsKeepProductionCapabilitiesAndFrameInsets(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "note.md")
	target := filepath.Join(root, "target.md")
	for path, source := range map[string]string{note: "", target: "# Dropped"} {
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{
		Documents: store, Recovery: store, History: store,
		FileOperations:  vaultfileapp.NewFileOperations(platform.NewVaultFileSystem(func(string) error { return nil })),
		TemporaryImages: platform.NewTemporaryImageStoreAt(filepath.Join(t.TempDir(), "temporary-images")),
	})
	a.root = root
	a.requestOpen(note)
	if a.documentPath() != note {
		t.Fatalf("initial note path = %q, want %q", a.documentPath(), note)
	}
	tt := ui.NewTester(a.View, 1200, 800)
	t.Cleanup(func() { a.windowing.windows.CloseAll() })

	tt.SetTitleBar(ui.TitleBar{Height: 73})
	tt.Frame()
	opts := a.editorOptions()
	if opts.Placeholder != i18n.DocumentStartWriting() || opts.Label != i18n.DocumentDefaultLabel() || !opts.PreserveTypedLineBreaks {
		t.Fatalf("editor defaults = placeholder %q label %q preserve-breaks %v", opts.Placeholder, opts.Label, opts.PreserveTypedLineBreaks)
	}
	if got := a.noteEditor().PresentationCommands().Settings().TopInset; got != 0 {
		t.Fatalf("editor body top inset = %.1f, want 0: the shell main area owns the header", got)
	}
	if opts.SaveImage == nil || opts.OnDropFiles == nil || opts.OnVaultItemDragOver == nil {
		t.Fatalf("production editor callbacks missing: save=%v drop=%v drag-over=%v", opts.SaveImage != nil, opts.OnDropFiles != nil, opts.OnVaultItemDragOver != nil)
	}
	if opts.SourceFilter == nil || opts.FileKindResolver == nil || opts.SuggestionRanker == nil ||
		opts.WikiLinkProvider == nil || opts.LinkResolver == nil {
		t.Fatalf("editor domain ports missing: source=%v kind=%v ranker=%v wiki=%v link=%v",
			opts.SourceFilter != nil, opts.FileKindResolver != nil, opts.SuggestionRanker != nil,
			opts.WikiLinkProvider != nil, opts.LinkResolver != nil)
	}
	if got, want := opts.Text.CommonCopyAction(), i18n.CommonCopyAction(); got != want {
		t.Fatalf("editor Text provider = %q, want shell i18n %q", got, want)
	}
	imagePath, err := opts.SaveImage([]byte("image bytes"), ".png")
	if err != nil {
		t.Fatal(err)
	}
	imageFile := filepath.Join(root, filepath.FromSlash(imagePath))
	image, err := os.ReadFile(imageFile)
	if err != nil || string(image) != "image bytes" || !strings.HasPrefix(filepath.ToSlash(imagePath), "assets/") {
		t.Fatalf("saved editor image = %q, bytes=%q err=%v", imagePath, image, err)
	}
	opts.OnVaultItemDragOver()
	if got := a.features.fileTree.DragOperationDisplay().Kind; got != explorer.DragOperationInsertIntoEditor {
		t.Fatalf("tree drag-over operation = %v", got)
	}
	opts.OnDropFiles([]string{imageFile, target})
	if a.documentPath() != target {
		t.Fatalf("dropped editable document path = %q, want %q", a.documentPath(), target)
	}
	tt.Frame()

	temporaryRoot := filepath.Join(t.TempDir(), "temporary-images")
	temporaryApp := NewWithDependencies(Dependencies{TemporaryImages: platform.NewTemporaryImageStoreAt(temporaryRoot)})
	t.Cleanup(func() { temporaryApp.windowing.windows.CloseAll() })
	temporaryPath, err := temporaryApp.editorOptions().SaveImage([]byte("temporary"), ".png")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(temporaryPath) {
		t.Fatalf("unsaved editor image path = %q, want absolute temporary path", temporaryPath)
	}
	if data, err := os.ReadFile(filepath.FromSlash(temporaryPath)); err != nil || string(data) != "temporary" {
		t.Fatalf("temporary image bytes = %q, err=%v", data, err)
	}
}

// TestMouseWheelHomeFixtureImagesStayRendered follows the app-level path of
// opening Home.md and scrolling its editor with animated mouse-wheel events.
func TestMouseWheelHomeFixtureImagesStayRendered(t *testing.T) {
	a, tt, _ := runtimeFixtureCopy(t, "../../testdata/vault-fixture")
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	tt.Frame()
	runtimeShot(t, tt, "home-mouse-wheel-000-top")
	for i := 1; i <= 10; i++ {
		tt.Wheel(ui.Point{X: 900, Y: 420}, 0, 120, false, 0)
		tt.Advance(180 * time.Millisecond)
		tt.Frame()
		if i == 10 {
			runtimeShot(t, tt, "home-mouse-wheel-wiki-embeds")
			if ink := contentInkPixels(tt.Image()); ink < 20_000 {
				t.Fatalf("Home.md image content stayed blank after mouse wheel reached scroll %.1f: content ink pixels=%d", a.noteEditor().NavigationCommands().ScrollY(), ink)
			}
		}
	}
	if a.noteEditor().NavigationCommands().ScrollY() < 1200 {
		t.Fatalf("mouse wheel stopped before the Home.md attachment image: scroll=%v", a.noteEditor().NavigationCommands().ScrollY())
	}
}

func contentInkPixels(img image.Image) int {
	count := 0
	for y := 70; y < min(img.Bounds().Dy()-20, 780); y++ {
		for x := 300; x < min(img.Bounds().Dx()-20, 1180); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r < 56000 || g < 56000 || b < 56000 {
				count++
			}
		}
	}
	return count
}

func TestEditorKeymapPersists(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.noteEditor().ModalCommands().Keymap() != "default" {
		t.Fatal(a.noteEditor().ModalCommands().Keymap())
	}
	a.setEditorKeymap("vim")
	b := newConfigTestApp()
	if b.noteEditor().ModalCommands().Keymap() != "vim" {
		t.Fatalf("restored %q", b.noteEditor().ModalCommands().Keymap())
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("TARN_CONFIG_DIR"), "editor.json"), []byte(`{"keymap":"unknown"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := newConfigTestApp().noteEditor().ModalCommands().Keymap(); got != "default" {
		t.Fatal(got)
	}
}

func TestEditorKeymapSettingsUI(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("按键模式：Vim"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.noteEditor().ModalCommands().Keymap() != "vim" {
		t.Fatal(a.noteEditor().ModalCommands().Keymap())
	}
	if err := tt.Click("按键模式：默认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.noteEditor().ModalCommands().Keymap() != "default" {
		t.Fatal(a.noteEditor().ModalCommands().Keymap())
	}
}

func TestSourceRevealPreferenceIsInformational(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("源码展开偏好") || !tt.HasText("当前策略暂不支持自定义") {
		t.Fatal("settings page does not explain the current source reveal policy")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("TARN_CONFIG_DIR"), "editor.json")); !os.IsNotExist(err) {
		t.Fatalf("showing the informational row wrote editor settings: %v", err)
	}
}

func TestSmartTypographyDefaultsAndReload(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		want         bool
	}{
		{name: "missing file", want: true},
		{name: "legacy keymap", config: `{"keymap":"vim"}`, want: true},
		{name: "enabled", config: `{"keymap":"vim","smartTypography":true}`, want: true},
		{name: "disabled", config: `{"keymap":"vim","smartTypography":false}`, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TARN_CONFIG_DIR", t.TempDir())
			if tc.config != "" {
				if err := os.WriteFile(filepath.Join(os.Getenv("TARN_CONFIG_DIR"), "editor.json"), []byte(tc.config), 0600); err != nil {
					t.Fatal(err)
				}
			}
			a := newConfigTestApp()
			if a.smartTypography() != tc.want || a.noteEditor().PresentationCommands().Settings().DisableSmartTypography != !tc.want {
				t.Fatalf("smartTypography = %v, editor disabled = %v; want enabled %v", a.smartTypography(), a.noteEditor().PresentationCommands().Settings().DisableSmartTypography, tc.want)
			}
		})
	}
}

func TestSmartTypographyAndKeymapSaveTogether(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.setEditorKeymap("vim")
	a.setSmartTypography(false)
	b := newConfigTestApp()
	if b.smartTypography() || b.noteEditor().ModalCommands().Keymap() != "vim" {
		t.Fatalf("typography save restored enabled=%v keymap=%q", b.smartTypography(), b.noteEditor().ModalCommands().Keymap())
	}
	b.setEditorKeymap("helix")
	c := newConfigTestApp()
	if c.smartTypography() || !c.noteEditor().PresentationCommands().Settings().DisableSmartTypography || c.noteEditor().ModalCommands().Keymap() != "helix" {
		t.Fatalf("keymap save restored enabled=%v disabled=%v keymap=%q", c.smartTypography(), c.noteEditor().PresentationCommands().Settings().DisableSmartTypography, c.noteEditor().ModalCommands().Keymap())
	}
	c.setSmartTypography(true)
	d := newConfigTestApp()
	if !d.smartTypography() || d.noteEditor().PresentationCommands().Settings().DisableSmartTypography || d.noteEditor().ModalCommands().Keymap() != "helix" {
		t.Fatalf("re-enable restored enabled=%v disabled=%v keymap=%q", d.smartTypography(), d.noteEditor().PresentationCommands().Settings().DisableSmartTypography, d.noteEditor().ModalCommands().Keymap())
	}
}

func TestSmartTypographySettingsToggle(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.AppearanceSection)
	a.features.settings.SetScrollOffset(600)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("智能排版") {
		t.Fatal("missing smart typography setting")
	}
	for _, enabled := range []bool{false, true} {
		if err := tt.Click("智能排版开关"); err != nil {
			t.Fatal(err)
		}
		// The click updates the active editor without waiting for another frame.
		if a.smartTypography() != enabled || a.editorOptions().DisableSmartTypography != !enabled || a.noteEditor().PresentationCommands().Settings().DisableSmartTypography != !enabled {
			t.Fatalf("toggle: enabled=%v options disabled=%v editor disabled=%v; want enabled %v", a.smartTypography(), a.editorOptions().DisableSmartTypography, a.noteEditor().PresentationCommands().Settings().DisableSmartTypography, enabled)
		}
		saved := a.loadEditorSettings()
		if saved.SmartTypography == nil || *saved.SmartTypography != enabled {
			t.Fatalf("saved smartTypography = %v, want %v", saved.SmartTypography, enabled)
		}
		tt.Frame()
	}
}

func TestVimBlockWalkDefaultsToLinesAndPersists(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if got := a.vimBlockWalk(); got != settings.BlockWalkLines ||
		a.noteEditor().PresentationCommands().Settings().VimBlockWalk != settings.BlockWalkLines {
		t.Fatalf("block walk should default to virtual lines, got app=%q", got)
	}
	a.setVimBlockWalk(settings.BlockWalkOneStop)
	b := newConfigTestApp()
	if b.vimBlockWalk() != settings.BlockWalkOneStop ||
		b.noteEditor().PresentationCommands().Settings().VimBlockWalk != settings.BlockWalkOneStop {
		t.Fatalf("single-stop block walk was not restored: app=%q editor=%q",
			b.vimBlockWalk(), b.noteEditor().PresentationCommands().Settings().VimBlockWalk)
	}
	b.setVimBlockWalk(settings.BlockWalkLines)
	if c := newConfigTestApp(); c.vimBlockWalk() != settings.BlockWalkLines ||
		c.noteEditor().PresentationCommands().Settings().VimBlockWalk != settings.BlockWalkLines {
		t.Fatalf("virtual-line block walk was not restored: app=%q", c.vimBlockWalk())
	}
}

func TestHeadingMarkerRevealDefaultsOffAndPersists(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.headingMarkerReveal() || a.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("heading marker reveal preference should default off")
	}
	a.setHeadingMarkerReveal(true)
	b := newConfigTestApp()
	if !b.headingMarkerReveal() || !b.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("heading marker reveal preference was not restored")
	}
	b.setHeadingMarkerReveal(false)
	if c := newConfigTestApp(); c.headingMarkerReveal() || c.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("disabled heading marker reveal preference was not restored")
	}
}

func TestHeadingMarkerRevealSettingsToggleThroughEditorPage(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("标题标记按空格展开开关"); err != nil {
		t.Fatal(err)
	}
	if !a.headingMarkerReveal() || !a.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("settings toggle did not update editor heading reveal behavior")
	}
	if saved := a.loadEditorSettings(); saved.HeadingMarkerReveal == nil || !*saved.HeadingMarkerReveal {
		t.Fatal("settings toggle did not persist heading marker reveal behavior")
	}
}

func TestVimBlockWalkSettingsToggle(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	a.setEditorKeymap("vim")
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	for _, tc := range []struct{ label, want string }{
		{"单停靠 + 滑动", settings.BlockWalkOneStop},
		{"虚拟行", settings.BlockWalkLines},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		gotApp := a.vimBlockWalk()
		gotEditor := a.noteEditor().PresentationCommands().Settings().VimBlockWalk
		if gotApp != tc.want || gotEditor != tc.want {
			t.Fatalf("clicking %q left app=%q editor=%q, want %q", tc.label, gotApp, gotEditor, tc.want)
		}
		if saved := a.loadEditorSettings(); saved.VimBlockWalk != tc.want {
			t.Fatalf("saved vimBlockWalk = %q, want %q", saved.VimBlockWalk, tc.want)
		}
		tt.Frame()
	}
}

func TestCursorSettingsDefaultOffAndPersist(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.cursorFade() || a.smoothCursor() || a.hideMouseCursor() || a.cursor.hidden || a.editorOptions().CursorFade || a.editorOptions().SmoothCursor {
		t.Fatal("cursor effects should default off")
	}
	a.setCursorFade(true)
	a.setSmoothCursor(true)
	a.setHideMouseCursor(true)
	b := newConfigTestApp()
	if !b.cursorFade() || !b.smoothCursor() || !b.hideMouseCursor() || !b.editorOptions().CursorFade || !b.editorOptions().SmoothCursor {
		t.Fatal("cursor settings were not restored from settings")
	}
	b.setCursorFade(false)
	b.setSmoothCursor(false)
	b.setHideMouseCursor(false)
	c := newConfigTestApp()
	if c.cursorFade() || c.smoothCursor() || c.hideMouseCursor() || c.editorOptions().CursorFade || c.editorOptions().SmoothCursor {
		t.Fatal("disabled cursor settings were not restored")
	}
}

func TestSearchMatchPulseSettingDefaultAndPersist(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.searchMatchPulse() || a.editorOptions().SearchMatchPulse || a.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("search match pulse should default off")
	}
	a.setSearchMatchPulse(true)
	b := newConfigTestApp()
	if !b.searchMatchPulse() || !b.editorOptions().SearchMatchPulse || !b.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("search match pulse was not restored from settings")
	}
	if saved := a.loadEditorSettings(); saved.SearchMatchPulse == nil || !*saved.SearchMatchPulse {
		t.Fatal("search match pulse was not saved")
	}
	b.setSearchMatchPulse(false)
	if c := newConfigTestApp(); c.searchMatchPulse() || c.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("disabled search match pulse was not restored")
	}
}

func TestSearchMatchPulseSettingToggleThroughEditorPage(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索命中轻微动效开关"); err != nil {
		t.Fatal(err)
	}
	if !a.searchMatchPulse() || !a.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("settings toggle did not enable search match pulse")
	}
	if saved := a.loadEditorSettings(); saved.SearchMatchPulse == nil || !*saved.SearchMatchPulse {
		t.Fatal("settings toggle did not persist search match pulse")
	}
}

func TestVimYankFlashSettingDefaultAndPersist(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.vimYankFlash() || a.editorOptions().VimYankFlash || a.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("Vim yank flash should default off")
	}
	a.setEditorKeymap("vim")
	a.setVimYankFlash(true)
	b := newConfigTestApp()
	if !b.vimYankFlash() || !b.editorOptions().VimYankFlash || !b.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("Vim yank flash was not restored from settings")
	}
	if saved := a.loadEditorSettings(); saved.VimYankFlash == nil || !*saved.VimYankFlash {
		t.Fatal("Vim yank flash was not saved")
	}
	b.setVimYankFlash(false)
	if c := newConfigTestApp(); c.vimYankFlash() || c.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("disabled Vim yank flash was not restored")
	}
}

func TestVimYankFlashSettingsToggleAndVisibility(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	standard := ui.NewTester(a.View, 1200, 800)
	standard.Frame()
	if standard.HasText("Vim 复制选区闪显") {
		t.Fatal("Vim-only yank setting is visible in default keymap")
	}
	a.setEditorKeymap("vim")
	standard.Frame()
	// The Vim group sits at the top of the editor page, so the row is in the
	// viewport without scrolling; a fixed offset past the rewritten page used
	// to put it above the clip and the tester reported no visible area. Check
	// the row really has a box, then click it.
	rect, ok := standard.Find("Vim 复制选区闪显开关")
	if !ok || rect.W <= 0 || rect.H <= 0 {
		t.Fatalf("Vim yank flash toggle has no visible row: found=%v rect=%+v", ok, rect)
	}
	if err := standard.Click("Vim 复制选区闪显开关"); err != nil {
		t.Fatal(err)
	}
	if !a.vimYankFlash() || !a.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("Vim yank flash toggle did not update app and editor")
	}
}

func TestCursorSettingsToggleThroughEditorPage(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.setEditorKeymap("vim")
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	for _, tc := range []struct {
		label string
		set   func() bool
		opt   func() bool
	}{
		{"光标淡入淡出开关", func() bool { return a.cursorFade() }, func() bool { return a.noteEditor().PresentationCommands().Settings().CursorFade }},
		{"平滑光标开关", func() bool { return a.smoothCursor() }, func() bool { return a.noteEditor().PresentationCommands().Settings().SmoothCursor }},
		{i18n.SettingsHideMouseCursor(), func() bool { return a.hideMouseCursor() }, func() bool { return a.hideMouseCursor() }},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		if !tc.set() || !tc.opt() {
			t.Fatalf("%s did not update app and editor options", tc.label)
		}
		saved := a.loadEditorSettings()
		if (tc.label == "光标淡入淡出开关" && (saved.CursorFade == nil || !*saved.CursorFade)) ||
			(tc.label == "平滑光标开关" && (saved.SmoothCursor == nil || !*saved.SmoothCursor)) {
			t.Fatalf("%s was not persisted", tc.label)
		}
		if tc.label == i18n.SettingsHideMouseCursor() && (saved.HideMouseCursor == nil || !*saved.HideMouseCursor) {
			t.Fatalf("%s was not persisted", tc.label)
		}
		tt.Frame()
	}
}

func TestHideMouseCursorAfterTypingAndVimInputUntilIdle(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.setHideMouseCursor(true)
	tt := ui.NewTester(a.View, 1200, 800)
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.MoveTo(ui.Point{X: 700, Y: 400})
	tt.Type("x")
	if !a.cursor.hidden {
		t.Fatal("typing did not hide the mouse pointer")
	}
	if got := tt.Cursor(); got != s.CursorNone {
		t.Fatalf("native pointer cursor = %v after typing, want CursorNone", got)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.cursor.hidden || tt.Cursor() == s.CursorNone {
		t.Fatal("pointer was not restored after typing stopped")
	}
	a.setEditorKeymap("vim")
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.Key(0, ui.KeyJ)
	if !a.cursor.hidden {
		t.Fatal("Vim key operation did not hide the mouse pointer")
	}
	if got := tt.Cursor(); got != s.CursorNone {
		t.Fatalf("native pointer cursor = %v after Vim input, want CursorNone", got)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.cursor.hidden || tt.Cursor() == s.CursorNone {
		t.Fatal("pointer was not restored after Vim input stopped")
	}
}

func TestEditorSettingsHideModeSpecificRows(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetSection(settings.EditorSection)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if tt.HasText("块内导航") || tt.HasText("平滑光标") {
		t.Fatal("modal-only settings should be hidden in default keymap")
	}
	a.setEditorKeymap("helix")
	tt.Frame()
	if !tt.HasText("平滑光标") || tt.HasText("块内导航") {
		t.Fatal("Helix should show smooth cursor only")
	}
	a.setEditorKeymap("vim")
	tt.Frame()
	if !tt.HasText("平滑光标") || !tt.HasText("块内导航") {
		t.Fatal("Vim should show Vim and modal cursor settings")
	}
}

func TestEditorKeepsSingleSourceNewlineOnItsOwnVisualRow(t *testing.T) {
	const src = "这一行接着写，用来检查单换行在排版里是否成行。\n第二行。"
	a := New()
	a.loadDoc(src)
	if a.editorOptions().SoftBreaksAsSpaces {
		t.Fatal("editor options still fold single source newlines into spaces")
	}

	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	first := strings.Index(src, "这一行")
	second := strings.Index(src, "第二行")
	_, firstY, ok := a.noteEditor().NavigationCommands().WindowPoint(first)
	if !ok {
		t.Fatal("first line has no editor geometry")
	}
	_, secondY, ok := a.noteEditor().NavigationCommands().WindowPoint(second)
	if !ok {
		t.Fatal("second line has no editor geometry")
	}
	if secondY <= firstY {
		t.Fatalf("single source newline stayed on the first visual row: firstY=%.1f secondY=%.1f", firstY, secondY)
	}
}
