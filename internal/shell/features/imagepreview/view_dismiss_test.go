package imagepreview

import (
	"image"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
)

// previewBitmap is a 200x100 image: at 900x600 it shows at 100 %, centred at
// (350, 250), so (450, 300) is on it and (100, 500) is the backdrop.
func previewBitmap() *ui.Bitmap {
	return ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 200, 100)))
}

// renderDismissPreview drives the preview as Content does, applying what it
// emits so a press lives on through the frames around it. No bitmap is the
// loading or missing state.
func renderDismissPreview(t *testing.T, bmp *ui.Bitmap, loading bool) (*ui.Tester, *[]Action) {
	t.Helper()
	state := &state{
		source: "/vault/Attachments/diagram.png", label: "diagram.png",
		open: true, bmp: bmp, loading: loading, transform: viewport.NewTransform(),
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
	return tt, &actions
}

func actionKinds(actions []Action) []ActionKind {
	kinds := make([]ActionKind, len(actions))
	for i, action := range actions {
		kinds[i] = action.Kind
	}
	return kinds
}

func TestBackdropClickDismissesThePreview(t *testing.T) {
	tt, actions := renderDismissPreview(t, previewBitmap(), false)

	*actions = (*actions)[:0]
	tt.ClickAt(ui.Point{X: 100, Y: 500})
	tt.Frame()

	got := *actions
	if want := []ActionKind{BeginDrag, EndDrag, Close}; !slices.Equal(actionKinds(got), want) {
		t.Fatalf("backdrop click emitted %v, want %v", actionKinds(got), want)
	}
	if got[0].OnImage {
		t.Fatal("a backdrop press was marked as on the image")
	}
}

func TestClickOnTheImageDoesNotDismiss(t *testing.T) {
	tt, actions := renderDismissPreview(t, previewBitmap(), false)

	*actions = (*actions)[:0]
	tt.ClickAt(ui.Point{X: 450, Y: 300})
	tt.Frame()

	got := *actions
	if want := []ActionKind{BeginDrag, EndDrag}; !slices.Equal(actionKinds(got), want) {
		t.Fatalf("image click emitted %v, want %v", actionKinds(got), want)
	}
	if !got[0].OnImage {
		t.Fatal("a press on the image was not marked as on the image")
	}
}

func TestDraggingFromTheBackdropPansWithoutDismissing(t *testing.T) {
	tt, actions := renderDismissPreview(t, previewBitmap(), false)

	*actions = (*actions)[:0]
	tt.PressButton(ui.Point{X: 100, Y: 500}, 0, 1)
	tt.MoveTo(ui.Point{X: 140, Y: 540})
	tt.ReleaseButton(ui.Point{X: 140, Y: 540}, 0)
	tt.Frame()

	got := *actions
	if want := []ActionKind{BeginDrag, PanBy, BeginDrag, EndDrag}; !slices.Equal(actionKinds(got), want) {
		t.Fatalf("drag emitted %v, want %v", actionKinds(got), want)
	}
	if !nearly(got[1].DX, 40) || !nearly(got[1].DY, 40) {
		t.Fatalf("pan = (%v, %v), want the 40 DIP drag", got[1].DX, got[1].DY)
	}
}

func TestToolbarBandPressDoesNotDismiss(t *testing.T) {
	tt, actions := renderDismissPreview(t, previewBitmap(), false)

	*actions = (*actions)[:0]
	// The empty part of the band: the title sits at the left and the
	// controls at the right, and neither takes this spot.
	tt.ClickAt(ui.Point{X: 450, Y: 20})
	tt.Frame()

	if got := *actions; len(got) != 0 {
		t.Fatalf("a toolbar band click emitted %+v, want nothing", got)
	}
}

func TestReleaseOverTheToolbarBandDoesNotDismiss(t *testing.T) {
	tt, actions := renderDismissPreview(t, previewBitmap(), false)

	*actions = (*actions)[:0]
	// Just under the band, then released in it: the release belongs to the
	// chrome even though the press began on the backdrop.
	tt.PressButton(ui.Point{X: 100, Y: 62}, 0, 1)
	tt.MoveTo(ui.Point{X: 100, Y: 58})
	tt.ReleaseButton(ui.Point{X: 100, Y: 58}, 0)
	tt.Frame()

	if want := []ActionKind{BeginDrag, PanBy, BeginDrag, EndDrag}; !slices.Equal(actionKinds(*actions), want) {
		t.Fatalf("band release emitted %v, want %v", actionKinds(*actions), want)
	}
}

func TestJitterWithinTheSlopStillDismisses(t *testing.T) {
	tt, actions := renderDismissPreview(t, previewBitmap(), false)

	*actions = (*actions)[:0]
	tt.PressButton(ui.Point{X: 100, Y: 500}, 0, 1)
	tt.MoveTo(ui.Point{X: 102, Y: 501})
	tt.ReleaseButton(ui.Point{X: 102, Y: 501}, 0)
	tt.Frame()

	got := *actions
	if len(got) == 0 || got[len(got)-1].Kind != Close {
		t.Fatalf("a click with 2 DIP of jitter emitted %v, want it to close", actionKinds(got))
	}
}

func TestMissingImageBackdropClickStillDismisses(t *testing.T) {
	for _, tc := range []struct {
		name    string
		loading bool
	}{
		{"loading", true},
		{"missing", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt, actions := renderDismissPreview(t, nil, tc.loading)

			*actions = (*actions)[:0]
			tt.ClickAt(ui.Point{X: 450, Y: 300})
			tt.Frame()
			if want := []ActionKind{BeginDrag, EndDrag, Close}; !slices.Equal(actionKinds(*actions), want) {
				t.Fatalf("backdrop click emitted %v, want %v", actionKinds(*actions), want)
			}

			// The chrome keeps its own input: the controls still zoom.
			*actions = (*actions)[:0]
			if err := tt.Click(i18n.ImageZoomIn()); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := *actions; len(got) != 1 || got[0].Kind != ZoomBy {
				t.Fatalf("toolbar click with no image emitted %+v, want one ZoomBy", got)
			}
		})
	}
}

func TestImageRectFollowsZoomAndPan(t *testing.T) {
	r := imageRect(ViewModel{Bitmap: previewBitmap(), Zoom: 2, X: 10, Y: -20}, 900, 600)
	if !nearly(r.X, 260) || !nearly(r.Y, 180) || !nearly(r.W, 400) || !nearly(r.H, 200) {
		t.Fatalf("rect = %+v, want the 400x200 image at (260, 180)", r)
	}
	if empty := imageRect(ViewModel{}, 900, 600); empty.W != 0 || empty.H != 0 {
		t.Fatalf("a preview without a bitmap reported the box %+v", empty)
	}
}
