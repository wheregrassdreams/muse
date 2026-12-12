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
	tester.Press(from.x, from.y)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.Move(from.x+(to.x-from.x)*f, from.y+(to.y-from.y)*f)
	}
	tester.Release(to.x, to.y)
}

type rect struct{ x, y float32 }

func TestCarriesHandsTheItemToTheZone(t *testing.T) {
	var dropped []Carried
	var over bool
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
	if over {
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

// Dropped is a peek, not the drop: a surface that settles its place before it
// asks still has the value when Takes runs, and the drop happens once.
func TestDroppedPeekingKeepsTheDropForTakes(t *testing.T) {
	var dropped []Carried
	var peeked []bool
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20), s.Padding(20)).Children(func() {
			Carries(ui.Box().Style(s.Width(90), s.Height(40)).Label("card"), Item{Kind: Note, ID: "notes/home.md"}, "overview")
			zone := ui.Box().Style(s.Width(200), s.Height(90)).Label("strip")
			peeked = append(peeked, Dropped(zone))
			Takes(zone, Zone{
				Accepts: []Kind{Note},
				Drop:    func(carried Carried) { dropped = append(dropped, carried) },
			})
		})
	}, 420, 200)
	tester.Frame()

	card, _ := tester.Find("card")
	strip, _ := tester.Find("strip")
	peeked = nil
	dragWith(tester, rect{card.X + 20, card.Y + 10}, rect{strip.X + 40, strip.Y + 30})
	tester.Frame()

	if len(dropped) != 1 || dropped[0].ID != "notes/home.md" {
		t.Fatalf("dropped %+v after a peek, want the note once", dropped)
	}
	sawDrop := false
	for _, ok := range peeked {
		sawDrop = sawDrop || ok
	}
	if !sawDrop {
		t.Fatal("the peek never saw the drop it was looking for")
	}
}
