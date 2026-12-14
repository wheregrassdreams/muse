package shell

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/shell/features/settings"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/platform"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestHeaderFadeBandProfile pins the band's shape: crisp content at the top
// is measurably blurred, the blur has decayed to the plain page by
// Header+Reach, and nothing below the band is touched. The reach is Craft's,
// so a change that makes the band deeper again fails here.
func TestHeaderFadeBandProfile(t *testing.T) {
	a := New()
	a.setHeaderFade(true)
	paper, ink, photo := s.RGB(251, 251, 251), s.RGB(32, 32, 32), s.RGB(128, 128, 128)
	frame := func(scrollY float32) *ui.Tester {
		probe := ui.NewTester(func() {
			var page ui.Element
			page = ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper))
			a.editorEdge(ui.Rect{W: 200, H: 400}, scrollY)
			page.Children(func() {
				// Text on the far side of the photo, so it cannot bleed into
				// the photo's edge: the band has to carry both.
				ui.Column().Style(s.Position(s.Absolute), s.Left(150), s.Top(0), s.Width(30), s.Bottom(0)).Children(func() {
					for y := 0; y < 400; y += 4 {
						ui.Box().Style(s.Height(2), s.Width(s.Fill), s.Background(ink))
						ui.Box().Style(s.Height(2), s.Width(s.Fill), s.Background(paper))
					}
				})
				ui.Box().Style(s.Position(s.Absolute), s.Left(120), s.Top(0), s.Right(0), s.Bottom(0), s.Background(photo))
			})
		}, 200, 400)
		probe.Frame()
		return probe
	}
	plain, blurred := frame(0).Image(), frame(300).Image()

	// edgeWidth is the 10-90% width of the paper to photo step on row y: the
	// band must soften the step into a ramp, neither leave it a hard line nor
	// spread it wider than the ruler it was matched to.
	edgeWidth := func(img *image.RGBA, y int) int {
		level := func(x0, x1 int) float64 {
			best, worst := -1.0, 1e9
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				v := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
				best, worst = max(best, v), min(worst, v)
			}
			return (best + worst) / 2
		}
		hi, lo := level(70, 90), level(138, 146)
		last, first := -1, -1
		for x := 60; x < 146; x++ {
			c := img.RGBAAt(x, y)
			v := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
			if v >= hi-0.1*(hi-lo) {
				last = x
			}
			if first < 0 && v <= hi-0.9*(hi-lo) {
				first = x
			}
		}
		return first - last
	}

	maxDiff := func(y int) int {
		worst := 0
		for x := 0; x < 188; x++ {
			p, q := plain.RGBAAt(x, y), blurred.RGBAAt(x, y)
			for _, d := range []int{
				int(absf(float32(p.R) - float32(q.R))),
				int(absf(float32(p.G) - float32(q.G))),
				int(absf(float32(p.B) - float32(q.B))),
			} {
				if d > worst {
					worst = d
				}
			}
		}
		return worst
	}

	band := int(editorHeaderH + edgefade.FadeReach)
	if got := maxDiff(4); got < 30 {
		t.Fatalf("the band is not measurable at the top: max difference %d", got)
	}
	if got := edgeWidth(blurred, 4); got < 6 || got > 20 {
		t.Fatalf("the band's edge is %d DIP across; want a soft step, not a hard line and not wider than Craft's", got)
	}
	if deep, shallow := maxDiff(band/2), maxDiff(band*4/5); deep <= 1 || shallow <= 1 || deep <= shallow {
		t.Fatalf("the band does not decay across its reach: %d at %d, %d at %d", deep, band/2, shallow, band*4/5)
	}
	if got := maxDiff(band); got > 1 {
		t.Fatalf("the band still shows at its own reach y=%d: max difference %d", band, got)
	}
	for y := band + 1; y < band+80; y++ {
		for x := 0; x < 200; x++ {
			if p, q := plain.RGBAAt(x, y), blurred.RGBAAt(x, y); p != q {
				t.Fatalf("the band reaches below its reach at (%d, %d): %v against %v", x, y, q, p)
			}
		}
	}
}

// fadeDoc is long enough to scroll, and dense: a line of text sits under
// the header whenever it scrolls.
var fadeDoc = "## 顶部模糊\n\n" + strings.Repeat("这是一行很长的正文，写满整个宽度，用来观察滚动时头部下面的模糊与淡出。", 120)

// fadeShot writes the window's image when TARN_SHOTS says where.
func fadeShot(t *testing.T, img *image.RGBA, name string) {
	t.Helper()
	dir := os.Getenv("TARN_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// fadeApp opens fadeDoc in the flat style: the editor's rect, and the
// tester at a window where the panel is open.
func fadeApp(t *testing.T, scroll int) (*App, *ui.Tester, ui.Rect) {
	t.Helper()
	a := New()
	a.panelState.flat = true
	a.loadDoc(fadeDoc)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	if scroll > 0 {
		a.noteEditor().NavigationCommands().ScrollToOffset(scroll)
		tt.Frame()
		tt.Frame()
	}
	ed, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no editor")
	}
	return a, tt, ed
}

// band is what a row of the window looks like: its mean, how much it
// changes between its pixels (a sharp line of text is rough, a blurred one
// smooth), and its darkest pixel.
type band struct {
	mean, rough float32
	min         uint8
}

func bandOf(img *image.RGBA, ed ui.Rect, y int) band {
	var b band
	b.min = 255
	x0, x1 := int(ed.X)+20, int(ed.X+ed.W)-20
	if x1 <= x0 || y < 0 || y >= img.Bounds().Dy() {
		return b
	}
	var sum, rough, prev float32
	for x := x0; x < x1; x++ {
		c := img.RGBAAt(x, y)
		l := 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
		sum += l
		if x > x0 {
			rough += absf(l - prev)
		}
		prev = l
		if c.R < b.min {
			b.min = c.R
		}
	}
	b.mean, b.rough = sum/float32(x1-x0), rough
	return b
}

// firstTextRow returns the first row of img in [from, to) that is a line
// of text: rough enough across the editor's width, or -1.
func firstTextRow(img *image.RGBA, ed ui.Rect, from, to int) int {
	for y := from; y < to; y++ {
		if bandOf(img, ed, y).rough > 3000 {
			return y
		}
	}
	return -1
}

// bandDiff is how much two frames differ, per pixel and channel, across the
// editor's width and the rows from..to.
func bandDiff(a, b *image.RGBA, ed ui.Rect, from, to int) float32 {
	var sum, n float32
	x0, x1 := int(ed.X)+20, int(ed.X+ed.W)-20
	for y := from; y < to; y++ {
		for x := x0; x < x1; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			sum += absf(float32(p.R)-float32(q.R)) + absf(float32(p.G)-float32(q.G)) + absf(float32(p.B)-float32(q.B))
			n += 3
		}
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// fadeProbe draws a controlled stripe field under the same edge the editor
// applies to its scrolling viewport. The headless tester composites the
// strip's backdrop blur and its veil, so the band can be measured against the
// same field with the edge off; the document's own lines move, which makes
// them a poor instrument for the band's depth.
func fadeProbe(a *App, dark, masked bool) *image.RGBA {
	paper, ink := s.RGB(243, 243, 243), s.RGB(32, 32, 32)
	if dark {
		paper, ink = s.RGB(32, 32, 32), s.RGB(220, 220, 220)
	}
	tt := ui.NewTesterWith(func() {
		page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper))
		if masked {
			a.editorEdge(ui.Rect{W: 200, H: 700}, 1300)
		}
		page.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				for i := 0; i < 20; i++ {
					ui.Row().Style(s.Height(30), s.Width(s.Fill), s.Background(ink))
					ui.Row().Style(s.Height(4), s.Width(s.Fill), s.Background(paper))
				}
			})
		})
	}, 200, 700, ui.TesterOptions{Dark: dark})
	tt.Frame()
	return tt.Image()
}

// fadeProbeRect is the box fadeProbe paints in, in the tester's coordinates.
var fadeProbeRect = ui.Rect{X: 0, Y: 0, W: 200, H: 700}

// TestHeaderFadeScrollsUnderTheHeader is the fade's point: a line the
// document scrolls under the header comes out out of focus, and the
// document is untouched where the fade ends.
func TestHeaderFadeScrollsUnderTheHeader(t *testing.T) {
	a, tt, _ := fadeApp(t, 1300)
	on := tt.Image()
	fadeShot(t, on, "header-fade-on")
	if a.editorOptions().Edge == nil {
		t.Fatal("the fade is on but the editor has no edge")
	}

	// The page is scrolled under the editor's top edge: its first line is
	// blurred there and the document is sharp again past the band. Measure
	// that band on the controlled field of fadeProbe. The probes are taken
	// while the fade is on: the edge reads the setting every frame.
	plain, faded := fadeProbe(a, false, false), fadeProbe(a, false, true)

	a.setHeaderFade(false)
	tt.Frame()
	tt.Frame()
	off := tt.Image()
	fadeShot(t, off, "header-fade-off")
	if a.noteEditor().NavigationCommands().ScrollY() <= 0 {
		t.Fatal("document is not scrolled, so there is no edge to fade")
	}
	if a.editorOptions().Edge == nil {
		t.Fatal("the open pane lost its edge: the setting would need a reopen to reach it")
	}

	if d := bandDiff(plain, faded, fadeProbeRect, 0, int(editorHeaderH+edgefade.FadeReach)); d < 8 {
		t.Fatalf("the strip paints nothing over the header: mean difference %v", d)
	}
	below := int(editorHeaderH+edgefade.FadeReach) + 10
	if p, q := bandOf(plain, fadeProbeRect, below), bandOf(faded, fadeProbeRect, below); p != q {
		t.Fatalf("the strip shows below the fade at y=%d: %+v against %+v", below, p, q)
	}
}

// TestHeaderFadeStartsAtTheTopOfTheDocument keeps the document's first line
// readable at rest: with nothing scrolled under the header, the strip draws
// nothing at all.
func TestHeaderFadeStartsAtTheTopOfTheDocument(t *testing.T) {
	a, tt, ed := fadeApp(t, 0)
	on := tt.Image()
	fadeShot(t, on, "header-fade-top")

	a.setHeaderFade(false)
	tt.Frame()
	tt.Frame()
	off := tt.Image()

	if a.noteEditor().NavigationCommands().ScrollY() != 0 {
		t.Fatalf("scrolled at rest: %v", a.noteEditor().NavigationCommands().ScrollY())
	}
	for y := int(editorHeaderH) + 4; y < 220; y += 4 {
		if a, b := bandOf(on, ed, y), bandOf(off, ed, y); a != b {
			t.Fatalf("the fade shows at rest at y=%d: %+v against %+v", y, a, b)
		}
	}
}

// TestHeaderFadeOffCoversTheHeader: with the fade off the header is a solid
// band, and the document starts sharp at its edge.
func TestHeaderFadeOffCoversTheHeader(t *testing.T) {
	// The floating card's header is an opaque bar while the pointer is over
	// the top strip. With the fade off, that bar covers the document instead
	// of letting it blur through, and the page stays sharp at its edge.
	a := New()
	a.loadDoc(fadeDoc)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	a.noteEditor().NavigationCommands().ScrollToOffset(1300)
	tt.Frame()
	tt.Frame()
	ed, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no editor")
	}
	tt.MoveTo(ui.Point{X: ed.X + ed.W/2, Y: ed.Y + 6})
	tt.Frame()
	tt.Frame()
	a.setHeaderFade(false)
	tt.Frame()
	tt.Frame()
	img := tt.Image()
	fadeShot(t, img, "header-fade-off-solid")
	if a.editorOptions().Edge == nil {
		t.Fatal("the open pane lost its edge: the setting would need a reopen to reach it")
	}
	h := int(ed.Y + editorHeaderH)
	if b := bandOf(img, ed, h-2); b.rough > 0 || b.min < 240 {
		t.Fatalf("the off header is not solid: %+v", b)
	}
	if b := bandOf(img, ed, h+2); b.rough < 1000 {
		t.Fatalf("the document does not start at the header's edge: %+v", b)
	}
}

// TestHeaderFadeKeepsTheDocument: the fade is a view. Turning it on and off
// leaves the source, the caret and the scroll where they were.
func TestHeaderFadeKeepsTheDocument(t *testing.T) {
	a, tt, _ := fadeApp(t, 900)
	caret, src := a.noteEditor().NavigationCommands().Caret(), a.noteEditor().Source()
	y := a.noteEditor().NavigationCommands().ScrollY()
	a.setHeaderFade(false)
	tt.Frame()
	tt.Frame()
	a.setHeaderFade(true)
	tt.Frame()
	tt.Frame()
	if a.noteEditor().NavigationCommands().Caret() != caret || a.noteEditor().Source() != src || a.noteEditor().NavigationCommands().ScrollY() != y {
		t.Fatalf("toggling moved the document: caret %d→%d, scroll %v→%v, source %d→%d",
			caret, a.noteEditor().NavigationCommands().Caret(), y, a.noteEditor().NavigationCommands().ScrollY(), len(src), len(a.noteEditor().Source()))
	}
}

// TestHeaderFadeDark is the same strip in the dark theme: a line under the
// header is out of focus, and the document is untouched where the fade ends.
func TestHeaderFadeDark(t *testing.T) {
	a := New()
	a.panelState.flat = true
	a.setThemeMode(themeDark)
	a.loadDoc(fadeDoc)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Frame()
	a.noteEditor().NavigationCommands().ScrollToOffset(1300)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("文档"); !ok {
		t.Fatal("no editor")
	}
	on := tt.Image()
	fadeShot(t, on, "header-fade-dark")
	if a.editorOptions().Edge == nil {
		t.Fatal("the fade is on but the editor has no edge")
	}

	// Same band as the light test, on the dark palette, on the controlled
	// field of fadeProbe while the fade is still on: the edge reads the
	// setting every frame.
	plain, faded := fadeProbe(a, true, false), fadeProbe(a, true, true)

	a.setHeaderFade(false)
	tt.Frame()
	tt.Frame()
	if a.editorOptions().Edge == nil {
		t.Fatal("the open pane lost its edge: the setting would need a reopen to reach it")
	}
	if d := bandDiff(plain, faded, fadeProbeRect, 0, int(editorHeaderH+edgefade.FadeReach)); d < 8 {
		t.Fatalf("the strip paints nothing over the header: mean difference %v", d)
	}
	below := int(editorHeaderH+edgefade.FadeReach) + 10
	if p, q := bandOf(plain, fadeProbeRect, below), bandOf(faded, fadeProbeRect, below); p != q {
		t.Fatalf("the strip shows below the fade at y=%d: %+v against %+v", below, p, q)
	}
}

// TestHeaderFadeIsTransparent is why the strip's veil is light: over a
// callout's tint a veil of the page's color is a white band with an edge,
// which is the opposite of what a fade is for. A little of it takes the
// edge off the copy; much of it paints the page over the document.
func TestHeaderFadeIsTransparent(t *testing.T) {
	body := strings.Repeat("> callout 的一行内容，用来把整页铺满重点色。\n>\n", 100)
	a := New()
	a.loadDoc("> [!NOTE] 提示\n>\n" + body)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	tt.Frame()
	a.noteEditor().NavigationCommands().ScrollToOffset(len(body) / 2)
	tt.Frame()
	tt.Frame()
	ed, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no editor")
	}
	if a.noteEditor().NavigationCommands().ScrollY() <= 0 {
		t.Fatal("not scrolled")
	}
	img := tt.Image()
	fadeShot(t, img, "header-fade-callout")
	// The median chroma across the callout must survive the veil. Use
	// channel spread so the check follows every selectable accent hue.
	var chroma []int
	y := int(ed.Y+editorHeaderH) + 6
	for x := int(ed.X) + 8; x < int(ed.X+ed.W)-8; x++ {
		c := img.RGBAAt(x, y)
		chroma = append(chroma, max(int(c.R), int(c.G), int(c.B))-min(int(c.R), int(c.G), int(c.B)))
	}
	sort.Ints(chroma)
	if med := chroma[len(chroma)/2]; med < 10 {
		t.Fatalf("the callout's color is washed out under the header: median chroma %d", med)
	}
}

// TestHeaderFadeReduceTransparency: asked for opaque surfaces, the header is
// a gradient of its own color with no backdrop to blur, and the document
// under it is covered, not shown.
func TestHeaderFadeReduceTransparency(t *testing.T) {
	_, tt, ed := fadeApp(t, 1300)
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.Frame()
	tt.Frame()
	img := tt.Image()
	fadeShot(t, img, "header-fade-reduced")
	if b := bandOf(img, ed, int(editorHeaderH)-4); b.min < 200 {
		t.Fatalf("the document shows through the reduced header: %+v", b)
	}
}

// TestHeaderFadeSetting: the switch in 外观 turns the fade, and the row's
// label does too.
func TestHeaderFadeSetting(t *testing.T) {
	a := New()
	a.openSettings()
	a.features.settings.SetSection(settings.AppearanceSection)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	fadeShot(t, tt.Image(), "header-fade-setting")
	if !a.headerFade() {
		t.Fatal("the fade is off by default")
	}
	if err := tt.Click("滚动边缘"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.headerFade() {
		t.Fatal("the row's label did not turn the fade off")
	}
	if err := tt.Click("滚动边缘"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.headerFade() {
		t.Fatal("the row's label did not turn the fade back on")
	}
}

// TestHeaderFadeToggleReachesOpenNote checks that the setting reaches the
// note that is already open: the pane keeps the edge it was made with, and
// the edge reads the setting every frame, so a toggle shows on the next
// frame without reopening the note.
func TestHeaderFadeToggleReachesOpenNote(t *testing.T) {
	a, tt, _ := fadeApp(t, 1300)
	if a.editorOptions().Edge == nil {
		t.Fatal("the open pane has no edge with the fade on")
	}
	a.openSettings()
	toggle := func(on bool) {
		a.features.settings.Dispatch(settings.Action{Kind: settings.HeaderFadeChanged, Enabled: on})
		tt.Frame()
		tt.Frame()
	}
	toggle(false)
	if a.headerFade() {
		t.Fatal("the setting did not turn off")
	}
	if a.editorOptions().Edge == nil {
		t.Fatal("the open pane lost its edge: it would need reopening")
	}
	toggle(true)
	if !a.headerFade() || a.editorOptions().Edge == nil {
		t.Fatal("the setting did not turn back on")
	}
}

// TestHeaderFadeEdgeFollowsTheSetting renders the same drawing through the
// editor's edge with the fade on and off: with it on the top band is
// blurred, with it off the edge is the element itself, frame by frame.
func TestHeaderFadeEdgeFollowsTheSetting(t *testing.T) {
	a, tt, _ := fadeApp(t, 0)
	stripe := func() {
		ui.Column().Style(s.Width(280), s.Height(320)).Children(func() {
			for i := range 8 {
				// TODO(mygo 1.0): .Background(s.RGB(uint8(30*i), 40, 200)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(280), s.Height(20), s.Background(s.RGB(uint8(30*i), 40, 200)))
			}
		})
		ui.Box().Style(s.Width(300), s.Height(340)).Children(func() {
			a.editorEdge(ui.Rect{W: 280, H: 320}, 200)
		})
	}
	probe := ui.NewTester(stripe, 320, 360)
	probe.Frame()
	on := probe.Image()

	a.setHeaderFade(false)
	probe.Frame()
	off := probe.Image()
	if bandDiff(on, off, ui.Rect{X: 20, Y: 20, W: 280, H: 80}, 0, 80) < 8 {
		t.Fatal("the edge drew the same band with the fade off as on")
	}
	if p, q := bandOf(on, ui.Rect{X: 20, Y: 20, W: 280, H: 300}, 200), bandOf(off, ui.Rect{X: 20, Y: 20, W: 280, H: 300}, 200); p != q {
		t.Fatalf("the edge changed the drawing below its band: %+v against %+v", p, q)
	}
	_ = tt
}

// TestTheEditorTopStripBlursThePage is the editor's edge under the blur rule:
// the page keeps its own pixels, so the ink under the band spreads into the
// paper beside it rather than fading toward it, and the band never reaches the
// page's scrollbar column or past its own depth.
func TestTheEditorTopStripBlursThePage(t *testing.T) {
	a := New()
	a.setHeaderFade(true)
	paper, ink := s.RGB(251, 251, 251), s.RGB(32, 32, 32)
	frame := func(scrollY float32) *image.RGBA {
		probe := ui.NewTester(func() {
			page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper))
			a.editorEdge(ui.Rect{W: 200, H: 400}, scrollY)
			page.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					// A sharp rule inside the band: the blur spreads its ink
					// into the paper below it, which a mask never does.
					ui.Box().Style(s.Height(10), s.Width(s.Fill), s.Background(paper))
					ui.Box().Style(s.Height(4), s.Width(s.Fill), s.Background(ink))
					// One bar in the strip's reach and one in the scrollbar's
					// keep-out: only the first loses its own pixels.
					ui.Box().Style(s.Position(s.Absolute), s.Right(16), s.Top(0), s.Width(8), s.Height(80), s.Background(ink))
					ui.Box().Style(s.Position(s.Absolute), s.Right(2), s.Top(0), s.Width(8), s.Height(80), s.Background(ink))
				})
			})
		}, 200, 400)
		probe.Frame()
		return probe.Image()
	}
	plain, blurred := frame(0), frame(300)

	// The ink is spread, not faded: the paper gap under the rule darkens,
	// which a mask or a tint leaves at the paper it already is.
	gap, was := blurred.RGBAAt(100, 20), plain.RGBAAt(100, 20)
	if int(gap.R) > int(was.R)-12 || int(gap.G) > int(was.G)-12 || int(gap.B) > int(was.B)-12 {
		t.Fatalf("the band did not blur the rule into the paper: %v against %v", gap, was)
	}
	if gap.R < ink.R {
		t.Fatalf("the blurred gap %v is darker than the ink %v", gap, ink)
	}
	// Past its own depth the page is untouched, and the page's scrollbar keeps
	// its own colour where the strip stops short of it.
	if got, want := blurred.RGBAAt(100, int(edgefade.FadeReach)+int(editorHeaderH)+2), plain.RGBAAt(100, int(edgefade.FadeReach)+int(editorHeaderH)+2); got != want {
		t.Fatalf("the strip reached past its band: %v against %v", got, want)
	}
	if got := blurred.RGBAAt(194, 20); got.R != ink.R || got.G != ink.G || got.B != ink.B {
		t.Fatalf("the scrollbar's band was blurred: %v, want the ink %v", got, ink)
	}
	// Beside it, inside the strip, the same bar does lose its pixels: the
	// keep-out, not the bar's own colour, is what keeps the column whole.
	if got := blurred.RGBAAt(180, 20); absf(float32(got.R)-float32(ink.R)) < 40 {
		t.Fatalf("the strip did not paint over the page: %v at x=180", got)
	}
}

func fadeAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestHeaderFadeLeavesTheDocumentScrollbarAlone is the floating header's side
// of the fade contract: the strip dims the note under it, but the document's
// scrollbar keeps its colour where it crosses the band. The bar's top used to
// wash out into the paper, so the thumb read as fading into nothing.
func TestHeaderFadeLeavesTheDocumentScrollbarAlone(t *testing.T) {
	// A small scroll puts the thumb's top at y=56: inside the editor's band
	// (top at y=44, 44 DIP of header + its 8 DIP reach) and inside the thumb.
	_, tt, ed := fadeApp(t, 5)
	img := tt.Image()

	// The bar is the darkest column in the page's right gutter, below the
	// band.
	barX, barInk := -1, 255
	for x := int(ed.X+ed.W) - 14; x < int(ed.X+ed.W)-1; x++ {
		if v := int(img.RGBAAt(x, 140).R); v < barInk {
			barX, barInk = x, v
		}
	}
	if barX < 0 || barInk > 220 {
		t.Fatalf("no scrollbar was painted in the page's gutter (editor %+v): %v", ed, barInk)
	}
	inBand := img.RGBAAt(barX, 61)
	below := img.RGBAAt(barX, 120)
	if inBand.R > 220 {
		t.Fatalf("the scrollbar is washed out under the header: %v at y=61, %v below the band", inBand, below)
	}
	for _, d := range []int{
		fadeAbs(int(inBand.R) - int(below.R)),
		fadeAbs(int(inBand.G) - int(below.G)),
		fadeAbs(int(inBand.B) - int(below.B)),
	} {
		if d > 2 {
			t.Fatalf("the thumb fades under the header: %v at y=61, %v below the band", inBand, below)
		}
	}

	// The fade still dims the note: ink under the band is lighter than the
	// same text below it.
	darkest := func(y0, y1 int) int {
		best := 255
		for y := y0; y < y1; y++ {
			for x := int(ed.X) + 40; x < int(ed.X+ed.W)-30; x++ {
				c := img.RGBAAt(x, y)
				if l := (int(c.R) + int(c.G) + int(c.B)) / 3; l < best {
					best = l
				}
			}
		}
		return best
	}
	if band, clear := darkest(46, 62), darkest(90, 110); band <= clear+15 {
		t.Fatalf("the note under the header is as sharp as the note below it: %d vs %d", band, clear)
	}
}

// TestPaneRectIsThePagesOwnRect: the application's paneRect is the page column
// the canvas measured after layout, not the content pane the renderers receive.
// It is the smaller box inside layout.Output.PaneArea, and a resize remeasures
// it on the frame that moves the window (a painted, same-frame value).
func TestPaneRectIsThePagesOwnRect(t *testing.T) {
	a := New()
	a.loadDoc("# Page\n\nbody")
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	mounted := a.panelState.paneRect
	output := ui.Untrack(func() ui.Rect { return a.windowHostFor(nil).Chrome().Geometry().PaneArea })
	if mounted.W <= 0 || mounted.H <= 0 {
		t.Fatalf("the mount frame measured no page column: %+v", mounted)
	}
	assertPageColumnInside(t, "mount", mounted, output)

	tt.Resize(900, 700)
	resized := a.panelState.paneRect
	if resized == mounted {
		t.Fatalf("the resize frame kept the old page column: %+v", resized)
	}
	assertPageColumnInside(t, "resize", resized, ui.Untrack(func() ui.Rect {
		return a.windowHostFor(nil).Chrome().Geometry().PaneArea
	}))
}

// assertPageColumnInside pins paneRect's ownership: it sits inside the pane the
// renderers receive and is strictly smaller (the card's seams and tabs are not
// part of the page).
func assertPageColumnInside(t *testing.T, step string, page, pane ui.Rect) {
	t.Helper()
	if page.W <= 0 || page.H <= 0 {
		t.Fatalf("%s: the page column is empty: %+v", step, page)
	}
	if page == pane {
		t.Fatalf("%s: paneRect is the content pane, not the page column: %+v", step, page)
	}
	if page.X < pane.X-0.5 || page.Y < pane.Y-0.5 ||
		page.X+page.W > pane.X+pane.W+0.5 || page.Y+page.H > pane.Y+pane.H+0.5 {
		t.Fatalf("%s: page column %+v escapes the content pane %+v", step, page, pane)
	}
}

// mainRingPane is the page pane the real frame lays out for a tab layout: the
// editor surface fills it, so its top-left is the page card's content corner.
func mainRingPane(t *testing.T, tabsInside bool) ui.Rect {
	t.Helper()
	a := New()
	a.panelState.tabsInside = tabsInside
	a.setHeaderFade(true)
	a.loadDoc(fadeDoc)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	pane := a.panelState.paneRect
	if pane.W <= 0 || pane.H <= 0 {
		t.Fatalf("no page pane was laid out for tabsInside=%v: %+v", tabsInside, pane)
	}
	return pane
}

// mainRingShot renders the page card the chrome draws, at the pane the real
// frame laid out: the theme's paper, its 1 DIP PaperBorder and its 12 DIP
// radius, over the window material. The app's own edge paints the band over
// the page's top, so this measures the production edge, its cache and its
// theme, not a copy of them. An ink rule sits inside the page for the
// "content is still blurred" probe.
func mainRingShot(t *testing.T, pane ui.Rect, dark, on bool) *image.RGBA {
	t.Helper()
	a := New()
	a.setHeaderFade(true)
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	paper, material := appearance.Paper(dark), appearance.Canvas(dark)
	stroke, rule := appearance.PaperBorder(dark), s.RGB(32, 32, 32)
	if dark {
		// The rule has to carry ink against the dark paper, or the probe
		// measures one level of nothing.
		rule = s.RGB(220, 220, 220)
	}
	probe := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(material)).Children(func() {
			// TODO(mygo 1.0): .Left(pane.X - appearance.CardBorderWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(pane.Y - appearance.CardBorderWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(pane.W + 2*appearance.CardBorderWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(pane.H + 2*appearance.CardBorderWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			card := ui.Box().Style(s.Position(s.Absolute), s.Left(pane.X-appearance.CardBorderWidth), s.Top(pane.Y-appearance.CardBorderWidth), s.Width(pane.W+2*appearance.CardBorderWidth), s.Height(pane.H+2*appearance.CardBorderWidth), s.Background(paper), s.Radius(appearance.CardRadius), s.BorderWidth(appearance.CardBorderWidth), s.BorderColor(stroke))
			card.Children(func() {
				page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper))
				page.Children(func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(40), s.Top(20), s.Width(120), s.Height(6), s.Background(rule))
				})
				if on {
					// editorEdge wraps PaintBand in the window's z-layer stack,
					// which positions window-relative; inside this probe the
					// page is the band's parent, so the production edge itself
					// paints directly.
					edge, ok := a.editorScrollEdge(1300)
					if !ok {
						t.Fatal("the app's editor edge is off")
					}
					edge.PaintBand(ui.Rect{W: pane.W, H: pane.H})
				}
			})
		})
	}, 1200, 800, ui.TesterOptions{Dark: dark})
	probe.Frame()
	return probe.Image()
}

// TestPageRingSurvivesTheBand is the page card's ring bug through the app's
// own edge at both tab layouts and both themes: the band may blur the page
// under it, but the first rows and columns inside the card's 1 DIP stroke
// must stay the paper they were, and an ink rule inside the page must still
// spread under the band (the effect is not disabled).
func TestPageRingSurvivesTheBand(t *testing.T) {
	layouts := []struct {
		name   string
		inside bool
	}{
		{"tabs-on-the-card", true},
		{"tabs-outside", false},
	}
	themes := []struct {
		name string
		dark bool
	}{
		{"light", false},
		{"dark", true},
	}
	for _, layout := range layouts {
		pane := mainRingPane(t, layout.inside)
		for _, mode := range themes {
			mode, pane := mode, pane
			t.Run(layout.name+"/"+mode.name, func(t *testing.T) {
				on := mainRingShot(t, pane, mode.dark, true)
				off := mainRingShot(t, pane, mode.dark, false)
				px := int(pane.X) + int(pane.W)/2
				diff := func(x, y int) int { return ringPixelDiff(on.RGBAAt(x, y), off.RGBAAt(x, y)) }
				// 1..3 DIP inside the ring's top: the veil is the only change
				// the band may make to plain paper, and it moves the paper by
				// two levels at most in the dark theme.
				for dy := 1; dy <= 3; dy++ {
					y := int(pane.Y) + dy
					t.Logf("ring row %d DIP inside: on=%v off=%v", dy, on.RGBAAt(px, y), off.RGBAAt(px, y))
					if got := diff(px, y); got > 2 {
						t.Errorf("the ring's row %d DIP inside moved by %d: the band read the stroke", dy, got)
					}
				}
				// The side guard: 1..3 DIP inside the ring's left column,
				// inside the band's reach.
				for dx := 1; dx <= 3; dx++ {
					x := int(pane.X) + dx
					t.Logf("ring column %d DIP inside: on=%v off=%v", dx, on.RGBAAt(x, int(pane.Y)+30), off.RGBAAt(x, int(pane.Y)+30))
					if got := diff(x, int(pane.Y)+30); got > 2 {
						t.Errorf("the ring's column %d DIP inside moved by %d", dx, got)
					}
				}
				// The effect survives: the rule inside the page spreads under
				// the band, so the band is still a blur and not a no-op.
				const probeY = 27
				got := on.RGBAAt(int(pane.X)+100, int(pane.Y)+probeY)
				was := off.RGBAAt(int(pane.X)+100, int(pane.Y)+probeY)
				t.Logf("in-band content 1 DIP under the rule: on=%v off=%v", got, was)
				// The rule's ink moved the paper under the band: darker in
				// the light theme, lighter in the dark one, and clearly.
				moved := ringPixelSum(was) - ringPixelSum(got)
				if mode.dark {
					moved = -moved
				}
				if moved < 60 {
					t.Fatalf("the band no longer blurs the page under it: %v against %v", got, was)
				}
			})
		}
	}
}

// ringPixelDiff is the largest per-channel difference between two pixels, and
// ringPixelSum their summed channels, for the ring probes.
func ringPixelDiff(a, b color.RGBA) int {
	return max(ringAbs(int(a.R)-int(b.R)), max(ringAbs(int(a.G)-int(b.G)), ringAbs(int(a.B)-int(b.B))))
}

func ringPixelSum(a color.RGBA) int { return int(a.R) + int(a.G) + int(a.B) }

func ringAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestMainSurfaceShots renders the nine states around "nothing is open" at
// 2x, in both appearances, so the page-surface change can be compared with the
// commit it came from. It is inert without TARN_PAGE_SURFACE_DIR, like TestShots.
//
// The file deliberately uses nothing newer than the app's own state and
// a.panelState.paneRect, so the same file runs at the base commit (lab/inset-scale) and on
// lab/editor-card: the before and after images are produced by the same code.
//
// The vault roots are fixed paths under /tmp rather than t.TempDir(): the
// sidebar names the vault from its directory, and a random name would make the
// before and after images differ for a reason that is not the change.

const mainSurfaceShotRoot = "/tmp/muse-page-surface-shots"

func TestMainSurfaceShots(t *testing.T) {
	dir := os.Getenv("TARN_PAGE_SURFACE_DIR")
	if dir == "" {
		t.Skip("TARN_PAGE_SURFACE_DIR is unset; page-surface shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{true, false} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		for _, name := range []string{
			"no-vault", "vault-no-collection", "vault-empty-collection",
			"vault-collection", "note-open", "image-open", "last-tab-closed",
			"last-tab-closed-no-vault", "image-open-collection",
		} {
			name, dark, appearance := name, dark, appearance
			t.Run(name+"-"+appearance, func(t *testing.T) {
				a := mainSurfaceState(t, name)
				captureMainSurface(t, dir, name+"-"+appearance, a, dark)
			})
		}
	}
}

func mainSurfaceState(t *testing.T, which string) *App {
	t.Helper()
	switch which {
	case "no-vault":
		return mainSurfaceNoVaultApp(t, "no-vault")
	case "vault-no-collection":
		a, _ := mainSurfaceVault(t, "vault-no-collection", map[string]string{"Alpha.md": "# Alpha\n\nA note.\n"})
		tt := ui.NewTester(a.View, 800, 600)
		tt.Frame()
		a.library.activeCollection = ""
		a.home.visible = true
		return a
	case "vault-empty-collection":
		a, _ := mainSurfaceVault(t, "vault-empty-collection", nil)
		return a
	case "vault-collection":
		a, _ := mainSurfaceVault(t, "vault-collection", map[string]string{
			"Alpha.md": "# Alpha\n\n" + mainSurfaceBody(),
			"Beta.md":  "# Beta\n\n" + mainSurfaceBody(),
		})
		return a
	case "note-open":
		a, root := mainSurfaceVault(t, "note-open", map[string]string{"Alpha.md": "# Alpha\n\n" + mainSurfaceBody()})
		a.openNoteInTab(filepath.Join(root, "Alpha.md"))
		return a
	case "image-open":
		a, root := mainSurfaceVault(t, "image-open", nil)
		path := filepath.Join(root, "picture.png")
		writeMainSurfacePNG(t, path)
		a.openNoteInTab(path)
		return a
	case "last-tab-closed":
		a, root := mainSurfaceVault(t, "last-tab-closed", map[string]string{"Alpha.md": "# Alpha\n\nA note.\n"})
		a.openNoteInTab(filepath.Join(root, "Alpha.md"))
		tt := ui.NewTester(a.View, 1200, 800)
		tt.Frame()
		a.closeTab(a.tabsSnapshot().ActiveTab)
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		return a
	case "last-tab-closed-no-vault":
		a := mainSurfaceNoVaultApp(t, "last-tab-closed-no-vault")
		path := filepath.Join(t.TempDir(), "Outside.md")
		if err := os.WriteFile(path, []byte("# Outside\n\nA note from outside any vault.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a.openNoteInTab(path)
		tt := ui.NewTester(a.View, 1200, 800)
		tt.Frame()
		a.closeTab(a.tabsSnapshot().ActiveTab)
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		return a
	case "image-open-collection":
		a, root := mainSurfaceVault(t, "image-open-collection", nil)
		path := filepath.Join(root, "picture.png")
		writeMainSurfacePNG(t, path)
		a.openNoteInTab(path)
		tt := ui.NewTester(a.View, 1400, 900)
		tt.Frame()
		if err := tt.Click("全部笔记"); err != nil {
			t.Fatalf("clicking the collection row: %v", err)
		}
		tt.Frame()
		if !a.home.visible {
			t.Fatal("the collection click did not set home.visible")
		}
		return a
	}
	t.Fatalf("unknown state %q", which)
	return nil
}

func captureMainSurface(t *testing.T, dir, name string, a *App, dark bool) {
	t.Helper()
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	tt.SetFocused(false)
	tt.SetDark(dark)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeShot(t, dir, name, shotBackground(img))
	center := mainSurfacePixel(img, a.panelState.paneRect.X+a.panelState.paneRect.W/2, a.panelState.paneRect.Y+a.panelState.paneRect.H/2)
	edge := mainSurfacePixel(img, a.panelState.paneRect.X-1, a.panelState.paneRect.Y+100)
	outside := mainSurfacePixel(img, a.panelState.paneRect.X-2, a.panelState.paneRect.Y+100)
	paper := mainSurfacePixel(img, a.panelState.paneRect.X+2, a.panelState.paneRect.Y+100)
	t.Logf("%s: pane=%+.0f+%.0f center=%v edge=%v outside=%v paper=%v",
		name, a.panelState.paneRect.X, a.panelState.paneRect.W, center, edge, outside, paper)
}

func mainSurfacePixel(img *image.RGBA, x, y float32) color.RGBA {
	return img.RGBAAt(int(x*2), int(y*2))
}

func mainSurfaceNoVaultApp(t *testing.T, name string) *App {
	t.Helper()
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{
		Workspace: platform.NewWorkspaceStore(filepath.Join(t.TempDir(), "workspace.json")),
		Documents: store, Recovery: store, History: store,
		ImageLocalFiles: platform.NewLocalImageFiles(),
	})
	mainSurfaceImageDeps(t, a)
	return a
}

func mainSurfaceVault(t *testing.T, name string, notes map[string]string) (*App, string) {
	t.Helper()
	root := filepath.Join(mainSurfaceShotRoot, name, "vault")
	if err := os.RemoveAll(filepath.Join(mainSurfaceShotRoot, name)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range notes {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newFileTreeTestApp(t, root)
	mainSurfaceImageDeps(t, a)
	a.home.visible = true
	a.library.activeCollection = library.IDAll
	return a, root
}

func mainSurfaceImageDeps(t *testing.T, a *App) {
	t.Helper()
	cache, err := platform.NewImageCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.setDependencies(Dependencies{ImageCacheStore: cache, ImageLocalFiles: platform.NewLocalImageFiles()})
}

func mainSurfaceBody() string {
	var b strings.Builder
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&b, "A paragraph of body text, long enough to give the card something to page.\n\n")
	}
	return b.String()
}

func writeMainSurfacePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 10), uint8(y * 10), 0x80, 0xff})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// The page surface is one value: the chrome dresses it and the content
// switches on it. These tests are the audit's acceptance table made
// executable: an editor (including the no-vault blank note and an image) is
// always a card; the collection overview is always cardless; and the two
// halves of a frame never compute different answers.

// mainSurfaceRender draws a state at 2x and returns the tester and its image.
func mainSurfaceRender(t *testing.T, a *App, dark bool) (*ui.Tester, *image.RGBA) {
	t.Helper()
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	tt.SetFocused(false)
	tt.SetDark(dark)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	return tt, img
}

// mainCardCorner is the card's outer top-left in DIPs: the page starts one
// outline inside the card, and the card's own tab row sits above the page.
func mainCardCorner(a *App) (x, y float32) {
	return a.panelState.paneRect.X - appearance.CardBorderWidth, a.panelState.paneRect.Y - appearance.ChromeBand - appearance.CardBorderWidth
}

func assertPageIsACard(t *testing.T, a *App, img *image.RGBA) {
	t.Helper()
	p := a.panelState.paneRect
	if p.W <= 0 || p.H <= 0 {
		t.Fatalf("no page pane was laid out: %+v", p)
	}
	if got := mainSurfacePixel(img, p.X+p.W/2, p.Y+p.H/2); got.A < 250 {
		t.Fatalf("page centre is translucent (%v); the card's paper is missing", got)
	}
	cardX, cardY := mainCardCorner(a)
	edge := mainSurfacePixel(img, cardX, cardY+100)
	outside := mainSurfacePixel(img, cardX-1, cardY+100)
	paper := mainSurfacePixel(img, p.X+2, p.Y+100)
	if edge.A < 250 {
		t.Fatalf("page edge is translucent (%v); the 1 DIP PaperBorder is missing", edge)
	}
	if outside.A >= 250 {
		t.Fatalf("the material outside the card is opaque (%v); the card has no seat", outside)
	}
	if edge == paper {
		t.Fatalf("the page edge (%v) is the paper itself; no outline was drawn", edge)
	}
	// Radius 12, pinned by the curve rather than by "it looks round": at two
	// DIP down, the background starts about 5.4 DIP in. So four DIP in is
	// still material (a radius of 8 would have filled it), six DIP in is
	// painted, and eight DIP in is paper.
	if got := mainSurfacePixel(img, cardX+1, cardY+1); got.A >= 250 {
		t.Fatalf("card corner is opaque (%v); the 12 DIP radius is missing", got)
	}
	if got := mainSurfacePixel(img, cardX+4, cardY+2); got.A >= 250 {
		t.Fatalf("four DIP in at two DIP down is opaque (%v); that is a radius of 8, not 12", got)
	}
	if got := mainSurfacePixel(img, cardX+6, cardY+2); got.A < 250 {
		t.Fatalf("six DIP in at two DIP down is translucent (%v); the 12 DIP corner is not painted", got)
	}
	if got := mainSurfacePixel(img, cardX+8, cardY+8); got.A < 250 {
		t.Fatalf("eight DIP inside the corner is translucent (%v); the card is not there", got)
	}
}

func assertPageIsCanvas(t *testing.T, a *App, img *image.RGBA) {
	t.Helper()
	p := a.panelState.paneRect
	if p.W <= 0 || p.H <= 0 {
		t.Fatalf("no page pane was laid out: %+v", p)
	}
	if got := mainSurfacePixel(img, p.X+p.W/2, p.Y+p.H/2); got.A >= 250 {
		t.Fatalf("page centre is opaque (%v); the overview canvas grew a card", got)
	}
	// One DIP left of the page is the window material for the canvas kind, not
	// the card's outline.
	if got := mainSurfacePixel(img, p.X-1, p.Y+100); got.A >= 250 {
		t.Fatalf("page edge is opaque (%v); the overview canvas grew a card outline", got)
	}
}

// TestNoVaultEditorIsACard is acceptance (a): a window with no vault draws its
// blank untitled note on paper, with the 1 DIP outline, the seat and radius 12.
func TestNoVaultEditorIsACard(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a := mainSurfaceState(t, "no-vault")
			if got := a.mainSurface(nil); got.Kind != window.Document {
				t.Fatalf("no vault page = %+v, want an editor page", got)
			}
			_, img := mainSurfaceRender(t, a, dark)
			assertPageIsACard(t, a, img)
		})
	}
}

// TestOverviewCanvasStaysCardless is acceptance (b): the design that made the
// overview cardless is untouched.
func TestOverviewCanvasStaysCardless(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a := mainSurfaceState(t, "vault-collection")
			if got := a.mainSurface(nil); got.Kind != window.Overview {
				t.Fatalf("overview page = %+v, want the home canvas", got)
			}
			tt, img := mainSurfaceRender(t, a, dark)
			if !tt.HasText("Alpha") {
				t.Fatalf("the overview is not on screen; texts=%q", tt.Texts())
			}
			assertPageIsCanvas(t, a, img)
		})
	}
}

// TestImageOnACollectionKeepsItsCard is acceptance (c): clicking a collection
// while an image is showing once left the viewer full-bleed on the home
// canvas. The image is content, so the page stays an editor page.
func TestImageOnACollectionKeepsItsCard(t *testing.T) {
	a := mainSurfaceState(t, "image-open-collection")
	if !a.home.visible {
		t.Fatal("the fixture did not land on a collection")
	}
	if !a.imageDocumentOpen() {
		t.Fatal("the image document closed when the collection was selected")
	}
	if got := a.mainSurface(nil); got.Kind != window.Document {
		t.Fatalf("image + collection page = %+v, want an editor page", got)
	}
	_, img := mainSurfaceRender(t, a, true)
	assertPageIsACard(t, a, img)
}

// TestChromeAndContentAgreeOnEveryMainSurface is acceptance (d): for every
// row of the audit's state table, the frame the chrome draws and the page the
// canvas draws are the same value, and that value is the expected kind. The
// value is passed, not recomputed, so a second predicate cannot drift back in;
// the pixel check fails if the content ever stops matching the kind.
func TestChromeAndContentAgreeOnEveryMainSurface(t *testing.T) {
	for _, tc := range []struct {
		state string
		kind  window.Mode
	}{
		{"no-vault", window.Document},
		{"vault-no-collection", window.Overview},
		{"vault-empty-collection", window.Overview},
		{"vault-collection", window.Overview},
		{"note-open", window.Document},
		{"image-open", window.Document},
		{"last-tab-closed", window.Overview},
		{"last-tab-closed-no-vault", window.Document},
		{"image-open-collection", window.Document},
	} {
		tc := tc
		t.Run(tc.state, func(t *testing.T) {
			a := mainSurfaceState(t, tc.state)
			_, img := mainSurfaceRender(t, a, true)
			frame := a.windowFrame(nil)
			if frame.Main.Kind != tc.kind {
				t.Fatalf("chrome page = %+v, want kind %v", frame.Main, tc.kind)
			}
			if frame.Main.Flat {
				t.Fatalf("chrome page = %+v, want the card style (the fixture is not flat)", frame.Main)
			}
			if a.panelState.drawn != frame.Main {
				t.Fatalf("chrome page = %+v, content page = %+v", frame.Main, a.panelState.drawn)
			}
			if tc.kind == window.Document {
				assertPageIsACard(t, a, img)
			} else {
				assertPageIsCanvas(t, a, img)
			}
		})
	}
}

// TestThePageColumnKeepsTheChromeOnOneLine is the geometry half of the audit:
// the card's page starts one seat plus one outline inside the canvas column
// (5 DIP), but the strip and the document header add the same 12 DIP chrome
// inset to the page, so their ink stays on one column. The 5 DIP is the paper
// being set into the canvas, not a constant sprinkled on the no-vault branch.
func TestThePageColumnKeepsTheChromeOnOneLine(t *testing.T) {
	a, root := mainSurfaceVault(t, "page-column", map[string]string{
		// The tab title is the note's heading, so it is not also the sidebar
		// row's filename and Find can name the pill unambiguously.
		"Pill.md": "# Tab Alpha\n\nA note.\n",
	})
	// One panel width for every frame here, so the only x difference is the
	// page's own inset.
	a.sidebarHost(nil).SetWidth(sidebar.Leading, 268)
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()
	tt.Frame()
	homePane := a.panelState.paneRect

	a.openNoteInTab(filepath.Join(root, "Pill.md"))
	tt.Frame()
	tt.Frame()
	cardPane := a.panelState.paneRect
	tab, ok := tt.Find("Tab Alpha")
	if !ok {
		t.Fatalf("no tab pill; texts=%q", tt.Texts())
	}
	back, ok := tt.Find(i18n.ToolbarBack())
	if !ok {
		t.Fatalf("no document header; texts=%q", tt.Texts())
	}
	// The document header's first control and the active pill both stand on
	// the page + the 12 DIP chrome inset. That is the card's column before
	// this change, and it must stay it.
	if back.X != tab.X {
		t.Fatalf("header back at %.1f, tab pill at %.1f; they must share one column", back.X, tab.X)
	}
	if got, want := back.X, cardPane.X+12; got != want {
		t.Fatalf("header back at %.1f, want the page column (%.1f) + 12 = %.1f", got, cardPane.X, want)
	}
	// The two page columns differ exactly by the card's seat and outline. That
	// is the paper being set into the canvas, not a fudge on the no-vault path.
	if got, want := cardPane.X-homePane.X, layout.DefaultSeam/2+appearance.CardBorderWidth; got != want {
		t.Fatalf("card page x = %.1f, canvas page x = %.1f, difference %.1f, want %.1f (half the seam + the outline)",
			cardPane.X, homePane.X, got, want)
	}
	if cardPane.X <= homePane.X {
		t.Fatalf("the card page must be inset inside the canvas column: card %.1f, canvas %.1f", cardPane.X, homePane.X)
	}

	// The no-vault blank note is the same editor page column as a note, at the
	// same panel width: it inherits the card's column instead of the home
	// canvas's plus a correction.
	blank := mainSurfaceState(t, "no-vault")
	blank.sidebarHost(nil).SetWidth(sidebar.Leading, 268)
	mainSurfaceRender(t, blank, true)
	if blank.panelState.paneRect.X != cardPane.X {
		t.Fatalf("no-vault page x = %.1f, note page x = %.1f; both are editor pages and must share the column",
			blank.panelState.paneRect.X, cardPane.X)
	}
}

// TestFlatIsADressingNotAKind keeps the flat editor style intact: the kind is
// still the editor, and the overview keeps its own kind while wearing the same
// dressing.
func TestFlatIsADressingNotAKind(t *testing.T) {
	noVault := mainSurfaceState(t, "no-vault")
	noVault.panelState.flat = true
	if got := noVault.mainSurface(nil); got.Kind != window.Document || !got.Flat {
		t.Fatalf("flat no-vault page = %+v, want editor + flat", got)
	}
	overview := mainSurfaceState(t, "vault-collection")
	overview.panelState.flat = true
	if got := overview.mainSurface(nil); got.Kind != window.Overview || !got.Flat {
		t.Fatalf("flat overview page = %+v, want home + flat", got)
	}
}

// summaryProbe is the field the metadata row alone shows: a tag value, which
// the sidebar never lists, so Find reports the row and not a collection row.
const summaryProbe = "图形学"

// firstFramePage is the note such a test opens: frontmatter with a type, a tag
// and a backlink, over a page of blocks, so the metadata row has a row to draw
// and every block below it has a place to keep.
const firstFramePage = "---\ntype: Article\ntags: [图形学]\n---\n\n# Heading One\n\nParagraph one.\n\n## Heading Two\n\nParagraph two.\n"

// notePageBlocks are the offsets whose window y stands for a block's place:
// each is the first character of a block, so the caret's line is that block's
// first line.
func notePageBlocks(source string) [][2]any {
	return [][2]any{
		{"Heading One", strings.Index(source, "# Heading One")},
		{"Paragraph one", strings.Index(source, "Paragraph one.")},
		{"Heading Two", strings.Index(source, "## Heading Two")},
		{"Paragraph two", strings.Index(source, "Paragraph two.")},
	}
}

// noteFrame is what one frame showed: where each block's first line sits
// in the window and the metadata row's rect, or the zero rect when its probe
// was absent. Both axes are kept: the page's column is measured late the same
// way its top is, so a frame can move a block sideways as well as up.
type noteFrame struct {
	blocks map[string]ui.Rect
	row    ui.Rect
	hasRow bool
}

func recordNote(t *testing.T, a *App, tt *ui.Tester, source, probe string) noteFrame {
	t.Helper()
	frame := noteFrame{blocks: map[string]ui.Rect{}}
	for _, block := range notePageBlocks(source) {
		name, offset := block[0].(string), block[1].(int)
		if offset < 0 {
			t.Fatalf("block %q is not in the fixture", name)
		}
		x, y, ok := a.noteEditor().NavigationCommands().WindowPoint(offset)
		if !ok {
			t.Fatalf("block %q has no window place; the page may not be laid out", name)
		}
		frame.blocks[name] = ui.Rect{X: x, Y: y}
	}
	frame.row, frame.hasRow = tt.Find(probe)
	return frame
}

// assertNoteStill requires the row's rect and every block's window place
// to be the same in every frame: once a note page has drawn, neither its
// top nor its column may move.
func assertNoteStill(t *testing.T, source string, frames []noteFrame) {
	t.Helper()
	first := frames[0]
	for i, later := range frames[1:] {
		if d := rectDistance(first.row, later.row); d > 0.5 {
			t.Fatalf("frame %d: properties row moved %.2f DIP, from (%v,%v %vx%v) to (%v,%v %vx%v); blocks=%v",
				i+2, d, first.row.X, first.row.Y, first.row.W, first.row.H,
				later.row.X, later.row.Y, later.row.W, later.row.H, later.blocks)
		}
		for _, block := range notePageBlocks(source) {
			name := block[0].(string)
			if d := rectDistance(first.blocks[name], later.blocks[name]); d > 0.5 {
				t.Fatalf("frame %d: block %q moved %.2f DIP, from (%v,%v) to (%v,%v); blocks=%v",
					i+2, name, d, first.blocks[name].X, first.blocks[name].Y,
					later.blocks[name].X, later.blocks[name].Y, later.blocks)
			}
		}
	}
}

// TestNotePageFirstFrameShowsItsPropertiesRow opens a note whose frontmatter
// fills the page's metadata row and compares its first frames. The row is
// drawn before either frame, but its height used to count towards the page's
// top only from the second frame on: the frame that first builds the row read
// a box that had committed no rect yet, so every block below it rose by the
// row and the gap under it (24 + 12 = 36 DIP) and the row itself sat a column
// to the left, where no width had been measured.
func TestNotePageFirstFrameShowsItsPropertiesRow(t *testing.T) {
	for _, flat := range []bool{true, false} {
		name := "card"
		if flat {
			name = "flat"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := openFirstFrameNote(t, firstFramePage, flat, true)
			frames := make([]noteFrame, 0, 3)
			for i := 0; i < 3; i++ {
				tt.Frame()
				frames = append(frames, recordNote(t, a, tt, firstFramePage, summaryProbe))
			}
			if !frames[0].hasRow {
				t.Fatalf("frame 1 has no properties row; the frame shows %q", tt.Texts())
			}
			for i, frame := range frames {
				t.Logf("frame %d: row=(%v,%v %vx%v) blocks=%v",
					i+1, frame.row.X, frame.row.Y, frame.row.W, frame.row.H, frame.blocks)
			}
			assertNoteStill(t, firstFramePage, frames)
		})
	}
}

// TestNotePageFirstFrameKeepsTheDefaultTypeRow is the same reserve for a note
// with no frontmatter: its row carries the default type and the backlink the
// index found, so it must be claimed on the first frame too.
func TestNotePageFirstFrameKeepsTheDefaultTypeRow(t *testing.T) {
	const source = "# Heading One\n\nParagraph one.\n\n## Heading Two\n\nParagraph two.\n"
	a, tt := openFirstFrameNote(t, source, true, true)
	frames := make([]noteFrame, 0, 3)
	for i := 0; i < 3; i++ {
		tt.Frame()
		frames = append(frames, recordNote(t, a, tt, source, i18n.PropertyBacklinkCount(1)))
	}
	if !frames[0].hasRow {
		t.Fatalf("frame 1 has no properties row; the frame shows %q", tt.Texts())
	}
	for i, frame := range frames {
		t.Logf("frame %d: row=(%v,%v %vx%v) blocks=%v",
			i+1, frame.row.X, frame.row.Y, frame.row.W, frame.row.H, frame.blocks)
	}
	assertNoteStill(t, source, frames)
}

// TestNotePageWithBrokenFrontmatterClaimsNoRow: a document whose frontmatter
// does not parse shows no metadata row at all, so the page may claim no height
// for one — a reserved row that never arrives would lift the page a frame late.
func TestNotePageWithBrokenFrontmatterClaimsNoRow(t *testing.T) {
	const source = "---\ntitle: [unclosed\n---\n\n# Heading One\n\nParagraph one.\n\n## Heading Two\n\nParagraph two.\n"
	a, tt := openFirstFrameNote(t, source, true, true)
	if facts := a.features.properties.MainFacts(); facts.SummaryRow {
		t.Fatal("a document with broken frontmatter reports a metadata row")
	}
	frames := make([]noteFrame, 0, 3)
	for i := 0; i < 3; i++ {
		tt.Frame()
		frames = append(frames, recordNote(t, a, tt, source, summaryProbe))
	}
	if frames[0].hasRow {
		t.Fatalf("frame 1 drew a properties row at %v", frames[0].row)
	}
	for i, frame := range frames {
		t.Logf("frame %d: blocks=%v", i+1, frame.blocks)
	}
	assertNoteStill(t, source, frames)
}

// openFirstFrameNote settles the window on a vault, then opens one note so the
// next frame drawn is the note page's first. An inbound link is what gives the
// metadata row its backlink count.
func openFirstFrameNote(t *testing.T, source string, flat, inbound bool) (*App, *ui.Tester) {
	t.Helper()
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := New()
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if inbound {
		if err := os.WriteFile(filepath.Join(root, "Source.md"), []byte(fmt.Sprintf("# Inbound\n\n[[%s]]\n", strings.TrimSuffix(filepath.Base(notePath), ".md"))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.panelState.flat = flat
	tt := ui.NewTester(a.View, 1200, 800)
	a.setWorkspace(root)
	waitDocument(t, tt, func() bool { return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready })
	a.openPathNow(notePath)
	return a, tt
}

// TestFrameInsetShots renders the scenes the frame-inset refactor is judged on:
// the tab strip outside the card, the home canvas, the sidebar/card seam, and
// the inspector, in both appearances and at 2x. It is inert without
// TARN_FRAME_INSET_DIR, like the other shot tests.
//
// The file deliberately uses only state and helpers that exist at the base
// commit, so copying it into a base checkout produces the "before" images from
// the same code that made the "after" ones.

const frameInsetShotRoot = "/tmp/muse-frame-inset-shots"

// frameInsetBody is long enough that the page and the inspector both have
// something to draw.
const frameInsetBody = "## The frame\n\n" +
	"The window's correction is one value, and every surface reads it.\n\n" +
	"- the band starts on the rim\n- the card starts on the band's floor\n" +
	"- the sidebar's identity row meets the document header\n"

func TestFrameInsetShots(t *testing.T) {
	dir := os.Getenv("TARN_FRAME_INSET_DIR")
	if dir == "" {
		t.Skip("TARN_FRAME_INSET_DIR is unset; frame-inset shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{true, false} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		for _, scene := range []string{"editor-tabs-outside", "home-tabs-outside", "seam", "inspector-tabs-outside", "editor-tabs-inside", "flat-tabs-outside"} {
			scene, dark, appearance := scene, dark, appearance
			t.Run(scene+"-"+appearance, func(t *testing.T) {
				a, root := frameInsetApp(t, scene)
				captureFrameInset(t, dir, scene+"-"+appearance, a, dark, scene)
				_ = root
			})
		}
	}
}

func frameInsetApp(t *testing.T, scene string) (*App, string) {
	t.Helper()
	a, root := mainSurfaceVault(t, "frame-inset-"+scene, map[string]string{
		"Alpha.md": "# Alpha\n\n" + frameInsetBody,
		"Beta.md":  "# Beta\n\nA second note.\n",
	})
	a.panelState.tabsInside = false
	a.panelState.tabsForced = true
	switch scene {
	case "editor-tabs-outside", "seam", "inspector-tabs-outside", "flat-tabs-outside":
		a.openNoteInTab(filepath.Join(root, "Alpha.md"))
	}
	switch scene {
	case "editor-tabs-inside":
		a.panelState.tabsInside = true
	case "flat-tabs-outside":
		a.panelState.flat = true
		a.panelState.flatForced = true
	}
	if scene == "inspector-tabs-outside" {
		a.features.properties.Open()
	}
	return a, root
}

func captureFrameInset(t *testing.T, dir, name string, a *App, dark bool, scene string) {
	t.Helper()
	if dark {
		a.setThemeMode(themeDark)
	} else {
		a.setThemeMode(themeLight)
	}
	tt := ui.NewTesterWith(a.View, 1400, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.SetScale(2)
	tt.SetFocused(false)
	tt.SetDark(dark)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	composed := shotBackground(img)
	writeShot(t, dir, name, composed)
	if scene == "seam" {
		// The sidebar's rows, the seam and the card's left edge, at 2x.
		crop := image.Rect(200*2, 40*2, 340*2, 500*2).Intersect(composed.Bounds())
		region := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		for y := 0; y < crop.Dy(); y++ {
			copy(region.Pix[y*region.Stride:y*region.Stride+crop.Dx()*4],
				composed.Pix[(crop.Min.Y+y)*composed.Stride+crop.Min.X*4:])
		}
		writeShot(t, dir, name+"-crop", region)
	}
}
