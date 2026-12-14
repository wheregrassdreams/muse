package sidebar

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func testModel() ViewModel {
	return ViewModel{
		AppName:   "Muse",
		VaultName: "Notes",
		ShowAI:    true,
		Width:     FixedWidth(268),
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
			Types: "Types", Queries: "Queries", Folders: "Folders", EmptyTree: "No folders yet",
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
	tester := ui.NewTesterWith(func() {
		RenderView(model, func(action Action) { actions = append(actions, action) })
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

func accessNamed(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Name == name {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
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

// The brand row carries one plus, not a split button; a folder is created
// from the vault menu, where a vault-level action belongs.
func TestVaultMenuDispatchesNewFolder(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	if err := tester.Click("Switch vault"); err != nil {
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
	sample := func(rect ui.Rect) style.Color {
		// Sample inside the row but beyond the label, where only the row
		// background paints (the sidebar is 320 wide with 10 padding).
		pixel := image.RGBAAt(300, int(rect.Y+rect.H/2))
		return style.RGBA(pixel.R, pixel.G, pixel.B, float32(pixel.A)/255)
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
	tester.Scroll(ui.Point{X: 170, Y: 500}, 0, 2000)
	tester.Frame()
	tester.Frame()
	rect, ok := tester.Find("Note 39")
	if !ok || rect.Y > 620 {
		t.Fatalf("the tree did not scroll into view: %+v, ok=%v", rect, ok)
	}
	if _, ok := tester.Find("Settings"); !ok {
		t.Fatal("the footer scrolled away with the rows")
	}
	// The retained tree keeps an off-screen row's layout box in Find: what
	// says it is gone is that the box lies wholly above the window's top.
	if after, ok := tester.Find("Inbox"); ok && after.Y+after.H > 0 {
		t.Fatalf("collections stayed on screen at y=%.1f while the tree scrolled", after.Y)
	}
}

// TestBrandRowFoldsTheNameWhenTheGapRunsOut: the name is kept while the row
// can give it brandNameMinReadable between the pill and the action cluster.
// The boundary is the gap arithmetic, not a panel width:
//
//	sidebarLeadingPad() + sidebarTrailingPad() + brandPillFixed + actions + brandActionsGap + min
//	12 + 58 + 56 + 8 + 48 = 182  (no assistant)
//	12 + 58 + 84 + 8 + 48 = 210  (with the assistant button)
//
// At 213 without the assistant — the width the old 214 rule folded at — the
// name now survives, and it only goes when the gap itself is under 48.
func TestBrandRowFoldsTheNameWhenTheGapRunsOut(t *testing.T) {
	for _, tc := range []struct {
		width float32
		ai    bool
		named bool
	}{
		{268, false, true},
		{216, false, true},
		{213, false, true},
		{199, false, true},
		{198, false, false},
		{227, true, true},
		{226, true, false},
	} {
		model := testModel()
		model.ShowAI = tc.ai
		model.Width = FixedWidth(tc.width)
		var rects brandRects
		var texts []string
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, sidebarTrailingPad(), 0, sidebarLeadingPad())).Children(func() {
				rects = brandRow(model, DefaultLabels(), nil, func(Action) {})
			})
		}, tc.width, 640, ui.TesterOptions{})
		tt.Frame()
		texts = tt.Texts()
		switch {
		case tc.named && !rects.nameShown:
			t.Fatalf("panel %.0f (ai=%v) dropped the vault's name", tc.width, tc.ai)
		case tc.named && !contains(texts, "Notes"):
			t.Fatalf("panel %.0f (ai=%v) kept the name but did not draw it: %q", tc.width, tc.ai, texts)
		case !tc.named && rects.nameShown:
			t.Fatalf("panel %.0f (ai=%v) drew a name it cannot hold", tc.width, tc.ai)
		}
	}
}

func TestSectionLabelShowsItsControlsOnHover(t *testing.T) {
	model := testModel()
	model.Labels.Collapse = "Collapse"
	model.Labels.Expand = "Expand"
	tester, actions := render(t, model, false)

	// Quiet until the pointer is in the row: the controls keep their place
	// but take no input.
	if err := tester.Click("Folders: New folder"); err == nil {
		t.Fatal("a hidden eyebrow control was clickable")
	}
	label, ok := tester.Find("Folders")
	if !ok {
		t.Fatal("the folders label is missing")
	}
	tester.MoveTo(ui.Point{X: label.X + label.W/2, Y: label.Y + label.H/2})
	tester.Frame()
	if err := tester.Click("Folders: New folder"); err != nil {
		t.Fatalf("new folder after hover: %v", err)
	}
	if err := tester.Click("Folders: Collapse"); err != nil {
		t.Fatalf("collapse after hover: %v", err)
	}
	want := []Action{{Kind: NewFolder}, {Kind: ToggleFolders}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestCollapsedSectionsHideTheirRows(t *testing.T) {
	model := testModel()
	model.FoldersCollapsed = true
	tester, _ := render(t, model, false)
	if tester.HasText("Journal") || tester.HasText("Roadmap") {
		t.Fatal("a collapsed folder section still lists its rows")
	}
	if !tester.HasText("Folders") {
		t.Fatal("a collapsed section lost its label")
	}
}

// A query row sits with the other collections, after the built-in rows and
// before the types: selecting it is the same intent a collection row emits.
func TestQueriesSectionDispatchesSelection(t *testing.T) {
	model := testModel()
	model.Queries = []Collection{
		{ID: "query:Queries/Work.md", Label: "Work"},
		{ID: "query:Queries/Projects.md", Label: "Projects", Selected: true},
	}
	tester, actions := render(t, model, false)

	inbox, ok := tester.Find("Inbox")
	if !ok {
		t.Fatalf("the collections section is missing; texts=%v", tester.Texts())
	}
	work, ok := tester.Find("Work")
	if !ok {
		t.Fatalf("the query row is missing; texts=%v", tester.Texts())
	}
	if !tester.HasText("Queries") {
		t.Fatal("the queries section has no label")
	}
	types, ok := tester.Find("Types")
	if !ok {
		t.Fatal("the types section is missing")
	}
	if !(inbox.Y < work.Y && work.Y < types.Y) {
		t.Fatalf("query row at y=%.1f is not between collections (%.1f) and types (%.1f)", work.Y, inbox.Y, types.Y)
	}
	click(t, tester, "Work")
	want := []Action{{Kind: SelectCollection, CollectionID: "query:Queries/Work.md"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestCollapsedQueriesSectionHidesItsRows(t *testing.T) {
	model := testModel()
	model.Queries = []Collection{{ID: "query:Queries/Work.md", Label: "Work"}}
	model.QueriesCollapsed = true
	tester, _ := render(t, model, false)
	if tester.HasText("Work") {
		t.Fatal("a collapsed queries section still lists its rows")
	}
	if !tester.HasText("Queries") {
		t.Fatal("a collapsed queries section lost its label")
	}
}

func TestQueriesSectionLabelTogglesTheSection(t *testing.T) {
	model := testModel()
	model.Queries = []Collection{{ID: "query:Queries/Work.md", Label: "Work"}}
	model.Labels.Collapse = "Collapse"
	model.Labels.Expand = "Expand"
	tester, actions := render(t, model, false)

	label, ok := tester.Find("Queries")
	if !ok {
		t.Fatal("the queries label is missing")
	}
	tester.MoveTo(ui.Point{X: label.X + label.W/2, Y: label.Y + label.H/2})
	tester.Frame()
	if err := tester.Click("Queries: Collapse"); err != nil {
		t.Fatalf("collapse the queries section: %v", err)
	}
	want := []Action{{Kind: ToggleQueries}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// dragFrom presses at from, crosses to to, and releases there.
func dragFrom(tester *ui.Tester, fromX, fromY, toX, toY float32) {
	tester.Press(ui.Point{X: fromX, Y: fromY}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.MoveTo(ui.Point{X: fromX + (toX-fromX)*f, Y: fromY + (toY-fromY)*f})
	}
	tester.Release(ui.Point{X: toX, Y: toY})
}

func TestFolderRowTakesADroppedNote(t *testing.T) {
	model := testModel()
	model.Tree = []TreeRow{
		{Path: "Inbox note.md", Title: "Inbox note"},
		{Path: "Box", Title: "Box", Directory: true},
	}
	tester, actions := render(t, model, false)
	note, ok := tester.Find("Inbox note")
	if !ok {
		t.Fatal("the note row is missing")
	}
	folder, ok := tester.Find("Box")
	if !ok {
		t.Fatal("the folder row is missing")
	}
	dragFrom(tester, note.X+note.W/2, note.Y+note.H/2, folder.X+folder.W/2, folder.Y+folder.H/2)
	tester.Frame()

	want := []Action{{Kind: MoveInto, Path: "Inbox note.md", TargetPath: "Box"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestFolderRowRefusesItsOwnSubtree(t *testing.T) {
	model := testModel()
	model.Tree = []TreeRow{
		{Path: "Box", Title: "Box", Directory: true, Expanded: true},
		{Path: "Box/Roadmap.md", Title: "Roadmap", Depth: 1},
		{Path: "Box/Sub", Title: "Sub", Depth: 1, Directory: true},
	}
	tester, actions := render(t, model, false)
	sub, _ := tester.Find("Sub")
	folder, _ := tester.Find("Box")
	dragFrom(tester, sub.X+sub.W/2, sub.Y+sub.H/2, folder.X+folder.W/2, folder.Y+folder.H/2)
	tester.Frame()
	if len(*actions) != 0 {
		t.Fatalf("a folder took its own child: %+v", *actions)
	}
}

func TestNoteRowMenuOffersOpenAndCopyPath(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	if err := tester.RightClick("Roadmap"); err != nil {
		t.Fatalf("right click the row: %v", err)
	}
	tester.Frame()
	want := []string{i18n.CommonOpen(), "-", i18n.FilesRenameTitle(), "-", i18n.CommonCopyLink(), i18n.DocumentCopyPathMenu(), "-", i18n.CommonMoveToTrash()}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(i18n.DocumentCopyPathMenu()); err != nil {
		t.Fatalf("choose copy path: %v", err)
	}
	tester.Frame()
	if want := []Action{{Kind: CopyPath, Path: "Projects/Roadmap.md"}}; !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestFolderRowMenuCreatesInside(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	if err := tester.RightClick("Journal"); err != nil {
		t.Fatalf("right click the folder: %v", err)
	}
	tester.Frame()
	want := []string{i18n.CommonExpand(), "-", i18n.DocumentNew(), i18n.FilesNewFolderMenu(), "-", i18n.FilesRenameTitle(), "-", i18n.DocumentCopyPathMenu(), "-", i18n.CommonMoveToTrash()}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(i18n.DocumentNew()); err != nil {
		t.Fatalf("choose new note: %v", err)
	}
	tester.Frame()
	if want := []Action{{Kind: NewNoteIn, Path: "Journal"}}; !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// dragOnto presses at from and moves onto to, without letting go.
func dragOnto(tester *ui.Tester, fromX, fromY, toX, toY float32) {
	tester.Press(ui.Point{X: fromX, Y: fromY}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.MoveTo(ui.Point{X: fromX + (toX-fromX)*f, Y: fromY + (toY-fromY)*f})
	}
}

// The part of a row a drag points at says where the item goes: the middle of a
// folder is inside it, the bands above and below are beside it, in the folder
// that holds the row.
func TestTheRowBandChoosesTheFolderTheDropLandsIn(t *testing.T) {
	model := testModel()
	model.Tree = []TreeRow{
		{Path: "Box", Title: "Box", Directory: true, Expanded: true},
		{Path: "Box/Nested", Title: "Nested", Depth: 1, Directory: true},
		{Path: "Box/Deep note.md", Title: "Deep note", Depth: 1},
		{Path: "Loose note.md", Title: "Loose note"},
		{Path: "Second note.md", Title: "Second note"},
	}
	cases := []struct {
		name   string
		from   string
		row    string
		offset float32
		want   string
	}{
		{name: "inside a folder", from: "Deep note", row: "Nested", offset: 0.5, want: "Box/Nested"},
		{name: "above a folder", from: "Loose note", row: "Nested", offset: 0.05, want: "Box"},
		{name: "below a folder", from: "Loose note", row: "Nested", offset: 0.95, want: "Box"},
		{name: "above a note", from: "Deep note", row: "Loose note", offset: 0.05, want: ""},
		{name: "below a note", from: "Deep note", row: "Loose note", offset: 0.95, want: ""},
	}
	paths := map[string]string{"Deep note": "Box/Deep note.md", "Loose note": "Loose note.md"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tester, actions := render(t, model, false)
			source, ok := tester.Find(tc.from)
			if !ok {
				t.Fatalf("the row to drag, %q, is missing", tc.from)
			}
			target, ok := tester.Find(tc.row)
			if !ok {
				t.Fatalf("the row %q is missing", tc.row)
			}
			dragFrom(tester, source.X+source.W/2, source.Y+source.H/2,
				target.X+target.W/2, target.Y+target.H*tc.offset)
			tester.Frame()
			want := []Action{{Kind: MoveInto, Path: paths[tc.from], TargetPath: tc.want}}
			if !reflect.DeepEqual(*actions, want) {
				t.Fatalf("actions = %+v, want %+v", *actions, want)
			}
		})
	}
}

// A drop that would not move anything is not a drop.
func TestARowRefusesWhatIsAlreadyBesideIt(t *testing.T) {
	model := testModel()
	model.Tree = []TreeRow{
		{Path: "Box", Title: "Box", Directory: true, Expanded: true},
		{Path: "Box/Sibling.md", Title: "Sibling", Depth: 1},
		{Path: "Box/Holder", Title: "Holder", Depth: 1, Directory: true},
	}
	tester, actions := render(t, model, false)
	note, _ := tester.Find("Sibling")
	holder, _ := tester.Find("Holder")
	// The band above Holder means "in Box", which is where the note already is.
	dragFrom(tester, note.X+note.W/2, note.Y+note.H/2,
		holder.X+holder.W/2, holder.Y+holder.H*0.05)
	tester.Frame()
	if len(*actions) != 0 {
		t.Fatalf("a move that changes nothing was dropped: %+v", *actions)
	}
}

// Resting a drag on a closed folder opens it, so a note deeper down can be
// reached without letting go.
func TestRestingOnAClosedFolderOpensIt(t *testing.T) {
	model := testModel()
	drop := &DropState{}
	model.Drop = drop
	model.Tree = []TreeRow{
		{Path: "Inbox note.md", Title: "Inbox note"},
		{Path: "Box", Title: "Box", Directory: true},
	}
	tester, actions := render(t, model, false)
	note, _ := tester.Find("Inbox note")
	box, ok := tester.Find("Box")
	if !ok {
		t.Fatal("the closed folder is missing")
	}

	dragOnto(tester, note.X+note.W/2, note.Y+note.H/2, box.X+box.W/2, box.Y+box.H/2)
	tester.Frame()
	if len(*actions) != 0 {
		t.Fatalf("the folder opened at once: %+v", *actions)
	}
	tester.Advance(2 * springDelay)
	tester.Frame()
	want := []Action{{Kind: ExpandFolder, Path: "Box"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}

	// The host opens it; the row that shows it open stops the spring, so the
	// folder does not keep asking to open.
	model.Tree[1].Expanded = true
	tester.Frame()
	if drop.SpringPath != "" {
		t.Fatalf("the spring stayed armed on %q", drop.SpringPath)
	}
	tester.Advance(3 * springDelay)
	tester.Frame()
	if len(*actions) != 1 {
		t.Fatalf("the folder asked to open again: %+v", *actions)
	}
}

// A drag that crosses a closed folder without resting on it leaves it closed.
func TestPassingOverAClosedFolderLeavesItClosed(t *testing.T) {
	model := testModel()
	drop := &DropState{}
	model.Drop = drop
	model.Tree = []TreeRow{
		{Path: "Inbox note.md", Title: "Inbox note"},
		{Path: "Box", Title: "Box", Directory: true},
	}
	tester, actions := render(t, model, false)
	note, _ := tester.Find("Inbox note")
	box, _ := tester.Find("Box")

	// Rest on the folder, then leave it before the wait is over.
	dragOnto(tester, note.X+note.W/2, note.Y+note.H/2, box.X+box.W/2, box.Y+box.H/2)
	tester.Frame()
	tester.Advance(springDelay / 3)
	tester.MoveTo(ui.Point{X: box.X + box.W/2, Y: note.Y + note.H/2})
	tester.Frame()
	if drop.SpringPath != "" {
		t.Fatalf("the spring stayed armed on %q after the drag left it", drop.SpringPath)
	}
	tester.Advance(3 * springDelay)
	tester.Frame()
	if len(*actions) != 0 {
		t.Fatalf("a folder the drag only crossed opened: %+v", *actions)
	}
}

func menuHas(tester *ui.Tester, label string) bool {
	for _, item := range tester.Menu() {
		if item == label {
			return true
		}
	}
	return false
}

// reopenMenu right-clicks the row again after a menu was closed or a disabled
// item was refused, which leaves the menu open.
func reopenMenu(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	tester.CloseMenu()
	tester.Frame()
	if err := tester.RightClick(label); err != nil {
		t.Fatalf("right click %q: %v", label, err)
	}
	tester.Frame()
}

func TestNoteRowMoveToListsFoldersAndDisablesItsParent(t *testing.T) {
	model := testModel()
	model.MoveFolders = func() []string {
		return []string{"Projects", "Projects/Archive", "Journal"}
	}
	tester, actions := render(t, model, false)
	if err := tester.RightClick("Roadmap"); err != nil {
		t.Fatalf("right click the row: %v", err)
	}
	tester.Frame()
	if !menuHas(tester, i18n.CommonMoveTo()) {
		t.Fatalf("menu has no %q: %q", i18n.CommonMoveTo(), tester.Menu())
	}

	// The folder holding the note is shown but changing nothing is refused.
	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), "Projects"); err == nil ||
		!strings.Contains(err.Error(), "disabled") {
		t.Fatalf("the note's own parent was not disabled: %v", err)
	}
	reopenMenu(t, tester, "Roadmap")

	// Only folders are listed: the note's own path is not an entry.
	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), "Projects/Roadmap.md"); err == nil {
		t.Fatal("the move menu listed a note")
	}
	reopenMenu(t, tester, "Roadmap")

	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), "Projects/Archive"); err != nil {
		t.Fatalf("choose Archive: %v; menu=%q", err, tester.Menu())
	}
	tester.Frame()
	want := []Action{{Kind: MoveInto, Path: "Projects/Roadmap.md", TargetPath: "Projects/Archive"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestFolderRowMoveToRefusesItsSubtreeAndOffersSiblingAndRoot(t *testing.T) {
	model := testModel()
	model.Tree = []TreeRow{
		{Path: "Parent", Title: "Parent", Directory: true, Expanded: true},
		{Path: "Parent/Box", Title: "Box", Depth: 1, Directory: true},
		{Path: "Parent/Box/Deep", Title: "Deep", Depth: 2, Directory: true},
		{Path: "Parent/Sibling", Title: "Sibling", Depth: 1, Directory: true},
	}
	model.MoveFolders = func() []string {
		return []string{"Parent", "Parent/Box", "Parent/Box/Deep", "Parent/Sibling"}
	}
	tester, actions := render(t, model, false)
	if err := tester.RightClick("Box"); err != nil {
		t.Fatalf("right click the folder: %v", err)
	}
	tester.Frame()

	// The folder cannot land in itself or in its own descendant.
	for _, target := range []string{"Parent/Box", "Parent/Box/Deep"} {
		if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), target); err == nil {
			t.Fatalf("a folder was offered its own subtree at %q", target)
		}
		reopenMenu(t, tester, "Box")
	}
	// Its current parent is shown, disabled.
	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), "Parent"); err == nil ||
		!strings.Contains(err.Error(), "disabled") {
		t.Fatalf("the folder's own parent was not disabled: %v", err)
	}
	reopenMenu(t, tester, "Box")

	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), "Parent/Sibling"); err != nil {
		t.Fatalf("choose the sibling: %v; menu=%q", err, tester.Menu())
	}
	tester.Frame()
	if want := []Action{{Kind: MoveInto, Path: "Parent/Box", TargetPath: "Parent/Sibling"}}; !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
	reopenMenu(t, tester, "Box")

	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), i18n.CommonVaultRoot()); err != nil {
		t.Fatalf("choose the vault root: %v; menu=%q", err, tester.Menu())
	}
	tester.Frame()
	want := []Action{
		{Kind: MoveInto, Path: "Parent/Box", TargetPath: "Parent/Sibling"},
		{Kind: MoveInto, Path: "Parent/Box"},
	}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

func TestMoveToOffersTheRootOnlyForANestedNote(t *testing.T) {
	model := testModel()
	model.Tree = []TreeRow{
		{Path: "Loose.md", Title: "Loose"},
		{Path: "Box", Title: "Box", Directory: true, Expanded: true},
		{Path: "Box/Nested.md", Title: "Nested", Depth: 1},
	}
	model.MoveFolders = func() []string { return []string{"Box"} }
	tester, actions := render(t, model, false)

	if err := tester.RightClick("Loose"); err != nil {
		t.Fatalf("right click the rooted note: %v", err)
	}
	tester.Frame()
	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), i18n.CommonVaultRoot()); err == nil {
		t.Fatal("a rooted note was offered the vault root")
	}
	reopenMenu(t, tester, "Nested")

	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), i18n.CommonVaultRoot()); err != nil {
		t.Fatalf("choose the vault root: %v; menu=%q", err, tester.Menu())
	}
	tester.Frame()
	want := []Action{{Kind: MoveInto, Path: "Box/Nested.md"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// The brand row names the vault the user opened, not the application: the
// panel is showing one vault's tree, so the name over it is that vault's.
func TestTheBrandNamesTheVault(t *testing.T) {
	shown := func(model ViewModel) []string {
		var out []string
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 10)).Children(func() {
				brandRow(model, Labels{}, nil, func(Action) {})
			})
		}, 340, 60, ui.TesterOptions{})
		tt.Frame()
		out = tt.Texts()
		return out
	}
	if texts := shown(ViewModel{VaultName: "atlas", AppName: "Muse", Width: FixedWidth(340)}); !contains(texts, "atlas") || contains(texts, "Muse") {
		t.Fatalf("the brand showed %q, want the vault's name", texts)
	}
	// With no vault open there is nothing but the application to name.
	if texts := shown(ViewModel{AppName: "Muse", Width: FixedWidth(340)}); !contains(texts, "Muse") {
		t.Fatalf("the brand showed %q, want the application", texts)
	}
}

// The badge, the name and the menu are one group: set in over the row icons,
// close to each other, so the row reads as one thing rather than three.
func TestTheBrandIsOneGroup(t *testing.T) {
	model := ViewModel{VaultName: "atlas", Width: FixedWidth(340)}
	var rects brandRects
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 10)).Children(func() {
			rects = brandRow(model, Labels{}, nil, func(Action) {})
		})
	}, 340, 60, ui.TesterOptions{})
	tt.Frame()

	if !rects.nameShown {
		t.Fatalf("the name is hidden at %v wide", model.Width.Peek())
	}
	badge, name, menu := rects.badge.Bounds(), rects.name.Bounds(), rects.menu.Bounds()
	if badge.W != brandBadge || badge.H != brandBadge {
		t.Fatalf("the badge is %vx%v, want %v", badge.W, badge.H, brandBadge)
	}
	// The panel pads 10 and a navigation row pads 8 for its contents: the badge
	// stands in that column, not out at the panel's edge.
	// The pill sits where a row's plate does (the panel pads 10) and pads its
	// own contents 6: the badge lands a little left of a row's icon column.
	if want := float32(16); diff(badge.X, want) > 1 {
		t.Fatalf("the badge starts at %v, want %v", badge.X, want)
	}
	if gap := name.X - (badge.X + badge.W); gap < 0 || gap > 8 {
		t.Fatalf("the name is %v from the badge", gap)
	}
	if gap := menu.X - (name.X + name.W); gap < 0 || gap > 10 {
		t.Fatalf("the menu is %v from the name", gap)
	}
}

func diff(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// The badge, the name and the chevron are one control: the pointer anywhere in
// the pill lights all of it, not just the chevron the menu hangs off.
func TestTheWholeBrandPillLightsUp(t *testing.T) {
	model := ViewModel{VaultName: "atlas", VaultPath: "/notes/atlas", Width: FixedWidth(340)}
	var rects brandRects
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		// TODO(mygo 1.0): .Background(theme.Paper(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Paper(c.Theme().Dark)), style.Padding(0, 10)).Children(func() {
			rects = brandRow(model, Labels{}, nil, func(Action) {})
		})
	}, 340, 80, ui.TesterOptions{})
	tt.Frame()
	if !rects.nameShown {
		t.Fatal("no name to hover")
	}
	page := tt.Image()
	at := func(x, y float32) color.RGBA { return page.RGBAAt(int(x), int(y)) }

	badge, name, menu := rects.badge.Bounds(), rects.name.Bounds(), rects.menu.Bounds()
	// Before the pointer, the pill has no plate of its own.
	restPad := at(badge.X-3, badge.Y+badge.H/2)

	// Hover the name — the middle of the pill, not the chevron.
	nameMid := ui.Point{X: name.X + name.W/2, Y: name.Y + name.H/2}
	tt.MoveTo(ui.Point{X: nameMid.X, Y: nameMid.Y})
	tt.Frame()
	hovered := tt.Image()
	hoverPad := hovered.RGBAAt(int(badge.X-3), int(badge.Y+badge.H/2))

	if hoverPad == restPad {
		t.Fatalf("hovering the name left the pill unpainted: both %v", restPad)
	}
	// And the chevron's side of the pill carries the same plate: one pill, not
	// a lit button beside plain text.
	hoverChevron := hovered.RGBAAt(int(menu.X+menu.W+3), int(menu.Y+menu.H/2))
	if hoverChevron != hoverPad {
		t.Fatalf("the plate reads %v at the badge and %v at the chevron", hoverPad, hoverChevron)
	}
	if hoverChevron == restPad {
		t.Fatalf("the chevron's side never lit: %v", hoverChevron)
	}
}

// trashRect finds the footer's trash target. Its label is always set for
// assistive technology, so the rect is the target at rest as well as armed.
func trashRect(t *testing.T, tester *ui.Tester) ui.Rect {
	t.Helper()
	rect, ok := tester.Find(i18n.CommonMoveToTrash())
	if !ok {
		t.Fatalf("the trash target is missing; texts=%v", tester.Texts())
	}
	return rect
}

// TestTrashTargetIsArmedOnlyWhileADragIsOverIt: the armed look is asked of the
// toolkit every frame, so it starts when the drag arrives and is gone on the
// frame the press ends — there is no state for a missed cleanup to leave armed.
func TestTrashTargetIsArmedOnlyWhileADragIsOverIt(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	rest := trashRect(t, tester)
	settings, ok := tester.Find("Settings")
	if !ok {
		t.Fatal("the settings button is missing")
	}
	if rest.W != settings.W || rest.H != settings.H {
		t.Fatalf("trash target is %vx%v beside the %vx%v settings button", rest.W, rest.H, settings.W, settings.H)
	}
	restPixel := tester.Image().RGBAAt(int(rest.X)+3, int(rest.Y+rest.H/2))

	note, ok := tester.Find("Roadmap")
	if !ok {
		t.Fatal("the note row is missing")
	}
	dragOnto(tester, note.X+note.W/2, note.Y+note.H/2, rest.X+rest.W/2, rest.Y+rest.H/2)
	tester.Frame()

	armed := trashRect(t, tester)
	if armed.W <= rest.W {
		t.Fatalf("the armed target is %v wide, not wider than the quiet %v", armed.W, rest.W)
	}
	armedPixel := tester.Image().RGBAAt(int(rest.X)+3, int(rest.Y+rest.H/2))
	if armedPixel == restPixel {
		t.Fatalf("the armed target paints the same pixel %v as at rest", restPixel)
	}

	tester.CancelPress()
	tester.Frame()
	quiet := trashRect(t, tester)
	if quiet.W != rest.W || quiet.H != rest.H {
		t.Fatalf("the target stayed armed after the press ended: %vx%v, want %vx%v", quiet.W, quiet.H, rest.W, rest.H)
	}
	// Move off the button so its ordinary hover plate is not mistaken for the
	// armed plate; the width above already says the drag state is gone.
	tester.MoveTo(ui.Point{X: 5, Y: 300})
	tester.Frame()
	quietPixel := tester.Image().RGBAAt(int(rest.X)+3, int(rest.Y+rest.H/2))
	if quietPixel != restPixel {
		t.Fatalf("the target's plate stayed after the press ended: %v, want %v", quietPixel, restPixel)
	}
	if len(*actions) != 0 {
		t.Fatalf("cancelling the drag dispatched %+v", *actions)
	}
}

// TestTrashTargetTakesTheTabStripsNoteDrag: the strip carries a Note with the
// document's path and its tab id, and the same footer zone takes it — the
// target needs no tab-specific path.
func TestTrashTargetTakesTheTabStripsNoteDrag(t *testing.T) {
	var actions []Action
	tester := ui.NewTesterWith(func() {
		ui.Column().Children(func() {
			dnd.Carries(ui.Box().Style(style.Width(style.Fill), style.Height(rowHeight)).Label("tab drag"),
				dnd.Item{Kind: dnd.Note, ID: "Projects/Roadmap.md", Tab: "tab-1", Label: "Roadmap"}, "tabs")
			RenderView(testModel(), func(action Action) { actions = append(actions, action) })
		})
	}, 320, 640, ui.TesterOptions{})
	tester.Frame()

	source, ok := tester.Find("tab drag")
	if !ok {
		t.Fatal("the tab drag source is missing")
	}
	target := trashRect(t, tester)
	dragFrom(tester, source.X+source.W/2, source.Y+source.H/2,
		target.X+target.W/2, target.Y+target.H/2)
	tester.Frame()

	want := []Action{{Kind: Trash, Path: "Projects/Roadmap.md"}}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// The row menu's trash entry is its last item, after the host commands that
// still act on the row, and chooses the same Trash action the drop emits.
func TestRowMenuTrashIsLastAndDispatchesTheSameAction(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	if err := tester.RightClick("Roadmap"); err != nil {
		t.Fatalf("right click the row: %v", err)
	}
	tester.Frame()
	menu := tester.Menu()
	if len(menu) == 0 || menu[len(menu)-1] != i18n.CommonMoveToTrash() {
		t.Fatalf("menu = %q, want %q last", menu, i18n.CommonMoveToTrash())
	}
	if err := tester.ChooseMenuItem(i18n.CommonMoveToTrash()); err != nil {
		t.Fatalf("choose trash: %v; menu=%q", err, tester.Menu())
	}
	tester.Frame()
	if want := []Action{{Kind: Trash, Path: "Projects/Roadmap.md"}}; !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}

	// A folder offers it too and names the folder's own path.
	reopenMenu(t, tester, "Journal")
	if menu := tester.Menu(); len(menu) == 0 || menu[len(menu)-1] != i18n.CommonMoveToTrash() {
		t.Fatalf("folder menu = %q, want %q last", menu, i18n.CommonMoveToTrash())
	}
	if err := tester.ChooseMenuItem(i18n.CommonMoveToTrash()); err != nil {
		t.Fatalf("choose trash on the folder: %v; menu=%q", err, tester.Menu())
	}
	tester.Frame()
	want := []Action{
		{Kind: Trash, Path: "Projects/Roadmap.md"},
		{Kind: Trash, Path: "Journal"},
	}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// A section line is faint and stops short of the rows it separates: 9% black
// at the full width read as a border between two panels.
func TestSectionDividersAreFaintAndInset(t *testing.T) {
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		// TODO(mygo 1.0): .Background(theme.Paper(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Paper(c.Theme().Dark)), style.Padding(0, 10)).Children(func() {
			divider()
		})
	}, 280, 40, ui.TesterOptions{})
	tt.Frame()
	img := tt.Image()

	// The band is 40 high with an 8 margin above the line, and the line is inset
	// from the panel's padded edge on both sides.
	mid := 8
	ink := img.RGBAAt(10+dividerInset+4, mid)
	page := img.RGBAAt(10+dividerInset-4, mid)
	if ink == page {
		t.Fatalf("the divider is not painted: both %v", page)
	}
	// Left of the inset and past it, the line is absent.
	if got := img.RGBAAt(10+2, mid); got != page {
		t.Fatalf("the divider starts too far left: %v at the panel edge", got)
	}
	if got := img.RGBAAt(280-10-2, mid); int(page.R)-int(got.R) > 1 {
		t.Fatalf("the divider runs to the right edge: %v", got)
	}
	// Fainter than the old 9% black, and still a line: 5% vanished into the
	// sidebar's translucent paper, which is how the divider disappeared.
	delta := int(page.R) - int(ink.R)
	if delta < 8 || delta > 22 {
		t.Fatalf("the divider darkens the page by %d, want a visible 8-22", delta)
	}
}

// Every row spends the disclosure slot, so the collections, the folders and the
// notes all keep one icon column and a level of depth adds exactly one slot.
func TestEveryRowKeepsOneIconColumn(t *testing.T) {
	tester, _ := render(t, testModel(), false)
	img := tester.Image()

	// The row's icon is the first ink past its own left padding (a folder's
	// chevron lives inside that padding, left of the icon).
	iconColumn := func(label string) int {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q is missing", label)
		}
		y := int(rect.Y + rect.H/2)
		// The row's fill now stops short of its trailing edge for the bar;
		// sample the page in the row's own leading padding instead.
		page := img.RGBAAt(int(rect.X)+4, y)
		for x := int(rect.X) + 8; x < int(rect.X)+int(rect.W)-4; x++ {
			c := img.RGBAAt(x, y)
			if page.R-c.R > 20 || c.R-page.R > 20 || page.G-c.G > 20 || c.G-page.G > 20 {
				return x
			}
		}
		t.Fatalf("row %q has no icon ink", label)
		return 0
	}

	collection := iconColumn("Inbox")
	folder := iconColumn("Projects")
	if folder != collection {
		t.Fatalf("a folder's icon starts at %d, the collection's at %d", folder, collection)
	}
	// A note one level down is one slot further in. A pixel either way is the
	// two glyphs' own antialiasing, not the layout.
	note := iconColumn("Roadmap")
	if got, want := note-collection, int(rowIndent); diff(float32(got), float32(want)) > 1 {
		t.Fatalf("a depth-1 note's icon is %d past the collection's, want %d", got, want)
	}
}

// A selected row is a quiet fill: at the theme's full 7.5% the row read as a
// block beside the hover tint rather than the same surface, one shade up.
func TestTheSelectedRowIsAQuietFill(t *testing.T) {
	tester, _ := render(t, testModel(), false)
	img := tester.Image()
	rect, ok := tester.Find("Inbox")
	if !ok || !testModel().Collections[0].Selected {
		t.Fatal("the selected collection row is missing")
	}
	y := int(rect.Y + rect.H/2)
	fill := img.RGBAAt(int(rect.X)+int(rect.W)/2, y)
	// The panel's own padding, just left of the row's plate.
	page := img.RGBAAt(int(rect.X)-4, y)
	delta := int(page.R) - int(fill.R)
	if delta < 4 {
		t.Fatalf("the selected row is %d under the page: not a selection any more", delta)
	}
	if delta > 13 {
		t.Fatalf("the selected row is %d under the page: heavier than the hover fill", delta)
	}

	// A selected note in the tree wears the same fill as a selected collection:
	// the tree used the theme's full tint while the collections had the faded
	// one, so the row below looked heavier than the row above.
	note, ok := tester.Find("Roadmap")
	if !ok {
		t.Fatal("the selected note row is missing")
	}
	noteFill := img.RGBAAt(int(note.X+note.W)/2, int(note.Y+note.H/2))
	if noteFill != fill {
		t.Fatalf("the selected note reads %v, the selected collection %v", noteFill, fill)
	}
}

// treeTester renders the tree alone at width, so a row's text order and edges
// can be read without the sidebar's header and footer around it.
func treeTester(t *testing.T, rows []TreeRow, width int) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 10)).Children(func() {
			treeRows(rows, nil, nil, nil, nil, Labels{}, func(Action) {})
		})
	}, float32(width), 200, ui.TesterOptions{})
	tt.Frame()
	return tt
}

// hoverTitle puts the pointer on a row so the marks it shows only on hover
// appear, and frames once more so the row is drawn hovered.
func hoverTitle(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	box, ok := tt.Find(title)
	if !ok {
		t.Fatalf("row %q missing", title)
	}
	tt.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	tt.Frame()
}

// A folder's count is the row's last word and keeps the content edge: what the
// title cannot use is trimmed first, the number is not pushed out.
func TestAFolderRowShowsItsCountAtTheRightEdge(t *testing.T) {
	tt := treeTester(t, []TreeRow{
		{Path: "Projects", Title: "Projects", Directory: true, Expanded: true, Count: 3},
	}, 320)
	hoverTitle(t, tt, "Projects")

	texts := tt.Texts()
	if len(texts) == 0 || texts[len(texts)-1] != "3" {
		t.Fatalf("the count is not the row's last text: %q", texts)
	}
	count, ok := tt.Find("3")
	if !ok {
		t.Fatalf("the count is missing; texts=%q", texts)
	}
	// The panel pads 10 and the row pads 8; the count carries its own 4 inside
	// its box, so its ink ends a further 4 in.
	const want = 320 - 10 - 8
	if right := count.X + count.W; diff(right, want) > 1 {
		t.Fatalf("the count ends at %.1f, want %.1f", right, float32(want))
	}
	if count.X <= 10+8 {
		t.Fatalf("the count starts at %.1f, outside the row's content", count.X)
	}
}

// A folder with nothing in it has nothing to say at its edge.
func TestAFolderWithoutChildrenShowsNoCount(t *testing.T) {
	tt := treeTester(t, []TreeRow{
		{Path: "Journal", Title: "Journal", Directory: true},
	}, 320)
	if _, ok := tt.Find("0"); ok {
		t.Fatalf("an empty folder painted a count; texts=%q", tt.Texts())
	}
}

// The count keeps its width while the title gives way: a name too long for the
// row ellipsises instead of carrying the number off the content edge.
func TestALongFolderTitleYieldsToTheCount(t *testing.T) {
	long := strings.Repeat("A folder name that cannot fit ", 8)
	tt := treeTester(t, []TreeRow{
		{Path: "Long", Title: long, Directory: true, Count: 12},
	}, 220)
	hoverTitle(t, tt, long)

	count, ok := tt.Find("12")
	if !ok {
		t.Fatalf("the count fell off the row; texts=%q", tt.Texts())
	}
	// The panel pads 10 and the row pads 8, even when the title is oversized;
	// the count's own 4 sits inside its box.
	if right := count.X + count.W; diff(right, 220-10-8) > 1 {
		t.Fatalf("the count ends at %.1f, want the content edge %.1f", right, float32(220-10-8))
	}
	if count.W <= 0 {
		t.Fatalf("the count has no width: %+v", count)
	}
	if !tt.HasText(long) {
		t.Fatalf("the long title vanished; texts=%q", tt.Texts())
	}
}

// TestQuietGlyphsStayReadable guards theme.SidebarIconQuiet: a folder's
// disclosure chevron and its count are secondary ink, but the count is
// information a reader needs. Each glyph keeps 4.5:1 against the band in both
// appearances, which chaining another Alpha onto SidebarIcon did not. The
// footer's settings mark is the same rank, and used to be muted text with an
// alpha on it until it landed under the floor.
// minCountContrast is how faint a row's count may be: the reference's is about
// 1.9:1, so the floor sits just under it rather than at the 4.5:1 a label owes.
const minCountContrast = 1.7

func TestQuietGlyphsStayReadable(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			model := testModel()
			model.Tree = []TreeRow{{
				Path: "Vault notes", Title: "Vault notes",
				Directory: true, Expanded: true, Count: 3,
			}}
			tt := ui.NewTesterWith(func() {
				// TODO(mygo 1.0): .Background(theme.Canvas(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Canvas(dark))).Children(func() {
					RenderView(model, func(Action) {})
				})
			}, 320, 640, ui.TesterOptions{Dark: dark})
			tt.Frame()
			img := tt.Image()

			row, ok := tt.Find("Vault notes")
			if !ok {
				t.Fatalf("folder row missing; texts=%q", tt.Texts())
			}
			// Bare band left of the panel's padding, beside the row.
			band := quietLuminance(img.RGBAAt(2, int(row.Y+row.H/2)))
			// The count is a hover mark now, so the row has to be under the
			// pointer before it is drawn.
			tt.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
			tt.Frame()
			img = tt.Image()
			count, ok := tt.Find("3")
			if !ok {
				t.Fatalf("folder count missing; texts=%q", tt.Texts())
			}
			settings, ok := tt.Find(model.Labels.Settings)
			if !ok {
				t.Fatalf("footer settings glyph missing; texts=%q", tt.Texts())
			}
			// The chevron rides in the row's left padding, left of the row's
			// icon, which starts one slot in.
			glyphs := []struct {
				name string
				rect ui.Rect
				// floor is this mark's own contrast floor: a glyph that says
				// what a row is has to be read, while a count is a hint of
				// weight and the reference keeps it near 1.9:1. The floor is
				// still a test so the number cannot drift to invisible.
				floor float64
			}{
				{"chevron", ui.Rect{X: row.X, Y: row.Y, W: rowSlot, H: row.H}, 4.5},
				{"count", count, minCountContrast},
				{"footer settings", settings, 4.5},
			}
			for _, glyph := range glyphs {
				ink := quietInk(img, glyph.rect, dark)
				if ratio := quietContrast(quietLuminance(ink), band); ratio < glyph.floor {
					t.Fatalf("%s: the ink furthest from the band has %.2f:1, want at least %.1f:1", glyph.name, ratio, glyph.floor)
				}
			}
		})
	}
}

// quietInk is the pixel of the glyph that stands furthest from its band: the
// brightest in dark mode, the darkest in light mode.
func quietInk(img *image.RGBA, r ui.Rect, dark bool) color.RGBA {
	best := img.RGBAAt(int(r.X), int(r.Y))
	bestL := quietLuminance(best)
	for y := int(r.Y); y < int(math.Ceil(float64(r.Y+r.H))); y++ {
		for x := int(r.X); x < int(math.Ceil(float64(r.X+r.W))); x++ {
			c := img.RGBAAt(x, y)
			l := quietLuminance(c)
			if dark && l > bestL || !dark && l < bestL {
				best, bestL = c, l
			}
		}
	}
	return best
}

func quietContrast(a, b float64) float64 {
	if b > a {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

func quietLuminance(c color.RGBA) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// TestTypeRowMenuOffersIconAndBothRenames: a type row changes how a type is
// shown, and offers the vault-wide rename beside the display-only one.
func TestTypeRowMenuOffersIconAndBothRenames(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	if err := tester.RightClick("Projects"); err != nil {
		t.Fatalf("right click the type row: %v", err)
	}
	tester.Frame()
	want := []string{i18n.SidebarTypeChangeIcon(), i18n.SidebarTypeRename(), i18n.SidebarTypeRenameEverywhere()}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(i18n.SidebarTypeChangeIcon()); err != nil {
		t.Fatalf("choose change icon: %v", err)
	}
	tester.Frame()
	if err := tester.RightClick("Projects"); err != nil {
		t.Fatalf("right click the type row again: %v", err)
	}
	tester.Frame()
	if err := tester.ChooseMenuItem(i18n.SidebarTypeRename()); err != nil {
		t.Fatalf("choose rename: %v", err)
	}
	tester.Frame()
	if err := tester.RightClick("Projects"); err != nil {
		t.Fatalf("right click the type row a third time: %v", err)
	}
	tester.Frame()
	if err := tester.ChooseMenuItem(i18n.SidebarTypeRenameEverywhere()); err != nil {
		t.Fatalf("choose the vault-wide rename: %v", err)
	}
	tester.Frame()
	wantActions := []Action{
		{Kind: ChangeTypeIcon, CollectionID: "projects"},
		{Kind: RenameType, CollectionID: "projects"},
		{Kind: RenameTypeEverywhere, CollectionID: "projects"},
	}
	if !reflect.DeepEqual(*actions, wantActions) {
		t.Fatalf("actions = %+v, want %+v", *actions, wantActions)
	}
}

// TestCollectionAndTreeRowsHaveNoTypeDisplayMenu: renaming or re-iconing a
// type is a type row's own choice; a collection and a tree row must not offer
// it, since neither is a type.
func TestCollectionAndTreeRowsHaveNoTypeDisplayMenu(t *testing.T) {
	tester, _ := render(t, testModel(), false)
	tester.RightClick("Inbox")
	tester.Frame()
	if menu := tester.Menu(); len(menu) > 0 {
		t.Fatalf("collection row offered a menu: %q", menu)
	}
	tester.CloseMenu()
	if err := tester.RightClick("Journal"); err != nil {
		t.Fatalf("right click the tree row: %v", err)
	}
	tester.Frame()
	for _, item := range tester.Menu() {
		if item == i18n.SidebarTypeChangeIcon() || item == i18n.SidebarTypeRenameEverywhere() {
			t.Fatalf("tree row menu offers a type display entry: %q", tester.Menu())
		}
	}
}

// TestTypeRenameFieldSubmitsTheDraft: Enter hands the typed name back as a
// typed action; the renderer never stores anything itself.
func TestTypeRenameFieldSubmitsTheDraft(t *testing.T) {
	model := testModel()
	model.Rename = &RenameEdit{Kind: RenameKindType, ID: "projects", Draft: "Bets"}
	tester, actions := render(t, model, false)
	field, ok := accessNamed(tester, i18n.SidebarTypeRename())
	if !ok || field.Value != "Bets" || !field.Focused {
		t.Fatalf("rename field = %+v (present=%v), want a focused field holding Bets; texts=%v", field, ok, tester.Texts())
	}
	tester.Key(0, ui.KeyEnter)
	want := []Action{{Kind: CommitRename, CollectionID: "projects", Label: "Bets"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// TestTypeRenameFieldCancelsOnEscape: Escape drops the draft.
func TestTypeRenameFieldCancelsOnEscape(t *testing.T) {
	model := testModel()
	model.Rename = &RenameEdit{Kind: RenameKindType, ID: "projects", Draft: "Bets"}
	tester, actions := render(t, model, false)
	tester.Key(0, ui.KeyEscape)
	want := []Action{{Kind: CancelRename, CollectionID: "projects"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// TestSidebarEdgesLeaveTheMaterialUntouched: the sidebar is transparent over
// the shell's material, so an edge may thin the rows but must never paint a
// colour of its own: the band at any cut edge is the material itself.
func TestSidebarEdgesLeaveTheMaterialUntouched(t *testing.T) {
	model := testModel()
	model.ScrollEdge = true
	model.Scroll = ui.NewScrollState()
	for i := 0; i < 40; i++ {
		model.Tree = append(model.Tree, TreeRow{
			Path:  fmt.Sprintf("vault/%02d.md", i),
			Title: fmt.Sprintf("Note %02d", i),
		})
	}
	material := style.RGB(120, 140, 170)
	tester := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(material)).Children(func() {
			RenderView(model, nil)
		})
	}, 320, 640)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	body := ui.Rect{W: model.Width.Peek(), H: 640}
	if body.W <= 0 || body.H <= 0 {
		t.Fatalf("the sidebar's scroll box was not measured: %+v", body)
	}
	// Sample in the body's side padding, where only the surface and an edge
	// paint: no row sits there.
	sample := func(y float32) color.RGBA {
		return tester.Image().RGBAAt(int(body.X)+2, int(y))
	}
	want := color.RGBA{R: material.R, G: material.G, B: material.B, A: 255}
	clear := func(stage string, head, foot bool) {
		t.Helper()
		at := map[string]float32{}
		if head {
			at["head"] = body.Y + 2
		}
		if foot {
			at["foot"] = body.Y + body.H - 2
		}
		for name, y := range at {
			if got := sample(y); pixelDistance(got, want) > 2 {
				t.Fatalf("%s: the %s of the band is %v, not the material %v", stage, name, got, material)
			}
		}
	}
	// At rest only the foot is cut; the first row's selected pill sits at the
	// head, so that is not a place the material shows.
	clear("at rest", false, true)

	// The wheel takes the list to its end: the top is cut, the foot settled.
	tester.Scroll(ui.Point{X: body.X + body.W/2, Y: body.Y + body.H/2}, 0, 2000)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if model.Scroll.Y() != model.Scroll.MaxY() || model.Scroll.MaxY() <= 0 {
		t.Fatalf("the fixture list did not reach its end: %+v", model.Scroll)
	}
	clear("at the end", true, false)

	// In the middle both edges have more rows beyond them.
	model.Scroll.ScrollTo(model.Scroll.X(), model.Scroll.MaxY()/2)
	tester.Frame()
	tester.Frame()
	clear("in the middle", true, true)
}

// TestTheSidebarBandDissolvesTheLastRow is the reported bug, measured: a
// scrolled list's foot is the material rather than a lighter band, and the
// row's ink inside it has moved toward that material, not toward white.
func TestTheSidebarBandDissolvesTheLastRow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			material := style.RGB(120, 140, 170)
			if dark {
				material = style.RGB(24, 27, 34)
			}
			model := testModel()
			model.Collections = nil
			model.Types = nil
			model.Tree = nil
			model.ScrollEdge = true
			model.Scroll = ui.NewScrollState()
			for i := 0; i < 60; i++ {
				model.Tree = append(model.Tree, TreeRow{
					Path:  fmt.Sprintf("vault/%02d.md", i),
					Title: fmt.Sprintf("Note %02d", i),
				})
			}
			tester := ui.NewTesterWith(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(material)).Children(func() {
					ui.Box().Style(style.Width(268), style.Height(style.Fill)).Children(func() {
						RenderView(model, nil)
					})
				})
			}, 360, 420, ui.TesterOptions{Dark: dark})
			tester.Frame()
			tester.Frame()
			// The scroll view is what the bands above and the footer below leave
			// of the 420 DIP test window: the title band and the identity row
			// start on the frame's top correction, and the footer keeps the
			// frame's bottom one. The old 640 was the window this test had
			// before the retained tester's 360x420.
			const windowH = 420
			bodyTop := theme.FrameInsets().Top + theme.ChromeBand + brandRowHeight
			body := ui.Rect{
				W: model.Width.Peek(), Y: bodyTop,
				H: windowH - bodyTop - footerHeight - theme.FrameInsets().Bottom,
			}
			if body.H <= 0 {
				t.Fatalf("the sidebar's scroll box was not measured: %+v", body)
			}
			band := float32(edgefade.SmallReach)
			bandTop := body.Y + body.H - band
			bandMid := bandTop + band/2

			// Scroll the list until a row lies across the band's middle.
			model.Scroll.ScrollTo(model.Scroll.X(), 80)
			tester.Frame()
			tester.Frame()
			target := ""
			closest := float32(math.MaxFloat32)
			for i := 0; i < 60; i++ {
				label := fmt.Sprintf("Note %02d", i)
				r, ok := tester.Find(label)
				if !ok || r.Y+r.H/2 < bandTop {
					continue
				}
				if d := float32(math.Abs(float64(r.Y + r.H/2 - bandMid))); d < closest {
					closest, target = d, label
				}
			}
			if target == "" {
				t.Fatal("no row lies at the band at the chosen scroll offset")
			}
			r, _ := tester.Find(target)
			model.Scroll.ScrollTo(model.Scroll.X(), model.Scroll.Y()+r.Y+r.H/2-bandMid)
			tester.Frame()
			tester.Frame()
			found, ok := tester.Find(target)
			if !ok || math.Abs(float64(found.Y+found.H/2-bandMid)) > 1.5 {
				t.Fatalf("%s did not land in the band: %+v, band %v..%v", target, found, bandTop, body.Y+body.H)
			}

			img := tester.Image()
			mid := int(found.Y + found.H/2)

			// The row nearest above the band is the same ink at full opacity.
			above := ui.Rect{}
			for i := 0; i < 60; i++ {
				r, ok := tester.Find(fmt.Sprintf("Note %02d", i))
				if !ok || r.Y+r.H > bandTop-2 {
					continue
				}
				if r.Y > above.Y {
					above = r
				}
			}
			if above.H == 0 {
				t.Fatal("no row stayed whole above the band")
			}
			// Ink is the darkness in light and the lightness in dark: the
			// extreme of the row's luminance, whichever side the text is on.
			extreme := func(r ui.Rect, y0, y1 int) int {
				best := 255
				if dark {
					best = 0
				}
				for y := max(y0, int(r.Y)); y < min(y1, int(r.Y+r.H)); y++ {
					for x := int(r.X); x < int(r.X+r.W); x++ {
						c := img.RGBAAt(x, y)
						l := (int(c.R) + int(c.G) + int(c.B)) / 3
						if dark && l > best || !dark && l < best {
							best = l
						}
					}
				}
				return best
			}
			aboveInk := extreme(above, int(above.Y), int(above.Y+above.H)+1)
			bandInk := extreme(found, mid-3, mid+4)
			bandBackground := img.RGBAAt(int(body.X)+2, mid)
			outside := img.RGBAAt(320, mid)
			t.Logf("sidebar %s: band background %v, material beside %v; band ink %d, ink above %d",
				name, bandBackground, outside, bandInk, aboveInk)
			if pixelDistance(bandBackground, outside) > 2 {
				t.Fatalf("the band is %v but the material beside it is %v: light was added",
					bandBackground, outside)
			}
			for _, ch := range [][2]uint8{
				{bandBackground.R, material.R}, {bandBackground.G, material.G}, {bandBackground.B, material.B},
			} {
				if ch[0] > ch[1]+1 {
					t.Fatalf("the band %v is brighter than the material %v", bandBackground, material)
				}
			}
			materialLum := (int(material.R) + int(material.G) + int(material.B)) / 3
			if dark {
				if bandInk >= aboveInk {
					t.Fatalf("the band's ink is %d, no lighter than the row above it (%d): it was covered, not dissolved",
						bandInk, aboveInk)
				}
				if bandInk < materialLum-2 {
					t.Fatalf("the band's ink %d fell past the material %d toward black", bandInk, materialLum)
				}
			} else {
				if bandInk <= aboveInk {
					t.Fatalf("the band's ink is %d, no lighter than the row above it (%d): it was covered, not dissolved",
						bandInk, aboveInk)
				}
				if bandInk > materialLum+2 {
					t.Fatalf("the band's ink %d rose past the material %d toward white", bandInk, materialLum)
				}
			}
		})
	}
}

// pixelDistance is how far two colors are, summed over the channels.

func pixelDistance(a, b color.RGBA) int {
	diff := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return diff(int(a.R)-int(b.R)) + diff(int(a.G)-int(b.G)) + diff(int(a.B)-int(b.B))
}

// TestADropOnArchiveOrTypeRowAsksForTheBusinessAction: the archive and type
// rows take a carried note, and the drop becomes one action each — archive
// writes the note's own field, the type row assigns its own type. Inbox and
// All notes take nothing yet.
func TestADropOnArchiveOrTypeRowAsksForTheBusinessAction(t *testing.T) {
	tester, actions := render(t, testModel(), false)
	find := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	source := find("Day one")
	archive := find("Archive")
	project := find("Projects")
	inbox := find("Inbox")

	dragOver(tester, source.X+40, source.Y+source.H-2, archive.X+40, archive.Y+14)
	tester.Frame()
	tester.Release(ui.Point{X: archive.X + 40, Y: archive.Y + 14})
	tester.Frame()

	dragOver(tester, source.X+40, source.Y+source.H-2, project.X+40, project.Y+14)
	tester.Frame()
	tester.Release(ui.Point{X: project.X + 40, Y: project.Y + 14})
	tester.Frame()

	var got []Action
	for _, action := range *actions {
		if action.Kind == ArchiveNote || action.Kind == AssignType {
			got = append(got, action)
		}
	}
	want := []Action{
		{Kind: ArchiveNote, Path: "Journal/Day one.md"},
		{Kind: AssignType, Path: "Journal/Day one.md", CollectionID: "projects", Label: "Projects"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the drops asked for %+v, want %+v", got, want)
	}

	// Inbox takes no drop: dragging there asks for nothing new.
	dragOver(tester, source.X+40, source.Y+source.H-2, inbox.X+40, inbox.Y+14)
	tester.Frame()
	tester.Release(ui.Point{X: inbox.X + 40, Y: inbox.Y + 14})
	tester.Frame()
	got = got[:0]
	for _, action := range *actions {
		if action.Kind == ArchiveNote || action.Kind == AssignType {
			got = append(got, action)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the inbox drop asked for %v, want only the first two drops", got)
	}
}
