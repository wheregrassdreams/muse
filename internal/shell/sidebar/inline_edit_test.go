package sidebar

import (
	"image"
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
)

// TestTypeRenameKeepsTheRowGeometry: the type row's box is the same before
// and during the edit, and the name's own glyphs keep their column, their
// size and their baseline. Only the ring is new.
func TestTypeRenameKeepsTheRowGeometry(t *testing.T) {
	labels := DefaultLabels()
	draft := "Projects"
	measure := func(edit bool) (ui.Rect, image.Rectangle, *ui.Tester) {
		t.Helper()
		var rowRect ui.Rect
		tester := ui.NewTesterWith(func() {
			ui.Column().Style(s.Padding(12)).Children(func() {
				if edit {
					rowRect = typeRenameRow(Collection{ID: "projects", Label: "Projects", Selected: true},
						&RenameEdit{Kind: RenameKindType, ID: "projects", Draft: draft}, labels, func(Action) {}).Bounds()
				} else {
					rowRect = navRow(folderIcon(Collection{}), "Projects", true, nil, navRowOptions{}, nil, nil).Bounds()
				}
			})
		}, 320, 120, ui.TesterOptions{Dark: true})
		tester.SetFocused(false)
		tester.Frame()
		tester.Frame()
		ink := labelInk(t, tester, 16, 12, 310, 44)
		if ink.Empty() {
			t.Fatalf("no label ink in the row")
		}
		return rowRect, ink, tester
	}
	restRow, restInk, _ := measure(false)
	editRow, editInk, _ := measure(true)
	if restRow != editRow {
		t.Fatalf("row rect moved on edit: rest %+v, edit %+v", restRow, editRow)
	}
	if restInk != editInk {
		t.Fatalf("label ink moved or changed on edit: rest %v, edit %v", restInk, editInk)
	}
	// The caret belongs to the same baseline as the glyphs it sits between.
	focused := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(12)).Children(func() {
			typeRenameRow(Collection{ID: "projects", Label: "Projects", Selected: true},
				&RenameEdit{Kind: RenameKindType, ID: "projects", Draft: draft}, labels, func(Action) {})
		})
	}, 320, 120, ui.TesterOptions{Dark: true})
	focused.Frame()
	caret, ok := focused.TextCaret()
	if !ok {
		t.Fatal("the field has no caret")
	}
	mid := float32(restInk.Min.Y+restInk.Max.Y) / 2
	if diff := mid - (caret.Y + caret.H/2); diff < -1 || diff > 1 {
		t.Fatalf("caret sits off the label's baseline: ink mid %v, caret mid %v", mid, caret.Y+caret.H/2)
	}
}

// TestTreeRenameKeepsTheRowGeometry: the same promise for a folder and for a
// note in the tree, whose indent and chevron must not move either.
func TestTreeRenameKeepsTheRowGeometry(t *testing.T) {
	labels := DefaultLabels()
	cases := []struct {
		name string
		row  TreeRow
	}{
		{"folder", TreeRow{Path: "Journal", Title: "Journal", Directory: true, Expanded: true, Selected: true}},
		{"note", TreeRow{Path: "Projects/Roadmap.md", Title: "Roadmap", Depth: 1, Selected: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := tc.row
			measure := func(edit bool) (ui.Rect, image.Rectangle) {
				var rowRect ui.Rect
				tester := ui.NewTesterWith(func() {
					ui.Column().Style(s.Padding(12)).Children(func() {
						if edit {
							rowRect = treeRenameRow(row, &RenameEdit{
								Kind: RenameKindTree, ID: row.Path, Draft: row.Title,
							}, labels, func(Action) {}).Bounds()
						} else {
							rowRect = treeRow(row, 0, nil, nil, func(Action) {}).Bounds()
						}
					})
				}, 320, 120, ui.TesterOptions{Dark: true})
				tester.SetFocused(false)
				tester.Frame()
				tester.Frame()
				ink := labelInk(t, tester, 16, 12, 310, 44)
				if ink.Empty() {
					t.Fatalf("no label ink in the row")
				}
				return rowRect, ink
			}
			restRow, restInk := measure(false)
			editRow, editInk := measure(true)
			if restRow != editRow {
				t.Fatalf("row rect moved on edit: rest %+v, edit %+v", restRow, editRow)
			}
			if restInk != editInk {
				t.Fatalf("label ink moved or changed on edit: rest %v, edit %v", restInk, editInk)
			}
		})
	}
}

// TestTreeRenameFieldTypesAndCommits: the row's title is a real text field.
// Select-all means typing replaces the name, as a rename does, and Enter hands
// the typed title to the host.
func TestTreeRenameFieldTypesAndCommits(t *testing.T) {
	model := testModel()
	rename := &RenameEdit{Kind: RenameKindTree, ID: "Projects/Roadmap.md", Draft: "Roadmap"}
	var actions []Action
	tester := ui.NewTesterWith(func() {
		model.Rename = rename
		RenderView(model, func(action Action) {
			actions = append(actions, action)
			switch action.Kind {
			case RenameDraft:
				rename.Draft = action.Label
			case CommitRename, CancelRename:
				rename = nil
			}
		})
	}, 320, 640, ui.TesterOptions{})
	tester.Frame()
	field, ok := accessNamed(tester, i18n.FilesRenameTitle())
	if !ok || field.Value != "Roadmap" || !field.Focused {
		t.Fatalf("rename field = %+v (present=%v), want a focused field holding Roadmap", field, ok)
	}
	// Select-all is the input's own: Cmd+A takes the whole name, and typing
	// replaces it as a rename expects.
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Atlas")
	tester.Frame()
	if field, ok := accessNamed(tester, i18n.FilesRenameTitle()); !ok || field.Value != "Atlas" {
		t.Fatalf("typing left %+v (present=%v), want Atlas (select-all was not applied)", field.Value, ok)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	want := Action{Kind: CommitRename, Path: "Projects/Roadmap.md", Label: "Atlas"}
	if !containsAction(actions, want) {
		t.Fatalf("actions = %+v, want one %+v", actions, want)
	}
}

// TestTreeRenameFieldCancelsOnEscape: Escape leaves the title as it was.
func TestTreeRenameFieldCancelsOnEscape(t *testing.T) {
	model := testModel()
	model.Rename = &RenameEdit{Kind: RenameKindTree, ID: "Journal", Draft: "Log"}
	tester, actions := render(t, model, false)
	tester.Key(0, ui.KeyEscape)
	want := []Action{{Kind: CancelRename, Path: "Journal"}}
	if !reflect.DeepEqual(*actions, want) {
		t.Fatalf("actions = %+v, want %+v", *actions, want)
	}
}

// TestVaultRenameFieldEditsInPlace: the brand row's name is the field, and it
// commits without a path: the vault is the whole panel.
func TestVaultRenameFieldEditsInPlace(t *testing.T) {
	model := testModel()
	rename := &RenameEdit{Kind: RenameKindVault, Draft: "Notes"}
	var actions []Action
	tester := ui.NewTesterWith(func() {
		model.Rename = rename
		RenderView(model, func(action Action) {
			actions = append(actions, action)
			switch action.Kind {
			case RenameDraft:
				rename.Draft = action.Label
			case CommitRename, CancelRename:
				rename = nil
			}
		})
	}, 320, 640, ui.TesterOptions{})
	tester.Frame()
	field, ok := accessNamed(tester, i18n.FilesRenameTitle())
	if !ok || field.Value != "Notes" || !field.Focused {
		t.Fatalf("vault field = %+v (present=%v), want a focused field holding Notes", field, ok)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("Atlas")
	tester.Frame()
	if field, ok := accessNamed(tester, i18n.FilesRenameTitle()); !ok || field.Value != "Atlas" {
		t.Fatalf("typing left %+v (present=%v), want Atlas", field.Value, ok)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	want := Action{Kind: CommitRename, Label: "Atlas"}
	if !containsAction(actions, want) {
		t.Fatalf("actions = %+v, want one %+v", actions, want)
	}
}

// TestVaultRenameFieldCancelsOnEscape: Escape drops the vault's draft, as it
// does every other in-place field.
func TestVaultRenameFieldCancelsOnEscape(t *testing.T) {
	model := testModel()
	model.Rename = &RenameEdit{Kind: RenameKindVault, Draft: "Notes"}
	tester, actions := render(t, model, false)
	tester.Type("x")
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	want := Action{Kind: CancelRename}
	if !containsAction(*actions, want) {
		t.Fatalf("actions = %+v, want one %+v", *actions, want)
	}
}

// TestRenameMenusOpenTheRowInPlace: every row that can be renamed offers the
// entry, and choosing it asks the host to open that row's own field.
func TestRenameMenusOpenTheRowInPlace(t *testing.T) {
	cases := []struct {
		name  string
		click string
		want  Action
	}{
		{"folder", "Journal", Action{Kind: RenameTreeRow, Path: "Journal"}},
		{"note", "Roadmap", Action{Kind: RenameTreeRow, Path: "Projects/Roadmap.md"}},
		{"type", "Projects", Action{Kind: RenameType, CollectionID: "projects"}},
		{"vault", "Notes", Action{Kind: RenameVault}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tester, actions := render(t, testModel(), false)
			if tc.name == "vault" {
				// The brand pill is a menu button: the pointer goes down on it.
				tester.ClickAt(ui.Point{X: 60, Y: 68})
			} else if err := tester.RightClick(tc.click); err != nil {
				t.Fatalf("right click %q: %v", tc.click, err)
			}
			tester.Frame()
			item := i18n.FilesRenameTitle()
			if tc.name == "type" {
				item = i18n.SidebarTypeRename()
			}
			if err := tester.ChooseMenuItem(item); err != nil {
				t.Fatalf("choose %q: %v; menu=%q", item, err, tester.Menu())
			}
			tester.Frame()
			if !containsAction(*actions, tc.want) {
				t.Fatalf("actions = %+v, want one %+v", *actions, tc.want)
			}
		})
	}
}

// TestRenameFieldCommitsOnClickAway: a click elsewhere ends the edit and
// keeps what was typed, as clicking away from a name does.
func TestRenameFieldCommitsOnClickAway(t *testing.T) {
	model := testModel()
	model.Rename = &RenameEdit{Kind: RenameKindType, ID: "projects", Draft: "Bets"}
	tester, actions := render(t, model, false)
	tester.ClickAt(ui.Point{X: 300, Y: 120})
	tester.Frame()
	want := Action{Kind: CommitRename, CollectionID: "projects", Label: "Bets"}
	commits := 0
	for _, action := range *actions {
		if action == want {
			commits++
		}
	}
	if commits != 1 {
		t.Fatalf("actions = %+v, want exactly one %+v", *actions, want)
	}
}

func containsAction(actions []Action, want Action) bool {
	for _, action := range actions {
		if reflect.DeepEqual(action, want) {
			return true
		}
	}
	return false
}

// labelInk is the box of the label's own glyphs in a region of the frame: the
// pixels that are neutral and lighter than the row, so the accent ring and a
// coloured caret are not part of it. Comparing the box before and during an
// edit is how the test sees the same face at the same place.
func labelInk(t *testing.T, tester *ui.Tester, x0, y0, x1, y1 int) image.Rectangle {
	t.Helper()
	img := tester.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			r, g, b = r>>8, g>>8, b>>8
			if r < 110 || g < 110 || b < 110 {
				continue
			}
			if abs(int(r)-int(g)) > 18 || abs(int(g)-int(b)) > 18 {
				continue
			}
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}
	if maxX < minX {
		return image.Rectangle{}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
