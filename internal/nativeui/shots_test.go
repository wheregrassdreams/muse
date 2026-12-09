package nativeui

// TestShots renders the app's real window in a handful of fixed states, so a
// change can be looked at beside the revision it came from instead of being
// argued about from the description. It is inert without TARN_SHOT_DIR, which
// keeps it out of every ordinary test run; the tool that sets it lives in
// tools/shots/shots.sh.
//
// Every scene uses the same 1400×900 window, the same synthetic note, the same
// throwaway vault and the same fixed theme, with reduced motion and the
// tester's clock standing still. Two runs of one revision on one machine write
// identical PNGs. They compare revisions on that machine; they do not
// reproduce a Windows window pixel for pixel, because Pango lays text out with
// the fonts this machine has.

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	propertypanel "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/properties"
	settingsui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/settings"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/platform"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
)

const (
	shotWidth  = 1400
	shotHeight = 900
	// shotScale renders at two device pixels per DIP so a small label is
	// readable in the sheet, not resampled up from one.
	shotScale = 2
)

// shotBackground puts a checkerboard behind the window. The material around
// the card is translucent, and a transparent PNG shows whatever the viewer's
// page is: the checker makes a see-through area a fact rather than a guess.
func shotBackground(img *image.RGBA) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(b)
	cell := 8 * shotScale
	dark, light := color.RGBA{0x3e, 0x3e, 0x3e, 0xff}, color.RGBA{0x4a, 0x4a, 0x4a, 0xff}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := light
			if ((x/cell)+(y/cell))%2 == 0 {
				c = dark
			}
			out.SetRGBA(x, y, c)
		}
	}
	draw.Draw(out, b, img, b.Min, draw.Over)
	return out
}

// shotDoc is long enough to scroll a line under the chrome band, and varied
// enough that headings, body text and a quote are all on screen at rest.
var shotDoc = "## 顶部模糊\n\n" +
	strings.Repeat("这是一行很长的正文，写满整个宽度，用来观察滚动时头部下面的模糊与淡出。", 120) +
	"\n\n> 引用的文字。\n\n- 一项\n- 两项\n"

// shotNotes are the tabs the sidebar scene opens: a fixed set, so their order
// in the strip is the order this test chose, not the filesystem's.
var shotNotes = []struct {
	path, body string
}{
	{"Home.md", shotDoc},
	{"Style Notes.md", "# Style Notes\n\nA note kept open beside the others. It points at [[Atlas Overview]].\n"},
	{"Projects/Atlas.md", "# Atlas\n\nA nested note.\n"},
	{"Journal/Day one.md", "# Day one\n\nA note in a folder.\n"},
}

// shotAtlasDoc is the inspector fixture: type, tags, aliases, a created date,
// an empty status (the empty-value row), and links in both directions so the
// backlinks popup has two lists and a preview.
var shotAtlasDoc = "---\n" +
	"type: note\n" +
	"tags:\n" +
	"  - design\n" +
	"  - atlas\n" +
	"aliases:\n" +
	"  - Atlas\n" +
	"created_at: 2026-12-01\n" +
	"status:\n" +
	"---\n\n" +
	"# Atlas Overview\n\n" +
	"This note points at [[Home]] and [[Style Notes]].\n"

// shotEmptyDoc has the inspector's empty shapes: one frontmatter field with
// no value and no links, so the linked-notes section is empty too.
var shotEmptyDoc = "---\ntype: note\ncreated_at: 2026-12-01\nstatus:\n---\n\n# Empty Props\n\nA note with nothing to link.\n"

func TestShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(t.TempDir(), "vault")
	for _, note := range shotNotes {
		path := filepath.Join(root, filepath.FromSlash(note.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		body := note.body
		if note.path == "Home.md" {
			// One link into the inspector fixture, so Linked Notes has an
			// incoming row beside the outgoing ones.
			body += "\n\nThis line points at [[Atlas Overview]] so the preview has a sentence.\n"
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	atlasPath := filepath.Join(root, "Atlas Overview.md")
	if err := os.WriteFile(atlasPath, []byte(shotAtlasDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	emptyPath := filepath.Join(root, "Empty Props.md")
	if err := os.WriteFile(emptyPath, []byte(shotEmptyDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "Home.md")
	// One typed note adds a type row without opening a tab: the inline-edit
	// scenes need a type in the panel, and the editor scenes should not gain a
	// fifth tab for it.
	if err := os.WriteFile(filepath.Join(root, "Typed.md"), []byte("---\ntype: project\n---\n# Typed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := NewWithDependencies(Dependencies{Configuration: platform.NewConfigStore()})
	// The shots must show the app's configured accent, not the toolkit theme
	// the tester starts from: drive the same settings action the accent picker
	// drives, then let the shell's applyTheme derive the palette.
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.AccentChanged, AccentID: "purple"})
	if got := a.workbenchFrame(nil).AccentID; got != "purple" {
		t.Fatalf("shot accent = %q, want the app palette's purple", got)
	}
	configureVaultPorts(t, a)
	// The inline-edit scenes rename a note, so the shot app needs the file
	// operations a window has: a commit would otherwise fail off screen.
	a.SetDependencies(Dependencies{
		FileOperations: vaultfileapp.NewFileOperations(platform.NewVaultFileSystem(func(path string) error {
			return os.RemoveAll(path)
		})),
	})
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(home)
	t.Cleanup(func() {
		if a.vault != nil {
			_ = a.vault.Close()
		}
	})

	var shotTheme ui.Theme
	tt := ui.NewTesterWith(func(c *ui.Context) {
		a.View(c)
		shotTheme = *c.Theme()
	}, shotWidth, shotHeight, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(shotScale)
	// Wait for the vault index before opening the rest of the tabs: the
	// sidebar scene reads the library the index builds, and a cold or busy
	// machine can take longer than the four seconds the shared fixture gives.
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if a.vault != nil && a.vaultSnapshot.Ready &&
			(a.vaultSnapshot.SearchAvailable || a.vaultSnapshot.Search.Error != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("vault did not become ready: %+v", a.vaultSnapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, note := range shotNotes[1:] {
		a.openNoteInTab(filepath.Join(root, filepath.FromSlash(note.path)))
	}
	a.openNoteInTab(home)
	// A window that is not the active one draws no caret and no source
	// markers, which keeps the at-rest scene about the page, not a blink.
	tt.SetFocused(false)
	tt.Frame()
	tt.Frame()

	shot := func(name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		img = shotBackground(img)
		writeShot(t, dir, name, img)
	}
	// shotPanel writes the sidebar's own column at 2x, enlarged for a review of
	// a row's ring and type: the full window puts a 12.5 DIP label too small to
	// judge.
	shotPanel := func(name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		crop := image.Rect(0, 30*shotScale, 380*shotScale, 600*shotScale)
		crop = crop.Intersect(img.Bounds())
		panel := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(panel, panel.Bounds(), shotBackground(img), crop.Min, draw.Src)
		writeShot(t, dir, name+"-panel", panel)
	}
	// shotCrop writes one region of the frame, so a 340 DIP inspector's type
	// and hairlines can be judged without the page around them.
	shotCrop := func(name string, rect image.Rectangle) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		crop := rect.Intersect(img.Bounds())
		if crop.Empty() {
			t.Fatalf("%s: crop %v is outside %v", name, rect, img.Bounds())
		}
		region := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(region, region.Bounds(), shotBackground(img), crop.Min, draw.Src)
		writeShot(t, dir, name, region)
	}
	setTheme := func(dark bool) {
		if dark {
			a.setThemeMode(themeDark)
		} else {
			a.setThemeMode(themeLight)
		}
		tt.SetDark(dark)
		tt.Frame()
		tt.Frame()
		if want := appearance.From(appearance.Color("purple"), dark).Accent; shotTheme.Accent != want {
			t.Fatalf("shot theme accent = %v, want the app palette %v", shotTheme.Accent, want)
		}
	}
	scrollTo := func(y float32) {
		t.Helper()
		nav := a.noteEditor().NavigationCommands()
		if !nav.RestorePosition(nav.Caret(), y) {
			t.Fatalf("the editor did not accept scroll %v", y)
		}
		tt.Frame()
		tt.Frame()
		if got := nav.ScrollY(); (y == 0 && got != 0) || (y != 0 && got == 0) {
			t.Fatalf("scroll %v settled at %v", y, got)
		}
	}

	// At rest, then with a line under the chrome band: the two states a change
	// to the band or the page is judged by.
	setTheme(true)
	scrollTo(0)
	shot("editor-dark")
	scrollTo(1600)
	shot("editor-dark-scrolled")

	// The same note in light, at the same two scroll positions.
	setTheme(false)
	scrollTo(0)
	shot("editor-light")
	scrollTo(1600)
	shot("editor-light-scrolled")

	// The sidebar with the four notes open as tabs, the first one showing.
	setTheme(true)
	scrollTo(0)
	shot("sidebar-tabs-dark")

	// The inspector surfaces: the properties pane with values and with an
	// empty value, and the backlinks card with two lists and with an empty
	// one, in both appearances. The fixture note links both ways, so the
	// preview has a line to wash and the lists both have rows.
	openNote := func(path string) {
		t.Helper()
		a.requestOpen(path)
		deadline := time.Now().Add(5 * time.Second)
		for {
			tt.Frame()
			if a.documentPath() == path {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the note %q never opened; showing %q", path, a.documentPath())
			}
			time.Sleep(10 * time.Millisecond)
		}
		tt.Frame()
		tt.Frame()
	}
	waitLinks := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			tt.Frame()
			if a.vaultSnapshot.Ready && !a.vaultSnapshot.LinksBusy {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the backlinks index did not settle: %+v", a.vaultSnapshot)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	inspectorScenes := func(appearance string, dark bool) {
		t.Helper()
		setTheme(dark)
		scrollTo(0)

		openNote(atlasPath)
		a.propertiesPanel.Open()
		a.invalidate()
		tt.Frame()
		tt.Frame()
		// One pinned field beside the unpinned ones: the quiet pin is state,
		// so it stays at rest while the rest of the row's controls wait.
		if appearance == "dark" {
			a.propertiesPanel.Dispatch(propertypanel.Action{
				Kind: propertypanel.TogglePinned, FieldKey: "aliases",
			})
			a.invalidate()
			tt.Frame()
			tt.Frame()
		}
		shot("properties-" + appearance)
		shotCrop("properties-"+appearance+"-pane",
			image.Rect(1030*shotScale, 28*shotScale, 1400*shotScale, 900*shotScale))

		// The row's controls while the pointer is on it: Pin and Hide are
		// icons with their words in tooltips, and the value does not move.
		if value, ok := tt.Find(i18n.PropertyNoValue()); ok {
			tt.Move(value.X+value.W/2, value.Y+value.H/2)
			tt.Frame()
			shot("properties-hover-" + appearance)
			shotCrop("properties-hover-"+appearance+"-pane",
				image.Rect(1030*shotScale, 28*shotScale, 1400*shotScale, 520*shotScale))
			tt.Move(0, 0)
			tt.Frame()
		}

		openNote(emptyPath)
		// Reopening clears a preference-load error the headless fixture can
		// report while the panel stays open across a note switch.
		a.propertiesPanel.Open()
		a.invalidate()
		tt.Frame()
		tt.Frame()
		shot("properties-empty-" + appearance)
		shotCrop("properties-empty-"+appearance+"-pane",
			image.Rect(1030*shotScale, 28*shotScale, 1400*shotScale, 900*shotScale))

		// The popup is its own surface: the pane behind it would only compete
		// for the frame, so the inspector is closed before the card opens.
		a.propertiesPanel.Close()
		a.invalidate()
		tt.Frame()

		// The empty list: this note has no incoming links and no outgoing
		// ones, so both columns show their empty state.
		a.openLinks()
		waitLinks()
		tt.Frame()
		tt.Frame()
		shot("backlinks-empty-" + appearance)
		shotCrop("backlinks-empty-"+appearance+"-card",
			image.Rect(300*shotScale, 150*shotScale, 1100*shotScale, 750*shotScale))
		a.closeLinks()
		tt.Frame()

		openNote(atlasPath)
		a.openLinks()
		waitLinks()
		tt.Frame()
		tt.Frame()
		shot("backlinks-" + appearance)
		shotCrop("backlinks-"+appearance+"-card",
			image.Rect(300*shotScale, 150*shotScale, 1100*shotScale, 750*shotScale))
		a.closeLinks()
		tt.Frame()
	}
	inspectorScenes("dark", true)
	inspectorScenes("light", false)

	// The in-place rename, both appearances and both rows: at rest, mid-edit
	// with the ring, and after the commit. The panel crops are the frames the
	// ring is judged in.
	typeID := ""
	for _, collection := range a.librarySnapshot.Types {
		if strings.EqualFold(a.typeShownLabel(collection.ID), "Project") {
			typeID = collection.ID
		}
	}
	if typeID == "" {
		t.Fatal("the vault has no Project type row for the inline-edit scenes")
	}
	// commitAndSettle commits the field and frames until the row shows the new
	// name: a note rename goes through the vault's watcher and index, so the
	// tree catches up a few frames after the file does.
	commitAndSettle := func(name string) {
		t.Helper()
		a.commitRename(name)
		deadline := time.Now().Add(5 * time.Second)
		for {
			tt.Frame()
			if tt.HasText(name) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the row never showed %q; texts=%q", name, tt.Texts())
			}
			time.Sleep(10 * time.Millisecond)
		}
		tt.Frame()
	}
	inlineEditScenes := func(appearance string, dark bool) {
		t.Helper()
		setTheme(dark)
		scrollTo(0)
		tt.SetFocused(true)

		// A type row: the display label is the field, and only how the row is
		// shown changes.
		a.commitTypeLabel(typeID, "")
		tt.Frame()
		tt.Frame()
		shot("inline-type-rest-" + appearance)
		shotPanel("inline-type-rest-" + appearance)
		a.beginTypeRename(typeID)
		tt.Frame()
		tt.Frame()
		tt.Frame()
		shot("inline-type-edit-" + appearance)
		shotPanel("inline-type-edit-" + appearance)
		commitAndSettle("Notes")
		shot("inline-type-commit-" + appearance)
		shotPanel("inline-type-commit-" + appearance)

		// A note in the tree: the note opened above in the trees, renamed in
		// place. The two appearances use a different note so one run does not
		// depend on what the other renamed.
		// The new names keep the root order (Home, then this note, then Typed),
		// so the scene shows the row itself rather than a reflow slide.
		notePath, newName := "Style Notes.md", "Style Notes 2"
		if appearance == "light" {
			// A root note, so its row is visible without opening a folder.
			notePath, newName = "Typed.md", "Typed notes"
		}
		tt.Frame()
		shot("inline-note-rest-" + appearance)
		shotPanel("inline-note-rest-" + appearance)
		a.beginTreeRename(notePath)
		tt.Frame()
		tt.Frame()
		shot("inline-note-edit-" + appearance)
		shotPanel("inline-note-edit-" + appearance)
		commitAndSettle(newName)
		shot("inline-note-commit-" + appearance)
		shotPanel("inline-note-commit-" + appearance)
	}
	inlineEditScenes("dark", true)
	inlineEditScenes("light", false)
}

// writeShot writes one PNG the way every scene does: the given image, already
// composed over the checkerboard.
func writeShot(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name+".png"))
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
}
