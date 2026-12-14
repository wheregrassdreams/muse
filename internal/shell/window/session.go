package window

import (
	"github.com/egoist/mygo"
	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
)

// Session is what one window is looking at. The workspace is shared; a window only
// remembers which pane and tab it shows, so tearing a tab out is a second view of
// the same vault rather than a second application. The logical state — focused
// tab and pane, navigation history, whether it is the first window — lives in
// applicationwindow.Session; this type adds the two things only the toolkit knows.
type Session struct {
	*applicationwindow.WindowSession
	// Window is the MyGo window this session draws in: nil until the toolkit hands
	// one over, and always nil in a headless app.
	Window *mygo.Window
	// Host is this window's frame composer. It is built once and keeps its ports on
	// this session, so no window's chrome is composed from another window's state.
	Host *FrameHost
}
