package editor

import (
	"image/color"
	"sort"
	"strings"

	"github.com/wheregrassdreams/muse-editor/text/layout"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/navigationrail"
)

// railEdge is how near the document's start or end the view must be for the
// first or last heading to be the current one.
const railEdge = float32(56)

// HeadingRailSnapshot returns the detached heading list and active section
// for a navigation rail. The item slice remains valid until the document
// revision changes. Hover, animation and paint state belong to the UI adapter.
func (e *Editor) HeadingRailSnapshot(viewport navigationrail.ViewportSize) navigationrail.Frame {
	frame := navigationrail.Frame{
		Active: -1, Revision: e.Session.Revision(),
		MarkerColor: color.RGBA{R: e.lk.marker.R, G: e.lk.marker.G, B: e.lk.marker.B, A: e.lk.marker.A},
		// The active tooth marks a heading, so it starts from heading ink; the
		// package's ActiveInk token decides how little of it may show.
		ActiveColor: color.RGBA{R: e.lk.heading.R, G: e.lk.heading.G, B: e.lk.heading.B, A: e.lk.heading.A},
		HoverColor:  color.RGBA{R: e.lk.muted.R, G: e.lk.muted.G, B: e.lk.muted.B, A: e.lk.muted.A},
	}
	if e.railPinned && !e.pageJump && !e.scroll.Scrolling() {
		e.railPinned = false
	}
	if !navigationrail.ShouldShow(len(e.railLeaves), e.docH, e.viewH, viewport.Width, viewport.Height) {
		return frame
	}
	frame.Visible = true
	frame.Active = e.railCurrent()
	if e.railItems == nil || e.railItemsRev != e.Session.Revision() {
		e.railItems = e.railItems[:0]
		for _, leaf := range e.railLeaves {
			e.railItems = append(e.railItems, navigationrail.Item{Offset: leaf.start, Level: leaf.level})
		}
		e.railItemsRev = e.Session.Revision()
	}
	frame.Items = append([]navigationrail.Item(nil), e.railItems...)
	return frame
}

// HeadingRailPreview returns the title and a short excerpt for one item in
// the current snapshot. It is intended to run only for the hovered heading,
// so large documents do not project every section on each frame.
func (e *Editor) HeadingRailPreview(index int) navigationrail.Preview {
	if index < 0 || index >= len(e.railLeaves) {
		return navigationrail.Preview{}
	}
	e.railPreviewText(index)
	return navigationrail.Preview{Title: e.railText, Excerpt: e.railDesc, Level: e.railLeaves[index].level}
}

// JumpToHeading navigates to an exact heading source offset from a snapshot.
// It returns false if the offset no longer identifies a heading.
func (e *Editor) JumpToHeading(revision uint64, offset int) bool {
	if revision != e.Session.Revision() {
		return false
	}
	for i, leaf := range e.railLeaves {
		if leaf.start == offset {
			e.railJump(i)
			return true
		}
	}
	return false
}

// railCurrent returns the heading whose section is current, with the first and
// last headings selected near document edges. The caret decides while it is on
// screen: the reader is working inside that heading's section even when an
// earlier heading is also in view (the H1 above an H2 used to win forever).
// With no caret, or with the caret scrolled out of the viewport, the viewport's
// centre decides, so ordinary scrolling still walks the rail one section at a
// time. Only this editor's own focus counts: a caret visible in another pane
// must not move this rail.
func (e *Editor) railCurrent() int {
	n := len(e.railLeaves)
	if n == 0 {
		return -1
	}
	// A jump in flight owns the answer: neither the caret (which may be off
	// screen for the first frames) nor the scroll position (which is still the
	// old section's) describes where the person asked to be.
	if e.railPinned {
		return e.railPin
	}
	// The caret decides first, wherever the page happens to be scrolled to: a
	// document read from the top still has a caret a few lines down, and the
	// top-edge rule used to answer "first heading" for the whole of it.
	line, ok := e.railCaretLine()
	if !ok {
		// No caret on screen: the scroll position answers, and the two ends of
		// the document keep their first and last heading.
		if e.scroll.Y <= railEdge {
			return 0
		}
		if maxOff := e.docH - e.viewH; maxOff > 0 && e.scroll.Y >= maxOff-railEdge {
			return n - 1
		}
		line = e.scroll.Y + e.viewH/2
	}
	i := sort.Search(n, func(i int) bool { return e.virtualYFor(e.railLeaves[i]) > line })
	return max(i-1, 0)
}

// railCaretLine returns the selection head's line in document coordinates
// while this editor has the keyboard and that line is inside the viewport.
// Offsets and vertical positions share the document space of scroll.Y, so
// "visible" is one comparison, not a projection through the window.
func (e *Editor) railCaretLine() (float32, bool) {
	if !e.focused {
		return 0, false
	}
	r, ok := e.caretRectStatic(e.Caret())
	if !ok || r.H <= 0 {
		return 0, false
	}
	if r.Y < e.scroll.Y || r.Y >= e.scroll.Y+e.viewH {
		return 0, false
	}
	return r.Y, true
}

// JumpToHeadingOffset jumps to a heading the rail drew, straight from its
// source offset. The panel hands back an offset it painted from this document,
// so the revision handshake adds nothing but a way for a press to be dropped
// silently when a frame boundary changes the count.
func (e *Editor) JumpToHeadingOffset(offset int) {
	for i, leaf := range e.railLeaves {
		if leaf.start == offset {
			e.railJump(i)
			return
		}
	}
}

func (e *Editor) railJump(i int) {
	if i < 0 || i >= len(e.railLeaves) {
		return
	}
	e.railPin, e.railPinned = i, true
	if e.railJumpIdx == i && e.frame <= e.railJumpFrame+1 {
		return
	}
	e.railJumpIdx, e.railJumpFrame = i, e.frame
	e.NavigateToOffset(e.railLeaves[i].start, layout.PageJumpCenter)
	e.Focus()
	// The page answers the jump: the heading it landed on holds a quiet wash
	// for a moment and fades it, so a second jump retargets that one mark.
	e.railFlash = railFlash{offset: e.railLeaves[i].start, armed: true}
	e.invalidate()
}

// railPreviewText reads a heading and its section excerpt once per revision.
func (e *Editor) railPreviewText(i int) {
	if i < 0 || i >= len(e.railLeaves) {
		e.railText, e.railDesc = "", ""
		return
	}
	if e.railTextIdx == i && e.railTextRev == e.Session.Revision() {
		return
	}
	leaf := e.railLeaves[i]
	e.railText = strings.TrimSpace(e.plainText(e.p.Parser().Inlines(leaf.id)))
	e.railDesc = ""
	if i < len(e.railNext) && e.railNext[i] != nil && e.railNext[i].id >= 0 {
		e.railDesc = navigationrail.Excerpt(e.plainText(e.p.Parser().Inlines(e.railNext[i].id)))
	}
	e.railTextIdx, e.railTextRev = i, e.Session.Revision()
}

// railPanelTitles is the list panel's headings in the same order as the rail's
// items: the same leaves, projected once per revision because the panel only
// asks while it is on screen.
func (e *Editor) railPanelTitles() []string {
	if e.railTitles != nil && e.railTitlesRev == e.Session.Revision() {
		return e.railTitles
	}
	titles := make([]string, 0, len(e.railLeaves))
	for _, leaf := range e.railLeaves {
		titles = append(titles, strings.TrimSpace(e.plainText(e.p.Parser().Inlines(leaf.id))))
	}
	e.railTitles, e.railTitlesRev = titles, e.Session.Revision()
	return titles
}
