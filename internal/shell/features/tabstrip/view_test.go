package tabstrip

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func testModel(actions *[]Action) Model {
	return Model{
		Tabs: []Tab{
			{ID: "a", Title: "Alpha"},
			{ID: "b", Title: "Beta", Active: true},
			{ID: "c", Title: "Gamma"},
		},
		Dispatch: func(a Action) { *actions = append(*actions, a) },
	}
}

func TestActivate(t *testing.T) {
	var got []Action
	tt := ui.NewTester(func() { Render(testModel(&got)) }, 900, 80)
	tt.Frame()
	if err := tt.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != Activate || got[0].TabID != "a" {
		t.Fatalf("got %+v", got)
	}
}

func TestClose(t *testing.T) {
	var got []Action
	tt := ui.NewTester(func() { Render(testModel(&got)) }, 900, 80)
	tt.Frame()
	if err := tt.Click("关闭 Beta"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != Close || got[0].TabID != "b" {
		t.Fatalf("got %+v", got)
	}
}

func TestMove(t *testing.T) {
	t.Skip("drag parity is the next slice")

	var got []Action
	tt := ui.NewTester(func() { Render(testModel(&got)) }, 900, 80)
	tt.Frame()
	a, _ := tt.Find("Alpha")
	c, _ := tt.Find("Gamma")
	from := ui.Point{X: a.X + a.W/2, Y: a.Y + a.H/2}
	to := ui.Point{X: c.X + c.W/2, Y: c.Y + c.H/2}
	tt.Press(from, 0)
	for i := 1; i <= 4; i++ {
		f := float32(i) / 4
		tt.MoveTo(ui.Point{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f})
	}
	tt.Release(to)
	tt.Frame()
	if len(got) != 1 || got[0].Kind != MoveTab || got[0].TabID != "a" || got[0].Index != 2 {
		t.Fatalf("got %+v", got)
	}
}
