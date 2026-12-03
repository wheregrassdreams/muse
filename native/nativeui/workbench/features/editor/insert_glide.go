package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

// glideDebug appends one line to a log beside the app's temp files. It exists
// only to answer "did the glide run" on a machine where the animation is too
// short to see; it is off unless MUSE_GLIDE_DEBUG is set.
func glideDebug(format string, args ...any) {
	if os.Getenv("MUSE_GLIDE_DEBUG") == "" {
		return
	}
	path := filepath.Join(os.TempDir(), "muse-glide.log")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}

// insertGlideDuration is how long the text below a new line takes to reach the
// place it now belongs. Short enough to read as the line making room rather
// than as an animation, long enough that the eye follows it instead of seeing a
// jump.
const insertGlideDuration = 140 * time.Millisecond

// The glide is the room a line adds or gives back. When a paragraph grows or
// shrinks by a line, everything under it moves in the layout; painted from
// where it was, it slides into place, so an insertion reads as the line being
// opened and a deletion as the line being closed, rather than the page
// jumping.
//
// Only the blocks after the caret's leaf glide: the leaf the caret is in keeps
// its own top, because its first line did not move, only the lines below the
// break inside it did.
type insertGlide struct {
	fromY float32
	down  float32
	start time.Time
	// pending is the document height before an edit that may have made room.
	// Any entry point that opens a transaction sets it — a key, a vim command,
	// a paste — so the glide follows the edit and not a particular keystroke.
	pending float32
}

// markInsertGlideBefore records the document height an edit starts from. It is
// called when a transaction opens, so whatever inserts text — the Enter key, a
// vim command, a paste, an autocompletion — is measured the same way.
func (e *Editor) markInsertGlideBefore() {
	if e == nil || e.insertGlide.pending > 0 {
		return
	}
	e.layoutIfNeeded()
	e.insertGlide.pending = e.docH
}

// settleInsertGlide turns the room an edit made into a glide, once the layout
// has measured the new document. A change that left the document's height
// alone — typing a character inside a line — has nothing to glide.
func (e *Editor) settleInsertGlide() {
	if e == nil || e.insertGlide.pending <= 0 {
		return
	}
	before := e.insertGlide.pending
	e.insertGlide.pending = 0
	// Positive when the edit opened room and negative when it closed some:
	// the glide runs the same either way, the sign saying which way the text
	// under it travels.
	down := e.docH - before
	if abs(down) <= 0.5 {
		return
	}
	leaf := e.anchorLeafForGlide()
	if leaf == nil {
		return
	}
	e.insertGlide.fromY, e.insertGlide.down, e.insertGlide.start = leaf.y, down, time.Now()
	glideDebug("begin fromY=%.1f down=%.1f caret=%d leaf=%d", leaf.y, down, e.Caret(), leaf.lineStart)
	e.invalidate()
}

// anchorLeafForGlide is the block the glide starts at: the caret's own, or the
// next one when the caret sits between blocks — after a linewise delete the
// caret rests on a blank line, and the block it now opens is the one that took
// the room back.
func (e *Editor) anchorLeafForGlide() *leaf {
	if l := e.leafAt(e.Caret()); l != nil {
		return l
	}
	caret := e.Caret()
	for _, l := range e.visibleLeaves {
		if l.end >= caret {
			return l
		}
	}
	if n := len(e.visibleLeaves); n > 0 {
		return e.visibleLeaves[n-1]
	}
	return nil
}

// gliding reports whether the glide is still running, and ends it once it has
// played out. It is written for the paint pass, which is the only reader.
func (e *Editor) gliding(now time.Time) bool {
	if e.insertGlide.start.IsZero() {
		return false
	}
	if now.Sub(e.insertGlide.start) >= insertGlideDuration {
		e.insertGlide = insertGlide{}
		return false
	}
	return true
}

// glideOffset is how far a leaf is painted from where it now belongs: below
// its place after an insertion, above it after a deletion, zero once the glide
// is over.
func (e *Editor) glideOffset(leaf *leaf, now time.Time) float32 {
	if e.insertGlide.start.IsZero() || leaf == nil {
		return 0
	}
	// An insertion leaves the caret's own block where it was and moves the ones
	// under it; a deletion moves the caret's block too, since the room was
	// taken from under it.
	if e.insertGlide.down > 0 && leaf.y <= e.insertGlide.fromY {
		return 0
	}
	if e.insertGlide.down < 0 && leaf.y < e.insertGlide.fromY {
		return 0
	}
	progress := float32(now.Sub(e.insertGlide.start)) / float32(insertGlideDuration)
	progress = min(max(progress, 0), 1)
	return -e.insertGlide.down * (1 - ui.EaseOut(progress))
}
