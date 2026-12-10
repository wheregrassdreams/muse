package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
)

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
