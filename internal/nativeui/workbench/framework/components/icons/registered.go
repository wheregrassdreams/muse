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
	// wiki-note and wiki-image are Lucide's file-text and image, the pair the
	// inline-link picker draws at 14 DIP. They are registered names because the
	// picker's candidates are vault targets, not catalog lookups: the surface
	// asks for a wiki mark and gets Lucide's own path at its 2 stroke, never a
	// path parsed at the call site.
	"wiki-note":  `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M10 9H8"/><path d="M16 13H8"/><path d="M16 17H8"/></svg>`,
	"wiki-image": `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2" ry="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"/></svg>`,
	// panel-left-mark and panel-right-mark are the two sidebar toggles' marks:
	// SVG Repo's "sidebar-left" and "sidebar-right", the pair the Style Lab
	// tried and the shell shipped. They are a filled family on a 56-unit grid,
	// deliberately not the catalog's panel line marks: one window's two ends
	// carry one family, so the pair was promoted together out of the lab.
	// Registered here so no call site carries a path; the parse is cached
	// beside the catalog's, as Fine's is.
	//
	// Licence: MIT, via https://www.svgrepo.com/svg/437223/sidebar-left and
	// https://www.svgrepo.com/svg/437224/sidebar-right (the files carry no
	// notice). Attribution kept here because the artwork is not ours.
	"panel-left-mark":  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 56 56" fill="currentColor"><path d="M 7.7148 49.5742 L 48.2852 49.5742 C 53.1836 49.5742 55.6446 47.1367 55.6446 42.3086 L 55.6446 13.6914 C 55.6446 8.8633 53.1836 6.4258 48.2852 6.4258 L 7.7148 6.4258 C 2.8398 6.4258 .3554 8.8398 .3554 13.6914 L .3554 42.3086 C .3554 47.1602 2.8398 49.5742 7.7148 49.5742 Z M 7.7851 45.8008 C 5.4413 45.8008 4.1288 44.5586 4.1288 42.1211 L 4.1288 13.8789 C 4.1288 11.4414 5.4413 10.1992 7.7851 10.1992 L 18.2148 10.1992 L 18.2148 45.8008 Z M 48.2147 10.1992 C 50.5350 10.1992 51.8708 11.4414 51.8708 13.8789 L 51.8708 42.1211 C 51.8708 44.5586 50.5350 45.8008 48.2147 45.8008 L 21.8944 45.8008 L 21.8944 10.1992 Z M 13.7148 18.8945 C 14.4179 18.8945 15.0507 18.2617 15.0507 17.5820 C 15.0507 16.8789 14.4179 16.2696 13.7148 16.2696 L 8.6757 16.2696 C 7.9726 16.2696 7.3632 16.8789 7.3632 17.5820 C 7.3632 18.2617 7.9726 18.8945 8.6757 18.8945 Z M 13.7148 24.9649 C 14.4179 24.9649 15.0507 24.3320 15.0507 23.6289 C 15.0507 22.9258 14.4179 22.3398 13.7148 22.3398 L 8.6757 22.3398 C 7.9726 22.3398 7.3632 22.9258 7.3632 23.6289 C 7.3632 24.3320 7.9726 24.9649 8.6757 24.9649 Z M 13.7148 31.0118 C 14.4179 31.0118 15.0507 30.4258 15.0507 29.7227 C 15.0507 29.0196 14.4179 28.4102 13.7148 28.4102 L 8.6757 28.4102 C 7.9726 28.4102 7.3632 29.0196 7.3632 29.7227 C 7.3632 30.4258 7.9726 31.0118 8.6757 31.0118 Z"/></svg>`,
	"panel-right-mark": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 56 56" fill="currentColor"><path d="M 7.7148 49.5742 L 48.2852 49.5742 C 53.1836 49.5742 55.6446 47.1367 55.6446 42.3086 L 55.6446 13.6914 C 55.6446 8.8633 53.1836 6.4258 48.2852 6.4258 L 7.7148 6.4258 C 2.8398 6.4258 .3554 8.8398 .3554 13.6914 L .3554 42.3086 C .3554 47.1602 2.8398 49.5742 7.7148 49.5742 Z M 7.7851 45.8008 C 5.4413 45.8008 4.1288 44.5586 4.1288 42.1211 L 4.1288 13.8789 C 4.1288 11.4414 5.4413 10.1992 7.7851 10.1992 L 34.1523 10.1992 L 34.1523 45.8008 Z M 48.2147 10.1992 C 50.5350 10.1992 51.8708 11.4414 51.8708 13.8789 L 51.8708 42.1211 C 51.8708 44.5586 50.5350 45.8008 48.2147 45.8008 L 37.8319 45.8008 L 37.8319 10.1992 Z M 42.3319 18.8945 L 47.3478 18.8945 C 48.0740 18.8945 48.6836 18.2617 48.6836 17.5820 C 48.6836 16.8789 48.0740 16.2696 47.3478 16.2696 L 42.3319 16.2696 C 41.6288 16.2696 40.9960 16.8789 40.9960 17.5820 C 40.9960 18.2617 41.6288 18.8945 42.3319 18.8945 Z M 42.3319 24.9649 L 47.3478 24.9649 C 48.0740 24.9649 48.6836 24.3320 48.6836 23.6289 C 48.6836 22.9258 48.0740 22.3398 47.3478 22.3398 L 42.3319 22.3398 C 41.6288 22.3398 40.9960 22.9258 40.9960 23.6289 C 40.9960 24.3320 41.6288 24.9649 42.3319 24.9649 Z M 42.3319 31.0118 L 47.3478 31.0118 C 48.0740 31.0118 48.6836 30.4258 48.6836 29.7227 C 48.6836 29.0196 48.0740 28.4102 47.3478 28.4102 L 42.3319 28.4102 C 41.6288 28.4102 40.9960 29.0196 40.9960 29.7227 C 40.9960 30.4258 41.6288 31.0118 42.3319 31.0118 Z"/></svg>`,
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

// WikiNote and WikiImage are the inline-link picker's two type marks: Lucide's
// file-text and image at its own 2 stroke. The picker draws them at 14 DIP and
// gives both one quiet ink, so shape carries the type and colour does not.
func WikiNote() *ui.SVG  { return Registered("wiki-note") }
func WikiImage() *ui.SVG { return Registered("wiki-image") }

// PanelRightMark is the inspector toggle's mark: SVG Repo's sidebar-right, the
// shipped sidebar-left's other hand from the same family. Registering the pair
// keeps the window's two ends one family; mixing the filled left mark with the
// catalog's line panel-right would put two cousins at one window.
func PanelRightMark() *ui.SVG { return Registered("panel-right-mark") }
