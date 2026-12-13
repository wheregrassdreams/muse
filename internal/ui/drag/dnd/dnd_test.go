package dnd

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestZoneTakesOnlyTheKindsItNames(t *testing.T) {
	zone := Zone{Accepts: []Kind{Note, Folder}, Drop: func(Carried) {}}
	cases := []struct {
		name string
		item Item
		want bool
	}{
		{"a note lands", Item{Kind: Note}, true},
		{"a folder lands", Item{Kind: Folder}, true},
		{"a tab does not", Item{Kind: Tab}, false},
		{"a plain file does not", Item{Kind: File}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := zone.Takes(Carried{Item: tc.item}); got != tc.want {
				t.Fatalf("Takes(%s) = %v, want %v", tc.item.Kind, got, tc.want)
			}
		})
	}
	if !(Zone{Drop: func(Carried) {}}).Takes(Carried{Item: Item{Kind: Tab}}) {
		t.Fatal("a zone naming no kind took nothing")
	}
	if (Zone{}).Takes(Carried{Item: Item{Kind: Note}}) {
		t.Fatal("a zone with no drop handler took an item")
	}
}

func TestRefuseKeepsAnItemOut(t *testing.T) {
	zone := Zone{
		Accepts: []Kind{Folder},
		Refuse:  func(c Carried) bool { return c.ID == "projects/self" },
		Drop:    func(Carried) {},
	}
	if zone.Takes(Carried{Item: Item{Kind: Folder, ID: "projects/self"}}) {
		t.Fatal("a zone took the folder it refuses")
	}
	if !zone.Takes(Carried{Item: Item{Kind: Folder, ID: "projects/other"}}) {
		t.Fatal("a zone refused a folder it takes")
	}
}

// SourceFamilies is rule 2's mechanism: a destructive drop point names the
// reference forms it trusts, and a secondary reference — a tab, a search hit
// — is refused, not reinterpreted.
func TestZoneTakesOnlyTheFamiliesItNames(t *testing.T) {
	trash := Zone{
		Accepts:        []Kind{Note, File, Folder},
		SourceFamilies: []string{FromTree, FromOverview},
		Drop:           func(Carried) {},
	}
	cases := []struct {
		name string
		from string
		want bool
	}{
		{"a file row is a primary reference", FromTree, true},
		{"an overview card is a primary reference", FromOverview, true},
		{"a tab is a secondary reference and is refused", FromTabs, false},
		{"a search hit is a secondary reference and is refused", FromSearch, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Carried{Item: Item{Kind: Note, ID: "notes/home.md"}, From: tc.from}
			if got := trash.Takes(c); got != tc.want {
				t.Fatalf("Takes(from %q) = %v, want %v", tc.from, got, tc.want)
			}
		})
	}
	all := Zone{Accepts: []Kind{Note}, Drop: func(Carried) {}}
	for _, from := range []string{FromTree, FromOverview, FromTabs, FromSearch} {
		if !all.Takes(Carried{Item: Item{Kind: Note}, From: from}) {
			t.Fatalf("a zone naming no family refused from %q", from)
		}
	}
	if trash.Takes(Carried{Item: Item{Kind: Note}}) {
		t.Fatal("a carry without a family was taken by a zone that names families")
	}
}

// dragWith presses on from, moves to to, and releases there.
func dragWith(tester *ui.Tester, from, to rect) {
	tester.Press(ui.Point{X: from.x, Y: from.y}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.MoveTo(ui.Point{X: from.x + (to.x-from.x)*f, Y: from.y + (to.y-from.y)*f})
	}
	tester.Release(ui.Point{X: to.x, Y: to.y})
}

type rect struct{ x, y float32 }

func TestCarriesHandsTheItemToTheZone(t *testing.T) {
	var dropped []Carried
	var over *ui.Signal[bool]
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20), s.Padding(20)).Children(func() {
			Carries(ui.Box().Style(s.Width(90), s.Height(40)).Label("card"), Item{Kind: Note, ID: "notes/home.md", Label: "Home"}, "overview")
			zone := ui.Box().Style(s.Width(200), s.Height(90)).Label("strip")
			over = Takes(zone, Zone{
				Accepts: []Kind{Note},
				Drop:    func(carried Carried) { dropped = append(dropped, carried) },
			})
		})
	}, 420, 200)
	tester.Frame()

	card, _ := tester.Find("card")
	strip, _ := tester.Find("strip")
	dragWith(tester, rect{card.X + 20, card.Y + 10}, rect{strip.X + 40, strip.Y + 30})
	tester.Frame()

	if len(dropped) != 1 {
		t.Fatalf("dropped %d items, want 1", len(dropped))
	}
	got := dropped[0]
	if got.ID != "notes/home.md" || got.Kind != Note || got.From != "overview" {
		t.Fatalf("dropped %+v, want the note from the overview", got)
	}
	if over == nil || over.Get() {
		t.Fatal("the zone still reports the item over it after the drop")
	}
}

func TestZoneIgnoresKindsItDoesNotTake(t *testing.T) {
	var dropped int
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20), s.Padding(20)).Children(func() {
			Carries(ui.Box().Style(s.Width(90), s.Height(40)).Label("tab"), Item{Kind: Tab, ID: "t1"}, "tabs")
			zone := ui.Box().Style(s.Width(200), s.Height(90)).Label("folders")
			Takes(zone, Zone{Accepts: []Kind{Note, Folder}, Drop: func(Carried) { dropped++ }})
		})
	}, 420, 200)
	tester.Frame()

	tab, _ := tester.Find("tab")
	zone, _ := tester.Find("folders")
	dragWith(tester, rect{tab.X + 20, tab.Y + 10}, rect{zone.X + 40, zone.Y + 30})
	tester.Frame()

	if dropped != 0 {
		t.Fatalf("a zone taking notes and folders took %d tabs", dropped)
	}
}

// Over follows the carry as it comes over the zone, and a drop happens once
// even though Over is also listening to the drag.
func TestOverFollowsTheCarryUntilTheDrop(t *testing.T) {
	var dropped []Carried
	var over *ui.Signal[Carried]
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20), s.Padding(20)).Children(func() {
			Carries(ui.Box().Style(s.Width(90), s.Height(40)).Label("card"), Item{Kind: Note, ID: "notes/home.md"}, "overview")
			zone := ui.Box().Style(s.Width(200), s.Height(90)).Label("strip")
			over = Over(zone)
			Takes(zone, Zone{
				Accepts: []Kind{Note},
				Drop:    func(carried Carried) { dropped = append(dropped, carried) },
			})
		})
	}, 420, 200)
	tester.Frame()

	card, _ := tester.Find("card")
	strip, _ := tester.Find("strip")
	tester.Press(ui.Point{X: card.X + 20, Y: card.Y + 10}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.MoveTo(ui.Point{
			X: card.X + 20 + (strip.X+40-(card.X+20))*f,
			Y: card.Y + 10 + (strip.Y+30-(card.Y+10))*f,
		})
	}
	tester.Frame()
	if got := over.Get(); got.ID != "notes/home.md" {
		t.Fatalf("over carries %+v, want the note over the strip", got)
	}
	tester.Release(ui.Point{X: strip.X + 40, Y: strip.Y + 30})
	tester.Frame()

	if len(dropped) != 1 || dropped[0].ID != "notes/home.md" {
		t.Fatalf("dropped %+v, want the note once", dropped)
	}
	if got := over.Get(); got.Kind != 0 {
		t.Fatalf("over still carries %+v after the drop", got)
	}
}

// A zone whose target depends on where in it the pointer is released gets the
// release point: the tree's row bands judge from DropAt, not from a hover
// coordinate the toolkit may not have reported yet.
func TestTakesHandsTheReleasePointToDropAt(t *testing.T) {
	var droppedAt ui.Point
	var dropped Carried
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Gap(10), s.Padding(20)).Children(func() {
			Carries(ui.Box().Style(s.Width(80), s.Height(30)).Label("source"), Item{Kind: Note, ID: "note.md"}, FromTree)
			zone := ui.Box().Style(s.Width(200), s.Height(90)).Label("banded")
			Takes(zone, Zone{
				Accepts: []Kind{Note},
				DropAt: func(carried Carried, at ui.Point) {
					dropped, droppedAt = carried, at
				},
			})
		})
	}, 320, 240)
	tester.Frame()
	source, _ := tester.Find("source")
	zone, _ := tester.Find("banded")
	to := rect{zone.X + zone.W - 12, zone.Y + zone.H - 10}
	dragWith(tester, rect{source.X + 10, source.Y + 10}, to)
	tester.Frame()

	if dropped.ID != "note.md" {
		t.Fatalf("DropAt got %+v", dropped)
	}
	if droppedAt.X != to.x || droppedAt.Y != to.y {
		t.Fatalf("DropAt point = %+v, want %+v", droppedAt, to)
	}
}
