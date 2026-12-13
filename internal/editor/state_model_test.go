package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// These tests pin the retained state model of the editor's surface: a
// measurement is published through the content-height signal, the smooth
// caret's geometry follows readers, and a caret move paints without the view
// running again. Their mount is a plain view, not the remaking harness:
// tt.Frame() then paints retained state, and Editor.frame tells whether the
// view ran at all.

// newStaticHarness mounts an editor once. Nothing bumps a revision, so the
// view runs only as a root view does; the frames that follow paint state.
func newStaticHarness(t *testing.T, src string, setup func(*Editor)) *harness {
	t.Helper()
	h := &harness{t: t}
	h.e = New(src, editorTestOptions(Options{FontSize: 16}))
	if setup != nil {
		setup(h.e)
	}
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			h.e.View().Style(style.Grow(1))
		})
	}, 1000, 700)
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// TestContentHeightPublishSettlesWithoutAFrame: the content height is a
// retained signal write, so once the layout has measured the document an idle
// editor publishes nothing more and asks for no frame.
func TestContentHeightPublishSettlesWithoutAFrame(t *testing.T) {
	h := newStaticHarness(t, strings.Repeat("paragraph text that wraps a little\n\n", 120), nil)
	h.tt.Frame()
	h.tt.Frame()
	want := max(h.e.docH, h.e.viewH)
	if want <= 0 {
		t.Fatal("the editor measured neither a document nor a viewport height")
	}
	if got := h.e.contentH.Peek(); got != want {
		t.Fatalf("contentH = %v, want max(docH, viewH) = %v", got, want)
	}
	for i := 0; i < 3; i++ {
		h.tt.Frame()
		if h.tt.FrameRequested() {
			t.Fatalf("idle frame %d asked for another: the height publish left a frame behind", i)
		}
	}
}

// TestContentHeightPublishDoesNotRunTheView: measuring the document is a
// signal write, not a rebuild request. A resize whose layout changes the
// measured height must not run the view again.
func TestContentHeightPublishDoesNotRunTheView(t *testing.T) {
	h := newStaticHarness(t, strings.Repeat("a paragraph that wraps at narrow widths, with enough words to move the height\n\n", 60), nil)
	frames := h.e.frame
	before := h.e.contentH.Peek()
	h.tt.Resize(520, 640)
	if h.e.frame != frames {
		t.Fatalf("the height publish ran the view again: frame %d -> %d", frames, h.e.frame)
	}
	want := max(h.e.docH, h.e.viewH)
	if got := h.e.contentH.Peek(); got != want {
		t.Fatalf("after the narrower layout contentH = %v, want %v", got, want)
	}
	if before == want {
		t.Fatal("the narrower layout did not change the measured height, so the publish was not exercised")
	}
}

// TestSmoothCaretOverlayGeometryFollowsItsReaders: the smooth cursor's
// overlay binds its width and height to readers, so a window resize updates
// it without the view running again (the old attributes were fixed at the
// build). Its Top follows the scroll signal.
func TestSmoothCaretOverlayGeometryFollowsItsReaders(t *testing.T) {
	h := newStaticHarness(t, "alpha\nbeta\ngamma\ndelta\nepsilon", func(e *Editor) {
		opts := e.Options()
		opts.SmoothCursor = true
		e.SetOptions(opts)
		e.SetKeymap("vim")
	})
	if !h.e.caretOverlay.Valid() {
		t.Fatal("smooth cursor is on in normal mode but no caret overlay was built")
	}
	frames := h.e.frame
	h.tt.Resize(1400, 1000)
	if h.e.frame != frames {
		t.Fatalf("the resize ran the view: frame %d -> %d", frames, h.e.frame)
	}
	b := h.e.caretOverlay.Bounds()
	if b.W < 1400 || b.H < 1000 {
		t.Fatalf("caret overlay bounds %v do not cover the 1400x1000 window", b)
	}
}

// TestCaretMoveMarksTheOverlayWithoutRebuilding: a caret move is state the
// smooth overlay follows, not a reason to run the view. The document surface
// is not rebuilt; the overlay's repaint clock is what changes.
func TestCaretMoveMarksTheOverlayWithoutRebuilding(t *testing.T) {
	h := newStaticHarness(t, "alpha beta gamma", func(e *Editor) {
		opts := e.Options()
		opts.SmoothCursor = true
		e.SetOptions(opts)
		e.SetKeymap("vim")
	})
	if !h.e.caretOverlay.Valid() {
		t.Fatal("no caret overlay to follow the caret")
	}
	frames := h.e.frame
	ticks := h.e.caretOverlayTick.Peek()
	h.e.setCaret(0, false)
	h.e.setCaret(3, false)
	h.tt.Frame()
	if h.e.frame != frames {
		t.Fatalf("the caret move ran the view: frame %d -> %d", frames, h.e.frame)
	}
	if got := h.e.caretOverlayTick.Peek(); got <= ticks {
		t.Fatalf("caret overlay tick = %d, want more than %d after the caret moved", got, ticks)
	}
}

// TestCaretMovePaintsWithoutAFullRebuild: a key that moves the selection
// repaints the editor on its own frame while the view stays as it was.
func TestCaretMovePaintsWithoutAFullRebuild(t *testing.T) {
	h := newStaticHarness(t, "hello world", nil)
	h.e.Focus()
	h.e.focused = true
	h.e.setCaret(0, false)
	h.tt.Frame()
	frames := h.e.frame
	before := h.tt.Image()
	// Shift turns the move into a selection, whose ink is always painted,
	// even while the caret itself is in its blink's off phase.
	h.tt.Key(ui.Shift, ui.KeyRight)
	if h.e.frame != frames {
		t.Fatalf("the key ran the view again: frame %d -> %d", frames, h.e.frame)
	}
	after := h.tt.Image()
	diff := 0
	for y := 0; y < before.Bounds().Dy(); y++ {
		for x := 0; x < before.Bounds().Dx(); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				diff++
			}
		}
	}
	if diff == 0 {
		t.Fatal("the caret move painted no pixel on its own frame")
	}
}
