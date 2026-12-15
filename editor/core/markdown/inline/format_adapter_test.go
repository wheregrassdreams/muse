package inline

import "testing"

func TestUnwrapSelectionUsesParsedDelimiters(t *testing.T) {
	source := "before **bold** after"
	plan, ok := UnwrapSelection(source, Range{Start: 9, End: 13}, Range{Start: 7, End: 15}, MarkerStrong, "**", "**")
	if !ok {
		t.Fatal("UnwrapSelection did not find parsed strong delimiters")
	}
	if got, want := len(plan.Edits), 2; got != want {
		t.Fatalf("edit count = %d, want %d", got, want)
	}
	wantRanges := [][2]int{{7, 9}, {13, 15}}
	for i, want := range wantRanges {
		got := plan.Edits[i]
		if got.Range.Start != want[0] || got.Range.End != want[1] || got.Text != "" {
			t.Errorf("edit %d = %+v, want [%d,%d) -> empty", i, got, want[0], want[1])
		}
	}
}
