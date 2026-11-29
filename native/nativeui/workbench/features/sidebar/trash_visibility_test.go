package sidebar

import (
	"testing"
)

// The trash target keeps its place at the footer's end and shows only while a
// drag is in flight: nothing moves when one starts, and a resting footer does
// not offer a hole to drop into.
func TestTheTrashShowsOnlyWhileADragIsInFlight(t *testing.T) {
	tester, _ := render(t, testModel(), false)
	rest := trashRect(t, tester)
	restPixel := tester.Image().RGBAAt(int(rest.X+rest.W/2), int(rest.Y+rest.H/2))

	note, ok := tester.Find("Roadmap")
	if !ok {
		t.Fatal("the note row is missing")
	}
	dragOnto(tester, note.X+note.W/2, note.Y+note.H/2, rest.X+rest.W/2, rest.Y+rest.H/2)
	tester.Frame()

	armed := trashRect(t, tester)
	armedPixel := tester.Image().RGBAAt(int(rest.X+rest.W/2), int(rest.Y+rest.H/2))
	if armedPixel == restPixel {
		t.Fatalf("the trash is not showing while a note is dragged over it: %v", armedPixel)
	}
	if armed.X != rest.X || armed.Y != rest.Y {
		t.Fatalf("the target moved when the drag started: %v -> %v", rest, armed)
	}

	tester.CancelPress()
	tester.Frame()
	after := trashRect(t, tester)
	if afterPixel := tester.Image().RGBAAt(int(rest.X+rest.W/2), int(rest.Y+rest.H/2)); afterPixel != restPixel {
		t.Fatalf("the trash stayed shown after the drag ended: %v", afterPixel)
	}
	if after.W != rest.W || after.X != rest.X {
		t.Fatalf("the target's quiet size changed: %v -> %v", rest, after)
	}
}
