package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	media "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/media"
)

func TestImageResizeReferenceMarkdownIsUndoableAndDoesNotWriteImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample file.png")
	var encoded bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 120, 60))
	img.Set(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	src := "![nested [alt]][pic]\n\n[pic]: sample%20file.png \"a title\"\n"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	h.frame()
	var obj *object
	for _, l := range h.e.leaves {
		if l.view == nil {
			continue
		}
		for _, pc := range l.view.disp.pieces {
			if pc.obj != nil && pc.obj.imageSource.Syntax == media.ImageSyntaxMarkdown {
				obj = pc.obj
				break
			}
		}
	}
	if obj == nil {
		t.Fatalf("reference image was not parsed as an image: %#v", h.e.leaves)
	}
	if obj.imageDest != "sample%20file.png" || obj.imageTitle != "a title" || !strings.Contains(obj.alt, "alt") {
		t.Fatalf("parsed image metadata: dest=%q alt=%q title=%q", obj.imageDest, obj.alt, obj.imageTitle)
	}
	if obj.imagePath != path {
		t.Fatalf("resolved preview path = %q, want %q", obj.imagePath, path)
	}

	hit := imageHit{obj: obj}
	h.e.resizeImageSource(hit, 180)
	if !strings.Contains(h.e.Source(), `![nested [alt]|180][pic]`) || !strings.Contains(h.e.Source(), `[pic]: sample%20file.png "a title"`) {
		t.Fatalf("resized source did not preserve Markdown reference and title: %q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("undo did not restore original image reference: %q", h.e.Source())
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("resize changed image bytes: err=%v", err)
	}
}

func TestWikiImageResizeUsesWidthPipeAndUndo(t *testing.T) {
	const src = "![[assets/foo.png]]"
	e := New(src, Options{FontSize: 16})
	e.lk.size = 16
	e.lk.lh = 1.7
	e.layoutIfNeeded()
	var obj *object
	for _, l := range e.leaves {
		if l.view != nil {
			for _, pc := range l.view.disp.pieces {
				if pc.obj != nil && pc.obj.imageSource.Syntax == media.ImageSyntaxWiki {
					obj = pc.obj
				}
			}
		}
	}
	if obj == nil {
		t.Fatal("wiki image has no drawable object")
	}
	e.resizeImageSource(imageHit{obj: obj}, 240)
	if e.Source() != "![[assets/foo.png|240]]" {
		t.Fatalf("resized wiki source %q", e.Source())
	}
	if !e.Undo() || e.Source() != src {
		t.Fatalf("undo left wiki width: %q", e.Source())
	}
}

func TestImageHoverDragCancelCommitAndUndo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "live.png")
	img := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			img.Set(x, y, color.RGBA{R: uint8(40 + x), G: uint8(80 + y), B: 200, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	originalBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := `![live](live.png)`
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("paint did not publish the image hit region")
	}
	base := append([]byte(nil), h.tt.Image().Pix...)
	hit := h.e.imageHits[0]
	h.tt.Move(hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2)
	h.frame()
	if bytes.Equal(base, h.tt.Image().Pix) {
		t.Fatal("hover did not draw image preview/source controls")
	}
	if capture := os.Getenv("TARN_IMAGE_HOVER_CAPTURE"); capture != "" {
		f, err := os.Create(capture)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, h.tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	hit = h.e.imageHits[0]
	grip := media.GripRect(hit.box, h.e.lk.size)
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	startWidth := hit.obj.w
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x, Y: y})
	h.e.input(ui.InputEvent{Kind: ui.InputPointerMove, Button: 0, X: x + 40, Y: y + 20})
	h.frame()
	if h.e.Source() != src {
		t.Fatalf("source changed before pointer release: %q", h.e.Source())
	}
	if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj.w <= startWidth {
		t.Fatalf("drag did not resize the live layout: start %.1f hits %+v", startWidth, h.e.imageHits)
	}
	h.e.input(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape})
	h.frame()
	if h.e.Source() != src || h.e.imageHits[0].obj.w != startWidth {
		t.Fatal("cancel did not restore the original image view")
	}
	hit = h.e.imageHits[0]
	grip = media.GripRect(hit.box, h.e.lk.size)
	x, y = grip.X+grip.W/2, grip.Y+grip.H/2
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x, Y: y})
	h.e.input(ui.InputEvent{Kind: ui.InputPointerMove, Button: 0, X: x + 40, Y: y + 20})
	h.frame()
	wantWidth := h.e.imageDrag.gesture.PreviewWidth()
	h.e.input(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: x + 40, Y: y + 20})
	h.frame()
	if !strings.Contains(h.e.Source(), "|"+strconv.Itoa(int(wantWidth))+"](live.png)") {
		t.Fatalf("release did not persist Markdown width: %q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("resize was not one undo step: %q", h.e.Source())
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, originalBytes) {
		t.Fatalf("drag resize changed source image bytes: err=%v", err)
	}
}

func TestImageResizePreservesImplicitReferenceLookup(t *testing.T) {
	for _, embed := range []string{"![photo][]", "![photo]"} {
		src := embed + "\n\n[photo]: absent.png \"caption\"\n"
		h := newHarness(t, src)
		if len(h.e.imageHits) == 0 {
			t.Fatalf("no image parsed for %q", embed)
		}
		h.e.resizeImageSource(h.e.imageHits[0], 220)
		h.frame()
		if !strings.Contains(h.e.Source(), "![photo|220][photo]") {
			t.Fatalf("reference lookup changed: %q", h.e.Source())
		}
		if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj.imageDest != "absent.png" {
			t.Fatal("resized reference no longer resolves")
		}
		if !h.e.Undo() || h.e.Source() != src {
			t.Fatal("resize undo failed")
		}
	}
}

func TestAPictureBodyPressSelectsAndDoubleClickPreviews(t *testing.T) {
	dir := t.TempDir()
	var got string
	src := "before\n\n![sample](sample%20file.png)\n"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	opts.OnImagePreview = func(path string) { got = path }
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("no rendered image region")
	}
	hit := h.e.imageHits[0]
	x, y := hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2
	// The picture is the block's face, so a body press picks the block. The
	// resolved path is still one deliberate double-click away.
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y})
	if got != "" {
		t.Fatalf("a body press opened the preview %q instead of selecting", got)
	}
	if !h.e.blockSelected(hit.leaf) {
		t.Fatal("a body press did not select the picture block")
	}
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 2, X: x, Y: y})
	if got != filepath.Join(dir, "sample file.png") {
		t.Fatalf("preview callback got %q", got)
	}
	if h.e.Source() != src {
		t.Fatal("opening preview changed Markdown source")
	}
}

func TestStandaloneImageAlignmentSurvivesSourceReveal(t *testing.T) {
	for _, tc := range []struct {
		name       string
		left       bool
		wantCenter bool
	}{
		{name: "centered", wantCenter: true},
		{name: "left aligned", left: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "sample.png")
			var encoded bytes.Buffer
			bitmap := image.NewRGBA(image.Rect(0, 0, 120, 60))
			for y := 0; y < 60; y++ {
				for x := 0; x < 120; x++ {
					bitmap.Set(x, y, color.RGBA{R: 80, G: 130, B: 190, A: 255})
				}
			}
			if err := png.Encode(&encoded, bitmap); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, encoded.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, "![sample](missing.png)")
			opts := h.e.Options()
			opts.BaseDir = dir
			h.e.SetOptions(opts)
			h.e.SetSource("![sample](sample.png)")
			h.frame()
			h.frame()
			if len(h.e.imageHits) == 0 {
				t.Fatal("standalone image has no hit box")
			}
			hit := h.e.imageHits[0]
			if tc.left {
				// The UI no longer offers left alignment: drive the kept branch
				// directly so a future block-level layout still has coverage.
				h.e.toggleImageAlignment(hit)
				h.frame()
				hit = h.e.imageHits[0]
			}
			before, ok := standaloneImageX(hit.leaf)
			if !ok {
				t.Fatal("image object has no layout rectangle")
			}
			h.e.toggleSource(hit.leaf)
			h.frame()
			h.tt.Advance(400 * time.Millisecond)
			h.frame()
			hit = h.e.imageHits[0]
			h.shot("standalone-image-source-" + strings.ReplaceAll(tc.name, " ", "-"))
			// The block's Markdown is on the slot's first line and the
			// picture is scaled into the rest (see picture_source_test.go).
			// The picture is centred in the slot while it is entered, as it
			// is when it is drawn alone; its alignment is presentation state
			// that the close below puts back exactly.
			if _, slot, _, ok := h.e.pictureGeometry(hit.leaf); !ok {
				t.Fatal("the entered picture has no slot")
			} else if got, want := hit.box.X+hit.box.W/2, slot.X+slot.W/2; math.Abs(float64(got-want)) > 2 {
				t.Fatalf("%s entered picture is centred at %.1f, its slot at %.1f", tc.name, got, want)
			}
			if tc.wantCenter && before < h.e.colW/3 {
				t.Fatalf("centered image was not placed near the center: x=%.1f column=%.1f", before, h.e.colW)
			}
			if !tc.wantCenter && before > h.e.colW/4 {
				t.Fatalf("left-aligned image was not placed near the left edge: x=%.1f column=%.1f", before, h.e.colW)
			}
			if got := hit.obj.alignCenter; got != tc.wantCenter {
				t.Fatalf("alignment mode = %v, want centered=%v; source=%d alignments=%v", got, tc.wantCenter, hit.obj.imageSource.From, h.e.imageAlignments)
			}
			h.e.toggleSource(hit.leaf)
			h.frame()
			h.tt.Advance(400 * time.Millisecond)
			h.frame()
			hit = h.e.imageHits[0]
			collapsed, ok := standaloneImageX(hit.leaf)
			if !ok || collapsed != before {
				t.Fatalf("source collapse moved image horizontally: before %.1f after %.1f (ok=%v)", before, collapsed, ok)
			}
			h.tt.Move(hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2)
			h.frame()
			h.shot("standalone-image-controls-" + strings.ReplaceAll(tc.name, " ", "-"))
		})
	}
}

func standaloneImageX(l *leaf) (float32, bool) {
	if l == nil || l.view == nil || l.view.layout == nil {
		return 0, false
	}
	for _, obj := range l.view.layout.Objects() {
		return obj.Rect.X, true
	}
	return 0, false
}

func TestStandaloneImageIsCenteredAndHasRoundedCorners(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "corner.png")
	var encoded bytes.Buffer
	bitmap := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			bitmap.Set(x, y, color.RGBA{R: 235, G: 40, B: 40, A: 255})
		}
	}
	if err := png.Encode(&encoded, bitmap); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, "![corner](corner.png)")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	h.e.SetSource("![corner](corner.png)")
	h.frame()
	deadline := time.Now().Add(5 * time.Second)
	for len(h.e.imageHits) == 0 || h.e.imageHits[0].obj.asset == nil || !h.e.imageHits[0].obj.asset.Loaded() {
		if time.Now().After(deadline) {
			t.Fatal("image did not finish loading")
		}
		time.Sleep(5 * time.Millisecond)
		h.frame()
	}
	h.frame()
	hit := h.e.imageHits[0]
	wantX := h.e.colX + (h.e.colW-hit.box.W)/2
	if math.Abs(float64(hit.box.X-wantX)) > 1 {
		t.Fatalf("standalone image x = %.1f, want centered at %.1f (column %.1f, image %.1f)", hit.box.X, wantX, h.e.colW, hit.box.W)
	}

	img := h.tt.Image()
	r, g, b, _ := img.RGBAAt(int(hit.box.X), int(hit.box.Y)).RGBA()
	plain := color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
	if plain.R > 200 && plain.G < 80 && plain.B < 80 {
		t.Fatalf("image corner pixel is still the image color %v; corners are not rounded", plain)
	}
	r, g, b, _ = img.RGBAAt(int(hit.box.X+hit.box.W/2), int(hit.box.Y+1)).RGBA()
	top := color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
	if top.R < 180 || top.G > 100 || top.B > 100 {
		t.Fatalf("image top edge pixel = %v, want the image color", top)
	}
	h.shot("standalone-image-rounded")
}
