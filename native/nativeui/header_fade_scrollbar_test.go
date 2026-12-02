package nativeui

import "testing"

func fadeAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestHeaderFadeLeavesTheDocumentScrollbarAlone is the floating header's side
// of the fade contract: the strip dims the note under it, but the document's
// scrollbar keeps its colour where it crosses the band. The bar's top used to
// wash out into the paper, so the thumb read as fading into nothing.
func TestHeaderFadeLeavesTheDocumentScrollbarAlone(t *testing.T) {
	// A small scroll puts the thumb's top at y=56: inside the editor's band
	// (top at y=44, 44 DIP of header + its 8 DIP reach) and inside the thumb.
	_, tt, ed := fadeApp(t, 5)
	img := tt.Image()

	// The bar is the darkest column in the page's right gutter, below the
	// band.
	barX, barInk := -1, 255
	for x := int(ed.X+ed.W) - 14; x < int(ed.X+ed.W)-1; x++ {
		if v := int(img.RGBAAt(x, 140).R); v < barInk {
			barX, barInk = x, v
		}
	}
	if barX < 0 || barInk > 220 {
		t.Fatalf("no scrollbar was painted in the page's gutter (editor %+v): %v", ed, barInk)
	}
	inBand := img.RGBAAt(barX, 61)
	below := img.RGBAAt(barX, 120)
	if inBand.R > 220 {
		t.Fatalf("the scrollbar is washed out under the header: %v at y=61, %v below the band", inBand, below)
	}
	for _, d := range []int{
		fadeAbs(int(inBand.R) - int(below.R)),
		fadeAbs(int(inBand.G) - int(below.G)),
		fadeAbs(int(inBand.B) - int(below.B)),
	} {
		if d > 2 {
			t.Fatalf("the thumb fades under the header: %v at y=61, %v below the band", inBand, below)
		}
	}

	// The fade still dims the note: ink under the band is lighter than the
	// same text below it.
	darkest := func(y0, y1 int) int {
		best := 255
		for y := y0; y < y1; y++ {
			for x := int(ed.X) + 40; x < int(ed.X+ed.W)-30; x++ {
				c := img.RGBAAt(x, y)
				if l := (int(c.R) + int(c.G) + int(c.B)) / 3; l < best {
					best = l
				}
			}
		}
		return best
	}
	if band, clear := darkest(46, 62), darkest(90, 110); band <= clear+15 {
		t.Fatalf("the note under the header is as sharp as the note below it: %d vs %d", band, clear)
	}
}
