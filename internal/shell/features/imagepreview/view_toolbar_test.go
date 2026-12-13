package imagepreview

import (
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/controlrow"
)

const (
	testWindowW    = 900
	testWindowH    = 600
	testInset      = 12
	testControlTop = 8
	testGap        = 2
	testButton     = 28
	testZoomW      = 40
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
	tt := ui.NewTester(func() {
		Render(vm, func(action Action) { actions = append(actions, action) })
	}, float32(width), float32(height))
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
	version := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			version.Get()
			Render(state.ViewModel(), func(action Action) {
				actions = append(actions, action)
				if action.Kind != Close {
					state.Apply(action)
					if !state.transform.Dragging {
						version.Update(func(n int) int { return n + 1 })
					}
				}
			})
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

	access, ok := tt.AccessNamed("diagram.png")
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
	// 300 DIPs leave the title 62 beside the 198 DIP command row, under the
	// 120 it needs for a second line.
	tt, _ := renderPreviewAt(t, previewModel(), 300, 400)
	if tt.HasText("/vault/Attachments") {
		t.Fatalf("narrow toolbar texts = %q, want the title alone", tt.Texts())
	}
	if _, ok := tt.Find("diagram.png"); !ok {
		t.Fatalf("narrow toolbar texts = %q, want the file name", tt.Texts())
	}
}

func TestToolbarControlsSitInOneRowAtTheTopRight(t *testing.T) {
	tt, _ := renderPreview(t, previewModel())
	controls := []struct {
		label string
		width float32
	}{
		{i18n.ImageZoomOut(), testButton},
		{i18n.ImageResetZoom(), testZoomW},
		{i18n.ImageZoomIn(), testButton},
		{i18n.ImageFitWindow(), testButton},
		{i18n.ImageClosePreview(), testButton},
	}
	var previous ui.Rect
	for i, control := range controls {
		r := findControl(t, tt, control.label)
		if !nearly(r.W, control.width) || !nearly(r.H, testButton) {
			t.Fatalf("%q is %vx%v, want %vx%d", control.label, r.W, r.H, control.width, testButton)
		}
		if !nearly(r.Y, testControlTop) {
			t.Fatalf("%q at y=%v, want the band's centred top %d", control.label, r.Y, testControlTop)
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
}

func TestToolbarButtonsEmitTheirTypedActions(t *testing.T) {
	tt, actions := renderPreview(t, previewModel())
	cases := []struct {
		label string
		want  Action
	}{
		{i18n.ImageZoomOut(), Action{Kind: ZoomBy, Scale: 1 / controlrow.ZoomStep}},
		{i18n.ImageZoomIn(), Action{Kind: ZoomBy, Scale: controlrow.ZoomStep}},
		{i18n.ImageFitWindow(), Action{Kind: ResetView}},
		{i18n.ImageClosePreview(), Action{Kind: Close}},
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

func TestZoomReadoutShowsTheEffectiveZoomAndReturnsTo100(t *testing.T) {
	vm := previewModel()
	vm.BaseZoom, vm.Zoom = 0.5, 1
	tt, actions := renderPreview(t, vm)
	if !tt.HasText("50%") {
		t.Fatalf("readout texts = %q, want the effective zoom 50%%", tt.Texts())
	}

	*actions = (*actions)[:0]
	if err := tt.Click(i18n.ImageResetZoom()); err != nil {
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
	if err := tt.Click(i18n.ImageResetZoom()); err != nil {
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
	tt.PressButton(ui.Point{X: 450, Y: 300}, 0, 1)
	tt.MoveTo(ui.Point{X: 470, Y: 320})
	tt.ReleaseButton(ui.Point{X: 470, Y: 320}, 0)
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

// brightest is the lightest channel in a control's box: the fullest pixel of
// a glyph drawn in a light ink on the dark scrim.
func brightest(img *image.RGBA, r ui.Rect) uint8 {
	best := uint8(0)
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if c := img.RGBAAt(x, y); c.R > best {
				best = c.R
			}
		}
	}
	return best
}

func pixelColor(img *image.RGBA, x, y int) s.Color {
	c := img.RGBAAt(x, y)
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

func TestToolbarControlsAreBorderlessMarks(t *testing.T) {
	// The viewer's scrim is the surface; the row adds no plate at rest, only
	// the chrome's hover fill.
	for _, dark := range []bool{false, true} {
		tt, _ := renderPreviewMode(t, previewModel(), testWindowW, testWindowH, dark)
		button := findControl(t, tt, i18n.ImageZoomIn())
		img := tt.Image()
		backdrop := pixelColor(img, 4, 4)
		rest := pixelColor(img, int(button.X+3), int(button.Y+button.H/2))
		if rest != backdrop {
			t.Fatalf("dark=%v resting control = %+v, want the scrim %+v: the row has no plate", dark, rest, backdrop)
		}
		tt.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
		tt.Frame()
		hover := pixelColor(tt.Image(), int(button.X+3), int(button.Y+button.H/2))
		if hover == backdrop {
			t.Fatalf("dark=%v hovered control drew no fill at its centre", dark)
		}
	}
}

// TestZoomOutIsSpentAtTheMinimum: at 10 % the zoom-out is inert and wears the
// disabled ink, exactly as the image page's does; the zoom-in is spent at 800 %.
func TestZoomOutIsSpentAtTheMinimum(t *testing.T) {
	for _, tc := range []struct {
		name  string
		vm    ViewModel
		spent string
		live  string
	}{
		{"min", ViewModel{Open: true, Zoom: viewport.MinZoom, BaseZoom: 1}, i18n.ImageZoomOut(), i18n.ImageZoomIn()},
		{"max", ViewModel{Open: true, Zoom: viewport.MaxZoom, BaseZoom: 1}, i18n.ImageZoomIn(), i18n.ImageZoomOut()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt, actions := renderPreview(t, tc.vm)
			*actions = (*actions)[:0]
			_ = tt.Click(tc.spent)
			tt.Frame()
			if len(*actions) != 0 {
				t.Fatalf("a press on the spent %q dispatched %+v", tc.spent, *actions)
			}
			info, ok := tt.AccessNamed(tc.spent)
			if !ok || !info.Disabled {
				t.Fatalf("%q is not disabled at its limit: %+v", tc.spent, info)
			}
			if err := tt.Click(tc.live); err != nil {
				t.Fatalf("the live %q is unpressable: %v", tc.live, err)
			}
			tt.Frame()
			if len(*actions) != 1 {
				t.Fatalf("the live %q dispatched %+v", tc.live, *actions)
			}
			// The spent ink is the disabled rank: quiet at 35 %, not the
			// quiet mark the live control keeps. The glyph is lighter than
			// the scrim, so the fullest pixel is its brightest.
			spentRect := findControl(t, tt, tc.spent)
			liveRect := findControl(t, tt, tc.live)
			img := tt.Image()
			spentInk, liveInk := brightest(img, spentRect), brightest(img, liveRect)
			if spentInk >= liveInk {
				t.Fatalf("spent ink = %d, live ink = %d: the limit is not spent", spentInk, liveInk)
			}
			if spentInk*3 > liveInk*2 {
				t.Fatalf("spent ink = %d, live ink = %d: want the spent rank well under the live one", spentInk, liveInk)
			}
		})
	}
}

// TestTheLightboxAndThePageShareTheRow pins the one measurement both surfaces
// wear: the chrome rank's constants, and the readout the page's width and size.
func TestTheLightboxAndThePageShareTheRow(t *testing.T) {
	if controlrow.Size != 28 || controlrow.Glyph != 16 || controlrow.Radius != 7 ||
		controlrow.Gap != 2 || controlrow.ReadoutWidth != 40 || controlrow.ReadoutSize != 13 ||
		controlrow.DisabledFade != 0.35 {
		t.Fatalf("the shared row drifted from the chrome rank: %+v", controlrow.Model{})
	}
	tt, _ := renderPreview(t, previewModel())
	readout := findControl(t, tt, i18n.ImageResetZoom())
	if !nearly(readout.W, 40) {
		t.Fatalf("lightbox readout slot = %v, want the page's 40", readout.W)
	}
}
