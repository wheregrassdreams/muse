package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTabDragGhostFollowsPointerInTheRealWindow is the acceptance for "the
// user can see the ghost": the component tester proves the strip makes one,
// this proves the real shell lays it out over the whole window rather than
// clipping it to the tab band.
func TestTabDragGhostFollowsPointerInTheRealWindow(t *testing.T) {
	const width, height float32 = 1200, 800
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "---\ntitle: Alpha title\n---\n\n# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "---\ntitle: Beta title\n---\n\n# Beta heading\n\nbeta body\n",
		"gamma-note.md": "---\ntitle: Gamma title\n---\n\n# Gamma heading\n\ngamma body\n",
	})
	tt := ui.NewTester(func() { a.View() }, width, height)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	strip := a.stripForSession(a.windowing.viewing)
	if strip == nil {
		t.Fatal("the real window has no tab strip")
	}
	beta := tabByPath(t, a, "beta-note.md")
	pill := hoverTab(t, a, tt, beta)
	hover, ok := strip.Hovered()
	if !ok || hover.TabID != string(beta) {
		t.Fatalf("the strip does not report Beta hovered: %+v ok=%v", hover, ok)
	}

	at := ui.Point{X: pill.X + pill.W/2, Y: pill.Y + pill.H/2}
	tt.Press(at, 0)
	first := ui.Point{X: at.X + 8, Y: at.Y}
	tt.MoveTo(first)
	if !strip.Dragging() {
		t.Fatal("the press did not become a drag in the real window")
	}
	ghost, found := tt.Find("tab-drag-ghost")
	if !found {
		t.Fatalf("the real window shows no drag ghost: %v", tt.Texts())
	}
	if ghost.W <= 0 || ghost.H <= 0 {
		t.Fatalf("the ghost has no box: %v", ghost)
	}
	if ghost.X < 0 || ghost.Y < 0 || ghost.X+ghost.W > width || ghost.Y+ghost.H > height {
		t.Fatalf("the ghost at %v is clipped or outside the %.0fx%.0f window", ghost, width, height)
	}
	// The ghost carries the dragged title, not a blank or another pill.
	title, ok := tt.Find(hover.Title)
	if !ok || title.X < ghost.X-0.5 || title.X+title.W > ghost.X+ghost.W+0.5 || title.Y < ghost.Y-0.5 {
		t.Fatalf("the ghost does not show %q: ghost %v title %v ok=%v", hover.Title, ghost, title, ok)
	}

	second := ui.Point{X: at.X + 28, Y: at.Y}
	tt.MoveTo(second)
	moved, found := tt.Find("tab-drag-ghost")
	if !found {
		t.Fatal("the ghost disappeared while the hand moved")
	}
	if dx, want := moved.X-ghost.X, second.X-first.X; dx < want-0.5 || dx > want+0.5 {
		t.Fatalf("the ghost X went %.2f -> %.2f for a pointer %.2f -> %.2f", ghost.X, moved.X, first.X, second.X)
	}

	tt.Release(second)
	if _, found := tt.Find("tab-drag-ghost"); found {
		t.Fatal("the ghost is still up after the release")
	}
}
