package tabstriplegacy

import (
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestDecideReleaseTearsOutOnlyANotePastTheEdge(t *testing.T) {
	window := ui.Rect{W: 700, H: 120}
	note := Tab{ID: "b", Title: "Beta", Path: "Notes/Beta.md"}
	plain := Tab{ID: "a", Title: "Alpha"}

	cases := []struct {
		name string
		tab  Tab
		at   ui.Point
		want ReleaseDecision
	}{
		{
			name: "outside the left edge",
			tab:  note,
			at:   ui.Point{X: -8, Y: 40},
			want: ReleaseDecision{Kind: ReleaseOpenElsewhere, TabID: "b", Path: "Notes/Beta.md", At: ui.Point{X: -8, Y: 40}},
		},
		{
			name: "past the right edge",
			tab:  note,
			at:   ui.Point{X: 700, Y: 40},
			want: ReleaseDecision{Kind: ReleaseOpenElsewhere, TabID: "b", Path: "Notes/Beta.md", At: ui.Point{X: 700, Y: 40}},
		},
		{
			name: "inside stays for the reorder",
			tab:  note,
			at:   ui.Point{X: 350, Y: 22},
			want: ReleaseDecision{Kind: ReleaseReorder, TabID: "b", Path: "Notes/Beta.md", At: ui.Point{X: 350, Y: 22}},
		},
		{
			name: "a pathless tab cannot leave",
			tab:  plain,
			at:   ui.Point{X: 760, Y: 40},
			want: ReleaseDecision{},
		},
		{
			name: "a pathless tab still reorders inside",
			tab:  plain,
			at:   ui.Point{X: 10, Y: 10},
			want: ReleaseDecision{Kind: ReleaseReorder, TabID: "a", At: ui.Point{X: 10, Y: 10}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecideRelease(tc.tab, tc.at, window); got != tc.want {
				t.Fatalf("DecideRelease(%+v, %+v) = %+v, want %+v", tc.tab, tc.at, got, tc.want)
			}
		})
	}
}

// A pill let go outside the window asks for the note to open elsewhere and
// stays in the strip: the source window does not close what it still shows.
func TestReleasingATabOutsideTheWindowOpensItElsewhere(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: &DragState{},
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

	beta, ok := tester.Find("Beta")
	if !ok {
		t.Fatal("the tab to drag is missing")
	}
	outsideX := float32(760)
	dragTo(tester, beta.X+beta.W/2, beta.Y+beta.H/2, outsideX, beta.Y+beta.H/2)
	tester.Release(ui.Point{X: outsideX, Y: beta.Y + beta.H/2})
	tester.Frame()

	want := []Action{{Kind: OpenInNewWindow, TabID: "b", Path: "Notes/Beta.md"}}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions = %+v, want %+v", actions, want)
	}
	// The source strip still shows the tab, so the note can be open in both
	// windows.
	if back, ok := tester.Find("Beta"); !ok || back.W == 0 {
		t.Fatalf("the torn-out tab left its own strip: %+v ok=%v", back, ok)
	}
}

func TestAWindowlessTabCannotBeTornOut(t *testing.T) {
	var actions []Action
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: &DragState{},
		Tabs: []Tab{{ID: "a", Title: "Alpha", Active: true}},
	}
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(action Action) { actions = append(actions, action) })
		})
	}, 700, 120, ui.TesterOptions{})
	tester.Frame()

	alpha, ok := tester.Find("Alpha")
	if !ok {
		t.Fatal("the tab to drag is missing")
	}
	outsideX := float32(760)
	dragTo(tester, alpha.X+alpha.W/2, alpha.Y+alpha.H/2, outsideX, alpha.Y+alpha.H/2)
	tester.Release(ui.Point{X: outsideX, Y: alpha.Y + alpha.H/2})
	tester.Frame()

	if len(actions) != 0 {
		t.Fatalf("a pathless tab left the window: actions = %+v", actions)
	}
}
