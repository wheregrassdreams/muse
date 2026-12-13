package dnd

import "github.com/egoist/mygo/ui"

// SuppressWhile returns a tooltip value for a surface that keeps its tips off
// while a drag is in flight: the text while suppressed reports false, and ""
// while it is true. Element.Tooltip hides a tip whose value is empty, so a tip
// already attached goes as the drag starts and the text comes back as it ends,
// without building the strip again and without a timer.
//
// The toolkit hides no tooltip globally: a tip belongs to its element, so each
// surface opts in where it makes the element whose tip would show. dragging is
// any ui.Reader[bool] the surface keeps, as the signal it sets as its drags
// start and end:
//
//	pill.Tooltip(dnd.SuppressWhile(func() string { return pillTooltip(tab) }, dragging))
func SuppressWhile(text func() string, suppressed ui.Reader[bool]) func() string {
	return func() string {
		if suppressed.Get() {
			return ""
		}
		return text()
	}
}
