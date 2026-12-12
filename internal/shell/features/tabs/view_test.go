package tabs

import (
	"fmt"
	"image/color"
	"math"
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// newTester renders the bar over the canvas the shell paints behind it, so
// pixel checks see the real contrast of the transparent bar.
func newTester(model ViewModel, actions *[]Action, width, height int, dark bool) *ui.Tester {
	return ui.NewTesterWith(func() {
		c := ui.Current()
		// TODO(mygo 1.0): .Background(theme.Paper(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Paper(c.Theme().Dark))).Children(func() {
			Render(model, func(action Action) {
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
	if err := tester.Click(i18n.DocumentNew()); err != nil {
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

	if err := tester.Click(i18n.ToolbarBack()); err != nil {
		t.Fatal(err)
	}
	// Forward is disabled and dispatches nothing.
	if err := tester.Click(i18n.ToolbarForward()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(i18n.DocumentInfo()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(i18n.DocumentNew()); err != nil {
		t.Fatal(err)
	}
	if want := []Action{{Kind: Back}, {Kind: Info}, {Kind: New}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}

	if err := tester.Click(i18n.DocumentMore()); err != nil {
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
	if err := tester.Click(i18n.DocumentMore()); err != nil {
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
	if err := tester.Click(i18n.ToolbarForward()); err != nil {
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

			back, hasBack := tester.Find(i18n.ToolbarBack())
			forward, hasForward := tester.Find(i18n.ToolbarForward())
			want := tc.model.Mode == Flat && tc.model.ShowHistory
			if hasBack != want || hasForward != want {
				t.Fatalf("history buttons present = %v/%v, want %v", hasBack, hasForward, want)
			}
			if !want {
				if err := tester.Click(i18n.ToolbarBack()); err == nil {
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
			if err := tester.Click(i18n.ToolbarBack()); err != nil {
				t.Fatal(err)
			}
			if err := tester.Click(i18n.ToolbarForward()); err != nil {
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

// Many tabs scroll the strip instead of pushing the bar apart: the plus is
// the strip's last item, and at the end of the scroll it shows whole in the
// bar, never past the window's edge.
func TestManyTabsScrollInsteadOfPushingTheBarOut(t *testing.T) {
	tabs := make([]Tab, 12)
	for i := range tabs {
		tabs[i] = Tab{ID: fmt.Sprintf("t%d", i), Title: fmt.Sprintf("Note %02d", i+1), Active: i == 2}
	}
	var actions []Action
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	tester := newTester(ViewModel{Mode: Card, Tabs: tabs, Scroll: scroll}, &actions, 520, 64, false)
	tester.Frame()

	if scroll.MaxX <= 0 {
		t.Fatalf("the strip does not scroll: MaxX = %.1f", scroll.MaxX)
	}
	scroll.X = math.MaxFloat32
	tester.Frame()

	plus, ok := tester.Find(i18n.DocumentNew())
	if !ok {
		t.Fatal("the plus button left the screen")
	}
	if plus.W != controlSize {
		t.Fatalf("the plus shows %.1f of %.1f at the end of the scroll", plus.W, controlSize)
	}
	if plus.X < 400 || plus.X+plus.W > 512 {
		t.Fatalf("plus at %+v, want it at the end of the strip inside the window", plus)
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Gap(10), s.Padding(10)).Children(func() {
			dnd.Carries(ui.Box().Style(s.Width(90), s.Height(30)).Label("card"),
				dnd.Item{Kind: dnd.Note, ID: "notes/atlas.md", Label: "Atlas"}, "overview")
			Render(model, func(action Action) { actions = append(actions, action) })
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	if err := tester.RightClick("Alpha"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	want := []string{i18n.CommonClose(), i18n.TabsCloseOthers(), i18n.CommonRevealInSidebar(), i18n.CommonCopyLink(), i18n.DocumentCopyPathMenu()}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(i18n.TabsCloseOthers()); err != nil {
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	if err := tester.RightClick("Alpha"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	if err := tester.ChooseMenuItem(i18n.TabsCloseOthers()); err == nil {
		t.Fatal("close others is offered with one tab open")
	}
}

func TestTabMenuRevealsTheNoteInTheTree(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: []Tab{{ID: "a", Title: "Alpha", Path: "Notes/Alpha.md", Active: true}},
	}
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	if err := tester.RightClick("Alpha"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	want := []string{
		i18n.CommonClose(), i18n.TabsCloseOthers(), i18n.CommonRevealInSidebar(),
		i18n.CommonCopyLink(), i18n.DocumentCopyPathMenu(),
	}
	if got := tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	if err := tester.ChooseMenuItem(i18n.CommonRevealInSidebar()); err != nil {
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()
	if err := tester.RightClick("Untitled"); err != nil {
		t.Fatalf("right click the tab: %v", err)
	}
	tester.Frame()
	for _, item := range []string{i18n.CommonRevealInSidebar(), i18n.CommonCopyLink(), i18n.DocumentCopyPathMenu()} {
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	rest := rects(tester, "Alpha", "Beta", "Gamma")
	beta, _ := tester.Find("Beta")
	alpha, _ := tester.Find("Alpha")
	// Short of the front seam by more than its bias, so the gap takes the
	// first place: the seam sits just inside Home, which is not a tab.
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, alpha.X-20, alpha.Y+alpha.H/2)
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	beta, _ := tester.Find("Beta")
	alpha, _ := tester.Find("Alpha")
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, alpha.X-20, alpha.Y+alpha.H/2)
	settle(tester)
	lifted := rects(tester, "Alpha", "Beta", "Gamma")

	tester.Release(alpha.X-20, alpha.Y+alpha.H/2)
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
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
		plus, ok := tester.Find(i18n.DocumentNew())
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 320, 120, ui.TesterOptions{})
	tester.Frame()

	gamma, ok := tester.Find("Gamma")
	if !ok {
		t.Fatal("the tab to drag is missing; the strip did not overflow")
	}
	alpha, _ := tester.Find("Alpha")
	dragTo(tester, gamma.X+gamma.W/2, gamma.Y+gamma.H/2, alpha.X-20, alpha.Y+alpha.H/2)
	settle(tester)

	if out, _ := tester.Find("Gamma"); out.W > 0 {
		t.Fatalf("the dragged tab still holds %.1f in the scrolling strip", out.W)
	}
	if drag.Index != 0 {
		t.Fatalf("gap at %d, want 0", drag.Index)
	}
	tester.Release(alpha.X-20, alpha.Y+alpha.H/2)
	tester.Frame()
	if want := []Action{{Kind: MoveTab, TabID: "c", Index: 0}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// overflowModel is a strip wider than the box it is given, with the scroll
// state the host keeps for it. The tabs are named so that their measured
// widths differ, as real titles do.
func overflowModel(scroll *ui.ScrollState) ViewModel {
	return ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Scroll: scroll,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
			{ID: "d", Title: "Delta"},
			{ID: "e", Title: "Epsilon"},
		},
	}
}

// overflowWidth is the bar the overflow tests draw in, far narrower than the
// strip they give it.
const overflowWidth float32 = 420

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// overflowTester draws the overflow model in a bar far too narrow for it.
func overflowTester(scroll *ui.ScrollState) *ui.Tester {
	model := overflowModel(scroll)
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
		})
	}, int(overflowWidth), 120, ui.TesterOptions{})
	tester.Frame()
	return tester
}

// stripViewport is the box the pills scroll in: the bar's own padding at
// either end, then the room the trailing spacer keeps for dragging the window.
func stripViewport() (left, right float32) {
	// The bar carries no horizontal padding and the window-drag band is the
	// content's trailing air, so the viewport is the bar's own span.
	return 0, overflowWidth
}

// The whole strip scrolls, and its range is its content's: at the end the last
// pill and the plus show in full, with the strip's own padding after them.
func TestTheLastPillArrivesWhole(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	tester := overflowTester(scroll)

	// What the last pill is worth without a clip: the strip laid out in a bar
	// wide enough to hold it.
	wide := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(overflowModel(nil), func(Action) {})
		})
	}, 1200, 120, ui.TesterOptions{})
	wide.Frame()
	lastWide, ok := wide.Find("Epsilon")
	if !ok {
		t.Fatal("the last tab is missing from the wide strip")
	}
	home, ok := wide.Find(homeLabel)
	if !ok {
		t.Fatal("the Home pill is missing from the wide strip")
	}
	natural := lastWide.W

	// Before scrolling, the last pill is cut at the viewport's edge.
	if last, ok := tester.Find("Epsilon"); !ok || last.W >= natural-0.5 {
		t.Fatalf("the last tab already shows whole: %+v, want it cut", last)
	}

	scroll.X = math.MaxFloat32
	tester.Frame()

	left, right := stripViewport()
	plus, ok := tester.Find(i18n.DocumentNew())
	if !ok || plus.W != controlSize {
		t.Fatalf("the plus shows %.1f of %.1f at the end of the scroll", plus.W, controlSize)
	}
	// The plus is the last item: the strip's padding follows it inside the
	// viewport, so it never rests on the viewport's edge.
	if got, want := plus.X+plus.W, right-barPadding; got != want {
		t.Fatalf("the plus ends at %.2f, want %.2f before the viewport's edge", got, want)
	}
	last, ok := tester.Find("Epsilon")
	if !ok {
		t.Fatal("the last tab left the strip")
	}
	if last.X < left-0.5 || last.X+last.W > right+0.5 {
		t.Fatalf("the last tab at %+v is outside the strip's box %v..%v", last, left, right)
	}
	if natural-last.W > 0.5 {
		t.Fatalf("the last tab is still cut: %.2f of %.2f wide", last.W, natural)
	}
	// The content runs from the Home pill to the padding after the plus: the
	// plus is measured like a tab, so there is no room past the scroll to
	// reach and none left out of reach.
	content := plus.X + scroll.X + plus.W + barPadding - home.X
	if want := content - (right - left); math.Abs(float64(scroll.MaxX-want)) > 0.5 {
		t.Fatalf("MaxX = %.2f, want content %.2f - viewport %.2f = %.2f", scroll.MaxX, content, right-left, want)
	}
	if math.Abs(float64(scroll.X-scroll.MaxX)) > 0.5 {
		t.Fatalf("the strip stopped at %.2f of %.2f", scroll.X, scroll.MaxX)
	}

	// A wheel gets there too, and no further.
	tester.Wheel(right-20, barHeight/2, 0, 400)
	if math.Abs(float64(scroll.X-scroll.MaxX)) > 0.5 {
		t.Fatalf("the wheel left the strip at %.2f of %.2f", scroll.X, scroll.MaxX)
	}
}

// The shell lays the bar inside its own padding, for the traffic lights and
// the window's edge: narrower than the window. The strip takes the room the
// bar leaves it, or its end scrolls past the window and can never come in.
func TestTheStripKeepsItsEndInsideAnInsetBar(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model := ViewModel{
		Mode: Strip, Style: Chrome, ShowHome: true, Scroll: scroll,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
			{ID: "d", Title: "Delta"},
			{ID: "e", Title: "Epsilon"},
			{ID: "f", Title: "Design Notes"},
		},
	}
	const (
		window       = float32(700)
		trafficInset = float32(102)
		edge         = float32(8)
	)
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// The strip's row, as the shell insets it.
			ui.Row().Style(s.Height(barHeight), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, edge, 0, trafficInset)).Children(func() {
				Render(model, func(Action) {})
				ui.Spacer()
			})
		})
	}, int(window), 120, ui.TesterOptions{})
	tester.Frame()

	// What the pill and the plus are worth without a clip.
	wideModel := model
	wideModel.Scroll = nil
	wide := newTester(wideModel, nil, 1400, 120, false)
	wide.Frame()
	natural, ok := wide.Find("Design Notes")
	if !ok {
		t.Fatal("the last tab is missing from the wide strip")
	}

	if scroll.MaxX <= 0 {
		t.Fatal("the strip does not scroll in the inset bar")
	}
	scroll.X = math.MaxFloat32
	tester.Frame()

	// The end of the scroll is inside the window: the plus in full, the last
	// pill in full, and nothing crossing the window's edge.
	plus, ok := tester.Find(i18n.DocumentNew())
	if !ok || plus.W != controlSize {
		t.Fatalf("the plus shows %.1f of %.1f at the end of the scroll", plus.W, controlSize)
	}
	if limit := window - edge; plus.X+plus.W > limit {
		t.Fatalf("the plus ends at %.1f, past the window's %.1f", plus.X+plus.W, limit)
	}
	last, ok := tester.Find("Design Notes")
	if !ok || natural.W-last.W > 0.5 {
		t.Fatalf("the last tab shows %.1f of %.1f at the end of the scroll", last.W, natural.W)
	}
	if last.X+last.W > plus.X-barGap+0.5 {
		t.Fatalf("the last tab at %+v runs into the plus at %+v", last, plus)
	}
	for _, tab := range model.Tabs {
		if r, ok := tester.Find(tab.Title); ok && r.X+r.W > window-edge {
			t.Fatalf("%s at %+v crosses the window's edge", tab.Title, r)
		}
	}
	if home, ok := tester.Find(homeLabel); ok && home.W > 0 {
		if home.X+home.W > window-edge {
			t.Fatalf("the Home pill at %+v crosses the window's edge", home)
		}
	}
}

// The Home pill is the first item of the content, not a fixed button before
// it: scrolling to the end takes it out of view and gives the tabs its room.
func TestTheHomePillScrollsAwayWithTheTabs(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	var actions []Action
	model := overflowModel(scroll)
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 420, 120, ui.TesterOptions{})
	tester.Frame()

	left, _ := stripViewport()
	home, ok := tester.Find(homeLabel)
	if !ok || home.W <= 0 {
		t.Fatalf("the Home pill is not at the strip's start: %+v", home)
	}
	if home.X != left {
		t.Fatalf("the Home pill at %.1f, want the strip's edge %.1f", home.X, left)
	}
	alpha, _ := tester.Find("Alpha")
	if alpha.X < home.X+home.W {
		t.Fatalf("Alpha at %.1f runs into the Home pill at %+v", alpha.X, home)
	}
	// Before scrolling it is still the Home location.
	if err := tester.Click(homeLabel); err != nil {
		t.Fatal(err)
	}
	if want := []Action{{Kind: Home}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}

	scroll.X = math.MaxFloat32
	tester.Frame()

	home, ok = tester.Find(homeLabel)
	if !ok {
		t.Fatal("the Home pill left the bar")
	}
	if home.W > 0 {
		t.Fatalf("the Home pill still shows at the end of the scroll: %+v", home)
	}
	if scroll.X < tabHeight {
		t.Fatalf("scrolled to %.2f, not past the Home pill's %.2f", scroll.X, tabHeight)
	}
	// The last pill ends one gap before the plus, which is the content's last
	// item: the tabs took the room the Home pill held, and the strip ends
	// inside the viewport with its own padding after the plus.
	last, _ := tester.Find("Epsilon")
	plus, _ := tester.Find(i18n.DocumentNew())
	_, right := stripViewport()
	if got, want := last.X+last.W, plus.X-barGap; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("the last pill ends at %.2f, want %.2f before the plus", got, want)
	}
	if got, want := plus.X+plus.W, right-barPadding; got != want {
		t.Fatalf("the plus ends at %.2f, want %.2f before the viewport's edge", got, want)
	}
}

// The wheel over the strip moves the strip, not the page behind it: the strip
// is the element that has somewhere horizontal to go.
func TestTheWheelScrollsTheStripAndNotThePage(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll, page := &ui.ScrollState{}, &ui.ScrollState{}
	model := overflowModel(scroll)
	tester := ui.NewTesterWith(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(page).Children(func() {
			ui.Column().Style(s.Padding(0)).Children(func() {
				Render(model, func(Action) {})
			})
			ui.Box().Style(s.Height(1200))
		})
	}, 420, 240, ui.TesterOptions{})
	tester.Frame()

	alpha, ok := tester.Find("Alpha")
	if !ok {
		t.Fatal("the strip is missing")
	}
	x, y := alpha.X+alpha.W/2, alpha.Y+alpha.H/2

	// A plain mouse wheel has only DY, and the strip has only X to give.
	tester.Wheel(x, y, 0, 120)
	if scroll.X < 100 {
		t.Fatalf("the wheel left the strip at %.2f", scroll.X)
	}
	if page.Y != 0 {
		t.Fatalf("the wheel over the strip also scrolled the page to %.2f", page.Y)
	}
	// The Home pill is content too: the wheel takes it out of view.
	if home, ok := tester.Find(homeLabel); !ok || home.W > 0 {
		t.Fatalf("the wheel left the Home pill showing: %+v", home)
	}

	// A trackpad's sideways gesture moves it by DX.
	before := scroll.X
	tester.Scroll(x, y, 60, 0)
	if scroll.X < before+50 {
		t.Fatalf("the sideways wheel moved the strip from %.2f to %.2f", before, scroll.X)
	}
	if page.Y != 0 {
		t.Fatalf("the sideways gesture over the strip scrolled the page to %.2f", page.Y)
	}

	// The same wheel off the strip is the page's: the strip took only its own.
	tester.Wheel(x, 200, 0, 120)
	for frame := 0; frame < 12; frame++ {
		tester.Frame()
		tester.Advance(20 * time.Millisecond)
	}
	if page.Y <= 0 {
		t.Fatal("the wheel below the strip did not scroll the page")
	}
}

// The strip has no arrow buttons: the wheel and the edge shadow are its only
// affordances, and neither takes the pills' room.
func TestTheStripHasNoArrows(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	tester := overflowTester(scroll)

	// Their labels are gone from both catalogs, so nothing can show one at
	// either end or in the middle, where the arrows used to appear.
	noArrow := func(when string) {
		for _, old := range []string{"Scroll Tabs Left", "Scroll Tabs Right"} {
			if tester.HasText(old) {
				t.Fatalf("%s: an arrow still shows: %q", when, tester.Texts())
			}
		}
	}
	noArrow("at the start")

	// The viewport takes the whole room between the bar's padding, less the
	// trailing spacer: neither end holds a slot for a button.
	left, right := stripViewport()
	room := overflowWidth - 2*barPadding - minDrag - barGap
	if got := right - left; got != room {
		t.Fatalf("the strip's box is %.1f wide, want the bar's whole room %.1f", got, room)
	}
	// Nothing is before the first pill: at the start that is the Home pill, at
	// the bar's own padding.
	home, ok := tester.Find(homeLabel)
	if !ok || home.W <= 0 {
		t.Fatalf("the Home pill is missing: %+v", home)
	}
	if home.X != barPadding {
		t.Fatalf("the Home pill at %.1f, want the bar's padding %.1f", home.X, barPadding)
	}

	// Scrolled, the pills still run to that edge: the first one starts behind
	// the viewport's left side, where an arrow's slot would have stopped it.
	scroll.X = 120
	tester.Frame()
	noArrow("scrolled away from the start")
	alpha, ok := tester.Find("Alpha")
	if !ok || alpha.W <= 0 || alpha.X > left+0.5 {
		t.Fatalf("the first pill starts at %+v, not at the strip's edge %.1f", alpha, left)
	}
	// The plus is the strip's last item: at the end it follows the last pill
	// with no slot between them for a button, and the strip's padding ends
	// the scroll.
	scroll.X = math.MaxFloat32
	tester.Frame()
	last, _ := tester.Find("Epsilon")
	plus, _ := tester.Find(i18n.DocumentNew())
	if got, want := plus.X, last.X+last.W+barGap; got != want {
		t.Fatalf("the plus at %.1f, want %.1f after the last pill", got, want)
	}
	if got, want := plus.X+plus.W, right-barPadding; got != want {
		t.Fatalf("the plus ends at %.1f, want %.1f inside the strip's box", got, want)
	}
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// draggedOverflowTester draws the overflow model already scrolled, with the
// strip's reorder in flight, so a drag can start from a pill that is only
// partly in view.
func draggedOverflowTester(scroll *ui.ScrollState, drag *DragState, actions *[]Action) *ui.Tester {
	model := overflowModel(scroll)
	model.Drag = drag
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) {
				if actions != nil {
					*actions = append(*actions, action)
				}
			})
		})
	}, 420, 120, ui.TesterOptions{})
	tester.Frame()
	return tester
}

// A scrolled strip still reorders: the pointer's place is read in the pills'
// own content, so the scroll offset is part of the mapping and the drop lands
// where the gap shows.
func TestTheScrollingStripStillReorders(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{X: 120}
	drag := &DragState{}
	var actions []Action
	tester := draggedOverflowTester(scroll, drag, &actions)

	beta, ok := tester.Find("Beta")
	if !ok || beta.W <= 0 {
		t.Fatalf("the pill to drag is not in view: %+v", beta)
	}
	gamma, ok := tester.Find("Gamma")
	if !ok || gamma.W <= 0 {
		t.Fatalf("the pill to drop on is not in view: %+v", gamma)
	}
	// Beta over Gamma's right half: it comes back after Gamma.
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, gamma.X+gamma.W-8, gamma.Y+gamma.H/2)
	settle(tester)
	if drag.Index != 2 {
		t.Fatalf("gap at %d, want 2", drag.Index)
	}
	tester.Release(gamma.X+gamma.W-8, gamma.Y+gamma.H/2)
	tester.Frame()

	if want := []Action{{Kind: MoveTab, TabID: "b", Index: 2}}; !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
}

// A strip that fits is the strip it always was: the pills start right after
// the Home button, one gap apart, with the plus at their end, and nothing
// scrolls.
func TestAStripThatFitsKeepsItsLayout(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{X: 80}
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Scroll: scroll,
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
		},
	}
	tester := newTester(model, nil, 900, 72, false)
	tester.Frame()

	pills := rects(tester, "Alpha", "Beta", "Gamma")
	home, _ := tester.Find(homeLabel)
	if home.X != barPadding || home.W != tabHeight {
		t.Fatalf("Home at %+v, want the bar's first %v slot", home, tabHeight)
	}
	if got, want := pills["Alpha"].X, home.X+home.W+barGap; got != want {
		t.Fatalf("Alpha at %.1f, want %.1f after Home", got, want)
	}
	if got, want := pills["Beta"].X, pills["Alpha"].X+pills["Alpha"].W+tabGap; got != want {
		t.Fatalf("Beta at %.1f, want %.1f", got, want)
	}
	if got, want := pills["Gamma"].X, pills["Beta"].X+pills["Beta"].W+tabGap; got != want {
		t.Fatalf("Gamma at %.1f, want %.1f", got, want)
	}
	plus, _ := tester.Find(i18n.DocumentNew())
	if got, want := plus.X, pills["Gamma"].X+pills["Gamma"].W+barGap; got != want {
		t.Fatalf("the plus at %.1f, want %.1f after the last pill", got, want)
	}
	// The plain strip has no container to clamp a stale offset: it must be
	// at its start itself.
	if scroll.X != 0 || scroll.MaxX != 0 {
		t.Fatalf("the scroll state is %v of %v with nothing to scroll", scroll.X, scroll.MaxX)
	}
}

// Closing tabs takes the content back under the viewport: the strip must not
// stay scrolled past an end that is gone, and the plain layout comes back.
func TestClosingTabsClampsTheScroll(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	model := overflowModel(scroll)
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
		})
	}, 420, 120, ui.TesterOptions{})
	tester.Frame()

	scroll.X = math.MaxFloat32
	tester.Frame()
	if scroll.X <= 0.5 {
		t.Fatal("the strip never scrolled")
	}

	// Two tabs fit the same bar: nothing is left to scroll, and the strip
	// shows its start in the plain layout.
	model.Tabs = model.Tabs[:2]
	tester.Frame()
	if scroll.X != 0 {
		t.Fatalf("the strip stayed at %.2f with nothing to scroll", scroll.X)
	}
	if scroll.MaxX != 0 {
		t.Fatalf("MaxX = %.2f with nothing to scroll", scroll.MaxX)
	}
	home, ok := tester.Find(homeLabel)
	if !ok || home.X != barPadding {
		t.Fatalf("the Home pill at %+v, want the bar's first slot %v", home, barPadding)
	}
	plus, _ := tester.Find(i18n.DocumentNew())
	last, _ := tester.Find("Beta")
	if got, want := plus.X, last.X+last.W+barGap; got != want {
		t.Fatalf("the plus at %.2f, want %.2f after the last pill: not the plain layout", got, want)
	}
}

// Widening the bar takes the content under the viewport just as closing tabs
// does: the strip comes back to its start instead of hiding it.
func TestWideningTheBarClampsTheScroll(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scroll := &ui.ScrollState{}
	tester := overflowTester(scroll)

	scroll.X = math.MaxFloat32
	tester.Frame()
	if scroll.X <= 0.5 {
		t.Fatal("the strip never scrolled")
	}

	tester.SetSize(900, 120)
	tester.Frame()
	if scroll.X != 0 {
		t.Fatalf("the strip stayed at %.2f in a bar that fits it", scroll.X)
	}
	home, ok := tester.Find(homeLabel)
	if !ok || home.X != barPadding {
		t.Fatalf("the Home pill at %+v, want the bar's first slot %v", home, barPadding)
	}
	if _, ok := tester.Find("Epsilon"); !ok {
		t.Fatal("the last tab is missing from the plain layout")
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
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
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
	ui.NewTesterWith(func() {
		widths = allocateTabs(model.Tabs)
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

// TestTheStripEdgeAddsNoLight is the tab strip's half of the rule: it floats
// on the window material, so a side it can still go to may thin the pills but
// must not lay a shadow or a surface colour over the material.
func TestTheStripEdgeAddsNoLight(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			material := s.RGB(120, 140, 170)
			if dark {
				material = s.RGB(24, 27, 34)
			}
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			scroll := &ui.ScrollState{}
			model := overflowModel(scroll)
			// An active Home pill gives the band a surface of its own to thin.
			model.HomeActive = true
			var ctx *ui.Context
			tester := ui.NewTesterWith(func() {
				c := ui.Current()
				ctx = c
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(material), s.Padding(0)).Children(func() {
					Render(model, func(Action) {})
				})
			}, int(overflowWidth), 120, ui.TesterOptions{Dark: dark})
			tester.Frame()
			scroll.X = 4
			tester.Frame()
			tester.Frame()
			room := scroll.Bounds(ctx)
			if room.W <= 0 || scroll.X <= 0.5 {
				t.Fatalf("the strip is not scrolled: %+v", scroll)
			}
			img := tester.Image()

			// The Home pill's rounded corner leaves the band's top row empty,
			// so only the material and the edge paint there.
			band := img.RGBAAt(int(room.X)+2, int(room.Y))
			outside := img.RGBAAt(int(room.X)+2, int(room.Y+room.H)+16)

			// The Home pill in the band is mostly the material by the edge,
			// not the pill's paper nor a darker shadow over it. The paper
			// pixel is read from the pill's own box, five DIP inside its
			// trailing edge: the band's reach no longer tells us where the
			// pill's ink ends, since the strip keeps its air inside the
			// scrolling content.
			homePill, ok := tester.Find(homeLabel)
			if !ok {
				t.Fatal("the Home pill did not draw")
			}
			pill := img.RGBAAt(int(room.X)+1, int(room.Y+room.H/2))
			paper := img.RGBAAt(int(homePill.X+homePill.W-5), int(room.Y+room.H/2))
			if pixelDistance(pill, rgba(material)) >= pixelDistance(paper, rgba(material)) {
				t.Fatalf("the pill in the band %v did not dissolve toward the material %v (paper %v)",
					pill, material, paper)
			}
			if pixelDistance(paper, rgba(theme.Paper(dark))) > 12 {
				t.Fatalf("the pill out of the band is %v, not the paper %v", paper, theme.Paper(dark))
			}
			t.Logf("tabs %s: band background %v, material beside %v; pill in band %v, paper %v",
				name, band, outside, pill, paper)
			if pixelDistance(band, outside) > 2 {
				t.Fatalf("the band is %v but the material beside it is %v: light was added", band, outside)
			}
		})
	}
}
