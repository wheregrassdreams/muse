package dnd

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
)

// reflowDuration is how long a row takes to slide to the place a list just
// gave it: long enough to read as motion, short enough not to lag the drag.
// The number is §17's and stays; the primitive is §23's: the row is not under
// the pointer — the gap is — so each index change is an arrival, which the
// rule table gives a Tween rather than a spring.
const reflowDuration = 180 * time.Millisecond

// reflowTween is one row's arrival: the house ease-out over the reflow's
// duration, from where the row shows to the place the list gave it.
func reflowTween(from, to float32, start time.Time) motion.Tween {
	return motion.Tween{From: from, To: to, Start: start, Duration: reflowDuration, Curve: ui.EaseOut}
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
// A row's place changes when the list's index changes, not every frame: the
// arrival is a tween, and a second change during it restarts from where the
// row shows. There is no interaction for the row itself to track — the gap a
// drag opens is the row the pointer steers — so it is not a spring.
//
// Keys are anything stable across frames — a path, a tab id.
type Reflow struct {
	shown map[string]float32
	moves map[string]motion.Tween
}

// Slide records that key belongs at y this frame and returns how far it must
// be shifted from there to start at the place it showed on the frames before.
// A row that did not move gets zero.
func (r *Reflow) Slide(now time.Time, key string, y float32) float32 {
	if r.shown == nil {
		r.shown = make(map[string]float32, 16)
		r.moves = make(map[string]motion.Tween, 4)
	}
	shown, seen := r.shown[key]
	if !seen {
		r.shown[key] = y
		return 0
	}
	move, moving := r.moves[key]
	if !moving {
		if shown == y {
			return 0
		}
		// The layout moved the row: start it where it was last painted.
		r.moves[key] = reflowTween(shown, y, now)
		return shown - y
	}
	if move.To != y {
		// The row is retargeted mid-slide, as a second insert lands: carry on
		// from where it shows rather than snapping back. The tween restarts
		// from there, which is what the row's arrival is: there is no velocity
		// to carry, because the pointer never steers the row itself.
		move = reflowTween(shown, y, now)
		r.moves[key] = move
	}
	if move.Done(now) {
		delete(r.moves, key)
		r.shown[key] = y
		return 0
	}
	settled := move.At(now)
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
		r.moves = make(map[string]motion.Tween, 4)
	}
	r.shown[key] = y
	delete(r.moves, key)
}

// Moving reports whether any row is still sliding, so a list asks for the next
// frame while it is.
func (r *Reflow) Moving() bool { return len(r.moves) > 0 }
