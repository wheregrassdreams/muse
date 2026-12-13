package viewer

import (
	"errors"
	"image"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	uiviewer "github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/controlrow"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"github.com/wheregrassdreams/tarn/platform"
	"image/draw"
	"image/png"
	"io/fs"
	"path/filepath"
)

type missingImageFiles struct{}

func (missingImageFiles) Stat(string) (fs.FileInfo, error) { return nil, fs.ErrNotExist }
func (missingImageFiles) ReadFile(string) ([]byte, error)  { return nil, fs.ErrNotExist }
func (missingImageFiles) EvalSymlinks(path string) (string, error) {
	return path, nil
}

type previewCache struct{}

func (previewCache) Read(string) ([]byte, error) { return nil, fs.ErrNotExist }
func (previewCache) Write(string, []byte) error  { return nil }
func (previewCache) Delete(string) error         { return nil }

type hostedContentStub struct{}

func (hostedContentStub) Render() {}
func (hostedContentStub) Close()  {}

func controllerTestOptions(manager *hosting.Manager) ImageOptions {
	return ImageOptions{
		Windows: manager,
		Placement: hosting.Placement{
			Host: "main", Layer: hosting.ModalOverlay,
		},
		ImageCache: previewCache{},
		LocalFiles: missingImageFiles{},
		Label: func(source string) string {
			return "test: " + filepath.Base(source)
		},
		OnMain: func(callback func()) { callback() },
	}
}

func TestImageControllerHostsReplacesAndClosesPreview(t *testing.T) {
	manager := hosting.NewManager(nil)
	invalidations := 0
	options := controllerTestOptions(manager)
	options.Invalidate = func() { invalidations++ }
	controller := NewImageHost(options)

	if err := controller.Open("/vault/first.png"); err != nil {
		t.Fatal(err)
	}
	first := controller.Handle()
	if first.IsZero() || !controller.IsOpen() || !manager.HasModal() {
		t.Fatalf("first preview imageState handle=%v open=%v modal=%v", first, controller.IsOpen(), manager.HasModal())
	}
	var firstContent *ImageContent
	if err := manager.WithContent(first, func(content hosting.Content) error {
		var ok bool
		firstContent, ok = content.(*ImageContent)
		if !ok {
			t.Fatalf("hosted content type = %T, want *ImageContent", content)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := controller.Open("/vault/second.png"); err != nil {
		t.Fatal(err)
	}
	if !firstContent.Closed() || !controller.IsOpen() || controller.Handle() == first {
		t.Fatalf("replacement lifecycle closed=%v open=%v handle=%v", firstContent.Closed(), controller.IsOpen(), controller.Handle())
	}
	controller.Close()
	controller.Close()
	if controller.IsOpen() || manager.HasModal() || !controller.Handle().IsZero() {
		t.Fatal("uiviewer.Close did not clear the hosted preview")
	}
	if invalidations < 3 {
		t.Fatalf("invalidate count = %d, want open/replacement/close notifications", invalidations)
	}
}

func TestControllerRenderUsesInjectedLabelAndCopyCallback(t *testing.T) {
	manager := hosting.NewManager(nil)
	var copied string
	options := controllerTestOptions(manager)
	options.CopyImage = func(source string) { copied = source }
	controller := NewImageHost(options)
	const source = "/vault/Attachments/diagram.png"
	if err := controller.Open(source); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(func() {
		manager.Render(hosting.HostID("main"), hosting.ModalOverlay)
	}, 900, 600)
	tester.Frame()
	if want := markdownui.MissingImageMessage("test: diagram.png"); !tester.HasText(want) {
		t.Fatalf("missing-image label = %q; expected %q", tester.Texts(), want)
	}
	tester.RightClickAt(ui.Point{X: 450, Y: 300})
	tester.Frame()
	if err := tester.ChooseMenuItem(i18n.CommonCopyAction()); err != nil {
		t.Fatalf("choose copy image action: %v", err)
	}
	tester.Frame()
	if copied != source {
		t.Fatalf("copy callback source = %q, want %q", copied, source)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if controller.IsOpen() {
		t.Fatal("Escape left the hosted preview open")
	}
}

func TestImageControllerReportsHostOpenFailure(t *testing.T) {
	manager := hosting.NewManager(nil)
	if _, err := manager.Open(hostedContentStub{}, hosting.Placement{Host: "main", Layer: hosting.ModalOverlay}); err != nil {
		t.Fatal(err)
	}
	var reported error
	options := controllerTestOptions(manager)
	options.OnError = func(err error) { reported = err }
	controller := NewImageHost(options)
	if err := controller.Open("image.png"); !errors.Is(err, hosting.ErrModalAlreadyOpen) {
		t.Fatalf("Open error = %v, want modal conflict", err)
	}
	if !errors.Is(reported, hosting.ErrModalAlreadyOpen) || controller.IsOpen() {
		t.Fatalf("reported error=%v controller open=%v", reported, controller.IsOpen())
	}
}

func TestControllerIgnoresEmptySource(t *testing.T) {
	controller := NewImageHost(controllerTestOptions(hosting.NewManager(nil)))
	if err := controller.Open(""); err != nil || controller.IsOpen() {
		t.Fatalf("Open empty source error=%v open=%v; want no-op", err, controller.IsOpen())
	}
}

var _ images.LocalFiles = missingImageFiles{}
var _ images.CacheStore = previewCache{}

func TestDisplayLabelKeepsURLsAndRelativizesLocalPaths(t *testing.T) {
	if got := ImageDisplayLabel("https://example.test/image.png", "/vault/notes"); got != "https://example.test/image.png" {
		t.Fatalf("URL label=%q", got)
	}
	base := t.TempDir()
	path := filepath.Join(base, "assets", "image.png")
	if got := ImageDisplayLabel(path, base); got != "assets/image.png" {
		t.Fatalf("local label=%q, want assets/image.png", got)
	}
}

// TestLightboxShots renders the full-window preview at two device pixels per
// DIP in both appearances, at rest and at the zoom floor, so the shared row and
// the spent zoom-out can be looked at beside the page's row. It is inert
// without TARN_SHOT_DIR.
func TestLightboxShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../../../testdata/vault-fixture/Attachments/landscape.webp")
	if err != nil {
		t.Fatal(err)
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		t.Fatal(err)
	}
	save := func(t *testing.T, name string, img *image.RGBA) {
		t.Helper()
		out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, out); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		for _, shot := range []struct {
			name string
			zoom float32
		}{{"lightbox-rest", 1}, {"lightbox-zoom-min", 0.1}} {
			vm := ImageViewModel{
				Open: true, Source: "Attachments/landscape.webp", Label: "landscape.webp",
				Bitmap: bmp, Zoom: shot.zoom, BaseZoom: 1,
			}
			tt := ui.NewTester(func() {
				RenderImage(vm, nil)
			}, 1400, 900)
			tt.SetScale(2)
			tt.SetDark(dark)
			tt.Frame()
			tt.Frame()
			save(t, shot.name+"-"+appearance, tt.Image())
		}
	}
}

// previewBitmap is a 200x100 image: at 900x600 it shows at 100 %, centred at
// (350, 250), so (450, 300) is on it and (100, 500) is the backdrop.
func previewBitmap() *ui.Bitmap {
	return ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 200, 100)))
}

// renderDismissPreview drives the preview as ImageContent does, applying what it
// emits so a press lives on through the frames around it. No bitmap is the
// loading or missing imageState.
func renderDismissPreview(t *testing.T, bmp *ui.Bitmap, loading bool) (*ui.Tester, *[]uiviewer.Action) {
	t.Helper()
	session := NewSession(false)
	imageState := &imageState{
		source: "/vault/Attachments/diagram.png", label: "diagram.png",
		open: true, bmp: bmp, loading: loading, session: &session,
	}
	imageState.session.baseZoom = 1
	var actions []uiviewer.Action
	version := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			version.Get()
			RenderImage(imageState.viewModel(), func(action uiviewer.Action) {
				actions = append(actions, action)
				if action.Kind != uiviewer.Close {
					applyImageState(imageState, action)
					if !imageState.session.View().Dragging {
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

func actionKinds(actions []uiviewer.Action) []uiviewer.ActionKind {
	kinds := make([]uiviewer.ActionKind, len(actions))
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
	if want := []uiviewer.ActionKind{uiviewer.BeginDrag, uiviewer.EndDrag, uiviewer.Close}; !slices.Equal(actionKinds(got), want) {
		t.Fatalf("backdrop click emitted %v, want %v", actionKinds(got), want)
	}
	if got[0].OnContent {
		t.Fatal("a backdrop press was marked as on the image")
	}
}

func TestClickOnTheImageDoesNotDismiss(t *testing.T) {
	tt, actions := renderDismissPreview(t, previewBitmap(), false)

	*actions = (*actions)[:0]
	tt.ClickAt(ui.Point{X: 450, Y: 300})
	tt.Frame()

	got := *actions
	if want := []uiviewer.ActionKind{uiviewer.BeginDrag, uiviewer.EndDrag}; !slices.Equal(actionKinds(got), want) {
		t.Fatalf("image click emitted %v, want %v", actionKinds(got), want)
	}
	if !got[0].OnContent {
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
	if want := []uiviewer.ActionKind{uiviewer.BeginDrag, uiviewer.PanBy, uiviewer.BeginDrag, uiviewer.EndDrag}; !slices.Equal(actionKinds(got), want) {
		t.Fatalf("drag emitted %v, want %v", actionKinds(got), want)
	}
	if !imageNearly(got[1].DX, 40) || !imageNearly(got[1].DY, 40) {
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

	if want := []uiviewer.ActionKind{uiviewer.BeginDrag, uiviewer.PanBy, uiviewer.BeginDrag, uiviewer.EndDrag}; !slices.Equal(actionKinds(*actions), want) {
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
	if len(got) == 0 || got[len(got)-1].Kind != uiviewer.Close {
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
			if want := []uiviewer.ActionKind{uiviewer.BeginDrag, uiviewer.EndDrag, uiviewer.Close}; !slices.Equal(actionKinds(*actions), want) {
				t.Fatalf("backdrop click emitted %v, want %v", actionKinds(*actions), want)
			}

			// The chrome keeps its own input: the controls still zoom.
			*actions = (*actions)[:0]
			if err := tt.Click(i18n.ImageZoomIn()); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := *actions; len(got) != 1 || got[0].Kind != uiviewer.ZoomBy {
				t.Fatalf("toolbar click with no image emitted %+v, want one ZoomBy", got)
			}
		})
	}
}

func TestImageRectFollowsZoomAndPan(t *testing.T) {
	r := imageRect(ImageViewModel{Bitmap: previewBitmap(), Zoom: 2, X: 10, Y: -20}, 900, 600)
	if !imageNearly(r.X, 260) || !imageNearly(r.Y, 180) || !imageNearly(r.W, 400) || !imageNearly(r.H, 200) {
		t.Fatalf("rect = %+v, want the 400x200 image at (260, 180)", r)
	}
	if empty := imageRect(ImageViewModel{}, 900, 600); empty.W != 0 || empty.H != 0 {
		t.Fatalf("a preview without a bitmap reported the box %+v", empty)
	}
}

func TestTypedActionsUpdatePreviewState(t *testing.T) {
	session := NewSession(true)
	session.baseZoom = 0.5
	imageState := imageState{open: true, session: &session}
	applyImageState(&imageState, uiviewer.Action{Kind: uiviewer.SetBaseZoom, Scale: 0.75})
	applyImageState(&imageState, uiviewer.Action{Kind: uiviewer.ResetView})
	if vm := imageState.viewModel(); vm.Zoom != 1 || vm.X != 0 || vm.Y != 0 || vm.BaseZoom != 0.75 {
		t.Fatalf("reset imageState = %+v", vm)
	}
}

func TestCloseClearsImageReferences(t *testing.T) {
	session := NewSession(false)
	imageState := imageState{source: "image.png", open: true, loading: true, session: &session}
	imageState.release()
	vm := imageState.viewModel()
	if vm.Open || vm.Loading || vm.Source != "image.png" || imageState.asset != nil || imageState.bmp != nil {
		t.Fatalf("closed preview imageState = %+v", vm)
	}
}

func TestContentCloseIsIdempotent(t *testing.T) {
	closed := 0
	content := NewImageContent("image.png", "image.png", nil, nil, nil, nil, func() { closed++ })
	content.state = imageState{source: "image.png", open: true, session: &content.Session}
	content.Close()
	content.Close()
	if closed != 1 || !content.Closed() || content.state.open || content.state.bmp != nil {
		t.Fatalf("content close count=%d closed=%v imageState=%+v", closed, content.Closed(), content.state.viewModel())
	}
}

func TestOpenMissingLocalImageStopsLoading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.png")
	var imageState imageState
	imageState.load(path, "missing.png", nil, platform.NewLocalImageFiles(), nil, nil, 0)
	if imageState.asset == nil || !imageState.asset.Failed() {
		t.Fatal("missing local image was not reported as failed by the asset")
	}
	if imageState.viewModel().Loading {
		t.Fatal("missing local image remained in loading imageState")
	}
}

func TestOpenDecodeFailureStopsLoading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.png")
	if err := os.WriteFile(path, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}

	mainQueue := make(chan func(), 1)
	var imageState imageState
	imageState.load(path, "invalid.png", nil, platform.NewLocalImageFiles(), func(complete func()) { mainQueue <- complete }, nil, 0)

	select {
	case complete := <-mainQueue:
		complete()
	case <-time.After(5 * time.Second):
		t.Fatal("decode failure did not complete image loading")
	}
	if !imageState.asset.Loaded() || !imageState.asset.Failed() {
		t.Fatalf("invalid image asset loaded=%v failed=%v, want completed failure", imageState.asset.Loaded(), imageState.asset.Failed())
	}
	if imageState.viewModel().Loading {
		t.Fatal("decode failure left preview in loading imageState")
	}
}

// TestZoomTargetWidthUpgradesPastOneToOne: at fit the decoded width is
// already the box's device width, so no request; a zoom past 100 % asks for
// the drawn width, capped by the source's own pixels.
func TestZoomTargetWidthUpgradesPastOneToOne(t *testing.T) {
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	imagebitmap.SetDeviceScale(2)

	const bw, bh, winW, winH = 2240, 1493, 1200, 800
	if got := zoomTargetWidth(bw, bh, winW, winH, 1, 6000); got != 0 {
		t.Fatalf("fit zoom requested width %d, want no upgrade", got)
	}
	base := uiviewer.FitScale(bw, bh, winW, winH)
	want := imagebitmap.TargetWidth(bw * base * 2)
	if got := zoomTargetWidth(bw, bh, winW, winH, 2, 6000); got != want {
		t.Fatalf("2x zoom width = %d, want %d", got, want)
	}
	if got := zoomTargetWidth(bw, bh, winW, winH, 2, 3000); got != 3000 {
		t.Fatalf("2x zoom width = %d, want the 3000-pixel source cap", got)
	}
}

func applyImageState(state *imageState, action uiviewer.Action) {
	state.session.Apply(action, uiviewer.Model{}, 0, 0)
}

const (
	testWindowW    = 900
	testWindowH    = 600
	testInset      = 12
	testControlTop = 8
	testGap        = 2
	testButton     = 28
	testZoomW      = 40
)

func imagePreviewModel() ImageViewModel {
	return ImageViewModel{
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
func renderPreview(t *testing.T, vm ImageViewModel) (*ui.Tester, *[]uiviewer.Action) {
	t.Helper()
	return renderPreviewAt(t, vm, testWindowW, testWindowH)
}

func renderPreviewAt(t *testing.T, vm ImageViewModel, width, height int) (*ui.Tester, *[]uiviewer.Action) {
	t.Helper()
	return renderPreviewMode(t, vm, width, height, false)
}

func renderPreviewMode(t *testing.T, vm ImageViewModel, width, height int, dark bool) (*ui.Tester, *[]uiviewer.Action) {
	t.Helper()
	var actions []uiviewer.Action
	tt := ui.NewTester(func() {
		RenderImage(vm, func(action uiviewer.Action) { actions = append(actions, action) })
	}, float32(width), float32(height))
	tt.SetDark(dark)
	tt.SetScale(1)
	tt.Frame()
	return tt, &actions
}

// renderLivePreview applies the emitted actions to the preview's own imageState,
// as ImageContent does, so pointer gestures can continue across frames.
func renderLivePreview(t *testing.T) (*ui.Tester, *imageState, *[]uiviewer.Action) {
	t.Helper()
	session := NewSession(false)
	imageState := &imageState{
		source: "/vault/Attachments/diagram.png", label: "diagram.png",
		open: true, session: &session,
	}
	imageState.session.baseZoom = 1
	var actions []uiviewer.Action
	version := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			version.Get()
			RenderImage(imageState.viewModel(), func(action uiviewer.Action) {
				actions = append(actions, action)
				if action.Kind != uiviewer.Close {
					applyImageState(imageState, action)
					if !imageState.session.View().Dragging {
						version.Update(func(n int) int { return n + 1 })
					}
				}
			})
		})
	}, testWindowW, testWindowH)
	tt.SetDark(false)
	tt.SetScale(1)
	tt.Frame()
	return tt, imageState, &actions
}

func findControl(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no element labeled %q; texts = %q", label, tt.Texts())
	}
	return r
}

func imageNearly(a, b float32) bool { return math.Abs(float64(a-b)) <= 0.01 }

func TestToolbarShowsTheFileNameAndKeepsThePathInATooltip(t *testing.T) {
	vm := imagePreviewModel()
	tt, _ := renderPreview(t, vm)

	title := findControl(t, tt, "diagram.png")
	if !imageNearly(title.X, testInset) || !imageNearly(title.Y, testInset) {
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
	vm := imagePreviewModel()
	vm.Label = ""
	tt, _ := renderPreview(t, vm)
	if _, ok := tt.Find("diagram.png"); !ok {
		t.Fatalf("unlabelled preview texts = %q, want the source's base name", tt.Texts())
	}
}

func TestToolbarDropsTheFolderLineWhenTheTitleHasNoRoom(t *testing.T) {
	// 300 DIPs leave the title 62 beside the 198 DIP command row, under the
	// 120 it needs for a second line.
	tt, _ := renderPreviewAt(t, imagePreviewModel(), 300, 400)
	if tt.HasText("/vault/Attachments") {
		t.Fatalf("narrow toolbar texts = %q, want the title alone", tt.Texts())
	}
	if _, ok := tt.Find("diagram.png"); !ok {
		t.Fatalf("narrow toolbar texts = %q, want the file name", tt.Texts())
	}
}

func TestToolbarControlsSitInOneRowAtTheTopRight(t *testing.T) {
	tt, _ := renderPreview(t, imagePreviewModel())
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
		if !imageNearly(r.W, control.width) || !imageNearly(r.H, testButton) {
			t.Fatalf("%q is %vx%v, want %vx%d", control.label, r.W, r.H, control.width, testButton)
		}
		if !imageNearly(r.Y, testControlTop) {
			t.Fatalf("%q at y=%v, want the band's centred top %d", control.label, r.Y, testControlTop)
		}
		if i > 0 {
			if gap := r.X - (previous.X + previous.W); !imageNearly(gap, testGap) {
				t.Fatalf("gap before %q = %v, want %d", control.label, gap, testGap)
			}
		}
		previous = r
	}
	if right := testWindowW - (previous.X + previous.W); !imageNearly(right, testInset) {
		t.Fatalf("controls end %v DIPs from the right edge, want %d", right, testInset)
	}
}

func TestToolbarButtonsEmitTheirTypedActions(t *testing.T) {
	tt, actions := renderPreview(t, imagePreviewModel())
	cases := []struct {
		label string
		want  uiviewer.Action
	}{
		{i18n.ImageZoomOut(), uiviewer.Action{Kind: uiviewer.ZoomBy, Scale: 1 / controlrow.ZoomStep}},
		{i18n.ImageZoomIn(), uiviewer.Action{Kind: uiviewer.ZoomBy, Scale: controlrow.ZoomStep}},
		{i18n.ImageFitWindow(), uiviewer.Action{Kind: uiviewer.ResetView}},
		{i18n.ImageClosePreview(), uiviewer.Action{Kind: uiviewer.Close}},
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
		if got[0].Kind != tc.want.Kind || !imageNearly(got[0].Scale, tc.want.Scale) {
			t.Fatalf("click %q emitted %+v, want %+v", tc.label, got[0], tc.want)
		}
	}
}

func TestZoomReadoutShowsTheEffectiveZoomAndReturnsTo100(t *testing.T) {
	vm := imagePreviewModel()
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
	if len(got) != 1 || got[0].Kind != uiviewer.ZoomBy || !imageNearly(got[0].Scale, 2) {
		t.Fatalf("readout click emitted %+v, want uiviewer.ZoomBy 2", got)
	}

	// The factor lands on 100%: half the base scale, doubled.
	session := NewSession(false)
	session.baseZoom = 0.5
	imageState := imageState{open: true, session: &session}
	applyImageState(&imageState, got[0])
	if vm := imageState.viewModel(); !imageNearly(vm.BaseZoom*vm.Zoom, 1) {
		t.Fatalf("effective zoom after the reset = %v, want 1", vm.BaseZoom*vm.Zoom)
	}
}

func TestZoomReadoutGuardsAZeroZoom(t *testing.T) {
	vm := imagePreviewModel()
	vm.BaseZoom, vm.Zoom = 0, 1
	tt, actions := renderPreview(t, vm)
	*actions = (*actions)[:0]
	if err := tt.Click(i18n.ImageResetZoom()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := *actions
	if len(got) != 1 || got[0].Kind != uiviewer.ZoomBy || !imageNearly(got[0].Scale, 1) {
		t.Fatalf("readout click with no base zoom emitted %+v, want the guarded uiviewer.ZoomBy 1", got)
	}
}

func TestPreviewKeepsEscapeAndDragGestures(t *testing.T) {
	tt, _, actions := renderLivePreview(t)

	*actions = (*actions)[:0]
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := *actions; len(got) != 1 || got[0].Kind != uiviewer.Close {
		t.Fatalf("Escape emitted %+v, want Close", got)
	}

	*actions = (*actions)[:0]
	tt.PressButton(ui.Point{X: 450, Y: 300}, 0, 1)
	tt.MoveTo(ui.Point{X: 470, Y: 320})
	tt.ReleaseButton(ui.Point{X: 470, Y: 320}, 0)
	tt.Frame()
	got := *actions
	want := []uiviewer.ActionKind{uiviewer.BeginDrag, uiviewer.PanBy, uiviewer.BeginDrag, uiviewer.EndDrag}
	if len(got) != len(want) {
		t.Fatalf("drag emitted %+v, want %v", got, want)
	}
	for i, kind := range want {
		if got[i].Kind != kind {
			t.Fatalf("drag action %d = %v, want %v in %+v", i, got[i].Kind, kind, got)
		}
	}
	if !imageNearly(got[1].DX, 20) || !imageNearly(got[1].DY, 20) {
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
		tt, _ := renderPreviewMode(t, imagePreviewModel(), testWindowW, testWindowH, dark)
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
		vm    ImageViewModel
		spent string
		live  string
	}{
		{"min", ImageViewModel{Open: true, Zoom: viewport.MinZoom, BaseZoom: 1}, i18n.ImageZoomOut(), i18n.ImageZoomIn()},
		{"max", ImageViewModel{Open: true, Zoom: viewport.MaxZoom, BaseZoom: 1}, i18n.ImageZoomIn(), i18n.ImageZoomOut()},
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
	tt, _ := renderPreview(t, imagePreviewModel())
	readout := findControl(t, tt, i18n.ImageResetZoom())
	if !imageNearly(readout.W, 40) {
		t.Fatalf("lightbox readout slot = %v, want the page's 40", readout.W)
	}
}
