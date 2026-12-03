package nativeui

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"muse/fontlab"
)

// openFontLabWindow gives the comparison a window of its own. The lab keeps
// its choices in the package, so closing and reopening this window is only a
// fresh frame over the same state; the main window and the document behind it
// are untouched.
func (a *App) openFontLabWindow() {
	if a == nil || !fontlab.Enabled() || a.openToolWindow == nil {
		return
	}
	if a.fontLabWindow != nil && !a.fontLabWindow.IsDestroyed() {
		a.fontLabWindow.Show()
		a.fontLabWindow.Focus()
		return
	}
	// The view closes itself through the same toolkit window it was built for;
	// the handle is assigned before any frame can ask for it.
	var window *mygo.Window
	window = a.openToolWindow(func(c *ui.Context) {
		fontlab.RenderWindow(c, func() {
			// The editor's options carry the Document and Code families, and
			// these two act on the main window's frame, not this one.
			a.configureActiveNote(0)
			a.invalidate()
			if window != nil && !window.IsDestroyed() {
				window.Invalidate()
			}
		}, func() {
			if window != nil && !window.IsDestroyed() {
				window.Close()
			}
		})
	}, "Font Lab", fontlab.WindowWidth, fontlab.WindowHeight, func() {
		if a.fontLabWindow == window {
			a.fontLabWindow = nil
		}
	})
	if window == nil {
		return
	}
	a.fontLabWindow = window
}

// toggleFontLabWindow opens the lab, or closes the one already open. The menu
// accelerator and the window's own close control both end here, so there is
// one answer to "is it up?".
func (a *App) toggleFontLabWindow() {
	if a == nil {
		return
	}
	if a.fontLabWindow != nil && !a.fontLabWindow.IsDestroyed() {
		a.fontLabWindow.Close()
		return
	}
	a.openFontLabWindow()
}
