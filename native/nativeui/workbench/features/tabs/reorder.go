package tabs

// The reorder trigger sits on the seam between two places, not in a pill's
// middle: it fires a little past the seam going right and a little short of it
// coming back, so the hand travels as far to take a place as it does to give it
// back, and the dead band between the two is twice the bias. The number is
// eye-tuned against the browser strips this bar is compared with, not derived.
const (
	// reorderEdgeBias is how far past the seam a rightward drag takes the
	// neighbour's place, and how far short of it a leftward drag gives it back.
	reorderEdgeBias float32 = 0.12
)

// restPlaces is the x each pill rests at, one tabGap apart, ignoring the gap a
// drag opens. The pointer is judged against these and not against the pills
// the gap pushed aside: the gap moves when the index does, so judging on it
// would move the boundary the hand just crossed and stretch the way back to a
// whole pill. A boundary that stays put, plus the hysteresis above, is the
// small dead band the trigger is meant to have.
func restPlaces(widths []float32) []float32 {
	xs := make([]float32, len(widths))
	x := float32(0)
	for i, w := range widths {
		xs[i] = x
		x += w + tabGap
	}
	return xs
}

// dropIndex is where the dragged pill would land: the number of the strip's
// other pills the pointer has passed. held is the index the last frame picked,
// and tells the two directions apart: taking a place needs the pointer a bias
// past the seam, giving it back needs it a bias short of the same seam. The
// order matters: the way back has to sit behind the way in, so a pointer that
// stops between the two keeps the place it took. With both thresholds on the
// same side of the seam the second frame would undo what the first just did,
// and the gap would flip every frame.
func dropIndex(local float32, widths, rest []float32, dragged, held int) int {
	index := 0
	for i, w := range widths {
		if i == dragged {
			continue
		}
		at := rest[i] + reorderEdgeBias*w
		if index < held {
			at = rest[i] - reorderEdgeBias*w
			// The first place has no pill before it to give the bias back
			// through: a bias short of the strip's own start would put the
			// threshold outside the strip, so a drag could only take the first
			// place by leaving the strip altogether. The way back stops on the
			// seam instead.
			if index == 0 && at < rest[i] {
				// The front seam has no pill before it to give the bias
				// back through, so it leans the other way: the first place is
				// taken just inside the first pill, which is where a hand
				// aimed at the front of the strip actually is.
				at = rest[i] + reorderEdgeBias*w/2
			}
		}
		if local < at {
			break
		}
		index++
	}
	return index
}
