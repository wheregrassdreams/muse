package tabstrip

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func model(actions *[]Action) Model {
	return Model{
		Tabs: []Tab{
			{ID: "a", Title: "A"},
			{ID: "b", Title: "B", Active: true},
			{ID: "c", Title: "C"},
		},
		Dispatch: func(a Action) { *actions = append(*actions, a) },
	}
}

func TestClickActivates(t *testing.T) {
	var actions []Action
	tt := ui.NewTester(func() { Render(model(&actions)) }, 700, 80)
	tt.Frame()
	if err := tt.Click("A"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != Activate || actions[0].TabID != "a" {
		t.Fatalf("actions = %+v", actions)
	}
}

func TestCloseEmitsClose(t *testing.T) {
	var actions []Action
	tt := ui.NewTester(func() { Render(model(&actions)) }, 700, 80)
	tt.Frame()
	if err := tt.Click("关闭 A"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != Close || actions[0].TabID != "a" {
		t.Fatalf("actions = %+v", actions)
	}
}

func TestDragReorders(t *testing.T) {
	var actions []Action
	tt := ui.NewTester(func() { Render(model(&actions)) }, 700, 80)
	tt.Frame()
	a, _ := tt.Find("A")
	c, _ := tt.Find("C")
	tt.Drag(ui.Point{X: a.X + a.W/2, Y: a.Y + a.H/2}, ui.Point{X: c.X + c.W/2, Y: c.Y + c.H/2})
	tt.Frame()
	if len(actions) != 1 || actions[0].Kind != Move || actions[0].TabID != "a" || actions[0].Index != 2 {
		t.Fatalf("actions = %+v", actions)
	}
}

func TestGapShift(t *testing.T) {
	cases := []struct {
		i, from, target int
		want            float32
	}{
		{0, 1, 2, 0}, {2, 1, 2, 0}, {3, 1, 2, pillW + gap},
		{0, 2, 0, pillW + gap}, {1, 2, 0, pillW + gap}, {2, 2, 0, 0},
		{1, 1, 1, 0},
	}
	for _, c := range cases {
		if got := gapShift(c.i, c.from, c.target); got != c.want {
			t.Fatalf("gapShift(%d,%d,%d)=%v want %v", c.i, c.from, c.target, got, c.want)
		}
	}
}
