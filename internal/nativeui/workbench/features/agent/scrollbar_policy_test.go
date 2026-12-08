package agent

import (
	"image"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/internal/scrollcheck"
)

// TestAgentBarOnlyWhileScrolling pins the conversation to the app's one
// scroll-only bar: hovering the panel paints none, the wheel paints one, and
// the indicator's window takes it away again.
func TestAgentBarOnlyWhileScrolling(t *testing.T) {
	const w, h = 420, 480
	var messages []Message
	for i := 0; i < 24; i++ {
		messages = append(messages, Message{Role: User, Text: "line " + strconv.Itoa(i)})
	}
	handle := NewHandle()
	view := View{Messages: messages}
	tt := ui.NewTester(func(c *ui.Context) {
		Render(c, handle, view, nil)
	}, w, h)

	strip := image.Rect(w-12, 20, w-1, h/4)
	scrollcheck.Probe(t, tt, ui.Point{X: w / 2, Y: h / 3}, strip, func() bool {
		return handle.state.scroll.Y > 0
	})
}
