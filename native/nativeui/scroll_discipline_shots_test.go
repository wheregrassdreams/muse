package nativeui

// TestScrollDisciplineShots renders the surfaces the scroll discipline was
// changed for, at two device pixels per DIP, so the lane and the bar's
// window can be judged from pixels rather than from the description. It is
// inert without MUSE_SCROLL_SHOT_DIR, which keeps it out of ordinary runs.

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	agentui "muse/nativeui/workbench/features/agent"
	searchui "muse/nativeui/workbench/features/search/workspace"
	"muse/nativeui/workbench/features/sidebar"
	"muse/ui/scrollbar"
)

func TestScrollDisciplineShots(t *testing.T) {
	dir := os.Getenv("MUSE_SCROLL_SHOT_DIR")
	if dir == "" {
		t.Skip("MUSE_SCROLL_SHOT_DIR is unset; visual shots are opt-in")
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
		shotSidebarMount(t, dir, name, dark, true)
		shotSidebarMount(t, dir, name, dark, false)
		shotAgentDiscipline(t, dir, name, dark)
		shotSearchDiscipline(t, dir, name, dark)
	}
}

func shotSidebarDiscipline(t *testing.T, dir, appearanceName string, dark bool) {
	t.Helper()
	var scroll ui.ScrollState
	var indicator scrollbar.Indicator
	model := disciplineSidebarModel(&scroll, &indicator)
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() {
			ui.Column(c).Width(280).FillHeight().Children(func() {
				sidebar.Render(c, model, nil)
			})
		})
	}, 560, 760, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetScale(2)

	shot := func(name string) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: the tester drew no image", name)
		}
		writeScrollShot(t, filepath.Join(dir, "sidebar-"+appearanceName+"-"+name+".png"), img)
	}

	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	shot("rest")

	// The wheel moves the list and shows the bar; a direct offset write is
	// not a scroll and must not.
	tt.Scroll(140, 400, 0, 200)
	tt.Frame()
	shot("mid-scroll")

	tt.Advance(scrollbar.VisibleFor + 250*time.Millisecond)
	tt.Frame()
	shot("after-decay")

	// The tree in the same lane, with a folder's on-hover count: back to the
	// top, then one wheel move so the tree's first folder is in view.
	tt.Scroll(140, 400, 0, -400)
	tt.Frame()
	tt.Scroll(140, 400, 0, 200)
	tt.Frame()
	if box, ok := tt.Find("Projects"); ok {
		tt.Move(box.X+box.W/2, box.Y+box.H/2)
		tt.Frame()
	}
	shot("file-tree")
}

// shotSidebarMount writes the frame the window first paints, overflow and fit:
// the lane must already be there (or not) before layout has reported MaxY, so
// the next frame has the same row width. buildCount proves the image is the
// first build, not a settled later one.
func shotSidebarMount(t *testing.T, dir, appearanceName string, dark, overflow bool) {
	t.Helper()
	var scroll ui.ScrollState
	var indicator scrollbar.Indicator
	model := sidebar.ViewModel{
		AppName: "Muse", VaultName: "Atlas", Width: 280,
		Labels: sidebar.DefaultLabels(),
		Collections: []sidebar.Collection{
			{ID: "inbox", Label: "Inbox", Count: 12},
			{ID: "all", Label: "All notes", Count: 34},
		},
		Scroll: &scroll, ScrollIndicator: &indicator,
	}
	// Notes, not folders: a folder's mark animates open on mount and would
	// ask for a second frame, hiding the frame this shot is about.
	notes := 2
	if overflow {
		notes = 30
	}
	for i := 0; i < notes; i++ {
		n := strconv.Itoa(i)
		model.Tree = append(model.Tree, sidebar.TreeRow{Path: "note-" + n + ".md", Title: "Note " + n})
	}
	builds := 0
	tt := ui.NewTesterWith(func(c *ui.Context) {
		builds++
		ui.Box(c).Fill().Children(func() {
			ui.Column(c).Width(280).FillHeight().Children(func() {
				sidebar.Render(c, model, nil)
			})
		})
	}, 560, 760, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
	if builds != 1 {
		t.Fatalf("%s mount: built %d times before the first frame", appearanceName, builds)
	}
	// The scale change repaints the same tree; the lane is already latched.
	tt.SetScale(2)
	kind := "fit"
	if overflow {
		kind = "overflow"
	}
	writeScrollShot(t, filepath.Join(dir, "sidebar-"+appearanceName+"-mount-"+kind+".png"), tt.Image())
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "sidebar-"+appearanceName+"-mount-"+kind+"-second.png"), tt.Image())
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
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() {
			ui.Column(c).Width(400).FillHeight().Children(func() {
				agentui.Render(c, handle, view, nil)
			})
		})
	}, 440, 620, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetScale(2)
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "agent-"+appearanceName+"-rest.png"), tt.Image())

	tt.Scroll(220, 320, 0, 160)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "agent-"+appearanceName+"-mid-scroll.png"), tt.Image())
}

func shotSearchDiscipline(t *testing.T, dir, appearanceName string, dark bool) {
	t.Helper()
	host := searchui.NewHost(nil)
	host.Open()
	host.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: "note"})
	var results []searchui.Result
	for i := 0; i < 24; i++ {
		n := strconv.Itoa(i)
		results = append(results, searchui.Result{
			Path: "notes/note-" + n + ".md", Title: "Note " + n,
			PathLabel: "notes", Snippet: "A matching line of the note, long enough to read.",
		})
	}
	view := searchui.View{Availability: searchui.Ready, Results: results}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		host.Render(c, view, nil)
	}, 1000, 760, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetScale(2)
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "search-"+appearanceName+"-rest.png"), tt.Image())

	tt.Scroll(500, 380, 0, 160)
	tt.Frame()
	writeScrollShot(t, filepath.Join(dir, "search-"+appearanceName+"-mid-scroll.png"), tt.Image())
}

// disciplineSidebarModel is a vault-shaped sidebar: two collections with
// counts, three types, and a tree long enough to scroll.
func disciplineSidebarModel(scroll *ui.ScrollState, indicator *scrollbar.Indicator) sidebar.ViewModel {
	model := sidebar.ViewModel{
		AppName: "Muse", VaultName: "Atlas",
		Width: 280, Labels: sidebar.DefaultLabels(),
		Collections: []sidebar.Collection{
			{ID: "inbox", Label: "Inbox", Count: 12},
			{ID: "all", Label: "All notes", Count: 34},
		},
		Types: []sidebar.Collection{
			{ID: "concept", Label: "Concept"}, {ID: "journal", Label: "Journal"},
			{ID: "reference", Label: "Reference"},
		},
		Scroll: scroll, ScrollIndicator: indicator,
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
