package media

import (
	"bytes"
	"encoding/base64"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/markdown/images"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
	"testing"
	"time"
)

// dataURLPNG builds an embedded PNG whose pixels vary per call, so this test's
// source never collides with another load in the package-level image loader.
func dataURLPNG(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	tint := uint8(time.Now().UnixNano())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x) + tint, G: uint8(y) + tint, B: tint, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// imageWidth returns the decoded pixel width of a still asset.
func imageWidth(t *testing.T, asset *images.Asset) int {
	t.Helper()
	if asset == nil {
		t.Fatal("nil asset")
	}
	asset.Advance(time.Now())
	frame := asset.CurrentFrame()
	if frame == nil {
		t.Fatal("asset has no decoded frame")
	}
	return frame.Bounds().Dx()
}

// TestDataImageAssetsDoesNotRetainSettleReusedPixels is the data-URL half of
// the lazy-width adoption fix: a width change inside the loader's settle window
// is answered with the previous width's pixels, and the registry must not
// memorize them as the new width's decode. Otherwise the relayout triggered by
// the settled decode's onSize keeps painting the old-width bitmap. The settled
// asset must be what a later relayout receives.
//
// The loader uses its production settle window (140 ms) here because the
// registry calls the package-level loader; the width change is requested
// directly after the first decode's completion callback.
func TestDataImageAssetsDoesNotRetainSettleReusedPixels(t *testing.T) {
	src := dataURLPNG(t, 400, 200)
	registry := &DataImageAssets{}
	signal := func(ch chan struct{}) func() {
		return func() {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}

	firstDone := make(chan struct{}, 1)
	oldWidth := registry.Load(src, images.LoadOptions{TargetWidth: 256}, nil, signal(firstDone))
	if !oldWidth.Loaded() {
		select {
		case <-firstDone:
		case <-time.After(5 * time.Second):
			t.Fatal("the first data URL decode timed out")
		}
	}
	if got := imageWidth(t, oldWidth); got != images.DisplayWidthBucket(256) {
		t.Fatalf("first decode is %d px wide, want %d", got, images.DisplayWidthBucket(256))
	}

	var mu sync.Mutex
	var events []string
	sizeDone := make(chan struct{}, 1)
	loadDone := make(chan struct{}, 1)
	reused := registry.Load(src, images.LoadOptions{TargetWidth: 512},
		func() {
			mu.Lock()
			events = append(events, "size")
			mu.Unlock()
			signal(sizeDone)()
		},
		func() {
			mu.Lock()
			events = append(events, "load")
			mu.Unlock()
			signal(loadDone)()
		})
	if reused != oldWidth {
		t.Fatal("the width change inside the settle window did not reuse the old-width asset")
	}
	wait := func(ch chan struct{}, what string) {
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s never fired", what)
		}
	}
	wait(sizeDone, "the settled decode's size callback")
	wait(loadDone, "the settled decode's load callback")
	mu.Lock()
	gotEvents := append([]string(nil), events...)
	mu.Unlock()
	if len(gotEvents) != 2 || gotEvents[0] != "size" || gotEvents[1] != "load" {
		t.Fatalf("settled callbacks ran %v, want [size load]", gotEvents)
	}

	// The relayout that follows the settled decode asks for the new width
	// again. It must not receive the reused old-width asset.
	later := registry.Load(src, images.LoadOptions{TargetWidth: 512}, nil, nil)
	if later == oldWidth {
		t.Fatal("the registry served the reused old-width asset for the settled width")
	}
	if got := imageWidth(t, later); got != 400 {
		t.Fatalf("later relayout got a %d px wide decode, want the settled 400 px (source limited)", got)
	}
	if again := registry.Load(src, images.LoadOptions{TargetWidth: 512}, nil, nil); again != later {
		t.Fatal("the settled asset was not retained for the new width")
	}
	if got := imageWidth(t, oldWidth); got != images.DisplayWidthBucket(256) {
		t.Fatalf("the reused asset changed width to %d", got)
	}
}

func TestDiagramScrollOffsetsStayWithinContentBounds(t *testing.T) {
	if got := DiagramPanOffset(50, 10, -10, 100); got != 70 {
		t.Fatalf("pan offset = %v, want 70", got)
	}
	if got := DiagramScrollOffset(95, 20, 100); got != 100 {
		t.Fatalf("scroll offset = %v, want 100", got)
	}
	if got := DiagramScrollOffset(5, -20, 100); got != 0 {
		t.Fatalf("reverse scroll offset = %v, want 0", got)
	}
}

func TestDiagramScrollbarPressAndDragMapTrackToContent(t *testing.T) {
	if got := DiagramBarPressOffset(30, 30, 10, 100, 20, 30, 200, true); got != 30 {
		t.Fatalf("press on thumb offset = %v, want unchanged 30", got)
	}
	if got := DiagramBarPressOffset(30, 90, 10, 100, 20, 30, 200, false); math.Abs(float64(got-185.71428)) > .001 {
		t.Fatalf("track press offset = %v, want centered position 185.71428", got)
	}
	if got := DiagramBarDragOffset(0, 10, 50, 200, 100, 30); math.Abs(float64(got-114.28571)) > .001 {
		t.Fatalf("drag offset = %v, want 114.28571", got)
	}
	if got := DiagramBarDragOffset(10, 0, 10, 200, 20, 20); got != 0 {
		t.Fatalf("zero-travel track offset = %v, want 0", got)
	}
}

type resizeHost struct {
	source      string
	from, to    int
	replacement string
}

func (h *resizeHost) Source() string { return h.source }

func (h *resizeHost) CommitImageResize(from, to int, replacement string) {
	h.from, h.to, h.replacement = from, to, replacement
}

func TestResizeImageSourcePreservesMarkdownReferenceLookup(t *testing.T) {
	for _, tc := range []struct {
		name, source, image string
		widthFrom, widthTo  int
		want                string
	}{
		{name: "shortcut", source: "![photo]\n\n[photo]: photo.png", image: "![photo]", want: "![photo|220][photo]"},
		{name: "collapsed", source: "![photo][]\n\n[photo]: photo.png", image: "![photo][]", want: "![photo|220][photo]"},
		{name: "nested alt", source: "![nested [alt]][pic]\n\n[pic]: photo.png", image: "![nested [alt]][pic]", want: "![nested [alt]|220][pic]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from := 0
			to := len(tc.image)
			wf, wt := AltWidthRange(tc.source, from, to)
			host := &resizeHost{source: tc.source}
			if !ResizeImageSource(host, ImageSource{From: from, To: to, WidthFrom: wf, WidthTo: wt, Syntax: ImageSyntaxMarkdown}, 220, 0, 0) {
				t.Fatal("resize was rejected")
			}
			if got := host.source[:host.from] + host.replacement + host.source[host.to:]; got != tc.want+tc.source[to:] {
				t.Fatalf("resized source %q, want prefix %q", got, tc.want+tc.source[to:])
			}
		})
	}
}

func TestResizeImageSourcePreservesHTMLAttributesAndHeightRatio(t *testing.T) {
	source := `<img data-width="x" src="x.png" width='40' height="20" />`
	host := &resizeHost{source: source}
	if !ResizeImageSource(host, ImageSource{From: 0, To: len(source), Syntax: ImageSyntaxHTML}, 200, 120, 60) {
		t.Fatal("resize was rejected")
	}
	if got, want := host.replacement, `<img data-width="x" src="x.png" width='200' height="100" />`; got != want {
		t.Fatalf("HTML resize %q, want %q", got, want)
	}
}

func TestImageAlignmentStateShiftsAndDropsEditedOffsets(t *testing.T) {
	var state ImageAlignmentState
	if !state.Centered(10) {
		t.Fatal("unset alignment should default to centered")
	}
	if state.Toggle(10) {
		t.Fatal("first toggle should left-align")
	}
	state.Toggle(30)
	state.Shift(8, 12, 8)
	if !state.Centered(10) {
		t.Fatal("edited image alignment should reset to default")
	}
	if state.Centered(34) {
		t.Fatal("later image offset was not shifted")
	}
}

func TestImageResizeGestureClampsPreviewWidth(t *testing.T) {
	gesture := NewImageResizeGesture(10, 20, 80)
	if got := gesture.Drag(-1000, -1000); got != 40 {
		t.Fatalf("width %v, want clamp 40", got)
	}
	if got := gesture.Drag(30, 40); got != 100 {
		t.Fatalf("width %v, want 100", got)
	}
}

func TestGripRectSitsAtTheLowerRightCorner(t *testing.T) {
	box := ui.Rect{X: 20, Y: 30, W: 300, H: 180}
	grip := GripRect(box, 16)
	if grip.W != grip.H || grip.W < 22 {
		t.Fatalf("grip = %+v, want a square at least 22 DIP wide", grip)
	}
	if grip.X+grip.W != box.X+box.W || grip.Y+grip.H != box.Y+box.H {
		t.Fatalf("grip %+v does not end at the image's lower-right corner %+v", grip, box)
	}
}

func TestSetHTMLAttrsPreservesClosingForm(t *testing.T) {
	for _, tc := range []struct{ tag, want string }{
		{`<img src="x.png" alt="x">`, `<img src="x.png" alt="x" width="200">`},
		{`<img data-width="x" src="x.png" width='40' height="20" />`, `<img data-width="x" src="x.png" width='200' height="20" />`},
	} {
		got := setHTMLAttrs(tc.tag, htmlAttribute{name: "width", value: "200"})
		if got != tc.want {
			t.Errorf("setHTMLAttrs(%q)=%q, want %q", tc.tag, got, tc.want)
		}
	}
}

// recordingHost records the display width a picture was requested for and
// returns no asset, so NewImageObject stops at its placeholder. decodeWidth is
// the page's display width; zero leaves the decision to the picture's box.
type recordingHost struct {
	decodeWidth int
	targets     []int
}

func (h *recordingHost) ResolveImage(destination string) string { return destination }

func (h *recordingHost) DecodeWidth() int { return h.decodeWidth }

func (h *recordingHost) LoadImage(_ string, _ bool, targetWidth int) *images.Asset {
	h.targets = append(h.targets, targetWidth)
	return nil
}

// TestImageTargetWidthFollowsTheDisplayBox: the decoder is asked for the box's
// own device pixels rounded up to the canonical ladder bucket, not the source's
// 4096 and never below the box. There is no 720-DIP cap any more: the page's
// widest column is 820 DIP, so a picture in it decodes the 1728 bucket at 2x
// (1640 drawn), where the old cap decoded 1440 and drew them stretched over
// 1640, about 11% soft. A page that knows its own column still passes it (see
// TestNewImageObjectDecodesForThePagesDisplayWidth).
func TestImageTargetWidthFollowsTheDisplayBox(t *testing.T) {
	cases := []struct {
		width float32
		want  int
	}{
		{0, 0},
		{200, 480},   // 400 device pixels -> the next bucket, never below it
		{700, 1440},  // 1400 -> 1440
		{820, 1792},  // 1640 -> 1792
		{2000, 4096}, // 4000 -> 4096
	}
	for _, tc := range cases {
		if got := ImageTargetWidth(tc.width); got != tc.want {
			t.Errorf("ImageTargetWidth(%v) = %d, want %d", tc.width, got, tc.want)
		}
	}
}

// TestNewImageObjectDecodesForThePagesDisplayWidth: the decode target is a
// property of the page, not of this frame's column. A column that narrows with
// the pane (690 -> 660 DIP, a different 64-pixel cache bucket at the old
// contract) asks for the same pixels, which is what stops the picture blinking
// through its skeleton on resize. A different page maximum is a different
// target, so the contract still follows the page.
func TestNewImageObjectDecodesForThePagesDisplayWidth(t *testing.T) {
	const mainTarget = 1440 // ImageTargetWidth(696), the production page column
	host := &recordingHost{decodeWidth: mainTarget}
	NewImageObject(host, "photo.jpg", "", 690, 16, true)
	NewImageObject(host, "photo.jpg", "", 660, 16, true)
	if len(host.targets) != 2 || host.targets[0] != mainTarget || host.targets[1] != host.targets[0] {
		t.Fatalf("loads=%v, want the page's %d device pixels both times", host.targets, mainTarget)
	}

	// A data URL is registered by target width, so passing the page's constant
	// also stops one registry entry per column width.
	host = &recordingHost{decodeWidth: mainTarget}
	NewImageObject(host, "data:image/png;base64,AAAA", "", 300, 16, false)
	NewImageObject(host, "data:image/png;base64,AAAA", "", 690, 16, true)
	if len(host.targets) != 2 || host.targets[0] != mainTarget || host.targets[1] != host.targets[0] {
		t.Fatalf("data URL loads=%v, want the page's %d both times", host.targets, mainTarget)
	}

	host = &recordingHost{decodeWidth: ImageTargetWidth(600)}
	NewImageObject(host, "photo.jpg", "", 600, 16, true)
	if len(host.targets) != 1 || host.targets[0] != 1280 {
		t.Fatalf("narrow page loads=%v, want one request at the 1280 bucket", host.targets)
	}

	// The default 820-DIP page asks for the bucket above its 1640 device
	// pixels (1792), never below it. The old 720-DIP cap would have asked for
	// 1440 and drawn them stretched over 1640, which is the softness this
	// contract removes.
	host = &recordingHost{decodeWidth: ImageTargetWidth(820)}
	NewImageObject(host, "photo.jpg", "", 820, 16, true)
	if len(host.targets) != 1 || host.targets[0] != 1792 {
		t.Fatalf("820-DIP page loads=%v, want one request at the 1792 bucket", host.targets)
	}
}

// TestNewImageObjectFallsBackToTheColumnsDisplayWidth: a host with no
// page-wide width (zero) keeps the picture's own box as the target, so
// surfaces that do not lay out a page are unchanged.
func TestNewImageObjectFallsBackToTheColumnsDisplayWidth(t *testing.T) {
	host := &recordingHost{}
	NewImageObject(host, "photo.jpg", "", 700, 16, true)
	if len(host.targets) != 1 || host.targets[0] != 1440 {
		t.Fatalf("loads=%v, want one request at the 1440 bucket", host.targets)
	}
}

func TestMathVisualBuildsFromNeutralRaster(t *testing.T) {
	raster, ok := texmath.TypesetCached(`\alpha + x`, 16, false)
	if !ok || raster == nil {
		t.Fatal("formula did not typeset")
	}
	light := MathVisualFor(raster, false, "")
	dark := MathVisualFor(raster, true, "")
	if light == nil || light.Bitmap() == nil || dark == nil || dark.Bitmap() == nil {
		t.Fatal("component math renderer did not create toolkit bitmaps")
	}
	if light == dark {
		t.Fatal("light and dark formula visuals shared a theme-specific bitmap")
	}
}

func TestVirtualImageRowsEnterMoveAndLeave(t *testing.T) {
	var rows VirtualImageRows
	if rows.Enter(42, 1, 1) {
		t.Fatal("one visual row should not create a virtual caret")
	}
	if !rows.Enter(42, 4, -1) {
		t.Fatal("movement entering from below should activate the image")
	}
	state, ok := rows.State()
	if !ok || state != (VirtualImageRow{LineStart: 42, Row: 3}) {
		t.Fatalf("entered state = %+v, active=%v", state, ok)
	}
	if !rows.Move(-1, 4) {
		t.Fatal("movement within the image should be consumed")
	}
	state, _ = rows.State()
	if state.Row != 2 {
		t.Fatalf("moved state = %+v, want row 2", state)
	}
	for i := 0; i < 3; i++ {
		rows.Move(-1, 4)
	}
	if rows.Move(-1, 4) {
		t.Fatal("movement past the image edge should fall through")
	}
	if _, ok := rows.State(); ok {
		t.Fatal("crossing the edge should clear the virtual caret")
	}
}

func TestVirtualImageRowsCaretYClampsState(t *testing.T) {
	rows := VirtualImageRows{state: &VirtualImageRow{LineStart: 9, Row: 10}}
	row, offset, height, ok := rows.CaretY(3, 18)
	if !ok || row != 2 || offset != 36 || height != 18 {
		t.Fatalf("caret projection = (%d, %v, %v, %v)", row, offset, height, ok)
	}
}
