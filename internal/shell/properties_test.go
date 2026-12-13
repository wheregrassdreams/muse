package shell

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPropertiesInspectorKeepsFileSidebarAndSource(t *testing.T) {
	a := newConfigTestApp()
	setDocumentPathForTest(a, "/tmp/filename-title.md")
	src := "---\ntags: [work, 回归]\nstatus: draft\ncustom: keep\n---\n# Body\n"
	a.loadDoc(src)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	beforePanel, beforeOpen := a.panelState.panel, a.panelState.panelOpen
	// The floating card reveals its header only while the pointer is over the
	// top strip, so park it there before clicking Info.
	if ed, ok := tt.Find("文档"); ok {
		tt.MoveTo(ui.Point{X: ed.X + ed.W/2, Y: ed.Y + 6})
		tt.Frame()
	}
	if err := tt.Click("信息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.features.properties.IsOpen() {
		t.Fatal("Info did not open right property sidebar")
	}
	if a.panelState.panel != beforePanel || a.panelState.panelOpen != beforeOpen {
		t.Fatal("opening properties replaced the left file sidebar")
	}
	if a.noteEditor().Source() != src {
		t.Fatal("opening properties rewrote Markdown")
	}
	if document.DocumentTitle(src, a.documentPath()) != "Body" {
		t.Fatal("canonical H1 title was not selected")
	}
}

func TestPropertyTitleOverrideUndoAndUserFields(t *testing.T) {
	a := newConfigTestApp()
	setDocumentPathForTest(a, "/tmp/default-name.md")
	src := "---\ntags: [one]\npath: custom-user-value\n---\nbody text\n"
	a.loadDoc(src)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	caret := a.noteEditor().NavigationCommands().Caret()
	if err := a.features.properties.SetProperty("title", "Manual title"); err != nil {
		t.Fatal(err)
	}
	if document.DocumentTitle(a.noteEditor().Source(), a.documentPath()) != "default-name" || a.documentPath() != "/tmp/default-name.md" {
		t.Fatal("legacy YAML title incorrectly overrode the canonical title")
	}
	if !a.noteEditor().Undo() || a.noteEditor().Source() != src || a.noteEditor().NavigationCommands().Caret() != caret {
		t.Fatal("property edit did not undo with original body caret")
	}
	if err := a.features.properties.SetProperty("path", "new user value"); err != nil {
		t.Fatal("user YAML property incorrectly treated as system metadata", err)
	}
	if err := a.features.properties.SetProperty("title", "Override"); err != nil {
		t.Fatal(err)
	}
	if err := a.features.properties.DeleteProperty("title"); err != nil {
		t.Fatal(err)
	}
	if document.DocumentTitle(a.noteEditor().Source(), a.documentPath()) != "default-name" {
		t.Fatal("removing title did not restore filename fallback")
	}
}

func TestPropertySummaryEditsInPlaceAndCanCancel(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := New()
	root := t.TempDir()
	const src = "---\nstatus: draft\ntags: [one]\n---\nBody\n"
	notePath := filepath.Join(root, "Filename.md")
	if err := os.WriteFile(notePath, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	tt := ui.NewTester(a.View, 1200, 800)
	a.setWorkspace(root)
	a.openPathNow(notePath)
	waitDocument(t, tt, func() bool { return a.workspace.vaultSnapshot.Ready && a.documentSource() == src })
	tt.Frame()
	tt.Frame()
	// The compact document header shows tags and the properties the reader
	// pinned, not every frontmatter field; status joins it once pinned.
	if tt.HasText("编辑属性 status") {
		t.Fatal("status starts in the summary; the header shows tags and pinned fields")
	}
	if !tt.HasText("编辑属性 tags") {
		t.Fatalf("tags missing from the summary: %q", tt.Texts())
	}
	a.features.properties.Dispatch(propertypanel.Action{Kind: propertypanel.TogglePinned, FieldKey: "status"})
	tt.Frame()
	if err := tt.Click("编辑属性 status"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.features.properties.IsOpen() {
		t.Fatal("summary edit opened full form")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("done")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	properties := document.InspectProperties(a.noteEditor().Source()).Properties
	status, ok := properties.Get("status")
	if !ok || status.Text != "done" {
		t.Fatalf("inline edit not saved: %q", a.noteEditor().Source())
	}
	saved := a.noteEditor().Source()
	if err := tt.Click("编辑属性 status"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Cancelled")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.features.properties.EditingKey() != "" || a.noteEditor().Source() != saved {
		t.Fatalf("Escape did not cancel metadata editing: key=%q source=%q want=%q", a.features.properties.EditingKey(), a.noteEditor().Source(), saved)
	}
}

func TestDocumentUsesBodyH1AndPreservesLegacyTitle(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	setDocumentPathForTest(a, "/tmp/Filename.md")
	const src = "---\ntitle: Legacy metadata title\ntags: [one]\n---\n# Body H1\n\nBody\n"
	a.loadDoc(src)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	if tt.HasText("Legacy metadata title") {
		t.Fatal("page still renders a second title outside the body H1")
	}
	if err := tt.Click("编辑文档标题"); err == nil {
		t.Fatal("dedicated title editing is still available")
	}
	if got := a.noteEditor().NavigationCommands().Headings(); len(got) != 1 || got[0].Text != "Body H1" {
		t.Fatalf("body H1 was changed: %+v", got)
	}
	a.features.properties.Open()
	// The sheet slides in the panel's own way, so the clock moves past the
	// motion before the tree is read.
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if tt.HasText("Legacy metadata title") || !tt.HasText(i18n.PropertyTypeFieldLabel()) || !tt.HasText(i18n.PropertyDefaultNoteType()) {
		t.Fatalf("inspector has a legacy title or lacks the localized default Type: %q", tt.Texts())
	}
	if a.noteEditor().Source() != src {
		t.Fatal("hiding title UI changed existing YAML or body")
	}
	runtimeShot(t, tt, "page-h1-without-title-field")
}

func TestPropertyDisplayPreferencesPersistOutsideMarkdown(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	setDocumentPathForTest(a, "/tmp/preferences-note.md")
	src := "---\ntags: [one]\nstatus: draft\n---\nBody\n"
	a.loadDoc(src)
	a.features.properties.Dispatch(propertypanel.Action{Kind: propertypanel.ToggleHidden, FieldKey: "tags"})
	a.features.properties.MoveProperty("status", -1)
	if a.noteEditor().Source() != src {
		t.Fatal("display preferences changed YAML")
	}
	b := newConfigTestApp()
	setDocumentPathForTest(b, a.documentPath())
	b.loadDoc(src)
	properties := document.InspectProperties(b.noteEditor().Source()).Properties
	if !b.features.properties.Preference("tags").Hidden {
		t.Fatal("hidden preference not restored on document open")
	}
	preferences := make(map[string]propertypanel.PropertyPreference)
	for key, preference := range b.features.properties.Preferences() {
		preferences[key] = propertypanel.PropertyPreference{Pinned: preference.Pinned, Hidden: preference.Hidden, Order: preference.Order}
	}
	projection := propertypanel.ProjectProperties(properties, preferences)
	if len(projection.Ordered) < 2 || projection.Ordered[0].Key != "status" {
		t.Fatalf("order was not restored: %+v", projection.Ordered)
	}
}

func TestPropertyYAMLSourceCannotOverwriteBody(t *testing.T) {
	a := newConfigTestApp()
	setDocumentPathForTest(a, "/tmp/source.md")
	a.loadDoc("---\ntitle: Old\n---\n# Keep body\n")
	if err := a.features.properties.ApplyYAMLSource("---\ntitle: New\n---"); err != nil {
		t.Fatal(err)
	}
	want := "---\ntitle: New\n---\n# Keep body\n"
	if a.noteEditor().Source() != want {
		t.Fatalf("YAML source merged incorrectly: %q", a.noteEditor().Source())
	}
	if err := a.features.properties.ApplyYAMLSource("---\ntitle: Bad\n---\nreplacing body"); err == nil {
		t.Fatal("source form accepted body content")
	}
	if a.noteEditor().Source() != want {
		t.Fatal("rejected YAML source changed document")
	}
}

func TestPropertyBacklinksUseSharedSourceProjection(t *testing.T) {
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{
		"Source.md": "first [[note]] and later [[note]]",
	})
	a.features.properties.Open()
	// The sheet slides in the panel's own way, so the clock moves past the
	// motion before the tree is read or clicked in.
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()

	sources := a.currentBacklinkSources()
	if len(sources) != 1 {
		t.Fatalf("source projection has %d rows, want 1: %+v", len(sources), sources)
	}
	if got := sources[0]; got.Source != "Source.md" || got.Count != 2 || got.Start <= 0 {
		t.Fatalf("unexpected grouped source: %+v", got)
	}
	// The count is its own quiet number in the row (§10), not a suffix baked
	// into the name, so both strings are on the card.
	if !tt.HasText("Source") || !tt.HasText("（2 处）") {
		t.Fatalf("property backlinks card did not display grouped count: %q", tt.Texts())
	}
	targetPath := a.documentPath()
	if err := tt.Click("属性反向链接：Source.md"); err != nil {
		t.Fatalf("click grouped property backlink: %v", err)
	}
	if filepath.Clean(a.documentPath()) != filepath.Join(a.root, "Source.md") || a.indexedOffset != sources[0].Start {
		t.Fatalf("grouped backlink did not navigate to first link: path=%q offset=%d want path=%q offset=%d", a.documentPath(), a.indexedOffset, filepath.Join(a.root, "Source.md"), sources[0].Start)
	}
	// Keep the original target selected while checking live index updates below.
	setDocumentPathForTest(a, targetPath)
	a.features.properties.Open()
	tt.Frame()

	if err := a.workspace.vault.ApplyActiveDocument(filepath.Join(a.root, "Source.md"), "link changed to [[another-note]]"); err != nil {
		t.Fatal(err)
	}
	a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	tt.Frame()
	if got := a.currentBacklinkSources(); len(got) != 0 {
		t.Fatalf("property projection retained stale links after target changed: %+v", got)
	}
	if !tt.HasText("无数值") {
		t.Fatalf("empty backlinks state was not rendered after index update: %q", tt.Texts())
	}

	if err := a.workspace.vault.ApplyActiveDocument(filepath.Join(a.root, "Source.md"), "[[note]]"); err != nil {
		t.Fatal(err)
	}
	a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
	tt.Frame()
	if got := a.currentBacklinkSources(); len(got) != 1 || got[0].Count != 1 {
		t.Fatalf("property projection did not reflect changed link count: %+v", got)
	}
	if tt.HasText("（2 处）") {
		t.Fatalf("property card retained stale grouped count after index update: %q", tt.Texts())
	}
}

const referencePage = "---\ntitle: Legacy title kept in YAML\ntype: Note\ntags: [图形学]\ncreated: 2026-06-22T23:58:00+08:00\nmodified: 2026-11-12T11:05:00+08:00\ncreated_by: Zane\nlinks: internal-data\n---\n" +
	"# Bresenham 算法推导：从连续直线到离散像素\n\n" +
	"## 公式推导速览\n\n对于直线 $l$：\n\n$$\ny = kx + b\n$$\n\n" +
	"定义 $F(x,y)$，这个函数可以判断点 $(x,y)$ 在直线上还是直线的上方或下方。\n\n" +
	"$$\nF(x,y) = \\Delta y \\cdot x - \\Delta x \\cdot y + c\n$$\n\n" +
	"定义下一个位置的中点 $M_i = (x_i + 1, y_i + \\frac{1}{2})$，代入函数得 $F(M_i)$。\n"

func TestReferencePageLayoutAndHiddenProperties(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("TARN_CONFIG_DIR", t.TempDir())
			a := New()
			root := t.TempDir()
			notePath := filepath.Join(root, "Bresenham.md")
			if err := os.WriteFile(notePath, []byte(referencePage), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "Source.md"), []byte("# Inbound\n\n[[Bresenham]]\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			configureVaultPorts(t, a)
			withDocumentPorts(t, a)
			a.panelState.flat = true
			a.setThemeMode(themeLight)
			if dark {
				a.setThemeMode(themeDark)
			}
			tt := ui.NewTester(a.View, 1600, 1000)
			a.setWorkspace(root)
			a.openPathNow(notePath)
			// Switching a vault opens the Files panel; close it so the sidebar's
			// "最近打开" collection row cannot be mistaken for the inspector's
			// last-opened property below.
			a.panelState.panelOpen, a.panelState.panelW = false, 0
			waitDocument(t, tt, func() bool { return a.workspace.vaultSnapshot.Ready && a.documentSource() == referencePage })
			a.features.properties.Open()
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			for _, value := range []string{i18n.PropertyTitle(), i18n.PropertyTypeFieldLabel(), i18n.PropertyDefaultNoteType(), i18n.PropertyViewBacklinks(), i18n.PropertyTagsFieldLabel(), "图形学", i18n.PropertyCreationDate()} {
				if !tt.HasText(value) {
					t.Errorf("page inspector lost %q", value)
				}
			}
			if tt.HasText("Object type") || tt.HasText("Legacy title kept") || tt.HasText("created_by") || tt.HasText("internal-data") {
				t.Fatal("page exposed retired title or omitted reference properties")
			}
			if tt.HasText(i18n.PropertyModifiedDate()) || tt.HasText(i18n.PropertyLastOpenedDate()) {
				t.Fatal("secondary properties should start collapsed")
			}
			runtimeShot(t, tt, "reference-page-"+name)
			a.features.properties.Dispatch(propertypanel.Action{Kind: propertypanel.ToggleHiddenSection})
			tt.Frame()
			if !tt.HasText(i18n.PropertyModifiedDate()) || !tt.HasText(i18n.PropertyLastOpenedDate()) {
				t.Fatal("expanded section did not expose real document timestamps")
			}
			runtimeShot(t, tt, "reference-properties-expanded-"+name)
			if a.noteEditor().Source() != referencePage {
				t.Fatal("inspector styling or expanding hidden fields rewrote Markdown")
			}
		})
	}
}

func TestReferenceInspectorTypeEditPreservesBodyAndUndo(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := New()
	setDocumentPathForTest(a, "/tmp/note.md")
	const src = "# Actual H1\n\nBody text.\n"
	a.loadDoc(src)
	a.features.properties.Open()
	tt := ui.NewTester(a.View, 1200, 800)
	// The sheet slides in the panel's own way, so the clock moves past the
	// motion before the header is clicked in.
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("编辑类型"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Article")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	properties := document.InspectProperties(a.noteEditor().Source()).Properties
	typeProperty, ok := properties.Get("type")
	if !ok || strings.TrimSpace(typeProperty.Text) != "Article" || !strings.HasSuffix(a.noteEditor().Source(), src) {
		t.Fatalf("type edit damaged document: %q", a.noteEditor().Source())
	}
	if !a.noteEditor().Undo() || a.noteEditor().Source() != src {
		t.Fatal("type edit did not undo as one native operation")
	}
}
