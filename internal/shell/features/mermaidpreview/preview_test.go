package mermaidpreview

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
)

const (
	mermaidWindowW = 900
	mermaidWindowH = 600
	mermaidSource  = "graph LR\nA[One] --> B[Two]\n"
)

type fakeControls struct {
	closeCount int
	focusCount int
}

func (f *fakeControls) CloseSelf() { f.closeCount++ }
func (f *fakeControls) FocusSelf() { f.focusCount++ }

func testContent(t *testing.T) *Content {
	t.Helper()
	result, ok := diagrams.Parse(mermaidSource, diagrams.Options{})
	if !ok {
		t.Fatal("the fixture diagram did not parse")
	}
	return NewContent(mermaidSource, result, nil)
}

// renderMermaid drives the preview as the host does, applying every action the
// shared viewer emits so gestures continue across frames.
func renderMermaid(t *testing.T) (*ui.Tester, *Content, *fakeControls) {
	t.Helper()
	content := testContent(t)
	controls := &fakeControls{}
	content.Bind(controls)
	tt := ui.NewTester(func() {
		content.Render()
	}, mermaidWindowW, mermaidWindowH)
	tt.SetDark(false)
	tt.SetScale(1)
	tt.Frame()
	return tt, content, controls
}

func nearly(a, b float32) bool {
	d := a - b
	return d > -0.01 && d < 0.01
}

func rectEqual(a, b ui.Rect) bool {
	return nearly(a.X, b.X) && nearly(a.Y, b.Y) && nearly(a.W, b.W) && nearly(a.H, b.H)
}

func channelDiff(a, b color.RGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}

// TestMermaidPreviewRendersThroughTheSharedViewer pins the adapter contract:
// the shared component draws the title and the whole control row, the vector
// diagram carries its intrinsic size, and the preview keeps the dark backdrop.
func TestMermaidPreviewRendersThroughTheSharedViewer(t *testing.T) {
	tt, content, _ := renderMermaid(t)

	if !tt.HasText("Mermaid preview") {
		t.Fatalf("preview texts = %q, want the title", tt.Texts())
	}
	for _, label := range []string{
		i18n.ImageZoomOut(), i18n.ImageResetZoom(), i18n.ImageZoomIn(),
		i18n.ImageFitWindow(), i18n.CommonClose(),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the shared chrome has no %q: texts = %q", label, tt.Texts())
		}
	}
	if !tt.HasText("100%") {
		t.Fatalf("preview texts = %q, want a 100%% readout", tt.Texts())
	}

	m := content.previewModel(mermaidWindowW, mermaidWindowH)
	if m.Key != "mermaid-preview" || m.Title != "Mermaid preview" {
		t.Fatalf("model key/title = %q/%q", m.Key, m.Title)
	}
	if !m.Policy.NoFit || m.Policy.Wheel != viewer.WheelModifierZooms ||
		!m.Policy.Keyboard || !m.Policy.DoubleClickReset || !m.Policy.Fades ||
		m.Policy.KeepOpenOnBackdrop {
		t.Fatalf("adapter policy = %+v", m.Policy)
	}
	if m.Policy.Band != mermaidToolbarHeight || m.Policy.MinZoom != mermaidMinZoom || m.Policy.MaxZoom != mermaidMaxZoom {
		t.Fatalf("policy geometry = %+v", m.Policy)
	}

	if m.Content == nil {
		t.Fatal("the adapter supplied no content")
	}
	if w, h := m.Content.Size(); !nearly(w, content.model.Width) || !nearly(h, content.model.Height) {
		t.Fatalf("content size = (%v,%v), want the model's (%v,%v)", w, h, content.model.Width, content.model.Height)
	}
	if m.Content.Selectable() != nil {
		t.Fatal("the diagram invented a selectable text layer")
	}
	if _, ok := m.Content.Plate(ui.Rect{}); ok {
		t.Fatal("the diagram asked for an opaque plate; it paints on the scrim")
	}

	// 100 % is the diagram's intrinsic size, centred in the band below the
	// title, exactly as the old canvas put it.
	frame := m.Frame(mermaidWindowW, mermaidWindowH)
	canvas := ui.Rect{Y: mermaidToolbarHeight, W: mermaidWindowW, H: mermaidWindowH - mermaidToolbarHeight}
	if frame.Canvas != canvas {
		t.Fatalf("canvas = %+v, want %+v", frame.Canvas, canvas)
	}
	want := ui.Rect{
		X: (canvas.W - content.model.Width) / 2,
		Y: canvas.Y + (canvas.H-content.model.Height)/2,
		W: content.model.Width, H: content.model.Height,
	}
	if !rectEqual(frame.Rect, want) {
		t.Fatalf("content rect = %+v, want %+v", frame.Rect, want)
	}

	// The scrim is still the near-black sheet in both appearances.
	if got := tt.Image().RGBAAt(5, mermaidWindowH-5); got.R > 80 || got.G > 80 || got.B > 80 {
		t.Fatalf("backdrop pixel = %+v, want the dark scrim", got)
	}
}

// TestMermaidFitReturnsToHundredPercent: the shared fit command is the old
// reset: 100 %, centred, no pan.
func TestMermaidFitReturnsToHundredPercent(t *testing.T) {
	tt, content, _ := renderMermaid(t)

	content.view.Zoom, content.view.X, content.view.Y = 2, 30, -20
	content.touch()
	tt.Frame()

	if err := tt.Click(i18n.ImageFitWindow()); err != nil {
		t.Fatalf("click fit: %v", err)
	}
	tt.Frame()
	if content.view.Zoom != 1 || content.view.X != 0 || content.view.Y != 0 {
		t.Fatalf("fit left the view at %+v, want 100 %% centred", content.view)
	}
}

// TestMermaidZoomButtonsStepTheReadout: the shared row's buttons and readout
// drive the same zoom factor the old controlrow did.
func TestMermaidZoomButtonsStepTheReadout(t *testing.T) {
	tt, content, _ := renderMermaid(t)

	if err := tt.Click(i18n.ImageZoomIn()); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	tt.Frame()
	if !nearly(content.view.Zoom, 1.25) {
		t.Fatalf("zoom in left zoom at %v, want 1.25", content.view.Zoom)
	}
	if !tt.HasText("125%") {
		t.Fatalf("preview texts = %q, want the 125%% readout", tt.Texts())
	}

	if err := tt.Click(i18n.ImageZoomOut()); err != nil {
		t.Fatalf("click zoom out: %v", err)
	}
	tt.Frame()
	if !nearly(content.view.Zoom, 1) {
		t.Fatalf("zoom out left zoom at %v, want 1", content.view.Zoom)
	}

	// The readout is a 100 % shortcut: from 200 % it halves back.
	content.view.Zoom = 2
	content.touch()
	tt.Frame()
	if err := tt.Click(i18n.ImageResetZoom()); err != nil {
		t.Fatalf("click readout: %v", err)
	}
	tt.Frame()
	if !nearly(content.view.Zoom, 1) {
		t.Fatalf("readout click left zoom at %v, want 100 %%", content.view.Zoom)
	}
}

// TestMermaidWheelPansAndPinchZoomsAtPointer: the shared wheel policy pans on
// a plain wheel, and a pinch scales about the pointer without moving the point
// under it.
func TestMermaidWheelPansAndPinchZoomsAtPointer(t *testing.T) {
	tt, content, _ := renderMermaid(t)

	tt.Wheel(ui.Point{X: 450, Y: 300}, 0, 30, true, 0)
	tt.Frame()
	if content.view.Zoom != 1 || !nearly(content.view.Y, -30) || content.view.X != 0 {
		t.Fatalf("a plain wheel left %+v, want a 30 DIP downward pan", content.view)
	}

	content.view.Reset()
	content.touch()
	tt.Frame()
	before := content.previewModel(mermaidWindowW, mermaidWindowH).Frame(mermaidWindowW, mermaidWindowH)
	anchorX, anchorY := before.ContentPoint(300, 200)

	tt.Pinch(ui.Point{X: 300, Y: 200}, 2)
	tt.Frame()
	if !nearly(content.view.Zoom, 2) {
		t.Fatalf("pinch left zoom at %v, want 2", content.view.Zoom)
	}
	after := content.previewModel(mermaidWindowW, mermaidWindowH).Frame(mermaidWindowW, mermaidWindowH)
	if x, y := after.ContentPoint(300, 200); !nearly(x, anchorX) || !nearly(y, anchorY) {
		t.Fatalf("the point under the pointer moved from (%v,%v) to (%v,%v)", anchorX, anchorY, x, y)
	}

	// The diagram keeps its own 0.25x-4x bounds.
	tt.Pinch(ui.Point{X: 450, Y: 300}, 100)
	tt.Frame()
	if content.view.Zoom != mermaidMaxZoom {
		t.Fatalf("zoom ran to %v, want the %v ceiling", content.view.Zoom, mermaidMaxZoom)
	}
	tt.Pinch(ui.Point{X: 450, Y: 300}, 0.0001)
	tt.Frame()
	if content.view.Zoom != mermaidMinZoom {
		t.Fatalf("zoom fell to %v, want the %v floor", content.view.Zoom, mermaidMinZoom)
	}
}

// TestMermaidZoomAnchorsFollowTheAction pins both zoom anchors: the shared
// viewer tags a pinch or modified wheel with the pointer, and the toolbar and
// keys anchor at the canvas centre. ui.Tester cannot put a modifier into a
// wheel event, so this drives the adapter with the exact action that path
// emits.
func TestMermaidZoomAnchorsFollowTheAction(t *testing.T) {
	content := testContent(t)
	frame := content.previewModel(mermaidWindowW, mermaidWindowH).Frame(mermaidWindowW, mermaidWindowH)
	anchorX, anchorY := frame.ContentPoint(300, 200)
	// TODO(mygo 1.0): apply reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	content.apply(viewer.Action{
		Kind: viewer.ZoomBy, Scale: 2, PointerX: 300, PointerY: 200, AtPointer: true,
	}, mermaidWindowW, mermaidWindowH)
	if !nearly(content.view.Zoom, 2) {
		t.Fatalf("pointer zoom left zoom at %v, want 2", content.view.Zoom)
	}
	after := content.previewModel(mermaidWindowW, mermaidWindowH).Frame(mermaidWindowW, mermaidWindowH)
	if x, y := after.ContentPoint(300, 200); !nearly(x, anchorX) || !nearly(y, anchorY) {
		t.Fatalf("the modified-wheel point moved from (%v,%v) to (%v,%v)", anchorX, anchorY, x, y)
	}

	content.view.Reset()
	content.touch()
	frame = content.previewModel(mermaidWindowW, mermaidWindowH).Frame(mermaidWindowW, mermaidWindowH)
	centreX := frame.Canvas.X + frame.Canvas.W/2
	centreY := frame.Canvas.Y + frame.Canvas.H/2
	anchorX, anchorY = frame.ContentPoint(centreX, centreY)
	// TODO(mygo 1.0): apply reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	content.apply(viewer.Action{Kind: viewer.ZoomBy, Scale: 2}, mermaidWindowW, mermaidWindowH)
	after = content.previewModel(mermaidWindowW, mermaidWindowH).Frame(mermaidWindowW, mermaidWindowH)
	if x, y := after.ContentPoint(centreX, centreY); !nearly(x, anchorX) || !nearly(y, anchorY) {
		t.Fatalf("the toolbar zoom moved the centre point from (%v,%v) to (%v,%v)", anchorX, anchorY, x, y)
	}
}

// TestMermaidDragPansAndDoubleClickResets: a content drag pans, and the
// shared double-click reset returns the view to 100 %.
func TestMermaidDragPansAndDoubleClickResets(t *testing.T) {
	tt, content, _ := renderMermaid(t)

	cx, cy := contentCenter(content)
	tt.PressButton(ui.Point{X: cx, Y: cy}, 0, 1)
	tt.MoveTo(ui.Point{X: cx + 40, Y: cy + 30})
	tt.ReleaseButton(ui.Point{X: cx + 40, Y: cy + 30}, 0)
	tt.Frame()
	if !nearly(content.view.X, 40) || !nearly(content.view.Y, 30) {
		t.Fatalf("the drag panned to (%v,%v), want (40,30)", content.view.X, content.view.Y)
	}

	content.view.Zoom, content.view.X, content.view.Y = 2, 30, -20
	content.touch()
	tt.Frame()
	tt.PressButton(ui.Point{X: cx, Y: cy}, 0, 2)
	tt.ReleaseButton(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	if content.view.Zoom != 1 || content.view.X != 0 || content.view.Y != 0 {
		t.Fatalf("the double click left %+v, want 100 %% centred", content.view)
	}
}

// TestMermaidClipKeepsTheToolbarClean: the shared canvas clip is the old clip;
// a diagram panned far up never paints over the title band.
func TestMermaidClipKeepsTheToolbarClean(t *testing.T) {
	tt, content, _ := renderMermaid(t)

	content.view.Y = -2000
	content.touch()
	tt.Frame()
	tt.Frame()

	img := tt.Image()
	band := img.RGBAAt(450, 20)
	scrim := img.RGBAAt(450, mermaidWindowH-5)
	if channelDiff(band, scrim) > 4 {
		t.Fatalf("the panned diagram painted the title band: band=%+v scrim=%+v", band, scrim)
	}
}

// TestMermaidClosePathsUseTheSharedChrome: Escape, the close mark and a
// backdrop click all go through the shared viewer, with the image preview's
// dismissal rule.
func TestMermaidClosePathsUseTheSharedChrome(t *testing.T) {
	t.Run("escape", func(t *testing.T) {
		tt, _, controls := renderMermaid(t)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if controls.closeCount != 1 {
			t.Fatalf("Escape asked to close %d times, want once", controls.closeCount)
		}
	})

	t.Run("close mark", func(t *testing.T) {
		tt, _, controls := renderMermaid(t)
		if err := tt.Click(i18n.CommonClose()); err != nil {
			t.Fatalf("click close: %v", err)
		}
		tt.Frame()
		if controls.closeCount != 1 {
			t.Fatalf("the close mark asked to close %d times, want once", controls.closeCount)
		}
	})

	t.Run("backdrop click", func(t *testing.T) {
		tt, _, controls := renderMermaid(t)
		tt.ClickAt(ui.Point{X: 10, Y: mermaidWindowH - 10})
		tt.Frame()
		if controls.closeCount != 1 {
			t.Fatalf("a backdrop click closed the diagram %d times, want once", controls.closeCount)
		}
	})
}

// TestMermaidFadesFollowTheFrame pins the fade policy the shared viewer reads:
// fades are on, and a panned diagram overflows the canvas they mark.
func TestMermaidFadesFollowTheFrame(t *testing.T) {
	content := testContent(t)
	model := content.previewModel(mermaidWindowW, mermaidWindowH)
	if !model.Policy.Fades {
		t.Fatal("the diagram preview did not ask the shared viewer for fades")
	}

	frame := model.Frame(mermaidWindowW, mermaidWindowH)
	if edges := frame.OverflowEdges(); edges != (edgefade.Edges{}) {
		t.Fatalf("the opened diagram already overflows: %+v", edges)
	}

	// Pan the diagram half past the canvas's left edge: the shared frame
	// reports the cut side the fade marks.
	content.view.X -= frame.Rect.X + frame.Rect.W/2
	edges := content.previewModel(mermaidWindowW, mermaidWindowH).
		Frame(mermaidWindowW, mermaidWindowH).OverflowEdges()
	if !edges.Left {
		t.Fatalf("the panned diagram reported %+v, want the cut left side", edges)
	}
}

// TestMermaidCopyFallsBackToTheSource: the shared context menu's copy uses the
// adapter's Source when there is no text selection, so a diagram copies its
// Mermaid source.
func TestMermaidCopyFallsBackToTheSource(t *testing.T) {
	tt, _, _ := renderMermaid(t)

	tt.RightClickAt(ui.Point{X: 450, Y: 300})
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonCopyAction()); err != nil {
		t.Fatalf("choose copy: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != mermaidSource {
		t.Fatalf("clipboard = %q, want the Mermaid source", got)
	}
}

// bitmapAdapter drives the image preview's model and content through the same
// shared viewer: viewer.NewBitmapContent is the exact content adapter
// imagepreview.Render supplies, and the model below is the one it builds. The
// imagepreview package itself is owned elsewhere and mid-change, so the parity
// script talks to the shared component rather than importing that feature.
type bitmapAdapter struct {
	vm      viewer.Model
	actions []viewer.Action
	closed  int
}

func newBitmapAdapter() *bitmapAdapter {
	return &bitmapAdapter{vm: viewer.Model{
		Open:       true,
		Key:        "image-preview",
		Title:      "diagram.png",
		Content:    viewer.NewBitmapContent(ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 200, 100)))),
		Zoom:       1,
		BaseZoom:   1,
		CloseLabel: i18n.ImageClosePreview(),
	}}
}

func (a *bitmapAdapter) apply(action viewer.Action) {
	a.actions = append(a.actions, action)
	switch action.Kind {
	case viewer.Close:
		a.closed++
	case viewer.ZoomBy:
		if action.Scale > 0 {
			a.vm.Zoom = a.vm.ClampZoom(a.vm.Zoom * action.Scale)
		}
	case viewer.PanBy:
		a.vm.X, a.vm.Y = a.vm.X+action.DX, a.vm.Y+action.DY
	case viewer.BeginDrag:
		if !a.vm.Dragging {
			a.vm.PressX, a.vm.PressY, a.vm.PressOnContent = action.PointerX, action.PointerY, action.OnContent
		}
		a.vm.Dragging, a.vm.DragX, a.vm.DragY = true, action.PointerX, action.PointerY
	case viewer.EndDrag:
		a.vm.Dragging = false
	case viewer.ResetView:
		a.vm.Zoom, a.vm.X, a.vm.Y = 1, 0, 0
	case viewer.SetBaseZoom:
		a.vm.BaseZoom = action.Scale
	}
}

func (a *bitmapAdapter) last() viewer.Action {
	if len(a.actions) == 0 {
		return viewer.Action{}
	}
	return a.actions[len(a.actions)-1]
}

func renderBitmap(t *testing.T) (*ui.Tester, *bitmapAdapter) {
	t.Helper()
	adapter := newBitmapAdapter()
	version := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			version.Get()
			viewer.Render(adapter.vm, func(action viewer.Action) {
				adapter.apply(action)
				if !adapter.vm.Dragging {
					version.Update(func(n int) int { return n + 1 })
				}
			})
		})
	}, mermaidWindowW, mermaidWindowH)
	tt.SetDark(false)
	tt.SetScale(1)
	tt.Frame()
	return tt, adapter
}

// TestMermaidAndBitmapPreviewShareTheViewerScript is the migration's guard:
// the same interaction script against the Mermaid adapter and the image
// preview's shared model lands on the same chrome boxes and the same action
// semantics, because both render through framework/viewer.
func TestMermaidAndBitmapPreviewShareTheViewerScript(t *testing.T) {
	mtt, mermaid, mermaidControls := renderMermaid(t)
	btt, bitmap := renderBitmap(t)

	// One chrome row: the same labels sit in the same boxes on both surfaces.
	for _, label := range []string{
		i18n.ImageZoomOut(), i18n.ImageResetZoom(),
		i18n.ImageZoomIn(), i18n.ImageFitWindow(),
	} {
		mermaidRect, ok := mtt.Find(label)
		if !ok {
			t.Fatalf("Mermaid preview has no %q", label)
		}
		bitmapRect, ok := btt.Find(label)
		if !ok {
			t.Fatalf("bitmap preview has no %q", label)
		}
		if !rectEqual(mermaidRect, bitmapRect) {
			t.Fatalf("%q sits at %+v on Mermaid and %+v on the image, want one row", label, mermaidRect, bitmapRect)
		}
	}
	mermaidClose, _ := mtt.Find(i18n.CommonClose())
	bitmapClose, _ := btt.Find(i18n.ImageClosePreview())
	if !rectEqual(mermaidClose, bitmapClose) {
		t.Fatalf("close marks at %+v and %+v, want one row", mermaidClose, bitmapClose)
	}

	// Zoom in: one controlrow step on both.
	if err := mtt.Click(i18n.ImageZoomIn()); err != nil {
		t.Fatalf("Mermaid zoom in: %v", err)
	}
	if err := btt.Click(i18n.ImageZoomIn()); err != nil {
		t.Fatalf("bitmap zoom in: %v", err)
	}
	mtt.Frame()
	btt.Frame()
	if !nearly(mermaid.view.Zoom, 1.25) || !nearly(bitmap.vm.Zoom, 1.25) {
		t.Fatalf("zoom in = Mermaid %v, bitmap %v; want 1.25 on both", mermaid.view.Zoom, bitmap.vm.Zoom)
	}

	// Fit: one ResetView on both.
	if err := mtt.Click(i18n.ImageFitWindow()); err != nil {
		t.Fatalf("Mermaid fit: %v", err)
	}
	if err := btt.Click(i18n.ImageFitWindow()); err != nil {
		t.Fatalf("bitmap fit: %v", err)
	}
	mtt.Frame()
	btt.Frame()
	if mermaid.view.Zoom != 1 || mermaid.view.X != 0 || mermaid.view.Y != 0 {
		t.Fatalf("Mermaid fit left %+v", mermaid.view)
	}
	if bitmap.last().Kind != viewer.ResetView || !nearly(bitmap.vm.Zoom, 1) {
		t.Fatalf("bitmap fit emitted %+v, view %+v", bitmap.last(), bitmap.vm)
	}

	// Drag inside the content pans by the same delta on both.
	mcx, mcy := contentCenter(mermaid)
	mtt.PressButton(ui.Point{X: mcx, Y: mcy}, 0, 1)
	mtt.MoveTo(ui.Point{X: mcx + 20, Y: mcy + 20})
	mtt.ReleaseButton(ui.Point{X: mcx + 20, Y: mcy + 20}, 0)
	mtt.Frame()
	btt.PressButton(ui.Point{X: 450, Y: 300}, 0, 1)
	btt.MoveTo(ui.Point{X: 470, Y: 320})
	btt.ReleaseButton(ui.Point{X: 470, Y: 320}, 0)
	btt.Frame()
	if !nearly(mermaid.view.X, 20) || !nearly(mermaid.view.Y, 20) {
		t.Fatalf("Mermaid drag panned to (%v,%v), want (20,20)", mermaid.view.X, mermaid.view.Y)
	}
	if !nearly(bitmap.vm.X, 20) || !nearly(bitmap.vm.Y, 20) {
		t.Fatalf("bitmap drag panned to (%v,%v), want (20,20)", bitmap.vm.X, bitmap.vm.Y)
	}

	// Escape is the shared Close on both.
	mtt.Key(0, ui.KeyEscape)
	mtt.Frame()
	btt.Key(0, ui.KeyEscape)
	btt.Frame()
	if mermaidControls.closeCount != 1 {
		t.Fatalf("Mermaid Escape closed %d times", mermaidControls.closeCount)
	}
	if bitmap.closed != 1 || bitmap.last().Kind != viewer.Close {
		t.Fatalf("bitmap Escape closed %d times, last action %+v", bitmap.closed, bitmap.last())
	}
}

// TestMermaidBackdropDismissalMatchesTheImagePreview: both surfaces now use
// the image preview's dismissal policy. A click on the dark backdrop closes; a
// click on the diagram, a backdrop drag, and the title band do not.
func TestMermaidBackdropDismissalMatchesTheImagePreview(t *testing.T) {
	t.Run("backdrop click closes both", func(t *testing.T) {
		btt, bitmap := renderBitmap(t)
		btt.ClickAt(ui.Point{X: 10, Y: mermaidWindowH - 10})
		btt.Frame()
		if bitmap.closed != 1 {
			t.Fatalf("the image backdrop closed %d times, want once", bitmap.closed)
		}

		mtt, _, controls := renderMermaid(t)
		mtt.ClickAt(ui.Point{X: 10, Y: mermaidWindowH - 10})
		mtt.Frame()
		if controls.closeCount != 1 {
			t.Fatalf("the diagram backdrop closed %d times, want once", controls.closeCount)
		}
	})

	t.Run("backdrop drag pans without closing", func(t *testing.T) {
		tt, content, controls := renderMermaid(t)
		tt.PressButton(ui.Point{X: 10, Y: mermaidWindowH - 10}, 0, 1)
		tt.MoveTo(ui.Point{X: 50, Y: mermaidWindowH - 50})
		tt.ReleaseButton(ui.Point{X: 50, Y: mermaidWindowH - 50}, 0)
		tt.Frame()
		if controls.closeCount != 0 {
			t.Fatalf("a backdrop drag closed the diagram %d times", controls.closeCount)
		}
		if !nearly(content.view.X, 40) || !nearly(content.view.Y, -40) {
			t.Fatalf("the backdrop drag panned to (%v,%v), want (40,-40)", content.view.X, content.view.Y)
		}
	})

	t.Run("diagram click and title band stay open", func(t *testing.T) {
		tt, content, controls := renderMermaid(t)
		cx, cy := contentCenter(content)
		tt.ClickAt(ui.Point{X: cx, Y: cy})
		tt.Frame()
		if controls.closeCount != 0 {
			t.Fatalf("a click on the diagram closed it %d times", controls.closeCount)
		}
		tt.ClickAt(ui.Point{X: 450, Y: 20})
		tt.Frame()
		if controls.closeCount != 0 {
			t.Fatal("a press in the title band closed the diagram")
		}
	})
}

func contentCenter(content *Content) (float32, float32) {
	frame := content.previewModel(mermaidWindowW, mermaidWindowH).Frame(mermaidWindowW, mermaidWindowH)
	return frame.Rect.X + frame.Rect.W/2, frame.Rect.Y + frame.Rect.H/2
}
