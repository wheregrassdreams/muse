package shell

import (
	"bytes"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/application/library"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	tabs "github.com/wheregrassdreams/tarn/internal/shell/features/tabstriplegacy"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/platform"
	vaultfilesapp "github.com/wheregrassdreams/tarn/vault/files"
	"github.com/wheregrassdreams/tarn/workspace"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTabCloseShots renders the strip at 2x before a tab closes, on the frame
// right after it, and once the strip has settled, in both appearances: the six
// frames the close motion is judged by. It is inert without TARN_TAB_SHOT_DIR,
// which keeps it out of every ordinary test run.
//
// The frames are the strip and the top of the card under it, so the joined
// style's bridge shows: in the frame after the close the leaving pill must not
// be painted as a chosen tab (a second sheet of paper glued to the page), and
// after the strip settles only the model's pills may show.
//
// A Style Lab build renders whichever tab style the lab saved; a normal build
// renders the shipped solid pill. The strip is drawn where the app draws it —
// above the card, so a joined pill bridges to the page.
func TestTabCloseShots(t *testing.T) {
	dir := os.Getenv("TARN_TAB_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_TAB_SHOT_DIR is unset; the close frames are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		width  = 1200
		height = 360
		scale  = 2
	)
	// The strip band and the first rows of the card: the close is judged by the
	// pill and by what the page under it does.
	band := image.Rect(0, 0, width*scale, 70*scale)
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		a, _ := windowTestApp(t, map[string]string{
			"Alpha.md": "# Alpha\n\nalpha-only-body\n",
			"Beta.md":  "# Beta\n\nbeta-only-body\n",
			"Gamma.md": "# Gamma\n\ngamma-only-body\n",
		})
		// The strip above the card, as the app ships it: the joined style needs
		// the page's own top edge to bridge to.
		a.panelState.tabsInside, a.panelState.flat = false, false
		tt := ui.NewTesterWith(a.View, width, height, ui.TesterOptions{Dark: dark})
		tt.SetScale(scale)
		tt.Frame()
		tt.Frame()

		shot := func(moment string) *image.RGBA {
			t.Helper()
			img := tt.Image()
			if img == nil {
				t.Fatalf("%s: the tester drew no image", moment)
			}
			r := band.Intersect(img.Bounds())
			out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
			f, err := os.Create(filepath.Join(dir, "tabs-close-"+appearance+"-"+moment+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, out); err != nil {
				t.Fatal(err)
			}
			return out
		}
		// countPills names each pill by its close label, which the editor never
		// draws: the note body repeats the tab's title, not that label. The
		// closed tab is counted too, so a ghost left in the strip shows up as
		// one pill more than the model holds.
		opened := []string{"Alpha", "Beta", "Gamma"}
		countPills := func() int {
			n := 0
			for _, title := range opened {
				if _, ok := tt.Find(i18n.CommonClose() + " " + title); ok {
					n++
				}
			}
			return n
		}

		shot("0-before")
		if n := len(a.workspace.state.Tabs); n != 3 {
			t.Fatalf("%s: %d tabs before the close, want 3", appearance, n)
		}
		// Close the chosen tab, which is the one that can leave a filled pill
		// standing where it was.
		a.closeTab(a.workspace.state.Tabs[len(a.workspace.state.Tabs)-1].ID)
		tt.Frame()
		shot("1-right-after")
		// The model already lost the tab; the strip is still running the exit.
		if n := len(a.workspace.state.Tabs); n != 2 {
			t.Fatalf("%s: the model holds %d tabs after the close, want 2", appearance, n)
		}

		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		settled := shot("2-settled")
		if got := countPills(); got != len(a.workspace.state.Tabs) {
			t.Fatalf("%s: the strip paints %d pills for %d tabs", appearance, got, len(a.workspace.state.Tabs))
		}
		tt.Frame()
		again := tt.Image()
		r := band.Intersect(again.Bounds())
		second := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(second, second.Bounds(), again, r.Min, draw.Src)
		if !bytes.Equal(settled.Pix, second.Pix) {
			t.Fatalf("%s: a second frame changed the settled strip", appearance)
		}
	}
}

// ---- Card rendering and pixel expectations ----

// The palette the pixel tests expect, spelled from theme.Paper and the mat's
// own fill. A miniature's page is paper; everything around it is the mat.
var (
	tabTestMat       = color.RGBA{11, 11, 12, 255}
	tabTestPaper     = color.RGBA{251, 251, 251, 255}
	tabTestDarkPaper = color.RGBA{32, 32, 32, 255}
)

// tabPreviewNote is long enough to fill the card several times and to have
// distinct words at the end of every line, so a wrong wrap shows up as a
// different right edge.
func tabPreviewNote() string {
	var b strings.Builder
	b.WriteString("# Alpha heading\n\n")
	for i := 0; i < 12; i++ {
		b.WriteString("the quick brown fox jumps over the lazy dog while the field keeps running ")
		b.WriteString("toward a distant fence where nobody waits and the wind carries every word\n\n")
	}
	b.WriteString("A closing paragraph that gives the crop something to end on.\n")
	return b.String()
}

type tabTestLine struct{ top, bottom, minX, maxX int }

// tabTestInkLines finds the rows that carry ink in a region and groups them
// into lines. Paper is the only non-ink colour in the page.
func tabTestInkLines(img *image.RGBA, x0, x1, y0, y1 int, paper color.RGBA) []tabTestLine {
	var lines []tabTestLine
	open := false
	for y := y0; y <= y1; y++ {
		minX, maxX := x1+1, x0-1
		for x := x0; x <= x1; x++ {
			if img.RGBAAt(x, y) != paper {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
		if maxX >= minX {
			if open {
				lines[len(lines)-1].bottom = y
				lines[len(lines)-1].minX = min(lines[len(lines)-1].minX, minX)
				lines[len(lines)-1].maxX = max(lines[len(lines)-1].maxX, maxX)
			} else {
				lines = append(lines, tabTestLine{top: y, bottom: y, minX: minX, maxX: maxX})
				open = true
			}
		} else {
			open = false
		}
	}
	return lines
}

// tabTestPageColumn is the page column the preview lays out: the editor's
// own reading measure, not a second miniature width.
const tabTestPageColumn float32 = 700

// tabTestPageEditor is the page the card snapshots: the real editor at the
// page's own type.
func tabTestPageEditor(src string) *editorui.Editor {
	return editorui.New(src, editorui.Options{
		FontSize: 16, LineHeight: 1.62,
		MaxWidth: tabTestPageColumn, PadX: 10,
	})
}

// tabTestPageCanvas paints the page's preview frame into a canvas, the way the
// card does on a cache miss.
func tabTestPageCanvas(t *testing.T, e *editorui.Editor, w, h int, scroll float32, dark bool) *ui.Canvas {
	t.Helper()
	cv := ui.NewCanvas(w, h)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Paper(dark))).Draw(func(p *ui.Painter, r ui.Rect) {
			if !e.DrawPreview(p, p.Theme(), scroll, tabTestPageColumn, cv) {
				t.Error("DrawPreview drew nothing")
			}
		})
	}, float32(w), float32(h))
	tt.SetDark(dark)
	tt.Frame()
	return cv
}

// tabTestSnapshot is the card's state for a page at scroll: exactly what a
// capture leaves behind.
func tabTestSnapshot(t *testing.T, src string, w, h int, scroll float32, dark bool) *tabPreviewState {
	t.Helper()
	cv := tabTestPageCanvas(t, tabTestPageEditor(src), w, h, scroll, dark)
	st := &tabPreviewState{scroll: scroll, dark: dark}
	st.snapshot = tabPreviewSnapshot{
		canvas: cv, pageW: tabTestPageColumn,
		key: tabPreviewSnapshotKey{
			scroll: scroll, width: float32(w), height: float32(h), dark: dark,
		},
	}
	return st
}

// TestTabPreviewIsThePagesOwnFrame: the card's page is a frame painted by the
// page editor, not a second composition. A scroll moves the page's own pixels,
// and the card holds no page text as elements at all.
func TestTabPreviewIsThePagesOwnFrame(t *testing.T) {
	src := tabPreviewNote()
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	innerX := int(at.X) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerY := int(at.Y) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerW, innerH := tabPreviewInnerSize(tabPreviewWidth)

	top := tabTestCard(t, tabTestSnapshot(t, src, int(innerW), int(innerH), 0, false), false, at)
	scrolled := tabTestCard(t, tabTestSnapshot(t, src, int(innerW), int(innerH), 400, false), false, at)
	if ink := tabTestInkPixels(top.Image(), innerX+2, innerX+int(innerW)-2, innerY+2, innerY+int(innerH)-2, tabTestPaper); ink < 400 {
		t.Fatalf("the card drew %d page ink pixels, want the page's text", ink)
	}
	if tabTestSamePixels(top.Image(), scrolled.Image(), ui.Rect{X: float32(innerX), Y: float32(innerY), W: innerW, H: innerH}) {
		t.Fatal("scrolling the page did not change the card: it is not the page's frame")
	}
	if top.HasText("the quick brown fox") {
		t.Fatal("the card still composes the page as text elements; it is not a snapshot")
	}
}

// tabTestInkPixels counts pixels in r that differ from paper by more than a
// rasterised edge would.
func tabTestInkPixels(img *image.RGBA, x0, x1, y0, y1 int, paper color.RGBA) int {
	n := 0
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if diff(img.RGBAAt(x, y), paper) > 24 {
				n++
			}
		}
	}
	return n
}

// tabTestSamePixels reports whether two frames are identical in r.
func tabTestSamePixels(a, b *image.RGBA, r ui.Rect) bool {
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

// tabTestCard draws one card at a fixed place on paper, the harness the mat
// and geometry tests sample.
func tabTestCard(t *testing.T, st *tabPreviewState, dark bool, at ui.Rect) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Paper(dark))).Children(func() {
			renderTabPreviewCard(st, dark, 1, at, nil)
		})
	}, float32(at.X+at.W+60), float32(at.Y+at.H+60), ui.TesterOptions{Dark: dark})
	tt.Frame()
	return tt
}

// TestTabPreviewMatFramesThePage pins the mat's numbers: 8 DIP of near-black
// board, a 1 DIP hairline on the outer edge, the page's paper inside, and a
// crop that ends on content rather than on a band of paper. It also proves the
// inner rect starts on the note's own first line — no eyebrow, no title row.
func TestTabPreviewMatFramesThePage(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	innerX := int(at.X) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerY := int(at.Y) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerW := int(tabPreviewWidth) - 2*int(tabPreviewMatHairline+tabPreviewMatInset)
	innerH := int(tabPreviewHeight) - 2*int(tabPreviewMatHairline+tabPreviewMatInset)
	st := tabTestSnapshot(t, tabPreviewNote(), innerW, innerH, 0, true)

	dark := tabTestCard(t, st, true, at)
	img := dark.Image()
	mid := int(at.Y + at.H/2)
	if got := img.RGBAAt(int(at.X), mid); got == tabTestMat || got == tabTestDarkPaper {
		t.Fatalf("dark hairline at the left edge = %v, want its own tone between the mat and the page", got)
	} else if got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the left edge = %v, want it clearly lighter than the mat %v", got, tabTestMat)
	}
	for x := int(at.X) + 1; x < innerX; x++ {
		if got := img.RGBAAt(x, mid); got != tabTestMat {
			t.Fatalf("mat pixel x=%d = %v, want %v", x, got, tabTestMat)
		}
	}
	if got := img.RGBAAt(innerX+2, mid); got != tabTestDarkPaper {
		t.Fatalf("page pixel x=%d = %v, want dark paper %v", innerX+2, got, tabTestDarkPaper)
	}
	// The frame wraps the right side too, mirrored.
	rightHairline := int(at.X+at.W) - 1
	if got := img.RGBAAt(rightHairline, mid); got == tabTestMat || got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the right edge = %v, want its own tone", got)
	}
	for x := rightHairline - 1; x >= rightHairline-int(tabPreviewMatInset); x-- {
		if got := img.RGBAAt(x, mid); got != tabTestMat {
			t.Fatalf("mat pixel x=%d = %v, want %v", x, got, tabTestMat)
		}
	}
	// Top: the hairline, 8 DIP of board, then the page — sampled at the
	// centre, away from the rounded corner.
	centreX := int(at.X + at.W/2)
	top := int(at.Y)
	if got := img.RGBAAt(centreX, top); got == tabTestMat || got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the top = %v, want its own tone", got)
	}
	for y := top + 1; y < innerY; y++ {
		if got := img.RGBAAt(centreX, y); got != tabTestMat {
			t.Fatalf("top mat pixel y=%d = %v, want %v", y, got, tabTestMat)
		}
	}
	if got := img.RGBAAt(centreX, innerY+2); got != tabTestDarkPaper {
		t.Fatalf("page pixel y=%d = %v, want dark paper %v", innerY+2, got, tabTestDarkPaper)
	}

	// No eyebrow: the page's first line is the first ink inside the inner
	// rect, within a few DIP of its top. A chrome band would leave a blank
	// strip.
	firstInk := -1
	for y := innerY + 2; y < innerY+10 && firstInk < 0; y++ {
		for x := innerX + 5; x < innerX+innerW-5; x++ {
			if c := img.RGBAAt(x, y); diff(c, tabTestDarkPaper) > 60 {
				firstInk = y
				break
			}
		}
	}
	if firstInk < 0 {
		t.Fatal("the first rows of the inner rect are blank: a band was reintroduced")
	}
	if dy := firstInk - innerY; dy > 6 {
		t.Fatalf("first ink is %d DIP below the inner rect, want the page's own first line", dy)
	}

	// Bottom: the mat and hairline are there, and the page is cut while it
	// still has content — no designed band of bare paper above the border.
	if got := img.RGBAAt(centreX, int(at.Y+at.H)-1); got == tabTestMat || got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the bottom = %v, want its own tone", got)
	}
	if got := img.RGBAAt(centreX, int(at.Y+at.H)-5); got != tabTestMat {
		t.Fatalf("bottom mat pixel = %v, want %v", got, tabTestMat)
	}
	// The crop is a cut, not a pad: scroll the page into its middle, and the
	// last rows above the border must still carry ink.
	cutCard := tabTestCard(t, tabTestSnapshot(t, tabPreviewNote(), innerW, innerH, 460, true), true, at)
	cimg := cutCard.Image()
	lastInk := false
	for y := innerY + innerH - 10; y <= innerY+innerH-1; y++ {
		for x := innerX + 5; x < innerX+innerW-5; x++ {
			if c := cimg.RGBAAt(x, y); diff(c, tabTestDarkPaper) > 60 {
				lastInk = true
				break
			}
		}
	}
	if !lastInk {
		t.Fatalf("the last rows above the bottom mat are bare paper at scroll 460: the crop ends on a gap")
	}

	// The light appearance keeps the same near-black mat and the page's own
	// light paper: the mat is a mount, not a paper card.
	light := tabTestCard(t, tabTestSnapshot(t, tabPreviewNote(), innerW, innerH, 0, false), false, at)
	limg := light.Image()
	if got := limg.RGBAAt(int(at.X), mid); got != (color.RGBA{10, 10, 11, 255}) {
		t.Fatalf("light hairline = %v, want black 12%% over the mat", got)
	}
	if got := limg.RGBAAt(innerX+2, mid); got != tabTestPaper {
		t.Fatalf("light page pixel = %v, want paper %v", got, tabTestPaper)
	}
	if got := limg.RGBAAt(int(at.X)+4, mid); got != tabTestMat {
		t.Fatalf("light mat pixel = %v, want %v in both appearances", got, tabTestMat)
	}
}

// diff is a pixel's distance from a reference tone, so edge antialiasing does
// not count as content.
func diff(c, ref color.RGBA) int {
	return tabTestAbsInt(int(c.R) - int(ref.R))
}

func tabTestAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestTabPreviewCardSizeIsPinned keeps the eye-tuned box honest and pins the
// snapshot's aspect to the page's: the canvas is the inner box at the display
// scale, and the page it holds has the same proportion.
func TestTabPreviewCardSizeIsPinned(t *testing.T) {
	if tabPreviewWidth != 285 || tabPreviewHeight != 230 {
		t.Fatalf("card = %v x %v, want the pinned 285 x 230", tabPreviewWidth, tabPreviewHeight)
	}
	innerW, innerH := tabPreviewInnerSize(tabPreviewWidth)
	if innerW != 267 || innerH != 212 {
		t.Fatalf("inner rect = %v x %v, want 267 x 212", innerW, innerH)
	}
	if w, h := tabPreviewInnerSize(tabPreviewCardWidth(286)); w != 252 || h != 212 {
		t.Fatalf("a 286 DIP window gives inner %v x %v, want 252 x 212", w, h)
	}
	// The page's visible height follows the card's aspect at the page column:
	// the snapshot is not a wider or taller page squeezed into the box.
	st := tabTestSnapshot(t, tabPreviewNote(), int(innerW), int(innerH), 0, false)
	if st.snapshot.pageW <= 0 {
		t.Fatal("the snapshot has no page column")
	}
	cw, ch := st.snapshot.canvas.Size()
	if math.Abs(float64(float32(cw)/float32(ch))-float64(innerW/innerH)) > 0.01 {
		t.Fatalf("canvas aspect %v/%v does not match the card's %v/%v", cw, ch, innerW, innerH)
	}
	pageH := float32(ch) / (float32(cw) / st.snapshot.pageW)
	if math.Abs(float64(pageH*st.snapshot.pageW)-float64(st.snapshot.pageW*innerH*(st.snapshot.pageW/innerW))) > 1 {
		t.Fatalf("page visible height = %.1f, want the card's aspect at the page column", pageH)
	}
}

// TestTabPreviewCardStaysOnScreen pins the x clamp: a pill at either end of
// the strip must carry the whole card inside the window.
func TestTabPreviewCardStaysOnScreen(t *testing.T) {
	for _, windowW := range []float32{640, 400, 300, 286} {
		w := tabPreviewCardWidth(windowW)
		for _, x := range []float32{0, 3, windowW / 2, windowW - 1} {
			got := tabPreviewCardX(x, w, windowW)
			if got < tabPreviewWindowMargin {
				t.Fatalf("window %v pill x %v: card x %.1f, past the left margin", windowW, x, got)
			}
			if got+w > windowW-tabPreviewWindowMargin+0.01 {
				t.Fatalf("window %v pill x %v: card %.1f..%.1f, past the right margin", windowW, x, got, got+w)
			}
		}
	}
}

// tabPreviewSpringAt runs a card from rest at start toward to and returns its
// rect after t, drawn at a steady frame rate with a final partial frame: the
// same scenario a window runs, without the strip around it.
func tabPreviewSpringAt(from, to ui.Rect, start time.Time, frame, t time.Duration) ui.Rect {
	st := tabPreviewState{at: from, target: to, stepped: start}
	for elapsed := time.Duration(0); elapsed < t; elapsed += frame {
		st.slideTabPreview(start.Add(elapsed + min(frame, t-elapsed)))
	}
	return st.at
}

// TestTabPreviewSpringStartsImmediately pins 跟手: the card moves on the frame
// the target changes and has covered about a fifth of a 200 DIP trip by 20 ms.
// The 150 ms symmetric ease this replaced was at 0.9 % there — nothing moved
// for the first 20 ms, which is exactly what the pointer reads as lag.
func TestTabPreviewSpringStartsImmediately(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	const trip = 200

	// One frame in, the card has left the old pill.
	one := tabPreviewState{at: from, target: to, stepped: start}
	one.slideTabPreview(start.Add(time.Second / 60))
	if moved := one.at.X - from.X; moved <= 0.5 {
		t.Fatalf("one frame after the target changed the card moved %.3f DIP, want it to follow the pointer at once", moved)
	}

	// 20 ms in, a band rather than an exact value: the shape is the point, and
	// 15 % is already more than the old ease reached at 35 ms.
	twenty := tabPreviewState{at: from, target: to, stepped: start}
	twenty.slideTabPreview(start.Add(20 * time.Millisecond))
	if frac := (twenty.at.X - from.X) / trip; frac < 0.15 || frac > 0.45 {
		t.Fatalf("at 20 ms the card covered %.1f%% of a 200 DIP trip, want the spring's 15..45%% band (the old ease was at 0.9%%)", frac*100)
	}
	if twenty.at.X < from.X || twenty.at.Y != from.Y || twenty.at.W != from.W || twenty.at.H != from.H {
		t.Fatalf("the card moved off the trip's axis: %+v -> %+v", from, twenty.at)
	}

	// And it keeps advancing: the first frame is not one jump to the target.
	later := twenty
	later.slideTabPreview(start.Add(40 * time.Millisecond))
	if later.at.X <= twenty.at.X {
		t.Fatalf("the card stopped after its first frame: %.2f then %.2f", twenty.at.X, later.at.X)
	}
	if later.at.X >= to.X {
		t.Fatalf("the card covered the whole trip in 40 ms: %.2f", later.at.X)
	}
}

// TestTabPreviewSpringCarriesVelocityThroughARetarget: the card is one body
// with momentum. A retarget writes the target and nothing else, so the speed
// it had survives the change of destination; a leg-based tween restarts at
// rest instead, and the card visibly stops dead at every new pill.
func TestTabPreviewSpringCarriesVelocityThroughARetarget(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	third := ui.Rect{X: -50, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)

	mid := tabPreviewState{at: from, target: to, stepped: start}
	now := start
	for i := 0; i < 4; i++ {
		now = now.Add(time.Second / 60)
		mid.slideTabPreview(now)
	}
	before := mid.vel.X
	if before < 500 {
		t.Fatalf("the card was moving at %.1f DIP/s when the target changed; the test proves nothing", before)
	}
	where := mid.at

	mid.target = third
	mid.slideTabPreview(now) // no time passed: only the destination changed
	if mid.at != where {
		t.Fatalf("the retarget jumped the card from %+v to %+v", where, mid.at)
	}
	if got := mid.vel.X; math.Abs(float64(got-before)) > 0.10*math.Abs(float64(before)) {
		t.Fatalf("a retarget changed the velocity %.1f -> %.1f DIP/s, want it carried", before, got)
	}

	// The momentum is visible: for a few ms the card is still travelling
	// toward the pill it left, and only then does the new target win.
	now = now.Add(4 * time.Millisecond)
	mid.slideTabPreview(now)
	if mid.at.X <= where.X {
		t.Fatalf("the card stopped dead at the retarget: %.3f -> %.3f", where.X, mid.at.X)
	}

	// It lands on the new target exactly, a little later.
	for i := 0; i < 40; i++ {
		now = now.Add(time.Second / 60)
		mid.slideTabPreview(now)
	}
	if mid.at != third {
		t.Fatalf("after the retarget the card is %+v, want %+v", mid.at, third)
	}
}

// TestTabPreviewSpringSettles: no overshoot worth seeing, no ringing, a landing
// inside 250 ms, and a final frame that is exactly the target — the spring is
// damped to arrive, not to bounce. It covers a move and a resize, since both
// wire into the same spring.
func TestTabPreviewSpringSettles(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	targets := map[string]ui.Rect{
		"move":   {X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight},
		"resize": {X: 290, Y: 60, W: tabPreviewWidth - 40, H: tabPreviewHeight - 30},
	}
	for name, target := range targets {
		st := tabPreviewState{at: from, target: target, stepped: start}
		maxX, maxY := from.X, from.Y
		var settledAt, landedAt time.Duration
		lastX, lastY := from.X, from.Y
		for i := 1; i <= 90; i++ {
			now := start.Add(time.Duration(i) * time.Second / 60)
			st.slideTabPreview(now)
			maxX, maxY = max(maxX, st.at.X), max(maxY, st.at.Y)
			if st.at.X < lastX-1e-4 || st.at.Y < lastY-1e-4 {
				t.Fatalf("%s: the card rebounded at %v: %.3f,%.3f then %.3f,%.3f", name, now.Sub(start), lastX, lastY, st.at.X, st.at.Y)
			}
			lastX, lastY = st.at.X, st.at.Y
			if settledAt == 0 && math.Abs(float64(st.at.X-target.X)) < 0.25 && math.Abs(float64(st.at.Y-target.Y)) < 0.25 {
				settledAt = now.Sub(start)
			}
			if landedAt == 0 && st.at == target {
				landedAt = now.Sub(start)
			}
		}
		// 2 % of the distance, on each axis that travelled.
		if over := maxX - target.X; float64(over) > 0.02*math.Abs(float64(target.X-from.X)) {
			t.Fatalf("%s: the card overshot its x by %.2f DIP, want at most 2%% of the distance", name, over)
		}
		if over := maxY - target.Y; float64(over) > 0.02*math.Abs(float64(target.Y-from.Y)) {
			t.Fatalf("%s: the card overshot its y by %.2f DIP, want at most 2%% of the distance", name, over)
		}
		if settledAt == 0 || settledAt > 250*time.Millisecond {
			t.Fatalf("%s: the card was still more than 0.25 DIP out after %v, want it settled within 250 ms", name, settledAt)
		}
		if landedAt == 0 {
			t.Fatalf("%s: the card never landed exactly on the target: %+v, want %+v", name, st.at, target)
		}
		// A resting card stays put: no epsilon, no jitter.
		for i := 0; i < 5; i++ {
			st.slideTabPreview(start.Add(2*time.Second + time.Duration(i)*time.Second/60))
			if st.at != target {
				t.Fatalf("%s: a resting card drifted to %+v, want %+v", name, st.at, target)
			}
		}
	}
}

// TestTabPreviewSpringIsFrameRateIndependent: the spring integrates the time
// that really passed, not the frames, so 60 and 120 Hz show the same card at
// the same moment and both settle on it.
func TestTabPreviewSpringIsFrameRateIndependent(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)

	for _, at := range []time.Duration{20, 35, 50, 80, 100, 150, 200, 240} {
		at *= time.Millisecond
		h60 := tabPreviewSpringAt(from, to, start, time.Second/60, at)
		h120 := tabPreviewSpringAt(from, to, start, time.Second/120, at)
		if d := math.Abs(float64(h60.X - h120.X)); d > 1.5 {
			t.Fatalf("at %v the 60 Hz card is at %.2f and the 120 Hz one at %.2f (%.2f DIP apart)", at, h60.X, h120.X, d)
		}
	}
	for _, frame := range []time.Duration{time.Second / 60, time.Second / 120} {
		if got := tabPreviewSpringAt(from, to, start, frame, 600*time.Millisecond); got != to {
			t.Fatalf("at %v frames the card settled at %+v, want %+v", frame, got, to)
		}
	}
}

// TestTabPreviewSpringSurvivesA100msHitch: a hitched frame is cut into 4 ms
// steps, so the card neither overshoots wildly nor rings, and once the hitch is
// over it is where a smooth run is at that same wall-clock moment.
func TestTabPreviewSpringSurvivesA100msHitch(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	frame := time.Second / 60

	st := tabPreviewState{at: from, target: to, stepped: start}
	now := start
	maxX := from.X
	var times []time.Duration
	var xs []float32
	for i := 1; i <= 40; i++ {
		dt := frame
		if i == 5 {
			dt = 100 * time.Millisecond
		}
		now = now.Add(dt)
		st.slideTabPreview(now)
		maxX = max(maxX, st.at.X)
		times = append(times, now.Sub(start))
		xs = append(xs, st.at.X)
	}
	if over := maxX - to.X; over > 0.02*(to.X-from.X) {
		t.Fatalf("the hitched card overshot by %.2f DIP, want at most 2%% of the trip", over)
	}
	if st.at != to {
		t.Fatalf("the hitched card settled at %+v, want %+v", st.at, to)
	}
	for i := 5; i < len(times); i++ {
		want := tabPreviewSpringAt(from, to, start, frame, times[i])
		if d := math.Abs(float64(xs[i] - want.X)); d > 1.5 {
			t.Fatalf("after the hitch the card is %.2f DIP off the smooth trajectory at %v (%.2f vs %.2f)", d, times[i], xs[i], want.X)
		}
	}
}

// TestTabPreviewEntranceScalesAndFades: the card arrives as a 96 % scale and a
// fade over 120 ms, on a clock of its own, so the position spring never has to
// carry the appearance as well. The exit keeps its plain fade.
func TestTabPreviewEntranceScalesAndFades(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	st := tabPreviewState{shown: true, opened: start, at: at, target: at, stepped: start}

	if got := st.tabPreviewScale(start); got != tabPreviewInScale {
		t.Fatalf("the card opens at scale %.3f, want %.3f", got, tabPreviewInScale)
	}
	if got := st.tabPreviewAlpha(start); got != 0 {
		t.Fatalf("the card opens at alpha %.2f, want it invisible", got)
	}
	// The first drawn frame ramps rather than popping into place.
	first := start.Add(tabPreviewFrame)
	if s, a := st.tabPreviewScale(first), st.tabPreviewAlpha(first); s <= tabPreviewInScale || s >= 1 || a <= 0 || a >= 1 {
		t.Fatalf("the first frame is at scale %.3f and alpha %.3f, want both part way up", s, a)
	}
	// Both are full inside the entrance window and stay there.
	for _, d := range []time.Duration{150 * time.Millisecond, 400 * time.Millisecond} {
		if s, a := st.tabPreviewScale(start.Add(d)), st.tabPreviewAlpha(start.Add(d)); s != 1 || a != 1 {
			t.Fatalf("at %v the card is at scale %.3f alpha %.3f, want both 1", d, s, a)
		}
	}
	// The scale only grows: an entrance that dipped would read as a twitch.
	prev := float32(0)
	for d := time.Duration(0); d <= 150*time.Millisecond; d += 5 * time.Millisecond {
		got := st.tabPreviewScale(start.Add(d))
		if got < prev {
			t.Fatalf("the entrance shrank at %v: %.3f then %.3f", d, prev, got)
		}
		prev = got
	}
	// A closing card is at full scale: the exit is the existing fade only.
	st.closing = start.Add(300 * time.Millisecond)
	st.opened = start.Add(100 * time.Millisecond)
	if got := st.tabPreviewScale(start.Add(150 * time.Millisecond)); got != 1 {
		t.Fatalf("a closing card is scaled %.3f, want the fade only", got)
	}

	// The shrink is about the centre, and a full-scale card is untouched.
	shrunk := tabPreviewEntranceRect(at, tabPreviewInScale)
	if math.Abs(float64(shrunk.W-at.W*tabPreviewInScale)) > 0.01 || math.Abs(float64(shrunk.H-at.H*tabPreviewInScale)) > 0.01 {
		t.Fatalf("the entrance box is %v x %v, want %.2f x %.2f", shrunk.W, shrunk.H, at.W*tabPreviewInScale, at.H*tabPreviewInScale)
	}
	if math.Abs(float64(at.X+at.W/2-(shrunk.X+shrunk.W/2))) > 0.01 || math.Abs(float64(at.Y+at.H/2-(shrunk.Y+shrunk.H/2))) > 0.01 {
		t.Fatalf("the entrance box %+v is not centred on %+v", shrunk, at)
	}
	if got := tabPreviewEntranceRect(at, 1); got != at {
		t.Fatalf("at full scale the box is %+v, want %+v untouched", got, at)
	}
}

// TestTabPreviewIsInert: the card neither scrolls the page under it nor lets
// a press through, while input outside it still works. The miniature itself
// has no scroll state to move.
func TestTabPreviewIsInert(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	st := tabTestSnapshot(t, tabPreviewNote(), 267, 212, 0, false)
	scroll := ui.NewScrollState()
	clicks := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Box().Style(style.Height(2000), style.Background(theme.Paper(false)))
			})
			// TODO(mygo 1.0): .Left(at.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(at.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(at.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(at.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Position(style.Absolute), style.Left(at.X), style.Top(at.Y), style.Width(at.W), style.Height(at.H)).
				OnClick(func() { clicks++ })
			ui.Box().Style(style.Position(style.Absolute), style.Left(450), style.Top(300), style.Width(100), style.Height(40)).
				OnClick(func() { clicks++ })
			renderTabPreviewCard(st, false, 1, at, nil)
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
				t.Fatalf("the miniature moved after a wheel over it at (%d,%d)", x, y)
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

func tabByPath(t *testing.T, a *App, name string) workspace.TabID {
	t.Helper()
	for _, tab := range a.workspace.state.Tabs {
		for _, pane := range tab.Panes() {
			if strings.HasSuffix(filepath.ToSlash(pane.Document.Path), "/"+name) || filepath.Base(pane.Document.Path) == name {
				return tab.ID
			}
		}
	}
	t.Fatalf("no tab holds %q", name)
	return ""
}

// tabPreviewWindow renders just the strip, as the workbench does, with room
// under it for the card.
func tabPreviewWindow(a *App, w, h int) *ui.Tester {
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Row().Style(style.Height(44), style.NoShrink(true)).Children(func() { a.renderTabsBar() })
		})
	}, float32(w), float32(h))
	tt.Frame()
	return tt
}

// hoverTab rests the pointer on one tab's pill, found by id rather than by
// its label: the vault index can name a note by its heading or its file name,
// and either is the same pill. It returns the pill's rect.
func hoverTab(t *testing.T, a *App, tt *ui.Tester, tabID workspace.TabID) ui.Rect {
	t.Helper()
	for x := float32(8); x < 632; x += 4 {
		tt.MoveTo(ui.Point{X: x, Y: 22})
		if a.tabs.hover.Valid && a.tabs.hover.TabID == string(tabID) {
			tt.Frame()
			return a.tabs.hover.Rect
		}
	}
	t.Fatalf("the pill for tab %q is not on the strip: %v", tabID, tt.Texts())
	return ui.Rect{}
}

// TestTabPreviewDwellQuickPassAndGrace pins the three timing rules: a full
// dwell opens the card, a pass shorter than the dwell opens nothing and never
// ghosts one later, and a card that did open still fades through the grace.
func TestTabPreviewDwellQuickPassAndGrace(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "---\ntitle: Alpha title\n---\n\n# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "---\ntitle: Beta title\n---\n\n# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 400)
	alphaPill := hoverTab(t, a, tt, tabByPath(t, a, "alpha-note.md"))
	betaPill := hoverTab(t, a, tt, tabByPath(t, a, "beta-note.md"))
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	bx, by := betaPill.X+betaPill.W/2, betaPill.Y+betaPill.H/2

	tt.MoveTo(ui.Point{X: ax, Y: ay})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if a.tabs.preview.shown {
		t.Fatal("the card opened before the 450 ms dwell")
	}
	tt.Advance(600 * time.Millisecond)
	if !a.tabs.preview.shown {
		t.Fatal("the card did not open after the dwell")
	}
	if a.tabs.preview.tabID == "" || a.tabs.preview.path != "alpha-note.md" {
		t.Fatalf("the card shows tab %q path %q, want Alpha", a.tabs.preview.tabID, a.tabs.preview.path)
	}

	// Leaving keeps it for the grace, then fades it over the fade time.
	tt.MoveTo(ui.Point{X: 620, Y: 380})
	tt.Frame()
	// The tester's clock is not readable in 1.0; the leave grace is pinned by
	// the deadline the frame itself recorded (leave + tabPreviewLeave).
	leftAt := a.tabs.preview.closing
	tt.Advance(150 * time.Millisecond)
	if !a.tabs.preview.shown || a.tabs.preview.tabPreviewAlpha(leftAt.Add(-70*time.Millisecond)) != 1 {
		t.Fatalf("150 ms after leaving: shown=%v alpha=%.2f, want the card still at rest",
			a.tabs.preview.shown, a.tabs.preview.tabPreviewAlpha(leftAt.Add(-70*time.Millisecond)))
	}
	tt.Advance(100 * time.Millisecond)
	if got := a.tabs.preview.tabPreviewAlpha(leftAt.Add(30 * time.Millisecond)); got <= 0 || got >= 1 {
		t.Fatalf("250 ms after leaving the card's alpha is %.2f, want it fading", got)
	}
	tt.Advance(120 * time.Millisecond)
	if a.tabs.preview.shown || a.tabs.preview.tabID != "" {
		t.Fatalf("after the fade the state still has shown=%v tab=%q", a.tabs.preview.shown, a.tabs.preview.tabID)
	}

	// A quick pass: 120 ms on Alpha, 160 ms on Beta, then away. Nothing may
	// open, now or after the moment a stale leave fade would have shown it.
	tt.MoveTo(ui.Point{X: ax, Y: ay})
	tt.Advance(120 * time.Millisecond)
	tt.MoveTo(ui.Point{X: bx, Y: by})
	tt.Advance(160 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 620, Y: 380})
	tt.Frame()
	for i := 0; i < 20; i++ {
		tt.Advance(20 * time.Millisecond)
		if a.tabs.preview.shown || a.tabs.preview.tabID != "" {
			t.Fatalf("a quick pass flashed a card: shown=%v tab=%q", a.tabs.preview.shown, a.tabs.preview.tabID)
		}
	}
}

// TestTabPreviewOneCardTravels: crossing pills keeps the same state and moves
// the frame from the old target to the new one, ending exactly on it.
func TestTabPreviewOneCardTravels(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "---\ntitle: Alpha title\n---\n\n# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "---\ntitle: Beta title\n---\n\n# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 400)
	alphaPill := hoverTab(t, a, tt, tabByPath(t, a, "alpha-note.md"))
	betaPill := hoverTab(t, a, tt, tabByPath(t, a, "beta-note.md"))
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	bx, by := betaPill.X+betaPill.W/2, betaPill.Y+betaPill.H/2
	tt.MoveTo(ui.Point{X: ax, Y: ay})
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	if !a.tabs.preview.shown {
		t.Fatal("the card did not open")
	}
	from := a.tabs.preview.at
	tt.MoveTo(ui.Point{X: bx, Y: by})
	tt.Frame()
	if !a.tabs.preview.shown || a.tabs.preview.tabID == "" {
		t.Fatal("crossing to the next pill dropped the card")
	}
	if a.tabs.preview.target.X <= from.X {
		t.Fatalf("the second pill's target %.1f is not right of the first %.1f", a.tabs.preview.target.X, from.X)
	}
	target := a.tabs.preview.target
	last := a.tabs.preview.at.X
	for i := 0; i < 8; i++ {
		tt.Advance(20 * time.Millisecond)
		x := a.tabs.preview.at.X
		if x < last-0.01 || x > target.X+0.01 {
			t.Fatalf("the card's x went %.1f -> %.1f toward %.1f", last, x, target.X)
		}
		last = x
	}
	tt.Advance(120 * time.Millisecond)
	if a.tabs.preview.at != target {
		t.Fatalf("the card settled at %+v, want exactly %+v", a.tabs.preview.at, target)
	}
	if a.tabs.preview.path != "beta-note.md" {
		t.Fatalf("the travelling card shows %q, want the Beta note", a.tabs.preview.path)
	}
}

func textCount(texts []string, want string) int {
	n := 0
	for _, text := range texts {
		if text == want {
			n++
		}
	}
	return n
}

// TestTabPreviewCardAndTooltipAreAlternatives: the card and the tooltip are
// the two channels for the same hover, and the setting chooses exactly one.
func TestTabPreviewCardAndTooltipAreAlternatives(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 400)
	alphaTab := tabByPath(t, a, "alpha-note.md")
	alphaPill := hoverTab(t, a, tt, alphaTab)
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tooltip := a.tabs.hover.Title
	if name := strings.TrimSuffix(filepath.Base(a.tabs.hover.Path), filepath.Ext(a.tabs.hover.Path)); name != "" && name != tooltip {
		tooltip += " · " + name
	}
	tt.MoveTo(ui.Point{X: ax, Y: ay})
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	if !a.tabs.preview.shown {
		t.Fatal("the card is enabled by default and did not open")
	}
	resting := textCount(tt.Texts(), tooltip)
	if got := resting; tooltip == a.tabs.hover.Title && got < 2 {
		t.Fatalf("the resting pill's name appears %d times, want its label and its text: %v", got, tt.Texts())
	}

	// Turning the card off while it is open closes it on the next frame.
	a.features.settings.Dispatch(Action{Kind: TabPreviewCardChanged, Enabled: false})
	tt.Frame()
	if a.tabs.preview.shown || a.tabs.preview.tabID != "" {
		t.Fatalf("the card survived its setting being turned off: shown=%v tab=%q", a.tabs.preview.shown, a.tabs.preview.tabID)
	}
	// With the card off, the tooltip is the hover affordance, and no card
	// ever opens.
	tt.MoveTo(ui.Point{X: 620, Y: 380})
	tt.Frame()
	tt.MoveTo(ui.Point{X: ax, Y: ay})
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	if a.tabs.preview.shown {
		t.Fatal("the card opened while the setting was off")
	}
	if got := textCount(tt.Texts(), tooltip); got != resting+1 {
		t.Fatalf("the tooltip %q appears %d times with the card off, want %d: %v", tooltip, got, resting+1, tt.Texts())
	}

	// Turning it back on brings the card back and takes the tooltip away.
	a.features.settings.Dispatch(Action{Kind: TabPreviewCardChanged, Enabled: true})
	tt.Frame() // a live window would be invalidated by the setting
	tt.Advance(800 * time.Millisecond)
	if !a.tabs.preview.shown {
		t.Fatal("the card did not return after its setting was turned back on")
	}
	if got := textCount(tt.Texts(), tooltip); got != resting {
		t.Fatalf("the tooltip %q appears %d times with the card back, want no tooltip (%d): %v", tooltip, got, resting, tt.Texts())
	}
}

func tabPaneCommands(t *testing.T, a *App, tabID workspace.TabID, fn func(noteeditor.Commands)) {
	t.Helper()
	tab, ok := a.tabByID(tabID)
	if !ok {
		t.Fatalf("tab %q is missing", tabID)
	}
	handle := a.workspace.host.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		t.Fatalf("tab %q has no live pane", tabID)
	}
	if err := noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
		fn(commands)
		return nil
	}); err != nil {
		t.Fatalf("tab %q pane: %v", tabID, err)
	}
}

// TestTabPreviewShowsTheLiveBuffer: the card is the tab's page, not the file:
// an unsaved keystroke shows on the next frame, and the disk copy never moves.
func TestTabPreviewShowsTheLiveBuffer(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": "# Alpha heading\n\nOLD-TEXT on disk\n",
		"beta-note.md":  "# Beta heading\n\nbeta body\n",
	})
	alphaTab, _, ok := a.tabForPath(filepath.Join(root, "alpha-note.md"))
	if !ok {
		t.Fatal("the Alpha tab is missing")
	}
	tt := tabPreviewWindow(a, 640, 500)
	alphaPill := hoverTab(t, a, tt, alphaTab)
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tt.MoveTo(ui.Point{X: ax, Y: ay})
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	if !a.tabs.preview.shown {
		t.Fatal("the card did not open")
	}
	beforeRev, beforeBuilds := a.tabs.preview.snapshot.key.rev, tabPreviewSnapshotBuilds
	tabPaneCommands(t, a, alphaTab, func(commands noteeditor.Commands) {
		src := commands.Source()
		if err := commands.Replace(0, len(src), "# Alpha heading\n\nLIVE-MARKER typed but unsaved\n"); err != nil {
			t.Fatal(err)
		}
	})
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	if a.tabs.preview.snapshot.key.rev == beforeRev {
		t.Fatal("an unsaved edit did not invalidate the page snapshot's revision")
	}
	if tabPreviewSnapshotBuilds == beforeBuilds {
		t.Fatal("the open card did not repaint the edited page")
	}
	disk, err := os.ReadFile(filepath.Join(root, "alpha-note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(disk), "LIVE-MARKER") {
		t.Fatal("the fixture wrote the edit to disk; the test no longer proves the live buffer is read")
	}
}

// tabScrollNote is long enough that its two ends cannot share one card.
func tabScrollNote(name string) string {
	var b strings.Builder
	b.WriteString("# " + name + " heading\n\n")
	b.WriteString(name + "-START at the top.\n\n")
	for i := 0; i < 80; i++ {
		b.WriteString("filler words keep the page scrolling so the two markers are far apart\n\n")
	}
	b.WriteString(name + "-END at the bottom.\n")
	return b.String()
}

// TestTabPreviewMirrorsTheTabsOwnScroll: the card starts where the tab's pane
// is scrolled, and two background tabs keep their own places. The card is a
// page snapshot now, so its text is pixels: the state's scroll and the snapshot
// key carry what used to be found in Texts().
func TestTabPreviewMirrorsTheTabsOwnScroll(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": tabScrollNote("ALPHA"),
		"beta-note.md":  tabScrollNote("BETA"),
	})
	app := ui.NewTester(a.View, 1200, 800)
	app.Frame()
	app.Frame()
	alphaTab, _, ok := a.tabForPath(filepath.Join(root, "alpha-note.md"))
	if !ok {
		t.Fatal("the Alpha tab is missing")
	}
	betaTab, _, ok := a.tabForPath(filepath.Join(root, "beta-note.md"))
	if !ok {
		t.Fatal("the Beta tab is missing")
	}

	// Give each tab a place of its own: Alpha scrolls far down, Beta stays at
	// its top.
	a.activateTab(alphaTab)
	app.Frame()
	app.Frame()
	var alphaScroll float32
	tabPaneCommands(t, a, alphaTab, func(commands noteeditor.Commands) {
		nav := commands.NavigationCommands()
		if nav == nil || !nav.RestorePosition(0, 3200) {
			t.Fatal("the Alpha pane is not laid out")
		}
		alphaScroll = nav.ScrollY()
	})
	if alphaScroll < 500 {
		t.Fatalf("Alpha's scroll is only %.0f DIP", alphaScroll)
	}
	a.activateTab(betaTab)
	app.Frame()
	app.Frame()
	var betaScroll float32
	tabPaneCommands(t, a, betaTab, func(commands noteeditor.Commands) {
		betaScroll = commands.NavigationCommands().ScrollY()
	})

	tt := tabPreviewWindow(a, 640, 400)
	alphaPill := hoverTab(t, a, tt, alphaTab)
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tt.MoveTo(ui.Point{X: ax, Y: ay})
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	if !a.tabs.preview.shown {
		t.Fatal("the Alpha card did not open")
	}
	if got := a.tabs.preview.scroll; math.Abs(float64(got-alphaScroll)) > 1 {
		t.Fatalf("the card crops from %.1f, Alpha's pane is at %.1f", got, alphaScroll)
	}
	if a.tabs.preview.snapshot.canvas == nil {
		t.Fatal("the Alpha card holds no page snapshot")
	}
	if got := a.tabs.preview.snapshot.key.scroll; math.Abs(float64(got-alphaScroll)) > 1 {
		t.Fatalf("the snapshot was captured at %.1f, Alpha's pane is at %.1f", got, alphaScroll)
	}
	// The page's text is in the canvas, not in the element tree: the old
	// miniature's Find would see it here.
	if tt.HasText("ALPHA-END at the bottom.") {
		t.Fatal("the card still composes words as elements; it is not a snapshot")
	}

	// Beta keeps its own, much smaller offset: the card must not borrow
	// Alpha's place.
	betaPill := hoverTab(t, a, tt, betaTab)
	bx, by := betaPill.X+betaPill.W/2, betaPill.Y+betaPill.H/2
	tt.MoveTo(ui.Point{X: bx, Y: by})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if got := a.tabs.preview.scroll; math.Abs(float64(got-betaScroll)) > 1 {
		t.Fatalf("the Beta card crops from %.1f, Beta's pane is at %.1f", got, betaScroll)
	}
	if a.tabs.preview.path != "beta-note.md" {
		t.Fatalf("the card shows %q, want beta-note.md", a.tabs.preview.path)
	}
	if a.tabs.preview.snapshot.key.scroll != betaScroll {
		t.Fatalf("the Beta snapshot was captured at %.1f, its pane is at %.1f", a.tabs.preview.snapshot.key.scroll, betaScroll)
	}
}

// TestTabPreviewSnapshotCache is the cache contract: one page frame per
// (revision, scroll, size, appearance); a hit paints nothing, a change in any
// of them repaints.
func TestTabPreviewSnapshotCache(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": tabScrollNote("ALPHA"),
	})
	src := tabScrollNote("ALPHA")
	e := a.newTabPreviewPage("alpha-note.md", src)
	st := &tabPreviewState{snapshot: tabPreviewSnapshot{detached: e}}

	const innerW, innerH = 267, 212
	key := func(scroll float32, dark bool) *tabPreviewSnapshotKey {
		return &tabPreviewSnapshotKey{
			tabID: "alpha", path: "alpha-note.md", rev: "r1", scroll: scroll,
			width: innerW, height: innerH, dark: dark, font: "sans-serif", column: 700,
		}
	}
	capture := func(scroll float32, dark bool, scale float32) {
		st.snapshot.pending = key(scroll, dark)
		tt := ui.NewTester(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				a.captureTabPreview(p, st)
			})
		}, innerW, innerH)
		tt.SetScale(scale)
		tt.Frame()
	}

	build := func() int { return tabPreviewSnapshotBuilds }
	capture(0, false, 1)
	if st.snapshot.canvas == nil {
		t.Fatal("the first capture made no canvas")
	}
	if st.snapshot.key.scroll != 0 || st.snapshot.key.dark {
		t.Fatalf("captured key = %+v", st.snapshot.key)
	}
	cw, ch := st.snapshot.canvas.Size()
	if cw != innerW || ch != innerH {
		t.Fatalf("canvas = %dx%d, want %dx%d at 1x", cw, ch, innerW, innerH)
	}
	// A hit: no pending key, the same display scale. The page is not painted.
	before := build()
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { a.captureTabPreview(p, st) })
	}, innerW, innerH)
	tt.Frame()
	if got := build(); got != before {
		t.Fatalf("a cache hit painted the page: %d builds, want %d", got, before)
	}

	// A scroll change is a miss.
	before = build()
	capture(400, false, 1)
	if got := build(); got != before+1 {
		t.Fatalf("a scroll change did not repaint: %d builds, want %d", got, before+1)
	}
	if st.snapshot.key.scroll != 400 {
		t.Fatalf("the scroll key = %.1f, want 400", st.snapshot.key.scroll)
	}

	// An appearance change is a miss.
	before = build()
	capture(400, true, 1)
	if got := build(); got != before+1 {
		t.Fatalf("an appearance change did not repaint: %d builds, want %d", got, before+1)
	}
	if !st.snapshot.key.dark {
		t.Fatal("the snapshot key did not take the dark appearance")
	}

	// A display-scale change is a miss too: the pixels are recaptured, not
	// stretched.
	before = build()
	capture(400, true, 2)
	if got := build(); got < before+1 {
		t.Fatalf("a display-scale change did not repaint: %d builds, want at least %d", got, before+1)
	}
	if cw, ch := st.snapshot.canvas.Size(); cw != innerW*2 || ch != innerH*2 {
		t.Fatalf("the 2x canvas = %dx%d, want %dx%d", cw, ch, innerW*2, innerH*2)
	}
}

// TestTabPreviewSnapshotFollowsAFileOnDisk: a tab whose pane was never built
// (or whose pane has gone) has no live buffer, so the page comes from the
// file. The card stat's the file on every hover frame and reads it only when
// it changed — a hover must not read the note sixty times a second, and an
// edit on disk must still reach the card.
func TestTabPreviewSnapshotFollowsAFileOnDisk(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": "# Alpha heading\n\nOLD-ON-DISK\n",
	})
	path := filepath.Join(root, "alpha-note.md")
	st := &tabPreviewState{}
	// A tab id the workspace does not know: no pane can answer for it, which
	// is the restored-tab case the detached page exists for.
	const ghost = workspace.TabID("ghost-tab")
	const innerW, innerH = 267, 212

	capture := func() {
		t.Helper()
		tt := ui.NewTester(func() {
			a.refreshTabPreviewSnapshot(st, ghost, "alpha-note.md")
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				a.captureTabPreview(p, st)
			})
		}, innerW, innerH)
		tt.Frame()
	}

	capture()
	if st.snapshot.canvas == nil {
		t.Fatal("the file-backed tab drew no page")
	}
	if st.snapshot.key.rev == "" {
		t.Fatal("the snapshot key has no file revision")
	}
	if !strings.Contains(st.snapshot.detachedSrc, "OLD-ON-DISK") {
		t.Fatalf("the detached page did not read the file: %q", st.snapshot.detachedSrc)
	}
	loaded := st.snapshot.detached
	rev := st.snapshot.key.rev

	// Another frame, the file unchanged: the stat keeps the page and the
	// editor — no re-read, no re-layout.
	st.snapshot.pending = nil
	tt := ui.NewTester(func() {
		a.refreshTabPreviewSnapshot(st, ghost, "alpha-note.md")
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, innerW, innerH)
	tt.Frame()
	if st.snapshot.detached != loaded {
		t.Fatal("the card rebuilt its page while the file did not change")
	}
	if st.snapshot.pending != nil {
		t.Fatal("an unchanged file asked for a capture")
	}

	// The file changes on disk: a new revision, a new page, a capture.
	if err := os.WriteFile(path, []byte("# Alpha heading\n\nNEW-ON-DISK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st.snapshot.key.rev == rev && st.snapshot.pending == nil {
		t.Fatal("an edit on disk did not invalidate the page snapshot")
	}
	if st.snapshot.pending == nil {
		t.Fatal("an edit on disk did not ask for a capture")
	}
	capture()
	if !strings.Contains(st.snapshot.detachedSrc, "NEW-ON-DISK") {
		t.Fatalf("the card still holds the old file: %q", st.snapshot.detachedSrc)
	}
}

// TestTabPreviewSnapshotsKeepTheRecentPagesOnly: the cache is a handful of
// pages, not one per tab a session visits. The oldest entry goes when the
// bound is passed, and reading an entry keeps it.
func TestTabPreviewSnapshotsKeepTheRecentPagesOnly(t *testing.T) {
	var cache tabPreviewSnapshots
	tab := func(i int) workspace.TabID { return workspace.TabID(rune('a' + i)) }
	put := func(i int) {
		cache.put(tabPreviewSnapshot{
			canvas: ui.NewCanvas(10, 10),
			key:    tabPreviewSnapshotKey{tabID: tab(i)},
		})
	}
	for i := 0; i < tabPreviewSnapshotLimit+2; i++ {
		put(i)
	}
	if got := cache.len(); got != tabPreviewSnapshotLimit {
		t.Fatalf("cache holds %d pages, want the bound %d", got, tabPreviewSnapshotLimit)
	}
	if got := cache.get(tab(0)); got.canvas != nil {
		t.Fatal("the cache kept the page evicted first")
	}
	if got := cache.get(tab(tabPreviewSnapshotLimit + 1)); got.canvas == nil {
		t.Fatal("the cache dropped the page it just captured")
	}
	// Reading the oldest survivor marks it as the most recent: the next
	// capture evicts its neighbour, not it.
	oldest := tab(2)
	if got := cache.get(oldest); got.canvas == nil {
		t.Fatal("the oldest survivor was already evicted")
	}
	put(tabPreviewSnapshotLimit + 2)
	if got := cache.get(oldest); got.canvas == nil {
		t.Fatal("a page read since the last capture was evicted before its neighbour")
	}
	if got := cache.get(tab(3)); got.canvas != nil {
		t.Fatal("the least recently used page survived a capture over the bound")
	}
}

// TestTabPressSpringsBackAndClears: a press that ends must let the pill go.
// The strip writes Pressed only while the pointer holds it, so the app must
// read its Valid flag instead of a stale id — before that fix the squeeze
// stayed at 0.97 for ever and the painted fill never widened again.
func TestTabPressSpringsBackAndClears(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 300)
	betaTab := tabByPath(t, a, "beta-note.md")
	pill := hoverTab(t, a, tt, betaTab)
	bx, by := pill.X+pill.W/2, pill.Y+pill.H/2
	mid := int(pill.Y + pill.H/2)
	resting := tt.Image().RGBAAt(int(pill.X)+1, mid)

	tt.Press(ui.Point{X: bx, Y: by}, 0)
	tt.Frame()
	if a.tabs.press.ID == "" {
		t.Fatal("the press did not reach the strip")
	}
	tt.Advance(120 * time.Millisecond)
	if got := a.tabs.press.ScaleX; got < 0.965 || got > 0.975 {
		t.Fatalf("120 ms into the hold the pill is squeezed to %.4f, want 0.97", got)
	}
	if got := tt.Image().RGBAAt(int(pill.X)+1, mid); got == resting {
		t.Fatal("the held pill's fill did not narrow on screen")
	}

	tt.Release(ui.Point{X: bx, Y: by})
	var scales []float32
	cleared := false
	for i := 0; i < 24; i++ {
		tt.Advance(16 * time.Millisecond)
		if a.tabs.press.ID == "" {
			cleared = true
			break
		}
		scales = append(scales, a.tabs.press.ScaleX)
	}
	if !cleared {
		t.Fatalf("the released press never cleared: still %+v", a.tabs.press)
	}
	overshoot := false
	for _, scale := range scales {
		if scale > 1 {
			overshoot = true
		}
		if scale > 1.02 || scale < 0.965 {
			t.Fatalf("the spring went to %.4f, outside the intended 0.97..1.01", scale)
		}
	}
	if !overshoot {
		t.Fatalf("the release never sprung past rest: %v", scales)
	}
	if last := scales[len(scales)-1]; last < 0.999 || last > 1.01 {
		t.Fatalf("the last squeeze before clearing is %.4f, want it settled at 1", last)
	}
	if got := tt.Image().RGBAAt(int(pill.X)+1, mid); got != resting {
		t.Fatalf("the pill's fill did not return to its resting width: %v, want %v", got, resting)
	}

	// A press canceled while the pointer moves on must not survive as a
	// stale id either: the next pill is not the held one.
	alphaPill := hoverTab(t, a, tt, tabByPath(t, a, "alpha-note.md"))
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tt.Press(ui.Point{X: ax, Y: ay}, 0)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if a.tabs.press.ID == "" {
		t.Fatal("the second press did not start")
	}
	tt.CancelPress()
	tt.Frame()
	if a.tabs.pressed.TabID != "" || a.tabs.pressed.Valid {
		t.Fatalf("the canceled press survived in the strip's state: %+v", a.tabs.pressed)
	}
	tt.Advance(400 * time.Millisecond)
	if a.tabs.press != (tabs.Press{}) {
		t.Fatalf("the canceled press still squeezes the strip: %+v", a.tabs.press)
	}
}

// TestTabPreviewSnapshotFromTheLivePane: a background tab's card is painted
// from that tab's own editor, at its own column and scroll, through the same
// preview port the card uses.
func TestTabPreviewSnapshotFromTheLivePane(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": tabScrollNote("ALPHA"),
	})
	alphaTab, _, ok := a.tabForPath(filepath.Join(root, "alpha-note.md"))
	if !ok {
		t.Fatal("the Alpha tab is missing")
	}
	a.activateTab(alphaTab)
	app := ui.NewTester(a.View, 1200, 800)
	app.Frame()
	app.Frame()

	live := func() (rev string, scroll, column float32) {
		tabPaneCommands(t, a, alphaTab, func(commands noteeditor.Commands) {
			rev = string(commands.Snapshot().Revision)
			if nav := commands.NavigationCommands(); nav != nil {
				scroll = nav.ScrollY()
			}
			if preview := commands.PreviewCommands(); preview != nil {
				column = preview.PreviewWidth()
			}
		})
		return
	}
	rev, scroll, column := live()
	if column <= 0 {
		t.Fatal("the live pane has no preview column")
	}
	st := &tabPreviewState{}
	st.snapshot.pending = &tabPreviewSnapshotKey{
		tabID: alphaTab, rev: rev, scroll: scroll, width: 267, height: 212,
		column: column, font: "sans-serif",
	}
	before := tabPreviewSnapshotBuilds
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { a.captureTabPreview(p, st) })
	}, 267, 212)
	tt.Frame()
	if st.snapshot.canvas == nil {
		t.Fatal("the live pane painted no page snapshot")
	}
	if st.snapshot.key.rev != rev || st.snapshot.key.column != column {
		t.Fatalf("snapshot key = %+v, want rev %q column %v", st.snapshot.key, rev, column)
	}
	if got := tabPreviewSnapshotBuilds; got != before+1 {
		t.Fatalf("the first capture painted %d frames, want 1", got-before)
	}

	// Scroll the pane: the card's next capture follows it, and a hit paints
	// nothing.
	tabPaneCommands(t, a, alphaTab, func(commands noteeditor.Commands) {
		if nav := commands.NavigationCommands(); nav != nil {
			nav.RestorePosition(0, 2400)
		}
	})
	rev, scroll, column = live()
	if scroll < 500 {
		t.Fatalf("the pane did not scroll: %.0f", scroll)
	}
	st.snapshot.pending = &tabPreviewSnapshotKey{
		tabID: alphaTab, rev: rev, scroll: scroll, width: 267, height: 212,
		column: column, font: "sans-serif",
	}
	tt.Frame()
	if st.snapshot.key.scroll != scroll {
		t.Fatalf("the snapshot followed to %.0f, the pane is at %.0f", st.snapshot.key.scroll, scroll)
	}
	before = tabPreviewSnapshotBuilds
	tt.Frame()
	if got := tabPreviewSnapshotBuilds; got != before {
		t.Fatalf("a cache hit repainted the page: %d frames", got-before)
	}
}

// ---- Capture fixtures ----

type captureFiles struct{}

func (captureFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (captureFiles) ReadFile(path string) ([]byte, error)  { return os.ReadFile(path) }
func (captureFiles) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

// TestCaptureTabPreviewSnapshot writes the card beside the real page, at 2x
// and in both appearances, for a table note, a picture note and a long note
// scrolled halfway:
//
//	TAB_PREVIEW_CAPTURE=/tmp/tab-preview go test ./nativeui/ -run TestCaptureTabPreviewSnapshot
func TestCaptureTabPreviewSnapshot(t *testing.T) {
	out := os.Getenv("TAB_PREVIEW_CAPTURE")
	if out == "" {
		t.Skip("set TAB_PREVIEW_CAPTURE to a directory to write captures")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	table := "# Table note\n\nA paragraph above the table, long enough to wrap on the page's own column and show its real line breaks.\n\n| head | second | third |\n| --- | --- | --- |\n| alpha | beta | gamma |\n| delta | epsilon | zeta |\n| eta | theta | iota |\n\nA closing paragraph after the table.\n"
	long := tabScrollNote("LONG")
	dir := t.TempDir()
	photo := filepath.Join(dir, "photo.png")
	writeCaptureImage(t, photo)
	picture := "# Picture note\n\nA line before the picture.\n\n![a magenta field](photo.png)\n\nA line after the picture.\n"
	for _, tc := range []struct {
		name   string
		src    string
		scroll float32
		base   string
	}{
		{"table", table, 0, ""},
		{"picture", picture, 0, dir},
		{"long", long, 1800, ""},
	} {
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			writePageAndCard(t, filepath.Join(out, tc.name+"-"+appearance+".png"), tc.src, tc.scroll, tc.base, dark)
		}
	}
}

// writePageAndCard renders the real page on the left and the snapshot card on
// the right at the same scroll, so the two can be compared line for line.
func writePageAndCard(t *testing.T, path, src string, scroll float32, base string, dark bool) {
	t.Helper()
	const pageW, pageH = 720, 900
	innerW, innerH := tabPreviewInnerSize(tabPreviewWidth)
	cardAt := ui.Rect{X: pageW + 30, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	st := &tabPreviewState{}
	e := editorui.New(src, editorui.Options{
		FontSize: 16, LineHeight: 1.62,
		MaxWidth: tabTestPageColumn, PadX: 10,
		BaseDir: base, AssetRoot: base, ImageLocalFiles: captureFiles{},
	})
	// Warm the page so an asynchronous picture decode has landed before the
	// card is captured.
	warm := ui.NewTester(func() { e.View() }, pageW, pageH)
	warm.SetDark(dark)
	for i := 0; i < 20; i++ {
		warm.Frame()
		warm.Advance(10 * time.Millisecond)
		time.Sleep(2 * time.Millisecond)
	}
	if scroll > 0 {
		if !e.RestorePosition(0, scroll) {
			t.Fatalf("the page cannot scroll to %.0f", scroll)
		}
		// The page may clamp or round the offset: the card must be captured at
		// where the page actually is, or the pair is not the same place.
		scroll = e.ScrollY()
	}
	cv := ui.NewCanvas(int(innerW)*2, int(innerH)*2)
	tt := ui.NewTesterWith(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Canvas(dark))).Children(func() {
			ui.Box().Style(style.Width(pageW), style.Height(pageH), style.Overflow(style.Clip), style.Background(theme.Paper(dark))).Children(func() {
				e.View()
			})
			// TODO(mygo 1.0): .Width(cardAt.W + 2*cardAt.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(cardAt.W+2*cardAt.X), style.Height(pageH)).Children(func() {
				renderTabPreviewCard(st, dark, 1, cardAt, func(p *ui.Painter) {
					if st.snapshot.pending == nil && st.snapshot.canvas == nil {
						st.snapshot.pending = &tabPreviewSnapshotKey{
							width: innerW, height: innerH, scroll: scroll,
							dark: dark, column: tabTestPageColumn, rev: "capture",
						}
					}
					if st.snapshot.canvas == nil {
						st.snapshot.canvas = cv
						if !e.DrawPreview(p, p.Theme(), scroll, tabTestPageColumn, cv) {
							t.Error("DrawPreview drew nothing")
						}
						st.snapshot.key = *st.snapshot.pending
						st.snapshot.key.scale = p.Scale()
						st.snapshot.pageW = tabTestPageColumn
						st.snapshot.pending = nil
					}
				})
			})
		})
	}, float32(pageW+2*cardAt.X+cardAt.W), float32(pageH), ui.TesterOptions{Dark: dark})
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()
	writePNG(t, path, tt.Image())
}

func writeCaptureImage(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			img.SetRGBA(x, y, color.RGBA{210, 20, 160, 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func writePNG(t *testing.T, path string, img *image.RGBA) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// ---- Snapshot cost ----

// TestTabPreviewSnapshotCost is the snapshot's budget, measured on the real
// path rather than estimated: what the opening frame pays (a cold page layout
// plus one canvas paint), what a warm miss costs, what a hit costs, and the
// pixels the cache holds.
//
// The numbers are logged, not asserted against a wall-clock threshold: a CI
// machine is not this machine. What is asserted is the shape — a hit never
// paints the page, the canvas is the card's pixels at the display scale, and
// the cache stays inside its bound.
func TestTabPreviewSnapshotCost(t *testing.T) {
	const innerW, innerH = 267, 212
	src := tabScrollNote("COST")
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": src,
		"beta-note.md":  tabScrollNote("BETA"),
	})
	e := a.newTabPreviewPage("alpha-note.md", tabScrollNote("COST"))
	if e == nil {
		t.Fatal("no page editor for the cost fixture")
	}
	st := &tabPreviewState{snapshot: tabPreviewSnapshot{detached: e}}
	key := func(scroll float32) *tabPreviewSnapshotKey {
		return &tabPreviewSnapshotKey{
			tabID: "alpha", path: "alpha-note.md", rev: "cost", scroll: scroll,
			width: innerW, height: innerH, font: "sans-serif", column: 700,
		}
	}
	// One tester for every measurement: its constructor draws a frame of its
	// own, and that warm-up must not be timed as a capture.
	draws := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			draws++
			a.captureTabPreview(p, st)
		})
	}, innerW, innerH)
	frame := func() (time.Duration, int) {
		before := draws
		start := time.Now()
		tt.Frame()
		return time.Since(start), draws - before
	}
	schedule := func(scroll float32) {
		st.snapshot.pending = key(scroll)
	}

	// The frame the card opens on: the page has never been laid out and the
	// canvas does not exist yet.
	schedule(0)
	openCost, openFrames := frame()
	firstCapture := st.snapshot.lastCapture
	if st.snapshot.canvas == nil {
		t.Fatal("the opening frame drew no canvas")
	}
	if cw, ch := st.snapshot.canvas.Size(); cw != innerW || ch != innerH {
		t.Fatalf("canvas = %dx%d, want the card's %dx%d at 1x", cw, ch, innerW, innerH)
	}

	// A warm miss: the same page, scrolled. The layout exists; only the band
	// and the canvas paint are new.
	schedule(1600)
	missCost, missFrames := frame()
	warmCapture := st.snapshot.lastCapture
	if st.snapshot.key.scroll != 1600 {
		t.Fatalf("the warm miss left the key at %.0f", st.snapshot.key.scroll)
	}

	// A hit: no pending key, so the page is not touched at all.
	builds := tabPreviewSnapshotBuilds
	hitTotal := time.Duration(0)
	const hits = 20
	for i := 0; i < hits; i++ {
		cost, _ := frame()
		hitTotal += cost
	}
	if tabPreviewSnapshotBuilds != builds {
		t.Fatalf("a hit painted the page %d times", tabPreviewSnapshotBuilds-builds)
	}

	// Cache size: one canvas for the card, and the bound holds when more tabs
	// are captured.
	oneCanvas := a.tabs.snapshots.bytes()
	if oneCanvas != innerW*innerH*4 {
		t.Fatalf("cache holds %d bytes for one canvas, want %d", oneCanvas, innerW*innerH*4)
	}
	entries := a.tabs.snapshots.len()
	for i := 0; i < tabPreviewSnapshotLimit+2; i++ {
		other := &tabPreviewState{snapshot: tabPreviewSnapshot{detached: a.newTabPreviewPage(
			"beta-note.md", tabScrollNote("BETA"))}}
		other.snapshot.pending = &tabPreviewSnapshotKey{
			tabID: workspace.TabID(string(rune('a' + i))), path: "beta-note.md",
			rev: "cost", scroll: 0, width: innerW, height: innerH, column: 700,
		}
		tt := ui.NewTester(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { a.captureTabPreview(p, other) })
		}, innerW, innerH)
		tt.Frame()
	}
	if got := a.tabs.snapshots.len(); got > tabPreviewSnapshotLimit {
		t.Fatalf("cache grew to %d entries, limit %d", got, tabPreviewSnapshotLimit)
	}
	if got := a.tabs.snapshots.bytes(); got > tabPreviewSnapshotLimit*innerW*innerH*4 {
		t.Fatalf("cache holds %d bytes, over the %d-entry bound", got, tabPreviewSnapshotLimit)
	}

	// The shipped case is a retina card: the canvas is the card at 2x, and
	// the text rasterizes at the size it shows.
	retina := &tabPreviewState{snapshot: tabPreviewSnapshot{
		detached: a.newTabPreviewPage("alpha-note.md", src)}}
	retinaTT := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { a.captureTabPreview(p, retina) })
	}, innerW, innerH)
	retinaTT.SetScale(2)
	retinaTT.Frame()
	retina.snapshot.pending = key(0)
	start := time.Now()
	retinaTT.Frame()
	retinaCost := time.Since(start)
	retinaCapture := retina.snapshot.lastCapture
	rcw, rch := retina.snapshot.canvas.Size()
	if rcw != innerW*2 || rch != innerH*2 {
		t.Fatalf("the 2x canvas = %dx%d, want %dx%d", rcw, rch, innerW*2, innerH*2)
	}

	t.Logf("tab preview snapshot: open frame %v over %d frames (capture %v), warm miss frame %v over %d frames (capture %v), hit frame %v, canvas %dx%d = %d KB, cache %d entries <= %d = %d KB, 2x capture %v (frame %v, %d KB), fixture %s",
		openCost, openFrames, firstCapture, missCost, missFrames, warmCapture, hitTotal/hits,
		innerW, innerH, oneCanvas/1024,
		entries, tabPreviewSnapshotLimit, tabPreviewSnapshotLimit*innerW*innerH*4/1024,
		retinaCapture, retinaCost, rcw*rch*4/1024,
		root)
}

// TestTabTypeFactsFollowsTheTypesMediaAnswer pins the strip's type/image
// decision to Type.IsMedia. If the surface comparison came back — or an image
// path were special-cased again — a registered media type would still draw a
// text tab even though the composition root opens its media surface.
func TestTabTypeFactsFollowsTheTypesMediaAnswer(t *testing.T) {
	for _, ext := range doctypes.ImageExtensions() {
		typeID, isImage := tabTypeFacts("picture" + ext)
		if typeID != "media" || !isImage {
			t.Errorf("tabTypeFacts(picture%s) = (%q, %t), want (\"media\", true)", ext, typeID, isImage)
		}
	}
	if typeID, isImage := tabTypeFacts("note.md"); typeID != "markdown" || isImage {
		t.Errorf("tabTypeFacts(note.md) = (%q, %t), want (\"markdown\", false)", typeID, isImage)
	}
	if typeID, isImage := tabTypeFacts("archive.zip"); typeID != "" || isImage {
		t.Errorf("tabTypeFacts(archive.zip) = (%q, %t), want (\"\", false)", typeID, isImage)
	}
	if typeID, isImage := tabTypeFacts(""); typeID != "" || isImage {
		t.Errorf("tabTypeFacts(\"\") = (%q, %t), want (\"\", false)", typeID, isImage)
	}
}

// TestACardDraggedIntoAFolderShrinksItsCopyAndFadesItsSlot: dragging an
// overview card over a folder target shrinks the copy to the hand and fades
// the card left in its slot — the neighbour keeps its resting ink — and the
// drop itself still lands in the folder.
func TestACardDraggedIntoAFolderShrinksItsCopyAndFadesItsSlot(t *testing.T) {
	root := t.TempDir()
	for _, f := range []struct{ dir, name string }{
		{"Projects/Atlas", "Design Notes.md"},
		{"", "Home.md"},
	} {
		dir := filepath.Join(root, filepath.FromSlash(f.dir))
		if f.dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		} else {
			dir = root
		}
		body := "# " + f.name + "\n\nBody text for the preview.\n"
		if f.name == "Home.md" {
			body = "# Home.md\n\nHomespun preview sentence.\n"
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, _ := runtimeFixtureAt(t, root, filepath.Join(root, "Home.md"))
	// The drop's mover: real file operations over the fixture vault, with
	// trash-clean renames like the other fixtures use.
	a.setDependencies(Dependencies{
		FileOperations: vaultfilesapp.NewFileOperations(platform.NewVaultFileSystem(func(path string) error {
			return os.RemoveAll(path)
		})),
	})
	tt.Frame()
	a.toggleSidebarFolder("Projects")
	a.toggleSidebarFolder("Projects/Atlas")
	a.selectCollection(library.IDAll)
	tt.Frame()
	tt.Frame()

	card, ok := tt.Find("Homespun preview sentence.")
	if !ok {
		t.Fatalf("the Home card body is missing; texts=%v", tt.Texts())
	}
	neighbour, ok := tt.Find("Body text for the preview.")
	if !ok {
		t.Fatalf("the Design Notes card body is missing; texts=%v", tt.Texts())
	}
	atlas, ok := tt.Find("Atlas")
	if !ok {
		t.Fatalf("the Atlas row is missing")
	}

	// The fade reads anywhere on the carried card's sheet; the neighbour's
	// own sheet must not move a pixel.
	type rectRange = struct{ x0, x1, y0, y1 int }
	changed := func(rest, during *image.RGBA, r rectRange) int {
		n := 0
		for y := r.y0; y < r.y1; y += 2 {
			for x := r.x0; x < r.x1; x += 2 {
				if rest.RGBAAt(x, y) != during.RGBAAt(x, y) {
					n++
				}
			}
		}
		return n
	}
	cardRect := rectRange{int(card.X) + 4, int(card.X+card.W) - 4, int(card.Y) + 4, int(card.Y+card.H) - 4}
	nearRect := rectRange{int(neighbour.X) + 4, int(neighbour.X+neighbour.W) - 4, int(neighbour.Y) + 4, int(neighbour.Y+neighbour.H) - 4}
	rest := tt.Image()

	tt.Press(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2}, 0)
	tt.MoveTo(ui.Point{X: card.X + card.W/2 + 6, Y: card.Y + card.H/2 + 6})
	tt.Frame()
	for step := 1; step <= 5; step++ {
		f := float32(step) / 5
		tt.MoveTo(ui.Point{X: card.X + (atlas.X+60-card.X)*f, Y: card.Y + (atlas.Y+atlas.H/2-card.Y)*f})
		tt.Frame()
	}
	tt.Frame()
	tt.Frame()
	during := tt.Image()

	if n := changed(rest, during, cardRect); n < 8 {
		t.Fatalf("the carried card did not fade in its slot (%d sampled pixels changed)", n)
	}
	if n := changed(rest, during, nearRect); n != 0 {
		t.Fatalf("the neighbour card moved with the drag (%d sampled pixels changed)", n)
	}

	// The drop lands: Home.md moves into the folder the scope showed. The
	// mover may reconcile the vault a beat later, so poll with frames.
	tt.Release(ui.Point{X: atlas.X + 60, Y: atlas.Y + atlas.H/2})
	moved := false
	for i := 0; i < 100 && !moved; i++ {
		tt.Frame()
		if _, err := os.Stat(filepath.Join(root, "Projects", "Atlas", "Home.md")); err == nil {
			moved = true
		}
	}
	if !moved {
		t.Fatalf("the dropped card's note did not move into the folder")
	}
	if _, err := os.Stat(filepath.Join(root, "Home.md")); err == nil {
		t.Fatal("the dropped note is still at the root")
	}
}
