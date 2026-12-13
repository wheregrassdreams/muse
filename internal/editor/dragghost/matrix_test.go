package dragghost_test

import (
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/editor/dragghost"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
)

// TestTheGhostMatrix is the ghost framework's behavioural matrix: the kinds a
// drag can carry — a table block, a table band, a paragraph and an image —
// each at two scrolls and three sizes (fits the window, wider than it, taller
// than it). Every entry asserts the three rules the framework exists to keep:
//
//  1. the window rect is the pointer plus the grab, or the clamp the policy
//     allows — never a second scroll offset;
//  2. the bitmap still has content at its far end, so the frame's clips did
//     not crop it;
//  3. the same kind and size at scroll 0 and 200 differ only in the pointer's
//     document y: the placed rect is identical, so neither the placement nor
//     the bitmap drifts a second time.
//
// It lives here, in the framework, so a new kind or a new policy is judged by
// the same matrix. docs/ghost-invariants.md points at it.
func TestTheGhostMatrix(t *testing.T) {
	const winW, winH = 900, 600
	view := ui.Rect{W: winW, H: winH}
	pointer := dragghost.WinPoint{X: 700, Y: 500}
	grab := dragghost.Point{X: 12, Y: 8}

	kinds := []struct {
		name string
		kind dragghost.BlockKind
	}{
		{"tableBlock", dragghost.TableBlock},
		{"tableBand", dragghost.TableBand},
		{"paragraph", dragghost.ParagraphBlock},
		{"image", dragghost.ImageBlock},
	}
	sizes := []struct {
		name string
		box  ui.Rect
	}{
		{"fits", ui.Rect{W: 400, H: 200}},
		{"wider", ui.Rect{W: 1200, H: 200}},
		{"taller", ui.Rect{W: 400, H: 900}},
	}

	for _, kind := range kinds {
		for _, size := range sizes {
			t.Run(kind.name+"/"+size.name, func(t *testing.T) {
				pol := dragghost.PolicyFor(kind.kind)
				carried := dragghost.Carried{Box: size.box}
				var atZero ui.Rect
				for i, scroll := range []float32{0, 200} {
					// The pointer arrives in document space; ToWin is the one
					// step that takes the scroll off. The window point is the
					// same at both scrolls, so the placed rect must be too.
					doc := dragghost.DocPoint{X: pointer.X, Y: pointer.Y + scroll}
					p := dragghost.ToWin(doc, scroll)
					rect := carried.Place(p, grab, view, pol)

					// 1. Pointer plus grab, or the policy's clamp thereof.
					wantX, wantY := p.X+grab.X, p.Y+grab.Y
					if pol.Clamp {
						wantX = min(max(wantX, pol.Inset), view.W-rect.W-pol.Inset)
						wantY = min(max(wantY, pol.Inset), view.H-rect.H-pol.Inset)
					}
					if math.Abs(float64(rect.X-wantX)) > .01 || math.Abs(float64(rect.Y-wantY)) > .01 {
						t.Fatalf("scroll %v: rect at %+v, want pointer %+v plus grab %+v (clamp %v)",
							scroll, rect, p, grab, pol.Clamp)
					}
					if pol.Overhang {
						// A table block and a band keep their own size and may
						// leave the window: the far pointer must take them past
						// one of its edges.
						if math.Abs(float64(rect.W-size.box.W)) > .01 || math.Abs(float64(rect.H-size.box.H)) > .01 {
							t.Fatalf("scroll %v: table ghost is %vx%v, want its own %vx%v",
								scroll, rect.W, rect.H, size.box.W, size.box.H)
						}
						if rect.X+rect.W <= view.W+.01 && rect.Y+rect.H <= view.H+.01 {
							t.Fatalf("scroll %v: table ghost %+v stays inside the %vx%v window: it may overflow",
								scroll, rect, view.W, view.H)
						}
					} else {
						// The capped kinds are never enlarged, never past the
						// window's share, and always inside the policy's inset.
						if rect.W > size.box.W+.01 || rect.H > size.box.H+.01 {
							t.Fatalf("scroll %v: ghost %vx%v enlarged the %vx%v box",
								scroll, rect.W, rect.H, size.box.W, size.box.H)
						}
						if rect.W > dragghost.ShareW*view.W+.01 || rect.H > dragghost.ShareH*view.H+.01 {
							t.Fatalf("scroll %v: ghost %vx%v is over the window's share", scroll, rect.W, rect.H)
						}
						if rect.X < pol.Inset-.01 || rect.X+rect.W > view.W-pol.Inset+.01 ||
							rect.Y < pol.Inset-.01 || rect.Y+rect.H > view.H-pol.Inset+.01 {
							t.Fatalf("scroll %v: ghost %+v leaves the window's %v DIP margin", scroll, rect, pol.Inset)
						}
					}

					// 2. The bitmap's far end still paints: the frame's clip
					// covers only the near quarter, so a factory that copied it
					// or cropped to it would leave the far corner blank.
					img := snapImage(t, size.box, rect.W, rect.H)
					if w, h := int(math.Ceil(float64(rect.W))), int(math.Ceil(float64(rect.H))); !dark(img, w-3, h-3) {
						t.Fatalf("scroll %v: the ghost bitmap %dx%d is blank at its far corner: a clip cropped it",
							scroll, w, h)
					}

					// 3. The scroll moved the pointer, not the ghost.
					if i == 0 {
						atZero = rect
					} else if rect != atZero {
						t.Fatalf("scroll 200: rect %+v, want scroll 0's %+v: the ghost drifted twice", rect, atZero)
					}
				}
			})
		}
	}
}

// TestToWinTakesTheScrollOffOnce pins the one conversion: a document point
// moves up the scroll, once.
func TestToWinTakesTheScrollOffOnce(t *testing.T) {
	got := dragghost.ToWin(dragghost.DocPoint{X: 40, Y: 300}, 200)
	if got != (dragghost.WinPoint{X: 40, Y: 100}) {
		t.Fatalf("ToWin = %+v, want {40 100}", got)
	}
}

// TestSnapScalesTheWholeBoxNotACrop pins the factory's other half: a raster
// smaller than the box is the whole box drawn at that scale, so every corner
// of the box is still somewhere in the bitmap. Each corner is a dark square.
func TestSnapScalesTheWholeBoxNotACrop(t *testing.T) {
	const boxW, boxH = 400, 300
	var corner = func(x, y float32) render.Overlay {
		return render.Overlay{
			Kind:   render.FillOverlay,
			Bounds: ui.Rect{X: x, Y: y, W: 20, H: 20},
			Color:  s.RGBA(0, 0, 0, 1),
		}
	}
	frame := render.Frame{InFront: []render.Overlay{
		corner(0, 0),
		corner(boxW-20, 0),
		corner(0, boxH-20),
		corner(boxW-20, boxH-20),
	}}
	const rasterW, rasterH = 200, 150
	img, w, h := drawSnap(t, frame, ui.Rect{W: boxW, H: boxH}, rasterW, rasterH)
	if w != rasterW || h != rasterH {
		t.Fatalf("bitmap is %dx%d, want %vx%v", w, h, rasterW, rasterH)
	}
	for _, pt := range [][2]int{{2, 2}, {w - 3, 2}, {2, h - 3}, {w - 3, h - 3}} {
		if !dark(img, pt[0], pt[1]) {
			t.Fatalf("the %dx%d bitmap is blank at %v: the box was cropped, not scaled", w, h, pt)
		}
	}
}

// snapImage draws the matrix's frame — one light ground and one dark square at
// the box's far corner, clipped to the near quarter as a scrolling slot would
// clip it — through Snap at the raster size, and returns the pixels.
func snapImage(t *testing.T, box ui.Rect, rasterW, rasterH float32) *image.RGBA {
	t.Helper()
	frame := render.Frame{
		Behind: []render.Overlay{{
			Kind:   render.FillOverlay,
			Bounds: ui.Rect{W: box.W, H: box.H},
			Color:  s.RGBA(240, 240, 240, 1),
		}},
		InFront: []render.Overlay{{
			Kind:   render.FillOverlay,
			Bounds: ui.Rect{X: box.W - 24, Y: box.H - 24, W: 24, H: 24},
			Color:  s.RGBA(0, 0, 0, 1),
			// The slot's crop: the far square falls outside it.
			Clip: ui.Rect{W: box.W * .25, H: box.H},
		}},
	}
	img, _, _ := drawSnap(t, frame, box, rasterW, rasterH)
	return img
}

// drawSnap rasteres frame through Snap and shows the bitmap at 1:1, so the
// test reads the canvas's own pixels rather than the window's.
func drawSnap(t *testing.T, frame render.Frame, box ui.Rect, rasterW, rasterH float32) (*image.RGBA, int, int) {
	t.Helper()
	const pad = 4
	w, h := int(math.Ceil(float64(rasterW))), int(math.Ceil(float64(rasterH)))
	var cv *ui.Canvas
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
			if cv == nil {
				cv = dragghost.Snap(p, frame, render.Resources{}, box, rasterW, rasterH)
			}
			if cv != nil {
				p.ImageRegion(cv.Bitmap(), ui.Rect{W: float32(w), H: float32(h)},
					ui.Rect{X: pad, Y: pad, W: float32(w), H: float32(h)}, ui.ImageOptions{})
			}
		})
	}, float32(w+2*pad), float32(h+2*pad))
	tester.SetScale(1)
	// The canvas the first frame drew is shown from the next one.
	tester.Frame()
	tester.Frame()
	return tester.Image(), w, h
}

// dark reports whether the pixel at x,y (inside the pad) is ink.
func dark(img *image.RGBA, x, y int) bool {
	const pad = 4
	c := img.RGBAAt(x+pad, y+pad)
	return int(c.R)+int(c.G)+int(c.B) < 3*160
}
