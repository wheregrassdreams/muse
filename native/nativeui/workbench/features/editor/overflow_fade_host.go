package editor

import (
	"github.com/egoist/mygo/ui"
	render "muse/nativeui/workbench/features/editor/render"
	"muse/nativeui/workbench/framework/overflowfade"
	"muse/theme"
)

// blockFadeReach is a shallow band over a block: a code line's or a picture
// slot's own edge is close to the ink it cuts, and the page is never far.
const blockFadeReach float32 = 16

// horizontalOverflowFade marks the side a block's content continues on when
// the block scrolls sideways: an unbreakable code line, or the Markdown a
// picture slot scrolls across. Tables keep their own fade against the table's
// viewport, and a leaf's vertical scroll is the document's, which the page
// header already fades.
func (e *Editor) horizontalOverflowFade(c *ui.Context, page ui.Rect) {
	if page.W <= 0 || page.H <= 0 {
		return
	}
	for _, l := range e.paintVisibleSpan(e.scroll.Y, e.scroll.Y+e.viewH) {
		if l.kind == kTable || l.h <= 0 {
			continue
		}
		vp := blockViewport(l)
		content := blockContentWidth(l)
		if vp.W <= 0 || content <= vp.W+0.5 {
			continue
		}
		left, right := overflowfade.Cut(l.horizontal.Offset, content-vp.W, true)
		if !left && !right {
			continue
		}
		top := page.Y + vp.Y - e.scroll.Y
		bottom := min(top+vp.H, page.Y+page.H)
		top = max(top, page.Y)
		if bottom-top <= 0 {
			continue
		}
		box := ui.Rect{X: page.X + vp.X, Y: top, W: vp.W, H: bottom - top}
		tint := theme.Paper(e.lk.dark)
		if l.kind == kCode {
			tint = e.lk.panel.Over(tint)
		}
		fade := overflowfade.Fade{
			Edges: overflowfade.Edges{Left: left, Right: right},
			Reach: blockFadeReach,
			Tint:  tint,
		}
		if l.view != nil && l.view.panel {
			// The band belongs to the content: it stays inside the panel's
			// own box, so the fade never paints over a corner the panel draws.
			fade.Clip, fade.ClipRadius = render.ContentClip(box, blockPanelRadius, blockContainerBorder(l))
		}
		ui.Overlay(c, func() {
			overflowfade.Show(c, box, fade)
		})
	}
}
