package vaulthome

import (
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
)

func TestCardClickOpensNote(t *testing.T) {
	doc := markdownui.Parse("A short preview paragraph.")
	var actions []Action
	model := ViewModel{
		Title:             "收件箱",
		CountLabel:        "2 篇笔记",
		SearchPlaceholder: "搜索笔记",
		Cards: []Card{
			{Path: "notes/alpha.md", Title: "Alpha note", Tags: []string{"idea"}, Doc: doc},
			{Path: "notes/beta.md", Title: "Beta note"},
		},
		NewLabel: "新建笔记", OpenLabel: "打开文件",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if !tester.HasText("收件箱") || !tester.HasText("2 篇笔记") {
		t.Fatalf("header missing: %q", tester.Texts())
	}
	if !tester.HasText("Alpha note") || !tester.HasText("A short preview paragraph.") {
		t.Fatalf("card content missing: %q", tester.Texts())
	}
	if tester.HasText("#idea") {
		t.Fatalf("card should not draw tag chips: %q", tester.Texts())
	}
	if !tester.HasText("Beta note") {
		t.Fatalf("title-only card missing: %q", tester.Texts())
	}
	if err := tester.Click("Alpha note"); err != nil {
		t.Fatal(err)
	}
	if got := lastAction(t, actions); got.Kind != OpenNote || got.Path != "notes/alpha.md" {
		t.Fatalf("action = %+v, want open note notes/alpha.md", got)
	}
}

func TestModeToggleDispatches(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Title: "全部笔记",
		Mode:  Grid,
		Cards: []Card{{Path: "notes/alpha.md", Title: "Alpha note"}},
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if err := tester.Click(listAccessibleLabel); err != nil {
		t.Fatalf("list toggle: %v", err)
	}
	tester.Frame()
	if err := tester.Click(gridAccessibleLabel); err != nil {
		t.Fatalf("grid toggle: %v", err)
	}
	tester.Frame()
	want := []ActionKind{SetList, SetGrid}
	var got []ActionKind
	for _, action := range actions {
		got = append(got, action.Kind)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("toggle actions = %v, want %v", got, want)
	}
}

func TestSearchEditDispatches(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Title:             "全部笔记",
		SearchPlaceholder: "搜索笔记",
		Cards:             []Card{{Path: "notes/alpha.md", Title: "Alpha note"}},
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if err := tester.Click("搜索笔记"); err != nil {
		t.Fatalf("search field: %v", err)
	}
	tester.Frame()
	tester.Type("roadmap")
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != SearchChanged || got.Query != "roadmap" {
		t.Fatalf("action = %+v, want search-changed roadmap", got)
	}
}

func TestListModeShowsExcerptAndOpens(t *testing.T) {
	doc := markdownui.Parse("# Heading\n\nA compact row excerpt.")
	var actions []Action
	model := ViewModel{
		Title: "最近打开",
		Mode:  List,
		Cards: []Card{{Path: "notes/row.md", Title: "Row note", Doc: doc}},
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if !tester.HasText("A compact row excerpt.") {
		t.Fatalf("list excerpt missing: %q", tester.Texts())
	}
	if err := tester.Click("Row note"); err != nil {
		t.Fatal(err)
	}
	if got := lastAction(t, actions); got.Kind != OpenNote || got.Path != "notes/row.md" {
		t.Fatalf("action = %+v, want open note notes/row.md", got)
	}
}

func TestEmptyStateOffersBothActions(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Title:        "归档",
		CountLabel:   "0 篇笔记",
		EmptyTitle:   "这里还没有笔记",
		EmptyMessage: "创建一篇笔记，或打开一个文件。",
		NewLabel:     "新建笔记", OpenLabel: "打开文件",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if !tester.HasText("这里还没有笔记") || !tester.HasText("创建一篇笔记，或打开一个文件。") {
		t.Fatalf("empty state missing: %q", tester.Texts())
	}
	if err := tester.Click("新建笔记"); err != nil {
		t.Fatalf("new note button: %v", err)
	}
	tester.Frame()
	if err := tester.Click("打开文件"); err != nil {
		t.Fatalf("open file button: %v", err)
	}
	tester.Frame()
	want := []ActionKind{NewNote, OpenFile}
	var got []ActionKind
	for _, action := range actions {
		got = append(got, action.Kind)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("empty actions = %v, want %v", got, want)
	}
}

func TestNarrowHeaderKeepsTitleAndSearch(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Title:             "最近打开",
		CountLabel:        "4 篇笔记",
		SearchPlaceholder: "搜索笔记",
		Cards:             []Card{{Path: "notes/alpha.md", Title: "Alpha note"}},
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 490, 800)
	tester.Frame()
	if !tester.HasText("最近打开") || !tester.HasText("搜索笔记") {
		t.Fatalf("narrow header missing content: %q", tester.Texts())
	}
	if err := tester.Click("搜索笔记"); err != nil {
		t.Fatalf("narrow search field: %v", err)
	}
	tester.Frame()
	tester.Type("narrow")
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != SearchChanged || got.Query != "narrow" {
		t.Fatalf("action = %+v, want search-changed narrow", got)
	}
	if err := tester.Click("Alpha note"); err != nil {
		t.Fatalf("narrow card: %v", err)
	}
	if got := lastAction(t, actions); got.Kind != OpenNote || got.Path != "notes/alpha.md" {
		t.Fatalf("action = %+v, want open note notes/alpha.md", got)
	}
}

func lastAction(t *testing.T, actions []Action) Action {
	t.Helper()
	if len(actions) == 0 {
		t.Fatal("no actions dispatched")
	}
	return actions[len(actions)-1]
}

func TestCardMenuOffersOpenAndCopyPath(t *testing.T) {
	doc := markdownui.Parse("A short preview paragraph.")
	var actions []Action
	model := ViewModel{
		Title: "Inbox", Cards: []Card{{Path: "notes/alpha.md", Title: "Alpha note", Doc: doc}},
		NewLabel: "New note", OpenLabel: "Open file",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if err := tester.RightClick("Alpha note"); err != nil {
		t.Fatalf("right click the card: %v", err)
	}
	tester.Frame()
	want := []string{i18n.CommonOpen(), i18n.CommonRevealInSidebar(), i18n.CommonCopyLink(), i18n.DocumentCopyPathMenu(), "-", i18n.CommonMoveToTrash()}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(i18n.DocumentCopyPathMenu()); err != nil {
		t.Fatalf("choose copy path: %v", err)
	}
	tester.Frame()
	if got := lastAction(t, actions); got.Kind != CopyPath || got.Path != "notes/alpha.md" {
		t.Fatalf("action = %+v, want copy path of notes/alpha.md", got)
	}
}

func TestCardMenuMovesNoteIntoFolder(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Title: "Inbox", Cards: []Card{{Path: "notes/alpha.md", Title: "Alpha note"}},
		MoveFolders: func() []string { return []string{"notes", "Archive"} },
		NewLabel:    "New note", OpenLabel: "Open file",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if err := tester.RightClick("Alpha note"); err != nil {
		t.Fatalf("right click the card: %v", err)
	}
	tester.Frame()
	hasMoveTo := false
	for _, item := range tester.Menu() {
		if item == i18n.CommonMoveTo() {
			hasMoveTo = true
		}
	}
	if !hasMoveTo {
		t.Fatalf("menu has no %q: %q", i18n.CommonMoveTo(), tester.Menu())
	}
	// The folder the note already sits in would change nothing.
	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), "notes"); err == nil ||
		!strings.Contains(err.Error(), "disabled") {
		t.Fatalf("the note's own parent was not disabled: %v", err)
	}
	tester.CloseMenu()
	tester.Frame()
	if err := tester.RightClick("Alpha note"); err != nil {
		t.Fatalf("right click the card again: %v", err)
	}
	tester.Frame()
	if err := tester.ChooseMenuItem(i18n.CommonMoveTo(), "Archive"); err != nil {
		t.Fatalf("choose Archive: %v; menu=%q", err, tester.Menu())
	}
	tester.Frame()
	want := []Action{{Kind: MoveInto, Path: "notes/alpha.md", TargetPath: "Archive"}}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// The card menu's trash entry is the last item and dispatches the same Trash
// action a drop on the sidebar's target emits.
func TestCardMenuTrashIsLastAndDispatchesTrash(t *testing.T) {
	doc := markdownui.Parse("A short preview paragraph.")
	var actions []Action
	model := ViewModel{
		Title: "Inbox", Cards: []Card{{Path: "notes/alpha.md", Title: "Alpha note", Doc: doc}},
		NewLabel: "New note", OpenLabel: "Open file",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		Render(c, model, func(action Action) { actions = append(actions, action) })
	}, 1200, 900)
	tester.Frame()
	if err := tester.RightClick("Alpha note"); err != nil {
		t.Fatalf("right click the card: %v", err)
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
	if got := lastAction(t, actions); got.Kind != Trash || got.Path != "notes/alpha.md" {
		t.Fatalf("action = %+v, want trash of notes/alpha.md", got)
	}
}
