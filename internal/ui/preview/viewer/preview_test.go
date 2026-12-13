package viewer

import (
	"image"
	"image/color"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	testWindowW = 900
	testWindowH = 600
)

type fakeContent struct {
	w, h   float32
	layer  *TextLayer
	plate  Plate
	plated bool
	fill   s.Color
	draws  int
	frame  Frame
}

func (f *fakeContent) Size() (float32, float32) { return f.w, f.h }

func (f *fakeContent) Draw(frame Frame) {
	f.draws++
	f.frame = frame
	if frame.Painter != nil && f.fill != s.Transparent {
		frame.Painter.Fill(frame.Rect, f.fill, 0)
	}
}

func (f *fakeContent) Selectable() *TextLayer { return f.layer }

func (f *fakeContent) Plate(rect ui.Rect) (Plate, bool) { return f.plate, f.plated }

func fakeLayer() *TextLayer {
	return &TextLayer{Runs: []Run{
		{Rect: ui.Rect{X: 0, Y: 0, W: 80, H: 20}, Text: "Alpha"},
		{Rect: ui.Rect{X: 100, Y: 0, W: 80, H: 20}, Text: "Beta"},
	}}
}

// renderFakePreview drives the shared viewer as a feature adapter does,
// applying the actions that change its model so gestures continue across
// frames.
func renderFakePreview(t *testing.T, model *Model) (*ui.Tester, *[]Action) {
	t.Helper()
	return renderFakePreviewAt(t, model, testWindowW, testWindowH)
}

func renderFakePreviewAt(t *testing.T, model *Model, width, height float32) (*ui.Tester, *[]Action) {
	t.Helper()
	var actions []Action
	tt := ui.NewTester(func() {
		Render(*model, func(action Action) {
			actions = append(actions, action)
			applyFake(t, model, action)
		})
	}, width, height)
	tt.SetDark(false)
	tt.SetScale(1)
	tt.Frame()
	return tt, &actions
}

func applyFake(t *testing.T, m *Model, a Action) {
	t.Helper()
	if a.Kind == Close {
		return
	}
	if m.Selection.Apply(a) {
		return
	}
	switch a.Kind {
	case ZoomBy:
		m.Zoom = m.ClampZoom(m.Zoom * a.Scale)
	case PanBy:
		m.X, m.Y = m.X+a.DX, m.Y+a.DY
	case BeginDrag:
		if !m.Dragging {
			m.PressX, m.PressY, m.PressOnContent = a.PointerX, a.PointerY, a.OnContent
		}
		m.Dragging, m.DragX, m.DragY = true, a.PointerX, a.PointerY
	case EndDrag:
		m.Dragging = false
	case ResetView:
		m.Zoom, m.X, m.Y = 1, 0, 0
	case SetBaseZoom:
		m.BaseZoom = a.Scale
	}
}

func kinds(actions []Action) []ActionKind {
	out := make([]ActionKind, len(actions))
	for i, a := range actions {
		out[i] = a.Kind
	}
	return out
}

func sameKinds(got []Action, want ...ActionKind) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i].Kind != want[i] {
			return false
		}
	}
	return true
}

func nearly(a, b float32) bool { return math.Abs(float64(a-b)) <= 0.01 }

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

func TestBitmapContentMatchesTheImageElement(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 12), G: uint8(y * 25), B: uint8(x * y * 3), A: 255})
		}
	}
	bmp := ui.NewBitmap(img)
	tt := ui.NewTester(func() {
		ui.Image(bmp).Style(s.Width(120), s.Height(60), s.Position(s.Absolute), s.Left(40), s.Top(70))
	}, 200, 200)
	tt.SetScale(1)
	tt.Frame()
	reference := tt.Image()

	content := NewBitmapContent(bmp)
	m := Model{Open: true, Key: "bitmap-test", Content: content, Zoom: 6, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	tt, _ = renderFakePreviewAt(t, &m, 200, 200)
	drawn := tt.Image()
	for y := 70; y < 130; y++ {
		for x := 40; x < 160; x++ {
			if got, want := drawn.RGBAAt(x, y), reference.RGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %+v, ui.Image drew %+v", x, y, got, want)
			}
		}
	}
}

func TestTableLikeAdapterUsesThePlateAndSelectsCells(t *testing.T) {
	content := &fakeContent{
		w: 200, h: 100, plated: true, plate: Plate{PadX: 12, PadY: 12},
		layer: &TextLayer{Runs: []Run{
			{Rect: ui.Rect{X: 0, Y: 0, W: 80, H: 20}, Text: "Name"},
			{Rect: ui.Rect{X: 100, Y: 0, W: 80, H: 20}, Text: "Value"},
		}},
		fill: s.RGBA(245, 245, 240, 1),
	}
	m := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	tt, actions := renderFakePreview(t, &m)
	paper := theme.Paper(false)
	if got := colorAt(tt.Image(), 344, 300); !closeColor(got, paper) {
		t.Fatalf("table plate padding = %+v, want paper %+v", got, paper)
	}

	*actions = (*actions)[:0]
	tt.Press(ui.Point{X: 352, Y: 260}, 0)
	tt.MoveTo(ui.Point{X: 540, Y: 260})
	tt.Release(ui.Point{X: 540, Y: 260})
	tt.Frame()
	if got := *actions; !sameKinds(got, SelectBegin, SelectTo, SelectEnd) {
		t.Fatalf("table selection drag emitted %v", kinds(got))
	}
	if text := content.layer.SelectedText(m.Selection); text != "Name\nValue" {
		t.Fatalf("table selection = %q, want Name\\nValue", text)
	}

	tt.RightClickAt(ui.Point{X: 400, Y: 260})
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonCopyAction()); err != nil {
		t.Fatalf("choose copy: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "Name\nValue" {
		t.Fatalf("table clipboard = %q", got)
	}
}

func TestFittedRectMatchesTheImagePreview(t *testing.T) {
	content := &fakeContent{w: 200, h: 100}
	m := Model{Open: true, Content: content, Zoom: 2, BaseZoom: 1, X: 10, Y: -20,
		Policy: Policy{NoFit: true}}
	frame := m.Frame(testWindowW, testWindowH)
	if !nearly(frame.Rect.X, 260) || !nearly(frame.Rect.Y, 180) ||
		!nearly(frame.Rect.W, 400) || !nearly(frame.Rect.H, 200) {
		t.Fatalf("rect = %+v, want the 400x200 content at (260, 180)", frame.Rect)
	}
	if FitScale(200, 100, 900, 600) != 1 {
		t.Fatalf("fit scale = %v, want 1", FitScale(200, 100, 900, 600))
	}
	if got := FitScale(2000, 1000, 900, 600); !nearly(got, 820.0/2000.0) {
		t.Fatalf("fit scale = %v, want the 820 DIP width fit", got)
	}
}

func TestPlateGrowsByItsPaddingAndSitsBehindContent(t *testing.T) {
	content := &fakeContent{
		w: 200, h: 100, plated: true, plate: Plate{PadX: 15, PadY: 10},
		fill: s.RGBA(220, 40, 40, 1),
	}
	m := Model{Open: true, Key: "test-preview", Title: "Table", Content: content,
		Zoom: 1, BaseZoom: 1, Policy: Policy{NoFit: true}}
	rect, plate, ok := m.PlateRect(testWindowW, testWindowH)
	if !ok {
		t.Fatal("plated content reported no plate")
	}
	if !nearly(rect.X, 335) || !nearly(rect.Y, 240) || !nearly(rect.W, 230) || !nearly(rect.H, 120) {
		t.Fatalf("plate rect = %+v, want the content box grown by 15x10", rect)
	}
	if !nearly(plate.PadX, 15) {
		t.Fatalf("plate = %+v", plate)
	}

	tt, _ := renderFakePreview(t, &m)
	img := tt.Image()
	paper := theme.Paper(false)
	// The padding is paper, the content is its own paint: the plate is behind
	// the content and covers what the transparent content leaves.
	if got := colorAt(img, 342, 300); !closeColor(got, paper) {
		t.Fatalf("padding pixel = %+v, want the plate's paper %+v", got, paper)
	}
	if got := colorAt(img, 450, 300); !closeColor(got, s.RGBA(220, 40, 40, 1)) {
		t.Fatalf("content pixel = %+v, want the content's own fill", got)
	}
	if got := colorAt(img, 100, 500); closeColor(got, paper) || closeColor(got, s.RGBA(220, 40, 40, 1)) {
		t.Fatalf("backdrop pixel = %+v, want the scrim", got)
	}
}

func TestSelectionRectsAndTextAreOrdered(t *testing.T) {
	layer := fakeLayer()
	sel := Selection{Active: true, Anchor: Caret{Run: 0, Offset: 1}, Focus: Caret{Run: 1, Offset: 4}}
	rects := layer.HighlightRects(sel)
	if len(rects) != 2 {
		t.Fatalf("highlight rects = %+v, want two runs", rects)
	}
	if !nearly(rects[0].X, 16) || !nearly(rects[0].W, 64) {
		t.Fatalf("first highlight = %+v, want the tail of Alpha", rects[0])
	}
	if !nearly(rects[1].X, 100) || !nearly(rects[1].W, 80) {
		t.Fatalf("second highlight = %+v, want all of Beta", rects[1])
	}
	if got := layer.SelectedText(sel); got != "lpha\nBeta" {
		t.Fatalf("selected text = %q, want %q", got, "lpha\nBeta")
	}
	reversed := Selection{Active: true, Anchor: sel.Focus, Focus: sel.Anchor}
	if got := layer.SelectedText(reversed); got != "lpha\nBeta" {
		t.Fatalf("reversed selected text = %q", got)
	}
	if caret := layer.CaretAt(16, 10); caret.Run != 0 || caret.Offset != 1 {
		t.Fatalf("caret at (16,10) = %+v", caret)
	}
	if caret := layer.CaretAt(120, 10); caret.Run != 1 || caret.Offset != 1 {
		t.Fatalf("caret at (120,10) = %+v", caret)
	}
	if caret := layer.CaretAt(40, 100); caret.Run != 0 || caret.Offset != 3 {
		t.Fatalf("caret below the runs = %+v, want the nearest run's fraction", caret)
	}
}

func TestInvisibleRunsStillSelectAndCopy(t *testing.T) {
	layer := &TextLayer{Runs: []Run{
		{Rect: ui.Rect{X: 0, Y: 0, W: 100, H: 20}, Text: "OCR words", Invisible: true},
	}}
	sel := Selection{Active: true, Anchor: Caret{}, Focus: Caret{Run: 0, Offset: 9}}
	if got := layer.SelectedText(sel); got != "OCR words" {
		t.Fatalf("invisible run selected %q", got)
	}
	if rects := layer.HighlightRects(sel); len(rects) != 1 || !nearly(rects[0].W, 100) {
		t.Fatalf("invisible run highlights = %+v", rects)
	}
}

func TestEmptyRunsKeepTheirPlaceInSelectedText(t *testing.T) {
	layer := &TextLayer{Separator: "\t", Runs: []Run{
		{Rect: ui.Rect{X: 0, Y: 0, W: 20, H: 20}, Text: "A"},
		{Rect: ui.Rect{X: 20, Y: 0, W: 20, H: 20}},
		{Rect: ui.Rect{X: 40, Y: 0, W: 20, H: 20}, Text: "C"},
	}}
	all := Selection{Active: true, Anchor: Caret{}, Focus: Caret{Run: 2, Offset: 1}}
	if got := layer.SelectedText(all); got != "A\t\tC" {
		t.Fatalf("blank middle cell selected %q, want A\\t\\tC", got)
	}
	// Starting at the end of a non-empty run selects nothing there.
	tail := Selection{Active: true, Anchor: Caret{Run: 0, Offset: 1}, Focus: Caret{Run: 1, Offset: 1}}
	if got := layer.SelectedText(tail); got != "" {
		t.Fatalf("selection from the end of A into the blank cell = %q, want empty", got)
	}
}

func TestDragInsideSelectableContentSelectsInsteadOfPanning(t *testing.T) {
	content := &fakeContent{w: 200, h: 100, layer: fakeLayer()}
	m := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	tt, actions := renderFakePreview(t, &m)

	*actions = (*actions)[:0]
	tt.Press(ui.Point{X: 352, Y: 260}, 0)
	tt.MoveTo(ui.Point{X: 520, Y: 260})
	tt.Release(ui.Point{X: 520, Y: 260})
	tt.Frame()

	if got := *actions; !sameKinds(got, SelectBegin, SelectTo, SelectEnd) {
		t.Fatalf("selection drag emitted %v, want SelectBegin/SelectTo/SelectEnd", kinds(got))
	}
	if text := content.layer.SelectedText(m.Selection); text != "Alpha\nBeta" {
		t.Fatalf("selection = %q, want Alpha\\nBeta", text)
	}
	if m.X != 0 || m.Y != 0 {
		t.Fatalf("selection drag panned to (%v,%v)", m.X, m.Y)
	}

	*actions = (*actions)[:0]
	tt.RightClickAt(ui.Point{X: 400, Y: 260})
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.CommonCopyAction()); err != nil {
		t.Fatalf("choose copy: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "Alpha\nBeta" {
		t.Fatalf("clipboard = %q, want the selected runs", got)
	}
}

func TestDragOutsideThePlateStillPans(t *testing.T) {
	content := &fakeContent{w: 200, h: 100, layer: fakeLayer()}
	m := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	tt, actions := renderFakePreview(t, &m)

	*actions = (*actions)[:0]
	tt.Press(ui.Point{X: 100, Y: 500}, 0)
	tt.MoveTo(ui.Point{X: 140, Y: 540})
	tt.Release(ui.Point{X: 140, Y: 540})
	tt.Frame()

	got := *actions
	if !sameKinds(got, BeginDrag, PanBy, BeginDrag, EndDrag) {
		t.Fatalf("backdrop drag emitted %v", kinds(got))
	}
	if got[0].OnContent {
		t.Fatal("a backdrop press was marked as on the content")
	}
	if !nearly(got[1].DX, 40) || !nearly(got[1].DY, 40) {
		t.Fatalf("pan = (%v,%v), want 40 DIP", got[1].DX, got[1].DY)
	}
}

func TestNonSelectableDragInsideContentPans(t *testing.T) {
	content := &fakeContent{w: 200, h: 100}
	m := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	tt, actions := renderFakePreview(t, &m)

	*actions = (*actions)[:0]
	tt.Press(ui.Point{X: 450, Y: 300}, 0)
	tt.MoveTo(ui.Point{X: 470, Y: 320})
	tt.Release(ui.Point{X: 470, Y: 320})
	tt.Frame()

	got := *actions
	if !sameKinds(got, BeginDrag, PanBy, BeginDrag, EndDrag) {
		t.Fatalf("content drag emitted %v", kinds(got))
	}
	if !got[0].OnContent {
		t.Fatal("a press on the content was not marked as on the content")
	}
}

func TestBackdropDismissalKeepsTheImageRules(t *testing.T) {
	content := &fakeContent{w: 200, h: 100}
	m := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}

	t.Run("backdrop click closes", func(t *testing.T) {
		tt, actions := renderFakePreview(t, &m)
		*actions = (*actions)[:0]
		tt.ClickAt(ui.Point{X: 100, Y: 500})
		tt.Frame()
		got := *actions
		if !sameKinds(got, BeginDrag, EndDrag, Close) {
			t.Fatalf("backdrop click emitted %v", kinds(got))
		}
		if got[0].OnContent {
			t.Fatal("backdrop press marked as content")
		}
	})

	t.Run("content click keeps the viewer open", func(t *testing.T) {
		tt, actions := renderFakePreview(t, &m)
		*actions = (*actions)[:0]
		tt.ClickAt(ui.Point{X: 450, Y: 300})
		tt.Frame()
		got := *actions
		if !sameKinds(got, BeginDrag, EndDrag) {
			t.Fatalf("content click emitted %v", kinds(got))
		}
		if !got[0].OnContent {
			t.Fatal("content press not marked as content")
		}
	})

	t.Run("chrome band is inert", func(t *testing.T) {
		tt, actions := renderFakePreview(t, &m)
		*actions = (*actions)[:0]
		tt.ClickAt(ui.Point{X: 450, Y: 20})
		tt.Frame()
		if got := *actions; len(got) != 0 {
			t.Fatalf("band click emitted %+v", got)
		}
	})

	t.Run("jitter within the slop closes", func(t *testing.T) {
		tt, actions := renderFakePreview(t, &m)
		*actions = (*actions)[:0]
		tt.Press(ui.Point{X: 100, Y: 500}, 0)
		tt.MoveTo(ui.Point{X: 102, Y: 501})
		tt.Release(ui.Point{X: 102, Y: 501})
		tt.Frame()
		got := *actions
		if !sameKinds(got, BeginDrag, PanBy, BeginDrag, EndDrag, Close) {
			t.Fatalf("jitter emitted %v", kinds(got))
		}
	})

	t.Run("keep open on backdrop", func(t *testing.T) {
		keep := m
		keep.Policy.KeepOpenOnBackdrop = true
		tt, actions := renderFakePreview(t, &keep)
		*actions = (*actions)[:0]
		tt.ClickAt(ui.Point{X: 100, Y: 500})
		tt.Frame()
		got := *actions
		if !sameKinds(got, BeginDrag, EndDrag) {
			t.Fatalf("kept-open backdrop click emitted %v", kinds(got))
		}
	})
}

func TestWheelAndKeyboardFollowThePolicy(t *testing.T) {
	content := &fakeContent{w: 200, h: 100}
	m := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	tt, actions := renderFakePreview(t, &m)

	*actions = (*actions)[:0]
	tt.Scroll(ui.Point{X: 450, Y: 300}, 10, 30)
	tt.Frame()
	if got := *actions; len(got) != 1 || got[0].Kind != PanBy || !nearly(got[0].DX, -10) || !nearly(got[0].DY, -30) {
		t.Fatalf("precise scroll emitted %+v, want a pan", got)
	}

	*actions = (*actions)[:0]
	tt.Wheel(ui.Point{X: 450, Y: 300}, 0, 60, false, 0)
	tt.Frame()
	got := *actions
	if len(got) != 1 || got[0].Kind != ZoomBy || !nearly(got[0].Scale, viewport.ScrollZoom(60)) {
		t.Fatalf("wheel emitted %+v, want a zoom", got)
	}
	if !got[0].AtPointer || !nearly(got[0].PointerX, 450) || !nearly(got[0].PointerY, 300) {
		t.Fatalf("wheel zoom anchor = %+v, want the pointer", got[0])
	}

	keys := m
	keys.Policy.Keyboard = true
	tt, actions = renderFakePreview(t, &keys)
	*actions = (*actions)[:0]
	tt.Key(0, ui.KeyEqual)
	tt.Frame()
	if got := *actions; len(got) != 1 || got[0].Kind != ZoomBy || !nearly(got[0].Scale, 1.25) {
		t.Fatalf("plus key emitted %+v", got)
	}
	*actions = (*actions)[:0]
	tt.Key(0, ui.Key0)
	tt.Frame()
	if got := *actions; len(got) != 1 || got[0].Kind != ResetView {
		t.Fatalf("zero key emitted %+v", got)
	}
	*actions = (*actions)[:0]
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if got := *actions; len(got) != 1 || got[0].Kind != PanBy || !nearly(got[0].DX, 40) {
		t.Fatalf("right arrow emitted %+v", got)
	}
}

func TestDoubleClickResetIsOptIn(t *testing.T) {
	content := &fakeContent{w: 200, h: 100}
	m := Model{Open: true, Content: content, Zoom: 2, BaseZoom: 1, X: 20, Y: 10,
		Policy: Policy{NoFit: true, DoubleClickReset: true}}
	tt, actions := renderFakePreview(t, &m)
	*actions = (*actions)[:0]
	// A double click is one press whose Clicks is 2: the retained tester no
	// longer counts clicks itself.
	tt.ClickAt(ui.Point{X: 450, Y: 300})
	tt.PressButton(ui.Point{X: 450, Y: 300}, 0, 2)
	tt.ReleaseButton(ui.Point{X: 450, Y: 300}, 0)
	tt.Frame()
	found := false
	for _, a := range *actions {
		if a.Kind == ResetView {
			found = true
		}
	}
	if !found {
		t.Fatalf("double click emitted %v, want ResetView", kinds(*actions))
	}

	off := m
	off.Policy.DoubleClickReset = false
	tt, actions = renderFakePreview(t, &off)
	*actions = (*actions)[:0]
	tt.ClickAt(ui.Point{X: 450, Y: 300})
	tt.ClickAt(ui.Point{X: 450, Y: 300})
	tt.Frame()
	for _, a := range *actions {
		if a.Kind == ResetView {
			t.Fatalf("double click reset without the policy: %v", kinds(*actions))
		}
	}
}

func TestOverflowEdgesFollowTheFrame(t *testing.T) {
	content := &fakeContent{w: 1200, h: 800}
	m := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	frame := m.Frame(testWindowW, testWindowH)
	edges := frame.OverflowEdges()
	if !edges.Top || !edges.Bottom || !edges.Left || !edges.Right {
		t.Fatalf("edges of a 1200x800 content in a 900x600 canvas = %+v", edges)
	}
	fitting := Model{Open: true, Content: &fakeContent{w: 200, h: 100}, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}.Frame(testWindowW, testWindowH)
	if got := fitting.OverflowEdges(); got != (edgefade.Edges{}) {
		t.Fatalf("a fitting content faded: %+v", got)
	}
}

func TestFadesAreOptIn(t *testing.T) {
	content := &fakeContent{w: 1200, h: 800, fill: s.RGB(245, 245, 245)}
	base := Model{Open: true, Content: content, Zoom: 1, BaseZoom: 1,
		Policy: Policy{NoFit: true}}
	plain, _ := renderFakePreview(t, &base)
	if got := colorAt(plain.Image(), 5, 5); !closeColor(got, s.RGB(245, 245, 245)) {
		t.Fatalf("unfaded overflow pixel = %+v, want the content paint", got)
	}

	faded := base
	faded.Policy.Fades = true
	withFade, _ := renderFakePreview(t, &faded)
	got := colorAt(withFade.Image(), 5, 5)
	if closeColor(got, s.RGB(245, 245, 245)) {
		t.Fatalf("faded overflow pixel = %+v, want the scrim tint over the content", got)
	}
}

func TestSecondaryActionAndStatusChrome(t *testing.T) {
	ran := false
	m := Model{Open: true, Key: "test-preview", Title: "Diagram", Subtitle: "Notes/diagram",
		Content: nil, Status: "Loading the preview", Loading: true,
		Secondary: &SecondaryAction{Key: "test-secondary", Label: "Copy source", Run: func() { ran = true }}}
	tt, _ := renderFakePreview(t, &m)
	if !tt.HasText("Loading the preview") {
		t.Fatalf("status missing: %q", tt.Texts())
	}
	if !tt.HasText("Diagram") || !tt.HasText("Notes/diagram") {
		t.Fatalf("chrome texts = %q", tt.Texts())
	}
	if err := tt.Click("Copy source"); err != nil {
		t.Fatalf("click secondary: %v", err)
	}
	tt.Frame()
	if !ran {
		t.Fatal("the secondary action did not run")
	}
}
