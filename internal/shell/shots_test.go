package shell

import (
	"errors"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	agentui "github.com/wheregrassdreams/tarn/internal/shell/features/agent"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"github.com/wheregrassdreams/tarn/internal/shell/features/search"
	"github.com/wheregrassdreams/tarn/internal/shell/features/settings"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/platform"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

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
	a.features.settings.Dispatch(settings.Action{Kind: settings.AccentChanged, AccentID: "purple"})
	if got := a.windowFrame(nil).AccentID; got != "purple" {
		t.Fatalf("shot accent = %q, want the app palette's purple", got)
	}
	configureVaultPorts(t, a)
	// The inline-edit scenes rename a note, so the shot app needs the file
	// operations a window has: a commit would otherwise fail off screen.
	a.setDependencies(Dependencies{
		FileOperations: vaultfileapp.NewFileOperations(platform.NewVaultFileSystem(func(path string) error {
			return os.RemoveAll(path)
		})),
	})
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(home)
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})

	var shotTheme ui.Theme
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		a.View()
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
		if a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready &&
			(a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("vault did not become ready: %+v", a.workspace.vaultSnapshot)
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
			if a.workspace.vaultSnapshot.Ready && !a.workspace.vaultSnapshot.LinksBusy {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the backlinks index did not settle: %+v", a.workspace.vaultSnapshot)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	inspectorScenes := func(appearance string, dark bool) {
		t.Helper()
		setTheme(dark)
		scrollTo(0)

		openNote(atlasPath)
		a.features.properties.Open()
		a.invalidate()
		tt.Frame()
		tt.Frame()
		// One pinned field beside the unpinned ones: the quiet pin is state,
		// so it stays at rest while the rest of the row's controls wait.
		if appearance == "dark" {
			a.features.properties.Dispatch(propertypanel.Action{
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
			tt.MoveTo(ui.Point{X: value.X + value.W/2, Y: value.Y + value.H/2})
			tt.Frame()
			shot("properties-hover-" + appearance)
			shotCrop("properties-hover-"+appearance+"-pane",
				image.Rect(1030*shotScale, 28*shotScale, 1400*shotScale, 520*shotScale))
			tt.MoveTo(ui.Point{X: 0, Y: 0})
			tt.Frame()
		}

		openNote(emptyPath)
		// Reopening clears a preference-load error the headless fixture can
		// report while the panel stays open across a note switch.
		a.features.properties.Open()
		a.invalidate()
		tt.Frame()
		tt.Frame()
		shot("properties-empty-" + appearance)
		shotCrop("properties-empty-"+appearance+"-pane",
			image.Rect(1030*shotScale, 28*shotScale, 1400*shotScale, 900*shotScale))

		// The popup is its own surface: the pane behind it would only compete
		// for the frame, so the inspector is closed before the card opens.
		a.features.properties.Close()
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
	for _, collection := range a.library.snapshot.Types {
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

// TestRightToggleShots renders the inspector toggle's four states
// (closed/open × away/over) for both placements (title band, page header)
// in both appearances. Like TestShots it is inert without TARN_SHOT_DIR; the
// frames land at 2×.

func TestRightToggleShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, placement := range []struct {
		name    string
		kind    window.InspectorTogglePlacement
		hoverX  float32 // DIP coordinates of the toggle's centre at 1400 wide
		hoverY  float32
		cropMin image.Point
		cropMax image.Point
	}{
		{"a", window.InspectorToggleTitleBand, 1400 - 26, 24, image.Point{1280, 0}, image.Point{1400, 100}},
		{"b", window.InspectorToggleMainHeader, 1400 - 90, 71, image.Point{1260, 40}, image.Point{1400, 110}},
	} {
		for _, appearance := range []struct {
			name string
			dark bool
		}{{"dark", true}, {"light", false}} {
			t.Run(placement.name+"-"+appearance.name, func(t *testing.T) {
				a, tt, _, _ := newMediaShotApp(t)
				t.Cleanup(func() {
					inspectorTogglePlacementOverride = nil
				})
				kind := placement.kind
				inspectorTogglePlacementOverride = &kind
				if appearance.dark {
					a.setThemeMode(themeDark)
				} else {
					a.setThemeMode(themeLight)
				}
				tt.SetDark(appearance.dark)
				tt.Frame()
				tt.Frame()

				// The note tab must be up for placement B: the header only
				// exists in card mode with a document open.
				tt.Advance(300 * time.Millisecond)
				tt.Frame()
				tt.Frame()

				crop := func(name string) {
					t.Helper()
					img := tt.Image()
					if img == nil {
						t.Fatalf("%s: the tester drew no image", name)
					}
					rect := image.Rect(placement.cropMin.X*shotScale, placement.cropMin.Y*shotScale,
						placement.cropMax.X*shotScale, placement.cropMax.Y*shotScale)
					region := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
					draw.Draw(region, region.Bounds(), shotBackground(img), rect.Min, draw.Src)
					writeShot(t, dir, name, region)
				}
				shot := func(name string) {
					t.Helper()
					img := tt.Image()
					if img == nil {
						t.Fatalf("%s: the tester drew no image", name)
					}
					writeShot(t, dir, name, shotBackground(img))
				}

				for _, open := range []struct {
					name   string
					toggle func()
				}{{"closed", a.features.properties.Close}, {"open", a.features.properties.Open}} {
					open.toggle()
					for i := 0; i < 3; i++ {
						tt.Frame()
					}
					tt.MoveTo(ui.Point{X: 4, Y: 4})
					tt.Frame()
					shot("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-away")
					crop("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-away-band")
					tt.MoveTo(ui.Point{X: placement.hoverX, Y: placement.hoverY})
					tt.Frame()
					tt.Frame()
					shot("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-over")
					crop("right-toggle-" + placement.name + "-" + appearance.name + "-" + open.name + "-over-band")
				}
				a.features.properties.Close()
			})
		}
	}
}

// TestScrollDisciplineShots renders the surfaces the scroll discipline was
// changed for, at two device pixels per DIP, so the lane and the bar's
// window can be judged from pixels rather than from the description. It is
// inert without TARN_SCROLL_SHOT_DIR, which keeps it out of ordinary runs.

func TestScrollDisciplineShots(t *testing.T) {
	dir := os.Getenv("TARN_SCROLL_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SCROLL_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		shotSidebarDiscipline(t, dir, name, dark)
		shotAgentDiscipline(t, dir, name, dark)
		shotSearchDiscipline(t, dir, name, dark)
	}
}

func shotSidebarDiscipline(t *testing.T, dir, appearanceName string, dark bool) {
	t.Helper()
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	fit := sidebar.ViewModel{
		AppName: "Muse", VaultName: "Atlas", Width: sidebar.FixedWidth(280),
		Labels: sidebar.DefaultLabels(),
		Collections: []sidebar.Collection{
			{ID: "inbox", Label: "Inbox", Count: 12},
			{ID: "all", Label: "All notes", Count: 34},
		},
		Tree: []sidebar.TreeRow{
			{Path: "note-0.md", Title: "Note 0"},
			{Path: "note-1.md", Title: "Note 1"},
		},
		Scroll: ui.NewScrollState(), ScrollIndicator: &scrollbar.Indicator{}, ScrollBar: &sidebar.BarDrag{},
	}
	overflowScroll := ui.NewScrollState()
	var overflowIndicator scrollbar.Indicator
	overflow := disciplineSidebarModel(overflowScroll, &overflowIndicator)

	mount := func(model sidebar.ViewModel) *ui.Tester {
		t.Helper()
		tt := ui.NewTesterWith(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(280), s.Height(s.Fill)).Children(func() {
					sidebar.RenderView(model, nil)
				})
			})
		}, 560, 760, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
		tt.SetScale(2)
		tt.Frame()
		return tt
	}
	hover := func(tt *ui.Tester, label string) {
		t.Helper()
		row, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("%s: row %q missing; texts=%q", appearanceName, label, tt.Texts())
		}
		tt.MoveTo(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
		tt.Frame()
	}
	shot := func(tt *ui.Tester, name string) {
		t.Helper()
		writeScrollShot(t, filepath.Join(dir, "sidebar-"+appearanceName+"-"+name+".png"), tt.Image())
	}

	// Fit: no bar, rows at their full 274 DIP.
	ttFit := mount(fit)
	hover(ttFit, "Inbox")
	shot(ttFit, "fit-rest")

	// Overflow at rest: same row width, no bar yet.
	ttOver := mount(overflow)
	hover(ttOver, "Projects")
	shot(ttOver, "overflow-rest")

	// One wheel move: the bar is up, the rows and their wash have not moved.
	ttOver.Scroll(ui.Point{X: 140, Y: 320}, 0, 48)
	ttOver.Frame()
	hover(ttOver, "Projects")
	shot(ttOver, "overflow-mid-scroll")

	// The indicator's window closes: the bar is gone, nothing else moved.
	ttOver.Advance(scrollbar.VisibleFor + 250*time.Millisecond)
	ttOver.Frame()
	hover(ttOver, "Projects")
	shot(ttOver, "overflow-after-decay")
}

func shotAgentDiscipline(t *testing.T, dir, appearanceName string, dark bool) {
	t.Helper()
	var messages []agentui.Message
	for i := 0; i < 18; i++ {
		n := strconv.Itoa(i)
		messages = append(messages,
			agentui.Message{Role: agentui.User, Text: "Question " + n},
			agentui.Message{Role: agentui.Assistant, Text: "A short answer for question " + n + "."},
		)
	}
	handle := agentui.NewHandle()
	view := agentui.View{Messages: messages}
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(400), s.Height(s.Fill)).Children(func() {
				agentui.Render(handle, view, nil)
			})
		})
	}, 440, 620, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetScale(2)
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "agent-"+appearanceName+"-rest.png"), tt.Image())

	tt.Scroll(ui.Point{X: 220, Y: 320}, 0, 160)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "agent-"+appearanceName+"-mid-scroll.png"), tt.Image())
}

func shotSearchDiscipline(t *testing.T, dir, appearanceName string, dark bool) {
	t.Helper()
	host := search.NewWorkspaceController(nil)
	host.Open()
	host.Apply(search.WorkspaceAction{Kind: search.WorkspaceQueryChanged, Query: "note"})
	var results []search.Result
	for i := 0; i < 24; i++ {
		n := strconv.Itoa(i)
		results = append(results, search.Result{
			Path: "notes/note-" + n + ".md", Title: "Note " + n,
			PathLabel: "notes", Snippet: "A matching line of the note, long enough to read.",
		})
	}
	view := search.WorkspaceView{Availability: search.Ready, Results: results}
	tt := ui.NewTesterWith(func() {
		host.Render(view, nil)
	}, 1000, 760, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetScale(2)
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "search-"+appearanceName+"-rest.png"), tt.Image())

	tt.Scroll(ui.Point{X: 500, Y: 380}, 0, 160)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "search-"+appearanceName+"-mid-scroll.png"), tt.Image())
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// disciplineSidebarModel is a vault-shaped sidebar: two collections with
// counts, three types, and a tree long enough to scroll.
func disciplineSidebarModel(scroll *ui.ScrollState, indicator *scrollbar.Indicator) sidebar.ViewModel {
	model := sidebar.ViewModel{
		AppName: "Muse", VaultName: "Atlas",
		Width: sidebar.FixedWidth(280), Labels: sidebar.DefaultLabels(),
		Collections: []sidebar.Collection{
			{ID: "inbox", Label: "Inbox", Count: 12},
			{ID: "all", Label: "All notes", Count: 34},
		},
		Types: []sidebar.Collection{
			{ID: "concept", Label: "Concept"}, {ID: "journal", Label: "Journal"},
			{ID: "reference", Label: "Reference"},
		},
		Scroll: scroll, ScrollIndicator: indicator, ScrollBar: &sidebar.BarDrag{},
	}
	model.Tree = append(model.Tree, sidebar.TreeRow{
		Path: "Projects", Title: "Projects", Directory: true, Expanded: true, Count: 24,
	})
	for i := 0; i < 18; i++ {
		n := strconv.Itoa(i)
		model.Tree = append(model.Tree, sidebar.TreeRow{
			Path: "Projects/note-" + n + ".md", Title: "Project note " + n, Depth: 1,
		})
	}
	model.Tree = append(model.Tree, sidebar.TreeRow{
		Path: "Journal", Title: "Journal", Directory: true, Expanded: true, Count: 9,
	})
	for i := 0; i < 12; i++ {
		n := strconv.Itoa(i)
		model.Tree = append(model.Tree, sidebar.TreeRow{
			Path: "Journal/day-" + n + ".md", Title: "Day " + n, Depth: 1,
		})
	}
	return model
}

func writeScrollShot(t *testing.T, path string, img *image.RGBA) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: no image", path)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, opaque(img)); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// opaque puts a dark mat behind a transparent render so the PNG reads in any
// viewer; the sidebar itself is transparent over the window material.
func opaque(img *image.RGBA) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			src := img.RGBAAt(x, y)
			if src.A == 255 {
				out.SetRGBA(x, y, src)
				continue
			}
			mat := color.RGBA{0x1e, 0x1e, 0x1e, 0xff}
			a := float32(src.A) / 255
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(float32(src.R)*a + float32(mat.R)*(1-a) + .5),
				G: uint8(float32(src.G)*a + float32(mat.G)*(1-a) + .5),
				B: uint8(float32(src.B)*a + float32(mat.B)*(1-a) + .5),
				A: 255,
			})
		}
	}
	return out
}

// TestThumbnailShots renders the sidebar and the tab strip with picture
// thumbnails in the icon slots, and again with the loader held so the fallback
// icons show, so the two states can be looked at side by side. Inert without
// TARN_SHOT_DIR, like TestShots.

func thumbnailShotImage(t *testing.T, path string, img image.Image) {
	t.Helper()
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
}

// sunset is a wide, warm picture: a blue-to-orange field with a pale sun, so
// the 14 DIP crop still has two readable colours and one bright spot.
func sunset() image.Image {
	w, h := 360, 240
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			k := float64(y) / float64(h-1)
			r := uint8(40 + 200*k)
			g := uint8(70 + 80*k)
			b := uint8(150 - 110*k)
			img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}
	cx, cy, radius := 250, 165, 52
	for y := cy - radius; y <= cy+radius; y++ {
		for x := cx - radius; x <= cx+radius; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x, y, color.RGBA{255, 236, 170, 255})
			}
		}
	}
	return img
}

// portrait is a tall picture of three vertical bands, with a dark green frame
// around a cream centre: a crop of the centre reads as an inset picture.
func portrait() image.Image {
	w, h := 160, 400
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{30, 92, 62, 255}
			switch {
			case x > 38 && x < w-38 && y > 40 && y < h-40:
				c = color.RGBA{236, 214, 160, 255}
			case x >= 60 && x < 100:
				c = color.RGBA{190, 80, 40, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// target is a square picture of concentric rings: the shape a thumbnail has to
// keep legible when it is only 28 device pixels across.
func target() image.Image {
	const w, h = 300, 300
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx, dy := x-w/2, y-h/2
			d := dx*dx + dy*dy
			c := color.RGBA{214, 48, 42, 255}
			switch {
			case d < 120*120 && d >= 90*90:
				c = color.RGBA{248, 242, 232, 255}
			case d < 60*60 && d >= 30*30:
				c = color.RGBA{248, 242, 232, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func cropShot(t *testing.T, dir, name string, img *image.RGBA, x, y, w, h int) {
	t.Helper()
	b := img.Bounds()
	r := image.Rect(x, y, x+w, y+h).Intersect(b)
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, out); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestThumbnailShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	thumbnailShotImage(t, filepath.Join(root, "Sunset.png"), sunset())
	thumbnailShotImage(t, filepath.Join(root, "Portrait.png"), portrait())
	thumbnailShotImage(t, filepath.Join(root, "Target.png"), target())
	if err := os.WriteFile(filepath.Join(root, "Notes.md"), []byte("# Notes\n\nAn ordinary note beside the pictures.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(filepath.Join(root, "Notes.md"))
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})

	tt := ui.NewTesterWith(a.View, shotWidth, shotHeight, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(shotScale)
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready &&
			(a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("vault did not become ready: %+v", a.workspace.vaultSnapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
	notesPath := filepath.Join(root, "Notes.md")
	a.openNoteInTab(notesPath)
	// Pictures now open the way notes do: each one is a real tab whose pane
	// body is the image document, so the strip's thumbnail comes from the same
	// user path the sidebar rows use.
	imagePaths := make([]string, 0, 3)
	for _, name := range []string{"Sunset.png", "Portrait.png", "Target.png"} {
		path := filepath.Join(root, name)
		imagePaths = append(imagePaths, path)
		a.openNoteInTab(path)
	}
	notesTab, _, _ := a.tabForPath(notesPath)
	targetTab, _, _ := a.tabForPath(imagePaths[2])
	tt.SetFocused(false)

	// hold replaces the store with one whose decoder always fails, so the
	// next frames show exactly the icons the app drew before thumbnails. A
	// decode that cannot finish would hold the shared decode queue instead.
	hold := func() {
		a.storage.thumbnails = thumbnail.NewStore(thumbnail.Options{
			Files: a.storage.imageFiles,
			Decode: func(string, int) (image.Image, error) {
				return nil, errors.New("held")
			},
		})
	}

	shot := func(name string) *image.RGBA {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		img = shotBackground(img)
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
		return img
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
	}
	// waitThumbs pumps frames until every picture has been decoded.
	waitThumbs := func() {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			tt.Frame()
			if store := a.thumbnailStore(); store != nil && store.Stats().Ready >= 3 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("thumbnails did not become ready: %+v", a.thumbnailStore().Stats())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	setTheme(true)
	hold()
	tt.Frame()
	tt.Frame()
	fallbackDark := shot("thumbs-sidebar-dark-fallback")
	shot("thumbs-tabs-dark-fallback")

	a.storage.thumbnails = nil
	waitThumbs()
	tt.Frame()
	shot("thumbs-sidebar-dark")
	thumbsDark := shot("thumbs-tabs-dark")

	setTheme(false)
	hold()
	tt.Frame()
	tt.Frame()
	shot("thumbs-sidebar-light-fallback")

	a.storage.thumbnails = nil
	waitThumbs()
	tt.Frame()
	shot("thumbs-sidebar-light")
	thumbsLight := shot("thumbs-tabs-light")

	// The three states of an image pill: active, inactive, and still waiting
	// for its thumbnail. Each appearance is rendered at the shot's 2x, so the
	// leading icon and the pill's own treatment can be read side by side.
	var activeDark, inactiveDark, loadingDark, activeLight, inactiveLight, loadingLight *image.RGBA
	imageTabStates := func(dark bool, appearance string) {
		setTheme(dark)
		a.activateTab(notesTab)
		tt.Frame()
		tt.Frame()
		inactive := shot("image-tabs-inactive-" + appearance)
		a.activateTab(targetTab)
		tt.Frame()
		tt.Frame()
		active := shot("image-tabs-active-" + appearance)
		hold()
		tt.Frame()
		tt.Frame()
		loading := shot("image-tabs-loading-" + appearance)
		a.storage.thumbnails = nil
		waitThumbs()
		tt.Frame()
		switch appearance {
		case "dark":
			activeDark, inactiveDark, loadingDark = active, inactive, loading
		default:
			activeLight, inactiveLight, loadingLight = active, inactive, loading
		}
	}
	imageTabStates(true, "dark")
	imageTabStates(false, "light")

	// Crops at the shot's own 2x pixels: the sidebar rows and the tab pills,
	// where the question "does 14 DIP read as a picture?" is actually answered.
	cropShot(t, dir, "thumbs-crop-sidebar-dark", thumbsDark, 0, 560, 640, 520)
	cropShot(t, dir, "thumbs-crop-sidebar-light", thumbsLight, 0, 560, 640, 520)
	cropShot(t, dir, "thumbs-crop-tabs-dark", thumbsDark, 360, 40, 1500, 120)
	cropShot(t, dir, "thumbs-crop-tabs-light", thumbsLight, 360, 40, 1500, 120)
	cropShot(t, dir, "thumbs-crop-sidebar-dark-fallback", fallbackDark, 0, 560, 640, 520)
	imageTabCrops := []struct {
		name string
		img  *image.RGBA
	}{
		{"image-tabs-crop-active-dark", activeDark},
		{"image-tabs-crop-inactive-dark", inactiveDark},
		{"image-tabs-crop-loading-dark", loadingDark},
		{"image-tabs-crop-active-light", activeLight},
		{"image-tabs-crop-inactive-light", inactiveLight},
		{"image-tabs-crop-loading-light", loadingLight},
	}
	for _, crop := range imageTabCrops {
		cropShot(t, dir, crop.name, crop.img, 300, 20, 2500, 120)
	}
}
