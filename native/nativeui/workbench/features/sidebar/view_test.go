package sidebar

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

func testModel() ViewModel {
	return ViewModel{
		AppName:   "Muse",
		VaultName: "Notes",
		ShowAI:    true,
		Width:     268,
		Collections: []Collection{
			{ID: "inbox", Label: "Inbox", Selected: true},
			{ID: "all", Label: "All notes"},
			{ID: "recent", Label: "Recent"},
			{ID: "archive", Label: "Archive"},
		},
		Types: []Collection{
			{ID: "projects", Label: "Projects"},
			{ID: "areas", Label: "Areas"},
		},
		Tree: []TreeRow{
			{Path: "Projects", Title: "Projects", Directory: true, Expanded: true},
			{Path: "Projects/Roadmap.md", Title: "Roadmap", Depth: 1, Selected: true},
			{Path: "Journal", Title: "Journal", Directory: true},
			{Path: "Journal/Day one.md", Title: "Day one", Depth: 1},
		},
		Labels: Labels{
			Types: "Types", Folders: "Folders", EmptyTree: "No folders yet",
			Search: "Search", New: "New", NewMenu: "New menu",
			SwitchVault: "Switch vault", Settings: "Settings", AI: "AI",
			NewNote: "New note", NewFolder: "New folder",
			OpenFolder: "Open folder", OpenFile: "Open file", Outline: "Outline",
		},
	}
}

func render(t *testing.T, model ViewModel, dark bool) (*ui.Tester, *[]Action) {
	t.Helper()
	var actions []Action
	tester := ui.NewTesterWith(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 320, 640, ui.TesterOptions{Dark: dark})
	tester.Frame()
	return tester, &actions
}

func click(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	if err := tester.Click(label); err != nil {
		t.Fatalf("click %q: %v; texts=%v", label, err, tester.Texts())
	}
	tester.Frame()
}

func TestSelectCollectionDispatchesTypedAction(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	click(t, tester, "Inbox")
	click(t, tester, "Projects")
	want := []Action{
		{Kind: SelectCollection, CollectionID: "inbox"},
		{Kind: SelectCollection, CollectionID: "projects"},
	}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestOpenNoteDispatchesPath(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	click(t, tester, "Roadmap")
	want := []Action{{Kind: OpenNote, Path: "Projects/Roadmap.md"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestFolderRowDispatchesToggle(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	click(t, tester, "Journal")
	want := []Action{{Kind: ToggleFolder, Path: "Journal"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestTreeDrawsFoldersAboveTheirChildren(t *testing.T) {
	tester, _ := render(t, testModel(), false)
	folder, ok := tester.Find("Projects")
	if !ok {
		t.Fatalf("folder row missing; texts=%v", tester.Texts())
	}
	child, ok := tester.Find("Roadmap")
	if !ok {
		t.Fatalf("child row missing; texts=%v", tester.Texts())
	}
	if child.Y <= folder.Y {
		t.Fatalf("child at y=%.1f is not under its folder at %.1f", child.Y, folder.Y)
	}
}

func TestToolbarDispatchesSearchNewSettingsAndAI(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	click(t, tester, "Search")
	click(t, tester, "New")
	click(t, tester, "Settings")
	click(t, tester, "AI")
	want := []Action{
		{Kind: Search},
		{Kind: NewNote},
		{Kind: Settings},
		{Kind: ToggleAI},
	}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestNewMenuDispatchesNewFolder(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	if err := tester.Click("New menu"); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem("New folder"); err != nil {
		t.Fatalf("choose new folder: %v; menu=%v", err, tester.Menu())
	}
	tester.Frame()
	want := []Action{{Kind: NewFolder}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestVaultMenuDispatchesOutline(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	if err := tester.Click("Switch vault"); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem("Outline"); err != nil {
		t.Fatalf("choose outline: %v; menu=%v", err, tester.Menu())
	}
	tester.Frame()
	want := []Action{{Kind: ToggleOutline}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestEmptyTreeShowsMessage(t *testing.T) {
	model := testModel()
	model.Tree = nil
	tester, _ := render(t, model, false)
	if !tester.HasText("No folders yet") {
		t.Fatalf("empty tree message missing: %v", tester.Texts())
	}
}

func TestSelectedRowsPaintDifferentBackgroundInLightMode(t *testing.T) {
	tester, _ := render(t, testModel(), false)
	image := tester.Image()

	collection := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	sample := func(rect ui.Rect) ui.Color {
		// Sample inside the row but beyond the label, where only the row
		// background paints (the sidebar is 320 wide with 10 padding).
		pixel := image.RGBAAt(300, int(rect.Y+rect.H/2))
		return ui.RGBA(pixel.R, pixel.G, pixel.B, float32(pixel.A)/255)
	}

	selectedInbox := collection("Inbox")
	unselectedAll := collection("All notes")
	if got, want := sample(selectedInbox), sample(unselectedAll); got == want {
		t.Fatalf("selected and unselected collection rows paint the same background: %+v", got)
	}
	selectedNote := collection("Roadmap")
	unselectedNote := collection("Day one")
	if got, want := sample(selectedNote), sample(unselectedNote); got == want {
		t.Fatalf("selected and unselected note rows paint the same background: %+v", got)
	}
}

// TestSidebarScrollsAsOnePage: collections, types and the tree share one
// scroll, so a long vault drags the whole sidebar up with it, while the
// settings at the foot stay where they are.
func TestSidebarScrollsAsOnePage(t *testing.T) {
	model := testModel()
	for i := 0; i < 40; i++ {
		model.Tree = append(model.Tree, TreeRow{
			Path:  fmt.Sprintf("vault/%02d.md", i),
			Title: fmt.Sprintf("Note %02d", i),
		})
	}
	tester, _ := render(t, model, false)
	if _, ok := tester.Find("Settings"); !ok {
		t.Fatalf("footer missing; texts=%v", tester.Texts())
	}
	if _, ok := tester.Find("Inbox"); !ok {
		t.Fatalf("collection row missing; texts=%v", tester.Texts())
	}
	if rect, ok := tester.Find("Note 39"); ok && rect.Y < 640 {
		t.Fatalf("last note should start below the fold, at %+v", rect)
	}
	tester.Scroll(170, 500, 0, 2000)
	tester.Frame()
	tester.Frame()
	rect, ok := tester.Find("Note 39")
	if !ok || rect.Y > 620 {
		t.Fatalf("the tree did not scroll into view: %+v, ok=%v", rect, ok)
	}
	if _, ok := tester.Find("Settings"); !ok {
		t.Fatal("the footer scrolled away with the rows")
	}
	if after, ok := tester.Find("Inbox"); ok && after.W > 0 {
		t.Fatalf("collections stayed on screen at y=%.1f while the tree scrolled", after.Y)
	}
}

// TestBrandRowDropsTheNameRatherThanTruncateIt: the panel's opening width can
// be narrower than the row's fixed parts plus the app's name. Every icon then
// keeps its place and the logo alone carries the identity, instead of the name
// trailing off into an ellipsis.
func TestBrandRowDropsTheNameRatherThanTruncateIt(t *testing.T) {
	for _, tc := range []struct {
		width float32
		ai    bool
		named bool
	}{
		{268, false, true},
		{214, false, true},
		{213, false, false},
		{268, true, true},
		{246, true, true},
		{245, true, false},
	} {
		model := testModel()
		model.ShowAI = tc.ai
		model.Width = tc.width
		tester := ui.NewTester(func(c *ui.Context) { Render(c, model, nil) }, int(tc.width), 640)
		tester.Frame()
		rect, ok := tester.Find("Muse")
		switch {
		case tc.named && !ok:
			t.Fatalf("panel %.0f (ai=%v) dropped the app's name", tc.width, tc.ai)
		case tc.named && rect.W < 36.3:
			t.Fatalf("panel %.0f (ai=%v) truncated the name to %.1f", tc.width, tc.ai, rect.W)
		case !tc.named && ok:
			t.Fatalf("panel %.0f (ai=%v) drew a name it cannot hold", tc.width, tc.ai)
		}
		if _, ok := tester.Find("New menu"); !ok {
			t.Fatalf("panel %.0f (ai=%v) lost the new-note menu", tc.width, tc.ai)
		}
	}
}
