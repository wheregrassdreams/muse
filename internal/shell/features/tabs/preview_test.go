package tabs

import (
	"testing"

	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func TestRenderFramesThePageInTheMat(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: CardWidth, H: CardHeight}
	sample := sampleFor(267, 212, testInk)
	vm := PeekViewModel{Visible: true, At: at, Alpha: 1, Scale: 1, Sample: &sample}
	tt := cardImage(t, vm, 400, 300)
	img := tt.Image()

	// The mat is the near-black mount; the page is the snapshot's own pixels.
	if got := img.RGBAAt(21, 140); got != testMat {
		t.Fatalf("mat pixel = %v, want %v", got, testMat)
	}
	if got := img.RGBAAt(40, 140); got != testInk {
		t.Fatalf("page pixel = %v, want the sample's %v", got, testInk)
	}
	// The page rectangle keeps the mat's hairline and inset away from the box.
	innerX := int(at.X) + int(MatHairline+MatInset)
	if got := img.RGBAAt(innerX-2, 140); got != testMat {
		t.Fatalf("the mat's inset is too thin: pixel %v at x=%d", got, innerX-2)
	}
	if got := img.RGBAAt(innerX+2, 140); got != testInk {
		t.Fatalf("the page does not start inside the mat: pixel %v at x=%d", got, innerX+2)
	}
	// Nothing is drawn outside the card: the window's own background shows.
	if got := img.RGBAAt(10, 10); got == testMat || got == testInk || got == testPaper {
		t.Fatalf("pixel outside the card = %v, want the window's background", got)
	}

	// A light and a dark card keep the same mat and their own paper.
	darkVM := vm
	darkVM.Dark = true
	darkTT := cardImage(t, darkVM, 400, 300)
	if got := darkTT.Image().RGBAAt(21, 140); got != testMat {
		t.Fatalf("dark mat pixel = %v, want %v", got, testMat)
	}
}

func TestRenderPlaceholderWithoutAPage(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: CardWidth, H: CardHeight}
	vm := PeekViewModel{Visible: true, At: at, Alpha: 1, Scale: 1}
	tt := cardImage(t, vm, 400, 300)
	img := tt.Image()

	// The sheet is the theme's paper...
	if got := img.RGBAAt(150, 150); got != testPaper {
		t.Fatalf("placeholder paper = %v, want %v", got, testPaper)
	}
	// ...with the first line's quiet bars on the page's column.
	innerX := int(at.X) + int(MatHairline+MatInset)
	innerY := int(at.Y) + int(MatHairline+MatInset)
	if got := img.RGBAAt(innerX+30, innerY+24); got == testPaper {
		t.Fatalf("the placeholder drew no bars: pixel %v", got)
	}

	// An invisible model draws nothing at all.
	hidden := vm
	hidden.Visible = false
	blank := cardImage(t, hidden, 400, 300).Image()
	for _, at := range []ui.Point{{X: 21, Y: 140}, {X: 40, Y: 140}, {X: 150, Y: 150}} {
		if got := blank.RGBAAt(int(at.X), int(at.Y)); got == testMat || got == testInk || got == testPaper {
			t.Fatalf("an invisible card drew %v at %v", got, at)
		}
	}
}

func TestRenderIsInert(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: CardWidth, H: CardHeight}
	sample := sampleFor(267, 212, testInk)
	vm := PeekViewModel{Visible: true, At: at, Alpha: 1, Scale: 1, Sample: &sample}
	scroll := ui.NewScrollState()
	clicks := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			ui.ScrollView().TrackScroll(scroll).Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
				ui.Box().Style(sty.Height(2000), sty.Background(theme.Paper(false)))
			})
			// Under the card: a click here must never be reached.
			ui.Box().Style(sty.Position(sty.Absolute), sty.Left(at.X), sty.Top(at.Y), sty.Width(at.W), sty.Height(at.H)).
				OnClick(func() { clicks++ })
			// Beside the card: input still works there.
			ui.Box().Style(sty.Position(sty.Absolute), sty.Left(450), sty.Top(300), sty.Width(100), sty.Height(40)).
				OnClick(func() { clicks++ })
			RenderPeek(vm)
		})
	}, 600, 400)
	tt.Frame()
	before := tt.Image()

	tt.Scroll(ui.Point{X: at.X + at.W/2, Y: at.Y + at.H/2}, 0, 120)
	tt.Frame()
	if scroll.Y() != 0 {
		t.Fatalf("a wheel over the card scrolled the page under it to %.1f", scroll.Y())
	}
	tt.ClickAt(ui.Point{X: at.X + at.W/2, Y: at.Y + at.H/2})
	if clicks != 0 {
		t.Fatalf("a click over the card reached %d things under it", clicks)
	}
	after := tt.Image()
	for y := int(at.Y); y < int(at.Y+at.H); y++ {
		for x := int(at.X); x < int(at.X+at.W); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				t.Fatalf("the card moved after a wheel over it at (%d,%d)", x, y)
			}
		}
	}

	// Input elsewhere still works: the card is a local shield, not a modal one.
	tt.ClickAt(ui.Point{X: 470, Y: 320})
	if clicks != 1 {
		t.Fatalf("a click beside the card reached %d targets, want 1", clicks)
	}
	tt.Scroll(ui.Point{X: 100, Y: 380}, 0, 120)
	tt.Frame()
	if scroll.Y() <= 0 {
		t.Fatal("a wheel beside the card did not scroll the page")
	}
}

func TestRenderPictureCard(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: CardWidth, H: CardHeight}
	picture := Picture{
		Path: "photo.jpg", Width: 320, Height: 200,
		Bitmap: solidCanvas(64, 32, testInk).Bitmap(),
	}
	vm := PeekViewModel{Visible: true, At: at, Alpha: 1, Scale: 1, Picture: picture}
	tt := cardImage(t, vm, 400, 300)
	img := tt.Image()

	if got := img.RGBAAt(21, 140); got != testMat {
		t.Fatalf("picture card mat = %v, want %v", got, testMat)
	}
	// The picture is fitted and centred in the sheet above the caption band.
	if got := img.RGBAAt(150, 110); got != testInk {
		t.Fatalf("picture pixel = %v, want the picture's ink %v", got, testInk)
	}
	if !tt.HasText("320 × 200 · JPG") {
		t.Fatalf("picture caption missing; texts: %v", tt.Texts())
	}

	// A still-loading picture draws the sheet and the caption, never the page
	// placeholder's bars.
	loading := vm
	loading.Picture = Picture{Path: "photo.jpg", Width: 320, Height: 200, Loading: true}
	loadingTT := cardImage(t, loading, 400, 300)
	if !loadingTT.HasText("320 × 200 · JPG") {
		t.Fatalf("loading picture caption missing; texts: %v", loadingTT.Texts())
	}
	if got := loadingTT.Image().RGBAAt(150, 150); got != testPaper {
		t.Fatalf("loading picture sheet = %v, want paper %v", got, testPaper)
	}
}
