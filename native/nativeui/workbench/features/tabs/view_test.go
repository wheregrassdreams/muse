package tabs

import (
	"fmt"
	"image/color"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/dnd"
	"muse/theme"
)

// newTester renders the bar over the canvas the shell paints behind it, so
// pixel checks see the real contrast of the transparent bar.
func newTester(model ViewModel, actions *[]Action, width, height int, dark bool) *ui.Tester {
	return ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Fill().Background(theme.Paper(c.Theme().Dark)).Children(func() {
			Render(c, model, func(action Action) {
				if actions != nil {
					*actions = append(*actions, action)
				}
			})
		})
	}, width, height, ui.TesterOptions{Dark: dark})
}

func TestCardBarDispatchesTabActions(t *testing.T) {
	model := ViewModel{
		Mode:     Card,
		ShowHome: true,
		Tabs: []Tab{
			{ID: "alpha", Title: "Alpha", Active: true},
			{ID: "beta", Title: "Beta", Dirty: true},
		},
	}
	var actions []Action
	tester := newTester(model, &actions, 900, 72, false)
	tester.Frame()

	if !tester.HasText("Alpha") || !tester.HasText("Beta") {
		t.Fatalf("tab titles missing: %q", tester.Texts())
	}
	if err := tester.Click("Beta"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	// The active tab shows its close button; clicking it must not activate.
	if err := tester.Click(closeLabel("Alpha")); err != nil {
		t.Fatal(err)
	}
	// An inactive tab shows its close once hovered.
	rect, ok := tester.Find("Beta")
	if !ok {
		t.Fatal("inactive tab is not on screen")
	}
	tester.Move(rect.X+rect.W/2, barHeight/2)
	tester.Frame()
	if err := tester.Click(closeLabel("Beta")); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.DocumentNew()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(homeLabel); err != nil {
		t.Fatal(err)
	}

	want := []Action{
		{Kind: Activate, TabID: "beta"},
		{Kind: Activate, TabID: "alpha"},
		{Kind: Close, TabID: "alpha"},
		{Kind: Close, TabID: "beta"},
		{Kind: New},
		{Kind: Home},
	}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

func TestFlatBarNavigationInfoAndMoreMenu(t *testing.T) {
	model := ViewModel{
		Mode:        Flat,
		CanBack:     true,
		ShowHistory: true,
		ShowInfo:    true,
		ShowMore:    true,
		Tabs:        []Tab{{ID: "alpha", Title: "Alpha", Active: true}},
		MoreItems: []MenuItem{
			{ID: "collection-home", Label: "Collection home", Enabled: true},
			{ID: "archive", Label: "Archive", Enabled: false},
		},
	}
	var actions []Action
	tester := newTester(model, &actions, 900, 72, false)
	tester.Frame()

	if err := tester.Click(locales.ToolbarBack()); err != nil {
		t.Fatal(err)
	}
	// Forward is disabled and dispatches nothing.
	if err := tester.Click(locales.ToolbarForward()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.DocumentInfo()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.DocumentNew()); err != nil {
		t.Fatal(err)
	}
	if want := []Action{{Kind: Back}, {Kind: Info}, {Kind: New}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}

	if err := tester.Click(locales.DocumentMore()); err != nil {
		t.Fatal(err)
	}
	labels := tester.Menu()
	if len(labels) != 2 || labels[0] != "Collection home" || labels[1] != "Archive" {
		t.Fatalf("more menu = %q, want the two supplied items", labels)
	}
	if err := tester.ChooseMenuItem("Archive"); err == nil {
		t.Fatal("a disabled menu item was choosable")
	}
	tester.CloseMenu()
	if err := tester.Click(locales.DocumentMore()); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem("Collection home"); err != nil {
		t.Fatal(err)
	}
	want := []Action{{Kind: Back}, {Kind: Info}, {Kind: New}, {Kind: More, ItemID: "collection-home"}}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

func TestFlatBarForwardWhenEnabled(t *testing.T) {
	var actions []Action
	tester := newTester(ViewModel{Mode: Flat, CanForward: true, ShowHistory: true}, &actions, 900, 72, false)
	tester.Frame()
	if err := tester.Click(locales.ToolbarForward()); err != nil {
		t.Fatal(err)
	}
	if want := []Action{{Kind: Forward}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

func TestHistoryButtonsOnlyInFlatModeWithShowHistory(t *testing.T) {
	cases := []struct {
		name  string
		model ViewModel
	}{
		{"flat with history", ViewModel{Mode: Flat, ShowHistory: true, CanBack: true, CanForward: true, Tabs: []Tab{{ID: "alpha", Title: "Alpha"}}}},
		{"flat without history", ViewModel{Mode: Flat, CanBack: true, CanForward: true, Tabs: []Tab{{ID: "alpha", Title: "Alpha"}}}},
		{"card with history", ViewModel{Mode: Card, ShowHistory: true, CanBack: true, CanForward: true, Tabs: []Tab{{ID: "alpha", Title: "Alpha"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var actions []Action
			tester := newTester(tc.model, &actions, 900, 72, false)
			tester.Frame()

			back, hasBack := tester.Find(locales.ToolbarBack())
			forward, hasForward := tester.Find(locales.ToolbarForward())
			want := tc.model.Mode == Flat && tc.model.ShowHistory
			if hasBack != want || hasForward != want {
				t.Fatalf("history buttons present = %v/%v, want %v", hasBack, hasForward, want)
			}
			if !want {
				if err := tester.Click(locales.ToolbarBack()); err == nil {
					t.Fatal("a hidden back button was clickable")
				}
				if len(actions) != 0 {
					t.Fatalf("actions = %+v, want none", actions)
				}
				return
			}
			if back.W != navSize || back.H != navSize || forward.W != navSize || forward.H != navSize {
				t.Fatalf("history buttons are %vx%v and %vx%v, want %v square", back.W, back.H, forward.W, forward.H, navSize)
			}
			first, _ := tester.Find("Alpha")
			if back.X+back.W > forward.X || forward.X+forward.W > first.X {
				t.Fatalf("history buttons are not before the tabs: back %+v, forward %+v, tab %+v", back, forward, first)
			}
			if err := tester.Click(locales.ToolbarBack()); err != nil {
				t.Fatal(err)
			}
			if err := tester.Click(locales.ToolbarForward()); err != nil {
				t.Fatal(err)
			}
			if want := []Action{{Kind: Back}, {Kind: Forward}}; !reflect.DeepEqual(actions, want) {
				t.Fatalf("actions = %+v, want %+v", actions, want)
			}
		})
	}
}

func TestActiveTabPaintsAPillOnTheBar(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			model := ViewModel{
				Mode:     Card,
				ShowHome: true,
				Tabs: []Tab{
					{ID: "a", Title: "A", Active: true},
					{ID: "b", Title: "B"},
				},
			}
			tester := newTester(model, nil, 900, 72, dark)
			tester.Frame()
			image := tester.Image()

			// Card layout: 8 bar padding, the Home pill (as tall as a tab),
			// then 4 gap, so the tabs start at x=44. "A" is narrower than
			// tabMinWidth, so the active pill is exactly tabMinWidth (64) wide.
			tabsLeft := int(barPadding + tabHeight + barGap)
			tabWidth := int(tabMinWidth)
			closeLeft := tabsLeft + tabWidth - int(tabPadX+tabClose)
			sampleX := closeLeft - 2 // the gap between the title and the close
			centerY := int(barHeight / 2)
			pillTop := int((barHeight - tabHeight) / 2)

			pill := image.RGBAAt(sampleX, centerY)
			bar := image.RGBAAt(2, centerY)
			if pixelDistance(pill, bar) < 12 {
				t.Fatalf("active tab %v does not stand out from the bar %v", pill, bar)
			}
			// The pill is tabHeight high inside the bar: y=pillTop+3 is inside
			// it, y=pillTop-2 is bar.
			if pixelDistance(image.RGBAAt(sampleX, pillTop+3), image.RGBAAt(sampleX, pillTop-2)) < 12 {
				t.Fatal("the active pill does not look shorter than the bar")
			}
			if got := image.RGBAAt(sampleX, centerY); pixelDistance(got, pill) != 0 {
				t.Fatalf("pill pixel changed within its fill: %v against %v", got, pill)
			}
			// The document icon starts tabPadX inside the pill and is drawn in
			// SidebarText, so some of its box differs from the pill fill.
			iconLeft := tabsLeft + int(tabPadX)
			iconStroke := 0
			for x := iconLeft; x < iconLeft+int(tabIcon); x++ {
				for y := centerY - int(tabIcon)/2; y <= centerY+int(tabIcon)/2; y++ {
					if pixelDistance(image.RGBAAt(x, y), pill) > 40 {
						iconStroke++
					}
				}
			}
			if iconStroke == 0 {
				t.Fatal("the active tab shows no document icon before its title")
			}
		})
	}
}

func TestManyTabsShrinkAndClipInsteadOfOverflowing(t *testing.T) {
	tabs := make([]Tab, 12)
	for i := range tabs {
		tabs[i] = Tab{ID: fmt.Sprintf("t%d", i), Title: fmt.Sprintf("Note %02d", i+1), Active: i == 2}
	}
	var actions []Action
	tester := newTester(ViewModel{Mode: Card, Tabs: tabs}, &actions, 520, 64, false)
	tester.Frame()

	plus, ok := tester.Find(locales.DocumentNew())
	if !ok {
		t.Fatal("the plus button left the screen")
	}
	if plus.X < 400 || plus.X+plus.W > 512 {
		t.Fatalf("plus at %+v, want it at the end of the clipped strip", plus)
	}
	if plus.Y < 0 || plus.Y+plus.H > barHeight {
		t.Fatalf("plus at %+v is outside the %v-high bar", plus, barHeight)
	}
}

func pixelDistance(a, b color.RGBA) int {
	d := 0
	for _, pair := range [][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}, {a.A, b.A}} {
		if pair[0] > pair[1] {
			d += int(pair[0] - pair[1])
		} else {
			d += int(pair[1] - pair[0])
		}
	}
	return d
}

func TestStripTakesANoteAsATab(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: []Tab{{ID: "a", Title: "Home", Active: true}},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Gap(10).Padding(10).Children(func() {
			dnd.Carries(ui.Box(c).Size(90, 30).Label("card"),
				dnd.Item{Kind: dnd.Note, ID: "notes/atlas.md", Label: "Atlas"}, "overview")
			Render(c, model, func(action Action) { actions = append(actions, action) })
		})
	}, 640, 160, ui.TesterOptions{})
	tester.Frame()

	card, ok := tester.Find("card")
	if !ok {
		t.Fatal("the dragged card is missing")
	}
	strip, ok := tester.Find("Home")
	if !ok {
		t.Fatal("the strip is missing")
	}
	// The empty end of the strip, past the tabs and the plus.
	dropX, dropY := strip.X+380, strip.Y+strip.H/2
	tester.Press(card.X+20, card.Y+10)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.Move(card.X+20+(dropX-card.X-20)*f, card.Y+10+(dropY-card.Y-10)*f)
	}
	tester.Release(dropX, dropY)
	tester.Frame()

	want := []Action{{Kind: OpenPath, Path: "notes/atlas.md"}}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

func TestStripReordersWithALiveGap(t *testing.T) {
	var actions []Action
	drag := &DragState{}
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: drag,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
			{ID: "d", Title: "Delta"},
		},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	gamma, ok := tester.Find("Gamma")
	if !ok {
		t.Fatal("the tab to drag is missing")
	}
	delta, ok := tester.Find("Delta")
	if !ok {
		t.Fatal("the tab after it is missing")
	}
	// Pick the pill up and carry it over Delta's left half: it comes back
	// between Beta and Delta.
	dragTo(tester, gamma.X+gamma.W/2, gamma.Y+gamma.H/2, delta.X+8, delta.Y+delta.H/2)
	tester.Frame()

	// While it is out of the flow the strip holds no room for it: the gap sits
	// where it would land instead.
	if out, _ := tester.Find("Gamma"); out.W > 0 {
		t.Fatalf("the dragged tab still holds %v in the strip", out.W)
	}
	if drag.Index != 2 {
		t.Fatalf("gap at %d, want 2", drag.Index)
	}

	tester.Release(delta.X+8, delta.Y+delta.H/2)
	tester.Frame()
	want := []Action{{Kind: MoveTab, TabID: "c", Index: 2}}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// dragTo presses at from, moves in steps to to, and stays pressed there.
func dragTo(tester *ui.Tester, fromX, fromY, toX, toY float32) {
	tester.Press(fromX, fromY)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.Move(fromX+(toX-fromX)*f, fromY+(toY-fromY)*f)
	}
}

// closeSlotInk reports how many columns and rows of the close slot carry ink,
// and whether an inked row is hollow in the middle. A dot is a small filled
// square; the two strokes of the × leave the middle of their rows open.
func closeSlotInk(tester *ui.Tester, label string) (cols, rows int, hollow bool, r ui.Rect, ok bool) {
	r, ok = tester.Find(label)
	if !ok {
		return 0, 0, false, r, false
	}
	img := tester.Image()
	bg := img.RGBAAt(int(r.X), int(r.Y))
	ink := func(x, y int) bool {
		return pixelDistance(img.RGBAAt(x, y), bg) > 30
	}
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			if ink(x, y) {
				cols++
				break
			}
		}
	}
	centerX := int(r.X + r.W/2)
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		inked := false
		left, right := false, false
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if ink(x, y) {
				inked = true
				if x < centerX {
					left = true
				}
				if x > centerX {
					right = true
				}
			}
		}
		if inked {
			rows++
		}
		if left && right && !ink(centerX, y) {
			hollow = true
		}
	}
	return cols, rows, hollow, r, true
}

// tabWidth derives the pill's width from the title and its close slot, which
// both sit a fixed padding in from the pill's edges.
func tabWidth(tester *ui.Tester, tab Tab) (float32, bool) {
	title, ok := tester.Find(tab.Title)
	if !ok {
		return 0, false
	}
	close, ok := tester.Find(closeLabel(tab.Title))
	if !ok {
		return 0, false
	}
	left := title.X - tabPadX - tabIcon - tabInnerGap
	right := close.X + close.W + tabPadX
	return right - left, true
}

func TestDirtyTabShowsItsDotInTheCloseSlot(t *testing.T) {
	const title = "A document with unsaved changes"
	dot := Tab{ID: "dirty", Title: title, Active: true, Dirty: true}
	clean := Tab{ID: "clean", Title: title, Active: true}

	dotTester := newTester(ViewModel{Mode: Card, Tabs: []Tab{dot}}, nil, 900, 72, false)
	dotTester.Frame()
	dotCols, dotRows, dotHollow, _, ok := closeSlotInk(dotTester, closeLabel(title))
	if !ok {
		t.Fatal("the dirty tab has no close slot")
	}
	cleanTester := newTester(ViewModel{Mode: Card, Tabs: []Tab{clean}}, nil, 900, 72, false)
	cleanTester.Frame()
	crossCols, crossRows, crossHollow, _, ok := closeSlotInk(cleanTester, closeLabel(title))
	if !ok {
		t.Fatal("the clean tab has no close slot")
	}

	if dotCols == 0 || dotRows == 0 || dotHollow {
		t.Fatalf("a dirty tab's close slot draws %dx%d (hollow %v), want a filled dot", dotCols, dotRows, dotHollow)
	}
	if dotCols > 5 || dotRows > 5 {
		t.Fatalf("a dirty tab's close slot draws %dx%d inked, want a small dot", dotCols, dotRows)
	}
	if !crossHollow || crossCols <= dotCols || crossRows <= dotRows {
		t.Fatalf("a clean tab's close slot draws %dx%d (hollow %v), want the ×", crossCols, crossRows, crossHollow)
	}
	// The dot sits in the ×'s box, so the unsaved state must not widen the pill.
	dotW, ok := tabWidth(dotTester, dot)
	if !ok {
		t.Fatal("cannot measure the dirty pill")
	}
	cleanW, ok := tabWidth(cleanTester, clean)
	if !ok {
		t.Fatal("cannot measure the clean pill")
	}
	if dotW != cleanW {
		t.Fatalf("dirty pill is %v wide, clean pill %v: the dot changed the width", dotW, cleanW)
	}
}

func TestHoveringADirtyActiveTabSwapsTheDotForClose(t *testing.T) {
	const title = "A document with unsaved changes"
	tab := Tab{ID: "dirty", Title: title, Active: true, Dirty: true}
	tester := newTester(ViewModel{Mode: Card, Tabs: []Tab{tab}}, nil, 900, 72, false)
	tester.Frame()

	if cols, rows, _, _, ok := closeSlotInk(tester, closeLabel(title)); !ok || cols == 0 || rows == 0 {
		t.Fatal("the dirty tab does not show its dot before the hover")
	}
	pill, ok := tester.Find(title)
	if !ok {
		t.Fatal("the dirty tab is missing")
	}
	tester.Move(pill.X+pill.W/2, pill.Y+pill.H/2)
	tester.Frame()
	cols, rows, hollow, _, ok := closeSlotInk(tester, closeLabel(title))
	if !ok {
		t.Fatal("the hovered dirty tab has no close slot")
	}
	if !hollow || cols < 5 {
		t.Fatalf("hovered dirty tab's close slot draws %dx%d (hollow %v), want the ×", cols, rows, hollow)
	}
}

func TestInactiveDirtyTabKeepsItsPlainClose(t *testing.T) {
	const title = "A document with unsaved changes"
	tab := Tab{ID: "dirty", Title: title, Dirty: true}
	tester := newTester(ViewModel{Mode: Card, Tabs: []Tab{tab}}, nil, 900, 72, false)
	tester.Frame()

	if cols, rows, _, _, ok := closeSlotInk(tester, closeLabel(title)); ok && (cols > 0 || rows > 0) {
		t.Fatalf("an inactive tab shows its resting slot: %dx%d inked", cols, rows)
	}
	pill, ok := tester.Find(title)
	if !ok {
		t.Fatal("the tab is missing")
	}
	tester.Move(pill.X+pill.W/2, pill.Y+pill.H/2)
	tester.Frame()
	cols, rows, hollow, _, ok := closeSlotInk(tester, closeLabel(title))
	if !ok {
		t.Fatal("the hovered tab has no close slot")
	}
	if !hollow || cols < 5 {
		t.Fatalf("hovered inactive dirty tab's close slot draws %dx%d (hollow %v), want the plain ×", cols, rows, hollow)
	}
}

func TestClickingTheCloseSlotOfADirtyTabClosesIt(t *testing.T) {
	const title = "A document with unsaved changes"
	var actions []Action
	tab := Tab{ID: "dirty", Title: title, Active: true, Dirty: true}
	tester := newTester(ViewModel{Mode: Card, Tabs: []Tab{tab}}, &actions, 900, 72, false)
	tester.Frame()
	if err := tester.Click(closeLabel(title)); err != nil {
		t.Fatalf("clicking the dirty close slot: %v", err)
	}
	if want := []Action{{Kind: Close, TabID: "dirty"}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}
