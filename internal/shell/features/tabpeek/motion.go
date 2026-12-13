package tabpeek

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// exitMotion is the card's exit. It is the only duration the house vocabulary
// does not name: the pinned 110 ms fade is shorter than motion.Fade's 120 ms,
// and an exit that arrives late reads as the card lingering. It moves nothing
// on screen, so it still runs when the desktop asks for less motion.
var exitMotion = ui.Animation{Duration: ExitDuration, Ease: ui.EaseIn, NonMotion: true}

// cardMotion is one card's animated placement and appearance. The values are
// paint-time: the position is the house spring and the entrance is the house
// short move, so the card follows the strip from the first frame and keeps its
// momentum when the pointer moves on.
type cardMotion struct {
	x, y  *ui.Animated
	scale *ui.Animated
	alpha *ui.Animated
}

// newCardMotion makes a card's animated values. It must run while a window's
// view or effect is current: the values belong to that window and stop with
// it.
func newCardMotion() *cardMotion {
	return &cardMotion{
		x:     ui.NewAnimated(0, motion.HouseSpring),
		y:     ui.NewAnimated(0, motion.HouseSpring),
		scale: ui.NewAnimated(1, motion.Fast),
		alpha: ui.NewAnimated(1, motion.Fade),
	}
}

// open starts the entrance at the target: the card appears where the pill
// is, and only a later target change has to travel.
func (m *cardMotion) open(at ui.Rect) {
	m.x.Jump(at.X)
	m.y.Jump(at.Y)
	m.scale.Jump(CardInScale)
	m.alpha.Jump(0)
	m.scale.Animate(1, motion.Fast)
	m.alpha.Animate(1, motion.Fade)
}

// move retargets the one card that travels. The spring carries the velocity
// the card had, so crossing three pills is one movement, not three.
func (m *cardMotion) move(at ui.Rect) {
	m.x.Animate(at.X, motion.HouseSpring)
	m.y.Animate(at.Y, motion.HouseSpring)
}

// fade starts the exit's opacity. The position stays where it is: the leave
// grace keeps the card at rest until the fade begins.
func (m *cardMotion) fade() {
	m.alpha.Animate(0, exitMotion)
}

// restore catches a card mid-exit: the opacity returns to the whole.
func (m *cardMotion) restore() {
	m.alpha.Animate(1, motion.Fade)
}

// reset parks the values at rest. The card is not drawn after it, and the next
// open jumps into place.
func (m *cardMotion) reset() {
	m.scale.Jump(1)
	m.alpha.Jump(1)
}
