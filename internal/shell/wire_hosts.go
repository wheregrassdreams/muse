// Hosts wiring: readers/assembly for window-level retained hosts; root owns their state.

package shell

import (
	chromehost "github.com/wheregrassdreams/tarn/internal/shell/chrome"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// newChromeHost builds the window's title-band host over the readers that
// window follows: its size and title bar, its sidebar host's widths and
// reveal, and the two app decisions the band reserves room for (which dock
// the strip is in, and whether the inspector toggle stands in the band).
func (a *App) newChromeHost(host *window.FrameHost, session *window.Session) *chromehost.Host {
	sidebarHost := host.SidebarHost()
	placement := activeInspectorTogglePlacement()
	win, bar := window.ChromeWindow(), window.ChromeBar()
	return chromehost.New(chromehost.Inputs{
		Window: win, Bar: bar,
		PanelOpen:            window.ChromePanelOpen(sidebarHost),
		PanelReveal:          window.ChromePanelReveal(sidebarHost, win, bar),
		LeadingSidebarWidth:  window.ChromeSidebarWidth(sidebarHost, sidebar.Leading),
		TrailingSidebarWidth: window.ChromeSidebarWidth(sidebarHost, sidebar.Trailing),
		TabsInside: chromeReader[bool](func() bool {
			return !a.chromeTabsOutside(session)
		}),
		InspectorOpen:        window.ChromeInspectorOpen(sidebarHost),
		BandMin:              appearance.ChromeBand,
		TabHeight:            appearance.ChromeBand,
		TabGap:               8,
		CanvasInset:          appearance.CanvasInset,
		LeadingAppWidth:      window.ChromeLeadingAppWidth(),
		TrailingAppWidth:     window.ChromeTrailingAppWidth(placement),
		InspectorToggleWidth: appearance.ToggleSize,
		ToggleInset:          window.ChromeToggleInset(),
	})
}

// chromeReader adapts an app function to the band's reader interface. The
// function is read inside the band's Dynamic, so whatever it reads is tracked
// there; Peek runs the same function, because the app's state is a plain value
// rather than a signal.
type chromeReader[T any] func() T

func (r chromeReader[T]) Get() T {
	if r == nil {
		var zero T
		return zero
	}
	return r()
}

func (r chromeReader[T]) Peek() T { return r.Get() }

// chromeTabsOutside is the band's dock decision for the window being drawn:
// the same expression windowFrame uses, so the band's TabsInside and the
// canvas's TabsOutside cannot disagree.
func (a *App) chromeTabsOutside(session *window.Session) bool {
	surface := a.mainSurface(session)
	if a.override != nil {
		surface.Kind = *a.override
	}
	return surface.Kind == window.Document || !a.panelState.tabsInside
}

// sidebarHostConfig is the window's opening sidebar state: the persisted
// preference, or (with no preference yet) open at the host's fitted width.
func (a *App) sidebarHostConfig() sidebar.Config {
	open, width := true, float64(0)
	if a != nil && a.features.settings != nil {
		open, width = a.features.settings.SidebarPreference()
	}
	trailing := sidebar.DefaultLimits(sidebar.Trailing)
	trailing.Default = layout.InspectorColumnWidth(
		propertypanel.SheetWidth, appearance.CanvasInset, layout.DefaultSeam, appearance.FrameInsets().Right)
	return sidebar.Config{
		Leading:  sidebar.DefaultLimits(sidebar.Leading),
		Trailing: trailing,
		Default:  sidebar.Persisted{Open: open, Width: float32(width)},
	}
}

// sidebarHost is the window's sidebar host: the one owner of open, width,
// reveal and surface for that window.
func (a *App) sidebarHost(session *window.Session) *sidebar.Host {
	w := a.windowHostFor(session)
	if w == nil {
		return nil
	}
	return w.SidebarHost()
}

// sidebarState reads one window's leading sidebar as this frame sees it.
func (a *App) sidebarState(session *window.Session) sidebar.State {
	if h := a.sidebarHost(session); h != nil {
		return h.State(sidebar.Leading)
	}
	return sidebar.State{Open: true, Width: 268, Reveal: 268}
}

// panelOpen reports the current window's sidebar state for the app's own
// queries (menu checks, the outline row, the header). Outside a frame that is
// the focused window, so a second window never reads the first one's host.
func (a *App) panelOpen() bool { return a.sidebarState(a.activeSession()).Open }

// sidebarReveal is the animated width the current window's header and canvas
// left inset follow.
func (a *App) sidebarReveal() float32 { return a.sidebarState(a.activeSession()).Reveal }
