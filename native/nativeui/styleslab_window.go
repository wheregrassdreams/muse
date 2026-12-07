package nativeui

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"muse/stylelab"
	"muse/theme"
)

// openStyleLabWindow gives the style switches a window of their own. The lab
// keeps its choices in the package, so closing and reopening this window is
// only a fresh frame over the same state; the main window and the document
// behind it are untouched.
func (a *App) openStyleLabWindow() {
	if a == nil || !stylelab.Enabled() || a.openToolWindow == nil {
		return
	}
	// The saved background move is a property of the window, not of the panel:
	// apply it before the panel is up, so the first frame already has it.
	theme.SetCanvasShift(float32(stylelab.CanvasMove()) / 100)
	theme.SetPaperShift(float32(stylelab.PaperMove()) / 100)
	if a.styleLabWindow != nil && !a.styleLabWindow.IsDestroyed() {
		a.styleLabWindow.Show()
		a.styleLabWindow.Focus()
		return
	}
	// The view closes itself through the same toolkit window it was built
	// for; the handle is assigned before any frame can ask for it.
	var window *mygo.Window
	window = a.openToolWindow(func(c *ui.Context) {
		stylelab.RenderWindow(c, func() {
			// Both switches are read while drawing, so the main window only
			// needs a new frame; no document state changes with them.
			a.invalidate()
			if window != nil && !window.IsDestroyed() {
				window.Invalidate()
			}
		}, func() {
			if window != nil && !window.IsDestroyed() {
				window.Close()
			}
		})
	}, "Style Lab", stylelab.WindowWidth, stylelab.WindowHeight, func() {
		if a.styleLabWindow == window {
			a.styleLabWindow = nil
		}
	})
	if window == nil {
		return
	}
	a.styleLabWindow = window
}

// toggleStyleLabWindow opens the lab, or closes the one already open. The menu
// accelerator and the window's own close control both end here, so there is
// one answer to "is it up?".
func (a *App) toggleStyleLabWindow() {
	if a == nil {
		return
	}
	if a.styleLabWindow != nil && !a.styleLabWindow.IsDestroyed() {
		a.styleLabWindow.Close()
		return
	}
	a.openStyleLabWindow()
}
