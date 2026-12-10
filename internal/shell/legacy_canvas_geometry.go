package shell

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// These dimensions are part of the existing canvas design. Keep them in the
// shell geometry while the app and editor surface are composed by separate
// packages.
const (
	canvasPadding float32 = 8
	cardBorder    float32 = 1
	editorHeaderH float32 = theme.ChromeBand
	// titleBand is the strip the traffic lights live in. It stays a chrome
	// band however far down the buttons are placed, so putting them on the tab
	// strip's centre line does not grow the rows that keep clear of them.
	titleBand float32 = theme.ChromeBand
)

// editorHeader is retained as the narrow callback used by hosted image
// documents. The implementation is the same header rendered by the note
// canvas, so both content types keep the same controls and dimensions.
func (a *App) editorHeader(c *ui.Context) { a.renderEditorHeader(c, false) }

func (a *App) headerH(c *ui.Context) float32 {
	return editorHeaderH
}

// canvasLeft follows the card as the context panel opens and closes, while
// reserving the traffic-light inset when the panel is folded.
func (a *App) canvasLeft(c *ui.Context) float32 {
	if a == nil || a.panelState.flat {
		return 0
	}
	left := float32(canvasPadding)
	if a.panelState.panelWidth <= 0 || c == nil {
		return left
	}
	openness := a.panelState.panelW / a.panelState.panelWidth
	if openness > 1 {
		openness = 1
	}
	if openness < 0 {
		openness = 0
	}
	if extra := c.TitleBar().Left - 56; extra > 0 {
		left += extra * (1 - openness)
	}
	return left
}
