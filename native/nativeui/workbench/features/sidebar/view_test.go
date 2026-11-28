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
		Notes: []Note{
			{Path: "/vault/Roadmap.md", Title: "Roadmap", Selected: true},
			{Path: "/vault/Journal.md", Title: "Journal"},
		},
		Labels: Labels{
			Types: "Types", Notes: "Notes", EmptyNotes: "No notes yet",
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
	click(t, tester, "Journal")
	want := []Action{{Kind: OpenNote, Path: "/vault/Journal.md"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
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

func TestEmptyNotesShowsMessage(t *testing.T) {
	model := testModel()
	model.Notes = nil
	tester, _ := render(t, model, false)
	if !tester.HasText("No notes yet") {
		t.Fatalf("empty notes message missing: %v", tester.Texts())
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
	unselectedNote := collection("Journal")
	if got, want := sample(selectedNote), sample(unselectedNote); got == want {
		t.Fatalf("selected and unselected note rows paint the same background: %+v", got)
	}
}

func TestNotesScrollWithinRemainingHeight(t *testing.T) {
	model := testModel()
	model.Notes = nil
	for i := 0; i < 40; i++ {
		model.Notes = append(model.Notes, Note{
			Path:  fmt.Sprintf("/vault/%02d.md", i),
			Title: fmt.Sprintf("Note %02d", i),
		})
	}
	tester, _ := render(t, model, false)
	if _, ok := tester.Find("Settings"); !ok {
		t.Fatalf("footer missing; texts=%v", tester.Texts())
	}
	if rect, ok := tester.Find("Note 39"); ok && rect.Y < 640 {
		t.Fatalf("last note should start below the fold, at %+v", rect)
	}
	tester.Scroll(170, 500, 0, 2000)
	tester.Frame()
	tester.Frame()
	rect, ok := tester.Find("Note 39")
	if !ok || rect.Y > 620 {
		t.Fatalf("notes did not scroll into the list: %+v, ok=%v", rect, ok)
	}
	if _, ok := tester.Find("Settings"); !ok {
		t.Fatal("footer scrolled away with the notes")
	}
}
