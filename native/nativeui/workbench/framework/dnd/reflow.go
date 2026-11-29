package dnd

import "time"

// reflowDuration is how long a row takes to slide to the place a list just
// gave it: long enough to read as motion, short enough not to lag the drag.
const reflowDuration = 180 * time.Millisecond

// reflowMove is one row on its way from where it showed to where it belongs.
type reflowMove struct {
	from, to float32
	start    time.Time
}

// Reflow slides the rows a list pushed aside. Inserting or removing an item
// moves everything under it; the list lays its rows out at their new places,
// and Reflow hands each one the offset that starts it at its old place, so the
// rows close ranks instead of jumping.
//
// One Reflow belongs to one list and lives where that list keeps its state:
//
//	if dy := rows.Slide(c.Now(), path, index*rowPitch); dy != 0 {
//		ui.Box(c).Translate(0, dy).Children(drawRow)
//	}
//
// Keys are anything stable across frames — a path, a tab id.
type Reflow struct {
	shown map[string]float32
	moves map[string]reflowMove
}

// Slide records that key belongs at y this frame and returns how far it must
// be shifted from there to start at the place it showed on the frames before.
// A row that did not move gets zero.
func (r *Reflow) Slide(now time.Time, key string, y float32) float32 {
	if r.shown == nil {
		r.shown = make(map[string]float32, 16)
		r.moves = make(map[string]reflowMove, 4)
	}
	shown, seen := r.shown[key]
	if !seen {
		r.shown[key] = y
		return 0
	}
	to, moving := r.moves[key]
	if !moving {
		if shown == y {
			return 0
		}
		// The layout moved the row: start it where it was last painted.
		r.moves[key] = reflowMove{from: shown, to: y, start: now}
		return shown - y
	}
	if to.to != y {
		// The row is retargeted mid-slide, as a second insert lands: carry on
		// from where it shows rather than snapping back.
		to = reflowMove{from: shown, to: y, start: now}
		r.moves[key] = to
	}
	progress := float32(now.Sub(to.start)) / float32(reflowDuration)
	if progress >= 1 {
		delete(r.moves, key)
		r.shown[key] = y
		return 0
	}
	settled := to.from + (to.to-to.from)*easeOut(progress)
	r.shown[key] = settled
	return settled - y
}

// Settle places key at y without sliding, and ends any slide it has on the
// way: it is already where it shows. That is what a row the list hides while
// it is dragged needs — the gap it will land in already stands for it, so the
// drop must not move it a second time.
func (r *Reflow) Settle(key string, y float32) {
	if r == nil {
		return
	}
	if r.shown == nil {
		r.shown = make(map[string]float32, 16)
		r.moves = make(map[string]reflowMove, 4)
	}
	r.shown[key] = y
	delete(r.moves, key)
}

// Moving reports whether any row is still sliding, so a list asks for the next
// frame while it is.
func (r *Reflow) Moving() bool { return len(r.moves) > 0 }

// easeOut decelerates into the place: the row covers most of the distance
// early, as a thing that has arrived and settled.
func easeOut(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	u := 1 - t
	return 1 - u*u*u
}
