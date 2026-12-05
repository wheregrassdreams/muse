package navigationrail

import "testing"

// TestTheRailHasLowerAndUpperBounds: the rail is for a document with a few
// headings in it. One heading is not navigation; past MaxItems the comb's pitch
// falls under a tooth's thickness and the panel's list is longer than a hover
// should lay out, so the rail simply does not appear and the sidebar's outline
// is the surface for that document.
func TestTheRailHasLowerAndUpperBounds(t *testing.T) {
	const viewport = 600
	for _, tc := range []struct {
		items int
		want  bool
	}{
		{0, false},
		{1, false},
		{2, true},
		{MaxItems, true},
		{MaxItems + 1, false},
		{500, false},
	} {
		if got := ShouldShow(tc.items, 4000, 600, 800, viewport); got != tc.want {
			t.Fatalf("ShouldShow(%d headings) = %v, want %v", tc.items, got, tc.want)
		}
	}
	// The size checks are unchanged, ceiling or not.
	if ShouldShow(10, 600, 600, 800, viewport) {
		t.Fatal("the rail shows in a document that does not scroll")
	}
	if ShouldShow(10, 4000, 600, 52, viewport) || ShouldShow(10, 4000, 600, 800, 52) {
		t.Fatal("the rail shows in a viewport too small for it")
	}
}
