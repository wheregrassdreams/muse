package tablepreview

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	tableWindowW = 900
	tableWindowH = 600
)

func gridSnapshot() TableSnapshot {
	return TableSnapshot{
		Cells:      [][]string{{"A", "B"}, {"C", "D"}},
		HeaderRows: 1,
	}
}

type fakeControls struct {
	closeCount int
	focusCount int
}

func (f *fakeControls) CloseSelf() { f.closeCount++ }
func (f *fakeControls) FocusSelf() { f.focusCount++ }

// renderTable drives the preview as the host does. The adapter applies the
// shared viewer's actions itself, so gestures and selection persist between
// frames exactly as in the app.
func renderTable(t *testing.T, snapshot TableSnapshot) (*ui.Tester, *Content, *fakeControls) {
	t.Helper()
	content := NewContent(snapshot, testFont(), nil)
	controls := &fakeControls{}
	content.Bind(controls)
	tt := ui.NewTester(func() {
		content.Render()
	}, tableWindowW, tableWindowH)
	tt.SetDark(false)
	tt.SetScale(1)
	tt.Frame()
	return tt, content, controls
}

func colorAt(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

func closeColor(a, b s.Color) bool {
	diff := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return diff(a.R, b.R) <= 2 && diff(a.G, b.G) <= 2 && diff(a.B, b.B) <= 2
}

func tableFrame(content *Content) viewer.Frame {
	return content.previewModel().Frame(tableWindowW, tableWindowH)
}

// runPoint is the window point at the left/middle/right of a content-local run.
func runPoint(content *Content, run viewer.Run, fraction float32) (float32, float32) {
	frame := tableFrame(content)
	return frame.Rect.X + (run.Rect.X+run.Rect.W*fraction)*frame.Scale,
		frame.Rect.Y + (run.Rect.Y+run.Rect.H/2)*frame.Scale
}

func TestPreviewRendersTitleAndChromeLikeTheImagePreview(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	if !tt.HasText(i18n.TablePreviewTitle()) {
		t.Fatalf("preview texts = %q, want the localized title", tt.Texts())
	}
	if !tt.HasText("3 × 3") {
		t.Fatalf("preview texts = %q, want the row × column subtitle", tt.Texts())
	}
	for _, label := range []string{
		i18n.ImageZoomOut(), i18n.ImageResetZoom(), i18n.ImageZoomIn(),
		i18n.ImageFitWindow(), i18n.CommonClose(),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("shared chrome has no %q: %q", label, tt.Texts())
		}
	}
	model := content.previewModel()
	if model.Key != "table-preview" || model.Policy.NoFit || model.Policy.KeepOpenOnBackdrop || !model.Policy.Fades {
		t.Fatalf("preview model = key %q policy %+v, want fitted, fades, backdrop closes", model.Key, model.Policy)
	}
	if w, h := content.Size(); w <= 0 || h <= 0 {
		t.Fatalf("content size = (%v,%v)", w, h)
	}
}

func TestPlateIsAnOpaquePaperSheetUnderTheTransparentTable(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	model := content.previewModel()
	rect, plate, ok := model.PlateRect(tableWindowW, tableWindowH)
	if !ok {
		t.Fatal("the table reported no plate")
	}
	if !nearly(plate.PadX, 16) || !nearly(plate.PadY, 12) || !nearly(plate.Radius, theme.CardRadius) {
		t.Fatalf("plate = %+v", plate)
	}
	frame := model.Frame(tableWindowW, tableWindowH)
	want := ui.Rect{
		X: frame.Rect.X - 16*frame.Scale, Y: frame.Rect.Y - 12*frame.Scale,
		W: frame.Rect.W + 32*frame.Scale, H: frame.Rect.H + 24*frame.Scale,
	}
	if !nearly(rect.X, want.X) || !nearly(rect.Y, want.Y) || !nearly(rect.W, want.W) || !nearly(rect.H, want.H) {
		t.Fatalf("plate rect = %+v, want %+v", rect, want)
	}

	img := tt.Image()
	paper := theme.Paper(false)
	// A pixel in the plate's padding, outside the table's own content: it is
	// the opaque paper the viewer draws behind transparent content.
	padding := colorAt(img, int(rect.X)+2, int(rect.Y+rect.H/2))
	if padding.A != 255 {
		t.Fatalf("plate padding pixel = %+v, want an opaque sheet", padding)
	}
	if !closeColor(padding, paper) {
		t.Fatalf("plate padding pixel = %+v, want paper %+v", padding, paper)
	}
	// The dark backdrop beside it is not paper: the sheet exists only under
	// the table and its padding.
	if backdrop := colorAt(img, 40, tableWindowH-40); closeColor(backdrop, paper) {
		t.Fatalf("backdrop pixel = %+v, as bright as the plate", backdrop)
	}
}

func TestTableDrawsGridAndTextOnThePlate(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	frame := tableFrame(content)
	img := tt.Image()
	paper := theme.Paper(false)
	var ink int
	for y := int(frame.Rect.Y); y < int(frame.Rect.Y+frame.Rect.H); y++ {
		for x := int(frame.Rect.X); x < int(frame.Rect.X+frame.Rect.W); x++ {
			if !closeColor(colorAt(img, x, y), paper) {
				ink++
			}
		}
	}
	if ink < 20 {
		t.Fatalf("table area holds %d non-paper pixels, want grid and glyphs", ink)
	}
	// The grid's hairline is table rule ink, darker or lighter than the body
	// fill but never the plate's paper.
	rule := uiColor(theme.MarkdownColors(false).TableRule)
	found := false
	for y := int(frame.Rect.Y); y < int(frame.Rect.Y+frame.Rect.H) && !found; y++ {
		for x := int(frame.Rect.X); x < int(frame.Rect.X+frame.Rect.W); x++ {
			if closeColor(colorAt(img, x, y), rule) {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("no table rule pixel found inside the table")
	}
}

func TestDragAcrossCellsSelectsThemAndCopyIsTabAndNewlineShaped(t *testing.T) {
	tt, content, controls := renderTable(t, gridSnapshot())
	layer := content.Selectable()
	if layer == nil || len(layer.Runs) != 4 {
		t.Fatalf("text layer = %+v", layer)
	}
	startX, startY := runPoint(content, layer.Runs[0], 0)
	endX, endY := runPoint(content, layer.Runs[3], 1.2)
	tt.PressButton(ui.Point{X: startX, Y: startY}, 0, 1)
	tt.MoveTo(ui.Point{X: endX, Y: endY})
	tt.ReleaseButton(ui.Point{X: endX, Y: endY}, 0)
	tt.Frame()
	if got, want := layer.SelectedText(content.selection), "A\tB\nC\tD"; got != want {
		t.Fatalf("selected text = %q, want %q", got, want)
	}
	if content.selection.Empty() {
		t.Fatal("the drag left no selection")
	}
	if controls.closeCount != 0 {
		t.Fatalf("selecting closed the preview %d times", controls.closeCount)
	}

	tt.RightClickAt(ui.Point{X: startX, Y: startY})
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonCopyAction()); err != nil {
		t.Fatalf("choose copy: %v", err)
	}
	tt.Frame()
	if got, want := tt.Clipboard(), "A\tB\nC\tD"; got != want {
		t.Fatalf("clipboard = %q, want %q", got, want)
	}
}

func TestSelectionRunsStayHittableAfterZoom(t *testing.T) {
	tt, content, _ := renderTable(t, gridSnapshot())
	content.view.Zoom = 2
	content.selection = viewer.Selection{}
	content.touch()
	tt.Frame()
	frame := tableFrame(content)
	if !nearly(frame.Scale, 2) {
		t.Fatalf("zoomed frame scale = %v, want 2", frame.Scale)
	}
	layer := content.Selectable()
	startX, startY := runPoint(content, layer.Runs[1], 0)
	endX, endY := runPoint(content, layer.Runs[2], 1)
	tt.PressButton(ui.Point{X: startX, Y: startY}, 0, 1)
	tt.MoveTo(ui.Point{X: endX, Y: endY})
	tt.ReleaseButton(ui.Point{X: endX, Y: endY}, 0)
	tt.Frame()
	if got, want := layer.SelectedText(content.selection), "B\nC"; got != want {
		t.Fatalf("zoomed selection = %q, want %q", got, want)
	}
}

func TestClickOnThePlateDoesNotDismissAndBackdropClickDoes(t *testing.T) {
	tt, content, controls := renderTable(t, testSnapshot())
	model := content.previewModel()
	plate, _, ok := model.PlateRect(tableWindowW, tableWindowH)
	if !ok {
		t.Fatal("no plate")
	}
	tt.ClickAt(ui.Point{X: plate.X + 2, Y: plate.Y + plate.H/2})
	tt.Frame()
	if controls.closeCount != 0 {
		t.Fatalf("a click on the plate closed the preview %d times", controls.closeCount)
	}

	tt.ClickAt(ui.Point{X: 40, Y: tableWindowH - 40})
	tt.Frame()
	if controls.closeCount != 1 {
		t.Fatalf("a backdrop click closed the preview %d times, want once", controls.closeCount)
	}
}

func TestBackdropDragPansWithoutClosing(t *testing.T) {
	tt, content, controls := renderTable(t, testSnapshot())
	tt.PressButton(ui.Point{X: 40, Y: tableWindowH - 40}, 0, 1)
	tt.MoveTo(ui.Point{X: 80, Y: tableWindowH - 20})
	tt.ReleaseButton(ui.Point{X: 80, Y: tableWindowH - 20}, 0)
	tt.Frame()
	if !nearly(content.view.X, 40) || !nearly(content.view.Y, 20) {
		t.Fatalf("pan = (%v,%v), want the 40/20 DIP drag", content.view.X, content.view.Y)
	}
	if controls.closeCount != 0 {
		t.Fatalf("a pan closed the preview %d times", controls.closeCount)
	}
}

func TestToolbarZoomAndEscapeCloseWork(t *testing.T) {
	tt, content, controls := renderTable(t, gridSnapshot())
	before := content.view.Zoom
	if err := tt.Click(i18n.ImageZoomIn()); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	tt.Frame()
	if content.view.Zoom <= before {
		t.Fatalf("toolbar zoom left zoom at %v", content.view.Zoom)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if controls.closeCount != 1 {
		t.Fatalf("Escape closed the preview %d times", controls.closeCount)
	}
}

func TestCloseReleasesAndStopsDrawing(t *testing.T) {
	tt, content, _ := renderTable(t, testSnapshot())
	closes := 0
	content.onClose = func() { closes++ }
	content.Close()
	content.Close()
	if closes != 1 {
		t.Fatalf("Close reported %d times, want once", closes)
	}
	if w, h := content.Size(); w != 0 || h != 0 {
		t.Fatalf("closed content size = (%v,%v)", w, h)
	}
	if content.Selectable() != nil {
		t.Fatal("closed content still reports selectable text")
	}
	tt.Frame()
	if tt.HasText(i18n.TablePreviewTitle()) {
		t.Fatal("a closed content still painted the preview")
	}
}
