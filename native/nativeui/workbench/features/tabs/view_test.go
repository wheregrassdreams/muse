package tabs

import (
	"fmt"
	"image/color"
	"reflect"
	"testing"
	"time"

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

func TestReleasingATabReturnsItToTheStrip(t *testing.T) {
	drag := &DragState{}
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: drag,
		Tabs: []Tab{{ID: "a", Title: "Alpha", Active: true}, {ID: "b", Title: "Beta"}},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(Action) {})
		})
	}, 700, 160, ui.TesterOptions{})
	tester.Frame()

	beta, _ := tester.Find("Beta")
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, beta.X+beta.W/2+120, beta.Y+beta.H/2)
	tester.Frame()
	if carried, ok := drag.Drag.Carried(); !ok || carried.Tab != "b" {
		t.Fatalf("dragged pill = %+v ok=%v, want b", carried, ok)
	}
	// Let it go over nothing: the tab comes back rather than staying hidden.
	tester.Release(beta.X+beta.W/2+120, beta.Y+beta.H/2)
	tester.Frame()

	if drag.Drag.Active() {
		t.Fatal("the strip still thinks a pill is dragging")
	}
	if back, ok := tester.Find("Beta"); !ok || back.W == 0 {
		t.Fatalf("the released tab did not return to the strip: %+v ok=%v", back, ok)
	}
}

func TestTabMenuClosesTheOthers(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Path: "Notes/Alpha.md", Active: true},
			{ID: "b", Title: "Beta", Path: "Notes/Beta.md"},
		},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	if err := tester.RightClick("Alpha"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	want := []string{locales.CommonClose(), locales.TabsCloseOthers(), locales.CommonRevealInSidebar(), locales.CommonCopyLink(), locales.DocumentCopyPathMenu()}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(locales.TabsCloseOthers()); err != nil {
		t.Fatalf("choose close others: %v", err)
	}
	tester.Frame()
	if want := []Action{{Kind: CloseOthers, TabID: "a"}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

func TestTheOnlyTabCannotCloseOthers(t *testing.T) {
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: []Tab{{ID: "a", Title: "Alpha", Path: "Notes/Alpha.md", Active: true}},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	if err := tester.RightClick("Alpha"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	if err := tester.ChooseMenuItem(locales.TabsCloseOthers()); err == nil {
		t.Fatal("close others is offered with one tab open")
	}
}

func TestTabMenuRevealsTheNoteInTheTree(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: []Tab{{ID: "a", Title: "Alpha", Path: "Notes/Alpha.md", Active: true}},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	if err := tester.RightClick("Alpha"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	want := []string{
		locales.CommonClose(), locales.TabsCloseOthers(), locales.CommonRevealInSidebar(),
		locales.CommonCopyLink(), locales.DocumentCopyPathMenu(),
	}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(locales.CommonRevealInSidebar()); err != nil {
		t.Fatalf("choose reveal: %v", err)
	}
	tester.Frame()
	if want := []Action{{Kind: Reveal, TabID: "a", Path: "Notes/Alpha.md"}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

func TestAnUntitledTabOffersNoFileActions(t *testing.T) {
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: []Tab{{ID: "a", Title: "Untitled", Active: true}},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	if err := tester.RightClick("Untitled"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	for _, item := range []string{locales.CommonRevealInSidebar(), locales.CommonCopyLink(), locales.DocumentCopyPathMenu()} {
		if err := tester.ChooseMenuItem(item); err == nil {
			t.Fatalf("%q is offered for a tab with no file", item)
		}
		tester.CloseMenu()
	}
}

// The gap stands in the dragged pill's place: the strip shows one item fewer,
// and one gap more, so nothing is pushed past where the strip ends.
func TestTheStripKeepsItsWidthWhileATabIsLifted(t *testing.T) {
	drag := &DragState{}
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: drag,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
		},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	rest := rects(tester, "Alpha", "Beta", "Gamma")
	beta, _ := tester.Find("Beta")
	alpha, _ := tester.Find("Alpha")
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, alpha.X+6, alpha.Y+alpha.H/2)
	settle(tester)

	lifted := rects(tester, "Alpha", "Beta", "Gamma")
	if lifted["Gamma"].X+lifted["Gamma"].W != rest["Gamma"].X+rest["Gamma"].W {
		t.Fatalf("the strip ends at %.1f, was %.1f: a drag widened it",
			lifted["Gamma"].X+lifted["Gamma"].W, rest["Gamma"].X+rest["Gamma"].W)
	}
	if lifted["Beta"].W != 0 {
		t.Fatalf("the dragged tab still holds %.1f in the strip", lifted["Beta"].W)
	}
	// The pills that stay are one gap apart, in order, and the first one has
	// the gap of the dragged pill before it: exactly the width Beta held.
	first, second := lifted["Alpha"], lifted["Gamma"]
	if got, want := first.X, rest["Alpha"].X+rest["Beta"].W+tabGap; got != want {
		t.Fatalf("Alpha at %.1f, want %.1f: the gap is not the width of the pill lifted", got, want)
	}
	if got, want := second.X, first.X+first.W+tabGap; got != want {
		t.Fatalf("Gamma at %.1f, want %.1f: the two pills are %v apart", got, want, second.X-(first.X+first.W))
	}
}

// Letting go leaves the pills where the gap already put them: the drop is the
// end of the drag, not a second move.
func TestDroppingDoesNotMoveThePillsAgain(t *testing.T) {
	drag := &DragState{}
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: drag,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
		},
	}
	var actions []Action
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	beta, _ := tester.Find("Beta")
	alpha, _ := tester.Find("Alpha")
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, alpha.X+6, alpha.Y+alpha.H/2)
	settle(tester)
	lifted := rects(tester, "Alpha", "Beta", "Gamma")

	tester.Release(alpha.X+6, alpha.Y+alpha.H/2)
	tester.Frame()
	if len(actions) != 1 || actions[0].Kind != MoveTab || actions[0].Index != 0 {
		t.Fatalf("actions = %+v, want one move to 0", actions)
	}
	// The host applies the move now; this frame already drew the new order.
	model.Tabs = moveTabTo(model.Tabs, actions[0].TabID, actions[0].Index)
	dropped := rects(tester, "Alpha", "Beta", "Gamma")
	if dropped["Beta"].X >= dropped["Alpha"].X {
		t.Fatalf("the dropped tab sits at %.1f, after Alpha at %.1f", dropped["Beta"].X, dropped["Alpha"].X)
	}
	tester.Frame()
	settled := rects(tester, "Alpha", "Beta", "Gamma")
	if settled["Beta"].X != dropped["Beta"].X {
		t.Fatalf("the dropped tab moved again: %.1f then %.1f", dropped["Beta"].X, settled["Beta"].X)
	}
	if settled["Beta"].X >= lifted["Alpha"].X {
		t.Fatalf("the dropped tab landed at %.1f, past where the gap showed at %.1f", settled["Beta"].X, lifted["Alpha"].X)
	}
}

// settle runs frames until the strip's slides are over: a frame is asked for
// only while something is moving.
func settle(tester *ui.Tester) {
	for i := 0; i < 30; i++ {
		tester.Frame()
		tester.Advance(20 * time.Millisecond)
	}
}

func rects(tester *ui.Tester, names ...string) map[string]ui.Rect {
	out := map[string]ui.Rect{}
	for _, name := range names {
		if r, ok := tester.Find(name); ok {
			out[name] = r
		}
	}
	return out
}

// Closing a tab pulls the ones after it left. The strip must hold the room
// they still show in until they arrive, or the last one is cut off on the way.
func TestClosingATabDoesNotClipTheOnesItPullsLeft(t *testing.T) {
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: &DragState{},
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
			{ID: "d", Title: "Delta"},
		},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	delta, ok := tester.Find("Delta")
	if !ok {
		t.Fatal("the last tab is missing")
	}

	// Gamma goes away: Delta is laid out further left while it still shows
	// where it was, and the strip holds the room it still takes — the plus and
	// the clip follow, instead of cutting the tab off on its way.
	model.Tabs = []Tab{model.Tabs[0], model.Tabs[1], model.Tabs[3]}
	moved := false
	for frame := 0; frame < 12; frame++ {
		tester.Frame()
		moving, ok := tester.Find("Delta")
		if !ok {
			t.Fatalf("frame %d: the last tab left the strip", frame)
		}
		if moving.W != delta.W {
			t.Fatalf("frame %d: the last tab is %.1f wide, was %.1f", frame, moving.W, delta.W)
		}
		plus, ok := tester.Find(locales.DocumentNew())
		if !ok {
			t.Fatalf("frame %d: the plus is missing", frame)
		}
		if got, want := plus.X, moving.X+moving.W+barGap; got != want {
			t.Fatalf("frame %d: the plus sits at %.1f, want %.1f after the tab it follows", frame, got, want)
		}
		moved = moved || moving.X < delta.X
		tester.Advance(20 * time.Millisecond)
	}
	if !moved {
		t.Fatal("the last tab never moved left")
	}
	settled, _ := tester.Find("Delta")
	if settled.X >= delta.X {
		t.Fatalf("the last tab settled at %.1f, was %.1f: it never moved left", settled.X, delta.X)
	}
}

// A strip too wide for its viewport scrolls, and reorders with the same live
// gap: the lifted pill leaves the flow, and the pointer picks its place there
// too.
func TestTheScrollingStripReordersWithTheSameGap(t *testing.T) {
	drag := &DragState{}
	var actions []Action
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: drag,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
			{ID: "d", Title: "Delta"},
			{ID: "e", Title: "Epsilon"},
		},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(action Action) { actions = append(actions, action) })
		})
	}, 320, 120, ui.TesterOptions{})
	tester.Frame()

	gamma, ok := tester.Find("Gamma")
	if !ok {
		t.Fatal("the tab to drag is missing; the strip did not overflow")
	}
	alpha, _ := tester.Find("Alpha")
	dragTo(tester, gamma.X+gamma.W/2, gamma.Y+gamma.H/2, alpha.X+4, alpha.Y+alpha.H/2)
	settle(tester)

	if out, _ := tester.Find("Gamma"); out.W > 0 {
		t.Fatalf("the dragged tab still holds %.1f in the scrolling strip", out.W)
	}
	if drag.Index != 0 {
		t.Fatalf("gap at %d, want 0", drag.Index)
	}
	tester.Release(alpha.X+4, alpha.Y+alpha.H/2)
	tester.Frame()
	if want := []Action{{Kind: MoveTab, TabID: "c", Index: 0}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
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

// Taking a pill out of the flow only opens a hole where it was: until the
// pointer asks for another place, nothing else moves.
func TestLiftingATabMovesNothingElse(t *testing.T) {
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: &DragState{},
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
			{ID: "d", Title: "Delta"},
		},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(0).Children(func() {
			Render(c, model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	rest := rects(tester, "Alpha", "Gamma", "Delta")

	beta, _ := tester.Find("Beta")
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, beta.X+beta.W/2+8, beta.Y+beta.H/2)
	settle(tester)

	for _, name := range []string{"Alpha", "Gamma", "Delta"} {
		if got := rects(tester, name)[name]; got != rest[name] {
			t.Fatalf("%s moved to %+v while a neighbour was lifted, was %+v", name, got, rest[name])
		}
	}
}

// The gap is the place the moved pill will take, and the pills that stay are
// already at the places the drop gives them: the preview is the result.
func TestTheGapShowsTheLayoutTheDropWillLandIn(t *testing.T) {
	tabs := []Tab{
		{ID: "a", Title: "Alpha"}, {ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"}, {ID: "d", Title: "Delta"},
	}
	widths := []float32{96.42, 89.56, 108.29, 93.67}
	places := func(order []Tab, size []float32) map[string]float32 {
		out := make(map[string]float32, len(order))
		x := float32(0)
		for i, tab := range order {
			if i > 0 {
				x += tabGap
			}
			out[tab.ID] = x
			x += size[i]
		}
		return out
	}
	for dragged := range tabs {
		for insertAt := 0; insertAt <= len(tabs)-1; insertAt++ {
			xs, gapX := flowLayout(tabs, widths, dragged, insertAt, widths[dragged])
			moved := moveTabTo(tabs, tabs[dragged].ID, insertAt)
			size := make([]float32, len(moved))
			for i, tab := range moved {
				for j, before := range tabs {
					if before.ID == tab.ID {
						size[i] = widths[j]
					}
				}
			}
			want := places(moved, size)
			for i, tab := range tabs {
				if i == dragged {
					continue
				}
				if got := xs[i]; got != want[tab.ID] {
					t.Fatalf("dragging %s to %d shows %s at %.2f; the drop puts it at %.2f",
						tabs[dragged].ID, insertAt, tab.ID, got, want[tab.ID])
				}
			}
			if got, want := gapX, want[tabs[dragged].ID]; got != want {
				t.Fatalf("dragging %s to %d shows the gap at %.2f; the pill lands at %.2f",
					tabs[dragged].ID, insertAt, got, want)
			}
		}
	}
}

// A note's title can be longer than a filename, and the strip used to cut it
// at 160 DIP whatever the window had: "Fixture image attribution" read
// "Fixture image…" beside a tree that said ATTRIBUTION. The pill now takes the
// room the title needs, up to a cap the strip can still scroll under.
func TestALongTitleKeepsTheRoomToReadIt(t *testing.T) {
	model := ViewModel{Mode: Card, ShowHome: false, Tabs: []Tab{
		{ID: "a", Title: "Fixture image attribution", Active: true},
		{ID: "b", Title: "Home"},
	}}
	var widths []float32
	ui.NewTesterWith(func(c *ui.Context) {
		widths = allocateTabs(c, model.Tabs, 900)
	}, 900, 72, ui.TesterOptions{}).Frame()

	if len(widths) != 2 {
		t.Fatalf("allocated %d pills", len(widths))
	}
	if widths[0] <= 160 {
		t.Fatalf("the long title still stops at the old cap: %.0f", widths[0])
	}
	if widths[0] > tabMaxWidth {
		t.Fatalf("the pill passes its own cap: %.0f > %.0f", widths[0], tabMaxWidth)
	}
	// And it really shows the whole title, not an ellipsis of it.
	tester := newTester(model, nil, 900, 72, false)
	tester.Frame()
	if !tester.HasText("Fixture image attribution") {
		t.Fatalf("the pill shows %q", tester.Texts())
	}
}

// The pill names a note by its title; the tree names the same note by its
// file. Where the two differ, the tooltip carries both so the tab can be found
// in the tree again.
func TestTheTooltipCarriesTheFileNameWhenItDiffers(t *testing.T) {
	if got, want := pillTooltip(Tab{Title: "Fixture image attribution", Path: "/vault/ATTRIBUTION.md"}), "Fixture image attribution · ATTRIBUTION"; got != want {
		t.Fatalf("tooltip = %q, want %q", got, want)
	}
	// A note whose title is its name needs one name, not two.
	if got, want := pillTooltip(Tab{Title: "Home", Path: "/vault/Home.md"}), "Home"; got != want {
		t.Fatalf("tooltip = %q, want %q", got, want)
	}
	// An untitled tab has no file at all.
	if got, want := pillTooltip(Tab{Title: "Untitled"}), "Untitled"; got != want {
		t.Fatalf("tooltip = %q, want %q", got, want)
	}
}
