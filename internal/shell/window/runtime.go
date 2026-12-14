// Package window owns the MyGo application and window lifecycle, the frame
// composition (Frame/Surface/Action, host assembly) and the workspace panes.
// Product workflows and feature construction arrive as callbacks.
package window

import (
	"os"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type CloseDecision uint8

const (
	CloseProceed CloseDecision = iota
	ClosePrevent
	CloseConfirm
)

// CloseResolution is the explicit user choice from the unsaved-changes
// dialog. Save is committed by the application save workflow before close;
// Discard closes immediately; Cancel keeps the window open.
type CloseResolution uint8

const (
	CloseCancel CloseResolution = iota
	CloseSave
	CloseDiscard
)

func ApproveClose(resolution CloseResolution, save func() error) bool {
	switch resolution {
	case CloseDiscard:
		return true
	case CloseSave:
		return save != nil && save() == nil
	default:
		return false
	}
}

// CloseGate models the one-shot permit required by native window APIs that
// emit another close event after a confirmation callback closes the workspaceui.
type CloseGate struct {
	mu        sync.Mutex
	pending   bool
	confirmed bool
}

func (g *CloseGate) Request(dirty, busy bool) CloseDecision {
	if g == nil {
		return CloseProceed
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending {
		return ClosePrevent
	}
	if g.confirmed {
		g.confirmed = false
		return CloseProceed
	}
	if !dirty {
		return CloseProceed
	}
	if busy {
		return ClosePrevent
	}
	g.pending = true
	return CloseConfirm
}

func (g *CloseGate) Finish(approved bool) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.pending = false
	g.confirmed = approved
	g.mu.Unlock()
}

type RuntimeOptions struct {
	Name                 string
	Title                string
	Width, Height        int
	MinWidth, MinHeight  int
	BackgroundColor      string
	StateKey             string
	Transparent          bool
	Vibrancy             mygo.Vibrancy
	TitleBarStyle        mygo.TitleBarStyle
	TitleBarHeight       int
	TrafficLightPosition *mygo.Point
	// TrafficLightCentreY centred the window controls on a line instead of
	// taking Y as their top edge. 1.0's WindowOptions has no centring value:
	// TrafficLightPosition is the top-left corner and nothing else, so this
	// is kept for callers and not forwarded.
	TrafficLightCentreY float64
	HideWindowButtons   bool
	View                func()
	InstallMenu         func(*mygo.Window)
	OnReady             func()
	// OnStarted runs after the first window is up, for tools that open a
	// window of their own and should land above it rather than under it.
	OnStarted         func()
	OnActivate        func(hasVisibleWindows bool)
	OnLocaleChanged   func(string)
	OnThemeUpdated    func()
	OnWindowAllClosed func()
	OnWillQuit        func(*mygo.QuitEvent)
	IsDirty           func() bool
	IsBusy            func() bool
	CloseDecision     func() CloseDecision
	CompleteClose     func(approved bool)
	ConfirmClose      func(done func(CloseResolution))
	SaveBeforeClose   func() error
	OnWindowClose     func()
	OnRunExit         func()
	OnMaximize        func()
	UpdateTitle       func(*mygo.Window)
	CapturePath       string
	CaptureDelay      time.Duration
	// OnWindow receives the window once it exists, before it shows, so the
	// app can redraw state that changes outside a frame.
	OnWindow func(*mygo.Window)
}

type Runtime struct {
	options RuntimeOptions
	window  *mygo.Window
}

func NewRuntime(options RuntimeOptions) *Runtime { return &Runtime{options: options} }

func (r *Runtime) Run() error {
	if r == nil {
		return nil
	}
	if r.options.Name != "" {
		mygo.App.SetName(r.options.Name)
	}
	if r.options.OnLocaleChanged != nil {
		mygo.App.OnLocaleChanged(r.options.OnLocaleChanged)
	}
	if r.options.OnThemeUpdated != nil {
		mygo.Theme.OnUpdated(r.options.OnThemeUpdated)
	}
	mygo.App.WhenReady(func() {
		if r.options.OnReady != nil {
			r.options.OnReady()
		}
		r.openWindow()
		if r.options.OnStarted != nil {
			r.options.OnStarted()
		}
	})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if r.options.OnActivate != nil {
			r.options.OnActivate(hasVisibleWindows)
		}
		if !hasVisibleWindows {
			r.openWindow()
		}
	})
	mygo.App.OnWindowAllClosed(func() {
		if r.options.OnWindowAllClosed != nil {
			r.options.OnWindowAllClosed()
		} else if runtime.GOOS != "darwin" {
			mygo.App.Quit()
		}
	})
	if r.options.OnWillQuit != nil {
		mygo.App.OnWillQuit(r.options.OnWillQuit)
	}
	err := mygo.App.Run()
	if r.options.OnRunExit != nil {
		r.options.OnRunExit()
	}
	return err
}

func (r *Runtime) Window() *mygo.Window {
	if r == nil {
		return nil
	}
	return r.window
}

func (r *Runtime) OpenWindow() *mygo.Window { return r.openWindow() }

// OpenAuxiliaryWindow opens another window of the running app over the same
// product with its own view. It has the first window's chrome, and closing it
// runs onClose and leaves every other window alone: the toolkit's
// OnWindowAllClosed still answers the last one. A window the toolkit cannot
// give (the event loop has stopped) comes back nil, so the caller keeps its
// single-window state.
func (r *Runtime) OpenAuxiliaryWindow(view func(), title string, onClose func()) *mygo.Window {
	return r.openAuxiliaryWindow(view, title, onClose, nil)
}

// OpenToolWindow opens a compact auxiliary window whose view draws its own
// header and close control: the system's window buttons would sit over it and
// duplicate the close. It is fixed to the size the content asks for, so a
// four-row tool keeps the proportions its card was drawn at.
func (r *Runtime) OpenToolWindow(view func(), title string, width, height int, onClose func()) *mygo.Window {
	return r.openAuxiliaryWindow(view, title, onClose, func(o *mygo.WindowOptions) {
		o.HideWindowButtons, o.TitleBarHeight = true, 0
		if width > 0 {
			o.Width, o.MinWidth = width, width
		}
		if height > 0 {
			o.Height, o.MinHeight = height, height
		}
	})
}

func (r *Runtime) openAuxiliaryWindow(view func(), title string, onClose func(), configure func(*mygo.WindowOptions)) *mygo.Window {
	if r == nil || view == nil {
		return nil
	}
	o := r.windowOptions(title, ui.View(view))
	// Two windows must not write the same saved geometry: the torn-out one
	// opens at the app's default size rather than the first window's state.
	o.StateKey = ""
	tool := configure != nil
	if tool {
		configure(&o)
	}
	window := mygo.NewWindow(o)
	if window.IsDestroyed() {
		return nil
	}
	// A torn-out note stays lit while the app is in the background, as the
	// first window does.
	window.SetActiveAppearance(true)
	window.OnClose(func(*mygo.CloseEvent) {
		if onClose != nil {
			onClose()
		}
	})
	if tool {
		window.SetResizable(false)
		window.Center()
	}
	window.Show()
	window.Focus()
	return window
}

func (r *Runtime) windowOptions(title string, content mygo.Content) mygo.WindowOptions {
	o := r.options
	if title == "" {
		title = o.Title
	}
	return mygo.WindowOptions{
		Title: title, Width: o.Width, Height: o.Height,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight,
		BackgroundColor: o.BackgroundColor, StateKey: o.StateKey,
		Content: content, Transparent: o.Transparent, Vibrancy: o.Vibrancy,
		TitleBarStyle: o.TitleBarStyle, TitleBarHeight: o.TitleBarHeight,
		TrafficLightPosition: o.TrafficLightPosition,
		HideWindowButtons:    o.HideWindowButtons,
		// The native inspector is compiled in unless the build says
		// mygo_noinspector, and Auto resolves to mygo.IsDev(): a play build
		// (go build, not mygo build) keeps it, while MYGO_ENV=production
		// turns it off. The flag reaches a Content window's inspector too, so
		// the lab can be inspected.
		Page: mygo.PageOptions{DevTools: mygo.DevToolsAuto},
	}
}

func (r *Runtime) openWindow() *mygo.Window {
	if r == nil {
		return nil
	}
	if r.window != nil && !r.window.IsDestroyed() {
		r.window.Show()
		r.window.Focus()
		return r.window
	}
	o := r.options
	r.window = mygo.NewWindow(r.windowOptions(o.Title, ui.View(o.View)))
	if o.OnWindow != nil {
		o.OnWindow(r.window)
	}
	// The window's material stays clear while the app is in the background:
	// the translucent shell should not turn into an opaque grey window the
	// moment another app takes the keyboard.
	r.window.SetActiveAppearance(true)
	if o.InstallMenu != nil {
		o.InstallMenu(r.window)
	}
	if o.UpdateTitle != nil {
		o.UpdateTitle(r.window)
	}
	if o.OnMaximize != nil {
		r.window.OnMaximize(o.OnMaximize)
	}
	r.window.OnClose(func(event *mygo.CloseEvent) {
		decision := CloseProceed
		if o.CloseDecision != nil {
			decision = o.CloseDecision()
		} else if o.IsDirty != nil && o.IsDirty() {
			busy := o.IsBusy != nil && o.IsBusy()
			if busy {
				decision = ClosePrevent
			} else {
				decision = CloseConfirm
			}
		}
		switch decision {
		case ClosePrevent:
			event.PreventDefault()
		case CloseConfirm:
			event.PreventDefault()
			if o.ConfirmClose != nil {
				go o.ConfirmClose(func(resolution CloseResolution) {
					mygo.RunOnMain(func() {
						approved := ApproveClose(resolution, o.SaveBeforeClose)
						if !approved {
							if o.CompleteClose != nil {
								o.CompleteClose(false)
							}
							r.window.Invalidate()
							return
						}
						if o.CompleteClose != nil {
							o.CompleteClose(true)
						}
						r.window.Close()
					})
				})
			}
		case CloseProceed:
			if o.OnWindowClose != nil {
				o.OnWindowClose()
			}
		}
	})
	r.window.Show()
	r.window.Focus()
	mygo.App.Focus()
	if o.CapturePath != "" {
		delay := o.CaptureDelay
		if delay <= 0 {
			delay = 1200 * time.Millisecond
		}
		go func(window *mygo.Window) {
			time.Sleep(delay)
			if png, err := window.CapturePage(); err == nil {
				_ = os.WriteFile(o.CapturePath, png, 0o644)
			}
			mygo.App.Exit(0)
		}(r.window)
	}
	return r.window
}

func CaptureDelayFromEnv() time.Duration {
	if value := os.Getenv("TARN_CAPTURE_DELAY_MS"); value != "" {
		if ms, err := strconv.Atoi(value); err == nil && ms > 0 {
			return time.Duration(ms) * time.Millisecond
		}
	}
	return 1200 * time.Millisecond
}
