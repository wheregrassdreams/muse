package editor

// The hidden frontmatter is a range the page does not paint, so it is also a
// range no caret, selection, search hit or replace range may enter. This file
// is the one clamp: the Session setters, Select, SelectAll and the navigation
// entry points ask bodyStart, and the vim adapter asks firstStop for "first
// line". Search reads the span's mask instead of filtering afterwards.
//
// The clamp is conditional: when the frontmatter is visible (source mode, or a
// caller that asked not to hide it) every offset is addressable as before.

// bodyStart is where the body begins while the frontmatter is hidden, or 0
// when it is visible or absent. e.frontmatter is refreshed by sync, so the
// clamp costs no scan.
func (e *Editor) bodyStart() int {
	if e == nil || !e.opts.HideFrontmatter {
		return 0
	}
	return e.frontmatter.BodyStart
}

// BodyStart is the first offset of the body while the frontmatter is hidden,
// and 0 when the frontmatter is visible or absent. Hosts use it to keep search
// and replace out of a range the page does not paint.
func (e *Editor) BodyStart() int { return e.bodyStart() }

// clampToBody keeps off out of the hidden frontmatter.
func (e *Editor) clampToBody(off int) int {
	if start := e.bodyStart(); start > 0 && off < start {
		return start
	}
	return off
}

// clampRange keeps both edges of a selection out of the hidden frontmatter.
// A range that would collapse clamps to the body's first offset.
func (e *Editor) clampRange(anchor, head int) (int, int) {
	start := e.bodyStart()
	if start <= 0 {
		return anchor, head
	}
	if anchor < start {
		anchor = start
	}
	if head < start {
		head = start
	}
	return anchor, head
}

// searchSource is what vim search and its highlights read: the note with the
// hidden YAML masked, so a match can never point inside it while every match
// after it keeps its real byte offset.
func (e *Editor) searchSource() string {
	src := e.Source()
	if e.bodyStart() == 0 {
		return src
	}
	return e.frontmatter.Mask(src)
}
