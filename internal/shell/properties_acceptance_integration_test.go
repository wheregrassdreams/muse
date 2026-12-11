package shell

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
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
		tt.Move(ed.X+ed.W/2, ed.Y+6)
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
