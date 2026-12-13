package tabstriplegacy

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
)

// The reference model's rule 4: the close-reference drop point exists in the
// framework, and this test holds what it means when a tab lands in it. It is
// a model seam, not a wired interface — no surface renders this zone yet.

type rect struct{ x, y float32 }

// dragWith presses on from, moves to to, and releases there.
func dragCloseZone(tester *ui.Tester, from, to rect) {
	tester.Press(ui.Point{X: from.x, Y: from.y}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.MoveTo(ui.Point{X: from.x + (to.x-from.x)*f, Y: from.y + (to.y-from.y)*f})
	}
	tester.Release(ui.Point{X: to.x, Y: to.y})
}

// Dropping a tab on the close-reference zone emits the tab's own close —
// a reference action on the reference's form — and never an action against
// the thing the tab points at: the document named by the item's ID is
// untouched, which is the whole line the reference model draws.
func TestCloseReferenceZoneClosesTheTabNotTheDocument(t *testing.T) {
	var actions []Action
	var referentActions []Action
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20), s.Padding(20)).Children(func() {
			dnd.Carries(ui.Box().Style(s.Width(90), s.Height(40)).Label("pill"),
				dnd.Item{Kind: dnd.Tab, ID: "t1", Tab: "t1", Label: "Home"}, dnd.FromTabs)
			zone := ui.Box().Style(s.Width(200), s.Height(90)).Label("close zone")
			dnd.Takes(zone, dnd.CloseReferenceZone(
				func(c dnd.Carried) Action {
					return Action{Kind: Close, TabID: c.Tab}
				},
				func(a Action) {
					if a.Kind != Close {
						// a reference action zone never emits a referent
						// action, but the seam records one if it ever does
						referentActions = append(referentActions, a)
					}
					actions = append(actions, a)
				},
				dnd.FromTabs,
			))
		})
	}, 420, 200)
	tester.Frame()

	pill, _ := tester.Find("pill")
	zone, _ := tester.Find("close zone")
	dragCloseZone(tester, rect{pill.X + 20, pill.Y + 10}, rect{zone.X + 40, zone.Y + 30})
	tester.Frame()

	if len(actions) != 1 {
		t.Fatalf("dropping a tab emitted %d actions, want 1", len(actions))
	}
	if actions[0].Kind != Close || actions[0].TabID != "t1" {
		t.Fatalf("emitted %+v, want the tab's own close", actions[0])
	}
	if len(referentActions) != 0 {
		t.Fatalf("the close zone emitted a referent action: %+v", referentActions)
	}
}

// The close zone takes only tabs: a reference action means nothing for a
// form that is not the reference itself, so a drag from another family —
// a tree row, a search hit — is refused outright, not closed.
func TestCloseReferenceZoneRefusesOtherReferenceForms(t *testing.T) {
	var actions []Action
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20), s.Padding(20)).Children(func() {
			dnd.Carries(ui.Box().Style(s.Width(90), s.Height(40)).Label("row"),
				dnd.Item{Kind: dnd.Note, ID: "notes/home.md", Label: "Home"}, dnd.FromTree)
			zone := ui.Box().Style(s.Width(200), s.Height(90)).Label("close zone")
			dnd.Takes(zone, dnd.CloseReferenceZone(
				func(dnd.Carried) Action { return Action{Kind: Close, TabID: "t1"} },
				func(a Action) { actions = append(actions, a) },
				dnd.FromTabs,
			))
		})
	}, 420, 200)
	tester.Frame()

	row, _ := tester.Find("row")
	zone, _ := tester.Find("close zone")
	dragCloseZone(tester, rect{row.X + 20, row.Y + 10}, rect{zone.X + 40, zone.Y + 30})
	tester.Frame()

	if len(actions) != 0 {
		t.Fatalf("a close zone took a note dragged from the tree: %+v", actions)
	}
}
