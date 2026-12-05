package icons

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// registered holds the marks the chrome draws that the bundled Lucide catalog
// does not carry in the shape the app needs. They are registered by catalog
// id, so a surface asks for a name, never for a path of its own; the parse is
// cached beside the catalog's, as Fine's is.
//
// Licence: Lucide (ISC), https://lucide.dev. The four corner brackets are the
// fullscreen mark the expand control uses; the catalog's own fullscreen asset
// is the framed-screen variant, so this one keeps the requested shape at
// Lucide's 2 stroke rather than being re-drawn at the call site.
var registered = map[string]string{
	// chevron-down is Lucide's own chevron: the sets' variants are wider and
	// thinner, and at the corner's 12 DIP their 1.5 stroke dissolves, which is
	// what made the plus's menu mark read as a hairline.
	"chevron-down-mark": `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
	// plus-mark and x-mark are Lucide's own, at its 2 stroke: the tab bar's two
	// smallest marks are read at 11-14 DIP, where a 1.5 stroke thins to a hair.
	"plus-mark":  `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="M12 5v14"/></svg>`,
	"x-mark":     `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
	"fullscreen": `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8V4h4"/><path d="M20 8V4h-4"/><path d="M4 16v4h4"/><path d="M20 16v4h-4"/></svg>`,
}

var registeredParsed sync.Map // map[string]*ui.SVG; registered assets never change.

// Registered adapts the mark registered under id. The parsed SVG is shared and
// immutable; callers apply their own size and colour when rendering it. It
// panics on an id outside the registry, as the named accessors do.
func Registered(id string) *ui.SVG {
	if cached, ok := registeredParsed.Load(id); ok {
		return cached.(*ui.SVG)
	}
	source, ok := registered[id]
	if !ok {
		panic("nativeui/icons: missing registered icon " + id)
	}
	icon := ui.MustParseSVG([]byte(source))
	actual, _ := registeredParsed.LoadOrStore(id, icon)
	return actual.(*ui.SVG)
}

// PlusMark and CloseMark are the tab bar's plus and close, in Lucide's own
// weight rather than the icon set's thinner line.
func PlusMark() *ui.SVG  { return Registered("plus-mark") }
func CloseMark() *ui.SVG { return Registered("x-mark") }

// ChevronDownMark is Lucide's chevron for the chrome's small menu corners.
func ChevronDownMark() *ui.SVG { return Registered("chevron-down-mark") }

// Fullscreen is the open-in-a-pane mark: four corner brackets that frame the
// content without drawing a screen around it. It is a control's glyph, so it
// carries Lucide's 2 stroke rather than Fine's lighter 1.5.
func Fullscreen() *ui.SVG { return Registered("fullscreen") }
