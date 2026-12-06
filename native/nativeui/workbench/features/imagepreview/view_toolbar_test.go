package imagepreview

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"muse/locales"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/components/viewport"
)

const (
	testWindowW = 900
	testWindowH = 600
	testInset   = 16
	testGap     = 2
	testButton  = 28
	testZoomW   = 40
)

func previewModel() ViewModel {
	return ViewModel{
		Open:     true,
		Source:   "/vault/Attachments/diagram.png",
		Label:    "diagram.png",
		Zoom:     1,
		BaseZoom: 1,
	}
}

// renderPreview draws the preview over a fixed model and records the actions
// the toolbar emits. The model never changes, so the frame is stable and the
// tests can name the boxes the toolbar laid out.
func renderPreview(t *testing.T, vm ViewModel) (*ui.Tester, *[]Action) {
	t.Helper()
	return renderPreviewAt(t, vm, testWindowW, testWindowH)
}

func renderPreviewAt(t *testing.T, vm ViewModel, width, height int) (*ui.Tester, *[]Action) {
	t.Helper()
	return renderPreviewMode(t, vm, width, height, false)
}

func renderPreviewMode(t *testing.T, vm ViewModel, width, height int, dark bool) (*ui.Tester, *[]Action) {
	t.Helper()
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		Render(c, vm, func(action Action) { actions = append(actions, action) })
	}, width, height)
	tt.SetDark(dark)
	tt.SetScale(1)
	tt.Frame()
	return tt, &actions
}

// renderLivePreview applies the emitted actions to the preview's own state,
// as Content does, so pointer gestures can continue across frames.
func renderLivePreview(t *testing.T) (*ui.Tester, *state, *[]Action) {
	t.Helper()
	state := &state{
		source: "/vault/Attachments/diagram.png", label: "diagram.png",
		open: true, transform: viewport.NewTransform(),
	}
	state.baseZoom = 1
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		Render(c, state.ViewModel(), func(action Action) {
			actions = append(actions, action)
			if action.Kind != Close {
				state.Apply(action)
				c.Invalidate()
			}
		})
	}, testWindowW, testWindowH)
	tt.SetDark(false)
	tt.SetScale(1)
	tt.Frame()
	return tt, state, &actions
}

func findControl(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no element labeled %q; texts = %q", label, tt.Texts())
	}
	return r
}

func nearly(a, b float32) bool { return math.Abs(float64(a-b)) <= 0.01 }

func TestToolbarShowsTheFileNameAndKeepsThePathInATooltip(t *testing.T) {
	vm := previewModel()
	tt, _ := renderPreview(t, vm)

	title := findControl(t, tt, "diagram.png")
	if !nearly(title.X, testInset) || !nearly(title.Y, testInset) {
		t.Fatalf("title at (%v, %v), want the top-left inset %d", title.X, title.Y, testInset)
	}
	if tt.HasText(vm.Source) {
		t.Fatalf("toolbar shows the absolute path: %q", tt.Texts())
	}
	if !tt.HasText("/vault/Attachments") {
		t.Fatalf("toolbar texts = %q, want the parent folder under the title", tt.Texts())
	}

	access, ok := tt.Access("diagram.png")
	if !ok {
		t.Fatalf("no accessible title named %q", "diagram.png")
	}
	if access.Description != vm.Source {
		t.Fatalf("title description = %q, want the full path tooltip %q", access.Description, vm.Source)
	}
}

func TestToolbarFallsBackToTheSourceBaseName(t *testing.T) {
	vm := previewModel()
	vm.Label = ""
	tt, _ := renderPreview(t, vm)
	if _, ok := tt.Find("diagram.png"); !ok {
		t.Fatalf("unlabelled preview texts = %q, want the source's base name", tt.Texts())
	}
}

func TestToolbarDropsTheFolderLineWhenTheTitleHasNoRoom(t *testing.T) {
	// 300 DIPs leave the title 42 beside the 160 DIP command row, under the
	// 120 it needs for a second line.
	tt, _ := renderPreviewAt(t, previewModel(), 300, 400)
	if tt.HasText("/vault/Attachments") {
		t.Fatalf("narrow toolbar texts = %q, want the title alone", tt.Texts())
	}
	if _, ok := tt.Find("diagram.png"); !ok {
		t.Fatalf("narrow toolbar texts = %q, want the file name", tt.Texts())
	}
}

// TestToolbarControlsSitInOneRowAtTheTopRight pins the family C rank: four
// 28 DIP squares and the 40 DIP readout, a 2 DIP gap, the top inset and the
// right inset.
func TestToolbarControlsSitInOneRowAtTheTopRight(t *testing.T) {
	tt, _ := renderPreview(t, previewModel())
	controls := []struct {
		label string
		width float32
	}{
		{locales.ImageZoomOut(), testButton},
		{locales.ImageResetZoom(), testZoomW},
		{locales.ImageZoomIn(), testButton},
		{locales.ImageFitWindow(), testButton},
		{locales.ImageClosePreview(), testButton},
	}
	var previous ui.Rect
	for i, control := range controls {
		r := findControl(t, tt, control.label)
		if !nearly(r.W, control.width) || !nearly(r.H, testButton) {
			t.Fatalf("%q is %vx%v, want %vx%d", control.label, r.W, r.H, control.width, testButton)
		}
		if !nearly(r.Y, testInset) {
			t.Fatalf("%q at y=%v, want the top inset %d", control.label, r.Y, testInset)
		}
		if i > 0 {
			if gap := r.X - (previous.X + previous.W); !nearly(gap, testGap) {
				t.Fatalf("gap before %q = %v, want %d", control.label, gap, testGap)
			}
		}
		previous = r
	}
	if right := testWindowW - (previous.X + previous.W); !nearly(right, testInset) {
		t.Fatalf("controls end %v DIPs from the right edge, want %d", right, testInset)
	}
	if got, want := controlsWidth(), float32(160); !nearly(got, want) {
		t.Fatalf("controlsWidth = %v, want %v", got, want)
	}
}

func TestToolbarButtonsEmitTheirTypedActions(t *testing.T) {
	tt, actions := renderPreview(t, previewModel())
	cases := []struct {
		label string
		want  Action
	}{
		{locales.ImageZoomOut(), Action{Kind: ZoomBy, Scale: 1 / zoomStep}},
		{locales.ImageZoomIn(), Action{Kind: ZoomBy, Scale: zoomStep}},
		{locales.ImageFitWindow(), Action{Kind: ResetView}},
		{locales.ImageClosePreview(), Action{Kind: Close}},
	}
	for _, tc := range cases {
		*actions = (*actions)[:0]
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("click %q: %v", tc.label, err)
		}
		tt.Frame()
		got := *actions
		if len(got) != 1 {
			t.Fatalf("click %q emitted %+v, want exactly one action", tc.label, got)
		}
		if got[0].Kind != tc.want.Kind || !nearly(got[0].Scale, tc.want.Scale) {
			t.Fatalf("click %q emitted %+v, want %+v", tc.label, got[0], tc.want)
		}
	}
}

// TestSpentZoomControlTakesNoPress: the limit is the transform's own, and a
// spent control keeps its shape with faded ink but dispatches nothing.
func TestSpentZoomControlTakesNoPress(t *testing.T) {
	vm := previewModel()
	vm.Zoom = viewport.MaxZoom
	tt, actions := renderPreview(t, vm)
	*actions = (*actions)[:0]
	_ = tt.Click(locales.ImageZoomIn())
	tt.Frame()
	if len(*actions) != 0 {
		t.Fatalf("the spent zoom-in dispatched %+v", *actions)
	}
	if err := tt.Click(locales.ImageZoomOut()); err != nil {
		t.Fatalf("the live zoom-out is unpressable: %v", err)
	}
	tt.Frame()
	if got := *actions; len(got) != 1 || got[0].Kind != ZoomBy || !nearly(got[0].Scale, 1/zoomStep) {
		t.Fatalf("live zoom-out emitted %+v", got)
	}

	vm.Zoom = viewport.MinZoom
	tt, actions = renderPreview(t, vm)
	*actions = (*actions)[:0]
	_ = tt.Click(locales.ImageZoomOut())
	tt.Frame()
	if len(*actions) != 0 {
		t.Fatalf("the spent zoom-out dispatched %+v", *actions)
	}
}

// TestControlInkIsTheOverlayLadder checks the three steps the toolbar paints:
// quiet white at rest, brighter under the pointer, faded when spent.
func TestControlInkIsTheOverlayLadder(t *testing.T) {
	rest, hover, spent := controlInk(false, true), controlInk(true, true), controlInk(false, false)
	if rest.A >= hover.A {
		t.Fatalf("rest ink %+v is not quieter than hover %+v", rest, hover)
	}
	if spent.A > rest.A {
		t.Fatalf("spent ink %+v is louder than rest %+v", spent, rest)
	}
	if controlSize != 28 || controlRadius != 7 || controlGlyph != 16 {
		t.Fatalf("control rank = %v/%v/%v, want 28/7/16", controlSize, controlRadius, controlGlyph)
	}
}

// TestToolbarControlsUseRegisteredMarks: the four commands are the icon
// registry's marks, not font characters.
func TestToolbarControlsUseRegisteredMarks(t *testing.T) {
	for name, icon := range map[string]*ui.SVG{
		"minus":     icons.Minus(),
		"plus-mark": icons.PlusMark(),
		"fit":       icons.FitWindow(),
		"close":     icons.CloseMark(),
	} {
		if icon == nil {
			t.Fatalf("%s does not resolve", name)
		}
	}
}

func TestZoomReadoutShowsTheEffectiveZoomAndReturnsTo100(t *testing.T) {
	vm := previewModel()
	vm.BaseZoom, vm.Zoom = 0.5, 1
	tt, actions := renderPreview(t, vm)
	if !tt.HasText("50%") {
		t.Fatalf("readout texts = %q, want the effective zoom 50%%", tt.Texts())
	}

	*actions = (*actions)[:0]
	if err := tt.Click(locales.ImageResetZoom()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := *actions
	if len(got) != 1 || got[0].Kind != ZoomBy || !nearly(got[0].Scale, 2) {
		t.Fatalf("readout click emitted %+v, want ZoomBy 2", got)
	}

	// The factor lands on 100%: half the base scale, doubled.
	state := state{open: true, baseZoom: 0.5, transform: viewport.NewTransform()}
	state.Apply(got[0])
	if vm := state.ViewModel(); !nearly(vm.BaseZoom*vm.Zoom, 1) {
		t.Fatalf("effective zoom after the reset = %v, want 1", vm.BaseZoom*vm.Zoom)
	}
}

func TestZoomReadoutGuardsAZeroZoom(t *testing.T) {
	vm := previewModel()
	vm.BaseZoom, vm.Zoom = 0, 1
	tt, actions := renderPreview(t, vm)
	*actions = (*actions)[:0]
	if err := tt.Click(locales.ImageResetZoom()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := *actions
	if len(got) != 1 || got[0].Kind != ZoomBy || !nearly(got[0].Scale, 1) {
		t.Fatalf("readout click with no base zoom emitted %+v, want the guarded ZoomBy 1", got)
	}
}

func TestPreviewKeepsEscapeAndDragGestures(t *testing.T) {
	tt, _, actions := renderLivePreview(t)

	*actions = (*actions)[:0]
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := *actions; len(got) != 1 || got[0].Kind != Close {
		t.Fatalf("Escape emitted %+v, want Close", got)
	}

	*actions = (*actions)[:0]
	tt.Press(450, 300)
	tt.Move(470, 320)
	tt.Release(470, 320)
	tt.Frame()
	got := *actions
	want := []ActionKind{BeginDrag, PanBy, BeginDrag, EndDrag}
	if len(got) != len(want) {
		t.Fatalf("drag emitted %+v, want %v", got, want)
	}
	for i, kind := range want {
		if got[i].Kind != kind {
			t.Fatalf("drag action %d = %v, want %v in %+v", i, got[i].Kind, kind, got)
		}
	}
	if !nearly(got[1].DX, 20) || !nearly(got[1].DY, 20) {
		t.Fatalf("pan = (%v, %v), want the 20 DIP drag", got[1].DX, got[1].DY)
	}
}
