package editor

import (
	"github.com/egoist/mygo/ui"
	texmath "github.com/wheregrassdreams/tarn/internal/markdown/math"
	media "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/blockcaps"
)

// InlineMathPreview is the editor host seam for the media-owned preview
// behavior. The adapter exposes values and narrow operations only.
func (e *Editor) InlineMathPreview() (media.MathPreviewFrame, bool) {
	if e == nil {
		return media.MathPreviewFrame{}, false
	}
	return media.InlineMathPreview(editorInlineMathHost{editor: e})
}

type editorInlineMathHost struct{ editor *Editor }

// PreviewAllowed asks the formula's block for its card rule instead of
// deciding by itself: the maths result is a hover card whose trigger is the
// caret, the same mechanism as a note link's card.
func (h editorInlineMathHost) PreviewAllowed() bool {
	e := h.editor
	if e == nil || !e.focused || e.isComposing() || e.inlineMath.PreviewHidden() {
		return false
	}
	session, active := e.inlineMath.Range()
	if !active {
		return false
	}
	l := e.leafAt(session.Start)
	if l == nil {
		return false
	}
	card, ok := e.blockCaps(l).HoverCard()
	if !ok {
		return false
	}
	spec, ok := card.CardFor(blockcaps.TargetMath, blockcaps.Range{Start: session.Start, End: session.End})
	if !ok {
		return false
	}
	return spec.Trigger.Holds(blockcaps.Triggers{
		CaretInside: e.inlineMath.ContainsCaret(e.Caret()),
		Focus:       e.focused,
	})
}

func (h editorInlineMathHost) ActiveFormula() (int, string, bool) {
	start, _, tex, ok := h.editor.activeInlineMath()
	return start, tex, ok
}

func (h editorInlineMathHost) CaretRect(offset int) (ui.Rect, bool) {
	return h.editor.caretRect(offset)
}

func (h editorInlineMathHost) CaretOffset() int { return h.editor.Caret() }

func (h editorInlineMathHost) Viewport() (media.Viewport, float32) {
	e := h.editor
	return media.Viewport{X: e.viewport.X, Y: e.viewport.Y, W: e.viewport.W, H: e.viewport.H}, e.scroll.Y
}

func (h editorInlineMathHost) TextStyle() (float32, string, bool) {
	e := h.editor
	return e.lk.size, e.lk.font, e.lk.dark
}

func (h editorInlineMathHost) Typeset(tex string, fontSize float32) (*texmath.Raster, float32, float32, float32, bool) {
	obj, ok := media.TypesetInline(tex, fontSize, false)
	if !ok || obj.Raster == nil {
		return nil, 0, 0, 0, false
	}
	return obj.Raster, obj.Width, obj.Height, obj.Descent, true
}
