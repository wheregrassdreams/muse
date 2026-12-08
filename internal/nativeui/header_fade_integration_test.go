package nativeui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	settingsui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/settings"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
)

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
	a.flat = true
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
	paper, ink := ui.RGB(243, 243, 243), ui.RGB(32, 32, 32)
	if dark {
		paper, ink = ui.RGB(32, 32, 32), ui.RGB(220, 220, 220)
	}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		page := ui.Column(c).Fill().Background(paper)
		if masked {
			a.editorEdge(c, ui.Rect{W: 200, H: 700}, 1300)
		}
		page.Children(func() {
			ui.Column(c).Fill().Children(func() {
				for i := 0; i < 20; i++ {
					ui.Row(c).Height(30).FillWidth().Background(ink)
					ui.Row(c).Height(4).FillWidth().Background(paper)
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

	if d := bandDiff(plain, faded, fadeProbeRect, 0, int(editorHeaderH+overflowfade.FadeReach)); d < 8 {
		t.Fatalf("the strip paints nothing over the header: mean difference %v", d)
	}
	below := int(editorHeaderH+overflowfade.FadeReach) + 10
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
	tt.Move(ed.X+ed.W/2, ed.Y+6)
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
	a.flat = true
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
	if d := bandDiff(plain, faded, fadeProbeRect, 0, int(editorHeaderH+overflowfade.FadeReach)); d < 8 {
		t.Fatalf("the strip paints nothing over the header: mean difference %v", d)
	}
	below := int(editorHeaderH+overflowfade.FadeReach) + 10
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
	a.settingsPanel.SetPage(settingsui.AppearancePage)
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
		a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.HeaderFadeChanged, Enabled: on})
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
	stripe := func(c *ui.Context) {
		ui.Column(c).Width(280).Height(320).Children(func() {
			for i := range 8 {
				ui.Box(c).Width(280).Height(20).Background(ui.RGB(uint8(30*i), 40, 200))
			}
		})
		ui.Box(c).Width(300).Height(340).Children(func() {
			a.editorEdge(c, ui.Rect{W: 280, H: 320}, 200)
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
	paper, ink := ui.RGB(251, 251, 251), ui.RGB(32, 32, 32)
	frame := func(scrollY float32) *image.RGBA {
		probe := ui.NewTester(func(c *ui.Context) {
			page := ui.Column(c).Fill().Background(paper)
			a.editorEdge(c, ui.Rect{W: 200, H: 400}, scrollY)
			page.Children(func() {
				ui.Column(c).Fill().Children(func() {
					// A sharp rule inside the band: the blur spreads its ink
					// into the paper below it, which a mask never does.
					ui.Box(c).Height(10).FillWidth().Background(paper)
					ui.Box(c).Height(4).FillWidth().Background(ink)
					// One bar in the strip's reach and one in the scrollbar's
					// keep-out: only the first loses its own pixels.
					ui.Box(c).Absolute().Right(16).Top(0).Width(8).Height(80).Background(ink)
					ui.Box(c).Absolute().Right(2).Top(0).Width(8).Height(80).Background(ink)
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
	if got, want := blurred.RGBAAt(100, int(overflowfade.FadeReach)+int(editorHeaderH)+2), plain.RGBAAt(100, int(overflowfade.FadeReach)+int(editorHeaderH)+2); got != want {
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
